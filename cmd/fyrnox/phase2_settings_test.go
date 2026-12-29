package main

import (
	"path/filepath"
	"testing"
)

func TestDefaultSettings_Phase2Defaults(t *testing.T) {
	s := defaultSettings()
	if s.MinimizeToTray {
		t.Errorf("MinimizeToTray default = true, want false (opt-in)")
	}
	if s.StartWithWindows {
		t.Errorf("StartWithWindows default = true, want false")
	}
	if !s.autoCheckUpdatesEnabled() {
		t.Errorf("AutoCheckUpdates default = false, want true")
	}
	if len(s.FavoriteServers) != 0 {
		t.Errorf("FavoriteServers default = %v, want empty", s.FavoriteServers)
	}
}

func TestLoadSettingsFile_Phase2PersistenceAndLegacyDefault(t *testing.T) {
	dir := t.TempDir()

	// Legacy JSON without auto_check_updates defaults to true
	legacyPath := filepath.Join(dir, "legacy.json")
	if _, err := saveSettingsFile(legacyPath, VpnSettings{SocksPort: 20808, HttpPort: 20809, Theme: "ember"}); err != nil {
		t.Fatalf("saveSettingsFile: %v", err)
	}
	got, err := loadSettingsFile(legacyPath)
	if err != nil {
		t.Fatalf("loadSettingsFile: %v", err)
	}
	if !got.autoCheckUpdatesEnabled() {
		t.Errorf("legacy AutoCheckUpdates = false, want true")
	}
	if got.MinimizeToTray {
		t.Errorf("legacy MinimizeToTray = true, want false")
	}

	// Explicit false for auto_check_updates is preserved
	f := false
	customPath := filepath.Join(dir, "custom.json")
	in := VpnSettings{
		SocksPort:        20808,
		HttpPort:         20809,
		Theme:            "arctic",
		MinimizeToTray:   true,
		StartWithWindows: true,
		AutoCheckUpdates: &f,
		FavoriteServers:  []string{"muc139.m1.fastly-masque.net", "muc139.m1.fastly-masque.net", "  ", "eglc860.m1.fastly-masque.net"},
		RecentServers:    []string{"lfpb115.m1.fastly-masque.net"},
	}
	if _, err := saveSettingsFile(customPath, in); err != nil {
		t.Fatalf("saveSettingsFile(custom): %v", err)
	}
	got, err = loadSettingsFile(customPath)
	if err != nil {
		t.Fatalf("loadSettingsFile(custom): %v", err)
	}
	if !got.MinimizeToTray || !got.StartWithWindows {
		t.Errorf("expected MinimizeToTray=true and StartWithWindows=true, got %+v", got)
	}
	if got.autoCheckUpdatesEnabled() {
		t.Errorf("explicit AutoCheckUpdates=false was overwritten to true")
	}
	if len(got.FavoriteServers) != 2 {
		t.Errorf("expected deduped FavoriteServers len 2, got %v", got.FavoriteServers)
	}
}
