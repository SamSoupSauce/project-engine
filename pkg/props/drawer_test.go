package props

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func newDrawerTestOwner(t *testing.T) (*engine.GameObject, *DrawerComponent) {
	t.Helper()
	obj := engine.NewGameObject("drawer_test", "DrawerTest")
	obj.EnsureTransform().SetPosition(engine.NewVector3(0, 0.2, 0))
	d := NewDrawerComponent(engine.NewVector3(0, 0, 1), 0.35, 1.2, 1.5)
	obj.AddComponent(d)
	return obj, d
}

func TestDrawerToggleAdvancesAndClampsAtMaxTravel(t *testing.T) {
	obj, d := newDrawerTestOwner(t)
	d.Toggle()
	if d.State != DrawerOpening {
		t.Fatalf("state = %v, want opening", d.State)
	}
	d.FixedTick(1000)
	if d.CurrentExt != 0.35 || d.State != DrawerOpen {
		t.Fatalf("after open ext=%v state=%v, want 0.35/open", d.CurrentExt, d.State)
	}
	if got := obj.GetTransformComponent().GetPosition(); got != engine.NewVector3(0, 0.2, 0.35) {
		t.Fatalf("open local position = %+v", got)
	}

	d.Toggle()
	if d.State != DrawerClosing {
		t.Fatalf("state = %v, want closing", d.State)
	}
	d.FixedTick(1000)
	if d.CurrentExt != 0 || d.State != DrawerClosed {
		t.Fatalf("after close ext=%v state=%v, want 0/closed", d.CurrentExt, d.State)
	}
	if got := obj.GetTransformComponent().GetPosition(); got != engine.NewVector3(0, 0.2, 0) {
		t.Fatalf("closed local position = %+v", got)
	}
}

func TestDrawerLockedIgnoresOpenAndToggle(t *testing.T) {
	_, d := newDrawerTestOwner(t)
	d.SetLocked(true)
	d.Toggle()
	d.Open()
	d.FixedTick(1000)
	if d.CurrentExt != 0 || d.State != DrawerClosed {
		t.Fatalf("locked drawer moved: ext=%v state=%v", d.CurrentExt, d.State)
	}
	if !d.IsLocked() {
		t.Fatal("IsLocked = false after SetLocked(true)")
	}
}

func TestDrawerHelpersAndNormalizedExtension(t *testing.T) {
	_, d := newDrawerTestOwner(t)
	d.MaxTravel = 1
	d.OpenSpeed = 1
	d.CloseSpeed = 1
	d.Open()
	d.FixedTick(500)
	if !d.IsOpen() {
		t.Fatal("IsOpen = false while opening")
	}
	d.Close()
	d.FixedTick(500)
	if d.IsOpen() {
		t.Fatal("IsOpen = true after closing to zero")
	}
	d.Open()
	d.FixedTick(500)
	if got := d.Normalized(); got < 0.49 || got > 0.51 {
		t.Fatalf("normalized = %v, want ~0.5", got)
	}
}

func TestDrawerChildFollowsDrawerMotion(t *testing.T) {
	root := engine.NewGameObject("table_root", "TableRoot")
	root.EnsureTransform().SetPosition(engine.NewVector3(2, 0, 0))
	drawer := engine.NewGameObject("drawer_top", "DrawerTop")
	drawer.EnsureTransform().SetPosition(engine.NewVector3(0, 0.2, 0))
	root.AddChild(drawer)
	d := NewDrawerComponent(engine.NewVector3(0, 0, 1), 0.35, 2, 2)
	drawer.AddComponent(d)

	content := engine.NewGameObject("drawer_content", "DrawerContent")
	content.EnsureTransform().SetPosition(engine.NewVector3(0, 0.02, 0))
	drawer.AddChild(content)

	d.Open()
	d.FixedTick(1000)
	want := engine.NewVector3(2, 0.22, 0.35)
	if got := content.GetWorldTransform().Position; got != want {
		t.Fatalf("child world position = %+v, want %+v", got, want)
	}
}
