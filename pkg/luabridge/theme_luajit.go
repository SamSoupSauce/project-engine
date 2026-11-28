package luabridge

// themeFFIDefs declares the Theme_* C functions to LuaJIT's FFI.
// These map to the //export functions in theme_exports.go.
const themeFFIDefs = `
local ffi = require("ffi")
if not pcall(ffi.typeof, "Theme_Color_Guard") then
	ffi.cdef[[
		/* ---- Theme API ---- */
		void Theme_SetColor(const char* name, float r, float g, float b, float a);
		void Theme_SetStyleFloat(const char* name, float value);
		void Theme_SetStyleVec2(const char* name, float x, float y);
		void Theme_UseBuiltin(const char* name);

		/* dummy guard type so this block is only registered once */
		typedef uint8_t Theme_Color_Guard;
	]]
end
`

// RegisterThemeFFI registers the ImGui theme styling FFI declarations in LuaJIT.
// After calling this, Lua code can call ffi.C.Theme_SetColor(...) etc. directly.
func (b *LuaJITBridge) RegisterThemeFFI() error {
	return b.DoString(themeFFIDefs)
}
