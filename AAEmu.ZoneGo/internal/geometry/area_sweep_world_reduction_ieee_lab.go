package geometry

import (
	"errors"
	"math"
)

var ErrAreaSweepWorldStateLab = errors.New("original area sweep World finite state profile")

// Source: Physics SHA256 b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20,
// base35000000, REA-040:35151419 point restoration,350946e4 strict double
// minimum,35094c21 final f32. Original paramsNULL/vertical500/+62=0 only.
// These detached projections assume qualified preserved pair postprocessing,
// valid disjoint scratch and known query data. They do not execute World
// enumeration, pruning, callbacks, material remap or certify a World Clear.

type AreaSweepPairWorldResultIEEELab struct {
	HasContact bool
	Travel64   float64
	Point      Vec3
}

// RestoreAreaSweepPairWorldResultIEEELab retains count0/1 independently of the
// scalar. An absent pair consumes no uninitialized contact or origin fields.
// With count1, restore +08 by f32(f64(localPoint)+origin64), not f32 addition.
// The supplied travel is the pair's retained L-T, never unprojection T.
func RestoreAreaSweepPairWorldResultIEEELab(hasContact bool, travel float64, localPoint Vec3, origin [3]float64) (AreaSweepPairWorldResultIEEELab, error) {
	if !hasContact {
		return AreaSweepPairWorldResultIEEELab{}, nil
	}
	if math.IsNaN(travel) || math.IsInf(travel, 0) || travel < 0 || travel >= 500 || !finiteVector(localPoint) {
		return AreaSweepPairWorldResultIEEELab{}, ErrAreaSweepWorldStateLab
	}
	var o rayTriangleIEEEOps
	var point [3]float32
	for i, v := range [3]float32{localPoint.X, localPoint.Y, localPoint.Z} {
		if math.IsNaN(origin[i]) || math.IsInf(origin[i], 0) {
			return AreaSweepPairWorldResultIEEELab{}, ErrAreaSweepWorldStateLab
		}
		point[i] = o.fromDouble(o.doubleAdd(float64(v), origin[i]))
	}
	if o.bad {
		return AreaSweepPairWorldResultIEEELab{}, ErrAreaSweepWorldStateLab
	}
	return AreaSweepPairWorldResultIEEELab{HasContact: true, Travel64: travel, Point: Vec3{point[0], point[1], point[2]}}, nil
}

// Point initially comes from the source query's ordered-box seed, supplied
// explicitly by the caller. No contact yet does not make that point irrelevant
// to later pruning. After a win it is the actual winning World contact point.
type AreaSweepWorldRetainedIEEELab struct {
	HasContact bool
	Distance64 float64
	Point      Vec3
}

func InitialAreaSweepWorldRetainedIEEELab(pointSeed Vec3) (AreaSweepWorldRetainedIEEELab, error) {
	if !finiteVector(pointSeed) {
		return AreaSweepWorldRetainedIEEELab{}, ErrAreaSweepWorldStateLab
	}
	return AreaSweepWorldRetainedIEEELab{Distance64: 1e10, Point: pointSeed}, nil
}

func areaSweepWorldStateValid(s AreaSweepWorldRetainedIEEELab) bool {
	if !finiteVector(s.Point) || math.IsNaN(s.Distance64) || math.IsInf(s.Distance64, 0) || s.Distance64 < 0 {
		return false
	}
	if !s.HasContact {
		return s.Distance64 == 1e10
	}
	return s.Distance64 < 500
}

// ReduceAreaSweepWorldPairIEEELab compares in double across PAIRS. No f32
// rounding between winners and no replacement on a tie (including its point).
// Missing/unsupported pairs must be handled by the caller as Unknown; absence
// here means a completed qualified pair with count0, not an omitted pair.
func ReduceAreaSweepWorldPairIEEELab(state AreaSweepWorldRetainedIEEELab, pair AreaSweepPairWorldResultIEEELab) (AreaSweepWorldRetainedIEEELab, bool, error) {
	if !areaSweepWorldStateValid(state) {
		return state, false, ErrAreaSweepWorldStateLab
	}
	if !pair.HasContact {
		return state, false, nil
	}
	if !finiteVector(pair.Point) || math.IsNaN(pair.Travel64) || math.IsInf(pair.Travel64, 0) || pair.Travel64 < 0 || pair.Travel64 >= 500 {
		return state, false, ErrAreaSweepWorldStateLab
	}
	if state.Distance64 > pair.Travel64 {
		return AreaSweepWorldRetainedIEEELab{HasContact: true, Distance64: pair.Travel64, Point: pair.Point}, true, nil
	}
	return state, false, nil
}

// AreaSweepWorldDistanceIEEELab returns the scalar only at query completion.
// Both a zero-distance winner and no winner return0. The caller must preserve
// HasContact and Point instead of reconstructing them from this scalar.
func AreaSweepWorldDistanceIEEELab(state AreaSweepWorldRetainedIEEELab) (float32, error) {
	if !areaSweepWorldStateValid(state) {
		return 0, ErrAreaSweepWorldStateLab
	}
	if state.Distance64 >= 1e10 {
		return 0, nil
	}
	d := float32(state.Distance64)
	if !finite(d) {
		return 0, ErrAreaSweepWorldStateLab
	}
	return d, nil
}
