package geometry

import "errors"

var ErrPhysicalMatrixPoseIEEENonFiniteInput = errors.New("physical matrix pose IEEE lab non-finite selected matrix")
var ErrPhysicalMatrixPoseIEEENonFiniteIntermediate = errors.New("physical matrix pose IEEE lab non-finite executed intermediate")
var ErrPhysicalMatrixPoseIEEEZeroScale = errors.New("physical matrix pose IEEE lab zero first-row scale")

type PhysicalMatrixQuaternionIEEEBranch uint8

const (
	PhysicalMatrixQuaternionIEEENoWrite PhysicalMatrixQuaternionIEEEBranch = iota
	PhysicalMatrixQuaternionIEEETracePositive
	PhysicalMatrixQuaternionIEEEXDominant
	PhysicalMatrixQuaternionIEEEYDominant
	PhysicalMatrixQuaternionIEEEZDominant
)

func (b PhysicalMatrixQuaternionIEEEBranch) String() string {
	switch b {
	case PhysicalMatrixQuaternionIEEETracePositive:
		return "trace-positive"
	case PhysicalMatrixQuaternionIEEEXDominant:
		return "X"
	case PhysicalMatrixQuaternionIEEEYDominant:
		return "Y"
	case PhysicalMatrixQuaternionIEEEZDominant:
		return "Z"
	default:
		return "no-write"
	}
}

// PhysicalMatrixPoseIEEEResult contains an entity-pose numeric candidate,
// not a runtime part pose or a World admission. Written flags distinguish
// computed fields from initial caller values retained by the optional adapter.
// Only fields marked Written are promised finite. The result is invalid on
// error: flags on an error result do not describe partial native stores.
type PhysicalMatrixPoseIEEEResult struct {
	Pose                                  PhysicalPoseIEEE
	Scale                                 float32
	QuaternionBranch                      PhysicalMatrixQuaternionIEEEBranch
	PositionWritten, RotationScaleWritten bool
}

// PhysicalMatrix34PoseIEEELab ports the finite RNE numeric path of Physics
// 35135ab0 and35023eb0. m is row-major, with any cell translation already
// applied. It copies T from3/7/11, never transposes or normalizes the final
// quaternion, and does not call the Engine BrushPose/CRT recipe.
func PhysicalMatrix34PoseIEEELab(m [12]float32) (PhysicalMatrixPoseIEEEResult, error) {
	return AdaptPhysicalMatrixPoseIEEELab(&m, nil, PhysicalPoseIEEE{}, 0)
}

// AdaptPhysicalMatrixPoseIEEELab preserves native optional-input priority:
// M34 wins; M33 writes rotation/scale but retains initial position; both nil
// retain everything and have no Written flags. Only the selected matrix is
// inspected. Initial/unselected values may contain arbitrary float bits:
// retained fields are not claimed to be a computed finite pose.
//
// Pointer inputs are read-only and copied before arithmetic; callers must not
// mutate them concurrently. Outputs are detached values, with no input alias.
// Non-finite selected input/intermediate and zero-scale errors are extra lab
// restrictions, not native checks. RNE/gradual underflow is the model, without
// a claim about the retail thread's MXCSR or runtime validator outcome.
func AdaptPhysicalMatrixPoseIEEELab(m34 *[12]float32, m33 *[9]float32, initialPose PhysicalPoseIEEE, initialScale float32) (PhysicalMatrixPoseIEEEResult, error) {
	out := PhysicalMatrixPoseIEEEResult{Pose: initialPose, Scale: initialScale}
	if m34 == nil && m33 == nil {
		return out, nil
	}
	var matrix [9]float32
	var position Vec3
	hasPosition := m34 != nil
	if hasPosition {
		m := *m34
		for _, v := range m {
			if !triangleNormalIEEEFinite(v) {
				return PhysicalMatrixPoseIEEEResult{}, ErrPhysicalMatrixPoseIEEENonFiniteInput
			}
		}
		matrix = [9]float32{m[0], m[1], m[2], m[4], m[5], m[6], m[8], m[9], m[10]}
		position = Vec3{m[3], m[7], m[11]}
	} else {
		matrix = *m33
		for _, v := range matrix {
			if !triangleNormalIEEEFinite(v) {
				return PhysicalMatrixPoseIEEEResult{}, ErrPhysicalMatrixPoseIEEENonFiniteInput
			}
		}
	}
	var o triangleNormalIEEEOps
	// Native MULSS(m01^2),MULSS(m00^2),ADDSS,then ADDSS(m02^2).
	square := o.add(o.add(o.mul(matrix[1], matrix[1]), o.mul(matrix[0], matrix[0])), o.mul(matrix[2], matrix[2]))
	scale := o.rounded(triangleNormalIEEESqrt(square))
	if o.bad {
		return PhysicalMatrixPoseIEEEResult{}, ErrPhysicalMatrixPoseIEEENonFiniteIntermediate
	}
	if scale == 0 {
		return PhysicalMatrixPoseIEEEResult{}, ErrPhysicalMatrixPoseIEEEZeroScale
	}
	inv := o.div(1, scale)
	for i, v := range matrix {
		matrix[i] = o.mul(v, inv)
	}
	if o.bad {
		return PhysicalMatrixPoseIEEEResult{}, ErrPhysicalMatrixPoseIEEENonFiniteIntermediate
	}
	q, branch, e := physicalMatrixQuaternionIEEELab(matrix)
	if e != nil {
		return PhysicalMatrixPoseIEEEResult{}, e
	}
	out.Pose.Quaternion = q
	out.Scale = scale
	out.QuaternionBranch = branch
	out.RotationScaleWritten = true
	if hasPosition {
		out.Pose.Position = position
		out.PositionWritten = true
	}
	return out, nil
}

// 35023eb0 is a Physics SQRTSS leaf. This is its own source contract, not
// reuse of Engine300237e0. In particular Y uses ((m11-m22)-m00)+1;
// the diagonal tie priority is X,Y,Z. Every operation rounds to f32.
func physicalMatrixQuaternionIEEELab(m [9]float32) ([4]float32, PhysicalMatrixQuaternionIEEEBranch, error) {
	var o triangleNormalIEEEOps
	trace := o.add(o.add(m[0], m[4]), m[8])
	if o.bad {
		return [4]float32{}, PhysicalMatrixQuaternionIEEENoWrite, ErrPhysicalMatrixPoseIEEENonFiniteIntermediate
	}
	var radicand float32
	var branch PhysicalMatrixQuaternionIEEEBranch
	switch {
	case trace > 0:
		radicand = o.add(trace, 1)
		branch = PhysicalMatrixQuaternionIEEETracePositive
	case m[0] >= m[4] && m[0] >= m[8]:
		radicand = o.add(o.sub(o.sub(m[0], m[4]), m[8]), 1)
		branch = PhysicalMatrixQuaternionIEEEXDominant
	case m[4] >= m[0] && m[4] >= m[8]:
		radicand = o.add(o.sub(o.sub(m[4], m[8]), m[0]), 1)
		branch = PhysicalMatrixQuaternionIEEEYDominant
	default:
		// Executed inputs are finite here; a dominant diagonal always exists.
		radicand = o.add(o.sub(o.sub(m[8], m[0]), m[4]), 1)
		branch = PhysicalMatrixQuaternionIEEEZDominant
	}
	root := o.rounded(triangleNormalIEEESqrt(radicand))
	k := o.div(0.5, root)
	var q [4]float32
	switch branch {
	case PhysicalMatrixQuaternionIEEETracePositive:
		q = [4]float32{o.mul(o.sub(m[7], m[5]), k), o.mul(o.sub(m[2], m[6]), k), o.mul(o.sub(m[3], m[1]), k), o.mul(root, 0.5)}
	case PhysicalMatrixQuaternionIEEEXDominant:
		q = [4]float32{o.mul(root, 0.5), o.mul(o.add(m[3], m[1]), k), o.mul(o.add(m[6], m[2]), k), o.mul(o.sub(m[7], m[5]), k)}
	case PhysicalMatrixQuaternionIEEEYDominant:
		q = [4]float32{o.mul(o.add(m[3], m[1]), k), o.mul(root, 0.5), o.mul(o.add(m[7], m[5]), k), o.mul(o.sub(m[2], m[6]), k)}
	case PhysicalMatrixQuaternionIEEEZDominant:
		q = [4]float32{o.mul(o.add(m[6], m[2]), k), o.mul(o.add(m[7], m[5]), k), o.mul(root, 0.5), o.mul(o.sub(m[3], m[1]), k)}
	}
	if o.bad {
		return [4]float32{}, PhysicalMatrixQuaternionIEEENoWrite, ErrPhysicalMatrixPoseIEEENonFiniteIntermediate
	}
	return q, branch, nil
}
