package entity

import (
	"errors"
	"fmt"
	"math"
)

// Native310eaf38 returns goal result2 before PathFind when the target-relative
// anchor is already farther away than the corrected backoff length.
var ErrOriginalBackoffAnchorSeparatedLab = errors.New("original backoff anchor already separated")

// Exact default attack_Base operands from original3497/AI13 and X2AI.
// These values are goal inputs, not locomotion/skill permissions.
const (
	OriginalAttackBranchThresholdLab float32 = .3
	OriginalAttackBackoffMinimumLab  float32 = .5
	OriginalAttackBackoffDurationLab float32 = .5
	OriginalAttackBackoffFlagsLab    uint32  = 0x100800
)

// OriginalAIUnitDistanceLab ports server3925af80 for already-qualified singleton
// actor AimSpheres and WORLD root poses: f32 (Y²+X²)+Z² center length, then the
// strict minimum with the existing original39ce6aa0 sphere distance. Shape
// overlap stays negative. This does not synthesize body geometry or grant Use.
func OriginalAIUnitDistanceLab(sourcePose, targetPose [3]float32, source, target AIAimSphereLab) (float32, error) {
	for _, pose := range [2][3]float32{sourcePose, targetPose} {
		for _, x := range pose {
			if !finiteNumber(x) {
				return 0, fmt.Errorf("finite original unit pose required")
			}
		}
	}
	dx, dy, dz := float32(targetPose[0]-sourcePose[0]), float32(targetPose[1]-sourcePose[1]), float32(targetPose[2]-sourcePose[2])
	xx, yy, zz := float32(dx*dx), float32(dy*dy), float32(dz*dz)
	sum := float32(float32(yy+xx) + zz)
	center := float32(math.Sqrt(float64(sum)))
	sphere, err := DistanceAIAimSpheresLab(source, target)
	if err != nil {
		return 0, err
	}
	if !finiteNumber(center) {
		return 0, fmt.Errorf("original center distance overflow")
	}
	if center <= sphere {
		return center, nil
	}
	return sphere, nil
}

// OriginalAttackBackoffClockLab uses the original310eaf38 PathFound clock:
// signed microtick difference -> f32 -> separate MULSS1e-6, strict duration<age.
// It starts only after the caller admits the source route, not while waiting for
// an unavailable geometry/pair. Time expiry is no authority to move.
type OriginalAttackBackoffClockLab struct{ StartedMicros int64 }

func (c OriginalAttackBackoffClockLab) ExpiredLab(nowMicros int64) (bool, error) {
	if c.StartedMicros < 0 || nowMicros < c.StartedMicros {
		return false, fmt.Errorf("monotonic backoff clock required")
	}
	elapsed := float32(float32(nowMicros-c.StartedMicros) * math.Float32frombits(0x358637bd))
	return OriginalAttackBackoffDurationLab < elapsed, nil
}

// OriginalAttackBackoffReferenceLab ports the fresh ground default direction8,
// flags0x100800 branch of310e8748/310eaf38. It uses the CURRENT qualified actor
// pass radius, not an aim radius, and the original geometric unit distance.
// The result is only a path candidate: the existing source planner and every
// quantized segment must admit it before World receives a Move proposal.
func OriginalAttackBackoffReferenceLab(sourcePose, targetPose [3]float32, unitDistance, passRadius float32) ([3]float32, error) {
	var zero [3]float32
	if !finiteNumber(unitDistance) || !finiteNumber(passRadius) || passRadius < 0 {
		return zero, fmt.Errorf("qualified backoff distance/radius required")
	}
	for _, p := range [2][3]float32{sourcePose, targetPose} {
		for _, x := range p {
			if !finiteNumber(x) {
				return zero, fmt.Errorf("finite backoff root pose required")
			}
		}
	}
	dx, dy := float32(targetPose[0]-sourcePose[0]), float32(targetPose[1]-sourcePose[1])
	xx, yy := float32(dx*dx), float32(dy*dy)
	center := float32(math.Sqrt(float64(float32(xx + yy))))
	// Original initial target-relative correction, followed by twice pass
	// radius (DAT311e0e58=2). Source checks flying separately; this profile is
	// the already qualified ground3497, so the initial direction has Z0.
	distance := float32(float32(center-unitDistance) + OriginalAttackBackoffMinimumLab)
	length := float32(float32(passRadius*float32(2)) + distance)
	dz := float32(targetPose[2] - sourcePose[2])
	zz := float32(dz * dz)
	anchorLength := float32(math.Sqrt(float64(float32(float32(yy+xx) + zz))))
	if !finiteNumber(anchorLength) {
		return zero, fmt.Errorf("backoff anchor distance overflow")
	}
	if length < anchorLength {
		return zero, ErrOriginalBackoffAnchorSeparatedLab
	}
	x, y := float32(-dx), float32(-dy) // direction8; only direction0x40 retains sign.
	squares := float32(float32(x*x) + float32(y*y))
	if !finiteNumber(center) || !finiteNumber(length) || !finiteNumber(squares) {
		return zero, fmt.Errorf("backoff intermediate overflow")
	}
	if squares <= math.Float32frombits(0x34000000) {
		x, y = 1, 0
	} else {
		root := float32(math.Sqrt(float64(squares)))
		inverse := float32(float32(1) / root)
		x, y = float32(x*inverse), float32(y*inverse)
	}
	result := [3]float32{float32(targetPose[0] + float32(x*length)), float32(targetPose[1] + float32(y*length)), targetPose[2]}
	for _, v := range result {
		if !finiteNumber(v) {
			return zero, fmt.Errorf("backoff reference overflow")
		}
	}
	return result, nil
}
