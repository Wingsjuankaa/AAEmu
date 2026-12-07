package geometry

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"slices"
)

const MaxCGFCompiledCompoundNodes = 1024

var ErrCGFCompiledCompoundProfile = errors.New("unsupported CGF compiled compound identity-basis profile")

// CGFCompiledCompoundNodeEvidence is detached metadata, never a NativePartID.
// ProfilePartRow is root0 followed by children in original SourceTableRow order.
type CGFCompiledCompoundNodeEvidence struct {
	ProfilePartRow                                       uint32
	RootNodeID                                           int32
	NodeChunk, MeshChunk, MaterialChunk                  CGFChunk
	NodeSHA256, MeshSHA256, MaterialSHA256               [32]byte
	NameRaw                                              [64]byte
	ArchivedMeshID, ArchivedParentID, ArchivedMaterialID int32
	ArchivedChildCount                                   uint32
	MatrixRaw34Bits                                      [12]uint32
	PropertiesRaw                                        [3]byte
	PropertiesBytes                                      uint32
	MeshHeaderRaw                                        [276]byte
	ArchivedSlotIDs                                      [4]int32
	NativeEligibility                                    PhysicalNativeEligibility
}

// This view shares its validated immutable CGF/metadata owner; it never clones
// the CGF. Its compact index costs4bytes/Node, not a matrix/geometry per instance.
type CGFCompiledCompoundMetadata struct {
	SourceCGFSHA256   [32]byte
	SourceCGFBytes    uint32
	SourceHeader      CGFHeader
	NativeEligibility PhysicalNativeEligibility
	source            noGeometrySource
	nodes             []uint32
	rootID            int32
	rootAbsence       CGFNoGeometryEvidence
}

func compiledCompoundBad(reason string) error {
	return fmt.Errorf("%w: %s", ErrCGFCompiledCompoundProfile, reason)
}

func InspectCGFCompiledCompound(c *CGF) (*CGFCompiledCompoundMetadata, error) {
	if c == nil || c.InputBytes() < 20 {
		return nil, compiledCompoundBad("verified nonempty CGF required")
	}
	return inspectCGFCompiledCompoundMetadata(c, c.inputSHA)
}
func (v *CGFCompiledCompoundMetadata) NodeCount() uint32 {
	if v == nil {
		return 0
	}
	return uint32(len(v.nodes))
}
func (v *CGFCompiledCompoundMetadata) RootNoGeometryEvidence() CGFNoGeometryEvidence {
	if v == nil {
		return CGFNoGeometryEvidence{}
	}
	return v.rootAbsence
}
func (v *CGFCompiledCompoundMetadata) Node(row uint32) (CGFCompiledCompoundNodeEvidence, error) {
	if v == nil || row >= uint32(len(v.nodes)) {
		return CGFCompiledCompoundNodeEvidence{}, ErrCGFCompiledCompoundProfile
	}
	ch, e := v.source.Chunk(int(v.nodes[row]))
	if e != nil {
		return CGFCompiledCompoundNodeEvidence{}, e
	}
	n, e := compiledCompoundNode(v.source, ch)
	if e != nil {
		return n, e
	}
	n.ProfilePartRow = row
	n.RootNodeID = v.rootID
	return n, nil
}
func (v *CGFCompiledCompoundMetadata) RootSubset(row int) (CGFNoGeometrySubset, error) {
	n, e := v.Node(0)
	if e != nil {
		return CGFNoGeometrySubset{}, e
	}
	return cgfProfiledSubset(v.source, compiledCompoundBinding(n), v.rootAbsence, row)
}
func compiledCompoundBinding(n CGFCompiledCompoundNodeEvidence) CGFNodeBinding {
	return CGFNodeBinding{NodeChunk: n.NodeChunk, MeshChunk: n.MeshChunk, MaterialChunk: n.MaterialChunk, NameRaw: n.NameRaw, ArchivedMeshID: n.ArchivedMeshID, ArchivedParentID: n.ArchivedParentID, ArchivedMaterialID: n.ArchivedMaterialID, LocalMatrix34Bits: n.MatrixRaw34Bits}
}
func compiledCompoundNode(c noGeometrySource, ch CGFChunk) (CGFCompiledCompoundNodeEvidence, error) {
	var n CGFCompiledCompoundNodeEvidence
	raw, e := noGeometryChunk(c, ch, 0xcccc000b, 0x823)
	if e != nil {
		return n, e
	}
	if len(raw) < 220 {
		return n, compiledCompoundBad("Node823 truncated")
	}
	props := catalogWord(raw, 0xd8)
	if (props != 0 && props != 3) || uint64(len(raw)) != 220+uint64(props) {
		return n, compiledCompoundBad("Node property span")
	}
	copy(n.NameRaw[:], raw[16:80])
	end := bytes.IndexByte(n.NameRaw[:], 0)
	if end <= 0 {
		return n, compiledCompoundBad("ordinary terminated Node name")
	}
	name := n.NameRaw[:end]
	for _, b := range name {
		if b < 32 || b > 126 {
			return n, compiledCompoundBad("additional lab ASCII name gate")
		}
	}
	for _, magic := range []string{"$", "physicsproxy", "shadowproxy", "colltype_player", "childof_", "group"} {
		if cgfBindingASCIIContains(name, magic) {
			return n, compiledCompoundBad("special compound Node name")
		}
	}
	if len(name) == 4 && cgfBindingASCIIContains(name, "main") {
		return n, compiledCompoundBad("main compound flag branch")
	}
	n.NodeChunk = ch
	n.NodeSHA256 = sha256.Sum256(raw)
	n.ArchivedMeshID = int32(catalogWord(raw, 0x50))
	n.ArchivedParentID = int32(catalogWord(raw, 0x54))
	n.ArchivedChildCount = catalogWord(raw, 0x58)
	n.ArchivedMaterialID = int32(catalogWord(raw, 0x5c))
	if n.ArchivedMeshID <= 0 || n.ArchivedMaterialID <= 0 {
		return n, compiledCompoundBad("positive Mesh/material reference required")
	}
	for j, off := range [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c} {
		w := catalogWord(raw, off)
		if w&0x7f800000 == 0x7f800000 {
			return n, compiledCompoundBad("additional lab finite matrix gate")
		}
		n.MatrixRaw34Bits[j] = w
	}
	for j, w := range n.MatrixRaw34Bits {
		if j == 3 || j == 7 || j == 11 {
			continue
		}
		want := uint32(0)
		if j == 0 || j == 5 || j == 10 {
			want = 0x3f800000
		}
		if w != want {
			return n, compiledCompoundBad("positive exact identity basis required")
		}
	}
	n.PropertiesBytes = props
	if props != 0 {
		copy(n.PropertiesRaw[:], raw[220:])
		for j, want := range [3]byte{'b', 'o', 'x'} {
			b := n.PropertiesRaw[j]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if b != want {
				return n, compiledCompoundBad("only ignored box token supported")
			}
		}
	}
	n.MeshChunk, e = noGeometryFind(c, n.ArchivedMeshID)
	if e != nil {
		return n, e
	}
	m, e := noGeometryChunk(c, n.MeshChunk, 0xcccc0000, 0x800)
	if e != nil {
		return n, e
	}
	if len(m) != 276 || catalogWord(m, 16) != 0 || catalogWord(m, 24) > MaxCGFBytes/12 || catalogWord(m, 28) > MaxCGFBytes/2 {
		return n, compiledCompoundBad("bounded Mesh800 flags/counts")
	}
	copy(n.MeshHeaderRaw[:], m)
	n.MeshSHA256 = sha256.Sum256(m)
	for j := range n.ArchivedSlotIDs {
		n.ArchivedSlotIDs[j] = int32(catalogWord(m, 0x6c+4*j))
		if n.ArchivedSlotIDs[j] < 0 {
			return n, compiledCompoundBad("negative physical slot outside profile")
		}
	}
	n.MaterialChunk, _, e = cgfProfiledMaterial(c, n.ArchivedMaterialID)
	if e != nil {
		return n, e
	}
	mat, e := c.noGeometryBytes(n.MaterialChunk)
	if e != nil {
		return n, e
	}
	n.MaterialSHA256 = sha256.Sum256(mat)
	n.NativeEligibility = PhysicalNativeEligibilityUnknown
	return n, nil
}

// The source owner has validated immutable schema/directory/ranges first. The
// full original SHA is retained provenance, not recomputed from partial bytes.
func inspectCGFCompiledCompoundMetadata(c noGeometrySource, sourceSHA [32]byte) (*CGFCompiledCompoundMetadata, error) {
	if c == nil || c.InputBytes() < 20 || c.InputBytes() > MaxCGFBytes || c.ChunkCount() < 1 || c.ChunkCount() > MaxCGFChunks {
		return nil, compiledCompoundBad("bounded validated source required")
	}
	h := c.Header()
	if h.FileType != 0xffff0000 || (h.Version != 0x744 && h.Version != 0x745) {
		return nil, compiledCompoundBad("geometry CGF744/745 required")
	}
	count, meshes, exports := 0, 0, 0
	var export CGFChunk
	for i := 0; i < c.ChunkCount(); i++ {
		ch, e := c.Chunk(i)
		if e != nil {
			return nil, e
		}
		switch ch.TypeRaw {
		case 0xcccc000b:
			count++
		case 0xcccc0000:
			meshes++
		case 0xcccc0015:
			exports++
			export = ch
			b, e := noGeometryChunk(c, ch, 0xcccc0015, 1)
			if e != nil {
				return nil, e
			}
			if len(b) < 20 || catalogWord(b, 16) != 0 {
				return nil, compiledCompoundBad("ExportFlagsRaw0 without CommonMaterial required")
			}
		case 0xcccc0014, 0xcccc0017, 0xcccc0016, 0xcccc0018, 0xcccc0013, 0xcccc000e, 0xaafc0005:
		default:
			return nil, compiledCompoundBad("unobserved container type")
		}
	}
	if count < 2 || count > MaxCGFCompiledCompoundNodes || meshes != count || exports != 1 {
		return nil, compiledCompoundBad("root plus bounded flat Mesh children required")
	}
	v := &CGFCompiledCompoundMetadata{SourceCGFSHA256: sourceSHA, SourceCGFBytes: uint32(c.InputBytes()), SourceHeader: h, NativeEligibility: PhysicalNativeEligibilityUnknown, source: c, nodes: make([]uint32, 0, count)}
	rootIndex := -1
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if ch.TypeRaw != 0xcccc000b {
			continue
		}
		n, e := compiledCompoundNode(c, ch)
		if e != nil {
			return nil, e
		}
		if n.ArchivedParentID <= 0 {
			if rootIndex != -1 {
				return nil, compiledCompoundBad("exactly one root")
			}
			rootIndex = len(v.nodes)
			v.rootID = ch.ID
		}
		v.nodes = append(v.nodes, uint32(i))
	}
	if rootIndex < 0 || v.rootID <= 0 {
		return nil, compiledCompoundBad("positive root Node ID required")
	}
	v.nodes[0], v.nodes[rootIndex] = v.nodes[rootIndex], v.nodes[0]
	slices.SortFunc(v.nodes[1:], func(a, b uint32) int {
		x, _ := c.Chunk(int(a))
		y, _ := c.Chunk(int(b))
		if x.TableRow < y.TableRow {
			return -1
		}
		if x.TableRow > y.TableRow {
			return 1
		}
		return 0
	})
	root, e := v.Node(0)
	if e != nil {
		return nil, e
	}
	if root.ArchivedChildCount != uint32(count-1) || root.PropertiesBytes != 0 || root.MatrixRaw34Bits[3] != 0 || root.MatrixRaw34Bits[7] != 0 || root.MatrixRaw34Bits[11] != 0 {
		return nil, compiledCompoundBad("root full positive identity/empty properties/child count")
	}
	seenMesh := make(map[int32]bool, count)
	seenPhysical := make(map[int32]bool, count)
	for row := uint32(0); row < v.NodeCount(); row++ {
		n, e := v.Node(row)
		if e != nil {
			return nil, e
		}
		if row != 0 && (n.ArchivedParentID != v.rootID || n.ArchivedChildCount != 0) {
			return nil, compiledCompoundBad("flat children of root only")
		}
		if n.ArchivedMaterialID != root.ArchivedMaterialID {
			return nil, compiledCompoundBad("one common archived Node material reference")
		}
		if seenMesh[n.ArchivedMeshID] {
			return nil, compiledCompoundBad("Mesh instancing outside profile")
		}
		seenMesh[n.ArchivedMeshID] = true
		if row == 0 {
			if n.ArchivedSlotIDs != [4]int32{} {
				return nil, compiledCompoundBad("root scoped absence requires exactly zero slots")
			}
			continue
		}
		if n.ArchivedSlotIDs[0] <= 0 || n.ArchivedSlotIDs[1] != 0 || n.ArchivedSlotIDs[2] != 0 || n.ArchivedSlotIDs[3] != 0 {
			return nil, compiledCompoundBad("child slot0 only in initial profile")
		}
		if e := compiledCompoundChildSubsets(c, n); e != nil {
			return nil, e
		}
		ch, e := noGeometryFind(c, n.ArchivedSlotIDs[0])
		if e != nil {
			return nil, e
		}
		if ch.TypeRaw != 0xcccc0018 || ch.VersionRaw != 0x800 || ch.Size < 40 {
			return nil, compiledCompoundBad("child physical descriptor")
		}
		seenPhysical[ch.ID] = true
	}
	// A physical chunk is permitted only when explicitly referenced by a child.
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if ch.TypeRaw != 0xcccc0018 {
			continue
		}
		found := false
		found = seenPhysical[ch.ID]
		if !found {
			return nil, compiledCompoundBad("unreferenced physical chunk outside profile")
		}
	}
	if e := compiledCompoundIntervals(c); e != nil {
		return nil, e
	}
	ev, e := compiledCompoundRootAbsence(c, root, export)
	if e != nil {
		return nil, e
	}
	v.rootAbsence = ev
	return v, nil
}

// Child Mesh still requires its archived subset link and material selectors.
// Its zero-count visual placeholders are not interpreted as external Box data.
func compiledCompoundChildSubsets(c noGeometrySource, n CGFCompiledCompoundNodeEvidence) error {
	count, id := catalogWord(n.MeshHeaderRaw[:], 32), int32(catalogWord(n.MeshHeaderRaw[:], 36))
	if count == 0 || count > 10000 || id <= 0 {
		return compiledCompoundBad("bounded child subsets reference/count")
	}
	ch, e := noGeometryFind(c, id)
	if e != nil {
		return e
	}
	raw, e := noGeometryChunk(c, ch, 0xcccc0017, 0x800)
	if e != nil {
		return e
	}
	if uint64(len(raw)) != 32+36*uint64(count) || catalogWord(raw, 20) != count || catalogWord(raw, 16) != 0 {
		return compiledCompoundBad("child subset version/span/count/flags")
	}
	ev := CGFNoGeometryEvidence{SubsetsChunk: ch, SubsetCount: count}
	for i := 0; i < int(count); i++ {
		if _, e := cgfProfiledSubset(c, compiledCompoundBinding(n), ev, i); e != nil {
			return e
		}
	}
	return nil
}

func compiledCompoundRootAbsence(c noGeometrySource, n CGFCompiledCompoundNodeEvidence, export CGFChunk) (CGFNoGeometryEvidence, error) {
	ev := CGFNoGeometryEvidence{ExportFlagsChunk: export, MeshFlagsRaw: catalogWord(n.MeshHeaderRaw[:], 16), MeshVertices: catalogWord(n.MeshHeaderRaw[:], 24), MeshIndices: catalogWord(n.MeshHeaderRaw[:], 28), SubsetCount: catalogWord(n.MeshHeaderRaw[:], 32)}
	if ev.MeshVertices == 0 || ev.MeshIndices == 0 || ev.MeshIndices%3 != 0 || ev.SubsetCount == 0 || ev.SubsetCount > 10000 || int32(catalogWord(n.MeshHeaderRaw[:], 36)) <= 0 {
		return ev, compiledCompoundBad("bounded visual root counts/subsets")
	}
	sub, e := noGeometryFind(c, int32(catalogWord(n.MeshHeaderRaw[:], 36)))
	if e != nil {
		return ev, e
	}
	raw, e := noGeometryChunk(c, sub, 0xcccc0017, 0x800)
	if e != nil {
		return ev, e
	}
	if uint64(len(raw)) != 32+36*uint64(ev.SubsetCount) || catalogWord(raw, 20) != ev.SubsetCount || catalogWord(raw, 16) != 0 {
		return ev, compiledCompoundBad("root subsets count/flags/span")
	}
	ev.SubsetsChunk = sub
	var active [32]int32
	budget := uint32(MaxCGFChunks)
	if e := cgfProfiledMaterialTree(c, n.ArchivedMaterialID, &active, 0, &budget); e != nil {
		return ev, e
	}
	ev.MaterialRecordVisits = MaxCGFChunks - budget
	for i := 0; i < int(ev.SubsetCount); i++ {
		s, e := cgfProfiledSubset(c, compiledCompoundBinding(n), ev, i)
		if e != nil {
			return ev, e
		}
		f, ni, fv, nv := catalogWord(s.Raw36[:], 0), catalogWord(s.Raw36[:], 4), catalogWord(s.Raw36[:], 8), catalogWord(s.Raw36[:], 12)
		if int32(f) < 0 || int32(ni) < 0 || int32(fv) < 0 || int32(nv) < 0 || f%3 != 0 || ni%3 != 0 || uint64(f)+uint64(ni) > uint64(ev.MeshIndices) || uint64(fv)+uint64(nv) > uint64(ev.MeshVertices) {
			return ev, compiledCompoundBad("root subset ranges")
		}
		if ni > 0 && (nv == 0 || s.SelectorRaw != 0xffffffff) {
			return ev, compiledCompoundBad("nonempty root subset selector not FFFFFFFF")
		}
	}
	return ev, nil
}
func compiledCompoundIntervals(c noGeometrySource) error {
	type interval struct {
		off uint32
		raw []byte
	}
	known := []interval{{0, c.noGeometryHeaderBytes()}, {c.Header().TableOffset, c.noGeometryDirectoryBytes()}}
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if !noGeometryRequired(ch.TypeRaw) {
			continue
		}
		raw, e := c.noGeometryBytes(ch)
		if e != nil {
			return e
		}
		if len(raw) == 0 || uint64(len(raw)) != uint64(ch.Size) {
			return compiledCompoundBad("retained metadata span")
		}
		known = append(known, interval{ch.Offset, raw})
	}
	slices.SortFunc(known, func(a, b interval) int {
		if a.off < b.off {
			return -1
		}
		if a.off > b.off {
			return 1
		}
		return 0
	})
	anchor := known[0]
	end := uint64(anchor.off) + uint64(len(anchor.raw))
	for _, cur := range known[1:] {
		ce := uint64(cur.off) + uint64(len(cur.raw))
		if uint64(cur.off) < end {
			overlap := ce
			if overlap > end {
				overlap = end
			}
			n := overlap - uint64(cur.off)
			start := uint64(cur.off) - uint64(anchor.off)
			if !bytes.Equal(cur.raw[:n], anchor.raw[start:start+n]) {
				return compiledCompoundBad("contradictory original metadata intervals")
			}
		}
		if ce > end {
			anchor = cur
			end = ce
		}
	}
	return nil
}

// CompiledCompoundPartPoseIEEELab derives the already-entity-scaled runtime
// part convention. It does not extract BrushPose, select World or assign IDs.
// RNE finite errors are extra lab restrictions. The generic positive identity
// basis makes both30049da0 branches and Physics35023eb0 reduce to identity.
func CompiledCompoundPartPoseIEEELab(n CGFCompiledCompoundNodeEvidence, entityScale float32) (PhysicalPartPoseIEEE, error) {
	var s physicalFrameArithmetic
	if !physicalFrameFinite(entityScale) {
		return PhysicalPartPoseIEEE{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	for i, w := range n.MatrixRaw34Bits {
		if w&0x7f800000 == 0x7f800000 {
			return PhysicalPartPoseIEEE{}, ErrPhysicalFrameIEEENonFiniteInput
		}
		if i == 3 || i == 7 || i == 11 {
			continue
		}
		want := uint32(0)
		if i == 0 || i == 5 || i == 10 {
			want = 0x3f800000
		}
		if w != want {
			return PhysicalPartPoseIEEE{}, ErrCGFCompiledCompoundProfile
		}
	}
	// Node loader translation, then301d1b70 parent identity reduction (Z,Y,X),
	// then300442f0 caller identity reduction (Z,Y,X). Retain signed-zero effects.
	t := [3]float32{}
	for j, i := range [3]int{3, 7, 11} {
		t[j] = s.mul32(math.Float32frombits(n.MatrixRaw34Bits[i]), math.Float32frombits(0x3c23d70a))
	}
	composeIdentity := func(v [3]float32) [3]float32 {
		return [3]float32{
			s.add32(s.add32(s.add32(s.mul32(0, v[2]), s.mul32(0, v[1])), s.mul32(1, v[0])), 0),
			s.add32(s.add32(s.add32(s.mul32(0, v[2]), s.mul32(1, v[1])), s.mul32(0, v[0])), 0),
			s.add32(s.add32(s.add32(s.mul32(1, v[2]), s.mul32(0, v[1])), s.mul32(0, v[0])), 0),
		}
	}
	if n.ProfilePartRow != 0 {
		t = composeIdentity(t)
	} // root has no parent.
	t = composeIdentity(t) // caller matrix passed to compound is identity.
	ratio := s.div32(entityScale, 1)
	out := PhysicalPartPoseIEEE{Position: Vec3{s.mul32(s.mul32(t[0], 1), ratio), s.mul32(s.mul32(t[1], 1), ratio), s.mul32(s.mul32(t[2], 1), ratio)}, Quaternion: [4]float32{0, 0, 0, 1}, Scale: s.mul32(1, ratio)}
	if s.bad {
		return PhysicalPartPoseIEEE{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return out, nil
}
