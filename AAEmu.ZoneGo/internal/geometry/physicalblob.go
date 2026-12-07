package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

// These are portable laboratory budgets, not limits attributed to CryPhysics.
const (
	MaxPhysicalBlobBytes = 64 * 1024 * 1024
	MaxPhysicalVertices  = 1_000_000
	MaxPhysicalTriangles = 1_000_000
	MaxPhysicalTreeNodes = 500_000
)

var ErrPhysicalBlob = errors.New("invalid physical geometry stream")
var ErrPhysicalBlobProfile = errors.New("unsupported physical geometry stream profile")

type PhysicalKind uint32

const (
	PhysicalBox     PhysicalKind = 0
	PhysicalTriMesh PhysicalKind = 1
)

func (k PhysicalKind) String() string {
	switch k {
	case PhysicalBox:
		return "CBoxGeom"
	case PhysicalTriMesh:
		return "CTriMesh"
	case PhysicalSphere:
		return "CSphereGeom"
	case PhysicalCylinder:
		return "CCylinderGeom"
	default:
		return "UNKNOWN"
	}
}

// PhysicalSpan identifies bytes in the private verified stream, not a world or
// CGF object. Accessors copy values/bytes and never return the backing slice.
type PhysicalSpan struct{ Offset, Size uint32 }
type PhysicalBlobLayout struct {
	Metadata, KindWord                                PhysicalSpan
	Box, SingleTreeBox, SingleTreeWord                PhysicalSpan
	VertexMap, Vertices, Indices, Materials           PhysicalSpan
	Skipped16, ParameterPairs, TreeNodes, TreeTrailer PhysicalSpan
}

// PhysicalAABBLayout is a detached view of the observed CAABBTree tag -1
// variant. It is derived from validated trailer/count metadata, not retained
// in each blob. Layout.TreeNodes remains exclusive to 72-byte COBBTree nodes.
type PhysicalAABBLayout struct{ Header, Nodes, Frame, Trailer PhysicalSpan }
type PhysicalMeshHeader struct {
	VertexCount, TriangleCount                            uint32
	FieldA8Raw, FlagsRaw                                  uint32
	HasVertexMapRaw, ExternalSelectorRaw, HasMaterialsRaw byte
	ModeRaw, TreeKindRaw                                  int32
	TreeNodeCount                                         uint32
}

// PhysicalBlob owns one verified buffer and fixed-size offsets only. It decodes
// archived input data; it does not implement geometry queries or native derived
// normals/topology. A shared instance has no mutable read caches.
type PhysicalBlob struct {
	data     []byte
	inputSHA [sha256.Size]byte
	kind     PhysicalKind
	layout   PhysicalBlobLayout
	mesh     PhysicalMeshHeader
}

func LoadPhysicalBlob(path, expectedSHA string) (*PhysicalBlob, error) {
	b, err := asset.Read(path, expectedSHA, MaxPhysicalBlobBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPhysicalBlob, err)
	}
	return parsePhysicalBlobOwned(b)
}

type physicalCursor struct {
	data []byte
	at   uint64
	err  error
}

func (r *physicalCursor) span(n uint64) PhysicalSpan {
	if r.err != nil {
		return PhysicalSpan{}
	}
	if r.at > uint64(len(r.data)) || n > uint64(len(r.data))-r.at {
		r.err = fmt.Errorf("%w: truncated stream at %d, need %d", ErrPhysicalBlob, r.at, n)
		return PhysicalSpan{}
	}
	s := PhysicalSpan{uint32(r.at), uint32(n)}
	r.at += n
	return s
}
func (r *physicalCursor) word() uint32 {
	s := r.span(4)
	if r.err != nil {
		return 0
	}
	return binary.LittleEndian.Uint32(r.data[s.Offset:])
}
func (r *physicalCursor) octet() byte {
	s := r.span(1)
	if r.err != nil {
		return 0
	}
	return r.data[s.Offset]
}
func physicalBad(reason string) error { return fmt.Errorf("%w: %s", ErrPhysicalBlob, reason) }
func physicalUnsupported(reason string) error {
	return fmt.Errorf("%w: %w: %s", ErrPhysicalBlob, ErrPhysicalBlobProfile, reason)
}

// parsePhysicalBlobOwned takes exclusive ownership. The public file loader
// prevents an external mutable alias from surviving verification.
func parsePhysicalBlobOwned(b []byte) (*PhysicalBlob, error) {
	return parsePhysicalBlobProfileOwned(b, false)
}

// The explicit voxel profile shares layout/range validation, never a rewritten
// flags word. The original reader keeps its exact kind0/1 and flags20/40 gates.
func parsePhysicalBlobProfileOwned(b []byte, voxelArchive bool) (*PhysicalBlob, error) {
	if len(b) < 72 || len(b) > MaxPhysicalBlobBytes {
		return nil, physicalBad("byte budget or envelope")
	}
	r := physicalCursor{data: b}
	if r.word() != 1 {
		return nil, physicalUnsupported("outer marker must be 1")
	}
	p := PhysicalBlob{data: b}
	p.layout.Metadata = r.span(64)
	p.layout.KindWord = PhysicalSpan{uint32(r.at), 4}
	p.kind = PhysicalKind(r.word())
	if voxelArchive && p.kind != PhysicalTriMesh {
		return nil, physicalUnsupported("voxel archive requires CTriMesh")
	}
	switch p.kind {
	case PhysicalBox:
		p.layout.Box = r.span(64)
		p.layout.SingleTreeBox = r.span(64)
		p.layout.SingleTreeWord = r.span(4)
	case PhysicalTriMesh:
		p.mesh.VertexCount = r.word()
		p.mesh.TriangleCount = r.word()
		p.mesh.FieldA8Raw = r.word()
		p.mesh.FlagsRaw = r.word()
		if r.err != nil {
			return nil, r.err
		}
		nv, nt := p.mesh.VertexCount, p.mesh.TriangleCount
		if nv == 0 || nv > MaxPhysicalVertices || nt == 0 || nt > MaxPhysicalTriangles {
			return nil, physicalBad("vertex or triangle count budget")
		}
		if voxelArchive {
			if p.mesh.FlagsRaw != PhysicalVoxelArchivedMeshFlags {
				return nil, physicalUnsupported("voxel archive requires exact flags0x100040")
			}
		} else if p.mesh.FlagsRaw != 0x20 && p.mesh.FlagsRaw != 0x40 {
			return nil, physicalUnsupported("CTriMesh flags must be exactly 0x20 or 0x40")
		}
		p.mesh.HasVertexMapRaw = r.octet()
		if r.err != nil {
			return nil, r.err
		}
		if p.mesh.HasVertexMapRaw != 0 {
			if voxelArchive {
				return nil, physicalUnsupported("voxel archive requires map0")
			}
			p.layout.VertexMap = r.span(uint64(nv) * 2)
		}
		p.mesh.ExternalSelectorRaw = r.octet()
		if r.err != nil {
			return nil, r.err
		}
		if p.mesh.ExternalSelectorRaw != 0 {
			return nil, physicalUnsupported("external triangle streams")
		}
		p.layout.Vertices = r.span(uint64(nv) * 12)
		p.layout.Indices = r.span(uint64(nt) * 6)
		p.mesh.HasMaterialsRaw = r.octet()
		if r.err != nil {
			return nil, r.err
		}
		if voxelArchive && p.mesh.HasMaterialsRaw != 1 {
			return nil, physicalUnsupported("voxel archive requires materials1")
		}
		if p.mesh.HasMaterialsRaw != 0 {
			p.layout.Materials = r.span(uint64(nt))
		}
		p.layout.Skipped16 = r.span(16)
		p.mesh.ModeRaw = int32(r.word())
		if r.err != nil {
			return nil, r.err
		}
		if p.mesh.ModeRaw != 0 {
			return nil, physicalUnsupported("generated tree mode")
		}
		p.layout.ParameterPairs = r.span(32)
		p.mesh.TreeKindRaw = int32(r.word())
		if r.err != nil {
			return nil, r.err
		}
		if p.mesh.TreeKindRaw != 0 && p.mesh.TreeKindRaw != 1 {
			return nil, physicalUnsupported("only COBBTree or raw-node CAABBTree in CTriMesh profile")
		}
		if voxelArchive && p.mesh.TreeKindRaw != 1 {
			return nil, physicalUnsupported("voxel archive requires raw CAABBTree1/tag-1")
		}
		if p.mesh.TreeKindRaw == 1 {
			tag := int32(r.word())
			if r.err != nil {
				return nil, r.err
			}
			if tag != -1 {
				return nil, physicalUnsupported("CAABBTree requires observed raw-node encoding tag -1")
			}
		}
		p.mesh.TreeNodeCount = r.word()
		if r.err != nil {
			return nil, r.err
		}
		if p.mesh.TreeNodeCount == 0 || p.mesh.TreeNodeCount > MaxPhysicalTreeNodes {
			return nil, physicalBad("tree node count budget")
		}
		var aabbNodes PhysicalSpan
		if p.mesh.TreeKindRaw == 0 {
			p.layout.TreeNodes = r.span(uint64(p.mesh.TreeNodeCount) * 72)
		} else {
			aabbNodes = r.span(uint64(p.mesh.TreeNodeCount) * 12)
			r.span(60) // original tree+20 vector12, tree+2c vector12, tree+38 matrix36
		}
		p.layout.TreeTrailer = r.span(16)
		if r.err != nil {
			return nil, r.err
		}
		// Validate references in the retained u16 arrays, without expanding/remapping
		// them into another resident array. Duplicate map entries are valid.
		if p.mesh.HasVertexMapRaw != 0 {
			for i := uint32(0); i < nv; i++ {
				if uint32(p.u16(p.layout.VertexMap.Offset+i*2)) >= nv {
					return nil, physicalBad("vertex map range")
				}
			}
		}
		for i := uint32(0); i < nt*3; i++ {
			if uint32(p.u16(p.layout.Indices.Offset+i*2)) >= nv {
				return nil, physicalBad("triangle index range")
			}
		}
		// Only positive counts are interpreted as the ranges consumed by native
		// Load. Other node bytes/counts remain raw. No coverage/partition, leaf
		// density, node-count/triangle-count ratio, or traversal rule is invented.
		for i := uint32(0); i < p.mesh.TreeNodeCount; i++ {
			if p.mesh.TreeKindRaw == 1 {
				off := aabbNodes.Offset + i*12
				first, count := p.u32(off), p.data[off+10]
				if count > 0 && uint64(first)+uint64(count) > uint64(nt) {
					return nil, physicalBad("positive CAABBTree triangle range")
				}
				continue
			}
			off := p.layout.TreeNodes.Offset + i*72
			first := int32(p.u32(off + 64))
			count := int32(p.u32(off + 68))
			if count > 0 && (first < 0 || uint64(uint32(first))+uint64(uint32(count)) > uint64(nt)) {
				return nil, physicalBad("positive tree triangle range")
			}
		}
	default:
		return nil, physicalUnsupported(fmt.Sprintf("geometry kind %d", p.kind))
	}
	if r.err != nil {
		return nil, r.err
	}
	if r.at != uint64(len(b)) {
		return nil, physicalBad("trailing bytes outside exact stream profile")
	}
	p.inputSHA = sha256.Sum256(b)
	return &p, nil
}
func (p *PhysicalBlob) u16(off uint32) uint16      { return binary.LittleEndian.Uint16(p.data[off:]) }
func (p *PhysicalBlob) u32(off uint32) uint32      { return binary.LittleEndian.Uint32(p.data[off:]) }
func (p *PhysicalBlob) Kind() PhysicalKind         { return p.kind }
func (p *PhysicalBlob) Layout() PhysicalBlobLayout { return p.layout }
func (p *PhysicalBlob) MeshHeader() (PhysicalMeshHeader, error) {
	if p.kind != PhysicalTriMesh {
		return PhysicalMeshHeader{}, ErrPhysicalBlob
	}
	return p.mesh, nil
}
func (p *PhysicalBlob) InputBytes() int     { return len(p.data) }
func (p *PhysicalBlob) InputSHA256() string { return hex.EncodeToString(p.inputSHA[:]) }

// IndexBytes is zero: fixed offsets live in the object, without per-element indexes.
func (p *PhysicalBlob) IndexBytes() int { return 0 }
func (p *PhysicalBlob) Metadata64() [64]byte {
	var v [64]byte
	copy(v[:], p.data[p.layout.Metadata.Offset:])
	return v
}
func (p *PhysicalBlob) Box64() ([64]byte, error) {
	var v [64]byte
	if p.kind != PhysicalBox {
		return v, ErrPhysicalBlob
	}
	copy(v[:], p.data[p.layout.Box.Offset:])
	return v, nil
}
func (p *PhysicalBlob) SingleBoxTree() ([64]byte, int32, error) {
	var v [64]byte
	if p.kind != PhysicalBox {
		return v, 0, ErrPhysicalBlob
	}
	copy(v[:], p.data[p.layout.SingleTreeBox.Offset:])
	return v, int32(p.u32(p.layout.SingleTreeWord.Offset)), nil
}
func (p *PhysicalBlob) HasVertexMap() bool {
	return p.kind == PhysicalTriMesh && p.mesh.HasVertexMapRaw != 0
}
func (p *PhysicalBlob) HasMaterials() bool {
	return p.kind == PhysicalTriMesh && p.mesh.HasMaterialsRaw != 0
}
func (p *PhysicalBlob) VertexMap(row int) (uint16, bool, error) {
	if p.kind != PhysicalTriMesh || row < 0 || uint64(row) >= uint64(p.mesh.VertexCount) {
		return 0, false, ErrPhysicalBlob
	}
	if !p.HasVertexMap() {
		return 0, false, nil
	}
	return p.u16(p.layout.VertexMap.Offset + uint32(row)*2), true, nil
}
func (p *PhysicalBlob) VertexBits(row int) ([3]uint32, error) {
	var v [3]uint32
	if p.kind != PhysicalTriMesh || row < 0 || uint64(row) >= uint64(p.mesh.VertexCount) {
		return v, ErrPhysicalBlob
	}
	o := p.layout.Vertices.Offset + uint32(row)*12
	for i := range v {
		v[i] = p.u32(o + uint32(i)*4)
	}
	return v, nil
}
func (p *PhysicalBlob) Vertex(row int) (Vec3, error) {
	v, e := p.VertexBits(row)
	if e != nil {
		return Vec3{}, e
	}
	return Vec3{math.Float32frombits(v[0]), math.Float32frombits(v[1]), math.Float32frombits(v[2])}, nil
}
func (p *PhysicalBlob) ArchivedTriangle(row int) ([3]uint16, error) {
	var v [3]uint16
	if p.kind != PhysicalTriMesh || row < 0 || uint64(row) >= uint64(p.mesh.TriangleCount) {
		return v, ErrPhysicalBlob
	}
	o := p.layout.Indices.Offset + uint32(row)*6
	for i := range v {
		v[i] = p.u16(o + uint32(i)*2)
	}
	return v, nil
}

// Triangle applies the archived vertex map on access, preserving face order.
func (p *PhysicalBlob) Triangle(row int) ([3]uint32, error) {
	var v [3]uint32
	a, e := p.ArchivedTriangle(row)
	if e != nil {
		return v, e
	}
	for i := range v {
		v[i] = uint32(a[i])
		if p.HasVertexMap() {
			v[i] = uint32(p.u16(p.layout.VertexMap.Offset + uint32(a[i])*2))
		}
	}
	return v, nil
}
func (p *PhysicalBlob) Material(row int) (byte, bool, error) {
	if p.kind != PhysicalTriMesh || row < 0 || uint64(row) >= uint64(p.mesh.TriangleCount) {
		return 0, false, ErrPhysicalBlob
	}
	if !p.HasMaterials() {
		return 0, false, nil
	}
	return p.data[p.layout.Materials.Offset+uint32(row)], true, nil
}
func (p *PhysicalBlob) Skipped16() ([16]byte, error) {
	var v [16]byte
	if p.kind != PhysicalTriMesh {
		return v, ErrPhysicalBlob
	}
	copy(v[:], p.data[p.layout.Skipped16.Offset:])
	return v, nil
}
func (p *PhysicalBlob) ParameterPairs() ([8]uint32, error) {
	var v [8]uint32
	if p.kind != PhysicalTriMesh {
		return v, ErrPhysicalBlob
	}
	for i := range v {
		v[i] = p.u32(p.layout.ParameterPairs.Offset + uint32(i)*4)
	}
	return v, nil
}
func (p *PhysicalBlob) TreeNode(row int) ([72]byte, error) {
	var v [72]byte
	if p.kind != PhysicalTriMesh || p.mesh.TreeKindRaw != 0 || row < 0 || uint64(row) >= uint64(p.mesh.TreeNodeCount) {
		return v, ErrPhysicalBlob
	}
	copy(v[:], p.data[p.layout.TreeNodes.Offset+uint32(row)*72:])
	return v, nil
}

// AABBLayout only describes the raw-node tag -1 variant already validated by
// the loader. Trailer.Offset follows exactly nodes12*N and frame60. Deriving
// these spans preserves the blob's existing fixed descriptor size.
func (p *PhysicalBlob) AABBLayout() (PhysicalAABBLayout, error) {
	if p == nil || p.kind != PhysicalTriMesh || p.mesh.TreeKindRaw != 1 {
		return PhysicalAABBLayout{}, ErrPhysicalBlob
	}
	n := p.mesh.TreeNodeCount * 12
	frame := PhysicalSpan{p.layout.TreeTrailer.Offset - 60, 60}
	nodes := PhysicalSpan{frame.Offset - n, n}
	return PhysicalAABBLayout{Header: PhysicalSpan{nodes.Offset - 8, 8}, Nodes: nodes, Frame: frame, Trailer: p.layout.TreeTrailer}, nil
}
func (p *PhysicalBlob) AABBEncodingTag() (int32, error) {
	l, e := p.AABBLayout()
	if e != nil {
		return 0, e
	}
	return int32(p.u32(l.Header.Offset)), nil
}
func (p *PhysicalBlob) AABBNodeRaw(row int) ([12]byte, error) {
	var v [12]byte
	l, e := p.AABBLayout()
	if e != nil {
		return v, e
	}
	if row < 0 || uint64(row) >= uint64(p.mesh.TreeNodeCount) {
		return v, ErrPhysicalBlob
	}
	copy(v[:], p.data[l.Nodes.Offset+uint32(row)*12:])
	return v, nil
}

// The native Load uses first-word + count-byte10 when count is nonzero.
// With zero count the first word is preserved without assigning leaf semantics.
func (p *PhysicalBlob) AABBNodeRange(row int) (uint32, uint8, error) {
	v, e := p.AABBNodeRaw(row)
	if e != nil {
		return 0, 0, e
	}
	return binary.LittleEndian.Uint32(v[:]), v[10], nil
}
func (p *PhysicalBlob) AABBFrame60() ([60]byte, error) {
	var v [60]byte
	l, e := p.AABBLayout()
	if e != nil {
		return v, e
	}
	copy(v[:], p.data[l.Frame.Offset:])
	return v, nil
}
func (p *PhysicalBlob) TreeNodeRange(row int) (int32, int32, error) {
	v, e := p.TreeNode(row)
	if e != nil {
		return 0, 0, e
	}
	return int32(binary.LittleEndian.Uint32(v[64:])), int32(binary.LittleEndian.Uint32(v[68:])), nil
}
func (p *PhysicalBlob) TreeTrailer() ([16]byte, error) {
	var v [16]byte
	if p.kind != PhysicalTriMesh {
		return v, ErrPhysicalBlob
	}
	copy(v[:], p.data[p.layout.TreeTrailer.Offset:])
	return v, nil
}
func (p *PhysicalBlob) SpanSHA256(s PhysicalSpan) (string, error) {
	if uint64(s.Offset)+uint64(s.Size) > uint64(len(p.data)) {
		return "", ErrPhysicalBlob
	}
	h := sha256.Sum256(p.data[int(s.Offset):int(uint64(s.Offset)+uint64(s.Size))])
	return hex.EncodeToString(h[:]), nil
}
func (p *PhysicalBlob) MappedIndicesSHA256() (string, error) {
	if p.kind != PhysicalTriMesh {
		return "", ErrPhysicalBlob
	}
	h := sha256.New()
	var v [12]byte
	for i := uint32(0); i < p.mesh.TriangleCount; i++ {
		t, _ := p.Triangle(int(i))
		for j := range t {
			binary.LittleEndian.PutUint32(v[j*4:], t[j])
		}
		h.Write(v[:])
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ReadAt copies stream bytes into caller-owned memory and never advances state.
func (p *PhysicalBlob) ReadAt(dst []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, ErrPhysicalBlob
	}
	if uint64(offset) > uint64(len(p.data)) {
		return 0, io.EOF
	}
	n := copy(dst, p.data[int(offset):])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
