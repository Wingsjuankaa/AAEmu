package entity

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrGoWorldDirect = errors.New("invalid life-bound World Direct operation")

type GoWorldDirectSummary struct {
	Actors       GoActorSessionSummary
	Table        aggro.WorldDirectSummaryLab
	LastSequence uint64
	FreshLives   int
	ReplayCached bool
	Closed       bool
}

// One receive loop owns both stores. Claiming the actor core prevents writes
// through its public mutation methods; reads still return detached values.
// This implements the explicit World signed Direct recipe, not native AI,
// damage/healing, target selection or the World credit/event mirror.
type GoWorldDirectCoordinator struct {
	actors       *GoActorSession
	table        *aggro.WorldDirectTableLab
	consumed     map[GoActorRef]uint64
	lastSequence uint64
	lastCommand  wire.WorldDirectCommand
	lastResult   wire.WorldDirectResult
	lastOwner    GoActorRef
	lastOther    GoActorRef
	hasReplay    bool
	closed       bool
}

func worldDirectError(reason string) error {
	return fmt.Errorf("%w: %s", ErrGoWorldDirect, reason)
}

func NewGoWorldDirectCoordinator(s *GoActorSession, limits aggro.WorldDirectLimitsLab) (*GoWorldDirectCoordinator, error) {
	if s == nil || s.closed || s.worldDirectOwner != nil || len(s.live) != 0 || len(s.pending) != 0 ||
		s.owner.Profile != wire.GoActorProfileWorldDirectV2 || s.owner.Features != wire.GoActorWorldDirectFeaturesV2 {
		return nil, worldDirectError("fresh negotiated V2 core required")
	}
	t, err := aggro.NewWorldDirectTableLab(aggro.WorldDirectScopeLab{
		Epoch: s.owner.Epoch, LocalSession: s.localSession, ZoneID: s.owner.ZoneID, InstanceID: s.owner.InstanceID,
	}, limits)
	if err != nil {
		return nil, err
	}
	c := &GoWorldDirectCoordinator{actors: s, table: t, consumed: make(map[GoActorRef]uint64)}
	s.worldDirectOwner = c
	return c, nil
}

func worldDirectLifeKey(ref GoActorRef) aggro.WorldDirectLifeKey {
	return aggro.WorldDirectLifeKey{Epoch: ref.Epoch, WorldToken: ref.WorldToken,
		Generation: ref.Generation, LocalSession: ref.LocalSession, ZoneID: ref.ZoneID,
		InstanceID: ref.InstanceID, ID: ref.ID, Kind: aggro.WorldDirectActorKindLab(ref.Kind)}
}

func (c *GoWorldDirectCoordinator) live() bool {
	return c != nil && !c.closed && c.actors != nil && !c.actors.closed && c.actors.worldDirectOwner == c
}

func (c *GoWorldDirectCoordinator) Summary() GoWorldDirectSummary {
	if c == nil {
		return GoWorldDirectSummary{Closed: true}
	}
	return GoWorldDirectSummary{Actors: c.actors.Summary(), Table: c.table.Summary(),
		LastSequence: c.lastSequence, FreshLives: len(c.consumed), ReplayCached: c.hasReplay, Closed: !c.live()}
}

func (c *GoWorldDirectCoordinator) invalidateReplay() {
	c.hasReplay = false
	c.lastCommand = wire.WorldDirectCommand{}
	c.lastResult = wire.WorldDirectResult{}
	c.lastOwner, c.lastOther = GoActorRef{}, GoActorRef{}
}

func (c *GoWorldDirectCoordinator) closeTable() {
	if c == nil || c.closed {
		return
	}
	c.closed = true
	c.table.Close()
	c.consumed = nil
	c.invalidateReplay()
}

func (c *GoWorldDirectCoordinator) Close() {
	if c == nil {
		return
	}
	// Core.Close calls closeTable before releasing its mutable storage. Either
	// close entry point therefore revokes actors, rows, reverse links and cache.
	c.actors.Close()
	c.closeTable()
}

func (c *GoWorldDirectCoordinator) ApplyContext(ctx wire.GoActorContext) (wire.GoActorReceipt, bool, error) {
	if !c.live() {
		return wire.GoActorReceipt{}, false, worldDirectError("closed coordinator")
	}
	prior, wasLive := c.actors.Lookup(ctx.ID)
	receipt, has, err := c.actors.applyContext(ctx)
	if err != nil {
		return wire.GoActorReceipt{}, false, err
	}
	if wasLive && ctx.Operation == wire.GoActorUpdate {
		if c.hasReplay && (prior.Ref == c.lastOwner || prior.Ref == c.lastOther) {
			c.invalidateReplay()
		}
	}
	if wasLive && ctx.Operation == wire.GoActorRetire {
		removed, err := c.table.RemoveLife(worldDirectLifeKey(prior.Ref))
		if err != nil {
			// Actor retirement has committed locally. Do not expose its receipt:
			// fencing the whole session is the defined exhaustion/fault outcome.
			c.Close()
			return wire.GoActorReceipt{}, false, fmt.Errorf("%w: retirement purge: %w", ErrGoWorldDirect, err)
		}
		delete(c.consumed, prior.Ref)
		if c.hasReplay {
			invalidate := prior.Ref == c.lastOwner || prior.Ref == c.lastOther
			for _, owner := range removed.Owners {
				invalidate = invalidate || owner.Owner == worldDirectLifeKey(c.lastOwner)
			}
			if invalidate {
				c.invalidateReplay()
			}
		}
	}
	return receipt, has, nil
}

func (c *GoWorldDirectCoordinator) ApplySnapshot(frame wire.Frame) (wire.GoActorReceipt, error) {
	if !c.live() {
		return wire.GoActorReceipt{}, worldDirectError("closed coordinator")
	}
	return c.actors.applySnapshot(frame)
}

func (c *GoWorldDirectCoordinator) resolveLife(life wire.WorldDirectLife) (GoActorView, error) {
	a, ok := c.actors.Lookup(life.ID)
	if !ok || a.Ref.Kind != life.Kind || a.Context.Token != life.Token ||
		a.Context.Revision != life.ContextRevision || a.Context.SnapshotSHA256 != life.SnapshotSHA256 || a.Context.Stats != life.Stats {
		return GoActorView{}, worldDirectError("life or captured context no longer current")
	}
	return a, nil
}

// ApplyDirect returns an immutable committed result and whether it replays the
// single retained last result. Every distinct referenced actor needs a newer
// acknowledged UPDATE for each new operation; BEGIN never counts as fresh.
// Errors before a table commit leave sequence, freshness and table unchanged.
func (c *GoWorldDirectCoordinator) ApplyDirect(cmd wire.WorldDirectCommand) (wire.WorldDirectResult, bool, error) {
	var zero wire.WorldDirectResult
	if !c.live() {
		return zero, false, worldDirectError("closed coordinator")
	}
	if err := cmd.Validate(); err != nil {
		return zero, false, err
	}
	if cmd.ZoneID != c.actors.owner.ZoneID || cmd.InstanceID != c.actors.owner.InstanceID || cmd.Epoch != c.actors.owner.Epoch {
		return zero, false, worldDirectError("assignment mismatch")
	}
	owner, err := c.resolveLife(cmd.Owner)
	if err != nil {
		return zero, false, err
	}
	other, err := c.resolveLife(cmd.Counterpart)
	if err != nil {
		return zero, false, err
	}
	if cmd.Sequence == c.lastSequence && c.hasReplay && cmd == c.lastCommand && owner.Ref == c.lastOwner && other.Ref == c.lastOther {
		return c.lastResult, true, nil
	}
	if c.lastSequence == wire.GoActorMaxCounter || cmd.Sequence != c.lastSequence+1 {
		return zero, false, worldDirectError("operation sequence or conflicting replay")
	}
	if cmd.Owner.ContextRevision <= c.consumed[owner.Ref] || cmd.Counterpart.ContextRevision <= c.consumed[other.Ref] {
		return zero, false, worldDirectError("UPDATE required for this operation")
	}
	encoded, err := wire.EncodeWorldDirectCommand(cmd)
	if err != nil {
		return zero, false, err
	}
	m, err := c.table.ApplyDirect(worldDirectLifeKey(owner.Ref), worldDirectLifeKey(other.Ref),
		cmd.ExpectedTableRevision, cmd.Amount, cmd.Counterpart.Stats.AggroFactorBits, cmd.Owner.Stats.IncomingFactorBits)
	if err != nil {
		return zero, false, err
	}
	r := wire.WorldDirectResult{ZoneID: cmd.ZoneID, InstanceID: cmd.InstanceID, Epoch: cmd.Epoch, Sequence: cmd.Sequence,
		PreviousTableRevision: m.PreviousRevision, TableRevision: m.Revision, Amount: cmd.Amount,
		Owner: cmd.Owner, Counterpart: cmd.Counterpart, RequestSHA256: sha256.Sum256(encoded[:]),
		Before: [3]int32{m.BeforeDirect, 0, 0}, After: [3]int32{m.Direct, 0, 0},
		BeforeTotal: m.BeforeDirect, AfterTotal: m.Direct, Created: m.Created,
		Arithmetic: wire.WorldDirectArithmetic{SourceProductBits: m.Arithmetic.SourceProductBits,
			IncomingProductBits: m.Arithmetic.IncomingProductBits, SourceTruncated: m.Arithmetic.SourceTruncated, Delta: m.Arithmetic.Delta}}
	if err := r.Validate(); err != nil {
		c.Close()
		return zero, false, fmt.Errorf("%w: result construction invariant: %w", ErrGoWorldDirect, err)
	}
	c.consumed[owner.Ref] = cmd.Owner.ContextRevision
	c.consumed[other.Ref] = cmd.Counterpart.ContextRevision
	c.lastSequence, c.lastCommand, c.lastResult = cmd.Sequence, cmd, r
	c.lastOwner, c.lastOther, c.hasReplay = owner.Ref, other.Ref, true
	return r, false, nil
}

func (c *GoWorldDirectCoordinator) ThreatSnapshot(owner GoActorRef) (aggro.WorldDirectSnapshotLab, error) {
	if !c.live() {
		return aggro.WorldDirectSnapshotLab{}, worldDirectError("closed coordinator")
	}
	if _, ok := c.actors.Resolve(owner); !ok {
		return aggro.WorldDirectSnapshotLab{}, worldDirectError("retired owner reference")
	}
	return c.table.Snapshot(worldDirectLifeKey(owner))
}
