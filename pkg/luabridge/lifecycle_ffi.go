package luabridge

/*
#include <stdlib.h>
*/
import "C"

import (
	"sync"

	"github.com/SamSoupSauce/project-engine/engine"
	lifecycle "github.com/SamSoupSauce/project-engine/pkg/physics"
)

var (
	lifecycleWorkerMu     sync.RWMutex
	activeLifecycleWorker *lifecycle.TrickleWorker
)

// SetActiveLifecycleWorker binds the process-wide worker used by the LuaJIT FFI shims.
func SetActiveLifecycleWorker(worker *lifecycle.TrickleWorker) {
	lifecycleWorkerMu.Lock()
	activeLifecycleWorker = worker
	lifecycleWorkerMu.Unlock()
}

// ActiveLifecycleWorker returns the process-wide LuaJIT lifecycle worker.
func ActiveLifecycleWorker() *lifecycle.TrickleWorker {
	lifecycleWorkerMu.RLock()
	defer lifecycleWorkerMu.RUnlock()
	return activeLifecycleWorker
}

//export Lifecycle_SetBudget
func Lifecycle_SetBudget(budget C.int) {
	if w := ActiveLifecycleWorker(); w != nil {
		w.SetBudget(int(budget))
	}
}

//export Lifecycle_GetBudget
func Lifecycle_GetBudget() C.int {
	if w := ActiveLifecycleWorker(); w != nil {
		return C.int(w.Budget())
	}
	return 0
}

//export Lifecycle_PendingCount
func Lifecycle_PendingCount() C.int {
	if w := ActiveLifecycleWorker(); w != nil {
		return C.int(w.PendingCount())
	}
	return 0
}

//export Lifecycle_EntityId
func Lifecycle_EntityId(name *C.char) C.ulonglong {
	if name == nil {
		return 0
	}
	return C.ulonglong(lifecycle.EntityID(C.GoString(name)))
}

//export Lifecycle_QueueEviction
func Lifecycle_QueueEviction(entityID C.ulonglong, bodyID C.uint) C.int {
	w := ActiveLifecycleWorker()
	if w == nil {
		return 0
	}
	if w.QueueEviction(uint64(entityID), uint32(bodyID)) {
		return 1
	}
	return 0
}

//export Lifecycle_QueueInstantiation
func Lifecycle_QueueInstantiation(entityID C.ulonglong, prefabPath *C.char, x, y, z C.float) C.int {
	w := ActiveLifecycleWorker()
	if w == nil {
		return 0
	}
	path := ""
	if prefabPath != nil {
		path = C.GoString(prefabPath)
	}
	if w.QueueInstantiation(uint64(entityID), path, engine.NewVector3(float32(x), float32(y), float32(z))) {
		return 1
	}
	return 0
}
