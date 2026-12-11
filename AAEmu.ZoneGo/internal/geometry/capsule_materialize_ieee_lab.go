package geometry

import "errors"

var ErrCapsuleMaterializeIEEENonfiniteLab = errors.New("non-finite capsule materialization input or intermediate")

// MaterializeCapsulePrimitiveIEEELab ports35142240/virtual180's numeric
// primitive by value. The prototype and EFFECTIVE frame must be qualified by
// the caller. There is no implicit NULL/identity frame or borrowed native slot.
// Signed scale applies to center and dimensions; axis receives only the raw
// matrix. No normalization/absolute value validates the result downstream.
func MaterializeCapsulePrimitiveIEEELab(proto CapsuleGeometryPrimitiveIEEELab, frame PhysicalFrameIEEE) (CapsuleGeometryPrimitiveIEEELab, error) {
	if !finiteVector(proto.Center) || !finiteVector(proto.Axis) || !finite(proto.Radius) || !finite(proto.HalfHeight) || !finiteVector(frame.Position) || !finite(frame.Scale) {
		return CapsuleGeometryPrimitiveIEEELab{}, ErrCapsuleMaterializeIEEENonfiniteLab
	}
	for _, v := range frame.Basis {
		if !finite(v) {
			return CapsuleGeometryPrimitiveIEEELab{}, ErrCapsuleMaterializeIEEENonfiniteLab
		}
	}
	o := rayTriangleIEEEOps{}
	dot := func(v Vec3, row int) float32 {
		r := frame.Basis[row*3 : row*3+3]
		return o.add(o.add(o.mul(v.X, r[0]), o.mul(v.Y, r[1])), o.mul(v.Z, r[2]))
	}
	center := Vec3{X: o.add(o.mul(dot(proto.Center, 0), frame.Scale), frame.Position.X), Y: o.add(o.mul(dot(proto.Center, 1), frame.Scale), frame.Position.Y), Z: o.add(o.mul(dot(proto.Center, 2), frame.Scale), frame.Position.Z)}
	axis := Vec3{X: dot(proto.Axis, 0), Y: dot(proto.Axis, 1), Z: dot(proto.Axis, 2)}
	h := o.mul(proto.HalfHeight, frame.Scale)
	r := o.mul(proto.Radius, frame.Scale)
	if o.bad {
		return CapsuleGeometryPrimitiveIEEELab{}, ErrCapsuleMaterializeIEEENonfiniteLab
	}
	return CapsuleGeometryPrimitiveIEEELab{Center: center, Axis: axis, Radius: r, HalfHeight: h}, nil
}
