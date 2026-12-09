package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Existing scene attention supplies the native head hint; no duplicate actor
// table or maximum-by-ID ranking. Two rows have a one-element native suffix.
// Larger suffix sorting, modifiers, taunts and groups remain separate work.
func qualifiedDamageHeadLab(s aggro.WorldThreatFactsOwnerSnapshotLab, head aggro.WorldThreatFactsLifeKey, expectedWorld, expectedZone uint32) (int, bool) {
	if !s.HasGameEvidence || !s.HasNativeQualification || s.OwnerDead || s.OperationallyPruned || len(s.Rows) < 1 || len(s.Rows) > 2 {
		return -1, false
	}
	if len(s.GameEvidence) != len(s.Rows)*wire.GameAggroEvidenceSlotBytes {
		return -1, false
	}
	var evidence [2]wire.GameAggroRowEvidence
	var projected [2]aggro.SelectionRNELabRow
	initial := 0
	for i, row := range s.Rows {
		if row.Source.Kind != uint8(wire.GoActorCharacter) || row.Damage <= 0 || row.Heal != 0 || row.Direct != 0 {
			return -1, false
		}
		value, err := wire.DecodeGameAggroEvidenceSlot(s.GameEvidence[i*248:(i+1)*248], true)
		if err != nil || !value.NativeIdentityDamage || !value.UnmodifiedDamageHistory {
			return -1, false
		}
		evidence[i] = value
		stored := value.LastNonzero
		if stored.Sequence == 0 {
			stored = value.Creation
		}
		if !stored.HasOwnerPose || !stored.HasSourcePose || stored.OwnerPose.RuntimeWorldID != stored.SourcePose.RuntimeWorldID ||
			stored.OwnerPose.InstanceID != stored.SourcePose.InstanceID || stored.OwnerPose.ZoneID != stored.SourcePose.ZoneID ||
			stored.OwnerPose.InstanceID != expectedWorld || stored.OwnerPose.ZoneID != expectedZone {
			return -1, false
		}
		ratio, err := aggro.SelectionSwitchRatioRNELab(stored.OwnerPose.Position, stored.SourcePose.Position)
		if err != nil {
			return -1, false
		}
		projected[i] = aggro.SelectionRNELabRow{Components: [3]uint32{uint32(row.Damage), 0, 0}, FactorBits: 0x3f800000, SwitchRatioBits: ratio, Priority: 0}
		if i > 0 && value.Creation.Sequence < evidence[initial].Creation.Sequence {
			initial = i
		}
	}
	for i, row := range s.Rows {
		if row.Source == head {
			initial = i
			break
		}
	}
	if len(s.Rows) == 2 {
		other := 1 - initial
		promote, err := aggro.PromoteSelectionHeadRNELab(projected[initial], projected[other])
		if err != nil {
			return -1, false
		}
		if promote {
			initial = other
		}
	}
	return initial, true
}

// Proposal only. The existing World action must bind the facts revision and
// revalidate these lives/history before any retarget capability is activated.
func (c *GoWorldThreatFactsCoordinator) QualifiedDamageScenePlayerLab(npc, currentHead GoActorRef) (GoActorRef, GoActorObservationView, bool) {
	snapshot, err := c.ThreatSnapshot(npc)
	if err != nil {
		return GoActorRef{}, GoActorObservationView{}, false
	}
	observation, known := c.Observation(npc)
	if !known {
		return GoActorRef{}, GoActorObservationView{}, false
	}
	i, ok := qualifiedDamageHeadLab(snapshot, worldThreatFactsKey(currentHead), observation.State.RuntimeWorldID, uint32(npc.ZoneID))
	if !ok {
		return GoActorRef{}, GoActorObservationView{}, false
	}
	row := snapshot.Rows[i]
	actor, ok := c.actors.Lookup(row.Source.ID)
	if !ok || worldThreatFactsKey(actor.Ref) != row.Source {
		return GoActorRef{}, GoActorObservationView{}, false
	}
	obs, ok := c.Observation(actor.Ref)
	blocked := wire.ActorObservationDead | wire.ActorObservationStealth | wire.ActorObservationNoFight | wire.ActorObservationReturning
	if !ok || obs.State.HP <= 0 || obs.State.Flags&wire.ActorObservationVisible == 0 || obs.State.Flags&blocked != 0 {
		return GoActorRef{}, GoActorObservationView{}, false
	}
	return actor.Ref, obs, true
}
