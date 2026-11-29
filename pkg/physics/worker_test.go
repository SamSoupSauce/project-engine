package physics

import (
	"fmt"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

type recordingExecutor struct {
	adds    int
	removes int
	sleeps  int
	wakes   int
	nextID  uint32
	bodyID  uint32
	err     error
	lastAdd *LifecycleTask
}

func (r *recordingExecutor) AddBody(task LifecycleTask) (uint32, error) {
	r.adds++
	r.lastAdd = &task
	r.nextID++
	r.bodyID = r.nextID
	return r.bodyID, r.err
}

func (r *recordingExecutor) RemoveBody(task LifecycleTask) (*BodySnapshot, error) {
	r.removes++
	return &BodySnapshot{
		EntityID:        task.EntityID,
		BodyID:          task.BodyID,
		Position:        engine.NewVector3(1, 2, 3),
		Rotation:        engine.NewVector3(0, 90, 0),
		LinearVelocity:  engine.NewVector3(0.1, 0.2, 0.3),
		AngularVelocity: engine.NewVector3(0.4, 0.5, 0.6),
	}, r.err
}

func (r *recordingExecutor) SleepBody(task LifecycleTask) error {
	r.sleeps++
	return r.err
}

func (r *recordingExecutor) WakeBody(task LifecycleTask) error {
	r.wakes++
	return r.err
}

func boxConfig() *BodyConfig {
	return &BodyConfig{
		ID:       "test_body",
		Shape:    spatial.BoxShapeDesc(0.25, 0.25, 0.25),
		BodyType: engine.BodyDynamic,
		Mass:     1,
		Position: engine.NewVector3(1, 2, 3),
	}
}

func TestTrickleWorkerProcessesAtMostBudgetPerTick(t *testing.T) {
	exec := &recordingExecutor{}
	w := NewTrickleWorkerWithExecutor(nil, 128, 2, exec)

	for i := 0; i < 5; i++ {
		if !w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: uint64(i + 1), Config: boxConfig()}) {
			t.Fatalf("enqueue %d failed", i)
		}
	}
	if got := w.PendingCount(); got != 5 {
		t.Fatalf("pending count = %d, want 5", got)
	}

	if got := w.ProcessBudget(); got != 2 || exec.adds != 2 {
		t.Fatalf("first tick processed %d adds=%d, want 2/2", got, exec.adds)
	}
	if got := w.ProcessBudget(); got != 2 || exec.adds != 4 {
		t.Fatalf("second tick processed %d adds=%d, want 2/4", got, exec.adds)
	}
	if got := w.ProcessBudget(); got != 1 || exec.adds != 5 {
		t.Fatalf("third tick processed %d adds=%d, want 1/5", got, exec.adds)
	}
	if got := w.ProcessBudget(); got != 0 {
		t.Fatalf("empty tick processed %d, want 0", got)
	}
	if got := w.PendingCount(); got != 0 {
		t.Fatalf("pending count after drain = %d, want 0", got)
	}
}

func TestTrickleWorkerSaturatesWithoutBlocking(t *testing.T) {
	exec := &recordingExecutor{}
	w := NewTrickleWorkerWithExecutor(nil, 2, 1, exec)

	if !w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: 1, Config: boxConfig()}) {
		t.Fatal("first enqueue failed")
	}
	if !w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: 2, Config: boxConfig()}) {
		t.Fatal("second enqueue failed")
	}
	if w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: 3, Config: boxConfig()}) {
		t.Fatal("third enqueue should report saturation")
	}
	if got := w.PendingCount(); got != 2 {
		t.Fatalf("pending count = %d, want 2", got)
	}
}

func TestTrickleWorkerInvokesOnDoneWithBodyIDOrError(t *testing.T) {
	exec := &recordingExecutor{err: fmt.Errorf("boom")}
	w := NewTrickleWorkerWithExecutor(nil, 4, 1, exec)

	var gotID uint32
	var gotErr error
	w.Enqueue(LifecycleTask{
		Op:       OpAddBody,
		EntityID: 7,
		Config:   boxConfig(),
		OnDone: func(bodyID uint32, err error) {
			gotID = bodyID
			gotErr = err
		},
	})
	w.ProcessBudget()
	if gotErr == nil || gotErr.Error() != "boom" {
		t.Fatalf("OnDone error = %v, want boom", gotErr)
	}
	if gotID != 0 {
		t.Fatalf("OnDone body id = %d, want 0 on error", gotID)
	}
}

func TestTrickleWorkerCachesEvictionSnapshotAndRestoresIt(t *testing.T) {
	exec := &recordingExecutor{}
	w := NewTrickleWorkerWithExecutor(nil, 8, 4, exec)

	w.Enqueue(LifecycleTask{Op: OpRemoveBody, EntityID: 42, BodyID: 99})
	w.ProcessBudget()

	snap, ok := w.Snapshot(42)
	if !ok {
		t.Fatal("eviction snapshot missing")
	}
	if snap.Position != engine.NewVector3(1, 2, 3) || snap.Rotation != engine.NewVector3(0, 90, 0) {
		t.Fatalf("unexpected snapshot transform: %+v", snap)
	}

	cfg := boxConfig()
	cfg.Snapshot = snap
	w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: 42, Config: cfg})
	w.ProcessBudget()
	if exec.lastAdd == nil || exec.lastAdd.Config == nil || exec.lastAdd.Config.Snapshot == nil {
		t.Fatal("rehydrating add task did not carry the cached snapshot")
	}
}

func TestTrickleWorkerSetBudgetAndSleepWake(t *testing.T) {
	exec := &recordingExecutor{}
	w := NewTrickleWorkerWithExecutor(nil, 8, 1, exec)
	w.SetBudget(3)
	if got := w.Budget(); got != 3 {
		t.Fatalf("budget = %d, want 3", got)
	}
	w.SetBudget(0)
	if got := w.Budget(); got != 3 {
		t.Fatalf("budget after invalid set = %d, want 3", got)
	}
	for i := 0; i < 3; i++ {
		op := OpSleepBody
		if i == 1 {
			op = OpWakeBody
		}
		w.Enqueue(LifecycleTask{Op: op, EntityID: uint64(i), BodyID: uint32(i + 1)})
	}
	if got := w.ProcessBudget(); got != 3 {
		t.Fatalf("processed %d, want 3", got)
	}
	if exec.sleeps != 2 || exec.wakes != 1 {
		t.Fatalf("sleeps=%d wakes=%d, want 2/1", exec.sleeps, exec.wakes)
	}
}

func TestTrickleWorkerBatchAllocationOf100Adds(t *testing.T) {
	exec := &recordingExecutor{}
	w := NewTrickleWorkerWithExecutor(nil, 128, 2, exec)
	for i := 0; i < 100; i++ {
		if !w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: uint64(i + 1), Config: boxConfig()}) {
			t.Fatalf("enqueue %d failed", i)
		}
	}
	for tick := 0; tick < 50; tick++ {
		if got := w.ProcessBudget(); got != 2 {
			t.Fatalf("tick %d processed %d, want 2", tick, got)
		}
	}
	if exec.adds != 100 {
		t.Fatalf("adds = %d, want 100", exec.adds)
	}
	if got := w.PendingCount(); got != 0 {
		t.Fatalf("pending = %d, want 0", got)
	}
}

func TestTrickleWorkerQueueOverflow1000DoesNotPanic(t *testing.T) {
	exec := &recordingExecutor{}
	w := NewTrickleWorkerWithExecutor(nil, 64, 1000, exec)
	accepted := 0
	for i := 0; i < 1000; i++ {
		if w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: uint64(i + 1), Config: boxConfig()}) {
			accepted++
		}
	}
	if accepted != 64 {
		t.Fatalf("accepted = %d, want capacity 64", accepted)
	}
	if got := w.PendingCount(); got != 64 {
		t.Fatalf("pending = %d, want 64", got)
	}
	if got := w.ProcessBudget(); got != 64 {
		t.Fatalf("drained %d, want 64", got)
	}
	if exec.adds != 64 {
		t.Fatalf("adds = %d, want 64", exec.adds)
	}
}
