package entity

import (
	"fmt"
	"math"
)

// Native r575 AI SHA a740d58c, timeout constructor310dac48 and Reset310d6b58.
// random is the original RNG's raw unsigned return, supplied by the caller.
// This arithmetic does not assert a generator/seed or reorder that stream.
func SampleOriginalGoalTimeoutLab(minimum, maximum float32, random uint32) (float32, error) {
	if !finiteNumber(minimum) || !finiteNumber(maximum) {
		return 0, fmt.Errorf("finite native goal timeout bounds required")
	}
	if maximum <= 0 {
		maximum = minimum
	}
	fraction := float32(float32(random) / float32(32767))
	span := float32(maximum - minimum)
	sampled := float32(float32(span*fraction) + minimum)
	if !finiteNumber(sampled) {
		return 0, fmt.Errorf("native timeout sample outside supported finite profile")
	}
	return sampled, nil
}

// One value-only native goal timer. Clock arguments are monotonic microticks,
// matching CTimeValue in the original AI consumer; the runtime's nanosecond
// clock must convert explicitly. No timer goroutine or separate actor is needed.
type OriginalGoalTimeoutLab struct {
	duration float32
	started  int64
	lastNow  int64
	valid    bool
}

func NewOriginalGoalTimeoutLab(minimum, maximum float32, random uint32) (OriginalGoalTimeoutLab, error) {
	v, e := SampleOriginalGoalTimeoutLab(minimum, maximum, random)
	if e != nil {
		return OriginalGoalTimeoutLab{}, e
	}
	return OriginalGoalTimeoutLab{duration: v, valid: true}, nil
}
func (t OriginalGoalTimeoutLab) DurationSeconds() float32 { return t.duration }

// Native timeout Execute310d6bb8 returns1 while elapsed<=sample and4 only after it.
// It reinitializes start while f32(start)*f32(1e-6)<f32(.001), not just when zero.
func (t *OriginalGoalTimeoutLab) Execute(nowMicroticks int64) (uint8, error) {
	if t == nil || !t.valid || nowMicroticks < 0 || nowMicroticks < t.lastNow {
		return 0, fmt.Errorf("current monotonic native timeout clock required")
	}
	scale := math.Float32frombits(0x358637bd)
	start := t.started
	if float32(float32(start)*scale) < math.Float32frombits(0x3a83126f) {
		start = nowMicroticks
	}
	elapsed := float32(float32(nowMicroticks-start) * scale)
	t.started, t.lastNow = start, nowMicroticks
	if elapsed <= t.duration {
		return 1, nil
	}
	return 4, nil
}

type OriginalRoamingPipeLab struct {
	PreWait, MovementWait             OriginalGoalTimeoutLab
	PreWaitBounds, MovementWaitBounds [2]float32
	ApproachBlocking                  bool
}

// Compiled original PipeManager.Create_roaming prototype0.4: defaults and the
// maxTime>6 test are retained as written. The test compares local6 to6 and is
// false: roamingMaxDist does NOT replace that max. A positive reversed range
// is sampled by the native constructor as supplied, not sorted or clamped.
// Both timeout draws occur at goal construction, before either goal executes.
func BuildOriginalRoamingPipeLab(distances [2]float64, branchDraw float64, timeoutDraws [2]uint32) (OriginalRoamingPipeLab, error) {
	if _, e := OriginalRoamingOffsetLab(distances, .5); e != nil {
		return OriginalRoamingPipeLab{}, e
	}
	if !finiteRoamingNumber(branchDraw) || branchDraw < 0 || branchDraw > 1 {
		return OriginalRoamingPipeLab{}, fmt.Errorf("original roaming branch draw required")
	}
	minTime := float64(distances[0] / 2)
	if minTime < 2 {
		minTime = 2
	}
	bounds := [2]float32{5, 6}
	if branchDraw <= .70 {
		bounds = [2]float32{.5, 2}
	}
	movement := [2]float32{float32(minTime), 6}
	pre, e := NewOriginalGoalTimeoutLab(bounds[0], bounds[1], timeoutDraws[0])
	if e != nil {
		return OriginalRoamingPipeLab{}, e
	}
	move, e := NewOriginalGoalTimeoutLab(movement[0], movement[1], timeoutDraws[1])
	if e != nil {
		return OriginalRoamingPipeLab{}, e
	}
	return OriginalRoamingPipeLab{PreWait: pre, MovementWait: move, PreWaitBounds: bounds, MovementWaitBounds: movement, ApproachBlocking: false}, nil
}
