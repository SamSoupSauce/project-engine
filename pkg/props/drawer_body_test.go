package props

import (
	"math"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

func TestDrawerKinematicBodyTracksWorldSlide(t *testing.T) {
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("physics world: %v", err)
	}
	defer world.Destroy()

	root := engine.NewGameObject("table_root", "TableRoot")
	root.EnsureTransform().SetPosition(engine.NewVector3(2, 0, 0))
	drawer := engine.NewGameObject("drawer_top", "DrawerTop")
	drawer.EnsureTransform().SetPosition(engine.NewVector3(0, 0.2, 0))
	root.AddChild(drawer)

	rb := spatial.NewRigidBody("drawer_top_rb", world, engine.BodyKinematic, spatial.BoxShapeDesc(0.2, 0.2, 0.2))
	drawer.AddComponent(rb)
	if rb.BodyID == spatial.InvalidBodyID {
		t.Fatal("drawer body was not attached")
	}
	if got := rb.GetPosition(); math.Abs(float64(got.X-2)) > 0.01 || math.Abs(float64(got.Y-0.2)) > 0.01 {
		t.Fatalf("drawer body initial world position = %+v, want x=2 y=0.2", got)
	}

	d := NewDrawerComponent(engine.NewVector3(0, 0, 1), 0.35, 2, 2)
	drawer.AddComponent(d)
	d.Open()
	d.FixedTick(1000)
	for i := 0; i < 6; i++ {
		world.StepSimulation(1.0 / 60.0)
	}

	if got := drawer.GetTransformComponent().GetPosition(); got != engine.NewVector3(0, 0.2, 0.35) {
		t.Fatalf("drawer local transform = %+v, want local z=0.35", got)
	}
	body := world.GetBodyByID(rb.BodyID)
	if body == nil {
		t.Fatal("drawer body missing after step")
	}
	if got := body.GetPosition(); math.Abs(float64(got.X-2)) > 0.02 || math.Abs(float64(got.Y-0.2)) > 0.02 || math.Abs(float64(got.Z-0.35)) > 0.05 {
		t.Fatalf("drawer body world position = %+v, want {2, 0.2, 0.35}", got)
	}
}
