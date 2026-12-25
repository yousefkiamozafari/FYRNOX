package vpnclient

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSignInProxy_LoopbackOnlyAndAllowlist(t *testing.T) {
	if !AllowedSignInHost("accounts.firefox.com") {
		t.Fatal("expected accounts.firefox.com to be allowed")
	}
	if !AllowedSignInHost("api.accounts.firefox.com") {
		t.Fatal("expected api.accounts.firefox.com to be allowed")
	}
	if !AllowedSignInHost("oauth.accounts.firefox.com") {
		t.Fatal("expected oauth.accounts.firefox.com to be allowed")
	}
	if !AllowedSignInHost("accounts.google.com") {
		t.Fatal("expected accounts.google.com to be allowed")
	}
	if AllowedSignInHost("example.com") {
		t.Fatal("expected example.com to be rejected")
	}
	if AllowedSignInHost("127.0.0.1") {
		t.Fatal("expected raw IPv4 literal to be rejected")
	}
	if AllowedSignInHost("::1") {
		t.Fatal("expected raw IPv6 literal to be rejected")
	}
	if AllowedSignInHost("evil-firefox.com") {
		t.Fatal("expected lookalike domain to be rejected")
	}

	p, err := NewSignInProxy(func(ctx context.Context, network, addr string) (net.Conn, error) {
		return nil, fmt.Errorf("unexpected dial to %s", addr)
	})
	if err != nil {
		t.Fatalf("NewSignInProxy failed: %v", err)
	}
	defer p.Close()

	host, _, err := net.SplitHostPort(p.Addr())
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("expected loopback bind 127.0.0.1, got %q (err=%v)", p.Addr(), err)
	}

	// Disarmed proxy must reject CONNECT even for allowed hosts.
	conn, err := net.DialTimeout("tcp", p.Addr(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	_, _ = io.WriteString(conn, "CONNECT accounts.firefox.com:443 HTTP/1.1\r\nHost: accounts.firefox.com:443\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	conn.Close()
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when disarmed, got %d", resp.StatusCode)
	}

	// Armed proxy must reject non-CONNECT, non-443, and disallowed hosts.
	p.Arm(5 * time.Minute)
	cases := []struct {
		req  string
		want int
	}{
		{"GET https://accounts.firefox.com/ HTTP/1.1\r\nHost: accounts.firefox.com\r\n\r\n", http.StatusMethodNotAllowed},
		{"CONNECT accounts.firefox.com:80 HTTP/1.1\r\nHost: accounts.firefox.com:80\r\n\r\n", http.StatusForbidden},
		{"CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n", http.StatusForbidden},
		{"CONNECT 127.0.0.1:443 HTTP/1.1\r\nHost: 127.0.0.1:443\r\n\r\n", http.StatusForbidden},
	}
	for _, tc := range cases {
		c, err := net.DialTimeout("tcp", p.Addr(), 2*time.Second)
		if err != nil {
			t.Fatalf("dial proxy: %v", err)
		}
		_, _ = io.WriteString(c, tc.req)
		r, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: http.MethodConnect})
		c.Close()
		if err != nil {
			t.Fatalf("read response for %q: %v", tc.req, err)
		}
		if r.StatusCode != tc.want {
			t.Fatalf("req %q: want status %d, got %d", strings.Split(tc.req, "\r\n")[0], tc.want, r.StatusCode)
		}
	}
}

func TestSignInProxy_TunnelAndDisarmClosesConnections(t *testing.T) {
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen echo: %v", err)
	}
	defer echoLn.Close()

	var dialed atomic.Int32
	go func() {
		for {
			c, err := echoLn.Accept()
			if err != nil {
				return
			}
			go func(nc net.Conn) {
				defer nc.Close()
				_, _ = io.Copy(nc, nc)
			}(c)
		}
	}()

	p, err := NewSignInProxy(func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialed.Add(1)
		return net.DialTimeout("tcp", echoLn.Addr().String(), 2*time.Second)
	})
	if err != nil {
		t.Fatalf("NewSignInProxy: %v", err)
	}
	defer p.Close()

	p.Arm(5 * time.Minute)
	c, err := net.DialTimeout("tcp", p.Addr(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer c.Close()

	_, _ = io.WriteString(c, "CONNECT accounts.firefox.com:443 HTTP/1.1\r\nHost: accounts.firefox.com:443\r\n\r\n")
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("read CONNECT response: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 Connection Established, got %d", resp.StatusCode)
	}
	if dialed.Load() != 1 {
		t.Fatalf("expected custom upstream dialer to be called once, got %d", dialed.Load())
	}

	_, _ = io.WriteString(c, "ping")
	buf := make([]byte, 4)
	if _, err := io.ReadFull(br, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("expected echo ping, got %q (err=%v)", string(buf), err)
	}

	// Disarm must immediately close active tunnels.
	p.Disarm()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err = br.ReadByte()
	if err == nil {
		t.Fatal("expected active tunnel to be closed after Disarm()")
	}
}
