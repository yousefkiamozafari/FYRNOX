package vpnclient

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	signInProxyReqTimeout  = 15 * time.Second
	signInProxyDialTimeout = 30 * time.Second
)

// DialFunc dials an outbound network connection for the sign-in proxy.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

var allowedSignInDomains = []string{
	"firefox.com",
	"mozilla.com",
	"mozilla.org",
	"mozilla.net",
}

var allowedFederatedSignInHosts = map[string]bool{
	"accounts.google.com":       true,
	"accounts.youtube.com":      true,
	"apis.google.com":           true,
	"play.google.com":           true,
	"www.google.com":            true,
	"ssl.gstatic.com":           true,
	"www.gstatic.com":           true,
	"fonts.gstatic.com":         true,
	"fonts.googleapis.com":      true,
	"lh3.googleusercontent.com": true,
	"appleid.apple.com":         true,
	"appleid.cdn-apple.com":     true,
	"idmsa.apple.com":           true,
	"iforgot.apple.com":         true,
	"www.apple.com":             true,
}

// AllowedSignInHost reports whether host is strictly permitted for Firefox
// Account browser sign-in. Raw IP literals and unrelated hosts are rejected.
func AllowedSignInHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" || net.ParseIP(host) != nil {
		return false
	}
	if allowedFederatedSignInHosts[host] {
		return true
	}
	for _, d := range allowedSignInDomains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// SignInProxy is a narrowly scoped loopback HTTP CONNECT proxy active only
// during an interactive browser sign-in session.
type SignInProxy struct {
	ln   net.Listener
	dial DialFunc
	now  func() time.Time
	logf func(format string, args ...any)

	mu         sync.Mutex
	armedUntil time.Time
	closed     bool
	tunnels    map[net.Conn]struct{}
	wg         sync.WaitGroup
}

// SetLogFunc sets an optional safe diagnostic logger for proxy events.
func (p *SignInProxy) SetLogFunc(fn func(format string, args ...any)) {
	p.mu.Lock()
	p.logf = fn
	p.mu.Unlock()
}

func (p *SignInProxy) emitLog(format string, args ...any) {
	p.mu.Lock()
	fn := p.logf
	p.mu.Unlock()
	if fn != nil {
		fn(format, args...)
	}
}

// NewSignInProxy starts a disarmed CONNECT proxy bound exclusively to 127.0.0.1:0.
func NewSignInProxy(dial DialFunc) (*SignInProxy, error) {
	if dial == nil {
		dial = (&net.Dialer{Timeout: signInProxyDialTimeout}).DialContext
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listening on loopback: %w", err)
	}
	p := &SignInProxy{
		ln:      ln,
		dial:    dial,
		now:     time.Now,
		tunnels: make(map[net.Conn]struct{}),
	}
	p.wg.Add(1)
	go p.serve()
	return p, nil
}

// Addr returns the loopback listen address ("127.0.0.1:<port>").
func (p *SignInProxy) Addr() string {
	return p.ln.Addr().String()
}

// Arm enables CONNECT tunneling for duration d from now.
func (p *SignInProxy) Arm(d time.Duration) {
	p.mu.Lock()
	p.armedUntil = p.now().Add(d)
	p.mu.Unlock()
}

// Disarm stops accepting new tunnels and closes all active tunnels.
func (p *SignInProxy) Disarm() {
	p.mu.Lock()
	p.armedUntil = time.Time{}
	p.closeTunnelsLocked()
	p.mu.Unlock()
}

// Close shuts down the listener and waits for active handlers to exit.
func (p *SignInProxy) Close() error {
	p.mu.Lock()
	p.closed = true
	p.armedUntil = time.Time{}
	p.closeTunnelsLocked()
	p.mu.Unlock()
	err := p.ln.Close()
	p.wg.Wait()
	return err
}

func (p *SignInProxy) isArmed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.closed && p.now().Before(p.armedUntil)
}

func (p *SignInProxy) closeTunnelsLocked() {
	for c := range p.tunnels {
		_ = c.Close()
	}
	clear(p.tunnels)
}

func (p *SignInProxy) track(c net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	p.tunnels[c] = struct{}{}
	return true
}

func (p *SignInProxy) untrack(c net.Conn) {
	p.mu.Lock()
	delete(p.tunnels, c)
	p.mu.Unlock()
}

func (p *SignInProxy) serve() {
	defer p.wg.Done()
	for {
		c, err := p.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if !p.track(c) {
			_ = c.Close()
			continue
		}
		p.wg.Add(1)
		go func(conn net.Conn) {
			defer p.wg.Done()
			defer p.untrack(conn)
			defer conn.Close()
			p.handle(conn)
		}(c)
	}
}

func (p *SignInProxy) handle(c net.Conn) {
	_ = c.SetReadDeadline(time.Now().Add(signInProxyReqTimeout))
	br := bufio.NewReader(c)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if req.Method != http.MethodConnect {
		writeProxyStatus(c, http.StatusMethodNotAllowed)
		return
	}
	host, port, err := net.SplitHostPort(req.Host)
	if err != nil || port != "443" || !AllowedSignInHost(host) {
		p.emitLog("SignInProxy: rejected non-allowlisted target host=%q port=%q", host, port)
		writeProxyStatus(c, http.StatusForbidden)
		return
	}
	if !p.isArmed() {
		p.emitLog("SignInProxy: rejected CONNECT while disarmed host=%s", host)
		writeProxyStatus(c, http.StatusForbidden)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), signInProxyDialTimeout)
	up, err := p.dial(ctx, "tcp", req.Host)
	cancel()
	if err != nil {
		p.emitLog("SignInProxy: upstream dial failed host=%s err=%s", host, RedactAuthSecrets(err.Error()))
		writeProxyStatus(c, http.StatusBadGateway)
		return
	}
	defer up.Close()
	if !p.track(up) {
		return
	}
	defer p.untrack(up)

	_ = c.SetReadDeadline(time.Time{})
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(up, br); done <- struct{}{} }()
	go func() { _, _ = io.Copy(c, up); done <- struct{}{} }()
	<-done
}

func writeProxyStatus(c net.Conn, status int) {
	_, _ = fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", status, http.StatusText(status))
}
