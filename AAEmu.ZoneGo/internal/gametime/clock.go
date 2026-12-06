package gametime

import (
	"errors"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrClock = errors.New("invalid game clock sample or settings")
var ErrPeriod = errors.New("game clock requires World's explicit 0..24 hour period")

// Clock is owned by one logical Zone event loop, never by an NPC. Its analytic
// monotonic anchor is a Go design choice: sampling does not accumulate rounding
// or depend on the number of frames. World's current producers author 0..24;
// other periods require their own accepted contract and are rejected explicitly.
type Clock struct {
	settings                          Settings
	anchorHour                        float64
	anchorNS, worldNS, lastNS         int64
	worldSeconds                      uint32
	hourSeen, detailedSeen, worldSeen bool
	revision, ignored                 uint64
}

type Snapshot struct {
	Settings
	MonotonicNS                             int64
	WorldSeconds                            uint32
	HourSeeded, SettingsSeeded, WorldSeeded bool
	Revision, IgnoredSimple                 uint64
}

func validHour(v float32) bool { return !math.IsNaN(float64(v)) && v >= 0 && v <= 24 }

// CorrectSimple closes the native x2game RVA 0x332600 correction only. Returning
// applied=false retains the old anchor for a tiny backwards update.
func CorrectSimple(current, incoming float32, initialized bool) (hour float32, applied bool, err error) {
	if !validHour(current) || !validHour(incoming) {
		return 0, false, ErrClock
	}
	if !initialized {
		return incoming, true, nil
	}
	old, next := current, incoming
	if old < 2 && next > 22 {
		old += 24
	} else if next < 2 && old > 22 {
		next += 24
	}
	delta := next - old
	abs := float32(math.Abs(float64(delta)))
	if delta < 0 && abs < .1 {
		return current, false, nil
	}
	if abs < 1 {
		correction := float32((old - next) * .05) // Explicit native SSE rounding; do not fuse across platforms.
		next = float32(correction + next)
		if next > 24 {
			next -= 24
		}
	}
	return next, true, nil
}

func (c *Clock) current(now int64) float32 {
	if !c.hourSeen {
		return 0
	}
	if !c.detailedSeen || c.settings.Speed == 0 || now == c.anchorNS {
		return float32(c.anchorHour)
	}
	advance := float64(float64(now-c.anchorNS) / 1e9 * float64(c.settings.Speed))
	h := math.Mod(float64(c.anchorHour+advance), 24)
	if h < 0 {
		h += 24
	}
	result := float32(h)
	if result >= 24 {
		result = 0
	} // Derived hours are canonical; literal paused seed 24 is retained above.
	return result
}

// Apply validates the complete command before publishing any state. UTC never
// changes the game-hour anchor; a detailed update force-applies its exact hour.
func (c *Clock) Apply(frame wire.Frame, now int64) error {
	if now < 0 || now < c.lastNS {
		return ErrClock
	}
	u, err := Decode(frame)
	if err != nil {
		return err
	}
	next := *c
	switch u.Opcode {
	case WZHour:
		h, apply, err := CorrectSimple(c.current(now), u.Settings.Hour, c.hourSeen)
		if err != nil {
			return err
		}
		if apply {
			// Native simple correction can temporarily overshoot 24 on a large
			// midnight resync. The World-authoritative Go day is canonical.
			if h > 24 {
				h -= 24
			}
			next.anchorHour = float64(h)
			next.anchorNS = now
			next.hourSeen = true
			next.revision++
		} else {
			next.ignored++
		}
	case WZDetailed:
		s := u.Settings
		if !validHour(s.Hour) || s.Speed < 0 {
			return ErrClock
		}
		if s.Start != 0 || s.End != 24 {
			return ErrPeriod
		}
		next.settings = s
		next.anchorHour = float64(s.Hour)
		next.anchorNS = now
		next.hourSeen = true
		next.detailedSeen = true
		next.revision++
	case WZWorldUTC:
		next.worldSeconds = u.WorldSeconds
		next.worldNS = now
		next.worldSeen = true
	}
	next.lastNS = now
	*c = next
	return nil
}

func (c *Clock) Sample(now int64) (Snapshot, error) {
	if now < 0 || now < c.lastNS {
		return Snapshot{}, ErrClock
	}
	s := Snapshot{Settings: c.settings, MonotonicNS: now, HourSeeded: c.hourSeen, SettingsSeeded: c.detailedSeen, WorldSeeded: c.worldSeen, Revision: c.revision, IgnoredSimple: c.ignored}
	s.Hour = c.current(now)
	if c.worldSeen {
		s.WorldSeconds = uint32((uint64(c.worldSeconds) + uint64(now-c.worldNS)/1e9) % 86400)
	}
	c.lastNS = now
	return s, nil
}
