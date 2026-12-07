package actorpeer

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
)

func TestEngineValueOnlyCommitReplyAndClose(t *testing.T) {
	o := testOptions()
	x, e := NewEngine(EngineOptions{Request: o.Hello, Ack: testACK(o), Capacity: o.Capacity})
	if e != nil {
		t.Fatal(e)
	}
	body := testPlayer(t)
	p, e := wire.DecodeUnitStatePlayer(body)
	if e != nil {
		t.Fatal(e)
	}
	c := testBegin(body, p.ID, wire.GoActorCharacter, 1)
	s, e := x.Apply(contextFrame(t, c), false)
	if e != nil || s.HasReply || s.HasEvent || x.Summary().Pending != 1 {
		t.Fatal(s, e)
	}
	s, e = x.Apply(wire.Frame{Opcode: 7, Body: body}, true)
	if e != nil || !s.HasReply || !s.HasEvent || !s.Event.HasActor || s.Reply.Opcode != wire.GoActorReceiptOpcode {
		t.Fatal(s, e)
	}
	ack, e := wire.DecodeGoActorReceipt(s.Reply.Body)
	if e != nil || ack.ID != p.ID || s.ReplyID() != p.ID {
		t.Fatal(ack, e)
	}
	original := append([]byte(nil), s.Reply.Body...)
	c.Operation = wire.GoActorRetire
	c.Stats = wire.GoActorStatContext{}
	c.Revision = 2
	last, e := x.Apply(contextFrame(t, c), false)
	if e != nil || !last.HasReply || last.HasEvent || x.Summary().Players != 0 {
		t.Fatal(last, e)
	}
	for i, b := range original {
		if s.Reply.Body[i] != b {
			t.Fatal("reply aliases next output")
		}
	}
	if _, e = x.Apply(wire.Frame{Opcode: 0xffff}, false); e == nil || !x.Summary().Closed {
		t.Fatal("failure did not close", e)
	}
	if event := x.StateEvent(EventClosed); !event.Summary.Closed || event.Summary.Pending != 0 {
		t.Fatal(event)
	}
}
func TestEngineH4NilDiagnosticsAndClaimGuards(t *testing.T) {
	o := observationOptions()
	o.NPCPool = testPool(t)
	bad := testACK(o)
	bad.Features = wire.GoActorFeaturesV1
	if _, e := NewEngine(EngineOptions{Request: o.Hello, Ack: bad, Capacity: o.Capacity, NPCPool: o.NPCPool, WorldFacts: o.WorldFacts}); e == nil {
		t.Fatal("mismatched exact profile")
	}
	x, e := NewEngine(EngineOptions{Request: o.Hello, Ack: testACK(o), Capacity: o.Capacity, NPCPool: o.NPCPool, WorldFacts: o.WorldFacts})
	if e != nil {
		t.Fatal(e)
	}
	defer x.Close()
	b := testNPC(t)
	n := testBegin(b, 0x112233, wire.GoActorNPC, 1)
	if _, e = x.Apply(contextFrame(t, n), false); e != nil {
		t.Fatal(e)
	}
	if s, e := x.Apply(wire.Frame{Opcode: 2, Body: b}, false); e != nil || !s.HasReply || s.HasEvent || x.Summary().NPCs != 1 {
		t.Fatal(s, e)
	}
	// Wrong opcode must close the claimed Registry/core, not return a rejection ACK.
	if s, e := x.Apply(wire.Frame{Opcode: 0xffff}, false); e == nil || s.HasReply || !x.Summary().Closed || o.NPCPool.Summary().Live != 0 {
		t.Fatal(s, e)
	}
}
