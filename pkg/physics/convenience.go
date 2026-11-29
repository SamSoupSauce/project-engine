package physics

import (
	"fmt"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

// QueueAdd enqueues one body creation task.
func (w *TrickleWorker) QueueAdd(entityID uint64, cfg *BodyConfig, onDone func(uint32, error)) bool {
	return w.Enqueue(LifecycleTask{Op: OpAddBody, EntityID: entityID, Config: cfg, OnDone: onDone})
}

// QueueRemove enqueues one body eviction task. The worker caches the resulting
// transform/velocity snapshot for later rehydration.
func (w *TrickleWorker) QueueRemove(entityID uint64, bodyID uint32, onDone func(uint32, error)) bool {
	return w.Enqueue(LifecycleTask{Op: OpRemoveBody, EntityID: entityID, BodyID: bodyID, OnDone: onDone})
}

// QueueSleep enqueues a transient deactivation task.
func (w *TrickleWorker) QueueSleep(entityID uint64, bodyID uint32) bool {
	return w.Enqueue(LifecycleTask{Op: OpSleepBody, EntityID: entityID, BodyID: bodyID})
}

// QueueWake enqueues a transient activation task.
func (w *TrickleWorker) QueueWake(entityID uint64, bodyID uint32) bool {
	return w.Enqueue(LifecycleTask{Op: OpWakeBody, EntityID: entityID, BodyID: bodyID})
}

// QueueInstantiation enqueues a prop body creation task. PrefabPath is carried
// in the config so a higher-level spawn hook can associate the visual object.
func (w *TrickleWorker) QueueInstantiation(entityID uint64, prefabPath string, position engine.Vector3) bool {
	cfg := &BodyConfig{
		ID:              fmt.Sprintf("lifecycle_entity_%d", entityID),
		PrefabPath:      prefabPath,
		Shape:           spatial.BoxShapeDesc(0.25, 0.25, 0.25),
		BodyType:        engine.BodyDynamic,
		Mass:            1.0,
		Friction:        0.5,
		Restitution:     0.1,
		LinearDamping:   0.05,
		AngularDamping:  0.05,
		GravityFactor:   1.0,
		Position:        position,
		LinearVelocity:  engine.Vector3{},
		AngularVelocity: engine.Vector3{},
	}
	return w.QueueAdd(entityID, cfg, nil)
}

// QueueEviction enqueues a prop body eviction task.
func (w *TrickleWorker) QueueEviction(entityID uint64, bodyID uint32) bool {
	return w.QueueRemove(entityID, bodyID, nil)
}
