package spatial

import (
	"reflect"

	"github.com/SamSoupSauce/project-engine/engine"
)

// InteractableProxy explicitly forwards raycast focus and activation from a
// descendant GameObject to a governing InteractiveComponent. The proxy is
// intentionally opt-in: nothing in the scene graph crawls upward by itself.
type InteractableProxy struct {
	Owner *engine.GameObject
	// TargetEntityID is the stable numeric ID of the governing GameObject.
	TargetEntityID uint64
	// TargetID is a string fallback used by authored content and scene lookups.
	TargetID string
	// Target is an optional direct reference that survives hash changes and is
	// primarily used by scripts/tests that already have the object pointer.
	Target *engine.GameObject
	// HighlightOnFocus controls whether this proxy's object participates in
	// the host's wireframe highlight pass.
	HighlightOnFocus bool
}

// NewInteractableProxy creates a proxy. The optional arguments may include a
// target *engine.GameObject, a target ID (uint64/int/string), and a highlight
// bool, making the constructor convenient from Go and tests.
func NewInteractableProxy(args ...any) *InteractableProxy {
	p := &InteractableProxy{}
	for _, arg := range args {
		switch v := arg.(type) {
		case *engine.GameObject:
			p.SetTarget(v)
		case bool:
			p.HighlightOnFocus = v
		case uint64:
			p.TargetEntityID = v
		case uint32:
			p.TargetEntityID = uint64(v)
		case int:
			p.TargetEntityID = uint64(v)
		case string:
			p.TargetID = v
		}
	}
	return p
}

func (p *InteractableProxy) Init(owner *engine.GameObject) { p.Owner = owner }
func (p *InteractableProxy) Update(_ float32)              {}
func (p *InteractableProxy) Destroy() {
	p.Owner = nil
	p.Target = nil
}

// SetTarget binds the governing GameObject and records both its string and
// numeric identity. It also accepts a numeric or string target ID for authored
// content.
func (p *InteractableProxy) SetTarget(target any) {
	if p == nil {
		return
	}
	switch v := target.(type) {
	case nil:
		p.Target = nil
		p.TargetID = ""
		p.TargetEntityID = 0
	case *engine.GameObject:
		p.Target = v
		if v == nil {
			p.TargetID = ""
			p.TargetEntityID = 0
			return
		}
		p.TargetID = v.ID
		p.TargetEntityID = v.EntityID()
	case uint64:
		p.SetTargetEntityID(v)
	case int:
		p.SetTargetEntityID(uint64(v))
	case string:
		p.SetTargetID(v)
	}
}

// SetTargetEntityID sets only the numeric target reference.
func (p *InteractableProxy) SetTargetEntityID(id uint64) {
	if p == nil {
		return
	}
	p.TargetEntityID = id
	p.Target = nil
}

// SetTargetID sets the string target fallback.
func (p *InteractableProxy) SetTargetID(id string) {
	if p == nil {
		return
	}
	p.TargetID = id
}

func (p *InteractableProxy) SetHighlight(highlight bool) {
	if p != nil {
		p.HighlightOnFocus = highlight
	}
}

// ResolveTarget returns the governing GameObject, preferring a live pointer,
// then the scene's numeric index, then the string ID fallback.
func (p *InteractableProxy) ResolveTarget(scene engine.Scene) *engine.GameObject {
	if p == nil {
		return nil
	}
	if p.Target != nil {
		return p.Target
	}
	if scene != nil {
		if finder, ok := scene.(interface {
			GetEntity(uint64) *engine.GameObject
		}); ok && p.TargetEntityID != 0 {
			if target := finder.GetEntity(p.TargetEntityID); target != nil {
				return target
			}
		}
		if finder, ok := scene.(interface {
			FindByEntityID(uint64) *engine.GameObject
		}); ok && p.TargetEntityID != 0 {
			if target := finder.FindByEntityID(p.TargetEntityID); target != nil {
				return target
			}
		}
		if finder, ok := scene.(interface {
			FindByID(string) *engine.GameObject
		}); ok {
			if p.TargetID != "" {
				if target := finder.FindByID(p.TargetID); target != nil {
					return target
				}
			}
		}
		if finder, ok := scene.(interface {
			FindByName(string) *engine.GameObject
		}); ok && p.TargetID != "" {
			if target := finder.FindByName(p.TargetID); target != nil {
				return target
			}
		}
		if lister, ok := scene.(interface {
			GetObjects() []*engine.GameObject
		}); ok && p.TargetEntityID != 0 {
			for _, obj := range lister.GetObjects() {
				if obj != nil && obj.EntityID() == p.TargetEntityID {
					return obj
				}
			}
		}
	}
	return nil
}

// FindInteractableProxy returns the proxy attached to obj, or nil.
func FindInteractableProxy(obj *engine.GameObject) *InteractableProxy {
	if obj == nil {
		return nil
	}
	comp := obj.GetComponent(reflect.TypeOf((*InteractableProxy)(nil)))
	if proxy, ok := comp.(*InteractableProxy); ok && proxy != nil {
		return proxy
	}
	return nil
}

// InteractContext identifies both the activation initiator and the exact child
// object struck by the ray.
type InteractContext struct {
	InitiatorID   uint64
	HitEntityID   uint64
	HitEntityName string
	HitPoint      engine.Vector3
	HitNormal     engine.Vector3
}

func NewInteractContext(initiator, hit *engine.GameObject, point, normal engine.Vector3) InteractContext {
	ctx := InteractContext{HitPoint: point, HitNormal: normal}
	if initiator != nil {
		ctx.InitiatorID = initiator.EntityID()
	}
	if hit != nil {
		ctx.HitEntityID = hit.EntityID()
		ctx.HitEntityName = hit.Name
	}
	return ctx
}

func proxyMatchesTarget(a, b *InteractableProxy) bool {
	if a == nil || b == nil {
		return false
	}
	if a.TargetEntityID != 0 && b.TargetEntityID != 0 {
		return a.TargetEntityID == b.TargetEntityID
	}
	if a.Target != nil && b.Target != nil {
		return a.Target == b.Target
	}
	return a.TargetID != "" && a.TargetID == b.TargetID
}

// FindProxiesForTarget walks root and returns every proxy registered to the
// same governing target as reference.
func FindProxiesForTarget(root *engine.GameObject, reference *InteractableProxy) []*InteractableProxy {
	if root == nil || reference == nil {
		return nil
	}
	out := make([]*InteractableProxy, 0, 4)
	seen := make(map[*InteractableProxy]bool)
	root.WalkTree(func(obj *engine.GameObject) {
		if proxy := FindInteractableProxy(obj); proxy != nil && !seen[proxy] && proxyMatchesTarget(proxy, reference) {
			seen[proxy] = true
			out = append(out, proxy)
		}
	})
	return out
}
