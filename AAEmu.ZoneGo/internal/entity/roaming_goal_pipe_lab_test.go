package entity

import (
	"math"
	"testing"
)

func TestOriginalRoamingGoalPipeRetainsCompiledBranchAndUnsortedNativeRangeLab(t *testing.T) {
	for _, test := range []struct {
		draw   float64
		bounds [2]float32
	}{{0, [2]float32{.5, 2}}, {.70, [2]float32{.5, 2}}, {math.Nextafter(.70, 1), [2]float32{5, 6}}, {1, [2]float32{5, 6}}} {
		plan, e := BuildOriginalRoamingPipeLab([2]float64{1, 6}, test.draw, [2]uint32{0, 32767})
		if e != nil || plan.PreWaitBounds != test.bounds || plan.MovementWaitBounds != ([2]float32{2, 6}) || plan.PreWait.DurationSeconds() != test.bounds[0] || plan.MovementWait.DurationSeconds() != 6 || plan.ApproachBlocking {
			t.Fatal(test, plan, e)
		}
	}
	// Compiled maxTime test does not read the larger roamingMaxDist here.
	plan, e := BuildOriginalRoamingPipeLab([2]float64{20, 40}, .5, [2]uint32{0, 0})
	if e != nil || plan.MovementWaitBounds != ([2]float32{10, 6}) || plan.MovementWait.DurationSeconds() != 10 {
		t.Fatal(plan, e)
	}
	plan, e = BuildOriginalRoamingPipeLab([2]float64{20, 40}, .5, [2]uint32{0, 32767})
	if e != nil || plan.MovementWait.DurationSeconds() != 6 {
		t.Fatal("native reversed range was corrected", plan, e)
	}
	v, e := SampleOriginalGoalTimeoutLab(2, 6, 16384)
	if e != nil || math.Float32bits(v) != 0x40800080 {
		t.Fatal(v, e)
	}
	v, e = SampleOriginalGoalTimeoutLab(4, 0, 32767)
	if e != nil || v != 4 {
		t.Fatal("constructor upper<=0 fallback", v, e)
	}
}
func TestOriginalGoalTimeoutMicroticksStrictCompletionAndLifetimeClockLab(t *testing.T) {
	timer, e := NewOriginalGoalTimeoutLab(2, 6, 0)
	if e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		now  int64
		want uint8
	}{{1000000, 1}, {3000000, 1}, {3000001, 4}} {
		code, e := timer.Execute(test.now)
		if e != nil || code != test.want {
			t.Fatal(test, code, e)
		}
	}
	before := timer
	if code, e := timer.Execute(3000000); e == nil || code != 0 || timer != before {
		t.Fatal("backward clock mutated timer", code, e)
	}
	timer, e = NewOriginalGoalTimeoutLab(.5, 2, 0)
	if e != nil {
		t.Fatal(e)
	}
	// Native start sentinel is a comparison against1ms; a500us first start
	// is replaced on the next call. Equality with sampled duration still runs.
	for _, test := range []struct {
		now  int64
		want uint8
	}{{500, 1}, {1000, 1}, {501000, 1}, {501001, 4}} {
		code, e := timer.Execute(test.now)
		if e != nil || code != test.want {
			t.Fatal(test, code, e)
		}
	}
	var zero OriginalGoalTimeoutLab
	if _, e = zero.Execute(0); e == nil {
		t.Fatal("uninitialized timer admitted")
	}
}
