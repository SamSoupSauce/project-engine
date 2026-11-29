package physics

import (
	"math"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

func vecClose(a, b engine.Vector3, tol float32) bool {
	return math.Abs(float64(a.X-b.X)) <= float64(tol) &&
		math.Abs(float64(a.Y-b.Y)) <= float64(tol) &&
		math.Abs(float64(a.Z-b.Z)) <= float64(tol)
}

func TestSpatialExecutorPreservesTransformAcrossEvictionAndRehydrate(t *testing.T) {
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("physics world: %v", err)
	}
	defer world.Destroy()
	exec := NewSpatialExecutor(world)

	cfg := boxConfig()
	cfg.ID = "fidelity_body"
	cfg.Position = engine.NewVector3(1.25, 2.5, -3.0)
	cfg.Rotation = engine.NewVector3(0, 35, 0)
	cfg.LinearVelocity = engine.NewVector3(0.4, -0.2, 0.1)
	cfg.AngularVelocity = engine.NewVector3(0.05, 0.1, -0.15)

	bodyID, err := exec.AddBody(LifecycleTask{EntityID: 77, Config: cfg})
	if err != nil || bodyID == spatial.InvalidBodyID {
		t.Fatalf("AddBody = %d, %v", bodyID, err)
	}

	snap, err := exec.RemoveBody(LifecycleTask{EntityID: 77, BodyID: bodyID})
	if err != nil {
		t.Fatalf("RemoveBody: %v", err)
	}
	if !vecClose(snap.Position, cfg.Position, 0.01) || !vecClose(snap.Rotation, cfg.Rotation, 0.5) {
		t.Fatalf("snapshot transform = %+v / %+v, want %+v / %+v", snap.Position, snap.Rotation, cfg.Position, cfg.Rotation)
	}
	if !vecClose(snap.LinearVelocity, cfg.LinearVelocity, 0.01) || !vecClose(snap.AngularVelocity, cfg.AngularVelocity, 0.01) {
		t.Fatalf("snapshot velocity = %+v / %+v", snap.LinearVelocity, snap.AngularVelocity)
	}

	rehydrated := *cfg
	rehydrated.Snapshot = snap
	newID, err := exec.AddBody(LifecycleTask{EntityID: 77, Config: &rehydrated})
	if err != nil || newID == spatial.InvalidBodyID {
		t.Fatalf("rehydrate AddBody = %d, %v", newID, err)
	}
	rb := exec.byEntity[77]
	if rb == nil {
		t.Fatal("rehydrated body missing from executor registry")
	}
	if !vecClose(rb.GetPosition(), cfg.Position, 0.01) || !vecClose(rb.GetRotation(), cfg.Rotation, 0.5) {
		t.Fatalf("rehydrated transform = %+v / %+v", rb.GetPosition(), rb.GetRotation())
	}
	if !vecClose(rb.GetVelocity(), cfg.LinearVelocity, 0.01) || !vecClose(rb.GetAngularVelocity(), cfg.AngularVelocity, 0.01) {
		t.Fatalf("rehydrated velocity = %+v / %+v", rb.GetVelocity(), rb.GetAngularVelocity())
	}
}

func TestSpatialExecutorRegistersExistingBodyAndSleepsWakesEvicts(t *testing.T) {
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("physics world: %v", err)
	}
	defer world.Destroy()
	exec := NewSpatialExecutor(world)

	rb := spatial.NewRigidBody("registered_body", world, engine.BodyDynamic, spatial.BoxShapeDesc(0.25, 0.25, 0.25))
	rb.SetPosition(engine.NewVector3(4, 5, 6))
	rb.AttachToWorld(world)
	if rb.BodyID == spatial.InvalidBodyID {
		t.Fatal("body was not attached")
	}

	exec.RegisterBody(88, rb)
	if got := exec.byEntity[88]; got != rb {
		t.Fatalf("registered body = %p, want %p", got, rb)
	}
	if err := exec.SleepBody(LifecycleTask{EntityID: 88}); err != nil {
		t.Fatalf("SleepBody: %v", err)
	}
	if err := exec.WakeBody(LifecycleTask{EntityID: 88}); err != nil {
		t.Fatalf("WakeBody: %v", err)
	}
	snap, err := exec.RemoveBody(LifecycleTask{EntityID: 88})
	if err != nil {
		t.Fatalf("RemoveBody: %v", err)
	}
	if snap.EntityID != 88 || !vecClose(snap.Position, engine.NewVector3(4, 5, 6), 0.01) {
		t.Fatalf("snapshot = %+v", snap)
	}
	if got := world.BodyCount(); got != 0 {
		t.Fatalf("body count = %d, want 0", got)
	}
}

func TestTrickleWorkerMassEvictionChangesJoltBodyCountMonotonically(t *testing.T) {
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("physics world: %v", err)
	}
	defer world.Destroy()
	exec := NewSpatialExecutor(world)
	w := NewTrickleWorkerWithExecutor(nil, 128, 2, exec)

	bodyIDs := make([]uint32, 50)
	for i := 0; i < 50; i++ {
		idx := i
		if !w.QueueAdd(uint64(i+1), boxConfig(), func(id uint32, err error) {
			if err == nil {
				bodyIDs[idx] = id
			}
		}) {
			t.Fatalf("queue add %d failed", i)
		}
	}
	for tick := 0; tick < 25; tick++ {
		before := world.BodyCount()
		w.ProcessBudget()
		after := world.BodyCount()
		if after < before || after-before > 2 {
			t.Fatalf("add tick %d body count %d -> %d", tick, before, after)
		}
	}
	if got := world.BodyCount(); got != 50 {
		t.Fatalf("body count after allocation = %d, want 50", got)
	}

	for i := 0; i < 50; i++ {
		if !w.QueueRemove(uint64(i+1), bodyIDs[i], nil) {
			t.Fatalf("queue remove %d failed", i)
		}
	}
	for tick := 0; tick < 25; tick++ {
		before := world.BodyCount()
		w.ProcessBudget()
		after := world.BodyCount()
		if after > before || before-after > 2 {
			t.Fatalf("remove tick %d body count %d -> %d", tick, before, after)
		}
	}
	if got := world.BodyCount(); got != 0 {
		t.Fatalf("body count after eviction = %d, want 0", got)
	}
}
