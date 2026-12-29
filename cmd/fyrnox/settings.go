package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// normalizeTheme maps legacy or unknown theme names cleanly to the default "ember" theme.
func normalizeTheme(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "midnight":
		return "midnight"
	case "arctic":
		return "arctic"
	case "emerald":
		return "emerald"
	case "ember":
		return "ember"
	default:
		return "ember"
	}
}

func boolPtr(v bool) *bool { return &v }

func (s VpnSettings) autoCheckUpdatesEnabled() bool {
	if s.AutoCheckUpdates == nil {
		return true
	}
	return *s.AutoCheckUpdates
}

func normalizeHostList(list []string, limit int) []string {
	if len(list) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, raw := range list {
		h := strings.TrimSpace(raw)
		if h == "" {
			continue
		}
		key := strings.ToLower(h)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, h)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func defaultSettings() VpnSettings {
	return VpnSettings{
		SocksPort:          20808,
		HttpPort:           20809,
		UseSystemProxy:     true,
		EnableTunMode:      false,
		UseH3:              false,
		TlsFragmentation:   false, // false = Adaptive Fallback (Default); true = Forced Fragmentation
		BypassRules:        "<local>;localhost;127.*;10.*;172.16.*;192.168.*",
		DirectIranTraffic:  true,
		SplitTunnelEnabled: false,
		SplitTunnelMode:    "bypass",
		SplitTunnelApps:    nil,
		GamingMode:         false,
		IPProtocol:         "dual", // "dual", "ipv4", "ipv6"
		KillSwitch:         false,
		AutoReconnect:      true,
		Theme:              "ember",
		MinimizeToTray:     false,
		StartWithWindows:   false,
		AutoCheckUpdates:   boolPtr(true),
		FavoriteServers:    nil,
		RecentServers:      nil,
	}
}

func getSettingsFilePath() string {
	return filepath.Join(getAppDataDir(), "settings.json")
}

func loadSettings() VpnSettings {
	s := defaultSettings()
	data, err := os.ReadFile(getSettingsFilePath())
	if err != nil {
		return s
	}

	var loaded VpnSettings
	if err := json.Unmarshal(data, &loaded); err != nil {
		return s
	}

	// Apply loaded values with fallback validation
	if loaded.SocksPort <= 0 {
		loaded.SocksPort = 20808
	}
	if loaded.HttpPort <= 0 {
		loaded.HttpPort = 20809
	}
	if loaded.IPProtocol == "" {
		loaded.IPProtocol = "dual"
	}
	loaded.Theme = normalizeTheme(loaded.Theme)
	if loaded.AutoCheckUpdates == nil {
		loaded.AutoCheckUpdates = boolPtr(true)
	}
	loaded.FavoriteServers = normalizeHostList(loaded.FavoriteServers, maxFavoriteServers)
	loaded.RecentServers = normalizeHostList(loaded.RecentServers, maxRecentServers)
	return loaded
}

func saveSettings(s VpnSettings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(getSettingsFilePath(), data, 0644)
}

func loadSettingsFile(path string) (VpnSettings, error) {
	s := defaultSettings()
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(data, &s)
	s.Theme = normalizeTheme(s.Theme)
	if s.AutoCheckUpdates == nil {
		s.AutoCheckUpdates = boolPtr(true)
	}
	s.FavoriteServers = normalizeHostList(s.FavoriteServers, maxFavoriteServers)
	s.RecentServers = normalizeHostList(s.RecentServers, maxRecentServers)
	return s, err
}

func saveSettingsFile(path string, s VpnSettings) ([]byte, error) {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return data, os.WriteFile(path, data, 0644)
}
