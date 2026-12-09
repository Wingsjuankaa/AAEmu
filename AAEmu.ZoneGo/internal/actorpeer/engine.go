// Package actorpeer also exposes the single-owner semantic engine independently of transport.
package actorpeer

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// EngineOptions contains no I/O, goroutine or observer. Its caller hands over
// exclusive pool ownership and serializes all operations in one receive loop.
type EngineOptions struct {
	Request, Ack wire.GoActorHello
	Capacity     int
	NPCPool      *entity.Registry
	NPCSlots     *entity.GoNPCSlotPool
	WorldDirect  *aggro.WorldDirectLimitsLab
	WorldFacts   *aggro.WorldThreatFactsLimitsLab
}

// EngineStep owns its encoded reply. Publish Event only after a successful
// reply write; a transport failure must Close the owner before any observer.
type EngineStep struct {
	Reply      wire.Frame
	HasReply   bool
	WritePhase string
	Event      Event
	HasEvent   bool
}
type Engine struct {
	owner   *entity.GoActorSession
	direct  *entity.GoWorldDirectCoordinator
	facts   *entity.GoWorldThreatFactsCoordinator
	profile wire.GoActorProfile
}

func NewEngine(o EngineOptions) (*Engine, error) {
	// Reuse the exact profile/capacity/limits validation of the existing adapter;
	// constant valid I/O limits supply no transport behavior to this engine.
	check := Options{Hello: o.Request, Capacity: o.Capacity, NPCPool: o.NPCPool, NPCSlots: o.NPCSlots,
		WorldDirect: o.WorldDirect, WorldFacts: o.WorldFacts, HandshakeTimeout: MinTimeout, WriteTimeout: MinTimeout, ReadTimeout: MinTimeout}
	if err := check.validate(); err != nil {
		return nil, err
	}
	var owner *entity.GoActorSession
	var err error
	if o.NPCSlots != nil {
		owner, err = entity.NewGoActorSessionWithNPCSlots(o.Request, o.Ack, o.Capacity, o.NPCSlots)
	} else {
		owner, err = entity.NewGoActorSession(o.Request, o.Ack, o.Capacity, o.NPCPool)
	}
	if err != nil {
		return nil, err
	}
	x := &Engine{owner: owner, profile: o.Request.Profile}
	if o.WorldDirect != nil {
		x.direct, err = entity.NewGoWorldDirectCoordinator(owner, *o.WorldDirect)
	}
	if err == nil && o.WorldFacts != nil {
		x.facts, err = entity.NewGoWorldThreatFactsCoordinator(owner, *o.WorldFacts)
	}
	if err != nil {
		x.Close()
		return nil, err
	}
	return x, nil
}
func (x *Engine) Summary() entity.GoActorSessionSummary {
	if x == nil {
		return entity.GoActorSessionSummary{Closed: true}
	}
	return x.owner.Summary()
}
func (x *Engine) Lookup(id uint32) (entity.GoActorView, bool) {
	if x == nil {
		return entity.GoActorView{}, false
	}
	return x.owner.Lookup(id)
}

func (x *Engine) ThreatState(owner entity.GoActorRef) (aggro.WorldThreatFactsOwnerStateLab, error) {
	if x == nil || x.facts == nil {
		return aggro.WorldThreatFactsOwnerStateLab{}, aggro.ErrWorldThreatFactsLab
	}
	return x.facts.ThreatState(owner)
}

func (x *Engine) SingleDamageScenePlayerLab(npc entity.GoActorRef) (entity.GoActorRef, entity.GoActorObservationView, bool) {
	if x == nil || x.facts == nil {
		return entity.GoActorRef{}, entity.GoActorObservationView{}, false
	}
	return x.facts.SingleDamageScenePlayerLab(npc)
}

func (x *Engine) QualifiedDamageScenePlayerLab(npc, head entity.GoActorRef) (entity.GoActorRef, entity.GoActorObservationView, bool) {
	if x == nil || x.facts == nil {
		return entity.GoActorRef{}, entity.GoActorObservationView{}, false
	}
	return x.facts.QualifiedDamageScenePlayerLab(npc, head)
}

func (x *Engine) OnlyObservedScenePlayerLab() (entity.GoActorRef, entity.GoActorObservationView, bool) {
	if x == nil {
		return entity.GoActorRef{}, entity.GoActorObservationView{}, false
	}
	return x.owner.OnlyObservedScenePlayerLab()
}

func (x *Engine) NearestObservedScenePlayerLab(position [3]float32, parameters entity.ScenePerceptionParametersLab) (entity.GoActorRef, entity.GoActorObservationView, bool, error) {
	if x == nil {
		return entity.GoActorRef{}, entity.GoActorObservationView{}, false, nil
	}
	return x.owner.NearestObservedScenePlayerLab(position, parameters)
}
func (x *Engine) Close() {
	if x != nil {
		x.owner.Close()
	}
}
func (x *Engine) StateEvent(kind string) Event {
	e := Event{Kind: kind, Summary: x.Summary()}
	if x != nil && x.direct != nil {
		e.Threat = x.direct.Summary()
	}
	if x != nil && x.facts != nil {
		e.WorldFacts = x.facts.Summary()
		e.ObservationSequence = x.facts.ObservationSequence()
	}
	return e
}

// Apply commits/encodes one frame, and fails closed on any semantic error.
// It retains no input frame or mutable transport buffer. A nil diagnostic path
// still validates committed owner/observation invariants without table cloning.
func (x *Engine) Apply(frame wire.Frame, diagnostics bool) (step EngineStep, err error) {
	if x == nil || x.Summary().Closed {
		return step, ErrProtocol
	}
	defer func() {
		if err != nil {
			x.Close()
			step = EngineStep{}
		}
	}()
	owner, direct, facts := x.owner, x.direct, x.facts
	var e error
	if frame.Opcode == wire.WorldDirectCommandOpcode {
		if direct == nil {
			return step, fmt.Errorf("%w: World Direct not negotiated", ErrProtocol)
		}
		command, decodeErr := wire.DecodeWorldDirectCommand(frame.Body)
		if decodeErr != nil {
			return step, decodeErr
		}
		result, replayed, applyErr := direct.ApplyDirect(command)
		if applyErr != nil {
			return step, applyErr
		}
		encoded, encodeErr := wire.EncodeWorldDirectResult(result)
		if encodeErr != nil {
			return step, encodeErr
		}
		step.Reply, step.HasReply, step.WritePhase = wire.Frame{Opcode: wire.WorldDirectResultOpcode, Body: encoded[:]}, true, "Direct result"
		if diagnostics {
			actor, present := owner.Lookup(command.Owner.ID)
			step.Event, step.HasEvent = Event{Kind: EventWorldDirect, Summary: owner.Summary(), Actor: actor, HasActor: present,
				WorldDirect: result, HasWorldDirect: true, WorldDirectReplayed: replayed, Threat: direct.Summary()}, true
		}
		return step, nil
	}
	if frame.Opcode == wire.ActorObservationOpcode {
		if facts == nil || !x.profile.SupportsWorldState() {
			return step, fmt.Errorf("%w: actor observations not negotiated", ErrProtocol)
		}
		snapshot, decodeErr := wire.DecodeActorObservation(frame.Body)
		if decodeErr != nil {
			return step, decodeErr
		}
		result, replayed, applyErr := facts.ApplyActorObservation(snapshot)
		if applyErr != nil {
			return step, applyErr
		}
		encoded, encodeErr := wire.EncodeActorObservationAck(result)
		if encodeErr != nil {
			return step, encodeErr
		}
		step.Reply, step.HasReply, step.WritePhase = wire.Frame{Opcode: wire.ActorObservationAckOpcode, Body: encoded[:]}, true, "observation ACK"
		actor, present := owner.Lookup(snapshot.Actor.ID)
		if !present {
			return step, fmt.Errorf("%w: committed observation lost actor", ErrProtocol)
		}
		stored, valid := facts.Observation(actor.Ref)
		if !valid {
			return step, fmt.Errorf("%w: committed observation absent", ErrProtocol)
		}
		if diagnostics {
			step.Event, step.HasEvent = Event{Kind: EventActorObservation, Summary: owner.Summary(), Actor: actor, HasActor: true,
				ObservationAck: result, HasObservation: true, ObservationReplayed: replayed, Observation: stored,
				ObservationSequence: facts.ObservationSequence(), WorldFacts: facts.Summary()}, true
		}
		return step, nil
	}
	if frame.Opcode == wire.WorldThreatFactsSnapshotOpcode {
		if facts == nil {
			return step, fmt.Errorf("%w: World facts not negotiated", ErrProtocol)
		}
		snapshot, decodeErr := wire.DecodeWorldThreatSnapshot(frame.Body)
		if decodeErr != nil {
			return step, decodeErr
		}
		result, replayed, applyErr := facts.ApplyWorldSnapshot(snapshot)
		if applyErr != nil {
			return step, applyErr
		}
		encoded, encodeErr := wire.EncodeWorldThreatAck(result)
		if encodeErr != nil {
			return step, encodeErr
		}
		step.Reply, step.HasReply, step.WritePhase = wire.Frame{Opcode: wire.WorldThreatFactsAckOpcode, Body: encoded[:]}, true, "facts ACK"
		actor, present := owner.Lookup(snapshot.Owner.ID)
		if !present {
			return step, fmt.Errorf("%w: committed facts lost actor", ErrProtocol)
		}
		if diagnostics {
			stored, snapshotErr := facts.ThreatSnapshot(actor.Ref)
			if snapshotErr != nil {
				return step, snapshotErr
			}
			step.Event, step.HasEvent = Event{Kind: EventWorldThreatFacts, Summary: owner.Summary(), Actor: actor, HasActor: true,
				WorldFactsAck: result, HasWorldFacts: true, WorldFactsReplayed: replayed, WorldFacts: facts.Summary(), WorldThreatOwner: stored}, true
		} else if e = facts.ValidateThreatOwner(actor.Ref); e != nil {
			return step, e
		}
		return step, nil
	}
	var receipt wire.GoActorReceipt
	var has bool
	var id uint32
	kind := EventContext
	switch frame.Opcode {
	case wire.GoActorContextOpcode:
		c, decodeErr := wire.DecodeGoActorContext(frame.Body)
		if decodeErr != nil {
			return step, decodeErr
		}
		id = c.ID
		if facts != nil {
			receipt, has, e = facts.ApplyContext(c)
		} else if direct == nil {
			receipt, has, e = owner.ApplyContext(c)
		} else {
			receipt, has, e = direct.ApplyContext(c)
		}
	case 7, 2:
		kind = EventSnapshot
		if facts != nil {
			receipt, e = facts.ApplySnapshot(frame)
		} else if direct == nil {
			receipt, e = owner.ApplySnapshot(frame)
		} else {
			receipt, e = direct.ApplySnapshot(frame)
		}
		has, id = e == nil, receipt.ID
	default:
		return step, fmt.Errorf("%w: opcode %#x", ErrProtocol, frame.Opcode)
	}
	if e != nil {
		return step, e
	}
	if has {
		encoded, encodeErr := wire.EncodeGoActorReceipt(receipt)
		if encodeErr != nil {
			return step, encodeErr
		}
		step.Reply, step.HasReply, step.WritePhase = wire.Frame{Opcode: wire.GoActorReceiptOpcode, Body: encoded[:]}, true, "receipt"
	}
	if diagnostics {
		actor, present := owner.Lookup(id)
		event := Event{Kind: kind, Summary: owner.Summary(), Actor: actor, HasActor: present, Receipt: receipt, HasReceipt: has}
		if direct != nil {
			event.Threat = direct.Summary()
		}
		if facts != nil {
			event.WorldFacts = facts.Summary()
		}
		step.Event, step.HasEvent = event, true
	}
	return step, nil
}

func (x *Engine) PendingContext(id uint32) (wire.GoActorContext, bool) {
	if x == nil {
		return wire.GoActorContext{}, false
	}
	return x.owner.PendingGoActorContext(id)
}

func (s EngineStep) ReplyID() uint32 {
	if !s.HasReply || s.Reply.Opcode != wire.GoActorReceiptOpcode {
		return 0
	}
	r, e := wire.DecodeGoActorReceipt(s.Reply.Body)
	if e != nil {
		return 0
	}
	return r.ID
}

// Observation resolves the same full local life in the existing state owner.
func (x *Engine) Observation(ref entity.GoActorRef) (entity.GoActorObservationView, bool) {
	if x == nil || x.facts == nil {
		return entity.GoActorObservationView{}, false
	}
	return x.facts.Observation(ref)
}
