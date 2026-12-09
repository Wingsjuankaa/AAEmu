package geometry

import (
	"encoding/binary"
	"errors"
	"math"
)

var ErrGenericMeshRayBVProfileLab = errors.New("generic mesh ray BV numerical profile")

// GenericWorldRayToMeshBVIEEELab projects3514fd70's relative context followed
// by CRayBV35199dc0, for the NULL/identity World ray-frame. The translation is
// computed separately, BEFORE adding the transformed raw ray origin. Replacing
// this graph by transpose*(origin-meshPosition)/scale changes f32 cancellation.
// Finite RNE/gradual underflow is an explicit profile, not native World admission.
func GenericWorldRayToMeshBVIEEELab(frame PhysicalFrameIEEE, ray PhysicalRayIEEE) (PhysicalRayIEEE, error) {
	if !physicalFrameValid(frame) || !physicalFrameVecFinite(ray.Origin) || !physicalFrameVecFinite(ray.Delta) {
		return PhysicalRayIEEE{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	if frame.Scale == 0 {
		return PhysicalRayIEEE{}, ErrPhysicalFrameIEEEZeroScale
	}
	var s physicalFrameArithmetic
	inv := s.div32(1, frame.Scale)
	d := [3]float32{s.sub32(0, frame.Position.X), s.sub32(0, frame.Position.Y), s.sub32(0, frame.Position.Z)}
	var basis [9]float32
	var position [3]float32
	for row := 0; row < 3; row++ {
		position[row] = s.mul32(s.add32(s.add32(s.mul32(d[1], frame.Basis[3+row]), s.mul32(d[0], frame.Basis[row])), s.mul32(d[2], frame.Basis[6+row])), inv)
		//Relative basis = transpose(otherBasis)*ownBasis; own ray basis is
		//identity. Execute its zero products too. With finite inputs, each
		//component has at most one nonzero term, so reduction order agrees.
		for col := 0; col < 3; col++ {
			var identity [3]float32
			identity[col] = 1
			basis[3*row+col] = s.add32(s.add32(s.mul32(frame.Basis[row], identity[0]), s.mul32(frame.Basis[3+row], identity[1])), s.mul32(frame.Basis[6+row], identity[2]))
		}
	}
	project := func(v Vec3, point bool) Vec3 {
		var out [3]float32
		for row := 0; row < 3; row++ {
			out[row] = s.mul32(s.add32(s.add32(s.mul32(v.X, basis[3*row]), s.mul32(v.Y, basis[3*row+1])), s.mul32(v.Z, basis[3*row+2])), inv)
			if point {
				out[row] = s.add32(out[row], position[row])
			}
		}
		return Vec3{out[0], out[1], out[2]}
	}
	out := PhysicalRayIEEE{project(ray.Origin, true), project(ray.Delta, false)}
	if s.bad {
		return PhysicalRayIEEE{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return out, nil
}

// OverlapCOBBRayBVIEEELab ports35195ea0's finite oriented-box/ray SAT. Box64
// must be the local tree primitive; ray must ALREADY use the same frame. This
// is overlap of a bounding volume, never an actual triangle hit or scene clear.
// The profile admits nonnegative halves; negative halves need the fourth SIMD
// lane's original backing bytes and are explicitly rejected, not reinterpreted.
func OverlapCOBBRayBVIEEELab(box [64]byte, ray PhysicalRayIEEE) (bool, error) {
	if binary.LittleEndian.Uint32(box[36:]) != 1 || !physicalFrameVecFinite(ray.Origin) || !physicalFrameVecFinite(ray.Delta) {
		return false, ErrGenericMeshRayBVProfileLab
	}
	read := func(at int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(box[at:])) }
	var b [9]float32
	var half, difference, displacement [3]float32
	for i := range b {
		b[i] = read(i * 4)
		if !physicalFrameFinite(b[i]) {
			return false, ErrPhysicalFrameIEEENonFiniteInput
		}
	}
	var s physicalFrameArithmetic
	origin, delta := [3]float32{ray.Origin.X, ray.Origin.Y, ray.Origin.Z}, [3]float32{ray.Delta.X, ray.Delta.Y, ray.Delta.Z}
	for i := 0; i < 3; i++ {
		center := read(40 + 4*i)
		half[i] = read(52 + 4*i)
		if !physicalFrameFinite(center) || !physicalFrameFinite(half[i]) || half[i] < 0 {
			return false, ErrGenericMeshRayBVProfileLab
		}
		difference[i] = s.sub32(origin[i], center)
		displacement[i] = s.mul32(delta[i], .5)
	}
	project := func(v [3]float32) (out [3]float32) {
		for row := 0; row < 3; row++ {
			out[row] = s.add32(s.add32(s.mul32(v[1], b[3*row+1]), s.mul32(v[0], b[3*row])), s.mul32(v[2], b[3*row+2]))
		}
		return
	}
	d, o := project(displacement), project(difference)
	absolute := func(v float32) float32 { return math.Float32frombits(math.Float32bits(v) & 0x7fffffff) }
	var mid, ad [3]float32
	for i := range mid {
		mid[i] = s.add32(o[i], d[i])
		ad[i] = absolute(d[i])
	}
	if s.bad {
		return false, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	for i := range mid {
		limit := s.add32(half[i], ad[i])
		if s.bad {
			return false, ErrPhysicalFrameIEEENonFiniteIntermediate
		}
		if limit < absolute(mid[i]) {
			return false, nil
		}
	}
	//Packed shuffles02/19 and01/1a retain these orders and strict comparisons.
	for _, p := range [3][2]int{{2, 1}, {0, 2}, {0, 1}} {
		a, c := p[0], p[1]
		cross := absolute(s.sub32(s.mul32(mid[a], d[c]), s.mul32(mid[c], d[a])))
		limit := s.add32(s.mul32(half[c], ad[a]), s.mul32(half[a], ad[c]))
		if s.bad {
			return false, ErrPhysicalFrameIEEENonFiniteIntermediate
		}
		if limit < cross {
			return false, nil
		}
	}
	return true, nil
}
