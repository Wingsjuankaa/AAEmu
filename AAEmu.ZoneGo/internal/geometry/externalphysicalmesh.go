package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
)

var ErrExternalPhysicalMesh = errors.New("invalid or unsupported external physical mesh profile")

const externalPhysicalHeaderBytes = 32

// ExternalPhysicalMeshProvenance is copied by value. Chunk order is Mesh,
// Physical, Positions, Indices, Subsets. SHA values describe complete source
// chunks, not reconstructed CGF bytes or runtime surface objects.
type ExternalPhysicalMeshProvenance struct {
	SourceCGFSHA256 [32]byte
	SourceCGFBytes  uint32
	SourceHeader    CGFHeader
	Chunks          [5]CGFChunk
	ChunkSHA256     [5][32]byte
	Slot            CGFPhysicsSlot
}

// All layout offsets address the owned compact buffer, including NativeBlob.
// This is a private typed envelope, not a CGF or self-contained PhysicalBlob.
type ExternalPhysicalMeshLayout struct {
	NativeBlob, ExternalVertices, ExternalIndices, ExternalMaterials PhysicalSpan
	VertexMap, TriangleMap, TreeNodes, TreeTrailer                   PhysicalSpan
}

type ExternalPhysicalVertexView struct {
	ArchivedCount, CandidateBase, Base, Count uint32
	Compacted                                 bool
}
type ExternalPhysicalMeshCounts struct {
	Vertices, Triangles, ExternalTriangles uint32
}

// ExternalPhysicalMesh owns exactly one compact buffer and fixed descriptors.
// No CGF pointer, visual normals/UV/tangents or per-face graph is retained.
// It accepts archived local data only; Node selection/transform is not applied.
type ExternalPhysicalMesh struct {
	data       []byte
	provenance ExternalPhysicalMeshProvenance
	layout     ExternalPhysicalMeshLayout
	counts     ExternalPhysicalMeshCounts
	view       ExternalPhysicalVertexView
}

func externalMeshBad(reason string) error {
	return fmt.Errorf("%w: %s", ErrExternalPhysicalMesh, reason)
}

// ImportCGFExternalPhysicalMesh selects one explicit Mesh ID and slot. It does
// not select a Node, bypass a binder gate, or admit a collider/scene instance.
// Native prefix compaction is represented by a value view; archived bytes stay
// unchanged. Other flags/tree profiles fail explicitly.
func ImportCGFExternalPhysicalMesh(c *CGF, meshID int32, slot uint32) (*ExternalPhysicalMesh, error) {
	if c == nil || len(c.data) < 20 || len(c.data) > MaxCGFBytes || slot > 3 || c.header.FileType != 0xffff0000 {
		return nil, externalMeshBad("verified CGF, file type or slot")
	}
	var prov ExternalPhysicalMeshProvenance
	prov.SourceCGFSHA256 = c.inputSHA
	prov.SourceCGFBytes = uint32(len(c.data))
	prov.SourceHeader = c.header
	find := func(id int32, kind uint32) (CGFChunk, []byte, error) {
		if id <= 0 {
			return CGFChunk{}, nil, externalMeshBad("positive referenced chunk ID")
		}
		ch, e := cgfBindingFind(c, id)
		if e != nil {
			return CGFChunk{}, nil, e
		}
		b, e := cgfBindingChunk(c, ch, kind, 0x800)
		return ch, b, e
	}
	meshch, mesh, e := find(meshID, 0xcccc0000)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, e)
	}
	if len(mesh) != 276 || binary.LittleEndian.Uint32(mesh[16:]) != 0 {
		return nil, externalMeshBad("Mesh800 size or flags")
	}
	nv, ni := binary.LittleEndian.Uint32(mesh[24:]), binary.LittleEndian.Uint32(mesh[28:])
	if nv == 0 || nv > MaxPhysicalVertices || ni == 0 || ni%3 != 0 || uint64(ni) > uint64(MaxPhysicalTriangles)*3 {
		return nil, externalMeshBad("CMesh count budget or triangle alignment")
	}
	extNT := ni / 3
	stream := func(selector, count, elem uint32) (CGFChunk, []byte, error) {
		id := int32(binary.LittleEndian.Uint32(mesh[0x2c+4*selector:]))
		ch, b, err := find(id, 0xcccc0016)
		if err != nil {
			return ch, nil, err
		}
		if len(b) < 40 || binary.LittleEndian.Uint32(b[20:]) != selector || binary.LittleEndian.Uint32(b[24:]) != count || binary.LittleEndian.Uint32(b[28:]) != elem || uint64(len(b)) != 40+uint64(count)*uint64(elem) {
			return ch, nil, externalMeshBad("DataStream selector, count, stride or exact size")
		}
		return ch, b[40:], nil
	}
	vch, vertices, e := stream(0, nv, 12)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, e)
	}
	ich, indices, e := stream(5, ni, 2)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, e)
	}
	for at := 0; at < len(vertices); at += 4 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(vertices[at:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, externalMeshBad("nonfinite external vertex")
		}
	}
	for at := 0; at < len(indices); at += 2 {
		if uint32(binary.LittleEndian.Uint16(indices[at:])) >= nv {
			return nil, externalMeshBad("external index range")
		}
	}
	sch, sub, e := find(int32(binary.LittleEndian.Uint32(mesh[0x24:])), 0xcccc0017)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, e)
	}
	if len(sub) < 32 || binary.LittleEndian.Uint32(sub[16:]) != 0 {
		return nil, externalMeshBad("Subsets800 size or flags")
	}
	ns := binary.LittleEndian.Uint32(sub[20:])
	if ns == 0 || ns > 10000 || uint64(len(sub)) != 32+uint64(ns)*36 {
		return nil, externalMeshBad("subset count or size")
	}
	pID := int32(binary.LittleEndian.Uint32(mesh[0x6c+4*slot:]))
	pch, praw, e := find(pID, 0xcccc0018)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, e)
	}
	if len(praw) < 40 || uint64(binary.LittleEndian.Uint32(praw[16:])) != uint64(len(praw)-40) {
		return nil, externalMeshBad("physical header or exact dataSize")
	}
	blob := praw[40:]
	if len(blob) < 90 || len(blob) > MaxPhysicalBlobBytes || binary.LittleEndian.Uint32(blob) != 1 || binary.LittleEndian.Uint32(blob[68:]) != uint32(PhysicalTriMesh) || binary.LittleEndian.Uint32(blob[72:]) != nv || binary.LittleEndian.Uint32(blob[84:]) != 0x20 {
		return nil, externalMeshBad("external CTriMesh envelope, vertex count or flags20 profile")
	}
	nt := binary.LittleEndian.Uint32(blob[76:])
	if nt == 0 || nt > MaxPhysicalTriangles {
		return nil, externalMeshBad("physical triangle budget")
	}
	r := physicalCursor{data: blob, at: 88}
	if r.octet() != 1 {
		return nil, externalMeshBad("observed vertex map byte1 required")
	}
	vmap := r.span(uint64(nv) * 2)
	if r.octet() != 1 {
		return nil, externalMeshBad("observed external selector byte1 required")
	}
	tmap := r.span(uint64(nt) * 2)
	r.span(16)
	if int32(r.word()) != 0 {
		return nil, externalMeshBad("mode0 required")
	}
	r.span(32)
	if r.word() != 0 {
		return nil, externalMeshBad("COBB tree kind0 required")
	}
	nn := r.word()
	if r.err != nil {
		return nil, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, r.err)
	}
	if nn == 0 || nn > MaxPhysicalTreeNodes {
		return nil, externalMeshBad("tree node budget")
	}
	nodes := r.span(uint64(nn) * 72)
	trailer := r.span(16)
	if r.err != nil {
		return nil, fmt.Errorf("%w: %w", ErrExternalPhysicalMesh, r.err)
	}
	if r.at != uint64(len(blob)) {
		return nil, externalMeshBad("physical exact EOF")
	}
	for i := uint32(0); i < nv; i++ {
		if uint32(binary.LittleEndian.Uint16(blob[vmap.Offset+2*i:])) >= nv {
			return nil, externalMeshBad("vertex map range")
		}
	}
	base := nv
	for i := uint32(0); i < nt; i++ {
		t := uint32(binary.LittleEndian.Uint16(blob[tmap.Offset+2*i:]))
		if t >= extNT {
			return nil, externalMeshBad("external triangle map range")
		}
		for k := uint32(0); k < 3; k++ {
			a := uint32(binary.LittleEndian.Uint16(indices[(3*t+k)*2:]))
			mapped := uint32(binary.LittleEndian.Uint16(blob[vmap.Offset+2*a:]))
			if mapped < base {
				base = mapped
			}
			again := uint32(binary.LittleEndian.Uint16(blob[vmap.Offset+2*mapped:]))
			if again < base {
				base = again
			}
		}
	}
	view := ExternalPhysicalVertexView{ArchivedCount: nv, CandidateBase: base, Count: nv}
	if uint64(nv) < 4*uint64(base) {
		view.Compacted = true
		view.Base = base
		view.Count = nv - base
	}
	for i := uint32(0); i < nn; i++ {
		o := nodes.Offset + 72*i
		first := int32(binary.LittleEndian.Uint32(blob[o+64:]))
		n := int32(binary.LittleEndian.Uint32(blob[o+68:]))
		if n > 0 && (first < 0 || uint64(uint32(first))+uint64(uint32(n)) > uint64(nt)) {
			return nil, externalMeshBad("positive COBB triangle range")
		}
	}
	total := uint64(externalPhysicalHeaderBytes) + uint64(len(blob)) + uint64(len(vertices)) + uint64(len(indices)) + uint64(extNT)
	if total > MaxCGFBytes {
		return nil, externalMeshBad("compact aggregate byte budget")
	}
	// Validate all subset ranges before allocating. Material128 is a temporary
	// sentinel: the explicit MatID0..127 profile makes gaps/overlaps detectable.
	for i := uint32(0); i < ns; i++ {
		s := sub[32+36*i:]
		first, nidx, fv, nvert, mat := binary.LittleEndian.Uint32(s), binary.LittleEndian.Uint32(s[4:]), binary.LittleEndian.Uint32(s[8:]), binary.LittleEndian.Uint32(s[12:]), binary.LittleEndian.Uint32(s[16:])
		if first%3 != 0 || nidx%3 != 0 || uint64(first)+uint64(nidx) > uint64(ni) || uint64(fv)+uint64(nvert) > uint64(nv) || mat > 127 {
			return nil, externalMeshBad("subset aligned range or MatID0..127")
		}
	}
	data := make([]byte, int(total))
	copy(data, "AA10EXT\x00")
	binary.LittleEndian.PutUint32(data[8:], 1)
	binary.LittleEndian.PutUint32(data[12:], nv)
	binary.LittleEndian.PutUint32(data[16:], nt)
	binary.LittleEndian.PutUint32(data[20:], extNT)
	binary.LittleEndian.PutUint32(data[24:], uint32(len(blob)))
	binary.LittleEndian.PutUint32(data[28:], slot)
	out := &ExternalPhysicalMesh{data: data, provenance: prov, counts: ExternalPhysicalMeshCounts{view.Count, nt, extNT}, view: view}
	at := uint32(32)
	retain := func(b []byte) PhysicalSpan {
		s := PhysicalSpan{at, uint32(len(b))}
		copy(data[at:], b)
		at += s.Size
		return s
	}
	out.layout.NativeBlob = retain(blob)
	out.layout.ExternalVertices = retain(vertices)
	out.layout.ExternalIndices = retain(indices)
	out.layout.ExternalMaterials = PhysicalSpan{at, extNT}
	materials := data[at:]
	for i := range materials {
		materials[i] = 128
	}
	for i := uint32(0); i < ns; i++ {
		s := sub[32+36*i:]
		first, nidx := binary.LittleEndian.Uint32(s)/3, binary.LittleEndian.Uint32(s[4:])/3
		for j := first; j < first+nidx; j++ {
			if materials[j] != 128 {
				return nil, externalMeshBad("overlapping material subsets")
			}
			materials[j] = byte(binary.LittleEndian.Uint32(s[16:]))
		}
	}
	for _, v := range materials {
		if v == 128 {
			return nil, externalMeshBad("uncovered external triangle material")
		}
	}
	rebase := func(s PhysicalSpan) PhysicalSpan { s.Offset += 32; return s }
	out.layout.VertexMap = rebase(vmap)
	out.layout.TriangleMap = rebase(tmap)
	out.layout.TreeNodes = rebase(nodes)
	out.layout.TreeTrailer = rebase(trailer)
	out.provenance.Chunks = [5]CGFChunk{meshch, pch, vch, ich, sch}
	for i, ch := range out.provenance.Chunks {
		out.provenance.ChunkSHA256[i] = sha256.Sum256(c.data[ch.Offset : ch.Offset+ch.Size])
	}
	out.provenance.Slot = CGFPhysicsSlot{Slot: slot, RegistrationType: 0x1000 + slot, ArchivedChunkID: pID, Present: true, SourceChunk: pch, Stream: PhysicalSpan{pch.Offset + 40, uint32(len(blob))}}
	copy(out.provenance.Slot.Header40Raw[:], praw[:40])
	return out, nil
}

func (m *ExternalPhysicalMesh) valid() bool {
	return m != nil && len(m.data) >= 32 && string(m.data[:8]) == "AA10EXT\x00"
}
func (m *ExternalPhysicalMesh) Provenance() ExternalPhysicalMeshProvenance {
	if !m.valid() {
		return ExternalPhysicalMeshProvenance{}
	}
	return m.provenance
}
func (m *ExternalPhysicalMesh) Layout() ExternalPhysicalMeshLayout {
	if !m.valid() {
		return ExternalPhysicalMeshLayout{}
	}
	return m.layout
}
func (m *ExternalPhysicalMesh) Counts() ExternalPhysicalMeshCounts {
	if !m.valid() {
		return ExternalPhysicalMeshCounts{}
	}
	return m.counts
}
func (m *ExternalPhysicalMesh) InputBytes() int {
	if m == nil {
		return 0
	}
	return len(m.data)
}
func (m *ExternalPhysicalMesh) IndexBytes() int { return 0 }
func (m *ExternalPhysicalMesh) CompactSHA256() string {
	if !m.valid() {
		return ""
	}
	h := sha256.Sum256(m.data)
	return hex.EncodeToString(h[:])
}
func (m *ExternalPhysicalMesh) VertexView() ExternalPhysicalVertexView {
	if !m.valid() {
		return ExternalPhysicalVertexView{}
	}
	return m.view
}
func (m *ExternalPhysicalMesh) VertexBits(row int) ([3]uint32, error) {
	var v [3]uint32
	if !m.valid() || row < 0 || uint64(row) >= uint64(m.counts.Vertices) {
		return v, ErrExternalPhysicalMesh
	}
	o := m.layout.ExternalVertices.Offset + (uint32(row)+m.view.Base)*12
	for k := range v {
		v[k] = binary.LittleEndian.Uint32(m.data[o+uint32(k)*4:])
	}
	return v, nil
}
func (m *ExternalPhysicalMesh) Vertex(row int) (Vec3, error) {
	v, e := m.VertexBits(row)
	if e != nil {
		return Vec3{}, e
	}
	return Vec3{math.Float32frombits(v[0]), math.Float32frombits(v[1]), math.Float32frombits(v[2])}, nil
}
func (m *ExternalPhysicalMesh) ExternalTriangle(row int) (uint16, error) {
	if !m.valid() || row < 0 || uint64(row) >= uint64(m.counts.Triangles) {
		return 0, ErrExternalPhysicalMesh
	}
	return binary.LittleEndian.Uint16(m.data[m.layout.TriangleMap.Offset+uint32(row)*2:]), nil
}

// ArchivedTriangle is the selected external triangle before the vertex map.
func (m *ExternalPhysicalMesh) ArchivedTriangle(row int) ([3]uint16, error) {
	var a [3]uint16
	t, e := m.ExternalTriangle(row)
	if e != nil {
		return a, e
	}
	o := m.layout.ExternalIndices.Offset + uint32(t)*6
	for k := range a {
		a[k] = binary.LittleEndian.Uint16(m.data[o+uint32(k)*2:])
	}
	return a, nil
}
func (m *ExternalPhysicalMesh) Triangle(row int) ([3]uint32, error) {
	var v [3]uint32
	a, e := m.ArchivedTriangle(row)
	if e != nil {
		return v, e
	}
	for k, x := range a {
		v[k] = uint32(binary.LittleEndian.Uint16(m.data[m.layout.VertexMap.Offset+uint32(x)*2:])) - m.view.Base
	}
	return v, nil
}
func (m *ExternalPhysicalMesh) Material(row int) (byte, bool, error) {
	t, e := m.ExternalTriangle(row)
	if e != nil {
		return 0, false, e
	}
	return m.data[m.layout.ExternalMaterials.Offset+uint32(t)], true, nil
}

// ReadCompactAt copies bytes without mutable aliases or shared cursor state.
func (m *ExternalPhysicalMesh) ReadCompactAt(dst []byte, off int64) (int, error) {
	if !m.valid() || off < 0 {
		return 0, ErrExternalPhysicalMesh
	}
	if uint64(off) > uint64(len(m.data)) {
		return 0, io.EOF
	}
	n := copy(dst, m.data[int(off):])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
func (m *ExternalPhysicalMesh) ReadNativeBlobAt(dst []byte, off int64) (int, error) {
	if !m.valid() || off < 0 {
		return 0, ErrExternalPhysicalMesh
	}
	s := m.layout.NativeBlob
	if uint64(off) > uint64(s.Size) {
		return 0, io.EOF
	}
	n := copy(dst, m.data[int64(s.Offset)+off:uint64(s.Offset)+uint64(s.Size)])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}

// ArchivedVertexBits preserves pre-compaction XYZ. Effective Triangle indices
// must be paired with VertexBits, not this explicitly archived accessor.
func (m *ExternalPhysicalMesh) ArchivedVertexBits(row int) ([3]uint32, error) {
	var v [3]uint32
	if !m.valid() || row < 0 || uint64(row) >= uint64(m.view.ArchivedCount) {
		return v, ErrExternalPhysicalMesh
	}
	o := m.layout.ExternalVertices.Offset + uint32(row)*12
	for k := range v {
		v[k] = binary.LittleEndian.Uint32(m.data[o+uint32(k)*4:])
	}
	return v, nil
}
func (m *ExternalPhysicalMesh) ArchivedVertexMap(row int) (uint16, error) {
	if !m.valid() || row < 0 || uint64(row) >= uint64(m.view.ArchivedCount) {
		return 0, ErrExternalPhysicalMesh
	}
	return binary.LittleEndian.Uint16(m.data[m.layout.VertexMap.Offset+uint32(row)*2:]), nil
}

// NativeVertexMap exposes the compacted tail minus Base. Unused entries can be
// negative; callers must never apply this map again to effective Triangle indices.
func (m *ExternalPhysicalMesh) NativeVertexMap(row int) (int32, error) {
	if !m.valid() || row < 0 || uint64(row) >= uint64(m.view.Count) {
		return 0, ErrExternalPhysicalMesh
	}
	v := binary.LittleEndian.Uint16(m.data[m.layout.VertexMap.Offset+(uint32(row)+m.view.Base)*2:])
	return int32(v) - int32(m.view.Base), nil
}
