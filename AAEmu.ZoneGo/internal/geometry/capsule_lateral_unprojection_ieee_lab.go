package geometry

import (
	"errors"
	"math"
)

var ErrCapsuleLateralUnprojectionProfileLab = errors.New("unsupported capsule lateral unprojection profile")
var ErrCapsuleLateralUnprojectionNonfiniteLab = errors.New("non-finite capsule lateral unprojection")

// CapsuleLateralUnprojectionResultLab projects ONLY the defined fields of
// static35190c20. The unwritten R+8 word and external aux buffers are omitted.
// These fields are valid only with hit=true and err=nil.
type CapsuleLateralUnprojectionResultLab struct {
	Distance                 float64
	Point, Normal, Direction Vec3
	Features                 [2]uint32
}

// A core candidate may have a known scalar projection and unknown Aux normal.
// Keep that state explicit and separate from the complete-contact API.
type capsuleUnprojectionStateLab struct {
	distance     float64
	direction    Vec3
	contact      CapsuleLateralUnprojectionResultLab
	contactKnown bool
}

// UnprojectLateralCapsulesIEEELab ports REA017's closed direction0 subfamily:
// canonical+Z axes, independent centers, lateral rho>both radii, rho>=1e-8
// and an explicit core0 proof (no selected candidate or source ratio reject).
// The surviving core-candidate band remains unsupported. Original fallback
// limit51ba43b7/U24=0/flags0 apply; no input rotation or output translation.
// The reached paths do not consume U28/U2c; no defaults for them are invented.
// This is unprojection alone: the candidate gate MUST precede its use as a
// contact, and neither result grants body/frame/World qualification.
func UnprojectLateralCapsulesIEEELab(a, b CapsuleGeometryPrimitiveIEEELab) (CapsuleLateralUnprojectionResultLab, bool, error) {
	r, hit, err := unprojectLateralCapsulesIEEELab(a, b, false)
	if err != nil || !hit {
		return CapsuleLateralUnprojectionResultLab{}, false, err
	}
	if !r.contactKnown {
		return CapsuleLateralUnprojectionResultLab{}, false, ErrCapsuleLateralUnprojectionProfileLab
	}
	return r.contact, true, nil
}

// admissionOnly accepts ONLY019's surviving-core scalar projection. Its
// initial contact fields remain unknown; selection never reads them.
func unprojectLateralCapsulesIEEELab(a, b CapsuleGeometryPrimitiveIEEELab, admissionOnly bool) (capsuleUnprojectionStateLab, bool, error) {
	o := rayTriangleIEEEOps{}
	abs32 := rayTriangleIEEEAbs
	neg := func(v float32) float32 { return math.Float32frombits(math.Float32bits(v) ^ 0x80000000) }
	for _, p := range [2]CapsuleGeometryPrimitiveIEEELab{a, b} {
		if !finiteVector(p.Center) || !finiteVector(p.Axis) || !finite(p.Radius) || !finite(p.HalfHeight) {
			return capsuleUnprojectionStateLab{}, false, ErrCapsuleLateralUnprojectionNonfiniteLab
		}
		if math.Float32bits(p.Axis.X) != 0 || math.Float32bits(p.Axis.Y) != 0 || math.Float32bits(p.Axis.Z) != 0x3f800000 || p.Radius <= 0 || p.HalfHeight < 0 {
			return capsuleUnprojectionStateLab{}, false, ErrCapsuleLateralUnprojectionProfileLab
		}
	}
	delta := [3]float32{o.sub(b.Center.X, a.Center.X), o.sub(b.Center.Y, a.Center.Y), o.sub(b.Center.Z, a.Center.Z)}
	rho := math.Sqrt(o.doubleAdd(o.doubleMul(float64(delta[0]), float64(delta[0])), o.doubleMul(float64(delta[1]), float64(delta[1]))))
	if rho < 1e-8 || rho <= float64(a.Radius) || rho <= float64(b.Radius) {
		return capsuleUnprojectionStateLab{}, false, ErrCapsuleLateralUnprojectionProfileLab
	}
	//3518b931..3518d878: certify the retained core returns0 for THIS input.
	basis := [3]float64{0, 1, math.Copysign(0, -1)}
	p := o.doubleAdd(o.doubleAdd(o.doubleMul(float64(delta[0]), basis[0]), o.doubleMul(float64(delta[1]), basis[1])), o.doubleMul(float64(delta[2]), basis[2]))
	opposite := float64(-1)
	if math.Float32bits(o.fromDouble(p))>>31 != 0 {
		opposite = 1
	}
	var aux [3]float64
	for k := range aux {
		aux[k] = o.doubleMul(basis[k], opposite)
	}
	signedDen := o.doubleAdd(o.doubleAdd(o.doubleMul(aux[0], basis[0]), o.doubleMul(aux[1], basis[1])), o.doubleMul(aux[2], basis[2]))
	den, signDen := math.Abs(signedDen), float64(1)
	if math.Float32bits(o.fromDouble(signedDen))>>31 != 0 {
		signDen = -1
	}
	rs := o.add(b.Radius, a.Radius)
	n0 := o.doubleSub(o.doubleSub(o.doubleMul(p, signDen), float64(b.Radius)), float64(a.Radius))
	n1 := o.doubleAdd(n0, float64(o.mul(rs, 2)))
	cut := o.mul(o.mul(o.sub(rs, abs32(o.sub(b.Radius, a.Radius))), .5), math.Float32frombits(0x3dcccccd))
	selected := (math.Float32bits(o.fromDouble(-n1)) >> 31) & (math.Float32bits(o.fromDouble(o.doubleSub(n1, o.doubleMul(den, float64(math.Float32frombits(0x51ba43b7)))))) >> 31)
	if o.bad {
		return capsuleUnprojectionStateLab{}, false, ErrCapsuleLateralUnprojectionNonfiniteLab
	}
	coreSurvives := selected != 0 && o.doubleSub(n1, o.doubleMul(float64(cut), den)) <= 0
	if n0 >= 0 || den != 1 || coreSurvives != admissionOnly {
		return capsuleUnprojectionStateLab{}, false, ErrCapsuleLateralUnprojectionProfileLab
	}
	vec := func(v Vec3) [3]float32 { return [3]float32{v.X, v.Y, v.Z} }
	from := func(v [3]float32) Vec3 { return Vec3{X: v[0], Y: v[1], Z: v[2]} }
	//35187780 direction0; only finite non-near-axis cases are qualified.
	capsuleSphere := func(c CapsuleGeometryPrimitiveIEEELab, center Vec3, radius float32) (CapsuleLateralUnprojectionResultLab, error) {
		cc, sc, ax := vec(c.Center), vec(center), vec(c.Axis)
		var d, proj, perp [3]float64
		for k := range d {
			d[k] = float64(o.sub(sc[k], cc[k]))
		}
		dot := o.doubleAdd(o.doubleAdd(o.doubleMul(d[1], float64(ax[1])), o.doubleMul(d[0], float64(ax[0]))), o.doubleMul(d[2], float64(ax[2])))
		for k := range d {
			proj[k] = o.doubleMul(float64(ax[k]), dot)
			perp[k] = o.doubleSub(d[k], proj[k])
		}
		rho := math.Sqrt(o.doubleAdd(o.doubleAdd(o.doubleMul(perp[0], perp[0]), o.doubleMul(perp[1], perp[1])), o.doubleMul(perp[2], perp[2])))
		if rho < 1e-8 {
			return CapsuleLateralUnprojectionResultLab{}, ErrCapsuleLateralUnprojectionProfileLab
		}
		axial, radial := o.doubleSub(float64(c.HalfHeight), math.Abs(dot)), o.doubleSub(float64(c.Radius), rho)
		sa, sr := math.Float32bits(o.fromDouble(axial))>>31, math.Float32bits(o.fromDouble(radial))>>31
		if sa+sr == 0 {
			sa = math.Float32bits(o.fromDouble(o.doubleSub(axial, radial))) >> 31
			sr = sa ^ 1
		}
		sign := float64(1)
		if math.Float32bits(o.fromDouble(dot))>>31 != 0 {
			sign = -1
		}
		var dir [3]float32
		var result CapsuleLateralUnprojectionResultLab
		result.Features[1] = 0x40
		switch 2*sr + sa {
		case 1:
			result.Distance = o.doubleAdd(axial, float64(radius))
			result.Features[0] = 0x42
			if sign < 0 {
				result.Features[0] = 0x41
			}
			for k := range dir {
				dir[k] = o.fromDouble(o.doubleMul(-sign, float64(ax[k])))
			}
		case 2:
			result.Distance = o.doubleAdd(radial, float64(radius))
			result.Features[0] = 0x40
			inv := 1 / rho
			for k := range dir {
				dir[k] = o.fromDouble(o.doubleMul(o.doubleSub(proj[k], d[k]), inv))
			}
		case 3:
			var v [3]float32
			ratio := radial / rho
			for k := range v {
				v[k] = o.fromDouble(o.doubleAdd(o.doubleMul(o.doubleMul(float64(ax[k]), axial), sign), o.doubleMul(perp[k], ratio)))
			}
			length := o.rounded(triangleNormalIEEESqrt(o.add(o.add(o.mul(v[0], v[0]), o.mul(v[1], v[1])), o.mul(v[2], v[2]))))
			if length <= 0 {
				return CapsuleLateralUnprojectionResultLab{}, ErrCapsuleLateralUnprojectionProfileLab
			}
			result.Distance = o.doubleSub(float64(radius), float64(length))
			inv := o.div(1, length)
			for k := range dir {
				dir[k] = o.mul(v[k], inv)
			}
			result.Features[0] = 0x21
			if sign < 0 {
				result.Features[0] = 0x20
			}
		default:
			return CapsuleLateralUnprojectionResultLab{}, ErrCapsuleLateralUnprojectionProfileLab
		}
		var normal, point [3]float32
		for k := range dir {
			normal[k] = neg(dir[k])
			point[k] = o.sub(sc[k], o.mul(normal[k], radius))
		}
		result.Direction, result.Normal, result.Point = from(dir), from(normal), from(point)
		return result, nil
	}
	//35178110 direction0, distinct f32 radius sum and f64 Y-X-Z length.
	sphereSphere := func(c0, c1 Vec3, r0, r1 float32) CapsuleLateralUnprojectionResultLab {
		p0, p1 := vec(c0), vec(c1)
		var d [3]float64
		for k := range d {
			d[k] = float64(o.sub(p0[k], p1[k]))
		}
		length := math.Sqrt(o.doubleAdd(o.doubleAdd(o.doubleMul(d[1], d[1]), o.doubleMul(d[0], d[0])), o.doubleMul(d[2], d[2])))
		dir := [3]float32{0, 0, 1}
		if length > 0 {
			inv := 1 / length
			for k := range dir {
				dir[k] = o.fromDouble(o.doubleMul(d[k], inv))
			}
		}
		var normal, point [3]float32
		for k := range dir {
			normal[k] = neg(dir[k])
			point[k] = o.sub(p1[k], o.mul(normal[k], r1))
		}
		return CapsuleLateralUnprojectionResultLab{Distance: o.doubleSub(float64(o.add(r0, r1)), length), Point: from(point), Normal: from(normal), Direction: from(dir), Features: [2]uint32{0x40, 0x40}}
	}
	var best capsuleUnprojectionStateLab
	hit := false
	if coreSurvives {
		best.distance = float64(n1 / den)
		// The qualified auxiliary direction has exact norm1; source
		// normalization preserves these values, including signedzero.
		best.direction = Vec3{X: o.fromDouble(aux[0]), Y: o.fromDouble(aux[1]), Z: o.fromDouble(aux[2])}
		hit = true
	}
	retain := func(r CapsuleLateralUnprojectionResultLab, i int) {
		if i == 0 {
			p, n, dir := vec(r.Point), vec(r.Normal), vec(r.Direction)
			t := o.fromDouble(r.Distance)
			for k := range p {
				p[k] = o.sub(p[k], o.mul(dir[k], t))
				n[k], dir[k] = neg(n[k]), neg(dir[k])
			}
			r.Point, r.Normal, r.Direction = from(p), from(n), from(dir)
		}
		best.distance, best.direction = r.Distance, r.Direction
		best.contact, best.contactKnown, hit = r, true, true
	}
	caps := [2]CapsuleGeometryPrimitiveIEEELab{a, b}
	for i := 0; i < 2; i++ {
		d, g := caps[i], caps[1-i]
		da, ga, dc, gc := vec(d.Axis), vec(g.Axis), vec(d.Center), vec(g.Center)
		for j, sign := range [2]float32{-1, 1} {
			sh, gh := o.mul(sign, d.HalfHeight), o.mul(o.mul(sign, g.HalfHeight), float32(1-2*i))
			var sd, sg [3]float32
			for k := range sd {
				sd[k] = o.add(o.mul(da[k], sh), dc[k])
				sg[k] = o.add(o.mul(ga[k], gh), gc[k])
			}
			r, err := capsuleSphere(g, from(sd), d.Radius)
			if err != nil {
				return capsuleUnprojectionStateLab{}, false, err
			}
			if r.Distance > best.distance {
				retain(r, i)
			}
			r = sphereSphere(from(sg), from(sd), g.Radius, d.Radius)
			n := vec(r.Normal)
			dot := o.add(o.add(o.mul(da[1], n[1]), o.mul(da[0], n[0])), o.mul(da[2], n[2]))
			signedDot := o.doubleMul(float64(dot), float64(1-2*j))
			gap := o.doubleSub(r.Distance, best.distance)
			mix := o.doubleMul(o.doubleSub(o.doubleAdd(gap, signedDot), math.Abs(o.doubleSub(gap, signedDot))), .5)
			if mix > 0 {
				retain(r, i)
			}
		}
	}
	if o.bad {
		return capsuleUnprojectionStateLab{}, false, ErrCapsuleLateralUnprojectionNonfiniteLab
	}
	return best, hit, nil
}

// StaticLateralCapsuleContactIEEELab composes the actual candidate gate,
// qualified first-point motion, static unprojection and final normal path.
// It is a projection of the retained virtual50 fields, not the World query.
func StaticLateralCapsuleContactIEEELab(a, b CapsuleGeometryPrimitiveIEEELab, frameA, frameB CapsulePairMotionFrameLab) (CapsuleLateralUnprojectionResultLab, bool, error) {
	candidates, err := ParallelCapsuleCandidatesIEEELab(a, b)
	if err != nil || candidates.CandidateCount == 0 {
		return CapsuleLateralUnprojectionResultLab{}, false, err
	}
	_, squared, err := CapsulePairRelativeMotionIEEELab(candidates.Candidates[0], frameA, frameB)
	if err != nil {
		return CapsuleLateralUnprojectionResultLab{}, false, err
	}
	if squared != 0 {
		return CapsuleLateralUnprojectionResultLab{}, false, ErrCapsuleLateralUnprojectionProfileLab
	}
	r, hit, err := UnprojectLateralCapsulesIEEELab(a, b)
	if err != nil || !hit {
		return r, hit, err
	}
	o := rayTriangleIEEEOps{}
	n := r.Normal
	n2 := o.add(o.add(o.mul(n.Y, n.Y), o.mul(n.X, n.X)), o.mul(n.Z, n.Z))
	if n2 > math.Float32frombits(0x1e3ce508) {
		inv := o.div(1, o.rounded(triangleNormalIEEESqrt(n2)))
		r.Normal = Vec3{X: o.mul(n.X, inv), Y: o.mul(n.Y, inv), Z: o.mul(n.Z, inv)}
	} else {
		r.Normal = Vec3{Z: 1}
	}
	if o.bad {
		return CapsuleLateralUnprojectionResultLab{}, false, ErrCapsuleLateralUnprojectionNonfiniteLab
	}
	return r, true, nil
}
