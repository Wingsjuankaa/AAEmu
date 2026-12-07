package entity

import (
	"bytes"
	"fmt"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type spawnKey struct {
	id           uint32
	member, part byte   // Native descriptor member index and placement point index.
	table        uint16 // Native triangle index; wire naming retained for compatibility.
}

func keyOf(s Spawn) spawnKey { return spawnKey{s.SpawnerID, s.Member, s.Part, s.Table} }

type pendingSpawn struct {
	spawn      Spawn
	body       []byte
	slot       int
	generation uint64
	context    *SpawnContext // One owned immutable value shared by this announcement batch.
}
type actor struct {
	snapshot                 NPC
	factionType, factionID   int32
	temporaryFaction, flying bool
	slot                     int
	x, y, z                  float32
}
type Summary struct {
	Requested           int    `json:"requested"`
	Created             int    `json:"created"`
	Rejected            int    `json:"rejected"`
	Removed             int    `json:"removed"`
	Live                int    `json:"live"`
	Pending             int    `json:"pending"`
	LastID              uint32 `json:"last_id"`
	LastTemplate        uint32 `json:"last_template"`
	LastX, LastY, LastZ float32
	MovementSamples     int  `json:"movement_samples"`
	StopSamples         int  `json:"stop_samples"`
	MotionComplete      bool `json:"motion_complete"`
	LateRetired         int  `json:"late_retired"`
}

// Registry is owned exclusively by one session event loop. Shared content has
// no mutable actor references. Native IDs are accepted only from World.
type Registry struct {
	goActorOwner              *GoActorSession // Only the opt-in Go lease profile claims this pool.
	content                   *Content
	requests                  []Spawn
	pending                   map[spawnKey][]pendingSpawn // Native population buckets can contain repeated requests.
	pendingCount              int
	actors                    map[uint32]*actor
	ordered                   []*actor // Stable request order; no map iteration or per-tick sort.
	moveScratch               []wire.UnitMove
	labMotionStep             int
	paths                     []*actorPath
	stats                     Summary
	lastRejected              Spawn
	lastResolvedSlot          int
	lastResolvedGeneration    uint64
	slotGeneration            []uint64
	slotPending, slotRetiring []bool
	retiredIDs                []uint32 // At most one trailing-response identity per slot.
	retiredByID               map[uint32]int
	initialCount              int
	initialContext            *SpawnContext
	freeSlots, freeIndex      []int
	lastRemovedSlot           int
	started, retired          bool
}

const MaxLabActors = 1024

func NewRegistry(content *Content, requests []Spawn) (*Registry, error) {
	return newRegistry(content, requests, nil)
}

// NewRegistryWithContext owns one immutable context for the initial batch. It
// adds no per-actor context allocation; later batches use RearmWithContext.
func NewRegistryWithContext(content *Content, requests []Spawn, context SpawnContext) (*Registry, error) {
	if context.validate() != nil {
		return nil, wire.ErrBody
	}
	return newRegistry(content, requests, &context)
}

func newRegistry(content *Content, requests []Spawn, context *SpawnContext) (*Registry, error) {
	if content == nil || len(requests) < 1 || len(requests) > MaxLabActors {
		return nil, wire.ErrBody
	}
	for _, s := range requests {
		if err := content.ValidateSpawn(s); err != nil {
			return nil, err
		}
	}
	r, _ := NewRegistryPool(content, len(requests))
	copy(r.requests, requests)
	r.initialCount = len(requests)
	r.initialContext = context
	for i := range requests {
		r.slotGeneration[i] = 1
		r.leaseSlot(i)
	}
	r.stats.Requested = len(requests)
	return r, nil
}
func (r *Registry) Summary() Summary {
	s := r.stats
	s.Live = len(r.actors)
	s.Pending = r.pendingCount
	return s
}
func (r *Registry) Start() ([]wire.Frame, error) {
	if r.started {
		return nil, wire.ErrBody
	}
	r.started = true
	frames := make([]wire.Frame, 0, r.initialCount)
	for slot, s := range r.requests[:r.initialCount] {
		var f wire.Frame
		var err error
		if r.initialContext != nil {
			f, err = s.FrameWithContext(*r.initialContext)
		} else {
			f, err = s.AmbientFrame()
		}
		if err != nil {
			return nil, err
		}
		key := keyOf(s)
		r.pending[key] = append(r.pending[key], pendingSpawn{spawn: s, body: f.Body, slot: slot, generation: r.slotGeneration[slot], context: r.initialContext})
		r.slotPending[slot] = true
		r.pendingCount++
		frames = append(frames, f)
	}
	r.initialContext = nil // Pending records retain ownership until resolved.
	return frames, nil
}
func IsEntityOpcode(op uint16) bool {
	switch op {
	case 2, 3, 4, 8, 0x19, 0x36:
		return true
	}
	return false
}
func removeFrame(id uint32) wire.Frame {
	return wire.Frame{Opcode: 3, Body: []byte{byte(id), byte(id >> 8), byte(id >> 16), 0, 0, 0, 0}}
}

func (r *Registry) Apply(frame wire.Frame) ([]wire.Frame, string, error) {
	r.lastRemovedSlot = -1
	d := wire.NewDecoder(frame.Body)
	switch frame.Opcode {
	case 2:
		n, err := DecodeNPC(frame.Body)
		if err != nil {
			return nil, "", err
		}
		key := spawnKey{n.SpawnerID, n.Member, n.Part, n.Table}
		if r.actors[n.ID] != nil {
			return nil, "", fmt.Errorf("%w: unsolicited or duplicate NPC snapshot", wire.ErrBody)
		}
		index := -1
		for i, candidate := range r.pending[key] {
			s := candidate.spawn
			context := SpawnContext{}
			if candidate.context != nil {
				context = *candidate.context
			}
			if n.TemplateID == s.TemplateID && n.GroupType == s.GroupType && n.GroupID == s.GroupID && n.GroupMember == s.GroupMember &&
				context.matches(n) {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, "", fmt.Errorf("%w: unsolicited NPC snapshot or mismatched group", wire.ErrBody)
		}
		request := r.consumePending(key, index)
		r.lastResolvedSlot = request.slot
		r.lastResolvedGeneration = request.generation
		r.stats.Created++
		r.stats.LastID = n.ID
		r.stats.LastTemplate = n.TemplateID
		r.stats.LastX = n.Position.X
		r.stats.LastY = n.Position.Y
		r.stats.LastZ = n.Position.Z
		if r.slotRetiring[request.slot] {
			r.rememberRetired(request.slot, n.ID)
			r.stats.Removed++
			r.stats.LateRetired++
			return []wire.Frame{removeFrame(n.ID)}, "npc_late_snapshot_retired", nil
		}
		a := &actor{snapshot: n, slot: request.slot, x: n.Position.X, y: n.Position.Y, z: n.Position.Z}
		r.forgetRetired(n.ID) // World may recycle its own ID after its hold period.
		r.actors[n.ID] = a
		r.ordered[request.slot] = a
		return nil, "npc_snapshot_created", nil
	case 3:
		sid := d.U32()
		d.U32() // Spawner type is also checked by exact echo comparison below.
		key := spawnKey{sid, d.U8(), d.U8(), d.U16()}
		if d.Err() != nil {
			return nil, "", d.Err()
		}
		for i, request := range r.pending[key] {
			if bytes.Equal(request.body, frame.Body) {
				r.consumePending(key, i)
				r.stats.Rejected++
				r.lastRejected = request.spawn
				r.lastResolvedSlot = request.slot
				r.lastResolvedGeneration = request.generation
				return nil, "npc_spawn_rejected", nil
			}
		}
		return nil, "", fmt.Errorf("%w: unmatched spawn rejection", wire.ErrBody)
	case 8, 4:
		id := d.U24()
		if !d.Done() || id == 0 {
			return nil, "", wire.ErrBody
		}
		if _, exists := r.actors[id]; exists {
			r.lastRemovedSlot = r.actors[id].slot
			r.removeActor(id)
			r.stats.Removed++
			if frame.Opcode == 4 {
				return []wire.Frame{removeFrame(id)}, "npc_despawn_acknowledged", nil
			}
		}
		if frame.Opcode == 4 {
			return nil, "", fmt.Errorf("%w: despawn for unknown NPC", wire.ErrBody)
		}
		// World deliberately clears a stale slot immediately before Create.
		return nil, "npc_slot_removed", nil
	case 0x19:
		id, kind, faction, temp := d.U24(), int32(d.U32()), int32(d.U32()), d.Bool()
		a := r.actors[id]
		if !d.Done() {
			return nil, "", wire.ErrBody
		}
		if a == nil {
			if _, retired := r.retiredByID[id]; retired {
				return nil, "npc_retired_faction_ignored", nil
			}
			return nil, "", wire.ErrBody
		}
		a.factionType = kind
		a.factionID = faction
		a.temporaryFaction = temp
		return nil, "npc_faction_applied", nil
	case 0x36:
		id, flying := d.U24(), d.Bool()
		a := r.actors[id]
		if !d.Done() {
			return nil, "", wire.ErrBody
		}
		if a == nil {
			if _, retired := r.retiredByID[id]; retired {
				return nil, "npc_retired_flying_ignored", nil
			}
			return nil, "", wire.ErrBody
		}
		a.flying = flying
		return nil, "npc_flying_state_applied", nil
	}
	return nil, "", wire.ErrBody
}

// LastRejected returns the exact acknowledged request, without exposing mutable
// registry state. WZNpcSpawnFailed carries no reason code; none is invented here.
func (r *Registry) LastRejected() Spawn { return r.lastRejected }

// LastResolvedSlot is an internal occurrence identity, not a wire spawner index.
// Identical native announcements have no nonce; their indistinguishable replies
// consume occurrences in request order. World IDs remain the live actor identity.
func (r *Registry) LastResolvedSlot() int          { return r.lastResolvedSlot }
func (r *Registry) LastResolvedGeneration() uint64 { return r.lastResolvedGeneration }
func (r *Registry) LastCreatedSpawn() Spawn        { return r.requests[r.lastResolvedSlot] }

func (r *Registry) consumePending(key spawnKey, index int) pendingSpawn {
	bucket := r.pending[key]
	request := bucket[index]
	copy(bucket[index:], bucket[index+1:])
	bucket[len(bucket)-1] = pendingSpawn{}
	bucket = bucket[:len(bucket)-1]
	if len(bucket) == 0 {
		delete(r.pending, key)
	} else {
		r.pending[key] = bucket
	}
	r.pendingCount--
	r.slotPending[request.slot] = false
	return request
}

// RetireLabActors explicitly ends this bounded lifecycle proof. It is not a
// gameplay respawn policy. Frames use the actual seven-byte ZWRemoveNpc body.
func (r *Registry) RetireLabActors() ([]wire.Frame, error) {
	if !r.started || r.retired || len(r.pending) != 0 {
		return nil, wire.ErrBody
	}
	r.retired = true
	ids := make([]uint32, 0, len(r.actors))
	for id := range r.actors {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	frames := make([]wire.Frame, 0, len(ids))
	for _, id := range ids {
		frames = append(frames, removeFrame(id))
		r.removeActor(id)
		r.stats.Removed++
	}
	return frames, nil
}

func (r *Registry) removeActor(id uint32) {
	if a := r.actors[id]; a != nil {
		r.rememberRetired(a.slot, id)
		if len(r.paths) > a.slot {
			r.paths[a.slot] = nil
		}
		r.ordered[a.slot] = nil
		delete(r.actors, id)
	}
}

func (r *Registry) forgetRetired(id uint32) {
	if slot, exists := r.retiredByID[id]; exists {
		r.retiredIDs[slot] = 0
		delete(r.retiredByID, id)
	}
}

func (r *Registry) rememberRetired(slot int, id uint32) {
	r.forgetRetired(r.retiredIDs[slot])
	r.forgetRetired(id)
	r.retiredIDs[slot] = id
	r.retiredByID[id] = slot
}
