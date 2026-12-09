package entity

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrGoWorldThreatFacts = errors.New("invalid World-authoritative threat facts")

type GoWorldThreatFactsSummary struct {
	Actors GoActorSessionSummary
	Table  aggro.WorldThreatFactsSummaryLab
	Closed bool
}

// A single H3 receive loop owns actor lives and their operational threat replica.
// World already committed all arithmetic and gameplay. This coordinator only
// resolves exact lives, replaces absolute state and returns a correlated ACK.
type GoWorldThreatFactsCoordinator struct {
	actors                 *GoActorSession
	table                  *aggro.WorldThreatFactsLab
	closed                 bool
	observationSequence    uint64
	observationReplay      goActorObservationReplay
	observationReplayValid bool
}

func worldThreatFactsError(reason string) error {
	return fmt.Errorf("%w: %s", ErrGoWorldThreatFacts, reason)
}

func NewGoWorldThreatFactsCoordinator(s *GoActorSession, limits aggro.WorldThreatFactsLimitsLab) (*GoWorldThreatFactsCoordinator, error) {
	if s == nil || s.closed || s.stateOwner != nil || len(s.live) != 0 || len(s.pending) != 0 ||
		!s.owner.Profile.SupportsWorldFacts() {
		return nil, worldThreatFactsError("fresh negotiated H3/H4 core required")
	}
	table, err := aggro.NewWorldThreatFactsLab(aggro.WorldThreatFactsScopeLab{
		Epoch: s.owner.Epoch, LocalSession: s.localSession, ZoneID: s.owner.ZoneID, InstanceID: s.owner.InstanceID,
	}, limits)
	if err != nil {
		return nil, err
	}
	c := &GoWorldThreatFactsCoordinator{actors: s, table: table}
	s.stateOwner = c
	return c, nil
}

func worldThreatFactsKey(ref GoActorRef) aggro.WorldThreatFactsLifeKey {
	return aggro.WorldThreatFactsLifeKey{Token: ref.WorldToken, Generation: ref.Generation, ID: ref.ID, Kind: uint8(ref.Kind)}
}

func (c *GoWorldThreatFactsCoordinator) live() bool {
	return c != nil && !c.closed && c.actors != nil && !c.actors.closed && c.actors.stateOwner == c
}

func (c *GoWorldThreatFactsCoordinator) Summary() GoWorldThreatFactsSummary {
	if c == nil {
		return GoWorldThreatFactsSummary{Closed: true}
	}
	return GoWorldThreatFactsSummary{Actors: c.actors.Summary(), Table: c.table.Summary(), Closed: !c.live()}
}

func (c *GoWorldThreatFactsCoordinator) closeTable() {
	if c == nil || c.closed {
		return
	}
	c.closed = true
	c.observationReplay = goActorObservationReplay{}
	c.observationReplayValid = false
	c.table.Close()
}

func (c *GoWorldThreatFactsCoordinator) Close() {
	if c == nil {
		return
	}
	c.actors.Close()
	c.closeTable()
}

func (c *GoWorldThreatFactsCoordinator) ApplyContext(ctx wire.GoActorContext) (wire.GoActorReceipt, bool, error) {
	if !c.live() {
		return wire.GoActorReceipt{}, false, worldThreatFactsError("closed coordinator")
	}
	prior, wasLive := c.actors.Lookup(ctx.ID)
	receipt, has, err := c.actors.applyContext(ctx)
	if err != nil {
		return wire.GoActorReceipt{}, false, err
	}
	if wasLive && ctx.Operation == wire.GoActorRetire {
		if c.observationReplayValid && c.observationReplay.Ref == prior.Ref {
			c.observationReplay = goActorObservationReplay{}
			c.observationReplayValid = false
		}
		if _, err = c.table.RemoveLife(worldThreatFactsKey(prior.Ref)); err != nil {
			// Retirement already removed the actor. A failed purge cannot be
			// acknowledged while any operational references remain usable.
			c.Close()
			return wire.GoActorReceipt{}, false, fmt.Errorf("%w: retire purge: %w", ErrGoWorldThreatFacts, err)
		}
	}
	return receipt, has, nil
}

func (c *GoWorldThreatFactsCoordinator) ApplySnapshot(frame wire.Frame) (wire.GoActorReceipt, error) {
	if !c.live() {
		return wire.GoActorReceipt{}, worldThreatFactsError("closed coordinator")
	}
	return c.actors.applySnapshot(frame)
}

func (c *GoWorldThreatFactsCoordinator) resolveLife(life wire.WorldThreatLife) (GoActorView, error) {
	a, ok := c.actors.Lookup(life.ID)
	if !ok || a.Context.Token != life.Token || a.Ref.Kind != life.Kind || a.Context.SnapshotSHA256 != life.SnapshotSHA256 {
		return GoActorView{}, worldThreatFactsError("life/token/kind/snapshot no longer current")
	}
	return a, nil
}

// ThreatState resolves the complete current NPC reference before consulting the
// one existing facts table. It neither clones rows nor caches an empty verdict.
func (c *GoWorldThreatFactsCoordinator) ThreatState(owner GoActorRef) (aggro.WorldThreatFactsOwnerStateLab, error) {
	if !c.live() {
		return aggro.WorldThreatFactsOwnerStateLab{}, worldThreatFactsError("closed coordinator")
	}
	live, ok := c.actors.Resolve(owner)
	if !ok || live.Ref.Kind != wire.GoActorNPC {
		return aggro.WorldThreatFactsOwnerStateLab{}, worldThreatFactsError("owner life is not a live NPC")
	}
	return c.table.State(worldThreatFactsKey(live.Ref))
}

func (c *GoWorldThreatFactsCoordinator) ThreatSnapshot(owner GoActorRef) (aggro.WorldThreatFactsOwnerSnapshotLab, error) {
	if !c.live() {
		return aggro.WorldThreatFactsOwnerSnapshotLab{}, worldThreatFactsError("closed coordinator")
	}
	live, ok := c.actors.Resolve(owner)
	if !ok || live.Ref.Kind != wire.GoActorNPC {
		return aggro.WorldThreatFactsOwnerSnapshotLab{}, worldThreatFactsError("owner life is not a live NPC")
	}
	return c.table.Snapshot(worldThreatFactsKey(live.Ref))
}

func (c *GoWorldThreatFactsCoordinator) ApplyWorldSnapshot(s wire.WorldThreatSnapshot) (wire.WorldThreatAck, bool, error) {
	if !c.live() {
		return wire.WorldThreatAck{}, false, worldThreatFactsError("closed coordinator")
	}
	if s.HasGameEvidence && c.actors.owner.Profile != wire.GoActorProfileWorldSceneV6 {
		return wire.WorldThreatAck{}, false, worldThreatFactsError("Game evidence requires SceneV6")
	}
	canonical, err := wire.EncodeWorldThreatSnapshot(s)
	if err != nil {
		return wire.WorldThreatAck{}, false, err
	}
	if s.Epoch != c.actors.owner.Epoch || s.ZoneID != c.actors.owner.ZoneID || s.InstanceID != c.actors.owner.InstanceID {
		return wire.WorldThreatAck{}, false, worldThreatFactsError("snapshot belongs to another scope/epoch")
	}
	owner, err := c.resolveLife(s.Owner)
	if err != nil || owner.Ref.Kind != wire.GoActorNPC {
		return wire.WorldThreatAck{}, false, worldThreatFactsError("owner must be a current NPC life")
	}
	rows := make([]aggro.WorldThreatFactsRowLab, len(s.Rows))
	for i, row := range s.Rows {
		source, err := c.resolveLife(row.Source)
		if err != nil {
			return wire.WorldThreatAck{}, false, err
		}
		rows[i] = aggro.WorldThreatFactsRowLab{Source: worldThreatFactsKey(source.Ref), Damage: row.Damage, Heal: row.Heal, Direct: row.Direct}
	}
	scope := aggro.WorldThreatFactsScopeLab{Epoch: s.Epoch, LocalSession: c.actors.localSession, ZoneID: s.ZoneID, InstanceID: s.InstanceID}
	digest := sha256.Sum256(canonical)
	applied, replayed, err := c.table.ApplySnapshot(aggro.WorldThreatFactsSnapshotLab{
		Scope: scope, Sequence: s.Sequence, WorldRevision: s.WorldRevision, PreviousRevision: s.PreviousRevision,
		Owner: worldThreatFactsKey(owner.Ref), Baseline: s.Baseline, OwnerDead: s.OwnerDead, Rows: rows, HasGameEvidence: s.HasGameEvidence, HasNativeQualification: s.HasNativeQualification, GameEvidence: s.GameEvidence,
	}, digest)
	if err != nil {
		return wire.WorldThreatAck{}, false, err
	}
	if applied.Scope != scope || applied.Sequence != s.Sequence || applied.WorldRevision != s.WorldRevision ||
		applied.PreviousRevision != s.PreviousRevision || applied.Owner != worldThreatFactsKey(owner.Ref) ||
		applied.Baseline != s.Baseline || applied.OwnerDead != s.OwnerDead || applied.RowCount != uint32(len(s.Rows)) || applied.SnapshotSHA256 != digest {
		c.Close()
		return wire.WorldThreatAck{}, false, worldThreatFactsError("committed table ACK violates snapshot correlation")
	}
	ack := wire.WorldThreatAck{ZoneID: s.ZoneID, InstanceID: s.InstanceID, Epoch: s.Epoch, Sequence: s.Sequence,
		WorldRevision: s.WorldRevision, PreviousRevision: s.PreviousRevision, Baseline: s.Baseline, OwnerDead: s.OwnerDead,
		Owner: s.Owner, SnapshotSHA256: digest, RowCount: applied.RowCount}
	if _, err = wire.EncodeWorldThreatAck(ack); err != nil {
		c.Close()
		return wire.WorldThreatAck{}, false, fmt.Errorf("%w: postcommit ACK: %w", ErrGoWorldThreatFacts, err)
	}
	return ack, replayed, nil
}
