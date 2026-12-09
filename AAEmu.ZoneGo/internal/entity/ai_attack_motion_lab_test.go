package entity

import (
	"math"
	"testing"
)

func TestOriginalAttackRunSelectsTableColumnWithoutEnablingDistanceRampLab(t *testing.T) {
	r, e := CompileOriginalRunGoalLab(2, 0, 0)
	if e != nil || math.Float32bits(r.Urgency) != 0x3fb33333 || r.RampMinimumUrgency != 0 || r.RampMaximumUrgency != 0 || r.RampDistance != 0 {
		t.Fatal(r, e)
	}
	column, e := OriginalAISpeedColumnLab(r.Urgency)
	if e != nil || column != 3 {
		t.Fatal(column, e)
	}
	epsilon := math.Float32frombits(0x3727c5ac)
	r, e = CompileOriginalRunGoalLab(2, 0, epsilon)
	if e != nil || r.RampDistance != 0 {
		t.Fatal("equal epsilon enabled ramp", r, e)
	}
	r, e = CompileOriginalRunGoalLab(2, 0, math.Nextafter32(epsilon, 1))
	if e != nil || r.RampDistance <= epsilon || math.Float32bits(r.RampMinimumUrgency) != 0x3ecccccd || math.Float32bits(r.RampMaximumUrgency) != 0x3fb33333 {
		t.Fatal("original positive ramp operands", r, e)
	}
	for _, boundary := range []struct {
		bits       uint32
		before, at uint8
	}{{0x3e9c28f6, 0, 1}, {0x3f333333, 1, 2}, {0x3f99999a, 2, 3}} {
		v := math.Float32frombits(boundary.bits)
		before, _ := OriginalAISpeedColumnLab(math.Nextafter32(v, float32(math.Inf(-1))))
		at, _ := OriginalAISpeedColumnLab(v)
		if before != boundary.before || at != boundary.at {
			t.Fatal("original speed category boundary", boundary, before, at)
		}
	}
	if _, e = CompileOriginalRunGoalLab(float32(math.NaN()), 0, 0); e == nil {
		t.Fatal("unknown source operand")
	}
}

func TestOriginalDirectStrafeRequiresCurrentTurnFactsAndAnAttentionOrPathLab(t *testing.T) {
	v := OriginalAttackDirectStrafeInputLab{CanTurn: true, AttentionPresent: true, Attention: [3]float32{1, 0, 0}}
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || allowed {
		t.Fatal("unknown turn facts grant strafe", e)
	}
	v.CanTurnKnown = true
	v.CanTurn = false
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || allowed {
		t.Fatal("current no-turn grant", e)
	}
	v.CanTurn = true
	v.AttentionPresent = false
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || allowed {
		t.Fatal("missing attention became an origin", e)
	}
	v.AttentionPresent = true
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || !allowed {
		t.Fatal("qualified attention positive", e)
	}
}

func TestOriginalDirectStrafeStrictRootDistanceAndFullHeightLab(t *testing.T) {
	v := OriginalAttackDirectStrafeInputLab{CanTurnKnown: true, CanTurn: true, AttentionPresent: true, Attention: [3]float32{0, 0, 50}}
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || allowed {
		t.Fatal("equality or ignored height", e)
	}
	v.Attention[2] = math.Nextafter32(50, 0)
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || !allowed {
		t.Fatal("below end boundary", e)
	}
	v.PathActive = true
	v.DistanceToEnd = 100
	v.PathStart = [3]float32{2, 0, 0}
	v.PathEndPresent = true
	v.PathEnd = [3]float32{100, 0, 0}
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || allowed {
		t.Fatal("start2 equality must not grant", e)
	}
	v.PathStart[0] = math.Nextafter32(2, 0)
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || !allowed {
		t.Fatal("within start window", e)
	}
	v.PathStart[0] = 100
	v.PathEnd[0] = 50
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || allowed {
		t.Fatal("end50 equality", e)
	}
	v.PathEnd[0] = math.Nextafter32(50, 0)
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || !allowed {
		t.Fatal("within endpoint window", e)
	}
	v.PathEndPresent = false
	v.DistanceToEnd = 50
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || allowed {
		t.Fatal("remaining50 equality", e)
	}
	v.DistanceToEnd = math.Nextafter32(50, 0)
	if allowed, e := OriginalAttackDirectStrafeLab(v); e != nil || !allowed {
		t.Fatal("original absent endpoint arm", e)
	}
}
