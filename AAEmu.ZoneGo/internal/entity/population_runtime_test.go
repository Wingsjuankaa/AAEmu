package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
)

func TestPopulationRuntimeKeepsPartiallyResolvedGroupReservedAndResamplesAfterClosure(t *testing.T) {
	c := birthContent(t)
	scene := populationScene(t, birthGroupPoint(3, 3))
	p, err := NewPopulationRuntime(c, scene, 179)
	if err != nil {
		t.Fatal(err)
	}
	p.Start(0)
	frames, ann, err := p.Step(0)
	if err != nil || len(frames) != 3 || len(ann) != 1 {
		t.Fatal(err, ann)
	}
	first := ann[0]
	for i, f := range frames {
		frame := wire.Frame{Opcode: 3, Body: f.Body}
		if i == 0 {
			frame = wire.Frame{Opcode: 2, Body: birthSnapshot(t, first.Spawns[i], 1000)}
		}
		_, kind, err := p.registry.Apply(frame)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = p.Observe(kind, 0); err != nil {
			t.Fatal(err)
		}
	}
	if p.Summary().ReservedUnits != 1 || p.registry.FreeSlotCount() != 3 {
		t.Fatal("partial group released its ownership", p.Summary())
	}
	second, _, err := p.Step(1000)
	if err != nil || len(second) != 3 {
		t.Fatal(err)
	}
	remove, closed, err := p.RetireUnits([]RuntimeUnitRef{first.Ref}, 1000)
	if err != nil || len(remove) != 1 || len(closed) != 1 || p.Summary().ReservedUnits != 1 || p.registry.FreeSlotCount() != 3 {
		t.Fatal(remove, closed, p.Summary(), err)
	}
	if _, _, err = p.RetireUnits([]RuntimeUnitRef{first.Ref}, 1000); err == nil {
		t.Fatal("stale unit retired twice")
	}
	due, ok := p.NextWakeMS()
	if !ok || due < 11000 || due > 21000 {
		t.Fatal(due, ok)
	}
	if f, _, err := p.Step(due - 1); err != nil || len(f) != 0 {
		t.Fatal("early replacement", err)
	}
	replacement, notices, err := p.Step(due)
	if err != nil || len(replacement) != 3 || notices[0].Ref.Generation != 2 || notices[0].Lease.Unit.GroupID == first.Lease.Unit.GroupID {
		t.Fatal(err, notices)
	}
	if p.Summary().ReservedUnits != 2 || p.registry.FreeSlotCount() != 0 {
		t.Fatal(p.Summary())
	}
}

func TestPopulationStopDuringPendingRemovesLateCreationAndClosesEveryLease(t *testing.T) {
	p, err := NewPopulationRuntime(birthContent(t), populationScene(t, pointPlacement(1, 1)), 179)
	if err != nil {
		t.Fatal(err)
	}
	p.Start(0)
	_, ann, err := p.Step(0)
	if err != nil {
		t.Fatal(err)
	}
	frames, _, err := p.Stop(1)
	if err != nil || len(frames) != 0 || p.Clean() {
		t.Fatal(err)
	}
	ack, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, ann[0].Spawns[0], 1000)})
	if err != nil || kind != "npc_late_snapshot_retired" || len(ack) != 1 {
		t.Fatal(err, kind)
	}
	if _, err = p.Observe(kind, 2); err != nil || !p.Clean() || p.Summary().ReservedUnits != 0 {
		t.Fatal(err, p.Summary())
	}
	if f, _, err := p.Step(100000); err != nil || len(f) != 0 {
		t.Fatal("shutdown spawned work", err)
	}
	if _, err = p.registry.RetireLabActors(); err != nil {
		t.Fatal(err)
	}
}

func checkPopulation(t testing.TB, p *PopulationRuntime) {
	t.Helper()
	reserved, leased := 0, 0
	for i := range p.placements {
		r := &p.placements[i]
		owned := 0
		for _, u := range r.units {
			if u.owned {
				owned++
				leased += len(u.slots)
			}
		}
		if r.sampler.Occupancy() != owned || r.controller.State().Reserved != owned {
			t.Fatal("ownership/count drift", r.controller.State(), owned)
		}
		members := 0
		for _, n := range r.sampler.memberCounts {
			if n < 0 {
				t.Fatal("negative member occupancy")
			}
			members += n
		}
		if members != owned {
			t.Fatal("member occupancy drift")
		}
		if r.sampler.placement.Area {
			count := 0
			for _, n := range r.sampler.triangleCounts {
				if n < 0 {
					t.Fatal("negative triangle occupancy")
				}
				count += n
			}
			if count != owned {
				t.Fatal("triangle occupancy drift")
			}
		}
		reserved += owned
	}
	if reserved != p.Summary().ReservedUnits || leased+p.registry.FreeSlotCount() != p.registry.Capacity() {
		t.Fatal("pool grew/lost leases", p.Summary(), leased)
	}
	s := p.registry.Summary()
	if s.Requested != s.Created+s.Rejected+s.Pending || s.Created != s.Live+s.Removed {
		t.Fatal("registry accounting drift", s)
	}
	for slot, owner := range p.owners {
		state, _ := p.registry.SlotState(slot)
		if state.Leased != (owner.placement >= 0) || state.Leased && state.Generation != owner.generation {
			t.Fatal("actor slot ownership drift", slot, state, owner)
		}
	}
}

func FuzzLivePopulationOwnership(f *testing.F) {
	f.Add([]byte{0, 1, 0, 2, 1, 2, 0, 3, 1, 1, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 128 {
			data = data[:128]
		}
		p, err := NewPopulationRuntime(birthContent(t), populationScene(t, birthArea(2, 2)+birthGroupPoint(13, 13)), 179)
		if err != nil {
			t.Fatal(err)
		}
		p.Start(0)
		now := int64(0)
		nextID := uint32(1000)
		for _, b := range data {
			now += int64(b) * 1000
			switch b % 4 {
			case 0:
				if _, _, err = p.Step(now); err != nil {
					t.Fatal(err)
				}
			case 1, 2:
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
					if b%4 == 2 {
						reply = wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, nextID)}
						nextID++
					}
					_, kind, err := p.registry.Apply(reply)
					if err != nil {
						t.Fatal(err)
					}
					if _, err = p.Observe(kind, now); err != nil {
						t.Fatal(err)
					}
				} else if !p.summary.Stopping {
					for i := range p.placements {
						r := &p.placements[i]
						found := false
						for key, u := range r.units {
							if u.owned {
								ref, _ := p.OwnedRef(r.sampler.placement.ID, key)
								if _, _, err = p.RetireUnits([]RuntimeUnitRef{ref}, now); err != nil {
									t.Fatal(err)
								}
								found = true
								break
							}
						}
						if found {
							break
						}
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
		}
	})
}
