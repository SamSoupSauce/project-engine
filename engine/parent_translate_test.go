package engine

import "testing"

func TestParentTranslateMovesSpawnedTreeOnly(t *testing.T) {
	scene := NewBaseScene("ParentTranslateTest")
	parent := NewGameObject("parent", "Parent")
	parent.AddComponent(NewTransformComponentAt(NewVector3(1, 2, 3)))
	child := NewGameObject("child", "Child")
	child.AddComponent(NewTransformComponentAt(NewVector3(4, 5, 6)))
	parent.AddChild(child)
	scene.Spawn(parent, nil)

	parent.ParentTranslate(NewVector3(10, 20, 30))

	if got := parent.GetTransformComponent().GetPosition(); got != NewVector3(11, 22, 33) {
		t.Fatalf("parent position = %+v, want (11,22,33)", got)
	}
	if got := child.GetTransformComponent().GetPosition(); got != NewVector3(14, 25, 36) {
		t.Fatalf("child position = %+v, want (14,25,36)", got)
	}

	unspawned := NewGameObject("unspawned", "Unspawned")
	unspawned.AddComponent(NewTransformComponentAt(NewVector3(7, 8, 9)))
	parent.AddChild(unspawned)
	parent.ParentTranslate(NewVector3(1, 1, 1))
	if got := unspawned.GetTransformComponent().GetPosition(); got != NewVector3(7, 8, 9) {
		t.Fatalf("unspawned child moved to %+v, want (7,8,9)", got)
	}
}

func TestParentTranslateDispatchesComponentHook(t *testing.T) {
	scene := NewBaseScene("ParentTranslateHookTest")
	parent := NewGameObject("parent", "Parent")
	parent.AddComponent(NewTransformComponentAt(NewVector3(0, 0, 0)))
	child := NewGameObject("child", "Child")
	child.AddComponent(NewTransformComponentAt(NewVector3(1, 1, 1)))
	parent.AddChild(child)
	hook := &parentTranslateCapture{}
	child.AddComponent(hook)
	scene.Spawn(parent, nil)

	parent.GetTransformComponent().Translate(NewVector3(2, 3, 4))

	if hook.parent != parent.GetTransformComponent() {
		t.Fatal("hook did not receive the parent Transform component")
	}
	if hook.position != NewVector3(2, 3, 4) {
		t.Fatalf("hook position = %+v, want (2,3,4)", hook.position)
	}
	if got := parent.GetTransformComponent().GetPosition(); got != NewVector3(2, 3, 4) {
		t.Fatalf("object position = %+v, want (2,3,4)", got)
	}
	if got := child.GetWorldTransform().Position; got != NewVector3(3, 4, 5) {
		t.Fatalf("child world position = %+v, want (3,4,5)", got)
	}
}

type parentTranslateCapture struct {
	parent   *TransformComponent
	position Vector3
}

func (p *parentTranslateCapture) Init(*GameObject) {}
func (p *parentTranslateCapture) Update(float32)   {}
func (p *parentTranslateCapture) Destroy()         {}
func (p *parentTranslateCapture) OnParentTranslate(parent *TransformComponent, newPosition Vector3) {
	p.parent = parent
	p.position = newPosition
}
