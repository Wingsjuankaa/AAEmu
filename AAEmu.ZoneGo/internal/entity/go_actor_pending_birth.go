package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"

// NPCSlotExpectation returns detached values; no second expectation array or
// snapshot model is needed by the single-owner birth correlation adapter.
func (p *GoNPCSlotPool) NPCSlotExpectation(slot int) (Spawn, SpawnContext, bool) {
	if p == nil || p.closed || slot < 0 || slot >= len(p.requests) {
		return Spawn{}, SpawnContext{}, false
	}
	return p.requests[slot], p.context, true
}
func (p *GoNPCSlotPool) NPCSlotAvailable(slot int) bool {
	return p != nil && !p.closed && slot >= 0 && slot < len(p.states) && p.states[slot].id == 0
}
func (p *GoNPCSlotPool) NPCSlotMatches(slot int, n NPC) bool {
	s, c, ok := p.NPCSlotExpectation(slot)
	return ok && n.SpawnerID == s.SpawnerID && n.Member == s.Member && n.Part == s.Part && n.Table == s.Table && n.TemplateID == s.TemplateID && n.GroupType == s.GroupType && n.GroupID == s.GroupID && n.GroupMember == s.GroupMember && c.matches(n)
}

// PendingGoActorContext is value-only and valid solely on the owning loop.
func (s *GoActorSession) PendingGoActorContext(id uint32) (wire.GoActorContext, bool) {
	if s == nil || s.closed {
		return wire.GoActorContext{}, false
	}
	c, ok := s.pending[id]
	return c, ok
}
