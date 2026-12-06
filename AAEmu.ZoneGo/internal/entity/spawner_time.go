package entity

import (
	"errors"
	"math"
)

var ErrSpawnerTime = errors.New("invalid spawner game-hour sample")

// SpawnerTime is a value view over the native descriptor, not a live spawner.
// Source activation, appearance windows and retirement are separate controls.
type SpawnerTime struct {
	InitiallyActive     bool
	Start, End, Destroy float32
}

// TimeDecision contains predicates only. Retirement still requires a live
// population and active Update; a spawn additionally requires queue/capacity,
// delay, activation, schedule and geometry gates. No NPC is created here.
type TimeDecision struct {
	SpawnWindowOpen bool
	DestroyCrossed  bool
}

func gameHour(v float32) bool {
	return !math.IsNaN(float64(v)) && v >= 0 && v <= 24
}

func (c *Content) SpawnerTime(templateID uint32) (SpawnerTime, error) {
	row, ok := c.spawners.FindID(int64(templateID))
	if !ok {
		return SpawnerTime{}, ErrSpawnerTime
	}
	active, err := sourceBool(c.spawners, row, "activation_state")
	if err != nil {
		return SpawnerTime{}, ErrSpawnerTime
	}
	s := SpawnerTime{InitiallyActive: active}
	for i, name := range []string{"startTime", "endTime", "destroyTime"} {
		v, err := number(c.spawners, row, name)
		if err != nil || !gameHour(v) {
			return SpawnerTime{}, ErrSpawnerTime
		}
		switch i {
		case 0:
			s.Start = v
		case 1:
			s.End = v
		case 2:
			s.Destroy = v
		}
	}
	return s, nil
}

// Evaluate preserves AA10 float32 comparisons, including literal hour 24.
// Native IsSpawningTime RVA 0x33c590 and Update 0x349f80, descriptor loader
// 0xafeff0, dedicate SHA256 8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a.
// Clock advance/normalization is deliberately the caller's separate contract.
func (s SpawnerTime) Evaluate(previousHour, hour float32) (TimeDecision, error) {
	if !gameHour(s.Start) || !gameHour(s.End) || !gameHour(s.Destroy) || !gameHour(previousHour) || !gameHour(hour) {
		return TimeDecision{}, ErrSpawnerTime
	}
	end, now := s.End, hour
	if end <= s.Start {
		end += 24
	}
	if now < s.Start {
		now += 24
	}
	open := now < end
	previous := previousHour
	// The native threshold is -0.1h, not a guessed half-day wrap rule.
	if delta := hour - previous; delta < 0 && delta < -0.1 {
		previous -= 24
	}
	crossed := (previous <= s.Destroy && s.Destroy < hour) ||
		(previous+24 <= s.Destroy && s.Destroy < hour+24)
	return TimeDecision{open, s.Destroy > 0.001 && crossed}, nil
}
