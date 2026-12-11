package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

// These bounds define a portable source profile, not universal engine limits.
const (
	MaxNativeTerrainBytes   = 16 * 1024 * 1024
	NativeTerrainNodeCount  = 341
	NativeTerrainLeafCount  = 256
	nativeTerrainIndexBytes = NativeTerrainNodeCount*4 + NativeTerrainLeafCount*2
)

var ErrNativeTerrain = errors.New("invalid native terrain source")
var ErrNativeTerrainProfile = errors.New("unsupported native terrain source profile")
var ErrNativeTerrainRange = errors.New("native terrain source index outside domain")

// NativeTerrainCellSamplesV1 owns its verified input. It queries archived source
// samples, before PhysicalWorld scaling, caches, material mapping or seam edits.
// No accessor exposes the backing buffer or changes read caches.
type NativeTerrainCellSamplesV1 struct {
	data         []byte
	inputSHA     [sha256.Size]byte
	offsets      [NativeTerrainNodeCount]uint32
	leaves       [NativeTerrainLeafCount]uint16
	cellX, cellY uint8
}

type NativeTerrainNode struct {
	Index                                                 uint16
	RecordOffset                                          uint32
	ArchivedBounds                                        Bounds
	OriginMeters                                          [2]int32
	WidthMeters                                           uint16
	FlagsRaw                                              byte
	HeightOffset, Range                                   float32
	Side, SidePaddingRaw                                  uint16
	Shift                                                 uint8
	InverseLOD                                            float32
	SampleOffset, SampleBytes                             uint32
	LODOffset, SurfaceOffset, SurfaceBytes, TrailerOffset uint32
}

// TypeLow5 is available only when an archived u16 was present. Hole is the
// separate native branch result, including a node with no sample buffer.
type NativeTerrainSample struct {
	SourceHeight float32
	HasSamples   bool
	Hole         bool
	NodeIndex    uint16
	GlobalQ      [2]uint16
	typeLow5     byte
}

func (s NativeTerrainSample) TypeLow5() (byte, bool) { return s.typeLow5, s.HasSamples }

func LoadNativeTerrainCellSamplesV1(path, expectedSHA string, cellX, cellY int) (*NativeTerrainCellSamplesV1, error) {
	if cellX < 0 || cellX > 7 || cellY < 0 || cellY > 7 {
		return nil, ErrNativeTerrainRange
	}
	b, err := asset.Read(path, expectedSHA, MaxNativeTerrainBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNativeTerrain, err)
	}
	return parseNativeTerrainOwned(b, cellX, cellY)
}

func nativeTerrainBad(reason string) error { return fmt.Errorf("%w: %s", ErrNativeTerrain, reason) }
func nativeTerrainUnsupported(reason string) error {
	return fmt.Errorf("%w: %w: %s", ErrNativeTerrain, ErrNativeTerrainProfile, reason)
}
func nativeTerrainFinite(x float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0)
}
func nativeTerrainFloat(b []byte, at int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(b[at:]))
}

// parseNativeTerrainOwned takes exclusive ownership; only the verified public
// file loader is available outside this package.
func parseNativeTerrainOwned(b []byte, cellX, cellY int) (*NativeTerrainCellSamplesV1, error) {
	if cellX < 0 || cellX > 7 || cellY < 0 || cellY > 7 {
		return nil, ErrNativeTerrainRange
	}
	if len(b) < 160 || len(b) > MaxNativeTerrainBytes {
		return nil, nativeTerrainBad("input length")
	}
	if binary.LittleEndian.Uint32(b) != 24 {
		return nil, nativeTerrainUnsupported("v24 header required")
	}
	if uint64(binary.LittleEndian.Uint32(b[4:])) != uint64(len(b)) {
		return nil, nativeTerrainBad("chunk size")
	}
	want := [4]uint32{4096, 2, 64, 128}
	for i, v := range want {
		if binary.LittleEndian.Uint32(b[8+i*4:]) != v {
			return nil, nativeTerrainUnsupported("header context 4096/2/64/128 required")
		}
	}
	t := &NativeTerrainCellSamplesV1{data: b, inputSHA: sha256.Sum256(b), cellX: uint8(cellX), cellY: uint8(cellY)}
	cursor := uint64(160)
	row := 0
	var archiveX, archiveY float32
	var walk func(int, int, int) error
	walk = func(x, y, width int) error {
		if row >= NativeTerrainNodeCount || cursor > uint64(len(b)) || uint64(len(b))-cursor < 45 {
			return nativeTerrainBad("truncated node header")
		}
		at := int(cursor)
		if binary.LittleEndian.Uint32(b[at:]) != 5 {
			return nativeTerrainUnsupported("node v5 required")
		}
		side := binary.LittleEndian.Uint16(b[at+37:])
		// These are the grids actually observed in the accepted cell profile. Shift
		// and inverse are still derived using 300e1ec0, rather than a lookup table.
		switch side {
		case 0, 2, 5, 9, 17, 33:
		default:
			return nativeTerrainUnsupported("unobserved or unsafe grid side")
		}
		surfaceBytes := uint64(binary.LittleEndian.Uint32(b[at+41:]))
		n := uint64(45) + uint64(side)*uint64(side)*2 + 20 + surfaceBytes + 36
		if n > uint64(len(b))-cursor {
			return nativeTerrainBad("truncated node blocks")
		}
		for i := 0; i < 6; i++ {
			if !nativeTerrainFinite(nativeTerrainFloat(b, at+4+i*4)) {
				return nativeTerrainUnsupported("non-finite bounds")
			}
		}
		for i := 0; i < 3; i++ {
			if nativeTerrainFloat(b, at+4+i*4) > nativeTerrainFloat(b, at+16+i*4) {
				return nativeTerrainBad("inverted archived bounds")
			}
		}
		if row == 0 {
			archiveX, archiveY = nativeTerrainFloat(b, at+4), nativeTerrainFloat(b, at+8)
			if archiveX < 0 || archiveY < 0 || archiveX > 7168 || archiveY > 7168 ||
				math.Mod(float64(archiveX), 1024) != 0 || math.Mod(float64(archiveY), 1024) != 0 {
				return nativeTerrainUnsupported("archived source tile origin")
			}
		}
		// The archive's AABB frame is retained, independently of the caller's
		// explicit logical cell. Height quad lookup uses grid indices, not AABBs.
		if nativeTerrainFloat(b, at+4) != archiveX+float32(x) || nativeTerrainFloat(b, at+8) != archiveY+float32(y) || nativeTerrainFloat(b, at+16) != archiveX+float32(x+width) || nativeTerrainFloat(b, at+20) != archiveY+float32(y+width) {
			return nativeTerrainUnsupported("archived local node geometry")
		}
		offset, scale := nativeTerrainFloat(b, at+29), nativeTerrainFloat(b, at+33)
		maxHeight := float32(float32(65504) * scale)
		if !nativeTerrainFinite(offset) || !nativeTerrainFinite(scale) || scale < 0 || !nativeTerrainFinite(maxHeight) || !nativeTerrainFinite(float32(offset+maxHeight)) {
			return nativeTerrainUnsupported("non-finite or unsafe height range")
		}
		t.offsets[row] = uint32(cursor)
		if width == 64 {
			t.leaves[(x/64)*16+y/64] = uint16(row)
		}
		row++
		cursor += n
		if width > 64 {
			half := width / 2
			for child := 0; child < 4; child++ {
				if err := walk(x+(child&1)*half, y+(child>>1)*half, half); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(0, 0, 1024); err != nil {
		return nil, err
	}
	if row != NativeTerrainNodeCount || cursor != uint64(len(b)) {
		return nil, nativeTerrainBad("node count or trailing bytes")
	}
	return t, nil
}

func (t *NativeTerrainCellSamplesV1) InputSHA256() string { return hex.EncodeToString(t.inputSHA[:]) }
func (t *NativeTerrainCellSamplesV1) InputBytes() int     { return len(t.data) }
func (t *NativeTerrainCellSamplesV1) IndexBytes() int     { return nativeTerrainIndexBytes }

// RetainedBytes counts owned payload, indexes, SHA and cell coordinates. It
// excludes Go object headers/padding and is not a resident-memory measurement.
func (t *NativeTerrainCellSamplesV1) RetainedBytes() int {
	return len(t.data) + nativeTerrainIndexBytes + sha256.Size + 2
}
func (t *NativeTerrainCellSamplesV1) NodeCount() int   { return NativeTerrainNodeCount }
func (t *NativeTerrainCellSamplesV1) Cell() (int, int) { return int(t.cellX), int(t.cellY) }
func (t *NativeTerrainCellSamplesV1) Header160() [160]byte {
	var v [160]byte
	copy(v[:], t.data[:160])
	return v
}

func nativeTerrainGeometry(row int) (x, y, width int) {
	width = 1024
	for row != 0 {
		row--
		width /= 2
		side := width / 64
		subtree := (4*side*side - 1) / 3
		child := row / subtree
		row %= subtree
		x += (child & 1) * width
		y += (child >> 1) * width
	}
	return
}
func nativeTerrainLOD(side uint16) (uint8, float32) {
	shift := uint8(0)
	for n := int(side) - 1; n > 0 && n < 32; n *= 2 {
		shift++
	}
	if side < 2 {
		return shift, 1
	}
	return shift, float32(1) / float32(32/int(side-1))
}
func (t *NativeTerrainCellSamplesV1) Node(row int) (NativeTerrainNode, bool) {
	if row < 0 || row >= NativeTerrainNodeCount {
		return NativeTerrainNode{}, false
	}
	at := int(t.offsets[row])
	side := binary.LittleEndian.Uint16(t.data[at+37:])
	shift, inv := nativeTerrainLOD(side)
	x, y, w := nativeTerrainGeometry(row)
	sample := uint32(at + 45)
	sampleBytes := uint32(side) * uint32(side) * 2
	lod := sample + sampleBytes
	surfaces := lod + 20
	extra := binary.LittleEndian.Uint32(t.data[at+41:])
	b := Bounds{Min: Vec3{nativeTerrainFloat(t.data, at+4), nativeTerrainFloat(t.data, at+8), nativeTerrainFloat(t.data, at+12)}, Max: Vec3{nativeTerrainFloat(t.data, at+16), nativeTerrainFloat(t.data, at+20), nativeTerrainFloat(t.data, at+24)}}
	return NativeTerrainNode{Index: uint16(row), RecordOffset: uint32(at), ArchivedBounds: b, OriginMeters: [2]int32{int32(int(t.cellX)*1024 + x), int32(int(t.cellY)*1024 + y)}, WidthMeters: uint16(w), FlagsRaw: t.data[at+28], HeightOffset: nativeTerrainFloat(t.data, at+29), Range: nativeTerrainFloat(t.data, at+33), Side: side, SidePaddingRaw: binary.LittleEndian.Uint16(t.data[at+39:]), Shift: shift, InverseLOD: inv, SampleOffset: sample, SampleBytes: sampleBytes, LODOffset: lod, SurfaceOffset: surfaces, SurfaceBytes: extra, TrailerOffset: surfaces + extra}, true
}
func (t *NativeTerrainCellSamplesV1) RawSample(row, x, y int) (uint16, bool) {
	if row < 0 || row >= NativeTerrainNodeCount {
		return 0, false
	}
	at := int(t.offsets[row])
	side := int(binary.LittleEndian.Uint16(t.data[at+37:]))
	if x < 0 || y < 0 || x >= side || y >= side {
		return 0, false
	}
	return binary.LittleEndian.Uint16(t.data[at+45+2*(x*side+y):]), true
}

// CopyBytes copies even opaque archived blocks, without returning an alias.
func (t *NativeTerrainCellSamplesV1) CopyBytes(offset uint32, dst []byte) (int, error) {
	if uint64(offset) > uint64(len(t.data)) {
		return 0, ErrNativeTerrainRange
	}
	n := copy(dst, t.data[int(offset):])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}

// Sample uses integer source-grid coordinates within this one cell. The global
// q used by the native fractional math is reconstructed in the proven 0..4095
// domain. This method does not emulate direct-mapped callback caches.
func (t *NativeTerrainCellSamplesV1) Sample(qx, qy int) (NativeTerrainSample, error) {
	if qx < 0 || qx >= 512 || qy < 0 || qy >= 512 {
		return NativeTerrainSample{}, ErrNativeTerrainRange
	}
	row := t.leaves[(qx>>5)*16+(qy>>5)]
	at := int(t.offsets[row])
	side := binary.LittleEndian.Uint16(t.data[at+37:])
	gx, gy := int(t.cellX)*512+qx, int(t.cellY)*512+qy
	result := NativeTerrainSample{NodeIndex: row, GlobalQ: [2]uint16{uint16(gx), uint16(gy)}, Hole: true}
	if side == 0 {
		return result, nil
	}
	shift, inv := nativeTerrainLOD(side)
	mask := int(side) - 2
	ix, iy := (gx>>shift)&mask, (gy>>shift)&mask
	sample := at + 45
	raw := binary.LittleEndian.Uint16(t.data[sample+2*(ix*int(side)+iy):])
	result.HasSamples = true
	result.typeLow5 = byte(raw & 31)
	result.Hole = result.typeLow5 == 31
	scale, offset := nativeTerrainFloat(t.data, at+33), nativeTerrainFloat(t.data, at+29)
	if shift == 0 {
		result.SourceHeight = float32(float32(float32(raw&0xffe0)*scale) + offset)
		return result, nil
	}
	fx := float32(float32(float32(gx)*inv) - float32(gx>>shift))
	fy := float32(float32(float32(gy)*inv) - float32(gy>>shift))
	ox, oy := float32(1-fx), float32(1-fy)
	h00 := float32(raw & 0xffe0)
	h10 := float32(binary.LittleEndian.Uint16(t.data[sample+2*((ix+1)*int(side)+iy):]) & 0xffe0)
	h01 := float32(binary.LittleEndian.Uint16(t.data[sample+2*(ix*int(side)+iy+1):]) & 0xffe0)
	h11 := float32(binary.LittleEndian.Uint16(t.data[sample+2*((ix+1)*int(side)+iy+1):]) & 0xffe0)
	v := float32(float32(h10*fx) * oy)
	v = float32(v + float32(float32(h00*ox)*oy))
	v = float32(v + float32(float32(h01*ox)*fy))
	v = float32(v + float32(float32(h11*fx)*fy))
	result.SourceHeight = float32(float32(v*scale) + offset)
	return result, nil
}

func (t *NativeTerrainCellSamplesV1) SampleStreamSHA256() string {
	digest := sha256.New()
	for _, at := range t.offsets {
		side := uint32(binary.LittleEndian.Uint16(t.data[at+37:]))
		digest.Write(t.data[at+45 : at+45+side*side*2])
	}
	return hex.EncodeToString(digest.Sum(nil))
}
func (t *NativeTerrainCellSamplesV1) SourceProjectionSHA256() string {
	digest := sha256.New()
	var v [5]byte
	for _, at := range t.offsets {
		side := uint32(binary.LittleEndian.Uint16(t.data[at+37:]))
		offset, scale := nativeTerrainFloat(t.data, int(at)+29), nativeTerrainFloat(t.data, int(at)+33)
		for i := uint32(0); i < side*side; i++ {
			raw := binary.LittleEndian.Uint16(t.data[at+45+i*2:])
			height := float32(float32(float32(raw&0xffe0)*scale) + offset)
			binary.LittleEndian.PutUint32(v[:], math.Float32bits(height))
			v[4] = byte(raw & 31)
			digest.Write(v[:])
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}
