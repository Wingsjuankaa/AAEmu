package geometry

import (
	"errors"
	"fmt"
	"math"
)

var ErrRayTriangleIEEEProfile = errors.New("ray triangle IEEE lab profile")
var ErrRayTriangleIEEENonFiniteInput = fmt.Errorf("%w: non-finite input", ErrRayTriangleIEEEProfile)
var ErrRayTriangleIEEENonFiniteIntermediate = fmt.Errorf("%w: non-finite executed intermediate", ErrRayTriangleIEEEProfile)

// RayTriangleIEEEInput supplies the direct 3515ab20 leaf's data. Delta is a
// displacement, Normal is supplied (not derived or normalized here), and
// Control10 is the raw original param3[10] scalar without a semantic default.
type RayTriangleIEEEInput struct {
	Origin, Delta Vec3
	Vertices      [3]Vec3
	Normal        Vec3
	Control10     float32
}

// RayTriangleIEEEResult is valid only when hit=true and err=nil. The two points,
// supplied normal and FeatureRaw reproduce the direct leaf's ten output words.
// DerivedFraction is an internal quotient projected by this lab API, not a
// fraction field observed in the native output buffer.
type RayTriangleIEEEResult struct {
	Points          [2]Vec3
	Normal          Vec3
	FeatureRaw      uint32
	DerivedFraction float32
	FractionDerived bool
}

func (r RayTriangleIEEEResult) RawOutputWords() [10]uint32 {
	return [10]uint32{math.Float32bits(r.Points[0].X), math.Float32bits(r.Points[0].Y), math.Float32bits(r.Points[0].Z), math.Float32bits(r.Points[1].X), math.Float32bits(r.Points[1].Y), math.Float32bits(r.Points[1].Z), math.Float32bits(r.Normal.X), math.Float32bits(r.Normal.Y), math.Float32bits(r.Normal.Z), r.FeatureRaw}
}

func rayTriangleIEEEFinite(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

type rayTriangleIEEEOps struct{ bad bool }

func (o *rayTriangleIEEEOps) rounded(v float32) float32 {
	if !rayTriangleIEEEFinite(v) {
		o.bad = true
	}
	return v
}
func (o *rayTriangleIEEEOps) mul(a, b float32) float32     { return o.rounded(float32(a * b)) }
func (o *rayTriangleIEEEOps) add(a, b float32) float32     { return o.rounded(float32(a + b)) }
func (o *rayTriangleIEEEOps) sub(a, b float32) float32     { return o.rounded(float32(a - b)) }
func (o *rayTriangleIEEEOps) div(a, b float32) float32     { return o.rounded(float32(a / b)) }
func (o *rayTriangleIEEEOps) fromDouble(v float64) float32 { return o.rounded(float32(v)) }
func (o *rayTriangleIEEEOps) doubleSub(a, b float64) float64 {
	v := float64(a - b)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		o.bad = true
	}
	return v
}
func (o *rayTriangleIEEEOps) doubleMul(a, b float64) float64 {
	v := float64(a * b)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		o.bad = true
	}
	return v
}
func (o *rayTriangleIEEEOps) doubleAdd(a, b float64) float64 {
	v := float64(a + b)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		o.bad = true
	}
	return v
}
func rayTriangleIEEEAbs(v float32) float32 {
	return math.Float32frombits(math.Float32bits(v) & 0x7fffffff)
}

// IntersectRayTriangleIEEELab ports only the direct 3515ab20 leaf's arithmetic,
// under finite IEEE inputs/executed intermediates. Errors on non-finites are
// additional lab policy. No MXCSR, inverse wrapper, world, BVH, physical normal
// production or collision-query equivalence is implied by this function.
func IntersectRayTriangleIEEELab(in RayTriangleIEEEInput) (RayTriangleIEEEResult, bool, error) {
	if !rayTriangleIEEEFinite(in.Control10) {
		return RayTriangleIEEEResult{}, false, ErrRayTriangleIEEENonFiniteInput
	}
	for _, v := range [6]Vec3{in.Origin, in.Delta, in.Vertices[0], in.Vertices[1], in.Vertices[2], in.Normal} {
		if !rayTriangleIEEEFinite(v.X) || !rayTriangleIEEEFinite(v.Y) || !rayTriangleIEEEFinite(v.Z) {
			return RayTriangleIEEEResult{}, false, ErrRayTriangleIEEENonFiniteInput
		}
	}
	o := rayTriangleIEEEOps{}
	n := in.Normal
	// 3515ab4e..ab85: the reduction is Y+X, then Z, with f32 products.
	dx := o.mul(n.X, in.Delta.X)
	dy := o.mul(n.Y, in.Delta.Y)
	denom := o.add(dy, dx)
	dz := o.mul(n.Z, in.Delta.Z)
	nearLimit := o.mul(in.Control10, math.Float32frombits(0x322bcc76))
	denom = o.add(denom, dz)
	denomSquare := o.mul(denom, denom)
	if o.bad {
		return RayTriangleIEEEResult{}, false, ErrRayTriangleIEEENonFiniteIntermediate
	}
	if denomSquare <= nearLimit {
		return RayTriangleIEEEResult{}, false, nil
	}
	sign := float32(1)
	if denom < 0 {
		sign = -1
	} // -0 compares equal to 0 and follows the +1 branch.
	a := in.Vertices[0]
	vx := o.sub(a.X, in.Origin.X)
	vy := o.sub(a.Y, in.Origin.Y)
	vz := o.sub(a.Z, in.Origin.Z)
	numeratorY := o.mul(vy, n.Y)
	numeratorX := o.mul(n.X, vx)
	numerator := o.add(numeratorY, numeratorX)
	numerator = o.add(numerator, o.mul(vz, n.Z))
	numerator = o.mul(numerator, sign)
	denominator := o.mul(sign, denom)
	// Scaled points are rounded to f32 before being cached as f64 in the leaf.
	scaled := Vec3{o.add(o.mul(in.Origin.X, denominator), o.mul(in.Delta.X, numerator)), o.add(o.mul(in.Origin.Y, denominator), o.mul(in.Delta.Y, numerator)), o.add(o.mul(in.Origin.Z, denominator), o.mul(in.Delta.Z, numerator))}
	nx2 := o.mul(n.X, n.X)
	nz2 := o.mul(n.Z, n.Z)
	ny2 := o.mul(n.Y, n.Y)
	normalScale := o.mul(o.add(o.add(nx2, ny2), nz2), denominator)
	// Preserve abs32(2*N-D)<=D. Replacing this with a quotient/clamp changes
	// rounding near the origin; the leaf can admit a tiny negative fraction.
	segment := rayTriangleIEEEAbs(o.sub(o.mul(numerator, 2), denominator))
	if o.bad {
		return RayTriangleIEEEResult{}, false, ErrRayTriangleIEEENonFiniteIntermediate
	}
	if denominator < segment {
		return RayTriangleIEEEResult{}, false, nil
	}
	for edge := 0; edge < 3; edge++ {
		predicate := rayTriangleIEEEEdge(&o, in.Vertices[edge], in.Vertices[(edge+1)%3], n, scaled, denominator, in.Control10, normalScale)
		if o.bad {
			return RayTriangleIEEEResult{}, false, ErrRayTriangleIEEENonFiniteIntermediate
		}
		if predicate < 0 {
			return RayTriangleIEEEResult{}, false, nil
		}
	}
	fraction := o.div(numerator, denominator)
	if o.bad {
		return RayTriangleIEEEResult{}, false, ErrRayTriangleIEEENonFiniteIntermediate
	}
	point := Vec3{o.add(o.mul(in.Delta.X, fraction), in.Origin.X), o.add(o.mul(in.Delta.Y, fraction), in.Origin.Y), o.add(o.mul(in.Delta.Z, fraction), in.Origin.Z)}
	if o.bad {
		return RayTriangleIEEEResult{}, false, ErrRayTriangleIEEENonFiniteIntermediate
	}
	return RayTriangleIEEEResult{Points: [2]Vec3{point, point}, Normal: n, FeatureRaw: 0x20402040, DerivedFraction: fraction, FractionDerived: true}, true, nil
}

func rayTriangleIEEEEdge(o *rayTriangleIEEEOps, a, b, n, scaled Vec3, denominator, control, normalScale float32) float64 {
	ex, ey, ez := o.sub(b.X, a.X), o.sub(b.Y, a.Y), o.sub(b.Z, a.Z)
	// MULSS(vertex,D), conversion to double, SUBSD(cache,product), then
	// CVTSD2SS. These are not an unrounded double cross-product calculation.
	wx := o.fromDouble(o.doubleSub(float64(scaled.X), float64(o.mul(a.X, denominator))))
	wy := o.fromDouble(o.doubleSub(float64(scaled.Y), float64(o.mul(a.Y, denominator))))
	wz := o.fromDouble(o.doubleSub(float64(scaled.Z), float64(o.mul(a.Z, denominator))))
	yTerm := o.mul(o.sub(o.mul(ez, wx), o.mul(wz, ex)), n.Y)
	xTerm := o.mul(o.sub(o.mul(wz, ey), o.mul(wy, ez)), n.X)
	zTerm := o.mul(o.sub(o.mul(wy, ex), o.mul(ey, wx)), n.Z)
	determinant := o.add(o.add(yTerm, xTerm), zTerm)
	lengthSquare := o.add(o.add(o.mul(ex, ex), o.mul(ey, ey)), o.mul(ez, ez))
	edgeControl := o.mul(lengthSquare, control)
	signedSquare := o.mul(rayTriangleIEEEAbs(determinant), determinant)
	// MULSD+ADDSD followed by COMISD against the original double +0. These
	// final operations must not be reduced to f32, even though both factors
	// and the signed-square input were rounded to f32 first.
	return o.doubleAdd(float64(signedSquare), o.doubleMul(float64(edgeControl), float64(normalScale)))
}
