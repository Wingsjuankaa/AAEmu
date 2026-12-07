package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"unsafe"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const (
	MaxVoxelPhysicalCatalogBytes  = 128 * 1024 * 1024
	MaxVoxelPhysicalCatalogModels = 10_000
	voxelPhysicalCatalogHeader    = 32
	voxelPhysicalCatalogRow       = 488
	voxelPhysicalCatalogStreamRow = 40
)

var ErrVoxelPhysicalCatalog = errors.New("invalid voxel physical catalog lab")
var voxelPhysicalCatalogMagic = [8]byte{'A', 'A', '1', '0', 'V', 'P', 'H', 0}

// A private immutable pack and one fixed PhysicalBlob descriptor per unique
// stream. Source CGFs, cell headers, visuals and caller model pointers are not
// retained. This is an offline/lab format, not a native World registration.
type VoxelPhysicalCatalogLab struct {
	data              []byte
	blobs             []PhysicalBlob
	models, directory uint32
	inputSHA          [32]byte
}

type VoxelPhysicalCatalogModelLab struct {
	catalog *VoxelPhysicalCatalogLab
	row     uint32
}

func voxelCatalogBad(s string) error { return fmt.Errorf("%w: %s", ErrVoxelPhysicalCatalog, s) }

func LoadVoxelPhysicalCatalogLab(path, expectedSHA string) (*VoxelPhysicalCatalogLab, error) {
	b, e := asset.Read(path, expectedSHA, MaxVoxelPhysicalCatalogBytes)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrVoxelPhysicalCatalog, e)
	}
	return parseVoxelPhysicalCatalogOwned(b)
}

func parseVoxelPhysicalCatalogOwned(b []byte) (*VoxelPhysicalCatalogLab, error) {
	if len(b) < voxelPhysicalCatalogHeader || len(b) > MaxVoxelPhysicalCatalogBytes || !bytes.Equal(b[:8], voxelPhysicalCatalogMagic[:]) || catalogWord(b, 8) != 1 || catalogWord(b, 20) != 32 {
		return nil, voxelCatalogBad("header/version/budget")
	}
	m, n := catalogWord(b, 12), catalogWord(b, 16)
	dir := uint64(32) + uint64(m)*voxelPhysicalCatalogRow
	payload := dir + uint64(n)*voxelPhysicalCatalogStreamRow
	if m > MaxVoxelPhysicalCatalogModels || n > m || (m > 0 && n == 0) || dir != uint64(catalogWord(b, 24)) || payload != uint64(catalogWord(b, 28)) || payload > uint64(len(b)) {
		return nil, voxelCatalogBad("directory/count/range")
	}
	c := &VoxelPhysicalCatalogLab{data: b, models: m, directory: uint32(dir), blobs: make([]PhysicalBlob, n)}
	hashes := make(map[[32]byte]bool, n)
	cursor := payload
	for i := uint32(0); i < n; i++ {
		r := b[int(dir)+int(i)*40:]
		var want [32]byte
		copy(want[:], r[:32])
		off, size := catalogWord(r, 32), catalogWord(r, 36)
		if uint64(off) != cursor || size == 0 || size > MaxPhysicalBlobBytes || uint64(size) > uint64(len(b))-cursor || hashes[want] {
			return nil, voxelCatalogBad("canonical stream range/hash uniqueness")
		}
		p, e := parsePhysicalVoxelMeshOwned(b[off : off+size : off+size])
		if e != nil {
			return nil, fmt.Errorf("%w: %w", ErrVoxelPhysicalCatalog, e)
		}
		if p.inputSHA != want {
			return nil, voxelCatalogBad("stream SHA256")
		}
		c.blobs[i] = *p
		hashes[want] = true
		cursor += uint64(size)
	}
	if cursor != uint64(len(b)) {
		return nil, voxelCatalogBad("exact EOF")
	}
	seen := uint32(0)
	sources := make(map[[32]byte]VoxelPhysicalMeshProvenance, m)
	for i := uint32(0); i < m; i++ {
		r := b[32+int(i)*488 : 32+int(i+1)*488]
		if catalogWord(r, 476) != uint32(PhysicalNativeEligibilityUnknown) {
			return nil, voxelCatalogBad("native eligibility must remain unknown")
		}
		v := voxelCatalogProvenance(r)
		if e := validateVoxelCatalogProvenance(v); e != nil {
			return nil, e
		}
		ref := catalogWord(r, 480)
		if ref >= n || ref > seen {
			return nil, voxelCatalogBad("first-use stream reference")
		}
		if ref == seen {
			seen++
		}
		p := &c.blobs[ref]
		if v.PhysicalStreamSHA256 != p.inputSHA || int(v.PhysicalStream.Size) != len(p.data) {
			return nil, voxelCatalogBad("source stream identity")
		}
		if old, ok := sources[v.SourceCGFSHA256]; ok && old != v {
			return nil, voxelCatalogBad("conflicting provenance for same CGF")
		}
		sources[v.SourceCGFSHA256] = v
	}
	if seen != n {
		return nil, voxelCatalogBad("unreferenced stream")
	}
	c.inputSHA = sha256.Sum256(b)
	return c, nil
}

func validateVoxelCatalogProvenance(v VoxelPhysicalMeshProvenance) error {
	h := v.SourceHeader
	if v.SourceCGFBytes < 24 || v.SourceCGFBytes > MaxCGFBytes || h.Magic != ([8]byte{'C', 'r', 'y', 'T', 'e', 'k', 0, 0}) || h.FileType != 0xffff0000 || h.Version != 0x745 || h.TableOffset < 20 || v.SourceCGFChunkCount < 3 || v.SourceCGFChunkCount > MaxCGFChunks || v.NodeChunkRow >= v.SourceCGFChunkCount || uint64(h.TableOffset)+4+uint64(v.SourceCGFChunkCount)*20 > uint64(v.SourceCGFBytes) {
		return voxelCatalogBad("source CGF envelope/count")
	}
	if !catalogValidChunk(v.NodeChunk, v.SourceCGFBytes, 0xcccc000b, 0x823, 220) || v.NodeChunk.Size != 220 || !catalogValidChunk(v.MeshChunk, v.SourceCGFBytes, 0xcccc0000, 0x800, 276) || v.MeshChunk.Size != 276 || !catalogValidChunk(v.PhysicalChunk, v.SourceCGFBytes, 0xcccc0018, 0x800, 40) {
		return voxelCatalogBad("source selected chunks")
	}
	if v.ArchivedMeshID <= 0 || v.ArchivedMeshID != v.MeshChunk.ID || v.ArchivedParentID > 0 || v.ArchivedMaterialID != 0 || v.ArchivedSlotIDs[0] <= 0 || v.ArchivedSlotIDs[0] != v.PhysicalChunk.ID || v.ArchivedSlotIDs[1] != 0 || v.ArchivedSlotIDs[2] != 0 || v.ArchivedSlotIDs[3] != 0 {
		return voxelCatalogBad("source Node/Mesh/slot0 references")
	}
	end := bytes.IndexByte(v.NameRaw[:], 0)
	if end <= 0 || v.NameRaw[0] == '$' || cgfBindingASCIIContains(v.NameRaw[:max(end, 0)], "physicsproxy") || cgfBindingASCIIContains(v.NameRaw[:max(end, 0)], "$collision") || cgfBindingASCIIContains(v.NameRaw[:max(end, 0)], "$physics_proxy") {
		return voxelCatalogBad("source ordinary Node name")
	}
	mapping := [12]int{0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14}
	identity := [12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}
	for i, j := range mapping {
		if v.MatrixRaw16Bits[j] != identity[i] {
			return voxelCatalogBad("source identity matrix34")
		}
	}
	if v.MeshVertexCountRaw == 0 || v.MeshVertexCountRaw > MaxPhysicalVertices || v.MeshIndexCountRaw == 0 || v.MeshIndexCountRaw%3 != 0 || uint64(v.MeshIndexCountRaw) > 3*uint64(MaxPhysicalTriangles) {
		return voxelCatalogBad("source visual counts")
	}
	if v.PhysicalStream.Size == 0 || v.PhysicalStream.Size > MaxPhysicalBlobBytes || v.PhysicalStream.Offset != v.PhysicalChunk.Offset+40 || uint64(v.PhysicalStream.Size)+40+uint64(v.PhysicalChunkSuffixBytes) != uint64(v.PhysicalChunk.Size) {
		return voxelCatalogBad("source physical extent/suffix")
	}
	r := v.PhysicalHeader40Raw[:]
	if catalogWord(r, 0) != v.PhysicalChunk.TypeRaw || catalogWord(r, 4) != v.PhysicalChunk.VersionRaw || catalogWord(r, 8) != v.PhysicalChunk.Offset || int32(catalogWord(r, 12)) != v.PhysicalChunk.ID || catalogWord(r, 16) != v.PhysicalStream.Size {
		return voxelCatalogBad("source physical header40")
	}
	selected := [3]CGFChunk{v.NodeChunk, v.MeshChunk, v.PhysicalChunk}
	dirStart, dirEnd := uint64(h.TableOffset), uint64(h.TableOffset)+4+uint64(v.SourceCGFChunkCount)*20
	for i, a := range selected {
		lo, hi := uint64(a.Offset), uint64(a.Offset)+uint64(a.Size)
		if a.TableRow >= v.SourceCGFChunkCount || (lo < dirEnd && dirStart < hi) {
			return voxelCatalogBad("source chunk/table overlap")
		}
		for j := 0; j < i; j++ {
			b := selected[j]
			if a.ID == b.ID || a.TableRow == b.TableRow || (lo < uint64(b.Offset)+uint64(b.Size) && uint64(b.Offset) < hi) {
				return voxelCatalogBad("source selected identity/overlap")
			}
		}
	}
	if v.NativeEligibility != PhysicalNativeEligibilityUnknown {
		return voxelCatalogBad("source eligibility")
	}
	return nil
}

func voxelCatalogProvenance(b []byte) (v VoxelPhysicalMeshProvenance) {
	copy(v.SourceCGFSHA256[:], b[:32])
	v.SourceCGFBytes = catalogWord(b, 32)
	copy(v.SourceHeader.Magic[:], b[36:44])
	v.SourceHeader.FileType = catalogWord(b, 44)
	v.SourceHeader.Version = catalogWord(b, 48)
	v.SourceHeader.TableOffset = catalogWord(b, 52)
	v.NodeChunkRow = catalogWord(b, 56)
	v.NodeChunk = catalogChunk(b[60:])
	v.MeshChunk = catalogChunk(b[84:])
	v.PhysicalChunk = catalogChunk(b[108:])
	copy(v.NodeSHA256[:], b[132:164])
	copy(v.MeshSHA256[:], b[164:196])
	copy(v.PhysicalChunkSHA256[:], b[196:228])
	v.ArchivedMeshID = int32(catalogWord(b, 228))
	v.ArchivedParentID = int32(catalogWord(b, 232))
	v.ArchivedMaterialID = int32(catalogWord(b, 236))
	copy(v.NameRaw[:], b[240:304])
	for i := range v.MatrixRaw16Bits {
		v.MatrixRaw16Bits[i] = catalogWord(b, 304+i*4)
	}
	for i := range v.ArchivedSlotIDs {
		v.ArchivedSlotIDs[i] = int32(catalogWord(b, 368+i*4))
	}
	v.MeshVertexCountRaw = catalogWord(b, 384)
	v.MeshIndexCountRaw = catalogWord(b, 388)
	copy(v.PhysicalHeader40Raw[:], b[392:432])
	v.PhysicalStream = PhysicalSpan{catalogWord(b, 432), catalogWord(b, 436)}
	copy(v.PhysicalStreamSHA256[:], b[440:472])
	v.PhysicalChunkSuffixBytes = catalogWord(b, 472)
	v.NativeEligibility = PhysicalNativeEligibility(catalogWord(b, 476))
	v.SourceCGFChunkCount = catalogWord(b, 484)
	return
}

func voxelCatalogPutProvenance(b []byte, v VoxelPhysicalMeshProvenance) {
	copy(b[:32], v.SourceCGFSHA256[:])
	catalogPut(b, 32, v.SourceCGFBytes)
	copy(b[36:44], v.SourceHeader.Magic[:])
	catalogPut(b, 44, v.SourceHeader.FileType)
	catalogPut(b, 48, v.SourceHeader.Version)
	catalogPut(b, 52, v.SourceHeader.TableOffset)
	catalogPut(b, 56, v.NodeChunkRow)
	catalogPutChunk(b[60:], v.NodeChunk)
	catalogPutChunk(b[84:], v.MeshChunk)
	catalogPutChunk(b[108:], v.PhysicalChunk)
	copy(b[132:164], v.NodeSHA256[:])
	copy(b[164:196], v.MeshSHA256[:])
	copy(b[196:228], v.PhysicalChunkSHA256[:])
	catalogPut(b, 228, uint32(v.ArchivedMeshID))
	catalogPut(b, 232, uint32(v.ArchivedParentID))
	catalogPut(b, 236, uint32(v.ArchivedMaterialID))
	copy(b[240:304], v.NameRaw[:])
	for i, w := range v.MatrixRaw16Bits {
		catalogPut(b, 304+i*4, w)
	}
	for i, w := range v.ArchivedSlotIDs {
		catalogPut(b, 368+i*4, uint32(w))
	}
	catalogPut(b, 384, v.MeshVertexCountRaw)
	catalogPut(b, 388, v.MeshIndexCountRaw)
	copy(b[392:432], v.PhysicalHeader40Raw[:])
	catalogPut(b, 432, v.PhysicalStream.Offset)
	catalogPut(b, 436, v.PhysicalStream.Size)
	copy(b[440:472], v.PhysicalStreamSHA256[:])
	catalogPut(b, 472, v.PhysicalChunkSuffixBytes)
	catalogPut(b, 476, uint32(v.NativeEligibility))
	catalogPut(b, 484, v.SourceCGFChunkCount)
}

func (c *VoxelPhysicalCatalogLab) ModelCount() int {
	if c == nil {
		return 0
	}
	return int(c.models)
}
func (c *VoxelPhysicalCatalogLab) StreamCount() int {
	if c == nil {
		return 0
	}
	return len(c.blobs)
}
func (c *VoxelPhysicalCatalogLab) InputBytes() int {
	if c == nil {
		return 0
	}
	return len(c.data)
}
func (c *VoxelPhysicalCatalogLab) IndexBytes() int {
	if c == nil {
		return 0
	}
	return len(c.blobs) * int(unsafe.Sizeof(PhysicalBlob{}))
}
func (c *VoxelPhysicalCatalogLab) InputSHA256() string {
	if c == nil {
		return ""
	}
	return hex.EncodeToString(c.inputSHA[:])
}
func (c *VoxelPhysicalCatalogLab) Model(row int) (VoxelPhysicalCatalogModelLab, error) {
	if c == nil || row < 0 || row >= int(c.models) {
		return VoxelPhysicalCatalogModelLab{}, ErrVoxelPhysicalCatalog
	}
	return VoxelPhysicalCatalogModelLab{c, uint32(row)}, nil
}
func (m VoxelPhysicalCatalogModelLab) record() []byte {
	if m.catalog == nil || m.row >= m.catalog.models {
		return nil
	}
	at := 32 + int(m.row)*488
	return m.catalog.data[at : at+488]
}
func (m VoxelPhysicalCatalogModelLab) Provenance() (VoxelPhysicalMeshProvenance, error) {
	b := m.record()
	if b == nil {
		return VoxelPhysicalMeshProvenance{}, ErrVoxelPhysicalCatalog
	}
	return voxelCatalogProvenance(b), nil
}
func (m VoxelPhysicalCatalogModelLab) Physical() (*PhysicalBlob, error) {
	b := m.record()
	if b == nil {
		return nil, ErrVoxelPhysicalCatalog
	}
	return &m.catalog.blobs[catalogWord(b, 480)], nil
}
func (m VoxelPhysicalCatalogModelLab) StorageSpan() (PhysicalSpan, error) {
	b := m.record()
	if b == nil {
		return PhysicalSpan{}, ErrVoxelPhysicalCatalog
	}
	r := m.catalog.data[int(m.catalog.directory)+int(catalogWord(b, 480))*40:]
	return PhysicalSpan{catalogWord(r, 32), catalogWord(r, 36)}, nil
}
func (c *VoxelPhysicalCatalogLab) WriteTo(w io.Writer) (int64, error) {
	if c == nil || w == nil {
		return 0, ErrVoxelPhysicalCatalog
	}
	var scratch [32768]byte
	var total int64
	for at := 0; at < len(c.data); {
		n := copy(scratch[:], c.data[at:])
		written, e := w.Write(scratch[:n])
		if written < 0 || written > n {
			return total, io.ErrShortWrite
		}
		total += int64(written)
		if e != nil {
			return total, e
		}
		if written != n {
			return total, io.ErrShortWrite
		}
		at += n
	}
	return total, nil
}
