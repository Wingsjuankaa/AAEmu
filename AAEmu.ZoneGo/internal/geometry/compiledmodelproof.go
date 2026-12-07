package geometry

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
)

const compiledModelProofHeader = 80
const compiledModelProofRow = 44

var compiledModelProofMagic = [8]byte{'A', 'A', '1', '0', 'C', 'M', 'P', 0}
var ErrCompiledModelMetadataProof = errors.New("invalid compiled model metadata proof")

// This is a compact metadata ledger, never a sparse or reconstructed CGF.
// Full metadata chunks and physical prefixes have distinct read contracts.
// Original source offsets remain provenance; they do not index this buffer.
type compiledModelMetadataProof struct {
	data                            []byte
	chunks                          []cgfChunkIndex
	header                          CGFHeader
	sourceSHA                       [32]byte
	sourceBytes, dirBytes, payloads uint32
}

func compiledModelProofBad(reason string) error {
	return fmt.Errorf("%w: %s", ErrCompiledModelMetadataProof, reason)
}
func compiledModelProofRetains(kind uint32) bool {
	return noGeometryRequired(kind) || kind == 0xcccc0018 || kind == 0xcccc0016
}
func compiledModelProofStoredSize(ch CGFChunk) uint32 {
	if ch.TypeRaw == 0xcccc0018 || ch.TypeRaw == 0xcccc0016 {
		return 40
	}
	return ch.Size
}

// The verified original is used only while compiling. No geometry payload or
// complete source buffer remains in the returned proof. SourceSHA is checked
// here; parsing compact metadata alone cannot reproduce omitted visual bytes.
func compileCompiledModelMetadataProof(c *CGF) (*compiledModelMetadataProof, error) {
	if c == nil || len(c.data) < 20 || len(c.data) > MaxCGFBytes || c.ChunkCount() == 0 || c.ChunkCount() > MaxCGFChunks {
		return nil, compiledModelProofBad("verified CGF/count/byte budget required")
	}
	if _, e := inspectCGFCompiledSimpleNodeMetadata(c, c.inputSHA); e != nil {
		return nil, e
	}
	p, e := compileCompiledModelMetadataLedger(c)
	if e != nil {
		return nil, e
	}
	if e = p.validateSimpleMetadataProfile(); e != nil {
		return nil, e
	}
	return p, nil
}

// The ledger preserves source metadata independently of a Node selection
// profile. Callers must validate an explicit supported binding before exposing
// it as a model. In particular the existing single-Node proof wrappers retain
// their original predicate and continue to reject compound inputs.
func compileCompiledModelMetadataLedger(c *CGF) (*compiledModelMetadataProof, error) {
	if c == nil || len(c.data) < 20 || len(c.data) > MaxCGFBytes || c.ChunkCount() == 0 || c.ChunkCount() > MaxCGFChunks {
		return nil, compiledModelProofBad("verified CGF/count/byte budget required")
	}
	if sha256.Sum256(c.data) != c.inputSHA {
		return nil, compiledModelProofBad("original source SHA changed")
	}
	if c.header.FileType != 0xffff0000 {
		return nil, compiledModelProofBad("geometry source file type required")
	}
	width := uint32(16)
	if c.header.Version == 0x745 {
		width = 20
	}
	dirBytes := uint32(4) + width*uint32(c.ChunkCount())
	count := uint32(0)
	total := uint64(compiledModelProofHeader) + uint64(dirBytes)
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if compiledModelProofRetains(ch.TypeRaw) {
			n := compiledModelProofStoredSize(ch)
			if ch.Size < n || n < 16 {
				return nil, compiledModelProofBad("retained source chunk/prefix size")
			}
			count++
			total += compiledModelProofRow + uint64(n)
		}
	}
	if count == 0 || count > MaxCGFChunks || total > MaxCGFBytes {
		return nil, compiledModelProofBad("retained metadata budget")
	}
	out := make([]byte, int(total))
	copy(out, compiledModelProofMagic[:])
	catalogPut(out, 8, 1)
	catalogPut(out, 12, uint32(len(c.data)))
	copy(out[16:48], c.inputSHA[:])
	copy(out[48:68], c.data[:20])
	catalogPut(out, 68, dirBytes)
	catalogPut(out, 72, count)
	catalogPut(out, 76, uint32(total))
	copy(out[80:80+dirBytes], c.noGeometryDirectoryBytes())
	cursor := uint32(80) + dirBytes + count*44
	payload := uint32(0)
	for table := uint32(0); table < uint32(c.ChunkCount()); table++ {
		ch, e := cgfBindingFind(c, int32(c.word(table, 12)))
		if e != nil {
			return nil, e
		}
		if !compiledModelProofRetains(ch.TypeRaw) {
			continue
		}
		n := compiledModelProofStoredSize(ch)
		raw := c.data[ch.Offset : ch.Offset+n]
		at := 80 + int(dirBytes+payload*44)
		catalogPut(out, at, table)
		catalogPut(out, at+4, cursor)
		catalogPut(out, at+8, n)
		h := sha256.Sum256(raw)
		copy(out[at+12:at+44], h[:])
		copy(out[cursor:cursor+n], raw)
		cursor += n
		payload++
	}
	return parseCompiledModelMetadataLedgerOwned(out)
}

func (p *compiledModelMetadataProof) Header() CGFHeader {
	if p == nil {
		return CGFHeader{}
	}
	return p.header
}

// InputBytes describes the original source, not the compact backing allocation.
func (p *compiledModelMetadataProof) InputBytes() int {
	if p == nil {
		return 0
	}
	return int(p.sourceBytes)
}
func (p *compiledModelMetadataProof) ChunkCount() int {
	if p == nil {
		return 0
	}
	return len(p.chunks)
}
func (p *compiledModelMetadataProof) ProofBytes() int {
	if p == nil {
		return 0
	}
	return len(p.data)
}
func (p *compiledModelMetadataProof) IndexBytes() int {
	if p == nil {
		return 0
	}
	return len(p.chunks) * 8
}
func (p *compiledModelMetadataProof) SourceSHA256() [32]byte {
	if p == nil {
		return [32]byte{}
	}
	return p.sourceSHA
}
func (p *compiledModelMetadataProof) noGeometryHeaderBytes() []byte {
	if p == nil || len(p.data) < 80 {
		return nil
	}
	return p.data[48:68:68]
}
func (p *compiledModelMetadataProof) noGeometryDirectoryBytes() []byte {
	if p == nil || len(p.data) < 80 || uint64(80)+uint64(p.dirBytes) > uint64(len(p.data)) {
		return nil
	}
	end := 80 + p.dirBytes
	return p.data[80:end:end]
}
func (p *compiledModelMetadataProof) word(row uint32, field int) uint32 {
	width := uint32(16)
	if p.header.Version == 0x745 {
		width = 20
	}
	return catalogWord(p.data, 80+4+int(row*width)+field)
}
func (p *compiledModelMetadataProof) Chunk(row int) (CGFChunk, error) {
	if p == nil || row < 0 || row >= len(p.chunks) {
		return CGFChunk{}, ErrCompiledModelMetadataProof
	}
	v := p.chunks[row]
	return CGFChunk{TableRow: v.row, TypeRaw: p.word(v.row, 0), VersionRaw: p.word(v.row, 4), ID: int32(p.word(v.row, 12)), Offset: p.word(v.row, 8), Size: v.size}, nil
}
func (p *compiledModelMetadataProof) stored(table uint32) ([]byte, error) {
	if p == nil || len(p.data) < 80 || table >= uint32(len(p.chunks)) {
		return nil, compiledModelProofBad("payload table row")
	}
	lo, hi := uint32(0), p.payloads
	for lo < hi {
		mid := lo + (hi-lo)/2
		at := 80 + int(p.dirBytes+mid*44)
		if catalogWord(p.data, at) < table {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo == p.payloads {
		return nil, compiledModelProofBad("payload absent")
	}
	at := 80 + int(p.dirBytes+lo*44)
	if catalogWord(p.data, at) != table {
		return nil, compiledModelProofBad("payload absent")
	}
	off, n := catalogWord(p.data, at+4), catalogWord(p.data, at+8)
	return p.data[off : off+n : off+n], nil
}
func (p *compiledModelMetadataProof) sourceChunk(table uint32) (CGFChunk, error) {
	if p == nil || table >= uint32(len(p.chunks)) {
		return CGFChunk{}, ErrCompiledModelMetadataProof
	}
	ch, e := noGeometryFind(p, int32(p.word(table, 12)))
	if e != nil || ch.TableRow != table {
		return CGFChunk{}, ErrCompiledModelMetadataProof
	}
	return ch, nil
}

// Full-chunk reads of physical/DataStream data always fail, even if a chunk happens
// to have size40. A retained prefix must never masquerade as len(SourceSize).
func (p *compiledModelMetadataProof) noGeometryBytes(ch CGFChunk) ([]byte, error) {
	actual, e := p.sourceChunk(ch.TableRow)
	if e != nil || actual != ch || !noGeometryRequired(ch.TypeRaw) {
		return nil, compiledModelProofBad("full metadata chunk unavailable or descriptor differs")
	}
	b, e := p.stored(ch.TableRow)
	if e != nil {
		return nil, e
	}
	if uint32(len(b)) != ch.Size {
		return nil, compiledModelProofBad("full metadata size")
	}
	return b, nil
}

// PhysicalHeader40 copies the physical prefix using ORIGINAL TableRow, not the
// ID-sorted index row. The rest of its source chunk is deliberately unavailable.
func (p *compiledModelMetadataProof) Header40(table, kind uint32) ([40]byte, error) {
	var out [40]byte
	if kind != 0xcccc0018 && kind != 0xcccc0016 {
		return out, compiledModelProofBad("physical or DataStream prefix type required")
	}
	ch, e := p.sourceChunk(table)
	if e != nil || ch.TypeRaw != kind {
		return out, compiledModelProofBad("prefix source table row/type required")
	}
	b, e := p.stored(table)
	if e != nil || len(b) != 40 {
		return out, compiledModelProofBad("prefix unavailable")
	}
	copy(out[:], b)
	return out, nil
}
func (p *compiledModelMetadataProof) PhysicalHeader40(table uint32) ([40]byte, error) {
	return p.Header40(table, 0xcccc0018)
}
func (p *compiledModelMetadataProof) Evidence() (CGFCompiledSimpleNodeEvidence, error) {
	if p == nil || len(p.data) < 80 {
		return CGFCompiledSimpleNodeEvidence{}, ErrCompiledModelMetadataProof
	}
	return inspectCGFCompiledSimpleNodeMetadata(p, p.sourceSHA)
}

// parseCompiledModelMetadataProofOwned accepts one privately owned or shared
// immutable cap-clipped pack span. It never mutates b or reconstructs a CGF.
func parseCompiledModelMetadataProofOwned(b []byte) (*compiledModelMetadataProof, error) {
	p, e := parseCompiledModelMetadataLedgerOwned(b)
	if e != nil {
		return nil, e
	}
	if e = p.validateSimpleMetadataProfile(); e != nil {
		return nil, e
	}
	return p, nil
}

// This lower layer proves storage/source consistency, not a Node binding or
// native admission. It retains the same byte format and no alternate/sparse CGF.
func parseCompiledModelMetadataLedgerOwned(b []byte) (*compiledModelMetadataProof, error) {
	bad := func(s string) (*compiledModelMetadataProof, error) { return nil, compiledModelProofBad(s) }
	if len(b) < 80 || len(b) > MaxCGFBytes || !bytes.Equal(b[:8], compiledModelProofMagic[:]) || catalogWord(b, 8) != 1 || catalogWord(b, 76) != uint32(len(b)) {
		return bad("magic/version/EOF/budget")
	}
	p := &compiledModelMetadataProof{data: b, sourceBytes: catalogWord(b, 12), dirBytes: catalogWord(b, 68), payloads: catalogWord(b, 72)}
	copy(p.sourceSHA[:], b[16:48])
	copy(p.header.Magic[:], b[48:56])
	p.header.FileType = catalogWord(b, 56)
	p.header.Version = catalogWord(b, 60)
	p.header.TableOffset = catalogWord(b, 64)
	if p.sourceSHA == ([32]byte{}) || p.sourceBytes < 20 || p.sourceBytes > MaxCGFBytes || p.header.Magic != ([8]byte{'C', 'r', 'y', 'T', 'e', 'k', 0, 0}) || p.header.FileType != 0xffff0000 || (p.header.Version != 0x744 && p.header.Version != 0x745) || p.header.TableOffset < 20 || p.dirBytes < 4 || uint64(p.header.TableOffset)+uint64(p.dirBytes) > uint64(p.sourceBytes) || uint64(80)+uint64(p.dirBytes) > uint64(len(b)) {
		return bad("source envelope/directory")
	}
	count := catalogWord(b, 80)
	width := uint32(16)
	if p.header.Version == 0x745 {
		width = 20
	}
	start := uint64(80) + uint64(p.dirBytes) + uint64(p.payloads)*44
	if count == 0 || count > MaxCGFChunks || p.payloads == 0 || p.payloads > count || uint64(p.dirBytes) != 4+uint64(width)*uint64(count) || start > uint64(len(b)) {
		return bad("directory/payload count/span")
	}
	for i := uint32(0); i < count; i++ {
		off := int32(p.word(i, 8))
		if off < 0 || uint64(off) > uint64(p.sourceBytes) {
			return bad("original offset")
		}
		if width == 20 {
			n := int32(p.word(i, 16))
			if n < 0 || uint64(off)+uint64(n) > uint64(p.sourceBytes) {
				return bad("original range")
			}
		}
	}
	p.chunks = make([]cgfChunkIndex, count)
	for i := range p.chunks {
		p.chunks[i].row = uint32(i)
		if width == 20 {
			p.chunks[i].size = p.word(uint32(i), 16)
		}
	}
	if width == 16 {
		slices.SortFunc(p.chunks, func(a, b cgfChunkIndex) int { return compareCGFInt32(int32(p.word(a.row, 8)), int32(p.word(b.row, 8))) })
		for i := range p.chunks {
			off := p.word(p.chunks[i].row, 8)
			end := p.sourceBytes
			if i+1 < len(p.chunks) {
				end = p.word(p.chunks[i+1].row, 8)
				if end == off {
					return bad("duplicate744offset")
				}
			}
			p.chunks[i].size = end - off
		}
	}
	slices.SortFunc(p.chunks, func(a, b cgfChunkIndex) int {
		return compareCGFInt32(int32(p.word(a.row, 12)), int32(p.word(b.row, 12)))
	})
	for i := 1; i < len(p.chunks); i++ {
		if p.word(p.chunks[i-1].row, 12) == p.word(p.chunks[i].row, 12) {
			return bad("duplicate source IDs")
		}
	}
	needed := uint32(0)
	for i := 0; i < p.ChunkCount(); i++ {
		ch, _ := p.Chunk(i)
		if compiledModelProofRetains(ch.TypeRaw) {
			needed++
		}
	}
	if needed != p.payloads {
		return bad("all required metadata and physical prefixes must be retained")
	}
	cursor := uint32(start)
	previous := uint32(0)
	for row := uint32(0); row < p.payloads; row++ {
		at := 80 + int(p.dirBytes+row*44)
		table, off, n := catalogWord(b, at), catalogWord(b, at+4), catalogWord(b, at+8)
		if table >= count || (row > 0 && table <= previous) || off != cursor || uint64(off)+uint64(n) > uint64(len(b)) {
			return bad("canonical payload row/storage order")
		}
		previous = table
		ch, e := p.sourceChunk(table)
		if e != nil || !compiledModelProofRetains(ch.TypeRaw) || n != compiledModelProofStoredSize(ch) || n < 16 || n > ch.Size {
			return bad("stored/source metadata descriptor")
		}
		h := sha256.Sum256(b[off : off+n])
		if !bytes.Equal(h[:], b[at+12:at+44]) {
			return bad("stored bytes digest")
		}
		cursor += n
	}
	if cursor != uint32(len(b)) {
		return bad("trailing/opaque proof bytes")
	}
	if e := p.validateKnownSourceIntervals(); e != nil {
		return nil, e
	}
	if e := p.validateMetadataChunks(); e != nil {
		return nil, e
	}
	return p, nil
}

func (p *compiledModelMetadataProof) validateKnownSourceIntervals() error {
	type interval struct {
		offset uint32
		raw    []byte
	}
	known := make([]interval, 0, int(p.payloads)+2)
	known = append(known, interval{0, p.noGeometryHeaderBytes()}, interval{p.header.TableOffset, p.noGeometryDirectoryBytes()})
	for row := uint32(0); row < p.payloads; row++ {
		at := 80 + int(p.dirBytes+row*44)
		table := catalogWord(p.data, at)
		ch, e := p.sourceChunk(table)
		if e != nil {
			return e
		}
		raw, e := p.stored(table)
		if e != nil {
			return e
		}
		known = append(known, interval{ch.Offset, raw})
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
	end := uint64(anchor.offset) + uint64(len(anchor.raw))
	for _, cur := range known[1:] {
		curEnd := uint64(cur.offset) + uint64(len(cur.raw))
		if uint64(cur.offset) < end {
			overlapEnd := min(end, curEnd)
			n := overlapEnd - uint64(cur.offset)
			start := uint64(cur.offset) - uint64(anchor.offset)
			if !bytes.Equal(cur.raw[:n], anchor.raw[start:start+n]) {
				return compiledModelProofBad("contradictory known source header/directory/full/prefix intervals")
			}
		}
		if curEnd > end {
			anchor = cur
			end = curEnd
		}
	}
	return nil
}
func (p *compiledModelMetadataProof) validateMetadataChunks() error {
	for i := 0; i < p.ChunkCount(); i++ {
		ch, _ := p.Chunk(i)
		if !compiledModelProofRetains(ch.TypeRaw) {
			continue
		}
		raw, e := p.stored(ch.TableRow)
		if e != nil {
			return e
		}
		version := uint32(0x800)
		if ch.TypeRaw == 0xcccc000b {
			version = 0x823
		}
		if ch.TypeRaw == 0xcccc0015 {
			version = 1
		}
		if ch.VersionRaw != version || catalogWord(raw, 0) != ch.TypeRaw || catalogWord(raw, 4) != ch.VersionRaw || catalogWord(raw, 8) != ch.Offset || int32(catalogWord(raw, 12)) != ch.ID {
			return compiledModelProofBad("retained embedded header/type/version")
		}
		switch ch.TypeRaw {
		case 0xcccc0018:
			if len(raw) != 40 || ch.Size < 40 || uint64(catalogWord(raw, 16)) > uint64(ch.Size-40) {
				return compiledModelProofBad("physical prefix/dataSize source range")
			}
		case 0xcccc0016:
			if len(raw) != 40 || ch.Size < 40 || uint64(catalogWord(raw, 24))*uint64(catalogWord(raw, 28)) > uint64(ch.Size-40) {
				return compiledModelProofBad("DataStream prefix/count*stride source range")
			}
		case 0xcccc0014:
			if _, _, e := cgfProfiledMaterial(p, ch.ID); e != nil {
				return e
			}
		case 0xcccc0017:
			if len(raw) < 32 || catalogWord(raw, 20) == 0 || catalogWord(raw, 20) > 10000 || uint64(len(raw)) < 32+uint64(catalogWord(raw, 20))*36 {
				return compiledModelProofBad("bounded full subset metadata")
			}
		case 0xcccc0015:
			if len(raw) < 20 {
				return compiledModelProofBad("full export flags metadata")
			}
		}
	}
	return nil
}

func (p *compiledModelMetadataProof) validateSimpleMetadataProfile() error {
	ev, e := p.Evidence()
	if e != nil {
		return e
	}
	active := [32]int32{}
	budget := uint32(10000)
	return cgfProfiledMaterialTree(p, ev.ArchivedMaterialID, &active, 0, &budget)
}

// Copy readers/writers never lend the private buffer, even to a custom Writer
// that keeps or mutates its Write argument. WriteTo uses one bounded4KiB copy.
func (p *compiledModelMetadataProof) ReadAt(dst []byte, off int64) (int, error) {
	if p == nil || len(p.data) < 80 || off < 0 {
		return 0, ErrCompiledModelMetadataProof
	}
	if uint64(off) > uint64(len(p.data)) {
		return 0, io.EOF
	}
	n := copy(dst, p.data[int(off):])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
func (p *compiledModelMetadataProof) WriteTo(w io.Writer) (int64, error) {
	if p == nil || len(p.data) < 80 {
		return 0, ErrCompiledModelMetadataProof
	}
	var buf [4096]byte
	var total int64
	for at := 0; at < len(p.data); {
		n := copy(buf[:], p.data[at:])
		written, e := w.Write(buf[:n])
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

var _ noGeometrySource = (*compiledModelMetadataProof)(nil)

func (p *compiledModelMetadataProof) OwnBufferBytes() int { return p.ProofBytes() }
