package vpnclient

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	BrowserStepWaitingForBrowser      = "waiting_for_browser"
	BrowserStepWaitingForVerification = "waiting_for_verification"
	BrowserStepExchangingTokens       = "exchanging_tokens"
	BrowserStepDone                   = "done"
	BrowserStepFailed                 = "failed"
	BrowserStepCancelled              = "cancelled"

	defaultBrowserSignInTimeout      = 15 * time.Minute
	defaultBrowserSignInPollInterval = 2 * time.Second
)

var (
	// ErrNotLoginWebChannelMessage signals a non-login WebChannel message (e.g. fxa_status).
	ErrNotLoginWebChannelMessage = errors.New("not a login WebChannel message")
	sessionTokenHexRe            = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// BrowserSignInURL returns the Mozilla Firefox Accounts URL for desktop browser sign-in.
func BrowserSignInURL(email string) string {
	q := url.Values{}
	q.Set("context", "fx_desktop_v3")
	q.Set("service", "sync")
	q.Set("action", "email")
	if strings.TrimSpace(email) != "" {
		q.Set("email", strings.TrimSpace(email))
	}
	return "https://accounts.firefox.com/?" + q.Encode()
}

// WebChannelLoginData holds the validated result of an fxaccounts:login WebChannel event.
type WebChannelLoginData struct {
	Email        string
	SessionToken string
	Verified     bool
}

// ValidateWebChannelMessage validates origin and schema for a WebChannel message
// forwarded from the embedded sign-in WebView.
func ValidateWebChannelMessage(origin, rawJSON string) (*WebChannelLoginData, error) {
	if strings.TrimRight(strings.ToLower(strings.TrimSpace(origin)), "/") != "https://accounts.firefox.com" {
		return nil, fmt.Errorf("untrusted WebChannel origin: %q", origin)
	}

	var envelope struct {
		ID      string `json:"id"`
		Message struct {
			Command string          `json:"command"`
			Data    json.RawMessage `json:"data"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &envelope); err != nil {
		return nil, fmt.Errorf("invalid WebChannel JSON: %w", err)
	}
	if envelope.Message.Command != "fxaccounts:login" {
		return nil, ErrNotLoginWebChannelMessage
	}

	var payload struct {
		Email        string `json:"email"`
		SessionToken string `json:"sessionToken"`
		Verified     bool   `json:"verified"`
	}
	if err := json.Unmarshal(envelope.Message.Data, &payload); err != nil {
		return nil, fmt.Errorf("invalid login payload: %w", err)
	}
	email := strings.ToLower(strings.TrimSpace(payload.Email))
	tok := strings.ToLower(strings.TrimSpace(payload.SessionToken))
	if email == "" || !sessionTokenHexRe.MatchString(tok) {
		return nil, errors.New("invalid email or sessionToken format")
	}
	return &WebChannelLoginData{
		Email:        email,
		SessionToken: tok,
		Verified:     payload.Verified,
	}, nil
}

// BrowserSignInStatus is the public, token-free status returned to the UI.
type BrowserSignInStatus struct {
	State     string `json:"state"`
	Email     string `json:"email,omitempty"`
	Step      string `json:"step"`
	Error     string `json:"error,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
}

// BrowserSignInDeps injects FxA operations and callbacks for testability.
type BrowserSignInDeps struct {
	CheckSessionVerified func(ctx context.Context, sessionToken string) (bool, error)
	ExchangeOAuth        func(ctx context.Context, sessionToken string) (*TokenResponse, error)
	DestroySession       func(ctx context.Context, sessionToken string) error
	OnSuccess            func(email string, token *TokenResponse)
	OnFinish             func()
	Logf                 func(format string, args ...any)
	PollInterval         time.Duration
}

type browserSignInSession struct {
	mu       sync.Mutex
	status   BrowserSignInStatus
	consumed bool
	expires  time.Time
	cancel   context.CancelFunc
}

// BrowserSignInManager coordinates one-time, bounded browser sign-in sessions.
type BrowserSignInManager struct {
	deps BrowserSignInDeps
	mu   sync.Mutex
	sess map[string]*browserSignInSession
}

// NewBrowserSignInManager creates a manager with production defaults for unset deps.
func NewBrowserSignInManager(deps BrowserSignInDeps) *BrowserSignInManager {
	if deps.CheckSessionVerified == nil {
		deps.CheckSessionVerified = FxaSessionStatus
	}
	if deps.ExchangeOAuth == nil {
		deps.ExchangeOAuth = FxaOAuthToken
	}
	if deps.DestroySession == nil {
		deps.DestroySession = FxaDestroySession
	}
	if deps.PollInterval <= 0 {
		deps.PollInterval = defaultBrowserSignInPollInterval
	}
	return &BrowserSignInManager{
		deps: deps,
		sess: make(map[string]*browserSignInSession),
	}
}

// Start registers a new bounded browser sign-in session with a one-time random state.
func (m *BrowserSignInManager) Start(ttl time.Duration) (BrowserSignInStatus, error) {
	if ttl <= 0 {
		ttl = defaultBrowserSignInTimeout
	}
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return BrowserSignInStatus{}, err
	}
	state := hex.EncodeToString(b[:])
	ctx, cancel := context.WithTimeout(context.Background(), ttl)

	s := &browserSignInSession{
		status: BrowserSignInStatus{
			State: state,
			Step:  BrowserStepWaitingForBrowser,
		},
		expires: time.Now().Add(ttl),
		cancel:  cancel,
	}

	m.mu.Lock()
	m.sess[state] = s
	m.mu.Unlock()

	// Watch context expiration so timed-out sessions transition cleanly.
	go func() {
		<-ctx.Done()
		s.mu.Lock()
		if !s.consumed && (s.status.Step == BrowserStepWaitingForBrowser) {
			s.status.Step = BrowserStepFailed
			s.status.Error = "Browser sign-in timed out."
			s.status.ErrorCode = AuthErrNetworkFailure
			s.consumed = true
			if m.deps.OnFinish != nil {
				go m.deps.OnFinish()
			}
		}
		s.mu.Unlock()
	}()

	return s.status, nil
}

// Complete consumes the one-time state, validates the sessionToken in memory,
// waits for Mozilla verification, exchanges OAuth tokens, and destroys the sessionToken.
func (m *BrowserSignInManager) Complete(state, email, sessionToken string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	sessionToken = strings.ToLower(strings.TrimSpace(sessionToken))
	if email == "" || !sessionTokenHexRe.MatchString(sessionToken) {
		return errors.New("invalid email or session token")
	}

	m.mu.Lock()
	s, ok := m.sess[state]
	m.mu.Unlock()
	if !ok {
		return errors.New("unknown or expired browser sign-in state")
	}

	s.mu.Lock()
	if s.consumed || time.Now().After(s.expires) {
		s.mu.Unlock()
		return errors.New("browser sign-in state already consumed or expired")
	}
	s.consumed = true
	s.status.Email = email
	s.status.Step = BrowserStepWaitingForVerification
	s.mu.Unlock()

	go m.finishSession(s, email, sessionToken)
	return nil
}

func (m *BrowserSignInManager) logf(format string, args ...any) {
	if m.deps.Logf != nil {
		m.deps.Logf(format, args...)
	}
}

func (m *BrowserSignInManager) finishSession(s *browserSignInSession, email, sessionToken string) {
	defer func() {
		// Always attempt to destroy the temporary FxA session token.
		dCtx, dCancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = m.deps.DestroySession(dCtx, sessionToken)
		dCancel()
		s.cancel()
		if m.deps.OnFinish != nil {
			m.deps.OnFinish()
		}
	}()

	remaining := time.Until(s.expires)
	if remaining <= 0 {
		remaining = time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), remaining)
	defer cancel()

	m.logf("Browser Sign-In: WebChannel login received for %s; checking Mozilla session verification", email)

	// Wait for Mozilla to confirm the session (email link/code or TOTP).
	loggedPending := false
	for {
		verified, err := m.deps.CheckSessionVerified(ctx, sessionToken)
		if err == nil && verified {
			break
		}
		if err != nil && errors.Is(err, ErrReauthRequired) {
			m.logf("Browser Sign-In: Mozilla rejected session verification: %s", RedactAuthSecrets(err.Error()))
			m.failSession(s, AuthErrInvalidCredentials, "Mozilla rejected the sign-in session. Please try again.")
			return
		}
		if !loggedPending {
			if err != nil {
				m.logf("Browser Sign-In: session verification check pending/transient (%s)", RedactAuthSecrets(err.Error()))
			} else {
				m.logf("Browser Sign-In: session verification pending user confirmation")
			}
			loggedPending = true
		}
		if ctx.Err() != nil {
			m.logf("Browser Sign-In: timed out waiting for Mozilla session confirmation")
			m.failSession(s, AuthErrNetworkFailure, "Timed out waiting for Mozilla session confirmation.")
			return
		}
		select {
		case <-ctx.Done():
			m.logf("Browser Sign-In: cancelled or timed out during verification wait")
			m.failSession(s, AuthErrNetworkFailure, "Browser sign-in cancelled or timed out.")
			return
		case <-time.After(m.deps.PollInterval):
		}
	}

	s.mu.Lock()
	if s.status.Step == BrowserStepCancelled {
		s.mu.Unlock()
		return
	}
	s.status.Step = BrowserStepExchangingTokens
	s.mu.Unlock()

	tok, err := m.deps.ExchangeOAuth(ctx, sessionToken)
	if err != nil {
		ae := ClassifyAuthError(fmt.Errorf("%w: %v", ErrOAuthExchangeFailed, err))
		m.logf("Browser Sign-In: OAuth token exchange failed (%s): %s", ae.Code, RedactAuthSecrets(err.Error()))
		m.failSession(s, ae.Code, ae.Message)
		return
	}

	if m.deps.OnSuccess != nil {
		m.deps.OnSuccess(email, tok)
	}

	s.mu.Lock()
	s.status.Step = BrowserStepDone
	s.mu.Unlock()
}

func (m *BrowserSignInManager) failSession(s *browserSignInSession, code, msg string) {
	s.mu.Lock()
	if s.status.Step != BrowserStepCancelled {
		s.status.Step = BrowserStepFailed
		s.status.ErrorCode = code
		s.status.Error = RedactAuthSecrets(msg)
	}
	s.mu.Unlock()
}

// Status returns the current token-free status for state.
func (m *BrowserSignInManager) Status(state string) (BrowserSignInStatus, bool) {
	m.mu.Lock()
	s, ok := m.sess[state]
	m.mu.Unlock()
	if !ok {
		return BrowserSignInStatus{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status, true
}

// Cancel cancels an active browser sign-in session.
func (m *BrowserSignInManager) Cancel(state string) {
	m.CancelWithReason(state, "")
}

// CancelWithReason cancels an active session and records a safe diagnostic reason.
func (m *BrowserSignInManager) CancelWithReason(state, reason string) {
	m.mu.Lock()
	s, ok := m.sess[state]
	m.mu.Unlock()
	if !ok {
		return
	}
	s.mu.Lock()
	if s.status.Step != BrowserStepDone && s.status.Step != BrowserStepFailed {
		if reason == "webview2_startup_failed" {
			s.status.Step = BrowserStepFailed
			s.status.ErrorCode = AuthErrUnknown
			s.status.Error = "Embedded WebView2 sign-in window failed to start."
			m.logf("Browser Sign-In: WebView2 startup failed")
		} else {
			s.status.Step = BrowserStepCancelled
			if reason != "" {
				m.logf("Browser Sign-In: cancelled (%s)", RedactAuthSecrets(reason))
			}
		}
		s.consumed = true
	}
	s.mu.Unlock()
	s.cancel()
	if m.deps.OnFinish != nil {
		m.deps.OnFinish()
	}
}
