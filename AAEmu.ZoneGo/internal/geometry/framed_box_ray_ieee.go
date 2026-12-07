package geometry

import (
	"encoding/binary"
	"errors"
	"math"
)

var ErrFramedBoxRayIEEEProfile = errors.New("framed box ray IEEE lab requires a physical box")
var ErrFramedBoxRayIEEENonFiniteInput = errors.New("framed box ray IEEE lab non-finite consumed input")
var ErrFramedBoxRayIEEENonFiniteIntermediate = errors.New("framed box ray IEEE lab non-finite executed intermediate")

// FramedBoxRayIEEEResult retains detached primitive materializations. They are
// valid on nil error, including miss. NativeLeaf is valid only on hit. Its
// points and normal already use world coordinates: do not project them again.
type FramedBoxRayIEEEResult struct {
	WorldBox64 [64]byte
	WorldRay   PhysicalRayIEEE
	NativeLeaf BoxRayIEEEResult
}

// IntersectFramedBoxRayIEEELab materializes the explicit Box/frame and an
// explicit world ray by the demonstrated CBoxGeom/CRayGeom +180h helpers,
// then calls only the direct Box/Ray leaf. The ray has the native default
// identity frame; its arithmetic is retained even when it changes signed zero.
// No inverse, normalization, entity admission, BVH, World filter or reduction
// is inferred. Finite errors are additional lab policy; zero/negative scales
// and nonorthogonal bases are consumed without invented geometry gates.
func IntersectFramedBoxRayIEEELab(blob *PhysicalBlob, frame PhysicalFrameIEEE, ray PhysicalRayIEEE) (FramedBoxRayIEEEResult, bool, error) {
	if blob == nil || blob.Kind() != PhysicalBox {
		return FramedBoxRayIEEEResult{}, false, ErrFramedBoxRayIEEEProfile
	}
	span := blob.Layout().Box
	if span.Size != 64 || uint64(span.Offset)+uint64(span.Size) > uint64(blob.InputBytes()) {
		return FramedBoxRayIEEEResult{}, false, ErrFramedBoxRayIEEEProfile
	}
	raw, err := blob.Box64()
	if err != nil {
		return FramedBoxRayIEEEResult{}, false, ErrFramedBoxRayIEEEProfile
	}
	box, transformedRay, err := framedBoxRayMaterializeIEEE(raw, frame, ray)
	if err != nil {
		return FramedBoxRayIEEEResult{}, false, err
	}
	out := FramedBoxRayIEEEResult{WorldBox64: box, WorldRay: transformedRay}
	leaf, hit, err := IntersectBoxRayIEEELab(BoxRayIEEEInput{Box64: box, Origin: transformedRay.Origin, Delta: transformedRay.Delta})
	out.NativeLeaf = leaf
	if err != nil {
		return out, false, err
	}
	return out, hit, nil
}

func framedBoxRayMaterializeIEEE(raw [64]byte, frame PhysicalFrameIEEE, ray PhysicalRayIEEE) ([64]byte, PhysicalRayIEEE, error) {
	var out [64]byte
	if !physicalFrameValid(frame) || !physicalFrameVecFinite(ray.Origin) || !physicalFrameVecFinite(ray.Delta) {
		return out, PhysicalRayIEEE{}, ErrFramedBoxRayIEEENonFiniteInput
	}
	oriented := binary.LittleEndian.Uint32(raw[36:]) != 0
	var basis [9]float32
	var center, half [3]float32
	read := func(off int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(raw[off:])) }
	for i := 0; i < 3; i++ {
		center[i], half[i] = read(40+4*i), read(52+4*i)
		if !physicalFrameFinite(center[i]) || !physicalFrameFinite(half[i]) {
			return out, PhysicalRayIEEE{}, ErrFramedBoxRayIEEENonFiniteInput
		}
	}
	if oriented {
		for i := range basis {
			basis[i] = read(4 * i)
			if !physicalFrameFinite(basis[i]) {
				return out, PhysicalRayIEEE{}, ErrFramedBoxRayIEEENonFiniteInput
			}
		}
	}
	var s physicalFrameArithmetic
	put := func(off int, v float32) { binary.LittleEndian.PutUint32(out[off:], math.Float32bits(v)) }
	// 3513b580: center reductions start with Y*B01 + X*B00.
	pos := [3]float32{frame.Position.X, frame.Position.Y, frame.Position.Z}
	for i := 0; i < 3; i++ {
		v := s.add32(s.add32(s.mul32(center[1], frame.Basis[3*i+1]), s.mul32(center[0], frame.Basis[3*i])), s.mul32(center[2], frame.Basis[3*i+2]))
		put(40+4*i, s.add32(s.mul32(v, frame.Scale), pos[i]))
	}
	// 35022380 multiplies the stored box basis by transpose(frame basis).
	// Orientation zero bypasses those 27 multiplications and 18 additions.
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			v := frame.Basis[3*col+row]
			if oriented {
				v = s.add32(s.add32(s.mul32(basis[3*row], frame.Basis[3*col]), s.mul32(basis[3*row+1], frame.Basis[3*col+1])), s.mul32(basis[3*row+2], frame.Basis[3*col+2]))
			}
			put(4*(3*row+col), v)
		}
	}
	binary.LittleEndian.PutUint32(out[36:], 1)
	for i := 0; i < 3; i++ {
		put(52+4*i, s.mul32(half[i], frame.Scale))
	}
	// 3519a020 receives the default identity frame for a world ray. Retaining
	// zero products/additions matters for signed zero and gradual underflow.
	origin, delta := [3]float32{ray.Origin.X, ray.Origin.Y, ray.Origin.Z}, [3]float32{ray.Delta.X, ray.Delta.Y, ray.Delta.Z}
	id := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	var ro, rd [3]float32
	for i := 0; i < 3; i++ {
		// The ray helper starts with X*B00 + Y*B01, unlike box center.
		ro[i] = s.add32(s.mul32(s.add32(s.add32(s.mul32(origin[0], id[3*i]), s.mul32(origin[1], id[3*i+1])), s.mul32(origin[2], id[3*i+2])), 1), 0)
		rd[i] = s.mul32(s.add32(s.add32(s.mul32(delta[0], id[3*i]), s.mul32(delta[1], id[3*i+1])), s.mul32(delta[2], id[3*i+2])), 1)
	}
	if s.bad {
		return [64]byte{}, PhysicalRayIEEE{}, ErrFramedBoxRayIEEENonFiniteIntermediate
	}
	return out, PhysicalRayIEEE{Origin: Vec3{ro[0], ro[1], ro[2]}, Delta: Vec3{rd[0], rd[1], rd[2]}}, nil
}
