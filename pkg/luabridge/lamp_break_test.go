package luabridge

import (
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
)

func TestLampBreakTopSeparatesShadeAndBulbAndTurnsBulbOff(t *testing.T) {
	bridge, scene, world, paths := newKitchenSinkTestScene(t)
	defer bridge.Close()
	defer world.Destroy()

	if err := bridge.L.DoFile(filepath.Join(paths.ScriptsDir, "scenes", "kitchen_sink.lua")); err != nil {
		t.Fatalf("load scene script: %v", err)
	}
	if _, err := bridge.Execute("SpawnLamps()"); err != nil {
		t.Fatalf("spawn lamps: %v", err)
	}

	body := scene.FindByName("Ceramic Table Lamp Body")
	if body == nil {
		t.Fatal("table lamp body missing")
	}
	if len(body.Children) < 2 {
		t.Fatalf("lamp has %d children, want shade and bulb", len(body.Children))
	}
	oldChildren := append([]*engine.GameObject(nil), body.Children...)

	pushGameObject(bridge.L, body)
	bridge.L.SetGlobal("lamp_body", bridge.L.Get(-1))
	bridge.L.Pop(1)
	if err := bridge.L.DoString(`
		local breaker = lamp_body:GetComponent("LampBreak")
		assert(breaker ~= nil, "LampBreak component missing")
		assert(breaker:BreakTop() == true, "BreakTop failed")
		assert(breaker.broken == true, "breaker not marked broken")
		local shade = Engine.FindGameObject(lamp_body.id .. "_shade")
		local bulb = Engine.FindGameObject(lamp_body.id .. "_bulb")
		local st = shade:GetComponent("Transform")
		local bt = bulb:GetComponent("Transform")
		local sx, sy, sz = st:GetPosition()
		local bx, by, bz = bt:GetPosition()
		assert(math.abs(sx - bx) > 0.30, "shade and bulb did not separate")
		local sr = shade:GetComponent("RigidBody")
		local br = bulb:GetComponent("RigidBody")
		local svx = sr:GetVelocity()
		local bvx = br:GetVelocity()
		assert(svx * bvx < 0, "shade and bulb impulses must point apart")
	`); err != nil {
		t.Fatalf("break lua error: %v", err)
	}

	if len(body.Children) != 0 {
		t.Fatalf("lamp still has %d children after top break", len(body.Children))
	}
	for _, child := range oldChildren {
		if child.Active {
			t.Errorf("old child %q still active after replacement", child.ID)
		}
	}
	for _, child := range oldChildren {
		if light, ok := child.GetComponent(componentReflectType("PointLight")).(*components.PointLightComponent); ok && light != nil {
			if light.Enabled || light.Intensity != 0 {
				t.Errorf("original disconnected bulb light still on: enabled=%v intensity=%v", light.Enabled, light.Intensity)
			}
		}
	}

	shade := scene.FindByID(body.ID + "_shade")
	bulb := scene.FindByID(body.ID + "_bulb")
	if shade == nil || bulb == nil {
		t.Fatalf("detached props missing: shade=%v bulb=%v", shade, bulb)
	}
	if shade.Parent != scene.Root || bulb.Parent != scene.Root {
		t.Fatal("detached shade/bulb must be separate scene-root props")
	}
	if shade.GetComponent(componentReflectType("RigidBody")) == nil || bulb.GetComponent(componentReflectType("RigidBody")) == nil {
		t.Fatal("detached shade/bulb need physics bodies")
	}
	if light, ok := bulb.GetComponent(componentReflectType("PointLight")).(*components.PointLightComponent); ok && light != nil {
		if light.Enabled || light.Intensity != 0 {
			t.Fatalf("detached bulb light still on: enabled=%v intensity=%v", light.Enabled, light.Intensity)
		}
	}
	pushGameObject(bridge.L, bulb)
	bridge.L.SetGlobal("lamp_bulb", bridge.L.Get(-1))
	bridge.L.Pop(1)
	if err := bridge.L.DoString(`
		local bb = lamp_bulb:GetComponent("BulbBreak")
		assert(bb ~= nil, "detached bulb missing BulbBreak")
		local rb = lamp_bulb:GetComponent("RigidBody")
		rb:SetPosition(0, 0.05, 0)
		bb:Tick(10)
		assert(bb.shattered == true, "bulb did not shatter on floor contact")
	`); err != nil {
		t.Fatalf("bulb shatter lua error: %v", err)
	}
	if scene.FindByID(body.ID+"_bulb_glass_1") == nil {
		t.Fatal("broken glass fragments were not spawned")
	}
}
