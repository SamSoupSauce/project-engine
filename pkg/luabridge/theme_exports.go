package luabridge

/*
#include <stdint.h>
#include <string.h>
*/
import "C"

import (
	"log"
	"strings"

	"github.com/AllenDang/cimgui-go/imgui"
)

// themeColorIndex maps the string names used in theme.lua to imgui.Col values.
// Extend this map to expose additional ImGui style colors.
var themeColorIndex = map[string]imgui.Col{
	"Text":                 imgui.ColText,
	"TextDisabled":         imgui.ColTextDisabled,
	"WindowBg":             imgui.ColWindowBg,
	"ChildBg":              imgui.ColChildBg,
	"PopupBg":              imgui.ColPopupBg,
	"Border":               imgui.ColBorder,
	"BorderShadow":         imgui.ColBorderShadow,
	"FrameBg":              imgui.ColFrameBg,
	"FrameBgHovered":       imgui.ColFrameBgHovered,
	"FrameBgActive":        imgui.ColFrameBgActive,
	"TitleBg":              imgui.ColTitleBg,
	"TitleBgActive":        imgui.ColTitleBgActive,
	"TitleBgCollapsed":     imgui.ColTitleBgCollapsed,
	"MenuBarBg":            imgui.ColMenuBarBg,
	"ScrollbarBg":          imgui.ColScrollbarBg,
	"ScrollbarGrab":        imgui.ColScrollbarGrab,
	"ScrollbarGrabHovered": imgui.ColScrollbarGrabHovered,
	"ScrollbarGrabActive":  imgui.ColScrollbarGrabActive,
	"CheckMark":            imgui.ColCheckMark,
	"SliderGrab":           imgui.ColSliderGrab,
	"SliderGrabActive":     imgui.ColSliderGrabActive,
	"Button":               imgui.ColButton,
	"ButtonHovered":        imgui.ColButtonHovered,
	"ButtonActive":         imgui.ColButtonActive,
	"Header":               imgui.ColHeader,
	"HeaderHovered":        imgui.ColHeaderHovered,
	"HeaderActive":         imgui.ColHeaderActive,
	"Separator":            imgui.ColSeparator,
	"SeparatorHovered":     imgui.ColSeparatorHovered,
	"SeparatorActive":      imgui.ColSeparatorActive,
	"ResizeGrip":           imgui.ColResizeGrip,
	"ResizeGripHovered":    imgui.ColResizeGripHovered,
	"ResizeGripActive":     imgui.ColResizeGripActive,
	"Tab":                  imgui.ColTab,
	"TabHovered":           imgui.ColTabHovered,
	"PlotLines":            imgui.ColPlotLines,
	"PlotLinesHovered":     imgui.ColPlotLinesHovered,
	"PlotHistogram":        imgui.ColPlotHistogram,
	"PlotHistogramHovered": imgui.ColPlotHistogramHovered,
	"TextSelectedBg":       imgui.ColTextSelectedBg,
	"ModalWindowDimBg":     imgui.ColModalWindowDimBg,
}

// Theme_SetColor sets an ImGui style color by name from Lua FFI.
// The color components are floats in [0, 1].
//
//   Theme_SetColor("WindowBg", 0.08, 0.08, 0.08, 1.0)
//
//export Theme_SetColor
func Theme_SetColor(name *C.char, r, g, b, a C.float) {
	col, ok := themeColorIndex[C.GoString(name)]
	if !ok {
		log.Printf("theme: unknown style color %q (ignored)", C.GoString(name))
		return
	}
	style := imgui.CurrentStyle()
	colors := style.Colors()
	colors[col] = imgui.NewVec4(float32(r), float32(g), float32(b), float32(a))
	style.SetColors(&colors)
}

// Theme_SetStyleFloat sets a scalar ImGui style variable by name from Lua FFI.
//
//export Theme_SetStyleFloat
func Theme_SetStyleFloat(name *C.char, value C.float) {
	v := float32(value)
	style := imgui.CurrentStyle()
	switch strings.TrimSpace(C.GoString(name)) {
	case "Alpha":
		style.SetAlpha(v)
	case "DisabledAlpha":
		style.SetDisabledAlpha(v)
	case "WindowRounding":
		style.SetWindowRounding(v)
	case "WindowBorderSize":
		style.SetWindowBorderSize(v)
	case "ChildRounding":
		style.SetChildRounding(v)
	case "ChildBorderSize":
		style.SetChildBorderSize(v)
	case "PopupRounding":
		style.SetPopupRounding(v)
	case "PopupBorderSize":
		style.SetPopupBorderSize(v)
	case "FrameRounding":
		style.SetFrameRounding(v)
	case "FrameBorderSize":
		style.SetFrameBorderSize(v)
	case "IndentSpacing":
		style.SetIndentSpacing(v)
	case "ScrollbarSize":
		style.SetScrollbarSize(v)
	case "ScrollbarRounding":
		style.SetScrollbarRounding(v)
	case "GrabMinSize":
		style.SetGrabMinSize(v)
	case "GrabRounding":
		style.SetGrabRounding(v)
	case "TabRounding":
		style.SetTabRounding(v)
	default:
		log.Printf("theme: unknown style float %q (ignored)", C.GoString(name))
	}
}

// Theme_SetStyleVec2 sets a Vec2 ImGui style variable by name from Lua FFI.
//
//export Theme_SetStyleVec2
func Theme_SetStyleVec2(name *C.char, x, y C.float) {
	style := imgui.CurrentStyle()
	v := imgui.NewVec2(float32(x), float32(y))
	switch strings.TrimSpace(C.GoString(name)) {
	case "WindowPadding":
		style.SetWindowPadding(v)
	case "WindowMinSize":
		style.SetWindowMinSize(v)
	case "FramePadding":
		style.SetFramePadding(v)
	case "ItemSpacing":
		style.SetItemSpacing(v)
	case "ItemInnerSpacing":
		style.SetItemInnerSpacing(v)
	case "ButtonTextAlign":
		style.SetButtonTextAlign(v)
	case "SelectableTextAlign":
		style.SetSelectableTextAlign(v)
	default:
		log.Printf("theme: unknown style vec2 %q (ignored)", C.GoString(name))
	}
}

// Theme_UseBuiltin switches to one of ImGui's built-in style presets before
// applying individual overrides. Valid names: "dark" (default), "light", "classic".
//
//export Theme_UseBuiltin
func Theme_UseBuiltin(name *C.char) {
	switch strings.ToLower(strings.TrimSpace(C.GoString(name))) {
	case "light":
		imgui.StyleColorsLight()
	case "classic":
		imgui.StyleColorsClassic()
	default: // "dark" or anything else falls through to dark
		imgui.StyleColorsDark()
	}
}
