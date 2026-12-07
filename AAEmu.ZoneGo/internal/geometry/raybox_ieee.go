package geometry

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
)

var ErrBoxRayIEEEProfile = errors.New("box ray IEEE lab profile")
var ErrBoxRayIEEENonFiniteInput = fmt.Errorf("%w: non-finite consumed input", ErrBoxRayIEEEProfile)
var ErrBoxRayIEEENonFiniteIntermediate = fmt.Errorf("%w: non-finite executed intermediate", ErrBoxRayIEEEProfile)

// BoxRayIEEEInput supplies the direct 3515f110 Box/Ray leaf. Box64 is nine
// row-major basis floats, an ignored raw orientation word, center XYZ and half
// extents XYZ. Origin and Delta use the same explicit frame as the box; Delta
// is displacement. No world transform, geometric validity or SHA is inferred.
type BoxRayIEEEInput struct {
	Box64         [64]byte
	Origin, Delta Vec3
}

// A result is valid only on hit with no error. DerivedFraction is a projection
// of an internal quotient, not a field observed in the native output buffer.
type BoxRayIEEEResult struct {
	Points          [2]Vec3
	Normal          Vec3
	FeatureRaw      uint32
	DerivedFraction float32
	FractionDerived bool
}

func (r BoxRayIEEEResult) RawOutputWords() [10]uint32 {
	return [10]uint32{math.Float32bits(r.Points[0].X), math.Float32bits(r.Points[0].Y), math.Float32bits(r.Points[0].Z), math.Float32bits(r.Points[1].X), math.Float32bits(r.Points[1].Y), math.Float32bits(r.Points[1].Z), math.Float32bits(r.Normal.X), math.Float32bits(r.Normal.Y), math.Float32bits(r.Normal.Z), r.FeatureRaw}
}
func boxRayFinite32(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

type boxRayIEEEOps struct{ bad bool }

func (o *boxRayIEEEOps) f32(v float32) float32 {
	if !boxRayFinite32(v) {
		o.bad = true
	}
	return v
}
func (o *boxRayIEEEOps) mul32(a, b float32) float32 { return o.f32(float32(a * b)) }
func (o *boxRayIEEEOps) add32(a, b float32) float32 { return o.f32(float32(a + b)) }
func (o *boxRayIEEEOps) sub32(a, b float32) float32 { return o.f32(float32(a - b)) }
func (o *boxRayIEEEOps) f64(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		o.bad = true
	}
	return v
}
func (o *boxRayIEEEOps) mul64(a, b float64) float64 { return o.f64(float64(a * b)) }
func (o *boxRayIEEEOps) add64(a, b float64) float64 { return o.f64(float64(a + b)) }
func (o *boxRayIEEEOps) sub64(a, b float64) float64 { return o.f64(float64(a - b)) }
func (o *boxRayIEEEOps) div64(a, b float64) float64 { return o.f64(float64(a / b)) }
func (o *boxRayIEEEOps) dot32(r [3]float32, v [3]float32) float32 {
	return o.add32(o.add32(o.mul32(r[0], v[0]), o.mul32(r[1], v[1])), o.mul32(r[2], v[2]))
}

type boxRayIEEEPair struct{ num, den float64 }

// IntersectBoxRayIEEELab implements only direct Box/Ray leaf3515f110 under
// finite IEEE/RNE inputs/intermediates. The orientation word is unused by the
// original leaf. Basis/extents are not normalized or given extra geometry gates.
// Nonfinite errors are additional lab policy, not native miss/exception claims.
func IntersectBoxRayIEEELab(in BoxRayIEEEInput) (BoxRayIEEEResult, bool, error) {
	var basis [3][3]float32
	var center, half [3]float32
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			basis[row][col] = math.Float32frombits(binary.LittleEndian.Uint32(in.Box64[(row*3+col)*4:]))
			if !boxRayFinite32(basis[row][col]) {
				return BoxRayIEEEResult{}, false, ErrBoxRayIEEENonFiniteInput
			}
		}
	}
	for i := 0; i < 3; i++ {
		center[i] = math.Float32frombits(binary.LittleEndian.Uint32(in.Box64[40+i*4:]))
		half[i] = math.Float32frombits(binary.LittleEndian.Uint32(in.Box64[52+i*4:]))
		if !boxRayFinite32(center[i]) || !boxRayFinite32(half[i]) {
			return BoxRayIEEEResult{}, false, ErrBoxRayIEEENonFiniteInput
		}
	}
	origin, delta := [3]float32{in.Origin.X, in.Origin.Y, in.Origin.Z}, [3]float32{in.Delta.X, in.Delta.Y, in.Delta.Z}
	for i := 0; i < 3; i++ {
		if !boxRayFinite32(origin[i]) || !boxRayFinite32(delta[i]) {
			return BoxRayIEEEResult{}, false, ErrBoxRayIEEENonFiniteInput
		}
	}
	o := boxRayIEEEOps{}
	var relative [3]float32
	for i := range relative {
		relative[i] = o.sub32(origin[i], center[i])
	}
	var localOrigin, localDelta [3]float64
	for i := 0; i < 3; i++ {
		localOrigin[i] = float64(o.dot32(basis[i], relative))
		localDelta[i] = float64(o.dot32(basis[i], delta))
	}
	if o.bad {
		return BoxRayIEEEResult{}, false, ErrBoxRayIEEENonFiniteIntermediate
	}
	lower, upper := boxRayIEEEPair{0, 1}, boxRayIEEEPair{1, 1}
	lowerAxis, upperAxis := -1, -1
	epsilon := math.Float64frombits(0x2f52f8ac174d6123)
	for axis := 0; axis < 3; axis++ {
		// The native choice is the sign bit, including -0, not delta<0.
		negative := math.Float32bits(float32(localDelta[axis])) >> 31
		sign := float64(1 - 2*int32(negative))
		negHalf := math.Float32frombits(math.Float32bits(half[axis]) ^ 0x80000000)
		nneg := o.mul64(o.sub64(float64(negHalf), localOrigin[axis]), sign)
		npos := o.mul64(o.sub64(float64(half[axis]), localOrigin[axis]), sign)
		den := o.mul64(sign, localDelta[axis])
		near, far := nneg, npos
		if negative != 0 {
			near, far = npos, nneg
		}
		predicate := o.add64(o.sub64(o.mul64(lower.den, near), o.mul64(den, lower.num)), o.mul64(o.sub64(near, lower.num), epsilon))
		if o.bad {
			return BoxRayIEEEResult{}, false, ErrBoxRayIEEENonFiniteIntermediate
		}
		if predicate > 0 {
			lower = boxRayIEEEPair{near, den}
			lowerAxis = axis
		}
		predicate = o.add64(o.sub64(o.mul64(far, upper.den), o.mul64(den, upper.num)), o.mul64(o.sub64(far, upper.num), epsilon))
		if o.bad {
			return BoxRayIEEEResult{}, false, ErrBoxRayIEEENonFiniteIntermediate
		}
		if predicate < 0 {
			upper = boxRayIEEEPair{far, den}
			upperAxis = axis
		}
	}
	reject := o.add64(o.sub64(o.mul64(upper.den, lower.num), o.mul64(upper.num, lower.den)), o.mul64(o.sub64(lower.num, upper.num), epsilon))
	if o.bad {
		return BoxRayIEEEResult{}, false, ErrBoxRayIEEENonFiniteIntermediate
	}
	if reject > 0 || lowerAxis&upperAxis == -1 {
		return BoxRayIEEEResult{}, false, nil
	}
	selected, axis := lower, lowerAxis
	if axis < 0 {
		selected, axis = upper, upperAxis
	}
	fraction64 := float64(0)
	if selected.den != 0 {
		fraction64 = o.div64(selected.num, selected.den)
	}
	fraction := o.f32(float32(fraction64))
	var point [3]float32
	for i := 0; i < 3; i++ {
		point[i] = o.add32(origin[i], o.mul32(delta[i], fraction))
	}
	var difference [3]float32
	for i := 0; i < 3; i++ {
		difference[i] = o.sub32(point[i], center[i])
	}
	projection := o.dot32(basis[axis], difference)
	// Native SAR30/AND(-2)/INC operates on float bits, including negative zero.
	sign := float32(((int32(math.Float32bits(projection)) >> 30) & -2) + 1)
	var normal [3]float32
	for i := 0; i < 3; i++ {
		normal[i] = o.mul32(sign, basis[axis][i])
	}
	if o.bad {
		return BoxRayIEEEResult{}, false, ErrBoxRayIEEENonFiniteIntermediate
	}
	p := Vec3{point[0], point[1], point[2]}
	return BoxRayIEEEResult{Points: [2]Vec3{p, p}, Normal: Vec3{normal[0], normal[1], normal[2]}, FeatureRaw: 0x20402040, DerivedFraction: fraction, FractionDerived: true}, true, nil
}

// IntersectRayBoxIEEEInOutLab models inverse wrapper3515f690 by value. On a
// valid miss it preserves previous words0..8 and reverses previous feature bytes
// anyway. On hit it reverses the direct feature only, never the normal. An
// additional lab error leaves previous unchanged and has no native counterpart.
func IntersectRayBoxIEEEInOutLab(in BoxRayIEEEInput, previous [10]uint32) ([10]uint32, bool, error) {
	result, hit, err := IntersectBoxRayIEEELab(in)
	if err != nil {
		return previous, false, err
	}
	out := previous
	if hit {
		out = result.RawOutputWords()
	}
	out[9] = bits.ReverseBytes32(out[9])
	return out, hit, nil
}
