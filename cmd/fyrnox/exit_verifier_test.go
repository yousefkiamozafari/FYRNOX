package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type localDialOpener struct {
	addr string
}

func (l localDialOpener) OpenTunnel(authority string) (net.Conn, error) {
	return net.DialTimeout("tcp", l.addr, 2*time.Second)
}

func TestParseExitGeoJSON(t *testing.T) {
	body := []byte(`{"success":true,"ip":"198.51.100.77","country_code":"DE","country":"Germany","city":"Munich","connection":{"isp":"Fastly"}}`)
	res, err := parseExitGeoResponse(body)
	if err != nil {
		t.Fatalf("parseExitGeoResponse failed: %v", err)
	}
	if res.IP != "198.51.100.77" || res.CountryCode != "DE" || res.City != "Munich" || res.ISP != "Fastly" {
		t.Fatalf("unexpected parsed result: %+v", res)
	}

	// Cloudflare trace format fallback
	trace := []byte("fl=123\nip=203.0.113.55\nloc=NL\n")
	res2, err := parseExitGeoResponse(trace)
	if err != nil {
		t.Fatalf("trace parse failed: %v", err)
	}
	if res2.IP != "203.0.113.55" || res2.CountryCode != "NL" {
		t.Fatalf("unexpected trace result: %+v", res2)
	}

	// Invalid / error response
	if _, err := parseExitGeoResponse([]byte(`{"success":false,"message":"rate limit"}`)); err == nil {
		t.Fatal("expected error for unsuccessful geo response")
	}
}

func TestExitVerifier_SuccessThroughTunnelOpener(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success":      true,
			"ip":           "198.51.100.88",
			"country_code": "GB",
			"city":         "London",
			"connection":   map[string]any{"isp": "Fastly Edge"},
		})
	}))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	v := newExitVerifier([]string{srv.URL}, 2*time.Second)

	res, err := v.VerifyNow(context.Background(), localDialOpener{addr: addr})
	if err != nil {
		t.Fatalf("VerifyNow failed: %v", err)
	}
	if res.IP != "198.51.100.88" || res.City != "London" || res.CountryCode != "GB" {
		t.Fatalf("unexpected result: %+v", res)
	}
	st := v.Snapshot()
	if st.Status != "verified" || st.IP != "198.51.100.88" || st.VerifiedAt == "" {
		t.Fatalf("unexpected snapshot: %+v", st)
	}

	// Reset clears all live exit IP state cleanly
	v.Reset()
	stAfter := v.Snapshot()
	if stAfter.Status != "idle" || stAfter.IP != "" || stAfter.City != "" || stAfter.CountryCode != "" {
		t.Fatalf("expected clean reset snapshot, got %+v", stAfter)
	}
}

func TestExitVerifier_CancelStaleAndErrorFallback(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
			_, _ = w.Write([]byte(`{"success":true,"ip":"198.51.100.1","country_code":"US"}`))
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	slowAddr := strings.TrimPrefix(slow.URL, "http://")

	v := newExitVerifier([]string{slow.URL}, 150*time.Millisecond)
	_, err := v.VerifyNow(context.Background(), localDialOpener{addr: slowAddr})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if st := v.Snapshot(); st.Status != "error" || st.IP != "" {
		t.Fatalf("expected error snapshot with empty IP, got %+v", st)
	}

	// Cancel in-flight request via Reset()
	done := make(chan struct{})
	vSlow := newExitVerifier([]string{slow.URL}, 3*time.Second)
	go func() {
		_, _ = vSlow.VerifyNow(context.Background(), localDialOpener{addr: slowAddr})
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	vSlow.Reset()
	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("stale in-flight request was not cancelled promptly by Reset()")
	}
	if st := vSlow.Snapshot(); st.Status != "idle" || st.IP != "" {
		t.Fatalf("expected idle after Reset, got %+v", st)
	}
}
