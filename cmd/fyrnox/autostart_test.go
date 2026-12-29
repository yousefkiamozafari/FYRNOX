package main

import (
	"errors"
	"os"
	"testing"
)

type memAutoStartStore struct {
	values map[string]string
}

func (m *memAutoStartStore) SetString(name, val string) error {
	if m.values == nil {
		m.values = map[string]string{}
	}
	m.values[name] = val
	return nil
}

func (m *memAutoStartStore) GetString(name string) (string, error) {
	v, ok := m.values[name]
	if !ok {
		return "", os.ErrNotExist
	}
	return v, nil
}

func (m *memAutoStartStore) Delete(name string) error {
	if _, ok := m.values[name]; !ok {
		return os.ErrNotExist
	}
	delete(m.values, name)
	return nil
}

func TestBuildAutoStartCommand(t *testing.T) {
	got := buildAutoStartCommand(`C:\Program Files\Fyrnox\Fyrnox.exe`, false)
	want := `"C:\Program Files\Fyrnox\Fyrnox.exe"`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	gotMin := buildAutoStartCommand(`C:\Program Files\Fyrnox\Fyrnox.exe`, true)
	wantMin := `"C:\Program Files\Fyrnox\Fyrnox.exe" --minimized`
	if gotMin != wantMin {
		t.Fatalf("got %q, want %q", gotMin, wantMin)
	}
}

func TestApplyAutoStartWithStore(t *testing.T) {
	store := &memAutoStartStore{values: map[string]string{"Unrelated": "keep.exe"}}

	if err := applyAutoStartWithStore(store, true, `C:\Fyrnox\Fyrnox.exe`, true); err != nil {
		t.Fatalf("enable failed: %v", err)
	}
	if store.values[autoStartValueName] != `"C:\Fyrnox\Fyrnox.exe" --minimized` {
		t.Fatalf("unexpected value: %q", store.values[autoStartValueName])
	}

	// Disable removes only Fyrnox entry
	if err := applyAutoStartWithStore(store, false, `C:\Fyrnox\Fyrnox.exe`, false); err != nil {
		t.Fatalf("disable failed: %v", err)
	}
	if _, exists := store.values[autoStartValueName]; exists {
		t.Fatal("expected Fyrnox value removed")
	}
	if store.values["Unrelated"] != "keep.exe" {
		t.Fatal("unrelated Run value was touched")
	}

	// Repeated disable is idempotent
	if err := applyAutoStartWithStore(store, false, `C:\Fyrnox\Fyrnox.exe`, false); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("idempotent disable returned error: %v", err)
	}
}
