package engine

import "testing"

type fakeJointTargetProvider struct {
	target *GameObject
}

func (p *fakeJointTargetProvider) Init(owner *GameObject) {}
func (p *fakeJointTargetProvider) Update(_ float32)       {}
func (p *fakeJointTargetProvider) Destroy()               {}
func (p *fakeJointTargetProvider) JointTranslateTarget() *GameObject {
	return p.target
}

type fakeJointTranslateListener struct {
	count    int
	source   *TransformComponent
	position Vector3
}

func (l *fakeJointTranslateListener) Init(owner *GameObject) {}
func (l *fakeJointTranslateListener) Update(_ float32)       {}
func (l *fakeJointTranslateListener) Destroy()               {}
func (l *fakeJointTranslateListener) OnJointTranslate(source *TransformComponent, newPosition Vector3) {
	l.count++
	l.source = source
	l.position = newPosition
}

func TestTransformTranslateTriggersJointTranslateOnJointTarget(t *testing.T) {
	source := NewGameObject("joint_source", "Joint Source")
	sourceTC := NewTransformComponentAt(NewVector3(1, 2, 3))
	source.AddComponent(sourceTC)

	target := NewGameObject("joint_target", "Joint Target")
	target.AddComponent(NewTransformComponent())
	listener := &fakeJointTranslateListener{}
	target.AddComponent(listener)

	source.AddComponent(&fakeJointTargetProvider{target: target})

	sourceTC.JointTranslate(NewVector3(2, 3, 4))
	if listener.count != 1 {
		t.Fatalf("JointTranslate count = %d, want 1", listener.count)
	}
	if listener.source != sourceTC {
		t.Fatal("JointTranslate received the wrong source Transform")
	}
	if listener.position.X != 3 || listener.position.Y != 5 || listener.position.Z != 7 {
		t.Fatalf("JointTranslate position = %+v, want (3,5,7)", listener.position)
	}
}

func TestParentTranslateAlsoTriggersJointTranslate(t *testing.T) {
	source := NewGameObject("joint_parent_source", "Joint Parent Source")
	sourceTC := NewTransformComponentAt(NewVector3(0, 0, 0))
	source.AddComponent(sourceTC)
	source.SetSpawned(true)

	target := NewGameObject("joint_parent_target", "Joint Parent Target")
	target.AddComponent(NewTransformComponent())
	listener := &fakeJointTranslateListener{}
	target.AddComponent(listener)
	source.AddComponent(&fakeJointTargetProvider{target: target})

	source.ParentTranslate(NewVector3(1, 0, 0))
	if listener.count != 1 {
		t.Fatalf("ParentTranslate JointTranslate count = %d, want 1", listener.count)
	}
}
