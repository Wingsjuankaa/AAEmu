package geometry

import (
	"errors"
	"math"
)

var ErrCompoundChildPoseProfileLab = errors.New("unsupported compound child pose profile")
var ErrCompoundChildPoseCPUDisagreementLab = errors.New("compound child pose CPU branches disagree")

// CompoundChildPartPoseIEEELab derives the numerical part convention for a
// physical child directly below the source root. It preserves both Node bases,
// converts their translations once, and executes the caller's identity matrix.
// Only the Physics trace-positive branch is admitted. The two30049da0 CPU
// branches must produce BIT-identical final part poses; CPU selection remains
// unobserved. Failure publishes no pose. RNE/gradual-underflow/finite arithmetic
// is an explicit portable profile, not universal CRT/MXCSR parity.
//
// This does not classify subobject/LOD roles, establish successful native load,
// assign native part IDs, grant eligibility, install a collider or query World.
func CompoundChildPartPoseIEEELab(h *CGFPartHierarchyLab, partRow int, entityScale float32) (PhysicalPartPoseIEEE, error) {
	if h == nil || !physicalFrameFinite(entityScale) {
		return PhysicalPartPoseIEEE{}, ErrCompoundChildPoseProfileLab
	}
	p, _, err := h.Part(partRow)
	if err != nil {
		return PhysicalPartPoseIEEE{}, err
	}
	n, err := h.Node(int(p.NodeRow))
	if err != nil {
		return PhysicalPartPoseIEEE{}, err
	}
	rootRow, err := h.RootRow()
	if err != nil {
		return PhysicalPartPoseIEEE{}, err
	}
	root, err := h.Node(int(rootRow))
	if err != nil {
		return PhysicalPartPoseIEEE{}, err
	}
	if n.ParentID != root.NodeChunk.ID || n.NodeChunk.ID == root.NodeChunk.ID {
		return PhysicalPartPoseIEEE{}, ErrCompoundChildPoseProfileLab
	}
	var s physicalFrameArithmetic
	local := func(n CGFPartHierarchyNodeLab) RawBrushMatrix34 {
		var out RawBrushMatrix34
		for i, at := range [12]int{0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14} {
			out[i] = s.check32(math.Float32frombits(n.MatrixRaw16Bits[at]))
			if i%4 == 3 {
				out[i] = s.mul32(out[i], math.Float32frombits(0x3c23d70a))
			}
		}
		return out
	}
	parent, child := local(root), local(n)
	if s.bad {
		return PhysicalPartPoseIEEE{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	//301d1b70 parent accumulation: Z+Y+X, then translation.
	accumulated := compoundPoseMultiply34Lab(&s, parent, child)
	var poses [2]PhysicalPartPoseIEEE
	for branch := range poses {
		poses[branch], err = compoundPoseFromMatrixLab(accumulated, entityScale, branch == 1)
		if err != nil {
			return PhysicalPartPoseIEEE{}, err
		}
	}
	if s.bad {
		return PhysicalPartPoseIEEE{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	a, b := compoundPoseBitsLab(poses[0]), compoundPoseBitsLab(poses[1])
	if a != b {
		return PhysicalPartPoseIEEE{}, ErrCompoundChildPoseCPUDisagreementLab
	}
	return poses[0], nil
}

func compoundPoseMultiply34Lab(s *physicalFrameArithmetic, a, b RawBrushMatrix34) (out RawBrushMatrix34) {
	for row := 0; row < 3; row++ {
		for col := 0; col < 4; col++ {
			v := s.add32(s.add32(s.mul32(a[row*4+2], b[8+col]), s.mul32(a[row*4+1], b[4+col])), s.mul32(a[row*4], b[col]))
			if col == 3 {
				v = s.add32(v, a[row*4+3])
			}
			out[row*4+col] = v
		}
	}
	return
}

func compoundPoseFromMatrixLab(m RawBrushMatrix34, entityScale float32, packed bool) (PhysicalPartPoseIEEE, error) {
	var s physicalFrameArithmetic
	for _, v := range m {
		if !physicalFrameFinite(v) {
			return PhysicalPartPoseIEEE{}, ErrPhysicalFrameIEEENonFiniteInput
		}
	}
	sqrt := func(v float32) float32 { return s.check32(triangleNormalIEEESqrt(v)) }
	norm := func(v [3]float32, yFirst bool) [3]float32 {
		x, y, z := s.mul32(v[0], v[0]), s.mul32(v[1], v[1]), s.mul32(v[2], v[2])
		var length float32
		if packed {
			//DPPS ff: (x*x+y*y)+(z*z+0*0), SQRTPS, DIVPS.
			length = sqrt(s.add32(s.add32(x, y), s.add32(z, 0)))
			return [3]float32{s.div32(v[0], length), s.div32(v[1], length), s.div32(v[2], length)}
		}
		if yFirst {
			x, y = y, x
		}
		length = sqrt(s.add32(s.add32(s.add32(x, y), z), math.Float32frombits(0x00800000)))
		inverse := s.div32(1, length)
		return [3]float32{s.mul32(v[0], inverse), s.mul32(v[1], inverse), s.mul32(v[2], inverse)}
	}
	cross := func(a, b [3]float32) [3]float32 {
		return [3]float32{s.sub32(s.mul32(a[1], b[2]), s.mul32(a[2], b[1])), s.sub32(s.mul32(a[2], b[0]), s.mul32(a[0], b[2])), s.sub32(s.mul32(a[0], b[1]), s.mul32(a[1], b[0]))}
	}
	//30049da0 scalar reductions: X norm Y+X+Z, Z norm X+Y+Z,
	//Y norm Y+X+Z. Packed fourth lanes start0 and remain0 in this finite path.
	x := norm([3]float32{m[0], m[4], m[8]}, true)
	z := norm(cross(x, [3]float32{m[1], m[5], m[9]}), false)
	y := norm(cross(z, x), true)
	//300442f0 restores the ORIGINAL column0 length, X+Y+Z.
	columnScale := sqrt(s.add32(s.add32(s.mul32(m[0], m[0]), s.mul32(m[4], m[4])), s.mul32(m[8], m[8])))
	restored := RawBrushMatrix34{
		s.mul32(x[0], columnScale), s.mul32(y[0], columnScale), s.mul32(z[0], columnScale), m[3],
		s.mul32(x[1], columnScale), s.mul32(y[1], columnScale), s.mul32(z[1], columnScale), m[7],
		s.mul32(x[2], columnScale), s.mul32(y[2], columnScale), s.mul32(z[2], columnScale), m[11],
	}
	//CBrush30111970 supplies an identity caller matrix; execute its f32 zeros.
	adapted := compoundPoseMultiply34Lab(&s, RawBrushMatrix34{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}, restored)
	//35135ab0: row0 Y+X+Z, reciprocal;35023eb0 trace-positive.
	scale := sqrt(s.add32(s.add32(s.mul32(adapted[1], adapted[1]), s.mul32(adapted[0], adapted[0])), s.mul32(adapted[2], adapted[2])))
	inv := s.div32(1, scale)
	var b [9]float32
	for i, at := range [9]int{0, 1, 2, 4, 5, 6, 8, 9, 10} {
		b[i] = s.mul32(adapted[at], inv)
	}
	trace := s.add32(s.add32(b[0], b[4]), b[8])
	if s.bad {
		return PhysicalPartPoseIEEE{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	if trace <= 0 {
		return PhysicalPartPoseIEEE{}, ErrCompoundChildPoseProfileLab
	}
	rt := sqrt(s.add32(trace, 1))
	k := s.div32(.5, rt)
	q := [4]float32{s.mul32(s.sub32(b[7], b[5]), k), s.mul32(s.sub32(b[2], b[6]), k), s.mul32(s.sub32(b[3], b[1]), k), s.mul32(rt, .5)}
	//AddGeometry incorporates old entity scale1; SetParams scales position/scale
	//by new/old. Never reapply entity scale when composing the final frame.
	ratio := s.div32(entityScale, 1)
	pose := PhysicalPartPoseIEEE{Position: Vec3{s.mul32(s.mul32(adapted[3], 1), ratio), s.mul32(s.mul32(adapted[7], 1), ratio), s.mul32(s.mul32(adapted[11], 1), ratio)}, Quaternion: q, Scale: s.mul32(s.mul32(scale, 1), ratio)}
	if s.bad {
		return PhysicalPartPoseIEEE{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return pose, nil
}

func compoundPoseBitsLab(p PhysicalPartPoseIEEE) [8]uint32 {
	return [8]uint32{math.Float32bits(p.Position.X), math.Float32bits(p.Position.Y), math.Float32bits(p.Position.Z), math.Float32bits(p.Quaternion[0]), math.Float32bits(p.Quaternion[1]), math.Float32bits(p.Quaternion[2]), math.Float32bits(p.Quaternion[3]), math.Float32bits(p.Scale)}
}
