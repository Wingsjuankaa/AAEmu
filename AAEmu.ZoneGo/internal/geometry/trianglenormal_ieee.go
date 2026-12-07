package geometry

import (
	"errors"
	"fmt"
	"math"
)

var ErrTriangleNormalIEEEProfile = errors.New("triangle normal IEEE lab profile")
var ErrTriangleNormalIEEEBlob = fmt.Errorf("%w: verified CTriMesh blob required", ErrTriangleNormalIEEEProfile)
var ErrTriangleNormalIEEEIndex = fmt.Errorf("%w: triangle or mapped vertex outside blob", ErrTriangleNormalIEEEProfile)
var ErrTriangleNormalIEEENonFiniteInput = fmt.Errorf("%w: non-finite vertex", ErrTriangleNormalIEEEProfile)
var ErrTriangleNormalIEEENonFiniteIntermediate = fmt.Errorf("%w: non-finite executed intermediate", ErrTriangleNormalIEEEProfile)

type TriangleNormalIEEEState uint8

const (
	TriangleNormalIEEEUnavailable TriangleNormalIEEEState = iota
	TriangleNormalIEEEComputed
	TriangleNormalIEEENativeDegenerateFallback
)

func (s TriangleNormalIEEEState) String() string {
	switch s {
	case TriangleNormalIEEEComputed:
		return "computed"
	case TriangleNormalIEEENativeDegenerateFallback:
		return "native_degenerate_fallback"
	default:
		return "unavailable"
	}
}

// TriangleNormalIEEEResult is valid only with err=nil. The fallback state names
// the demonstrated <=epsilon branch, not a replacement for an invalid input.
type TriangleNormalIEEEResult struct {
	Normal Vec3
	State  TriangleNormalIEEEState
}

func (r TriangleNormalIEEEResult) NormalBits() [3]uint32 {
	return [3]uint32{math.Float32bits(r.Normal.X), math.Float32bits(r.Normal.Y), math.Float32bits(r.Normal.Z)}
}

// TriangleNormalIEEELab computes one source-derived normal on demand. It uses
// the immutable blob's remapped indices and vertex bits without retaining a
// normal array or mutating/cache-filling the blob. It does not perform Load's
// other derived topology, BVH, transforms or later mesh mutations.
func TriangleNormalIEEELab(blob *PhysicalBlob, triangle int) (TriangleNormalIEEEResult, error) {
	if blob == nil || blob.Kind() != PhysicalTriMesh {
		return TriangleNormalIEEEResult{}, ErrTriangleNormalIEEEBlob
	}
	ids, e := blob.Triangle(triangle)
	if e != nil {
		return TriangleNormalIEEEResult{}, ErrTriangleNormalIEEEIndex
	}
	var vertices [3]Vec3
	for i, id := range ids {
		bits, e := blob.VertexBits(int(id))
		if e != nil {
			return TriangleNormalIEEEResult{}, ErrTriangleNormalIEEEIndex
		}
		vertices[i] = Vec3{math.Float32frombits(bits[0]), math.Float32frombits(bits[1]), math.Float32frombits(bits[2])}
	}
	return triangleNormalIEEEVertices(vertices)
}

func triangleNormalIEEEFinite(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

type triangleNormalIEEEOps struct{ bad bool }

func (o *triangleNormalIEEEOps) rounded(v float32) float32 {
	if !triangleNormalIEEEFinite(v) {
		o.bad = true
	}
	return v
}
func (o *triangleNormalIEEEOps) sub(a, b float32) float32 { return o.rounded(float32(a - b)) }
func (o *triangleNormalIEEEOps) mul(a, b float32) float32 { return o.rounded(float32(a * b)) }
func (o *triangleNormalIEEEOps) add(a, b float32) float32 { return o.rounded(float32(a + b)) }
func (o *triangleNormalIEEEOps) div(a, b float32) float32 { return o.rounded(float32(a / b)) }

// The f32 input is exactly representable in binary64. Under RNE, sqrt64 then
// explicit projection to f32 has the same rounded result as sqrt32: squares
// of adjacent f32 midpoints need 49/50 significant bits, while the input has
// at most24, so a binary64 rounding cannot cross an f32 rounding boundary.
// This is a Go IEEE projection, not an execution of native SQRTSS or RSQRT.
func triangleNormalIEEESqrt(v float32) float32 { return float32(math.Sqrt(float64(v))) }

func triangleNormalIEEEVertices(v [3]Vec3) (TriangleNormalIEEEResult, error) {
	for _, p := range v {
		if !triangleNormalIEEEFinite(p.X) || !triangleNormalIEEEFinite(p.Y) || !triangleNormalIEEEFinite(p.Z) {
			return TriangleNormalIEEEResult{}, ErrTriangleNormalIEEENonFiniteInput
		}
	}
	o := triangleNormalIEEEOps{}
	ax, ay, az := o.sub(v[1].X, v[0].X), o.sub(v[1].Y, v[0].Y), o.sub(v[1].Z, v[0].Z)
	bx, by, bz := o.sub(v[2].X, v[0].X), o.sub(v[2].Y, v[0].Y), o.sub(v[2].Z, v[0].Z)
	nx := o.sub(o.mul(ay, bz), o.mul(by, az))
	ny := o.sub(o.mul(az, bx), o.mul(bz, ax))
	nz := o.sub(o.mul(by, ax), o.mul(ay, bx))
	// Native order: ny^2+nx^2, then nz^2. Every operation rounds separately.
	square := o.add(o.add(o.mul(ny, ny), o.mul(nx, nx)), o.mul(nz, nz))
	if o.bad {
		return TriangleNormalIEEEResult{}, ErrTriangleNormalIEEENonFiniteIntermediate
	}
	if square <= math.Float32frombits(0x1e3ce508) {
		return TriangleNormalIEEEResult{Normal: Vec3{0, 0, 1}, State: TriangleNormalIEEENativeDegenerateFallback}, nil
	}
	root := o.rounded(triangleNormalIEEESqrt(square))
	inv := o.div(1, root)
	normal := Vec3{o.mul(nx, inv), o.mul(ny, inv), o.mul(nz, inv)}
	if o.bad {
		return TriangleNormalIEEEResult{}, ErrTriangleNormalIEEENonFiniteIntermediate
	}
	return TriangleNormalIEEEResult{Normal: normal, State: TriangleNormalIEEEComputed}, nil
}
