package luabridge

import (
	"path/filepath"
	"testing"

	"github.com/AllenDang/cimgui-go/imgui"
)

// newHeadlessImGuiContext creates a minimal headless ImGui context for theme tests.
// The returned destroy func must be called (defer it).
func newHeadlessImGuiContext() func() {
	ctx := imgui.CreateContext()
	io := imgui.CurrentIO()
	io.SetBackendFlags(imgui.BackendFlagsRendererHasTextures)
	io.SetDisplaySize(imgui.NewVec2(1280, 720))
	io.SetDeltaTime(1.0 / 60.0)
	io.Fonts().AddFontDefault()
	imgui.InternalImFontAtlasBuildMain(io.Fonts())
	return func() { imgui.DestroyContextV(ctx) }
}

// themeFFICall runs a Lua chunk with the ffi module in scope. LuaJIT exposes ffi
// as a module (require("ffi")), not as a global.
func themeFFICall(t *testing.T, bridge *LuaJITBridge, body string) error {
	t.Helper()
	return bridge.DoString(`local ffi = require("ffi"); ` + body)
}

// TestThemeFFI_UseBuiltin verifies that Theme_UseBuiltin can be called from LuaJIT
// without panicking and that the LuaJIT bridge initialises the theme FFI declarations.
func TestThemeFFI_UseBuiltin(t *testing.T) {
	destroy := newHeadlessImGuiContext()
	defer destroy()

	bridge, err := NewLuaJITBridge()
	if err != nil {
		t.Fatalf("NewLuaJITBridge: %v", err)
	}
	defer bridge.Close()

	// Ask LuaJIT to call the builtin switcher – just must not error.
	if err := themeFFICall(t, bridge, `ffi.C.Theme_UseBuiltin("dark")`); err != nil {
		t.Fatalf("Theme_UseBuiltin('dark') via LuaJIT: %v", err)
	}
	if err := themeFFICall(t, bridge, `ffi.C.Theme_UseBuiltin("light")`); err != nil {
		t.Fatalf("Theme_UseBuiltin('light') via LuaJIT: %v", err)
	}
	if err := themeFFICall(t, bridge, `ffi.C.Theme_UseBuiltin("classic")`); err != nil {
		t.Fatalf("Theme_UseBuiltin('classic') via LuaJIT: %v", err)
	}
}

// TestThemeFFI_SetColor verifies that Theme_SetColor changes the WindowBg style color.
func TestThemeFFI_SetColor(t *testing.T) {
	destroy := newHeadlessImGuiContext()
	defer destroy()

	bridge, err := NewLuaJITBridge()
	if err != nil {
		t.Fatalf("NewLuaJITBridge: %v", err)
	}
	defer bridge.Close()

	// Set WindowBg to a recognisable value.
	if err := themeFFICall(t, bridge, `ffi.C.Theme_SetColor("WindowBg", 0.11, 0.22, 0.33, 1.0)`); err != nil {
		t.Fatalf("Theme_SetColor via LuaJIT: %v", err)
	}

	style := imgui.CurrentStyle()
	colors := style.Colors()
	got := colors[imgui.ColWindowBg]
	const eps = 0.01
	if abs32(got.X-0.11) > eps || abs32(got.Y-0.22) > eps || abs32(got.Z-0.33) > eps {
		t.Errorf("WindowBg = (%.3f, %.3f, %.3f), want ~(0.11, 0.22, 0.33)",
			got.X, got.Y, got.Z)
	}
}

// TestThemeFFI_SetStyleFloat verifies that Theme_SetStyleFloat changes FrameRounding.
func TestThemeFFI_SetStyleFloat(t *testing.T) {
	destroy := newHeadlessImGuiContext()
	defer destroy()

	bridge, err := NewLuaJITBridge()
	if err != nil {
		t.Fatalf("NewLuaJITBridge: %v", err)
	}
	defer bridge.Close()

	if err := themeFFICall(t, bridge, `ffi.C.Theme_SetStyleFloat("FrameRounding", 7.5)`); err != nil {
		t.Fatalf("Theme_SetStyleFloat via LuaJIT: %v", err)
	}

	style := imgui.CurrentStyle()
	if got := style.FrameRounding(); abs32(got-7.5) > 0.01 {
		t.Errorf("FrameRounding = %.3f, want 7.5", got)
	}
}

// TestThemeFFI_SetStyleVec2 verifies that Theme_SetStyleVec2 changes ItemSpacing.
func TestThemeFFI_SetStyleVec2(t *testing.T) {
	destroy := newHeadlessImGuiContext()
	defer destroy()

	bridge, err := NewLuaJITBridge()
	if err != nil {
		t.Fatalf("NewLuaJITBridge: %v", err)
	}
	defer bridge.Close()

	if err := themeFFICall(t, bridge, `ffi.C.Theme_SetStyleVec2("ItemSpacing", 12.0, 6.0)`); err != nil {
		t.Fatalf("Theme_SetStyleVec2 via LuaJIT: %v", err)
	}

	style := imgui.CurrentStyle()
	sp := style.ItemSpacing()
	if abs32(sp.X-12.0) > 0.01 || abs32(sp.Y-6.0) > 0.01 {
		t.Errorf("ItemSpacing = (%.3f, %.3f), want (12.0, 6.0)", sp.X, sp.Y)
	}
}

// TestThemeFFI_UnknownNameIgnored verifies that unknown color / style names
// do not cause a Lua error – they are silently ignored.
func TestThemeFFI_UnknownNameIgnored(t *testing.T) {
	destroy := newHeadlessImGuiContext()
	defer destroy()

	bridge, err := NewLuaJITBridge()
	if err != nil {
		t.Fatalf("NewLuaJITBridge: %v", err)
	}
	defer bridge.Close()

	if err := themeFFICall(t, bridge, `ffi.C.Theme_SetColor("DoesNotExist", 1, 0, 0, 1)`); err != nil {
		t.Errorf("unknown color name should not error in Lua: %v", err)
	}
	if err := themeFFICall(t, bridge, `ffi.C.Theme_SetStyleFloat("DoesNotExist", 99.0)`); err != nil {
		t.Errorf("unknown style float name should not error in Lua: %v", err)
	}
	if err := themeFFICall(t, bridge, `ffi.C.Theme_SetStyleVec2("DoesNotExist", 1.0, 2.0)`); err != nil {
		t.Errorf("unknown style vec2 name should not error in Lua: %v", err)
	}
}

// TestThemeFFI_LoadThemeLua loads the sample scripts/theme.lua end-to-end and
// asserts that it runs without error and changes at least one known color.
func TestThemeFFI_LoadThemeLua(t *testing.T) {
	destroy := newHeadlessImGuiContext()
	defer destroy()

	bridge, err := NewLuaJITBridge()
	if err != nil {
		t.Fatalf("NewLuaJITBridge: %v", err)
	}
	defer bridge.Close()

	themePath := filepath.Join("..", "..", "scripts", "theme.lua")
	if err := bridge.DoFile(themePath); err != nil {
		t.Fatalf("DoFile theme.lua: %v", err)
	}

	// The theme sets WindowBg to bg_deep ≈ (0.06, 0.06, 0.07). Verify it changed.
	style := imgui.CurrentStyle()
	colors := style.Colors()
	got := colors[imgui.ColWindowBg]
	// bg_deep = { 0.06, 0.06, 0.07, 1.00 }
	const eps = 0.05
	if abs32(got.X-0.06) > eps || abs32(got.Y-0.06) > eps {
		t.Errorf("after theme.lua WindowBg = (%.3f, %.3f, %.3f), want ~(0.06, 0.06, 0.07)",
			got.X, got.Y, got.Z)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
