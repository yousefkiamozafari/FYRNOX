package vpnclient

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestValidateWebChannelMessage(t *testing.T) {
	tok := strings.Repeat("0a", 32)
	validJSON := `{"id":"accounts.firefox.com","message":{"command":"fxaccounts:login","data":{"email":"user@example.com","sessionToken":"` + tok + `","verified":true}}}`

	// Untrusted origin must be rejected.
	if _, err := ValidateWebChannelMessage("https://evil.example.com", validJSON); err == nil {
		t.Fatal("expected untrusted origin to be rejected")
	}

	// Non-login command must be ignored/rejected cleanly.
	statusJSON := `{"id":"accounts.firefox.com","message":{"command":"fxaccounts:fxa_status","messageId":1}}`
	if _, err := ValidateWebChannelMessage("https://accounts.firefox.com", statusJSON); !errors.Is(err, ErrNotLoginWebChannelMessage) {
		t.Fatalf("expected ErrNotLoginWebChannelMessage, got %v", err)
	}

	// Invalid sessionToken format must be rejected.
	badTokJSON := `{"id":"accounts.firefox.com","message":{"command":"fxaccounts:login","data":{"email":"user@example.com","sessionToken":"not-hex"}}}`
	if _, err := ValidateWebChannelMessage("https://accounts.firefox.com", badTokJSON); err == nil {
		t.Fatal("expected malformed sessionToken to be rejected")
	}

	// Valid message must succeed.
	msg, err := ValidateWebChannelMessage("https://accounts.firefox.com", validJSON)
	if err != nil {
		t.Fatalf("expected valid WebChannel message, got %v", err)
	}
	if msg.Email != "user@example.com" || msg.SessionToken != tok {
		t.Fatalf("unexpected parsed result: %+v", msg)
	}
}

func TestBrowserSignInManager_OneTimeStateVerificationAndDestroy(t *testing.T) {
	var statusCalls atomic.Int32
	var destroyCalls atomic.Int32
	var exchanged atomic.Int32

	deps := BrowserSignInDeps{
		CheckSessionVerified: func(ctx context.Context, sessionToken string) (bool, error) {
			n := statusCalls.Add(1)
			return n >= 2, nil // false first, then verified=true
		},
		ExchangeOAuth: func(ctx context.Context, sessionToken string) (*TokenResponse, error) {
			exchanged.Add(1)
			return &TokenResponse{AccessToken: "at-synthetic", RefreshToken: "rt-synthetic", ExpiresIn: 3600}, nil
		},
		DestroySession: func(ctx context.Context, sessionToken string) error {
			destroyCalls.Add(1)
			return nil
		},
		PollInterval: 10 * time.Millisecond,
	}

	mgr := NewBrowserSignInManager(deps)
	sess, err := mgr.Start(5 * time.Second)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if len(sess.State) < 32 {
		t.Fatalf("expected random state >= 32 chars, got %q", sess.State)
	}

	tok := strings.Repeat("ef", 32)
	// Invalid state rejected.
	if err := mgr.Complete("wrong-state", "user@example.com", tok); err == nil {
		t.Fatal("expected wrong state to be rejected")
	}

	// Valid one-time completion succeeds.
	if err := mgr.Complete(sess.State, "user@example.com", tok); err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	// Replay of same state must be rejected.
	if err := mgr.Complete(sess.State, "user@example.com", tok); err == nil {
		t.Fatal("expected one-time state replay to be rejected")
	}

	// Wait for completion.
	deadline := time.Now().Add(2 * time.Second)
	var final BrowserSignInStatus
	for time.Now().Before(deadline) {
		final, _ = mgr.Status(sess.State)
		if final.Step == BrowserStepDone || final.Step == BrowserStepFailed {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if final.Step != BrowserStepDone {
		t.Fatalf("expected step done, got %+v", final)
	}
	if exchanged.Load() != 1 {
		t.Fatalf("expected 1 OAuth exchange, got %d", exchanged.Load())
	}
	if destroyCalls.Load() != 1 {
		t.Fatalf("expected temporary FxA session to be destroyed once, got %d", destroyCalls.Load())
	}
}

func TestBrowserSignInManager_CancelAndTimeout(t *testing.T) {
	mgr := NewBrowserSignInManager(BrowserSignInDeps{
		PollInterval: 10 * time.Millisecond,
	})
	sess, err := mgr.Start(50 * time.Millisecond)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(80 * time.Millisecond)
	st, ok := mgr.Status(sess.State)
	if !ok {
		t.Fatal("expected status to exist")
	}
	if st.Step != BrowserStepFailed && st.Step != BrowserStepCancelled {
		t.Fatalf("expected expired session to be failed/cancelled, got %s", st.Step)
	}
	if err := mgr.Complete(sess.State, "user@example.com", strings.Repeat("12", 32)); err == nil {
		t.Fatal("expected expired session Complete to fail")
	}

	sess2, _ := mgr.Start(5 * time.Second)
	mgr.Cancel(sess2.State)
	st2, _ := mgr.Status(sess2.State)
	if st2.Step != BrowserStepCancelled {
		t.Fatalf("expected cancelled step, got %s", st2.Step)
	}
}

func TestBrowserSignInManager_SessionVerificationRejectedFailsFast(t *testing.T) {
	var logs []string
	mgr := NewBrowserSignInManager(BrowserSignInDeps{
		CheckSessionVerified: func(ctx context.Context, sessionToken string) (bool, error) {
			return false, ErrReauthRequired
		},
		DestroySession: func(ctx context.Context, sessionToken string) error {
			return nil
		},
		Logf: func(format string, args ...any) {
			logs = append(logs, format)
		},
		PollInterval: 5 * time.Second, // long interval proves fast-fail
	})

	sess, err := mgr.Start(30 * time.Second)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := mgr.Complete(sess.State, "user@example.com", strings.Repeat("cd", 32)); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	var st BrowserSignInStatus
	for time.Now().Before(deadline) {
		st, _ = mgr.Status(sess.State)
		if st.Step == BrowserStepFailed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.Step != BrowserStepFailed {
		t.Fatalf("expected fast fail on rejected session, got %+v", st)
	}
	if len(logs) == 0 {
		t.Fatal("expected diagnostic log entries")
	}
}
