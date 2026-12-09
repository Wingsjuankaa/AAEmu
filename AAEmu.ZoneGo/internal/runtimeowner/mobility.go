package runtimeowner

import (
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Only SceneV6 allocates these bounded NPC-slot inputs. No Unit, snapshot,
// predicted position or second ID map is retained. The current engine owns life.
type sceneNPCSlot struct {
	ref      entity.GoActorRef
	mobility wire.NPCMobility
	target   entity.GoActorRef // Confirmed private World target receipt, not actor state.
}

func sceneSlots(profile wire.GoActorProfile, count int) []sceneNPCSlot {
	if profile != wire.GoActorProfileWorldSceneV6 {
		return nil
	}
	return make([]sceneNPCSlot, count)
}

func (o *Owner) receiveMobility(frame wire.Frame) (Step, error) {
	if len(o.sceneSlots) == 0 {
		return Step{}, fmt.Errorf("%w: mobility requires SceneV6", ErrOwner)
	}
	m, err := wire.DecodeNPCMobility(frame.Body)
	if err != nil {
		return Step{}, err
	}
	a, ok := o.engine.Lookup(m.Life.ID)
	if !ok || m.Epoch != o.ticket.ActorEpoch || a.Context.Token != m.Life.Token || a.Ref.Kind != m.Life.Kind || a.Context.SnapshotSHA256 != m.Life.SnapshotSHA256 {
		return Step{}, fmt.Errorf("%w: mobility current full life", ErrOwner)
	}
	slot, ok := o.pool.NPCSlotForRef(a.Ref)
	if !ok {
		return Step{}, ErrOwner
	}
	obs, ok := o.engine.Observation(a.Ref)
	if !ok || obs.WorldStateRevision != m.ObservationRevision {
		return Step{}, fmt.Errorf("%w: mobility H4 revision", ErrOwner)
	}
	digest, err := wire.ZoneActionBaselineDigest(o.ticket.ActorEpoch, o.ticket.ZoneID, o.ticket.ActorInstanceID, m.Life, obs.WorldStateRevision, obs.State)
	if err != nil || digest != m.ObservationDigest {
		return Step{}, fmt.Errorf("%w: mobility H4 digest", ErrOwner)
	}
	prior := o.sceneSlots[slot]
	if prior.ref == a.Ref && prior.mobility.ObservationRevision == m.ObservationRevision && prior.mobility != m {
		return Step{}, fmt.Errorf("%w: conflicting mobility replay", ErrOwner)
	}
	if prior.ref != a.Ref {
		prior = sceneNPCSlot{ref: a.Ref}
	}
	prior.mobility = m
	o.sceneSlots[slot] = prior
	// Echo the validated envelope only after the runtime gives THIS life its
	// decision opportunity. World holds its producer FIFO until that echo; any
	// proposal written first is admitted ahead of the next capture. The echo
	// certifies consumption, never movement or permission to bypass commit gates.
	return Step{Kind: "npc_mobility", HasOutbound: true,
		Outbound:            Outbound{Side: SideActor, Frame: frame},
		MobilityObservation: NPCObservation{Slot: slot, Ref: a.Ref, Observation: obs, HasObservation: true}}, nil
}

// Mobility is usable only with the currently accepted H4 revision. World still
// revalidates all mutable getters at commit; these data confer no authority.
func (o *Owner) Mobility(ref entity.GoActorRef) (wire.NPCMobility, bool) {
	if o == nil || o.closed || len(o.sceneSlots) == 0 {
		return wire.NPCMobility{}, false
	}
	slot, ok := o.pool.NPCSlotForRef(ref)
	if !ok {
		return wire.NPCMobility{}, false
	}
	v := o.sceneSlots[slot]
	obs, ok := o.engine.Observation(ref)
	if !ok || v.ref != ref || v.mobility.ObservationRevision != obs.WorldStateRevision {
		return wire.NPCMobility{}, false
	}
	return v.mobility, true
}

func (o *Owner) clearSceneLife(id uint32) {
	if len(o.sceneSlots) == 0 {
		return
	}
	if a, ok := o.engine.Lookup(id); ok {
		if slot, present := o.pool.NPCSlotForRef(a.Ref); present {
			o.sceneSlots[slot] = sceneNPCSlot{}
		}
	}
}
