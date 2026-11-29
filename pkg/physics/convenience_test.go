package physics

import (
	"testing"
	"unsafe"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestNewTrickleWorkerAppliesDefaultBudgetAndBuffer(t *testing.T) {
	ptr := unsafe.Pointer(uintptr(0x1234))
	w := NewTrickleWorker(ptr, 0, 0)
	if got := w.Budget(); got != 1 {
		t.Fatalf("default budget = %d, want 1", got)
	}
	if got := w.JoltInterface(); got != ptr {
		t.Fatalf("jolt interface pointer = %p, want %p", got, ptr)
	}
	if !w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: 1, Config: boxConfig()}) {
		t.Fatal("default worker should accept at least one task")
	}
}

func TestTrickleWorkerQueueHelpers(t *testing.T) {
	exec := &recordingExecutor{}
	w := NewTrickleWorkerWithExecutor(nil, 16, 8, exec)

	if !w.QueueAdd(1, boxConfig(), nil) {
		t.Fatal("QueueAdd failed")
	}
	if !w.QueueRemove(2, 22, nil) {
		t.Fatal("QueueRemove failed")
	}
	if !w.QueueSleep(3, 33) {
		t.Fatal("QueueSleep failed")
	}
	if !w.QueueWake(4, 44) {
		t.Fatal("QueueWake failed")
	}
	if !w.QueueInstantiation(5, "prefabs/kitchen_toaster.json", engine.NewVector3(1, 2, 3)) {
		t.Fatal("QueueInstantiation failed")
	}
	if !w.QueueEviction(6, 66) {
		t.Fatal("QueueEviction failed")
	}
	if got := w.PendingCount(); got != 6 {
		t.Fatalf("pending count = %d, want 6", got)
	}

	w.ProcessBudget()
	if exec.adds != 2 {
		t.Fatalf("adds = %d, want 2 (QueueAdd and QueueInstantiation)", exec.adds)
	}
	if exec.removes != 2 {
		t.Fatalf("removes = %d, want 2", exec.removes)
	}
	if exec.sleeps != 1 || exec.wakes != 1 {
		t.Fatalf("sleeps=%d wakes=%d, want 1/1", exec.sleeps, exec.wakes)
	}
	if exec.lastAdd == nil || exec.lastAdd.Config == nil {
		t.Fatal("last add config missing")
	}
	if exec.lastAdd.Config.PrefabPath != "prefabs/kitchen_toaster.json" {
		t.Fatalf("prefab path = %q", exec.lastAdd.Config.PrefabPath)
	}
	if exec.lastAdd.Config.Position != engine.NewVector3(1, 2, 3) {
		t.Fatalf("instantiation position = %+v", exec.lastAdd.Config.Position)
	}
}
