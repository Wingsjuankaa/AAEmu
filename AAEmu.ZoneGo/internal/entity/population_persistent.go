package entity

import (
	"errors"
	"math"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worlddef"
)

var ErrPersistentPhase = errors.New("persistent restoration requires the vacant bootstrap phase")

type PersistentRestoreSummary struct {
	World                                                             worlddef.Summary
	Rows, MissingPlacements, Incompatible, Gated, Inactive, Announced int
	SavedNPCMatches, SavedNPCFallbacks                                int
}

// persistentCompatible follows CanSaveInstanceSpawner and the preceding native
// initialization's nonempty-member requirement. Unsupported valid content is
// not labeled incompatible merely because Go has no runtime placement for it.
func (c *Content) persistentCompatible(template uint32) (bool, error) {
	row, found := c.spawners.FindID(int64(template))
	if !found {
		return false, nil
	}
	saved, err := sourceBool(c.spawners, row, "save_indun")
	if err != nil {
		return false, err
	}
	maximum, err := integer(c.spawners, row, "maxPopulation")
	if err != nil {
		return false, err
	}
	if !saved || maximum != 1 {
		return false, nil
	}
	count := 0
	start := sort.Search(len(c.index), func(i int) bool { return c.index[i].spawner >= template })
	for i := start; i < len(c.index) && c.index[i].spawner == template; i++ {
		member := c.index[i]
		kind, err := c.members.Get(int(member.row), "member_type")
		if err != nil || !kind.Valid || kind.Kind != catalog.Text {
			return false, wire.ErrBody
		}
		if kind.Text == "NpcGroup" {
			return false, nil
		}
		if kind.Text != "Npc" {
			return false, ErrSignalCapability
		}
		count++
	}
	return count != 0, nil
}

// RestorePersistent applies the complete saved list once, before any tick or
// announcement. The vacant/max-one precondition makes this cold SpawnOne
// equivalent without pretending that a later forced event 3 is a deficit fill.
// Input/capability checks precede mutation. An unexpected preparation failure
// is fatal to bootstrap: no partial frame batch is returned for transmission.
func (p *PopulationRuntime) RestorePersistent(definition *worlddef.Definition, zone uint32, rows []bootstrap.Spawner) ([]wire.Frame, []PopulationNotice, PersistentRestoreSummary, error) {
	fail := func(err error) ([]wire.Frame, []PopulationNotice, PersistentRestoreSummary, error) {
		return nil, nil, PersistentRestoreSummary{}, err
	}
	if !p.started || !p.bootstrapOpen || p.summary.Stopping || !p.Controlled() || p.now != 0 ||
		definition == nil || definition.Mode(true) != worlddef.DedicatedLocal || !definition.ContainsZone(zone) ||
		len(rows) > 262144 || p.registry.Summary().Requested != 0 || p.summary.ReservedUnits != 0 || p.nextGroup == math.MaxUint32 {
		return fail(ErrPersistentPhase)
	}
	for _, r := range p.placements {
		state := r.controller.State()
		if state.InFlight || state.Reserved != 0 || r.sampler.Occupancy() != 0 {
			return fail(ErrPersistentPhase)
		}
	}
	type target struct {
		index int
		row   bootstrap.Spawner
		gated bool
	}
	targets := make([]target, 0, len(rows))
	seen := make(map[uint32]struct{}, len(rows))
	source := make(map[uint32]PlacementDecision, len(p.decisions))
	for _, decision := range p.decisions {
		source[decision.SpawnerID] = decision
	}
	indices := make(map[uint32]int, len(p.placements))
	for i, r := range p.placements {
		indices[r.sampler.placement.ID] = i
	}
	summary := PersistentRestoreSummary{World: definition.Summary(true), Rows: len(rows)}
	for _, row := range rows {
		if _, duplicate := seen[row.ID]; duplicate {
			return fail(wire.ErrBody)
		}
		seen[row.ID] = struct{}{}
		decision, found := source[row.ID]
		if !found {
			summary.MissingPlacements++
			continue
		}
		compatible, err := p.registry.content.persistentCompatible(decision.SpawnerType)
		if err != nil {
			return fail(err)
		}
		if !compatible {
			summary.Incompatible++
			continue
		}
		index, implemented := indices[row.ID]
		if !implemented {
			return fail(ErrSignalCapability)
		}
		r := &p.placements[index]
		if r.rules.Max != 1 || r.sampler.hasGroups || len(r.units) != 1 {
			return fail(ErrSignalCapability)
		}
		policy, found := p.ControlPolicy(row.ID)
		if !found {
			return fail(ErrSignalCapability)
		}
		code := byte(4)
		if row.State == 1 {
			code = 3
		}
		gated := spawn.PlanSignal(policy.SignalPolicy(), code, 0).Disposition != "accepted"
		if gated {
			summary.Gated++
		}
		targets = append(targets, target{index, row, gated})
	}
	p.bootstrapOpen = false
	// Init's mode2/CanSave predicate also applies to compatible placements with
	// no saved row. Bind the actual accepted definition, never the saved NPC ID.
	p.worldMode = definition.Mode(true)
	var frames []wire.Frame
	var notices []PopulationNotice
	for _, target := range targets {
		r := &p.placements[target.index]
		if target.row.State == 1 {
			r.persistentNPC = target.row.Type
		} // Native writes override before the event gate.
		if target.gated {
			continue
		}
		if target.row.State != 1 {
			if err := r.controller.Deactivate(0); err != nil {
				return fail(err)
			}
			r.eventsEnabled = false
			summary.Inactive++
		} else {
			if err := r.controller.SetActive(0, true); err != nil {
				return fail(err)
			}
			if err := r.controller.ClearQueue(0); err != nil {
				return fail(err)
			}
			attempt, ready, err := r.controller.BeginImmediate(0)
			if err != nil || !ready {
				return fail(spawn.ErrSchedule)
			}
			created, notice, err := p.announceUnit(target.index, attempt, 0, nil, true)
			if err != nil {
				if !errors.Is(err, errAnnouncementCommitted) {
					_ = r.controller.Finish(attempt, spawn.RetryShort)
				}
				return fail(err)
			}
			if err := r.controller.SetActive(0, false); err != nil {
				return fail(err)
			}
			r.eventsEnabled = false
			notice.Kind = "population_persistent_unit_announced"
			notice.Scheduler = r.controller.State()
			frames = append(frames, created...)
			notices = append(notices, notice)
			summary.Announced++
			if target.row.Type != 0 {
				if notice.Spawns[0].TemplateID == target.row.Type {
					summary.SavedNPCMatches++
				} else {
					summary.SavedNPCFallbacks++
				}
			}
		}
		if err := p.refresh(target.index); err != nil {
			return fail(err)
		}
	}
	return frames, notices, summary, nil
}
