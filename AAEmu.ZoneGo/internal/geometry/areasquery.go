package geometry

import (
	"errors"
	"math"
)

// ArchivedModifierQueryIEEEProfile is a laboratory numeric profile, not a claim
// about the retail process's unobserved MXCSR, FTZ/DAZ or exception state.
const ArchivedModifierQueryIEEEProfile = "laboratory-ieee754-f32-rne-preserve-subnormals-v1"

var ErrAreaQueryNonfinite = errors.New("archived area IEEE query requires finite inputs")
var ErrAreaQueryArithmetic = errors.New("archived area IEEE query produced a nonfinite intermediate")

// ContainsArchivedModifierIEEE queries one modifier in archived coordinates.
// It preserves the original bbox seeds/ties, Height gate and ordered ray steps
// under the declared IEEE profile. It allocates no point/name copies or caches.
// Nonfinite intermediates return an error: this is an additional laboratory
// restriction, not a reconstructed native failure policy. Runtime building IDs,
// overlapping-area selection, offsets, physics and waypoint use remain outside
// this API. Native MXCSR parity is unverified; no worker calls this method.
func (b *AreaBlock) ContainsArchivedModifierIEEE(row int, point Vec3) (bool, error) {
	return b.containsArchivedModifierFrameIEEE(row, point, areaQueryFrameIEEE{})
}

func (b *AreaBlock) containsArchivedModifierFrameIEEE(row int, point Vec3, frame areaQueryFrameIEEE) (bool, error) {
	if b == nil {
		return false, ErrAreaBlock
	}
	index, err := b.recordIndex(AreaNavigationModifiers, row)
	if err != nil {
		return false, err
	}
	if !finiteVector(point) {
		return false, ErrAreaQueryNonfinite
	}
	if frame.applyOffset && (!finite(frame.offset.X) || !finite(frame.offset.Y)) {
		return false, ErrAreaQueryNonfinite
	}
	var bounds Bounds
	if frame.applyOffset {
		// The loader prepares translated vertices before any later Z query.
		// Reject an invalid translated frame even when this query is outside Z.
		bounds, err = b.areaQueryBoundsFrameIEEE(index, frame)
		if err != nil {
			return false, err
		}
	}
	o := int(index.start) + 4 + int(index.nameBytes)
	height, maxZ, minZ := f32(b.data, o+17), f32(b.data, o+25), f32(b.data, o+29)
	if !finite(height) || !finite(maxZ) || !finite(minZ) {
		return false, ErrAreaQueryNonfinite
	}
	if height > math.Float32frombits(0x3727c5ac) && (minZ > point.Z || point.Z > maxZ) {
		return false, nil
	}
	if !frame.applyOffset {
		bounds, err = b.areaQueryBoundsFrameIEEE(index, frame)
		if err != nil {
			return false, err
		}
	}
	return b.areaQueryXYFrameIEEE(index, point, &bounds, frame)
}

// Native 31091200 seeds; 310430d0 copies the new component on an equal compare,
// including either sign of zero. These are not the diagnostic RecordBounds.
func (b *AreaBlock) areaQueryBoundsIEEE(index areaRecordIndex) (Bounds, error) {
	return b.areaQueryBoundsFrameIEEE(index, areaQueryFrameIEEE{})
}

func (b *AreaBlock) areaQueryBoundsFrameIEEE(index areaRecordIndex, frame areaQueryFrameIEEE) (Bounds, error) {
	const seed float32 = 9_999_999
	result := Bounds{Vec3{seed, seed, seed}, Vec3{-seed, -seed, -seed}}
	for i := 0; i < int(index.pointCount); i++ {
		p, err := b.areaQueryPointFrameIEEE(index, i, frame)
		if err != nil {
			return Bounds{}, err
		}
		if !finiteVector(p) {
			return Bounds{}, ErrAreaQueryNonfinite
		}
		if p.X <= result.Min.X {
			result.Min.X = p.X
		}
		if p.Y <= result.Min.Y {
			result.Min.Y = p.Y
		}
		if p.Z <= result.Min.Z {
			result.Min.Z = p.Z
		}
		if p.X >= result.Max.X {
			result.Max.X = p.X
		}
		if p.Y >= result.Max.Y {
			result.Max.Y = p.Y
		}
		if p.Z >= result.Max.Z {
			result.Max.Z = p.Z
		}
	}
	return result, nil
}

// The optional bbox matches the lower-level 3102d2b4 helper. The public modifier
// query always supplies its derived bbox, as native AreaContains does.
func (b *AreaBlock) areaQueryXYIEEE(index areaRecordIndex, point Vec3, bounds *Bounds) (bool, error) {
	return b.areaQueryXYFrameIEEE(index, point, bounds, areaQueryFrameIEEE{})
}

func (b *AreaBlock) areaQueryXYFrameIEEE(index areaRecordIndex, point Vec3, bounds *Bounds, frame areaQueryFrameIEEE) (bool, error) {
	return containsArchivedPolygonXYIEEE(int(index.pointCount), point, bounds, func(i int) (Vec3, error) {
		return b.areaQueryPointFrameIEEE(index, i, frame)
	})
}

// Both verified native unindexed readers use these same ordered SSE steps.
// Accessors preserve the shared archive/translated view without copying points.
func containsArchivedPolygonXYIEEE(count int, point Vec3, bounds *Bounds, vertex func(int) (Vec3, error)) (bool, error) {
	if bounds != nil && (point.X < bounds.Min.X || point.X >= bounds.Max.X || point.Y < bounds.Min.Y || point.Y >= bounds.Max.Y) {
		return false, nil
	}
	inside := false
	for i := 0; i < count; i++ {
		j := i + 1
		if j == count {
			j = 0
		}
		a, err := vertex(i)
		if err != nil {
			return false, err
		}
		next, err := vertex(j)
		if err != nil {
			return false, err
		}
		if !((next.Y <= point.Y && point.Y < a.Y) || (a.Y <= point.Y && point.Y < next.Y)) {
			continue
		}
		// Explicit conversions preserve the individual SSE scalar rounding steps;
		// do not replace this with float64 or a contracted/reassociated expression.
		dy := float32(a.Y - next.Y)
		dx := float32(a.X - next.X)
		queryDy := float32(point.Y - next.Y)
		if !finite(dy) || !finite(dx) || !finite(queryDy) {
			return false, ErrAreaQueryArithmetic
		}
		product := float32(dx * queryDy)
		if !finite(product) {
			return false, ErrAreaQueryArithmetic
		}
		ratio := float32(product / dy)
		if !finite(ratio) {
			return false, ErrAreaQueryArithmetic
		}
		crossX := float32(ratio + next.X)
		if !finite(crossX) {
			return false, ErrAreaQueryArithmetic
		}
		if crossX > point.X {
			inside = !inside
		}
	}
	return inside, nil
}
