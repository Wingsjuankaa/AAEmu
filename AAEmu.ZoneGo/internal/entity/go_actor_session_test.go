package entity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func goPlayerFixture(t testing.TB) []byte {
	t.Helper()
	raw, e := os.ReadFile("../wire/testdata/player-fixtures.json")
	if e != nil {
		t.Fatal(e)
	}
	var c struct {
		Fixtures []struct {
			Hex string `json:"body_hex"`
		}
	}
	if e = json.Unmarshal(raw, &c); e != nil || len(c.Fixtures) != 11 {
		t.Fatal(e)
	}
	b, e := hex.DecodeString(c.Fixtures[0].Hex)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func goHelloPair() (wire.GoActorHello, wire.GoActorHello) {
	q := wire.GoActorHello{Kind: 1, ZoneID: 129, InstanceID: 7, Features: wire.GoActorFeaturesV1}
	a := q
	a.Kind = 2
	a.Epoch = 0x102030405060708
	return q, a
}
func goBegin(body []byte, id uint32, kind wire.GoActorKind, token uint64) wire.GoActorContext {
	_, a := goHelloPair()
	return wire.GoActorContext{Operation: wire.GoActorBegin, Epoch: a.Epoch, Token: token, Revision: 1, ID: id, Kind: kind, SnapshotSHA256: sha256.Sum256(body), Stats: wire.GoActorStatContext{AggroGetterBits: math.Float32bits(100), IncomingGetterBits: math.Float32bits(100), AggroFactorBits: math.Float32bits(1), IncomingFactorBits: math.Float32bits(1)}}
}
func goRetire(c wire.GoActorContext) wire.GoActorContext {
	c.Operation = wire.GoActorRetire
	c.Revision++
	c.Stats = wire.GoActorStatContext{}
	return c
}
func goNewSession(t testing.TB, cap int, pool *Registry) *GoActorSession {
	t.Helper()
	q, a := goHelloPair()
	s, e := NewGoActorSession(q, a, cap, pool)
	if e != nil {
		t.Fatal(e)
	}
	return s
}

func TestGoActorSessionPlayerLeaseUpdateReplaceRetire(t *testing.T) {
	body := goPlayerFixture(t)
	p, e := wire.DecodeUnitStatePlayer(body)
	if e != nil {
		t.Fatal(e)
	}
	s := goNewSession(t, 2, nil)
	if _, e = s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); e == nil || s.Summary().Players != 0 {
		t.Fatal("legacy Player admitted")
	}
	ctx := goBegin(body, p.ID, wire.GoActorCharacter, 1)
	if _, ack, e := s.ApplyContext(ctx); e != nil || ack || s.Summary().Players != 0 || s.Summary().Pending != 1 {
		t.Fatal("BEGIN must wait for whole snapshot", e)
	}
	if _, ack, e := s.ApplyContext(ctx); e != nil || ack || s.Summary().Pending != 1 {
		t.Fatal("pending replay", e)
	}
	r, e := s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body})
	if e != nil || r.Status != wire.GoActorAccepted || r.Token != 1 || r.Revision != 1 {
		t.Fatal(r, e)
	}
	view, ok := s.Lookup(p.ID)
	if !ok || view.Player != p || view.Ref.Generation != 1 || view.Ref.Kind != wire.GoActorCharacter || view.NPC != (GoNPCPresence{}) {
		t.Fatal("typed Player", view)
	}
	original := view.Ref
	view.Player.Name = "changed"
	if again, _ := s.Resolve(original); again.Player.Name != p.Name {
		t.Fatal("view alias")
	}
	if _, e = s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); e == nil {
		t.Fatal("duplicate snapshot without BEGIN")
	}
	update := ctx
	update.Operation = wire.GoActorUpdate
	update.Revision = 2
	update.Stats.AggroGetterBits = math.Float32bits(150)
	update.Stats.AggroFactorBits = math.Float32bits(1.5)
	if r, ack, e := s.ApplyContext(update); e != nil || !ack || r.Status != wire.GoActorAccepted {
		t.Fatal(r, e)
	}
	v, _ := s.Resolve(original)
	if v.Context != update || v.Player.HP != p.HP || v.Player.MP != p.MP {
		t.Fatal("stats must not reapply resources")
	}
	before := s.Summary()
	if _, _, e = s.ApplyContext(update); e == nil || s.Summary() != before {
		t.Fatal("stale revision mutation")
	}
	retire := goRetire(update)
	if _, ack, e := s.ApplyContext(retire); e != nil || !ack {
		t.Fatal(e)
	}
	if _, ok = s.Resolve(original); ok || s.Summary().Players != 0 {
		t.Fatal("retired reference alive")
	}
	ctx2 := goBegin(body, p.ID, wire.GoActorCharacter, 2)
	if _, _, e = s.ApplyContext(ctx2); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); e != nil {
		t.Fatal(e)
	}
	newView, _ := s.Lookup(p.ID)
	if newView.Ref.WorldToken != 2 || newView.Ref.Generation != 2 || newView.Ref == original {
		t.Fatal("ObjID reuse inherited life")
	}
	for _, old := range []wire.GoActorContext{update, retire, ctx} {
		before := s.Summary()
		if _, _, e = s.ApplyContext(old); e == nil || s.Summary() != before {
			t.Fatal("old life changed replacement")
		}
	}
	if _, e = s.ApplySnapshot(wire.Frame{Opcode: 8, Body: []byte{byte(p.ID), byte(p.ID >> 8), byte(p.ID >> 16)}}); e == nil {
		t.Fatal("untagged legacy removal admitted")
	}
}

func TestGoActorSessionAtomicRejectsAndReconnection(t *testing.T) {
	body := goPlayerFixture(t)
	p, _ := wire.DecodeUnitStatePlayer(body)
	s := goNewSession(t, 1, nil)
	ctx := goBegin(body, p.ID, wire.GoActorCharacter, 1)
	if _, _, e := s.ApplyContext(ctx); e != nil {
		t.Fatal(e)
	}
	before := s.Summary()
	for _, bad := range [][]byte{body[:0], body[:12], body[:len(body)-1], append(append([]byte(nil), body...), 0)} {
		if _, e := s.ApplySnapshot(wire.Frame{Opcode: 7, Body: bad}); e == nil || s.Summary() != before {
			t.Fatal("partial snapshot mutated session")
		}
	}
	other := goBegin(body, p.ID+1, wire.GoActorCharacter, 2)
	if _, _, e := s.ApplyContext(other); e == nil || s.Summary() != before {
		t.Fatal("capacity")
	}
	s.generation = wire.GoActorMaxCounter
	before = s.Summary()
	if _, e := s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); e == nil || s.Summary() != before {
		t.Fatal("generation overflow")
	}
	s.generation = 0
	if _, e := s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); e != nil {
		t.Fatal(e)
	}
	old, _ := s.Lookup(p.ID)
	s.Close()
	s.Close()
	if _, ok := s.Resolve(old.Ref); ok || !s.Summary().Closed || s.Summary().Players != 0 || s.Summary().Pending != 0 {
		t.Fatal("disconnect cleanup")
	}
	if _, _, e := s.ApplyContext(ctx); e == nil {
		t.Fatal("closed session")
	}
	q, a := goHelloPair()
	a.Epoch++
	next, e := NewGoActorSession(q, a, 1, nil)
	if e != nil {
		t.Fatal(e)
	}
	ctx.Epoch = a.Epoch
	if _, _, e = next.ApplyContext(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = next.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); e != nil {
		t.Fatal(e)
	}
	if _, ok := next.Resolve(old.Ref); ok {
		t.Fatal("reference crossed epoch")
	}
	// Even an erroneously repeated World epoch cannot alias local queued work
	// into another receiver session, assignment or connection life.
	q2, a2 := goHelloPair()
	repeated, e := NewGoActorSession(q2, a2, 1, nil)
	if e != nil {
		t.Fatal(e)
	}
	c2 := goBegin(body, p.ID, wire.GoActorCharacter, 1)
	if _, _, e = repeated.ApplyContext(c2); e != nil {
		t.Fatal(e)
	}
	if _, e = repeated.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); e != nil {
		t.Fatal(e)
	}
	if _, ok := repeated.Resolve(old.Ref); ok {
		t.Fatal("reference crossed local session with repeated World epoch")
	}
	a.InstanceID++
	if _, e := NewGoActorSession(q, a, 1, nil); e == nil {
		t.Fatal("wrong instance ACK")
	}
}

func TestGoActorSessionNPCPoolNamespaceAndCleanup(t *testing.T) {
	pool, e := NewRegistry(syntheticContent(t), []Spawn{syntheticSpawn()})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Start(); e != nil {
		t.Fatal(e)
	}
	s := goNewSession(t, 4, pool)
	q0, a0 := goHelloPair()
	if _, e := NewGoActorSession(q0, a0, 4, pool); e == nil {
		t.Fatal("same NPC pool claimed twice")
	}
	npcBody := snapshotForAmbient(t)
	n, e := DecodeNPC(npcBody)
	if e != nil {
		t.Fatal(e)
	}
	playerBody := goPlayerFixture(t)
	playerBody[0] = byte(n.ID)
	playerBody[1] = byte(n.ID >> 8)
	playerBody[2] = byte(n.ID >> 16)
	playerCtx := goBegin(playerBody, n.ID, wire.GoActorCharacter, 1)
	npcCtx := goBegin(npcBody, n.ID, wire.GoActorNPC, 2)
	before := pool.Summary()
	priorResolvedSlot := pool.LastResolvedSlot()
	if _, _, e = s.ApplyContext(playerCtx); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ApplySnapshot(wire.Frame{Opcode: 7, Body: playerBody}); e != nil {
		t.Fatal(e)
	}
	if pool.Summary() != before || pool.LastResolvedSlot() != priorResolvedSlot {
		t.Fatal("Player consumed NPC population")
	}
	if _, _, e = s.ApplyContext(npcCtx); e == nil || pool.Summary() != before {
		t.Fatal("NPC/Player namespace collision")
	}
	if _, _, e = s.ApplyContext(goRetire(playerCtx)); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.ApplyContext(npcCtx); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ApplySnapshot(wire.Frame{Opcode: 2, Body: npcBody}); e != nil {
		t.Fatal(e)
	}
	view, ok := s.Lookup(n.ID)
	if !ok || view.Ref.Kind != wire.GoActorNPC || view.NPC.TemplateID != n.TemplateID || view.Player != (wire.UnitStatePlayer{}) || pool.Summary().Created != 1 || pool.Summary().Pending != 0 {
		t.Fatal("typed NPC/pool", pool.Summary())
	}
	if _, _, e = s.ApplyContext(goRetire(npcCtx)); e != nil {
		t.Fatal(e)
	}
	if pool.Summary().Live != 0 || pool.Summary().Removed != 1 || s.Summary().NPCs != 0 {
		t.Fatal("NPC retirement")
	}
	// A new owned pool with a pending request is purged on connection loss.
	pool2, e := NewRegistry(syntheticContent(t), []Spawn{syntheticSpawn()})
	if e != nil {
		t.Fatal(e)
	}
	pool2.Start()
	s2 := goNewSession(t, 4, pool2)
	if _, _, e = s2.ApplyContext(goBegin(npcBody, n.ID, wire.GoActorNPC, 1)); e != nil {
		t.Fatal(e)
	}
	bad := append([]byte(nil), npcBody...)
	bad[0] ^= 1
	c := goBegin(bad, n.ID, wire.GoActorNPC, 2)
	s3 := goNewSession(t, 4, nil)
	if _, _, e = s3.ApplyContext(c); e != nil {
		t.Fatal(e)
	}
	if _, e = s3.ApplySnapshot(wire.Frame{Opcode: 2, Body: bad}); e == nil {
		t.Fatal("NPC admitted without pool")
	}
	before2 := pool2.Summary()
	if _, e = s2.ApplySnapshot(wire.Frame{Opcode: 2, Body: bad}); e == nil || pool2.Summary() != before2 {
		t.Fatal("bad NPC consumed pending request")
	}
	s2.Close()
	if pool2.Summary().Pending != 0 || pool2.Summary().Live != 0 || !pool2.retired {
		t.Fatal("pool cleanup")
	}
	q, a := goHelloPair()
	if _, e := NewGoActorSession(q, a, 2, pool2); e == nil {
		t.Fatal("reused ended pool")
	}
}

func TestGoActorSessionPendingRetireAndValidation(t *testing.T) {
	body := goPlayerFixture(t)
	p, _ := wire.DecodeUnitStatePlayer(body)
	s := goNewSession(t, 1, nil)
	ctx := goBegin(body, p.ID, wire.GoActorCharacter, 1)
	if _, _, e := s.ApplyContext(ctx); e != nil {
		t.Fatal(e)
	}
	if _, ack, e := s.ApplyContext(goRetire(ctx)); e != nil || !ack || s.Summary().Pending != 0 {
		t.Fatal("pending retirement", e)
	}
	if _, e := s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); e == nil {
		t.Fatal("retired pending snapshot")
	}
	for _, bad := range []wire.GoActorContext{ctx, func() wire.GoActorContext { c := ctx; c.Epoch++; c.Token = 2; return c }(), func() wire.GoActorContext { c := ctx; c.ID = 0; c.Token = 2; return c }()} {
		before := s.Summary()
		if _, _, e := s.ApplyContext(bad); e == nil || s.Summary() != before {
			t.Fatal("bad/stale Begin")
		}
	}
	q, a := goHelloPair()
	for _, cap := range []int{0, 10001} {
		if _, e := NewGoActorSession(q, a, cap, nil); e == nil {
			t.Fatal("capacity")
		}
	}
	var nilSession *GoActorSession
	nilSession.Close()
	if _, ok := nilSession.Lookup(p.ID); ok || !nilSession.Summary().Closed {
		t.Fatal("nil session")
	}
}

func TestGoActorSessionNPCPreflightRejectsWithoutConsumption(t *testing.T) {
	for _, retiring := range []bool{false, true} {
		t.Run(map[bool]string{false: "unmatched-request", true: "retiring-slot"}[retiring], func(t *testing.T) {
			pool, e := NewRegistry(syntheticContent(t), []Spawn{syntheticSpawn()})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = pool.Start(); e != nil {
				t.Fatal(e)
			}
			s := goNewSession(t, 2, pool)
			body := snapshotForAmbient(t)
			if retiring {
				pool.slotRetiring[0] = true
			} else {
				body[0] ^= 1
			}
			n, e := DecodeNPC(body)
			if e != nil {
				t.Fatal("requires structurally valid NPC", e)
			}
			// The digest intentionally matches the bad/request-retiring body so
			// this reaches preflight, rather than the earlier integrity gate.
			ctx := goBegin(body, n.ID, wire.GoActorNPC, 1)
			if _, _, e = s.ApplyContext(ctx); e != nil {
				t.Fatal(e)
			}
			before, presence := pool.Summary(), s.Summary()
			resolved, generation, removed := pool.lastResolvedSlot, pool.lastResolvedGeneration, pool.lastRemovedSlot
			if _, e = s.ApplySnapshot(wire.Frame{Opcode: 2, Body: body}); e == nil {
				t.Fatal("NPC preflight unexpectedly accepted")
			}
			if pool.Summary() != before || s.Summary() != presence || pool.lastResolvedSlot != resolved || pool.lastResolvedGeneration != generation || pool.lastRemovedSlot != removed || !pool.slotPending[0] || pool.slotRetiring[0] != retiring || len(pool.actors) != 0 || s.generation != 0 {
				t.Fatal("rejection consumed or mutated population")
			}
		})
	}
}

func FuzzGoActorSession(f *testing.F) {
	body := goPlayerFixture(f)
	p, e := wire.DecodeUnitStatePlayer(body)
	if e != nil {
		f.Fatal(e)
	}
	f.Add([]byte{0, 1, 2, 3, 0, 1})
	f.Add([]byte{0, 4, 1, 5, 0})
	f.Fuzz(func(t *testing.T, ops []byte) {
		if len(ops) > 128 {
			return
		}
		s := goNewSession(t, 2, nil)
		var last wire.GoActorContext
		for _, op := range ops {
			switch op % 7 {
			case 0:
				c := goBegin(body, p.ID, wire.GoActorCharacter, s.lastToken+1)
				if _, _, e := s.ApplyContext(c); e == nil {
					last = c
				}
			case 1:
				s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body})
			case 2:
				if a, ok := s.Lookup(p.ID); ok {
					c := a.Context
					c.Operation = wire.GoActorUpdate
					c.Revision++
					s.ApplyContext(c)
				}
			case 3:
				if a, ok := s.Lookup(p.ID); ok {
					s.ApplyContext(goRetire(a.Context))
				}
			case 4:
				if c, ok := s.pending[p.ID]; ok {
					s.ApplyContext(goRetire(c))
				}
			case 5:
				before := s.Summary()
				_, _, e := s.ApplyContext(last)
				if e != nil && s.Summary() != before {
					t.Fatal("rejected context changed state")
				}
			case 6:
				s.Close()
			}
			if a, ok := s.Lookup(p.ID); ok {
				if s.closed || a.Player.ID != p.ID || a.Ref.Epoch != s.owner.Epoch || a.Context.Token != a.Ref.WorldToken || a.Context.Stats.Validate() != nil || a.Player.BodySHA256 != sha256.Sum256(body) {
					t.Fatal("live invariant")
				}
				if _, ok := s.Resolve(a.Ref); !ok {
					t.Fatal("self reference")
				}
			}
			if len(s.live)+len(s.pending) > s.capacity || s.Summary().NPCs != 0 {
				t.Fatal("capacity/kind")
			}
			if s.closed && (len(s.live) != 0 || len(s.pending) != 0) {
				t.Fatal("closed state")
			}
		}
	})
}
