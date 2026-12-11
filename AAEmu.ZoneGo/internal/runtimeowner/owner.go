// Package runtimeowner joins two provisioned transports under ONE mutable
// H4 actor/bootstrap owner. It has no network, worker.Run, Registry actor store,
// movement, readiness or gameplay callback. Call serially from one event loop.
package runtimeowner

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/actorpeer"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"math"
	"time"
)

var ErrOwner = errors.New("invalid single Zone runtime owner")
var ErrStaleTicket = errors.New("stale Zone runtime owner ticket")

type Side uint8

const (
	SideNormal Side = iota + 1
	SideActor
)

// Ticket is supplied by trusted paired provisioning, not inferred from IP,
// ordinal or equality of native Join and H4 runtime instance numbers.
type Ticket struct {
	ZoneID                                                                                         int32
	NormalInstanceID, ActorInstanceID                                                              uint32
	Generation, ControlSerial, ActorEpoch                                                          uint64
	RuntimeWorldID, TransformInstanceID, SpatialZoneID, WorldSpawnRouteInstanceID, NormalSessionID uint32
}
type Options struct {
	Ticket           Ticket
	Request, Ack     wire.GoActorHello
	Capacity         int
	Content          *entity.Content
	Spawns           []entity.Spawn
	SpawnContext     entity.SpawnContext
	WorldFacts       aggro.WorldThreatFactsLimitsLab
	BirthTimeout     time.Duration
	ActionTimeout    time.Duration
	MaxHeldBytes     int
	Diagnostics      bool
	BirthSamplingLab []BirthSamplingSlotLab
}
type Summary struct {
	Ticket                          Ticket
	Bootstrap                       bootstrap.Summary
	Actors                          entity.GoActorSessionSummary
	Slots, PendingBirths, HeldBytes int
	Closed                          bool
	SamplingCleanupError            bool
}
type Outbound struct {
	Side  Side
	Frame wire.Frame
}

// WorldFactionNotice is raw World-owned traffic, never a life-tagged update.
type WorldFactionNotice struct {
	ID                  uint32
	FirstRaw, SecondRaw int32
	TemporaryRaw        uint8
}
type Step struct {
	LevelPairRead                SceneLevelPairReadLab
	HasLevelPairRead             bool
	AimPairRead                  SceneAimPairReadLab
	HasAimPairRead               bool
	ActionAck                    wire.ZoneActionAck
	HasActionAck, ActionReplayed bool
	// Observer-only request clock, recovered from the existing pending deadline.
	// A replay has no new request clock and must not create another sample.
	ActionRequestedAt time.Duration
	WorldNotice       WorldFactionNotice
	HasWorldNotice    bool
	Outbound          Outbound
	HasOutbound       bool
	Actor             actorpeer.EngineStep
	Bootstrap         bootstrap.Summary
	Kind              string
	CloseBoth         bool
	Birth             BirthCommitReceipt
	HasBirth          bool
	RetiredRef        entity.GoActorRef
	HasRetiredRef     bool
	ActionActorRef    entity.GoActorRef
	// Value-only lifecycle metadata is emitted even with Diagnostics disabled.
	// Scheduling must not depend on an optional observer or rescan a later tick.
	ObservedRef, BirthRef entity.GoActorRef
	// Exact value input for a bounded decision before the mobility fence ACK.
	MobilityObservation NPCObservation
	HasObservation      bool
	RejectedBirthSlot   int
	HasRejectedBirth    bool
}

// BirthCommitReceipt binds local control metadata to the exact matched request.
// It is not another actor snapshot or a new external wire body.
type BirthCommitReceipt struct {
	Slot          int          `json:"slot"`
	Descriptor    entity.Spawn `json:"descriptor"`
	RequestSHA256 [32]byte     `json:"request_sha256"`
}
type birth struct {
	active, normal bool
	id             uint32
	digest, echo   [32]byte
	deadline       time.Duration
	held           []byte // Only unmatched H4-first body, released on match/close.
}
type Owner struct {
	levelSequence       uint64
	levelPending        pendingLevelPairLab
	aimSequence         uint64
	aimPending          pendingAimPairLab
	ticket              Ticket
	boot                *bootstrap.State
	engine              *actorpeer.Engine
	pool                *entity.GoNPCSlotPool
	births              []birth
	sceneSlots          []sceneNPCSlot
	contexts            map[uint32]time.Duration
	timeout, now        time.Duration
	maxHeld, held       int
	diagnostics, closed bool
	actions             bool
	actionTimeout       time.Duration
	actionSequence      uint64
	actionPending       pendingAction
	actionLast          wire.ZoneActionAck
	actionLastValid     bool
	visitCursor         int           // One scalar per owner; slot order is not life identity.
	nextExpiry          time.Duration // Cached lower bound; stale completed deadlines are safe.
	birthSampling       []*birthSamplingSlotLab
	samplingCleanupErr  error
}

func New(o Options) (*Owner, error) {
	t := o.Ticket
	if t.ZoneID <= 0 || t.Generation == 0 || t.Generation > wire.GoActorMaxCounter || t.ControlSerial == 0 || t.ControlSerial > wire.GoActorMaxCounter || t.ActorEpoch == 0 || t.ActorEpoch != o.Ack.Epoch || t.ActorInstanceID == math.MaxUint32 || o.Capacity < 1 || o.Capacity > 10000 || len(o.Spawns) == 0 || len(o.Spawns) > o.Capacity || o.BirthTimeout < time.Millisecond || o.BirthTimeout > time.Hour || o.MaxHeldBytes < 1 || o.MaxHeldBytes > 16<<20 || !o.Request.Profile.SupportsWorldState() || o.Request.ZoneID != t.ZoneID || o.Request.InstanceID != t.ActorInstanceID {
		return nil, ErrOwner
	}
	if o.Request.Profile.SupportsWorldActions() {
		if t.actionTicket().Validate() != nil || o.ActionTimeout < time.Millisecond || o.ActionTimeout > time.Hour {
			return nil, ErrOwner
		}
	} else if o.ActionTimeout != 0 {
		return nil, ErrOwner
	}
	pool, err := entity.NewGoNPCSlotPool(o.Content, o.Spawns, o.SpawnContext)
	if err != nil {
		return nil, err
	}
	engine, err := actorpeer.NewEngine(actorpeer.EngineOptions{Request: o.Request, Ack: o.Ack, Capacity: o.Capacity, NPCSlots: pool, WorldFacts: &o.WorldFacts})
	if err != nil {
		return nil, err
	}
	owner := &Owner{ticket: t, boot: bootstrap.New(), engine: engine, pool: pool, births: make([]birth, len(o.Spawns)), sceneSlots: sceneSlots(o.Request.Profile, len(o.Spawns)), contexts: make(map[uint32]time.Duration), timeout: o.BirthTimeout, maxHeld: o.MaxHeldBytes, diagnostics: o.Diagnostics, actions: o.Request.Profile.SupportsWorldActions(), actionTimeout: o.ActionTimeout}
	if err := owner.prepareBirthSamplingLab(o.BirthSamplingLab); err != nil {
		owner.Close()
		return nil, err
	}
	return owner, nil
}
func (o *Owner) Summary() Summary {
	if o == nil {
		return Summary{Closed: true}
	}
	s := Summary{Ticket: o.ticket, Actors: o.engine.Summary(), Slots: len(o.births), HeldBytes: o.held, Closed: o.closed, SamplingCleanupError: o.samplingCleanupErr != nil}
	if o.boot != nil {
		s.Bootstrap = o.boot.Summary()
	}
	for _, b := range o.births {
		if b.active {
			s.PendingBirths++
		}
	}
	return s
}
func (o *Owner) Lookup(id uint32) (entity.GoActorView, bool) {
	if o == nil {
		return entity.GoActorView{}, false
	}
	return o.engine.Lookup(id)
}
func (o *Owner) Close() {
	if o == nil || o.closed {
		return
	}
	o.closed = true
	for slot := range o.birthSampling {
		if err := o.releaseBirthSampleLab(slot); err != nil {
			o.samplingCleanupErr = err
		}
	}
	clear(o.birthSampling)
	o.birthSampling = nil
	o.actionPending = pendingAction{}
	o.aimPending = pendingAimPairLab{}
	o.levelPending = pendingLevelPairLab{}
	o.actionLast = wire.ZoneActionAck{}
	o.actionLastValid = false
	o.engine.Close()
	clear(o.births)
	clear(o.sceneSlots)
	clear(o.contexts)
	o.nextExpiry = 0
	o.held = 0
	o.boot = nil
}
func (o *Owner) Fail(ticket Ticket, side Side) error {
	if o == nil || ticket != o.ticket {
		return ErrStaleTicket
	}
	if side != SideNormal && side != SideActor {
		return ErrOwner
	}
	o.Close()
	return ErrOwner
}
func (o *Owner) check(t Ticket, now time.Duration) error {
	if o == nil || t != o.ticket {
		return ErrStaleTicket
	}
	if o.closed {
		return ErrOwner
	}
	if now < o.now || now < 0 || now > time.Duration(math.MaxInt64)-o.timeout {
		o.Close()
		return ErrOwner
	}
	o.now = now
	if o.levelPending.active && now >= o.levelPending.deadline {
		o.Close()
		return fmt.Errorf("%w: level read timeout", ErrOwner)
	}
	if o.aimPending.active && now >= o.aimPending.deadline {
		o.Close()
		return fmt.Errorf("%w: Aim read timeout", ErrOwner)
	}
	if o.actionPending.active && now >= o.actionPending.deadline {
		o.Close()
		return fmt.Errorf("%w: action timeout", ErrOwner)
	}
	if o.nextExpiry == 0 || now < o.nextExpiry {
		return nil
	}
	// Completion/removal can leave an obsolete EARLIER cached deadline. Only
	// when that bound is reached do we scan/recompute; the cache can never hide
	// a real earlier deadline. Normal frame/tick checks do not scan every slot.
	next := time.Duration(0)
	remember := func(deadline time.Duration) {
		if next == 0 || deadline < next {
			next = deadline
		}
	}
	for _, b := range o.births {
		if !b.active {
			continue
		}
		if now >= b.deadline {
			o.Close()
			return fmt.Errorf("%w: birth timeout", ErrOwner)
		}
		remember(b.deadline)
	}
	for _, deadline := range o.contexts {
		if now >= deadline {
			o.Close()
			return fmt.Errorf("%w: context timeout", ErrOwner)
		}
		remember(deadline)
	}
	o.nextExpiry = next
	return nil
}
func (o *Owner) rememberExpiry(deadline time.Duration) {
	if o.nextExpiry == 0 || deadline < o.nextExpiry {
		o.nextExpiry = deadline
	}
}
func (o *Owner) Expire(t Ticket, now time.Duration) error { return o.check(t, now) }
func (o *Owner) requestBirth(t Ticket, slot int, now time.Duration) (wire.Frame, error) {
	if err := o.check(t, now); err != nil {
		return wire.Frame{}, err
	}
	if !o.boot.Complete() || slot < 0 || slot >= len(o.births) || o.births[slot].active || !o.pool.NPCSlotAvailable(slot) {
		return wire.Frame{}, ErrOwner
	}
	s, c, _ := o.pool.NPCSlotExpectation(slot)
	frame, err := s.FrameWithContext(c)
	if err != nil {
		return wire.Frame{}, err
	}
	// Identical outstanding descriptors have no request ID on normal WZ2. Do
	// not guess a slot ordinal. They may be requested sequentially after match.
	for i, b := range o.births {
		other, _, _ := o.pool.NPCSlotExpectation(i)
		if sameDescriptor(s, other) {
			if b.active {
				return wire.Frame{}, fmt.Errorf("%w: ambiguous pending descriptor", ErrOwner)
			}
			if i < slot && o.pool.NPCSlotAvailable(i) {
				return wire.Frame{}, fmt.Errorf("%w: first free compatible slot required", ErrOwner)
			}
		}
	}
	o.births[slot] = birth{active: true, deadline: now + o.timeout, echo: sha256.Sum256(frame.Body)}
	o.rememberExpiry(o.births[slot].deadline)
	return frame, nil
}
func (o *Owner) Handle(t Ticket, side Side, frame wire.Frame, now time.Duration) (step Step, err error) {
	if err = o.check(t, now); err != nil {
		step.CloseBoth = o != nil && o.closed
		return
	}
	defer func() {
		if err != nil && err != ErrStaleTicket {
			o.Close()
			step = Step{CloseBoth: true}
		} else if step.Actor.HasReply {
			step.Outbound = Outbound{Side: SideActor, Frame: step.Actor.Reply}
			step.HasOutbound = true
		}
	}()
	if len(frame.Body) > wire.MaxBodyBytes {
		return step, ErrOwner
	}
	if side == SideNormal {
		switch frame.Opcode {
		case 2:
			return o.snapshot(frame, true)
		case 3:
			hash := sha256.Sum256(frame.Body)
			found := -1
			for i, b := range o.births {
				if b.active && b.echo == hash {
					if found >= 0 {
						return step, ErrOwner
					}
					found = i
				}
			}
			if found < 0 || o.births[found].id != 0 {
				return step, ErrOwner
			}
			if err = o.releaseBirthSampleLab(found); err != nil {
				return step, err
			}
			o.release(found)
			step.RejectedBirthSlot, step.HasRejectedBirth = found, true
			step.Kind = "birth_rejected"
			return step, nil
		case 0x19:
			// Original producer: Bc U24 + signed32 + signed32 + bool. The
			// untagged ID cannot authorize a mutation of the current H4 incarnation.
			b := frame.Body
			if len(b) != 12 || b[11] > 1 {
				return step, ErrOwner
			}
			id := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
			if id == 0 {
				return step, ErrOwner
			}
			// Normal and H4 are independent streams: this notice may arrive
			// after RETIRE or after ObjID reuse. Only its shape is validated;
			// observing it neither resolves a life nor updates actor state.
			step.Kind = "world_faction_notice"
			step.HasWorldNotice = true
			step.WorldNotice = WorldFactionNotice{ID: id, FirstRaw: int32(binary.LittleEndian.Uint32(b[3:7])), SecondRaw: int32(binary.LittleEndian.Uint32(b[7:11])), TemporaryRaw: b[11]}
			return step, nil
		case 8:
			if len(frame.Body) != 3 || frame.Body[0]|frame.Body[1]|frame.Body[2] == 0 {
				return step, ErrOwner
			}
			step.Kind = "compatibility_remove_ignored"
			return step, nil
		default:
			if err = o.boot.Apply(frame); err != nil {
				return step, err
			}
			step.Kind = "bootstrap"
			step.Bootstrap = o.boot.Summary()
			return step, nil
		}
	}
	if side != SideActor {
		return step, ErrOwner
	}
	if frame.Opcode == wire.LevelPairResponseOpcodeLab {
		return o.receiveSceneLevelPairLab(frame)
	}
	if frame.Opcode == wire.AimPairResponseOpcodeLab {
		return o.receiveSceneAimPairLab(frame)
	}
	if frame.Opcode == wire.ZoneActionAckOpcode {
		return o.actionAck(frame)
	}
	if frame.Opcode == wire.NPCMobilityOpcode {
		return o.receiveMobility(frame)
	}
	if frame.Opcode == 2 {
		return o.snapshot(frame, false)
	}
	if frame.Opcode == wire.GoActorContextOpcode {
		c, e := wire.DecodeGoActorContext(frame.Body)
		if e != nil {
			return step, e
		}
		if c.Operation == wire.GoActorBegin && c.Kind == wire.GoActorNPC && !o.requestedContext(c) {
			return step, fmt.Errorf("%w: NPC BEGIN has no unmatched birth request", ErrOwner)
		}
		if c.Operation == wire.GoActorRetire {
			o.clearSceneLife(c.ID)
		}
		if c.Operation == wire.GoActorRetire {
			if current, present := o.engine.Lookup(c.ID); present {
				step.RetiredRef, step.HasRetiredRef = current.Ref, true
			}
		}
		step.Actor, err = o.engine.Apply(frame, o.diagnostics)
		if err != nil {
			return step, err
		}
		if c.Operation == wire.GoActorBegin {
			if _, ok := o.contexts[c.ID]; !ok {
				o.contexts[c.ID] = now + o.timeout
				o.rememberExpiry(o.contexts[c.ID])
			}
		}
		if c.Operation == wire.GoActorRetire {
			if step.HasRetiredRef {
				for slot, sample := range o.birthSampling {
					if sample != nil && sample.ref == step.RetiredRef {
						if err = o.releaseBirthSampleLab(slot); err != nil {
							return step, err
						}
					}
				}
			}
			delete(o.contexts, c.ID)
			for i, b := range o.births {
				if b.active && b.id == c.ID {
					if err = o.releaseBirthSampleLab(i); err != nil {
						return step, err
					}
					o.release(i)
				}
			}
		}
		step.Kind = "actor"
		return step, nil
	}
	step.Actor, err = o.engine.Apply(frame, o.diagnostics)
	if err == nil && frame.Opcode == wire.ActorObservationOpcode {
		observation, decodeErr := wire.DecodeActorObservation(frame.Body)
		if decodeErr != nil {
			return step, decodeErr
		}
		current, present := o.engine.Lookup(observation.Actor.ID)
		if !present {
			return step, ErrOwner
		}
		step.ObservedRef, step.HasObservation = current.Ref, true
	}
	if err == nil && frame.Opcode == 7 {
		delete(o.contexts, step.Actor.ReplyID())
	}
	step.Kind = "actor"
	return step, err
}
func (o *Owner) release(i int) { o.held -= len(o.births[i].held); o.births[i] = birth{} }
func (o *Owner) snapshot(frame wire.Frame, normal bool) (step Step, err error) {
	n, err := entity.DecodeNPC(frame.Body)
	if err != nil {
		return step, err
	}
	index := -1
	for i, b := range o.births {
		if b.active && o.pool.NPCSlotMatches(i, n) {
			if index >= 0 {
				return step, fmt.Errorf("%w: ambiguous birth", ErrOwner)
			}
			index = i
		}
	}
	if index < 0 {
		return step, fmt.Errorf("%w: unrequested birth", ErrOwner)
	}
	digest := sha256.Sum256(frame.Body)
	b := &o.births[index]
	for i, other := range o.births {
		if i != index && other.active && other.id == n.ID {
			return step, ErrOwner
		}
	}
	if b.id != 0 && (b.id != n.ID || b.digest != digest) {
		return step, fmt.Errorf("%w: birth identity/digest disagreement", ErrOwner)
	}
	if !normal {
		c, ok := o.engine.PendingContext(n.ID)
		if !ok || c.Kind != wire.GoActorNPC || c.SnapshotSHA256 != digest {
			return step, ErrOwner
		}
	}
	if normal {
		b.id, b.digest, b.normal = n.ID, digest, true
		if b.held == nil {
			step.Kind = "normal_birth_matched"
			return step, nil
		}
		step.Actor, err = o.engine.Apply(wire.Frame{Opcode: 2, Body: b.held}, o.diagnostics)
	} else {
		if !b.normal {
			if b.held != nil {
				if !bytes.Equal(b.held, frame.Body) {
					return step, ErrOwner
				}
				step.Kind = "actor_birth_held"
				return step, nil
			}
			if len(frame.Body) > o.maxHeld-o.held {
				return step, fmt.Errorf("%w: held body budget", ErrOwner)
			}
			b.id, b.digest = n.ID, digest
			b.held = make([]byte, len(frame.Body))
			copy(b.held, frame.Body)
			o.held += len(b.held)
			step.Kind = "actor_birth_held"
			return step, nil
		}
		step.Actor, err = o.engine.Apply(frame, o.diagnostics)
	}
	if err != nil {
		return step, err
	}
	delete(o.contexts, n.ID)
	descriptor, _, present := o.pool.NPCSlotExpectation(index)
	if !present {
		return step, ErrOwner
	}
	step.Birth = BirthCommitReceipt{Slot: index, Descriptor: descriptor, RequestSHA256: b.echo}
	current, present := o.engine.Lookup(n.ID)
	if !present {
		return step, ErrOwner
	}
	step.BirthRef = current.Ref
	if len(o.birthSampling) != 0 && o.birthSampling[index] != nil {
		o.birthSampling[index].ref = current.Ref
	}
	step.HasBirth = true
	o.release(index)
	step.Kind = "birth_committed"
	return step, nil
}

func sameDescriptor(a, b entity.Spawn) bool {
	return a.SpawnerID == b.SpawnerID && a.Member == b.Member && a.Part == b.Part && a.Table == b.Table && a.TemplateID == b.TemplateID && a.GroupType == b.GroupType && a.GroupID == b.GroupID && a.GroupMember == b.GroupMember
}

// A BEGIN has no descriptor body yet. Reserve at most one unidentified NPC
// context per unidentified request; exact known normal IDs/digests are checked
// now, and full descriptor agreement is mandatory before body commit.
func (o *Owner) requestedContext(c wire.GoActorContext) bool {
	if prior, ok := o.engine.PendingContext(c.ID); ok {
		return prior == c
	}
	unknown := 0
	for _, b := range o.births {
		if b.active {
			if b.id == c.ID {
				return b.digest == c.SnapshotSHA256
			}
			if b.id == 0 {
				unknown++
			}
		}
	}
	unbound := 0
	for id := range o.contexts {
		p, ok := o.engine.PendingContext(id)
		if !ok || p.Kind != wire.GoActorNPC {
			continue
		}
		known := false
		for _, b := range o.births {
			if b.active && b.id == id {
				known = true
			}
		}
		if !known {
			unbound++
		}
	}
	return unknown > unbound
}
