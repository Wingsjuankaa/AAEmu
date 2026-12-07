package entity

import (
	"crypto/sha256"
	"math"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func directCoordinator(t *testing.T, rows int) (*GoWorldDirectCoordinator, wire.GoActorContext, wire.GoActorContext) {
	t.Helper()
	pool, err := NewRegistry(syntheticContent(t), []Spawn{syntheticSpawn()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Start(); err != nil {
		t.Fatal(err)
	}
	q, a := goHelloPair()
	q.Profile = wire.GoActorProfileWorldDirectV2
	q.Features = wire.GoActorWorldDirectFeaturesV2
	a.Profile = q.Profile
	a.Features = q.Features
	s, err := NewGoActorSession(q, a, 8, pool)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewGoWorldDirectCoordinator(s, aggro.WorldDirectLimitsLab{MaxOwners: 8, MaxRowsPerOwner: rows, MaxRelations: 8})
	if err != nil {
		t.Fatal(err)
	}
	body := snapshotForAmbient(t)
	n, err := DecodeNPC(body)
	if err != nil {
		t.Fatal(err)
	}
	npc := goBegin(body, n.ID, wire.GoActorNPC, 1)
	directAdmit(t, c, npc, 2, body)
	pbody := goPlayerFixture(t)
	p, err := wire.DecodeUnitStatePlayer(pbody)
	if err != nil {
		t.Fatal(err)
	}
	player := goBegin(pbody, p.ID, wire.GoActorCharacter, 2)
	directAdmit(t, c, player, 7, pbody)
	t.Cleanup(c.Close)
	return c, npc, player
}
func directAdmit(t *testing.T, c *GoWorldDirectCoordinator, x wire.GoActorContext, opcode uint16, b []byte) {
	t.Helper()
	if _, ack, err := c.ApplyContext(x); err != nil || ack {
		t.Fatal("BEGIN", ack, err)
	}
	if r, err := c.ApplySnapshot(wire.Frame{Opcode: opcode, Body: b}); err != nil || r.Status != wire.GoActorAccepted {
		t.Fatal(r, err)
	}
}
func directUpdate(t *testing.T, c *GoWorldDirectCoordinator, x wire.GoActorContext, outgoing, incoming float32) wire.GoActorContext {
	t.Helper()
	x.Operation = wire.GoActorUpdate
	x.Revision++
	x.Stats = wire.GoActorStatContext{AggroGetterBits: math.Float32bits(outgoing), IncomingGetterBits: math.Float32bits(incoming),
		AggroFactorBits: math.Float32bits(float32(outgoing / 100)), IncomingFactorBits: math.Float32bits(float32(incoming / 100))}
	if _, ack, err := c.ApplyContext(x); err != nil || !ack {
		t.Fatal("UPDATE", ack, err)
	}
	return x
}
func directLife(x wire.GoActorContext) wire.WorldDirectLife {
	return wire.WorldDirectLife{Token: x.Token, ContextRevision: x.Revision, ID: x.ID, Kind: x.Kind, SnapshotSHA256: x.SnapshotSHA256, Stats: x.Stats}
}
func directCommand(n, p wire.GoActorContext, seq, revision uint64, amount int32) wire.WorldDirectCommand {
	return wire.WorldDirectCommand{ZoneID: 129, InstanceID: 7, Epoch: n.Epoch, Sequence: seq, ExpectedTableRevision: revision, Amount: amount, Owner: directLife(n), Counterpart: directLife(p)}
}

func TestGoWorldDirectCoordinatorFreshnessReplayAndActualMutation(t *testing.T) {
	c, n, p := directCoordinator(t, 8)
	if _, _, err := c.ApplyDirect(directCommand(n, p, 1, 0, 7)); err == nil {
		t.Fatal("BEGIN stats treated fresh")
	}
	n = directUpdate(t, c, n, 100, 150)
	p = directUpdate(t, c, p, 150, 100)
	if _, _, err := c.actors.ApplyContext(n); err == nil {
		t.Fatal("core mutation bypass")
	}
	if _, err := c.actors.ApplySnapshot(wire.Frame{Opcode: 7, Body: goPlayerFixture(t)}); err == nil {
		t.Fatal("core snapshot bypass")
	}
	if _, err := NewGoWorldDirectCoordinator(c.actors, aggro.WorldDirectLimitsLab{MaxOwners: 1, MaxRowsPerOwner: 1, MaxRelations: 1}); err == nil {
		t.Fatal("core claimed twice")
	}
	cmd := directCommand(n, p, 1, 0, 7)
	r, replay, err := c.ApplyDirect(cmd)
	if err != nil || replay || !r.Created || r.After[0] != 15 || r.Arithmetic.SourceTruncated != 10 || r.PreviousTableRevision != 0 || r.TableRevision != 1 {
		t.Fatal(r, replay, err)
	}
	b, _ := wire.EncodeWorldDirectCommand(cmd)
	if r.RequestSHA256 != sha256.Sum256(b[:]) {
		t.Fatal("request digest")
	}
	before := c.Summary()
	if again, replay, err := c.ApplyDirect(cmd); err != nil || !replay || again != r || c.Summary() != before {
		t.Fatal(again, replay, err)
	}
	bad := cmd
	bad.Amount++
	if _, _, err := c.ApplyDirect(bad); err == nil || c.Summary() != before {
		t.Fatal("conflicting replay changed state")
	}
	if _, _, err := c.ApplyDirect(directCommand(n, p, 2, 1, 7)); err == nil || c.Summary() != before {
		t.Fatal("stats reused")
	}
	n = directUpdate(t, c, n, 100, 150)
	p = directUpdate(t, c, p, 150, 100)
	if c.Summary().ReplayCached {
		t.Fatal("UPDATE did not invalidate replay")
	}
	if _, _, err := c.ApplyDirect(cmd); err == nil {
		t.Fatal("old command survived UPDATE")
	}
	r, _, err = c.ApplyDirect(directCommand(n, p, 2, 1, 7))
	if err != nil || r.Created || r.Before[0] != 15 || r.After[0] != 30 {
		t.Fatal(r, err)
	}
	owner, _ := c.actors.Lookup(n.ID)
	snap, err := c.ThreatSnapshot(owner.Ref)
	if err != nil || len(snap.Rows) != 1 || snap.Rows[0].Direct != 30 {
		t.Fatal(snap, err)
	}
	snap.Rows[0].Direct = 999
	again, _ := c.ThreatSnapshot(owner.Ref)
	if again.Rows[0].Direct != 30 {
		t.Fatal("snapshot aliases table")
	}
}

func TestGoWorldDirectCoordinatorRejectsBeforeConsumingOperation(t *testing.T) {
	c, n, p := directCoordinator(t, 1)
	n = directUpdate(t, c, n, 100, 100)
	p = directUpdate(t, c, p, 100, 100)
	cmd := directCommand(n, p, 1, 0, 7)
	before := c.Summary()
	bad := []wire.WorldDirectCommand{cmd, cmd, cmd, cmd, cmd, cmd, cmd}
	bad[0].Epoch++
	bad[1].InstanceID++
	bad[2].Owner.Token++
	bad[3].Counterpart.SnapshotSHA256[0] ^= 1
	bad[4].Owner.Stats.IncomingGetterBits = math.Float32bits(150)
	bad[4].Owner.Stats.IncomingFactorBits = math.Float32bits(1.5)
	bad[5].Sequence = 2
	bad[6].ExpectedTableRevision = 1
	for i, x := range bad {
		if _, _, err := c.ApplyDirect(x); err == nil || c.Summary() != before {
			t.Fatalf("case%d changed state: %v", i, err)
		}
	}
	if _, _, err := c.ApplyDirect(cmd); err != nil {
		t.Fatal("rejections consumed sequence/freshness", err)
	}
	n = directUpdate(t, c, n, 100, 100)
	p = directUpdate(t, c, p, 1e32, 100)
	before = c.Summary()
	if _, _, err := c.ApplyDirect(directCommand(n, p, 2, 1, 7)); err == nil || c.Summary() != before {
		t.Fatal("unsupported cast committed")
	}
	if r, _, err := c.ApplyDirect(directCommand(n, p, 2, 1, 0)); err != nil || r.After[0] != 7 || r.TableRevision != 2 {
		t.Fatal("failed numeric op consumed state", r, err)
	}
}

func TestGoWorldDirectCoordinatorPurgesOtherTargetAndFencesReplay(t *testing.T) {
	c, n, p := directCoordinator(t, 8)
	n = directUpdate(t, c, n, 100, 100)
	p = directUpdate(t, c, p, 100, 100)
	if _, _, err := c.ApplyDirect(directCommand(n, p, 1, 0, 5)); err != nil {
		t.Fatal(err)
	}
	body := goPlayerFixture(t)
	id := p.ID + 1
	body[0] = byte(id)
	body[1] = byte(id >> 8)
	body[2] = byte(id >> 16)
	other := goBegin(body, id, wire.GoActorCharacter, 3)
	directAdmit(t, c, other, 7, body)
	other = directUpdate(t, c, other, 100, 100)
	n = directUpdate(t, c, n, 100, 100)
	if _, _, err := c.ApplyDirect(directCommand(n, other, 2, 1, 7)); err != nil {
		t.Fatal(err)
	}
	n = directUpdate(t, c, n, 100, 100)
	p = directUpdate(t, c, p, 100, 100)
	last := directCommand(n, p, 3, 2, 5)
	if _, _, err := c.ApplyDirect(last); err != nil {
		t.Fatal(err)
	}
	old, _ := c.actors.Lookup(other.ID)
	if _, ack, err := c.ApplyContext(goRetire(other)); err != nil || !ack {
		t.Fatal(err)
	}
	if c.Summary().ReplayCached || c.Summary().LastSequence != 3 {
		t.Fatal("unrelated row purge left stale owner replay")
	}
	owner, _ := c.actors.Lookup(n.ID)
	snap, err := c.ThreatSnapshot(owner.Ref)
	if err != nil || snap.Revision != 4 || len(snap.Rows) != 1 || snap.Rows[0].Direct != 10 {
		t.Fatal(snap, err)
	}
	if _, ok := c.actors.Resolve(old.Ref); ok {
		t.Fatal("retired reference live")
	}
	if _, _, err := c.ApplyDirect(last); err == nil {
		t.Fatal("pre-purge replay accepted")
	}
	other = goBegin(body, id, wire.GoActorCharacter, 4)
	directAdmit(t, c, other, 7, body)
	newLife, _ := c.actors.Lookup(id)
	if newLife.Ref == old.Ref {
		t.Fatal("ObjID reuse aliases life")
	}
	if c.Summary().Table.Relations != 1 || c.Summary().FreshLives != 2 {
		t.Fatal(c.Summary())
	}
}

func TestGoWorldDirectCoordinatorSelfRowAndCloseOwnership(t *testing.T) {
	c, n, _ := directCoordinator(t, 8)
	n = directUpdate(t, c, n, 150, 50)
	r, _, err := c.ApplyDirect(directCommand(n, n, 1, 0, 7))
	if err != nil || r.After[0] != 5 || c.Summary().FreshLives != 1 {
		t.Fatal(r, err)
	}
	ref, _ := c.actors.Lookup(n.ID)
	c.actors.Close()
	if s := c.Summary(); !s.Closed || !s.Table.Closed || s.Table.Relations != 0 || s.FreshLives != 0 || s.ReplayCached || s.Actors.NPCs != 0 || s.Actors.Players != 0 {
		t.Fatal(s)
	}
	if _, ok := c.actors.Resolve(ref.Ref); ok {
		t.Fatal("core close failed to revoke")
	}
	c.Close()
	if _, _, err := c.ApplyDirect(directCommand(n, n, 2, 1, 1)); err == nil {
		t.Fatal("closed coordinator accepted")
	}
	v1 := goNewSession(t, 1, nil)
	if _, err := NewGoWorldDirectCoordinator(v1, aggro.WorldDirectLimitsLab{MaxOwners: 1, MaxRowsPerOwner: 1, MaxRelations: 1}); err == nil || v1.closed || v1.worldDirectOwner != nil {
		t.Fatal("V1 implicitly gained Direct")
	}
}

func TestGoWorldDirectCoordinatorPurgeFaultClosesWithoutRetireACK(t *testing.T) {
	c, n, p := directCoordinator(t, 8)
	n = directUpdate(t, c, n, 100, 100)
	p = directUpdate(t, c, p, 100, 100)
	if _, _, err := c.ApplyDirect(directCommand(n, p, 1, 0, 7)); err != nil {
		t.Fatal(err)
	}
	// A resource invariant fault uses the same fail-close path as exhaustion.
	// No artificial counter setter or production-only test seam is introduced.
	c.table.Close()
	if r, ack, err := c.ApplyContext(goRetire(p)); err == nil || ack || r != (wire.GoActorReceipt{}) {
		t.Fatal(r, ack, err)
	}
	if s := c.Summary(); !s.Closed || s.Table.Relations != 0 || s.FreshLives != 0 || s.Actors.Players != 0 || s.Actors.NPCs != 0 {
		t.Fatal(s)
	}
}
