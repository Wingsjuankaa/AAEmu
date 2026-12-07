package geometry

import (
	"bytes"
	"fmt"
	"slices"
	"unicode/utf8"
)

// These tags describe archived offline profiles, never live collider readiness.
type PhysicalModelProfile uint32

const (
	PhysicalModelEmbeddedStreamsV1       PhysicalModelProfile = 1
	PhysicalModelNoGeometryInitialSimple PhysicalModelProfile = 2
)

func (p PhysicalModelProfile) String() string {
	switch p {
	case PhysicalModelEmbeddedStreamsV1:
		return "EmbeddedPhysicalStreamsV1"
	case PhysicalModelNoGeometryInitialSimple:
		return "NoGeometryInInitialSimpleLoadProfile"
	default:
		return "unsupported_profile"
	}
}

type CGFNoGeometryEvidence struct {
	ExportFlagsChunk, SubsetsChunk                          CGFChunk
	ExportFlagsRaw, MeshFlagsRaw, MeshVertices, MeshIndices uint32
	SubsetCount, MaterialRecordVisits                       uint32
}
type CGFNoGeometrySubset struct {
	Row              uint32
	Raw36            [36]byte
	MaterialID       int32
	SelectedMaterial CGFChunk
	SelectorRaw      uint32
}

// CGFProfiledBinding shares its complete immutable CGF. Absence has four raw
// zero-ID slots, no PhysicalBlob and a proof checked from the original chunks.
// It is not a native NoCollision enum or a claim about mutable runtime state.
type CGFProfiledBinding struct {
	binding  *CGFBinding
	profile  PhysicalModelProfile
	evidence CGFNoGeometryEvidence
}

func LoadCGFProfiledBinding(path, expectedSHA, primaryKey string) (*CGFProfiledBinding, error) {
	c, e := LoadCGF(path, expectedSHA)
	if e != nil {
		return nil, e
	}
	return BindCGFPhysicsProfiled(c, primaryKey)
}
func BindCGFPhysicsProfiled(c *CGF, primaryKey string) (*CGFProfiledBinding, error) {
	b, e := bindCGFPhysics(c, true)
	if e != nil {
		return nil, e
	}
	p := &CGFProfiledBinding{binding: b, profile: PhysicalModelEmbeddedStreamsV1}
	if b.UniqueStreamBytes() != 0 {
		return p, nil
	}
	proof, e := validateNoGeometrySource(c, primaryKey)
	if e != nil {
		return nil, e
	}
	if proof.node != b.Node() {
		return nil, cgfBindingBad("profile Node provenance differs")
	}
	p.profile = PhysicalModelNoGeometryInitialSimple
	p.evidence = proof.evidence
	return p, nil
}
func (b *CGFProfiledBinding) Profile() PhysicalModelProfile {
	if b == nil {
		return 0
	}
	return b.profile
}
func (b *CGFProfiledBinding) Container() *CGF {
	if b == nil {
		return nil
	}
	return b.binding.container
}
func (b *CGFProfiledBinding) Node() CGFNodeBinding {
	if b == nil {
		return CGFNodeBinding{}
	}
	return b.binding.Node()
}
func (b *CGFProfiledBinding) Slot(i int) (CGFPhysicsSlot, error) {
	if b == nil {
		return CGFPhysicsSlot{}, ErrCGFBinding
	}
	return b.binding.Slot(i)
}
func (b *CGFProfiledBinding) Physical(i int) (*PhysicalBlob, bool, error) {
	if b == nil {
		return nil, false, ErrCGFBinding
	}
	return b.binding.Physical(i)
}
func (b *CGFProfiledBinding) NoGeometryEvidence() (CGFNoGeometryEvidence, bool) {
	if b == nil || b.profile != PhysicalModelNoGeometryInitialSimple {
		return CGFNoGeometryEvidence{}, false
	}
	return b.evidence, true
}

// Material800 is bounded by its fixed observed 64-child array. The whole reachable
// tree is validated for cycles/depth/work before accepting any selector proof.
type noGeometrySource interface {
	Header() CGFHeader
	InputBytes() int
	ChunkCount() int
	Chunk(int) (CGFChunk, error)
	noGeometryBytes(CGFChunk) ([]byte, error)
	noGeometryHeaderBytes() []byte
	noGeometryDirectoryBytes() []byte
}

func (c *CGF) noGeometryHeaderBytes() []byte { return c.data[:20:20] }
func (c *CGF) noGeometryDirectoryBytes() []byte {
	w := uint32(16)
	if c.header.Version == 0x745 {
		w = 20
	}
	end := c.header.TableOffset + 4 + uint32(c.ChunkCount())*w
	return c.data[c.header.TableOffset:end:end]
}

func (c *CGF) noGeometryBytes(ch CGFChunk) ([]byte, error) {
	if uint64(ch.Offset)+uint64(ch.Size) > uint64(len(c.data)) {
		return nil, ErrCGFBinding
	}
	return c.data[int(ch.Offset):int(ch.Offset+ch.Size):int(ch.Offset+ch.Size)], nil
}
func noGeometryFind(c noGeometrySource, id int32) (CGFChunk, error) {
	lo, hi := 0, c.ChunkCount()
	for lo < hi {
		mid := lo + (hi-lo)/2
		v, _ := c.Chunk(mid)
		if v.ID < id {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < c.ChunkCount() {
		v, _ := c.Chunk(lo)
		if v.ID == id {
			return v, nil
		}
	}
	return CGFChunk{}, cgfBindingBad("missing referenced profile chunk")
}
func noGeometryChunk(c noGeometrySource, ch CGFChunk, kind, version uint32) ([]byte, error) {
	if ch.TypeRaw != kind || ch.VersionRaw != version || ch.Size < 16 || uint64(ch.Offset)+uint64(ch.Size) > uint64(c.InputBytes()) {
		return nil, cgfBindingUnsupported("profile chunk descriptor")
	}
	raw, e := c.noGeometryBytes(ch)
	if e != nil {
		return nil, e
	}
	if uint32(len(raw)) != ch.Size || catalogWord(raw, 0) != kind || catalogWord(raw, 4) != version || catalogWord(raw, 8) != ch.Offset || int32(catalogWord(raw, 12)) != ch.ID {
		return nil, cgfBindingBad("profile embedded header differs from source directory")
	}
	return raw, nil
}

type noGeometryValidation struct {
	node     CGFNodeBinding
	evidence CGFNoGeometryEvidence
}

func noGeometryNode(c noGeometrySource) (CGFNodeBinding, error) {
	n := CGFNodeBinding{}
	count := 0
	if c.Header().FileType != 0xffff0000 {
		return n, cgfBindingUnsupported("profile CGF file type")
	}
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if ch.TypeRaw == 0xcccc000b {
			n.NodeChunk = ch
			count++
		}
	}
	if count != 1 {
		return n, cgfBindingUnsupported("profile exactly one Node required")
	}
	raw, e := noGeometryChunk(c, n.NodeChunk, 0xcccc000b, 0x823)
	if e != nil {
		return n, e
	}
	if len(raw) != 220 || catalogWord(raw, 0xd8) != 0 || catalogWord(raw, 0x58) != 0 {
		return n, cgfBindingUnsupported("profile Node properties/children/size")
	}
	copy(n.NameRaw[:], raw[16:80])
	end := bytes.IndexByte(n.NameRaw[:], 0)
	if end < 0 {
		return n, cgfBindingUnsupported("profile Node name")
	}
	name := n.NameRaw[:end]
	if len(name) > 0 && name[0] == '$' || cgfBindingASCIIContains(name, "physicsproxy") || cgfBindingASCIIContains(name, "$collision") || cgfBindingASCIIContains(name, "$physics_proxy") {
		return n, cgfBindingUnsupported("profile special Node name")
	}
	n.ArchivedMeshID = int32(catalogWord(raw, 0x50))
	n.ArchivedParentID = int32(catalogWord(raw, 0x54))
	n.ArchivedMaterialID = int32(catalogWord(raw, 0x5c))
	if n.ArchivedMeshID <= 0 || n.ArchivedMaterialID <= 0 || n.ArchivedParentID > 0 {
		return n, cgfBindingUnsupported("profile direct references/parent")
	}
	for i, off := range [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c} {
		n.LocalMatrix34Bits[i] = catalogWord(raw, off)
	}
	if n.LocalMatrix34Bits != ([12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}) {
		return n, cgfBindingUnsupported("profile identity local matrix")
	}
	n.MeshChunk, e = noGeometryFind(c, n.ArchivedMeshID)
	if e != nil {
		return n, e
	}
	mesh, e := noGeometryChunk(c, n.MeshChunk, 0xcccc0000, 0x800)
	if e != nil {
		return n, e
	}
	if len(mesh) != 276 {
		return n, cgfBindingUnsupported("profile Mesh800 size")
	}
	n.MaterialChunk, e = noGeometryFind(c, n.ArchivedMaterialID)
	if e != nil {
		return n, e
	}
	mat, e := noGeometryChunk(c, n.MaterialChunk, 0xcccc0014, 0x800)
	if e != nil {
		return n, e
	}
	if len(mat) != 424 {
		return n, cgfBindingUnsupported("profile material800 size")
	}
	return n, nil
}
func cgfProfiledMaterial(c noGeometrySource, id int32) (CGFChunk, []byte, error) {
	if id <= 0 {
		return CGFChunk{}, nil, cgfBindingUnsupported("positive material reference required")
	}
	ch, e := noGeometryFind(c, id)
	if e != nil {
		return CGFChunk{}, nil, e
	}
	raw, e := noGeometryChunk(c, ch, 0xcccc0014, 0x800)
	if e != nil {
		return CGFChunk{}, nil, e
	}
	if len(raw) != 424 || bytes.IndexByte(raw[24:152], 0) < 0 || int32(catalogWord(raw, 0x9c)) < 0 || catalogWord(raw, 0x9c) > 64 {
		return CGFChunk{}, nil, cgfBindingUnsupported("material800 bounded name/child profile")
	}
	return ch, raw, nil
}
func cgfProfiledMaterialTree(c noGeometrySource, id int32, active *[32]int32, depth int, budget *uint32) error {
	if depth == len(active) || *budget == 0 {
		return cgfBindingUnsupported("material tree depth/work budget")
	}
	for _, v := range active[:depth] {
		if v == id {
			return cgfBindingBad("material cycle")
		}
	}
	*budget--
	active[depth] = id
	_, m, e := cgfProfiledMaterial(c, id)
	if e != nil {
		return e
	}
	for i := uint32(0); i < catalogWord(m, 0x9c); i++ {
		if e := cgfProfiledMaterialTree(c, int32(catalogWord(m, 0xa0+4*int(i))), active, depth+1, budget); e != nil {
			return e
		}
	}
	return nil
}
func cgfProfiledSubset(c noGeometrySource, node CGFNodeBinding, ev CGFNoGeometryEvidence, row int) (CGFNoGeometrySubset, error) {
	if row < 0 || row >= int(ev.SubsetCount) {
		return CGFNoGeometrySubset{}, ErrCGFBinding
	}
	all, e := c.noGeometryBytes(ev.SubsetsChunk)
	if e != nil {
		return CGFNoGeometrySubset{}, e
	}
	raw := all[32+row*36:]
	id := int32(catalogWord(raw, 16))
	selected, material, e := cgfProfiledMaterial(c, node.ArchivedMaterialID)
	if e != nil {
		return CGFNoGeometrySubset{}, e
	}
	if count := catalogWord(material, 0x9c); count != 0 {
		if id < 0 || uint32(id) >= count {
			return CGFNoGeometrySubset{}, cgfBindingUnsupported("subset material index outside child array retains physical default")
		}
		selected, material, e = cgfProfiledMaterial(c, int32(catalogWord(material, 0xa0+4*int(id))))
		if e != nil {
			return CGFNoGeometrySubset{}, e
		}
	}
	r := CGFNoGeometrySubset{Row: uint32(row), MaterialID: id, SelectedMaterial: selected, SelectorRaw: catalogWord(material, 0x98)}
	copy(r.Raw36[:], raw[:36])
	return r, nil
}
func (b *CGFProfiledBinding) NoGeometrySubset(row int) (CGFNoGeometrySubset, error) {
	if b == nil || b.profile != PhysicalModelNoGeometryInitialSimple {
		return CGFNoGeometrySubset{}, ErrCGFBinding
	}
	return cgfProfiledSubset(b.binding.container, b.binding.node, b.evidence, row)
}
func validateNoGeometryPrimaryKey(key string) error {
	if len(key) == 0 || len(key) > MaxPhysicalCatalogKeyBytes || !utf8.ValidString(key) || bytes.IndexByte([]byte(key), 0) >= 0 || cgfBindingASCIIContains([]byte(key), "_lod") {
		return cgfBindingUnsupported("NoGeometryInInitialSimpleLoadProfile: bounded primary key without LOD selector required")
	}
	return nil
}
func validateNoGeometrySource(c noGeometrySource, key string) (noGeometryValidation, error) {
	if e := validateNoGeometryPrimaryKey(key); e != nil {
		return noGeometryValidation{}, e
	}
	node, e := noGeometryNode(c)
	if e != nil {
		return noGeometryValidation{}, e
	}
	// V2 retains its original exact identity/empty-properties Node predicate and
	// permits only its original export mask4. No compiled-Node opt-in occurs here.
	return validateNoGeometryPostNodeSource(c, node, 4)
}

// The two callers supply fixed profile masks: V2=4, compiled simple Node=5.
// This shared post-Node kernel does not establish live World collision state.
func validateNoGeometryPostNodeSource(c noGeometrySource, node CGFNodeBinding, allowedExportMask uint32) (noGeometryValidation, error) {
	fail := func(s string) (noGeometryValidation, error) {
		return noGeometryValidation{}, cgfBindingUnsupported("NoGeometryInInitialSimpleLoadProfile: " + s)
	}
	ev := CGFNoGeometryEvidence{}
	exports, meshes, subsets := 0, 0, 0
	// All known original intervals must describe one possible source file. A
	// farthest-ending anchor checks overlaps in sorted order, without a sparse CGF
	// reconstruction or allocating the declared original source byte count.
	type interval struct {
		offset uint32
		raw    []byte
	}
	known := []interval{{0, c.noGeometryHeaderBytes()}, {c.Header().TableOffset, c.noGeometryDirectoryBytes()}}
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if noGeometryRequired(ch.TypeRaw) {
			if ch.Size == 0 {
				return fail("empty retained source chunk")
			}
			raw, e := c.noGeometryBytes(ch)
			if e != nil {
				return noGeometryValidation{}, e
			}
			if uint32(len(raw)) != ch.Size {
				return fail("retained source chunk size")
			}
			known = append(known, interval{ch.Offset, raw})
		}
		switch ch.TypeRaw {
		case 0xcccc0018:
			return fail("physical chunk present, even if unreferenced")
		case 0xcccc0000:
			meshes++
		case 0xcccc0017:
			subsets++
		case 0xcccc0015:
			exports++
			raw, e := noGeometryChunk(c, ch, 0xcccc0015, 1)
			if e != nil {
				return noGeometryValidation{}, e
			}
			if len(raw) < 20 || catalogWord(raw, 16)&^allowedExportMask != 0 {
				return fail("export flags outside observed no-override profile")
			}
			ev.ExportFlagsChunk = ch
			ev.ExportFlagsRaw = catalogWord(raw, 16)
		case 0xcccc000b, 0xcccc0014, 0xcccc0016, 0xcccc0013, 0xcccc000e, 0xaafc0005:
			// Observed other container chunks stay raw; no visual-to-physics conversion.
		default:
			return fail("unobserved chunk type")
		}
	}
	slices.SortFunc(known, func(a, b interval) int {
		if a.offset < b.offset {
			return -1
		}
		if a.offset > b.offset {
			return 1
		}
		return 0
	})
	anchor := known[0]
	anchorEnd := uint64(anchor.offset) + uint64(len(anchor.raw))
	for _, current := range known[1:] {
		end := uint64(current.offset) + uint64(len(current.raw))
		if uint64(current.offset) < anchorEnd {
			overlapEnd := end
			if overlapEnd > anchorEnd {
				overlapEnd = anchorEnd
			}
			n := overlapEnd - uint64(current.offset)
			start := uint64(current.offset) - uint64(anchor.offset)
			if !bytes.Equal(current.raw[:n], anchor.raw[start:start+n]) {
				return fail("contradictory original header/directory/payload intervals")
			}
		}
		if end > anchorEnd {
			anchor = current
			anchorEnd = end
		}
	}
	if exports != 1 || meshes != 1 || subsets != 1 {
		return fail("one export, Mesh and subset chunk required")
	}
	m, e := c.noGeometryBytes(node.MeshChunk)
	if e != nil {
		return noGeometryValidation{}, e
	}
	for i := 0; i < 4; i++ {
		if catalogWord(m, 0x6c+4*i) != 0 {
			return fail("four archived slots must be exactly zero")
		}
	}
	ev.MeshFlagsRaw = catalogWord(m, 16)
	ev.MeshVertices = catalogWord(m, 24)
	ev.MeshIndices = catalogWord(m, 28)
	ev.SubsetCount = catalogWord(m, 32)
	if ev.MeshFlagsRaw != 0 || ev.MeshVertices == 0 || ev.MeshVertices > MaxCGFBytes/12 || ev.MeshIndices == 0 || ev.MeshIndices > MaxCGFBytes/2 || ev.MeshIndices%3 != 0 || ev.SubsetCount == 0 || ev.SubsetCount > 10000 || int32(catalogWord(m, 36)) <= 0 {
		return fail("bounded Mesh800 counts/flags/subset reference")
	}
	ch, e := noGeometryFind(c, int32(catalogWord(m, 36)))
	if e != nil {
		return noGeometryValidation{}, e
	}
	sr, e := noGeometryChunk(c, ch, 0xcccc0017, 0x800)
	if e != nil {
		return noGeometryValidation{}, e
	}
	if uint64(len(sr)) != 32+36*uint64(ev.SubsetCount) || catalogWord(sr, 20) != ev.SubsetCount || catalogWord(sr, 16) != 0 {
		return fail("subset count/flags/exact span")
	}
	ev.SubsetsChunk = ch
	var active [32]int32
	budget := uint32(MaxCGFChunks)
	if e := cgfProfiledMaterialTree(c, node.ArchivedMaterialID, &active, 0, &budget); e != nil {
		return noGeometryValidation{}, e
	}
	ev.MaterialRecordVisits = MaxCGFChunks - budget
	for i := 0; i < int(ev.SubsetCount); i++ {
		s, e := cgfProfiledSubset(c, node, ev, i)
		if e != nil {
			return noGeometryValidation{}, e
		}
		f, n, v, nv := catalogWord(s.Raw36[:], 0), catalogWord(s.Raw36[:], 4), catalogWord(s.Raw36[:], 8), catalogWord(s.Raw36[:], 12)
		if int32(f) < 0 || int32(n) <= 0 || int32(v) < 0 || int32(nv) <= 0 || f%3 != 0 || n%3 != 0 || uint64(f)+uint64(n) > uint64(ev.MeshIndices) || uint64(v)+uint64(nv) > uint64(ev.MeshVertices) {
			return fail("subset index/vertex ranges")
		}
		if s.SelectorRaw != 0xffffffff {
			return fail(fmt.Sprintf("subset %d selector selects/retains unresolved geometry profile", i))
		}
	}
	return noGeometryValidation{node, ev}, nil
}
