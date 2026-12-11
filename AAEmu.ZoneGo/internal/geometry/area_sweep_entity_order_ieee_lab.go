package geometry

import "errors"

var ErrAreaSweepEntityOrderLab = errors.New("original area sweep finite entity bounds/order profile")

// REA-043, Physics SHA256 b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20,
// base35000000. Bounds are the included ENTITY R's World AABB at R+08/+14,
// not the spatial node, a piece, RenderBox, static enclosure or swept BV.
// Identity is an opaque caller handle, never a secondary sorting key.
type AreaSweepEntityBoundsIEEELab struct {
	Identity  uint64
	Low, High Vec3
}

// SortAreaSweepEntityRosterIEEELab ports3507c1e0, including unstable ties.
// The roster is caller-owned query/cache state. Reuse its permutation on a
// qualified cache hit; do not sort immutable shared geometry definitions.
// Finite bounds and representable i32 index sums are this lab profile. On
// input error no permutation occurs. Empty input produces no point seed.
func SortAreaSweepEntityRosterIEEELab(roster []AreaSweepEntityBoundsIEEELab) (Vec3, bool, error) {
	if uint64(len(roster)) > 1<<30 {
		return Vec3{}, false, ErrAreaSweepEntityOrderLab
	}
	for _, e := range roster {
		if !finiteVector(e.Low) || !finiteVector(e.High) {
			return Vec3{}, false, ErrAreaSweepEntityOrderLab
		}
	}
	if len(roster) == 0 {
		return Vec3{}, false, nil
	}
	var o rayTriangleIEEEOps
	a, b := [3]float32{}, [3]float32{0, 0, -1}
	key := func(e AreaSweepEntityBoundsIEEELab, pivot bool) float32 {
		l := sweptBVDot(&o, a, [3]float32{e.Low.X, e.Low.Y, e.Low.Z}, true)
		h := sweptBVDot(&o, b, [3]float32{e.High.X, e.High.Y, e.High.Z}, true)
		if pivot {
			return o.add(l, h)
		}
		return o.add(h, l)
	}
	var sortRange func(int, int)
	sortRange = func(l, r int) {
		for l < r {
			mid := (l + r) >> 1
			roster[l], roster[mid] = roster[mid], roster[l]
			k := l
			for j := l + 1; j <= r; j++ {
				if !(key(roster[j], false) >= key(roster[l], true)) {
					k++
					roster[k], roster[j] = roster[j], roster[k]
				}
			}
			roster[l], roster[k] = roster[k], roster[l]
			sortRange(l, k-1)
			l = k + 1
		}
	}
	sortRange(0, len(roster)-1)
	// With a=(0,0,0), b=(0,0,-1) and prevalidated finite bounds, the
	// sort's zero products and signed single-component keys stay finite.
	return roster[len(roster)-1].High, true, nil
}

// SkipAreaSweepEntityIEEELab ports35094210..f3 for the original -500Z
// coefficients. Diagonal squared is multiplied on BOTH sides, literally.
// Strict JA skips only this entity, never terminates the roster. Non-finites
// are Unknown here; Native unordered handling is not converted into a miss.
func SkipAreaSweepEntityIEEELab(entity AreaSweepEntityBoundsIEEELab, retainedPoint Vec3) (bool, error) {
	if !finiteVector(entity.Low) || !finiteVector(entity.High) || !finiteVector(retainedPoint) {
		return false, ErrAreaSweepEntityOrderLab
	}
	var o rayTriangleIEEEOps
	a, b := [3]float32{}, [3]float32{0, 0, -1}
	l, h := [3]float32{entity.Low.X, entity.Low.Y, entity.Low.Z}, [3]float32{entity.High.X, entity.High.Y, entity.High.Z}
	d := [3]float32{o.sub(h[0], l[0]), o.sub(h[1], l[1]), o.sub(h[2], l[2])}
	diagonal := o.add(o.add(o.mul(d[1], d[1]), o.mul(d[0], d[0])), o.mul(d[2], d[2]))
	p := o.add(o.add(o.mul(o.add(b[0], a[0]), retainedPoint.X), o.mul(o.add(a[1], b[1]), retainedPoint.Y)), o.mul(o.add(b[2], a[2]), retainedPoint.Z))
	q := o.add(sweptBVDot(&o, a, l, true), sweptBVDot(&o, b, h, true))
	left, right := o.mul(q, diagonal), o.mul(p, diagonal)
	if o.bad {
		return false, ErrAreaSweepEntityOrderLab
	}
	return left > right, nil
}
