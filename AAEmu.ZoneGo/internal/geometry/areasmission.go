package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const (
	MaxAreaBlockBytes     = 64 * 1024 * 1024
	MaxAreaNameBytes      = 1023
	MaxAreaSectionRecords = 4096
	MaxAreaRecords        = 8192
	MaxAreaRecordPoints   = 10_000
	MaxAreaPoints         = 200_000
)

var ErrAreaBlock = errors.New("invalid or unsupported four-section area block")
var ErrAreaBlockRemainder = errors.New("opaque remainder outside strict area block profile")

// AreaSection identifies the four sections confirmed in the original block reader.
type AreaSection uint8

const (
	AreaForbidden AreaSection = iota
	AreaNavigationModifiers
	AreaDesignerForbidden
	AreaForbiddenBoundary
	areaSectionCount
)

func (s AreaSection) String() string {
	switch s {
	case AreaForbidden:
		return "ForbiddenArea"
	case AreaNavigationModifiers:
		return "NavigationModifiers"
	case AreaDesignerForbidden:
		return "DesignerForbiddenArea"
	case AreaForbiddenBoundary:
		return "ForbiddenBoundary"
	default:
		return "UNKNOWN"
	}
}

// AreaEnum64 preserves both archived words; Low32 is the stored runtime field.
// High32 remains explicit raw data, without enforcing a sign-extension policy.
type AreaEnum64 struct{ Low32, High32 uint32 }

func (v AreaEnum64) RawUint64() uint64 { return uint64(v.Low32) | uint64(v.High32)<<32 }

// AreaModifier contains archived values, not resolved runtime building IDs.
type AreaModifier struct {
	MissionType, WaypointConnections            AreaEnum64
	AlteredRaw                                  byte
	Height, NodeAutoConnectDistance, MaxZ, MinZ float32
	ArchiveBuildingID                           int32
	LightRaw                                    byte
}

// AreaRecord is detached from the input. Name preserves arbitrary bytes in a
// Go string (including embedded NUL); callers needing a C-string prefix choose it.
type AreaRecord struct {
	Name        string
	PointCount  int
	HasModifier bool
	Modifier    AreaModifier
}

type areaRecordIndex struct{ start, nameBytes, points, pointCount uint32 }
type areaSectionIndex struct{ start, count uint32 }

// AreaBlock owns one verified immutable buffer and compact per-record indexes.
// No mutable input slice or per-point object graph is exposed. Instances may
// share this block concurrently; coordinate offsets belong to their context.
type AreaBlock struct {
	data                              []byte
	records                           []areaRecordIndex
	sections                          [areaSectionCount]areaSectionIndex
	version                           uint32
	prefix, totalPoints               int
	inputSHA, prefixSHA, remainderSHA [sha256.Size]byte
}

// LoadAreaBlock accepts only a complete four-section block with no opaque suffix.
// This EOF requirement is an explicit portable profile, not a native EOF check.
func LoadAreaBlock(path, expectedSHA string) (*AreaBlock, error) {
	return loadAreaBlock(path, expectedSHA, true)
}

// LoadAreaBlockPrefix accepts the same four-section prefix and preserves a
// possible UNKNOWN suffix by byte count and hash. It does not parse a full areas file.
func LoadAreaBlockPrefix(path, expectedSHA string) (*AreaBlock, error) {
	return loadAreaBlock(path, expectedSHA, false)
}

func loadAreaBlock(path, expectedSHA string, strict bool) (*AreaBlock, error) {
	b, err := asset.Read(path, expectedSHA, MaxAreaBlockBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAreaBlock, err)
	}
	return parseAreaBlock(b, strict)
}

// scanAreaBlock validates extents/counts before any index allocation. A second
// scan fills the exact-size index without allocating objects for the points.
func scanAreaBlock(b []byte, indexes []areaRecordIndex, validateFloats bool) ([areaSectionCount]areaSectionIndex, int, int, int, error) {
	var sections [areaSectionCount]areaSectionIndex
	if len(b) < 20 || len(b) > MaxAreaBlockBytes {
		return sections, 0, 0, 0, ErrAreaBlock
	}
	version := binary.LittleEndian.Uint32(b)
	if version != 21 && version != 22 {
		return sections, 0, 0, 0, ErrAreaBlock
	}
	offset, rows, totalPoints := 4, 0, 0
	has := func(n int) bool { return n >= 0 && offset <= len(b) && n <= len(b)-offset }
	for section := AreaSection(0); section < areaSectionCount; section++ {
		if !has(4) {
			return sections, 0, 0, 0, ErrAreaBlock
		}
		count := uint64(binary.LittleEndian.Uint32(b[offset:]))
		offset += 4
		if count > MaxAreaSectionRecords || count > uint64(MaxAreaRecords-rows) {
			return sections, 0, 0, 0, ErrAreaBlock
		}
		// Even an empty-name, zero-point shape consumes 8 bytes; a modifier 46.
		minimum := uint64(8)
		if section == AreaNavigationModifiers {
			minimum = 46
		}
		if count*minimum > uint64(len(b)-offset) {
			return sections, 0, 0, 0, ErrAreaBlock
		}
		sections[section] = areaSectionIndex{uint32(rows), uint32(count)}
		for row := 0; row < int(count); row++ {
			start := offset
			if !has(4) {
				return sections, 0, 0, 0, ErrAreaBlock
			}
			nameBytes := uint64(binary.LittleEndian.Uint32(b[offset:]))
			offset += 4
			if nameBytes > MaxAreaNameBytes || nameBytes > uint64(len(b)-offset) {
				return sections, 0, 0, 0, ErrAreaBlock
			}
			offset += int(nameBytes)
			if section == AreaNavigationModifiers {
				if !has(38) {
					return sections, 0, 0, 0, ErrAreaBlock
				}
				if validateFloats {
					for _, o := range [...]int{17, 21, 25, 29} {
						if !finite(f32(b, offset+o)) {
							return sections, 0, 0, 0, ErrAreaBlock
						}
					}
				}
				offset += 38
			}
			if !has(4) {
				return sections, 0, 0, 0, ErrAreaBlock
			}
			pointCount := uint64(binary.LittleEndian.Uint32(b[offset:]))
			offset += 4
			if pointCount > MaxAreaRecordPoints || pointCount > uint64(MaxAreaPoints-totalPoints) || pointCount*12 > uint64(len(b)-offset) {
				return sections, 0, 0, 0, ErrAreaBlock
			}
			if validateFloats {
				for point := 0; point < int(pointCount); point++ {
					if !finiteVector(vector(b, offset+12*point)) {
						return sections, 0, 0, 0, ErrAreaBlock
					}
				}
			}
			if indexes != nil {
				indexes[rows] = areaRecordIndex{uint32(start), uint32(nameBytes), uint32(offset), uint32(pointCount)}
			}
			offset += int(pointCount) * 12
			totalPoints += int(pointCount)
			rows++
		}
	}
	return sections, offset, rows, totalPoints, nil
}

// parseAreaBlock takes ownership of b; only the private verified loader calls it
// outside tests. No exported parse API can retain a caller-owned mutable slice.
func parseAreaBlock(b []byte, strict bool) (*AreaBlock, error) {
	sections, prefix, rows, points, err := scanAreaBlock(b, nil, true)
	if err != nil {
		return nil, err
	}
	if strict && prefix != len(b) {
		return nil, fmt.Errorf("%w: %w", ErrAreaBlock, ErrAreaBlockRemainder)
	}
	indexes := make([]areaRecordIndex, rows)
	if _, _, _, _, err = scanAreaBlock(b, indexes, false); err != nil {
		return nil, err
	}
	return &AreaBlock{data: b, records: indexes, sections: sections,
		version: binary.LittleEndian.Uint32(b), prefix: prefix, totalPoints: points,
		inputSHA: sha256.Sum256(b), prefixSHA: sha256.Sum256(b[:prefix]), remainderSHA: sha256.Sum256(b[prefix:])}, nil
}

func (b *AreaBlock) Version() uint32         { return b.version }
func (b *AreaBlock) Bytes() int              { return len(b.data) }
func (b *AreaBlock) PrefixBytes() int        { return b.prefix }
func (b *AreaBlock) RemainingBytes() int     { return len(b.data) - b.prefix }
func (b *AreaBlock) RecordCount() int        { return len(b.records) }
func (b *AreaBlock) TotalPoints() int        { return b.totalPoints }
func (b *AreaBlock) SHA256() string          { return hex.EncodeToString(b.inputSHA[:]) }
func (b *AreaBlock) PrefixSHA256() string    { return hex.EncodeToString(b.prefixSHA[:]) }
func (b *AreaBlock) RemainderSHA256() string { return hex.EncodeToString(b.remainderSHA[:]) }

// IndexBytes is logical index storage only, excluding slice/object/runtime overhead.
func (b *AreaBlock) IndexBytes() int { return 16*len(b.records) + 8*int(areaSectionCount) }

func (b *AreaBlock) SectionCount(section AreaSection) (int, error) {
	if section >= areaSectionCount {
		return 0, ErrAreaBlock
	}
	return int(b.sections[section].count), nil
}

func (b *AreaBlock) recordIndex(section AreaSection, row int) (areaRecordIndex, error) {
	if section >= areaSectionCount || row < 0 || row >= int(b.sections[section].count) {
		return areaRecordIndex{}, ErrAreaBlock
	}
	return b.records[int(b.sections[section].start)+row], nil
}

func (b *AreaBlock) Record(section AreaSection, row int) (AreaRecord, error) {
	index, err := b.recordIndex(section, row)
	if err != nil {
		return AreaRecord{}, err
	}
	start := int(index.start) + 4
	result := AreaRecord{Name: string(b.data[start : start+int(index.nameBytes)]), PointCount: int(index.pointCount), HasModifier: section == AreaNavigationModifiers}
	if result.HasModifier {
		o := start + int(index.nameBytes)
		result.Modifier = AreaModifier{
			MissionType:         AreaEnum64{binary.LittleEndian.Uint32(b.data[o:]), binary.LittleEndian.Uint32(b.data[o+4:])},
			WaypointConnections: AreaEnum64{binary.LittleEndian.Uint32(b.data[o+8:]), binary.LittleEndian.Uint32(b.data[o+12:])},
			AlteredRaw:          b.data[o+16], Height: f32(b.data, o+17), NodeAutoConnectDistance: f32(b.data, o+21),
			MaxZ: f32(b.data, o+25), MinZ: f32(b.data, o+29), ArchiveBuildingID: int32(binary.LittleEndian.Uint32(b.data[o+33:])), LightRaw: b.data[o+37]}
	}
	return result, nil
}

func (b *AreaBlock) Point(section AreaSection, row, point int) (Vec3, error) {
	index, err := b.recordIndex(section, row)
	if err != nil {
		return Vec3{}, err
	}
	if point < 0 || point >= int(index.pointCount) {
		return Vec3{}, ErrAreaBlock
	}
	return vector(b.data, int(index.points)+12*point), nil
}

// RecordBounds describes archived XYZ extents, without spatial queries or offsets.
func (b *AreaBlock) RecordBounds(section AreaSection, row int) (Bounds, bool, error) {
	index, err := b.recordIndex(section, row)
	if err != nil {
		return Bounds{}, false, err
	}
	if index.pointCount == 0 {
		return Bounds{}, false, nil
	}
	first := vector(b.data, int(index.points))
	result := Bounds{Min: first, Max: first}
	for point := 1; point < int(index.pointCount); point++ {
		v := vector(b.data, int(index.points)+12*point)
		result.Min.X = min(result.Min.X, v.X)
		result.Max.X = max(result.Max.X, v.X)
		result.Min.Y = min(result.Min.Y, v.Y)
		result.Max.Y = max(result.Max.Y, v.Y)
		result.Min.Z = min(result.Min.Z, v.Z)
		result.Max.Z = max(result.Max.Z, v.Z)
	}
	return result, true, nil
}

func (b *AreaBlock) RecordSHA256(section AreaSection, row int) (string, error) {
	index, err := b.recordIndex(section, row)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b.data[int(index.start) : int(index.points)+12*int(index.pointCount)])
	return hex.EncodeToString(sum[:]), nil
}

func (b *AreaBlock) PointsSHA256(section AreaSection, row int) (string, error) {
	index, err := b.recordIndex(section, row)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b.data[int(index.points) : int(index.points)+12*int(index.pointCount)])
	return hex.EncodeToString(sum[:]), nil
}
