package geometry

import (
	"bytes"
	"crypto/sha256"
	"slices"
)

// This is an offline evidence format, not a sparse/fabricated CGF. The original
// directory proves which chunk types existed; retained payloads keep their
// original embedded headers/offsets and have separate private storage spans.
const noGeometryProofHeader = 80
const noGeometryProofRow = 44

var noGeometryProofMagic = [8]byte{'A', 'A', '1', '0', 'N', 'G', 'E', 0}

type noGeometryProof struct {
	data                            []byte
	chunks                          []cgfChunkIndex
	header                          CGFHeader
	sourceSHA                       [32]byte
	sourceBytes, dirBytes, payloads uint32
	validated                       noGeometryValidation
}

func noGeometryRequired(kind uint32) bool {
	switch kind {
	case 0xcccc0000, 0xcccc000b, 0xcccc0014, 0xcccc0015, 0xcccc0017:
		return true
	}
	return false
}
func compileNoGeometryProof(b *CGFProfiledBinding, key string) (*noGeometryProof, error) {
	if b == nil || b.profile != PhysicalModelNoGeometryInitialSimple {
		return nil, cgfBindingUnsupported("NoGeometry evidence requires proven binding")
	}
	c := b.Container()
	width := uint32(16)
	if c.header.Version == 0x745 {
		width = 20
	}
	dirBytes := 4 + width*uint32(c.ChunkCount())
	count := uint32(0)
	size := uint64(noGeometryProofHeader) + uint64(dirBytes)
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if noGeometryRequired(ch.TypeRaw) {
			count++
			size += noGeometryProofRow + uint64(ch.Size)
		}
	}
	if size > MaxCGFBytes {
		return nil, cgfBindingUnsupported("NoGeometry evidence byte budget")
	}
	out := make([]byte, int(size))
	copy(out, noGeometryProofMagic[:])
	catalogPut(out, 8, 1)
	catalogPut(out, 12, uint32(c.InputBytes()))
	copy(out[16:48], c.inputSHA[:])
	copy(out[48:68], c.data[:20])
	catalogPut(out, 68, dirBytes)
	catalogPut(out, 72, count)
	catalogPut(out, 76, uint32(size))
	copy(out[80:80+dirBytes], c.data[c.header.TableOffset:c.header.TableOffset+dirBytes])
	cursor := uint32(noGeometryProofHeader) + dirBytes + count*noGeometryProofRow
	row := uint32(0)
	// Original table order is canonical. No material graph allocation is retained.
	for table := uint32(0); table < uint32(c.ChunkCount()); table++ {
		ch, _ := cgfBindingFind(c, int32(c.word(table, 12)))
		if !noGeometryRequired(ch.TypeRaw) {
			continue
		}
		at := noGeometryProofHeader + int(dirBytes+row*noGeometryProofRow)
		raw, _ := c.noGeometryBytes(ch)
		h := sha256.Sum256(raw)
		catalogPut(out, at, table)
		catalogPut(out, at+4, cursor)
		catalogPut(out, at+8, ch.Size)
		copy(out[at+12:at+44], h[:])
		copy(out[cursor:cursor+ch.Size], raw)
		cursor += ch.Size
		row++
	}
	return parseNoGeometryProofOwned(out, key)
}
func (p *noGeometryProof) Header() CGFHeader             { return p.header }
func (p *noGeometryProof) noGeometryHeaderBytes() []byte { return p.data[48:68:68] }
func (p *noGeometryProof) noGeometryDirectoryBytes() []byte {
	return p.data[80 : 80+p.dirBytes : 80+p.dirBytes]
}
func (p *noGeometryProof) InputBytes() int { return int(p.sourceBytes) }
func (p *noGeometryProof) ChunkCount() int { return len(p.chunks) }
func (p *noGeometryProof) word(row uint32, field int) uint32 {
	width := uint32(16)
	if p.header.Version == 0x745 {
		width = 20
	}
	return catalogWord(p.data, 80+4+int(row*width)+field)
}
func (p *noGeometryProof) Chunk(row int) (CGFChunk, error) {
	if row < 0 || row >= len(p.chunks) {
		return CGFChunk{}, ErrCGFBinding
	}
	i := p.chunks[row]
	return CGFChunk{TableRow: i.row, TypeRaw: p.word(i.row, 0), VersionRaw: p.word(i.row, 4), ID: int32(p.word(i.row, 12)), Offset: p.word(i.row, 8), Size: i.size}, nil
}
func (p *noGeometryProof) noGeometryBytes(ch CGFChunk) ([]byte, error) {
	lo, hi := uint32(0), p.payloads
	for lo < hi {
		mid := lo + (hi-lo)/2
		at := 80 + int(p.dirBytes+mid*noGeometryProofRow)
		if catalogWord(p.data, at) < ch.TableRow {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo >= p.payloads {
		return nil, cgfBindingBad("missing retained proof payload")
	}
	at := 80 + int(p.dirBytes+lo*noGeometryProofRow)
	if catalogWord(p.data, at) != ch.TableRow {
		return nil, cgfBindingBad("missing retained proof payload")
	}
	off, n := catalogWord(p.data, at+4), catalogWord(p.data, at+8)
	return p.data[off : off+n : off+n], nil
}
func parseNoGeometryProofOwned(b []byte, key string) (*noGeometryProof, error) {
	bad := func(s string) (*noGeometryProof, error) { return nil, cgfBindingBad("NoGeometry evidence: " + s) }
	if len(b) < noGeometryProofHeader || len(b) > MaxCGFBytes || !bytes.Equal(b[:8], noGeometryProofMagic[:]) || catalogWord(b, 8) != 1 || catalogWord(b, 76) != uint32(len(b)) {
		return bad("header/version/EOF")
	}
	p := &noGeometryProof{data: b, sourceBytes: catalogWord(b, 12), dirBytes: catalogWord(b, 68), payloads: catalogWord(b, 72)}
	copy(p.sourceSHA[:], b[16:48])
	copy(p.header.Magic[:], b[48:56])
	p.header.FileType = catalogWord(b, 56)
	p.header.Version = catalogWord(b, 60)
	p.header.TableOffset = catalogWord(b, 64)
	if p.sourceBytes < 20 || p.sourceBytes > MaxCGFBytes || p.header.Magic != ([8]byte{'C', 'r', 'y', 'T', 'e', 'k', 0, 0}) || p.header.FileType != 0xffff0000 || (p.header.Version != 0x744 && p.header.Version != 0x745) || p.header.TableOffset < 20 || p.dirBytes < 4 || uint64(p.header.TableOffset)+uint64(p.dirBytes) > uint64(p.sourceBytes) || uint64(80)+uint64(p.dirBytes) > uint64(len(b)) {
		return bad("source envelope/directory")
	}
	count := catalogWord(b, 80)
	width := uint32(16)
	if p.header.Version == 0x745 {
		width = 20
	}
	start := uint64(80) + uint64(p.dirBytes) + uint64(p.payloads)*noGeometryProofRow
	if count == 0 || count > MaxCGFChunks || p.payloads == 0 || p.payloads > count || uint64(p.dirBytes) != 4+uint64(width)*uint64(count) || start > uint64(len(b)) {
		return bad("directory/payload counts")
	}
	for i := uint32(0); i < count; i++ {
		off := int32(p.word(i, 8))
		if off < 0 || uint64(off) > uint64(p.sourceBytes) {
			return bad("original chunk offset")
		}
		if width == 20 {
			n := int32(p.word(i, 16))
			if n < 0 || uint64(off)+uint64(n) > uint64(p.sourceBytes) {
				return bad("original chunk range")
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
			return bad("duplicate original IDs")
		}
	}
	needed := uint32(0)
	cursor := uint32(start)
	var previous uint32
	for i := 0; i < p.ChunkCount(); i++ {
		ch, _ := p.Chunk(i)
		if noGeometryRequired(ch.TypeRaw) {
			needed++
		}
	}
	if needed != p.payloads {
		return bad("all required raw payloads must be retained")
	}
	for row := uint32(0); row < p.payloads; row++ {
		at := 80 + int(p.dirBytes+row*noGeometryProofRow)
		table, off, n := catalogWord(b, at), catalogWord(b, at+4), catalogWord(b, at+8)
		if table >= count || (row > 0 && table <= previous) || off != cursor || uint64(off)+uint64(n) > uint64(len(b)) {
			return bad("canonical payload span/order")
		}
		previous = table
		found, e := noGeometryFind(p, int32(p.word(table, 12)))
		if e != nil || found.TableRow != table || !noGeometryRequired(found.TypeRaw) || n != found.Size {
			return bad("payload/source descriptor mismatch")
		}
		h := sha256.Sum256(b[off : off+n])
		if !bytes.Equal(h[:], b[at+12:at+44]) {
			return bad("raw chunk digest")
		}
		cursor += n
	}
	if cursor != uint32(len(b)) {
		return bad("opaque/trailing evidence bytes")
	}
	validated, e := validateNoGeometrySource(p, key)
	if e != nil {
		return nil, e
	}
	p.validated = validated
	return p, nil
}

// Kept separate from CGF source offsets; useful for auditable compactness only.
func (p *noGeometryProof) retainedBytes() int         { return len(p.data) }
func noGeometrySourceSHA(p *noGeometryProof) [32]byte { return p.sourceSHA }

var _ noGeometrySource = (*CGF)(nil)
var _ noGeometrySource = (*noGeometryProof)(nil)
