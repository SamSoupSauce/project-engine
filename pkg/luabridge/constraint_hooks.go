package luabridge

import (
	"github.com/SamSoupSauce/project-engine/engine"
	lua "github.com/yuin/gopher-lua"
)

// dispatchJointDisconnected sends the JointDisconnected hook to the
// constrained GameObject when its physics joint snaps. The event arguments
// mirror the Go ConstraintComponent callback:
//
//	JointDisconnected(child, parent, pullVector)
//
// child is the GameObject that was released, parent is the body it was
// attached to, and pullVector is the separating direction supplied by Jolt.
func (b *LuaBridge) dispatchJointDisconnected(child, parent *engine.GameObject, pullVector engine.Vector3) {
	if b == nil || b.L == nil || child == nil {
		return
	}
	b.stateMu.Lock()
	defer b.stateMu.Unlock()

	args := []lua.LValue{
		gameObjectArg(b.L, child),
		gameObjectArg(b.L, parent),
		vec3ToTable(b.L, pullVector),
	}
	if _, err := b.callObjectHook(b.L, child, "JointDisconnected", args); err != nil {
		b.recordHookError("Constraint", "JointDisconnected", err)
	}
}
