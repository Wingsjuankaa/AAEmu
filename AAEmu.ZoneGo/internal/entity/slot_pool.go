package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"

// NewRegistryPool starts empty with fixed actor capacity. Units lease a variable
// number of slots, so changing member/group size cannot grow request history.
func NewRegistryPool(content *Content, capacity int) (*Registry, error) {
	if content == nil || capacity < 1 || capacity > MaxLabActors {
		return nil, wire.ErrBody
	}
	r := &Registry{content: content, requests: make([]Spawn, capacity), pending: map[spawnKey][]pendingSpawn{}, actors: map[uint32]*actor{}, ordered: make([]*actor, capacity),
		slotGeneration: make([]uint64, capacity), slotPending: make([]bool, capacity), slotRetiring: make([]bool, capacity), retiredIDs: make([]uint32, capacity), retiredByID: map[uint32]int{},
		freeSlots: make([]int, capacity), freeIndex: make([]int, capacity), lastRemovedSlot: -1}
	for i := 0; i < capacity; i++ {
		r.freeSlots[i] = capacity - 1 - i
		r.freeIndex[capacity-1-i] = i
	}
	return r, nil
}
func (r *Registry) FreeSlotCount() int   { return len(r.freeSlots) }
func (r *Registry) Capacity() int        { return len(r.requests) }
func (r *Registry) LastRemovedSlot() int { return r.lastRemovedSlot }

// AvailableSlots only plans a lease; Rearm commits it after validating the batch.
// One session event loop serializes planning/commit. Leases survive rejection or
// retirement until the entire owning unit explicitly releases its slots.
func (r *Registry) AvailableSlots(count int, dst []int) ([]int, error) {
	if !r.started || r.retired || count < 1 || count > len(r.freeSlots) || cap(dst) < count {
		return nil, wire.ErrBody
	}
	dst = dst[:count]
	for i := range dst {
		dst[i] = r.freeSlots[len(r.freeSlots)-1-i]
	}
	return dst, nil
}
func (r *Registry) leaseSlot(slot int) {
	i := r.freeIndex[slot]
	if i < 0 {
		return
	}
	last := len(r.freeSlots) - 1
	other := r.freeSlots[last]
	r.freeSlots[i] = other
	r.freeIndex[other] = i
	r.freeSlots = r.freeSlots[:last]
	r.freeIndex[slot] = -1
}
func (r *Registry) ReleaseSlots(slots []int) error {
	if !r.started || r.retired || len(slots) == 0 || len(slots) > len(r.requests) {
		return wire.ErrBody
	}
	seen := make([]bool, len(r.requests))
	for _, slot := range slots {
		if slot < 0 || slot >= len(r.requests) || seen[slot] || r.freeIndex[slot] >= 0 || r.slotPending[slot] || r.ordered[slot] != nil {
			return wire.ErrBody
		}
		seen[slot] = true
	}
	for _, slot := range slots {
		r.freeIndex[slot] = len(r.freeSlots)
		r.freeSlots = append(r.freeSlots, slot)
	}
	return nil
}
