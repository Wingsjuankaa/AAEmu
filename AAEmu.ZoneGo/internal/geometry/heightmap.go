package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

var ErrHeightmap = errors.New("invalid or unsupported heightmap v24/node v5")

// Heightmap retains the original quantized samples. It neither expands small
// grids nor builds an additional cell-wide height array. All accessors copy
// values; the verified backing buffer is never exposed for mutation.
type Heightmap struct {
	data    []byte
	offsets []uint32
}

type HeightHeader struct {
	MapUnits, UnitMeters, SectorMeters, TableSectors int32
	ZRatio, OceanLevel                               float32
}

type HeightNode struct {
	Bounds        Bounds
	HasHoles      byte
	Offset, Range float32
	Size          int
}

func LoadHeightmap(path, expectedSHA string) (*Heightmap, error) {
	b, err := asset.Read(path, expectedSHA, MaxGeometryBytes)
	if err != nil {
		return nil, err
	}
	return parseHeightmap(b)
}

func parseHeightmap(b []byte) (*Heightmap, error) {
	if len(b) < 160 || len(b) > MaxGeometryBytes || b[0] != 24 || b[1] != 0 || b[2] != 0 || b[3] != 0 ||
		uint64(binary.LittleEndian.Uint32(b[4:])) != uint64(len(b)) {
		return nil, ErrHeightmap
	}
	h := &Heightmap{data: b}
	head := h.Header()
	if head.MapUnits <= 0 || head.UnitMeters <= 0 || head.SectorMeters <= 0 || head.TableSectors <= 0 ||
		!finite(head.ZRatio) || !finite(head.OceanLevel) {
		return nil, ErrHeightmap
	}
	for at := 160; at < len(b); {
		if len(h.offsets) >= 65536 || len(b)-at < 101 {
			return nil, ErrHeightmap
		}
		if b[at] != 5 || b[at+1] != 0 || b[at+2] != 0 || b[at+3] != 0 {
			return nil, ErrHeightmap
		}
		n := heightNode(b, at)
		if (n.Size != 0 && n.Size != 5 && n.Size != 9 && n.Size != 17 && n.Size != 33) || n.HasHoles > 1 ||
			!finiteVector(n.Bounds.Min) || !finiteVector(n.Bounds.Max) ||
			n.Bounds.Min.X > n.Bounds.Max.X || n.Bounds.Min.Y > n.Bounds.Max.Y || n.Bounds.Min.Z > n.Bounds.Max.Z ||
			!finite(n.Offset) || !finite(n.Range) || n.Range < 0 || !finite(n.Offset+65520*n.Range) {
			return nil, ErrHeightmap
		}
		extra := uint64(binary.LittleEndian.Uint32(b[at+41:]))
		end := uint64(at) + 101 + uint64(n.Size*n.Size)*2 + extra
		if extra > 1024*1024 || end > uint64(len(b)) {
			return nil, ErrHeightmap
		}
		h.offsets = append(h.offsets, uint32(at))
		at = int(end)
	}
	if len(h.offsets) == 0 {
		return nil, ErrHeightmap
	}
	return h, nil
}

func (h *Heightmap) Header() HeightHeader {
	return HeightHeader{int32(binary.LittleEndian.Uint32(h.data[8:])), int32(binary.LittleEndian.Uint32(h.data[12:])),
		int32(binary.LittleEndian.Uint32(h.data[16:])), int32(binary.LittleEndian.Uint32(h.data[20:])), f32(h.data, 24), f32(h.data, 28)}
}
func heightNode(b []byte, at int) HeightNode {
	return HeightNode{Bounds{vector(b, at+4), vector(b, at+16)}, b[at+28], f32(b, at+29), f32(b, at+33), int(int32(binary.LittleEndian.Uint32(b[at+37:])))}
}
func (h *Heightmap) NodeCount() int     { return len(h.offsets) }
func (h *Heightmap) RetainedBytes() int { return len(h.data) + cap(h.offsets)*4 }
func (h *Heightmap) Node(row int) (HeightNode, bool) {
	if row < 0 || row >= len(h.offsets) {
		return HeightNode{}, false
	}
	return heightNode(h.data, int(h.offsets[row])), true
}
func (h *Heightmap) RawSample(row, x, y int) (uint16, bool) {
	n, ok := h.Node(row)
	if !ok || x < 0 || y < 0 || x >= n.Size || y >= n.Size {
		return 0, false
	}
	at := int(h.offsets[row]) + 45 + 2*(x*n.Size+y)
	return binary.LittleEndian.Uint16(h.data[at:]), true
}

// CanonicalSHA256 projects all fields retained by the C# Hmap/NodeCell reader
// plus the original UInt16 samples intercepted before its rescale/upscale.
// Uninterpreted header/trailer bytes remain protected by the input SHA.
func (h *Heightmap) CanonicalSHA256() string {
	digest := sha256.New()
	digest.Write(h.data[:32])
	for _, offset := range h.offsets {
		at := int(offset)
		n := heightNode(h.data, at)
		digest.Write(h.data[at : at+41])
		digest.Write(h.data[at+45 : at+45+n.Size*n.Size*2])
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// TerrainSurface is an explicit experimental policy over a single 1024m cell:
// 256 non-overlapping 64m leaves. Coordinates are local to the cell (0..1024),
// not the file's internal terrain-block offset or implicitly world coordinates.
// The source float scale is sampled directly. This is not the quantized World
// height policy, native collision, a walkability test, or static-model support.
type TerrainSurface struct {
	heights *Heightmap
	grid    [256]uint32 // row+1; no height duplication
}
type SurfaceSample struct {
	Height   float32 `json:"height"`
	Metadata [4]byte `json:"metadata"` // low nibble, preserved without guessing material/hole semantics
	NodeSize int     `json:"node_size"`
}

func NewTerrainSurface(h *Heightmap) (*TerrainSurface, error) {
	if h == nil {
		return nil, ErrHeightmap
	}
	root, _ := h.Node(0)
	if root.Bounds.Max.X-root.Bounds.Min.X != 1024 || root.Bounds.Max.Y-root.Bounds.Min.Y != 1024 {
		return nil, ErrHeightmap
	}
	s := &TerrainSurface{heights: h}
	for row := 0; row < h.NodeCount(); row++ {
		n, _ := h.Node(row)
		if n.Size == 0 {
			continue
		}
		x, y := n.Bounds.Min.X-root.Bounds.Min.X, n.Bounds.Min.Y-root.Bounds.Min.Y
		if n.Bounds.Max.X-n.Bounds.Min.X != 64 || n.Bounds.Max.Y-n.Bounds.Min.Y != 64 || x < 0 || y < 0 || x >= 1024 || y >= 1024 ||
			x != float32(int(x/64))*64 || y != float32(int(y/64))*64 {
			return nil, ErrHeightmap
		}
		i := int(x/64)*16 + int(y/64)
		if s.grid[i] != 0 {
			return nil, ErrHeightmap
		}
		s.grid[i] = uint32(row + 1)
	}
	for _, row := range s.grid {
		if row == 0 {
			return nil, ErrHeightmap
		}
	}
	return s, nil
}

func (s *TerrainSurface) At(localX, localY float32) (SurfaceSample, bool) {
	if !finite(localX) || !finite(localY) || localX < 0 || localY < 0 || localX >= 1024 || localY >= 1024 {
		return SurfaceSample{}, false
	}
	sx, sy := int(localX/64), int(localY/64)
	row := int(s.grid[sx*16+sy]) - 1
	n, _ := s.heights.Node(row)
	if n.HasHoles != 0 {
		return SurfaceSample{}, false
	} // Unknown hole mask: no fabricated floor.
	x, y := (localX-float32(sx*64))*float32(n.Size-1)/64, (localY-float32(sy*64))*float32(n.Size-1)/64
	x0, y0 := int(x), int(y)
	x1, y1 := min(x0+1, n.Size-1), min(y0+1, n.Size-1)
	coords := [4][2]int{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}}
	var heights [4]float32
	out := SurfaceSample{NodeSize: n.Size}
	for i, c := range coords {
		raw, _ := s.heights.RawSample(row, c[0], c[1])
		heights[i] = n.Offset + float32(raw&0xfff0)*n.Range
		out.Metadata[i] = byte(raw & 15)
	}
	tx, ty := x-float32(x0), y-float32(y0)
	lo := heights[0] + (heights[1]-heights[0])*tx
	hi := heights[2] + (heights[3]-heights[2])*tx
	out.Height = lo + (hi-lo)*ty
	if math.IsNaN(float64(out.Height)) || math.IsInf(float64(out.Height), 0) {
		return SurfaceSample{}, false
	}
	return out, true
}
