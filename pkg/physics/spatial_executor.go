package physics

import (
	"fmt"
	"sync"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

// SpatialExecutor performs lifecycle tasks against a real spatial.PhysicsWorld.
// It is not a goroutine: ProcessBudget is the single-threaded mutation point.
type SpatialExecutor struct {
	world *spatial.PhysicsWorld

	mu       sync.Mutex
	byEntity map[uint64]*spatial.RigidBody
	byBody   map[uint32]*spatial.RigidBody
}

// NewSpatialExecutor creates an executor bound to a Jolt PhysicsWorld.
func NewSpatialExecutor(world *spatial.PhysicsWorld) *SpatialExecutor {
	return &SpatialExecutor{
		world:    world,
		byEntity: make(map[uint64]*spatial.RigidBody),
		byBody:   make(map[uint32]*spatial.RigidBody),
	}
}

// RegisterBody associates an existing Jolt RigidBody with a lifecycle entity ID.
// This lets Lua QueueEviction(entityId) target bodies created outside the worker.
func (e *SpatialExecutor) RegisterBody(entityID uint64, rb *spatial.RigidBody) {
	if e == nil || rb == nil {
		return
	}
	e.mu.Lock()
	e.byEntity[entityID] = rb
	if rb.BodyID != spatial.InvalidBodyID {
		e.byBody[rb.BodyID] = rb
	}
	e.mu.Unlock()
}

// AddBody creates and registers a Jolt body from a queued config.
func (e *SpatialExecutor) AddBody(task LifecycleTask) (uint32, error) {
	if e == nil || e.world == nil {
		return 0, fmt.Errorf("physics: spatial executor has no world")
	}
	if task.Config == nil {
		return 0, fmt.Errorf("physics: AddBody requires a BodyConfig")
	}
	if task.BodyID != 0 && task.BodyID != spatial.InvalidBodyID && e.world.IsBodyAdded(task.BodyID) {
		if rb := e.world.GetBodyByID(task.BodyID); rb != nil {
			e.RegisterBody(task.EntityID, rb)
		}
		return task.BodyID, nil
	}

	cfg := task.Config
	pos, rot := cfg.Position, cfg.Rotation
	linear, angular := cfg.LinearVelocity, cfg.AngularVelocity
	if cfg.Snapshot != nil {
		pos = cfg.Snapshot.Position
		rot = cfg.Snapshot.Rotation
		linear = cfg.Snapshot.LinearVelocity
		angular = cfg.Snapshot.AngularVelocity
	}

	shape := cfg.Shape
	if shape.Kind == spatial.ShapeBox && shape.HalfExtents == (engine.Vector3{}) && shape.Radius == 0 && len(shape.HullPoints) == 0 {
		shape = spatial.BoxShapeDesc(0.25, 0.25, 0.25)
	}
	id := cfg.ID
	if id == "" {
		id = fmt.Sprintf("lifecycle_entity_%d", task.EntityID)
	}
	rb := spatial.NewRigidBody(id, e.world, cfg.BodyType, shape)
	if cfg.Mass > 0 {
		rb.Mass = cfg.Mass
	}
	if cfg.Friction > 0 {
		rb.Friction = cfg.Friction
	}
	if cfg.Restitution > 0 {
		rb.Restitution = cfg.Restitution
	}
	if cfg.LinearDamping > 0 {
		rb.LinearDamping = cfg.LinearDamping
	}
	if cfg.AngularDamping > 0 {
		rb.AngularDamping = cfg.AngularDamping
	}
	if cfg.GravityFactor != 0 {
		rb.GravityFactor = cfg.GravityFactor
	}
	rb.UseCCD = cfg.UseCCD
	rb.UserData = cfg.UserData
	rb.ObjectLayer = cfg.ObjectLayer
	rb.HasCustomLayer = cfg.HasCustomLayer
	rb.SetPosition(pos)
	rb.SetRotation(rot)
	rb.AttachToWorld(e.world)
	if rb.BodyID == spatial.InvalidBodyID {
		return 0, fmt.Errorf("physics: Jolt failed to allocate body for entity %d", task.EntityID)
	}
	rb.SetVelocity(linear)
	rb.SetAngularVelocity(angular)
	e.RegisterBody(task.EntityID, rb)
	return rb.BodyID, nil
}

// RemoveBody snapshots transform/velocity, then removes and destroys the Jolt body.
func (e *SpatialExecutor) RemoveBody(task LifecycleTask) (*BodySnapshot, error) {
	if e == nil || e.world == nil {
		return nil, fmt.Errorf("physics: spatial executor has no world")
	}
	rb := e.find(task.EntityID, task.BodyID)
	if rb == nil {
		return nil, fmt.Errorf("physics: no body registered for entity %d / body %d", task.EntityID, task.BodyID)
	}
	if rb.BodyID == spatial.InvalidBodyID {
		return nil, fmt.Errorf("physics: body for entity %d is not allocated", task.EntityID)
	}
	bodyID := rb.BodyID
	snap := &BodySnapshot{
		EntityID:        task.EntityID,
		BodyID:          bodyID,
		Position:        rb.GetPosition(),
		Rotation:        rb.GetRotation(),
		LinearVelocity:  rb.GetVelocity(),
		AngularVelocity: rb.GetAngularVelocity(),
	}
	rb.Destroy()
	e.world.UnregisterSyncTarget(bodyID)
	e.unregister(task.EntityID, bodyID)
	return snap, nil
}

// SleepBody deactivates a body without destroying it.
func (e *SpatialExecutor) SleepBody(task LifecycleTask) error {
	rb := e.find(task.EntityID, task.BodyID)
	if rb == nil {
		return fmt.Errorf("physics: no body registered for entity %d / body %d", task.EntityID, task.BodyID)
	}
	rb.Deactivate()
	return nil
}

// WakeBody activates a body without recreating it.
func (e *SpatialExecutor) WakeBody(task LifecycleTask) error {
	rb := e.find(task.EntityID, task.BodyID)
	if rb == nil {
		return fmt.Errorf("physics: no body registered for entity %d / body %d", task.EntityID, task.BodyID)
	}
	rb.Activate()
	return nil
}

func (e *SpatialExecutor) find(entityID uint64, bodyID uint32) *spatial.RigidBody {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	rb := e.byEntity[entityID]
	if rb == nil && bodyID != 0 && bodyID != spatial.InvalidBodyID {
		rb = e.byBody[bodyID]
	}
	e.mu.Unlock()
	if rb == nil && e.world != nil && bodyID != 0 && bodyID != spatial.InvalidBodyID {
		rb = e.world.GetBodyByID(bodyID)
	}
	return rb
}

func (e *SpatialExecutor) unregister(entityID uint64, bodyID uint32) {
	if e == nil {
		return
	}
	e.mu.Lock()
	delete(e.byEntity, entityID)
	delete(e.byBody, bodyID)
	e.mu.Unlock()
}
