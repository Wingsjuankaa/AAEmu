package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"

// GoNPCSlotPool is an explicit H4 admission policy for a closed cohort of
// catalog-validated spawn descriptors. World creates NPCs and supplies each
// new life through BEGIN plus its complete WZ2 body. A slot becomes reusable
// only after tagged RETIRE. This pool emits no native spawn/removal frames and
// retains no NPC snapshot, equipment, Unit, World callback or spawn timer.
// The same actor receive loop owns it exclusively after constructor handoff.
type GoNPCSlotPool struct {
	content         *Content
	requests        []Spawn
	byKey           map[spawnKey][]int
	states          []goNPCSlotState
	context         SpawnContext
	owner           *GoActorSession
	live            int
	claimed, closed bool
}

type goNPCSlotState struct {
	id         uint32
	generation uint64 // Unique in this exact owning GoActorSession.
}

type GoNPCSlotSummary struct {
	Slots, Live int
	Closed      bool
}

func NewGoNPCSlotPool(content *Content, requests []Spawn, context SpawnContext) (*GoNPCSlotPool, error) {
	if content == nil || len(requests) < 1 || len(requests) > MaxLabActors || context.validate() != nil {
		return nil, wire.ErrBody
	}
	for _, request := range requests {
		if err := content.ValidateSpawn(request); err != nil {
			return nil, err
		}
	}
	p := &GoNPCSlotPool{content: content, requests: append([]Spawn(nil), requests...), byKey: make(map[spawnKey][]int),
		states: make([]goNPCSlotState, len(requests)), context: context}
	for slot, request := range p.requests {
		p.byKey[keyOf(request)] = append(p.byKey[keyOf(request)], slot)
	}
	return p, nil
}

func (p *GoNPCSlotPool) Summary() GoNPCSlotSummary {
	if p == nil {
		return GoNPCSlotSummary{Closed: true}
	}
	return GoNPCSlotSummary{Slots: len(p.states), Live: p.live, Closed: p.closed}
}

func (p *GoNPCSlotPool) preflight(s *GoActorSession, n NPC) (int, error) {
	if p == nil || p.closed || p.owner != s || !p.claimed {
		return -1, goSessionBad("NPC slot pool ownership")
	}
	key := spawnKey{n.SpawnerID, n.Member, n.Part, n.Table}
	for _, slot := range p.byKey[key] {
		request := p.requests[slot]
		if p.states[slot].id == 0 && n.TemplateID == request.TemplateID &&
			n.GroupType == request.GroupType && n.GroupID == request.GroupID && n.GroupMember == request.GroupMember && p.context.matches(n) {
			return slot, nil
		}
	}
	return -1, goSessionBad("NPC snapshot has no free authorized reusable slot")
}

func (p *GoNPCSlotPool) matches(s *GoActorSession, slot int, ref GoActorRef) bool {
	return p != nil && !p.closed && p.owner == s && slot >= 0 && slot < len(p.states) &&
		ref.LocalSession == s.localSession && ref.Kind == wire.GoActorNPC &&
		p.states[slot] == (goNPCSlotState{id: ref.ID, generation: ref.Generation})
}

func (p *GoNPCSlotPool) close() {
	clear(p.states)
	p.live = 0
	p.owner = nil
	p.content = nil
	p.closed = true
}

// NewGoActorSessionWithNPCSlots selects the reusable policy explicitly. The
// legacy Registry-backed constructor and H1/H2/H3 behavior are unchanged.
func NewGoActorSessionWithNPCSlots(request, ack wire.GoActorHello, capacity int, pool *GoNPCSlotPool) (*GoActorSession, error) {
	if !request.Profile.SupportsWorldState() || pool == nil || pool.claimed || pool.closed ||
		len(pool.states) == 0 || len(pool.states) > capacity {
		return nil, goSessionBad("fresh H4 reusable NPC slots required")
	}
	s, err := NewGoActorSession(request, ack, capacity, nil)
	if err != nil {
		return nil, err
	}
	s.npcSlots = pool
	pool.owner, pool.claimed = s, true
	return s, nil
}
