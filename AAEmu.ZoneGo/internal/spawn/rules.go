package spawn

import "math"

type Rules struct {
	Min, Max           int
	DelayMin, DelayMax float32 // Source seconds, rounded as float32 by the loader.
}

func (r Rules) Validate() error {
	if r.Min < 0 || r.Max < 1 || r.Min > r.Max || r.Max > MaxPopulation || math.IsNaN(float64(r.DelayMin)) || math.IsNaN(float64(r.DelayMax)) || r.DelayMin < 0 || r.DelayMax < r.DelayMin || r.DelayMax*1000 >= float32(2147483648) {
		return ErrSchedule
	}
	return nil
}

// DelayMS preserves separate float32 subtraction, multiply, add and scale before
// truncation. The caller supplies a replayable uniform sample; RNG identity is
// a separate contract. Native QueueSpawn RVA 0x3438d0, descriptor RVA 0xafeff0.
func (r Rules) DelayMS(uniform float32) (int64, error) {
	if err := r.Validate(); err != nil {
		return 0, err
	}
	if math.IsNaN(float64(uniform)) || uniform < 0 || uniform > 1 {
		return 0, ErrSchedule
	}
	delta := float32(r.DelayMax - r.DelayMin)
	seconds := float32(float32(uniform*delta) + r.DelayMin)
	millis := float32(seconds * 1000)
	if millis < 0 || millis >= float32(2147483648) {
		return 0, ErrSchedule
	}
	return int64(millis), nil
}
