package props

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func findBreakableNode(t *testing.T, obj *engine.GameObject) *BreakableNodeComponent {
	t.Helper()
	if obj == nil {
		t.Fatal("nil object")
	}
	for _, c := range obj.Components {
		if b, ok := c.(*BreakableNodeComponent); ok {
			return b
		}
	}
	t.Fatalf("object %q has no BreakableNodeComponent", obj.ID)
	return nil
}

func TestModularChildBreakForces(t *testing.T) {
	root := &Node{
		ID:   "root",
		Pool: []GameObjectOption{{ID: "root_variant"}},
		Children: []NodeChild{
			{
				Node:       &Node{ID: "weak", Pool: []GameObjectOption{{ID: "weak_part"}}},
				BreakForce: 2.5,
			},
			{
				Node:       &Node{ID: "welded", Pool: []GameObjectOption{{ID: "welded_part"}}},
				BreakForce: InfiniteBreakForce,
			},
		},
	}
	scene := engine.NewBaseScene("modular_breaks")
	asm, err := Assemble(root, ModularBuildOptions{ID: "rig", Scene: scene})
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if asm.Root == nil || len(asm.Root.Children) != 2 {
		t.Fatalf("expected root with two children, got %+v", asm.Root)
	}
	weak := findBreakableNode(t, asm.ByNode["weak"])
	if weak.BreakForce != 2.5 || weak.Infinite() {
		t.Fatalf("weak break force = %v infinite=%v", weak.BreakForce, weak.Infinite())
	}
	welded := findBreakableNode(t, asm.ByNode["welded"])
	if !welded.Infinite() || welded.BreakForce != InfiniteBreakForce {
		t.Fatalf("welded break force = %v infinite=%v", welded.BreakForce, welded.Infinite())
	}
	if weak.ParentNodeID != "root" || welded.ParentNodeID != "root" {
		t.Fatalf("parent node ids = %q/%q", weak.ParentNodeID, welded.ParentNodeID)
	}
}

func TestModularEmptyPoolSkipsNodeButKeepsChildren(t *testing.T) {
	root := &Node{
		ID:   "socket",
		Pool: nil, // deliberately empty
		Children: []NodeChild{{
			Node:       &Node{ID: "leaf", Pool: []GameObjectOption{{ID: "leaf_part"}}},
			BreakForce: InfiniteBreakForce,
		}},
	}
	scene := engine.NewBaseScene("modular_empty")
	asm, err := Assemble(root, ModularBuildOptions{ID: "empty_root", Scene: scene})
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	if asm.Root != nil {
		t.Fatalf("empty-pool root must not spawn an object, got %q", asm.Root.ID)
	}
	if len(asm.TopLevel) != 1 || asm.ByNode["leaf"] == nil {
		t.Fatalf("expected one top-level leaf object, got %+v", asm.ByNode)
	}
	if len(scene.Root.Children) != 1 {
		t.Fatalf("expected leaf added to scene, got %d children", len(scene.Root.Children))
	}
}

func TestModularValidationRejectsBadBreakForceAndCycles(t *testing.T) {
	bad := &Node{ID: "bad", Pool: []GameObjectOption{{ID: "x"}}, Children: []NodeChild{{Node: &Node{ID: "child"}, BreakForce: -2}}}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected negative break force (other than -1) to fail validation")
	}

	cycle := &Node{ID: "cycle"}
	cycle.Children = []NodeChild{{Node: cycle, BreakForce: InfiniteBreakForce}}
	if err := cycle.Validate(); err == nil {
		t.Fatal("expected cycle to fail validation")
	}

	dup := &Node{ID: "root", Pool: []GameObjectOption{{ID: "same"}, {ID: "same"}}}
	if err := dup.Validate(); err == nil {
		t.Fatal("expected duplicate option ids to fail validation")
	}
}

func TestModularPinnedChildRespectsParentFilter(t *testing.T) {
	root := &Node{
		ID: "root",
		Pool: []GameObjectOption{{
			ID:           "small_body",
			ChildFilters: map[string][]string{"accessory": {"small"}},
		}},
		Children: []NodeChild{{
			Node: &Node{ID: "accessory", Pool: []GameObjectOption{
				{ID: "small_part", Tags: []string{"small"}},
				{ID: "large_part", Tags: []string{"large"}},
			}},
			BreakForce: InfiniteBreakForce,
		}},
	}
	if _, err := Assemble(root, ModularBuildOptions{
		Pins: map[string]string{"root": "small_body", "accessory": "large_part"},
	}); err == nil {
		t.Fatal("expected parent tag filter to reject the pinned large part")
	}
	asm, err := Assemble(root, ModularBuildOptions{
		Pins: map[string]string{"root": "small_body", "accessory": "small_part"},
	})
	if err != nil {
		t.Fatalf("valid pin should assemble: %v", err)
	}
	if asm.ByNode["accessory"] == nil {
		t.Fatal("small accessory missing")
	}
}
