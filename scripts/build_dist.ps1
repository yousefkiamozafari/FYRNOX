$ErrorActionPreference = "Stop"
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $scriptDir) { $scriptDir = $PSScriptRoot }
if (-not $scriptDir) { $scriptDir = (Get-Location).Path }
$repoRoot = (Resolve-Path "$scriptDir\..").Path
$appVersion = (Get-Content "$repoRoot\VERSION" -Raw).Trim()
if ($appVersion -notmatch '^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$') {
    throw "Invalid root VERSION format: '$appVersion'"
}
Set-Location $repoRoot

if (-not $env:GOCACHE) { $env:GOCACHE = (go env GOCACHE) }
if (-not $env:GOPATH) { $env:GOPATH = (go env GOPATH) }
$env:GOOS = "windows"
$env:CGO_ENABLED = "0"

$outDist = Join-Path $repoRoot "dist"
New-Item -ItemType Directory -Force $outDist | Out-Null

function Get-PEMachineHex([string]$path) {
    $bytes = [System.IO.File]::ReadAllBytes($path)
    if ($bytes.Length -lt 64 -or $bytes[0] -ne 0x4D -or $bytes[1] -ne 0x5A) {
        throw "Not a valid PE file: $path"
    }
    $peOff = [BitConverter]::ToInt32($bytes, 0x3C)
    if ($peOff + 6 -gt $bytes.Length) {
        throw "Invalid PE header offset in $path"
    }
    $machine = [BitConverter]::ToUInt16($bytes, $peOff + 4)
    return ("0x{0:X4}" -f $machine)
}

$targets = @(
    @{ Arch = "amd64"; ExpectedPE = "0x8664"; Wintun = "cmd\fyrnox\wintun_amd64.dll" },
    @{ Arch = "arm64"; ExpectedPE = "0xAA64"; Wintun = "cmd\fyrnox\wintun_arm64.dll" },
    @{ Arch = "386";   ExpectedPE = "0x014C"; Wintun = "cmd\fyrnox\wintun_386.dll" }
)

$payloadDir = Join-Path $repoRoot "cmd\installer\payload"
$origReadme = Join-Path $payloadDir "README.md"
Copy-Item -Force "$repoRoot\icon.ico" "$payloadDir\icon.ico"
Copy-Item -Force "$repoRoot\README.md" $origReadme

$artifactNames = @()

foreach ($t in $targets) {
    $arch = $t.Arch
    $expectedPE = $t.ExpectedPE
    $wintunSrc = Join-Path $repoRoot $t.Wintun
    if (-not (Test-Path $wintunSrc)) {
        throw "Missing architecture-matched wintun DLL: $wintunSrc"
    }
    $wintunPE = Get-PEMachineHex $wintunSrc
    if ($wintunPE -ne $expectedPE) {
        throw "Wintun PE mismatch for ${arch}: expected $expectedPE, got $wintunPE ($wintunSrc)"
    }

    Write-Host "`n=== Building windows/$arch (v$appVersion, PE $expectedPE) ==="
    $env:GOARCH = $arch
    $stageDir = Join-Path $repoRoot "build\stage-$arch"
    $portableDir = Join-Path $stageDir "FYRNOX-v$appVersion-windows-$arch"
    if (Test-Path $stageDir) { Remove-Item -Recurse -Force $stageDir }
    New-Item -ItemType Directory -Force $portableDir | Out-Null

    $appExe = Join-Path $stageDir "Fyrnox.exe"
    $uninstExe = Join-Path $stageDir "Uninstall.exe"
    go build -ldflags "-s -w -H windowsgui -X main.AppVersion=$appVersion" -o $appExe ./cmd/fyrnox
    if ($LASTEXITCODE -ne 0) { throw "go build cmd/fyrnox ($arch) failed" }
    go build -ldflags "-s -w -H windowsgui" -o $uninstExe ./cmd/uninstaller
    if ($LASTEXITCODE -ne 0) { throw "go build cmd/uninstaller ($arch) failed" }

    foreach ($bin in @($appExe, $uninstExe)) {
        $pe = Get-PEMachineHex $bin
        if ($pe -ne $expectedPE) {
            throw "Binary PE mismatch for ${bin}: expected $expectedPE, got $pe"
        }
    }

    # Assemble self-contained Portable directory & ZIP
    Copy-Item -Force $appExe "$portableDir\Fyrnox.exe"
    Copy-Item -Force $uninstExe "$portableDir\Uninstall.exe"
    Copy-Item -Force "$repoRoot\icon.ico" "$portableDir\icon.ico"
    Copy-Item -Force "$repoRoot\README.md" "$portableDir\README.md"
    Copy-Item -Force "$repoRoot\LICENSE" "$portableDir\LICENSE"
    Copy-Item -Force $wintunSrc "$portableDir\wintun.dll"

    $zipName = "FYRNOX-v$appVersion-windows-$arch-portable.zip"
    $zipPath = Join-Path $outDist $zipName
    if (Test-Path $zipPath) { Remove-Item -Force $zipPath }
    Compress-Archive -Path $portableDir -DestinationPath $zipPath -CompressionLevel Optimal
    $artifactNames += $zipName

    # Stage matching installer payload & compile native Go Setup installer
    Copy-Item -Force $appExe "$payloadDir\Fyrnox.exe"
    Copy-Item -Force $uninstExe "$payloadDir\Uninstall.exe"
    Copy-Item -Force $wintunSrc "$payloadDir\wintun.dll"

    $setupName = "FYRNOX-v$appVersion-windows-$arch-setup.exe"
    $setupPath = Join-Path $outDist $setupName
    go build -ldflags "-s -w -H windowsgui -X main.AppVersion=$appVersion" -o $setupPath ./cmd/installer
    if ($LASTEXITCODE -ne 0) { throw "go build cmd/installer ($arch) failed" }
    $setupPE = Get-PEMachineHex $setupPath
    if ($setupPE -ne $expectedPE) {
        throw "Installer PE mismatch for ${setupPath}: expected $expectedPE, got $setupPE"
    }
    $artifactNames += $setupName
    Write-Host "  OK: $zipName, $setupName (PE verified: $expectedPE)"
}

# Restore amd64 payload in cmd/installer/payload
Copy-Item -Force "$repoRoot\build\stage-amd64\Fyrnox.exe" "$payloadDir\Fyrnox.exe"
Copy-Item -Force "$repoRoot\build\stage-amd64\Uninstall.exe" "$payloadDir\Uninstall.exe"
Copy-Item -Force "$repoRoot\cmd\fyrnox\wintun_amd64.dll" "$payloadDir\wintun.dll"

# Generate SHA256SUMS.txt covering all 6 release artifacts
Write-Host "`n=== Generating dist/SHA256SUMS.txt ==="
$lines = @()
foreach ($name in $artifactNames) {
    $full = Join-Path $outDist $name
    $hash = (Get-FileHash -Algorithm SHA256 $full).Hash.ToLowerInvariant()
    $line = "$hash  $name"
    $lines += $line
    Write-Host "  $line"
}
$sumsPath = Join-Path $outDist "SHA256SUMS.txt"
[System.IO.File]::WriteAllLines($sumsPath, $lines, (New-Object System.Text.UTF8Encoding($false)))
Write-Host "`n=== All v$appVersion release packages built and verified! ==="
