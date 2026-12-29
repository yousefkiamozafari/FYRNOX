package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"

	vpnclient "firefox-vpn-client"
)

//go:embed payload/Fyrnox.exe
var fyrnoxExe []byte

//go:embed payload/Uninstall.exe
var uninstallExe []byte

//go:embed payload/icon.ico
var iconIco []byte

//go:embed payload/README.md
var readmeMd []byte

//go:embed payload/wintun.dll
var wintunDll []byte

var (
	user32     = syscall.NewLazyDLL("user32.dll")
	procMsgBox = user32.NewProc("MessageBoxW")
)

const (
	mbOK           = 0x00000000
	mbYesNo        = 0x00000004
	mbRetryCancel  = 0x00000005
	mbIconQuestion = 0x00000020
	mbIconWarning  = 0x00000030
	mbIconInfo     = 0x00000040
	idYes          = 6
	idRetry        = 4
)

func showMsg(title, msg string, uType uint) int {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(msg)
	ret, _, _ := procMsgBox.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), uintptr(uType))
	return int(ret)
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func isWebView2Installed() bool {
	for _, view := range []uint32{registry.WOW64_32KEY, registry.WOW64_64KEY} {
		for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			for _, sub := range []string{
				`SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`,
				`SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`,
			} {
				k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE|view)
				if err != nil {
					continue
				}
				pv, _, err := k.GetStringValue("pv")
				_ = k.Close()
				if err == nil && pv != "" && pv != "0.0.0.0" {
					return true
				}
			}
		}
	}
	return false
}

func createShortcut(targetExe, shortcutPath, iconPath, workDir string) error {
	script := fmt.Sprintf(`$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut(%s); $s.TargetPath = %s; $s.WorkingDirectory = %s; $s.IconLocation = %s; $s.Save()`,
		psQuote(shortcutPath), psQuote(targetExe), psQuote(workDir), psQuote(iconPath))
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run()
}

var AppVersion = vpnclient.Version

func main() {
	silent := flag.Bool("silent", false, "Run silent installation")
	flag.BoolVar(silent, "s", false, "Run silent installation")
	flag.Parse()

	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		home, _ := os.UserHomeDir()
		localAppData = filepath.Join(home, "AppData", "Local")
	}
	installDir := filepath.Join(localAppData, "Programs", "Fyrnox")

	targetExe := filepath.Join(installDir, "Fyrnox.exe")
	targetUninstaller := filepath.Join(installDir, "Uninstall.exe")
	targetIcon := filepath.Join(installDir, "icon.ico")
	targetReadme := filepath.Join(installDir, "README.md")
	targetWintun := filepath.Join(installDir, "wintun.dll")
	isUpgrade := fileExists(targetExe)

	if !*silent {
		welcomeText := fmt.Sprintf("Welcome to Fyrnox for Windows v%s Setup!\n"+
			"Fast, Subscription-Free Firefox VPN Client\n"+
			"Powered by Yousef Kiamozafari\n"+
			"GitHub: https://github.com/yousefkiamozafari\n\n"+
			"Installation Directory:\n%s\n\n"+
			"Would you like to continue with the installation?\n\n"+
			"به برنامه نصب Fyrnox خوش آمدید! آیا مایل به شروع نصب هستید؟", AppVersion, installDir)
		if isUpgrade {
			welcomeText = fmt.Sprintf("Upgrade Fyrnox to v%s?\n\n"+
				"An existing installation was detected at:\n%s\n\n"+
				"Fyrnox will upgrade in place — no uninstall is required.\n"+
				"Your settings, login session, favorites, and usage history will be preserved.\n\n"+
				"نسخه قبلی Fyrnox شناسایی شد. ارتقا بدون نیاز به حذف انجام می‌شود و تمام تنظیمات، نشست و تاریخچه شما حفظ خواهد شد. ادامه می‌دهید؟", AppVersion, installDir)
		}
		resp := showMsg(fmt.Sprintf("Fyrnox Setup v%s", AppVersion), welcomeText, mbYesNo|mbIconQuestion)
		if resp != idYes {
			os.Exit(0)
		}
	}

	// 1. Gracefully request any running Fyrnox instance to shut down (never force-kill).
	// Wait until target binaries are unlocked; if an older version is still open, prompt Retry/Cancel.
	lockTargets := []string{targetExe, targetUninstaller, targetWintun}
	for {
		err := waitForUpgradeUnlock(
			lockTargets,
			func() bool { return signalGracefulShutdown(gracefulShutdownEventName) },
			anyFileLocked,
			gracefulWaitTimeout,
			gracefulPollInterval,
		)
		if err == nil {
			break
		}
		if *silent {
			os.Exit(2)
		}
		retryMsg := "Fyrnox is currently running and holding installation files open.\n\n" +
			"To protect your Windows proxy and network routes, Setup will not force-close it.\n" +
			"Please exit Fyrnox from the app window or System Tray icon, then click Retry.\n\n" +
			"برنامه Fyrnox هنوز در حال اجرا است. برای جلوگیری از اختلال در پروکسی و شبکه، نصب آن را به‌زور نمی‌بندد. لطفاً برنامه را از پنجره یا سینی سیستم ببندید و Retry را بزنید."
		if showMsg(fmt.Sprintf("Fyrnox Setup v%s", AppVersion), retryMsg, mbRetryCancel|mbIconWarning) != idRetry {
			os.Exit(0)
		}
	}

	// 2. Create install directory
	if err := os.MkdirAll(installDir, 0755); err != nil {
		if !*silent {
			showMsg("Setup Error", fmt.Sprintf("Failed to create installation directory: %v", err), mbOK)
		}
		os.Exit(1)
	}

	// 3. Stage all files to sibling temp files and swap into place only after all writes succeed.
	if err := stageAndReplaceFiles([]payloadFile{
		{targetExe, fyrnoxExe, 0755},
		{targetUninstaller, uninstallExe, 0755},
		{targetIcon, iconIco, 0644},
		{targetReadme, readmeMd, 0644},
		{targetWintun, wintunDll, 0644},
	}); err != nil {
		if !*silent {
			showMsg("Setup Error", fmt.Sprintf("Failed to install files: %v", err), mbOK)
		}
		os.Exit(1)
	}

	// 3b. Preserve existing Start with Windows Run entry (update exe path if needed).
	syncExistingAutoStart(targetExe)

	// 4. Create Desktop Shortcut
	home, _ := os.UserHomeDir()
	if home != "" {
		desktopPath := filepath.Join(home, "Desktop", "Fyrnox.lnk")
		_ = createShortcut(targetExe, desktopPath, targetIcon, installDir)

		oneDriveDesktop := filepath.Join(home, "OneDrive", "Desktop")
		if _, err := os.Stat(oneDriveDesktop); err == nil {
			_ = createShortcut(targetExe, filepath.Join(oneDriveDesktop, "Fyrnox.lnk"), targetIcon, installDir)
		}
	}

	// 5. Create Start Menu Shortcut & folder
	appData := os.Getenv("APPDATA")
	if appData != "" {
		startMenuDir := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Fyrnox")
		_ = os.MkdirAll(startMenuDir, 0755)
		_ = createShortcut(targetExe, filepath.Join(startMenuDir, "Fyrnox.lnk"), targetIcon, installDir)
		_ = createShortcut(targetUninstaller, filepath.Join(startMenuDir, "Uninstall Fyrnox.lnk"), targetIcon, installDir)
	}

	// 6. Register in Windows Add/Remove Programs (stable key prevents duplicate entries on upgrade)
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallRegKeyPath, registry.SET_VALUE); err == nil {
		_ = k.SetStringValue("DisplayName", "Fyrnox")
		_ = k.SetStringValue("DisplayVersion", AppVersion)
		_ = k.SetStringValue("Publisher", "Powered by Yousef Kiamozafari")
		_ = k.SetStringValue("DisplayIcon", targetIcon)
		_ = k.SetStringValue("UninstallString", fmt.Sprintf("\"%s\"", targetUninstaller))
		_ = k.SetStringValue("InstallLocation", installDir)
		_ = k.SetStringValue("URLInfoAbout", "https://github.com/yousefkiamozafari")
		_ = k.SetDWordValue("NoModify", 1)
		_ = k.SetDWordValue("NoRepair", 1)
		_ = k.SetDWordValue("EstimatedSize", uint32(len(fyrnoxExe)+len(uninstallExe)+len(wintunDll))/1024)
		_ = k.Close()
	}

	if !*silent {
		wv2Note := ""
		if !isWebView2Installed() {
			wv2Note = "\n\nNote: Microsoft Edge WebView2 Runtime was not detected. Install it from Microsoft if the desktop UI opens in your browser."
		}
		launchResp := showMsg("Fyrnox Setup Complete",
			fmt.Sprintf("Fyrnox v%s has been installed successfully!\n\n"+
				"Shortcuts have been created on your Desktop and Start Menu.%s\n\n"+
				"Would you like to launch Fyrnox now?\n\n"+
				"برنامه با موفقیت نصب شد! آیا مایلید اکنون Fyrnox اجرا شود؟", AppVersion, wv2Note),
			mbYesNo|mbIconInfo)

		if launchResp == idYes {
			launchCmd := exec.Command(targetExe)
			launchCmd.Dir = installDir
			_ = launchCmd.Start()
		}
	}
}
