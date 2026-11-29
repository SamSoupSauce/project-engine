package luabridge

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	lua "github.com/yuin/gopher-lua"
)

func TestLuaDrawerSlidesOnFixedTick(t *testing.T) {
	bridge := NewLuaBridge()
	defer bridge.Close()
	if err := bridge.L.DoFile("../../scripts/components/Drawer.lua"); err != nil {
		t.Fatalf("load Drawer.lua: %v", err)
	}
	def := bridge.getCustomComponentDef("Drawer")
	if def == nil {
		t.Fatal("Drawer component definition missing")
	}
	overrides := bridge.L.NewTable()
	overrides.RawSetString("max_travel", lua.LNumber(0.35))
	overrides.RawSetString("open_speed", lua.LNumber(1.2))
	overrides.RawSetString("close_speed", lua.LNumber(1.5))
	drawer := bridge.newLuaComponent(def, overrides)

	obj := engine.NewGameObject("drawer", "Drawer")
	obj.AddComponent(engine.NewTransformComponent())
	obj.AddComponent(drawer)

	drawer.callMethod("Toggle", nil)
	if got := drawer.Fields.RawGetString("state").String(); got != "1" {
		t.Fatalf("expected opening state, got %s", got)
	}
	obj.DispatchTick(100)
	tr := obj.GetTransformComponent()
	pos := tr.GetPosition()
	if pos.Z < 0.11 || pos.Z > 0.13 {
		t.Fatalf("expected 0.12 slide after 100ms, got %v", pos.Z)
	}

	drawer.callMethod("Toggle", nil)
	obj.DispatchTick(1000)
	if pos := tr.GetPosition(); pos.Z > 0.001 {
		t.Fatalf("expected drawer closed, got z=%v", pos.Z)
	}
	if got := drawer.Fields.RawGetString("state").String(); got != "0" {
		t.Fatalf("expected closed state, got %s", got)
	}
}
