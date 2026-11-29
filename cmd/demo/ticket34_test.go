package main

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	"github.com/SamSoupSauce/project-engine/pkg/props"
)

func TestFindDrawerAndBodyTargetsForInteract(t *testing.T) {
	root := engine.NewGameObject("root", "Root")
	drawerObj := engine.NewGameObject("drawer_top", "DrawerTop")
	drawerObj.EnsureTransform().SetPosition(engine.NewVector3(0, 0.6, 0))
	rb := spatial.NewRigidBody("drawer_top_rb", nil, engine.BodyKinematic, spatial.BoxShapeDesc(0.2, 0.2, 0.2))
	drawerObj.AddComponent(rb)
	drawerObj.AddComponent(props.NewDrawerComponent(engine.NewVector3(0, 0, 1), 0.35, 1.2, 1.5))
	root.AddChild(drawerObj)

	if got := findSceneObjectByBodyID(root, "drawer_top_rb"); got != drawerObj {
		t.Fatalf("body lookup = %v, want drawer object", got)
	}
	if got := findDrawerComponent(root); got == nil {
		t.Fatal("drawer lookup failed")
	}
	if got := findDrawerComponent(nil); got != nil {
		t.Fatalf("nil drawer lookup = %v", got)
	}
}
