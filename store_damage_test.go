package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/dangerous-goods-declaration-helper-imdg/internal/dg"
)

func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off, empty data file opened as a new register")
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := func() (n string) { s.Read(func(r *dg.State) { n = r.Draft.Shipper }); return }
	rename := func(to string, fail error) error {
		return s.Write(func(r *dg.State) error { r.Draft.Shipper = to; return fail })
	}
	if err := rename("Good", nil); err != nil {
		t.Fatal(err)
	}
	if err := rename("Rejected", errors.New("no")); err == nil || name() != "Good" {
		t.Fatalf("a rejected edit left %q in memory (err %v)", name(), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := rename("Unsaved", nil); err == nil || name() != "Good" {
		t.Fatalf("a failed save left %q in memory (err %v)", name(), err)
	}
}

// Review: valid JSON that is not a register ("null", "{}") must not open as an empty one.
func TestNotARegisterIsRefused(t *testing.T) {
	for _, body := range []string{"null", "{}", `{"entries": []}`, `{"issued": []}`} {
		path := filepath.Join(t.TempDir(), "register.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s opened as a register", body)
		}
	}
	path := filepath.Join(t.TempDir(), "register.json")
	s, _ := OpenStore(path)
	if err := s.Write(func(r *dg.State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Errorf("a register this tool wrote was refused: %v", err)
	}
}
