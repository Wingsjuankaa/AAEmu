package entity

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrGoActorSession = errors.New("invalid Go-private actor session")

// A reference identifies a life, not merely a recyclable ObjID. Generations
// are local to this exact session; WorldToken is supplied by the World peer.
type GoActorRef struct {
	Epoch, WorldToken, Generation uint64
	LocalSession                  uint64
	ZoneID                        int32
	InstanceID                    uint32
	ID                            uint32
	Kind                          wire.GoActorKind
}

type GoNPCPresence struct {
	ID, TemplateID uint32
	Name           string
	Position       wire.Position
	Scale          float32
	HP, MP         uint64
}

type GoActorView struct {
	Ref            GoActorRef
	Context        wire.GoActorContext
	Player         wire.UnitStatePlayer
	NPC            GoNPCPresence
	Observation    GoActorObservationView `json:",omitzero"`
	npcSlotPlusOne uint16                 // Private reusable-slot handle; never serialized or used as life identity.
}

type GoActorSessionSummary struct {
	Epoch, LastWorldToken, LastGeneration uint64
	Pending, Players, NPCs                int
	Closed                                bool
	Observed                              int `json:",omitzero"`
}

// GoActorSession is owned by one receive loop after the private Hello ACK.
// It owns the supplied NPC registry exclusively (never shared across sessions).
// Player storage is typed and separate from spawn slots/population counters.
// No damage, aggro table, faction update or raw legacy removal is applied here.
// goActorStateOwner is the single profile-specific owner of attached mutable stores.
// Core.Close revokes it before releasing actor lives.
type goActorStateOwner interface{ closeTable() }

type GoActorSession struct {
	owner                   wire.GoActorHello
	capacity                int
	pool                    *Registry
	npcSlots                *GoNPCSlotPool // Optional H4 policy; never mixed with legacy Registry.
	pending                 map[uint32]wire.GoActorContext
	live                    map[uint32]GoActorView
	lastToken, generation   uint64
	closed                  bool
	players, npcs, observed int // Owned by the receive loop; changed only at commit/purge.
	localSession            uint64
	stateOwner              goActorStateOwner // Claimed only by a negotiated profile coordinator.
}

var goActorSessionSerial atomic.Uint64

func nextGoActorSessionSerial() (uint64, error) {
	for {
		old := goActorSessionSerial.Load()
		if old == wire.GoActorMaxCounter {
			return 0, goSessionBad("local session serial exhausted")
		}
		if goActorSessionSerial.CompareAndSwap(old, old+1) {
			return old + 1, nil
		}
	}
}

func goSessionBad(reason string) error {
	return fmt.Errorf("%w: %w: %s", wire.ErrBody, ErrGoActorSession, reason)
}

func NewGoActorSession(request, ack wire.GoActorHello, capacity int, npcPool *Registry) (*GoActorSession, error) {
	if request.Validate() != nil || request.Kind != 1 || ack.Validate() != nil || ack.Kind != 2 || request.Profile != ack.Profile || request.Features != ack.Features || request.ZoneID != ack.ZoneID || request.InstanceID != ack.InstanceID || capacity < 1 || capacity > 10000 {
		return nil, goSessionBad("Hello ACK/capacity")
	}
	if npcPool != nil && (npcPool.goActorOwner != nil || npcPool.retired || len(npcPool.actors) != 0) {
		return nil, goSessionBad("NPC pool must be fresh and exclusively owned")
	}
	serial, e := nextGoActorSessionSerial()
	if e != nil {
		return nil, e
	}
	s := &GoActorSession{owner: ack, capacity: capacity, pool: npcPool, pending: make(map[uint32]wire.GoActorContext), live: make(map[uint32]GoActorView), localSession: serial}
	if npcPool != nil {
		npcPool.goActorOwner = s
	}
	return s, nil
}

func (s *GoActorSession) Summary() GoActorSessionSummary {
	if s == nil {
		return GoActorSessionSummary{Closed: true}
	}
	return GoActorSessionSummary{Epoch: s.owner.Epoch, LastWorldToken: s.lastToken, LastGeneration: s.generation,
		Pending: len(s.pending), Players: s.players, NPCs: s.npcs, Observed: s.observed, Closed: s.closed}
}
func (s *GoActorSession) Lookup(id uint32) (GoActorView, bool) {
	if s == nil || s.closed {
		return GoActorView{}, false
	}
	a, ok := s.live[id]
	return a, ok
}
func (s *GoActorSession) Resolve(ref GoActorRef) (GoActorView, bool) {
	a, ok := s.Lookup(ref.ID)
	if !ok || a.Ref != ref {
		return GoActorView{}, false
	}
	return a, true
}
func goReceipt(c wire.GoActorContext, status wire.GoActorReceiptStatus) wire.GoActorReceipt {
	return wire.GoActorReceipt{Operation: c.Operation, Epoch: c.Epoch, Token: c.Token, Revision: c.Revision, ID: c.ID, Kind: c.Kind, Status: status, SnapshotSHA256: c.SnapshotSHA256}
}

// Context BEGIN publishes only a pending lease. It deliberately has no success
// receipt until the entire typed snapshot commits. UPDATE/RETIRE are atomic.
// Errors leave all session/pool maps, generations and counters unchanged.
func (s *GoActorSession) ApplyContext(c wire.GoActorContext) (wire.GoActorReceipt, bool, error) {
	if s != nil && s.stateOwner != nil {
		return wire.GoActorReceipt{}, false, goSessionBad("profile coordinator owns mutations")
	}
	return s.applyContext(c)
}

func (s *GoActorSession) applyContext(c wire.GoActorContext) (wire.GoActorReceipt, bool, error) {
	var zero wire.GoActorReceipt
	if s == nil || s.closed || c.Validate() != nil || c.Epoch != s.owner.Epoch {
		return zero, false, goSessionBad("context session/epoch/schema")
	}
	if c.Operation == wire.GoActorBegin {
		if old, ok := s.pending[c.ID]; ok {
			if old == c {
				return zero, false, nil
			}
			return zero, false, goSessionBad("pending ObjID occupied")
		}
		if _, ok := s.live[c.ID]; ok {
			return zero, false, goSessionBad("live ObjID occupied; tagged RETIRE required")
		}
		if s.pool != nil && s.pool.actors[c.ID] != nil {
			return zero, false, goSessionBad("NPC namespace collision")
		}
		if c.Token <= s.lastToken || len(s.pending)+len(s.live) >= s.capacity {
			return zero, false, goSessionBad("token/capacity")
		}
		s.pending[c.ID] = c
		s.lastToken = c.Token
		return zero, false, nil
	}
	if c.Operation == wire.GoActorRetire {
		if p, ok := s.pending[c.ID]; ok {
			if !goSameLife(p, c) || c.Revision <= p.Revision {
				return zero, false, goSessionBad("pending retirement life/revision")
			}
			delete(s.pending, c.ID)
			return goReceipt(c, wire.GoActorAccepted), true, nil
		}
	}
	a, ok := s.live[c.ID]
	if !ok || !goSameLife(a.Context, c) || c.Revision <= a.Context.Revision {
		return zero, false, goSessionBad("live life/revision")
	}
	if c.Operation == wire.GoActorUpdate {
		a.Context = c
		s.live[c.ID] = a
		return goReceipt(c, wire.GoActorAccepted), true, nil
	}
	if c.Operation == wire.GoActorRetire {
		if a.Ref.Kind == wire.GoActorNPC {
			if s.npcSlots != nil {
				slot := int(a.npcSlotPlusOne) - 1
				if !s.npcSlots.matches(s, slot, a.Ref) {
					return zero, false, goSessionBad("NPC reusable slot life mismatch")
				}
				s.npcSlots.states[slot] = goNPCSlotState{}
				s.npcSlots.live--
			} else {
				if s.pool == nil || s.pool.actors[c.ID] == nil {
					return zero, false, goSessionBad("NPC lifetime/pool mismatch")
				}
				s.pool.lastRemovedSlot = s.pool.actors[c.ID].slot
				s.pool.removeActor(c.ID)
				s.pool.stats.Removed++
			}
		}
		delete(s.live, c.ID)
		if a.Ref.Kind == wire.GoActorCharacter {
			s.players--
		} else {
			s.npcs--
		}
		if a.Observation.WorldStateRevision != 0 {
			s.observed--
		}
		return goReceipt(c, wire.GoActorAccepted), true, nil
	}
	return zero, false, goSessionBad("operation")
}
func goSameLife(a, b wire.GoActorContext) bool {
	return a.Epoch == b.Epoch && a.Token == b.Token && a.ID == b.ID && a.Kind == b.Kind && a.SnapshotSHA256 == b.SnapshotSHA256
}

// ApplySnapshot accepts only WZ7 Character or a matched WZ2 NPC spawn. All
// complete-body, lease and capacity checks precede any NPC request consumption.
func (s *GoActorSession) ApplySnapshot(frame wire.Frame) (wire.GoActorReceipt, error) {
	if s != nil && s.stateOwner != nil {
		return wire.GoActorReceipt{}, goSessionBad("profile coordinator owns mutations")
	}
	return s.applySnapshot(frame)
}

func (s *GoActorSession) applySnapshot(frame wire.Frame) (wire.GoActorReceipt, error) {
	var zero wire.GoActorReceipt
	if s == nil || s.closed || (frame.Opcode != 7 && frame.Opcode != 2) {
		return zero, goSessionBad("snapshot session/opcode")
	}
	var player wire.UnitStatePlayer
	var npc NPC
	var id uint32
	kind := wire.GoActorCharacter
	if frame.Opcode == 7 {
		var e error
		player, e = wire.DecodeUnitStatePlayer(frame.Body)
		if e != nil {
			return zero, e
		}
		id = player.ID
	} else {
		var e error
		npc, e = DecodeNPC(frame.Body)
		if e != nil {
			return zero, e
		}
		id = npc.ID
		kind = wire.GoActorNPC
	}
	c, ok := s.pending[id]
	if !ok || id == 0 || c.Kind != kind || c.SnapshotSHA256 != sha256.Sum256(frame.Body) {
		return zero, goSessionBad("snapshot pending lease/kind/ObjID/digest")
	}
	if _, exists := s.live[id]; exists || s.generation == wire.GoActorMaxCounter || len(s.live) >= s.capacity {
		return zero, goSessionBad("snapshot occupancy/generation/capacity")
	}
	if s.pool != nil && s.pool.actors[id] != nil {
		return zero, goSessionBad("snapshot NPC namespace occupied")
	}
	npcSlot := -1
	if kind == wire.GoActorNPC && s.npcSlots != nil {
		var err error
		npcSlot, err = s.npcSlots.preflight(s, npc)
		if err != nil {
			return zero, err
		}
	} else if kind == wire.GoActorNPC {
		if e := s.preflightNPC(npc); e != nil {
			return zero, e
		}
		// The pool is exclusively owned by this same loop. The preflight is
		// the exact current matching predicate, including retiring-slot reject;
		// no callback or mutable external state runs between preflight/commit.
		priorRemoved := s.pool.lastRemovedSlot
		_, event, e := s.pool.Apply(frame)
		if e != nil {
			s.pool.lastRemovedSlot = priorRemoved
			return zero, e
		}
		if event != "npc_snapshot_created" {
			panic("Go actor NPC preflight/commit invariant")
		}
	}
	s.generation++
	a := GoActorView{Ref: GoActorRef{Epoch: s.owner.Epoch, WorldToken: c.Token, Generation: s.generation, LocalSession: s.localSession, ZoneID: s.owner.ZoneID, InstanceID: s.owner.InstanceID, ID: id, Kind: kind}, Context: c}
	if kind == wire.GoActorCharacter {
		a.Player = player
	} else {
		a.NPC = GoNPCPresence{ID: npc.ID, TemplateID: npc.TemplateID, Name: npc.Name, Position: npc.Position, Scale: npc.Scale, HP: npc.HP, MP: npc.MP}
		if npcSlot >= 0 {
			a.npcSlotPlusOne = uint16(npcSlot + 1)
			s.npcSlots.states[npcSlot] = goNPCSlotState{id: id, generation: s.generation}
			s.npcSlots.live++
		}
	}
	s.live[id] = a
	if kind == wire.GoActorCharacter {
		s.players++
	} else {
		s.npcs++
	}
	delete(s.pending, id)
	return goReceipt(c, wire.GoActorAccepted), nil
}

func (s *GoActorSession) preflightNPC(n NPC) error {
	r := s.pool
	if r == nil || !r.started || r.retired || r.actors[n.ID] != nil {
		return goSessionBad("NPC requires active owned spawn pool")
	}
	key := spawnKey{n.SpawnerID, n.Member, n.Part, n.Table}
	for _, p := range r.pending[key] {
		ctx := SpawnContext{}
		if p.context != nil {
			ctx = *p.context
		}
		if n.TemplateID == p.spawn.TemplateID && n.GroupType == p.spawn.GroupType && n.GroupID == p.spawn.GroupID && n.GroupMember == p.spawn.GroupMember && ctx.matches(n) {
			if r.slotRetiring[p.slot] {
				return goSessionBad("NPC slot retiring; private actor admission rejected")
			}
			return nil
		}
	}
	return goSessionBad("NPC snapshot has no matching World spawn request")
}

// Close revokes every local reference and pending context. The supplied pool
// belongs to this ended session and is deliberately not reusable for rejoin.
// No NPC removal frames, gameplay effects or persistence operations are sent.
func (s *GoActorSession) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	if s.stateOwner != nil {
		s.stateOwner.closeTable()
		s.stateOwner = nil
	}
	clear(s.pending)
	clear(s.live)
	s.players, s.npcs, s.observed = 0, 0, 0
	if s.npcSlots != nil {
		s.npcSlots.close()
	}
	if r := s.pool; r != nil {
		r.stats.Removed += len(r.actors)
		clear(r.actors)
		clear(r.pending)
		r.pendingCount = 0
		clear(r.ordered)
		clear(r.paths)
		clear(r.slotPending)
		clear(r.slotRetiring)
		r.retired = true
		r.goActorOwner = nil
	}
}
