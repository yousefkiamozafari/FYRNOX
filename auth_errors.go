package vpnclient

import (
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
)

const (
	AuthErrInvalidCredentials        = "invalid_credentials"
	AuthErrEmailVerificationRequired = "email_verification_required"
	AuthErrTOTPRequired              = "totp_required"
	AuthErrChallengeUnavailable      = "challenge_unavailable"
	AuthErrNetworkFailure            = "network_failure"
	AuthErrProxyUnavailable          = "proxy_unavailable"
	AuthErrRateLimited               = "rate_limited"
	AuthErrServerUnavailable         = "server_unavailable"
	AuthErrOAuthExchangeFailed       = "oauth_exchange_failed"
	AuthErrUnknown                   = "unknown"
)

var (
	// ErrChallengeUnavailable indicates Fastly/Mozilla did not serve a solvable challenge page.
	ErrChallengeUnavailable = errors.New("host did not serve a Fastly challenge page")
	// ErrChallengeRejected indicates a solved challenge cookie was rejected on probe/API retry.
	ErrChallengeRejected = errors.New("challenge cookie not accepted on this exit IP")
	// ErrChallengeUnsupported indicates an interactive challenge (e.g. CAPTCHA) that requires browser sign-in.
	ErrChallengeUnsupported = errors.New("interactive Fastly challenge requires browser sign-in")
	// ErrOAuthExchangeFailed indicates OAuth token issuance failed after authentication.
	ErrOAuthExchangeFailed = errors.New("OAuth token exchange failed")
)

// AuthError is a classified, redacted authentication error for UI and API responses.
type AuthError struct {
	Code           string `json:"error_code"`
	Message        string `json:"error"`
	CanRetry       bool   `json:"can_retry"`
	SuggestBrowser bool   `json:"suggest_browser"`
	Err            error  `json:"-"`
}

func (e *AuthError) Error() string {
	return e.Message
}

func (e *AuthError) Unwrap() error {
	return e.Err
}

// ClassifyAuthError maps raw transport, Fastly, FxA, and OAuth errors into
// structured AuthError values without leaking tokens or passwords.
func ClassifyAuthError(err error) *AuthError {
	if err == nil {
		return nil
	}
	var existing *AuthError
	if errors.As(err, &existing) {
		return existing
	}

	if errors.Is(err, ErrChallengeUnavailable) || errors.Is(err, ErrChallengeUnsupported) || errors.Is(err, ErrChallengeRejected) {
		return &AuthError{
			Code:           AuthErrChallengeUnavailable,
			Message:        "Mozilla/Fastly anti-bot challenge could not be completed automatically. Please use Sign in with Browser.",
			CanRetry:       true,
			SuggestBrowser: true,
			Err:            err,
		}
	}

	if errors.Is(err, ErrOAuthExchangeFailed) {
		return &AuthError{
			Code:           AuthErrOAuthExchangeFailed,
			Message:        "OAuth token exchange failed. Please retry or use Sign in with Browser.",
			CanRetry:       true,
			SuggestBrowser: true,
			Err:            err,
		}
	}

	var apiErr *fxaAPIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.Status == http.StatusTooManyRequests:
			return &AuthError{
				Code:           AuthErrRateLimited,
				Message:        "Too many sign-in attempts (HTTP 429). Please wait a moment or use Sign in with Browser.",
				CanRetry:       true,
				SuggestBrowser: true,
				Err:            err,
			}
		case apiErr.Status >= 500:
			return &AuthError{
				Code:           AuthErrServerUnavailable,
				Message:        "Mozilla authentication server is temporarily unavailable. Please try again shortly.",
				CanRetry:       true,
				SuggestBrowser: false,
				Err:            err,
			}
		case apiErr.Errno == 102 || apiErr.Errno == 103:
			return &AuthError{
				Code:           AuthErrInvalidCredentials,
				Message:        "Incorrect email or password.",
				CanRetry:       true,
				SuggestBrowser: false,
				Err:            err,
			}
		case apiErr.Errno == 125:
			return &AuthError{
				Code:           AuthErrChallengeUnavailable,
				Message:        "Mozilla blocked direct sign-in from this network. Please use Sign in with Browser.",
				CanRetry:       true,
				SuggestBrowser: true,
				Err:            err,
			}
		}
	}

	var dnsErr *net.DNSError
	var netErr net.Error
	lower := strings.ToLower(err.Error())

	if strings.Contains(lower, "socks5") || strings.Contains(lower, "proxy connect") || strings.Contains(lower, "dialing http proxy") {
		return &AuthError{
			Code:           AuthErrProxyUnavailable,
			Message:        "Upstream proxy is unavailable or rejected the connection.",
			CanRetry:       true,
			SuggestBrowser: false,
			Err:            err,
		}
	}

	if errors.As(err, &dnsErr) || errors.As(err, &netErr) || strings.Contains(lower, "no such host") || strings.Contains(lower, "connection refused") || strings.Contains(lower, "tls") {
		return &AuthError{
			Code:           AuthErrNetworkFailure,
			Message:        "Network or DNS connection to Mozilla failed. Check your internet or upstream proxy.",
			CanRetry:       true,
			SuggestBrowser: false,
			Err:            err,
		}
	}

	if strings.Contains(lower, "fastly") || strings.Contains(lower, "http 406") {
		return &AuthError{
			Code:           AuthErrChallengeUnavailable,
			Message:        "Fastly anti-bot challenge unavailable. Please use Sign in with Browser.",
			CanRetry:       true,
			SuggestBrowser: true,
			Err:            err,
		}
	}

	return &AuthError{
		Code:           AuthErrUnknown,
		Message:        RedactAuthSecrets(err.Error()),
		CanRetry:       true,
		SuggestBrowser: false,
		Err:            err,
	}
}

var (
	hex64Re      = regexp.MustCompile(`\b[0-9a-fA-F]{64}\b`)
	jsonSecretRe = regexp.MustCompile(`(?i)("?(?:access_token|refresh_token|sessionToken|password|authPW)"?\s*[:=]\s*"?)([^"\s,}]+)("?)`)
	authHeaderRe = regexp.MustCompile(`(?i)(Authorization\s*:\s*)(?:Hawk|Bearer|Basic)\s+[^\r\n]+`)
	cookieHdrRe  = regexp.MustCompile(`(?i)(Cookie\s*:\s*)[^\r\n]+`)
)

// RedactAuthSecrets strips tokens, passwords, cookies, and authorization headers from strings.
func RedactAuthSecrets(s string) string {
	s = authHeaderRe.ReplaceAllString(s, "${1}[REDACTED]")
	s = cookieHdrRe.ReplaceAllString(s, "${1}[REDACTED]")
	s = jsonSecretRe.ReplaceAllString(s, "${1}[REDACTED]${3}")
	s = hex64Re.ReplaceAllString(s, "[REDACTED_HEX64]")
	return s
}
