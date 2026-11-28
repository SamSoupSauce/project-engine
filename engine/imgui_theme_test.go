package engine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fakeThemeLoader struct {
	called []string
	err    error
}

func (f *fakeThemeLoader) DoFile(path string) error {
	f.called = append(f.called, path)
	return f.err
}

func (f *fakeThemeLoader) DoString(string) error { return nil }

func TestTicket28ApplyThemeMissingFileSkipsLoader(t *testing.T) {
	loader := &fakeThemeLoader{}
	ApplyTheme(loader, filepath.Join(t.TempDir(), "missing.lua"))
	if len(loader.called) != 0 {
		t.Fatalf("missing theme file must not be loaded, calls: %v", loader.called)
	}
}

func TestTicket28ApplyThemeLoadsConfiguredPath(t *testing.T) {
	dir := t.TempDir()
	themePath := filepath.Join(dir, "theme.lua")
	if err := os.WriteFile(themePath, []byte(`local ffi = require("ffi")`), 0o644); err != nil {
		t.Fatalf("write theme: %v", err)
	}

	loader := &fakeThemeLoader{}
	ApplyTheme(loader, themePath)
	if len(loader.called) != 1 || loader.called[0] != themePath {
		t.Fatalf("expected theme path %q to be loaded once, got %v", themePath, loader.called)
	}
}

func TestTicket28ApplyThemeLoadErrorIsNonFatal(t *testing.T) {
	dir := t.TempDir()
	themePath := filepath.Join(dir, "theme.lua")
	if err := os.WriteFile(themePath, []byte(`error("boom")`), 0o644); err != nil {
		t.Fatalf("write theme: %v", err)
	}

	loader := &fakeThemeLoader{err: errors.New("boom")}
	ApplyTheme(loader, themePath) // must not panic
	if len(loader.called) != 1 {
		t.Fatalf("expected one load attempt, got %v", loader.called)
	}
}
