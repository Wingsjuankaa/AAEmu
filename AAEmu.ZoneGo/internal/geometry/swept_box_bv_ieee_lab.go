package geometry

import (
	"encoding/binary"
	"errors"
	"math"
)

// AA10 Physics SHA256 b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20,
// image base 35000000: RVAs 20320,22380,135490,1945d0,194890,1981b0,197880.
// Numeric contracts REA-033/034/035; finite RNE with gradual underflow, no FMA.
// Error paths restrict this lab; they are not native collision misses.

var ErrSweptBoxBVLab = errors.New("swept box BV finite oriented lab profile")
var ErrBoxBVSelectorUnknownLab = errors.New("box BV native branches disagree; selector required")

// Detached values replace the native per-lane BV pool. They do not certify
// source frame production, lane lifetime, World publication or collision.
type SweptMeshBVIEEELab struct {
	Node  uint32
	Box64 [64]byte
}

// RelativeSweptMeshFrameIEEELab reproduces 35020320 and the relative T/scale
// projection of 3514efb0. Explicit frames must be the actual query inputs;
// supplying identity A does not qualify the native capsule's frame.
func RelativeSweptMeshFrameIEEELab(a, b PhysicalFrameIEEE) (PhysicalFrameIEEE, error) {
	if !physicalFrameValid(a) || !physicalFrameValid(b) || a.Scale == 0 {
		return PhysicalFrameIEEE{}, ErrSweptBoxBVLab
	}
	var o rayTriangleIEEEOps
	inv := o.div(1, a.Scale)
	var r [9]float32
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			r[i*3+j] = o.add(o.add(o.mul(a.Basis[3+i], b.Basis[3+j]), o.mul(a.Basis[i], b.Basis[j])), o.mul(a.Basis[6+i], b.Basis[6+j]))
		}
	}
	d := [3]float32{o.sub(b.Position.X, a.Position.X), o.sub(b.Position.Y, a.Position.Y), o.sub(b.Position.Z, a.Position.Z)}
	var t [3]float32
	for i := range t {
		t[i] = o.mul(o.add(o.add(o.mul(a.Basis[3+i], d[1]), o.mul(a.Basis[i], d[0])), o.mul(a.Basis[6+i], d[2])), inv)
	}
	result := PhysicalFrameIEEE{Basis: r, Position: Vec3{t[0], t[1], t[2]}, Scale: o.mul(b.Scale, inv)}
	if o.bad {
		return PhysicalFrameIEEE{}, ErrSweptBoxBVLab
	}
	return result, nil
}

func sweptBVRead(box [64]byte) (m [9]float32, c, h [3]float32, ok bool) {
	if binary.LittleEndian.Uint32(box[36:]) == 0 {
		return m, c, h, false
	}
	read := func(i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(box[i:])) }
	for i := range m {
		m[i] = read(i * 4)
		if !rayTriangleIEEEFinite(m[i]) {
			return m, c, h, false
		}
	}
	for i := range c {
		c[i], h[i] = read(40+i*4), read(52+i*4)
		if !rayTriangleIEEEFinite(c[i]) || !rayTriangleIEEEFinite(h[i]) {
			return m, c, h, false
		}
	}
	return m, c, h, true
}

func sweptBVPut(m [9]float32, c, h [3]float32, tag uint32) (out [64]byte) {
	put := func(i int, v float32) { binary.LittleEndian.PutUint32(out[i:], math.Float32bits(v)) }
	for i, v := range m {
		put(i*4, v)
	}
	binary.LittleEndian.PutUint32(out[36:], tag)
	for i := range c {
		put(40+i*4, c[i])
		put(52+i*4, h[i])
	}
	return
}

// 35022380 is an ordinary matrix product; these callers supply transpose(r).
func sweptBVTimesTranspose(o *rayTriangleIEEEOps, m, r [9]float32) (out [9]float32) {
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			out[i*3+j] = o.add(o.add(o.mul(m[i*3], r[j*3]), o.mul(m[i*3+1], r[j*3+1])), o.mul(m[i*3+2], r[j*3+2]))
		}
	}
	return
}

func sweptBVDot(o *rayTriangleIEEEOps, a, b [3]float32, yFirst bool) float32 {
	x, y, z := o.mul(a[0], b[0]), o.mul(a[1], b[1]), o.mul(a[2], b[2])
	if yFirst {
		return o.add(o.add(y, x), z)
	}
	return o.add(o.add(x, y), z)
}

// MaterializeSweptBoxBVIEEELab ports 35135490. Direction and length are the
// caller's qualified swept-query inputs; no normalization of direction or
// geometry provenance is invented here. This is a BV, not a capsule contact.
func MaterializeSweptBoxBVIEEELab(box [64]byte, direction Vec3, length float32) ([64]byte, error) {
	m, c, h, ok := sweptBVRead(box)
	if !ok || !physicalFrameVecFinite(direction) || !rayTriangleIEEEFinite(length) {
		return [64]byte{}, ErrSweptBoxBVLab
	}
	d := [3]float32{direction.X, direction.Y, direction.Z}
	var o rayTriangleIEEEOps
	var w [3]float32
	for i := range w {
		row := [3]float32{m[3*i], m[3*i+1], m[3*i+2]}
		proj := sweptBVDot(&o, d, row, false)
		var p [3]float32
		for j := range p {
			p[j] = o.sub(row[j], o.mul(d[j], proj))
		}
		w[i] = o.mul(sweptBVDot(&o, p, p, false), h[i])
	}
	max01 := o.mul(o.add(rayTriangleIEEEAbs(o.sub(w[1], w[0])), o.add(w[1], w[0])), 0.5)
	k := int(math.Float32bits(o.sub(w[0], w[1])) >> 31)
	if math.Float32bits(o.sub(max01, w[2]))>>31 != 0 {
		k = 2
	}
	row := [3]float32{m[k*3], m[k*3+1], m[k*3+2]}
	proj := sweptBVDot(&o, row, d, true)
	var x [3]float32
	for i := range x {
		x[i] = o.sub(row[i], o.mul(d[i], proj))
	}
	q := sweptBVDot(&o, x, x, false)
	if q > math.Float32frombits(0x1e3ce508) {
		inv := o.div(1, o.fromDouble(math.Sqrt(float64(q))))
		for i := range x {
			x[i] = o.mul(x[i], inv)
		}
	} else {
		x = [3]float32{0, 0, 1}
	}
	u := [9]float32{x[0], x[1], x[2],
		o.sub(o.mul(d[1], x[2]), o.mul(d[2], x[1])),
		o.sub(o.mul(d[2], x[0]), o.mul(d[0], x[2])),
		o.sub(o.mul(d[0], x[1]), o.mul(d[1], x[0])), d[0], d[1], d[2]}
	n := sweptBVTimesTranspose(&o, u, m)
	var center, half [3]float32
	lhalf := o.mul(length, 0.5)
	for i := range center {
		center[i] = o.add(o.mul(d[i], lhalf), c[i])
		half[i] = sweptBVDot(&o, [3]float32{rayTriangleIEEEAbs(n[i*3]), rayTriangleIEEEAbs(n[i*3+1]), rayTriangleIEEEAbs(n[i*3+2])}, h, false)
	}
	half[2] = o.add(o.mul(rayTriangleIEEEAbs(length), 0.5), half[2])
	if o.bad {
		return [64]byte{}, ErrSweptBoxBVLab
	}
	return sweptBVPut(u, center, half, 1), nil
}

// MaterializeCOBBRootBVIEEELab ports 351945d0 for node zero only. Child
// materialization uses 35194890's different reduction orders and tags.
func MaterializeCOBBRootBVIEEELab(blob *PhysicalBlob, relative PhysicalFrameIEEE) (SweptMeshBVIEEELab, error) {
	return materializeCOBBSweptBV(blob, 0, relative, [3]bool{true, true, false}, 1)
}

func materializeCOBBSweptBV(blob *PhysicalBlob, row int, r PhysicalFrameIEEE, yFirst [3]bool, tag uint32) (SweptMeshBVIEEELab, error) {
	if blob == nil || blob.kind != PhysicalTriMesh || blob.mesh.ModeRaw != 0 || blob.mesh.TreeKindRaw != 0 || !physicalFrameValid(r) {
		return SweptMeshBVIEEELab{}, ErrSweptBoxBVLab
	}
	n, err := blob.TreeNode(row)
	if err != nil {
		return SweptMeshBVIEEELab{}, err
	}
	var m [9]float32
	var c, h [3]float32
	read := func(i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(n[i:])) }
	for i := range m {
		m[i] = read(i * 4)
		if !rayTriangleIEEEFinite(m[i]) {
			return SweptMeshBVIEEELab{}, ErrSweptBoxBVLab
		}
	}
	for i := range c {
		c[i], h[i] = read(36+i*4), read(48+i*4)
		if !rayTriangleIEEEFinite(c[i]) || !rayTriangleIEEEFinite(h[i]) {
			return SweptMeshBVIEEELab{}, ErrSweptBoxBVLab
		}
	}
	var o rayTriangleIEEEOps
	basis := sweptBVTimesTranspose(&o, m, r.Basis)
	t := [3]float32{r.Position.X, r.Position.Y, r.Position.Z}
	var center, half [3]float32
	for i := range center {
		center[i] = o.add(o.mul(sweptBVDot(&o, [3]float32{r.Basis[3*i], r.Basis[3*i+1], r.Basis[3*i+2]}, c, yFirst[i]), r.Scale), t[i])
		half[i] = o.mul(h[i], r.Scale) // signed scale, not abs(scale)
	}
	if o.bad {
		return SweptMeshBVIEEELab{}, ErrSweptBoxBVLab
	}
	return SweptMeshBVIEEELab{Node: uint32(row), Box64: sweptBVPut(basis, center, half, tag)}, nil
}

// MaterializeCOBBChildrenBVIEEELab uses first/first+1, in that order, and the
// ORIGINAL relative frame, not the already transformed parent box. Returned
// values share no mutable native pool or parent buffer.
func MaterializeCOBBChildrenBVIEEELab(blob *PhysicalBlob, parent uint32, r PhysicalFrameIEEE) ([2]SweptMeshBVIEEELab, error) {
	var out [2]SweptMeshBVIEEELab
	if blob == nil || uint64(parent) >= uint64(blob.mesh.TreeNodeCount) {
		return out, ErrSweptBoxBVLab
	}
	first, count, err := blob.TreeNodeRange(int(parent))
	if err != nil || count != 0 || first < 0 || uint64(first)+1 >= uint64(blob.mesh.TreeNodeCount) {
		return out, ErrSweptBoxBVLab
	}
	for i := range out {
		order := [3]bool{true, true, true}
		if i == 0 {
			order[1] = false
		}
		out[i], err = materializeCOBBSweptBV(blob, int(first)+i, r, order, uint32(first)+uint32(i)+1)
		if err != nil {
			return [2]SweptMeshBVIEEELab{}, err
		}
	}
	return out, nil
}

// OverlapOrientedBoxBVIEEELab projects ONLY the boolean of 351981b0. Unknown
// historical selector: evaluate SIMD and scalar paths and require agreement.
// No context writes are emulated; callers needing those effects must reject
// this projection. Equality is overlap; no arbitrary epsilon is introduced.
func OverlapOrientedBoxBVIEEELab(a, b [64]byte) (bool, error) {
	simd, e1 := overlapOrientedBoxBVBranch(a, b, true)
	scalar, e2 := overlapOrientedBoxBVBranch(a, b, false)
	if e1 != nil {
		return false, e1
	}
	if e2 != nil {
		return false, e2
	}
	if simd != scalar {
		return false, ErrBoxBVSelectorUnknownLab
	}
	return simd, nil
}

func overlapOrientedBoxBVBranch(aBox, bBox [64]byte, simd bool) (bool, error) {
	u, ac, a, ok := sweptBVRead(aBox)
	if !ok {
		return false, ErrSweptBoxBVLab
	}
	v, bc, b, ok := sweptBVRead(bBox)
	if !ok {
		return false, ErrSweptBoxBVLab
	}
	var o rayTriangleIEEEOps
	var m, p [9]float32
	var t, d [3]float32
	for i := range d {
		d[i] = o.sub(bc[i], ac[i])
	}
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			m[i*3+j] = sweptBVDot(&o, [3]float32{u[i*3], u[i*3+1], u[i*3+2]}, [3]float32{v[j*3], v[j*3+1], v[j*3+2]}, simd)
			p[i*3+j] = rayTriangleIEEEAbs(m[i*3+j])
		}
		t[i] = sweptBVDot(&o, [3]float32{u[i*3], u[i*3+1], u[i*3+2]}, d, simd || i == 0)
	}
	reject := func(magnitude, limit float32) (bool, error) {
		if o.bad {
			return false, ErrSweptBoxBVLab
		}
		return limit < rayTriangleIEEEAbs(magnitude), nil
	}
	for i := 0; i < 3; i++ {
		var r float32
		if simd {
			r = o.add(o.add(o.mul(b[2], p[i*3+2]), o.mul(b[1], p[i*3+1])), o.add(o.mul(b[0], p[i*3]), a[i]))
		} else {
			r = o.add(sweptBVDot(&o, [3]float32{p[i*3], p[i*3+1], p[i*3+2]}, b, i == 0), a[i])
		}
		if no, err := reject(t[i], r); err != nil || no {
			return false, err
		}
	}
	for j := 0; j < 3; j++ {
		var r float32
		if simd {
			r = o.add(o.add(o.mul(a[2], p[6+j]), o.mul(a[1], p[3+j])), o.add(o.mul(a[0], p[j]), b[j]))
		} else {
			r = o.add(sweptBVDot(&o, [3]float32{p[j], p[3+j], p[6+j]}, a, j == 0), b[j])
		}
		if no, err := reject(sweptBVDot(&o, t, [3]float32{m[j], m[3+j], m[6+j]}, true), r); err != nil || no {
			return false, err
		}
	}
	e := math.Float32frombits(0x38d1b717)
	var tol float32
	if simd {
		tol = o.add(o.add(o.mul(a[0], e), o.mul(a[1], e)), o.add(o.mul(a[2], e), 0))
	} else {
		tol = o.mul(o.add(o.add(a[0], a[1]), a[2]), e)
	}
	pairs := [3][2]int{{1, 2}, {0, 2}, {0, 1}}
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			x, y := pairs[i][0], pairs[i][1]
			k, l := pairs[j][0], pairs[j][1]
			rb := o.add(o.mul(p[i*3+k], b[l]), o.mul(p[i*3+l], b[k]))
			ra := o.add(o.mul(p[y*3+j], a[x]), o.mul(p[x*3+j], a[y]))
			var magnitude float32
			switch i {
			case 0:
				magnitude = o.sub(o.mul(t[2], m[3+j]), o.mul(t[1], m[6+j]))
			case 1:
				magnitude = o.sub(o.mul(t[0], m[6+j]), o.mul(t[2], m[j]))
			case 2:
				magnitude = o.sub(o.mul(t[1], m[j]), o.mul(t[0], m[3+j]))
			}
			if no, err := reject(magnitude, o.add(o.add(rb, ra), tol)); err != nil || no {
				return false, err
			}
		}
	}
	return true, nil
}
