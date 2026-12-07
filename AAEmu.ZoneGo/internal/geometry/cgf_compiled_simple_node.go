package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

var ErrCGFCompiledSimpleNodeProfile = errors.New("unsupported CGF compiled simple Node metadata profile")

type CGFCompiledSimpleNodeTransformPolicy uint8

// NodeTransformIgnoredOnlyInCompiledSimpleProfile is a conditional portable
// policy, not a native enum or evidence that runtime preconditions were met.
const NodeTransformIgnoredOnlyInCompiledSimpleProfile CGFCompiledSimpleNodeTransformPolicy = 1

type CGFCompiledSimpleNodePropertyPolicy uint8

const (
	CGFCompiledSimpleNodePropertiesEmpty CGFCompiledSimpleNodePropertyPolicy = iota
	CGFCompiledSimpleNodeLastPoseUndefinedIgnored
)

// CGFCompiledSimpleNodeEvidence contains only detached values. It retains no
// CGF, slices, strings, PhysicalBlob or geometry. Chunk hashes cover complete
// original ranges, including embedded headers. Matrix bits are archived values;
// even translation is not converted or applied by this inspector.
type CGFCompiledSimpleNodeEvidence struct {
	SourceCGFSHA256                                      [sha256.Size]byte
	SourceCGFBytes                                       uint32
	SourceHeader                                         CGFHeader
	NodeChunk, MeshChunk, MaterialChunk                  CGFChunk
	NodeSHA256, MeshSHA256, MaterialSHA256               [sha256.Size]byte
	NameRaw                                              [64]byte
	ArchivedMeshID, ArchivedParentID, ArchivedMaterialID int32
	ArchivedChildCount                                   uint32
	MatrixRaw34Bits                                      [12]uint32
	PropertiesRaw                                        [22]byte
	PropertiesBytes                                      uint32
	PropertiesPolicy                                     CGFCompiledSimpleNodePropertyPolicy
	MeshHeaderRaw                                        [276]byte
	ArchivedSlotIDs                                      [4]int32
	TransformPolicy                                      CGFCompiledSimpleNodeTransformPolicy
	NativeEligibility                                    PhysicalNativeEligibility
}

// InspectCGFCompiledSimpleNode checks a bounded structural metadata profile:
// one ordinary root Node823 and one Mesh800, direct material800, finite raw
// matrix, and empty properties or the proven ignored LastPose assignment.
// It neither relaxes existing binders nor infers physical-slot presence,
// NoGeometry, native admission, source baking, entity frames or query results.
// Successful fresh primary loading, compiled selection/cvar66c==0 and valid
// runtime material/configuration remain external unobserved preconditions.
func InspectCGFCompiledSimpleNode(c *CGF) (CGFCompiledSimpleNodeEvidence, error) {
	if c == nil || c.InputBytes() < 20 || c.InputBytes() > MaxCGFBytes {
		return CGFCompiledSimpleNodeEvidence{}, fmt.Errorf("%w: verified nonempty CGF required", ErrCGFCompiledSimpleNodeProfile)
	}
	return inspectCGFCompiledSimpleNodeMetadata(c, c.inputSHA)
}

// inspectCGFCompiledSimpleNodeMetadata shares the complete Node predicate with
// validated compact metadata sources. Such a source preserves the original
// signed-ID-ordered unique directory and selected raw chunks; no synthetic CGF
// or missing visual/physical payload is reconstructed. sourceSHA is preserved
// provenance supplied by the source owner, not recomputed from partial bytes.
func inspectCGFCompiledSimpleNodeMetadata(c noGeometrySource, sourceSHA [sha256.Size]byte) (CGFCompiledSimpleNodeEvidence, error) {
	var out CGFCompiledSimpleNodeEvidence
	bad := func(reason string) (CGFCompiledSimpleNodeEvidence, error) {
		return CGFCompiledSimpleNodeEvidence{}, fmt.Errorf("%w: %s", ErrCGFCompiledSimpleNodeProfile, reason)
	}
	if c == nil || c.InputBytes() < 20 || c.InputBytes() > MaxCGFBytes || c.ChunkCount() < 0 || c.ChunkCount() > MaxCGFChunks {
		return bad("verified nonempty CGF required")
	}
	if c.Header().FileType != 0xffff0000 {
		return bad("geometry file type required")
	}
	var node, mesh CGFChunk
	nodes, meshes := 0, 0
	for i := 0; i < c.ChunkCount(); i++ {
		ch, err := c.Chunk(i)
		if err != nil {
			return bad("invalid chunk index")
		}
		switch ch.TypeRaw {
		case 0xcccc000b:
			nodes++
			node = ch
		case 0xcccc0000:
			meshes++
			mesh = ch
		}
	}
	if nodes != 1 || meshes != 1 {
		return bad("exactly one Node and one Mesh required")
	}
	n, err := noGeometryChunk(c, node, 0xcccc000b, 0x823)
	if err != nil {
		return bad("Node type/version/header/range")
	}
	if len(n) < 220 {
		return bad("Node header truncated")
	}
	props := int32(binary.LittleEndian.Uint32(n[0xd8:]))
	if (props != 0 && props != 22) || int64(len(n)) != 220+int64(props) {
		return bad("Node properties or complete size outside profile")
	}
	copy(out.NameRaw[:], n[16:80])
	end := bytes.IndexByte(out.NameRaw[:], 0)
	if end <= 0 {
		return bad("nonempty terminated ordinary Node name required")
	}
	name := out.NameRaw[:end]
	if name[0] == '$' || cgfBindingASCIIContains(name, "physicsproxy") || cgfBindingASCIIContains(name, "$collision") || cgfBindingASCIIContains(name, "$physics_proxy") {
		return bad("special proxy or helper Node")
	}
	out.ArchivedMeshID = int32(binary.LittleEndian.Uint32(n[0x50:]))
	out.ArchivedParentID = int32(binary.LittleEndian.Uint32(n[0x54:]))
	out.ArchivedChildCount = binary.LittleEndian.Uint32(n[0x58:])
	out.ArchivedMaterialID = int32(binary.LittleEndian.Uint32(n[0x5c:]))
	if out.ArchivedParentID > 0 || out.ArchivedChildCount != 0 {
		return bad("parent or children outside simple root profile")
	}
	if out.ArchivedMeshID <= 0 || out.ArchivedMaterialID <= 0 {
		return bad("positive direct Mesh/material references required")
	}
	if mesh.ID != out.ArchivedMeshID {
		return bad("Node Mesh reference differs from unique Mesh")
	}
	offsets := [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c}
	for i, off := range offsets {
		w := binary.LittleEndian.Uint32(n[off:])
		if w&0x7f800000 == 0x7f800000 {
			return bad("nonfinite raw matrix: additional lab gate")
		}
		out.MatrixRaw34Bits[i] = w
	}
	out.PropertiesBytes = uint32(props)
	if props != 0 {
		copy(out.PropertiesRaw[:], n[220:])
		expected := [22]byte{'l', 'a', 's', 't', 'p', 'o', 's', 'e', ' ', '=', ' ', 'u', 'n', 'd', 'e', 'f', 'i', 'n', 'e', 'd', '\r', '\n'}
		for i, b := range out.PropertiesRaw {
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if b != expected[i] {
				return bad("properties other than ignored LastPose assignment")
			}
		}
		out.PropertiesPolicy = CGFCompiledSimpleNodeLastPoseUndefinedIgnored
	}
	m, err := noGeometryChunk(c, mesh, 0xcccc0000, 0x800)
	if err != nil {
		return bad("Mesh type/version/header/range")
	}
	if len(m) != 276 {
		return bad("Mesh800 complete size required")
	}
	material, err := noGeometryFind(c, out.ArchivedMaterialID)
	if err != nil {
		return bad("missing direct material reference")
	}
	mat, err := noGeometryChunk(c, material, 0xcccc0014, 0x800)
	if err != nil {
		return bad("material type/version/header/range")
	}
	if len(mat) != 424 {
		return bad("material800 complete size required")
	}
	out.SourceCGFSHA256 = sourceSHA
	out.SourceCGFBytes = uint32(c.InputBytes())
	out.SourceHeader = c.Header()
	out.NodeChunk, out.MeshChunk, out.MaterialChunk = node, mesh, material
	out.NodeSHA256, out.MeshSHA256, out.MaterialSHA256 = sha256.Sum256(n), sha256.Sum256(m), sha256.Sum256(mat)
	copy(out.MeshHeaderRaw[:], m)
	for i := range out.ArchivedSlotIDs {
		out.ArchivedSlotIDs[i] = int32(binary.LittleEndian.Uint32(m[0x6c+4*i:]))
	}
	out.TransformPolicy = NodeTransformIgnoredOnlyInCompiledSimpleProfile
	out.NativeEligibility = PhysicalNativeEligibilityUnknown
	return out, nil
}
