package luabridge

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTicket28LoadScriptsDirSkipsThemeLua(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "spinner.lua"), []byte(`
Spinner = Component("Spinner", { phase = 0 }, {})
function Spinner:Tick(dtMs)
    self.phase = self.phase + dtMs
end
`), 0o644); err != nil {
		t.Fatalf("write spinner.lua: %v", err)
	}
	// theme.lua is LuaJIT-only (require("ffi")); loading it through gopher-lua must
	// be skipped, not recorded as a script error.
	if err := os.WriteFile(filepath.Join(dir, "theme.lua"), []byte(`
local ffi = require("ffi")
ffi.C.Theme_UseBuiltin("dark")
`), 0o644); err != nil {
		t.Fatalf("write theme.lua: %v", err)
	}

	b := NewLuaBridge()
	defer b.Close()

	loaded, err := b.LoadScriptsDir(dir)
	if err != nil {
		t.Fatalf("LoadScriptsDir: %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("expected only spinner.lua to load, got %v", loaded)
	}
	if filepath.Base(loaded[0]) != "spinner.lua" {
		t.Fatalf("expected spinner.lua, got %q", loaded[0])
	}
	if errs := b.GetScriptErrors(); len(errs) != 0 {
		t.Fatalf("theme.lua must not be loaded by gopher-lua; got script errors: %+v", errs)
	}
	if b.getCustomComponentDef("Spinner") == nil {
		t.Fatalf("spinner component should still be registered")
	}
}
