package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/xjasonlyu/tun2socks/v2/core"
	"github.com/xjasonlyu/tun2socks/v2/core/device"
	"github.com/xjasonlyu/tun2socks/v2/core/device/tun"
	"github.com/xjasonlyu/tun2socks/v2/proxy/socks5"
	"github.com/xjasonlyu/tun2socks/v2/tunnel"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

var (
	tunModeActive      bool
	wintunActive       bool
	tunMu              sync.Mutex
	tunDev             device.Device
	tunStack           *stack.Stack
	remoteServerIPs    []string
	defaultGateway     string
	defaultIfaceIdx    int
	globalRouteManager *RouteManager
	globalWfpManager   *WfpManager

	modDnsapi                 = syscall.NewLazyDLL("dnsapi.dll")
	procDnsFlushResolverCache = modDnsapi.NewProc("DnsFlushResolverCache")
)

// FlushDNSCache flushes the Windows DNS resolver cache via DnsFlushResolverCache
func FlushDNSCache() {
	if procDnsFlushResolverCache.Find() == nil {
		_, _, _ = procDnsFlushResolverCache.Call()
	} else {
		_, _ = runSilentCmdWithTimeout(800*time.Millisecond, "ipconfig", "/flushdns")
	}
	LogInfo("Windows DNS resolver cache flushed successfully")
}

const (
	tunDeviceName = "FyrnoxTun"
	tunIPAddr     = "10.254.1.2"
	tunNetmask    = "255.255.255.0"
	tunGateway    = "10.254.1.2"
	tunMTU        = 1500
)

// newSilentCmdContext creates an exec.Cmd with context configured without visible window
func newSilentCmdContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	return cmd
}

// runSilentCmdWithTimeout executes a command silently with bounded context timeout
func runSilentCmdWithTimeout(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := newSilentCmdContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// newSilentCmd creates an exec.Cmd configured to run without creating a visible console window
func newSilentCmd(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	return cmd
}

// runSilentCmd runs a command silently without showing a console window and returns combined output
func runSilentCmd(name string, args ...string) (string, error) {
	cmd := newSilentCmd(name, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// IsAdmin checks if the current process is running with elevated administrator rights
func IsAdmin() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		return false
	}
	defer windows.FreeSid(sid)

	token := windows.Token(0)
	member, err := token.IsMember(sid)
	if err != nil {
		return false
	}
	return member
}

// IsTunModeActive returns whether TUN mode or full system proxy mode is currently enabled
func IsTunModeActive() bool {
	tunMu.Lock()
	defer tunMu.Unlock()
	return tunModeActive
}

// IsWintunActive returns whether the Layer-3 Wintun network stack is running
func IsWintunActive() bool {
	tunMu.Lock()
	defer tunMu.Unlock()
	return wintunActive
}

// getPhysicalDefaultGateway finds the default gateway and interface index for the physical network
func getPhysicalDefaultGateway() (string, int, error) {
	// 1. Try route print 0.0.0.0 first for fast lookup
	out, err := newSilentCmd("route", "print", "0.0.0.0").CombinedOutput()
	if err == nil {
		lines := strings.Split(string(out), "\n")
		for _, line := range lines {
			fields := strings.Fields(line)
			if len(fields) >= 5 && fields[0] == "0.0.0.0" && fields[1] == "0.0.0.0" {
				gw := fields[2]
				ip := net.ParseIP(gw)
				if ip != nil && !ip.IsLoopback() && !ip.IsUnspecified() && !strings.HasPrefix(gw, "172.18.") {
					// Use powershell to get interface index reliably
					break
				}
			}
		}
	}

	// 2. Query PowerShell Get-NetRoute for precise physical adapter information
	psCmd := `(Get-NetRoute -DestinationPrefix '0.0.0.0/0' | Where-Object { $_.InterfaceAlias -notmatch 'tun|tap|vpn|virtual|fyrnox' -and $_.NextHop -ne '0.0.0.0' } | Sort-Object RouteMetric | Select-Object -First 1 NextHop, InterfaceIndex) | ConvertTo-Json -Compress`
	psOut, psErr := newSilentCmd("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", psCmd).Output()
	if psErr == nil {
		var res struct {
			NextHop        string `json:"NextHop"`
			InterfaceIndex int    `json:"InterfaceIndex"`
		}
		if jsonErr := json.Unmarshal(psOut, &res); jsonErr == nil && res.NextHop != "" {
			return res.NextHop, res.InterfaceIndex, nil
		}
	}

	return "", 0, fmt.Errorf("could not determine default physical gateway")
}

// ensureWintunDLL guarantees that wintun.dll is present in the application directory
// and System32 so that LoadLibraryEx can find it under all execution contexts.
func ensureWintunDLL() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	exeDir := filepath.Dir(exePath)
	targetDll := filepath.Join(exeDir, "wintun.dll")

	// 1. Extract into application directory if missing or size differs
	if fi, err := os.Stat(targetDll); err != nil || fi.Size() != int64(len(embeddedWintunDLL)) {
		if len(embeddedWintunDLL) > 0 {
			if err := os.WriteFile(targetDll, embeddedWintunDLL, 0644); err != nil {
				LogWarn("Could not extract embedded wintun.dll to %s: %v", targetDll, err)
			} else {
				LogInfo("Successfully extracted embedded wintun.dll to application directory (%s, %d bytes)", targetDll, len(embeddedWintunDLL))
			}
		}
	}

	// 2. If running as Administrator, also sync to C:\Windows\System32\wintun.dll
	if IsAdmin() {
		windir := os.Getenv("WINDIR")
		if windir == "" {
			windir = `C:\Windows`
		}
		sys32Dll := filepath.Join(windir, "System32", "wintun.dll")
		if fi, err := os.Stat(sys32Dll); err != nil || fi.Size() != int64(len(embeddedWintunDLL)) {
			if len(embeddedWintunDLL) > 0 {
				if err := os.WriteFile(sys32Dll, embeddedWintunDLL, 0644); err == nil {
					LogInfo("Synchronized wintun.dll into System32: %s", sys32Dll)
				}
			}
		}
	}

	return nil
}

// EnableTunMode sets up Layer-3 Wintun routing without full IPv4 Kill Switch.
func EnableTunMode(socksAddr, httpAddr, remoteHost, remoteIP, ipProtocol string, ipv6Operational bool) error {
	return EnableTunModeWithKillSwitch(socksAddr, httpAddr, remoteHost, remoteIP, ipProtocol, ipv6Operational, false)
}

// GetWfpKillSwitchState reports the active state of the dynamic-session WFP Kill Switch.
func GetWfpKillSwitchState() (active bool, mode string, filterCount int) {
	tunMu.Lock()
	defer tunMu.Unlock()
	if globalWfpManager != nil && globalWfpManager.IsKillSwitchMode() {
		return true, "wfp_dynamic", globalWfpManager.FilterCount()
	}
	return false, "off", 0
}

// DisarmWfpKillSwitch immediately closes any active dynamic-session Kill Switch WFP session.
// If Wintun remains active, IPv6-only leak protection stays untouched unless Kill Switch mode was active.
func DisarmWfpKillSwitch() error {
	tunMu.Lock()
	defer tunMu.Unlock()
	if globalWfpManager == nil || !globalWfpManager.IsKillSwitchMode() {
		return nil
	}
	err := globalWfpManager.Close()
	globalWfpManager = nil
	if err != nil {
		LogWarn("Failed to disengage dynamic WFP Kill Switch: %v", err)
		return err
	}
	LogInfo("Dynamic WFP Kill Switch disengaged cleanly (all session filters purged)")
	return nil
}

// EnableTunModeWithKillSwitch sets up Layer-3 Wintun routing (when Administrator), WinHTTP + user env proxies,
// and optionally engages the fail-safe dynamic-session WFP Kill Switch (FWPM_SESSION_FLAG_DYNAMIC).
func EnableTunModeWithKillSwitch(socksAddr, httpAddr, remoteHost, remoteIP, ipProtocol string, ipv6Operational bool, killSwitch bool) error {
	tunMu.Lock()
	defer tunMu.Unlock()

	LogInfo("Configuring System-Wide Routing (Target Server: %s)...", remoteHost)
	cleanupHostRoutes()
	FlushDNSCache()

	// Ensure wintun.dll is physically present in application directory and System32
	_ = ensureWintunDLL()

	// 1. Always configure WinHTTP system proxy (if elevated or available)
	if httpAddr != "" {
		out, err := newSilentCmd("netsh", "winhttp", "set", "proxy", httpAddr).CombinedOutput()
		if err != nil {
			LogWarn("WinHTTP set proxy notice: %v (%s)", err, stringsTrim(string(out)))
		} else {
			LogInfo("WinHTTP system proxy configured: %s", httpAddr)
		}
	}

	// 2. Configure user environment variables for CLI and development tools
	socksHost, socksPort, _ := net.SplitHostPort(socksAddr)
	if socksHost == "" {
		socksHost = "127.0.0.1"
	}
	if socksPort == "" {
		socksPort = "20808"
	}

	httpHost, httpPort, _ := net.SplitHostPort(httpAddr)
	if httpHost == "" {
		httpHost = "127.0.0.1"
	}
	if httpPort == "" {
		httpPort = "20809"
	}

	socksProxyURL := fmt.Sprintf("socks5://%s:%s", socksHost, socksPort)
	httpProxyURL := fmt.Sprintf("http://%s:%s", httpHost, httpPort)

	// Direct Windows Registry configuration (< 1ms, zero subprocess, zero popup)
	setEnvVarsDirect(socksProxyURL, httpProxyURL)

	// 3. Layer-3 Wintun Routing
	if !IsAdmin() {
		LogWarn("Running as Standard User: Kernel TUN (Wintun) requires Administrator privileges.")
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}

		tunModeActive = false
		wintunActive = false
		return fmt.Errorf("kernel TUN mode requires administrator privileges")
	}

	LogInfo("Administrator privileges confirmed: Initializing Wintun Layer-3 Network Stack...")

	// Find physical gateway to prevent routing loop
	gw, ifaceIdx, err := getPhysicalDefaultGateway()
	if err != nil {
		LogError("Could not determine physical gateway: %v", err)
		cleanupHostRoutes()
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}

		tunModeActive = false
		wintunActive = false
		return fmt.Errorf("could not determine physical gateway: %w", err)
	}
	defaultGateway = gw
	defaultIfaceIdx = ifaceIdx
	LogInfo("Physical Default Gateway identified: %s (Interface Index: %d)", gw, ifaceIdx)

	// Add explicit host routes for the active tunnel server to prevent routing loops
	remoteServerIPs = nil
	addHostRoute := func(ipStr string) {
		if ipStr == "" || ipStr == "127.0.0.1" || strings.HasPrefix(ipStr, "10.") {
			return
		}
		for _, existing := range remoteServerIPs {
			if existing == ipStr {
				return
			}
		}
		remoteServerIPs = append(remoteServerIPs, ipStr)
		args := []string{"add", ipStr, "mask", "255.255.255.255", gw, "metric", "1"}
		if ifaceIdx > 0 {
			args = append(args, "if", strconv.Itoa(ifaceIdx))
		}
		_ = newSilentCmd("route", args...).Run()
		LogInfo("Routing loop prevention route added for %s -> %s", ipStr, gw)
	}

	if remoteIP != "" {
		addHostRoute(remoteIP)
	}
	if remoteHost != "" {
		resolvedIPs, err := net.LookupIP(remoteHost)
		if err == nil {
			for _, ip := range resolvedIPs {
				if ip4 := ip.To4(); ip4 != nil {
					addHostRoute(ip4.String())
				}
			}
		}
	}

	// Create and start tun2socks Wintun adapter
	dev, err := tun.Open(tunDeviceName, tunMTU)
	if err != nil {
		LogError("Failed to create Wintun adapter: %v", err)
		cleanupHostRoutes()
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}

		tunModeActive = false
		wintunActive = false
		return fmt.Errorf("failed to create Wintun adapter: %w", err)
	}
	tunDev = dev

	// Configure SOCKS5 upstream proxy for tun2socks
	s5, err := socks5.New(socksAddr, "", "")
	if err != nil {
		LogError("Failed to initialize SOCKS5 upstream for TUN: %v", err)
		closeDevice(dev)
		tunDev = nil
		cleanupHostRoutes()
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}

		tunModeActive = false
		wintunActive = false
		return fmt.Errorf("failed to initialize SOCKS5 upstream for TUN: %w", err)
	}
	tunnel.T().SetProxy(s5)

	// Create gVisor TCP/IP network stack
	netStack, err := core.CreateStack(&core.Config{
		LinkEndpoint:     dev,
		TransportHandler: tunnel.T(),
	})
	if err != nil {
		LogError("Failed to initialize gVisor netstack: %v", err)
		closeDevice(dev)
		tunDev = nil
		cleanupHostRoutes()
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}

		tunModeActive = false
		wintunActive = false
		return fmt.Errorf("failed to initialize gVisor netstack: %w", err)
	}
	tunStack = netStack

	// Wait for Windows NDIS to register the newly created interface and resolve index
	tunIfIndex := 0
	for i := 0; i < 20; i++ {
		time.Sleep(100 * time.Millisecond)
		if tunIface, err := net.InterfaceByName(tunDeviceName); err == nil {
			tunIfIndex = tunIface.Index
			break
		}
	}

	// Configure IP on Wintun interface with retry loop
	var netshOut []byte
	var netshErr error
	for attempt := 1; attempt <= 3; attempt++ {
		netshOut, netshErr = newSilentCmd("netsh", "interface", "ipv4", "set", "address",
			fmt.Sprintf("name=%s", tunDeviceName),
			"source=static",
			fmt.Sprintf("addr=%s", tunIPAddr),
			fmt.Sprintf("mask=%s", tunNetmask),
			"gateway=none",
		).CombinedOutput()
		if netshErr == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if netshErr != nil {
		LogWarn("netsh set address notice: %v (%s)", netshErr, stringsTrim(string(netshOut)))
	}

	_ = newSilentCmd("netsh", "interface", "ipv4", "set", "dnsservers",
		fmt.Sprintf("name=%s", tunDeviceName),
		"source=static",
		"address=1.1.1.1",
		"register=none",
		"validate=no",
	).Run()

	_ = newSilentCmd("netsh", "interface", "ipv4", "add", "dnsservers",
		fmt.Sprintf("name=%s", tunDeviceName),
		"address=8.8.8.8",
		"index=2",
		"validate=no",
	).Run()

	_ = newSilentCmd("netsh", "interface", "ipv4", "set", "interface",
		fmt.Sprintf("name=%s", tunDeviceName),
		"metric=1",
	).Run()

	// 1. Arm kernel-level WFP filtering FIRST so traffic is sealed before full-tunnel routes are applied.
	// Kill Switch uses ONLY FWPM_SESSION_FLAG_DYNAMIC (auto-purged on crash/exit).
	wfp := NewWfpManager()
	var outerIP net.IP
	if remoteIP != "" {
		outerIP = net.ParseIP(remoteIP)
	}
	if canEnableKillSwitch(killSwitch, true) {
		if err := wfp.EnableFullKillSwitch(uint32(tunIfIndex), outerIP, 2499, true); err != nil {
			LogError("Dynamic WFP Kill Switch failed to initialize: %v (no persistent netsh fallback used)", err)
			_ = wfp.Close()
		} else {
			globalWfpManager = wfp
			LogInfo("WFP dynamic Kill Switch active (Tun IF: %d, Filters: %d)", tunIfIndex, wfp.FilterCount())
		}
	} else {
		var outerIPv6 net.IP
		if outerIP != nil && outerIP.To4() == nil {
			outerIPv6 = outerIP
		}
		if err := wfp.EnableIPv6LeakProtection(uint32(tunIfIndex), outerIPv6, 2499); err != nil {
			LogWarn("WFP IPv6 leak prevention initialization notice: %v (relying on kernel blackhole routes)", err)
		} else {
			globalWfpManager = wfp
			LogInfo("WFP IPv6 leak prevention active (Kernel Dynamic Session, Tun IF: %d, Filters: %d)", tunIfIndex, wfp.FilterCount())
		}
	}

	// 2. Instantiate scoped RouteManager to track and verify every injected route
	rm := NewRouteManager(tunIfIndex)

	// Add split default routes (0.0.0.0/1 and 128.0.0.0/1) to redirect all IPv4 traffic into TUN
	if err := rm.AddRouteIPv4("0.0.0.0", "128.0.0.0", tunIPAddr, 1); err != nil {
		_ = rm.Rollback()
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}
		cleanupHostRoutes()
		closeDevice(dev)
		tunDev = nil
		return fmt.Errorf("failed to add IPv4 split route 0.0.0.0/1: %w", err)
	}
	if err := rm.AddRouteIPv4("128.0.0.0", "128.0.0.0", tunIPAddr, 1); err != nil {
		_ = rm.Rollback()
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}
		cleanupHostRoutes()
		closeDevice(dev)
		tunDev = nil
		return fmt.Errorf("failed to add IPv4 split route 128.0.0.0/1: %w", err)
	}

	// IPv6 leak protection: enforce verified routes regardless of dual or ipv4 mode
	if ipv6Operational {
		LogInfo("IPv6 data-plane operational: routing IPv6 through Wintun tunnel...")
		if err := rm.AddRouteIPv6("::/1", 1); err != nil {
			_ = rm.Rollback()
			if globalWfpManager != nil {
				_ = globalWfpManager.Close()
				globalWfpManager = nil
			}
			cleanupHostRoutes()
			closeDevice(dev)
			tunDev = nil
			return fmt.Errorf("failed to route IPv6 ::/1 to tunnel: %w", err)
		}
		if err := rm.AddRouteIPv6("8000::/1", 1); err != nil {
			_ = rm.Rollback()
			if globalWfpManager != nil {
				_ = globalWfpManager.Close()
				globalWfpManager = nil
			}
			cleanupHostRoutes()
			closeDevice(dev)
			tunDev = nil
			return fmt.Errorf("failed to route IPv6 8000::/1 to tunnel: %w", err)
		}
	} else {
		LogInfo("IPv6 data-plane is unavailable/unverified; enforcing verified IPv6 blackhole leak protection...")
		if err := rm.AddRouteIPv6("::/1", 1); err != nil {
			_ = rm.Rollback()
			if globalWfpManager != nil {
				_ = globalWfpManager.Close()
				globalWfpManager = nil
			}
			cleanupHostRoutes()
			closeDevice(dev)
			tunDev = nil
			return fmt.Errorf("failed to install IPv6 blackhole route ::/1: %w", err)
		}
		if err := rm.AddRouteIPv6("8000::/1", 1); err != nil {
			_ = rm.Rollback()
			if globalWfpManager != nil {
				_ = globalWfpManager.Close()
				globalWfpManager = nil
			}
			cleanupHostRoutes()
			closeDevice(dev)
			tunDev = nil
			return fmt.Errorf("failed to install IPv6 blackhole route 8000::/1: %w", err)
		}
	}

	// Verify route presence in kernel routing table before declaring protection active
	ok1, _ := rm.VerifyRouteExists("::/1", 6)
	ok2, _ := rm.VerifyRouteExists("8000::/1", 6)
	if !ok1 || !ok2 {
		_ = rm.Rollback()
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}
		cleanupHostRoutes()
		closeDevice(dev)
		tunDev = nil
		return errors.New("IPv6 leak protection routes failed kernel table verification")
	}

	globalRouteManager = rm
	wintunActive = true
	tunModeActive = true
	FlushDNSCache()
	LogInfo("Wintun Layer-3 routing successfully activated with verified IPv6 protection (%s, IP: %s, IF: %d)", tunDeviceName, tunIPAddr, tunIfIndex)
	return nil
}

// cleanupHostRoutes removes any explicit host routes added for remote server IPs
func cleanupHostRoutes() {
	for _, ip := range remoteServerIPs {
		_, _ = runSilentCmdWithTimeout(1500*time.Millisecond, "route", "delete", ip, "mask", "255.255.255.255")
	}
	remoteServerIPs = nil
}

// DisableTunMode restores routing table, tears down Wintun adapter, and cleans proxies
func DisableTunMode() error {
	tunMu.Lock()
	defer tunMu.Unlock()

	if !tunModeActive && !wintunActive {
		return nil
	}

	LogInfo("Deactivating TUN Mode and restoring system networking...")

	// 1. Tear down Wintun routing and network stack if active
	if wintunActive {
		// 1a. Purge WFP IPv6 leak prevention dynamic filters
		if globalWfpManager != nil {
			_ = globalWfpManager.Close()
			globalWfpManager = nil
		}

		// 1b. Close Wintun device FIRST so netstack packet loops terminate immediately!
		if tunDev != nil {
			closeDevice(tunDev)
			tunDev = nil
		}

		if globalRouteManager != nil {
			_ = globalRouteManager.Rollback()
			globalRouteManager = nil
		} else {
			// Fallback cleanup if RouteManager was nil
			_, _ = runSilentCmdWithTimeout(500*time.Millisecond, "route", "delete", "0.0.0.0", "mask", "128.0.0.0")
			_, _ = runSilentCmdWithTimeout(500*time.Millisecond, "route", "delete", "128.0.0.0", "mask", "128.0.0.0")
			_, _ = runSilentCmdWithTimeout(500*time.Millisecond, "netsh", "interface", "ipv6", "delete", "route", "::/1", "store=active")
			_, _ = runSilentCmdWithTimeout(500*time.Millisecond, "netsh", "interface", "ipv6", "delete", "route", "8000::/1", "store=active")
		}
		cleanupHostRoutes()

		// 1b. Tear down gVisor netstack with bounded timeout
		if tunStack != nil {
			st := tunStack
			tunStack = nil
			st.Close()
			done := make(chan struct{})
			go func() {
				st.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(200 * time.Millisecond):
				LogWarn("Netstack wait timed out during teardown (continuing cleanly)")
			}
		}

		wintunActive = false
		LogInfo("Wintun Layer-3 adapter removed and routing table restored")
	}

	// 2. Reset WinHTTP system proxy with bounded timeout
	_, _ = runSilentCmdWithTimeout(500*time.Millisecond, "netsh", "winhttp", "reset", "proxy")

	// 3. Remove user-level environment variables via direct Windows Registry (< 1ms)
	clearEnvVarsDirect()

	FlushDNSCache()

	if globalWfpManager != nil {
		_ = globalWfpManager.Close()
		globalWfpManager = nil
	}

	tunModeActive = false
	LogInfo("System routing and proxies completely restored")
	return nil
}

// VerifyTunCleanup verifies that FYRNOX-owned IPv4 and IPv6 TUN routes have been removed cleanly.
func VerifyTunCleanup() bool {
	res, err := RecoverOrphanedTunRoutes()
	if res.Removed > 0 {
		LogWarn("Detected and cleaned %d lingering FYRNOX TUN route(s) after disconnect", res.Removed)
		return false
	}
	if len(res.Unresolved) > 0 {
		LogWarn("Left %d unresolved non-FYRNOX split route(s) untouched: %v", len(res.Unresolved), res.Unresolved)
	}
	if err != nil {
		LogWarn("TUN cleanup verification encountered errors: %v", err)
		return false
	}
	return true
}

func setEnvVarsDirect(socksURL, httpURL string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.SET_VALUE)
	if err == nil {
		defer k.Close()
		_ = k.SetStringValue("ALL_PROXY", socksURL)
		_ = k.SetStringValue("HTTP_PROXY", httpURL)
		_ = k.SetStringValue("HTTPS_PROXY", httpURL)
		notifyEnvChange()
	}
}

func clearEnvVarsDirect() {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.SET_VALUE)
	if err == nil {
		defer k.Close()
		_ = k.DeleteValue("ALL_PROXY")
		_ = k.DeleteValue("HTTP_PROXY")
		_ = k.DeleteValue("HTTPS_PROXY")
		notifyEnvChange()
	}
}

func notifyEnvChange() {
	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	_, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		0xffff, // HWND_BROADCAST
		0x001A, // WM_SETTINGCHANGE
		0,
		uintptr(unsafe.Pointer(envPtr)),
		2,   // SMTO_ABORTIFHUNG
		100, // 100ms timeout
		0,
	)
}

var ErrUACCancelled = errors.New("UAC elevation prompt was cancelled by user")

func isUACCancelled(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, windows.ERROR_CANCELLED) || errors.Is(err, ErrUACCancelled) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "canceled") || strings.Contains(msg, "cancelled")
}

func buildElevationArgs(serverHostname, mode string) string {
	args := "-elevated"
	if serverHostname != "" {
		args += " -server " + serverHostname
	}
	if mode != "" {
		args += " -mode " + mode
	}
	return args
}

// RestartAsAdminWithParams restarts the Fyrnox process with Administrator UAC prompt passing server and mode
func RestartAsAdminWithParams(serverHostname, mode string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	path, _ := syscall.UTF16PtrFromString(exe)
	argsStr := buildElevationArgs(serverHostname, mode)
	argsPtr, _ := syscall.UTF16PtrFromString(argsStr)

	err = windows.ShellExecute(0, verb, path, argsPtr, nil, windows.SW_SHOWNORMAL)
	if err != nil {
		if isUACCancelled(err) {
			return ErrUACCancelled
		}
		return err
	}
	return nil
}

// RestartAsAdmin restarts the Fyrnox process with Administrator UAC prompt
func RestartAsAdmin() error {
	return RestartAsAdminWithParams("", "tun")
}

func stringsTrim(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\r' || s[len(s)-1] == '\n' || s[len(s)-1] == ' ') {
		s = s[:len(s)-1]
	}
	return s
}

func closeDevice(d any) {
	if d == nil {
		return
	}
	if closer, ok := d.(interface{ Close() }); ok {
		closer.Close()
	} else if closer, ok := d.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
}
