package runtimeowner

import (
	"crypto/sha256"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestScenePostureUsesCurrentFullLifePendingAndObservationWithoutFabricationLab(t *testing.T) {
	o, _, npc, _ := mobilityOwner(t)
	defer o.Close()
	before, _ := o.SceneObservation(npc.Ref)
	stale := npc.Ref
	stale.Generation++
	if _, err := o.RequestSceneDefaultPostureLab(o.ticket, stale, false, 0); err == nil {
		t.Fatal("stale local life admitted")
	}
	f, err := o.RequestSceneDefaultPostureLab(o.ticket, npc.Ref, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, err := wire.DecodeSceneActionRequest(f.Body)
	if err != nil || r.Life != actorWireLife(npc) || r.BaselineRevision != before.WorldStateRevision || r.DefaultPostureEnabled {
		t.Fatal("unfenced request", err)
	}
	if _, err = o.RequestSceneDefaultPostureLab(o.ticket, npc.Ref, true, 0); err == nil {
		t.Fatal("second action admitted while pending")
	}
	a := wire.ZoneActionAck{Ticket: r.Ticket, Sequence: r.Sequence, Kind: r.Kind, Life: r.Life, RequestSHA256: sha256.Sum256(f.Body),
		BaselineRevision: r.BaselineRevision, BaselineDigest: r.BaselineDigest, Status: wire.ZoneActionApplied, Effects: wire.SceneActionPostureCommitted}
	b, err := wire.EncodeSceneActionAck(a)
	if err != nil {
		t.Fatal(err)
	}
	ack := wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: b[:]}
	st, err := o.Handle(o.ticket, SideActor, ack, 0)
	if err != nil || !st.HasActionAck || st.ActionActorRef != npc.Ref || o.actionPending.active {
		t.Fatal("correlation failed", err)
	}
	after, _ := o.SceneObservation(npc.Ref)
	if after != before {
		t.Fatal("ACK fabricated authoritative observation")
	}
	if st, err = o.Handle(o.ticket, SideActor, ack, 0); err != nil || !st.ActionReplayed {
		t.Fatal("receipt replay", err)
	}
	f, err = o.RequestSceneDefaultPostureLab(o.ticket, npc.Ref, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, err = wire.DecodeSceneActionRequest(f.Body)
	if err != nil {
		t.Fatal(err)
	}
	bad := a
	bad.Sequence, bad.RequestSHA256 = r.Sequence, sha256.Sum256(f.Body)
	bad.Life.SnapshotSHA256[31] ^= 1
	b, err = wire.EncodeSceneActionAck(bad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: b[:]}, 0); err == nil {
		t.Fatal("wrong full snapshot receipt accepted")
	}
	if _, err = o.RequestSceneDefaultPostureLab(o.ticket, npc.Ref, true, 0); err == nil {
		t.Fatal("bad receipt did not fail-close")
	}
	o.Close()
	if _, err = o.RequestSceneDefaultPostureLab(o.ticket, npc.Ref, true, 0); err == nil {
		t.Fatal("closed owner emitted posture")
	}
}
