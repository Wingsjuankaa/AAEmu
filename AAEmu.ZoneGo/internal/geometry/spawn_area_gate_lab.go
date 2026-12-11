package geometry

import (
	"encoding/binary"
	"fmt"
)

// OriginalSpawnAreaGateLab is only the navigation prerequisite of3933f340.
// It does not report physical clearance or permit creation of an actor.
type OriginalSpawnAreaGateLab struct {
	NavigationType uint16
	Forbidden      bool
}

// OriginalSpawnAreaGateSourceIEEE queries one immutable source block in the
// caller's explicit XY frame. It preserves310515f8's priority for mask0x1fe,
// then3104aa48(true)->3117e990's ForbiddenArea selection for type2. The known
// unindexed3117c328 predicate is reused; accelerated bins, native registration,
// runtime building IDs and MXCSR are not accepted by this source-only API.
// A matching Waypoint3DSurface modifier requires311b4514 and stays unsupported.
func (b *AreaBlock) OriginalSpawnAreaGateSourceIEEE(point Vec3, offset Vec2) (OriginalSpawnAreaGateLab, error) {
	if b == nil {
		return OriginalSpawnAreaGateLab{}, ErrAreaBlock
	}
	if !finiteVector(point) || !finite(offset.X) || !finite(offset.Y) {
		return OriginalSpawnAreaGateLab{}, ErrAreaQueryNonfinite
	}
	frame := areaQueryFrameIEEE{offset: offset, applyOffset: true}
	section := b.sections[AreaNavigationModifiers]
	// Native compares the low32 MissionType only; the archived high word is
	// retained by AreaBlock and is not an invented additional selector.
	for _, kind := range []struct {
		mission uint32
		nav     uint16
	}{{0, 4}, {4, 8}, {1, 0x20}, {2, 0x10}, {5, 0x100}} {
		for row := 0; row < int(section.count); row++ {
			index := b.records[int(section.start)+row]
			o := int(index.start) + 4 + int(index.nameBytes)
			if binary.LittleEndian.Uint32(b.data[o:]) != kind.mission {
				continue
			}
			inside, err := b.containsArchivedModifierFrameIEEE(row, point, frame)
			if err != nil {
				return OriginalSpawnAreaGateLab{}, err
			}
			if inside {
				if kind.nav == 8 {
					return OriginalSpawnAreaGateLab{}, fmt.Errorf("original Waypoint3DSurface containment requires311b4514")
				}
				return OriginalSpawnAreaGateLab{NavigationType: kind.nav}, nil
			}
		}
	}
	result := OriginalSpawnAreaGateLab{NavigationType: 2}
	section = b.sections[AreaForbidden]
	for row := 0; row < int(section.count); row++ {
		index := b.records[int(section.start)+row]
		bounds, err := b.areaQueryBoundsFrameIEEE(index, frame)
		if err != nil {
			return OriginalSpawnAreaGateLab{}, err
		}
		inside, err := ContainsArchivedRoamingPolygonViewIEEE(int(index.pointCount), point, &bounds, func(i int) (Vec3, error) {
			return b.areaQueryPointFrameIEEE(index, i, frame)
		})
		if err != nil {
			return OriginalSpawnAreaGateLab{}, err
		}
		if inside {
			result.Forbidden = true
			return result, nil
		}
	}
	return result, nil
}
