package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
	"unsafe"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

// These are offline laboratory budgets, not CryEngine limits.
const (
	MaxPhysicalCatalogBytes    = 128 * 1024 * 1024
	MaxPhysicalCatalogModels   = 10_000
	MaxPhysicalCatalogKeyBytes = 1024
	physicalCatalogHeader      = 32
	physicalCatalogRow         = 628
	physicalCatalogStreamRow   = 40
)

var ErrPhysicalCatalog = errors.New("invalid physical model catalog")
var physicalCatalogMagic = [8]byte{'A', 'A', '1', '0', 'P', 'H', 'Y', 0}

// ArchivedPhysicalModel is the common, read-only physical consumer profile.
// It deliberately excludes the visual CGF Container and arbitrary CopyChunk.
type ArchivedPhysicalModel interface {
	Node() CGFNodeBinding
	Slot(int) (CGFPhysicsSlot, error)
	Physical(int) (*PhysicalBlob, bool, error)
}

var _ ArchivedPhysicalModel = (*CGFBinding)(nil)
var _ ArchivedPhysicalModel = PhysicalCatalogModel{}

// Key is an explicit caller-supplied identity (normally the archive path).
// Path is used only during compilation and is never retained in the pack.
type PhysicalCatalogSource struct{ Key, Path, SHA256 string }
type PhysicalCatalogSourceInfo struct {
	Key    string
	SHA256 [32]byte
	Bytes  uint32
	Header CGFHeader
}

// PhysicalCatalog retains one private pack allocation and one fixed-size
// PhysicalBlob descriptor per unique stream. No CGF or mutable slice escapes.
// A returned blob may retain the complete pack, but never the original CGF.
type PhysicalCatalog struct {
	data              []byte
	blobs             []PhysicalBlob
	models, directory uint32
	inputSHA          [32]byte
}

// PhysicalCatalogModel is a cheap immutable view; it does not own another index.
type PhysicalCatalogModel struct {
	catalog *PhysicalCatalog
	row     uint32
}

func catalogBad(reason string) error        { return fmt.Errorf("%w: %s", ErrPhysicalCatalog, reason) }
func catalogWord(b []byte, at int) uint32   { return binary.LittleEndian.Uint32(b[at:]) }
func catalogPut(b []byte, at int, v uint32) { binary.LittleEndian.PutUint32(b[at:], v) }
func catalogChunk(b []byte) CGFChunk {
	return CGFChunk{TableRow: catalogWord(b, 0), TypeRaw: catalogWord(b, 4), VersionRaw: catalogWord(b, 8), ID: int32(catalogWord(b, 12)), Offset: catalogWord(b, 16), Size: catalogWord(b, 20)}
}
func catalogPutChunk(b []byte, c CGFChunk) {
	for i, v := range [...]uint32{c.TableRow, c.TypeRaw, c.VersionRaw, uint32(c.ID), c.Offset, c.Size} {
		catalogPut(b, 4*i, v)
	}
}
func catalogNode(b []byte) CGFNodeBinding {
	n := CGFNodeBinding{NodeChunk: catalogChunk(b), MeshChunk: catalogChunk(b[24:]), MaterialChunk: catalogChunk(b[48:])}
	copy(n.NameRaw[:], b[72:136])
	n.ArchivedMeshID = int32(catalogWord(b, 136))
	n.ArchivedParentID = int32(catalogWord(b, 140))
	n.ArchivedMaterialID = int32(catalogWord(b, 144))
	for i := range n.LocalMatrix34Bits {
		n.LocalMatrix34Bits[i] = catalogWord(b, 148+4*i)
	}
	return n
}
func catalogPutNode(b []byte, n CGFNodeBinding) {
	catalogPutChunk(b, n.NodeChunk)
	catalogPutChunk(b[24:], n.MeshChunk)
	catalogPutChunk(b[48:], n.MaterialChunk)
	copy(b[72:136], n.NameRaw[:])
	catalogPut(b, 136, uint32(n.ArchivedMeshID))
	catalogPut(b, 140, uint32(n.ArchivedParentID))
	catalogPut(b, 144, uint32(n.ArchivedMaterialID))
	for i, v := range n.LocalMatrix34Bits {
		catalogPut(b, 148+4*i, v)
	}
}
func catalogSlot(b []byte) CGFPhysicsSlot {
	s := CGFPhysicsSlot{Slot: catalogWord(b, 0), RegistrationType: catalogWord(b, 4), ArchivedChunkID: int32(catalogWord(b, 8)), Present: catalogWord(b, 12) == 1, SourceChunk: catalogChunk(b[16:]), Stream: PhysicalSpan{catalogWord(b, 40), catalogWord(b, 44)}}
	copy(s.Header40Raw[:], b[48:88])
	return s
}
func catalogPutSlot(b []byte, s CGFPhysicsSlot, index uint32) {
	catalogPut(b, 0, s.Slot)
	catalogPut(b, 4, s.RegistrationType)
	catalogPut(b, 8, uint32(s.ArchivedChunkID))
	if s.Present {
		catalogPut(b, 12, 1)
	}
	catalogPutChunk(b[16:], s.SourceChunk)
	catalogPut(b, 40, s.Stream.Offset)
	catalogPut(b, 44, s.Stream.Size)
	copy(b[48:88], s.Header40Raw[:])
	catalogPut(b, 88, index)
}

// CompilePhysicalCatalog verifies and processes one CGF at a time. Only its
// selected physical bytes and detached provenance survive the append helper.
// Source order and slot order define the deterministic canonical pack order.
func CompilePhysicalCatalog(sources []PhysicalCatalogSource) (*PhysicalCatalog, error) {
	if len(sources) == 0 || len(sources) > MaxPhysicalCatalogModels {
		return nil, catalogBad("model count budget")
	}
	b := make([]byte, physicalCatalogHeader+physicalCatalogRow*len(sources))
	copy(b, physicalCatalogMagic[:])
	catalogPut(b, 8, 1)
	catalogPut(b, 12, uint32(len(sources)))
	keys := make(map[string]bool, len(sources))
	streams := make(map[[32]byte]uint32)
	var directory []byte
	for i, s := range sources {
		if len(s.Key) == 0 || len(s.Key) > MaxPhysicalCatalogKeyBytes || !utf8.ValidString(s.Key) || keys[s.Key] {
			return nil, catalogBad("unique UTF-8 key required within budget")
		}
		keys[s.Key] = true
		var err error
		b, directory, err = appendPhysicalCatalogSource(b, directory, streams, i, s)
		if err != nil {
			return nil, err
		}
	}
	if len(b)+len(directory) > MaxPhysicalCatalogBytes {
		return nil, catalogBad("pack byte budget")
	}
	catalogPut(b, 16, uint32(len(directory)/physicalCatalogStreamRow))
	catalogPut(b, 20, uint32(len(b)))
	b = append(b, directory...)
	catalogPut(b, 24, uint32(len(b)))
	return parsePhysicalCatalogOwned(b)
}
func appendPhysicalCatalogSource(b, directory []byte, streams map[[32]byte]uint32, row int, s PhysicalCatalogSource) ([]byte, []byte, error) {
	bound, err := LoadCGFBinding(s.Path, s.SHA256)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: model %d: %w", ErrPhysicalCatalog, row, err)
	}
	base := physicalCatalogHeader + row*physicalCatalogRow
	if len(b)+len(s.Key)+len(directory) > MaxPhysicalCatalogBytes {
		return nil, nil, catalogBad("key byte budget")
	}
	catalogPut(b, base, uint32(len(b)))
	catalogPut(b, base+4, uint32(len(s.Key)))
	copy(b[base+8:base+40], bound.container.inputSHA[:])
	catalogPut(b, base+40, uint32(bound.container.InputBytes()))
	copy(b[base+44:base+64], bound.container.data[:20])
	catalogPutNode(b[base+64:], bound.Node())
	b = append(b, s.Key...)
	for slot := 0; slot < 4; slot++ {
		info, _ := bound.Slot(slot)
		index := uint32(0xffffffff)
		if info.Present {
			p, _, _ := bound.Physical(slot)
			var exists bool
			index, exists = streams[p.inputSHA]
			if exists {
				d := directory[int(index)*physicalCatalogStreamRow:]
				off, size := catalogWord(d, 32), catalogWord(d, 36)
				if !bytes.Equal(b[off:off+size], p.data) {
					return nil, nil, catalogBad("SHA collision")
				}
			} else {
				if uint64(len(b))+uint64(len(p.data))+uint64(len(directory))+physicalCatalogStreamRow > MaxPhysicalCatalogBytes {
					return nil, nil, catalogBad("stream byte budget")
				}
				index = uint32(len(directory) / physicalCatalogStreamRow)
				streams[p.inputSHA] = index
				d := make([]byte, physicalCatalogStreamRow)
				copy(d, p.inputSHA[:])
				catalogPut(d, 32, uint32(len(b)))
				catalogPut(d, 36, uint32(len(p.data)))
				directory = append(directory, d...)
				b = append(b, p.data...)
			}
		}
		catalogPutSlot(b[base+260+slot*92:], info, index)
	}
	return b, directory, nil
}

func LoadPhysicalCatalog(path, expectedSHA string) (*PhysicalCatalog, error) {
	b, e := asset.Read(path, expectedSHA, MaxPhysicalCatalogBytes)
	if e != nil {
		return nil, fmt.Errorf("%w: %w", ErrPhysicalCatalog, e)
	}
	return parsePhysicalCatalogOwned(b)
}

// Only private owned buffers reach this parser. Stream subspans are immutable
// shared views with their capacity clipped at the exact stream boundary.
func parsePhysicalCatalogOwned(b []byte) (*PhysicalCatalog, error) {
	if len(b) < physicalCatalogHeader || len(b) > MaxPhysicalCatalogBytes || !bytes.Equal(b[:8], physicalCatalogMagic[:]) || catalogWord(b, 8) != 1 || catalogWord(b, 24) != uint32(len(b)) || catalogWord(b, 28) != 0 {
		return nil, catalogBad("header/version/EOF")
	}
	m, n, dir := catalogWord(b, 12), catalogWord(b, 16), catalogWord(b, 20)
	start := uint64(physicalCatalogHeader) + uint64(m)*physicalCatalogRow
	if m == 0 || m > MaxPhysicalCatalogModels || n == 0 || n > 4*m || start > uint64(dir) || uint64(dir)+uint64(n)*physicalCatalogStreamRow != uint64(len(b)) {
		return nil, catalogBad("directory/count/range")
	}
	c := &PhysicalCatalog{data: b, models: m, directory: dir, blobs: make([]PhysicalBlob, n)}
	keys := make(map[string]bool, m)
	hashes := make(map[[32]byte]bool, n)
	sources := make(map[[32]byte]uint32, m)
	cursor := uint32(start)
	seen := uint32(0)
	for row := uint32(0); row < m; row++ {
		r := b[physicalCatalogHeader+int(row)*physicalCatalogRow:]
		keyAt, keySize := catalogWord(r, 0), catalogWord(r, 4)
		if keyAt != cursor || keySize == 0 || keySize > MaxPhysicalCatalogKeyBytes || uint64(cursor)+uint64(keySize) > uint64(dir) {
			return nil, catalogBad("key range/order")
		}
		key := string(b[cursor : cursor+keySize])
		if !utf8.ValidString(key) || keys[key] {
			return nil, catalogBad("duplicate or invalid key")
		}
		keys[key] = true
		cursor += keySize
		if err := catalogValidateProvenance(r); err != nil {
			return nil, err
		}
		present := 0
		for slot := 0; slot < 4; slot++ {
			sr := r[260+slot*92:]
			s := catalogSlot(sr)
			index := catalogWord(sr, 88)
			if s.Slot != uint32(slot) || s.RegistrationType != 0x1000+uint32(slot) || catalogWord(sr, 12) > 1 {
				return nil, catalogBad("slot identity/presence")
			}
			if !s.Present {
				if s.ArchivedChunkID > 0 || s.SourceChunk != (CGFChunk{}) || s.Stream != (PhysicalSpan{}) || s.Header40Raw != ([40]byte{}) || index != 0xffffffff {
					return nil, catalogBad("absent slot metadata")
				}
				continue
			}
			present++
			if index >= n || index > seen {
				return nil, catalogBad("stream index/order")
			}
			d := b[dir+index*physicalCatalogStreamRow:]
			off, size := catalogWord(d, 32), catalogWord(d, 36)
			if size == 0 || size > MaxPhysicalBlobBytes || uint64(off)+uint64(size) > uint64(dir) {
				return nil, catalogBad("stream range")
			}
			if err := catalogValidateSlot(s, catalogWord(r, 40), size); err != nil {
				return nil, err
			}
			for j := 0; j < slot; j++ {
				old := r[260+j*92:]
				if int32(catalogWord(old, 8)) == s.ArchivedChunkID && (!bytes.Equal(old[8:88], sr[8:88]) || catalogWord(old, 88) != index) {
					return nil, catalogBad("inconsistent repeated chunk reference")
				}
			}
			if index == seen {
				if off != cursor {
					return nil, catalogBad("stream offset/order")
				}
				var h [32]byte
				copy(h[:], d[:32])
				if hashes[h] {
					return nil, catalogBad("duplicate stream SHA")
				}
				hashes[h] = true
				p, e := parsePhysicalBlobOwned(b[off : off+size : off+size])
				if e != nil {
					return nil, fmt.Errorf("%w: %w", ErrPhysicalCatalog, e)
				}
				if p.inputSHA != h {
					return nil, catalogBad("stream SHA mismatch")
				}
				c.blobs[index] = *p
				cursor += size
				seen++
			}
		}
		if present == 0 {
			return nil, catalogBad("at least one physical stream per model required")
		}
		if err := catalogValidateSelectedChunks(r); err != nil {
			return nil, err
		}
		var sourceSHA [32]byte
		copy(sourceSHA[:], r[8:40])
		if previous, ok := sources[sourceSHA]; ok {
			old := b[physicalCatalogHeader+int(previous)*physicalCatalogRow:]
			if !bytes.Equal(r[8:physicalCatalogRow], old[8:physicalCatalogRow]) {
				return nil, catalogBad("conflicting repeated source SHA provenance")
			}
		} else {
			sources[sourceSHA] = row
		}
	}
	if cursor != dir || seen != n {
		return nil, catalogBad("unreferenced bytes/streams")
	}
	c.inputSHA = sha256.Sum256(b)
	return c, nil
}

func catalogValidChunk(c CGFChunk, sourceBytes uint32, kind, version, size uint32) bool {
	return c.TableRow < MaxCGFChunks && c.TypeRaw == kind && c.VersionRaw == version && c.Offset >= 20 && c.Size >= size && uint64(c.Offset)+uint64(c.Size) <= uint64(sourceBytes)
}
func catalogValidateProvenance(r []byte) error {
	size := catalogWord(r, 40)
	h := r[44:64]
	node := catalogNode(r[64:])
	if size < 20 || size > MaxCGFBytes || !bytes.Equal(h[:8], []byte{'C', 'r', 'y', 'T', 'e', 'k', 0, 0}) || catalogWord(h, 8) != 0xffff0000 || (catalogWord(h, 12) != 0x744 && catalogWord(h, 12) != 0x745) || catalogWord(h, 16) < 20 || uint64(catalogWord(h, 16))+4 > uint64(size) {
		return catalogBad("source CGF envelope")
	}
	if !catalogValidChunk(node.NodeChunk, size, 0xcccc000b, 0x823, 220) || node.NodeChunk.Size != 220 || !catalogValidChunk(node.MeshChunk, size, 0xcccc0000, 0x800, 276) || node.MeshChunk.Size != 276 || !catalogValidChunk(node.MaterialChunk, size, 0xcccc0014, 0x800, 424) || node.MaterialChunk.Size != 424 || node.ArchivedMeshID <= 0 || node.ArchivedMaterialID <= 0 || node.ArchivedMeshID != node.MeshChunk.ID || node.ArchivedMaterialID != node.MaterialChunk.ID || node.ArchivedParentID > 0 {
		return catalogBad("Node/reference profile")
	}
	end := bytes.IndexByte(node.NameRaw[:], 0)
	if end < 0 {
		return catalogBad("Node name")
	}
	name := node.NameRaw[:end]
	if len(name) > 0 && name[0] == '$' || cgfBindingASCIIContains(name, "physicsproxy") || cgfBindingASCIIContains(name, "$collision") || cgfBindingASCIIContains(name, "$physics_proxy") {
		return catalogBad("proxy Node profile")
	}
	if node.LocalMatrix34Bits != ([12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}) {
		return catalogBad("matrix profile")
	}
	return nil
}
func catalogValidateSlot(s CGFPhysicsSlot, sourceBytes, size uint32) error {
	h := s.Header40Raw[:]
	if !catalogValidChunk(s.SourceChunk, sourceBytes, 0xcccc0018, 0x800, 40) || s.ArchivedChunkID <= 0 || s.ArchivedChunkID != s.SourceChunk.ID || s.Stream.Offset != s.SourceChunk.Offset+40 || s.Stream.Size != size || uint64(size)+40 > uint64(s.SourceChunk.Size) || catalogWord(h, 0) != s.SourceChunk.TypeRaw || catalogWord(h, 4) != s.SourceChunk.VersionRaw || catalogWord(h, 8) != s.SourceChunk.Offset || int32(catalogWord(h, 12)) != s.SourceChunk.ID || catalogWord(h, 16) != size {
		return catalogBad("physical slot provenance")
	}
	return nil
}

// A real CGF has unique signed IDs and table rows. Repeated slots may select
// the same chunk, but may not assign conflicting descriptors to that identity.
// Equal original offsets also imply the same selected embedded chunk header.
func catalogValidateSelectedChunks(r []byte) error {
	n := catalogNode(r[64:])
	chunks := [7]CGFChunk{n.NodeChunk, n.MeshChunk, n.MaterialChunk}
	count := 3
	for slot := 0; slot < 4; slot++ {
		s := catalogSlot(r[260+slot*92:])
		if s.Present {
			chunks[count] = s.SourceChunk
			count++
		}
	}
	width := uint64(16)
	if catalogWord(r, 56) == 0x745 {
		width = 20
	}
	for i := 0; i < count; i++ {
		c := chunks[i]
		if uint64(catalogWord(r, 60))+4+(uint64(c.TableRow)+1)*width > uint64(catalogWord(r, 40)) {
			return catalogBad("source directory row range")
		}
		for j := 0; j < i; j++ {
			old := chunks[j]
			if (c.ID == old.ID || c.TableRow == old.TableRow || c.Offset == old.Offset) && c != old {
				return catalogBad("conflicting selected chunk identity")
			}
		}
	}
	return nil
}

func (c *PhysicalCatalog) ModelCount() int {
	if c == nil {
		return 0
	}
	return int(c.models)
}
func (c *PhysicalCatalog) StreamCount() int {
	if c == nil {
		return 0
	}
	return len(c.blobs)
}
func (c *PhysicalCatalog) InputBytes() int {
	if c == nil {
		return 0
	}
	return len(c.data)
}
func (c *PhysicalCatalog) InputSHA256() string {
	if c == nil {
		return ""
	}
	return hex.EncodeToString(c.inputSHA[:])
}

// IndexBytes counts fixed PhysicalBlob descriptors only; serialized metadata is
// already included in InputBytes. This is not total Go heap/RSS or Zone memory.
func (c *PhysicalCatalog) IndexBytes() int {
	if c == nil {
		return 0
	}
	return len(c.blobs) * int(unsafe.Sizeof(PhysicalBlob{}))
}
func (c *PhysicalCatalog) Model(row int) (PhysicalCatalogModel, error) {
	if c == nil || row < 0 || row >= int(c.models) {
		return PhysicalCatalogModel{}, ErrPhysicalCatalog
	}
	return PhysicalCatalogModel{c, uint32(row)}, nil
}
func (m PhysicalCatalogModel) record() []byte {
	if m.catalog == nil || m.row >= m.catalog.models {
		return nil
	}
	return m.catalog.data[physicalCatalogHeader+int(m.row)*physicalCatalogRow:]
}
func (m PhysicalCatalogModel) Source() (PhysicalCatalogSourceInfo, error) {
	r := m.record()
	if r == nil {
		return PhysicalCatalogSourceInfo{}, ErrPhysicalCatalog
	}
	s := PhysicalCatalogSourceInfo{Key: string(m.catalog.data[catalogWord(r, 0) : catalogWord(r, 0)+catalogWord(r, 4)]), Bytes: catalogWord(r, 40)}
	copy(s.SHA256[:], r[8:40])
	copy(s.Header.Magic[:], r[44:52])
	s.Header.FileType = catalogWord(r, 52)
	s.Header.Version = catalogWord(r, 56)
	s.Header.TableOffset = catalogWord(r, 60)
	return s, nil
}
func (m PhysicalCatalogModel) Node() CGFNodeBinding {
	r := m.record()
	if r == nil {
		return CGFNodeBinding{}
	}
	return catalogNode(r[64:])
}
func (m PhysicalCatalogModel) Slot(slot int) (CGFPhysicsSlot, error) {
	r := m.record()
	if r == nil || slot < 0 || slot >= 4 {
		return CGFPhysicsSlot{}, ErrPhysicalCatalog
	}
	return catalogSlot(r[260+slot*92:]), nil
}
func (m PhysicalCatalogModel) Physical(slot int) (*PhysicalBlob, bool, error) {
	r := m.record()
	if r == nil || slot < 0 || slot >= 4 {
		return nil, false, ErrPhysicalCatalog
	}
	sr := r[260+slot*92:]
	if catalogWord(sr, 12) == 0 {
		return nil, false, nil
	}
	return &m.catalog.blobs[catalogWord(sr, 88)], true, nil
}

// StorageSpan is pack-relative. Slot.Stream always retains CGF-file offsets.
func (m PhysicalCatalogModel) StorageSpan(slot int) (PhysicalSpan, bool, error) {
	r := m.record()
	if r == nil || slot < 0 || slot >= 4 {
		return PhysicalSpan{}, false, ErrPhysicalCatalog
	}
	sr := r[260+slot*92:]
	if catalogWord(sr, 12) == 0 {
		return PhysicalSpan{}, false, nil
	}
	d := m.catalog.data[m.catalog.directory+catalogWord(sr, 88)*physicalCatalogStreamRow:]
	return PhysicalSpan{catalogWord(d, 32), catalogWord(d, 36)}, true, nil
}

// WriteTo copies through a scratch buffer, including for arbitrary writers;
// neither the catalog nor a source CGF allocation is passed to caller code.
func (c *PhysicalCatalog) WriteTo(w io.Writer) (int64, error) {
	if c == nil {
		return 0, ErrPhysicalCatalog
	}
	var scratch [32 * 1024]byte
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
