package luabridge

import (
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

func TestSideTablePrefabUsesLuaDrawerComponent(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	paths := engine.ResolvedWorkspacePaths{
		RootDir:    root,
		AssetsDir:  filepath.Join(root, "assets"),
		ScriptsDir: filepath.Join(root, "scripts"),
		PrefabsDir: filepath.Join(root, "prefabs"),
	}
	bridge := NewLuaBridge()
	defer bridge.Close()
	bridge.SetWorkspacePaths(paths)
	scene := engine.NewBaseScene("test")
	bridge.BindScene(scene)

	pos := engine.NewVector3(1.8, 0, -0.6)
	rootObj, err := bridge.PrefabEditor().SpawnPrefabObject("furniture/side_table_01", PrefabSpawnOptions{
		ID:       "side_table_demo",
		Position: &pos,
		AutoAdd:  true,
	})
	if err != nil {
		t.Fatalf("spawn side table: %v", err)
	}
	var drawer *LuaComponent
	var drawerObj *engine.GameObject
	for _, child := range rootObj.Children {
		for _, comp := range child.Components {
			if lc, ok := comp.(*LuaComponent); ok && lc.TypeName == "Drawer" {
				drawer = lc
				drawerObj = child
				break
			}
		}
		if drawer != nil {
			break
		}
	}
	if drawer == nil || drawerObj == nil {
		t.Fatal("Lua Drawer component missing from side table prefab")
	}
	proxy := spatial.FindInteractableProxy(drawerObj)
	if proxy == nil {
		t.Fatal("side-table drawer is missing an explicit InteractableProxy")
	}
	if target := proxy.ResolveTarget(scene); target != rootObj {
		t.Fatalf("drawer proxy target = %v, want root %v", target, rootObj)
	}
	drawer.callMethod("Toggle", nil)
	if got := drawer.Fields.RawGetString("state").String(); got != "1" {
		t.Fatalf("drawer state = %s, want opening", got)
	}
	drawer.OnTick(100)
	if got := drawer.Fields.RawGetString("current_ext").String(); got == "0" {
		t.Fatal("drawer did not advance on fixed tick")
	}
}
