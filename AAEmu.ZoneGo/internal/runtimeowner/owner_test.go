package runtimeowner

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"math"
	"os"
	"testing"
	"time"
)

func fixture(t testing.TB) (*entity.Content, []byte) {
	t.Helper()
	cat, e := catalog.Load("../entity/testdata/content.zgpack", "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485")
	if e != nil {
		t.Fatal(e)
	}
	content, e := entity.NewContent(cat)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile("../entity/testdata/entity-fixtures.json")
	if e != nil {
		t.Fatal(e)
	}
	if sha256.Sum256(raw) != mustSHA("35541d23226229f70f704428164e0b9261f6d0e17eb4e6924ce9bf7ca2febb83") {
		t.Fatal("fixture changed")
	}
	var f struct {
		Fixtures []struct {
			Name string `json:"name"`
			Body string `json:"body_hex"`
		}
	}
	if e = json.Unmarshal(raw, &f); e != nil {
		t.Fatal(e)
	}
	var body []byte
	for _, v := range f.Fixtures {
		if v.Name == "npc-appearance-3" {
			body, e = hex.DecodeString(v.Body)
		}
	}
	if e != nil || len(body) < 40 {
		t.Fatal(e)
	}
	// Explicit synthetic ambient adaptation, same production-encoder base and
	// normalization as entity/actorpeer tests; not original retail capture.
	body[4], body[5] = 0, 0
	binary.LittleEndian.PutUint16(body[6:], 0)
	clear(body[8:31])
	clear(body[len(body)-9:])
	return content, body
}
func mustSHA(s string) (r [32]byte) { b, _ := hex.DecodeString(s); copy(r[:], b); return }
func opts(c *entity.Content, slots int) Options {
	q := wire.GoActorHello{Kind: 1, ZoneID: 129, InstanceID: 7, Profile: wire.GoActorProfileWorldStateV4, Features: wire.GoActorWorldStateFeaturesV4}
	a := q
	a.Kind = 2
	a.Epoch = 77
	spawns := make([]entity.Spawn, slots)
	for i := range spawns {
		spawns[i] = entity.Spawn{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 0xf0e1d2c3, Scale: 1.25, X: -123.25, Y: 456.5, Z: 78.125}
	}
	return Options{Ticket: Ticket{ZoneID: 129, NormalInstanceID: 0, ActorInstanceID: 7, Generation: 1, ControlSerial: 9, ActorEpoch: 77}, Request: q, Ack: a, Capacity: slots + 2, Content: c, Spawns: spawns, WorldFacts: aggro.WorldThreatFactsLimitsLab{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16}, BirthTimeout: time.Second, MaxHeldBytes: 65533, Diagnostics: true}
}
func boot(t testing.TB, o *Owner) {
	t.Helper()
	for _, f := range []wire.Frame{{Opcode: bootstrap.FactionList, Body: make([]byte, 5)}, {Opcode: bootstrap.RelationList, Body: make([]byte, 5)}, {Opcode: bootstrap.SpawnerList, Body: []byte{1, 0}}, {Opcode: bootstrap.WorldGameTime, Body: make([]byte, 4)}} {
		if _, e := o.Handle(o.ticket, SideNormal, f, 0); e != nil {
			t.Fatal(e)
		}
	}
	if !o.Summary().Bootstrap.Complete {
		t.Fatal("bootstrap")
	}
}
func begin(t testing.TB, body []byte, token uint64) wire.GoActorContext {
	t.Helper()
	n, e := entity.DecodeNPC(body)
	if e != nil {
		t.Fatal(e)
	}
	return wire.GoActorContext{Operation: wire.GoActorBegin, Epoch: 77, Token: token, Revision: 1, ID: n.ID, Kind: wire.GoActorNPC, SnapshotSHA256: sha256.Sum256(body), Stats: wire.GoActorStatContext{AggroGetterBits: math.Float32bits(100), IncomingGetterBits: math.Float32bits(100), AggroFactorBits: math.Float32bits(1), IncomingFactorBits: math.Float32bits(1)}}
}
func context(t testing.TB, c wire.GoActorContext) wire.Frame {
	t.Helper()
	b, e := wire.EncodeGoActorContext(c)
	if e != nil {
		t.Fatal(e)
	}
	return wire.Frame{Opcode: wire.GoActorContextOpcode, Body: b[:]}
}
func TestRuntimeOwnerBirthInterleavingAndSingleStore(t *testing.T) {
	c, body := fixture(t)
	for _, actorFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal-first", true: "actor-first"}[actorFirst], func(t *testing.T) {
			o, e := New(opts(c, 1))
			if e != nil {
				t.Fatal(e)
			}
			defer o.Close()
			boot(t, o)
			if _, e = o.RequestBirth(o.ticket, 0, 0); e != nil {
				t.Fatal(e)
			}
			ctx := begin(t, body, 1)
			if st, e := o.Handle(o.ticket, SideActor, context(t, ctx), 1); e != nil || st.Actor.HasReply {
				t.Fatal(st, e)
			}
			first, second := SideNormal, SideActor
			if actorFirst {
				first, second = second, first
			}
			supplied := append([]byte(nil), body...)
			st, e := o.Handle(o.ticket, first, wire.Frame{Opcode: 2, Body: supplied}, 2)
			if e != nil || st.Actor.HasReply || o.Summary().Actors.NPCs != 0 {
				t.Fatal(st, e)
			}
			if actorFirst {
				if o.Summary().HeldBytes != len(body) {
					t.Fatal(o.Summary())
				}
				supplied[len(supplied)-1] ^= 1
			} else if o.Summary().HeldBytes != 0 {
				t.Fatal("normal body retained")
			}
			st, e = o.Handle(o.ticket, second, wire.Frame{Opcode: 2, Body: body}, 3)
			if e != nil || !st.Actor.HasReply || !st.HasOutbound || st.Outbound.Side != SideActor || st.Kind != "birth_committed" {
				t.Fatal(st, e)
			}
			descriptor := opts(c, 1).Spawns[0]
			request, err := descriptor.AmbientFrame()
			if err != nil || !st.HasBirth || st.Birth.Slot != 0 || st.Birth.Descriptor != descriptor || st.Birth.RequestSHA256 != sha256.Sum256(request.Body) {
				t.Fatal("birth receipt lost exact slot/descriptor/request binding", st.Birth, err)
			}
			a, ok := o.Lookup(ctx.ID)
			if !ok || a.Ref.WorldToken != 1 || a.Context.SnapshotSHA256 != sha256.Sum256(body) || o.Summary().Actors.NPCs != 1 || o.Summary().HeldBytes != 0 || o.Summary().PendingBirths != 0 {
				t.Fatal(a, o.Summary())
			}
			// Compatibility removal must NEVER retire the H4 actor, even when live.
			if _, e = o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 8, Body: []byte{0x33, 0x22, 0x11}}, 4); e != nil {
				t.Fatal(e)
			}
			if _, ok = o.Lookup(ctx.ID); !ok {
				t.Fatal("compatibility frame retired H4 life")
			}
		})
	}
}
func TestRuntimeOwnerRetireReadmitAndStaleTicket(t *testing.T) {
	c, body := fixture(t)
	o, e := New(opts(c, 1))
	if e != nil {
		t.Fatal(e)
	}
	defer o.Close()
	boot(t, o)
	var previous entity.GoActorRef
	for i := 1; i <= 12; i++ {
		if _, e = o.RequestBirth(o.ticket, 0, time.Duration(i*10)); e != nil {
			t.Fatal(e)
		}
		ctx := begin(t, body, uint64(i))
		for _, x := range []struct {
			s Side
			f wire.Frame
		}{{SideNormal, wire.Frame{Opcode: 2, Body: body}}, {SideActor, context(t, ctx)}, {SideActor, wire.Frame{Opcode: 2, Body: body}}} {
			if _, e = o.Handle(o.ticket, x.s, x.f, time.Duration(i*10)); e != nil {
				t.Fatal(e)
			}
		}
		a, _ := o.Lookup(ctx.ID)
		if a.Ref == previous {
			t.Fatal("life reused")
		}
		old := o.ticket
		old.Generation++
		before := o.Summary()
		if _, e = o.Handle(old, SideNormal, wire.Frame{}, time.Hour); !errors.Is(e, ErrStaleTicket) || o.Summary() != before {
			t.Fatal("stale peer mutated current owner", e)
		}
		ctx.Operation = wire.GoActorRetire
		ctx.Stats = wire.GoActorStatContext{}
		ctx.Revision = 2
		if st, e := o.Handle(o.ticket, SideActor, context(t, ctx), time.Duration(i*10+1)); e != nil || !st.Actor.HasReply || !st.HasRetiredRef || st.RetiredRef != a.Ref {
			t.Fatal(st, e)
		}
		if o.Summary().Actors.NPCs != 0 {
			t.Fatal("retire")
		}
		previous = a.Ref
	}
}
func TestRuntimeOwnerAmbiguityMismatchBudgetsAndCleanup(t *testing.T) {
	c, body := fixture(t)
	t.Run("ambiguity-nonconsuming", func(t *testing.T) {
		o, _ := New(opts(c, 2))
		defer o.Close()
		boot(t, o)
		if _, e := o.RequestBirth(o.ticket, 1, 0); e == nil {
			t.Fatal("wrong first-free slot")
		}
		if _, e := o.RequestBirth(o.ticket, 0, 0); e != nil {
			t.Fatal(e)
		}
		before := o.Summary()
		if _, e := o.RequestBirth(o.ticket, 1, 0); e == nil || o.Summary() != before {
			t.Fatal("ambiguous request consumed state")
		}
	})
	for _, which := range []string{"hash", "held-budget", "timeout", "EOF", "unsupported-move", "missing-begin"} {
		t.Run(which, func(t *testing.T) {
			op := opts(c, 1)
			if which == "held-budget" {
				op.MaxHeldBytes = 1
			}
			o, e := New(op)
			if e != nil {
				t.Fatal(e)
			}
			boot(t, o)
			o.RequestBirth(o.ticket, 0, 0)
			ctx := begin(t, body, 1)
			if which != "missing-begin" {
				if _, e = o.Handle(o.ticket, SideActor, context(t, ctx), 0); e != nil {
					t.Fatal(e)
				}
			}
			switch which {
			case "hash":
				o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 2, Body: body}, 0)
				bad := append([]byte(nil), body...)
				bad[50] ^= 1
				_, e = o.Handle(o.ticket, SideActor, wire.Frame{Opcode: 2, Body: bad}, 0)
			case "held-budget", "missing-begin":
				_, e = o.Handle(o.ticket, SideActor, wire.Frame{Opcode: 2, Body: body}, 0)
			case "timeout":
				e = o.Expire(o.ticket, time.Second)
			case "EOF":
				e = o.Fail(o.ticket, SideNormal)
			case "unsupported-move":
				_, e = o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 0x6, Body: []byte{1}}, 0)
			}
			if e == nil || !o.Summary().Closed || o.Summary().HeldBytes != 0 || o.Summary().PendingBirths != 0 || o.Summary().Actors.Pending != 0 || o.Summary().Actors.NPCs != 0 {
				t.Fatal(which, e, o.Summary())
			}
		})
	}
}
func TestRuntimeOwnerNormalRejectionContextExpiryAndInputOwnership(t *testing.T) {
	c, body := fixture(t)
	op := opts(c, 1)
	o, _ := New(op)
	defer o.Close()
	boot(t, o)
	request, e := o.RequestBirth(o.ticket, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	request.Opcode = 3
	if st, e := o.Handle(o.ticket, SideNormal, request, 1); e != nil || st.Kind != "birth_rejected" || o.Summary().PendingBirths != 0 {
		t.Fatal(st, e)
	}
	// A requested birth needs no raw body to expire its unanswered BEGIN.
	if _, e = o.RequestBirth(o.ticket, 0, 2); e != nil {
		t.Fatal(e)
	}
	if _, e = o.Handle(o.ticket, SideActor, context(t, begin(t, body, 1)), 2); e != nil {
		t.Fatal(e)
	}
	if e = o.Expire(o.ticket, time.Second+2); e == nil {
		t.Fatal("pending context survived")
	}
}
func FuzzRuntimeOwnerInterleaving(f *testing.F) {
	c, body := fixture(f)
	f.Add([]byte{0, 1, 2})
	f.Add([]byte{3, 255})
	f.Fuzz(func(t *testing.T, data []byte) {
		o, e := New(opts(c, 1))
		if e != nil {
			t.Fatal(e)
		}
		defer o.Close()
		boot(t, o)
		o.RequestBirth(o.ticket, 0, 0)
		ctx := context(t, begin(t, body, 1))
		o.Handle(o.ticket, SideActor, ctx, 0)
		for i, b := range data {
			if i > 12 || o.Summary().Closed {
				break
			}
			switch b % 4 {
			case 0:
				o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 2, Body: body}, time.Duration(i))
			case 1:
				o.Handle(o.ticket, SideActor, wire.Frame{Opcode: 2, Body: body}, time.Duration(i))
			case 2:
				o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 8, Body: []byte{0x33, 0x22, 0x11}}, time.Duration(i))
			case 3:
				o.Fail(o.ticket, SideActor)
			}
		}
		if s := o.Summary(); s.Actors.NPCs > 1 || s.PendingBirths > 1 || s.HeldBytes > len(body) || (s.Closed && (s.HeldBytes != 0 || s.Actors.NPCs != 0 || s.Actors.Pending != 0)) {
			t.Fatal(s)
		}
	})
}

func replaceNPCID(t testing.TB, body []byte, id uint32) []byte {
	t.Helper()
	b := append([]byte(nil), body...)
	d := wire.NewDecoder(b)
	d.Take(32)
	first := d.Pos()
	d.U24()
	d.Text()
	d.Take(4)
	second := d.Pos()
	for _, at := range []int{first, second} {
		b[at], b[at+1], b[at+2] = byte(id), byte(id>>8), byte(id>>16)
	}
	n, e := entity.DecodeNPC(b)
	if e != nil || n.ID != id {
		t.Fatal(n.ID, e)
	}
	return b
}
func TestRuntimeOwnerTwoSlotsCapacityAndUnrequestedBEGIN(t *testing.T) {
	c, body := fixture(t)
	op := opts(c, 2)
	op.Capacity = 2
	o, e := New(op)
	if e != nil {
		t.Fatal(e)
	}
	defer o.Close()
	if _, e = o.RequestBirth(o.ticket, 0, 0); e == nil || o.Summary().PendingBirths != 0 {
		t.Fatal("birth before bootstrap")
	}
	boot(t, o)
	for i := 0; i < 2; i++ {
		b := replaceNPCID(t, body, uint32(0x112233+i))
		if _, e = o.RequestBirth(o.ticket, i, time.Duration(i)); e != nil {
			t.Fatal(e)
		}
		ctx := begin(t, b, uint64(i+1))
		for _, v := range []struct {
			s Side
			f wire.Frame
		}{{SideActor, context(t, ctx)}, {SideActor, wire.Frame{Opcode: 2, Body: b}}, {SideNormal, wire.Frame{Opcode: 2, Body: b}}} {
			step, e := o.Handle(o.ticket, v.s, v.f, time.Duration(i))
			if e != nil {
				t.Fatal(step, e)
			}
			if step.Kind == "birth_committed" {
				request, err := op.Spawns[i].AmbientFrame()
				if err != nil || !step.HasBirth || step.Birth.Slot != i || step.Birth.Descriptor != op.Spawns[i] || step.Birth.RequestSHA256 != sha256.Sum256(request.Body) {
					t.Fatal("second slot reused another committed birth receipt", step.Birth, err)
				}
			} else if step.HasBirth {
				t.Fatal("uncommitted traffic published a birth receipt")
			}
		}
	}
	if o.Summary().Actors.NPCs != 2 || o.Summary().PendingBirths != 0 {
		t.Fatal(o.Summary())
	}
	before := o.Summary()
	if _, e = o.RequestBirth(o.ticket, 0, 3); e == nil || o.Summary() != before {
		t.Fatal("occupied slot consumed or closed")
	}
	// Fresh configured cohort is not permission for an unsolicited NPC BEGIN.
	other, e := New(opts(c, 1))
	if e != nil {
		t.Fatal(e)
	}
	boot(t, other)
	if _, e = other.Handle(other.ticket, SideActor, context(t, begin(t, body, 1)), 0); e == nil || !other.Summary().Closed {
		t.Fatal("unsolicited NPC context accepted")
	}
	op = opts(c, 1)
	op.Ticket.ActorEpoch++
	if _, e = New(op); e == nil {
		t.Fatal("stale bind epoch accepted")
	}
}
func TestRuntimeOwnerPlayerNeedsNoBirthAndExpiresCleanly(t *testing.T) {
	c, _ := fixture(t)
	o, e := New(opts(c, 1))
	if e != nil {
		t.Fatal(e)
	}
	defer o.Close()
	raw, e := os.ReadFile("../wire/testdata/player-fixtures.json")
	if e != nil {
		t.Fatal(e)
	}
	if sha256.Sum256(raw) != mustSHA("806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2") {
		t.Fatal("player fixture changed")
	}
	var f struct {
		Fixtures []struct {
			Name string `json:"name"`
			Body string `json:"body_hex"`
		}
	}
	if e = json.Unmarshal(raw, &f); e != nil {
		t.Fatal(e)
	}
	var b []byte
	for _, x := range f.Fixtures {
		if x.Name == "player-default" {
			b, e = hex.DecodeString(x.Body)
		}
	}
	if e != nil || len(b) == 0 {
		t.Fatal(e)
	}
	player, e := wire.DecodeUnitStatePlayer(b)
	if e != nil {
		t.Fatal(e)
	}
	ctx := wire.GoActorContext{Operation: wire.GoActorBegin, Epoch: 77, Token: 1, Revision: 1, ID: player.ID, Kind: wire.GoActorCharacter, SnapshotSHA256: sha256.Sum256(b), Stats: wire.GoActorStatContext{AggroGetterBits: math.Float32bits(100), IncomingGetterBits: math.Float32bits(100), AggroFactorBits: math.Float32bits(1), IncomingFactorBits: math.Float32bits(1)}}
	if _, e = o.Handle(o.ticket, SideActor, context(t, ctx), 0); e != nil {
		t.Fatal(e)
	}
	st, e := o.Handle(o.ticket, SideActor, wire.Frame{Opcode: 7, Body: b}, 1)
	if e != nil || !st.HasOutbound || st.Outbound.Side != SideActor || o.Summary().Actors.Players != 1 {
		t.Fatal(st, e)
	}
	if e = o.Expire(o.ticket, time.Second+2); e != nil || o.Summary().Actors.Players != 1 {
		t.Fatal("committed context expired", e)
	}
}

func TestRuntimeOwnerFactionNoticeRawWithoutLifeMutation(t *testing.T) {
	c, body := fixture(t)
	n, e := entity.DecodeNPC(body)
	if e != nil {
		t.Fatal(e)
	}
	notice := make([]byte, 12)
	notice[0], notice[1], notice[2] = byte(n.ID), byte(n.ID>>8), byte(n.ID>>16)
	binary.LittleEndian.PutUint32(notice[3:], 0xffffffff)
	binary.LittleEndian.PutUint32(notice[7:], 0x80000000)
	notice[11] = 1
	o, _ := New(opts(c, 1))
	defer o.Close()
	boot(t, o)
	o.RequestBirth(o.ticket, 0, 0)
	o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 2, Body: body}, 0)
	before := o.Summary()
	st, e := o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 0x19, Body: notice}, 0)
	if e != nil || st.Kind != "world_faction_notice" || !st.HasWorldNotice || st.HasOutbound || st.Actor.HasEvent || st.WorldNotice.FirstRaw != -1 || st.WorldNotice.SecondRaw != math.MinInt32 || o.Summary() != before {
		t.Fatal(st, e, o.Summary())
	}
	ctx := begin(t, body, 1)
	o.Handle(o.ticket, SideActor, context(t, ctx), 0)
	o.Handle(o.ticket, SideActor, wire.Frame{Opcode: 2, Body: body}, 0)
	a, _ := o.Lookup(n.ID)
	if _, e = o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 0x19, Body: notice}, 0); e != nil {
		t.Fatal(e)
	}
	b, _ := o.Lookup(n.ID)
	if a != b {
		t.Fatal("untagged faction notice changed actor life/snapshot")
	}
	t.Run("unknownWithoutBirth", func(t *testing.T) {
		q, err := New(opts(c, 1))
		if err != nil {
			t.Fatal(err)
		}
		defer q.Close()
		boot(t, q)
		unknown := append([]byte(nil), notice...)
		unknown[0], unknown[1], unknown[2] = 0xff, 0xff, 0xff
		before := q.Summary()
		st, err := q.Handle(q.ticket, SideNormal, wire.Frame{Opcode: 0x19, Body: unknown}, 0)
		if err != nil || !st.HasWorldNotice || st.WorldNotice.ID != 0xffffff || st.HasOutbound || st.Actor.HasEvent || st.CloseBoth || q.Summary() != before {
			t.Fatal(st, err, q.Summary())
		}
	})
	retire := ctx
	retire.Operation, retire.Revision = wire.GoActorRetire, 2
	retire.Stats = wire.GoActorStatContext{}
	if st, e := o.Handle(o.ticket, SideActor, context(t, retire), 0); e != nil || !st.HasOutbound {
		t.Fatal(st, e)
	}
	t.Run("lateAfterRetire", func(t *testing.T) {
		before := o.Summary()
		st, e := o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 0x19, Body: notice}, 0)
		_, exists := o.Lookup(n.ID)
		if e != nil || !st.HasWorldNotice || st.HasOutbound || st.Actor.HasEvent || st.CloseBoth || exists || before.Actors.NPCs != 0 || o.Summary() != before {
			t.Fatal(st, e, o.Summary())
		}
	})
	t.Run("newLifeSameID", func(t *testing.T) {
		if _, e := o.RequestBirth(o.ticket, 0, 0); e != nil {
			t.Fatal(e)
		}
		fresh := begin(t, body, 2)
		for _, x := range []struct {
			s Side
			f wire.Frame
		}{
			{SideNormal, wire.Frame{Opcode: 2, Body: body}},
			{SideActor, context(t, fresh)},
			{SideActor, wire.Frame{Opcode: 2, Body: body}},
		} {
			if _, e := o.Handle(o.ticket, x.s, x.f, 0); e != nil {
				t.Fatal(e)
			}
		}
		life := wire.WorldThreatLife{Token: fresh.Token, ID: fresh.ID, Kind: fresh.Kind, SnapshotSHA256: fresh.SnapshotSHA256}
		facts := wire.WorldThreatSnapshot{ZoneID: 129, InstanceID: 7, Epoch: 77, Sequence: 1, WorldRevision: 9, Baseline: true,
			Owner: life, Rows: []wire.WorldThreatRow{{Source: life, Damage: 37, Direct: -2}}}
		factsBody, e := wire.EncodeWorldThreatSnapshot(facts)
		if e != nil {
			t.Fatal(e)
		}
		if st, e := o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.WorldThreatFactsSnapshotOpcode, Body: factsBody}, 0); e != nil || !st.Actor.Event.HasWorldFacts {
			t.Fatal(st, e)
		}
		before, exists := o.Lookup(n.ID)
		summary := o.Summary()
		factsSummary := o.engine.StateEvent("before").WorldFacts
		st, e := o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 0x19, Body: notice}, 0)
		after, stillExists := o.Lookup(n.ID)
		if e != nil || !st.HasWorldNotice || st.HasOutbound || st.Actor.HasEvent || st.CloseBoth || !exists || !stillExists || before.Ref == a.Ref || before.Ref.WorldToken != 2 || before != after || o.Summary() != summary || o.engine.StateEvent("after").WorldFacts != factsSummary {
			t.Fatal("old untagged notice mutated new actor/facts", st, e, before, after)
		}
		// Exact facts replay still exposes the stored signed row after the notice.
		st, e = o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.WorldThreatFactsSnapshotOpcode, Body: factsBody}, 0)
		rows := st.Actor.Event.WorldThreatOwner.Rows
		if e != nil || !st.Actor.Event.WorldFactsReplayed || len(rows) != 1 || rows[0].Damage != 37 || rows[0].Direct != -2 {
			t.Fatal(st, e)
		}
	})
	for _, which := range []string{"short", "tail", "badbool", "zeroid"} {
		t.Run(which, func(t *testing.T) {
			bad := append([]byte(nil), notice...)
			switch which {
			case "short":
				bad = bad[:11]
			case "tail":
				bad = append(bad, 0)
			case "badbool":
				bad[11] = 2
			case "zeroid":
				clear(bad[:3])
			}
			q, _ := New(opts(c, 1))
			defer q.Close()
			boot(t, q)
			q.RequestBirth(q.ticket, 0, 0)
			q.Handle(q.ticket, SideNormal, wire.Frame{Opcode: 2, Body: body}, 0)
			if st, e := q.Handle(q.ticket, SideNormal, wire.Frame{Opcode: 0x19, Body: bad}, 0); e == nil || !st.CloseBoth || st.HasWorldNotice {
				t.Fatal(st, e)
			}
		})
	}
}
