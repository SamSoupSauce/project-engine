// Package physics provides a metered single-threaded Jolt body lifecycle queue.
//
// The queue is drained by ProcessBudget from the engine's fixed pre-physics
// tick. That keeps AddBody/RemoveBody/Sleep/Wake mutations on one call path and
// avoids concurrent access to the Jolt BodyInterface during simulation steps.
package physics

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

// LifecycleOp defines the kind of mutation being queued.
type LifecycleOp uint8

const (
	OpAddBody LifecycleOp = iota
	OpRemoveBody
	OpSleepBody
	OpWakeBody
)

func (op LifecycleOp) String() string {
	switch op {
	case OpAddBody:
		return "AddBody"
	case OpRemoveBody:
		return "RemoveBody"
	case OpSleepBody:
		return "SleepBody"
	case OpWakeBody:
		return "WakeBody"
	default:
		return fmt.Sprintf("LifecycleOp(%d)", uint8(op))
	}
}

// BodySnapshot is the transform/velocity state captured before eviction.
type BodySnapshot struct {
	EntityID        uint64
	BodyID          uint32
	Position        engine.Vector3
	Rotation        engine.Vector3
	LinearVelocity  engine.Vector3
	AngularVelocity engine.Vector3
}

// Clone returns an independent copy.
func (s *BodySnapshot) Clone() *BodySnapshot {
	if s == nil {
		return nil
	}
	cp := *s
	return &cp
}

// BodyConfig describes a body to create or rehydrate.
type BodyConfig struct {
	ID              string
	PrefabPath      string
	Shape           spatial.ShapeDesc
	BodyType        engine.PhysicsBodyType
	Mass            float32
	Friction        float32
	Restitution     float32
	LinearDamping   float32
	AngularDamping  float32
	GravityFactor   float32
	UseCCD          bool
	UserData        uint32
	ObjectLayer     uint32
	HasCustomLayer  bool
	Position        engine.Vector3
	Rotation        engine.Vector3
	LinearVelocity  engine.Vector3
	AngularVelocity engine.Vector3
	Snapshot        *BodySnapshot
}

// LifecycleTask encapsulates one queued Jolt body operation.
type LifecycleTask struct {
	Op       LifecycleOp
	EntityID uint64
	BodyID   uint32
	Config   *BodyConfig
	OnDone   func(bodyID uint32, err error)
}

func (t LifecycleTask) done(bodyID uint32, err error) {
	if t.OnDone != nil {
		t.OnDone(bodyID, err)
	}
}

// LifecycleExecutor performs the actual Jolt body mutations. Implementations
// must be called from the worker's single ProcessBudget call path only.
type LifecycleExecutor interface {
	AddBody(task LifecycleTask) (uint32, error)
	RemoveBody(task LifecycleTask) (*BodySnapshot, error)
	SleepBody(task LifecycleTask) error
	WakeBody(task LifecycleTask) error
}

// TrickleWorker manages metered Jolt body additions and evictions.
type TrickleWorker struct {
	queue         chan LifecycleTask
	budgetPerTick int
	joltInterface unsafe.Pointer
	executor      LifecycleExecutor
	mu            sync.RWMutex
	pendingCount  int64
	snapshotsMu   sync.RWMutex
	snapshots     map[uint64]*BodySnapshot
}

// NewTrickleWorker initializes a worker with a fixed queue buffer and default budget.
func NewTrickleWorker(joltInterface unsafe.Pointer, bufferSize, budgetPerTick int) *TrickleWorker {
	return NewTrickleWorkerWithExecutor(joltInterface, bufferSize, budgetPerTick, nil)
}

// NewTrickleWorkerWithExecutor initializes a worker with a concrete executor.
func NewTrickleWorkerWithExecutor(joltInterface unsafe.Pointer, bufferSize, budgetPerTick int, executor LifecycleExecutor) *TrickleWorker {
	if bufferSize <= 0 {
		bufferSize = 1024
	}
	if budgetPerTick <= 0 {
		budgetPerTick = 1
	}
	return &TrickleWorker{
		queue:         make(chan LifecycleTask, bufferSize),
		budgetPerTick: budgetPerTick,
		joltInterface: joltInterface,
		executor:      executor,
		snapshots:     make(map[uint64]*BodySnapshot),
	}
}

// SetExecutor replaces the worker's lifecycle executor.
func (w *TrickleWorker) SetExecutor(executor LifecycleExecutor) {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.executor = executor
	w.mu.Unlock()
}

// Enqueue submits a task without blocking the calling thread.
// It returns false when the fixed queue is saturated.
func (w *TrickleWorker) Enqueue(task LifecycleTask) bool {
	if w == nil {
		return false
	}
	select {
	case w.queue <- task:
		atomic.AddInt64(&w.pendingCount, 1)
		return true
	default:
		return false
	}
}

// ProcessBudget drains up to Budget() operations. It never blocks when empty.
func (w *TrickleWorker) ProcessBudget() int {
	if w == nil {
		return 0
	}
	budget := w.Budget()
	processed := 0
	for processed < budget {
		select {
		case task := <-w.queue:
			atomic.AddInt64(&w.pendingCount, -1)
			w.executeTask(task)
			processed++
		default:
			return processed
		}
	}
	return processed
}

// SetBudget changes the per-tick operation budget. Non-positive values are ignored.
func (w *TrickleWorker) SetBudget(budget int) {
	if w == nil || budget <= 0 {
		return
	}
	w.mu.Lock()
	w.budgetPerTick = budget
	w.mu.Unlock()
}

// Budget returns the current per-tick operation budget.
func (w *TrickleWorker) Budget() int {
	if w == nil {
		return 0
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.budgetPerTick
}

// PendingCount returns the number of queued tasks.
func (w *TrickleWorker) PendingCount() int {
	if w == nil {
		return 0
	}
	return int(atomic.LoadInt64(&w.pendingCount))
}

// JoltInterface returns the raw JPH_BodyInterface pointer the worker was created with.
func (w *TrickleWorker) JoltInterface() unsafe.Pointer {
	if w == nil {
		return nil
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.joltInterface
}

// Snapshot returns the latest cached eviction state for an entity.
func (w *TrickleWorker) Snapshot(entityID uint64) (*BodySnapshot, bool) {
	if w == nil {
		return nil, false
	}
	w.snapshotsMu.RLock()
	defer w.snapshotsMu.RUnlock()
	snap, ok := w.snapshots[entityID]
	if !ok {
		return nil, false
	}
	return snap.Clone(), true
}

func (w *TrickleWorker) cacheSnapshot(entityID uint64, snap *BodySnapshot) {
	if w == nil || snap == nil {
		return
	}
	cp := snap.Clone()
	if cp.EntityID == 0 {
		cp.EntityID = entityID
	}
	w.snapshotsMu.Lock()
	w.snapshots[entityID] = cp
	w.snapshotsMu.Unlock()
}

func (w *TrickleWorker) executorSnapshot() LifecycleExecutor {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.executor
}

func (w *TrickleWorker) executeTask(task LifecycleTask) {
	var err error
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("physics: lifecycle %s panicked: %v", task.Op, r)
		}
		task.done(task.BodyID, err)
	}()

	exec := w.executorSnapshot()
	if exec == nil {
		err = fmt.Errorf("physics: no lifecycle executor configured")
		return
	}

	switch task.Op {
	case OpAddBody:
		if task.Config == nil {
			err = fmt.Errorf("physics: %s requires a BodyConfig", task.Op)
			return
		}
		cfg := *task.Config
		if cfg.Snapshot == nil {
			if snap, ok := w.Snapshot(task.EntityID); ok {
				cfg.Snapshot = snap
			}
		}
		task.Config = &cfg
		bodyID, addErr := exec.AddBody(task)
		err = addErr
		if err == nil && bodyID != 0 {
			task.BodyID = bodyID
		}
	case OpRemoveBody:
		snap, removeErr := exec.RemoveBody(task)
		err = removeErr
		if err == nil && snap != nil {
			if snap.BodyID == 0 {
				snap.BodyID = task.BodyID
			}
			w.cacheSnapshot(task.EntityID, snap)
		}
	case OpSleepBody:
		err = exec.SleepBody(task)
	case OpWakeBody:
		err = exec.WakeBody(task)
	default:
		err = fmt.Errorf("physics: unknown lifecycle op %d", uint8(task.Op))
	}
}
