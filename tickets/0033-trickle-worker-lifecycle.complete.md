# Ticket 0033: Single-Threaded Trickle Worker Queue for Jolt Body Lifecycle & Eviction

**Branch:** `0033-trickle-worker-lifecycle`

**Components:** `pkg/physics`, `engine/spatial`, `pkg/luabridge`, `cmd/demo`

**License:** MPL-2.0

---

## Requirements Checklist

- [x] Non-blocking FIFO lifecycle queue for AddBody/RemoveBody/SleepBody/WakeBody.
- [x] Metered per-tick drain (`ProcessBudget`) with configurable budget.
- [x] Single-threaded Jolt mutation path: drains from the scene pre-tick hook before `StepSimulation`.
- [x] Transform/velocity snapshot on eviction and automatic rehydration on AddBody.
- [x] Queue saturation reports failure without blocking or panicking.
- [x] Lua bindings on both gopher-lua and LuaJIT `physics` modules.
- [x] Stable string-to-entity-ID helper (`physics.EntityId`) for Lua callers.
- [x] Demo integration with existing prop body registration and pre-tick worker drain.
- [x] Unit and Jolt-backed tests pass.

## Clarification Log

- Requirements were complete and clear; no clarifying questions were needed.
- Normalized the spec's `pkg/engine` references to the existing `engine/spatial` package.
- Used the actual `JPH_BodyInterface_*` JoltC symbols rather than the spec's illustrative `JoltC_BodyInterface_*` names.
- Implemented the ticket's "goroutine or pre-physics stage" option as a pre-physics tick drain. This keeps every Jolt mutation on the scene tick thread and removes the need for a second goroutine racing `StepSimulation`.
- `QueueInstantiation` queues the physics body and carries the prefab path as metadata. GameObject/visual prefab spawning remains the caller's responsibility; the worker's contract is Jolt body lifecycle.

---

## 1. Objective

Prevent frame drops caused by bulk instantiation or destruction of physics bodies during spatial zone crossings. Implement a dedicated single-threaded lifecycle worker in Go that processes incoming spawn and eviction commands sequentially against the Jolt C-API (`JoltC`), governed by a per-tick throughput budget.

---

## 2. Architectural Design

```
+-------------------------------------------------------------+
| Main Game Loop (Go / LuaJIT)                                |
|  - Zone scheduler detects player/actor crossing             |
|  - Room wakes / evicts 40+ clutter props                    |
+-------------------------------------------------------------+
                               |
                   Enqueue (Non-blocking Channel)
                               v
+-------------------------------------------------------------+
| Trickle Lifecycle Ring Buffer / Channel                     |
|  - FIFO backlog of pending AddBody / RemoveBody tasks       |
+-------------------------------------------------------------+
                               |
               Drain up to MAX_OPERATIONS_PER_TICK (e.g. 1-2)
                               v
+-------------------------------------------------------------+
| Single-Threaded Worker Goroutine (or pre-physics stage)     |
|  - JoltC: AddBody / RemoveBody / SetMotionType              |
|  - State snapshot serialization on eviction                 |
|  - Zero main-thread mutex contention on Jolt body interface |
+-------------------------------------------------------------+

```

1. **Dedicated Mutex Isolation:** Jolt's `BodyInterface` can suffer thread contention if multiple Go routines or the main render thread invoke creation/destruction while physics simulation steps run. Confining lifecycle mutations to a single worker pipeline eliminates lock contention.
2. **Budget Gating:** Operations are metered. Regardless of whether 150 items in a kitchen are evicted simultaneously, the worker only executes $N$ body additions or removals per engine tick ($N \in [1, 2]$ by default).
3. **Snapshot on Eviction:** Before removing a body from Jolt, its local transform and linear/angular velocity are recorded back into the owning `GameObject` or cached state block so it can resume seamlessly when rehydrated.

---

## 3. Data Structures & Go Specification

```go
package physics

import (
    "sync"
    "unsafe"
)

// LifecycleOp defines the kind of mutation being queued.
type LifecycleOp uint8

const (
    OpAddBody LifecycleOp = iota
    OpRemoveBody
    OpSleepBody
    OpWakeBody
)

// LifecycleTask encapsulates a single Jolt physics body operation.
type LifecycleTask struct {
    Op       LifecycleOp
    EntityID uint64
    BodyID   uint32
    Config   *BodyConfig // Used for OpAddBody (shape, initial transform, mass)
    OnDone   func(bodyID uint32, err error)
}

// TrickleWorker manages metered Jolt body additions and evictions.
type TrickleWorker struct {
    queue         chan LifecycleTask
    budgetPerTick int
    joltInterface unsafe.Pointer // JoltC BodyInterface handle
    mu            sync.RWMutex
    pendingCount  int64
}

// NewTrickleWorker initializes the worker with a fixed queue buffer and default budget.
func NewTrickleWorker(joltInterface unsafe.Pointer, bufferSize, budgetPerTick int) *TrickleWorker {
    if budgetPerTick <= 0 {
        budgetPerTick = 1
    }
    return &TrickleWorker{
        queue:         make(chan LifecycleTask, bufferSize),
        budgetPerTick: budgetPerTick,
        joltInterface: joltInterface,
    }
}

// Enqueue submits a task without blocking the calling thread.
// Returns false if the queue is saturated.
func (w *TrickleWorker) Enqueue(task LifecycleTask) bool {
    select {
    case w.queue <- task:
        return true
    default:
        return false // Queue saturated, handle backpressure or log warning
    }
}

// ProcessBudget drains up to budgetPerTick operations.
// Called once per fixed tick prior to Jolt PhysicsSystem::Update.
func (w *TrickleWorker) ProcessBudget() int {
    processed := 0
    for processed < w.budgetPerTick {
        select {
        case task := <-w.queue:
            w.executeTask(task)
            processed++
        default:
            // Backlog cleared for this tick
            return processed
        }
    }
    return processed
}

func (w *TrickleWorker) SetBudget(budget int) {
    if budget > 0 {
        w.budgetPerTick = budget
    }
}

func (w *TrickleWorker) PendingCount() int {
    return len(w.queue)
}

```

---

## 4. Execution Details & Jolt Integration

### OpAddBody

1. Check if the body already exists in Jolt's body table.
2. Call `JoltC_BodyInterface_CreateAndAddBody` using shape parameters from `task.Config`.
3. Set motion type (`Static`, `Kinematic`, or `Dynamic`).
4. Apply stored transform (position, rotation) and initial velocities.
5. If `task.OnDone` is provided, invoke it with the allocated `BodyID`.

### OpRemoveBody

1. Query current body transform and linear/angular velocity via `JoltC_BodyInterface_GetPositionAndRotation`.
2. Save these values into the associated `GameObject` state record.
3. Call `JoltC_BodyInterface_RemoveAndDestroyBody`.
4. Clear the `BodyID` reference on the engine GameObject.

### OpSleepBody / OpWakeBody

1. Use `JoltC_BodyInterface_DeactivateBody` or `JoltC_BodyInterface_ActivateBody` directly to toggle activity without destroying shapes when transient suspension is required instead of eviction.

---

## 5. Lua API Bindings

Expose lifecycle status and tuning controls to the Lua scripting layer:

```lua
-- Set how many operations the trickle worker can execute per 10ms engine tick
physics.SetTrickleBudget(2)

-- Query remaining tasks in the queue (useful for debug overlays / profiling)
local pending = physics.GetPendingLifecycleCount()

-- Queue a prop eviction explicitly from Lua
physics.QueueEviction(entityId)

-- Queue a prop instantiation explicitly from Lua
physics.QueueInstantiation(entityId, prefabPath, posX, posY, posZ)

```

---

## 6. Verification & Test Criteria

* [x] **Batch Allocation Test:** `TestTrickleWorkerBatchAllocationOf100Adds` queues 100 adds and verifies 2 drain per tick. `TestTrickleWorkerMassEvictionChangesJoltBodyCountMonotonically` also verifies real Jolt body allocation at 2 bodies/tick.
* [x] **Mass Eviction Test:** `TestTrickleWorkerMassEvictionChangesJoltBodyCountMonotonically` evicts 50 real Jolt bodies and confirms `BodyCount` decreases by at most the budget each tick. JoltC does not expose broadphase node count; `BodyCount` is the public proxy used here.
* [x] **Transform Fidelity:** `TestSpatialExecutorPreservesTransformAcrossEvictionAndRehydrate` removes a moving dynamic body, snapshots transform and linear/angular velocity, rehydrates a new body, and verifies both state sets.
* [x] **Queue Overflow Protection:** `TestTrickleWorkerQueueOverflow1000DoesNotPanic` submits 1,000 tasks into a 64-slot queue; saturation is reported via `false` without panicking or blocking.
* [x] **Zero-Deadlock Invariant:** `TestTrickleWorkerProcessesAtMostBudgetPerTick` calls `ProcessBudget` on an empty queue and receives `0` immediately.

## Completion Summary

- Added `pkg/physics` with `LifecycleTask`, `BodyConfig`, `BodySnapshot`, `TrickleWorker`, `SpatialExecutor`, queue helpers, and stable `EntityID` hashing.
- Added real Jolt integration methods in `engine/spatial`: angular velocity get/set, body activate/deactivate, body lookup/added checks, and sync-target cleanup.
- Added gopher-lua and LuaJIT `physics` bindings for budget, pending count, eviction, instantiation, and string entity IDs.
- Wired the demo's pre-tick hook to drain the worker before `StepSimulation` and register existing prop bodies.
- Verification: `make test` passed all packages; `go build ./...` passed; live headless agent-bridge check confirmed Lua budget/pending/queue calls and tick-driven eviction/rehydration.

