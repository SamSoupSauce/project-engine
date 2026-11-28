package components

import (
	"math"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	"github.com/SamSoupSauce/project-engine/pkg/materials"
)

func TestTicket32MaterialComponentResolution(t *testing.T) {
	obj := engine.NewGameObject("mug", "Ceramic Mug")
	mc := NewMaterialComponent("ceramic", nil)
	obj.AddComponent(mc)
	mc.Init(obj)

	if mc.MaterialID != "ceramic" {
		t.Fatalf("material id = %q", mc.MaterialID)
	}
	if got := mc.GetDensity(); got != 2400 {
		t.Fatalf("ceramic density = %v, want 2400", got)
	}
	if !mc.HasCraftingTag("brittle") {
		t.Fatal("ceramic should carry brittle tag")
	}
	tint, roughness, spec := mc.RenderTint()
	if tint[0] == 0 || roughness <= 0 || spec <= 0 {
		t.Fatalf("unexpected render material: tint=%v roughness=%v spec=%v", tint, roughness, spec)
	}
}

func TestTicket32LegacyRigidBodyMaterialMapsWhenComponentOmitted(t *testing.T) {
	obj := engine.NewGameObject("legacy_mug", "Legacy Mug")
	obj.AddComponent(engine.NewTransformComponent())
	rb := NewRigidBodyComponent(nil)
	rb.Material = "ceramic"
	obj.AddComponent(rb)
	mc := NewMaterialComponent("", nil)
	obj.AddComponent(mc)
	mc.Init(obj)
	if mc.MaterialID != "ceramic" {
		t.Fatalf("legacy ceramic did not map to catalog, got %q", mc.MaterialID)
	}
}

func TestTicket32AutoMassUsesVolumeAndDensity(t *testing.T) {
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("physics world: %v", err)
	}
	defer world.Destroy()

	obj := engine.NewGameObject("crate", "Wood Crate")
	tc := engine.NewTransformComponent()
	tc.SetScale(engine.NewVector3(2, 2, 2))
	obj.AddComponent(tc)
	obj.AddComponent(NewMaterialComponent("wood", nil))

	rb := NewRigidBodyComponent(world)
	rb.ShapeName = "box"
	rb.Mass = 0
	obj.AddComponent(rb)
	rb.Init(obj)
	rb.EnsureBody()

	// Default half extents are 0.25; scale 2 -> 0.5^3 * 8 = 1 m^3; wood = 500 kg/m^3.
	if rb.Body == nil {
		t.Fatal("expected Jolt body")
	}
	if math.Abs(float64(rb.Body.Mass-500)) > 0.01 {
		t.Fatalf("auto mass = %v, want 500", rb.Body.Mass)
	}
	if math.Abs(float64(rb.Friction-0.6)) > 0.001 {
		t.Fatalf("friction = %v, want 0.6 from wood", rb.Friction)
	}
}

func TestTicket32ExplicitMassWinsOverDensity(t *testing.T) {
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("physics world: %v", err)
	}
	defer world.Destroy()

	obj := engine.NewGameObject("heavy", "Heavy Crate")
	obj.AddComponent(engine.NewTransformComponent())
	obj.AddComponent(NewMaterialComponent("wood", nil))
	rb := NewRigidBodyComponent(world)
	rb.Mass = 42
	obj.AddComponent(rb)
	rb.Init(obj)
	rb.EnsureBody()
	if rb.Body == nil || rb.Body.Mass != 42 {
		t.Fatalf("explicit mass not respected: %+v", rb.Body)
	}
}

func TestTicket32PointAndSpotLightData(t *testing.T) {
	obj := engine.NewGameObject("lamp", "Lamp")
	tc := engine.NewTransformComponent()
	tc.SetPosition(engine.NewVector3(1, 2, 3))
	tc.SetRotation(engine.NewVector3(0, 90, 0))
	obj.AddComponent(tc)

	pl := NewPointLightComponent()
	pl.SetColor(1, 0.5, 0.25)
	pl.SetIntensity(4)
	pl.Range = 6
	obj.AddComponent(pl)
	pl.Init(obj)

	data := pl.LightData()
	if data.Kind != engine.LightKindPoint {
		t.Fatalf("kind = %v", data.Kind)
	}
	if data.Position != engine.NewVector3(1, 2, 3) {
		t.Fatalf("position = %+v", data.Position)
	}
	if data.Color != engine.NewVector3(1, 0.5, 0.25) || data.Intensity != 4 || data.Range != 6 {
		t.Fatalf("unexpected light data: %+v", data)
	}

	spot := NewSpotLightComponent()
	spot.SetColor(0.5, 0.7, 1)
	spot.InnerConeAngle = 15
	spot.OuterConeAngle = 30
	obj.AddComponent(spot)
	spot.Init(obj)
	sd := spot.LightData()
	// Local -Z rotated +90deg about Y points down -X.
	if math.Abs(float64(sd.Direction.X+1)) > 0.001 || math.Abs(float64(sd.Direction.Y)) > 0.001 || math.Abs(float64(sd.Direction.Z)) > 0.001 {
		t.Fatalf("spot direction = %+v, want (-1,0,0)", sd.Direction)
	}
	if sd.InnerConeDeg != 15 || sd.OuterConeDeg != 30 {
		t.Fatalf("cone angles = %v/%v", sd.InnerConeDeg, sd.OuterConeDeg)
	}
}

func TestTicket32SceneCollectLightsSkipsDisabled(t *testing.T) {
	scene := engine.NewBaseScene("lights")
	on := engine.NewGameObject("on", "On")
	on.AddComponent(engine.NewTransformComponent())
	pl := NewPointLightComponent()
	on.AddComponent(pl)
	pl.Init(on)
	scene.AddObject(on)

	off := engine.NewGameObject("off", "Off")
	off.AddComponent(engine.NewTransformComponent())
	sl := NewSpotLightComponent()
	sl.SetEnabled(false)
	off.AddComponent(sl)
	sl.Init(off)
	scene.AddObject(off)

	lights := scene.CollectLights()
	if len(lights) != 1 || lights[0].Kind != engine.LightKindPoint {
		t.Fatalf("expected only enabled point light, got %+v", lights)
	}
}

func TestTicket32MaterialCatalogDefaultIncludesSeven(t *testing.T) {
	if got := len(materials.Default().List()); got != 7 {
		t.Fatalf("default catalog has %d materials", got)
	}
}
