package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"

// SingleDamageScenePlayerLab qualifies the bounded one-source reactive scene.
// With exactly one canonical positive Damage row there is no ranking/tie or
// native factor inference. This is a proposal, never a mutation permission:
// World must revalidate the exact current row and lives at its target commit.
func (c *GoWorldThreatFactsCoordinator) SingleDamageScenePlayerLab(npc GoActorRef) (GoActorRef, GoActorObservationView, bool) {
	snapshot, err := c.ThreatSnapshot(npc)
	if err != nil || snapshot.OwnerDead || snapshot.OperationallyPruned || len(snapshot.Rows) != 1 {
		return GoActorRef{}, GoActorObservationView{}, false
	}
	row := snapshot.Rows[0]
	if row.Source.Kind != uint8(wire.GoActorCharacter) || row.Damage <= 0 || row.Heal != 0 || row.Direct != 0 {
		return GoActorRef{}, GoActorObservationView{}, false
	}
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
