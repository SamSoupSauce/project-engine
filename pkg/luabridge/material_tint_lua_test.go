package luabridge

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
)

func TestMaterialLuaTintOverride(t *testing.T) {
	bridge := NewLuaBridge()
	defer bridge.Close()
	obj := engine.NewGameObject("shade", "Shade")
	obj.AddComponent(engine.NewTransformComponent())
	mc := components.NewMaterialComponent("cloth", nil)
	obj.AddComponent(mc)
	obj.AddComponent(engine.NewMeshComponent(""))
	obj.AddComponent(engine.NewMeshRenderable())

	pushGameObject(bridge.L, obj)
	bridge.L.SetGlobal("obj", bridge.L.Get(-1))
	bridge.L.Pop(1)

	err := bridge.L.DoString(`
		local m = obj:GetComponent("Material")
		assert(m ~= nil, "material missing")
		m:SetTint(0.2, 0.4, 0.8)
		assert(m.has_tint == true, "tint flag missing")
		local r, g, b = m:GetTint()
		assert(math.abs(r - 0.2) < 1e-5 and math.abs(g - 0.4) < 1e-5 and math.abs(b - 0.8) < 1e-5, "tint get failed")
		m:ClearTint()
		assert(m.has_tint == false, "clear tint failed")
	`)
	if err != nil {
		t.Fatalf("lua error: %v", err)
	}
}
