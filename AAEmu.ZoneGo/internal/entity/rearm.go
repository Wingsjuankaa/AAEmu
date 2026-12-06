package entity

import (
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// SlotSpawn reuses bounded request storage; Slot is never serialized as a native
// member/point/triangle. Generations remain internal occurrence identities.
type SlotSpawn struct {
	Slot  int
	Spawn Spawn
}
type SlotState struct {
	Generation        uint64
	Pending, Retiring bool
	LiveID            uint32
	Leased            bool
}

func (r *Registry) SlotState(slot int) (SlotState, error) {
	if slot < 0 || slot >= len(r.requests) {
		return SlotState{}, wire.ErrBody
	}
	s := SlotState{Generation: r.slotGeneration[slot], Pending: r.slotPending[slot], Retiring: r.slotRetiring[slot], Leased: r.freeIndex[slot] < 0}
	if a := r.ordered[slot]; a != nil {
		s.LiveID = a.snapshot.ID
	}
	return s, nil
}

// Rearm is independent per slot, not a world-population barrier. No prior reply
// may remain pending on a reused slot. This avoids pretending the native wire
// carries a generation nonce. Validate and encode the whole batch before commit.
func (r *Registry) Rearm(batch []SlotSpawn) ([]wire.Frame, error) {
	return r.rearm(batch, nil)
}

// RearmWithContext takes its context by value: mutation by the caller cannot
// change pending ownership. All children share one immutable batch value.
func (r *Registry) RearmWithContext(batch []SlotSpawn, context SpawnContext) ([]wire.Frame, error) {
	return r.rearm(batch, &context)
}

func (r *Registry) rearm(batch []SlotSpawn, context *SpawnContext) ([]wire.Frame, error) {
	if !r.started || r.retired || len(batch) == 0 || len(batch) > len(r.requests) {
		return nil, wire.ErrBody
	}
	if context != nil && context.validate() != nil {
		return nil, wire.ErrBody
	}
	seen := make([]bool, len(r.requests))
	frames := make([]wire.Frame, len(batch))
	for i, b := range batch {
		if b.Slot < 0 || b.Slot >= len(r.requests) || seen[b.Slot] || r.slotPending[b.Slot] || r.ordered[b.Slot] != nil || r.slotGeneration[b.Slot] == math.MaxUint64 {
			return nil, wire.ErrBody
		}
		seen[b.Slot] = true
		if err := r.content.ValidateSpawn(b.Spawn); err != nil {
			return nil, err
		}
		var f wire.Frame
		var err error
		if context == nil {
			f, err = b.Spawn.AmbientFrame()
		} else {
			f, err = b.Spawn.FrameWithContext(*context)
		}
		if err != nil {
			return nil, err
		}
		frames[i] = f
	}
	for i, b := range batch {
		r.leaseSlot(b.Slot)
		r.slotGeneration[b.Slot]++
		r.slotPending[b.Slot] = true
		r.slotRetiring[b.Slot] = false
		r.requests[b.Slot] = b.Spawn
		key := keyOf(b.Spawn)
		r.pending[key] = append(r.pending[key], pendingSpawn{spawn: b.Spawn, body: frames[i].Body, slot: b.Slot, generation: r.slotGeneration[b.Slot], context: context})
		r.pendingCount++
	}
	r.stats.Requested += len(batch)
	return frames, nil
}

// RetireSlots cancels desired lifetime, including unresolved requests. Pending
// records remain until World rejects or creates them; late creations are removed
// immediately by Apply. Other live slots stay untouched. Repeated calls are safe.
func (r *Registry) RetireSlots(slots []int) ([]wire.Frame, error) {
	if !r.started || r.retired || len(slots) == 0 || len(slots) > len(r.requests) {
		return nil, wire.ErrBody
	}
	seen := make([]bool, len(r.requests))
	for _, slot := range slots {
		if slot < 0 || slot >= len(r.requests) || seen[slot] {
			return nil, wire.ErrBody
		}
		seen[slot] = true
	}
	frames := make([]wire.Frame, 0, len(slots))
	for _, slot := range slots {
		r.slotRetiring[slot] = true
		if a := r.ordered[slot]; a != nil {
			frames = append(frames, removeFrame(a.snapshot.ID))
			r.removeActor(a.snapshot.ID)
			r.stats.Removed++
		}
	}
	return frames, nil
}
