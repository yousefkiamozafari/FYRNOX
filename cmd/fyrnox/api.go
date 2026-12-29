package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	vpnclient "firefox-vpn-client"
)

//go:embed web/*
var embeddedWebFS embed.FS

type ApiServer struct {
	engine   *VpnEngine
	port     int
	mu       sync.Mutex
	server   *http.Server
	listener net.Listener
}

func NewApiServer(engine *VpnEngine, port int) *ApiServer {
	return &ApiServer{
		engine: engine,
		port:   port,
	}
}

func (s *ApiServer) isAllowedHost(hostHeader string) bool {
	if hostHeader == "" {
		return false
	}
	host := hostHeader
	port := ""
	if h, p, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
		port = p
	}
	if host != "127.0.0.1" && !strings.EqualFold(host, "localhost") {
		return false
	}
	if port != "" && s.port > 0 && port != strconv.Itoa(s.port) {
		return false
	}
	return true
}

func (s *ApiServer) isAllowedOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" {
		return false
	}
	h := u.Hostname()
	if h != "127.0.0.1" && !strings.EqualFold(h, "localhost") {
		return false
	}
	if s.port > 0 && u.Port() != strconv.Itoa(s.port) {
		return false
	}
	return true
}

// securityMiddleware enforces Host, Origin, and Sec-Fetch-Site checks to block remote hosts,
// DNS rebinding, and browser cross-origin/CSRF attacks.
// Threat boundary: same-host local processes (including CLI -restore and VM test scripts) are
// unauthenticated local callers and are not isolated from each other.
func (s *ApiServer) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isAllowedHost(r.Host) {
			http.Error(w, "Forbidden host", http.StatusForbidden)
			return
		}

		origin := r.Header.Get("Origin")
		if origin != "" {
			if !s.isAllowedOrigin(origin) {
				http.Error(w, "Forbidden origin", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete || r.Method == http.MethodPatch {
			if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
				http.Error(w, "Forbidden cross-site request", http.StatusForbidden)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func (s *ApiServer) buildHandler() (http.Handler, error) {
	mux := http.NewServeMux()

	// REST API Endpoints
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/servers", s.handleServers)
	mux.HandleFunc("/api/servers/favorite", s.handleServerFavorite)
	mux.HandleFunc("/api/servers/fastest", s.handleServerFastest)
	mux.HandleFunc("/api/select-server", s.handleSelectServer)
	mux.HandleFunc("/api/update/status", s.handleUpdateStatus)
	mux.HandleFunc("/api/update/check", s.handleUpdateCheck)
	mux.HandleFunc("/api/update/open", s.handleUpdateOpen)
	mux.HandleFunc("/api/history", s.handleUsageHistory)
	mux.HandleFunc("/api/history/clear", s.handleUsageHistoryClear)
	mux.HandleFunc("/api/connect", s.handleConnect)
	mux.HandleFunc("/api/disconnect", s.handleDisconnect)
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/login/browser/start", s.handleBrowserLoginStart)
	mux.HandleFunc("/api/login/browser/status", s.handleBrowserLoginStatus)
	mux.HandleFunc("/api/login/browser/complete", s.handleBrowserLoginComplete)
	mux.HandleFunc("/api/login/browser/cancel", s.handleBrowserLoginCancel)
	mux.HandleFunc("/api/verify", s.handleVerify)
	mux.HandleFunc("/api/verify-2fa", s.handleVerify)
	mux.HandleFunc("/api/logout", s.handleLogout)
	mux.HandleFunc("/api/logs", s.handleLogs)
	mux.HandleFunc("/api/logs/clear", s.handleClearLogs)
	mux.HandleFunc("/api/ping-all", s.handlePingAll)
	mux.HandleFunc("/api/ping", s.handlePingServer)
	mux.HandleFunc("/api/restart-admin", s.handleRestartAdmin)
	mux.HandleFunc("/api/elevate", s.handleRestartAdmin)
	mux.HandleFunc("/api/ip", s.handleIP)
	mux.HandleFunc("/api/ip/refresh", s.handleIPRefresh)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/settings/reset", s.handleSettingsReset)
	mux.HandleFunc("/api/routing-mode", s.handleRoutingMode)
	mux.HandleFunc("/api/apps/running", s.handleRunningApps)
	mux.HandleFunc("/api/apps/installed", s.handleInstalledApps)
	mux.HandleFunc("/api/gaming-mode", s.handleGamingMode)
	mux.HandleFunc("/api/events", s.handleEvents)
	mux.HandleFunc("/api/window/drag", s.handleWindowDrag)
	mux.HandleFunc("/api/window/minimize", s.handleWindowMinimize)
	mux.HandleFunc("/api/window/maximize", s.handleWindowMaximize)
	mux.HandleFunc("/api/window/close", s.handleWindowClose)
	mux.HandleFunc("/api/lan-share", s.handleLANShare)
	mux.HandleFunc("/api/service-matrix", s.handleServiceMatrix)
	mux.HandleFunc("/api/service-matrix/check", s.handleServiceMatrixCheck)
	mux.HandleFunc("/api/panic/toggle", s.handlePanicToggle)
	mux.HandleFunc("/api/panic/restore", s.handlePanicRestore)
	mux.HandleFunc("/api/panic/status", s.handlePanicStatus)
	mux.HandleFunc("/api/game-qos", s.handleGameQoS)

	// Static UI
	subFS, err := fs.Sub(embeddedWebFS, "web")
	if err != nil {
		return nil, fmt.Errorf("embedded web fs error: %w", err)
	}
	mux.Handle("/", http.FileServer(http.FS(subFS)))
	return s.securityMiddleware(mux), nil
}

func (s *ApiServer) Start() error {
	handler, err := s.buildHandler()
	if err != nil {
		return err
	}

	listenAddr := fmt.Sprintf("127.0.0.1:%d", s.port)
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", listenAddr, err)
	}

	s.mu.Lock()
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		s.port = tcpAddr.Port
	}
	srv := &http.Server{
		Addr:              ln.Addr().String(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.server = srv
	s.listener = ln
	s.mu.Unlock()

	LogInfo("Web dashboard running on http://%s", ln.Addr().String())

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			LogError("HTTP dashboard error: %v", err)
		}
	}()

	return nil
}

// Shutdown gracefully closes the local API server within the given context deadline.
func (s *ApiServer) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	srv := s.server
	s.server = nil
	s.listener = nil
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

func (s *ApiServer) jsonResponse(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func (s *ApiServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.jsonResponse(w, s.engine.GetStatus())
}

func (s *ApiServer) handleServers(w http.ResponseWriter, r *http.Request) {
	s.jsonResponse(w, s.engine.GetServers())
}

func (s *ApiServer) handleServerFavorite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Hostname string `json:"hostname"`
		Favorite bool   `json:"favorite"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.jsonResponse(w, map[string]any{"ok": false, "error": "Invalid JSON payload"})
		return
	}
	favs, err := s.engine.ToggleFavorite(req.Hostname, req.Favorite)
	if err != nil {
		s.jsonResponse(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.jsonResponse(w, map[string]any{"ok": true, "favorite_servers": favs, "status": s.engine.GetStatus()})
}

func (s *ApiServer) handleServerFastest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	best, err := s.engine.SelectFastestServer()
	if err != nil {
		s.jsonResponse(w, map[string]any{"ok": false, "error": err.Error(), "servers": s.engine.GetServers()})
		return
	}
	s.jsonResponse(w, map[string]any{
		"ok":      true,
		"server":  best,
		"ping_ms": best.PingMs,
		"servers": s.engine.GetServers(),
		"status":  s.engine.GetStatus(),
	})
}

func (s *ApiServer) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	s.jsonResponse(w, globalUpdateChecker.Status())
}

func (s *ApiServer) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.jsonResponse(w, globalUpdateChecker.Check(true))
}

func (s *ApiServer) handleUpdateOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.jsonResponse(w, map[string]any{"ok": false, "error": "Invalid JSON payload"})
		return
	}
	target := strings.TrimSpace(req.URL)
	if !isAllowedReleaseURL(target) {
		http.Error(w, errInvalidReleaseURL.Error(), http.StatusBadRequest)
		return
	}
	if err := openExternalURL(target); err != nil {
		s.jsonResponse(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.jsonResponse(w, map[string]any{"ok": true})
}

func (s *ApiServer) handleUsageHistory(w http.ResponseWriter, r *http.Request) {
	if s.engine.usageHistory == nil {
		s.jsonResponse(w, UsageHistorySummary{})
		return
	}
	s.jsonResponse(w, s.engine.usageHistory.Summary())
}

func (s *ApiServer) handleUsageHistoryClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.engine.usageHistory != nil {
		s.engine.usageHistory.ClearSessions()
		s.jsonResponse(w, map[string]any{"ok": true, "history": s.engine.usageHistory.Summary()})
		return
	}
	s.jsonResponse(w, map[string]any{"ok": true, "history": UsageHistorySummary{}})
}

func (s *ApiServer) handleSelectServer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Hostname string `json:"hostname"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.jsonResponse(w, map[string]any{"error": err.Error()})
		return
	}
	if err := s.engine.SelectServer(req.Hostname); err != nil {
		s.jsonResponse(w, map[string]any{"error": err.Error()})
		return
	}
	s.jsonResponse(w, map[string]any{"ok": true, "status": s.engine.GetStatus()})
}

func (s *ApiServer) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.engine.Connect(); err != nil {
		s.jsonResponse(w, map[string]any{"error": err.Error()})
		return
	}
	s.jsonResponse(w, map[string]any{"ok": true, "status": s.engine.GetStatus()})
}

func (s *ApiServer) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	_ = s.engine.Disconnect()
	s.jsonResponse(w, map[string]any{"ok": true, "status": s.engine.GetStatus()})
}

func (s *ApiServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Proxy    string `json:"proxy"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.jsonResponse(w, map[string]any{"error": err.Error()})
		return
	}

	need2FA, err := s.engine.Login(strings.TrimSpace(req.Email), req.Password, strings.TrimSpace(req.Proxy))
	if err != nil {
		ae := vpnclient.ClassifyAuthError(err)
		s.jsonResponse(w, ae)
		return
	}

	s.jsonResponse(w, map[string]any{
		"ok":       true,
		"need_2fa": need2FA,
		"status":   s.engine.GetStatus(),
	})
}

func (s *ApiServer) handleBrowserLoginStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Email string `json:"email"`
		Proxy string `json:"proxy"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	st, err := s.engine.StartBrowserLogin(s.port, strings.TrimSpace(req.Email), strings.TrimSpace(req.Proxy))
	if err != nil {
		s.jsonResponse(w, vpnclient.ClassifyAuthError(err))
		return
	}
	s.jsonResponse(w, map[string]any{"ok": true, "session": st})
}

func (s *ApiServer) handleBrowserLoginStatus(w http.ResponseWriter, r *http.Request) {
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	st, ok := s.engine.GetBrowserLoginStatus(state)
	if !ok {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	s.jsonResponse(w, st)
}

func (s *ApiServer) handleBrowserLoginComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		State        string `json:"state"`
		Email        string `json:"email"`
		SessionToken string `json:"session_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.engine.CompleteBrowserLogin(req.State, req.Email, req.SessionToken); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.jsonResponse(w, map[string]any{"ok": true})
}

func (s *ApiServer) handleBrowserLoginCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		State  string `json:"state"`
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	s.engine.CancelBrowserLoginWithReason(req.State, req.Reason)
	s.jsonResponse(w, map[string]any{"ok": true})
}

func (s *ApiServer) handleVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.jsonResponse(w, map[string]any{"error": err.Error()})
		return
	}

	if err := s.engine.Verify2FA(strings.TrimSpace(req.Code)); err != nil {
		s.jsonResponse(w, map[string]any{"error": err.Error()})
		return
	}

	s.jsonResponse(w, map[string]any{"ok": true, "status": s.engine.GetStatus()})
}

func (s *ApiServer) handleLogout(w http.ResponseWriter, r *http.Request) {
	_ = s.engine.Logout()
	s.jsonResponse(w, map[string]any{"ok": true, "status": s.engine.GetStatus()})
}

func (s *ApiServer) handleLogs(w http.ResponseWriter, r *http.Request) {
	s.jsonResponse(w, GetRecentLogs())
}

func (s *ApiServer) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	ClearLogs()
	s.jsonResponse(w, map[string]any{"ok": true})
}

func (s *ApiServer) handlePingAll(w http.ResponseWriter, r *http.Request) {
	servers := s.engine.PingAllServers()
	s.jsonResponse(w, servers)
}

func (s *ApiServer) handlePingServer(w http.ResponseWriter, r *http.Request) {
	hostname := r.URL.Query().Get("hostname")
	status := s.engine.GetStatus()

	// If connected, measure verified end-to-end round-trip latency through the active tunnel
	if status.State == StateConnected && (hostname == "" || r.URL.Query().Get("tunnel") == "true" || (status.Server != nil && hostname == status.Server.Hostname)) {
		latency, err := s.engine.PingTunnel()
		if err == nil && latency > 0 {
			s.jsonResponse(w, map[string]any{
				"ok":     true,
				"tunnel": true,
				"hostname": func() string {
					if status.Server != nil {
						return status.Server.Hostname
					}
					return ""
				}(),
				"ping":      latency,
				"ping_ms":   latency,
				"timestamp": time.Now().Format("15:04:05"),
			})
			return
		}
	}

	// Disconnected state or fallback: measure direct TCP ping to server endpoint
	targetHost := hostname
	if targetHost == "" && status.Server != nil {
		targetHost = status.Server.Hostname
	}
	ping := s.engine.PingServer(targetHost)
	s.jsonResponse(w, map[string]any{
		"ok":        ping > 0,
		"tunnel":    false,
		"hostname":  targetHost,
		"ping":      ping,
		"ping_ms":   ping,
		"timestamp": time.Now().Format("15:04:05"),
	})
}

func (s *ApiServer) handleRestartAdmin(w http.ResponseWriter, r *http.Request) {
	server := r.URL.Query().Get("server")
	mode := r.URL.Query().Get("mode")
	if r.Method == http.MethodPost && r.Body != nil {
		var req struct {
			Server string `json:"server"`
			Mode   string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			if req.Server != "" {
				server = req.Server
			}
			if req.Mode != "" {
				mode = req.Mode
			}
		}
	}

	if server == "" {
		st := s.engine.GetStatus()
		if st.Server != nil {
			server = st.Server.Hostname
		}
	}
	if mode == "" {
		mode = "tun"
	}

	err := RestartAsAdminWithParams(server, mode)
	if err != nil {
		if isUACCancelled(err) {
			LogInfo("UAC elevation prompt was cancelled by user")
			s.jsonResponse(w, map[string]any{
				"ok":        false,
				"cancelled": true,
				"error":     "UAC elevation prompt was cancelled by user",
			})
			return
		}
		LogError("Failed to restart as admin: %v", err)
		s.jsonResponse(w, map[string]any{
			"ok":        false,
			"cancelled": false,
			"error":     err.Error(),
		})
		return
	}

	LogInfo("Successfully spawned elevated admin instance; exiting unprivileged instance...")
	s.jsonResponse(w, map[string]any{"ok": true})

	// Graceful shutdown after letting response flush
	go func() {
		time.Sleep(600 * time.Millisecond)
		os.Exit(0)
	}()
}

func (s *ApiServer) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req VpnSettings
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			oldTun := s.engine.GetSettings().EnableTunMode
			s.engine.UpdateSettings(req)
			if oldTun != req.EnableTunMode {
				s.engine.SetTunMode(req.EnableTunMode)
			}
		}
	}
	s.jsonResponse(w, s.engine.GetStatus().Settings)
}

func (s *ApiServer) handleRoutingMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		EnableTun bool `json:"enable_tun"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.jsonResponse(w, map[string]any{"ok": false, "error": "Invalid JSON payload"})
		return
	}
	s.engine.SetTunMode(req.EnableTun)
	s.jsonResponse(w, map[string]any{"ok": true, "enable_tun": req.EnableTun})
}

// handleEvents implements Server-Sent Events (SSE) for live, instant UI updates
func (s *ApiServer) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			statusData, _ := json.Marshal(s.engine.GetStatus())
			fmt.Fprintf(w, "event: status\ndata: %s\n\n", statusData)
			fmt.Fprintf(w, "data: %s\n\n", statusData)
			flusher.Flush()
		}
	}
}

func (s *ApiServer) handleIP(w http.ResponseWriter, r *http.Request) {
	info := s.engine.RefreshUserIP()
	s.jsonResponse(w, info)
}

func (s *ApiServer) handleIPRefresh(w http.ResponseWriter, r *http.Request) {
	info := s.engine.RefreshUserIP()
	s.jsonResponse(w, info)
}

func (s *ApiServer) handleWindowDrag(w http.ResponseWriter, r *http.Request) {
	handleWindowDrag(0)
	s.jsonResponse(w, map[string]any{"ok": true})
}

func (s *ApiServer) handleWindowMinimize(w http.ResponseWriter, r *http.Request) {
	handleWindowMinimize(0)
	s.jsonResponse(w, map[string]any{"ok": true})
}

func (s *ApiServer) handleWindowMaximize(w http.ResponseWriter, r *http.Request) {
	handleWindowMaximize(0)
	s.jsonResponse(w, map[string]any{"ok": true})
}

func (s *ApiServer) handleWindowClose(w http.ResponseWriter, r *http.Request) {
	handleWindowClose(0)
	s.jsonResponse(w, map[string]any{"ok": true})
}

func (s *ApiServer) handleRunningApps(w http.ResponseWriter, r *http.Request) {
	apps := GetRunningProcesses()
	s.jsonResponse(w, apps)
}

func (s *ApiServer) handleInstalledApps(w http.ResponseWriter, r *http.Request) {
	apps := GetInstalledApplications()
	s.jsonResponse(w, apps)
}

func (s *ApiServer) handleGamingMode(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Active *bool `json:"active"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil && req.Active != nil {
			globalGamer.SetGamingMode(*req.Active)
			settings := s.engine.GetSettings()
			settings.GamingMode = *req.Active
			s.engine.UpdateSettings(settings)
		} else {
			// Toggle if no explicit flag specified
			stats := globalGamer.GetStats()
			newVal := !stats.Active
			globalGamer.SetGamingMode(newVal)
			settings := s.engine.GetSettings()
			settings.GamingMode = newVal
			s.engine.UpdateSettings(settings)
		}
	}
	s.jsonResponse(w, globalGamer.GetStats())
}

func (s *ApiServer) handleLANShare(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			s.jsonResponse(w, map[string]any{"ok": false, "error": "Invalid JSON payload"})
			return
		}
		if req.Enabled {
			status := s.engine.GetStatus()
			if status.State != StateConnected {
				s.jsonResponse(w, map[string]any{"ok": false, "error": "VPN must be connected before enabling LAN sharing"})
				return
			}
			opener := s.engine.GetTunnelOpener()
			if opener == nil {
				s.jsonResponse(w, map[string]any{"ok": false, "error": "VPN tunnel is not ready"})
				return
			}
			if err := globalLANShare.SetEnabled(true, opener, s.engine.meter); err != nil {
				s.jsonResponse(w, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		} else {
			_ = globalLANShare.SetEnabled(false, nil, nil)
		}
	}
	s.jsonResponse(w, globalLANShare.GetStatus())
}

func (s *ApiServer) handleServiceMatrix(w http.ResponseWriter, r *http.Request) {
	matrix := globalServiceMatrix.GetMatrix(s.engine)
	s.jsonResponse(w, matrix)
}

func (s *ApiServer) handleServiceMatrixCheck(w http.ResponseWriter, r *http.Request) {
	matrix := globalServiceMatrix.Refresh(s.engine)
	s.jsonResponse(w, matrix)
}

func (s *ApiServer) handlePanicToggle(w http.ResponseWriter, r *http.Request) {
	globalPanic.TogglePanic()
	s.jsonResponse(w, map[string]interface{}{
		"panic":  globalPanic.IsPanicActive(),
		"hotkey": "Ctrl+Alt+Shift+X",
	})
}

func (s *ApiServer) handlePanicRestore(w http.ResponseWriter, r *http.Request) {
	globalPanic.RestorePanic()
	s.jsonResponse(w, map[string]interface{}{
		"panic":  false,
		"hotkey": "Ctrl+Alt+Shift+X",
	})
}

func (s *ApiServer) handlePanicStatus(w http.ResponseWriter, r *http.Request) {
	s.jsonResponse(w, map[string]interface{}{
		"panic":  globalPanic.IsPanicActive(),
		"hotkey": "Ctrl+Alt+Shift+X",
	})
}

func (s *ApiServer) handleGameQoS(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Add    string `json:"add"`
			Remove string `json:"remove"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			if req.Add != "" {
				globalPingShield.AddCustomGameSignature(req.Add)
			}
			if req.Remove != "" {
				globalPingShield.RemoveCustomGameSignature(req.Remove)
			}
		}
	}
	stats := globalGamer.GetStats()
	s.jsonResponse(w, map[string]interface{}{
		"game_detected": stats.GameDetected,
		"detected_game": stats.DetectedGame,
		"signatures":    globalPingShield.GetGameSignatures(),
	})
}

func (s *ApiServer) handleSettingsReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	newSettings := s.engine.ResetSettingsToDefault()
	s.jsonResponse(w, map[string]any{
		"status":   "ok",
		"message":  "Settings restored to defaults",
		"settings": newSettings,
	})
}
