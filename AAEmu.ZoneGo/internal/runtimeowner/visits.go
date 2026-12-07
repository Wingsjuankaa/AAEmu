package runtimeowner

import (
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
)

// NPCObservation is a transient decision input, not another retained actor
// store. Identity and state come from the same current session/life.
type NPCObservation struct {
	Slot           int
	Ref            entity.GoActorRef
	Observation    entity.GoActorObservationView
	HasObservation bool
}

// ScanNPCObservations advances a fair cursor over EXISTING slots. Empty or
// unobserved slots consume visit budget too. The caller reuses its bounded
// scratch slice; no map sorting, goroutine, timer or per-NPC allocation occurs.
// Results confer neither navigation clearance nor authority to move.
func (o *Owner) ScanNPCObservations(t Ticket, now time.Duration, budget int, dst []NPCObservation) (visited, sampled int, err error) {
	if err = o.check(t, now); err != nil {
		return
	}
	if budget < 1 || budget > len(o.births) || len(dst) < budget {
		return 0, 0, ErrOwner
	}
	for visited < budget {
		slot := o.visitCursor
		o.visitCursor++
		if o.visitCursor == len(o.births) {
			o.visitCursor = 0
		}
		visited++
		ref, live := o.pool.NPCSlotRef(slot)
		if !live {
			continue
		}
		observation, present := o.engine.Observation(ref)
		dst[sampled] = NPCObservation{Slot: slot, Ref: ref, Observation: observation, HasObservation: present}
		sampled++
	}
	// Clear old references in the caller's used batch tail, including when a
	// retirement creates holes. Entries beyond this call's budget are untouched.
	clear(dst[sampled:budget])
	return
}
