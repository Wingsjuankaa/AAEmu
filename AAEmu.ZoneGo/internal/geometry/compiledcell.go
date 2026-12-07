package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

// Portable laboratory budgets, not limits attributed to the native serializer.
const (
	MaxCompiledCellBytes = 64 * 1024 * 1024
	MaxCompiledCellNames = 100_000
	MaxCompiledCellNodes = 200_000
	MaxCompiledCellDepth = 64
)

var ErrCompiledCell = errors.New("invalid or unsupported compiled object cell")

type CompiledCellTable uint8

const (
	CompiledCellStatObjects CompiledCellTable = iota
	CompiledCellMaterials
)

type compiledCellNames struct{ offset, count uint32 }
type compiledCellNode struct {
	offset, parent uint32
	slot, depth    uint8
}

// CompiledCellNode is a detached raw framing projection. BoundsBits preserves
// six archived words without treating them as resolved world bounds. Payload
// records remain opaque; this API does not publish object poses or colliders.
type CompiledCellNode struct {
	Parent                      int32
	ChildSlot                   int8
	Depth                       uint8
	HeaderOffset                uint32
	BoundsBits                  [6]uint32
	PayloadOffset, PayloadBytes uint32
	ChildrenMask                uint8
}

// CompiledObjectCell shares one private verified buffer and a 12-byte/node
// preorder index. Names and payloads stay in that buffer, never per-instance
// copies. Public accessors return values or copy into caller-owned memory.
type CompiledObjectCell struct {
	data     []byte
	names    [2]compiledCellNames
	nodes    []compiledCellNode
	inputSHA [sha256.Size]byte
}

func LoadCompiledObjectCell(path, expectedSHA string) (*CompiledObjectCell, error) {
	b, err := asset.Read(path, expectedSHA, MaxCompiledCellBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCompiledCell, err)
	}
	return parseCompiledCellOwned(b)
}

// Ownership is exclusive; only the verified file loader is public.
func parseCompiledCellOwned(b []byte) (*CompiledObjectCell, error) {
	bad := func(s string) (*CompiledObjectCell, error) { return nil, fmt.Errorf("%w: %s", ErrCompiledCell, s) }
	if len(b) < 8+33 || len(b) > MaxCompiledCellBytes {
		return bad("byte budget or envelope")
	}
	c := &CompiledObjectCell{data: b}
	at := uint64(0)
	for i := range c.names {
		if at+4 > uint64(len(b)) {
			return bad("name count truncated")
		}
		n := int32(binary.LittleEndian.Uint32(b[at:]))
		at += 4
		if n < 0 || n > MaxCompiledCellNames || uint64(n)*260 > uint64(len(b))-at {
			return bad("name table range or budget")
		}
		c.names[i] = compiledCellNames{uint32(at), uint32(n)}
		at += uint64(n) * 260
	}
	start := at
	// Validate first, then allocate the exact index once. Avoid capacity growth
	// and transient copies of a potentially large preorder index.
	walk := func(store bool) (uint32, error) {
		at = start
		count := uint32(0)
		var visit func(uint32, uint8, uint8) error
		visit = func(parent uint32, slot, depth uint8) error {
			if depth >= MaxCompiledCellDepth || count >= MaxCompiledCellNodes || at+33 > uint64(len(b)) {
				return ErrCompiledCell
			}
			off := uint32(at)
			if binary.LittleEndian.Uint32(b[at:]) != 2 {
				return ErrCompiledCell
			}
			n := int32(binary.LittleEndian.Uint32(b[at+28:]))
			mask := b[at+32]
			at += 33
			if n < 0 || uint64(n) > uint64(len(b))-at {
				return ErrCompiledCell
			}
			row := count
			count++
			if store {
				c.nodes[row] = compiledCellNode{off, parent, slot, depth}
			}
			at += uint64(n)
			for child := uint8(0); child < 8; child++ {
				if mask&(1<<child) != 0 {
					if err := visit(row, child, depth+1); err != nil {
						return err
					}
				}
			}
			return nil
		}
		if err := visit(^uint32(0), 255, 0); err != nil {
			return 0, err
		}
		if at != uint64(len(b)) {
			return 0, ErrCompiledCell
		}
		return count, nil
	}
	n, err := walk(false)
	if err != nil {
		return nil, err
	}
	c.nodes = make([]compiledCellNode, n)
	if _, err = walk(true); err != nil {
		return nil, err
	}
	c.inputSHA = sha256.Sum256(b)
	return c, nil
}

func (c *CompiledObjectCell) InputBytes() int     { return len(c.data) }
func (c *CompiledObjectCell) InputSHA256() string { return hex.EncodeToString(c.inputSHA[:]) }
func (c *CompiledObjectCell) IndexBytes() int     { return len(c.nodes) * 12 }
func (c *CompiledObjectCell) NodeCount() int      { return len(c.nodes) }
func (c *CompiledObjectCell) NameCount(table CompiledCellTable) (int, error) {
	if table > CompiledCellMaterials {
		return 0, ErrCompiledCell
	}
	return int(c.names[table].count), nil
}

// NameRaw preserves the entire fixed 260-byte record, including termination,
// padding and encoding. No UTF-8/path normalization rule is inferred.
func (c *CompiledObjectCell) NameRaw(table CompiledCellTable, row int) ([260]byte, error) {
	var name [260]byte
	n, err := c.NameCount(table)
	if err != nil || row < 0 || row >= n {
		return name, ErrCompiledCell
	}
	off := int(c.names[table].offset) + row*260
	copy(name[:], c.data[off:off+260])
	return name, nil
}

func (c *CompiledObjectCell) Node(row int) (CompiledCellNode, error) {
	if row < 0 || row >= len(c.nodes) {
		return CompiledCellNode{}, ErrCompiledCell
	}
	i := c.nodes[row]
	off := i.offset
	n := CompiledCellNode{Parent: int32(i.parent), ChildSlot: int8(i.slot), Depth: i.depth, HeaderOffset: off,
		PayloadOffset: off + 33, PayloadBytes: binary.LittleEndian.Uint32(c.data[off+28:]), ChildrenMask: c.data[off+32]}
	for j := range n.BoundsBits {
		n.BoundsBits[j] = binary.LittleEndian.Uint32(c.data[off+4+uint32(j)*4:])
	}
	return n, nil
}

func (c *CompiledObjectCell) PayloadSHA256(row int) (string, error) {
	n, err := c.Node(row)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(c.data[n.PayloadOffset : n.PayloadOffset+n.PayloadBytes])
	return hex.EncodeToString(h[:]), nil
}

func (c *CompiledObjectCell) ReadPayloadAt(row int, dst []byte, offset int64) (int, error) {
	n, err := c.Node(row)
	if err != nil {
		return 0, err
	}
	if offset < 0 || uint64(offset) > uint64(n.PayloadBytes) {
		return 0, ErrCompiledCell
	}
	start := uint64(n.PayloadOffset) + uint64(offset)
	read := copy(dst, c.data[start:n.PayloadOffset+n.PayloadBytes])
	if read < len(dst) {
		return read, io.EOF
	}
	return read, nil
}
