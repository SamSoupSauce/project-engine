package engine

import (
	"math"
	"testing"
)

func TestCombineTransformsAppliesParentRotationAndScale(t *testing.T) {
	parent := Transform{
		Position: NewVector3(10, 0, 0),
		Rotation: NewVector3(0, 90, 0),
		Scale:    NewVector3(2, 2, 2),
	}
	child := Transform{
		Position: NewVector3(1, 0, 0),
		Rotation: NewVector3(0, 90, 0),
		Scale:    NewVector3(1, 1, 1),
	}
	world := CombineTransforms(parent, child)
	if !near(world.Position.X, 10) || !near(world.Position.Y, 0) || !near(world.Position.Z, -2) {
		t.Fatalf("child world position = %+v, want (10,0,-2)", world.Position)
	}
	if !near(world.Rotation.Y, 180) {
		t.Fatalf("child world yaw = %v, want 180", world.Rotation.Y)
	}

	local := WorldToLocalTransform(parent, world)
	if !near(local.Position.X, child.Position.X) || !near(local.Position.Y, child.Position.Y) || !near(local.Position.Z, child.Position.Z) {
		t.Fatalf("round-trip local position = %+v, want %+v", local.Position, child.Position)
	}
	if !near(local.Rotation.Y, child.Rotation.Y) {
		t.Fatalf("round-trip local yaw = %v, want %v", local.Rotation.Y, child.Rotation.Y)
	}
}

func TestWorldToLocalTransformRestoresChildOffset(t *testing.T) {
	parent := Transform{
		Position: NewVector3(-3, 4, 2),
		Rotation: NewVector3(20, -35, 12),
		Scale:    NewVector3(1.5, 0.75, 2),
	}
	child := Transform{
		Position: NewVector3(0.5, -0.25, 1.25),
		Rotation: NewVector3(-10, 45, 5),
		Scale:    NewVector3(1, 1, 1),
	}
	world := CombineTransforms(parent, child)
	local := WorldToLocalTransform(parent, world)
	if !near(local.Position.X, child.Position.X) || !near(local.Position.Y, child.Position.Y) || !near(local.Position.Z, child.Position.Z) {
		t.Fatalf("local position = %+v, want %+v", local.Position, child.Position)
	}
	if !near(local.Rotation.X, child.Rotation.X) || !near(local.Rotation.Y, child.Rotation.Y) || !near(local.Rotation.Z, child.Rotation.Z) {
		t.Fatalf("local rotation = %+v, want %+v", local.Rotation, child.Rotation)
	}
}

func near(a, b float32) bool {
	return math.Abs(float64(a-b)) < 0.001
}
