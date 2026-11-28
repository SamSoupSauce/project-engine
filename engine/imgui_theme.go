package engine

import (
	"log"
	"os"
	"path/filepath"
)

// ThemeLoader is an interface satisfied by *luabridge.LuaJITBridge.
// It is defined here (in the engine package) to avoid an import cycle:
// luabridge already imports engine, so engine must not import luabridge.
type ThemeLoader interface {
	DoFile(path string) error
	DoString(code string) error
}

// ApplyTheme loads and executes the Lua theme file at themePath using loader.
// If themePath is relative, it is resolved relative to the working directory.
// A missing file is silently skipped (the engine falls back to the ImGui dark preset).
// Any other error is logged but not fatal – the editor continues to work.
func ApplyTheme(loader ThemeLoader, themePath string) {
	if loader == nil {
		return
	}
	if !filepath.IsAbs(themePath) {
		wd, err := os.Getwd()
		if err == nil {
			themePath = filepath.Join(wd, themePath)
		}
	}
	if _, err := os.Stat(themePath); os.IsNotExist(err) {
		// No theme file – that's fine. The caller may still use a built-in preset.
		return
	}
	if err := loader.DoFile(themePath); err != nil {
		log.Printf("engine: theme load error (%s): %v", themePath, err)
		return
	}
	log.Printf("engine: applied theme (%s)", themePath)
}
