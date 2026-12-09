package geometry

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

var ErrCGFPartHierarchyLab = errors.New("invalid or unsupported CGF part hierarchy source")

// This source view preserves Node823 data, including LOD names, all16 matrix
// words and property bytes. It makes no pose, native Node-role, no-collision or
// installed-part inference. The strict compiled-compound importer is separate.
type CGFPartHierarchyNodeLab struct {
	NodeChunk, MeshChunk, MaterialChunk CGFChunk
	NameRaw                             [64]byte
	MeshID, ParentID, MaterialID        int32
	ChildCount                          uint32
	MatrixRaw16Bits                     [16]uint32
	Properties                          PhysicalSpan
	SlotIDs                             [4]int32
}

func (n CGFPartHierarchyNodeLab) Name() string {
	end := bytes.IndexByte(n.NameRaw[:], 0)
	if end < 0 {
		end = len(n.NameRaw)
	}
	return string(n.NameRaw[:end])
}

type CGFPartHierarchyPartLab struct {
	NodeRow       uint32
	Slot          uint32
	PhysicalChunk CGFChunk
	Stream        PhysicalSpan
	StreamSHA256  [32]byte
}

type cgfHierarchyPartLab struct {
	info CGFPartHierarchyPartLab
	blob *PhysicalBlob
}

// One immutable CGF and one descriptor per unique physical chunk are shared.
// Nodes retain only4-byte indices. There are no per-instance geometry copies,
// materialized World vertices or mutable lookup caches. This source object is
// not a World registry; an empty slot list cannot certify a scene miss.
type CGFPartHierarchyLab struct {
	source *CGF
	nodes  []uint32
	parts  []cgfHierarchyPartLab
	root   uint32
}

func hierarchyBad(reason string) error {
	return fmt.Errorf("%w: %s", ErrCGFPartHierarchyLab, reason)
}

func LoadCGFPartHierarchyLab(path, expectedSHA string) (*CGFPartHierarchyLab, error) {
	c, err := LoadCGF(path, expectedSHA)
	if err != nil {
		return nil, err
	}
	return InspectCGFPartHierarchyLab(c)
}

func hierarchyNodeLab(c *CGF, chunk CGFChunk) (CGFPartHierarchyNodeLab, error) {
	var n CGFPartHierarchyNodeLab
	raw, err := cgfBindingChunk(c, chunk, 0xcccc000b, 0x823)
	if err != nil || len(raw) < 220 {
		return n, hierarchyBad("Node823 header")
	}
	props := binary.LittleEndian.Uint32(raw[0xd8:])
	if uint64(len(raw)) != 220+uint64(props) {
		return n, hierarchyBad("Node property extent")
	}
	n.NodeChunk = chunk
	if chunk.ID <= 0 {
		return n, hierarchyBad("positive Node ID required")
	}
	copy(n.NameRaw[:], raw[16:80])
	if end := bytes.IndexByte(n.NameRaw[:], 0); end <= 0 {
		return n, hierarchyBad("terminated nonempty Node name")
	}
	n.MeshID, n.ParentID, n.MaterialID = int32(catalogWord(raw, 0x50)), int32(catalogWord(raw, 0x54)), int32(catalogWord(raw, 0x5c))
	n.ChildCount = catalogWord(raw, 0x58)
	for i := range n.MatrixRaw16Bits {
		n.MatrixRaw16Bits[i] = catalogWord(raw, 0x64+4*i)
	}
	n.Properties = PhysicalSpan{chunk.Offset + 220, props}
	// This bounded data profile requires mesh/material references. Helpers with
	// no Mesh use a different source path; they are not silently discarded.
	if n.MeshID <= 0 || n.MaterialID <= 0 {
		return n, hierarchyBad("positive Mesh/material references required")
	}
	n.MeshChunk, err = cgfBindingFind(c, n.MeshID)
	if err != nil {
		return n, hierarchyBad("missing referenced Mesh")
	}
	m, err := cgfBindingChunk(c, n.MeshChunk, 0xcccc0000, 0x800)
	if err != nil || len(m) != 276 {
		return n, hierarchyBad("Mesh800 header")
	}
	for i := range n.SlotIDs {
		n.SlotIDs[i] = int32(catalogWord(m, 0x6c+4*i))
		if n.SlotIDs[i] < 0 {
			return n, hierarchyBad("negative physical slot outside source profile")
		}
	}
	n.MaterialChunk, err = cgfBindingFind(c, n.MaterialID)
	if err != nil {
		return n, hierarchyBad("missing referenced Material")
	}
	mat, err := cgfBindingChunk(c, n.MaterialChunk, 0xcccc0014, 0x800)
	if err != nil || len(mat) < 424 {
		return n, hierarchyBad("Material800 header")
	}
	return n, nil
}

// InspectCGFPartHierarchyLab indexes the actual source graph without requiring
// exact identity matrices, ordinary-only names or physics on every child. All
// retained bindings/ranges and the complete parent graph are validated before
// publishing the object. Raw matrix/property words are not numeric eligibility.
func InspectCGFPartHierarchyLab(c *CGF) (*CGFPartHierarchyLab, error) {
	if c == nil || c.Header().FileType != 0xffff0000 || (c.Header().Version != 0x744 && c.Header().Version != 0x745) {
		return nil, hierarchyBad("verified geometry CGF744/745 required")
	}
	v := &CGFPartHierarchyLab{source: c}
	for row := 0; row < c.ChunkCount(); row++ {
		chunk, _ := c.Chunk(row)
		if chunk.TypeRaw == 0xcccc000b {
			if len(v.nodes) == MaxCGFCompiledCompoundNodes {
				return nil, hierarchyBad("Node budget")
			}
			v.nodes = append(v.nodes, uint32(row))
		}
	}
	if len(v.nodes) < 1 || len(v.nodes) > MaxCGFCompiledCompoundNodes {
		return nil, hierarchyBad("bounded nonempty Node graph required")
	}
	slices.SortFunc(v.nodes, func(a, b uint32) int {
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
	byID := make(map[int32]uint32, len(v.nodes))
	parents := make([]int32, len(v.nodes))
	declaredChildren := make([]uint32, len(v.nodes))
	children := make([]uint32, len(v.nodes))
	unique := make(map[int32]*PhysicalBlob)
	roots := 0
	for row := range v.nodes {
		n, err := v.Node(row)
		if err != nil {
			return nil, err
		}
		byID[n.NodeChunk.ID], parents[row], declaredChildren[row] = uint32(row), n.ParentID, n.ChildCount
		if n.ParentID <= 0 {
			roots++
			v.root = uint32(row)
		}
		for slot, id := range n.SlotIDs {
			if id == 0 {
				continue
			}
			chunk, err := cgfBindingFind(c, id)
			if err != nil {
				return nil, hierarchyBad("missing physical chunk")
			}
			raw, err := cgfBindingChunk(c, chunk, 0xcccc0018, 0x800)
			if err != nil || len(raw) < 40 {
				return nil, hierarchyBad("physical header")
			}
			nbytes := int32(catalogWord(raw, 16))
			if nbytes <= 0 || uint64(nbytes) > MaxPhysicalBlobBytes || 40+uint64(nbytes) > uint64(len(raw)) {
				return nil, hierarchyBad("physical stream range")
			}
			blob := unique[id]
			if blob == nil {
				blob, err = parsePhysicalBlobOwned(raw[40 : 40+int(nbytes)])
				if err != nil {
					return nil, fmt.Errorf("%w: %w", ErrCGFPartHierarchyLab, err)
				}
				unique[id] = blob
			}
			info := CGFPartHierarchyPartLab{NodeRow: uint32(row), Slot: uint32(slot), PhysicalChunk: chunk,
				Stream: PhysicalSpan{chunk.Offset + 40, uint32(nbytes)}, StreamSHA256: blob.inputSHA}
			v.parts = append(v.parts, cgfHierarchyPartLab{info: info, blob: blob})
		}
	}
	if roots != 1 {
		return nil, hierarchyBad("exactly one source root required")
	}
	for row, parent := range parents {
		if parent > 0 {
			p, found := byID[parent]
			if !found {
				return nil, hierarchyBad("missing parent Node")
			}
			children[p]++
		}
		current := uint32(row)
		for depth := 0; parents[current] > 0; depth++ {
			if depth >= len(v.nodes) {
				return nil, hierarchyBad("cyclic parent graph")
			}
			p, found := byID[parents[current]]
			if !found {
				return nil, hierarchyBad("missing ancestor Node")
			}
			current = p
		}
	}
	for row := range children {
		if children[row] != declaredChildren[row] {
			return nil, hierarchyBad("declared child count disagrees with graph")
		}
	}
	for row := 0; row < c.ChunkCount(); row++ {
		chunk, _ := c.Chunk(row)
		if chunk.TypeRaw == 0xcccc0018 && unique[chunk.ID] == nil {
			return nil, hierarchyBad("unreferenced physical chunk")
		}
	}
	return v, nil
}

func (v *CGFPartHierarchyLab) SourceSHA256() [32]byte {
	if v == nil {
		return [32]byte{}
	}
	return v.source.inputSHA
}
func (v *CGFPartHierarchyLab) NodeCount() int {
	if v == nil {
		return 0
	}
	return len(v.nodes)
}
func (v *CGFPartHierarchyLab) PartCount() int {
	if v == nil {
		return 0
	}
	return len(v.parts)
}
func (v *CGFPartHierarchyLab) RootRow() (uint32, error) {
	if v == nil {
		return 0, ErrCGFPartHierarchyLab
	}
	return v.root, nil
}
func (v *CGFPartHierarchyLab) Node(row int) (CGFPartHierarchyNodeLab, error) {
	if v == nil || row < 0 || row >= len(v.nodes) {
		return CGFPartHierarchyNodeLab{}, ErrCGFPartHierarchyLab
	}
	chunk, err := v.source.Chunk(int(v.nodes[row]))
	if err != nil {
		return CGFPartHierarchyNodeLab{}, err
	}
	return hierarchyNodeLab(v.source, chunk)
}
func (v *CGFPartHierarchyLab) Part(row int) (CGFPartHierarchyPartLab, *PhysicalBlob, error) {
	if v == nil || row < 0 || row >= len(v.parts) {
		return CGFPartHierarchyPartLab{}, nil, ErrCGFPartHierarchyLab
	}
	p := v.parts[row]
	return p.info, p.blob, nil
}

// ReadSourceAt copies source bytes, including opaque properties/other chunks.
// Returned metadata and reads cannot mutate the retained verified CGF.
func (v *CGFPartHierarchyLab) ReadSourceAt(dst []byte, offset int64) (int, error) {
	if v == nil {
		return 0, ErrCGFPartHierarchyLab
	}
	return bytes.NewReader(v.source.data).ReadAt(dst, offset)
}
