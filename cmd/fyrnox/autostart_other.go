//go:build !windows

package main

import "strings"

const autoStartValueName = "Fyrnox"

type autoStartStore interface {
	SetString(name, val string) error
	GetString(name string) (string, error)
	Delete(name string) error
}

func buildAutoStartCommand(exePath string, minimized bool) string {
	quoted := `"` + strings.Trim(strings.TrimSpace(exePath), `"`) + `"`
	if minimized {
		return quoted + " --minimized"
	}
	return quoted
}

func applyAutoStartWithStore(store autoStartStore, enabled bool, exePath string, minimized bool) error {
	if !enabled {
		return store.Delete(autoStartValueName)
	}
	return store.SetString(autoStartValueName, buildAutoStartCommand(exePath, minimized))
}

func SetAutoStart(enabled, minimized bool) error {
	return nil
}

func SyncAutoStartCommand(enabled, minimized bool) {}

func openExternalURL(_ string) error { return nil }
