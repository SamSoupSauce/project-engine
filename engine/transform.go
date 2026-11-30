package engine

import "math"

// Transform represents spatial identity in 3D world/local space:
// position (meters), rotation (Euler angles in degrees), and scale.
type Transform struct {
	Position Vector3
	Rotation Vector3 // Pitch (X), Yaw (Y), Roll (Z) in degrees
	Scale    Vector3
}

// NewTransform returns an identity transform at origin with unit scale.
func NewTransform() Transform {
	return Transform{
		Position: NewVector3(0, 0, 0),
		Rotation: NewVector3(0, 0, 0),
		Scale:    NewVector3(1, 1, 1),
	}
}

// NewTransformAt creates a transform at a specific 3D coordinate with unit scale.
func NewTransformAt(pos Vector3) Transform {
	return Transform{
		Position: pos,
		Rotation: NewVector3(0, 0, 0),
		Scale:    NewVector3(1, 1, 1),
	}
}

// CombineTransforms combines a parent transform with a local child transform.
//
// The child is an offset after the parent: its position is scaled by the
// parent, rotated into the parent's orientation, then added to the parent's
// position. Rotations are composed (rather than naive angle sums), so a child
// follows a rotated parent correctly.
func CombineTransforms(parent, local Transform) Transform {
	scaledOffset := NewVector3(
		local.Position.X*parent.Scale.X,
		local.Position.Y*parent.Scale.Y,
		local.Position.Z*parent.Scale.Z,
	)
	worldPos := Vector3Add(parent.Position, RotateVectorEuler(scaledOffset, parent.Rotation))

	parentQ := quatFromEuler(parent.Rotation)
	localQ := quatFromEuler(local.Rotation)
	worldRot := quatToEulerYXZ(parentQ.mul(localQ))

	worldScale := NewVector3(
		parent.Scale.X*local.Scale.X,
		parent.Scale.Y*local.Scale.Y,
		parent.Scale.Z*local.Scale.Z,
	)
	return Transform{
		Position: worldPos,
		Rotation: worldRot,
		Scale:    worldScale,
	}
}

// WorldToLocalTransform converts a world transform into the local offset
// relative to parentWorld. It is the inverse of CombineTransforms.
func WorldToLocalTransform(parentWorld, world Transform) Transform {
	delta := NewVector3(
		world.Position.X-parentWorld.Position.X,
		world.Position.Y-parentWorld.Position.Y,
		world.Position.Z-parentWorld.Position.Z,
	)
	localPos := InverseRotateVectorEuler(delta, parentWorld.Rotation)
	localPos = NewVector3(
		safeDivide(localPos.X, parentWorld.Scale.X),
		safeDivide(localPos.Y, parentWorld.Scale.Y),
		safeDivide(localPos.Z, parentWorld.Scale.Z),
	)

	parentQ := quatFromEuler(parentWorld.Rotation)
	worldQ := quatFromEuler(world.Rotation)
	localRot := quatToEulerYXZ(parentQ.inverse().mul(worldQ))
	localScale := NewVector3(
		safeDivide(world.Scale.X, parentWorld.Scale.X),
		safeDivide(world.Scale.Y, parentWorld.Scale.Y),
		safeDivide(world.Scale.Z, parentWorld.Scale.Z),
	)
	return Transform{
		Position: localPos,
		Rotation: localRot,
		Scale:    localScale,
	}
}

// RotateVectorEuler applies the engine's Y * X * Z Euler order to a vector.
func RotateVectorEuler(v Vector3, eulerDeg Vector3) Vector3 {
	q := quatFromEuler(eulerDeg)
	return q.rotate(v)
}

// InverseRotateVectorEuler applies the inverse of a Y * X * Z Euler rotation.
func InverseRotateVectorEuler(v Vector3, eulerDeg Vector3) Vector3 {
	q := quatFromEuler(eulerDeg).inverse()
	return q.rotate(v)
}

func safeDivide(v, scale float32) float32 {
	if scale == 0 {
		return v
	}
	return v / scale
}

type quat struct {
	w, x, y, z float64
}

func quatFromEuler(deg Vector3) quat {
	const deg2rad = math.Pi / 180.0
	rx := float64(deg.X) * deg2rad * 0.5
	ry := float64(deg.Y) * deg2rad * 0.5
	rz := float64(deg.Z) * deg2rad * 0.5
	qx := quat{w: math.Cos(rx), x: math.Sin(rx)}
	qy := quat{w: math.Cos(ry), y: math.Sin(ry)}
	qz := quat{w: math.Cos(rz), z: math.Sin(rz)}
	return qy.mul(qx.mul(qz)).normalize()
}

func (q quat) mul(r quat) quat {
	return quat{
		w: q.w*r.w - q.x*r.x - q.y*r.y - q.z*r.z,
		x: q.w*r.x + q.x*r.w + q.y*r.z - q.z*r.y,
		y: q.w*r.y - q.x*r.z + q.y*r.w + q.z*r.x,
		z: q.w*r.z + q.x*r.y - q.y*r.x + q.z*r.w,
	}
}

func (q quat) inverse() quat {
	return quat{w: q.w, x: -q.x, y: -q.y, z: -q.z}
}

func (q quat) normalize() quat {
	n := math.Sqrt(q.w*q.w + q.x*q.x + q.y*q.y + q.z*q.z)
	if n < 1e-12 {
		return quat{w: 1}
	}
	return quat{w: q.w / n, x: q.x / n, y: q.y / n, z: q.z / n}
}

func (q quat) rotate(v Vector3) Vector3 {
	r := quat{x: float64(v.X), y: float64(v.Y), z: float64(v.Z)}
	// v' = q * v * q^-1
	out := q.mul(r).mul(q.inverse())
	return NewVector3(float32(out.x), float32(out.y), float32(out.z))
}

func quatToEulerYXZ(q quat) Vector3 {
	q = q.normalize()
	// Rotation matrix for q = qY * qX * qZ.
	m00 := 1 - 2*(q.y*q.y+q.z*q.z)
	m02 := 2 * (q.x*q.z + q.y*q.w)
	m10 := 2 * (q.x*q.y + q.z*q.w)
	m11 := 1 - 2*(q.x*q.x+q.z*q.z)
	m12 := 2 * (q.y*q.z - q.x*q.w)
	m20 := 2 * (q.x*q.z - q.y*q.w)
	m22 := 1 - 2*(q.x*q.x+q.y*q.y)

	sinX := clampFloat(-m12, -1, 1)
	x := math.Asin(sinX)
	y := math.Atan2(m02, m22)
	z := math.Atan2(m10, m11)
	_ = m00
	_ = m20
	const rad2deg = 180.0 / math.Pi
	return NewVector3(float32(x*rad2deg), float32(y*rad2deg), float32(z*rad2deg))
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
