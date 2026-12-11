package geometry

import (
	"errors"
	"math"
)

var ErrCapsuleParallelCandidateProfileLab = errors.New("unsupported capsule parallel candidate profile")

// CapsuleParallelCandidateResultLab is35161550's INTERMEDIATE candidate
// buffer, not a World contact/distance or actor admission result. Points and
// Normal are valid only when CandidateCount>0. The first point is duplicated;
// the retained normal belongs to the LAST candidate. No deduplication occurs.
type CapsuleParallelCandidateResultLab struct {
	Candidates     [4]Vec3
	CandidateCount int
	Points         [2]Vec3
	Normal         Vec3
	FeatureRaw     uint32
}

// ParallelCapsuleCandidatesIEEELab ports the qualified static6/6 endpoint
// profile: both axes bit-exact(+0,+0,+1), independent positive radii and
// nonnegative half-heights, already materialized in one qualified frame.
// Other axes require the native mixed-precision cross-axis branch, not a miss.
// Return presence is NOT the surrounding virtual50/World hitdistance result.
func ParallelCapsuleCandidatesIEEELab(a, b CapsuleGeometryPrimitiveIEEELab) (CapsuleParallelCandidateResultLab, error) {
	validAxis := func(v Vec3) bool {
		return math.Float32bits(v.X) == 0 && math.Float32bits(v.Y) == 0 && math.Float32bits(v.Z) == 0x3f800000
	}
	for _, p := range [2]CapsuleGeometryPrimitiveIEEELab{a, b} {
		if !finiteVector(p.Center) || !finiteVector(p.Axis) || !finite(p.Radius) || !finite(p.HalfHeight) {
			return CapsuleParallelCandidateResultLab{}, ErrCapsulePointIEEENonfiniteLab
		}
		if !validAxis(p.Axis) || p.Radius <= 0 || p.HalfHeight < 0 {
			return CapsuleParallelCandidateResultLab{}, ErrCapsuleParallelCandidateProfileLab
		}
	}
	o := rayTriangleIEEEOps{}
	abs := func(v float32) float32 { return math.Float32frombits(math.Float32bits(v) & 0x7fffffff) }
	rsum := o.add(b.Radius, a.Radius)
	rr := o.mul(rsum, rsum)
	var result CapsuleParallelCandidateResultLab
	pair := [2]CapsuleGeometryPrimitiveIEEELab{a, b}
	for i := 0; i < 2; i++ {
		d, g := pair[i], pair[1-i]
		normalSign := float32(1)
		if i == 1 {
			normalSign = -1
		}
		for _, endpointSign := range [2]float32{-1, 1} {
			sh := o.mul(endpointSign, d.HalfHeight)
			q := Vec3{o.sub(o.sub(g.Center.X, d.Center.X), o.mul(d.Axis.X, sh)), o.sub(o.sub(g.Center.Y, d.Center.Y), o.mul(d.Axis.Y, sh)), o.sub(o.sub(g.Center.Z, d.Center.Z), o.mul(d.Axis.Z, sh))}
			t := o.add(o.add(o.mul(g.Axis.X, q.X), o.mul(q.Y, g.Axis.Y)), o.mul(q.Z, g.Axis.Z))
			l := o.mul(o.sub(o.add(g.HalfHeight, t), abs(o.sub(g.HalfHeight, t))), .5)
			mh := math.Float32frombits(math.Float32bits(g.HalfHeight) ^ 0x80000000)
			clamped := o.mul(o.add(abs(o.sub(mh, l)), o.add(mh, l)), .5)
			v := Vec3{o.sub(q.X, o.mul(g.Axis.X, clamped)), o.sub(q.Y, o.mul(g.Axis.Y, clamped)), o.sub(q.Z, o.mul(g.Axis.Z, clamped))}
			d2 := o.add(o.add(o.mul(v.X, v.X), o.mul(v.Y, v.Y)), o.mul(v.Z, v.Z))
			if o.bad {
				return CapsuleParallelCandidateResultLab{}, ErrCapsulePointIEEENonfiniteLab
			}
			if d2 >= rr {
				continue
			}
			n := Vec3{0, 0, 1}
			if d2 > math.Float32frombits(0x1e3ce508) {
				root := o.rounded(triangleNormalIEEESqrt(d2))
				inv := o.div(1, root)
				n = Vec3{o.mul(v.X, inv), o.mul(v.Y, inv), o.mul(v.Z, inv)}
			}
			point := Vec3{o.add(o.add(o.mul(d.Axis.X, sh), d.Center.X), o.mul(n.X, d.Radius)), o.add(o.add(o.mul(d.Axis.Y, sh), d.Center.Y), o.mul(n.Y, d.Radius)), o.add(o.add(o.mul(d.Axis.Z, sh), d.Center.Z), o.mul(n.Z, d.Radius))}
			result.Candidates[result.CandidateCount] = point
			result.CandidateCount++
			result.Normal = Vec3{o.mul(n.X, normalSign), o.mul(n.Y, normalSign), o.mul(n.Z, normalSign)}
			if o.bad {
				return CapsuleParallelCandidateResultLab{}, ErrCapsulePointIEEENonfiniteLab
			}
		}
	}
	// The cross-axis sign gates skip their extra candidate in this canonical
	// profile. No zero-norm division or invented epsilon replaces those gates.
	if result.CandidateCount > 0 {
		result.Points = [2]Vec3{result.Candidates[0], result.Candidates[0]}
		result.FeatureRaw = 0x40404040
	}
	return result, nil
}
