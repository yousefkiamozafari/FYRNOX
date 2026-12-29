package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	vpnclient "firefox-vpn-client"
)

const (
	githubLatestReleaseURL = "https://api.github.com/repos/yousefkiamozafari/FYRNOX/releases/latest"
	projectReadmeURL       = "https://github.com/yousefkiamozafari/FYRNOX#readme"
	defaultUpdateCacheTTL  = 6 * time.Hour
	defaultUpdateTimeout   = 8 * time.Second
)

type UpdateStatus struct {
	CurrentVersion  string    `json:"current_version"`
	LatestVersion   string    `json:"latest_version,omitempty"`
	UpdateAvailable bool      `json:"update_available"`
	ReleaseURL      string    `json:"release_url,omitempty"`
	ReadmeURL       string    `json:"readme_url,omitempty"`
	PublishedAt     string    `json:"published_at,omitempty"`
	State           string    `json:"state"` // "idle" | "checking" | "up_to_date" | "available" | "offline" | "rate_limited" | "error"
	CheckedAt       time.Time `json:"checked_at,omitempty"`
	Message         string    `json:"message,omitempty"`
}

type semVer struct {
	major int
	minor int
	patch int
	pre   string
}

func parseSemVer(raw string) (semVer, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semVer{}, fmt.Errorf("invalid semver %q", raw)
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	pat, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || maj < 0 || min < 0 || pat < 0 {
		return semVer{}, fmt.Errorf("invalid semver numbers %q", raw)
	}
	return semVer{major: maj, minor: min, patch: pat, pre: pre}, nil
}

func comparePreRelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	n := len(ap)
	if len(bp) < n {
		n = len(bp)
	}
	for i := 0; i < n; i++ {
		if ap[i] == bp[i] {
			continue
		}
		ai, aErr := strconv.Atoi(ap[i])
		bi, bErr := strconv.Atoi(bp[i])
		if aErr == nil && bErr == nil {
			if ai < bi {
				return -1
			}
			return 1
		}
		if aErr == nil {
			return -1
		}
		if bErr == nil {
			return 1
		}
		if ap[i] < bp[i] {
			return -1
		}
		return 1
	}
	if len(ap) < len(bp) {
		return -1
	}
	if len(ap) > len(bp) {
		return 1
	}
	return 0
}

func compareSemVer(a, b string) (int, error) {
	va, err := parseSemVer(a)
	if err != nil {
		return 0, err
	}
	vb, err := parseSemVer(b)
	if err != nil {
		return 0, err
	}
	switch {
	case va.major != vb.major:
		if va.major < vb.major {
			return -1, nil
		}
		return 1, nil
	case va.minor != vb.minor:
		if va.minor < vb.minor {
			return -1, nil
		}
		return 1, nil
	case va.patch != vb.patch:
		if va.patch < vb.patch {
			return -1, nil
		}
		return 1, nil
	default:
		return comparePreRelease(va.pre, vb.pre), nil
	}
}

func isAllowedReleaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.RawQuery != "" {
		return false
	}
	if strings.Contains(u.Path, "\\") || strings.Contains(u.Path, "..") {
		return false
	}
	cleaned := path.Clean(u.Path)
	if cleaned == "/yousefkiamozafari/FYRNOX" {
		switch strings.ToLower(u.Fragment) {
		case "", "readme", "english", "persian":
			return true
		default:
			return false
		}
	}
	return strings.HasPrefix(cleaned, "/yousefkiamozafari/FYRNOX/releases/")
}

type updateCheckerConfig struct {
	CurrentVersion string
	APIURL         string
	CachePath      string
	HTTPClient     *http.Client
	TTL            time.Duration
}

type UpdateChecker struct {
	mu      sync.Mutex
	cfg     updateCheckerConfig
	status  UpdateStatus
	checked bool
}

func newUpdateChecker(cfg updateCheckerConfig) *UpdateChecker {
	if cfg.CurrentVersion == "" {
		cfg.CurrentVersion = AppVersion
	}
	if cfg.APIURL == "" {
		cfg.APIURL = githubLatestReleaseURL
	}
	if cfg.CachePath == "" {
		cfg.CachePath = filepath.Join(getAppDataDir(), "update_cache.json")
	}
	if cfg.TTL <= 0 {
		cfg.TTL = defaultUpdateCacheTTL
	}
	uc := &UpdateChecker{
		cfg: cfg,
		status: UpdateStatus{
			CurrentVersion: cfg.CurrentVersion,
			State:          "idle",
		},
	}
	uc.loadCache()
	return uc
}

var globalUpdateChecker = newUpdateChecker(updateCheckerConfig{})

func (uc *UpdateChecker) loadCache() {
	data, err := os.ReadFile(uc.cfg.CachePath)
	if err != nil {
		return
	}
	var cached UpdateStatus
	if err := json.Unmarshal(data, &cached); err != nil {
		return
	}
	cached.CurrentVersion = uc.cfg.CurrentVersion
	if cached.LatestVersion != "" {
		if cmp, err := compareSemVer(cached.LatestVersion, uc.cfg.CurrentVersion); err == nil {
			cached.UpdateAvailable = cmp > 0
		} else {
			cached.UpdateAvailable = false
		}
	}
	if cached.ReleaseURL != "" && !isAllowedReleaseURL(cached.ReleaseURL) {
		cached.ReleaseURL = ""
		cached.UpdateAvailable = false
	}
	if cached.ReadmeURL != "" && !isAllowedReleaseURL(cached.ReadmeURL) {
		cached.ReadmeURL = ""
	}
	if cached.UpdateAvailable && cached.ReadmeURL == "" {
		cached.ReadmeURL = projectReadmeURL
	}
	uc.status = cached
	uc.checked = !cached.CheckedAt.IsZero()
}

func (uc *UpdateChecker) saveCacheLocked() {
	data, err := json.MarshalIndent(uc.status, "", "  ")
	if err != nil {
		return
	}
	tmp := uc.cfg.CachePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err == nil {
		_ = os.Rename(tmp, uc.cfg.CachePath)
	}
}

func (uc *UpdateChecker) Status() UpdateStatus {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	return uc.status
}

func (uc *UpdateChecker) httpClient() *http.Client {
	if uc.cfg.HTTPClient != nil {
		return uc.cfg.HTTPClient
	}
	return &http.Client{
		Transport: vpnclient.ControlPlaneTransport(),
		Timeout:   defaultUpdateTimeout,
	}
}

// Check queries GitHub Releases API asynchronously-safe with bounded timeout and 6h cache.
func (uc *UpdateChecker) Check(force bool) UpdateStatus {
	uc.mu.Lock()
	if !force && uc.checked && time.Since(uc.status.CheckedAt) < uc.cfg.TTL {
		st := uc.status
		uc.mu.Unlock()
		return st
	}
	apiURL := uc.cfg.APIURL
	curVer := uc.cfg.CurrentVersion
	client := uc.httpClient()
	uc.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), defaultUpdateTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return uc.recordFailure("error", fmt.Sprintf("Invalid update URL: %v", err))
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "FYRNOX/"+curVer)

	resp, err := client.Do(req)
	if err != nil {
		return uc.recordFailure("offline", "Could not reach GitHub Releases (offline or blocked)")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return uc.recordFailure("rate_limited", "GitHub API rate limit reached; try again later")
	}
	if resp.StatusCode != http.StatusOK {
		return uc.recordFailure("error", fmt.Sprintf("GitHub API returned HTTP %d", resp.StatusCode))
	}

	var payload struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return uc.recordFailure("error", "Could not parse GitHub release metadata")
	}
	if payload.Draft || payload.Prerelease || strings.TrimSpace(payload.TagName) == "" {
		return uc.recordSuccess(UpdateStatus{
			CurrentVersion:  curVer,
			UpdateAvailable: false,
			State:           "up_to_date",
			CheckedAt:       time.Now().UTC(),
			Message:         "You are on the latest stable release",
		})
	}

	latest := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(payload.TagName), "v"), "V")
	cmp, err := compareSemVer(latest, curVer)
	if err != nil {
		return uc.recordFailure("error", fmt.Sprintf("Invalid release version %q", payload.TagName))
	}
	if !isAllowedReleaseURL(payload.HTMLURL) {
		return uc.recordFailure("error", "Release URL failed origin validation")
	}

	avail := cmp > 0
	state := "up_to_date"
	msg := fmt.Sprintf("FYRNOX v%s is up to date", curVer)
	readmeURL := ""
	if avail {
		state = "available"
		msg = fmt.Sprintf("FYRNOX v%s is available on GitHub", latest)
		readmeURL = projectReadmeURL
	}
	return uc.recordSuccess(UpdateStatus{
		CurrentVersion:  curVer,
		LatestVersion:   latest,
		UpdateAvailable: avail,
		ReleaseURL:      payload.HTMLURL,
		ReadmeURL:       readmeURL,
		PublishedAt:     payload.PublishedAt,
		State:           state,
		CheckedAt:       time.Now().UTC(),
		Message:         msg,
	})
}

func (uc *UpdateChecker) recordSuccess(st UpdateStatus) UpdateStatus {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	uc.status = st
	uc.checked = true
	uc.saveCacheLocked()
	return st
}

func (uc *UpdateChecker) recordFailure(state, msg string) UpdateStatus {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	uc.status.CurrentVersion = uc.cfg.CurrentVersion
	uc.status.State = state
	uc.status.Message = msg
	uc.status.CheckedAt = time.Now().UTC()
	if state == "rate_limited" || state == "offline" {
		uc.checked = true
	}
	uc.status.UpdateAvailable = false
	uc.saveCacheLocked()
	return uc.status
}

var errInvalidReleaseURL = errors.New("URL must point to github.com/yousefkiamozafari/FYRNOX README or releases")
