package luabridge

import (
	"path/filepath"
	"testing"
)

func TestParentTranslateLuaMovesSpawnedTree(t *testing.T) {
	bridge, scene, world, paths := newKitchenSinkTestScene(t)
	defer bridge.Close()
	defer world.Destroy()

	if err := bridge.L.DoFile(filepath.Join(paths.ScriptsDir, "scenes", "kitchen_sink.lua")); err != nil {
		t.Fatalf("load scene script: %v", err)
	}
	pushScene(bridge.L, scene)
	bridge.L.SetGlobal("test_scene", bridge.L.Get(-1))
	bridge.L.Pop(1)
	if _, err := bridge.Execute(`
		local parent = Engine.CreateGameObject("ParentTranslateParent", { id = "pt_parent" })
		local pt = parent:AddComponent("Transform")
		pt:SetPosition(1, 2, 3)
		local child = Engine.CreateGameObject("ParentTranslateChild", { id = "pt_child" })
		local ct = child:AddComponent("Transform")
		ct:SetPosition(4, 5, 6)
		parent:AddChild(child)
		local scene = test_scene
		scene:Spawn(parent)

		parent:ParentTranslate(10, 20, 30)
		local px, py, pz = pt:GetPosition()
		local cx, cy, cz = ct:GetPosition()
		assert(px == 11 and py == 22 and pz == 33, "parent ParentTranslate did not move transform")
		assert(cx == 14 and cy == 25 and cz == 36, "child ParentTranslate did not move transform")

		local unspawned = Engine.CreateGameObject("ParentTranslateUnspawned", { id = "pt_unspawned" })
		local ut = unspawned:AddComponent("Transform")
		ut:SetPosition(7, 8, 9)
		parent:AddChild(unspawned)
		parent:ParentTranslate(1, 1, 1)
		local ux, uy, uz = ut:GetPosition()
		assert(ux == 7 and uy == 8 and uz == 9, "unspawned child should not translate")

		parent:CallHook("ParentTranslate", 1, 2, 3)
		local hx, hy, hz = ct:GetPosition()
		assert(hx == 16 and hy == 28 and hz == 40, "ParentTranslate CallHook did not cascade")
	`); err != nil {
		t.Fatalf("parent translate lua error: %v", err)
	}
	_ = scene
}
