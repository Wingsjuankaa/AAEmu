// Package worker owns transport sessions for logical Zones. The current profile
// is laboratory-only: it cannot announce ZoneLoaded; only bounded transport and
// NPC lifecycle proofs are enabled, without accepted gameplay simulation.
package worker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/gametime"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worlddef"
)

var ErrUnsupported = errors.New("unsupported message in transport-lab-v1")

type Options struct {
	Join              wire.Join
	JoinTimeout       time.Duration
	WriteTimeout      time.Duration
	HeartbeatInterval time.Duration // Lab value, not an inferred native cadence.
	Observe           func(Event)
	WorldBootstrap    bool                 // Explicit laboratory profile; still never emits ZoneLoaded.
	WorldDefinition   *worlddef.Definition // Shared source identity; exact persistent lab profiles only.
	Profile           string
	EntityContent     *entity.Content // Shared immutable catalog, never a shared mutable registry.
	AmbientSpawns     []entity.Spawn
	LabRetireAfter    time.Duration // Explicit bounded proof cleanup, not a gameplay policy.
	LabMotion         *entity.LabMotion
	Population        *entity.PopulationSummary
	LabRearm          *entity.LabRearm
	DynamicPopulation *entity.PopulationRuntime
	LabUnitRetirement *entity.LabUnitRetirement
	LabSpawnContext   *entity.SpawnContext // Context transport only, never enables event execution.
}

type PersistentBootstrapEvidence struct {
	World worlddef.Summary
	Rows  []bootstrap.Spawner
}

type Event struct {
	Kind                string
	ZoneID              int32
	InstanceID          uint32
	Bootstrap           bootstrap.Summary
	Entities            entity.Summary
	Profile             string
	Paths               []entity.PathEvidence            `json:",omitempty"`
	Navigation          *entity.NavigationEvidence       `json:",omitempty"`
	Population          *entity.PopulationSummary        `json:",omitempty"`
	RejectedSpawn       *entity.Spawn                    `json:",omitempty"`
	CreatedSpawn        *entity.Spawn                    `json:",omitempty"`
	RequestSlot         *int                             `json:",omitempty"`
	Clock               *gametime.Snapshot               `json:",omitempty"`
	ClockUpdate         *gametime.Update                 `json:",omitempty"`
	RequestGeneration   *uint64                          `json:",omitempty"`
	Rearm               *entity.RearmEvidence            `json:",omitempty"`
	RuntimePopulation   *entity.RuntimePopulationSummary `json:",omitempty"`
	PopulationNotice    *entity.PopulationNotice         `json:",omitempty"`
	SpawnerClock        *entity.SpawnerClockNotice       `json:",omitempty"`
	SpawnerSignal       *entity.SpawnerSignalNotice      `json:",omitempty"`
	PersistentBootstrap *PersistentBootstrapEvidence     `json:",omitempty"`
	PersistentRestore   *entity.PersistentRestoreSummary `json:",omitempty"`
}

func (o Options) validate() error {
	if (o.Profile == "world-npc-context-lab-v1") != (o.LabSpawnContext != nil) {
		return errors.New("spawn context transport requires its explicit lab profile")
	}
	if o.LabSpawnContext != nil && (!o.WorldBootstrap || o.EntityContent == nil || len(o.AmbientSpawns) == 0 || o.LabRetireAfter <= 0 || o.LabMotion != nil || o.LabRearm != nil || o.DynamicPopulation != nil || o.Population != nil || o.LabUnitRetirement != nil) {
		return errors.New("spawn context proof requires a static bounded batch without other simulation capabilities")
	}
	persistentActors := o.Profile == "world-persistent-lifecycle-lab-v1"
	controlledProfile := o.Profile == "world-controlled-source-lifecycle-lab-v1" || o.Profile == "world-spawner-signal-lab-v1" || persistentActors
	scheduledProfile := o.Profile == "world-scheduled-lifecycle-lab-v1" || controlledProfile
	if (o.Profile == "world-source-lifecycle-lab-v1" || scheduledProfile) != (o.DynamicPopulation != nil) {
		return errors.New("source lifecycle requires its explicit lab profile")
	}
	if o.DynamicPopulation != nil {
		if o.DynamicPopulation.Controlled() != controlledProfile {
			return errors.New("source bindings require their exact controlled profile")
		}
		if o.DynamicPopulation.Scheduled() != scheduledProfile {
			return errors.New("scheduled population requires its exact clock profile")
		}
		if !o.WorldBootstrap || o.EntityContent == nil || len(o.AmbientSpawns) != 0 || o.LabMotion != nil || o.LabRearm != nil || o.Population != nil || o.LabRetireAfter <= 0 || !o.DynamicPopulation.Fresh() {
			return errors.New("source lifecycle requires a fresh owned runtime and bounded cleanup")
		}
		if o.LabUnitRetirement != nil {
			if err := o.DynamicPopulation.ValidateRetirement(*o.LabUnitRetirement, o.LabRetireAfter.Milliseconds()); err != nil {
				return err
			}
		}
	} else if o.LabUnitRetirement != nil {
		return errors.New("unit retirement requires source lifecycle")
	}
	if (o.Profile == "world-npc-rearm-lab-v1") != (o.LabRearm != nil) {
		return errors.New("rearm replay requires its explicit lab profile")
	}
	if o.LabRearm != nil {
		if o.LabMotion != nil || len(o.AmbientSpawns) == 0 {
			return errors.New("rearm replay requires static owned slots")
		}
		if _, err := o.LabRearm.Prepare(o.AmbientSpawns, o.LabRetireAfter); err != nil {
			return err
		}
	}
	if o.Profile == "world-clock-lab-v1" && (!o.WorldBootstrap || len(o.AmbientSpawns) != 0 || o.LabMotion != nil || o.Population != nil) {
		return errors.New("clock lab requires World bootstrap without NPC or movement capabilities")
	}
	if o.Population != nil && o.Profile != "world-npc-population-lab-v1" && o.Profile != "world-npc-birth-lab-v1" && o.Profile != "world-npc-rearm-lab-v1" {
		return errors.New("population planning requires its explicit lab profile")
	}
	if o.Join.ZoneID <= 0 || o.JoinTimeout <= 0 || o.WriteTimeout <= 0 || o.HeartbeatInterval <= 0 {
		return errors.New("positive Zone ID and explicit laboratory timeouts required")
	}
	if (o.Profile == "world-persistent-bootstrap-lab-v1" || persistentActors) != (o.WorldDefinition != nil) {
		return errors.New("world definition requires its exact persistent lab profile")
	}
	if o.WorldDefinition != nil && (!o.WorldBootstrap || !o.WorldDefinition.ContainsZone(uint32(o.Join.ZoneID)) ||
		o.WorldDefinition.Mode(true) != worlddef.DedicatedLocal) {
		return errors.New("persistent lab requires a source-bound dedicated local world")
	}
	if o.Profile == "world-persistent-bootstrap-lab-v1" && (o.EntityContent != nil || len(o.AmbientSpawns) != 0 ||
		o.DynamicPopulation != nil || o.LabRetireAfter != 0 || o.LabMotion != nil || o.LabRearm != nil || o.Population != nil ||
		o.LabUnitRetirement != nil || o.LabSpawnContext != nil) {
		return errors.New("persistent bootstrap requires source-bound local world without actor simulation")
	}
	if len(o.AmbientSpawns) > 0 {
		if !o.WorldBootstrap || o.EntityContent == nil || o.LabRetireAfter <= 0 {
			return errors.New("NPC proof requires shared content, World bootstrap and explicit cleanup deadline")
		}
		if len(o.AmbientSpawns) > entity.MaxLabActors {
			return fmt.Errorf("NPC lab registry is bounded to %d actors", entity.MaxLabActors)
		}
		for _, spawn := range o.AmbientSpawns {
			if err := o.EntityContent.ValidateSpawn(spawn); err != nil {
				return err
			}
			if o.LabSpawnContext != nil {
				if _, err := spawn.FrameWithContext(*o.LabSpawnContext); err != nil {
					return err
				}
			}
		}
		if o.LabMotion != nil {
			if err := o.LabMotion.Validate(o.LabRetireAfter); err != nil {
				return err
			}
			if o.LabMotion.Navigation != nil {
				if err := o.LabMotion.Navigation.ValidateSpawns(o.AmbientSpawns); err != nil {
					return err
				}
			}
		}
	}
	if o.LabMotion != nil && len(o.AmbientSpawns) == 0 {
		return errors.New("lab motion requires owned NPC actors")
	}
	return nil
}

// Run owns conn and closes it on every return. A child context and a joined reader
// goroutine ensure cancellation cannot leave background reads or sends behind.
func Run(ctx context.Context, conn net.Conn, opts Options) error {
	if conn == nil {
		return errors.New("nil zone connection")
	}
	defer conn.Close()
	if err := opts.validate(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	boot := bootstrap.New()
	var clock *gametime.Clock
	var clockSample *gametime.Snapshot
	var clockUpdate *gametime.Update
	clockOrigin := time.Now()
	if opts.Profile == "world-clock-lab-v1" || opts.DynamicPopulation != nil && opts.DynamicPopulation.Scheduled() {
		clock = &gametime.Clock{}
	}
	sampleClock := func() error {
		if clock == nil {
			return nil
		}
		s, err := clock.Sample(time.Since(clockOrigin).Nanoseconds())
		if err != nil {
			return err
		}
		clockSample = &s
		return nil
	}
	var actors *entity.Registry
	var rearm *entity.LabRearmState
	dynamic := opts.DynamicPopulation
	var currentNotice *entity.PopulationNotice
	var currentSpawnerClock *entity.SpawnerClockNotice
	var currentPersistentRestore *entity.PersistentRestoreSummary
	if dynamic != nil {
		actors = dynamic.Registry()
	} else if len(opts.AmbientSpawns) > 0 {
		var err error
		if opts.LabSpawnContext != nil {
			actors, err = entity.NewRegistryWithContext(opts.EntityContent, opts.AmbientSpawns, *opts.LabSpawnContext)
		} else {
			actors, err = entity.NewRegistry(opts.EntityContent, opts.AmbientSpawns)
		}
		if err != nil {
			return err
		}
		if opts.LabRearm != nil {
			rearm, err = opts.LabRearm.Prepare(opts.AmbientSpawns, opts.LabRetireAfter)
			if err != nil {
				return err
			}
		}
	}
	var currentSignal *entity.SpawnerSignalNotice
	emit := func(kind string) {
		if opts.Observe != nil {
			e := Event{Kind: kind, ZoneID: opts.Join.ZoneID, InstanceID: opts.Join.InstanceID, Bootstrap: boot.Summary(), Profile: opts.Profile}
			if currentPersistentRestore != nil {
				s := *currentPersistentRestore
				e.PersistentRestore = &s
			}
			if kind == "world_bootstrap_complete" && opts.WorldDefinition != nil {
				rows, ready := boot.PersistentSpawners()
				if ready {
					e.PersistentBootstrap = &PersistentBootstrapEvidence{opts.WorldDefinition.Summary(true), rows}
				}
			}
			if currentSignal != nil {
				n := *currentSignal
				e.SpawnerSignal = &n
			}
			if currentSpawnerClock != nil {
				n := *currentSpawnerClock
				e.SpawnerClock = &n
			}
			if clockSample != nil {
				s := *clockSample
				e.Clock = &s
			}
			if kind == "world_clock_updated" && clockUpdate != nil {
				u := *clockUpdate
				e.ClockUpdate = &u
			}
			if actors != nil {
				e.Entities = actors.Summary()
				if dynamic != nil {
					summary := dynamic.Summary()
					e.RuntimePopulation = &summary
				}
				if currentNotice != nil {
					n := *currentNotice
					e.PopulationNotice = &n
				}
				if kind == "npc_spawn_rejected" || kind == "npc_snapshot_created" || kind == "npc_late_snapshot_retired" {
					slot := actors.LastResolvedSlot()
					e.RequestSlot = &slot
					generation := actors.LastResolvedGeneration()
					e.RequestGeneration = &generation
				}
				if (kind == "npc_slot_removed" || kind == "npc_despawn_acknowledged") && actors.LastRemovedSlot() >= 0 {
					slot := actors.LastRemovedSlot()
					state, _ := actors.SlotState(slot)
					generation := state.Generation
					e.RequestSlot = &slot
					e.RequestGeneration = &generation
				}
				if kind == "npc_snapshot_created" || kind == "npc_late_snapshot_retired" {
					created := actors.LastCreatedSpawn()
					e.CreatedSpawn = &created
				}
				if kind == "npc_spawn_rejected" {
					rejected := actors.LastRejected()
					e.RejectedSpawn = &rejected
				}
				if kind == "npc_lab_rearmed" && rearm != nil {
					evidence := rearm.Evidence(actors)
					e.Rearm = &evidence
				}
				if kind == "npc_spawn_requests_sent" && opts.Population != nil {
					copy := *opts.Population
					copy.Reasons = make(map[string]int, len(opts.Population.Reasons))
					for key, n := range opts.Population.Reasons {
						copy.Reasons[key] = n
					}
					e.Population = &copy
				}
				if kind == "npc_lab_paths_planned" {
					e.Paths = actors.PathEvidence()
					e.Navigation = opts.LabMotion.Navigation.Evidence()
				}
			}
			opts.Observe(e)
		}
	}
	write := func(frame wire.Frame) error {
		if err := conn.SetWriteDeadline(time.Now().Add(opts.WriteTimeout)); err != nil {
			return err
		}
		return wire.WriteFrame(conn, frame)
	}
	// Close the connection even when cancellation arrives during a blocked write.
	watchDone := make(chan struct{})
	watchStopped := make(chan struct{})
	go func() {
		defer close(watchStopped)
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-watchDone:
		}
	}()
	defer func() { close(watchDone); <-watchStopped }()
	if err := write(opts.Join.Encode()); err != nil {
		return fmt.Errorf("send join: %w", err)
	}
	type received struct {
		frame wire.Frame
		err   error
	}
	incoming := make(chan received, 1)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			frame, err := wire.ReadFrame(conn)
			select {
			case incoming <- received{frame, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer func() { cancel(); _ = conn.Close(); <-readerDone }()
	joinTimer := time.NewTimer(opts.JoinTimeout)
	defer joinTimer.Stop()
	joinExpired := joinTimer.C
	var heartbeat *time.Ticker
	var heartbeatDue <-chan time.Time
	defer func() {
		if heartbeat != nil {
			heartbeat.Stop()
		}
	}()
	joined := false
	bootstrapReported := false
	var npcStarted time.Time
	actorsRetired := false
	unitRetired := false
	var populationTimer *time.Timer
	var populationDue <-chan time.Time
	defer func() {
		if populationTimer != nil {
			populationTimer.Stop()
		}
	}()
	armPopulation := func() error {
		if dynamic == nil {
			return nil
		}
		due, ok := dynamic.NextWakeMS()
		if populationTimer != nil {
			populationTimer.Stop()
			select {
			case <-populationTimer.C:
			default:
			}
		}
		populationDue = nil
		if !ok {
			return nil
		}
		now := time.Since(npcStarted).Milliseconds()
		remaining := due - now
		if remaining < 0 {
			remaining = 0
		}
		if remaining > int64((1<<63-1)/time.Millisecond) {
			return errors.New("population deadline exceeds timer range")
		}
		if populationTimer == nil {
			populationTimer = time.NewTimer(time.Duration(remaining) * time.Millisecond)
		} else {
			populationTimer.Reset(time.Duration(remaining) * time.Millisecond)
		}
		populationDue = populationTimer.C
		return nil
	}
	populationNotices := func(notices []entity.PopulationNotice) {
		for i := range notices {
			currentNotice = &notices[i]
			emit(notices[i].Kind)
		}
		currentNotice = nil
	}
	applyPopulationClock := func() error {
		// This proof restores only saved actors. Ordinary population and its
		// clock-driven activations are a separate capability, even if World
		// supplies a complete clock during the connection.
		if opts.Profile == "world-persistent-lifecycle-lab-v1" {
			return nil
		}
		if dynamic == nil || !dynamic.Scheduled() || npcStarted.IsZero() {
			return nil
		}
		if err := sampleClock(); err != nil {
			return err
		}
		if clockSample == nil || !clockSample.HourSeeded || !clockSample.SettingsSeeded || !clockSample.WorldSeeded {
			return nil
		}
		frames, notices, clocks, err := dynamic.ApplyHour(clockSample.Hour, time.Since(npcStarted).Milliseconds())
		if err != nil {
			return err
		}
		for _, f := range frames {
			if err := write(f); err != nil {
				return err
			}
		}
		for i := range clocks {
			currentSpawnerClock = &clocks[i]
			emit("spawner_clock_evaluated")
		}
		currentSpawnerClock = nil
		populationNotices(notices)
		return armPopulation()
	}
	finishPopulation := func() error {
		if dynamic != nil && !actorsRetired && dynamic.Clean() {
			if _, err := actors.RetireLabActors(); err != nil {
				return err
			}
			actorsRetired = true
			emit("npc_lab_retired")
		}
		return nil
	}
	var motionTicker *time.Ticker
	var motionDue <-chan time.Time
	var motionArmed time.Time
	if opts.LabMotion != nil {
		motionTicker = time.NewTicker(time.Duration(opts.LabMotion.IntervalMS) * time.Millisecond)
		motionDue = motionTicker.C
		defer motionTicker.Stop()
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-joinExpired:
			return errors.New("laboratory join timeout")
		case <-populationDue:
			if err := applyPopulationClock(); err != nil {
				return err
			}
			frames, notices, err := dynamic.Step(time.Since(npcStarted).Milliseconds())
			if err != nil {
				return err
			}
			for _, f := range frames {
				if err := write(f); err != nil {
					return err
				}
			}
			populationNotices(notices)
			if err = armPopulation(); err != nil {
				return err
			}
		case <-motionDue:
			if actors == nil || actorsRetired || actors.Summary().MotionComplete {
				continue
			}
			ready, err := opts.LabMotion.StartReady()
			if err != nil {
				return err
			}
			if !ready {
				continue
			}
			state := actors.Summary()
			if state.Created != state.Requested || state.Pending != 0 {
				continue
			}
			if motionArmed.IsZero() {
				motionArmed = time.Now()
				continue
			}
			if time.Since(motionArmed) < time.Duration(opts.LabMotion.StartDelayMS)*time.Millisecond {
				continue
			}
			firstPath := opts.LabMotion.Navigation != nil && state.MovementSamples == 0
			frames, err := actors.StepLabMotion(*opts.LabMotion)
			if err != nil {
				return err
			}
			if firstPath {
				emit("npc_lab_paths_planned")
			}
			for _, f := range frames {
				if err := write(f); err != nil {
					return err
				}
			}
			emit("npc_lab_motion_step")
			if actors.Summary().MotionComplete {
				motionTicker.Stop()
				motionDue = nil
			}
		case next := <-incoming:
			if next.err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("receive: %w", next.err)
			}
			if joined {
				if !opts.WorldBootstrap {
					return fmt.Errorf("%w: opcode 0x%04X", ErrUnsupported, next.frame.Opcode)
				}
				if next.frame.Opcode == entity.WZNpcSpawnerEvent && opts.Profile == "world-spawner-signal-lab-v1" {
					if !bootstrapReported || dynamic == nil || npcStarted.IsZero() {
						return errors.New("spawner signal before owned population bootstrap")
					}
					frames, notices, signal, err := dynamic.ApplySpawnerSignal(next.frame, time.Since(npcStarted).Milliseconds())
					if err != nil {
						return fmt.Errorf("apply spawner signal: %w", err)
					}
					for _, f := range frames {
						if err := write(f); err != nil {
							return err
						}
					}
					populationNotices(notices)
					currentSignal = &signal
					emit("spawner_signal_applied")
					currentSignal = nil
					if err := armPopulation(); err != nil {
						return err
					}
					continue
				}
				if actors != nil && entity.IsEntityOpcode(next.frame.Opcode) {
					if !bootstrapReported {
						return errors.New("NPC state before World bootstrap completed")
					}
					frames, kind, err := actors.Apply(next.frame)
					if err != nil {
						return err
					}
					for _, f := range frames {
						if err := write(f); err != nil {
							return err
						}
					}
					emit(kind)
					if dynamic != nil {
						notices, err := dynamic.Observe(kind, time.Since(npcStarted).Milliseconds())
						if err != nil {
							return err
						}
						populationNotices(notices)
						if err = finishPopulation(); err != nil {
							return err
						}
						if err = armPopulation(); err != nil {
							return err
						}
					}
					continue
				}
				if err := boot.Apply(next.frame); err != nil {
					return err
				}
				if clock != nil && gametime.IsClockOpcode(next.frame.Opcode) {
					if err := clock.Apply(next.frame, time.Since(clockOrigin).Nanoseconds()); err != nil {
						return err
					}
					u, err := gametime.Decode(next.frame)
					if err != nil {
						return err
					}
					clockUpdate = &u
					if err := sampleClock(); err != nil {
						return err
					}
					emit("world_clock_updated")
					if err := applyPopulationClock(); err != nil {
						return err
					}
				}
				if boot.Complete() && !bootstrapReported {
					bootstrapReported = true
					joinTimer.Stop()
					joinExpired = nil
					emit("world_bootstrap_complete")
					if actors != nil {
						if dynamic != nil {
							npcStarted = time.Now()
							if err := dynamic.Start(0); err != nil {
								return err
							}
							emit("population_scheduling_started")
							if opts.Profile == "world-persistent-lifecycle-lab-v1" {
								rows, ready := boot.PersistentSpawners()
								if !ready {
									return errors.New("persistent list incomplete at bootstrap")
								}
								frames, notices, summary, err := dynamic.RestorePersistent(opts.WorldDefinition, uint32(opts.Join.ZoneID), rows)
								if err != nil {
									return fmt.Errorf("persistent actor restoration: %w", err)
								}
								currentPersistentRestore = &summary
								emit("persistent_population_restored")
								currentPersistentRestore = nil
								populationNotices(notices)
								for _, frame := range frames {
									if err := write(frame); err != nil {
										return err
									}
								}
								emit("persistent_spawn_requests_sent")
							}
							if err := applyPopulationClock(); err != nil {
								return err
							}
							if err := armPopulation(); err != nil {
								return err
							}
							continue
						}
						frames, err := actors.Start()
						if err != nil {
							return err
						}
						for _, f := range frames {
							if err := write(f); err != nil {
								return err
							}
						}
						npcStarted = time.Now()
						emit("npc_spawn_requests_sent")
					}
				}
				continue
			}
			if next.frame.Opcode != wire.WZJoinResponse {
				return fmt.Errorf("%w: opcode 0x%04X joined=%t", ErrUnsupported, next.frame.Opcode, joined)
			}
			response, err := wire.DecodeJoinResponse(next.frame.Body)
			if err != nil {
				return err
			}
			if response.Reason != 0 {
				return fmt.Errorf("join rejected, reason %d", response.Reason)
			}
			joined = true
			joinTimer.Stop()
			if opts.WorldBootstrap {
				joinTimer.Reset(opts.JoinTimeout)
				joinExpired = joinTimer.C
			} else {
				joinExpired = nil
			}
			heartbeat = time.NewTicker(opts.HeartbeatInterval)
			heartbeatDue = heartbeat.C
			emit("transport_joined")
		case <-heartbeatDue:
			if err := sampleClock(); err != nil {
				return err
			}
			if err := applyPopulationClock(); err != nil {
				return err
			}
			if err := write(wire.Frame{Opcode: wire.ZWHeartbeat}); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("heartbeat: %w", err)
			}
			emit("heartbeat_sent")
			if dynamic != nil && !npcStarted.IsZero() && !dynamic.Summary().Stopping {
				now := time.Since(npcStarted).Milliseconds()
				if !unitRetired && opts.LabUnitRetirement != nil && now >= int64(opts.LabUnitRetirement.AfterMS) {
					refs := make([]entity.RuntimeUnitRef, len(opts.LabUnitRetirement.Units))
					for i, spec := range opts.LabUnitRetirement.Units {
						ref, err := dynamic.OwnedRef(spec.SpawnerID, spec.Key)
						if err != nil {
							return err
						}
						refs[i] = ref
					}
					frames, notices, err := dynamic.RetireUnits(refs, now)
					if err != nil {
						return err
					}
					for _, f := range frames {
						if err := write(f); err != nil {
							return err
						}
					}
					unitRetired = true
					populationNotices(notices)
					emit("population_lab_units_retired")
				}
				if time.Since(npcStarted) >= opts.LabRetireAfter {
					if opts.LabUnitRetirement != nil && !unitRetired {
						return errors.New("unit retirement proof incomplete")
					}
					frames, notices, err := dynamic.Stop(now)
					if err != nil {
						return err
					}
					for _, f := range frames {
						if err := write(f); err != nil {
							return err
						}
					}
					populationNotices(notices)
					if err = finishPopulation(); err != nil {
						return err
					}
				}
				if err := armPopulation(); err != nil {
					return err
				}
			}
			if rearm != nil && !npcStarted.IsZero() && !actorsRetired && time.Since(npcStarted) < opts.LabRetireAfter {
				frames, changed, err := rearm.Step(actors, time.Since(npcStarted))
				if err != nil {
					return err
				}
				for _, f := range frames {
					if err := write(f); err != nil {
						return err
					}
				}
				if changed {
					emit("npc_lab_rearmed")
				}
			}
			if actors != nil && dynamic == nil && !npcStarted.IsZero() && !actorsRetired && time.Since(npcStarted) >= opts.LabRetireAfter {
				if rearm != nil && !rearm.Complete() {
					return errors.New("rearm replay incomplete before retirement")
				}
				frames, err := actors.RetireLabActors()
				if err != nil {
					return err
				}
				for _, f := range frames {
					if err := write(f); err != nil {
						return err
					}
				}
				actorsRetired = true
				emit("npc_lab_retired")
			}
		}
	}
}

type Dial func(context.Context, wire.Join) (net.Conn, error)

// RunMany is a single-worker ownership group. Any session failure cancels and
// joins all siblings; this behavior is explicit until per-Zone recovery exists.
func RunMany(ctx context.Context, options []Options, dial Dial) error {
	if len(options) == 0 || dial == nil {
		return errors.New("zones and dialer required")
	}
	keys := make(map[[2]uint32]struct{}, len(options))
	runtimes := map[*entity.PopulationRuntime]bool{}
	for _, opts := range options {
		if err := opts.validate(); err != nil {
			return err
		}
		if opts.DynamicPopulation != nil {
			if runtimes[opts.DynamicPopulation] {
				return errors.New("logical Zones cannot share mutable population runtime")
			}
			runtimes[opts.DynamicPopulation] = true
		}
		key := [2]uint32{uint32(opts.Join.ZoneID), opts.Join.InstanceID}
		if _, exists := keys[key]; exists {
			return errors.New("duplicate logical Zone in worker")
		}
		keys[key] = struct{}{}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, len(options))
	for _, opts := range options {
		go func(opts Options) {
			conn, err := dial(ctx, opts.Join)
			if err == nil {
				err = Run(ctx, conn, opts)
			}
			results <- err
		}(opts)
	}
	var first error
	for range options {
		err := <-results
		if first == nil {
			first = err
			cancel()
		}
	}
	return first
}
