package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	vpnclient "firefox-vpn-client"
	"golang.org/x/net/proxy"
)

type VpnState string

const (
	StateDisconnected  VpnState = "disconnected"
	StateConnecting    VpnState = "connecting"
	StateConnected     VpnState = "connected"
	StateDisconnecting VpnState = "disconnecting"
	StateReconnecting  VpnState = "reconnecting"
	StateError         VpnState = "error"
)

type ServerLocation struct {
	Hostname        string `json:"hostname"`
	CountryName     string `json:"country_name"`
	CountryCode     string `json:"country_code"`
	CityName        string `json:"city_name"`
	CityCode        string `json:"city_code"`
	Port            int    `json:"port"`
	PingMs          int    `json:"ping_ms"`
	DnsMs           int    `json:"dns_ms,omitempty"`
	TcpMs           int    `json:"tcp_ms,omitempty"`
	TlsMs           int    `json:"tls_ms,omitempty"`
	IsAnycast       bool   `json:"is_anycast"`
	IsRecommended   bool   `json:"is_recommended"`
	RecommendReason string `json:"recommend_reason,omitempty"`
}

type UserQuotaInfo struct {
	Subscribed      bool    `json:"subscribed"`
	UID             int64   `json:"uid"`
	IsAuthoritative bool    `json:"is_authoritative"`
	Source          string  `json:"source"`
	MaxBytes        string  `json:"max_bytes"`
	MaxBytesNum     int64   `json:"max_bytes_num"`
	QuotaLeft       string  `json:"quota_left"`
	QuotaLeftNum    int64   `json:"quota_left_num"`
	QuotaUsed       string  `json:"quota_used"`
	QuotaUsedNum    int64   `json:"quota_used_num"`
	QuotaReset      string  `json:"quota_reset"`
	QuotaPercent    float64 `json:"quota_percent"`
}

type VpnSettings struct {
	SocksPort          int      `json:"socks_port"`
	HttpPort           int      `json:"http_port"`
	UseSystemProxy     bool     `json:"use_system_proxy"`
	EnableTunMode      bool     `json:"enable_tun_mode"`
	UseH3              bool     `json:"use_h3"`
	AutoConnect        bool     `json:"auto_connect"`
	SelectedServer     string   `json:"selected_server"`
	ApiProxy           string   `json:"api_proxy"`
	TlsFragmentation   bool     `json:"tls_fragmentation"`
	BypassRules        string   `json:"bypass_rules"`
	SplitTunnelEnabled bool     `json:"split_tunnel_enabled"`
	SplitTunnelMode    string   `json:"split_tunnel_mode"` // "bypass" or "proxy_only"
	SplitTunnelApps    []string `json:"split_tunnel_apps"`
	DirectIranTraffic  bool     `json:"direct_iran_traffic"`
	GamingMode         bool     `json:"gaming_mode"`
	IPProtocol         string   `json:"ip_protocol"` // "dual", "ipv4", "ipv6"
	KillSwitch         bool     `json:"kill_switch"`
	AutoReconnect      bool     `json:"auto_reconnect"`
	Theme              string   `json:"theme"`
	MinimizeToTray     bool     `json:"minimize_to_tray"`
	StartWithWindows   bool     `json:"start_with_windows"`
	AutoCheckUpdates   *bool    `json:"auto_check_updates"`
	FavoriteServers    []string `json:"favorite_servers"`
	RecentServers      []string `json:"recent_servers"`
}

// canEnableKillSwitch enforces that Kill Switch is strictly opt-in and restricted to Wintun TUN mode only.
func canEnableKillSwitch(killSwitchSetting, tunMode bool) bool {
	return killSwitchSetting && tunMode
}

type VpnStatus struct {
	Version               string          `json:"version"`
	State                 VpnState        `json:"state"`
	ConnectStep           string          `json:"connect_step,omitempty"`
	ErrorMessage          string          `json:"error_message,omitempty"`
	Server                *ServerLocation `json:"server,omitempty"`
	Recommended           *ServerLocation `json:"recommended_server,omitempty"`
	CurrentIP             string          `json:"current_ip"`
	CurrentCountry        string          `json:"current_country"`
	IsVPNIP               bool            `json:"is_vpn_ip"`
	ExitIP                string          `json:"exit_ip,omitempty"`
	ExitCountry           string          `json:"exit_country,omitempty"`
	ExitCity              string          `json:"exit_city,omitempty"`
	ExitISP               string          `json:"exit_isp,omitempty"`
	ExitStatus            string          `json:"exit_status"`
	ExitVerifiedAt        string          `json:"exit_verified_at,omitempty"`
	ExitLatency           int64           `json:"exit_latency,omitempty"`
	IsLoggedIn            bool            `json:"is_logged_in"`
	UserEmail             string          `json:"user_email,omitempty"`
	Traffic               TrafficStats    `json:"traffic"`
	Quota                 *UserQuotaInfo  `json:"quota,omitempty"`
	Settings              VpnSettings     `json:"settings"`
	IsAdmin               bool            `json:"is_admin"`
	TunActive             bool            `json:"tun_active"`
	WintunActive          bool            `json:"wintun_active"`
	GamingStats           GamingStats     `json:"gaming_stats"`
	SplitTunnelEnabled    bool            `json:"split_tunnel_enabled"`
	IPProtocol            string          `json:"ip_protocol"`
	LocalIPv4Available    bool            `json:"local_ipv4_available"`
	LocalIPv6Available    bool            `json:"local_ipv6_available"`
	TransportProtocol     string          `json:"transport_protocol,omitempty"`
	ExitAddressFamily     string          `json:"exit_address_family,omitempty"`
	FallbackActive        bool            `json:"fallback_active"`
	FallbackState         string          `json:"fallback_state,omitempty"`
	KillSwitchActive      bool            `json:"kill_switch_active"`
	KillSwitchMode        string          `json:"kill_switch_mode"`
	KillSwitchFilterCount int             `json:"kill_switch_filter_count"`
	IPv6Operational       bool            `json:"ipv6_operational"`
}

type VpnEngine struct {
	mu              sync.RWMutex
	state           VpnState
	connectStep     string
	errorMsg        string
	settings        VpnSettings
	servers         []ServerLocation
	selected        *ServerLocation
	auth            *runtimeAuth
	userEmail       string
	quota           *UserQuotaInfo
	exitResult      *ExitProbeResult
	ipv6Operational bool

	currentIP      string
	currentCountry string
	lastIPFetch    time.Time
	ipFetchMu      sync.Mutex

	meter          *TrafficMeter
	monthlyTracker *MonthlyQuotaTracker
	usageHistory   *UsageHistoryStore
	exitVerifier   *ExitVerifier
	controller     *proxyController
	socksServer    *SocksProxyServer
	httpServer     *HttpProxyServer

	activeSessionStart time.Time
	activeSessionHost  string
	activeSessionName  string
	activeSessionCC    string
	activeSessionMode  string
	lastFlushedDown    int64
	lastFlushedUp      int64

	guardian            string
	pendingSessionToken string

	signInMu         sync.Mutex
	signInProxy      *vpnclient.SignInProxy
	browserSignInMgr *vpnclient.BrowserSignInManager

	connectCancel context.CancelFunc
	connectID     int64
	cachedPass    *vpnclient.ProxyPassInfo
	fastestMu     sync.Mutex
	fastestActive bool

	// Testing and dependency injection hooks (unexported; nil in production)
	proxyPassFn            func(ctx context.Context) (*vpnclient.ProxyPassInfo, error)
	proxyControllerFactory func(guardian string, proxyURL *url.URL, timeout time.Duration, auth *runtimeAuth, pass *vpnclient.ProxyPassInfo, useH3 bool, apiProxy string, tlsFrag bool, ipProtocol string) (*proxyController, error)
	verifyExitFn           func(opener tunnelOpener, timeout time.Duration) (ExitProbeResult, error)
	fetchProxyPassFn       func(ctx context.Context, endpoint, accessToken string) (*vpnclient.ProxyPassInfo, error)
	activateGuardianFn     func(ctx context.Context, endpoint, accessToken string) (*vpnclient.Entitlement, error)
	refreshTokenFn         func(ctx context.Context, force bool) (*vpnclient.TokenResponse, error)
}

func checkLocalIPFamilies() (hasV4 bool, hasV6 bool) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return true, false
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if strings.Contains(name, "tun") || strings.Contains(name, "tap") || strings.Contains(name, "fyrnox") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil {
				hasV4 = true
			} else if ip.To16() != nil {
				hasV6 = true
			}
		}
	}
	return hasV4, hasV6
}

func NewVpnEngine() *VpnEngine {
	meter := NewTrafficMeter()
	monthlyTracker := NewMonthlyQuotaTracker("")
	usageHistory := NewUsageHistoryStore("")
	exitVerifier := newExitVerifier(nil, defaultExitGeoTimeout)
	settings := loadSettings()
	used, left, resetDate, pct := monthlyTracker.GetMonthlyUsage()

	engine := &VpnEngine{
		state:          StateDisconnected,
		guardian:       vpnclient.GuardianEndpointDefault,
		meter:          meter,
		monthlyTracker: monthlyTracker,
		usageHistory:   usageHistory,
		exitVerifier:   exitVerifier,
		settings:       settings,
		quota: &UserQuotaInfo{
			Subscribed:      false,
			IsAuthoritative: false,
			Source:          "Estimated local usage (may differ from Firefox account)",
			MaxBytes:        "50.0 GB",
			MaxBytesNum:     MonthlyQuotaAllowanceBytes,
			QuotaLeft:       FormatBytes(left),
			QuotaLeftNum:    left,
			QuotaUsed:       FormatBytes(used),
			QuotaUsedNum:    used,
			QuotaReset:      resetDate,
			QuotaPercent:    pct,
		},
	}

	defaultServers := []ServerLocation{
		{Hostname: "us.m1.fastly-masque.net", CountryName: "United States", CountryCode: "US", CityName: "Anycast Edge", CityCode: "US", Port: 2499, PingMs: -1, IsAnycast: true},
		{Hostname: "p.m1.fastly-masque.net", CountryName: "CatchAll Anycast", CountryCode: "US", CityName: "Global Anycast", CityCode: "Q30", Port: 2499, PingMs: -1, IsAnycast: true},
		{Hostname: "muc139.m1.fastly-masque.net", CountryName: "Germany", CountryCode: "DE", CityName: "Munich", CityCode: "MUC", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "eglc860.m1.fastly-masque.net", CountryName: "United Kingdom", CountryCode: "GB", CityName: "London", CityCode: "EGLC", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "lfpb115.m1.fastly-masque.net", CountryName: "France", CountryCode: "FR", CityName: "Paris", CityCode: "LFPB", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "ehrd229.m1.fastly-masque.net", CountryName: "Netherlands", CountryCode: "NL", CityName: "Rotterdam", CityCode: "EHRD", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "ca.m1.fastly-masque.net", CountryName: "Canada", CountryCode: "CA", CityName: "Toronto", CityCode: "CA", Port: 2499, PingMs: -1, IsAnycast: true},
		{Hostname: "rjtf770.m1.fastly-masque.net", CountryName: "Japan", CountryCode: "JP", CityName: "Tokyo", CityCode: "RJTF", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "wsat188.m1.fastly-masque.net", CountryName: "Singapore", CountryCode: "SG", CityName: "Singapore", CityCode: "WSAT", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "ysbk106.m1.fastly-masque.net", CountryName: "Australia", CountryCode: "AU", CityName: "Sydney", CityCode: "YSBK", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "essb127.m1.fastly-masque.net", CountryName: "Sweden", CountryCode: "SE", CityName: "Stockholm", CityCode: "ESSB", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "hel141.m1.fastly-masque.net", CountryName: "Finland", CountryCode: "FI", CityName: "Helsinki", CityCode: "HEL", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "osl65.m1.fastly-masque.net", CountryName: "Norway", CountryCode: "NO", CityName: "Oslo", CityCode: "OSL", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "cph232.m1.fastly-masque.net", CountryName: "Denmark", CountryCode: "DK", CityName: "Copenhagen", CityCode: "CPH", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "dub43.m1.fastly-masque.net", CountryName: "Ireland", CountryCode: "IE", CityName: "Dublin", CityCode: "DUB", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "mxp69.m1.fastly-masque.net", CountryName: "Italy", CountryCode: "IT", CityName: "Milan", CityCode: "MXP", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "leto235.m1.fastly-masque.net", CountryName: "Spain", CountryCode: "ES", CityName: "Madrid", CityCode: "LETO", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "vie63.m1.fastly-masque.net", CountryName: "Austria", CountryCode: "AT", CityName: "Vienna", CityCode: "VIE", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "bru148.m1.fastly-masque.net", CountryName: "Belgium", CountryCode: "BE", CityName: "Brussels", CityCode: "BRU", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "lis149.m1.fastly-masque.net", CountryName: "Portugal", CountryCode: "PT", CityName: "Lisbon", CityCode: "LIS", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "faor73.m1.fastly-masque.net", CountryName: "South Africa", CountryCode: "ZA", CityName: "Johannesburg", CityCode: "FAOR", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "spjc128.m1.fastly-masque.net", CountryName: "Peru", CountryCode: "PE", CityName: "Lima", CityCode: "SPJC", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "sbsp209.m1.fastly-masque.net", CountryName: "Brazil", CountryCode: "BR", CityName: "Sao Paulo", CityCode: "SBSP", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "icn145.m1.fastly-masque.net", CountryName: "Korea", CountryCode: "KR", CityName: "Seoul", CityCode: "ICN", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "acc96.m1.fastly-masque.net", CountryName: "Ghana", CountryCode: "GH", CityName: "Accra", CityCode: "ACC", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "eze223.m1.fastly-masque.net", CountryName: "Argentina", CountryCode: "AR", CityName: "Buenos Aires", CityCode: "EZE", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "mnl215.m1.fastly-masque.net", CountryName: "Philippines", CountryCode: "PH", CityName: "Manila", CityCode: "MNL", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "akl103.m1.fastly-masque.net", CountryName: "New Zealand", CountryCode: "NZ", CityName: "Auckland", CityCode: "AKL", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "scl222.m1.fastly-masque.net", CountryName: "Chile", CountryCode: "CL", CityName: "Santiago", CityCode: "SCL", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "kul98.m1.fastly-masque.net", CountryName: "Malaysia", CountryCode: "MY", CityName: "Kuala Lumpur", CityCode: "KUL", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "mmqt107.m1.fastly-masque.net", CountryName: "Mexico", CountryCode: "MX", CityName: "Queretaro", CityCode: "MMQT", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "skbo234.m1.fastly-masque.net", CountryName: "Colombia", CountryCode: "CO", CityName: "Bogota", CityCode: "SKBO", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "bkk228.m1.fastly-masque.net", CountryName: "Thailand", CountryCode: "TH", CityName: "Bangkok", CityCode: "BKK", Port: 2499, PingMs: -1, IsAnycast: false},
		{Hostname: "sof151.m1.fastly-masque.net", CountryName: "Bulgaria", CountryCode: "BG", CityName: "Sofia", CityCode: "SOF", Port: 2499, PingMs: -1, IsAnycast: false},
	}

	cached := loadCachedServers()
	if len(cached) > 0 {
		engine.servers = cached
	} else {
		engine.servers = defaultServers
	}
	engine.selected = &engine.servers[0]
	if settings.SelectedServer != "" {
		for i := range engine.servers {
			if engine.servers[i].Hostname == settings.SelectedServer {
				engine.selected = &engine.servers[i]
				break
			}
		}
	}

	// Configure control-plane transport from saved settings (Windows Direct mode uses native WinHTTP).
	_ = configureAPIProxy(settings.ApiProxy, settings.TlsFragmentation)

	// Try loading saved auth tokens
	saved, err := vpnclient.LoadTokens()
	if err == nil && saved != nil {
		engine.auth = &runtimeAuth{
			Token: &vpnclient.TokenResponse{
				AccessToken:  saved.AccessToken,
				RefreshToken: saved.RefreshToken,
				ExpiresIn:    saved.ExpiresIn,
				Scope:        saved.Scope,
				TokenType:    "bearer",
			},
			ObtainedAt: saved.ObtainedAt,
		}
		engine.userEmail = saved.UserEmail
		if engine.userEmail != "" {
			LogInfo("Loaded saved Firefox account session for %s", engine.userEmail)
		} else {
			LogInfo("Loaded saved Firefox account session")
		}
	}

	go engine.refreshServers()
	go engine.RefreshUserIP()
	if engine.auth != nil {
		go engine.refreshUserInfo()
	}

	return engine
}

func getServerCachePath() string {
	appData, err := os.UserConfigDir()
	if err == nil {
		dir := filepath.Join(appData, "Fyrnox")
		_ = os.MkdirAll(dir, 0755)
		return filepath.Join(dir, "servers_cache.json")
	}
	return "servers_cache.json"
}

func loadCachedServers() []ServerLocation {
	data, err := os.ReadFile(getServerCachePath())
	if err != nil {
		return nil
	}
	var list []ServerLocation
	if err := json.Unmarshal(data, &list); err == nil && len(list) > 0 {
		return list
	}
	return nil
}

func saveCachedServers(list []ServerLocation) {
	if len(list) == 0 {
		return
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(getServerCachePath(), data, 0644)
}

func (e *VpnEngine) setConnectStep(step string) {
	e.mu.Lock()
	e.connectStep = step
	e.mu.Unlock()
}

func (e *VpnEngine) GetStatus() VpnStatus {
	e.mu.RLock()
	defer e.mu.RUnlock()

	ipInfo := e.resolveCurrentIPLocked()

	hasV4, hasV6 := checkLocalIPFamilies()
	ipProto := e.settings.IPProtocol
	if ipProto == "" {
		ipProto = "dual"
	}

	quotaObj := e.quota
	if (quotaObj == nil || !quotaObj.IsAuthoritative) && e.monthlyTracker != nil {
		used, left, resetDate, pct := e.monthlyTracker.GetMonthlyUsage()
		quotaObj = &UserQuotaInfo{
			Subscribed:      false,
			IsAuthoritative: false,
			Source:          "Estimated local usage (may differ from Firefox account)",
			MaxBytes:        "50.0 GB",
			MaxBytesNum:     MonthlyQuotaAllowanceBytes,
			QuotaLeft:       FormatBytes(left),
			QuotaLeftNum:    left,
			QuotaUsed:       FormatBytes(used),
			QuotaUsedNum:    used,
			QuotaReset:      resetDate,
			QuotaPercent:    pct,
		}
	}

	ksActive, ksMode, ksCount := GetWfpKillSwitchState()
	var exitSnap ExitGeoSnapshot
	if e.exitVerifier != nil {
		exitSnap = e.exitVerifier.Snapshot()
	} else {
		exitSnap = ExitGeoSnapshot{Status: "idle"}
	}
	exitIP := ""
	exitCountry := ""
	exitLatency := int64(0)
	if e.state == StateConnected {
		if exitSnap.IP != "" {
			exitIP = exitSnap.IP
			exitCountry = exitSnap.CountryCode
			exitLatency = exitSnap.LatencyMs
		} else if e.exitResult != nil {
			exitIP = e.exitResult.IP
			exitCountry = e.exitResult.CountryCode
			exitLatency = e.exitResult.LatencyMs
		}
	}
	exitStatus := exitSnap.Status
	if exitStatus == "" {
		exitStatus = "idle"
	}
	if e.state != StateConnected {
		exitStatus = "idle"
		exitSnap.City = ""
		exitSnap.ISP = ""
		exitSnap.VerifiedAt = ""
	}

	return VpnStatus{
		Version:      AppVersion,
		State:        e.state,
		ConnectStep:  e.connectStep,
		ErrorMessage: e.errorMsg,
		Server:       e.selected,
		Recommended:  e.getRecommendedLocked(),
		CurrentIP:    ipInfo.IP,
		CurrentCountry: func() string {
			if e.currentCountry != "" {
				return e.currentCountry
			}
			return ipInfo.CountryCode
		}(),
		IsVPNIP:               ipInfo.IsVPN,
		ExitIP:                exitIP,
		ExitCountry:           exitCountry,
		ExitCity:              exitSnap.City,
		ExitISP:               exitSnap.ISP,
		ExitStatus:            exitStatus,
		ExitVerifiedAt:        exitSnap.VerifiedAt,
		ExitLatency:           exitLatency,
		IsLoggedIn:            e.auth != nil,
		UserEmail:             e.userEmail,
		Traffic:               e.meter.GetStats(),
		Quota:                 quotaObj,
		Settings:              e.settings,
		IsAdmin:               IsAdmin(),
		TunActive:             IsTunModeActive(),
		WintunActive:          IsWintunActive(),
		GamingStats:           globalGamer.GetStats(),
		KillSwitchActive:      ksActive,
		KillSwitchMode:        ksMode,
		KillSwitchFilterCount: ksCount,
		SplitTunnelEnabled:    e.settings.SplitTunnelEnabled,
		IPProtocol:            ipProto,
		LocalIPv4Available:    hasV4,
		LocalIPv6Available:    hasV6,
		TransportProtocol: func() string {
			if e.state == StateConnected {
				switch ipProto {
				case "ipv4":
					return "IPv4 (tcp4)"
				case "ipv6":
					return "IPv6 (tcp6)"
				default:
					return "Dual Stack (tcp)"
				}
			}
			return ""
		}(),
		ExitAddressFamily: func() string {
			if e.exitResult != nil && e.exitResult.IP != "" {
				if parsed := net.ParseIP(e.exitResult.IP); parsed != nil {
					if parsed.To4() != nil {
						return "IPv4"
					}
					return "IPv6"
				}
			}
			return ""
		}(),
		FallbackActive: func() bool {
			if e.controller != nil {
				active, _, _ := e.controller.GetFallbackStatus()
				return active
			}
			return false
		}(),
		FallbackState: func() string {
			if e.controller != nil {
				_, state, _ := e.controller.GetFallbackStatus()
				return state
			}
			return ""
		}(),
		IPv6Operational: e.ipv6Operational,
	}
}

func (e *VpnEngine) GetTunnelOpener() tunnelOpener {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.controller
}

func (e *VpnEngine) getRecommendedLocked() *ServerLocation {
	for i := range e.servers {
		if e.servers[i].IsRecommended {
			rec := e.servers[i]
			return &rec
		}
	}
	var best *ServerLocation
	minPing := 99999
	for i := range e.servers {
		if e.servers[i].PingMs > 0 && e.servers[i].PingMs < minPing {
			minPing = e.servers[i].PingMs
			rec := e.servers[i]
			best = &rec
		}
	}
	return best
}

func (e *VpnEngine) GetServers() []ServerLocation {
	e.mu.RLock()
	defer e.mu.RUnlock()
	res := make([]ServerLocation, len(e.servers))
	copy(res, e.servers)
	return res
}

func (e *VpnEngine) refreshServers() {
	ctx, cancel := context.WithTimeout(context.Background(), apiRequestTimeout)
	defer cancel()

	countries, err := vpnclient.FetchServerList(ctx)
	if err != nil {
		LogWarn("Failed to fetch server list: %v (using cached/default servers)", err)
		return
	}

	var list []ServerLocation
	for _, c := range countries {
		for _, city := range c.Cities {
			for _, srv := range city.Servers {
				if srv.Quarantined {
					continue
				}
				port := 443
				host := ""
				// Prioritize connect or masque protocols
				for _, p := range srv.Protocols {
					if (p.Name == "connect" || p.Name == "masque") && p.Host != "" {
						host = p.Host
						if p.Port > 0 {
							port = p.Port
						}
						break
					}
				}
				if host == "" && len(srv.Protocols) == 0 && srv.Hostname != "" {
					host = srv.Hostname
					if srv.Port > 0 {
						port = srv.Port
					}
				}
				if host != "" {
					isAny := strings.Contains(host, "us.m1") || strings.Contains(host, "p.m1") || strings.Contains(host, "ca.m1")
					list = append(list, ServerLocation{
						Hostname:    host,
						CountryName: c.Name,
						CountryCode: c.Code,
						CityName:    city.Name,
						CityCode:    city.Code,
						Port:        port,
						PingMs:      0,
						IsAnycast:   isAny,
					})
				}
			}
		}
	}

	if len(list) > 0 {
		saveCachedServers(list)
		e.mu.Lock()
		e.servers = list
		// Validate and preserve selection
		found := false
		if e.selected != nil {
			for i := range list {
				if list[i].Hostname == e.selected.Hostname {
					e.selected = &list[i]
					found = true
					break
				}
			}
		}
		if !found && e.settings.SelectedServer != "" {
			for i := range list {
				if list[i].Hostname == e.settings.SelectedServer {
					e.selected = &list[i]
					found = true
					break
				}
			}
		}
		if !found {
			e.selected = &list[0]
		}
		e.mu.Unlock()

		LogInfo("Loaded and cached %d Mozilla VPN servers across %d countries", len(list), len(countries))
		go e.PingAllServers()
	}
}

var (
	dnsCacheMu sync.RWMutex
	dnsCache   = make(map[string]net.IP)
)

func resolveServerIP(ctx context.Context, hostname string) (net.IP, error) {
	dnsCacheMu.RLock()
	cachedIP, found := dnsCache[hostname]
	dnsCacheMu.RUnlock()
	if found && cachedIP != nil {
		return cachedIP, nil
	}

	dialer := createProxyDialer(2 * time.Second)
	ips, err := dialer.Resolver.LookupIP(ctx, "ip4", hostname)
	if err == nil && len(ips) > 0 {
		dnsCacheMu.Lock()
		dnsCache[hostname] = ips[0]
		dnsCacheMu.Unlock()
		return ips[0], nil
	}

	stdIPs, stdErr := net.LookupIP(hostname)
	if stdErr == nil && len(stdIPs) > 0 {
		dnsCacheMu.Lock()
		dnsCache[hostname] = stdIPs[0]
		dnsCacheMu.Unlock()
		return stdIPs[0], nil
	}

	return nil, fmt.Errorf("could not resolve %s", hostname)
}

func computeMedianLatency(samples []int) int {
	var valid []int
	for _, s := range samples {
		if s > 0 {
			valid = append(valid, s)
		}
	}
	if len(valid) == 0 {
		return -1
	}
	sort.Ints(valid)
	n := len(valid)
	if n%2 == 1 {
		return valid[n/2]
	}
	return (valid[n/2-1] + valid[n/2]) / 2
}

func measureServerPing(ctx context.Context, s ServerLocation) (pingMs, dnsMs, tcpMs, tlsMs int) {
	port := s.Port
	if port <= 0 {
		port = 2499
	}

	// 1. DNS Resolution latency
	t0 := time.Now()
	ip, err := resolveServerIP(ctx, s.Hostname)
	dnsMs = int(time.Since(t0).Milliseconds())
	if dnsMs <= 0 {
		dnsMs = 1
	}

	target := fmt.Sprintf("%s:%d", s.Hostname, port)
	if err == nil && ip != nil {
		target = net.JoinHostPort(ip.String(), strconv.Itoa(port))
	}

	// 2. High-Accuracy Real TCP Connect (SYN/ACK) Round-Trip Time
	t1 := time.Now()
	dialer := &net.Dialer{Timeout: 1800 * time.Millisecond}
	rawConn, err := dialer.DialContext(ctx, "tcp", target)
	if err != nil {
		// Fallback to standard HTTPS/H2 port 443
		fallbackTarget := fmt.Sprintf("%s:443", s.Hostname)
		if ip != nil {
			fallbackTarget = net.JoinHostPort(ip.String(), "443")
		}
		rawConn, err = dialer.DialContext(ctx, "tcp", fallbackTarget)
	}
	if err != nil {
		return -1, dnsMs, -1, -1
	}
	tcpMs = int(time.Since(t1).Milliseconds())
	if tcpMs <= 0 {
		tcpMs = 1
	}

	// 3. Optional TLS handshake check (never invalidates positive TCP ping)
	t2 := time.Now()
	tlsCfg := createProxyTLSConfig(s.Hostname, []string{"h2"})
	tlsConn := tls.Client(rawConn, tlsCfg)
	hErr := tlsConn.HandshakeContext(ctx)
	if hErr == nil {
		tlsMs = int(time.Since(t2).Milliseconds())
		if tlsMs <= 0 {
			tlsMs = 1
		}
		_ = tlsConn.Close()
	} else {
		tlsMs = -1
		_ = rawConn.Close()
	}

	// Pure network latency is the TCP handshake RTT (isolated from TLS overhead)
	pingMs = tcpMs
	return pingMs, dnsMs, tcpMs, tlsMs
}

func (e *VpnEngine) PingAllServers() []ServerLocation {
	e.mu.RLock()
	activeTunnel := e.state == StateConnected || e.state == StateConnecting || e.state == StateDisconnecting
	servers := make([]ServerLocation, len(e.servers))
	copy(servers, e.servers)
	e.mu.RUnlock()

	if activeTunnel {
		LogInfo("Skipping direct server ping sweep while VPN tunnel is active; returning cached baseline latencies")
		return servers
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	// Worker pool with concurrency limit of 8 parallel pings to avoid socket exhaustion
	limit := make(chan struct{}, 8)

	for i := range servers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			limit <- struct{}{}
			defer func() { <-limit }()

			p, d, tc, tl := measureServerPing(ctx, servers[idx])
			servers[idx].PingMs = p
			servers[idx].DnsMs = d
			servers[idx].TcpMs = tc
			servers[idx].TlsMs = tl
		}(i)
	}

	wg.Wait()

	// Sort so the lowest latency servers appear at the top
	sort.SliceStable(servers, func(i, j int) bool {
		pi := servers[i].PingMs
		pj := servers[j].PingMs
		if pi > 0 && pj > 0 {
			return pi < pj
		}
		if pi > 0 {
			return true
		}
		return false
	})

	// Compute recommendation based on actual measurements (never auto-switch user selection)
	for i := range servers {
		servers[i].IsRecommended = false
		servers[i].RecommendReason = ""
	}
	for i := range servers {
		if servers[i].PingMs > 0 && servers[i].PingMs < 350 {
			servers[i].IsRecommended = true
			servers[i].RecommendReason = fmt.Sprintf("Fastest verified edge (%d ms)", servers[i].PingMs)
			break
		}
	}

	e.mu.Lock()
	e.servers = servers
	if e.selected != nil {
		for _, s := range servers {
			if s.Hostname == e.selected.Hostname {
				e.selected.PingMs = s.PingMs
				break
			}
		}
	}
	res := make([]ServerLocation, len(servers))
	copy(res, servers)
	e.mu.Unlock()
	return res
}

func (e *VpnEngine) PingServer(hostname string) int {
	e.mu.RLock()
	var target ServerLocation
	found := false
	for _, s := range e.servers {
		if s.Hostname == hostname {
			target = s
			found = true
			break
		}
	}
	if !found && e.selected != nil {
		target = *e.selected
	}
	e.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	p, d, tc, tl := measureServerPing(ctx, target)

	e.mu.Lock()
	for i := range e.servers {
		if e.servers[i].Hostname == target.Hostname {
			e.servers[i].PingMs = p
			e.servers[i].DnsMs = d
			e.servers[i].TcpMs = tc
			e.servers[i].TlsMs = tl
			break
		}
	}
	if e.selected != nil && e.selected.Hostname == target.Hostname {
		e.selected.PingMs = p
		e.selected.DnsMs = d
		e.selected.TcpMs = tc
		e.selected.TlsMs = tl
	}
	e.mu.Unlock()
	ping := p

	LogInfo("Pinged server %s: %d ms", target.Hostname, ping)
	return ping
}

// PingTunnel measures the live round-trip latency through the active tunnel
func (e *VpnEngine) PingTunnel() (int64, error) {
	e.mu.RLock()
	state := e.state
	ctrl := e.controller
	selected := e.selected
	e.mu.RUnlock()

	if state == StateConnected && ctrl != nil {
		start := time.Now()
		conn, err := ctrl.OpenTunnel("1.1.1.1:80")
		if err == nil && conn != nil {
			rtt := time.Since(start).Milliseconds()
			_ = conn.Close()
			if rtt <= 0 {
				rtt = 1
			}
			e.mu.Lock()
			if e.exitResult != nil {
				e.exitResult.LatencyMs = rtt
			}
			if e.selected != nil {
				e.selected.PingMs = int(rtt)
			}
			e.mu.Unlock()
			return rtt, nil
		}
	}

	if selected != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		defer cancel()
		p, _, _, _ := measureServerPing(ctx, *selected)
		if p > 0 {
			e.mu.Lock()
			if e.exitResult != nil {
				e.exitResult.LatencyMs = int64(p)
			}
			if e.selected != nil {
				e.selected.PingMs = p
			}
			e.mu.Unlock()
			return int64(p), nil
		}
	}

	return 0, fmt.Errorf("latency measurement unavailable")
}

type IPInfo struct {
	IP          string `json:"ip"`
	CountryCode string `json:"country_code"`
	CountryName string `json:"country_name"`
	IsVPN       bool   `json:"is_vpn"`
}

func getCountryName(code string) string {
	names := map[string]string{
		"IR": "Iran",
		"DE": "Germany",
		"NL": "Netherlands",
		"GB": "United Kingdom",
		"US": "United States",
		"FR": "France",
		"TR": "Turkey",
		"AE": "United Arab Emirates",
		"CA": "Canada",
		"FI": "Finland",
		"SE": "Sweden",
		"NO": "Norway",
		"CH": "Switzerland",
		"IT": "Italy",
		"ES": "Spain",
		"JP": "Japan",
		"SG": "Singapore",
		"AU": "Australia",
		"AT": "Austria",
		"BE": "Belgium",
		"PL": "Poland",
		"DK": "Denmark",
		"IE": "Ireland",
		"CZ": "Czech Republic",
	}
	if n, ok := names[strings.ToUpper(code)]; ok {
		return n
	}
	return code
}

func (e *VpnEngine) resolveCurrentIPLocked() IPInfo {
	if e.state == StateConnected {
		if e.exitResult != nil && e.exitResult.IP != "" {
			return IPInfo{
				IP:          e.exitResult.IP,
				CountryCode: e.exitResult.CountryCode,
				CountryName: getCountryName(e.exitResult.CountryCode),
				IsVPN:       true,
			}
		}
		if e.selected != nil {
			return IPInfo{
				IP:          e.selected.Hostname,
				CountryCode: e.selected.CountryCode,
				CountryName: e.selected.CountryName,
				IsVPN:       true,
			}
		}
	}

	if e.currentIP != "" {
		return IPInfo{
			IP:          e.currentIP,
			CountryCode: e.currentCountry,
			CountryName: getCountryName(e.currentCountry),
			IsVPN:       false,
		}
	}

	go e.RefreshUserIP()

	return IPInfo{
		IP:          "Checking IP...",
		CountryCode: "",
		CountryName: "",
		IsVPN:       false,
	}
}

func (e *VpnEngine) RefreshUserIP() IPInfo {
	e.ipFetchMu.Lock()
	defer e.ipFetchMu.Unlock()

	e.mu.RLock()
	state := e.state
	exit := e.exitResult
	ctrl := e.controller
	e.mu.RUnlock()

	if state == StateConnected && ctrl != nil {
		probe, err := VerifyExit(ctrl, 6*time.Second)
		if err == nil && probe.IP != "" {
			e.mu.Lock()
			e.exitResult = &probe
			e.mu.Unlock()
			return IPInfo{
				IP:          probe.IP,
				CountryCode: probe.CountryCode,
				CountryName: getCountryName(probe.CountryCode),
				IsVPN:       true,
			}
		}
		if exit != nil && exit.IP != "" {
			return IPInfo{
				IP:          exit.IP,
				CountryCode: exit.CountryCode,
				CountryName: getCountryName(exit.CountryCode),
				IsVPN:       true,
			}
		}
	}

	// Fetch public IP via anti-censorship direct transport
	dialer := createProxyDialer(6 * time.Second)
	transport := &http.Transport{
		DialContext:     dialer.DialContext,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
	}
	client := &http.Client{Transport: transport, Timeout: 6 * time.Second}

	// 1. Try Cloudflare trace (provides IP & Country)
	resp, err := client.Get("https://www.cloudflare.com/cdn-cgi/trace")
	if err == nil {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		ip := ""
		loc := ""
		for _, line := range strings.Split(string(body), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok {
				if strings.ToLower(k) == "ip" {
					ip = v
				} else if strings.ToLower(k) == "loc" {
					loc = v
				}
			}
		}
		if ip != "" {
			e.mu.Lock()
			e.currentIP = ip
			e.currentCountry = loc
			e.lastIPFetch = time.Now()
			e.mu.Unlock()
			LogInfo("Detected user public IP: %s (%s)", ip, loc)
			return IPInfo{
				IP:          ip,
				CountryCode: loc,
				CountryName: getCountryName(loc),
				IsVPN:       false,
			}
		}
	}

	// 2. Fallback to api.ipify.org
	resp2, err2 := client.Get("https://api.ipify.org?format=text")
	if err2 == nil {
		defer resp2.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp2.Body, 100))
		ip := strings.TrimSpace(string(body))
		if ip != "" {
			e.mu.Lock()
			e.currentIP = ip
			e.lastIPFetch = time.Now()
			e.mu.Unlock()
			LogInfo("Detected user public IP: %s", ip)
			return IPInfo{
				IP:          ip,
				CountryCode: "",
				CountryName: "",
				IsVPN:       false,
			}
		}
	}

	e.mu.RLock()
	cur := e.currentIP
	loc := e.currentCountry
	e.mu.RUnlock()

	if cur != "" {
		return IPInfo{
			IP:          cur,
			CountryCode: loc,
			CountryName: getCountryName(loc),
			IsVPN:       false,
		}
	}

	return IPInfo{IP: "Unavailable", CountryCode: "", CountryName: "", IsVPN: false}
}

func (e *VpnEngine) SelectServer(hostname string) error {
	e.mu.Lock()
	var found *ServerLocation
	for _, s := range e.servers {
		if s.Hostname == hostname {
			sel := s
			e.selected = &sel
			e.settings.SelectedServer = hostname
			found = &sel
			break
		}
	}
	if found == nil {
		for _, s := range e.servers {
			if strings.EqualFold(s.CountryCode, hostname) || strings.EqualFold(s.CountryName, hostname) || strings.EqualFold(s.CityCode, hostname) {
				sel := s
				e.selected = &sel
				e.settings.SelectedServer = s.Hostname
				found = &sel
				break
			}
		}
	}
	if found == nil {
		e.mu.Unlock()
		return fmt.Errorf("server not found: %s", hostname)
	}
	_ = saveSettings(e.settings)
	e.recordRecentServerLocked(found.Hostname)

	currentState := e.state
	LogInfo("Selected server: %s (%s, %s) [current state: %s]", found.Hostname, found.CityName, found.CountryName, currentState)

	shouldReconnect := (currentState == StateConnected || currentState == StateConnecting)
	var switchConnID int64
	if shouldReconnect {
		e.state = StateConnecting
		e.connectStep = "switching"
		switchConnID = time.Now().UnixNano()
		e.connectID = switchConnID
	}
	e.mu.Unlock()

	if shouldReconnect {
		LogInfo("Seamless server switch triggered for %s. Teardown previous route and hot reconnecting...", hostname)
		go func(cid int64) {
			e.mu.RLock()
			cancelled := (e.connectID != cid || e.state != StateConnecting)
			e.mu.RUnlock()
			if cancelled {
				LogInfo("Server switch aborted before teardown (cancelled)")
				return
			}
			_ = e.disconnectInternal(StateConnecting, "authorizing", cid)
			time.Sleep(150 * time.Millisecond)
			_ = e.connectInternal(cid)
		}(switchConnID)
	}

	return nil
}

func (e *VpnEngine) fetchProxyPass(ctx context.Context, endpoint, accessToken string) (*vpnclient.ProxyPassInfo, error) {
	e.mu.RLock()
	fn := e.fetchProxyPassFn
	e.mu.RUnlock()
	if fn != nil {
		return fn(ctx, endpoint, accessToken)
	}
	return vpnclient.FetchProxyPass(ctx, endpoint, accessToken)
}

func (e *VpnEngine) activateGuardian(ctx context.Context, endpoint, accessToken string) (*vpnclient.Entitlement, error) {
	e.mu.RLock()
	fn := e.activateGuardianFn
	e.mu.RUnlock()
	if fn != nil {
		return fn(ctx, endpoint, accessToken)
	}
	return vpnclient.ActivateGuardian(ctx, endpoint, accessToken)
}

func (e *VpnEngine) freshRuntimeAuth(ctx context.Context, force bool) (*runtimeAuth, error) {
	e.mu.RLock()
	auth := e.auth
	refreshHook := e.refreshTokenFn
	e.mu.RUnlock()

	if auth == nil || auth.Token == nil {
		return nil, errors.New("not logged in")
	}

	if !force && auth.accessTokenValid(time.Now()) {
		return auth, nil
	}

	var newToken *vpnclient.TokenResponse
	var err error

	if refreshHook != nil {
		newToken, err = refreshHook(ctx, force)
	} else if force {
		newToken, err = vpnclient.ForceRefreshAndSaveTokens(ctx)
	} else {
		newToken, err = vpnclient.RefreshAndSaveTokens(ctx)
	}

	if err != nil {
		if errors.Is(err, vpnclient.ErrReauthRequired) {
			return nil, fmt.Errorf("Firefox Account session expired or revoked: %w; please sign in again", err)
		}
		return nil, fmt.Errorf("refreshing authentication token: %w", err)
	}

	e.mu.Lock()
	e.auth = &runtimeAuth{
		Token:      newToken,
		ObtainedAt: time.Now(),
	}
	auth = e.auth
	e.mu.Unlock()

	return auth, nil
}

func (e *VpnEngine) getOrRenewProxyPass(ctx context.Context) (*vpnclient.ProxyPassInfo, error) {
	e.mu.RLock()
	cached := e.cachedPass
	customPassFn := e.proxyPassFn
	e.mu.RUnlock()

	if customPassFn != nil {
		return customPassFn(ctx)
	}

	// 1. Proactively ensure valid, fresh runtime auth before any Guardian call
	auth, err := e.freshRuntimeAuth(ctx, false)
	if err != nil {
		return nil, err
	}

	// 2. Return cached pass if still valid for at least 2 minutes
	if cached != nil && time.Now().Before(cached.ExpiresAt().Add(-2*time.Minute)) {
		return cached, nil
	}

	// 3. Request proxy pass with validated access token
	pass, err := e.fetchProxyPass(ctx, e.guardian, auth.Token.AccessToken)
	if err == nil {
		e.mu.Lock()
		e.cachedPass = pass
		e.mu.Unlock()
		return pass, nil
	}

	// 4. Handle HTTP 401 Unauthorized: token was rejected by Guardian
	// Attempt EXACTLY ONE controlled token refresh and retry
	if errors.Is(err, vpnclient.ErrTokenInvalid) && !errors.Is(err, vpnclient.ErrNotEntitled) {
		LogInfo("OAuth access token rejected by Guardian (HTTP 401). Refreshing token...")
		refreshedAuth, rErr := e.freshRuntimeAuth(ctx, true)
		if rErr != nil {
			LogError("Failed to refresh OAuth token after 401 rejection: %v", rErr)
			return nil, fmt.Errorf("re-authentication required after Guardian rejection: %w", rErr)
		}

		LogInfo("Token refreshed successfully after 401. Retrying proxy pass...")
		pass2, err2 := e.fetchProxyPass(ctx, e.guardian, refreshedAuth.Token.AccessToken)
		if err2 == nil {
			e.mu.Lock()
			e.cachedPass = pass2
			e.mu.Unlock()
			return pass2, nil
		}
		// Return failure without endless retry
		return nil, err2
	}

	// 5. Handle HTTP 403 Forbidden: account lacks entitlement / needs Guardian activation
	if errors.Is(err, vpnclient.ErrNotEntitled) {
		LogInfo("Guardian reports account not entitled (HTTP 403). Attempting activation...")
		actCtx, actCancel := context.WithTimeout(context.Background(), apiRequestTimeout)
		_, actErr := e.activateGuardian(actCtx, e.guardian, auth.Token.AccessToken)
		actCancel()
		if actErr != nil {
			LogWarn("Guardian activation failed: %v", actErr)
			return nil, fmt.Errorf("Mozilla account lacks VPN entitlement: %w", actErr)
		}

		LogInfo("Guardian activated successfully! Retrying proxy pass...")
		pass3, err3 := e.fetchProxyPass(ctx, e.guardian, auth.Token.AccessToken)
		if err3 == nil {
			e.mu.Lock()
			e.cachedPass = pass3
			e.mu.Unlock()
			return pass3, nil
		}
		return nil, err3
	}

	return nil, err
}

func (e *VpnEngine) refreshUserInfo() {
	e.mu.RLock()
	auth := e.auth
	e.mu.RUnlock()
	if auth == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), apiRequestTimeout)
	pass, err := e.getOrRenewProxyPass(ctx)
	cancel()
	if err != nil {
		LogWarn("Failed to fetch proxy pass for quota info: %v", err)
		return
	}

	maxBytesNum, _ := strconv.ParseInt(pass.QuotaMax, 10, 64)
	leftBytesNum, _ := strconv.ParseInt(pass.QuotaLeft, 10, 64)

	e.mu.Lock()
	if maxBytesNum > 0 && leftBytesNum >= 0 {
		usedBytesNum := maxBytesNum - leftBytesNum
		if usedBytesNum < 0 {
			usedBytesNum = 0
		}
		var pct float64
		if maxBytesNum > 0 {
			pct = float64(usedBytesNum) / float64(maxBytesNum) * 100
		}
		e.quota = &UserQuotaInfo{
			Subscribed:      true,
			IsAuthoritative: true,
			Source:          "Mozilla Account",
			MaxBytes:        FormatBytes(maxBytesNum),
			MaxBytesNum:     maxBytesNum,
			QuotaLeft:       FormatBytes(leftBytesNum),
			QuotaLeftNum:    leftBytesNum,
			QuotaUsed:       FormatBytes(usedBytesNum),
			QuotaUsedNum:    usedBytesNum,
			QuotaReset:      pass.QuotaReset,
			QuotaPercent:    pct,
		}
		LogInfo("Authoritative Quota updated: %s left of %s (used %s, resets %s)", FormatBytes(leftBytesNum), FormatBytes(maxBytesNum), FormatBytes(usedBytesNum), pass.QuotaReset)
	} else if e.monthlyTracker != nil {
		used, left, resetDate, pct := e.monthlyTracker.GetMonthlyUsage()
		e.quota = &UserQuotaInfo{
			Subscribed:      false,
			IsAuthoritative: false,
			Source:          "Estimated local usage (may differ from Firefox account)",
			MaxBytes:        "50.0 GB",
			MaxBytesNum:     MonthlyQuotaAllowanceBytes,
			QuotaLeft:       FormatBytes(left),
			QuotaLeftNum:    left,
			QuotaUsed:       FormatBytes(used),
			QuotaUsedNum:    used,
			QuotaReset:      resetDate,
			QuotaPercent:    pct,
		}
		LogInfo("Local Estimated Quota updated: %s left of 50.0 GB (used %s, resets %s)", FormatBytes(left), FormatBytes(used), resetDate)
	}
	e.mu.Unlock()
}

func (e *VpnEngine) Connect() error {
	return e.connectInternal(0)
}

func (e *VpnEngine) connectInternal(switchConnID int64) error {
	e.mu.Lock()
	if switchConnID != 0 {
		if e.connectID != switchConnID || e.state != StateConnecting {
			e.mu.Unlock()
			return nil
		}
	} else if e.state == StateConnected || e.state == StateConnecting {
		e.mu.Unlock()
		return nil
	}
	if e.auth == nil {
		e.state = StateError
		e.errorMsg = "Please sign in with your Firefox account first"
		e.mu.Unlock()
		return fmt.Errorf("not logged in")
	}
	if e.selected == nil {
		e.state = StateError
		e.errorMsg = "No server location selected"
		e.mu.Unlock()
		return fmt.Errorf("no server selected")
	}

	currentConnID := time.Now().UnixNano()
	connectCtx, cancel := context.WithCancel(context.Background())
	e.connectCancel = cancel
	e.connectID = currentConnID

	e.state = StateConnecting
	e.connectStep = "authorizing"
	e.errorMsg = ""
	e.exitResult = nil
	e.meter.StartSession()
	auth := e.auth
	selected := *e.selected
	settings := e.settings
	if settings.EnableTunMode && !IsAdmin() {
		LogWarn("TUN mode requested but process lacks Administrator privileges. Falling back to System Proxy mode.")
		settings.UseSystemProxy = true
		settings.EnableTunMode = false
	}
	if !settings.UseSystemProxy && !settings.EnableTunMode {
		settings.UseSystemProxy = true
	}
	e.mu.Unlock()
	e.notifyTray()

	LogInfo("Starting VPN connection to %s (%s, %s)...", selected.Hostname, selected.CityName, selected.CountryName)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				LogError("Panic recovered in VPN connect goroutine: %v", r)
				e.setError(fmt.Sprintf("Internal connection error: %v", r))
			}
		}()

		if connectCtx.Err() != nil {
			LogInfo("Connection cancelled before initiation")
			return
		}

		// 1. Fetch Proxy Pass Token (with automatic activation & refresh)
		e.setConnectStep("authorizing")
		ctx, passCancel := context.WithTimeout(connectCtx, apiRequestTimeout)
		pass, err := e.getOrRenewProxyPass(ctx)
		passCancel()
		if err != nil {
			if connectCtx.Err() != nil {
				LogInfo("Connection aborted by user during pass fetch")
				return
			}
			e.setError(fmt.Sprintf("Failed to get proxy pass: %v", err))
			return
		}

		if connectCtx.Err() != nil {
			LogInfo("Connection aborted by user before upstream connect")
			return
		}

		// 2. Setup Upstream Controller
		e.setConnectStep("connecting_upstream")
		targetURL, _ := url.Parse(fmt.Sprintf("https://%s:%d", selected.Hostname, selected.Port))
		useH3 := settings.UseH3
		if settings.EnableTunMode {
			// Enforce rock-solid TCP HTTP/2 with TLS fragmentation for Wintun TUN mode
			// to guarantee zero UDP drops and avoid DPI blackholing in Iran!
			useH3 = false
		}
		var controller *proxyController
		if e.proxyControllerFactory != nil {
			controller, err = e.proxyControllerFactory(e.guardian, targetURL, 30*time.Second, auth, pass, useH3, settings.ApiProxy, settings.TlsFragmentation, settings.IPProtocol)
		} else {
			controller, err = newProxyController(e.guardian, targetURL, 30*time.Second, auth, pass, useH3, settings.ApiProxy, settings.TlsFragmentation, settings.IPProtocol)
		}
		if err != nil {
			if connectCtx.Err() != nil {
				LogInfo("Connection aborted by user during controller setup")
				return
			}
			e.setError(fmt.Sprintf("Connection failed: %v", err))
			return
		}

		// Check cancellation before launching local proxies
		e.mu.RLock()
		cancelled := (e.state != StateConnecting || e.connectID != currentConnID)
		e.mu.RUnlock()
		if cancelled {
			LogInfo("Connection aborted by user; releasing controller...")
			_ = controller.Close()
			return
		}

		// Ensure safe, non-conflicting default ports (migrate away from 10808/10809 if set)
		socksPort := settings.SocksPort
		if socksPort <= 0 || socksPort == 10808 {
			socksPort = 20808
		}
		httpPort := settings.HttpPort
		if httpPort <= 0 || httpPort == 10809 {
			httpPort = 20809
		}

		// 3. Start Local SOCKS5 Proxy
		e.setConnectStep("starting_proxies")
		socksAddr := fmt.Sprintf("127.0.0.1:%d", socksPort)
		socksSrv := NewSocksProxyServer(socksAddr, controller, e.meter)
		socksSrv.SetSettings(settings)
		if err := socksSrv.Start(); err != nil {
			controller.Close()
			e.setError(fmt.Sprintf("Failed to start SOCKS5 proxy on %s: %v", socksAddr, err))
			return
		}

		// 4. Start Local HTTP Proxy
		httpAddr := fmt.Sprintf("127.0.0.1:%d", httpPort)
		httpSrv := NewHttpProxyServer(httpAddr, controller, e.meter)
		httpSrv.SetSettings(settings)
		if err := httpSrv.Start(); err != nil {
			socksSrv.Close()
			controller.Close()
			e.setError(fmt.Sprintf("Failed to start HTTP proxy on %s: %v", httpAddr, err))
			return
		}

		actualHttpAddr := httpSrv.listenAddr
		actualSocksAddr := socksSrv.listenAddr

		// Check cancellation before verification probe
		e.mu.RLock()
		cancelled = (e.state != StateConnecting || e.connectID != currentConnID)
		e.mu.RUnlock()
		if cancelled {
			LogInfo("Connection aborted by user; closing local proxies...")
			_ = socksSrv.Close()
			_ = httpSrv.Close()
			_ = controller.Close()
			return
		}

		// 5. Test real end-to-end connectivity through the tunnel before declaring Connected!
		e.setConnectStep("verifying_exit")
		LogInfo("Verifying tunnel connectivity and exit IP...")
		var probe ExitProbeResult
		if e.verifyExitFn != nil {
			probe, err = e.verifyExitFn(controller, 20*time.Second)
		} else {
			probe, err = VerifyExit(controller, 20*time.Second)
			if err != nil {
				if connectCtx.Err() != nil {
					_ = socksSrv.Close()
					_ = httpSrv.Close()
					_ = controller.Close()
					return
				}
				LogWarn("First exit probe failed (%v); retrying once...", err)
				time.Sleep(500 * time.Millisecond)
				probe, err = VerifyExit(controller, 8*time.Second)
			}
		}
		if err != nil {
			// Clean up and report actual error - NEVER report connected when verification fails!
			_ = socksSrv.Close()
			_ = httpSrv.Close()
			_ = controller.Close()
			if connectCtx.Err() == nil {
				e.setError(fmt.Sprintf("Tunnel established but exit verification failed: %v", err))
			}
			return
		}

		if probe.CountryCode == "" && selected.CountryCode != "" {
			probe.CountryCode = selected.CountryCode
		}

		LogInfo("Exit verified: IP %s, Country %s (latency: %dms)", probe.IP, probe.CountryCode, probe.LatencyMs)

		// Check cancellation before configuring system proxy or routing
		e.mu.RLock()
		cancelled = (e.state != StateConnecting || e.connectID != currentConnID)
		e.mu.RUnlock()
		if cancelled {
			LogInfo("Connection aborted by user before routing changes; rolling back...")
			_ = socksSrv.Close()
			_ = httpSrv.Close()
			_ = controller.Close()
			return
		}

		// 6. Configure Windows System Proxy and/or TUN Mode
		e.setConnectStep("configuring_routes")
		if settings.UseSystemProxy {
			if err := SetSystemProxyWithBypass(true, actualHttpAddr, actualSocksAddr, settings.BypassRules); err != nil {
				LogWarn("Could not set Windows system proxy: %v", err)
			} else {
				LogInfo("Windows system proxy activated (HTTP: %s, SOCKS5: %s)", actualHttpAddr, actualSocksAddr)
			}
		}

		if settings.EnableTunMode {
			remoteIP := ""
			ipv6Operational := false
			if controller != nil {
				remoteIP = controller.RemoteIP()
				probeCtx, probeCancel := context.WithTimeout(connectCtx, 3*time.Second)
				ipv6Operational = controller.IsIPv6Operational(probeCtx)
				probeCancel()
			}
			ksEnabled := canEnableKillSwitch(settings.KillSwitch, true)
			if err := EnableTunModeWithKillSwitch(actualSocksAddr, actualHttpAddr, selected.Hostname, remoteIP, settings.IPProtocol, ipv6Operational, ksEnabled); err != nil {
				LogWarn("Could not activate TUN mode (%v); falling back to System Proxy mode...", err)
				if proxyErr := SetSystemProxyWithBypass(true, actualHttpAddr, actualSocksAddr, settings.BypassRules); proxyErr != nil {
					LogError("Fallback to System Proxy also failed: %v", proxyErr)
					_ = socksSrv.Close()
					_ = httpSrv.Close()
					_ = controller.Close()
					_ = RestoreSystemProxy()
					e.setError(fmt.Sprintf("VPN routing failure: TUN: %v, Proxy: %v", err, proxyErr))
					return
				}
				e.mu.Lock()
				e.settings.EnableTunMode = false
				e.settings.UseSystemProxy = true
				e.ipv6Operational = false
				e.mu.Unlock()
				socksSrv.SetIPv6ForwardingAllowed(false)
				LogInfo("Fallback to System Proxy activated successfully (HTTP: %s, SOCKS5: %s)", actualHttpAddr, actualSocksAddr)
			} else {
				e.mu.Lock()
				e.ipv6Operational = ipv6Operational
				e.mu.Unlock()
				socksSrv.SetIPv6ForwardingAllowed(ipv6Operational)
				LogInfo("System TUN mode activated successfully (IPv6 operational: %v)", ipv6Operational)
			}
		}

		// Final check and atomic state commit
		e.mu.Lock()
		if e.state != StateConnecting || e.connectID != currentConnID {
			e.mu.Unlock()
			LogInfo("Connection cancelled by user during finalization; rolling back everything...")
			_ = socksSrv.Close()
			_ = httpSrv.Close()
			_ = controller.Close()
			_ = DisableTunMode()
			_ = RestoreSystemProxy()
			return
		}

		e.controller = controller
		e.socksServer = socksSrv
		e.httpServer = httpSrv
		e.exitResult = &probe
		e.state = StateConnected
		e.connectStep = ""
		e.errorMsg = ""
		e.connectCancel = nil
		e.activeSessionStart = time.Now().UTC()
		e.activeSessionHost = selected.Hostname
		e.activeSessionName = fmt.Sprintf("%s • %s", selected.CountryName, selected.CityName)
		e.activeSessionCC = selected.CountryCode
		if IsWintunActive() {
			e.activeSessionMode = "Wintun TUN"
		} else {
			e.activeSessionMode = "System Proxy"
		}
		e.lastFlushedDown = 0
		e.lastFlushedUp = 0
		if e.exitVerifier != nil {
			e.exitVerifier.Seed(probe.IP, probe.CountryCode, probe.LatencyMs)
		}
		e.mu.Unlock()
		e.notifyTray()

		LogInfo("VPN Connected and verified successfully! Public IP: %s (%s)", probe.IP, probe.CountryCode)

		// Enrich live exit IP geo metadata asynchronously strictly through the active tunnel
		if e.exitVerifier != nil && controller != nil {
			e.exitVerifier.StartAsync(controller, func(snap ExitGeoSnapshot) {
				LogInfo("Live Exit IP verified: %s (%s, %s)", snap.IP, snap.City, snap.CountryCode)
			})
		}

		// Clean any legacy netsh Kill Switch rules (dynamic WFP is authoritative)
		_ = globalKillSwitch.Disarm()

		// Start background tunnel watchdog
		go e.runTunnelWatchdog(currentConnID)

		// Update quota info in background
		go e.refreshUserInfo()
	}()

	return nil
}

func (e *VpnEngine) Disconnect() error {
	return e.disconnectInternal(StateDisconnected, "", 0)
}

func (e *VpnEngine) disconnectInternal(endState VpnState, endStep string, switchConnID int64) error {
	e.mu.Lock()
	if switchConnID != 0 && (e.connectID != switchConnID || e.state != StateConnecting) {
		e.mu.Unlock()
		return nil
	}
	if e.state == StateDisconnecting {
		e.mu.Unlock()
		return nil
	}
	if e.state == StateDisconnected && e.socksServer == nil && e.httpServer == nil && e.controller == nil && !IsTunModeActive() {
		if endState != StateDisconnected && switchConnID != 0 && e.connectID == switchConnID {
			e.state = endState
			e.connectStep = endStep
		}
		e.mu.Unlock()
		return nil
	}

	if e.connectCancel != nil {
		e.connectCancel()
		e.connectCancel = nil
	}
	if endState == StateDisconnected {
		e.state = StateDisconnecting
		e.connectStep = ""
	} else {
		e.state = endState
		e.connectStep = endStep
	}
	localCid := switchConnID
	if localCid == 0 {
		localCid = time.Now().UnixNano()
		e.connectID = localCid
	}
	socksSrv := e.socksServer
	httpSrv := e.httpServer
	ctrl := e.controller
	e.socksServer = nil
	e.httpServer = nil
	e.controller = nil
	e.mu.Unlock()
	e.notifyTray()

	LogInfo("Disconnecting VPN...")

	// Disarm dynamic WFP Kill Switch & any legacy rules on deliberate disconnect/switch
	_ = DisarmWfpKillSwitch()
	_ = globalKillSwitch.Disarm()

	// Cancel any in-flight live Exit IP lookup immediately
	if e.exitVerifier != nil {
		e.exitVerifier.Reset()
	}

	// Ensure LAN proxy listeners are stopped on VPN disconnect
	_ = globalLANShare.SetEnabled(false, nil, nil)

	// 1. Immediately close local proxy listeners and active upstream sessions to unblock all reads/writes
	if socksSrv != nil {
		_ = socksSrv.Close()
	}
	if httpSrv != nil {
		_ = httpSrv.Close()
	}
	if ctrl != nil {
		_ = ctrl.Close()
	}

	// 2. Tear down TUN mode routes, interface and netstack if active
	wasTun := IsTunModeActive() || IsWintunActive()
	if wasTun {
		_ = DisableTunMode()
		LogInfo("System TUN mode deactivated")
	}

	// 3. Always restore Windows system proxy to direct mode to guarantee zero residual proxy
	_ = RestoreSystemProxy()
	LogInfo("Windows system proxy restored to direct")

	// 4. Verify system routes and adapter state in background
	if wasTun {
		go VerifyTunCleanup()
	}

	e.mu.Lock()
	if e.connectID == localCid {
		if e.state != StateDisconnecting && endState == StateDisconnected {
			e.state = StateDisconnected
		} else {
			e.state = endState
		}
		e.connectStep = endStep
	}
	e.errorMsg = ""
	e.exitResult = nil
	e.ipv6Operational = false
	if e.meter != nil {
		e.meter.StopSession()
		stats := e.meter.GetStats()
		if e.monthlyTracker != nil && (stats.BytesDown > 0 || stats.BytesUp > 0) {
			e.monthlyTracker.AddBytes(stats.BytesDown + stats.BytesUp)
		}
		if e.usageHistory != nil {
			dd := stats.BytesDown - e.lastFlushedDown
			du := stats.BytesUp - e.lastFlushedUp
			if dd > 0 || du > 0 {
				e.usageHistory.RecordDelta(dd, du)
			}
			if !e.activeSessionStart.IsZero() && e.activeSessionHost != "" {
				now := time.Now().UTC()
				endReason := "disconnected"
				if switchConnID != 0 {
					endReason = "switched"
				}
				e.usageHistory.RecordSession(SessionRecord{
					ID:          fmt.Sprintf("sess-%d", now.UnixNano()),
					ServerName:  e.activeSessionName,
					ServerHost:  e.activeSessionHost,
					CountryCode: e.activeSessionCC,
					RoutingMode: e.activeSessionMode,
					StartedAt:   e.activeSessionStart.Format(time.RFC3339),
					EndedAt:     now.Format(time.RFC3339),
					DurationSec: int64(now.Sub(e.activeSessionStart).Seconds()),
					BytesDown:   stats.BytesDown,
					BytesUp:     stats.BytesUp,
					EndStatus:   endReason,
				})
			}
		}
		e.activeSessionStart = time.Time{}
		e.activeSessionHost = ""
		e.lastFlushedDown = 0
		e.lastFlushedUp = 0
	}
	e.mu.Unlock()
	e.notifyTray()
	LogInfo("VPN Disconnected cleanly")
	return nil
}

func (e *VpnEngine) setError(msg string) {
	e.mu.Lock()
	e.state = StateError
	e.connectStep = ""
	e.errorMsg = msg
	e.mu.Unlock()
	e.notifyTray()
	LogError("%s", msg)
}

func (e *VpnEngine) Login(email, password, proxyAddr string) (need2FA bool, err error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if proxyAddr != "" {
		if err := configureAPIProxy(proxyAddr, e.settings.TlsFragmentation); err != nil {
			LogWarn("Setting API proxy failed: %v", err)
		} else {
			e.mu.Lock()
			e.settings.ApiProxy = proxyAddr
			_ = saveSettings(e.settings)
			e.mu.Unlock()
		}
	} else if e.settings.ApiProxy != "" {
		_ = configureAPIProxy(e.settings.ApiProxy, e.settings.TlsFragmentation)
	}

	LogInfo("Signing in as %s...", cleanEmail)
	// Give 120s budget for Fastly challenge solving & verification!
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	loginResp, err := vpnclient.FxaLogin(ctx, cleanEmail, password)
	if err != nil {
		LogError("Sign-in failed: %v", err)
		return false, err
	}

	if !loginResp.Verified {
		e.mu.Lock()
		e.pendingSessionToken = loginResp.SessionToken
		e.userEmail = cleanEmail
		e.mu.Unlock()
		LogInfo("Verification code sent to email %s", cleanEmail)
		return true, nil
	}

	// Session is verified, get OAuth token
	return false, e.completeSessionToken(loginResp.SessionToken, cleanEmail)
}

func (e *VpnEngine) Verify2FA(code string) error {
	e.mu.Lock()
	sessionToken := e.pendingSessionToken
	email := e.userEmail
	e.mu.Unlock()

	if sessionToken == "" {
		return fmt.Errorf("no pending 2FA session")
	}

	LogInfo("Submitting 2FA verification code...")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	err := vpnclient.FxaVerifySession(ctx, sessionToken, strings.TrimSpace(code))
	if err != nil {
		LogError("2FA verification failed: %v", err)
		return err
	}

	return e.completeSessionToken(sessionToken, email)
}

func (e *VpnEngine) applyTokenSession(email string, token *vpnclient.TokenResponse) {
	_ = vpnclient.SaveTokensWithEmail(token, email)

	e.mu.Lock()
	e.auth = &runtimeAuth{Token: token, ObtainedAt: time.Now()}
	e.userEmail = email
	e.pendingSessionToken = ""
	e.mu.Unlock()

	LogInfo("Successfully signed in as %s", email)
	go func() {
		actCtx, actCancel := context.WithTimeout(context.Background(), apiRequestTimeout)
		_, actErr := vpnclient.ActivateGuardian(actCtx, e.guardian, token.AccessToken)
		actCancel()
		if actErr != nil {
			LogWarn("Guardian activation failed: %s", vpnclient.RedactAuthSecrets(actErr.Error()))
		} else {
			LogInfo("Guardian account activation verified.")
		}
		e.refreshUserInfo()
	}()
}

func (e *VpnEngine) completeSessionToken(sessionToken, email string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	token, err := vpnclient.FxaOAuthToken(ctx, sessionToken)
	if err != nil {
		LogError("Failed to obtain OAuth token: %v", err)
		return fmt.Errorf("%w: %v", vpnclient.ErrOAuthExchangeFailed, err)
	}

	e.applyTokenSession(email, token)
	return nil
}

func (e *VpnEngine) ensureBrowserSignInLocked() (*vpnclient.SignInProxy, *vpnclient.BrowserSignInManager, error) {
	if e.signInProxy == nil {
		p, err := vpnclient.NewSignInProxy(func(ctx context.Context, network, addr string) (net.Conn, error) {
			e.mu.RLock()
			apiProxy := e.settings.ApiProxy
			tlsFrag := e.settings.TlsFragmentation
			e.mu.RUnlock()
			opts, err := parseControlPlaneProxyOptions(apiProxy, tlsFrag)
			if err != nil {
				opts = vpnclient.ControlPlaneTransportOptions{TLSFragment: tlsFrag}
			}
			return vpnclient.ControlPlaneDialContext(ctx, network, addr, opts)
		})
		if err != nil {
			LogError("Browser Sign-In: loopback proxy startup failed: %v", err)
			return nil, nil, err
		}
		p.SetLogFunc(func(format string, args ...any) {
			LogWarn(format, args...)
		})
		e.signInProxy = p
	}
	if e.browserSignInMgr == nil {
		p := e.signInProxy
		e.browserSignInMgr = vpnclient.NewBrowserSignInManager(vpnclient.BrowserSignInDeps{
			OnSuccess: func(email string, tok *vpnclient.TokenResponse) {
				e.applyTokenSession(email, tok)
			},
			OnFinish: func() {
				p.Disarm()
			},
			Logf: func(format string, args ...any) {
				LogInfo(format, args...)
			},
		})
	}
	return e.signInProxy, e.browserSignInMgr, nil
}

// StartBrowserLogin arms the loopback sign-in proxy, creates a bounded one-time
// session, and launches the isolated WebView2 browser sign-in window.
func (e *VpnEngine) StartBrowserLogin(apiPort int, email, proxyAddr string) (vpnclient.BrowserSignInStatus, error) {
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if proxyAddr != "" {
		if err := configureAPIProxy(proxyAddr, e.settings.TlsFragmentation); err != nil {
			LogWarn("Setting API proxy failed: %v", err)
		} else {
			e.mu.Lock()
			e.settings.ApiProxy = proxyAddr
			_ = saveSettings(e.settings)
			e.mu.Unlock()
		}
	}

	e.signInMu.Lock()
	p, mgr, err := e.ensureBrowserSignInLocked()
	e.signInMu.Unlock()
	if err != nil {
		return vpnclient.BrowserSignInStatus{}, fmt.Errorf("starting sign-in proxy: %w", err)
	}

	p.Arm(15 * time.Minute)
	sess, err := mgr.Start(15 * time.Minute)
	if err != nil {
		p.Disarm()
		return vpnclient.BrowserSignInStatus{}, err
	}

	signInURL := vpnclient.BrowserSignInURL(cleanEmail)
	if _, err := launchBrowserSignInProcess(apiPort, sess.State, signInURL, p.Addr()); err != nil {
		mgr.Cancel(sess.State)
		return vpnclient.BrowserSignInStatus{}, fmt.Errorf("launching sign-in browser: %w", err)
	}

	LogInfo("Started isolated browser sign-in via loopback proxy %s", p.Addr())
	return sess, nil
}

func (e *VpnEngine) CompleteBrowserLogin(state, email, sessionToken string) error {
	e.signInMu.Lock()
	mgr := e.browserSignInMgr
	e.signInMu.Unlock()
	if mgr == nil {
		return errors.New("no active browser sign-in manager")
	}
	return mgr.Complete(state, email, sessionToken)
}

func (e *VpnEngine) GetBrowserLoginStatus(state string) (vpnclient.BrowserSignInStatus, bool) {
	e.signInMu.Lock()
	mgr := e.browserSignInMgr
	e.signInMu.Unlock()
	if mgr == nil {
		return vpnclient.BrowserSignInStatus{}, false
	}
	return mgr.Status(state)
}

func (e *VpnEngine) CancelBrowserLogin(state string) {
	e.CancelBrowserLoginWithReason(state, "")
}

func (e *VpnEngine) CancelBrowserLoginWithReason(state, reason string) {
	e.signInMu.Lock()
	mgr := e.browserSignInMgr
	p := e.signInProxy
	e.signInMu.Unlock()
	if mgr != nil {
		mgr.CancelWithReason(state, reason)
	}
	if p != nil {
		p.Disarm()
	}
}

func (e *VpnEngine) CloseSignInProxy() {
	e.signInMu.Lock()
	p := e.signInProxy
	e.signInProxy = nil
	e.signInMu.Unlock()
	if p != nil {
		_ = p.Close()
	}
}

func (e *VpnEngine) Logout() error {
	_ = e.Disconnect()

	home, err := os.UserHomeDir()
	if err == nil {
		_ = os.Remove(filepath.Join(home, ".firefox-vpn-tokens.json"))
	}

	e.mu.Lock()
	e.auth = nil
	e.userEmail = ""
	e.quota = nil
	e.mu.Unlock()

	LogInfo("Signed out")
	return nil
}

func (e *VpnEngine) GetSettings() VpnSettings {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.settings
}

func (e *VpnEngine) notifyTray() {
	if globalTray != nil {
		serverName := ""
		if e.selected != nil {
			serverName = e.selected.Hostname
		}
		globalTray.UpdateTrayStatus(e.state, serverName)
	}
}

func (e *VpnEngine) Reconnect() {
	LogInfo("Reconnection triggered...")
	_ = e.Disconnect()
	time.Sleep(150 * time.Millisecond)
	_ = e.Connect()
}

func (e *VpnEngine) SetTunMode(enable bool) {
	e.mu.Lock()
	if e.settings.EnableTunMode == enable && e.settings.UseSystemProxy == !enable {
		e.mu.Unlock()
		return
	}
	e.settings.EnableTunMode = enable
	e.settings.UseSystemProxy = !enable
	s := e.settings
	state := e.state
	e.mu.Unlock()

	_ = saveSettings(s)

	if state == StateConnected {
		LogInfo("Routing mode switched while connected (TUN: %v). Teardown previous route and hot-reconnecting...", enable)
		go func() {
			_ = e.Disconnect()
			time.Sleep(300 * time.Millisecond)
			_ = e.Connect()
		}()
	} else {
		LogInfo("Routing mode updated to TUN: %v", enable)
	}
}

func (e *VpnEngine) UpdateSettings(s VpnSettings) {
	s.Theme = normalizeTheme(s.Theme)
	if s.AutoCheckUpdates == nil {
		s.AutoCheckUpdates = boolPtr(true)
	}
	s.FavoriteServers = normalizeHostList(s.FavoriteServers, maxFavoriteServers)
	s.RecentServers = normalizeHostList(s.RecentServers, maxRecentServers)
	e.mu.Lock()
	oldProxy := e.settings.ApiProxy
	oldFrag := e.settings.TlsFragmentation
	oldAutoStart := e.settings.StartWithWindows
	oldMinTray := e.settings.MinimizeToTray
	e.settings = s
	httpSrv := e.httpServer
	socksSrv := e.socksServer
	e.mu.Unlock()

	_ = saveSettings(s)

	if s.StartWithWindows != oldAutoStart || (s.StartWithWindows && s.MinimizeToTray != oldMinTray) {
		if err := SetAutoStart(s.StartWithWindows, s.MinimizeToTray); err != nil {
			LogWarn("Failed to update Start with Windows registry entry: %v", err)
		}
	}

	if s.ApiProxy != oldProxy || s.TlsFragmentation != oldFrag {
		_ = configureAPIProxy(s.ApiProxy, s.TlsFragmentation)
	}

	globalGamer.SetGamingMode(s.GamingMode)
	if !canEnableKillSwitch(s.KillSwitch, s.EnableTunMode) {
		_ = DisarmWfpKillSwitch()
		_ = globalKillSwitch.Disarm()
	}

	if httpSrv != nil {
		httpSrv.SetSettings(s)
	}
	if socksSrv != nil {
		socksSrv.SetSettings(s)
	}

	LogInfo("Settings updated (System Proxy: %v, TUN: %v, H3: %v, GamingMode: %v, SplitTunnel: %v, IranDirect: %v)",
		s.UseSystemProxy, s.EnableTunMode, s.UseH3, s.GamingMode, s.SplitTunnelEnabled, s.DirectIranTraffic)
}

func parseControlPlaneProxyOptions(raw string, tlsFrag bool) (vpnclient.ControlPlaneTransportOptions, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return vpnclient.ControlPlaneTransportOptions{TLSFragment: tlsFrag}, nil
	}
	formatted := raw
	if !strings.Contains(formatted, "://") {
		if strings.Contains(formatted, ":1080") || strings.Contains(formatted, ":10808") {
			formatted = "socks5://" + formatted
		} else {
			formatted = "http://" + formatted
		}
	}
	parsed, err := url.Parse(formatted)
	if err != nil {
		return vpnclient.ControlPlaneTransportOptions{}, err
	}
	var auth *proxy.Auth
	if parsed.User != nil {
		pwd, _ := parsed.User.Password()
		auth = &proxy.Auth{User: parsed.User.Username(), Password: pwd}
	}
	return vpnclient.ControlPlaneTransportOptions{
		ProxyURL:    parsed,
		ProxyAuth:   auth,
		TLSFragment: tlsFrag,
	}, nil
}

func configureAPIProxy(raw string, tlsFrag bool) error {
	opts, err := parseControlPlaneProxyOptions(raw, tlsFrag)
	if err != nil {
		return err
	}
	if opts.ProxyURL == nil {
		tr, err := vpnclient.NewControlPlaneTransport(opts)
		if err != nil {
			return err
		}
		vpnclient.SetControlPlaneTransport(tr)
		if vpnclient.IsWinHTTPTransport(tr) {
			LogInfo("Control plane API transport initialized: Windows native WinHTTP (NO_PROXY direct mode)")
		} else {
			LogInfo("Control plane API transport initialized: Go TLS (tls_fragmentation=%v)", tlsFrag)
		}
		return nil
	}

	tr, err := vpnclient.NewControlPlaneTransport(opts)
	if err != nil {
		return err
	}

	vpnclient.SetControlPlaneTransport(tr)
	LogInfo("API requests (Firefox Accounts / Guardian) routed via proxy (%s, winhttp=%v)", opts.ProxyURL.Scheme, vpnclient.IsWinHTTPTransport(tr))
	return nil
}

// runTunnelWatchdog monitors active connection health and initiates auto-reconnect if tunnel stalls
func (e *VpnEngine) runTunnelWatchdog(cid int64) {
	ticker := time.NewTicker(12 * time.Second)
	defer ticker.Stop()

	consecutiveFails := 0
	ticks := 0

	for {
		select {
		case <-ticker.C:
			ticks++
			e.mu.RLock()
			currentCid := e.connectID
			currentState := e.state
			ctrl := e.controller
			autoRec := e.settings.AutoReconnect
			srv := e.selected
			e.mu.RUnlock()

			if currentCid != cid || currentState != StateConnected || ctrl == nil {
				return
			}

			// Flush incremental usage analytics roughly every 36s (3 ticks)
			if ticks%3 == 0 && e.meter != nil && e.usageHistory != nil {
				st := e.meter.GetStats()
				e.mu.Lock()
				dd := st.BytesDown - e.lastFlushedDown
				du := st.BytesUp - e.lastFlushedUp
				if dd > 0 || du > 0 {
					e.lastFlushedDown = st.BytesDown
					e.lastFlushedUp = st.BytesUp
					e.mu.Unlock()
					e.usageHistory.RecordDelta(dd, du)
				} else {
					e.mu.Unlock()
				}
			}

			// Active lightweight keepalive probe through active tunnel
			testConn, err := ctrl.OpenTunnel("1.1.1.1:80")
			if err != nil {
				consecutiveFails++
				LogWarn("VPN tunnel keepalive probe failed (%d/3): %v", consecutiveFails, err)
			} else {
				consecutiveFails = 0
				_ = testConn.Close()
			}

			// Periodic IPv6 operational monitoring during active connection
			e.mu.RLock()
			isV6Op := e.ipv6Operational
			e.mu.RUnlock()
			if isV6Op && ctrl != nil {
				probeCtx, probeCancel := context.WithTimeout(context.Background(), 2*time.Second)
				if !ctrl.IsIPv6Operational(probeCtx) {
					LogWarn("IPv6 operational probe failed during active connection; traffic remains securely blackholed on Wintun")
					e.mu.Lock()
					e.ipv6Operational = false
					socks := e.socksServer
					e.mu.Unlock()
					if socks != nil {
						socks.SetIPv6ForwardingAllowed(false)
					}
				}
				probeCancel()
			}

			if consecutiveFails >= 3 {
				LogWarn("VPN tunnel stalled or dropped! Consecutive probe failures exceeded limit.")
				if !autoRec {
					_ = e.Disconnect()
					e.mu.Lock()
					e.state = StateError
					e.errorMsg = "VPN connection stalled or timed out"
					e.mu.Unlock()
					e.notifyTray()
					return
				}

				// Intelligent Auto-Reconnect
				LogInfo("Initiating intelligent auto-reconnect...")
				var srvIP string
				if srv != nil {
					ips, err := net.LookupIP(srv.Hostname)
					if err == nil && len(ips) > 0 {
						srvIP = ips[0].String()
					}
				}

				// NOTE: Strict dynamic-session-only policy — NEVER arm persistent netsh rules here.
				e.mu.Lock()
				e.state = StateReconnecting
				e.connectStep = "reconnecting"
				e.mu.Unlock()
				e.notifyTray()

				go e.performAutoReconnect(cid, srvIP)
				return
			}
		}
	}
}

// performAutoReconnect executes exponential backoff retry to restore the VPN tunnel
func (e *VpnEngine) performAutoReconnect(cid int64, srvIP string) {
	backoffs := []time.Duration{
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		16 * time.Second,
	}

	for attempt, delay := range backoffs {
		time.Sleep(delay)

		e.mu.RLock()
		if e.connectID != cid || e.state != StateReconnecting {
			e.mu.RUnlock()
			LogInfo("Auto-reconnect cancelled by user")
			_ = globalKillSwitch.Disarm()
			return
		}
		e.mu.RUnlock()

		LogInfo("Auto-reconnect attempt %d/5...", attempt+1)

		e.mu.Lock()
		ctrl := e.controller
		e.controller = nil
		e.mu.Unlock()
		if ctrl != nil {
			_ = ctrl.Close()
		}

		err := e.Connect()
		if err == nil {
			for w := 0; w < 30; w++ {
				time.Sleep(200 * time.Millisecond)
				e.mu.RLock()
				st := e.state
				e.mu.RUnlock()
				if st == StateConnected {
					LogInfo("Intelligent auto-reconnect succeeded on attempt %d!", attempt+1)
					_ = globalKillSwitch.Disarm()
					return
				}
				if st == StateError || st == StateDisconnected {
					break
				}
			}
		}
	}

	LogWarn("All auto-reconnect attempts exhausted")
	e.mu.Lock()
	if e.state == StateReconnecting {
		e.state = StateError
		e.errorMsg = "Connection lost. Auto-reconnect attempts failed."
	}
	e.mu.Unlock()
	e.notifyTray()
}

func (e *VpnEngine) ResetSettingsToDefault() VpnSettings {
	def := defaultSettings()
	e.UpdateSettings(def)
	LogInfo("All VPN settings restored to pristine defaults.")
	return def
}

// ToggleFavorite adds or removes a server hostname from the persisted favorites list.
func (e *VpnEngine) ToggleFavorite(hostname string, favorite bool) ([]string, error) {
	host := strings.TrimSpace(hostname)
	if host == "" {
		return nil, errors.New("server hostname is required")
	}

	e.mu.Lock()
	cur := append([]string(nil), e.settings.FavoriteServers...)
	if favorite {
		found := false
		for _, h := range cur {
			if strings.EqualFold(h, host) {
				found = true
				break
			}
		}
		if !found {
			cur = append(cur, host)
		}
		if len(cur) > maxFavoriteServers {
			cur = cur[:maxFavoriteServers]
		}
	} else {
		filtered := cur[:0]
		for _, h := range cur {
			if !strings.EqualFold(h, host) {
				filtered = append(filtered, h)
			}
		}
		cur = filtered
	}
	e.settings.FavoriteServers = normalizeHostList(cur, maxFavoriteServers)
	out := append([]string(nil), e.settings.FavoriteServers...)
	s := e.settings
	e.mu.Unlock()

	_ = saveSettings(s)
	return out, nil
}

func (e *VpnEngine) recordRecentServer(hostname string) {
	e.mu.Lock()
	e.recordRecentServerLocked(hostname)
	s := e.settings
	e.mu.Unlock()
	_ = saveSettings(s)
}

func (e *VpnEngine) recordRecentServerLocked(hostname string) {
	host := strings.TrimSpace(hostname)
	if host == "" {
		return
	}
	next := []string{host}
	for _, h := range e.settings.RecentServers {
		if strings.EqualFold(h, host) {
			continue
		}
		next = append(next, h)
		if len(next) >= maxRecentServers {
			break
		}
	}
	e.settings.RecentServers = next
}

func pickFastestServer(servers []ServerLocation) *ServerLocation {
	var best *ServerLocation
	for i := range servers {
		s := servers[i]
		if s.PingMs <= 0 {
			continue
		}
		if best == nil || s.PingMs < best.PingMs {
			cand := s
			best = &cand
		}
	}
	return best
}

// SelectFastestServer runs a bounded concurrent latency sweep (or reuses cached baselines when connected)
// and selects the lowest-latency healthy server.
func (e *VpnEngine) SelectFastestServer() (*ServerLocation, error) {
	e.fastestMu.Lock()
	if e.fastestActive {
		e.fastestMu.Unlock()
		return nil, errors.New("fastest server scan already in progress")
	}
	e.fastestActive = true
	e.fastestMu.Unlock()
	defer func() {
		e.fastestMu.Lock()
		e.fastestActive = false
		e.fastestMu.Unlock()
	}()

	servers := e.PingAllServers()
	best := pickFastestServer(servers)
	if best == nil {
		return nil, errors.New("no reachable server responded to latency probe")
	}
	if err := e.SelectServer(best.Hostname); err != nil {
		return nil, err
	}
	return best, nil
}
