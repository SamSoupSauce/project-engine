package luabridge

import (
	"strings"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
)

func TestTicket32LuaMaterialAndLightSetters(t *testing.T) {
	bridge := NewLuaBridge()
	obj := engine.NewGameObject("mug", "Ceramic Mug")
	obj.AddComponent(engine.NewTransformComponent())
	obj.AddComponent(components.NewMaterialComponent("ceramic", nil))
	pl := components.NewPointLightComponent()
	obj.AddComponent(pl)
	sl := components.NewSpotLightComponent()
	obj.AddComponent(sl)
	pushGameObject(bridge.L, obj)
	bridge.L.SetGlobal("obj", bridge.L.Get(-1))
	bridge.L.Pop(1)

	err := bridge.L.DoString(`
		local mat = obj:GetMaterial()
		assert(mat ~= nil, "material missing")
		assert(mat:GetID() == "ceramic", "id=" .. mat:GetID())
		assert(mat.density == 2400, "density=" .. tostring(mat.density))
		assert(mat:HasTag("brittle"), "brittle tag missing")
		assert(not mat:HasTag("metal"), "metal tag should be absent")

		local pl = obj:GetComponent("PointLight")
		assert(pl ~= nil, "point light missing")
		pl:SetColor(0.2, 0.4, 1.0)
		pl:SetIntensity(6.5)
		pl:SetRange(9.0)
		pl:SetEnabled(false)
		local r, g, b = pl:GetColor()
		assert(math.abs(r - 0.2) < 1e-5 and math.abs(b - 1.0) < 1e-5, "color get failed")
		assert(pl:GetIntensity() == 6.5, "intensity get failed")
		assert(pl:IsEnabled() == false, "enabled get failed")

		local sl = obj:GetComponent("SpotLight")
		assert(sl ~= nil, "spot light missing")
		sl:SetConeAngles(10, 20)
		sl:SetDirection(-1, -1, 0)
		assert(sl.inner_cone_angle == 10 and sl.outer_cone_angle == 20, "cone angles failed")
		local dx, dy, dz = sl:GetDirection()
		assert(dx == -1 and dy == -1 and dz == 0, "direction failed")
		return "ok"
	`)
	if err != nil {
		t.Fatalf("lua error: %v", err)
	}
	if pl.Intensity != 6.5 || pl.Enabled {
		t.Fatalf("point light setters did not stick: %+v", pl.LightBase)
	}
	if sl.InnerConeAngle != 10 || sl.OuterConeAngle != 20 {
		t.Fatalf("spot cone setters did not stick: %+v", sl)
	}

	summary := SerializeComponentJSON(components.NewMaterialComponent("ceramic", nil))
	if !strings.Contains(summary, `"material_id": "ceramic"`) {
		t.Fatalf("material serialization missing id: %s", summary)
	}
}

func TestTicket32LuaAddComponentLightAndMaterial(t *testing.T) {
	bridge := NewLuaBridge()
	obj := engine.NewGameObject("new_obj", "New Object")
	obj.AddComponent(engine.NewTransformComponent())
	pushGameObject(bridge.L, obj)
	bridge.L.SetGlobal("obj", bridge.L.Get(-1))
	bridge.L.Pop(1)

	err := bridge.L.DoString(`
		local pl = obj:AddComponent("PointLight")
		assert(pl ~= nil)
		pl:SetIntensity(2.0)
		local mat = obj:AddComponent("Material", "wood")
		assert(mat ~= nil)
		assert(mat:GetID() == "wood")
		assert(mat:GetDensity() == 500)
		assert(obj:GetMaterial() ~= nil)
		return true
	`)
	if err != nil {
		t.Fatalf("lua error: %v", err)
	}
}
