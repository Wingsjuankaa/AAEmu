package geometry

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

var ErrCGFBinding = errors.New("invalid CGF physical binding")
var ErrCGFBindingProfile = errors.New("unsupported CGF physical binding profile")

// CGFNodeBinding preserves archived references and name bytes. MaterialChunk is
// only the direct raw reference: no material graph or physics surface is resolved.
type CGFNodeBinding struct {
	NodeChunk, MeshChunk, MaterialChunk                  CGFChunk
	NameRaw                                              [64]byte
	ArchivedMeshID, ArchivedParentID, ArchivedMaterialID int32
	LocalMatrix34Bits                                    [12]uint32
}

func (n CGFNodeBinding) Name() string {
	end := bytes.IndexByte(n.NameRaw[:], 0)
	if end < 0 {
		end = len(n.NameRaw)
	}
	return string(n.NameRaw[:end])
}

// CGFPhysicsSlot is a value. Stream is a file-relative subspan of the private CGF
// buffer, not a world-space object or a guarantee that native configuration uses it.
type CGFPhysicsSlot struct {
	Slot             uint32
	RegistrationType uint32
	ArchivedChunkID  int32
	Present          bool
	SourceChunk      CGFChunk
	Stream           PhysicalSpan
	Header40Raw      [40]byte
}

type cgfBoundSlot struct {
	info CGFPhysicsSlot
	blob *PhysicalBlob
}

// CGFBinding shares the complete verified immutable CGF buffer with private
// PhysicalBlob subspans. Keeping either a binding or a returned blob alive can
// retain the entire CGF allocation. No full stream copy or mutable slice escapes.
// This is structural archived binding only, not collider/StatObj construction.
type CGFBinding struct {
	container         *CGF
	node              CGFNodeBinding
	slots             [4]cgfBoundSlot
	uniqueStreamBytes int
}

func LoadCGFBinding(path, expectedSHA string) (*CGFBinding, error) {
	c, err := LoadCGF(path, expectedSHA)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCGFBinding, err)
	}
	return BindCGFPhysics(c)
}

func cgfBindingBad(reason string) error { return fmt.Errorf("%w: %s", ErrCGFBinding, reason) }
func cgfBindingUnsupported(reason string) error {
	return fmt.Errorf("%w: %w: %s", ErrCGFBinding, ErrCGFBindingProfile, reason)
}

// The CGF index is already sorted by signed ID and rejects duplicate IDs.
func cgfBindingFind(c *CGF, id int32) (CGFChunk, error) {
	lo, hi := 0, c.ChunkCount()
	for lo < hi {
		mid := lo + (hi-lo)/2
		r, _ := c.Chunk(mid)
		if r.ID < id {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < c.ChunkCount() {
		r, _ := c.Chunk(lo)
		if r.ID == id {
			return r, nil
		}
	}
	return CGFChunk{}, cgfBindingBad("missing referenced chunk ID")
}

// Matching embedded headers and zero high version bits are stricter portable
// profile rules for these selected chunk types, not a global CGF invariant.
func cgfBindingChunk(c *CGF, r CGFChunk, kind, version uint32) ([]byte, error) {
	if r.TypeRaw != kind || r.Version() != version || r.VersionHighBit() {
		return nil, cgfBindingUnsupported("selected chunk type/version/endianness")
	}
	if r.Size < 16 || uint64(r.Offset)+uint64(r.Size) > uint64(len(c.data)) {
		return nil, cgfBindingBad("selected chunk range")
	}
	b := c.data[int(r.Offset):int(r.Offset+r.Size)]
	if binary.LittleEndian.Uint32(b) != r.TypeRaw || binary.LittleEndian.Uint32(b[4:]) != r.VersionRaw || binary.LittleEndian.Uint32(b[8:]) != r.Offset || int32(binary.LittleEndian.Uint32(b[12:])) != r.ID {
		return nil, cgfBindingBad("embedded header differs from directory")
	}
	return b, nil
}

func cgfBindingASCIIContains(name []byte, pattern string) bool {
	for start := 0; start+len(pattern) <= len(name); start++ {
		match := true
		for i := 0; i < len(pattern); i++ {
			b := name[start+i]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if b != pattern[i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// BindCGFPhysics accepts one Node823, Mesh800, direct material-name800 reference,
// no parent, identity local matrix, empty properties and no special proxy name.
// Other CGF chunks remain raw. These gates deliberately exclude unresolved native
// multi-node/alias/proxy/transform selection and material-surface behavior.
func BindCGFPhysics(c *CGF) (*CGFBinding, error) {
	return bindCGFPhysics(c, false)
}

// The private opt-in is used only by the separately validated tagged profile.
// The public V1 API continues to require a referenced physical stream.
func bindCGFPhysics(c *CGF, permitEmptyForProfileValidation bool) (*CGFBinding, error) {
	if c == nil || len(c.data) < 20 || len(c.data) > MaxCGFBytes {
		return nil, cgfBindingBad("verified CGF required")
	}
	if c.header.FileType != 0xffff0000 {
		return nil, cgfBindingUnsupported("observed CGF file type required")
	}
	b := &CGFBinding{container: c}
	nodeCount := 0
	for i := 0; i < c.ChunkCount(); i++ {
		r, _ := c.Chunk(i)
		if r.TypeRaw == 0xcccc000b {
			nodeCount++
			b.node.NodeChunk = r
		}
	}
	if nodeCount != 1 {
		return nil, cgfBindingUnsupported("exactly one Node required")
	}
	n, err := cgfBindingChunk(c, b.node.NodeChunk, 0xcccc000b, 0x823)
	if err != nil {
		return nil, err
	}
	if len(n) != 220 || int32(binary.LittleEndian.Uint32(n[0xd8:])) != 0 {
		return nil, cgfBindingUnsupported("Node size or properties")
	}
	copy(b.node.NameRaw[:], n[16:80])
	nameEnd := bytes.IndexByte(b.node.NameRaw[:], 0)
	if nameEnd < 0 {
		return nil, cgfBindingUnsupported("unterminated Node name")
	}
	name := b.node.NameRaw[:nameEnd]
	if (len(name) > 0 && name[0] == '$') || cgfBindingASCIIContains(name, "physicsproxy") || cgfBindingASCIIContains(name, "$collision") || cgfBindingASCIIContains(name, "$physics_proxy") {
		return nil, cgfBindingUnsupported("special proxy selection")
	}
	b.node.ArchivedMeshID = int32(binary.LittleEndian.Uint32(n[0x50:]))
	b.node.ArchivedParentID = int32(binary.LittleEndian.Uint32(n[0x54:]))
	b.node.ArchivedMaterialID = int32(binary.LittleEndian.Uint32(n[0x5c:]))
	if b.node.ArchivedParentID > 0 {
		return nil, cgfBindingUnsupported("parent hierarchy")
	}
	if b.node.ArchivedMeshID <= 0 || b.node.ArchivedMaterialID <= 0 {
		return nil, cgfBindingUnsupported("positive direct Mesh/material references required")
	}
	mapping := [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c}
	identity := [12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}
	for i, off := range mapping {
		b.node.LocalMatrix34Bits[i] = binary.LittleEndian.Uint32(n[off:])
	}
	// Exact +zero identity avoids claiming untested f32/FTZ hierarchy arithmetic.
	if b.node.LocalMatrix34Bits != identity {
		return nil, cgfBindingUnsupported("identity local matrix required")
	}
	b.node.MeshChunk, err = cgfBindingFind(c, b.node.ArchivedMeshID)
	if err != nil {
		return nil, err
	}
	m, err := cgfBindingChunk(c, b.node.MeshChunk, 0xcccc0000, 0x800)
	if err != nil {
		return nil, err
	}
	if len(m) != 276 {
		return nil, cgfBindingUnsupported("observed Mesh800 size required")
	}
	b.node.MaterialChunk, err = cgfBindingFind(c, b.node.ArchivedMaterialID)
	if err != nil {
		return nil, err
	}
	mat, err := cgfBindingChunk(c, b.node.MaterialChunk, 0xcccc0014, 0x800)
	if err != nil {
		return nil, err
	}
	if len(mat) != 424 {
		return nil, cgfBindingUnsupported("observed direct material chunk size required")
	}
	// The material graph, its names/flags and mapping of physics bytes to surfaces
	// are intentionally not decoded. The raw material reference stays explicit.
	present := 0
	for i := range b.slots {
		s := &b.slots[i]
		s.info.Slot = uint32(i)
		s.info.RegistrationType = 0x1000 + uint32(i)
		s.info.ArchivedChunkID = int32(binary.LittleEndian.Uint32(m[0x6c+4*i:]))
		if s.info.ArchivedChunkID <= 0 {
			continue
		}
		s.info.SourceChunk, err = cgfBindingFind(c, s.info.ArchivedChunkID)
		if err != nil {
			return nil, err
		}
		p, err := cgfBindingChunk(c, s.info.SourceChunk, 0xcccc0018, 0x800)
		if err != nil {
			return nil, err
		}
		if len(p) < 40 {
			return nil, cgfBindingBad("physical chunk header")
		}
		n := int32(binary.LittleEndian.Uint32(p[16:]))
		if n <= 0 || uint64(n) > uint64(len(p)-40) {
			return nil, cgfBindingBad("physical dataSize or range")
		}
		s.info.Stream = PhysicalSpan{s.info.SourceChunk.Offset + 40, uint32(n)}
		copy(s.info.Header40Raw[:], p[:40])
		for j := 0; j < i; j++ {
			if b.slots[j].info.Present && b.slots[j].info.ArchivedChunkID == s.info.ArchivedChunkID {
				s.blob = b.slots[j].blob
				break
			}
		}
		if s.blob == nil {
			if uint64(b.uniqueStreamBytes)+uint64(n) > MaxCGFBytes {
				return nil, cgfBindingUnsupported("aggregate unique stream byte budget")
			}
			// parsePhysicalBlobOwned does not mutate input. Here ownership of this
			// view is shared immutable with CGF, not exclusive or caller-mutable.
			// The subspan keeps the original complete backing allocation alive.
			s.blob, err = parsePhysicalBlobOwned(p[40 : 40+int(n)])
			if err != nil {
				return nil, fmt.Errorf("%w: slot %d: %w", ErrCGFBinding, i, err)
			}
			b.uniqueStreamBytes += int(n)
		}
		s.info.Present = true
		present++
	}
	if present == 0 && !permitEmptyForProfileValidation {
		return nil, cgfBindingUnsupported("at least one referenced physical stream required")
	}
	return b, nil
}

func (b *CGFBinding) Container() *CGF        { return b.container }
func (b *CGFBinding) Node() CGFNodeBinding   { return b.node }
func (b *CGFBinding) UniqueStreamBytes() int { return b.uniqueStreamBytes }
func (b *CGFBinding) Slot(slot int) (CGFPhysicsSlot, error) {
	if slot < 0 || slot >= len(b.slots) {
		return CGFPhysicsSlot{}, ErrCGFBinding
	}
	return b.slots[slot].info, nil
}
func (b *CGFBinding) Physical(slot int) (*PhysicalBlob, bool, error) {
	if slot < 0 || slot >= len(b.slots) {
		return nil, false, ErrCGFBinding
	}
	return b.slots[slot].blob, b.slots[slot].info.Present, nil
}
