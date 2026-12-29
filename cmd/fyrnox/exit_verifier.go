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
	"strings"
	"sync"
	"time"
)

const defaultExitGeoTimeout = 8 * time.Second

// ExitGeoSnapshot holds the latest tunnel-verified exit IP and resolved geo metadata.
type ExitGeoSnapshot struct {
	IP          string `json:"ip"`
	CountryCode string `json:"country_code"`
	City        string `json:"city"`
	ISP         string `json:"isp"`
	LatencyMs   int64  `json:"latency_ms"`
	Status      string `json:"status"` // "idle" | "checking" | "verified" | "error"
	VerifiedAt  string `json:"verified_at"`
	Error       string `json:"error"`
}

func defaultExitGeoEndpoints() []string {
	return []string{
		"https://ipwho.is/",
		"https://www.cloudflare.com/cdn-cgi/trace",
	}
}

func parseExitGeoResponse(body []byte) (ExitGeoSnapshot, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return ExitGeoSnapshot{}, errors.New("empty exit geo response")
	}

	if strings.HasPrefix(trimmed, "{") {
		var payload struct {
			Success     *bool  `json:"success"`
			IP          string `json:"ip"`
			CountryCode string `json:"country_code"`
			City        string `json:"city"`
			Message     string `json:"message"`
			Connection  struct {
				ISP string `json:"isp"`
				Org string `json:"org"`
			} `json:"connection"`
			ISP string `json:"isp"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return ExitGeoSnapshot{}, fmt.Errorf("invalid geo JSON: %w", err)
		}
		if payload.Success != nil && !*payload.Success {
			msg := strings.TrimSpace(payload.Message)
			if msg == "" {
				msg = "geo lookup rejected"
			}
			return ExitGeoSnapshot{}, errors.New(msg)
		}
		ip := strings.TrimSpace(payload.IP)
		if net.ParseIP(ip) == nil {
			return ExitGeoSnapshot{}, errors.New("geo response missing valid IP")
		}
		isp := strings.TrimSpace(payload.Connection.ISP)
		if isp == "" {
			isp = strings.TrimSpace(payload.Connection.Org)
		}
		if isp == "" {
			isp = strings.TrimSpace(payload.ISP)
		}
		return ExitGeoSnapshot{
			IP:          ip,
			CountryCode: strings.ToUpper(strings.TrimSpace(payload.CountryCode)),
			City:        strings.TrimSpace(payload.City),
			ISP:         isp,
		}, nil
	}

	// Cloudflare /cdn-cgi/trace key=value fallback
	var ip, loc string
	for _, line := range strings.Split(trimmed, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch strings.ToLower(k) {
		case "ip":
			ip = strings.TrimSpace(v)
		case "loc":
			loc = strings.ToUpper(strings.TrimSpace(v))
		}
	}
	if net.ParseIP(ip) != nil {
		return ExitGeoSnapshot{
			IP:          ip,
			CountryCode: loc,
		}, nil
	}

	// Plain IP text fallback
	if net.ParseIP(trimmed) != nil {
		return ExitGeoSnapshot{IP: trimmed}, nil
	}

	return ExitGeoSnapshot{}, errors.New("unrecognized exit geo response format")
}

// ExitVerifier performs non-blocking, cancellable exit IP and geo verification strictly through a tunnelOpener.
type ExitVerifier struct {
	mu        sync.Mutex
	endpoints []string
	timeout   time.Duration
	gen       uint64
	cancel    context.CancelFunc
	snapshot  ExitGeoSnapshot
}

func newExitVerifier(endpoints []string, timeout time.Duration) *ExitVerifier {
	if len(endpoints) == 0 {
		endpoints = defaultExitGeoEndpoints()
	}
	if timeout <= 0 {
		timeout = defaultExitGeoTimeout
	}
	return &ExitVerifier{
		endpoints: endpoints,
		timeout:   timeout,
		snapshot:  ExitGeoSnapshot{Status: "idle"},
	}
}

func (v *ExitVerifier) Snapshot() ExitGeoSnapshot {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.snapshot.Status == "" {
		return ExitGeoSnapshot{Status: "idle"}
	}
	return v.snapshot
}

// Reset cancels any in-flight verification and clears all live exit IP metadata.
func (v *ExitVerifier) Reset() {
	v.mu.Lock()
	v.gen++
	cancel := v.cancel
	v.cancel = nil
	v.snapshot = ExitGeoSnapshot{Status: "idle"}
	v.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Seed populates an initial verified probe immediately after tunnel handshake.
func (v *ExitVerifier) Seed(ip, countryCode string, latencyMs int64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if net.ParseIP(strings.TrimSpace(ip)) == nil {
		return
	}
	v.snapshot = ExitGeoSnapshot{
		IP:          strings.TrimSpace(ip),
		CountryCode: strings.ToUpper(strings.TrimSpace(countryCode)),
		LatencyMs:   latencyMs,
		Status:      "verified",
		VerifiedAt:  time.Now().UTC().Format(time.RFC3339),
	}
}

// StartAsync cancels any stale lookup and launches a fresh exit geo verification in the background.
func (v *ExitVerifier) StartAsync(opener tunnelOpener, onUpdate func(ExitGeoSnapshot)) {
	if opener == nil {
		return
	}
	go func() {
		snap, err := v.VerifyNow(context.Background(), opener)
		if err == nil && onUpdate != nil {
			onUpdate(snap)
		}
	}()
}

// VerifyNow queries configured endpoints strictly through opener, cancelling any prior generation.
func (v *ExitVerifier) VerifyNow(parent context.Context, opener tunnelOpener) (ExitGeoSnapshot, error) {
	if opener == nil {
		return ExitGeoSnapshot{}, errors.New("tunnel opener is nil")
	}

	v.mu.Lock()
	v.gen++
	myGen := v.gen
	if v.cancel != nil {
		v.cancel()
	}
	ctx, cancel := context.WithTimeout(parent, v.timeout)
	v.cancel = cancel
	endpoints := append([]string(nil), v.endpoints...)
	v.snapshot.Status = "checking"
	v.snapshot.Error = ""
	v.mu.Unlock()

	defer func() {
		cancel()
		v.mu.Lock()
		if v.gen == myGen {
			v.cancel = nil
		}
		v.mu.Unlock()
	}()

	var lastErr error
	perEndpoint := v.timeout
	if len(endpoints) > 1 {
		perEndpoint = v.timeout / 2
		if perEndpoint < 50*time.Millisecond {
			perEndpoint = v.timeout
		}
	}
	for _, ep := range endpoints {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		epCtx, epCancel := context.WithTimeout(ctx, perEndpoint)
		res, err := queryExitEndpoint(epCtx, opener, ep, perEndpoint)
		epCancel()
		if err != nil {
			lastErr = err
			continue
		}
		res.Status = "verified"
		res.VerifiedAt = time.Now().UTC().Format(time.RFC3339)

		v.mu.Lock()
		if v.gen != myGen {
			v.mu.Unlock()
			return ExitGeoSnapshot{}, context.Canceled
		}
		v.snapshot = res
		v.mu.Unlock()
		return res, nil
	}

	if lastErr == nil {
		lastErr = errors.New("exit IP verification failed")
	}
	v.mu.Lock()
	if v.gen == myGen {
		v.snapshot = ExitGeoSnapshot{
			Status: "error",
			Error:  lastErr.Error(),
		}
	}
	v.mu.Unlock()
	return ExitGeoSnapshot{}, lastErr
}

func queryExitEndpoint(ctx context.Context, opener tunnelOpener, targetURL string, timeout time.Duration) (ExitGeoSnapshot, error) {
	var dialLatency int64
	tr := &http.Transport{
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: timeout,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		DialContext: func(dCtx context.Context, _, authority string) (net.Conn, error) {
			t0 := time.Now()
			c, err := opener.OpenTunnel(authority)
			if err == nil {
				dialLatency = time.Since(t0).Milliseconds()
			}
			return c, err
		},
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{Transport: tr, Timeout: timeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return ExitGeoSnapshot{}, err
	}
	req.Header.Set("User-Agent", "FYRNOX/"+AppVersion)

	resp, err := client.Do(req)
	if err != nil {
		return ExitGeoSnapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ExitGeoSnapshot{}, fmt.Errorf("exit geo HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16384))
	if err != nil {
		return ExitGeoSnapshot{}, err
	}
	snap, err := parseExitGeoResponse(body)
	if err != nil {
		return ExitGeoSnapshot{}, err
	}
	if dialLatency <= 0 {
		dialLatency = 1
	}
	snap.LatencyMs = dialLatency
	return snap, nil
}
