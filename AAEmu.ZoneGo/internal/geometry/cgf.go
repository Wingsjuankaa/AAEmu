package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const (
	MaxCGFBytes  = 64 * 1024 * 1024
	MaxCGFChunks = 10_000
)

var ErrCGF = errors.New("invalid or unsupported raw CGF container")

// CGFHeader describes the complete 20-byte little-endian file header.
type CGFHeader struct {
	Magic                          [8]byte
	FileType, Version, TableOffset uint32
}

// CGFChunk is a value detached from the private input. VersionRaw includes bit31;
// neither that bit nor an unknown TypeRaw changes interpretation of payload bytes.
type CGFChunk struct {
	TableRow            uint32
	TypeRaw, VersionRaw uint32
	ID                  int32
	Offset, Size        uint32
}

func (c CGFChunk) Version() uint32      { return c.VersionRaw & 0x7fffffff }
func (c CGFChunk) VersionHighBit() bool { return c.VersionRaw>>31 != 0 }

// An index stores only the original table row and resolved size (8 bytes/chunk).
// Other metadata remains in the verified input, including all raw version bits.
type cgfChunkIndex struct{ row, size uint32 }

// CGF owns one verified buffer. Its compact index is ordered by signed archived
// ID as in the native reader. All public accessors return values or copy bytes;
// concurrent readers can share it without per-instance mutations.
type CGF struct {
	data     []byte
	chunks   []cgfChunkIndex
	header   CGFHeader
	inputSHA [sha256.Size]byte
}

func LoadCGF(path, expectedSHA string) (*CGF, error) {
	b, err := asset.Read(path, expectedSHA, MaxCGFBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCGF, err)
	}
	return parseCGFOwned(b)
}

// parseCGFOwned takes exclusive ownership of b. Only LoadCGF is public: callers
// cannot retain an alias to the input buffer. No payload semantics are inferred.
func parseCGFOwned(b []byte) (*CGF, error) {
	bad := func(reason string) (*CGF, error) { return nil, fmt.Errorf("%w: %s", ErrCGF, reason) }
	if len(b) < 20 || len(b) > MaxCGFBytes {
		return bad("header or byte budget")
	}
	var h CGFHeader
	copy(h.Magic[:], b[:8])
	if h.Magic != [8]byte{'C', 'r', 'y', 'T', 'e', 'k', 0, 0} {
		return bad("magic")
	}
	h.FileType = binary.LittleEndian.Uint32(b[8:])
	h.Version = binary.LittleEndian.Uint32(b[12:])
	h.TableOffset = binary.LittleEndian.Uint32(b[16:])
	if h.FileType != 0xffff0000 && h.FileType != 0xffff0001 {
		return bad("file type")
	}
	if h.Version != 0x744 && h.Version != 0x745 {
		return bad("file version")
	}
	// Table-after-header and exact magic are explicit portable profile rules.
	if h.TableOffset < 20 || uint64(h.TableOffset)+4 > uint64(len(b)) {
		return bad("table offset")
	}
	count := binary.LittleEndian.Uint32(b[h.TableOffset:])
	if count > MaxCGFChunks {
		return bad("chunk count budget")
	}
	width := uint64(16)
	if h.Version == 0x745 {
		width = 20
	}
	start := uint64(h.TableOffset) + 4
	if start+uint64(count)*width > uint64(len(b)) {
		return bad("truncated table")
	}
	// Validate every explicit range before allocating an index. The bound above
	// also makes all row accesses safe on 32-bit platforms within the byte budget.
	for i := uint32(0); i < count; i++ {
		r := int(start + uint64(i)*width)
		off := int32(binary.LittleEndian.Uint32(b[r+8:]))
		if off < 0 || uint64(off) > uint64(len(b)) {
			return bad("chunk offset")
		}
		if h.Version == 0x745 {
			n := int32(binary.LittleEndian.Uint32(b[r+16:]))
			if n < 0 || uint64(off)+uint64(n) > uint64(len(b)) {
				return bad("chunk range")
			}
		}
	}
	c := &CGF{data: b, header: h, chunks: make([]cgfChunkIndex, int(count)), inputSHA: sha256.Sum256(b)}
	for i := range c.chunks {
		c.chunks[i].row = uint32(i)
		if h.Version == 0x745 {
			c.chunks[i].size = c.word(uint32(i), 16)
		}
	}
	if h.Version == 0x744 {
		slices.SortFunc(c.chunks, func(a, b cgfChunkIndex) int { return compareCGFInt32(int32(c.word(a.row, 8)), int32(c.word(b.row, 8))) })
		for i := range c.chunks {
			off := c.word(c.chunks[i].row, 8)
			end := uint32(len(b))
			if i+1 < len(c.chunks) {
				end = c.word(c.chunks[i+1].row, 8)
				if end == off {
					return bad("duplicate 744 offsets outside portable profile")
				}
			}
			c.chunks[i].size = end - off
		}
	}
	slices.SortFunc(c.chunks, func(a, b cgfChunkIndex) int {
		return compareCGFInt32(int32(c.word(a.row, 12)), int32(c.word(b.row, 12)))
	})
	for i := 1; i < len(c.chunks); i++ {
		if c.word(c.chunks[i-1].row, 12) == c.word(c.chunks[i].row, 12) {
			return bad("duplicate IDs outside portable profile")
		}
	}
	return c, nil
}

func compareCGFInt32(a, b int32) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func (c *CGF) word(row uint32, field int) uint32 {
	width := uint32(16)
	if c.header.Version == 0x745 {
		width = 20
	}
	return binary.LittleEndian.Uint32(c.data[int(c.header.TableOffset+4+row*width)+field:])
}

func (c *CGF) Header() CGFHeader   { return c.header }
func (c *CGF) ChunkCount() int     { return len(c.chunks) }
func (c *CGF) InputBytes() int     { return len(c.data) }
func (c *CGF) IndexBytes() int     { return 8 * len(c.chunks) }
func (c *CGF) InputSHA256() string { return hex.EncodeToString(c.inputSHA[:]) }

// Chunk uses signed-ID order; TableRow preserves the original directory order.
func (c *CGF) Chunk(row int) (CGFChunk, error) {
	if row < 0 || row >= len(c.chunks) {
		return CGFChunk{}, ErrCGF
	}
	i := c.chunks[row]
	return CGFChunk{TableRow: i.row, TypeRaw: c.word(i.row, 0), VersionRaw: c.word(i.row, 4), ID: int32(c.word(i.row, 12)), Offset: c.word(i.row, 8), Size: i.size}, nil
}

// ChunkSHA256 hashes the entire raw chunk range, including any embedded header
// and padding within a 744 span. It never strips a presumed 16-byte prefix.
func (c *CGF) ChunkSHA256(row int) (string, error) {
	r, err := c.Chunk(row)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(c.data[int(r.Offset):int(r.Offset+r.Size)])
	return hex.EncodeToString(h[:]), nil
}

// CopyChunk returns independent bytes, suitable for a separate explicit decoder.
func (c *CGF) CopyChunk(row int) ([]byte, error) {
	r, err := c.Chunk(row)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), c.data[int(r.Offset):int(r.Offset+r.Size)]...), nil
}

// ReadChunkAt copies bytes into caller-owned dst without allocating or exposing
// an input alias. Partial reads return io.EOF; offsets outside the chunk fail.
func (c *CGF) ReadChunkAt(row int, dst []byte, offset int64) (int, error) {
	r, err := c.Chunk(row)
	if err != nil {
		return 0, err
	}
	if offset < 0 || uint64(offset) > uint64(r.Size) {
		return 0, ErrCGF
	}
	start := int64(r.Offset) + offset
	n := copy(dst, c.data[int(start):int(r.Offset+r.Size)])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
