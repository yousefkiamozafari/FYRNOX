$scriptDir = $PSScriptRoot
if (-not $scriptDir) { $scriptDir = (Get-Location).Path }
$body = Get-Content -Raw -Encoding UTF8 (Join-Path $scriptDir "bilingual_issue_report.md")
& (Join-Path $scriptDir "publish_github_issue.ps1") -Title "[Feature] Implement Firefox-Compatible TLS Control Plane (uTLS), Unified Transport Factory & 4-Cell A/B Matrix Diagnostic" -BodyMarkdown $body
