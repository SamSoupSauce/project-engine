package luabridge

import (
	"testing"

	lifecycle "github.com/SamSoupSauce/project-engine/pkg/physics"
)

func TestLuaJITLifecycleFFIExposesPhysicsModuleControls(t *testing.T) {
	bridge, err := NewLuaJITBridge()
	if err != nil {
		t.Fatalf("NewLuaJITBridge failed: %v", err)
	}
	defer bridge.Close()

	exec := &lifecycleTestExecutor{}
	worker := lifecycle.NewTrickleWorkerWithExecutor(nil, 8, 1, exec)
	SetActiveLifecycleWorker(worker)
	defer SetActiveLifecycleWorker(nil)

	if err := bridge.RegisterLifecycleFFI(); err != nil {
		t.Fatalf("RegisterLifecycleFFI failed: %v", err)
	}
	err = bridge.DoString(`
		local physics = require("physics")
		physics.SetTrickleBudget(4)
		result_budget = physics.GetTrickleBudget()
		result_entity = physics.EntityId("kitchen_toaster")
		result_before = physics.GetPendingLifecycleCount()
		physics.QueueInstantiation(21, "prefabs/kitchen_toaster.json", 1.0, 2.0, 3.0)
		physics.QueueEviction(22, 55)
		result_after = physics.GetPendingLifecycleCount()
	`)
	if err != nil {
		t.Fatalf("lua error: %v", err)
	}

	budget, ok := bridge.GetGlobalNumber("result_budget")
	if !ok || budget != 4 {
		t.Fatalf("result_budget = %v (ok=%v), want 4", budget, ok)
	}
	entity, ok := bridge.GetGlobalNumber("result_entity")
	wantEntity := float64(lifecycle.EntityID("kitchen_toaster"))
	if !ok || entity != wantEntity {
		t.Fatalf("result_entity = %v (ok=%v), want %v", entity, ok, wantEntity)
	}
	before, ok := bridge.GetGlobalNumber("result_before")
	if !ok || before != 0 {
		t.Fatalf("result_before = %v (ok=%v), want 0", before, ok)
	}
	after, ok := bridge.GetGlobalNumber("result_after")
	if !ok || after != 2 {
		t.Fatalf("result_after = %v (ok=%v), want 2", after, ok)
	}
	if got := worker.Budget(); got != 4 {
		t.Fatalf("worker budget = %d, want 4", got)
	}
	if got := worker.ProcessBudget(); got != 2 {
		t.Fatalf("processed %d tasks, want 2", got)
	}
	if exec.adds != 1 || exec.removes != 1 {
		t.Fatalf("executor adds=%d removes=%d, want 1/1", exec.adds, exec.removes)
	}
	if exec.lastAdd == nil || exec.lastAdd.Config == nil || exec.lastAdd.Config.PrefabPath != "prefabs/kitchen_toaster.json" {
		t.Fatalf("QueueInstantiation config = %+v", exec.lastAdd)
	}
}
