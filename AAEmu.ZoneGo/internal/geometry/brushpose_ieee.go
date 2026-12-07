package geometry

import (
	"errors"
	"math"
)

var ErrBrushPoseIEEENonFiniteInput = errors.New("brush pose IEEE lab non-finite input")
var ErrBrushPoseIEEENonFiniteIntermediate = errors.New("brush pose IEEE lab non-finite intermediate")
var ErrBrushPoseIEEEZeroScale = errors.New("brush pose IEEE lab zero row scale")

// RawBrushMatrix34 is row-major 3x4, with the archived cell translation already
// applied. Extraction copies elements3/7/11; it never adds a cell offset.
type RawBrushMatrix34 [12]float32

// BrushEntityPoseIEEE is a detached numerical candidate, independent of model,
// scene and World eligibility. Quaternion is XYZW, without final normalization.
type BrushEntityPoseIEEE struct {
	Position   Vec3
	Quaternion [4]float32
}

type BrushQuaternionIEEEBranch uint8

const (
	BrushQuaternionIEEEUnavailable BrushQuaternionIEEEBranch = iota
	BrushQuaternionIEEETracePositive
	BrushQuaternionIEEEXDominant
	BrushQuaternionIEEEYDominant
	BrushQuaternionIEEEZDominant
)

// BrushPoseIEEEResult is valid only with err=nil. The recipe is computed as a
// numerical candidate even when ColumnLengthsMatch is false: model eligibility
// and the compound branch are separate. ColumnLengths[2] is present only when
// ColumnsComputed==3; native evaluation short-circuits after the first mismatch.
// ScaleAbove30 is a native log diagnostic, not a rejection or World acceptance.
type BrushPoseIEEEResult struct {
	EntityPose         BrushEntityPoseIEEE
	Scale              float32
	ColumnLengths      [3]float32
	ColumnsComputed    uint8
	ColumnLengthsMatch bool
	ScaleAbove30       bool
	QuaternionBranch   BrushQuaternionIEEEBranch
}

// ExtractBrushPoseIEEELab models the supplied-module RNE finite numeric recipe
// from Physicalize and300237e0. It does not run CRT, observe loader/MXCSR state,
// resolve a model, add parts or publish a collider. Finite/intermediate/zero-row
// errors are additional lab restrictions. A failed native column predicate is
// reported independently; it is not a universal eligibility decision.
func ExtractBrushPoseIEEELab(m RawBrushMatrix34) (BrushPoseIEEEResult, error) {
	for _, v := range m {
		if !triangleNormalIEEEFinite(v) {
			return BrushPoseIEEEResult{}, ErrBrushPoseIEEENonFiniteInput
		}
	}
	var o triangleNormalIEEEOps
	root := func(a, b, c float32) float32 {
		square := o.add(o.add(o.mul(b, b), o.mul(a, a)), o.mul(c, c))
		return o.rounded(triangleNormalIEEESqrt(square))
	}
	cols := [3]float32{root(m[0], m[4], m[8]), root(m[1], m[5], m[9])}
	if o.bad {
		return BrushPoseIEEEResult{}, ErrBrushPoseIEEENonFiniteIntermediate
	}
	// SUBSS -> CVTPS2PD -> signmask -> CVTSD2SS -> COMISS, as observed.
	absDifference := func(a, b float32) float32 {
		d := o.sub(a, b)
		return float32(math.Float64frombits(math.Float64bits(float64(d)) & 0x7fffffffffffffff))
	}
	computed := uint8(2)
	matched := false
	if absDifference(cols[0], cols[1]) <= math.Float32frombits(0x3c23d70a) {
		cols[2] = root(m[2], m[6], m[10])
		computed = 3
		if o.bad {
			return BrushPoseIEEEResult{}, ErrBrushPoseIEEENonFiniteIntermediate
		}
		matched = absDifference(cols[0], cols[2]) <= math.Float32frombits(0x3c23d70a)
	}
	if o.bad {
		return BrushPoseIEEEResult{}, ErrBrushPoseIEEENonFiniteIntermediate
	}
	// The later scale uses row0, not column0. Native scale<=0 logs and continues;
	// this finite laboratory rejects zero explicitly before the reciprocal.
	square := o.add(o.add(o.mul(m[0], m[0]), o.mul(m[1], m[1])), o.mul(m[2], m[2]))
	scale := o.rounded(triangleNormalIEEESqrt(square))
	if o.bad {
		return BrushPoseIEEEResult{}, ErrBrushPoseIEEENonFiniteIntermediate
	}
	if scale == 0 {
		return BrushPoseIEEEResult{}, ErrBrushPoseIEEEZeroScale
	}
	inv := o.div(1, scale)
	basis := [9]float32{o.mul(m[0], inv), o.mul(m[1], inv), o.mul(m[2], inv), o.mul(m[4], inv), o.mul(m[5], inv), o.mul(m[6], inv), o.mul(m[8], inv), o.mul(m[9], inv), o.mul(m[10], inv)}
	if o.bad {
		return BrushPoseIEEEResult{}, ErrBrushPoseIEEENonFiniteIntermediate
	}
	q, branch, err := brushMatrixQuaternionIEEELab(basis)
	if err != nil {
		return BrushPoseIEEEResult{}, err
	}
	return BrushPoseIEEEResult{BrushEntityPoseIEEE{Vec3{m[3], m[7], m[11]}, q}, scale, cols, computed, matched, scale > 30, branch}, nil
}

// brushMatrixQuaternionIEEELab is the finite numerical projection of300237e0.
// Explicit f32 operations preserve the trace priority, X/Y/Z ties and Y's
// ((m11-m22)-m00)+1 radicand order. It does not normalize the result.
func brushMatrixQuaternionIEEELab(m [9]float32) ([4]float32, BrushQuaternionIEEEBranch, error) {
	for _, v := range m {
		if !triangleNormalIEEEFinite(v) {
			return [4]float32{}, BrushQuaternionIEEEUnavailable, ErrBrushPoseIEEENonFiniteInput
		}
	}
	var o triangleNormalIEEEOps
	trace := o.add(o.add(m[0], m[4]), m[8])
	if o.bad {
		return [4]float32{}, BrushQuaternionIEEEUnavailable, ErrBrushPoseIEEENonFiniteIntermediate
	}
	var r float32
	var branch BrushQuaternionIEEEBranch
	switch {
	case trace > 0:
		r = o.add(trace, 1)
		branch = BrushQuaternionIEEETracePositive
	case m[0] >= m[4] && m[0] >= m[8]:
		r = o.add(o.sub(o.sub(m[0], m[4]), m[8]), 1)
		branch = BrushQuaternionIEEEXDominant
	case m[4] >= m[0] && m[4] >= m[8]:
		r = o.add(o.sub(o.sub(m[4], m[8]), m[0]), 1)
		branch = BrushQuaternionIEEEYDominant
	case m[8] >= m[0] && m[8] >= m[4]:
		r = o.add(o.sub(o.sub(m[8], m[0]), m[4]), 1)
		branch = BrushQuaternionIEEEZDominant
	default:
		return [4]float32{}, BrushQuaternionIEEEUnavailable, ErrBrushPoseIEEENonFiniteIntermediate
	}
	h := o.rounded(triangleNormalIEEESqrt(r))
	k := o.div(.5, h)
	dominant := o.mul(h, .5)
	var q [4]float32
	switch branch {
	case BrushQuaternionIEEETracePositive:
		q = [4]float32{o.mul(o.sub(m[7], m[5]), k), o.mul(o.sub(m[2], m[6]), k), o.mul(o.sub(m[3], m[1]), k), dominant}
	case BrushQuaternionIEEEXDominant:
		q = [4]float32{dominant, o.mul(o.add(m[3], m[1]), k), o.mul(o.add(m[6], m[2]), k), o.mul(o.sub(m[7], m[5]), k)}
	case BrushQuaternionIEEEYDominant:
		q = [4]float32{o.mul(o.add(m[3], m[1]), k), dominant, o.mul(o.add(m[7], m[5]), k), o.mul(o.sub(m[2], m[6]), k)}
	case BrushQuaternionIEEEZDominant:
		q = [4]float32{o.mul(o.add(m[6], m[2]), k), o.mul(o.add(m[7], m[5]), k), dominant, o.mul(o.sub(m[3], m[1]), k)}
	}
	if o.bad {
		return [4]float32{}, BrushQuaternionIEEEUnavailable, ErrBrushPoseIEEENonFiniteIntermediate
	}
	return q, branch, nil
}
