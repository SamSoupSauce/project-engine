# Ticket 0028: Lua UI Theme System (LuaJIT FFI)

## Overview
The repo already carries most of a Lua-driven ImGui theming system, but it is not connected to anything and its tests fail. `pkg/luabridge/theme_exports.go` exports `Theme_SetColor`, `Theme_SetStyleFloat`, `Theme_SetStyleVec2`, and `Theme_UseBuiltin` as cgo `//export` C functions; `pkg/luabridge/theme_luajit.go` declares them to LuaJIT's FFI and `NewLuaJITBridge` registers the cdef block; `engine/imgui_theme.go` has an `ApplyTheme(loader, path)` helper; and `scripts/theme.lua` is a complete palette. Yet the running engine never creates a `LuaJITBridge`, `ApplyTheme` has no call site, and the five `TestThemeFFI_*` tests fail before reaching the exported functions. "Themes working" means a theme file is actually applied to the live ImGui context at startup, from Lua, with tests proving it.

## Current State (grounded in code)
- `pkg/luabridge/theme_exports.go` — `//export Theme_*` functions; `themeColorIndex` maps 41 ImGui style color names; style floats cover 17 names; Vec2 covers 7 names. Unknown names log and ignore.
- `pkg/luabridge/theme_luajit.go` — `themeFFIDefs` cdefs; `(*LuaJITBridge).RegisterThemeFFI()`.
- `pkg/luabridge/luajit.go:181` — `NewLuaJITBridge` calls `RegisterThemeFFI()` after the physics FFI. This is an uncommitted change from the WIP theme work.
- `pkg/luabridge/theme_luajit_test.go` — five tests (`TestThemeFFI_UseBuiltin`, `SetColor`, `SetStyleFloat`, `SetStyleVec2`, `UnknownNameIgnored`, plus `TestThemeFFI_LoadThemeLua`) call `ffi.C.Theme_*` against a global `ffi`. In LuaJIT, `ffi` is a module, not a global, so every test fails with `attempt to index global 'ffi' (a nil value)`. A local `require("ffi")` call resolves the same symbols correctly (verified manually against the built test binary).
- `engine/imgui_theme.go` — `ThemeLoader` interface (`DoFile`, `DoString`) and `ApplyTheme`; missing files are skipped, other errors logged.
- `engine/imgui_overlay.go` — `Init` (windowed, line 69) and `InitHeadless` (line 116) create the ImGui context; neither exposes an initialization hook.
- `cmd/demo/main.go` — creates `engine.NewImGuiOverlay()` at line 243 and calls `InitHeadless` at 245 for headless; the windowed `overlay.Init` happens inside `GLApp.Run -> InitWindow`. No `LuaJITBridge` is created.
- `pkg/luabridge/lua_component.go:994` — `LoadScriptsDir` walks every `*.lua` except `ui/` and `props/` directories, so `scripts/theme.lua` (which calls `require("ffi")`) would execute under gopher-lua and record a `[ScriptError]`.
- `engine/workspace_config.go` — `WorkspaceConfig`/`ResolvedWorkspacePaths` know `tilemap_path` but not a theme path.

## Functional Requirements

### 1. Theme FFI tests pass under LuaJIT
- Change the `TestThemeFFI_*` tests to obtain the module explicitly (`local ffi = require("ffi")`) instead of assuming a global.
- Keep all existing assertions: builtin presets, `WindowBg` color, `FrameRounding`, `ItemSpacing`, and unknown-name tolerance.
- `TestThemeFFI_LoadThemeLua` must load the real `scripts/theme.lua` and verify `WindowBg ≈ (0.06, 0.06, 0.07)`.

### 2. Theme scripts never load in the gopher-lua path
- `LoadScriptsDir` skips files named `theme.lua` (case-insensitive, any depth), alongside the existing `ui/` and `props/` directory skips.
- Add a regression test with a temp scripts dir containing a normal component script and a `theme.lua` that requires `ffi`; only the normal script is returned and no load error is produced.

### 3. Configurable theme path
- Add `theme_path` to `WorkspaceConfig` JSON and `ThemePath` to `ResolvedWorkspacePaths`.
- Default: `scripts/theme.lua`, resolved against the workspace root like `tilemap_path`.
- `mergeWorkspaceConfig` honours an explicit `theme_path`.
- Test: default resolves under the workspace root; an explicit value overrides it.

### 4. Overlay initialization hook
- Add `ImGuiOverlay.AfterInit func()` (nil-safe), invoked at the end of both `Init` (windowed) and `InitHeadless` after `initialized = true` and the context is current.
- Test: `InitHeadless` calls `AfterInit` exactly once, after the ImGui context exists (`imgui.CurrentContext() != nil`).

### 5. Apply the theme at startup
- `cmd/demo/main.go`: create `luabridge.NewLuaJITBridge()` once before overlay initialization; on error log and continue (themes are optional); `defer jitBridge.Close()`.
- Set `overlay.AfterInit = func() { engine.ApplyTheme(jitBridge, paths.ThemePath) }` so both headless and windowed runs apply the palette after the context exists.
- No import cycle: `engine` keeps the `ThemeLoader` interface and never imports `luabridge`.

### 6. Documentation
- Add a `theme` topic to the runtime docs registry (`engine.query_docs`) listing the Lua FFI API, supported names, and the config path.
- Add a `skills/use-project-engine/SKILL.md` section showing how to restyle and reload a theme.

## Verification & Acceptance Criteria
- [ ] `go test ./pkg/luabridge -run TestThemeFFI` passes (all five FFI tests + `LoadThemeLua`).
- [ ] `LoadScriptsDir` skip test passes; `theme.lua` is not reported as a script error.
- [ ] `theme_path` default/override tests pass.
- [ ] `ImGuiOverlay.AfterInit` headless test passes.
- [ ] `go build ./...` passes; `go test ./...` passes with no `TestThemeFFI_*` failures remaining.
- [ ] Live headless run (`--headless --serve`) logs no theme error and `scripts/theme.lua` is not loaded by the gopher-lua script loader.
- [ ] `gofmt` clean; docs topic returns the theme entry through `engine.query_docs`.

## Dependencies
- Reuses the existing `Theme_*` cgo exports, `ThemeLoader`, and `scripts/theme.lua`.
- Follows the workspace-config pattern used by `tilemap_path` (ticket 0025).

---
### Clarification Log
- **User:** "Do the missing work as ticket 0028, and it's done wen we have themes working."
- **Interpretation:** Completion means the theme is applied to the live ImGui overlay at startup (windowed and headless) from `scripts/theme.lua`, the FFI tests pass, and the theme script is not accidentally executed by the gopher-lua loader. No further questions.

---
### Completion Summary
- **Ticket:** 0028-lua-ui-theme-system
- **Branch:** 0028-lua-ui-theme-system
- **Method:** Strict RED→GREEN TDD for the new seams (`LoadScriptsDir` skip, `theme_path` config, `ImGuiOverlay.AfterInit`, `ApplyTheme` behavior). The five pre-existing `TestThemeFFI_*` failures were the baseline; their root cause was a global-`ffi` assumption, not the FFI exports.
- **Summary of Changes:**
  - `ImGuiOverlay.AfterInit func()` runs once at the end of `Init` (windowed) and `InitHeadless`, after the ImGui context is current.
  - `WorkspaceConfig`/`ResolvedWorkspacePaths` gained `theme_path` / `ThemePath` (`engine.json` override; default `scripts/theme.lua`), including merge and resolution.
  - `cmd/demo/main.go` creates a `LuaJITBridge` before overlay init (non-fatal if unavailable) and applies `engine.ApplyTheme(jitBridge, paths.ThemePath)` through `AfterInit`, for both headless and windowed runs.
  - `LoadScriptsDir` now skips `theme.lua` so the LuaJIT-only theme never runs under gopher-lua.
  - `engine.ApplyTheme` logs a success line and returns after a load error (previously logged and fell through).
  - Theme FFI tests obtain `ffi` via `require("ffi")` (LuaJIT module) instead of assuming a global.
  - Runtime docs registry gained a `theme` topic; `skills/use-project-engine/SKILL.md` gained section 4d.
- **Files Modified / Added:**
  - `engine/imgui_overlay.go`, `engine/imgui_overlay_test.go`
  - `engine/workspace_config.go`, `engine/workspace_config_test.go`
  - `engine/imgui_theme.go`, `engine/imgui_theme_test.go` (new)
  - `pkg/luabridge/luajit.go`, `pkg/luabridge/theme_luajit.go` (new), `pkg/luabridge/theme_exports.go` (new), `pkg/luabridge/theme_luajit_test.go` (new), `pkg/luabridge/ticket28_theme_scripts_test.go` (new), `pkg/luabridge/lua_component.go` (skip hunk), `pkg/luabridge/docs_registry.go`
  - `cmd/demo/main.go`, `scripts/theme.lua` (new), `skills/use-project-engine/SKILL.md`
- **Verification Results:**
  - `go build ./...` — PASS
  - `go test ./...` — PASS for every package (the five `TestThemeFFI_*` failures are now green)
  - Targeted: `TestTicket28AfterInitHookHeadless`, `TestTicket28ThemePathDefaultAndOverride`, `TestTicket28LoadScriptsDirSkipsThemeLua`, `TestTicket28ApplyTheme*`, `TestThemeFFI_*` — all PASS
  - Live headless run on the rebuilt binary: log shows `engine: applied theme (C:\Users\samue\Projects\project-engine\scripts\theme.lua)` and no `[ScriptError]` for `theme.lua`
  - Live RPC `engine.query_docs {"topic":"theme"}` returns the theme subsystem entry with the FFI usage and supported name lists
  - `gofmt` applied to changed Go files; unrelated engine files that `gofmt -w engine/*.go` touched were restored byte-identical (`git diff` empty)
- **Note:** Unrelated pre-existing WIP (lowercase `tick` hook change in `lua_component.go`, `lua_tick_case_test.go`, prefab JSON changes, `scripts/components/CC.lua`) remains uncommitted and untouched.

