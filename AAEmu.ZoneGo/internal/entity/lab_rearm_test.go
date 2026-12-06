package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
	"time"
)

func TestRearmReplayWaitsOnlyForSelectedRepliesAndUsesFreshGroups(t *testing.T) {
	c := birthContent(t)
	p, err := c.PlanInitialPopulation(populationScene(t, birthGroupPoint(3, 3)), 179)
	if err != nil {
		t.Fatal(err)
	}
	m := LabRearm{Slots: []int{0, 1, 2}, Cycles: 3, StartDelayMS: 1000, IntervalMS: 1000}
	state, err := m.Prepare(p.Spawns, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := NewRegistry(c, p.Spawns)
	initial, _ := r.Start()
	if f, changed, err := state.Step(r, time.Second); err != nil || changed || len(f) != 0 {
		t.Fatal("pending generation reused", err)
	}
	for _, slot := range []int{0, 1, 2} {
		if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: initial[slot].Body}); err != nil {
			t.Fatal(err)
		}
	}
	lastGroup := uint32(2)
	for cycle := 1; cycle <= 3; cycle++ {
		at := time.Duration(cycle) * time.Second
		if _, changed, err := state.Step(r, at-time.Nanosecond); err != nil || changed {
			t.Fatal("early replay", err)
		}
		frames, changed, err := state.Step(r, at)
		if err != nil || !changed || len(frames) != 3 {
			t.Fatal("selected slots blocked by unrelated pending replies", len(frames), err)
		}
		e := state.Evidence(r)
		if e.Cycle != cycle || e.Generations[0] != uint64(cycle+1) {
			t.Fatal(e)
		}
		for _, slot := range []int{2, 0, 1} {
			s := r.requests[slot]
			if s.GroupID != lastGroup+1 {
				t.Fatal("group identity reused", s.GroupID, lastGroup)
			}
			if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: frames[slot].Body}); err != nil {
				t.Fatal(err)
			}
		}
		lastGroup++
		other, _ := r.SlotState(3)
		if !other.Pending || other.Generation != 1 {
			t.Fatal("unselected group changed", other)
		}
	}
	if !state.Complete() {
		t.Fatal("replay incomplete")
	}
}

func TestRearmReplayGuardsGroupsLifetimeAndConfiguration(t *testing.T) {
	c := birthContent(t)
	p, _ := c.PlanInitialPopulation(populationScene(t, birthGroupPoint(3, 3)), 179)
	valid := LabRearm{Slots: []int{0, 1, 2}, Cycles: 3, StartDelayMS: 1000, IntervalMS: 1000}
	for _, change := range []func(*LabRearm){func(m *LabRearm) { m.Slots = []int{0} }, func(m *LabRearm) { m.Slots = []int{0, 0} }, func(m *LabRearm) { m.Slots = []int{-1} }, func(m *LabRearm) { m.Cycles = 33 }, func(m *LabRearm) { m.StartDelayMS = 0 }, func(m *LabRearm) { m.IntervalMS = 0 }, func(m *LabRearm) { m.StartDelayMS = 8000 }} {
		m := valid
		change(&m)
		if _, err := m.Prepare(p.Spawns, 10*time.Second); err == nil {
			t.Fatal("invalid replay accepted", m)
		}
	}
}
