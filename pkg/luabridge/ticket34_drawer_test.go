package luabridge

import (
	"reflect"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	"github.com/SamSoupSauce/project-engine/pkg/props"
)

func TestDrawerPrefabSerializationAndSpawn(t *testing.T) {
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("physics world: %v", err)
	}
	defer world.Destroy()

	bridge := NewLuaBridge()
	defer bridge.Close()
	svc := bridge.PrefabEditor()
	svc.SetPhysicsWorld(world)

	obj := engine.NewGameObject("drawer_top", "DrawerTop")
	if err := svc.attachComponentFromSpec(obj, engine.PrefabComponentData{
		Name: "Transform",
		Details: map[string]any{
			"position": map[string]any{"x": 0.0, "y": 0.2, "z": 0.0},
		},
	}); err != nil {
		t.Fatalf("attach Transform: %v", err)
	}
	if err := svc.attachComponentFromSpec(obj, engine.PrefabComponentData{
		Name: "RigidBody",
		Details: map[string]any{
			"body_type": float64(engine.BodyKinematic),
			"mass":      1.0,
		},
	}); err != nil {
		t.Fatalf("attach RigidBody: %v", err)
	}
	if err := svc.attachComponentFromSpec(obj, engine.PrefabComponentData{
		Name: "Drawer",
		Details: map[string]any{
			"slide_axis":  map[string]any{"x": 0.0, "y": 0.0, "z": 1.0},
			"max_travel":  0.35,
			"open_speed":  1.2,
			"close_speed": 1.5,
			"locked":      false,
			"open_sound":  "drawer_slide_open.wav",
			"close_sound": "drawer_shut.wav",
		},
	}); err != nil {
		t.Fatalf("attach Drawer: %v", err)
	}
	drawer, _ := obj.GetComponent(reflect.TypeOf((*props.DrawerComponent)(nil))).(*props.DrawerComponent)
	if drawer == nil || drawer.MaxTravel != 0.35 || drawer.SlideAxis != engine.NewVector3(0, 0, 1) || drawer.OpenSound == "" {
		t.Fatalf("drawer = %+v", drawer)
	}
	rb, _ := obj.GetComponent(reflect.TypeOf((*spatial.RigidBody)(nil))).(*spatial.RigidBody)
	if rb == nil || rb.BodyID == spatial.InvalidBodyID || rb.BodyType != engine.BodyKinematic {
		t.Fatalf("rigid body = %+v", rb)
	}

	summary := buildComponentSummaryJSON(drawer)
	if summary.Name != "Drawer" || summary.Details["max_travel"] != float32(0.35) {
		t.Fatalf("drawer summary = %+v", summary)
	}

	if err := svc.attachComponentFromSpec(obj, engine.PrefabComponentData{
		Name:    "LODContainerGater",
		Details: map[string]any{"wake_radius": 1.0},
	}); err != nil {
		t.Fatalf("attach LODContainerGater: %v", err)
	}
	gater, _ := obj.GetComponent(reflect.TypeOf((*props.LODContainerGater)(nil))).(*props.LODContainerGater)
	if gater == nil || gater.WakeRadius != 1.0 {
		t.Fatalf("gater = %+v", gater)
	}
	gSummary := buildComponentSummaryJSON(gater)
	if gSummary.Name != "LODContainerGater" || gSummary.Details["wake_radius"] != float32(1) {
		t.Fatalf("gater summary = %+v", gSummary)
	}
}
