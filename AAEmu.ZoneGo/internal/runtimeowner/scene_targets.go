package runtimeowner

import (
	"fmt"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func (o *Owner) SingleDamageScenePlayerLab(npc entity.GoActorRef) (entity.GoActorRef, entity.GoActorObservationView, bool) {
	if o == nil || o.closed || len(o.sceneSlots) == 0 {
		return entity.GoActorRef{}, entity.GoActorObservationView{}, false
	}
	return o.engine.SingleDamageScenePlayerLab(npc)
}

func (o *Owner) QualifiedDamageScenePlayerLab(npc, head entity.GoActorRef) (entity.GoActorRef, entity.GoActorObservationView, bool) {
	if o == nil || o.closed || len(o.sceneSlots) == 0 {
		return entity.GoActorRef{}, entity.GoActorObservationView{}, false
	}
	return o.engine.QualifiedDamageScenePlayerLab(npc, head)
}

func (o *Owner) OnlyObservedScenePlayerLab() (entity.GoActorRef, entity.GoActorObservationView, bool) {
	if o == nil || o.closed || len(o.sceneSlots) == 0 {
		return entity.GoActorRef{}, entity.GoActorObservationView{}, false
	}
	return o.engine.OnlyObservedScenePlayerLab()
}

func (o *Owner) NearestObservedScenePlayerLab(position [3]float32, parameters entity.ScenePerceptionParametersLab) (entity.GoActorRef, entity.GoActorObservationView, bool, error) {
	if o == nil || o.closed || len(o.sceneSlots) == 0 {
		return entity.GoActorRef{}, entity.GoActorObservationView{}, false, nil
	}
	return o.engine.NearestObservedScenePlayerLab(position, parameters)
}

func (o *Owner) SceneThreatState(ref entity.GoActorRef) (aggro.WorldThreatFactsOwnerStateLab, error) {
	if o == nil || o.closed || len(o.sceneSlots) == 0 {
		return aggro.WorldThreatFactsOwnerStateLab{}, ErrOwner
	}
	return o.engine.ThreatState(ref)
}

func (o *Owner) SceneObservation(ref entity.GoActorRef) (entity.GoActorObservationView, bool) {
	if o == nil || o.closed {
		return entity.GoActorObservationView{}, false
	}
	return o.engine.Observation(ref)
}

func actorWireLife(a entity.GoActorView) wire.WorldThreatLife {
	return wire.WorldThreatLife{Token: a.Context.Token, ID: a.Ref.ID, Kind: a.Ref.Kind, SnapshotSHA256: a.Context.SnapshotSHA256}
}

func (o *Owner) sceneBaseline(ref entity.GoActorRef) (entity.GoActorView, uint64, [32]byte, error) {
	a, ok := o.engine.Lookup(ref.ID)
	if !ok || a.Ref != ref {
		return a, 0, [32]byte{}, fmt.Errorf("%w: scene exact current life", ErrOwner)
	}
	obs, ok := o.engine.Observation(ref)
	if !ok {
		return a, 0, [32]byte{}, fmt.Errorf("%w: scene observation absent", ErrOwner)
	}
	digest, err := wire.SceneActorBaselineDigest(o.ticket.ActorEpoch, o.ticket.ZoneID, o.ticket.ActorInstanceID, actorWireLife(a), obs.WorldStateRevision, obs.State)
	return a, obs.WorldStateRevision, digest, err
}

// RequestSceneTarget submits a proposal only. World must validate its current
// canonical Units, relation/visibility/cohort policy and mutate the original NPC.
func (o *Owner) RequestSceneTarget(t Ticket, npc, target entity.GoActorRef, now time.Duration) (wire.Frame, error) {
	return o.requestScenePairAction(t, npc, target, wire.SceneActionSetTarget, 0, now)
}
func (o *Owner) RequestSceneBasicSkill(t Ticket, npc, target entity.GoActorRef, skill uint32, now time.Duration) (wire.Frame, error) {
	return o.requestScenePairAction(t, npc, target, wire.SceneActionUseBasicSkill, skill, now)
}
func (o *Owner) requestScenePairAction(t Ticket, npc, target entity.GoActorRef, kind wire.ZoneActionKind, skill uint32, now time.Duration) (wire.Frame, error) {
	if err := o.actionReady(t, now); err != nil {
		return wire.Frame{}, err
	}
	if len(o.sceneSlots) == 0 || npc.Kind != wire.GoActorNPC || target.Kind != wire.GoActorCharacter || target.ID == npc.ID {
		return wire.Frame{}, ErrOwner
	}
	pair, err := o.CaptureScenePairLab(t, npc, target)
	if err != nil {
		return wire.Frame{}, err
	}
	witness := pair.Witness()
	// The event loop samples H3 and both H4 baselines without an intervening
	// input. Freeze H3 into the request hash as well; ACK metadata cannot repair
	// a decision made from an older credit table.
	var threatRevision uint64
	if facts, factsErr := o.engine.ThreatState(npc); factsErr == nil {
		if facts.OwnerDead || facts.OperationallyPruned || facts.WorldRevision == 0 {
			return wire.Frame{}, fmt.Errorf("%w: scene threat facts unavailable", ErrOwner)
		}
		threatRevision = facts.WorldRevision
	}
	if kind == wire.SceneActionUseBasicSkill {
		current, ok := o.SceneTarget(npc)
		if !ok || current != target {
			return wire.Frame{}, fmt.Errorf("%w: exact acknowledged scene target required", ErrOwner)
		}
	}
	r := wire.ZoneActionRequest{Ticket: t.actionTicket(), Sequence: o.actionSequence + 1, Kind: kind, Life: witness.Caster, BaselineRevision: witness.CasterRevision,
		BaselineDigest: witness.PairBaselineDigest, Target: wire.SceneActionTarget{Token: witness.Target.Token, ID: target.ID, Kind: target.Kind, ObservationRevision: witness.TargetRevision, SkillID: skill, ThreatRevision: threatRevision}}
	return o.freezeAction(r, target, now)
}

// SceneTarget is bounded NPC-slot metadata of a World receipt. It may name a
// retired counterpart so an exact Clear can be requested. It grants no attack
// and never replaces current-life resolution before a new proposal.
func (o *Owner) SceneTarget(npc entity.GoActorRef) (entity.GoActorRef, bool) {
	if o == nil || o.closed || len(o.sceneSlots) == 0 {
		return entity.GoActorRef{}, false
	}
	slot, ok := o.pool.NPCSlotForRef(npc)
	if !ok {
		return entity.GoActorRef{}, false
	}
	v := o.sceneSlots[slot]
	return v.target, v.ref == npc && v.target != (entity.GoActorRef{})
}

func (o *Owner) RequestSceneClearTarget(t Ticket, npc, expectedTarget entity.GoActorRef, now time.Duration) (wire.Frame, error) {
	if err := o.actionReady(t, now); err != nil {
		return wire.Frame{}, err
	}
	target, ok := o.SceneTarget(npc)
	if !ok || target != expectedTarget {
		return wire.Frame{}, fmt.Errorf("%w: exact prior scene target required", ErrOwner)
	}
	a, rev, digest, err := o.sceneBaseline(npc)
	if err != nil {
		return wire.Frame{}, err
	}
	r := wire.ZoneActionRequest{Ticket: t.actionTicket(), Sequence: o.actionSequence + 1, Kind: wire.SceneActionClearTarget, Life: actorWireLife(a), BaselineRevision: rev, BaselineDigest: digest,
		Target: wire.SceneActionTarget{Token: target.WorldToken, ID: target.ID, Kind: target.Kind}}
	return o.freezeAction(r, target, now)
}

func (o *Owner) recordSceneTargetAck(p pendingAction, a wire.ZoneActionAck) {
	if len(o.sceneSlots) == 0 || (a.Status != wire.ZoneActionApplied && a.Status != wire.ZoneActionNoChange) {
		return
	}
	npc, ok := o.engine.Lookup(a.Life.ID)
	if !ok || actorWireLife(npc) != a.Life {
		return
	} // An old receipt cannot retarget another NPC life.
	slot, ok := o.pool.NPCSlotForRef(npc.Ref)
	if !ok {
		return
	}
	v := o.sceneSlots[slot]
	if v.ref != npc.Ref {
		v = sceneNPCSlot{ref: npc.Ref}
	}
	switch a.Kind {
	case wire.SceneActionSetTarget:
		v.target = p.targetRef
	case wire.SceneActionClearTarget:
		if v.target == p.targetRef {
			v.target = entity.GoActorRef{}
		}
	default:
		return
	}
	o.sceneSlots[slot] = v
}
