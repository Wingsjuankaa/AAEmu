package geometry

import (
	"errors"
	"math"
)

var ErrCapsulePointIEEENonfiniteLab = errors.New("nonfinite capsule point IEEE input or operation")

// CapsuleGeometryPrimitiveIEEELab is the LOCAL primitive read by CCapsuleGeom
// slots40/100. It supplies no body identity, applied dimensions, pose, part
// flags or World admission. The numeric leaf does not normalize its axis or
// impose geometric validity rules absent from the original instructions.
type CapsuleGeometryPrimitiveIEEELab struct {
	Center, Axis       Vec3
	Radius, HalfHeight float32
}

// ReferencePoint copies the three center words (35038ce0). It performs no
// arithmetic or validation and preserves signed zeros and other bit patterns.
// Returning a value excludes the native ABI's unsupported overlapping buffers.
func (p CapsuleGeometryPrimitiveIEEELab) ReferencePoint() Vec3 { return p.Center }

// PointInsideStatus ports3513f7a0's finite scalar SSE profile. The return is the
// SIGN BIT of its final f32, not F<0 or a distance-to-segment test. Callers must
// first transform the point to this geometry's local frame. A result alone is
// not the enclosing350874b0 physical query or permission to admit a spawn.
func (p CapsuleGeometryPrimitiveIEEELab) PointInsideStatus(point Vec3) (int32, error) {
	value, err := p.pointInsideValue(point)
	if err != nil {
		return 0, err
	}
	return int32(math.Float32bits(value) >> 31), nil
}

func (p CapsuleGeometryPrimitiveIEEELab) pointInsideValue(point Vec3) (float32, error) {
	if !finiteVector(point) || !finiteVector(p.Center) || !finiteVector(p.Axis) || !finite(p.Radius) || !finite(p.HalfHeight) {
		return 0, ErrCapsulePointIEEENonfiniteLab
	}
	o := rayTriangleIEEEOps{}
	abs := func(v float32) float32 { return math.Float32frombits(math.Float32bits(v) & 0x7fffffff) }
	d := Vec3{o.sub(point.X, p.Center.X), o.sub(point.Y, p.Center.Y), o.sub(point.Z, p.Center.Z)}
	t := o.add(o.add(o.mul(d.Y, p.Axis.Y), o.mul(d.X, p.Axis.X)), o.mul(d.Z, p.Axis.Z))
	u := Vec3{o.sub(d.X, o.mul(p.Axis.X, t)), o.sub(d.Y, o.mul(p.Axis.Y, t)), o.sub(d.Z, o.mul(p.Axis.Z, t))}
	rr := o.mul(p.Radius, p.Radius)
	a := o.sub(o.add(o.add(o.mul(u.Y, u.Y), o.mul(u.X, u.X)), o.mul(u.Z, u.Z)), rr)
	b := o.sub(abs(t), p.HalfHeight)
	v := o.mul(o.add(abs(o.sub(a, b)), o.add(a, b)), .5)
	sign := math.Float32frombits((math.Float32bits(t) & 0x80000000) | 0x3f800000)
	sh := o.mul(sign, p.HalfHeight)
	e := Vec3{o.sub(d.X, o.mul(p.Axis.X, sh)), o.sub(d.Y, o.mul(p.Axis.Y, sh)), o.sub(d.Z, o.mul(p.Axis.Z, sh))}
	c := o.sub(o.add(o.add(o.mul(e.Y, e.Y), o.mul(e.X, e.X)), o.mul(e.Z, e.Z)), rr)
	f := o.mul(o.sub(o.add(c, v), abs(o.sub(c, v))), .5)
	if o.bad {
		return 0, ErrCapsulePointIEEENonfiniteLab
	}
	return f, nil
}
