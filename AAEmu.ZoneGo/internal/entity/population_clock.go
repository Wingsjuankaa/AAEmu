package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"math"
)

type SpawnerClockNotice struct {
	SpawnerID                          uint32
	PreviousHour, Hour                 float32
	NowMS                              int64
	Active, WindowOpen, DestroyCrossed bool
	ReservedBefore                     int
}

// ApplyHour consumes the World-authoritative game clock. Normal samples visit
// only timed descriptors; first seed and literal-24 transitions also update
// all-day gates. No NPC clock/ticker or full actor scan is introduced.
// This is the explicit idle lab retirement policy, without the native state-2
// buff/AI exception. Pending announcements are canceled and removed on arrival.
func (p *PopulationRuntime) ApplyHour(hour float32, now int64) ([]wire.Frame, []PopulationNotice, []SpawnerClockNotice, error) {
	if !p.scheduled || !p.started || !p.validNow(now) || !gameHour(hour) || now == math.MaxInt64 {
		return nil, nil, nil, ErrSpawnerTime
	}
	all := !p.clockSeeded || (p.hour == 24) != (hour == 24)
	p.hour = hour
	p.clockSeeded = true
	p.bootstrapOpen = false
	p.now = now
	if p.summary.Stopping {
		return nil, nil, nil, nil
	}
	var frames []wire.Frame
	var notices []PopulationNotice
	var clocks []SpawnerClockNotice
	update := func(index int) error {
		r := &p.placements[index]
		state := r.controller.State()
		if !state.Active {
			return nil
		}
		previous := r.previousHour
		d, err := r.time.Evaluate(previous, hour)
		if err != nil {
			return err
		}
		r.previousHour = hour
		changed := r.windowOpen != d.SpawnWindowOpen
		r.windowOpen = d.SpawnWindowOpen
		if all || changed || d.DestroyCrossed && state.Reserved > 0 {
			clocks = append(clocks, SpawnerClockNotice{r.sampler.placement.ID, previous, hour, now, state.Active, d.SpawnWindowOpen, d.DestroyCrossed, state.Reserved})
		}
		if d.DestroyCrossed && state.Reserved > 0 {
			r.retiring = true
			r.deferUntilMS = now + 1 // Retire and spawn require separate dispatches.
			var slots []int
			for _, u := range r.units {
				if u.owned {
					slots = append(slots, u.slots...)
				}
			}
			if len(slots) > 0 {
				f, err := p.registry.RetireSlots(slots)
				if err != nil {
					return err
				}
				frames = append(frames, f...)
			}
			for key := range r.units {
				if !r.units[key].owned {
					continue
				}
				n, err := p.closeIfEmpty(index, key, "clock_destroy", now)
				if err != nil {
					return err
				}
				if n != nil {
					notices = append(notices, *n)
				}
			}
		}
		return p.refresh(index)
	}
	if all {
		for i := range p.placements {
			if err := update(i); err != nil {
				return nil, nil, nil, err
			}
		}
	} else {
		for _, i := range p.temporal {
			if err := update(i); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	return frames, notices, clocks, nil
}
