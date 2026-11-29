package luabridge

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/pkg/props"
)

func TestDrawerLuaControls(t *testing.T) {
	bridge := NewLuaBridge()
	defer bridge.Close()
	obj := engine.NewGameObject("drawer_top", "DrawerTop")
	obj.AddComponent(engine.NewTransformComponent())
	obj.AddComponent(props.NewDrawerComponent(engine.NewVector3(0, 0, 1), 0.35, 1.2, 1.5))
	pushGameObject(bridge.L, obj)
	bridge.L.SetGlobal("obj", bridge.L.Get(-1))
	bridge.L.Pop(1)

	err := bridge.L.DoString(`
		local d = obj:GetComponent("Drawer")
		assert(d ~= nil, "drawer missing")
		assert(math.abs(d.max_travel - 0.35) < 1e-5, "max_travel=" .. tostring(d.max_travel))
		assert(d.slide_axis.z == 1, "slide_axis.z=" .. tostring(d.slide_axis.z))
		local added = obj:AddComponent(Drawer)
		assert(added ~= nil and added:IsOpen() == false, "Drawer class AddComponent failed")
		assert(d:IsOpen() == false, "drawer should start closed")
		d:Toggle()
		assert(d:IsOpen() == true, "toggle should open")
		d:Close()
		assert(d:IsOpen() == false, "close should stop open state")
		d:SetLocked(true)
		assert(d:IsLocked() == true, "lock failed")
		d:Open()
		assert(d:IsOpen() == false, "locked drawer opened")
		return "ok"
	`)
	if err != nil {
		t.Fatalf("lua error: %v", err)
	}
}

func TestSideTableLuaInteractHook(t *testing.T) {
	bridge := NewLuaBridge()
	defer bridge.Close()
	root := engine.NewGameObject("table", "Table")
	drawerObj := engine.NewGameObject("drawer_top", "DrawerTop")
	drawerObj.AddComponent(engine.NewTransformComponent())
	drawerObj.AddComponent(props.NewDrawerComponent(engine.NewVector3(0, 0, 1), 0.35, 1.2, 1.5))
	root.AddChild(drawerObj)
	pushGameObject(bridge.L, root)
	bridge.L.SetGlobal("obj", bridge.L.Get(-1))
	bridge.L.Pop(1)

	if err := bridge.L.DoFile(filepath.Join("..", "..", "scripts", "side_table.lua")); err != nil {
		t.Fatalf("load side_table.lua: %v", err)
	}
	if err := bridge.L.DoString(`OnSideTableInteract(obj, nil, "drawer_top")`); err != nil {
		t.Fatalf("interact hook: %v", err)
	}
	drawer := drawerObj.GetComponent(reflect.TypeOf((*props.DrawerComponent)(nil))).(*props.DrawerComponent)
	if drawer == nil || drawer.State != props.DrawerOpening {
		t.Fatalf("drawer state after Lua interact = %+v", drawer)
	}
}
