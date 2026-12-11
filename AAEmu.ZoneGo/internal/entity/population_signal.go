package entity

import (
	"errors"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrSignalCapability = errors.New("spawner signal requires an unimplemented population capability")

// SpawnerSignalNotice describes execution, independently of the immutable cold
// source plan. Active/enabled state belongs to this Zone's runtime only.
type SpawnerSignalNotice struct {
	Event                     SpawnerEvent
	NowMS                     int64
	Plan                      spawn.SignalPlan
	Before, After             spawn.State
	PolicyBefore, PolicyAfter spawn.SignalPolicy
	SynchronousAttempts       int `json:",omitempty"`
	ImmediateUnitsAnnounced   int `json:",omitempty"`
}

func (p *PopulationRuntime) signalPlacement(id uint32) int {
	// Control commands are rare; reuse the bounded runtime rather than retaining
	// a second scene-sized ID index in every Zone.
	for i := range p.placements {
		if p.placements[i].sampler.placement.ID == id {
			return i
		}
	}
	return -1
}

// ApplySpawnerSignal executes queue/handler control, bounded immediate birth and
// ordinary retirement. Other branches fail BEFORE mutation, including reason-2 retirement with owned
// units: its protected-state/buff contract is not replaced with idle guesses.
// A queued activation never inherits the event creator/reason/lifetime context.
func (p *PopulationRuntime) ApplySpawnerSignal(frame wire.Frame, now int64) ([]wire.Frame, []PopulationNotice, SpawnerSignalNotice, error) {
	if frame.Opcode != WZNpcSpawnerEvent || !p.Controlled() || !p.started || p.summary.Stopping || !p.validNow(now) || now == math.MaxInt64 {
		return nil, nil, SpawnerSignalNotice{}, wire.ErrBody
	}
	e, err := DecodeSpawnerEvent(frame.Body)
	if err != nil {
		return nil, nil, SpawnerSignalNotice{}, err
	}
	n := SpawnerSignalNotice{Event: e, NowMS: now}
	policy, found := p.ControlPolicy(e.SpawnerID)
	if !found {
		n.Plan.Disposition = "ignored_missing_placement"
		return nil, nil, n, nil
	}
	n.PolicyBefore = policy.SignalPolicy()
	n.PolicyAfter = n.PolicyBefore
	n.Plan = spawn.PlanSignal(n.PolicyBefore, e.Code, e.Reason.Type)
	index := p.signalPlacement(e.SpawnerID)
	if index >= 0 {
		n.Before = p.placements[index].controller.State()
		n.After = n.Before
	}
	if n.Plan.Disposition != "accepted" {
		return nil, nil, n, nil
	}
	if index < 0 {
		return nil, nil, SpawnerSignalNotice{}, ErrSignalCapability
	}
	r := &p.placements[index]
	switch e.Code {
	case 1, 2, 4:
	case 5, 7, 8:
		if e.Context().validate() != nil {
			return nil, nil, SpawnerSignalNotice{}, ErrSignalCapability
		}
		// Exhaustion is terminal, not a synchronous spawn retry. Validate the
		// worst-case group namespace before retiring existing actors.
		if uint64(p.nextGroup)+uint64(r.rules.Max) >= math.MaxUint32 {
			return nil, nil, SpawnerSignalNotice{}, wire.ErrBody
		}
	case 6:
		if e.Reason.Type == 2 && n.Before.Reserved != 0 {
			return nil, nil, SpawnerSignalNotice{}, ErrSignalCapability
		}
	default:
		return nil, nil, SpawnerSignalNotice{}, ErrSignalCapability
	}
	// Everything that may reject the command is evaluated before changing flags,
	// queue, clock state or actor ownership. Session dispatch is single-threaded.
	if n.Before.InFlight || now < n.Before.LastObservedMS || n.Before.LastAttemptMS > math.MaxInt64-n.Before.RetryMS {
		return nil, nil, SpawnerSignalNotice{}, spawn.ErrSchedule
	}
	window := r.windowOpen
	if (e.Code == 1 || e.Code == 5 || e.Code == 7 || e.Code == 8) && p.clockSeeded {
		d, err := r.time.Evaluate(p.hour, p.hour)
		if err != nil {
			return nil, nil, SpawnerSignalNotice{}, err
		}
		window = d.SpawnWindowOpen
	}
	p.bootstrapOpen = false
	p.now = now
	var frames []wire.Frame
	var notices []PopulationNotice
	if e.Code == 5 || e.Code == 7 || e.Code == 8 {
		if err := r.controller.SetActive(now, true); err != nil {
			return nil, nil, SpawnerSignalNotice{}, err
		}
		if e.Code == 5 && e.Reason.Type != 4 {
			frames, notices, err = p.retirePlacement(index, now, "signal_replace")
			if err != nil {
				return nil, nil, SpawnerSignalNotice{}, err
			}
		}
		if err := r.controller.ClearQueue(now); err != nil {
			return nil, nil, SpawnerSignalNotice{}, err
		}
		r.windowOpen = window
		if p.clockSeeded {
			r.previousHour = p.hour
		}
		context := e.Context()
		missing := r.rules.Max - r.controller.State().Reserved
		for unit := 0; unit < missing; unit++ {
			for retry := 0; retry < 10; retry++ {
				a, ready, err := r.controller.BeginImmediate(now)
				if err != nil || !ready {
					return nil, nil, SpawnerSignalNotice{}, spawn.ErrSchedule
				}
				n.SynchronousAttempts++
				created, notice, err := p.announceUnit(index, a, now, &context, true)
				if err != nil {
					if errors.Is(err, errAnnouncementCommitted) {
						return nil, nil, SpawnerSignalNotice{}, err
					}
					if err := r.controller.Finish(a, spawn.RetryShort); err != nil {
						return nil, nil, SpawnerSignalNotice{}, err
					}
					if errors.Is(err, ErrSpawnAdmissionUnavailableLab) {
						return nil, nil, SpawnerSignalNotice{}, err
					}
					if errors.Is(err, ErrSpawnCandidateRejectedLab) {
						notice.Scheduler = r.controller.State()
						notices = append(notices, notice)
					}
					continue
				}
				frames = append(frames, created...)
				notices = append(notices, notice)
				n.ImmediateUnitsAnnounced++
				break
			}
		}
		if e.Code != 7 {
			if err := r.controller.SetActive(now, false); err != nil {
				return nil, nil, SpawnerSignalNotice{}, err
			}
		}
	} else if e.Code == 1 {
		if err := r.controller.Activate(now, 100); err != nil {
			return nil, nil, SpawnerSignalNotice{}, err
		}
		r.windowOpen = window
		if p.clockSeeded {
			r.previousHour = p.hour
		}
	} else {
		if err := r.controller.Deactivate(now); err != nil {
			return nil, nil, SpawnerSignalNotice{}, err
		}
		if e.Code == 6 {
			frames, notices, err = p.retirePlacement(index, now, "signal_retire")
			if err != nil {
				return nil, nil, SpawnerSignalNotice{}, err
			}
			// Native event 6 clears AFTER removal; synchronous releases must not
			// leave queued jobs behind. Later replies still own their generations.
			if err := r.controller.Deactivate(now); err != nil {
				return nil, nil, SpawnerSignalNotice{}, err
			}
		}
		if e.Code == 4 {
			r.eventsEnabled = false
		}
	}
	if err := p.refresh(index); err != nil {
		return nil, nil, SpawnerSignalNotice{}, err
	}
	n.After = r.controller.State()
	n.PolicyAfter.Enabled = r.eventsEnabled
	return frames, notices, n, nil
}
