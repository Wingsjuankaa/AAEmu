package entity

import (
	"crypto/sha256"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Stored directly in the actor's existing live entry. Revision zero means absent;
// no fallback to the immutable BEGIN body is implied. All fields are values.
type GoActorObservationView struct {
	WorldStateRevision, Sequence uint64
	State                        wire.ActorObservationState
}
type goActorObservationReplay struct {
	Ref GoActorRef
	Ack wire.ActorObservationAck
}

// Observation resolves the complete local life before returning detached data.
// Latest accepted revision does not prove that World has not changed since capture.
func (c *GoWorldThreatFactsCoordinator) Observation(ref GoActorRef) (GoActorObservationView, bool) {
	if !c.live() || c.actors.owner.Profile != wire.GoActorProfileWorldStateV4 {
		return GoActorObservationView{}, false
	}
	a, ok := c.actors.Resolve(ref)
	if !ok || a.Observation.WorldStateRevision == 0 {
		return GoActorObservationView{}, false
	}
	return a.Observation, true
}

func (c *GoWorldThreatFactsCoordinator) ObservationSequence() uint64 {
	if c == nil {
		return 0
	}
	return c.observationSequence
}

func (c *GoWorldThreatFactsCoordinator) ApplyActorObservation(s wire.ActorObservation) (wire.ActorObservationAck, bool, error) {
	var zero wire.ActorObservationAck
	if !c.live() || c.actors.owner.Profile != wire.GoActorProfileWorldStateV4 {
		return zero, false, worldThreatFactsError("observation requires live H4 coordinator")
	}
	canonical, e := wire.EncodeActorObservation(s)
	if e != nil {
		return zero, false, e
	}
	if s.Epoch != c.actors.owner.Epoch || s.ZoneID != c.actors.owner.ZoneID || s.InstanceID != c.actors.owner.InstanceID {
		return zero, false, worldThreatFactsError("observation scope/epoch mismatch")
	}
	a, e := c.resolveLife(s.Actor)
	if e != nil {
		return zero, false, e
	}
	digest := sha256.Sum256(canonical[:])
	if c.observationReplayValid && s.Sequence == c.observationSequence {
		prior := c.observationReplay
		if prior.Ref == a.Ref && prior.Ack.ObservationSHA256 == digest &&
			a.Observation.WorldStateRevision == s.WorldStateRevision && a.Observation.Sequence == s.Sequence {
			return prior.Ack, true, nil
		}
		return zero, false, worldThreatFactsError("observation replay differs")
	}
	if c.observationSequence == wire.GoActorMaxCounter || s.Sequence != c.observationSequence+1 ||
		s.PreviousStateRevision != a.Observation.WorldStateRevision || s.WorldStateRevision <= a.Observation.WorldStateRevision {
		return zero, false, worldThreatFactsError("observation sequence/previous/current revision")
	}
	ack := wire.ActorObservationAck{Epoch: s.Epoch, Sequence: s.Sequence, ZoneID: s.ZoneID, InstanceID: s.InstanceID,
		WorldStateRevision: s.WorldStateRevision, PreviousStateRevision: s.PreviousStateRevision, Actor: s.Actor,
		ObservationSHA256: digest, RuntimeWorldID: s.State.RuntimeWorldID, CoordinateFrame: s.State.CoordinateFrame}
	// Validate the result shape before commit. Nothing has mutated on any error.
	if _, e = wire.EncodeActorObservationAck(ack); e != nil {
		return zero, false, e
	}
	firstObservation := a.Observation.WorldStateRevision == 0
	a.Observation = GoActorObservationView{WorldStateRevision: s.WorldStateRevision, Sequence: s.Sequence, State: s.State}
	c.actors.live[a.Ref.ID] = a
	if firstObservation {
		c.actors.observed++
	}
	c.observationSequence = s.Sequence
	c.observationReplay = goActorObservationReplay{Ref: a.Ref, Ack: ack}
	c.observationReplayValid = true
	return ack, false, nil
}

// ValidateThreatOwner retains the committed-owner/lifetime error checks without
// cloning its rows for an absent event observer. Lookup(owner, owner) validates
// the owner record even when it has no self row (including an empty terminal).
func (c *GoWorldThreatFactsCoordinator) ValidateThreatOwner(owner GoActorRef) error {
	if !c.live() {
		return worldThreatFactsError("closed coordinator")
	}
	live, ok := c.actors.Resolve(owner)
	if !ok || live.Ref.Kind != wire.GoActorNPC {
		return worldThreatFactsError("owner life is not a live NPC")
	}
	key := worldThreatFactsKey(live.Ref)
	_, _, err := c.table.Lookup(key, key)
	return err
}
