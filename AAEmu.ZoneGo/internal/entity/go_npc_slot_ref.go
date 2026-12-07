package entity

// NPCSlotRef reads the CURRENT life from the existing owning session. The slot
// index orders bounded visits; it never becomes an actor identity. No second
// live collection, pose or NPC snapshot is retained by the visitor.
// The caller must use the same semantic loop as context/snapshot/retirement.
func (p *GoNPCSlotPool) NPCSlotRef(slot int) (GoActorRef, bool) {
	if p == nil || p.closed || !p.claimed || p.owner == nil || p.owner.closed ||
		slot < 0 || slot >= len(p.states) || p.states[slot].id == 0 {
		return GoActorRef{}, false
	}
	ref := p.owner.live[p.states[slot].id].Ref
	if !p.matches(p.owner, slot, ref) {
		return GoActorRef{}, false
	}
	return ref, true
}

// NPCSlotForRef resolves metadata placement through the existing actor entry.
// A slot ordinal is never accepted in place of the complete current life.
func (p *GoNPCSlotPool) NPCSlotForRef(ref GoActorRef) (int, bool) {
	if p == nil || p.closed || p.owner == nil || p.owner.closed {
		return 0, false
	}
	a, ok := p.owner.live[ref.ID]
	if !ok || a.Ref != ref || a.npcSlotPlusOne == 0 {
		return 0, false
	}
	slot := int(a.npcSlotPlusOne) - 1
	if !p.matches(p.owner, slot, ref) {
		return 0, false
	}
	return slot, true
}
