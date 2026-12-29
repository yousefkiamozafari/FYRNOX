package main

import (
	"path/filepath"
	"testing"
)

func TestNormalizeTheme(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "ember"},
		{"dark", "ember"},
		{"light", "ember"},
		{"DARK", "ember"},
		{"Light", "ember"},
		{"ember", "ember"},
		{"midnight", "midnight"},
		{"MIDNIGHT", "midnight"},
		{"arctic", "arctic"},
		{" Arctic ", "arctic"},
		{"emerald", "emerald"},
		{"obsidian", "ember"},
		{"unknown-theme", "ember"},
	}
	for _, tc := range cases {
		if got := normalizeTheme(tc.in); got != tc.want {
			t.Errorf("normalizeTheme(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLoadSettingsFile_ThemeNormalization(t *testing.T) {
	dir := t.TempDir()

	// Legacy file without theme field defaults to ember
	noTheme := filepath.Join(dir, "no_theme.json")
	if _, err := saveSettingsFile(noTheme, VpnSettings{SocksPort: 20808, HttpPort: 20809}); err != nil {
		t.Fatalf("saveSettingsFile failed: %v", err)
	}
	got, err := loadSettingsFile(noTheme)
	if err != nil {
		t.Fatalf("loadSettingsFile failed: %v", err)
	}
	if got.Theme != "ember" {
		t.Errorf("missing theme = %q, want %q", got.Theme, "ember")
	}

	// Legacy light/dark values normalize to ember
	for _, legacy := range []string{"light", "dark"} {
		p := filepath.Join(dir, legacy+".json")
		if _, err := saveSettingsFile(p, VpnSettings{SocksPort: 20808, HttpPort: 20809, Theme: legacy}); err != nil {
			t.Fatalf("saveSettingsFile(%s) failed: %v", legacy, err)
		}
		got, err := loadSettingsFile(p)
		if err != nil {
			t.Fatalf("loadSettingsFile(%s) failed: %v", legacy, err)
		}
		if got.Theme != "ember" {
			t.Errorf("legacy %q normalized to %q, want %q", legacy, got.Theme, "ember")
		}
	}

	// Valid theme persists cleanly
	arcticPath := filepath.Join(dir, "arctic.json")
	if _, err := saveSettingsFile(arcticPath, VpnSettings{SocksPort: 20808, HttpPort: 20809, Theme: "arctic"}); err != nil {
		t.Fatalf("saveSettingsFile(arctic) failed: %v", err)
	}
	got, err = loadSettingsFile(arcticPath)
	if err != nil {
		t.Fatalf("loadSettingsFile(arctic) failed: %v", err)
	}
	if got.Theme != "arctic" {
		t.Errorf("arctic theme = %q, want %q", got.Theme, "arctic")
	}
}

func TestDefaultSettings_ThemeIsEmber(t *testing.T) {
	s := defaultSettings()
	if s.Theme != "ember" {
		t.Fatalf("defaultSettings().Theme = %q, want %q", s.Theme, "ember")
	}
}
