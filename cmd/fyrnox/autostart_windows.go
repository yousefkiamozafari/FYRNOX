//go:build windows

package main

import (
	"errors"
	"os"
	"strings"

	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	autoStartRegPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueName = "Fyrnox"
)

type autoStartStore interface {
	SetString(name, val string) error
	GetString(name string) (string, error)
	Delete(name string) error
}

type winRunKeyStore struct {
	key registry.Key
}

func (w *winRunKeyStore) SetString(name, val string) error {
	return w.key.SetStringValue(name, val)
}

func (w *winRunKeyStore) GetString(name string) (string, error) {
	v, _, err := w.key.GetStringValue(name)
	return v, err
}

func (w *winRunKeyStore) Delete(name string) error {
	return w.key.DeleteValue(name)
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
		err := store.Delete(autoStartValueName)
		if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	cmd := buildAutoStartCommand(exePath, minimized)
	return store.SetString(autoStartValueName, cmd)
}

// SetAutoStart updates HKCU\Software\Microsoft\Windows\CurrentVersion\Run\Fyrnox.
func SetAutoStart(enabled, minimized bool) error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	access := uint32(registry.QUERY_VALUE | registry.SET_VALUE)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, autoStartRegPath, access)
	if err != nil {
		return err
	}
	defer k.Close()
	return applyAutoStartWithStore(&winRunKeyStore{key: k}, enabled, exePath, minimized)
}

// SyncAutoStartCommand refreshes the Run entry path if Start with Windows is already enabled.
func SyncAutoStartCommand(enabled, minimized bool) {
	if !enabled {
		return
	}
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, autoStartRegPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	want := buildAutoStartCommand(exePath, minimized)
	cur, _, _ := k.GetStringValue(autoStartValueName)
	if cur != want {
		_ = k.SetStringValue(autoStartValueName, want)
	}
}

func openExternalURL(target string) error {
	urlPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	openVerb, _ := syscall.UTF16PtrFromString("open")
	return windows.ShellExecute(0, openVerb, urlPtr, nil, nil, windows.SW_SHOWNORMAL)
}
