package main

import (
	"os"
	"testing"
)

type memRunKey struct {
	values map[string]string
}

func (m *memRunKey) DeleteValue(name string) error {
	if _, ok := m.values[name]; !ok {
		return os.ErrNotExist
	}
	delete(m.values, name)
	return nil
}

func TestRemoveAutoStartFromStore(t *testing.T) {
	key := &memRunKey{values: map[string]string{
		"Fyrnox":   `"C:\Users\Test\AppData\Local\Programs\Fyrnox\Fyrnox.exe" --minimized`,
		"OtherApp": `"C:\Other\Other.exe"`,
	}}

	if err := removeAutoStartFromStore(key); err != nil {
		t.Fatalf("removeAutoStartFromStore failed: %v", err)
	}
	if _, ok := key.values["Fyrnox"]; ok {
		t.Fatal("expected Fyrnox Run value to be deleted")
	}
	if key.values["OtherApp"] != `"C:\Other\Other.exe"` {
		t.Fatal("unrelated Run entry must remain untouched")
	}

	// Idempotent when already absent
	if err := removeAutoStartFromStore(key); err != nil {
		t.Fatalf("expected nil on missing Fyrnox value, got: %v", err)
	}
}
