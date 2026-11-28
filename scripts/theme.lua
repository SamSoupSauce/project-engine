--[[
  theme.lua – Project Engine default theme
  ==========================================
  Drop this file at <repo>/scripts/theme.lua.  The engine loads it once during
  ImGui context initialisation.  Modify the values below (or replace the file
  entirely) to skin every ImGui window in the editor and runtime overlay.

  API (exposed via LuaJIT FFI – all calls go to the Go `Theme_*` exports):

    ffi.C.Theme_UseBuiltin("dark" | "light" | "classic")
      -- Start from an ImGui built-in palette before applying overrides.

    ffi.C.Theme_SetColor("Name", r, g, b, a)
      -- Override a named ImGui style colour. r/g/b/a are floats in [0, 1].
      -- Supported names: Text, TextDisabled, WindowBg, ChildBg, PopupBg,
      --   Border, BorderShadow, FrameBg, FrameBgHovered, FrameBgActive,
      --   TitleBg, TitleBgActive, TitleBgCollapsed, MenuBarBg,
      --   ScrollbarBg, ScrollbarGrab, ScrollbarGrabHovered, ScrollbarGrabActive,
      --   CheckMark, SliderGrab, SliderGrabActive,
      --   Button, ButtonHovered, ButtonActive,
      --   Header, HeaderHovered, HeaderActive,
      --   Separator, SeparatorHovered, SeparatorActive,
      --   ResizeGrip, ResizeGripHovered, ResizeGripActive,
      --   Tab, TabHovered, PlotLines, PlotLinesHovered,
      --   PlotHistogram, PlotHistogramHovered,
      --   TextSelectedBg, ModalWindowDimBg

    ffi.C.Theme_SetStyleFloat("Name", value)
      -- Override a scalar ImGui style variable.
      -- Supported names: Alpha, DisabledAlpha, WindowRounding, WindowBorderSize,
      --   ChildRounding, ChildBorderSize, PopupRounding, PopupBorderSize,
      --   FrameRounding, FrameBorderSize, IndentSpacing, ScrollbarSize,
      --   ScrollbarRounding, GrabMinSize, GrabRounding, TabRounding

    ffi.C.Theme_SetStyleVec2("Name", x, y)
      -- Override a Vec2 ImGui style variable.
      -- Supported names: WindowPadding, WindowMinSize, FramePadding,
      --   ItemSpacing, ItemInnerSpacing, ButtonTextAlign, SelectableTextAlign
]]

local ffi = require("ffi")

-- ── Palette ─────────────────────────────────────────────────────────────────
-- Start from the dark preset, then apply project-specific overrides.
ffi.C.Theme_UseBuiltin("dark")

-- Background tones
local bg_deep    = { 0.06, 0.06, 0.07, 1.00 }
local bg_mid     = { 0.10, 0.10, 0.12, 1.00 }
local bg_raised  = { 0.14, 0.14, 0.17, 1.00 }
local bg_hover   = { 0.20, 0.20, 0.24, 1.00 }

-- Accent: a muted crimson / ember red
local accent     = { 0.72, 0.18, 0.18, 1.00 }
local accent_hi  = { 0.90, 0.28, 0.20, 1.00 }
local accent_lo  = { 0.50, 0.12, 0.12, 1.00 }

-- Text
local text_full  = { 0.92, 0.90, 0.88, 1.00 }
local text_dim   = { 0.55, 0.53, 0.50, 1.00 }

-- ── Window & Panel colours ───────────────────────────────────────────────────
ffi.C.Theme_SetColor("WindowBg",        bg_deep[1], bg_deep[2], bg_deep[3], bg_deep[4])
ffi.C.Theme_SetColor("ChildBg",         bg_mid[1],  bg_mid[2],  bg_mid[3],  bg_mid[4])
ffi.C.Theme_SetColor("PopupBg",         bg_mid[1],  bg_mid[2],  bg_mid[3],  0.98)
ffi.C.Theme_SetColor("Border",          0.28,       0.28,       0.32,       0.60)
ffi.C.Theme_SetColor("BorderShadow",    0.00,       0.00,       0.00,       0.00)

-- ── Title bars ──────────────────────────────────────────────────────────────
ffi.C.Theme_SetColor("TitleBg",          accent_lo[1], accent_lo[2], accent_lo[3], 1.00)
ffi.C.Theme_SetColor("TitleBgActive",    accent[1],    accent[2],    accent[3],    1.00)
ffi.C.Theme_SetColor("TitleBgCollapsed", bg_mid[1],    bg_mid[2],    bg_mid[3],    0.80)
ffi.C.Theme_SetColor("MenuBarBg",        bg_raised[1], bg_raised[2], bg_raised[3], 1.00)

-- ── Text ────────────────────────────────────────────────────────────────────
ffi.C.Theme_SetColor("Text",         text_full[1], text_full[2], text_full[3], text_full[4])
ffi.C.Theme_SetColor("TextDisabled", text_dim[1],  text_dim[2],  text_dim[3],  text_dim[4])

-- ── Frames (inputs, combos, trees) ──────────────────────────────────────────
ffi.C.Theme_SetColor("FrameBg",        bg_raised[1], bg_raised[2], bg_raised[3], 1.00)
ffi.C.Theme_SetColor("FrameBgHovered", bg_hover[1],  bg_hover[2],  bg_hover[3],  1.00)
ffi.C.Theme_SetColor("FrameBgActive",  accent_lo[1], accent_lo[2], accent_lo[3], 1.00)

-- ── Buttons ─────────────────────────────────────────────────────────────────
ffi.C.Theme_SetColor("Button",        accent_lo[1], accent_lo[2], accent_lo[3], 1.00)
ffi.C.Theme_SetColor("ButtonHovered", accent[1],    accent[2],    accent[3],    1.00)
ffi.C.Theme_SetColor("ButtonActive",  accent_hi[1], accent_hi[2], accent_hi[3], 1.00)

-- ── Collapsing headers / selectables ────────────────────────────────────────
ffi.C.Theme_SetColor("Header",        accent_lo[1], accent_lo[2], accent_lo[3], 0.60)
ffi.C.Theme_SetColor("HeaderHovered", accent[1],    accent[2],    accent[3],    0.80)
ffi.C.Theme_SetColor("HeaderActive",  accent_hi[1], accent_hi[2], accent_hi[3], 1.00)

-- ── Tabs ────────────────────────────────────────────────────────────────────
ffi.C.Theme_SetColor("Tab",        bg_raised[1], bg_raised[2], bg_raised[3], 1.00)
ffi.C.Theme_SetColor("TabHovered", accent[1],    accent[2],    accent[3],    0.80)

-- ── Scrollbar ───────────────────────────────────────────────────────────────
ffi.C.Theme_SetColor("ScrollbarBg",           bg_deep[1],   bg_deep[2],   bg_deep[3],   1.00)
ffi.C.Theme_SetColor("ScrollbarGrab",          bg_raised[1], bg_raised[2], bg_raised[3], 1.00)
ffi.C.Theme_SetColor("ScrollbarGrabHovered",   bg_hover[1],  bg_hover[2],  bg_hover[3],  1.00)
ffi.C.Theme_SetColor("ScrollbarGrabActive",    accent[1],    accent[2],    accent[3],    1.00)

-- ── CheckMark / Slider ──────────────────────────────────────────────────────
ffi.C.Theme_SetColor("CheckMark",       accent_hi[1], accent_hi[2], accent_hi[3], 1.00)
ffi.C.Theme_SetColor("SliderGrab",      accent[1],    accent[2],    accent[3],    1.00)
ffi.C.Theme_SetColor("SliderGrabActive",accent_hi[1], accent_hi[2], accent_hi[3], 1.00)

-- ── Separator / Resize grips ────────────────────────────────────────────────
ffi.C.Theme_SetColor("Separator",        0.30, 0.30, 0.34, 0.80)
ffi.C.Theme_SetColor("SeparatorHovered", accent[1], accent[2], accent[3], 0.80)
ffi.C.Theme_SetColor("SeparatorActive",  accent_hi[1], accent_hi[2], accent_hi[3], 1.00)
ffi.C.Theme_SetColor("ResizeGrip",        bg_raised[1], bg_raised[2], bg_raised[3], 0.40)
ffi.C.Theme_SetColor("ResizeGripHovered", accent[1],    accent[2],    accent[3],    0.70)
ffi.C.Theme_SetColor("ResizeGripActive",  accent_hi[1], accent_hi[2], accent_hi[3], 1.00)

-- ── Plots ───────────────────────────────────────────────────────────────────
ffi.C.Theme_SetColor("PlotLines",             accent[1],    accent[2],    accent[3],    1.00)
ffi.C.Theme_SetColor("PlotLinesHovered",      accent_hi[1], accent_hi[2], accent_hi[3], 1.00)
ffi.C.Theme_SetColor("PlotHistogram",         accent[1],    accent[2],    accent[3],    1.00)
ffi.C.Theme_SetColor("PlotHistogramHovered",  accent_hi[1], accent_hi[2], accent_hi[3], 1.00)

-- ── Selection & modal overlay ───────────────────────────────────────────────
ffi.C.Theme_SetColor("TextSelectedBg",   accent_lo[1], accent_lo[2], accent_lo[3], 0.50)
ffi.C.Theme_SetColor("ModalWindowDimBg", 0.05, 0.05, 0.05, 0.60)

-- ── Style geometry ──────────────────────────────────────────────────────────
ffi.C.Theme_SetStyleFloat("WindowRounding",   6.0)
ffi.C.Theme_SetStyleFloat("ChildRounding",    4.0)
ffi.C.Theme_SetStyleFloat("FrameRounding",    4.0)
ffi.C.Theme_SetStyleFloat("PopupRounding",    4.0)
ffi.C.Theme_SetStyleFloat("ScrollbarRounding",4.0)
ffi.C.Theme_SetStyleFloat("GrabRounding",     3.0)
ffi.C.Theme_SetStyleFloat("TabRounding",      4.0)
ffi.C.Theme_SetStyleFloat("WindowBorderSize", 1.0)
ffi.C.Theme_SetStyleFloat("FrameBorderSize",  0.0)
ffi.C.Theme_SetStyleFloat("GrabMinSize",      8.0)

ffi.C.Theme_SetStyleVec2("WindowPadding",  10.0, 8.0)
ffi.C.Theme_SetStyleVec2("FramePadding",    6.0, 4.0)
ffi.C.Theme_SetStyleVec2("ItemSpacing",     8.0, 5.0)
ffi.C.Theme_SetStyleVec2("ItemInnerSpacing",5.0, 4.0)
