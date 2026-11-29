package props

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	lifecycle "github.com/SamSoupSauce/project-engine/pkg/physics"
)

type gaterTestExecutor struct {
	adds    int
	removes int
}

func (e *gaterTestExecutor) AddBody(task lifecycle.LifecycleTask) (uint32, error) {
	e.adds++
	return uint32(200 + e.adds), nil
}
func (e *gaterTestExecutor) RemoveBody(lifecycle.LifecycleTask) (*lifecycle.BodySnapshot, error) {
	e.removes++
	return &lifecycle.BodySnapshot{}, nil
}
func (e *gaterTestExecutor) SleepBody(lifecycle.LifecycleTask) error { return nil }
func (e *gaterTestExecutor) WakeBody(lifecycle.LifecycleTask) error  { return nil }

func TestContainerGaterHydratesNearPlayerAndEvictsFarClosedDrawer(t *testing.T) {
	drawerObj := engine.NewGameObject("drawer", "Drawer")
	drawerObj.EnsureTransform().SetPosition(engine.NewVector3(0, 0, 0))
	drawer := NewDrawerComponent(engine.NewVector3(0, 0, 1), 0.35, 2, 2)
	drawerObj.AddComponent(drawer)

	gater := NewLODContainerGater(1.0)
	drawerObj.AddComponent(gater)
	cfg := &lifecycle.BodyConfig{
		ID:       "loot",
		Shape:    spatial.BoxShapeDesc(0.05, 0.05, 0.05),
		BodyType: engine.BodyDynamic,
		Mass:     0.5,
	}
	player := engine.NewGameObject("player", "Player")
	player.EnsureTransform().SetPosition(engine.NewVector3(0, 0, 3))
	gater.SetPlayer(player)

	exec := &gaterTestExecutor{}
	worker := lifecycle.NewTrickleWorkerWithExecutor(nil, 8, 4, exec)
	gater.SetWorker(worker)
	gater.AddContent(500, cfg)

	gater.FixedTick(10)
	if worker.PendingCount() != 0 {
		t.Fatalf("far closed gater queued %d tasks, want 0", worker.PendingCount())
	}
	if gater.Contents[0].Hydrated {
		t.Fatal("far closed content marked hydrated")
	}

	player.EnsureTransform().SetPosition(engine.NewVector3(0, 0, 0.5))
	gater.FixedTick(10)
	if worker.PendingCount() != 1 {
		t.Fatalf("near gater queued %d tasks, want 1", worker.PendingCount())
	}
	if !gater.Contents[0].Hydrated {
		t.Fatal("near content not marked hydrated")
	}
	worker.ProcessBudget()
	if exec.adds != 1 {
		t.Fatalf("executor adds = %d, want 1", exec.adds)
	}
	gater.FixedTick(10)
	if worker.PendingCount() != 0 {
		t.Fatalf("near gater re-queued hydration: pending=%d", worker.PendingCount())
	}

	player.EnsureTransform().SetPosition(engine.NewVector3(0, 0, 3))
	gater.FixedTick(10)
	if worker.PendingCount() != 1 || gater.Contents[0].Hydrated {
		t.Fatalf("far closed eviction pending=%d hydrated=%v", worker.PendingCount(), gater.Contents[0].Hydrated)
	}
	worker.ProcessBudget()
	if exec.removes != 1 {
		t.Fatalf("executor removes = %d, want 1", exec.removes)
	}
}

func TestContainerGaterOpeningDrawerHydratesFarContent(t *testing.T) {
	drawerObj := engine.NewGameObject("drawer", "Drawer")
	drawer := NewDrawerComponent(engine.NewVector3(0, 0, 1), 0.35, 2, 2)
	drawerObj.AddComponent(drawer)
	gater := NewLODContainerGater(0.5)
	drawerObj.AddComponent(gater)
	gater.AddContent(501, &lifecycle.BodyConfig{ID: "loot", Shape: spatial.BoxShapeDesc(0.05, 0.05, 0.05), BodyType: engine.BodyDynamic, Mass: 0.5})
	exec := &gaterTestExecutor{}
	worker := lifecycle.NewTrickleWorkerWithExecutor(nil, 8, 4, exec)
	gater.SetWorker(worker)

	drawer.Open()
	gater.FixedTick(10)
	if worker.PendingCount() != 1 || !gater.Contents[0].Hydrated {
		t.Fatalf("opening far gater pending=%d hydrated=%v, want 1/true", worker.PendingCount(), gater.Contents[0].Hydrated)
	}
}
