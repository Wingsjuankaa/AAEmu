package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

var ErrVoxelPhysicalMesh = errors.New("invalid or unsupported voxel CGF physical mesh lab profile")

// VoxelPhysicalMeshProvenance is detached by value. PhysicalStream is relative
// to the source CGF, while Physical().Layout() addresses the compact stream.
// Raw material IDs and opaque bytes do not resolve physics surfaces.
type VoxelPhysicalMeshProvenance struct {
	SourceCGFSHA256                                      [32]byte
	SourceCGFBytes                                       uint32
	SourceCGFChunkCount                                  uint32
	SourceHeader                                         CGFHeader
	NodeChunkRow                                         uint32
	NodeChunk, MeshChunk, PhysicalChunk                  CGFChunk
	NodeSHA256, MeshSHA256, PhysicalChunkSHA256          [32]byte
	ArchivedMeshID, ArchivedParentID, ArchivedMaterialID int32
	NameRaw                                              [64]byte
	MatrixRaw16Bits                                      [16]uint32
	ArchivedSlotIDs                                      [4]int32
	MeshVertexCountRaw, MeshIndexCountRaw                uint32
	PhysicalHeader40Raw                                  [40]byte
	PhysicalStream                                       PhysicalSpan
	PhysicalStreamSHA256                                 [32]byte
	PhysicalChunkSuffixBytes                             uint32
	NativeEligibility                                    PhysicalNativeEligibility
}

// VoxelPhysicalMeshLab owns only the selected physical stream. No CGF, visual
// stream, Node pointer, material graph or per-triangle array is retained.
type VoxelPhysicalMeshLab struct {
	physical   *PhysicalBlob
	provenance VoxelPhysicalMeshProvenance
}

func voxelPhysicalBad(reason string) error { return fmt.Errorf("%w: %s", ErrVoxelPhysicalMesh, reason) }

// CompileVoxelPhysicalMeshLab selects a CGF.Chunk index (signed-ID order), not
// an archived ID or directory TableRow. This separate observed archive profile
// neither applies a Node matrix nor constructs/adopts a native collider.
func CompileVoxelPhysicalMeshLab(c *CGF, nodeChunkRow int) (*VoxelPhysicalMeshLab, error) {
	if c == nil || len(c.data) < 24 || len(c.data) > MaxCGFBytes || c.header.FileType != 0xffff0000 || c.header.Version != 0x745 || nodeChunkRow < 0 || nodeChunkRow >= c.ChunkCount() {
		return nil, voxelPhysicalBad("verified CGF745 and Node chunk index required")
	}
	var v VoxelPhysicalMeshProvenance
	v.SourceCGFSHA256, v.SourceCGFBytes, v.SourceHeader = c.inputSHA, uint32(len(c.data)), c.header
	v.SourceCGFChunkCount = uint32(c.ChunkCount())
	v.NodeChunkRow = uint32(nodeChunkRow)
	nodes, meshes := 0, 0
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		switch ch.TypeRaw {
		case 0xcccc000b:
			nodes++
		case 0xcccc0000:
			meshes++
		case 0xcccc0014:
			return nil, voxelPhysicalBad("material chunks outside observed no-material profile")
		}
	}
	if nodes != 1 || meshes != 1 {
		return nil, voxelPhysicalBad("exactly one Node and one Mesh required")
	}
	v.NodeChunk, _ = c.Chunk(nodeChunkRow)
	n, e := cgfBindingChunk(c, v.NodeChunk, 0xcccc000b, 0x823)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrVoxelPhysicalMesh, e)
	}
	if len(n) != 220 || binary.LittleEndian.Uint32(n[0xd8:]) != 0 || binary.LittleEndian.Uint32(n[0x58:]) != 0 {
		return nil, voxelPhysicalBad("Node size, properties or children")
	}
	copy(v.NameRaw[:], n[16:80])
	end := bytes.IndexByte(v.NameRaw[:], 0)
	if end <= 0 || v.NameRaw[0] == '$' || cgfBindingASCIIContains(v.NameRaw[:max(end, 0)], "physicsproxy") || cgfBindingASCIIContains(v.NameRaw[:max(end, 0)], "$collision") || cgfBindingASCIIContains(v.NameRaw[:max(end, 0)], "$physics_proxy") {
		return nil, voxelPhysicalBad("ordinary terminated Node name required")
	}
	v.ArchivedMeshID = int32(binary.LittleEndian.Uint32(n[0x50:]))
	v.ArchivedParentID = int32(binary.LittleEndian.Uint32(n[0x54:]))
	v.ArchivedMaterialID = int32(binary.LittleEndian.Uint32(n[0x5c:]))
	if v.ArchivedMeshID <= 0 || v.ArchivedParentID > 0 || v.ArchivedMaterialID != 0 {
		return nil, voxelPhysicalBad("root Mesh reference or raw material0 profile")
	}
	for i := range v.MatrixRaw16Bits {
		v.MatrixRaw16Bits[i] = binary.LittleEndian.Uint32(n[0x64+4*i:])
	}
	mapping := [12]int{0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14}
	identity := [12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}
	for i, j := range mapping {
		if v.MatrixRaw16Bits[j] != identity[i] {
			return nil, voxelPhysicalBad("used Node matrix34 must be exact positive-zero identity")
		}
	}
	// The four unused matrix words are preserved, without fabricating a 4x4
	// homogeneous row or interpreting the original last word0 as a pose.
	v.MeshChunk, e = cgfBindingFind(c, v.ArchivedMeshID)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrVoxelPhysicalMesh, e)
	}
	m, e := cgfBindingChunk(c, v.MeshChunk, 0xcccc0000, 0x800)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrVoxelPhysicalMesh, e)
	}
	if len(m) != 276 || binary.LittleEndian.Uint32(m[16:]) != 0 {
		return nil, voxelPhysicalBad("Mesh800 size or flags")
	}
	v.MeshVertexCountRaw = binary.LittleEndian.Uint32(m[24:])
	v.MeshIndexCountRaw = binary.LittleEndian.Uint32(m[28:])
	if v.MeshVertexCountRaw == 0 || v.MeshVertexCountRaw > MaxPhysicalVertices || v.MeshIndexCountRaw == 0 || v.MeshIndexCountRaw%3 != 0 || uint64(v.MeshIndexCountRaw) > uint64(MaxPhysicalTriangles)*3 {
		return nil, voxelPhysicalBad("archived visual Mesh counts or budget")
	}
	for i := range v.ArchivedSlotIDs {
		v.ArchivedSlotIDs[i] = int32(binary.LittleEndian.Uint32(m[0x6c+4*i:]))
	}
	if v.ArchivedSlotIDs[0] <= 0 || v.ArchivedSlotIDs[1] != 0 || v.ArchivedSlotIDs[2] != 0 || v.ArchivedSlotIDs[3] != 0 {
		return nil, voxelPhysicalBad("slot0 positive and other slots exactly0 required")
	}
	v.PhysicalChunk, e = cgfBindingFind(c, v.ArchivedSlotIDs[0])
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrVoxelPhysicalMesh, e)
	}
	raw, e := cgfBindingChunk(c, v.PhysicalChunk, 0xcccc0018, 0x800)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrVoxelPhysicalMesh, e)
	}
	if len(raw) < 40 {
		return nil, voxelPhysicalBad("physical header40 truncated")
	}
	size := int32(binary.LittleEndian.Uint32(raw[16:]))
	if size <= 0 || uint64(size) > MaxPhysicalBlobBytes || 40+uint64(size) > uint64(len(raw)) {
		return nil, voxelPhysicalBad("physical signed dataSize range or budget")
	}
	// Selected metadata/payload must not alias each other or the CGF header and
	// directory. This is an additional lab gate; generic CGF745 permits aliases.
	selected := [3]CGFChunk{v.NodeChunk, v.MeshChunk, v.PhysicalChunk}
	dirStart, dirEnd := uint64(c.header.TableOffset), uint64(c.header.TableOffset)+4+20*uint64(c.ChunkCount())
	for i, a := range selected {
		lo, hi := uint64(a.Offset), uint64(a.Offset)+uint64(a.Size)
		if lo < 20 || (lo < dirEnd && dirStart < hi) {
			return nil, voxelPhysicalBad("selected chunk overlaps CGF header/directory")
		}
		for j := 0; j < i; j++ {
			b := selected[j]
			if lo < uint64(b.Offset)+uint64(b.Size) && uint64(b.Offset) < hi {
				return nil, voxelPhysicalBad("selected chunks overlap")
			}
		}
	}
	copy(v.PhysicalHeader40Raw[:], raw[:40])
	v.PhysicalStream = PhysicalSpan{v.PhysicalChunk.Offset + 40, uint32(size)}
	v.PhysicalChunkSuffixBytes = uint32(len(raw)) - 40 - uint32(size)
	v.NodeSHA256 = sha256.Sum256(n)
	v.MeshSHA256 = sha256.Sum256(m)
	v.PhysicalChunkSHA256 = sha256.Sum256(raw)
	// Exactly one payload copy into the final owner, after all container/range
	// checks. The strict physical parser then validates counts, indices and EOF.
	owned := make([]byte, int(size))
	copy(owned, raw[40:40+int(size)])
	p, e := parsePhysicalVoxelMeshOwned(owned)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrVoxelPhysicalMesh, e)
	}
	v.PhysicalStreamSHA256 = p.inputSHA
	v.NativeEligibility = PhysicalNativeEligibilityUnknown
	return &VoxelPhysicalMeshLab{physical: p, provenance: v}, nil
}

func (m *VoxelPhysicalMeshLab) Physical() *PhysicalBlob {
	if m == nil {
		return nil
	}
	return m.physical
}
func (m *VoxelPhysicalMeshLab) Provenance() VoxelPhysicalMeshProvenance {
	if m == nil {
		return VoxelPhysicalMeshProvenance{}
	}
	return m.provenance
}

// OwnedBytes is the exact retained stream length, not a heap or Zone estimate.
func (m *VoxelPhysicalMeshLab) OwnedBytes() int {
	if m == nil || m.physical == nil {
		return 0
	}
	return len(m.physical.data)
}
