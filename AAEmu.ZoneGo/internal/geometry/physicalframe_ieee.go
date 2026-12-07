package geometry

import (
	"errors"
	"math"
)

var ErrPhysicalFrameIEEENonFiniteInput = errors.New("physical frame IEEE lab non-finite input")
var ErrPhysicalFrameIEEENonFiniteIntermediate = errors.New("physical frame IEEE lab non-finite intermediate")
var ErrPhysicalFrameIEEEZeroScale = errors.New("physical frame IEEE lab inverse with zero scale")

// PhysicalPoseIEEE contains explicit position and quaternion XYZW. It does not
// contain entity scale: part position/scale already incorporate that factor in
// the native consumer. Neither quaternion nor normal is renormalized here.
type PhysicalPoseIEEE struct {
	Position   Vec3
	Quaternion [4]float32
}

// PhysicalPartPoseIEEE uses the runtime part convention, not unscaled local
// AddGeometry parameters. Position and Scale already include entity scale.
type PhysicalPartPoseIEEE struct {
	Position   Vec3
	Quaternion [4]float32
	Scale      float32
}

// PhysicalFrameIEEE is a detached geometry frame: position, row-major basis,
// and the already-incorporated part scale. An explicit basis is not presumed
// orthogonal. ToLocal performs the native transpose operation, not a general
// matrix inverse. Signed and zero scales are preserved by forward operations.
type PhysicalFrameIEEE struct {
	Position Vec3
	Basis    [9]float32
	Scale    float32
}

type PhysicalFrameIEEEComposition struct {
	Quaternion [4]float32
	Frame      PhysicalFrameIEEE
}

type PhysicalRayIEEE struct{ Origin, Delta Vec3 }
type PhysicalContactIEEE struct{ Point, Normal Vec3 }

// ComposePhysicalFrameIEEELab ports the demonstrated Physics entity/part
// composition and quaternion-to-basis helpers. Inputs are explicit runtime
// poses. It does not extract an Engine pose from a raw brush matrix, execute
// its CRT sqrtf, validate native configuration, or publish a World collider.
// Finite input/intermediate errors are additional lab restrictions.
func ComposePhysicalFrameIEEELab(entity PhysicalPoseIEEE, part PhysicalPartPoseIEEE) (PhysicalFrameIEEEComposition, error) {
	if !physicalFrameVecFinite(entity.Position) || !physicalFrameVecFinite(part.Position) || !physicalFrameFinite(part.Scale) {
		return PhysicalFrameIEEEComposition{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	for i := 0; i < 4; i++ {
		if !physicalFrameFinite(entity.Quaternion[i]) || !physicalFrameFinite(part.Quaternion[i]) {
			return PhysicalFrameIEEEComposition{}, ErrPhysicalFrameIEEENonFiniteInput
		}
	}
	var s physicalFrameArithmetic
	e, p, v := entity.Quaternion, part.Quaternion, part.Position
	// 35022240: qv x v + qw*v; then qv x that; (c+v)+c.
	ux := s.add32(s.sub32(s.mul32(v.Z, e[1]), s.mul32(v.Y, e[2])), s.mul32(v.X, e[3]))
	uy := s.add32(s.sub32(s.mul32(v.X, e[2]), s.mul32(e[0], v.Z)), s.mul32(e[3], v.Y))
	uz := s.add32(s.sub32(s.mul32(e[0], v.Y), s.mul32(v.X, e[1])), s.mul32(e[3], v.Z))
	cx := s.sub32(s.mul32(e[1], uz), s.mul32(e[2], uy))
	cy := s.sub32(s.mul32(e[2], ux), s.mul32(e[0], uz))
	cz := s.sub32(s.mul32(e[0], uy), s.mul32(e[1], ux))
	pos := Vec3{
		s.add32(s.add32(s.add32(cx, v.X), cx), entity.Position.X),
		s.add32(s.add32(s.add32(cy, v.Y), cy), entity.Position.Y),
		s.add32(s.add32(s.add32(cz, v.Z), cz), entity.Position.Z),
	}
	// 351ad437..351ad48f: packed XYZW graph; sign XOR applies to W only.
	q := [4]float32{
		s.add32(s.sub32(s.add32(s.mul32(p[3], e[0]), s.mul32(p[0], e[3])), s.mul32(p[1], e[2])), s.mul32(p[2], e[1])),
		s.add32(s.sub32(s.add32(s.mul32(p[3], e[1]), s.mul32(p[1], e[3])), s.mul32(p[2], e[0])), s.mul32(p[0], e[2])),
		s.add32(s.sub32(s.add32(s.mul32(p[3], e[2]), s.mul32(p[2], e[3])), s.mul32(p[0], e[1])), s.mul32(p[1], e[0])),
		s.add32(s.sub32(physicalFrameNeg(s.add32(s.mul32(p[2], e[2]), s.mul32(p[1], e[1]))), s.mul32(p[0], e[0])), s.mul32(p[3], e[3])),
	}
	// 350247b0 doubles X/Y/Z in f32, then converts those terms and inputs
	// to f64. Every subsequent reduction below is rounded separately in f64.
	x, y, z, w := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	xx, yy, zz := float64(s.mul32(q[0], 2)), float64(s.mul32(q[1], 2)), float64(s.mul32(q[2], 2))
	oneMinusXX := s.sub64(1, s.mul64(x, xx))
	wx := s.mul64(w, xx)
	basis := [9]float32{
		s.to32(s.sub64(s.sub64(1, s.mul64(y, yy)), s.mul64(z, zz))),
		s.to32(s.sub64(s.mul64(x, yy), s.mul64(w, zz))),
		s.to32(s.add64(s.mul64(x, zz), s.mul64(w, yy))),
		s.to32(s.add64(s.mul64(w, zz), s.mul64(x, yy))),
		s.to32(s.sub64(oneMinusXX, s.mul64(z, zz))),
		s.to32(s.sub64(s.mul64(y, zz), wx)),
		s.to32(s.sub64(s.mul64(x, zz), s.mul64(w, yy))),
		s.to32(s.add64(s.mul64(y, zz), wx)),
		s.to32(s.sub64(oneMinusXX, s.mul64(y, yy))),
	}
	if s.bad {
		return PhysicalFrameIEEEComposition{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return PhysicalFrameIEEEComposition{q, PhysicalFrameIEEE{pos, basis, part.Scale}}, nil
}

// PhysicalFrameRayToWorldIEEELab ports the optional ray-frame forward block:
// origin = basis*origin*scale + position; displacement = basis*delta*scale.
func PhysicalFrameRayToWorldIEEELab(frame PhysicalFrameIEEE, ray PhysicalRayIEEE) (PhysicalRayIEEE, error) {
	if !physicalFrameValid(frame) || !physicalFrameVecFinite(ray.Origin) || !physicalFrameVecFinite(ray.Delta) {
		return PhysicalRayIEEE{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	var s physicalFrameArithmetic
	o := physicalFrameForward(&s, frame.Basis, ray.Origin)
	d := physicalFrameForward(&s, frame.Basis, ray.Delta)
	out := PhysicalRayIEEE{Vec3{s.add32(s.mul32(o.X, frame.Scale), frame.Position.X), s.add32(s.mul32(o.Y, frame.Scale), frame.Position.Y), s.add32(s.mul32(o.Z, frame.Scale), frame.Position.Z)}, Vec3{s.mul32(d.X, frame.Scale), s.mul32(d.Y, frame.Scale), s.mul32(d.Z, frame.Scale)}}
	if s.bad {
		return PhysicalRayIEEE{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return out, nil
}

// PhysicalFrameRayToLocalIEEELab uses the demonstrated transpose projection,
// including the scale==1 reciprocal bypass. Zero scale (both signs) is an
// explicit additional lab error. It does not invert a general affine matrix.
func PhysicalFrameRayToLocalIEEELab(frame PhysicalFrameIEEE, ray PhysicalRayIEEE) (PhysicalRayIEEE, error) {
	if !physicalFrameValid(frame) || !physicalFrameVecFinite(ray.Origin) || !physicalFrameVecFinite(ray.Delta) {
		return PhysicalRayIEEE{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	if frame.Scale == 0 {
		return PhysicalRayIEEE{}, ErrPhysicalFrameIEEEZeroScale
	}
	var s physicalFrameArithmetic
	inv := float32(1)
	if frame.Scale != 1 {
		inv = s.div32(1, frame.Scale)
	}
	v := Vec3{s.sub32(ray.Origin.X, frame.Position.X), s.sub32(ray.Origin.Y, frame.Position.Y), s.sub32(ray.Origin.Z, frame.Position.Z)}
	project := func(v Vec3) Vec3 {
		b := frame.Basis
		return Vec3{
			s.mul32(s.add32(s.add32(s.mul32(v.Y, b[3]), s.mul32(v.X, b[0])), s.mul32(v.Z, b[6])), inv),
			s.mul32(s.add32(s.add32(s.mul32(v.X, b[1]), s.mul32(v.Y, b[4])), s.mul32(v.Z, b[7])), inv),
			s.mul32(s.add32(s.add32(s.mul32(v.X, b[2]), s.mul32(v.Y, b[5])), s.mul32(v.Z, b[8])), inv),
		}
	}
	out := PhysicalRayIEEE{project(v), project(ray.Delta)}
	if s.bad {
		return PhysicalRayIEEE{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return out, nil
}

// PhysicalFrameContactToWorldIEEELab follows the direct-hit output block.
// Point uses scale and translation. Normal uses only basis, with no scale,
// inverse transpose, normalization, clamp or replacement normal.
func PhysicalFrameContactToWorldIEEELab(frame PhysicalFrameIEEE, contact PhysicalContactIEEE) (PhysicalContactIEEE, error) {
	if !physicalFrameValid(frame) || !physicalFrameVecFinite(contact.Point) || !physicalFrameVecFinite(contact.Normal) {
		return PhysicalContactIEEE{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	var s physicalFrameArithmetic
	p := physicalFrameForward(&s, frame.Basis, contact.Point)
	n := physicalFrameForward(&s, frame.Basis, contact.Normal)
	out := PhysicalContactIEEE{Vec3{s.add32(s.mul32(p.X, frame.Scale), frame.Position.X), s.add32(s.mul32(p.Y, frame.Scale), frame.Position.Y), s.add32(s.mul32(p.Z, frame.Scale), frame.Position.Z)}, n}
	if s.bad {
		return PhysicalContactIEEE{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return out, nil
}

func physicalFrameForward(s *physicalFrameArithmetic, b [9]float32, v Vec3) Vec3 {
	return Vec3{
		s.add32(s.add32(s.mul32(v.Y, b[1]), s.mul32(v.X, b[0])), s.mul32(v.Z, b[2])),
		s.add32(s.add32(s.mul32(v.Y, b[4]), s.mul32(v.X, b[3])), s.mul32(v.Z, b[5])),
		s.add32(s.add32(s.mul32(v.Y, b[7]), s.mul32(v.X, b[6])), s.mul32(v.Z, b[8])),
	}
}
func physicalFrameFinite(v float32) bool { return math.Float32bits(v)&0x7f800000 != 0x7f800000 }
func physicalFrameVecFinite(v Vec3) bool {
	return physicalFrameFinite(v.X) && physicalFrameFinite(v.Y) && physicalFrameFinite(v.Z)
}
func physicalFrameValid(f PhysicalFrameIEEE) bool {
	if !physicalFrameVecFinite(f.Position) || !physicalFrameFinite(f.Scale) {
		return false
	}
	for _, v := range f.Basis {
		if !physicalFrameFinite(v) {
			return false
		}
	}
	return true
}
func physicalFrameNeg(v float32) float32 {
	return math.Float32frombits(math.Float32bits(v) ^ 0x80000000)
}

type physicalFrameArithmetic struct{ bad bool }

func (s *physicalFrameArithmetic) check32(v float32) float32 {
	if !physicalFrameFinite(v) {
		s.bad = true
	}
	return v
}
func (s *physicalFrameArithmetic) add32(a, b float32) float32 { return s.check32(float32(a + b)) }
func (s *physicalFrameArithmetic) sub32(a, b float32) float32 { return s.check32(float32(a - b)) }
func (s *physicalFrameArithmetic) mul32(a, b float32) float32 { return s.check32(float32(a * b)) }
func (s *physicalFrameArithmetic) div32(a, b float32) float32 { return s.check32(float32(a / b)) }
func (s *physicalFrameArithmetic) check64(v float64) float64 {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		s.bad = true
	}
	return v
}
func (s *physicalFrameArithmetic) add64(a, b float64) float64 { return s.check64(float64(a + b)) }
func (s *physicalFrameArithmetic) sub64(a, b float64) float64 { return s.check64(float64(a - b)) }
func (s *physicalFrameArithmetic) mul64(a, b float64) float64 { return s.check64(float64(a * b)) }
func (s *physicalFrameArithmetic) to32(v float64) float32     { return s.check32(float32(v)) }
