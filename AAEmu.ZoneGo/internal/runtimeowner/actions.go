package runtimeowner

import (
	"crypto/sha256"
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"math"
	"time"
)

type pendingAction struct {
	active    bool
	deadline  time.Duration
	request   wire.ZoneActionRequest
	digest    [32]byte
	targetRef entity.GoActorRef
	actorRef  entity.GoActorRef
}

func (t Ticket) actionTicket() wire.ZoneActionTicket {
	return wire.ZoneActionTicket{ZoneID: t.ZoneID, NormalInstanceID: t.NormalInstanceID, ActorInstanceID: t.ActorInstanceID, RuntimeWorldID: t.RuntimeWorldID, TransformInstanceID: t.TransformInstanceID, SpatialZoneID: t.SpatialZoneID, WorldSpawnRouteInstanceID: t.WorldSpawnRouteInstanceID, NormalSessionID: t.NormalSessionID, Generation: t.Generation, ControlSerial: t.ControlSerial, ActorEpoch: t.ActorEpoch}
}

// RequestMove plans from the existing full-life observation. ACK never writes it.
func (o *Owner) RequestMove(t Ticket, ref entity.GoActorRef, move wire.UnitMove, now time.Duration) (wire.Frame, error) {
	return o.requestAction(t, ref, wire.ZoneActionMove, move, 0, now)
}
func (o *Owner) RequestRemove(t Ticket, ref entity.GoActorRef, delayMilliseconds int32, now time.Duration) (wire.Frame, error) {
	return o.requestAction(t, ref, wire.ZoneActionRemove, wire.UnitMove{}, delayMilliseconds, now)
}
func (o *Owner) actionReady(t Ticket, now time.Duration) error {
	if err := o.check(t, now); err != nil {
		return err
	}
	if o.actionSequence == wire.GoActorMaxCounter {
		o.Close()
		return ErrOwner
	}
	if !o.actions || !o.boot.Complete() || o.actionPending.active || now > time.Duration(math.MaxInt64)-o.actionTimeout {
		return ErrOwner
	}
	return nil
}
func (o *Owner) requestAction(t Ticket, ref entity.GoActorRef, kind wire.ZoneActionKind, move wire.UnitMove, delay int32, now time.Duration) (wire.Frame, error) {
	if err := o.actionReady(t, now); err != nil {
		return wire.Frame{}, err
	}
	a, ok := o.engine.Lookup(ref.ID)
	if !ok || a.Ref != ref || ref.Kind != wire.GoActorNPC {
		return wire.Frame{}, fmt.Errorf("%w: exact current action life required", ErrOwner)
	}
	life := wire.WorldThreatLife{Token: a.Context.Token, ID: a.Ref.ID, Kind: a.Ref.Kind, SnapshotSHA256: a.Context.SnapshotSHA256}
	req := wire.ZoneActionRequest{Ticket: t.actionTicket(), Sequence: o.actionSequence + 1, Kind: kind, Life: life, Move: move, RemoveDelayMilliseconds: delay}
	if kind == wire.ZoneActionMove {
		obs, present := o.engine.Observation(ref)
		if !present {
			return wire.Frame{}, fmt.Errorf("%w: action baseline absent", ErrOwner)
		}
		if len(o.sceneSlots) != 0 {
			mobility, present := o.Mobility(ref)
			inBattle := mobility.Flags&wire.NPCMobilityInBattle != 0
			if !present || mobility.Flags&wire.NPCMobilityMovementAllowed == 0 ||
				!wireSceneMoveFlags(move.Flags) || (move.Flags&8 != 0) != inBattle ||
				move.Stance != mobility.Stance || move.Alertness != mobility.Alertness {
				return wire.Frame{}, fmt.Errorf("%w: current scene mobility required", ErrOwner)
			}
		}
		req.BaselineRevision = obs.WorldStateRevision
		var err error
		req.BaselineDigest, err = wire.ZoneActionBaselineDigest(t.ActorEpoch, t.ZoneID, t.ActorInstanceID, life, obs.WorldStateRevision, obs.State)
		if err != nil {
			return wire.Frame{}, err
		}
	}
	return o.freezeAction(req, entity.GoActorRef{}, now)
}

func (o *Owner) freezeAction(req wire.ZoneActionRequest, targetRef entity.GoActorRef, now time.Duration) (wire.Frame, error) {
	actor, present := o.engine.Lookup(req.Life.ID)
	if !present || actorWireLife(actor) != req.Life {
		return wire.Frame{}, fmt.Errorf("%w: frozen action life changed", ErrOwner)
	}
	encode, decode := wire.EncodeZoneActionRequest, wire.DecodeZoneActionRequest
	if len(o.sceneSlots) != 0 {
		encode, decode = wire.EncodeSceneActionRequest, wire.DecodeSceneActionRequest
	}
	encoded, err := encode(req)
	if err != nil {
		return wire.Frame{}, err
	}
	// Freeze exactly the quantized body sent to World, not the unencoded float input.
	req, err = decode(encoded[:])
	if err != nil {
		return wire.Frame{}, err
	}
	o.actionSequence = req.Sequence
	o.actionPending = pendingAction{active: true, deadline: now + o.actionTimeout, request: req, digest: sha256.Sum256(encoded[:]), targetRef: targetRef, actorRef: actor.Ref}
	return wire.Frame{Opcode: wire.ZoneActionRequestOpcode, Body: encoded[:]}, nil
}

func wireSceneMoveFlags(flags uint8) bool {
	return flags == 2 || flags == 4 || flags == 10 || flags == 12
}
func actionAckEqual(a, b wire.ZoneActionAck) bool {
	x, e := wire.EncodeSceneActionAck(a)
	if e != nil {
		return false
	}
	y, e := wire.EncodeSceneActionAck(b)
	return e == nil && x == y
}
func (o *Owner) actionAck(frame wire.Frame) (Step, error) {
	var st Step
	if !o.actions {
		return st, ErrOwner
	}
	decode := wire.DecodeZoneActionAck
	if len(o.sceneSlots) != 0 {
		decode = wire.DecodeSceneActionAck
	}
	ack, err := decode(frame.Body)
	if err != nil {
		return st, err
	}
	if ack.Ticket != o.ticket.actionTicket() {
		return st, fmt.Errorf("%w: action ACK ticket", ErrOwner)
	}
	if o.actionLastValid && actionAckEqual(ack, o.actionLast) {
		return Step{Kind: "action_ack", ActionAck: ack, HasActionAck: true, ActionReplayed: true}, nil
	}
	p := o.actionPending
	r := p.request
	if !p.active || ack.Sequence != r.Sequence || ack.Kind != r.Kind || ack.Life != r.Life || ack.RequestSHA256 != p.digest || ack.BaselineRevision != r.BaselineRevision || ack.BaselineDigest != r.BaselineDigest {
		return st, fmt.Errorf("%w: action ACK does not match pending", ErrOwner)
	}
	if ack.Kind == wire.ZoneActionRemove && r.RemoveDelayMilliseconds > 0 && ack.Status != wire.ZoneActionRejectedBeforeCommit {
		return st, fmt.Errorf("%w: delayed Remove must reject before commit", ErrOwner)
	}
	if ack.Kind == wire.ZoneActionRemove && ack.Status == wire.ZoneActionApplied {
		if current, ok := o.engine.Lookup(r.Life.ID); ok && current.Context.Token == r.Life.Token && current.Context.SnapshotSHA256 == r.Life.SnapshotSHA256 {
			return st, fmt.Errorf("%w: RemoveApplied before RETIRE", ErrOwner)
		}
	}
	// Correlate only with frozen pending; ID may already name a newer life.
	// Never mutate actors/observations/facts or free a slot from an action ACK.
	o.recordSceneTargetAck(p, ack)
	o.actionPending = pendingAction{}
	o.actionLast = ack
	o.actionLastValid = true
	return Step{Kind: "action_ack", ActionAck: ack, HasActionAck: true, ActionActorRef: p.actorRef,
		ActionRequestedAt: p.deadline - o.actionTimeout}, nil
}

// ActionDeadline clamps existing transport waits to the earliest action OR
// read deadline. The optional read does not create another timer or actor store.
func (o *Owner) ActionDeadline() (time.Duration, bool) {
	if o == nil || o.closed {
		return 0, false
	}
	deadline := time.Duration(0)
	if o.actionPending.active {
		deadline = o.actionPending.deadline
	}
	if o.aimPending.active && (deadline == 0 || o.aimPending.deadline < deadline) {
		deadline = o.aimPending.deadline
	}
	if o.levelPending.active && (deadline == 0 || o.levelPending.deadline < deadline) {
		deadline = o.levelPending.deadline
	}
	return deadline, deadline != 0
}
