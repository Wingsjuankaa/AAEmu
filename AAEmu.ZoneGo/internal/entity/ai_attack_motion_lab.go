package entity

import (
	"fmt"
	"math"
)

// Run inputs are source goal operands, not physical speed multipliers.
// Native310d5c98 normalizes them;310d6e18 writes the desired urgency and
// disables its proximity ramp when distance<=f32(1e-5).
type OriginalRunGoalLab struct {
	Urgency, RampMinimumUrgency, RampMaximumUrgency, RampDistance float32
}

func originalRunUrgencyLab(input float32) float32 {
	switch {
	case input < -4.5:
		return math.Float32frombits(0xbfb33333)
	case input < -3.5:
		return -1
	case input < -2.5:
		return math.Float32frombits(0xbecccccd)
	case input < -1.5:
		return math.Float32frombits(0xbe570a3d)
	case input < -.5:
		return math.Float32frombits(0x3e570a3d)
	case input <= .5:
		return math.Float32frombits(0x3ecccccd)
	case input < 1.5:
		return 1
	default:
		return math.Float32frombits(0x3fb33333)
	}
}

func CompileOriginalRunGoalLab(primary, secondary, distance float32) (OriginalRunGoalLab, error) {
	if !finiteNumber(primary) || !finiteNumber(secondary) || !finiteNumber(distance) {
		return OriginalRunGoalLab{}, fmt.Errorf("finite source run operands required")
	}
	r := OriginalRunGoalLab{Urgency: originalRunUrgencyLab(primary)}
	if distance > math.Float32frombits(0x3727c5ac) {
		r.RampMinimumUrgency, r.RampMaximumUrgency = originalRunUrgencyLab(secondary), r.Urgency
		r.RampDistance = distance
	}
	return r, nil
}

// Native31169b4c selects one of four table columns. It does NOT multiply a
// physical speed by urgency. Source table population, stance selection and
// turn slowdown are separate contracts; this returns only the column.
func OriginalAISpeedColumnLab(urgency float32) (uint8, error) {
	if !finiteNumber(urgency) {
		return 0, fmt.Errorf("finite AI urgency required")
	}
	switch {
	case urgency < math.Float32frombits(0x3e9c28f6):
		return 0, nil
	case urgency < math.Float32frombits(0x3f333333):
		return 1, nil
	case urgency < math.Float32frombits(0x3f99999a):
		return 2, nil
	default:
		return 3, nil
	}
}

// Already-qualified AI positions and current path facts. The World projection
// must be declared separately; no eye/root/physics pose is inferred here.
// This is attack_Base's Lua direct-distance2/50/1 arm, not a missing-descriptor
// fallback for other NPCs or an implementation of the indirect-distance arm.
type OriginalAttackDirectStrafeInputLab struct {
	CanTurnKnown, CanTurn                        bool
	Position, Attention, PathStart, PathEnd      [3]float32
	AttentionPresent, PathActive, PathEndPresent bool
	DistanceToEnd                                float32
}

func originalStrafeSquaredDistanceLab(a, b [3]float32) (float32, error) {
	for _, p := range [2][3]float32{a, b} {
		for _, x := range p {
			if !finiteNumber(x) {
				return 0, fmt.Errorf("qualified finite AI pose required")
			}
		}
	}
	dx, dy, dz := float32(a[0]-b[0]), float32(a[1]-b[1]), float32(a[2]-b[2])
	xx, yy, zz := float32(dx*dx), float32(dy*dy), float32(dz*dz)
	squared := float32(float32(yy+xx) + zz)
	if !finiteNumber(squared) {
		return 0, fmt.Errorf("strafe squared distance overflow")
	}
	return squared, nil
}

// Native3116b94c: CanTurn first; strict start/end comparisons, preserving Z.
// True permits a separate body-facing candidate; it does not itself move,
// rotate, authorize a hit, set a target or bypass World commit validation.
func OriginalAttackDirectStrafeLab(v OriginalAttackDirectStrafeInputLab) (bool, error) {
	if !v.CanTurnKnown || !v.CanTurn {
		return false, nil
	}
	if !finiteNumber(v.DistanceToEnd) {
		return false, fmt.Errorf("finite path distance required")
	}
	if !v.PathActive || v.DistanceToEnd <= 0 {
		if !v.AttentionPresent {
			return false, nil
		}
		d, e := originalStrafeSquaredDistanceLab(v.Position, v.Attention)
		return d < float32(50*50), e
	}
	start, e := originalStrafeSquaredDistanceLab(v.Position, v.PathStart)
	if e != nil {
		return false, e
	}
	allowed := start < float32(2*2)
	if !v.PathEndPresent {
		return allowed || v.DistanceToEnd < 50, nil
	}
	end, e := originalStrafeSquaredDistanceLab(v.Position, v.PathEnd)
	if e != nil {
		return false, e
	}
	return allowed || end < float32(50*50), nil
}
