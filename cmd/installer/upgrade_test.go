package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

type memRunKey struct {
	vals map[string]string
}

func (m *memRunKey) GetString(name string) (string, error) {
	v, ok := m.vals[name]
	if !ok {
		return "", os.ErrNotExist
	}
	return v, nil
}

func (m *memRunKey) SetString(name, val string) error {
	m.vals[name] = val
	return nil
}

func TestUninstallRegKeyIsStable(t *testing.T) {
	if uninstallRegKeyPath != `Software\Microsoft\Windows\CurrentVersion\Uninstall\Fyrnox` {
		t.Fatalf("uninstall key changed: %q", uninstallRegKeyPath)
	}
	if AppVersion != "" && strings.Contains(uninstallRegKeyPath, AppVersion) {
		t.Fatalf("uninstall key must not include version %q: %q", AppVersion, uninstallRegKeyPath)
	}
}

func TestPreserveAutoStartPath(t *testing.T) {
	target := `C:\Users\Demo\AppData\Local\Programs\Fyrnox\Fyrnox.exe`

	// Absent -> stays absent
	empty := &memRunKey{vals: map[string]string{}}
	if preserveAutoStartPath(empty, target) {
		t.Fatal("expected false when Run entry is absent")
	}
	if len(empty.vals) != 0 {
		t.Fatalf("expected no Run entry written, got %+v", empty.vals)
	}

	// Present with --minimized -> preserves flag and updates path
	withFlag := &memRunKey{vals: map[string]string{
		autoStartValueName: `"C:\OldPath\Fyrnox.exe" --minimized`,
	}}
	if !preserveAutoStartPath(withFlag, target) {
		t.Fatal("expected true when Run entry exists")
	}
	wantFlag := `"` + target + `" --minimized`
	if withFlag.vals[autoStartValueName] != wantFlag {
		t.Fatalf("got %q, want %q", withFlag.vals[autoStartValueName], wantFlag)
	}

	// Present without --minimized -> updates path cleanly
	noFlag := &memRunKey{vals: map[string]string{
		autoStartValueName: `"C:\OldPath\Fyrnox.exe"`,
	}}
	if !preserveAutoStartPath(noFlag, target) {
		t.Fatal("expected true when Run entry exists")
	}
	wantNoFlag := `"` + target + `"`
	if noFlag.vals[autoStartValueName] != wantNoFlag {
		t.Fatalf("got %q, want %q", noFlag.vals[autoStartValueName], wantNoFlag)
	}
}

func TestWaitForUpgradeUnlock(t *testing.T) {
	// 1. Unlocked and no running event -> returns nil immediately
	calls := 0
	err := waitForUpgradeUnlock(
		[]string{"a"},
		func() bool { return false },
		func([]string) bool { calls++; return false },
		200*time.Millisecond,
		10*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 lock check, got %d", calls)
	}

	// 2. Event signaled, releases on 3rd check
	signaled := false
	checks := 0
	err = waitForUpgradeUnlock(
		[]string{"a"},
		func() bool { signaled = true; return true },
		func([]string) bool { checks++; return checks < 3 },
		500*time.Millisecond,
		10*time.Millisecond,
	)
	if err != nil || !signaled || checks != 3 {
		t.Fatalf("unexpected result: err=%v signaled=%v checks=%d", err, signaled, checks)
	}

	// 3. Remains locked past timeout -> returns errFilesLocked (never force-kills)
	err = waitForUpgradeUnlock(
		[]string{"a"},
		func() bool { return false },
		func([]string) bool { return true },
		40*time.Millisecond,
		10*time.Millisecond,
	)
	if !errors.Is(err, errFilesLocked) {
		t.Fatalf("expected errFilesLocked, got %v", err)
	}
}

func TestSignalGracefulShutdownEvent(t *testing.T) {
	name := `Local\FYRNOX_TestShutdownEvent_` + t.Name()
	// Missing event returns false safely
	if signalGracefulShutdown(name) {
		t.Fatal("expected false for nonexistent event")
	}

	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	evt, err := windows.CreateEvent(nil, 1, 0, ptr)
	if err != nil {
		t.Fatalf("CreateEvent failed: %v", err)
	}
	defer windows.CloseHandle(evt)

	if !signalGracefulShutdown(name) {
		t.Fatal("expected true when signaling existing event")
	}
	waitRes, err := windows.WaitForSingleObject(evt, 100)
	if err != nil || waitRes != windows.WAIT_OBJECT_0 {
		t.Fatalf("event was not signaled: res=%d err=%v", waitRes, err)
	}
}

func TestIsFileLocked(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.exe")
	if isFileLocked(missing) {
		t.Fatal("missing file must not report locked")
	}

	fp := filepath.Join(dir, "sample.exe")
	if err := os.WriteFile(fp, []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}
	if isFileLocked(fp) {
		t.Fatal("unlocked file reported locked")
	}

	p16, err := windows.UTF16PtrFromString(fp)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p16, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("hold file open: %v", err)
	}
	defer windows.CloseHandle(h)

	if !isFileLocked(fp) {
		t.Fatal("file held open with read-only sharing must report locked")
	}
}

func TestStageAndReplaceFiles(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "Fyrnox.exe")
	f2 := filepath.Join(dir, "wintun.dll")
	if err := os.WriteFile(f1, []byte("v1"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("dll1"), 0644); err != nil {
		t.Fatal(err)
	}

	// Successful atomic replace
	err := stageAndReplaceFiles([]payloadFile{
		{path: f1, data: []byte("v2-new"), perm: 0755},
		{path: f2, data: []byte("dll2-new"), perm: 0644},
	})
	if err != nil {
		t.Fatalf("stageAndReplaceFiles failed: %v", err)
	}
	if got, _ := os.ReadFile(f1); !bytes.Equal(got, []byte("v2-new")) {
		t.Fatalf("f1 got %q", got)
	}
	if got, _ := os.ReadFile(f2); !bytes.Equal(got, []byte("dll2-new")) {
		t.Fatalf("f2 got %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("leftover temp files found: %d entries", len(entries))
	}

	// Failure staging a second file (missing parent dir) preserves original f1 untouched
	badPath := filepath.Join(dir, "nonexistent-dir", "bad.dll")
	err = stageAndReplaceFiles([]payloadFile{
		{path: f1, data: []byte("v3-should-not-land"), perm: 0755},
		{path: badPath, data: []byte("x"), perm: 0644},
	})
	if err == nil {
		t.Fatal("expected error for missing parent dir")
	}
	if got, _ := os.ReadFile(f1); !bytes.Equal(got, []byte("v2-new")) {
		t.Fatalf("f1 was modified on failed stage: %q", got)
	}
}
