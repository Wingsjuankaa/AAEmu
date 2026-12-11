package entity

import (
	"errors"
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/control"
	"math/rand/v2"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worlddef"
)

type RuntimeUnitRef struct {
	SpawnerID  uint32
	Key        int
	Generation uint64
}
type PopulationNotice struct {
	Kind           string
	NowMS          int64
	Ref            RuntimeUnitRef
	Lease          SampleLease
	Slots          []int
	Spawns         []Spawn `json:",omitempty"`
	Scheduler      spawn.State
	Attempt        *spawn.Attempt `json:",omitempty"`
	ReleaseUniform *float32       `json:",omitempty"`
	ReleaseDelayMS int64          `json:",omitempty"`
	GameHour       *float32       `json:",omitempty"`
	Immediate      bool           `json:",omitempty"`
	Context        *SpawnContext  `json:",omitempty"`
}
type RuntimePopulationSummary struct {
	Placements, Units, ActorCapacity, ReservedUnits, FreeSlots, QueuedWakeups int
	AnnouncedUnits, ClosedUnits                                               int
	Stopping                                                                  bool
	Scheduled, ClockSeeded                                                    bool
	Hour                                                                      float32
	TimedPlacements, InitiallyInactive                                        int
	SourceControlled                                                          bool
	ControlWithheldPlacements                                                 int
}
type runtimeUnit struct {
	lease  SampleLease
	slots  []int
	spawns []Spawn
	owned  bool
}
type runtimePlacement struct {
	preparation          SpawnCandidatePreparationLab
	admission            SpawnCandidateAdmissionLab
	sampler              *PlacementSampler
	controller           *spawn.Controller
	units                []runtimeUnit
	delay                *rand.Rand
	rules                spawn.Rules
	time                 SpawnerTime
	previousHour         float32
	windowOpen, retiring bool
	deferUntilMS         int64
	coldActive           bool
	eventsEnabled        bool
	persistentNPC        uint32 // Native saved-member override; catalog/choices remain shared.
}
type slotOwner struct {
	placement, key int
	generation     uint64
}

// PopulationRuntime owns static-source population scheduling. It does not claim
// timed signals, AI/death/corpse policy or partial group-member respawn. World
// removals and spawn failures close ownership; lab retirement is explicit input.
// One indexed heap schedules placements, not a ticker or scan per NPC.
type PopulationRuntime struct {
	registry               *Registry
	placements             []runtimePlacement
	owners                 []slotOwner
	wakes                  *spawn.Queue
	summary                RuntimePopulationSummary
	coverage               PopulationSummary
	decisions              []PlacementDecision
	nextGroup              uint32
	started                bool
	bootstrapOpen          bool // Closes before the first external runtime transition.
	now                    int64
	scheduled, clockSeeded bool
	hour                   float32
	temporal               []int
	controlPlan            *control.Plan
	worldMode              worlddef.Mode // Qualified only by an accepted source world definition.
}

func NewPopulationRuntime(c *Content, scene *placement.Scene, seed uint64) (*PopulationRuntime, error) {
	return newPopulationRuntime(c, scene, seed, false, nil)
}
func NewScheduledPopulationRuntime(c *Content, scene *placement.Scene, seed uint64) (*PopulationRuntime, error) {
	return newPopulationRuntime(c, scene, seed, true, nil)
}

// NewControlledPopulationRuntime adds the native cold-load tower/calendar
// withholding phase. It does not accept live signals or open calendar periods.
func NewControlledPopulationRuntime(c *Content, scene *placement.Scene, bindings *control.Bindings, seed uint64) (*PopulationRuntime, error) {
	if c == nil || !bindings.MatchesAmbient(c.catalog) {
		return nil, wire.ErrBody
	}
	plan, err := bindings.Classify(scene)
	if err != nil {
		return nil, err
	}
	return newPopulationRuntime(c, scene, seed, true, plan)
}
func newPopulationRuntime(c *Content, scene *placement.Scene, seed uint64, scheduled bool, controls *control.Plan) (*PopulationRuntime, error) {
	if c == nil || scene == nil {
		return nil, wire.ErrBody
	}
	p := &PopulationRuntime{nextGroup: 1, coverage: PopulationSummary{Placements: scene.Count(), SourcePoints: scene.PointCount(), SourceTriangles: scene.TriangleCount(), SourcePaths: scene.PathCount(), Seed: seed, Reasons: map[string]int{}}}
	p.scheduled = scheduled
	p.controlPlan = controls
	capacity := 0
	for row := 0; row < scene.Count(); row++ {
		var s *PlacementSampler
		var reason string
		var err error
		if scheduled {
			s, reason, err = c.ScheduledPlacementSampler(scene, row, seed)
		} else {
			s, reason, err = c.PlacementSampler(scene, row, seed)
		}
		if err != nil {
			return nil, err
		}
		place, _ := scene.Placement(row)
		if place.Area {
			p.coverage.AreaPlacements++
		} else {
			p.coverage.PointPlacements++
		}
		p.decisions = append(p.decisions, PlacementDecision{place.ID, place.SpawnerType, reason})
		p.coverage.Reasons[reason]++
		if reason != "eligible" {
			p.coverage.Excluded++
			continue
		}
		rules, err := c.SpawnerRules(place.SpawnerType)
		if err != nil {
			return nil, err
		}
		if rules.Max != s.Capacity() {
			return nil, wire.ErrBody
		}
		capacity += rules.Max * s.MaxChildren()
		if capacity > MaxLabActors {
			return nil, fmt.Errorf("dynamic population worst-case exceeds %d actor slots", MaxLabActors)
		}
		controller, err := spawn.NewController(rules)
		if err != nil {
			return nil, err
		}
		r := runtimePlacement{sampler: s, controller: controller, units: make([]runtimeUnit, rules.Max), delay: rand.New(rand.NewPCG(seed^0xb7e151628aed2a6b, uint64(place.ID))), rules: rules}
		r.coldActive = true
		r.windowOpen = !scheduled
		if scheduled {
			r.time, err = c.SpawnerTime(place.SpawnerType)
			if err != nil {
				return nil, err
			}
			r.coldActive = r.time.InitiallyActive
		}
		if controls != nil {
			policy, ok := controls.At(row)
			if !ok || policy.SpawnerID != place.ID || !policy.Initializable {
				return nil, wire.ErrBody
			}
			r.coldActive = policy.Active
			r.eventsEnabled = policy.Enabled
		}
		for i := range r.units {
			r.units[i].slots = make([]int, 0, s.MaxChildren())
			r.units[i].spawns = make([]Spawn, 0, s.MaxChildren())
		}
		p.placements = append(p.placements, r)
		p.coverage.Eligible++
		p.coverage.PopulationUnits += rules.Max
	}
	if len(p.placements) == 0 {
		return nil, wire.ErrBody
	}
	var err error
	p.registry, err = NewRegistryPool(c, capacity)
	if err != nil {
		return nil, err
	}
	p.wakes, err = spawn.NewQueue(len(p.placements))
	if err != nil {
		return nil, err
	}
	p.owners = make([]slotOwner, capacity)
	for i := range p.owners {
		p.owners[i] = slotOwner{placement: -1, key: -1}
	}
	p.summary = RuntimePopulationSummary{Placements: len(p.placements), Units: p.coverage.PopulationUnits, ActorCapacity: capacity}
	p.summary.Scheduled = scheduled
	p.summary.SourceControlled = controls != nil
	for i := range p.placements {
		r := &p.placements[i]
		if controls != nil && r.time.InitiallyActive && !r.coldActive {
			p.summary.ControlWithheldPlacements++
		}
		if scheduled {
			if !r.time.InitiallyActive {
				p.summary.InitiallyInactive++
			}
			if r.time.Start != 0 || r.time.End != 0 || r.time.Destroy != 0 {
				p.temporal = append(p.temporal, i)
				p.summary.TimedPlacements++
			}
		}
	}
	return p, nil
}
func (p *PopulationRuntime) Registry() *Registry { return p.registry }
func (p *PopulationRuntime) Summary() RuntimePopulationSummary {
	s := p.summary
	s.FreeSlots = p.registry.FreeSlotCount()
	s.QueuedWakeups = p.wakes.Len()
	s.ClockSeeded = p.clockSeeded
	s.Hour = p.hour
	return s
}
func (p *PopulationRuntime) Coverage() (PopulationSummary, []PlacementDecision) {
	s := p.coverage
	s.Reasons = make(map[string]int, len(p.coverage.Reasons))
	for k, v := range p.coverage.Reasons {
		s.Reasons[k] = v
	}
	return s, append([]PlacementDecision(nil), p.decisions...)
}
func (p *PopulationRuntime) validNow(now int64) bool { return now >= 0 && now >= p.now }
func (p *PopulationRuntime) refresh(index int) error {
	r := &p.placements[index]
	if p.summary.Stopping || p.scheduled && (!p.clockSeeded || !r.windowOpen || r.retiring) {
		p.wakes.Remove(index)
		return nil
	}
	due, ok, err := p.placements[index].controller.WakeMS()
	if err != nil {
		return err
	}
	if !ok {
		p.wakes.Remove(index)
		return nil
	}
	if r.deferUntilMS > due {
		due = r.deferUntilMS
	}
	return p.wakes.Set(index, due, 0)
}
func (p *PopulationRuntime) Start(now int64) error {
	if p.started || !p.validNow(now) {
		return wire.ErrBody
	}
	if _, err := p.registry.Start(); err != nil {
		return err
	}
	for i := range p.placements {
		if !p.placements[i].coldActive {
			continue
		}
		if err := p.placements[i].controller.Activate(now, 1000); err != nil {
			return err
		}
		if err := p.refresh(i); err != nil {
			return err
		}
	}
	p.started = true
	p.bootstrapOpen = true
	p.now = now
	return nil
}
func (p *PopulationRuntime) notice(index, key int, kind string, now int64, withSpawns bool) PopulationNotice {
	r := &p.placements[index]
	u := &r.units[key]
	n := PopulationNotice{Kind: kind, NowMS: now, Ref: RuntimeUnitRef{r.sampler.placement.ID, key, u.lease.Generation}, Lease: u.lease, Slots: append([]int(nil), u.slots...), Scheduler: r.controller.State()}
	if p.scheduled {
		h := p.hour
		n.GameHour = &h
	}
	if withSpawns {
		n.Spawns = append([]Spawn(nil), u.spawns...)
	}
	return n
}

// Step emits ready announcements under source capacity/throttle/deadline rules.
// Prepared state reserves units and slots before the returned frames can reach
// World. If transport fails the session owns teardown; no readiness is announced.
func (p *PopulationRuntime) Step(now int64) ([]wire.Frame, []PopulationNotice, error) {
	if !p.started || !p.validNow(now) {
		return nil, nil, wire.ErrBody
	}
	p.bootstrapOpen = false
	p.now = now
	if p.summary.Stopping {
		return nil, nil, nil
	}
	var frames []wire.Frame
	var notices []PopulationNotice
	for budget := 0; budget < MaxLabActors; budget++ {
		wake, ok := p.wakes.Peek()
		if !ok || wake.DueMS > now {
			break
		}
		index := wake.Key
		r := &p.placements[index]
		a, ready, err := r.controller.Begin(now, !p.scheduled || r.windowOpen)
		if err != nil {
			return nil, nil, err
		}
		if !ready {
			return nil, nil, fmt.Errorf("stale ready placement wake")
		}
		announcements, n, err := p.announceUnit(index, a, now, nil, false)
		if err != nil {
			if errors.Is(err, ErrSpawnCandidateRejectedLab) || errors.Is(err, ErrSpawnAdmissionUnavailableLab) {
				admissionErr := err
				if err := r.controller.Finish(a, spawn.RetryShort); err != nil {
					return nil, nil, err
				}
				if err := p.refresh(index); err != nil {
					return nil, nil, err
				}
				if errors.Is(admissionErr, ErrSpawnAdmissionUnavailableLab) {
					return nil, nil, admissionErr
				}
				n.Scheduler = r.controller.State()
				notices = append(notices, n)
				continue
			}
			return nil, nil, err
		}
		frames = append(frames, announcements...)
		notices = append(notices, n)
		if err = p.refresh(index); err != nil {
			return nil, nil, err
		}
	}
	return frames, notices, nil
}

func (p *PopulationRuntime) closeIfEmpty(index, key int, kind string, now int64) (*PopulationNotice, error) {
	r := &p.placements[index]
	u := &r.units[key]
	if !u.owned {
		return nil, wire.ErrBody
	}
	for _, slot := range u.slots {
		state, _ := p.registry.SlotState(slot)
		if state.Pending || state.LiveID != 0 {
			return nil, nil
		}
	}
	n := p.notice(index, key, "population_unit_closed:"+kind, now, false)
	if err := r.sampler.Release(u.lease); err != nil {
		return nil, err
	}
	uniform := r.delay.Float32()
	if err := r.controller.Release(key, now, uniform); err != nil {
		return nil, err
	}
	n.ReleaseUniform = &uniform
	n.ReleaseDelayMS, _ = r.rules.DelayMS(uniform)
	if p.summary.Stopping {
		if err := r.controller.Deactivate(now); err != nil {
			return nil, err
		}
	}
	if err := p.registry.ReleaseSlots(u.slots); err != nil {
		return nil, err
	}
	for _, slot := range u.slots {
		p.owners[slot] = slotOwner{placement: -1, key: -1}
	}
	u.owned = false
	u.slots = u.slots[:0]
	u.spawns = u.spawns[:0]
	p.summary.ReservedUnits--
	p.summary.ClosedUnits++
	n.Scheduler = r.controller.State()
	if r.retiring && r.controller.State().Reserved == 0 {
		r.retiring = false
		if err := r.controller.ResetFront(now); err != nil {
			return nil, err
		}
	}
	if err := p.refresh(index); err != nil {
		return nil, err
	}
	return &n, nil
}

// Observe follows Registry.Apply; unsolicited/stale protocol messages have
// already failed there. Empty child slots stay leased until their whole unit is
// resolved, so a partially rejected group cannot free population twice.
func (p *PopulationRuntime) Observe(kind string, now int64) ([]PopulationNotice, error) {
	if !p.started || !p.validNow(now) {
		return nil, wire.ErrBody
	}
	p.bootstrapOpen = false
	p.now = now
	slot := -1
	switch kind {
	case "npc_snapshot_created", "npc_late_snapshot_retired", "npc_spawn_rejected":
		slot = p.registry.LastResolvedSlot()
	case "npc_slot_removed", "npc_despawn_acknowledged":
		slot = p.registry.LastRemovedSlot()
	}
	if slot < 0 {
		return nil, nil
	}
	owner := p.owners[slot]
	state, _ := p.registry.SlotState(slot)
	if owner.placement < 0 || owner.generation != state.Generation {
		return nil, wire.ErrBody
	}
	n, err := p.closeIfEmpty(owner.placement, owner.key, kind, now)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return nil, nil
	}
	return []PopulationNotice{*n}, nil
}

// RetireUnits is explicit bounded laboratory input, not combat/death policy.
// Generation checks prevent replaying a command against a later population unit.
func (p *PopulationRuntime) RetireUnits(refs []RuntimeUnitRef, now int64) ([]wire.Frame, []PopulationNotice, error) {
	if !p.started || p.summary.Stopping || !p.validNow(now) || len(refs) == 0 {
		return nil, nil, wire.ErrBody
	}
	indices := make([][2]int, len(refs))
	var slots []int
	for i, ref := range refs {
		index := -1
		for j := range p.placements {
			if p.placements[j].sampler.placement.ID == ref.SpawnerID {
				index = j
				break
			}
		}
		if index < 0 || ref.Key < 0 || ref.Key >= len(p.placements[index].units) {
			return nil, nil, wire.ErrBody
		}
		u := &p.placements[index].units[ref.Key]
		if !u.owned || u.lease.Generation != ref.Generation {
			return nil, nil, wire.ErrBody
		}
		for _, before := range indices[:i] {
			if before == [2]int{index, ref.Key} {
				return nil, nil, wire.ErrBody
			}
		}
		indices[i] = [2]int{index, ref.Key}
		slots = append(slots, u.slots...)
	}
	frames, err := p.registry.RetireSlots(slots)
	if err != nil {
		return nil, nil, err
	}
	p.bootstrapOpen = false
	p.now = now
	var notices []PopulationNotice
	for _, at := range indices {
		n, err := p.closeIfEmpty(at[0], at[1], "lab_retire", now)
		if err != nil {
			return nil, nil, err
		}
		if n != nil {
			notices = append(notices, *n)
		}
	}
	return frames, notices, nil
}
func (p *PopulationRuntime) OwnedRef(spawnerID uint32, key int) (RuntimeUnitRef, error) {
	for i := range p.placements {
		r := &p.placements[i]
		if r.sampler.placement.ID != spawnerID {
			continue
		}
		if key >= 0 && key < len(r.units) && r.units[key].owned {
			return RuntimeUnitRef{spawnerID, key, r.units[key].lease.Generation}, nil
		}
	}
	return RuntimeUnitRef{}, wire.ErrBody
}
func (p *PopulationRuntime) Stop(now int64) ([]wire.Frame, []PopulationNotice, error) {
	if !p.started || p.summary.Stopping || !p.validNow(now) {
		return nil, nil, wire.ErrBody
	}
	p.bootstrapOpen = false
	p.now = now
	p.summary.Stopping = true
	p.wakes.Clear()
	var slots []int
	for i := range p.placements {
		r := &p.placements[i]
		if err := r.controller.Deactivate(now); err != nil {
			return nil, nil, err
		}
		for j := range r.units {
			u := &r.units[j]
			if u.owned {
				slots = append(slots, u.slots...)
			}
		}
	}
	var frames []wire.Frame
	var err error
	if len(slots) > 0 {
		frames, err = p.registry.RetireSlots(slots)
		if err != nil {
			return nil, nil, err
		}
	}
	var notices []PopulationNotice
	for i := range p.placements {
		for key := range p.placements[i].units {
			if !p.placements[i].units[key].owned {
				continue
			}
			n, err := p.closeIfEmpty(i, key, "shutdown", now)
			if err != nil {
				return nil, nil, err
			}
			if n != nil {
				notices = append(notices, *n)
			}
		}
	}
	return frames, notices, nil
}
func (p *PopulationRuntime) Clean() bool {
	s := p.registry.Summary()
	return p.summary.Stopping && p.summary.ReservedUnits == 0 && s.Pending == 0 && s.Live == 0 && p.registry.FreeSlotCount() == p.registry.Capacity()
}

func (p *PopulationRuntime) Fresh() bool      { return !p.started }
func (p *PopulationRuntime) Scheduled() bool  { return p.scheduled }
func (p *PopulationRuntime) Controlled() bool { return p.controlPlan != nil }
func (p *PopulationRuntime) ControlPolicy(id uint32) (control.Policy, bool) {
	if p.controlPlan == nil {
		return control.Policy{}, false
	}
	policy, ok := p.controlPlan.Find(id)
	if ok {
		if index := p.signalPlacement(id); index >= 0 {
			r := &p.placements[index]
			policy.Enabled = r.eventsEnabled
			if p.started {
				policy.Active = r.controller.State().Active
			}
		}
	}
	return policy, ok
}
func (p *PopulationRuntime) NextWakeMS() (int64, bool) { j, ok := p.wakes.Peek(); return j.DueMS, ok }

type LabUnitRetirement struct {
	AfterMS int `json:"after_ms"`
	Units   []struct {
		SpawnerID uint32 `json:"spawner_id"`
		Key       int    `json:"unit_key"`
	} `json:"units"`
}

func (p *PopulationRuntime) ValidateRetirement(m LabUnitRetirement, retireMS int64) error {
	if m.AfterMS < 1 || len(m.Units) == 0 || len(m.Units) > MaxLabActors {
		return wire.ErrBody
	}
	for i, u := range m.Units {
		for _, prev := range m.Units[:i] {
			if prev == u {
				return wire.ErrBody
			}
		}
		found := false
		for j := range p.placements {
			r := &p.placements[j]
			if r.sampler.placement.ID == u.SpawnerID {
				if u.Key < 0 || u.Key >= len(r.units) {
					return wire.ErrBody
				}
				rules, err := r.sampler.content.SpawnerRules(r.sampler.placement.SpawnerType)
				if err != nil {
					return err
				}
				maxDelay, err := rules.DelayMS(1)
				if err != nil || int64(m.AfterMS)+maxDelay+5000 >= retireMS {
					return wire.ErrBody
				}
				found = true
				break
			}
		}
		if !found {
			return wire.ErrBody
		}
	}
	return nil
}
