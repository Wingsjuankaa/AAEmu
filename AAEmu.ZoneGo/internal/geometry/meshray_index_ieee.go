package geometry

import (
	"errors"
	"fmt"
	"math"
	"unsafe"
)

var ErrMeshRayIndexIEEEProfile = errors.New("mesh ray index IEEE lab profile")
var ErrMeshRayIndexIEEEBudget = errors.New("mesh ray index IEEE byte budget")

const MeshRayIndexIEEERecordBytes = 200
const MaxMeshRayIndexIEEEBytes = 64 * 1024 * 1024

// The source remains owned by the immutable PhysicalBlob, commonly shared by a
// catalog. Certificates contain intervals, never copied triangles or normals.
type MeshRayIndexIEEELab struct {
	blob          *PhysicalBlob
	records       []meshRayIndexIEEERecord
	borrowedCAABB bool
}
type meshRayIndexIEEEInterval struct{ lo, hi float32 }
type meshRayIndexIEEERecord struct {
	first       uint32
	count       uint16
	flags       uint16
	box, normal [3]meshRayIndexIEEEInterval
	edges       [6][3]meshRayIndexIEEEInterval
}

// Bytes exclude the existing blob/pack owner and include this index header and
// the exact-capacity certificate array; they are not process heap/RSS.
type MeshRayIndexIEEEInfo struct {
	SourceSHA256                         [32]byte
	Triangles, Groups, AlwaysVisitGroups int
	CertificateBytes, RetainedBytes      int
	BorrowedCAABBPartition               bool
}
type MeshRayIndexIEEEMetrics struct {
	LeafEvaluations, TrianglesCertifiedMiss, GroupsTested, GroupsAlwaysVisited int
}

func (x *MeshRayIndexIEEELab) Info() MeshRayIndexIEEEInfo {
	if x == nil || x.blob == nil {
		return MeshRayIndexIEEEInfo{}
	}
	v := MeshRayIndexIEEEInfo{SourceSHA256: x.blob.inputSHA, Triangles: int(x.blob.mesh.TriangleCount), Groups: len(x.records), CertificateBytes: len(x.records) * MeshRayIndexIEEERecordBytes, RetainedBytes: int(unsafe.Sizeof(*x)) + cap(x.records)*MeshRayIndexIEEERecordBytes, BorrowedCAABBPartition: x.borrowedCAABB}
	for i := range x.records {
		if x.records[i].flags != 0 {
			v.AlwaysVisitGroups++
		}
	}
	return v
}

// BuildMeshRayIndexIEEELab borrows checked CAABB root-DFS leaf ranges, or uses
// archived contiguous groups16 for another admitted tree. It never uses native
// quantized bounds as a rejection test. Invalid CAABB topology is an error.
// Source normal/arithmetic errors mark an always-visit group: build must not
// erase the original scan's first error. No source/query cache is modified.
func BuildMeshRayIndexIEEELab(blob *PhysicalBlob, byteBudget int) (*MeshRayIndexIEEELab, error) {
	if blob == nil || blob.Kind() != PhysicalTriMesh || len(blob.data) == 0 {
		return nil, ErrMeshRayIndexIEEEProfile
	}
	count, e := blob.meshRayIEEETriangleCount()
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrMeshRayIndexIEEEProfile, e)
	}
	header := int(unsafe.Sizeof(MeshRayIndexIEEELab{}))
	if unsafe.Sizeof(meshRayIndexIEEERecord{}) != MeshRayIndexIEEERecordBytes {
		return nil, ErrMeshRayIndexIEEEProfile
	}
	if byteBudget < header+MeshRayIndexIEEERecordBytes {
		return nil, ErrMeshRayIndexIEEEBudget
	}
	groups := (count + 15) / 16
	borrowed := blob.mesh.TreeKindRaw == 1
	if borrowed {
		groups, e = meshRayIndexIEEEWalk(blob, nil)
		if e != nil {
			return nil, e
		}
	}
	need := uint64(header) + uint64(groups)*MeshRayIndexIEEERecordBytes
	if need > uint64(byteBudget) || need > MaxMeshRayIndexIEEEBytes {
		return nil, ErrMeshRayIndexIEEEBudget
	}
	x := &MeshRayIndexIEEELab{blob: blob, records: make([]meshRayIndexIEEERecord, groups), borrowedCAABB: borrowed}
	at := 0
	fill := func(first, count int) {
		r := &x.records[at]
		at++
		r.first = uint32(first)
		r.count = uint16(count)
		meshRayIndexIEEEFill(blob, r)
	}
	if borrowed {
		_, e = meshRayIndexIEEEWalk(blob, fill)
		if e != nil {
			return nil, e
		}
	} else {
		for first := 0; first < count; first += 16 {
			n := count - first
			if n > 16 {
				n = 16
			}
			fill(first, n)
		}
	}
	return x, nil
}

// A completed positive-count partition proves that no reachable node is shared:
// repeating any finite subtree repeats its first primitive and fails cursor.
// Cycles fail depth/visit bounds. Unreachable declared nodes remain opaque.
// Fixed build stack only: no node/triangle permutation or seen bitset retained.
func meshRayIndexIEEEWalk(p *PhysicalBlob, visit func(int, int)) (int, error) {
	if p.mesh.TreeNodeCount == 0 || p.mesh.TreeNodeCount > MaxPhysicalTreeNodes {
		return 0, ErrMeshRayIndexIEEEProfile
	}
	tag, e := p.AABBEncodingTag()
	if e != nil || tag != -1 {
		return 0, ErrMeshRayIndexIEEEProfile
	}
	type entry struct{ row, depth uint32 }
	var stack [64]entry
	top := 1
	seen, cursor, leaves := uint32(0), uint32(0), 0
	for top > 0 {
		top--
		v := stack[top]
		if v.row >= p.mesh.TreeNodeCount || v.depth >= 64 || seen >= p.mesh.TreeNodeCount {
			return 0, ErrMeshRayIndexIEEEProfile
		}
		seen++
		first, n, e := p.AABBNodeRange(int(v.row))
		if e != nil {
			return 0, ErrMeshRayIndexIEEEProfile
		}
		if n != 0 {
			if first != cursor || uint64(first)+uint64(n) > uint64(p.mesh.TriangleCount) {
				return 0, ErrMeshRayIndexIEEEProfile
			}
			if visit != nil {
				visit(int(first), int(n))
			}
			cursor += uint32(n)
			leaves++
			continue
		}
		if uint64(first)+1 >= uint64(p.mesh.TreeNodeCount) || top+2 > len(stack) {
			return 0, ErrMeshRayIndexIEEEProfile
		}
		stack[top] = entry{first + 1, v.depth + 1}
		stack[top+1] = entry{first, v.depth + 1}
		top += 2
	}
	if cursor != p.mesh.TriangleCount || leaves == 0 {
		return 0, ErrMeshRayIndexIEEEProfile
	}
	return leaves, nil
}
func meshRayIndexIEEEExpand(v *meshRayIndexIEEEInterval, x float32, first bool) {
	if first || x < v.lo {
		v.lo = x
	}
	if first || x > v.hi {
		v.hi = x
	}
}
func meshRayIndexIEEEFill(p *PhysicalBlob, r *meshRayIndexIEEERecord) {
	for row := int(r.first); row < int(r.first)+int(r.count); row++ {
		ids, e := p.Triangle(row)
		if e != nil {
			r.flags = 1
			return
		}
		var vs [3]Vec3
		for j, id := range ids {
			vs[j], e = p.Vertex(int(id))
			if e != nil {
				r.flags = 1
				return
			}
		}
		normal, e := triangleNormalIEEEVertices(vs)
		if e != nil || normal.State != TriangleNormalIEEEComputed {
			r.flags = 1
			return
		}
		var edges [3][3]float32
		var coeff [3][3]float32
		n := [3]float32{normal.Normal.X, normal.Normal.Y, normal.Normal.Z}
		op := triangleNormalIEEEOps{}
		for j := 0; j < 3; j++ {
			a, b := vs[j], vs[(j+1)%3]
			edges[j] = [3]float32{op.sub(b.X, a.X), op.sub(b.Y, a.Y), op.sub(b.Z, a.Z)}
			ex, ey, ez := edges[j][0], edges[j][1], edges[j][2]
			// Selection is only a heuristic; the chosen original edge is enclosed.
			coeff[j] = [3]float32{op.sub(op.mul(ez, n[1]), op.mul(ey, n[2])), op.sub(op.mul(ex, n[2]), op.mul(ez, n[0])), op.sub(op.mul(ey, n[0]), op.mul(ex, n[1]))}
		}
		if op.bad {
			r.flags = 1
			return
		}
		first := row == int(r.first)
		for axis := 0; axis < 3; axis++ {
			for j, v := range vs {
				a := [3]float32{v.X, v.Y, v.Z}
				meshRayIndexIEEEExpand(&r.box[axis], a[axis], first && j == 0)
			}
			meshRayIndexIEEEExpand(&r.normal[axis], n[axis], first)
			for side := 0; side < 2; side++ {
				chosen := 0
				for j := 1; j < 3; j++ {
					if (side == 0 && coeff[j][axis] > coeff[chosen][axis]) || (side == 1 && coeff[j][axis] < coeff[chosen][axis]) {
						chosen = j
					}
				}
				for k := 0; k < 3; k++ {
					meshRayIndexIEEEExpand(&r.edges[2*axis+side][k], edges[chosen][k], first)
				}
			}
		}
	}
}

type meshRayIndexIEEEOps struct{ bad bool }

func (o *meshRayIndexIEEEOps) scalar(x float32) float32 {
	if math.Float32bits(x)&0x7f800000 == 0x7f800000 {
		o.bad = true
	}
	return x
}
func meshRayIndexIEEESingle(v float32) meshRayIndexIEEEInterval {
	return meshRayIndexIEEEInterval{v, v}
}
func (o *meshRayIndexIEEEOps) add(a, b meshRayIndexIEEEInterval) meshRayIndexIEEEInterval {
	return meshRayIndexIEEEInterval{o.scalar(float32(a.lo + b.lo)), o.scalar(float32(a.hi + b.hi))}
}
func (o *meshRayIndexIEEEOps) sub(a, b meshRayIndexIEEEInterval) meshRayIndexIEEEInterval {
	return meshRayIndexIEEEInterval{o.scalar(float32(a.lo - b.hi)), o.scalar(float32(a.hi - b.lo))}
}
func (o *meshRayIndexIEEEOps) mul(a, b meshRayIndexIEEEInterval) meshRayIndexIEEEInterval {
	v := [4]float32{o.scalar(float32(a.lo * b.lo)), o.scalar(float32(a.lo * b.hi)), o.scalar(float32(a.hi * b.lo)), o.scalar(float32(a.hi * b.hi))}
	lo, hi := v[0], v[0]
	for _, x := range v[1:] {
		if x < lo {
			lo = x
		}
		if x > hi {
			hi = x
		}
	}
	return meshRayIndexIEEEInterval{lo, hi}
}
func (o *meshRayIndexIEEEOps) square(a meshRayIndexIEEEInterval) meshRayIndexIEEEInterval {
	x, y := o.scalar(float32(a.lo*a.lo)), o.scalar(float32(a.hi*a.hi))
	lo, hi := x, y
	if lo > hi {
		lo, hi = hi, lo
	}
	if a.lo <= 0 && a.hi >= 0 {
		lo = 0
	}
	return meshRayIndexIEEEInterval{lo, hi}
}
func meshRayIndexIEEEAbs(a meshRayIndexIEEEInterval) meshRayIndexIEEEInterval {
	x, y := rayTriangleIEEEAbs(a.lo), rayTriangleIEEEAbs(a.hi)
	lo, hi := x, y
	if lo > hi {
		lo, hi = hi, lo
	}
	if a.lo <= 0 && a.hi >= 0 {
		lo = 0
	}
	return meshRayIndexIEEEInterval{lo, hi}
}
func (o *meshRayIndexIEEEOps) signedSquare(a meshRayIndexIEEEInterval) meshRayIndexIEEEInterval {
	return meshRayIndexIEEEInterval{o.scalar(float32(rayTriangleIEEEAbs(a.lo) * a.lo)), o.scalar(float32(rayTriangleIEEEAbs(a.hi) * a.hi))}
}
func (o *meshRayIndexIEEEOps) dot(n, v [3]meshRayIndexIEEEInterval) meshRayIndexIEEEInterval {
	return o.add(o.add(o.mul(n[1], v[1]), o.mul(n[0], v[0])), o.mul(n[2], v[2]))
}
func (o *meshRayIndexIEEEOps) det(e, w, n [3]meshRayIndexIEEEInterval) meshRayIndexIEEEInterval {
	yt := o.mul(o.sub(o.mul(e[2], w[0]), o.mul(w[2], e[0])), n[1])
	xt := o.mul(o.sub(o.mul(w[2], e[1]), o.mul(w[1], e[2])), n[0])
	zt := o.mul(o.sub(o.mul(w[1], e[0]), o.mul(e[1], w[0])), n[2])
	return o.add(o.add(yt, xt), zt)
}

// false means uncertain/visit, never hit. Geometry bounds alone never reject.
func meshRayIndexIEEEProvenMiss(r *meshRayIndexIEEERecord, q MeshRayIEEEQuery) bool {
	if r.flags != 0 || math.Float32bits(q.Control10) != 0 {
		return false
	}
	if q.Delta.X == 0 && q.Delta.Y == 0 && q.Delta.Z == 0 {
		return true
	}
	op := meshRayIndexIEEEOps{}
	n, a := r.normal, r.box
	origin := [3]meshRayIndexIEEEInterval{meshRayIndexIEEESingle(q.Origin.X), meshRayIndexIEEESingle(q.Origin.Y), meshRayIndexIEEESingle(q.Origin.Z)}
	delta := [3]meshRayIndexIEEEInterval{meshRayIndexIEEESingle(q.Delta.X), meshRayIndexIEEESingle(q.Delta.Y), meshRayIndexIEEESingle(q.Delta.Z)}
	denom := op.dot(n, delta)
	ds := op.square(denom)
	if op.bad {
		return false
	}
	if ds.hi <= 0 {
		return true
	}
	sign := float32(1)
	if denom.lo >= 0 {
	} else if denom.hi < 0 {
		sign = -1
	} else {
		return false
	}
	sgn := meshRayIndexIEEESingle(sign)
	var offset [3]meshRayIndexIEEEInterval
	for i := range offset {
		offset[i] = op.sub(a[i], origin[i])
	}
	numerator := op.mul(op.dot(n, offset), sgn)
	denominator := op.mul(sgn, denom)
	var scaled [3]meshRayIndexIEEEInterval
	for i := range scaled {
		scaled[i] = op.add(op.mul(origin[i], denominator), op.mul(delta[i], numerator))
	}
	// These operations precede segment/edge checks in the scalar LAB.
	normalScale := op.mul(op.add(op.add(op.square(n[0]), op.square(n[1])), op.square(n[2])), denominator)
	segment := meshRayIndexIEEEAbs(op.sub(op.mul(numerator, meshRayIndexIEEESingle(2)), denominator))
	if op.bad {
		return false
	}
	if denominator.hi < segment.lo {
		return true
	}
	var w, allEdges [3]meshRayIndexIEEEInterval
	for i := range w { // SUBSD of f32 operands then f32: same monotone projection.
		product := op.mul(a[i], denominator)
		w[i] = meshRayIndexIEEEInterval{op.scalar(float32(float64(scaled[i].lo) - float64(product.hi))), op.scalar(float32(float64(scaled[i].hi) - float64(product.lo)))}
		allEdges[i] = op.sub(a[i], a[i])
	}
	// ALL original edges must have finite prefixes, not just a later selected
	// witness: otherwise pruning could hide an earlier scalar numeric error.
	allDet := op.det(allEdges, w, n)
	allLen := op.add(op.add(op.square(allEdges[0]), op.square(allEdges[1])), op.square(allEdges[2]))
	op.mul(allLen, meshRayIndexIEEESingle(0))
	op.signedSquare(allDet)
	if op.bad {
		return false
	}
	// normalScale remains finite; Control+0 makes the final double term finite0.
	_ = normalScale
	for _, edge := range r.edges {
		d := op.det(edge, w, n)
		length := op.add(op.add(op.square(edge[0]), op.square(edge[1])), op.square(edge[2]))
		op.mul(length, meshRayIndexIEEESingle(0))
		sq := op.signedSquare(d)
		if op.bad {
			return false
		}
		if sq.hi < 0 {
			return true
		}
	}
	return false
}

// ScanIndexedMeshRayIEEELab preserves the exhaustive scanner's logical progress,
// complete candidate provenance, callbacks and first error. Non+0 Control and
// every uncertain/degenerate certificate execute the original scalar kernel.
// This is a shared portable LAB accelerator, not native BVH/World admission.
func ScanIndexedMeshRayIEEELab(x *MeshRayIndexIEEELab, q MeshRayIEEEQuery, visit func(MeshRayIEEEContact) bool) (MeshRayIEEEProgress, MeshRayIndexIEEEMetrics, error) {
	var p MeshRayIEEEProgress
	var m MeshRayIndexIEEEMetrics
	if x == nil || x.blob == nil || len(x.records) == 0 {
		return p, m, ErrMeshRayIEEEProfile
	}
	if visit == nil || q.TriangleBudget < 1 || q.TriangleBudget > MaxPhysicalTriangles {
		return p, m, ErrMeshRayIEEEProfile
	}
	for _, v := range [...]float32{q.Origin.X, q.Origin.Y, q.Origin.Z, q.Delta.X, q.Delta.Y, q.Delta.Z, q.Control10} {
		if !rayTriangleIEEEFinite(v) {
			return p, m, fmt.Errorf("%w: %w", ErrMeshRayIEEEProfile, ErrRayTriangleIEEENonFiniteInput)
		}
	}
	blob := x.blob
	count, err := blob.meshRayIEEETriangleCount()
	if err != nil {
		return p, m, fmt.Errorf("%w: %w", ErrMeshRayIEEEProfile, err)
	}
	p.TrianglesTotal = count
	for i := range x.records {
		r := &x.records[i]
		if p.TrianglesProcessed == q.TriangleBudget {
			return p, m, ErrMeshRayIEEEBudget
		}
		m.GroupsTested++
		if r.flags != 0 {
			m.GroupsAlwaysVisited++
		}
		if meshRayIndexIEEEProvenMiss(r, q) {
			n := int(r.count)
			left := q.TriangleBudget - p.TrianglesProcessed
			if n > left {
				n = left
			}
			p.TrianglesProcessed += n
			m.TrianglesCertifiedMiss += n
			if n < int(r.count) {
				return p, m, ErrMeshRayIEEEBudget
			}
			continue
		}
		for row := int(r.first); row < int(r.first)+int(r.count); row++ {
			if p.TrianglesProcessed == q.TriangleBudget {
				return p, m, ErrMeshRayIEEEBudget
			}
			ids, err := blob.Triangle(row)
			if err != nil {
				return p, m, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
			}
			var vertices [3]Vec3
			for j, id := range ids {
				vertices[j], err = blob.Vertex(int(id))
				if err != nil {
					return p, m, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
				}
			}
			normal, err := triangleNormalIEEEVertices(vertices)
			if err != nil {
				return p, m, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
			}
			m.LeafEvaluations++
			leaf, hit, err := IntersectRayTriangleIEEELab(RayTriangleIEEEInput{Origin: q.Origin, Delta: q.Delta, Vertices: vertices, Normal: normal.Normal, Control10: q.Control10})
			if err != nil {
				return p, m, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
			}
			p.TrianglesProcessed++
			if !hit {
				continue
			}
			archived, err := blob.ArchivedTriangle(row)
			if err != nil {
				return p, m, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
			}
			material, present, err := blob.Material(row)
			if err != nil {
				return p, m, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
			}
			p.HitsDelivered++
			if !visit(MeshRayIEEEContact{Triangle: row, ArchivedIndices: archived, MappedIndices: ids, MaterialRaw: material, MaterialPresent: present, NormalState: normal.State, Leaf: leaf}) {
				return p, m, ErrMeshRayIEEEStopped
			}
		}
	}
	p.Complete = true
	return p, m, nil
}
