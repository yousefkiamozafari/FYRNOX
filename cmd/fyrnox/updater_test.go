package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestCompareSemVer(t *testing.T) {
	cases := []struct {
		a, b    string
		want    int
		wantErr bool
	}{
		{"1.2.0", "1.3.0", -1, false},
		{"v1.3.0", "1.2.0", 1, false},
		{"v1.2.0", "1.2.0", 0, false},
		{"1.2.0-beta.1", "1.2.0", -1, false},
		{"1.2.0", "1.2.0-rc.1", 1, false},
		{"1.2.0-alpha.1", "1.2.0-alpha.2", -1, false},
		{"1.10.0", "1.9.9", 1, false},
		{"not-a-semver", "1.2.0", 0, true},
		{"1.2", "1.2.0", 0, true},
	}
	for _, tc := range cases {
		got, err := compareSemVer(tc.a, tc.b)
		if tc.wantErr {
			if err == nil {
				t.Errorf("compareSemVer(%q, %q) expected error, got nil", tc.a, tc.b)
			}
			continue
		}
		if err != nil {
			t.Errorf("compareSemVer(%q, %q) unexpected err: %v", tc.a, tc.b, err)
			continue
		}
		if got != tc.want {
			t.Errorf("compareSemVer(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestValidateReleaseURL(t *testing.T) {
	good := "https://github.com/yousefkiamozafari/FYRNOX/releases/tag/v1.3.0"
	if !isAllowedReleaseURL(good) {
		t.Errorf("expected allowed URL: %s", good)
	}
	bad := []string{
		"",
		"http://github.com/yousefkiamozafari/FYRNOX/releases/tag/v1.3.0",
		"https://evil.example/yousefkiamozafari/FYRNOX/releases/tag/v1.3.0",
		"https://github.com/other/repo/releases/tag/v1.3.0",
		"https://github.com/yousefkiamozafari/FYRNOX/releases/../../other/repo/releases/tag/v1.0.0",
		"https://user@github.com/yousefkiamozafari/FYRNOX/releases/tag/v1.3.0",
		"https://github.com/yousefkiamozafari/FYRNOX/releases\\..\\evil",
		"javascript:alert(1)",
	}
	for _, u := range bad {
		if isAllowedReleaseURL(u) {
			t.Errorf("expected rejected URL: %q", u)
		}
	}
}

func TestUpdateChecker_States(t *testing.T) {
	dir := t.TempDir()

	// 1. Newer release available
	srvNew := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v1.4.0",
			"html_url":     "https://github.com/yousefkiamozafari/FYRNOX/releases/tag/v1.4.0",
			"published_at": "2026-12-28T00:00:00Z",
			"draft":        false,
			"prerelease":   false,
		})
	}))
	defer srvNew.Close()

	uc := newUpdateChecker(updateCheckerConfig{
		CurrentVersion: "1.2.0",
		APIURL:         srvNew.URL,
		CachePath:      filepath.Join(dir, "cache_new.json"),
		HTTPClient:     srvNew.Client(),
		TTL:            6 * time.Hour,
	})
	st := uc.Check(true)
	if !st.UpdateAvailable || st.State != "available" || st.LatestVersion != "1.4.0" {
		t.Fatalf("unexpected available status: %+v", st)
	}

	// 2. Rate limited (403 and 429)
	for _, code := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		srvRL := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		ucRL := newUpdateChecker(updateCheckerConfig{
			CurrentVersion: "1.2.0",
			APIURL:         srvRL.URL,
			CachePath:      filepath.Join(dir, "cache_rl.json"),
			HTTPClient:     srvRL.Client(),
		})
		stRL := ucRL.Check(true)
		srvRL.Close()
		if stRL.State != "rate_limited" || stRL.UpdateAvailable {
			t.Fatalf("code %d: got %+v, want rate_limited", code, stRL)
		}
	}

	// 3. Offline / unreachable
	ucOff := newUpdateChecker(updateCheckerConfig{
		CurrentVersion: "1.2.0",
		APIURL:         "http://127.0.0.1:1/unreachable",
		CachePath:      filepath.Join(dir, "cache_off.json"),
		HTTPClient:     &http.Client{Timeout: 300 * time.Millisecond},
	})
	stOff := ucOff.Check(true)
	if stOff.State != "offline" || stOff.UpdateAvailable {
		t.Fatalf("expected offline, got %+v", stOff)
	}
}
