package luabridge

import (
	"github.com/SamSoupSauce/project-engine/engine"
	lifecycle "github.com/SamSoupSauce/project-engine/pkg/physics"
	lua "github.com/yuin/gopher-lua"
)

// SetLifecycleWorker binds the metered Jolt body lifecycle worker to the bridge.
func (b *LuaBridge) SetLifecycleWorker(worker *lifecycle.TrickleWorker) {
	if b == nil {
		return
	}
	b.dataMu.Lock()
	b.lifecycleWorker = worker
	b.dataMu.Unlock()
}

// LifecycleWorker returns the bound lifecycle worker, if any.
func (b *LuaBridge) LifecycleWorker() *lifecycle.TrickleWorker {
	if b == nil {
		return nil
	}
	b.dataMu.RLock()
	defer b.dataMu.RUnlock()
	return b.lifecycleWorker
}

// registerLifecycleLuaAPIs exposes the ticket 0033 lifecycle controls on the
// gopher-lua `physics` table.
func (b *LuaBridge) registerLifecycleLuaAPIs() {
	tbl := b.L.NewTable()
	b.L.SetGlobal("physics", tbl)

	b.L.SetField(tbl, "SetTrickleBudget", b.L.NewFunction(func(L *lua.LState) int {
		worker := b.LifecycleWorker()
		if worker == nil {
			L.Push(lua.LFalse)
			return 1
		}
		worker.SetBudget(L.CheckInt(1))
		L.Push(lua.LTrue)
		return 1
	}))

	b.L.SetField(tbl, "GetTrickleBudget", b.L.NewFunction(func(L *lua.LState) int {
		worker := b.LifecycleWorker()
		if worker == nil {
			L.Push(lua.LNumber(0))
			return 1
		}
		L.Push(lua.LNumber(worker.Budget()))
		return 1
	}))

	b.L.SetField(tbl, "GetPendingLifecycleCount", b.L.NewFunction(func(L *lua.LState) int {
		worker := b.LifecycleWorker()
		if worker == nil {
			L.Push(lua.LNumber(0))
			return 1
		}
		L.Push(lua.LNumber(worker.PendingCount()))
		return 1
	}))

	b.L.SetField(tbl, "EntityId", b.L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LNumber(lifecycle.EntityID(L.CheckString(1))))
		return 1
	}))

	b.L.SetField(tbl, "QueueEviction", b.L.NewFunction(func(L *lua.LState) int {
		worker := b.LifecycleWorker()
		if worker == nil {
			L.Push(lua.LFalse)
			return 1
		}
		L.Push(lua.LBool(worker.QueueEviction(lifecycleEntityID(L, 1), uint32(L.OptNumber(2, 0)))))
		return 1
	}))

	b.L.SetField(tbl, "QueueInstantiation", b.L.NewFunction(func(L *lua.LState) int {
		worker := b.LifecycleWorker()
		if worker == nil {
			L.Push(lua.LFalse)
			return 1
		}
		prefabPath := L.OptString(2, "")
		pos := engine.NewVector3(
			float32(L.CheckNumber(3)),
			float32(L.CheckNumber(4)),
			float32(L.CheckNumber(5)),
		)
		L.Push(lua.LBool(worker.QueueInstantiation(lifecycleEntityID(L, 1), prefabPath, pos)))
		return 1
	}))
}

// lifecycleEntityID accepts either a numeric ID or a stable string name.
func lifecycleEntityID(L *lua.LState, idx int) uint64 {
	arg := L.Get(idx)
	if s, ok := arg.(lua.LString); ok {
		return lifecycle.EntityID(string(s))
	}
	return uint64(L.CheckNumber(idx))
}
