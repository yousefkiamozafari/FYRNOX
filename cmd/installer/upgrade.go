package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	gracefulShutdownEventName = `Local\FYRNOX_GracefulShutdown`
	uninstallRegKeyPath       = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Fyrnox`
	autoStartRegPath          = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueName        = "Fyrnox"
	gracefulWaitTimeout       = 8 * time.Second
	gracefulPollInterval      = 150 * time.Millisecond
)

var errFilesLocked = errors.New("FYRNOX files are still in use")

// signalGracefulShutdown opens the named Win32 shutdown event if a v1.3.1+
// Fyrnox.exe instance owns it and sets it. Returns true if an event was signaled.
func signalGracefulShutdown(eventName string) bool {
	namePtr, err := syscall.UTF16PtrFromString(eventName)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, namePtr)
	if err != nil || h == 0 {
		return false
	}
	defer windows.CloseHandle(h)
	return windows.SetEvent(h) == nil
}

// isFileLocked reports whether an existing file cannot currently be opened for exclusive write.
// Missing files are treated as unlocked.
func isFileLocked(path string) bool {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(
		p,
		windows.GENERIC_WRITE,
		0, // no sharing: fails if another process has the file open or mapped as an image
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return false
		}
		return true
	}
	_ = windows.CloseHandle(h)
	return false
}

func anyFileLocked(paths []string) bool {
	for _, p := range paths {
		if isFileLocked(p) {
			return true
		}
	}
	return false
}

// waitForUpgradeUnlock signals the graceful shutdown event (if present) and waits
// up to timeout for all target binaries to release their file locks. It never force-kills.
func waitForUpgradeUnlock(
	paths []string,
	signalFn func() bool,
	lockedFn func([]string) bool,
	timeout time.Duration,
	pollInterval time.Duration,
) error {
	signaled := false
	if signalFn != nil {
		signaled = signalFn()
	}
	if !lockedFn(paths) && !signaled {
		return nil
	}
	if pollInterval <= 0 {
		pollInterval = gracefulPollInterval
	}
	deadline := time.Now().Add(timeout)
	for {
		if !lockedFn(paths) {
			return nil
		}
		if time.Now().After(deadline) {
			return errFilesLocked
		}
		time.Sleep(pollInterval)
	}
}

type payloadFile struct {
	path string
	data []byte
	perm os.FileMode
}

// stageAndReplaceFiles writes every payload file to a sibling temp file first,
// syncs it, and only swaps them into place once all temp writes succeed.
func stageAndReplaceFiles(files []payloadFile) error {
	pid := os.Getpid()
	staged := make([]string, 0, len(files))
	cleanup := func() {
		for _, tmp := range staged {
			_ = os.Remove(tmp)
		}
	}

	for _, f := range files {
		tmp := fmt.Sprintf("%s.tmp.%d", f.path, pid)
		fp, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, f.perm)
		if err != nil {
			cleanup()
			return fmt.Errorf("stage %s: %w", filepath.Base(f.path), err)
		}
		if _, err := fp.Write(f.data); err != nil {
			_ = fp.Close()
			_ = os.Remove(tmp)
			cleanup()
			return fmt.Errorf("write %s: %w", filepath.Base(f.path), err)
		}
		if err := fp.Sync(); err != nil {
			_ = fp.Close()
			_ = os.Remove(tmp)
			cleanup()
			return fmt.Errorf("sync %s: %w", filepath.Base(f.path), err)
		}
		if err := fp.Close(); err != nil {
			_ = os.Remove(tmp)
			cleanup()
			return fmt.Errorf("close %s: %w", filepath.Base(f.path), err)
		}
		staged = append(staged, tmp)
	}

	for i, f := range files {
		tmp := staged[i]
		if err := os.Rename(tmp, f.path); err != nil {
			// Fall back to removing only remaining unmoved temp files.
			for _, rem := range staged[i:] {
				_ = os.Remove(rem)
			}
			return fmt.Errorf("replace %s: %w", filepath.Base(f.path), err)
		}
	}
	return nil
}

type runKeyStore interface {
	GetString(name string) (string, error)
	SetString(name, val string) error
}

type winRunKey struct {
	key registry.Key
}

func (w *winRunKey) GetString(name string) (string, error) {
	v, _, err := w.key.GetStringValue(name)
	return v, err
}

func (w *winRunKey) SetString(name, val string) error {
	return w.key.SetStringValue(name, val)
}

// preserveAutoStartPath updates an existing HKCU Run entry to targetExe
// while keeping any --minimized flag. It never enables auto-start if absent.
func preserveAutoStartPath(store runKeyStore, targetExe string) bool {
	cur, err := store.GetString(autoStartValueName)
	if err != nil || strings.TrimSpace(cur) == "" {
		return false
	}
	want := `"` + strings.Trim(strings.TrimSpace(targetExe), `"`) + `"`
	if strings.Contains(strings.ToLower(cur), "--minimized") {
		want += " --minimized"
	}
	if cur != want {
		_ = store.SetString(autoStartValueName, want)
	}
	return true
}

func syncExistingAutoStart(targetExe string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, autoStartRegPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	preserveAutoStartPath(&winRunKey{key: k}, targetExe)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
