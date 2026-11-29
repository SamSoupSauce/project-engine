package luabridge

import (
	"testing"

	lifecycle "github.com/SamSoupSauce/project-engine/pkg/physics"
	lua "github.com/yuin/gopher-lua"
)

type lifecycleTestExecutor struct {
	adds    int
	removes int
	lastAdd *lifecycle.LifecycleTask
}

func (e *lifecycleTestExecutor) AddBody(task lifecycle.LifecycleTask) (uint32, error) {
	e.adds++
	e.lastAdd = &task
	return uint32(100 + e.adds), nil
}

func (e *lifecycleTestExecutor) RemoveBody(task lifecycle.LifecycleTask) (*lifecycle.BodySnapshot, error) {
	e.removes++
	return &lifecycle.BodySnapshot{EntityID: task.EntityID, BodyID: task.BodyID}, nil
}

func (e *lifecycleTestExecutor) SleepBody(lifecycle.LifecycleTask) error { return nil }
func (e *lifecycleTestExecutor) WakeBody(lifecycle.LifecycleTask) error  { return nil }

func TestLifecycleLuaAPIsExposeBudgetPendingAndQueues(t *testing.T) {
	bridge := NewLuaBridge()
	exec := &lifecycleTestExecutor{}
	worker := lifecycle.NewTrickleWorkerWithExecutor(nil, 8, 1, exec)
	bridge.SetLifecycleWorker(worker)

	err := bridge.L.DoString(`
		physics.SetTrickleBudget(3)
		local budget = physics.GetTrickleBudget()
		local entity = physics.EntityId("kitchen_toaster")
		local before = physics.GetPendingLifecycleCount()
		physics.QueueInstantiation(11, "prefabs/kitchen_toaster.json", 1.0, 2.0, 3.0)
		physics.QueueEviction(12, 44)
		local after = physics.GetPendingLifecycleCount()
		result = budget .. "|" .. before .. "|" .. after
		result_entity = entity
	`)
	if err != nil {
		t.Fatalf("lua error: %v", err)
	}
	got := bridge.L.GetGlobal("result")
	if got.Type() != lua.LTString || got.String() != "3|0|2" {
		t.Fatalf("lua result = %v, want 3|0|2", got)
	}
	entityGlobal := bridge.L.GetGlobal("result_entity")
	wantEntity := float64(lifecycle.EntityID("kitchen_toaster"))
	if entityGlobal.Type() != lua.LTNumber || float64(entityGlobal.(lua.LNumber)) != wantEntity {
		t.Fatalf("lua EntityId = %v, want %v", entityGlobal, wantEntity)
	}
	if got := worker.Budget(); got != 3 {
		t.Fatalf("worker budget = %d, want 3", got)
	}
	if got := bridge.LifecycleWorker().ProcessBudget(); got != 2 {
		t.Fatalf("processed %d tasks, want 2", got)
	}
	if exec.adds != 1 || exec.removes != 1 {
		t.Fatalf("executor adds=%d removes=%d, want 1/1", exec.adds, exec.removes)
	}
	if exec.lastAdd == nil || exec.lastAdd.Config == nil {
		t.Fatal("QueueInstantiation did not produce a BodyConfig")
	}
	if exec.lastAdd.Config.PrefabPath != "prefabs/kitchen_toaster.json" {
		t.Fatalf("prefab path = %q", exec.lastAdd.Config.PrefabPath)
	}
}
