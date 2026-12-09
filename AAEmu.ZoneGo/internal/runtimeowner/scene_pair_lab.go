package runtimeowner

import (
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// The World Aim-pair read capability99 already supplies these life/revision/
// digest fields. This value has no shapes, ray, modifiers or gameplay rights.
type ScenePairWitnessLab struct {
	Available                      bool
	Caster, Target                 wire.WorldThreatLife
	CasterRevision, TargetRevision uint64
	PairBaselineDigest             [32]byte
}

// Small value-only binding; no actor pointers, retained snapshots or new store.
// Private fields prevent manufacturing a local generation/session from ObjID.
type ScenePairBindingLab struct {
	ticket         Ticket
	caster, target entity.GoActorRef
	witness        ScenePairWitnessLab
}

type ScenePairSnapshotLab struct {
	Caster, Target                       entity.GoActorRef
	CasterObservation, TargetObservation entity.GoActorObservationView
	Witness                              ScenePairWitnessLab
}

func (b ScenePairBindingLab) Witness() ScenePairWitnessLab { return b.witness }

// CaptureScenePairLab resolves full local lives and the latest ACCEPTED H4 on
// this single owner loop. It does not prove World stayed unchanged after capture,
// ACK/World confirmation, perceptual eligibility, Aim shapes or physics coverage.
// It does not mutate clock, action sequence, target metadata or either actor.
func (o *Owner) CaptureScenePairLab(t Ticket, caster, target entity.GoActorRef) (ScenePairBindingLab, error) {
	if o == nil || o.closed || t != o.ticket || len(o.sceneSlots) == 0 || !o.boot.Complete() ||
		caster.Kind != wire.GoActorNPC || target.Kind != wire.GoActorCharacter || caster.ID == target.ID {
		return ScenePairBindingLab{}, fmt.Errorf("%w: current Scene pair scope", ErrOwner)
	}
	a, nr, nd, err := o.sceneBaseline(caster)
	if err != nil {
		return ScenePairBindingLab{}, err
	}
	b, pr, pd, err := o.sceneBaseline(target)
	if err != nil {
		return ScenePairBindingLab{}, err
	}
	w := ScenePairWitnessLab{Available: true, Caster: actorWireLife(a), Target: actorWireLife(b), CasterRevision: nr, TargetRevision: pr, PairBaselineDigest: wire.ScenePairBaselineDigest(nd, pd)}
	return ScenePairBindingLab{ticket: t, caster: caster, target: target, witness: w}, nil
}

// BindScenePairWitnessLab checks a supplied World witness against this owner's
// current canonical lives and H4. Lookup by ID is only the first step: token,
// kind, BEGIN SHA, revisions and ordered pair digest MUST all agree. Local refs
// are then frozen, never synthesized from ID/token or rebound after retirement.
func (o *Owner) BindScenePairWitnessLab(t Ticket, w ScenePairWitnessLab) (ScenePairBindingLab, error) {
	if o == nil || o.closed || t != o.ticket || !w.Available || w.CasterRevision == 0 || w.TargetRevision == 0 || w.PairBaselineDigest == ([32]byte{}) {
		return ScenePairBindingLab{}, fmt.Errorf("%w: unavailable Scene pair witness", ErrOwner)
	}
	a, aok := o.engine.Lookup(w.Caster.ID)
	b, bok := o.engine.Lookup(w.Target.ID)
	if !aok || !bok || actorWireLife(a) != w.Caster || actorWireLife(b) != w.Target {
		return ScenePairBindingLab{}, fmt.Errorf("%w: witness does not identify current lives", ErrOwner)
	}
	pair, err := o.CaptureScenePairLab(t, a.Ref, b.Ref)
	if err != nil {
		return ScenePairBindingLab{}, err
	}
	if pair.witness != w {
		return ScenePairBindingLab{}, fmt.Errorf("%w: witness H4 pair changed", ErrOwner)
	}
	return pair, nil
}

// CurrentScenePairLab invalidates a saved binding on EACH use. Revision advances
// invalidate it even when pose/HP are equal. Returning values cannot change the
// canonical entries. A failed check publishes no partial snapshot.
func (o *Owner) CurrentScenePairLab(t Ticket, pair ScenePairBindingLab) (ScenePairSnapshotLab, error) {
	if pair.ticket != t {
		return ScenePairSnapshotLab{}, ErrStaleTicket
	}
	current, err := o.CaptureScenePairLab(t, pair.caster, pair.target)
	if err != nil {
		return ScenePairSnapshotLab{}, err
	}
	if current.witness != pair.witness {
		return ScenePairSnapshotLab{}, fmt.Errorf("%w: saved Scene pair revision/digest changed", ErrOwner)
	}
	n, nok := o.engine.Observation(pair.caster)
	p, pok := o.engine.Observation(pair.target)
	if !nok || !pok {
		return ScenePairSnapshotLab{}, ErrOwner
	}
	return ScenePairSnapshotLab{Caster: pair.caster, Target: pair.target, CasterObservation: n, TargetObservation: p, Witness: pair.witness}, nil
}
