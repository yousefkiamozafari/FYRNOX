package vpnclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFastly_MissingChallengeMarkupReturnsErrChallengeUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept-Encoding"); got != "identity" {
			t.Errorf("expected Accept-Encoding: identity, got %q", got)
		}
		if got := r.Header.Get("User-Agent"); got != FirefoxUserAgent() {
			t.Errorf("expected FirefoxUserAgent %q, got %q", FirefoxUserAgent(), got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html><body>Normal Firefox Accounts Page</body></html>"))
	}))
	defer srv.Close()

	err := solveChallengeOnHost(context.Background(), srv.URL)
	if !errors.Is(err, ErrChallengeUnavailable) {
		t.Fatalf("expected ErrChallengeUnavailable, got %v", err)
	}
}

func TestFastly_RedirectOnChallengePageReturnsErrChallengeUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/signin", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html><body>Sign in</body></html>"))
	}))
	defer srv.Close()

	err := solveChallengeOnHost(context.Background(), srv.URL)
	if !errors.Is(err, ErrChallengeUnavailable) {
		t.Fatalf("expected ErrChallengeUnavailable on redirect without challenge, got %v", err)
	}
}

func TestFastly_MalformedInitScriptReturnsError(t *testing.T) {
	_, _, err := parseChallengeInit(`console.log("no init here");`)
	if err == nil {
		t.Fatal("expected error for missing init call")
	}

	_, _, err = parseChallengeInit(`init([invalid json], "tok", "/_fs-ch-abc");`)
	if err == nil {
		t.Fatal("expected error for malformed JSON in init call")
	}

	// Whitespace-tolerant init call must parse cleanly.
	chs, tok, err := parseChallengeInit(`init( [ { "ty": "pow", "data": {} } ] , "tok123" , "/_fs-ch-abc" );`)
	if err != nil {
		t.Fatalf("expected valid init with whitespace to parse, got %v", err)
	}
	if len(chs) != 1 || tok != "tok123" {
		t.Fatalf("unexpected parse result: len=%d tok=%q", len(chs), tok)
	}
}
