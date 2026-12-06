package entity

import (
	"fmt"
	"math"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// LabRearm is a diagnostic replay of selected birth requests, not a gameplay
// respawn policy. Unselected slots remain alive. Polling uses the session loop;
// there is no timer/goroutine per actor or per generation.
type LabRearm struct {
	Slots        []int `json:"slots"`
	Cycles       int   `json:"cycles"`
	StartDelayMS int   `json:"start_delay_ms"`
	IntervalMS   int   `json:"interval_ms"`
}

type RearmEvidence struct {
	Cycle       int
	Slots       []int
	Generations []uint64
	NextGroupID uint32
}

type LabRearmState struct {
	config      LabRearm
	batch       []SlotSpawn
	nextGroupID uint32
	cycle       int
	last        time.Duration
}

func (m LabRearm) Prepare(requests []Spawn, retireAfter time.Duration) (*LabRearmState, error) {
	if len(m.Slots) == 0 || len(m.Slots) > len(requests) || m.Cycles < 1 || m.Cycles > 32 || m.StartDelayMS < 1 || m.StartDelayMS > 60000 || m.IntervalMS < 100 || m.IntervalMS > 60000 {
		return nil, wire.ErrBody
	}
	if time.Duration(m.StartDelayMS+(m.Cycles-1)*m.IntervalMS+2000)*time.Millisecond >= retireAfter {
		return nil, fmt.Errorf("rearm replay requires a cleanup margin before retirement")
	}
	s := &LabRearmState{config: m, batch: make([]SlotSpawn, len(m.Slots)), nextGroupID: 1}
	s.config.Slots = append([]int(nil), m.Slots...)
	selected := make([]bool, len(requests))
	groups := map[uint32]bool{}
	for _, r := range requests {
		if r.GroupID >= s.nextGroupID {
			if r.GroupID == math.MaxUint32 {
				return nil, wire.ErrBody
			}
			s.nextGroupID = r.GroupID + 1
		}
	}
	for i, slot := range m.Slots {
		if slot < 0 || slot >= len(requests) || selected[slot] {
			return nil, wire.ErrBody
		}
		selected[slot] = true
		s.batch[i] = SlotSpawn{slot, requests[slot]}
		if requests[slot].GroupID != 0 {
			groups[requests[slot].GroupID] = true
		}
	}
	for slot, r := range requests {
		if groups[r.GroupID] && !selected[slot] {
			return nil, fmt.Errorf("rearm replay requires all children of selected groups")
		}
	}
	if uint64(s.nextGroupID)+uint64(len(groups)*m.Cycles) > math.MaxUint32 {
		return nil, wire.ErrBody
	}
	return s, nil
}

func (m *LabRearmState) Complete() bool { return m.cycle == m.config.Cycles }

// Step waits only for the selected slots' replies, not for the whole population.
// TCP preserves remove-before-spawn order at World. Replay keeps original source
// geometry/template and changes only internal generation and group runtime ID.
func (m *LabRearmState) Step(r *Registry, elapsed time.Duration) ([]wire.Frame, bool, error) {
	if m.Complete() {
		return nil, false, nil
	}
	due := time.Duration(m.config.StartDelayMS) * time.Millisecond
	if m.cycle > 0 {
		due = m.last + time.Duration(m.config.IntervalMS)*time.Millisecond
	}
	if elapsed < due {
		return nil, false, nil
	}
	for _, b := range m.batch {
		state, err := r.SlotState(b.Slot)
		if err != nil {
			return nil, false, err
		}
		if state.Pending {
			return nil, false, nil
		}
		if state.Generation == math.MaxUint64 {
			return nil, false, wire.ErrBody
		}
	}
	groups := map[uint32]uint32{}
	for i := range m.batch {
		old := m.batch[i].Spawn.GroupID
		if old == 0 {
			continue
		}
		fresh, exists := groups[old]
		if !exists {
			fresh = m.nextGroupID
			m.nextGroupID++
			groups[old] = fresh
		}
		m.batch[i].Spawn.GroupID = fresh
	}
	frames, err := r.RetireSlots(m.config.Slots)
	if err != nil {
		return nil, false, err
	}
	spawn, err := r.Rearm(m.batch)
	if err != nil {
		return nil, false, err
	}
	m.cycle++
	m.last = elapsed
	return append(frames, spawn...), true, nil
}

func (m *LabRearmState) Evidence(r *Registry) RearmEvidence {
	e := RearmEvidence{Cycle: m.cycle, Slots: append([]int(nil), m.config.Slots...), Generations: make([]uint64, len(m.batch)), NextGroupID: m.nextGroupID}
	for i, b := range m.batch {
		state, _ := r.SlotState(b.Slot)
		e.Generations[i] = state.Generation
	}
	return e
}
