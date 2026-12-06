package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"math"
	"testing"
)

func TestScheduledWindowCloseRetainsActorsUntilStrictDestroyAndResetsQueue(t *testing.T) {
	p, err := NewScheduledPopulationRuntime(birthContent(t), populationScene(t, birthGroupPoint(14, 14)), 179)
	if err != nil {
		t.Fatal(err)
	}
	p.Start(0)
	if f, _, err := p.Step(0); err != nil || len(f) != 0 {
		t.Fatal("spawn before clock seed", err)
	}
	p.ApplyHour(6, 0)
	_, ann, err := p.Step(0)
	if err != nil || len(ann) != 1 {
		t.Fatal(err)
	}
	_, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, ann[0].Spawns[0], 1000)})
	if err != nil {
		t.Fatal(err)
	}
	p.Observe(kind, 1)
	if f, _, _, err := p.ApplyHour(7, 1000); err != nil || len(f) != 0 || p.registry.Summary().Live != 1 {
		t.Fatal("end time destroyed live actor", err)
	}
	if f, _, _, err := p.ApplyHour(8, 2000); err != nil || len(f) != 0 {
		t.Fatal("destroy equality fired early", err)
	}
	frames, closed, clocks, err := p.ApplyHour(8.01, 3000)
	if err != nil || len(frames) != 1 || len(closed) != 1 || len(clocks) != 1 || !clocks[0].DestroyCrossed || !p.placements[0].controller.State().Active || p.Summary().ReservedUnits != 0 {
		t.Fatal(frames, closed, clocks, err)
	}
	if _, ok := p.NextWakeMS(); ok {
		t.Fatal("closed window retained a runnable wake")
	}
	p.ApplyHour(22, 4000)
	f, second, err := p.Step(4000)
	if err != nil || len(f) != 1 || second[0].Ref.Generation != 2 {
		t.Fatal("destroy front reset was lost", err, second)
	}
}

func TestScheduledDestroyCancelsPendingBeforeReopening(t *testing.T) {
	p, _ := NewScheduledPopulationRuntime(birthContent(t), populationScene(t, birthGroupPoint(14, 14)), 179)
	p.Start(0)
	p.ApplyHour(6, 0)
	_, ann, _ := p.Step(0)
	p.ApplyHour(8.1, 1000)
	p.ApplyHour(22, 2000)
	if f, _, err := p.Step(2000); err != nil || len(f) != 0 || p.Summary().ReservedUnits != 1 {
		t.Fatal("unresolved generation reused", err)
	}
	f, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, ann[0].Spawns[0], 1000)})
	if err != nil || kind != "npc_late_snapshot_retired" || len(f) != 1 {
		t.Fatal(kind, err)
	}
	if _, err = p.Observe(kind, 2001); err != nil {
		t.Fatal(err)
	}
	if f, next, err := p.Step(2001); err != nil || len(f) != 1 || next[0].Ref.Generation != 2 {
		t.Fatal("late reply blocked recovery", err)
	}
}

func TestScheduledIdleRetirementCannotAlsoSpawnInSameDispatch(t *testing.T) {
	p, err := NewScheduledPopulationRuntime(birthContent(t), populationScene(t, birthGroupPoint(15, 15)), 179)
	if err != nil {
		t.Fatal(err)
	}
	p.Start(0)
	p.ApplyHour(11.9, 0)
	_, ann, _ := p.Step(0)
	_, kind, _ := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, ann[0].Spawns[0], 1000)})
	p.Observe(kind, 0)
	if _, closed, _, err := p.ApplyHour(12.1, 1000); err != nil || len(closed) != 1 {
		t.Fatal(err)
	}
	if f, _, err := p.Step(1000); err != nil || len(f) != 0 {
		t.Fatal("retire and spawn in same dispatch", err)
	}
	if f, _, err := p.Step(1001); err != nil || len(f) != 1 {
		t.Fatal("minimum failed after retirement", err)
	}
}

func TestScheduledLiteral24AndInactiveDescriptorsDoNotSilentlyActivate(t *testing.T) {
	p, err := NewScheduledPopulationRuntime(birthContent(t), populationScene(t, pointPlacement(1, 1)+birthGroupPoint(4, 4)), 179)
	if err != nil {
		t.Fatal(err)
	}
	p.Start(0)
	p.ApplyHour(24, 0)
	if f, _, err := p.Step(0); err != nil || len(f) != 0 {
		t.Fatal("literal 24 treated as normalized zero", err)
	}
	p.ApplyHour(0, 1000)
	_, ann, err := p.Step(1000)
	if err != nil || len(ann) != 1 || ann[0].Ref.SpawnerID != 1 {
		t.Fatal("inactive descriptor was activated", err)
	}
	before := p.Summary()
	for _, h := range []float32{-1, 25, float32(math.NaN())} {
		if _, _, _, err := p.ApplyHour(h, 1000); err == nil || p.Summary() != before {
			t.Fatal("invalid clock mutated population")
		}
	}
}

func TestScheduledSteadyClockDoesNotAllocateOrGrowWakeQueue(t *testing.T) {
	p, err := NewScheduledPopulationRuntime(birthContent(t), populationScene(t, birthGroupPoint(14, 14)+birthGroupPoint(15, 15)), 179)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Start(0); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = p.ApplyHour(6, 0); err != nil {
		t.Fatal(err)
	}
	before := p.Summary()
	allocs := testing.AllocsPerRun(1000, func() {
		frames, units, clocks, err := p.ApplyHour(6, 0)
		if err != nil || len(frames)+len(units)+len(clocks) != 0 {
			t.Fatal("steady sample emitted or failed", err)
		}
	})
	if allocs != 0 || p.Summary() != before {
		t.Fatal("steady clock allocated or grew runtime state", allocs, before, p.Summary())
	}
}

func FuzzScheduledPopulationClock(f *testing.F) {
	f.Add([]byte{6, 1, 2, 7, 8, 2, 22, 1, 24, 0, 3})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128 {
			data = data[:128]
		}
		p, err := NewScheduledPopulationRuntime(birthContent(t), populationScene(t, birthArea(2, 2)+birthGroupPoint(14, 14)+birthGroupPoint(15, 15)+birthGroupPoint(4, 4)), 179)
		if err != nil {
			t.Fatal(err)
		}
		p.Start(0)
		now := int64(0)
		id := uint32(1000)
		for _, b := range data {
			now += int64(b) + 1
			switch b % 4 {
			case 0:
				if _, _, _, err = p.ApplyHour(float32(b%25), now); err != nil {
					t.Fatal(err)
				}
			case 1:
				if _, _, err = p.Step(now); err != nil {
					t.Fatal(err)
				}
			case 2:
				slot := -1
				for i, pending := range p.registry.slotPending {
					if pending {
						slot = i
						break
					}
				}
				if slot >= 0 {
					s := p.registry.requests[slot]
					frame, _ := s.AmbientFrame()
					reply := wire.Frame{Opcode: 3, Body: frame.Body}
					if b&0x80 != 0 {
						reply = wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, id)}
						id++
					}
					_, kind, err := p.registry.Apply(reply)
					if err != nil {
						t.Fatal(err)
					}
					if _, err = p.Observe(kind, now); err != nil {
						t.Fatal(err)
					}
				}
			case 3:
				if !p.summary.Stopping {
					if _, _, err = p.Stop(now); err != nil {
						t.Fatal(err)
					}
				}
			}
			checkPopulation(t, p)
			if !p.clockSeeded || p.summary.Stopping {
				if _, ok := p.NextWakeMS(); ok {
					t.Fatal("clockless/stopped runtime kept wakeups")
				}
			}
		}
	})
}
