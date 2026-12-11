package geometry

import (
	"errors"
	"math"
)

var ErrSphereTriangleIEEEProfile = errors.New("sphere triangle unprojection IEEE lab profile")
var ErrSphereTriangleIEEENonfinite = errors.New("sphere triangle unprojection nonfinite executed value")

// SphereTriangleUnprojectionIEEEInput supplies the direct35175490 leaf, not
// a World sweep. Direction moves the triangle relative to the fixed sphere;
// MinDistance is unprojection_mode+24, a retained LOWER bound, not a maximum.
// TriangleNormal is explicit; the caller owns its original normal producer.
type SphereTriangleUnprojectionIEEEInput struct {
	Vertices       [3]Vec3
	TriangleNormal Vec3
	Center         Vec3
	Radius         float32
	Direction      Vec3
	MinDistance    float32
}

// SphereTriangleUnprojectionIEEEResult contains the leaf's unnormalized contact.
// T is double; the primitive feature words are not World entity identifiers.
type SphereTriangleUnprojectionIEEEResult struct {
	T                              float64
	Point, Normal                  Vec3
	TriangleFeature, SphereFeature uint32
}

// UnprojectSphereTriangleIEEELab reconstructs35175490 from the pinned r575
// Physics PE. Face, vertex and edge candidates retain the original f32/f64
// rounding, sign-bit selection, strict retained bound and feature codes.
// Finite values, positive radius and nonzero direction are lab restrictions.
// It does not query a capsule, BVH, entities, part flags or a registered World.
func UnprojectSphereTriangleIEEELab(in SphereTriangleUnprojectionIEEEInput) (SphereTriangleUnprojectionIEEEResult, bool, error) {
	for _, v := range [6]Vec3{in.Vertices[0], in.Vertices[1], in.Vertices[2], in.TriangleNormal, in.Center, in.Direction} {
		if !finiteVector(v) {
			return SphereTriangleUnprojectionIEEEResult{}, false, ErrSphereTriangleIEEENonfinite
		}
	}
	if !finite(in.Radius) || !finite(in.MinDistance) {
		return SphereTriangleUnprojectionIEEEResult{}, false, ErrSphereTriangleIEEENonfinite
	}
	if in.Radius <= 0 || in.MinDistance < 0 || in.Direction == (Vec3{}) {
		return SphereTriangleUnprojectionIEEEResult{}, false, ErrSphereTriangleIEEEProfile
	}
	o := rayTriangleIEEEOps{}
	f := func(v float64) float32 { return o.fromDouble(v) }
	sign := func(v float32) uint32 { return math.Float32bits(v) >> 31 }
	neg := func(v float64) float64 { return math.Float64frombits(math.Float64bits(v) ^ (uint64(1) << 63)) }
	abs := func(v float64) float64 { return math.Float64frombits(math.Float64bits(v) & 0x7fffffffffffffff) }
	div := func(a, b float64) float64 {
		v := float64(a / b)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			o.bad = true
		}
		return v
	}
	add, sub, mul := o.doubleAdd, o.doubleSub, o.doubleMul
	// The native branchless blend executes both products, even when the
	// selection is zero; keep its signed-zero and finite-intermediate behavior.
	blend := func(old, next float64, choose uint32) float64 {
		return add(mul(float64(choose^1), old), mul(float64(choose), next))
	}
	v := in.Vertices
	n, c, d := in.TriangleNormal, in.Center, in.Direction
	radiusSquared := float64(o.mul(in.Radius, in.Radius))
	dot := o.add(o.add(o.mul(n.X, d.X), o.mul(n.Y, d.Y)), o.mul(n.Z, d.Z))
	orientation := float64(int32((uint32(int32(math.Float32bits(dot))>>30) & 0xfffffffe) + 1))
	plane := o.sub(o.add(o.add(o.mul(o.sub(c.Y, v[0].Y), n.Y), o.mul(n.X, o.sub(c.X, v[0].X))), o.mul(o.sub(c.Z, v[0].Z), n.Z)), in.Radius)
	numerator := mul(float64(plane), orientation)
	denominator := mul(float64(dot), orientation)
	fn, fd := f(numerator), f(denominator)
	projected := Vec3{o.sub(o.mul(c.X, fd), o.mul(d.X, fn)), o.sub(o.mul(c.Y, fd), o.mul(d.Y, fn)), o.sub(o.mul(c.Z, fd), o.mul(d.Z, fn))}
	var relative [3]Vec3
	for i := range relative {
		relative[i] = Vec3{o.sub(projected.X, o.mul(v[i].X, fd)), o.sub(projected.Y, o.mul(v[i].Y, fd)), o.sub(projected.Z, o.mul(v[i].Z, fd))}
	}
	// Side reductions0/1 are Y+X then Z; side2 is X+Y then Z.
	// The original ~ applies to the OR of all THREE sign words.
	var sides [3]float32
	for i := range v {
		j := (i + 1) % 3
		e := Vec3{o.sub(v[j].X, v[i].X), o.sub(v[j].Y, v[i].Y), o.sub(v[j].Z, v[i].Z)}
		p := relative[i]
		x := o.sub(o.mul(p.Z, e.Y), o.mul(p.Y, e.Z))
		y := o.sub(o.mul(p.X, e.Z), o.mul(e.X, p.Z))
		z := o.sub(o.mul(e.X, p.Y), o.mul(p.X, e.Y))
		if i == 2 {
			sides[i] = o.add(o.add(o.mul(x, n.X), o.mul(n.Y, y)), o.mul(n.Z, z))
		} else {
			sides[i] = o.add(o.add(o.mul(n.Y, y), o.mul(x, n.X)), o.mul(n.Z, z))
		}
	}
	inside := ^(math.Float32bits(sides[0]) | math.Float32bits(sides[1]) | math.Float32bits(sides[2]))
	choose := (inside & math.Float32bits(f(sub(mul(float64(in.MinDistance), denominator), numerator)))) >> 31
	feature := choose - 1
	numerator = add(mul(float64(choose^1), float64(in.MinDistance)), mul(float64(choose), numerator))
	denominator = add(mul(float64(choose), denominator), float64(choose^1))
	dx, dy, dz := float64(d.X), float64(d.Y), float64(d.Z)
	directionSquared := add(add(mul(dx, dx), mul(dy, dy)), mul(dz, dz))
	for i, p := range v {
		x, y, z := float64(o.sub(p.X, c.X)), float64(o.sub(p.Y, c.Y)), float64(o.sub(p.Z, c.Z))
		linear := add(add(mul(dx, x), mul(dy, y)), mul(dz, z))
		discriminant := sub(mul(linear, linear), mul(sub(add(add(mul(x, x), mul(y, y)), mul(z, z)), radiusSquared), directionSquared))
		if discriminant >= 0 {
			root := math.Sqrt(discriminant)
			for _, candidate := range [2]float64{sub(neg(linear), root), sub(root, linear)} {
				selected := sign(f(sub(mul(directionSquared, numerator), mul(denominator, candidate))))
				denominator = blend(denominator, directionSquared, selected)
				numerator = blend(numerator, candidate, selected)
				if selected != 0 {
					feature = uint32(i) | 0x40
				}
			}
		}
	}
	for i, p := range v {
		q := v[(i+1)%3]
		ex, ey, ez := o.sub(q.X, p.X), o.sub(q.Y, p.Y), o.sub(q.Z, p.Z)
		x, y, z := float64(ex), float64(ey), float64(ez)
		rx, ry, rz := float64(o.sub(p.X, c.X)), float64(o.sub(p.Y, c.Y)), float64(o.sub(p.Z, c.Z))
		cx := sub(mul(rz, y), mul(ry, z))
		cy := sub(mul(rx, z), mul(x, rz))
		cz := sub(mul(x, ry), mul(rx, y))
		ax := sub(mul(dz, y), mul(dy, z))
		ay := sub(mul(dx, z), mul(x, dz))
		az := sub(mul(x, dy), mul(dx, y))
		linear := add(add(mul(ay, cy), mul(ax, cx)), mul(az, cz))
		quadratic := add(add(mul(ax, ax), mul(ay, ay)), mul(az, az))
		edgeSquared := add(add(mul(x, x), mul(y, y)), mul(z, z))
		discriminant := sub(mul(linear, linear), mul(sub(add(add(mul(cy, cy), mul(cx, cx)), mul(cz, cz)), mul(edgeSquared, radiusSquared)), quadratic))
		if discriminant >= 0 {
			root := math.Sqrt(discriminant)
			first := sub(neg(linear), root)
			// Second edge root is formed from the FIRST root plus2*sqrt(D).
			for _, candidate := range [2]float64{first, add(first, mul(root, 2))} {
				qa, qb := f(quadratic), f(candidate)
				projection := o.add(o.add(o.mul(ex, o.sub(o.mul(o.sub(c.X, p.X), qa), o.mul(d.X, qb))), o.mul(ey, o.sub(o.mul(qa, o.sub(c.Y, p.Y)), o.mul(d.Y, qb)))), o.mul(ez, o.sub(o.mul(qa, o.sub(c.Z, p.Z)), o.mul(d.Z, qb))))
				rangeDen := mul(edgeSquared, quadratic)
				within := sub(abs(sub(mul(float64(projection), 2), rangeDen)), rangeDen)
				selected := (math.Float32bits(f(sub(mul(quadratic, numerator), mul(denominator, candidate)))) & math.Float32bits(f(within))) >> 31
				denominator = blend(denominator, quadratic, selected)
				numerator = blend(numerator, candidate, selected)
				if selected != 0 {
					feature = uint32(i) | 0x80
				}
			}
		}
	}
	if o.bad {
		return SphereTriangleUnprojectionIEEEResult{}, false, ErrSphereTriangleIEEENonfinite
	}
	if feature == 0xffffffff {
		return SphereTriangleUnprojectionIEEEResult{}, false, nil
	}
	result := SphereTriangleUnprojectionIEEEResult{SphereFeature: 0x40}
	quotient := func() float64 {
		if denominator == 0 {
			return 0
		}
		return div(numerator, denominator)
	}
	switch feature & 0xc0 {
	case 0:
		result.T = quotient()
		result.Point = Vec3{o.sub(c.X, o.mul(n.X, in.Radius)), o.sub(c.Y, o.mul(n.Y, in.Radius)), o.sub(c.Z, o.mul(n.Z, in.Radius))}
		result.Normal = n
		result.TriangleFeature = 0x40
	case 0x40:
		result.T = quotient()
		t := f(result.T)
		p := v[feature&3]
		result.Point = Vec3{o.add(o.mul(d.X, t), p.X), o.add(o.mul(d.Y, t), p.Y), o.add(o.mul(d.Z, t), p.Z)}
		result.Normal = Vec3{o.sub(c.X, result.Point.X), o.sub(c.Y, result.Point.Y), o.sub(c.Z, result.Point.Z)}
		result.TriangleFeature = (feature & 3) | 0x80
	case 0x80:
		i := int(feature & 3)
		p, q := v[i], v[(i+1)%3]
		ex, ey, ez := o.sub(q.X, p.X), o.sub(q.Y, p.Y), o.sub(q.Z, p.Z)
		x, y, z := float64(ex), float64(ey), float64(ez)
		edgeSquared := add(add(mul(x, x), mul(y, y)), mul(z, z))
		inverse := div(1, mul(edgeSquared, denominator))
		result.T = mul(mul(inverse, numerator), edgeSquared)
		fd, fn, ft := f(denominator), f(numerator), f(result.T)
		projection := o.add(o.add(o.mul(ex, o.sub(o.mul(o.sub(c.X, p.X), fd), o.mul(d.X, fn))), o.mul(ey, o.sub(o.mul(fd, o.sub(c.Y, p.Y)), o.mul(d.Y, fn)))), o.mul(ez, o.sub(o.mul(fd, o.sub(c.Z, p.Z)), o.mul(d.Z, fn))))
		along := mul(inverse, float64(projection))
		result.Point = Vec3{o.add(f(add(float64(p.X), mul(along, x))), o.mul(d.X, ft)), o.add(f(add(float64(p.Y), mul(along, y))), o.mul(d.Y, ft)), o.add(f(add(float64(p.Z), mul(along, z))), o.mul(d.Z, ft))}
		result.Normal = Vec3{o.sub(c.X, result.Point.X), o.sub(c.Y, result.Point.Y), o.sub(c.Z, result.Point.Z)}
		result.TriangleFeature = (feature & 3) | 0xa0
	default:
		return SphereTriangleUnprojectionIEEEResult{}, false, ErrSphereTriangleIEEEProfile
	}
	if o.bad {
		return SphereTriangleUnprojectionIEEEResult{}, false, ErrSphereTriangleIEEENonfinite
	}
	return result, true, nil
}
