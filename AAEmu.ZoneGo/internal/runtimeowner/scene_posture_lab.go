package runtimeowner

import (
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Proposal only. Full-life, current observation and single-pending-action
// fencing use the same owner path as other Scene intents. No raw ZW send.
func (o *Owner) RequestSceneDefaultPostureLab(t Ticket, npc entity.GoActorRef, enabled bool, now time.Duration) (wire.Frame, error) {
	if err := o.actionReady(t, now); err != nil {
		return wire.Frame{}, err
	}
	if len(o.sceneSlots) == 0 || npc.Kind != wire.GoActorNPC {
		return wire.Frame{}, ErrOwner
	}
	a, revision, digest, err := o.sceneBaseline(npc)
	if err != nil {
		return wire.Frame{}, err
	}
	r := wire.ZoneActionRequest{Ticket: t.actionTicket(), Sequence: o.actionSequence + 1,
		Kind: wire.SceneActionDefaultPosture, Life: actorWireLife(a), BaselineRevision: revision,
		BaselineDigest: digest, DefaultPostureEnabled: enabled}
	return o.freezeAction(r, entity.GoActorRef{}, now)
}
