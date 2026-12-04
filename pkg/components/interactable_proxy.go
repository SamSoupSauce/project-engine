// Package components exposes the generic interactable proxy at the path used
// by ticket 0042. The implementation lives in engine/spatial so the core
// scene graph and interaction controller can share it without an import cycle.
package components

import (
	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

type InteractableProxy = spatial.InteractableProxy
type InteractContext = spatial.InteractContext

func NewInteractableProxy(args ...any) *InteractableProxy {
	return spatial.NewInteractableProxy(args...)
}

func FindInteractableProxy(obj *engine.GameObject) *InteractableProxy {
	return spatial.FindInteractableProxy(obj)
}
