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
	obj := NewGameObject("obj", "Object")
	obj.AddComponent(NewTransformComponentAt(NewVector3(0, 0, 0)))
	hook := &parentTranslateCapture{}
	obj.AddComponent(hook)
	scene.Spawn(obj, nil)

	obj.ParentTranslate(NewVector3(2, 3, 4))

	if hook.delta != NewVector3(2, 3, 4) {
		t.Fatalf("hook delta = %+v, want (2,3,4)", hook.delta)
	}
	if got := obj.GetTransformComponent().GetPosition(); got != NewVector3(2, 3, 4) {
		t.Fatalf("object position = %+v, want (2,3,4)", got)
	}
}

type parentTranslateCapture struct {
	delta Vector3
}

func (p *parentTranslateCapture) Init(*GameObject) {}
func (p *parentTranslateCapture) Update(float32)   {}
func (p *parentTranslateCapture) Destroy()         {}
func (p *parentTranslateCapture) OnParentTranslate(delta Vector3) {
	p.delta = delta
}
