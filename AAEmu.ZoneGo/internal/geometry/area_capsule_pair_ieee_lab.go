package geometry

import "math"

// AreaCapsuleTrianglePairIEEEInput names already qualified mesh/part data.
// SweepCenter is the original3933f340 request center (candidateZ+500), not
// the candidate or a guessed collider pivot. No asset or registration is inferred.
type AreaCapsuleTrianglePairIEEEInput struct {
	SweepCenter   Vec3
	Radius        float32
	HalfHeight    float32
	MeshFrame     PhysicalFrameIEEE
	LocalVertices [3]Vec3
	LocalNormal   Vec3
}

type PreparedAreaCapsuleTrianglePairIEEELab struct {
	Leaf          CapsuleTriangleParallelIEEEInput
	Origin        Vec3
	CastDirection Vec3
	CastLength    float32
}

// PrepareOriginalAreaCapsuleTrianglePairIEEELab preserves the vertical500m
// profile's native3514efb0 ->3514e580 ->351420d0/351c27a0 preparation.
// Both primitives use a common WORLD-oriented frame, recentered at mesh part
// position. Recenter f64->f32 happens BEFORE the capsule's f32 displacement;
// ending the world-space cast first changes rounding. Mesh vertices/normals
// reuse the existing original forward-frame arithmetic without duplicating data.
// This prepares ONE pair, not broadphase, flags/material gates or a World query.
func PrepareOriginalAreaCapsuleTrianglePairIEEELab(in AreaCapsuleTrianglePairIEEEInput) (PreparedAreaCapsuleTrianglePairIEEELab, error) {
	if !finiteVector(in.SweepCenter) || !finite(in.Radius) || !finite(in.HalfHeight) {
		return PreparedAreaCapsuleTrianglePairIEEELab{}, ErrSphereTriangleIEEENonfinite
	}
	if in.Radius <= 0 || in.HalfHeight < 0 {
		return PreparedAreaCapsuleTrianglePairIEEELab{}, ErrSphereTriangleIEEEProfile
	}
	if !physicalFrameValid(in.MeshFrame) {
		return PreparedAreaCapsuleTrianglePairIEEELab{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	if in.MeshFrame.Scale == 0 {
		return PreparedAreaCapsuleTrianglePairIEEELab{}, ErrPhysicalFrameIEEEZeroScale
	}
	o := rayTriangleIEEEOps{}
	origin := in.MeshFrame.Position
	position := Vec3{o.fromDouble(o.doubleSub(float64(in.SweepCenter.X), float64(origin.X))), o.fromDouble(o.doubleSub(float64(in.SweepCenter.Y), float64(origin.Y))), o.fromDouble(o.doubleSub(float64(in.SweepCenter.Z), float64(origin.Z)))}
	position = Vec3{o.add(position.X, o.mul(0, 500)), o.add(position.Y, o.mul(0, 500)), o.add(position.Z, o.mul(-1, 500))}
	identity := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	center, err := PhysicalFrameContactToWorldIEEELab(PhysicalFrameIEEE{Position: position, Basis: identity, Scale: 1}, PhysicalContactIEEE{Normal: Vec3{0, 0, 1}})
	if err != nil {
		return PreparedAreaCapsuleTrianglePairIEEELab{}, err
	}
	negativeZero := math.Float32frombits(0x80000000)
	prepared := PreparedAreaCapsuleTrianglePairIEEELab{Origin: origin, CastDirection: Vec3{0, 0, -1}, CastLength: 500,
		Leaf: CapsuleTriangleParallelIEEEInput{Center: center.Point, Radius: in.Radius, HalfHeight: in.HalfHeight, Direction: Vec3{negativeZero, negativeZero, 1}, MinDistance: 0}}
	frame := in.MeshFrame
	frame.Position = Vec3{}
	for i, p := range in.LocalVertices {
		contact, err := PhysicalFrameContactToWorldIEEELab(frame, PhysicalContactIEEE{Point: p, Normal: in.LocalNormal})
		if err != nil {
			return PreparedAreaCapsuleTrianglePairIEEELab{}, err
		}
		prepared.Leaf.Vertices[i] = contact.Point
		prepared.Leaf.TriangleNormal = contact.Normal
	}
	if o.bad {
		return PreparedAreaCapsuleTrianglePairIEEELab{}, ErrSphereTriangleIEEENonfinite
	}
	return prepared, nil
}
