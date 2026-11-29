package props

import (
	"math"
	"reflect"

	"github.com/SamSoupSauce/project-engine/engine"
	lifecycle "github.com/SamSoupSauce/project-engine/pkg/physics"
)

// ContainerContent is one dormant/active prop inside a container.
type ContainerContent struct {
	EntityID uint64
	Object   *engine.GameObject
	Config   *lifecycle.BodyConfig
	BodyID   uint32
	Hydrated bool
}

// LODContainerGater keeps small contents out of Jolt until their drawer is open
// or the player is within WakeRadius. It drains through the ticket 0033 worker.
type LODContainerGater struct {
	Owner      *engine.GameObject
	Drawer     *DrawerComponent
	Worker     *lifecycle.TrickleWorker
	Player     *engine.GameObject
	WakeRadius float32
	Contents   []ContainerContent
}

// NewLODContainerGater creates a gater with the default 1.0m wake radius.
func NewLODContainerGater(wakeRadius float32) *LODContainerGater {
	if wakeRadius <= 0 {
		wakeRadius = 1.0
	}
	return &LODContainerGater{WakeRadius: wakeRadius}
}

// Init implements engine.Component.
func (g *LODContainerGater) Init(owner *engine.GameObject) {
	g.Owner = owner
	if owner == nil {
		return
	}
	if comp := owner.GetComponent(reflect.TypeOf((*DrawerComponent)(nil))); comp != nil {
		g.Drawer, _ = comp.(*DrawerComponent)
	}
	if g.WakeRadius <= 0 {
		g.WakeRadius = 1.0
	}
}

// Update implements engine.Component. Gating is fixed-tick driven.
func (g *LODContainerGater) Update(_ float32) {}

// FixedTick implements engine.FixedTickComponent.
func (g *LODContainerGater) FixedTick(_ int) {
	g.evaluate()
}

// SetWorker binds the metered lifecycle worker used for hydration/eviction.
func (g *LODContainerGater) SetWorker(worker *lifecycle.TrickleWorker) {
	if g == nil {
		return
	}
	g.Worker = worker
}

// SetPlayer binds the actor whose proximity wakes the container.
func (g *LODContainerGater) SetPlayer(player *engine.GameObject) {
	if g == nil {
		return
	}
	g.Player = player
}

// AddContent registers a dormant prop with the gater.
func (g *LODContainerGater) AddContent(entityID uint64, cfg *lifecycle.BodyConfig) {
	if g == nil {
		return
	}
	if cfg == nil {
		cfg = &lifecycle.BodyConfig{BodyType: engine.BodyDynamic, Mass: 0.5}
	}
	if cfg.ID == "" {
		cfg.ID = "container_content"
	}
	g.Contents = append(g.Contents, ContainerContent{EntityID: entityID, Config: cfg})
}

// Destroy implements engine.Component.
func (g *LODContainerGater) Destroy() {
	g.Owner = nil
	g.Drawer = nil
	g.Player = nil
	g.Worker = nil
}

func (g *LODContainerGater) evaluate() {
	if g == nil || g.Owner == nil || g.Worker == nil {
		return
	}
	active := g.shouldHydrate()
	for i := range g.Contents {
		content := &g.Contents[i]
		if active && !content.Hydrated {
			idx := i
			ok := g.Worker.QueueAdd(content.EntityID, content.Config, func(id uint32, err error) {
				if err != nil {
					g.Contents[idx].Hydrated = false
					return
				}
				g.Contents[idx].BodyID = id
			})
			if ok {
				content.Hydrated = true
			}
			continue
		}
		if !active && content.Hydrated {
			idx := i
			ok := g.Worker.QueueRemove(content.EntityID, content.BodyID, func(_ uint32, err error) {
				if err == nil {
					g.Contents[idx].BodyID = 0
				}
			})
			if ok {
				content.Hydrated = false
			}
		}
	}
}

func (g *LODContainerGater) shouldHydrate() bool {
	if g.Drawer != nil && g.Drawer.State != DrawerClosed {
		return true
	}
	if g.Player == nil {
		return false
	}
	ownerPos := g.Owner.GetWorldTransform().Position
	playerPos := g.Player.GetWorldTransform().Position
	dx := float64(ownerPos.X - playerPos.X)
	dy := float64(ownerPos.Y - playerPos.Y)
	dz := float64(ownerPos.Z - playerPos.Z)
	return math.Sqrt(dx*dx+dy*dy+dz*dz) <= float64(g.WakeRadius)
}
