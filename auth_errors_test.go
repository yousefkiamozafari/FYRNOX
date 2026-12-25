package vpnclient

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestClassifyAuthError(t *testing.T) {
	cases := []struct {
		name         string
		err          error
		wantCode     string
		wantBrowser  bool
		wantCanRetry bool
	}{
		{
			name:         "wrong password errno 103",
			err:          &fxaAPIError{Status: http.StatusBadRequest, Errno: 103, Body: `{"errno":103,"message":"Incorrect password"}`},
			wantCode:     AuthErrInvalidCredentials,
			wantBrowser:  false,
			wantCanRetry: true,
		},
		{
			name:         "unknown account errno 102",
			err:          &fxaAPIError{Status: http.StatusBadRequest, Errno: 102, Body: `{"errno":102,"message":"Unknown account"}`},
			wantCode:     AuthErrInvalidCredentials,
			wantBrowser:  false,
			wantCanRetry: true,
		},
		{
			name:         "fastly challenge unavailable",
			err:          fmt.Errorf("login request: Fastly anti-bot challenge: %w", ErrChallengeUnavailable),
			wantCode:     AuthErrChallengeUnavailable,
			wantBrowser:  true,
			wantCanRetry: true,
		},
		{
			name:         "rate limited 429",
			err:          &fxaAPIError{Status: http.StatusTooManyRequests, Body: `{"errno":114}`},
			wantCode:     AuthErrRateLimited,
			wantBrowser:  true,
			wantCanRetry: true,
		},
		{
			name:         "server 503",
			err:          &fxaAPIError{Status: http.StatusServiceUnavailable, Body: `service unavailable`},
			wantCode:     AuthErrServerUnavailable,
			wantBrowser:  false,
			wantCanRetry: true,
		},
		{
			name:         "proxy dial error",
			err:          fmt.Errorf("socks5 dial to api.accounts.firefox.com:443: connection refused"),
			wantCode:     AuthErrProxyUnavailable,
			wantBrowser:  false,
			wantCanRetry: true,
		},
		{
			name:         "dns error",
			err:          &net.DNSError{Err: "no such host", Name: "api.accounts.firefox.com"},
			wantCode:     AuthErrNetworkFailure,
			wantBrowser:  false,
			wantCanRetry: true,
		},
		{
			name:         "oauth exchange failure",
			err:          fmt.Errorf("%w: HTTP 400", ErrOAuthExchangeFailed),
			wantCode:     AuthErrOAuthExchangeFailed,
			wantBrowser:  true,
			wantCanRetry: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ae := ClassifyAuthError(tc.err)
			if ae == nil {
				t.Fatal("expected non-nil AuthError")
			}
			if ae.Code != tc.wantCode {
				t.Fatalf("got code %q, want %q", ae.Code, tc.wantCode)
			}
			if ae.SuggestBrowser != tc.wantBrowser {
				t.Fatalf("got SuggestBrowser=%v, want %v", ae.SuggestBrowser, tc.wantBrowser)
			}
			if ae.CanRetry != tc.wantCanRetry {
				t.Fatalf("got CanRetry=%v, want %v", ae.CanRetry, tc.wantCanRetry)
			}
			if errors.Is(tc.err, ErrChallengeUnavailable) && !ae.SuggestBrowser {
				t.Fatal("challenge unavailable must suggest browser sign-in")
			}
		})
	}
}

func TestRedactAuthSecrets(t *testing.T) {
	tok := strings.Repeat("ab", 32)
	raw := fmt.Sprintf(`sessionToken=%s access_token="secret-at" refresh_token="secret-rt" Authorization: Hawk id="123" Cookie: _fs_ch=xyz password="my-secret-password"`, tok)
	redacted := RedactAuthSecrets(raw)
	for _, secret := range []string{tok, "secret-at", "secret-rt", "Hawk id=\"123\"", "_fs_ch=xyz", "my-secret-password"} {
		if strings.Contains(redacted, secret) {
			t.Fatalf("secret %q leaked in redacted output: %s", secret, redacted)
		}
	}
}
