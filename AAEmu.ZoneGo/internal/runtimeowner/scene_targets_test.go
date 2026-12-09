package runtimeowner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func scenePlayerLife(t testing.TB, o *Owner, token uint64) (entity.GoActorView, wire.GoActorContext) {
	t.Helper()
	raw, err := os.ReadFile("../wire/testdata/player-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Fixtures []struct {
			Hex string `json:"body_hex"`
		}
	}
	if err = json.Unmarshal(raw, &input); err != nil || len(input.Fixtures) != 11 {
		t.Fatal(err)
	}
	body, err := hex.DecodeString(input.Fixtures[0].Hex)
	if err != nil {
		t.Fatal(err)
	}
	p, err := wire.DecodeUnitStatePlayer(body)
	if err != nil {
		t.Fatal(err)
	}
	c := wire.GoActorContext{Epoch: 77, Token: token, Revision: 1, ID: p.ID, Kind: wire.GoActorCharacter, Operation: wire.GoActorBegin, SnapshotSHA256: sha256.Sum256(body)}
	for _, f := range []wire.Frame{context(t, c), {Opcode: 7, Body: body}} {
		if _, err = o.Handle(o.ticket, SideActor, f, 0); err != nil {
			t.Fatal(err)
		}
	}
	a, ok := o.Lookup(p.ID)
	if !ok {
		t.Fatal("current Player absent")
	}
	return a, c
}

func acknowledgeSceneAction(t testing.TB, o *Owner, f wire.Frame) wire.Frame {
	t.Helper()
	r, err := wire.DecodeSceneActionRequest(f.Body)
	if err != nil {
		t.Fatal(err)
	}
	a := wire.ZoneActionAck{Ticket: r.Ticket, Sequence: r.Sequence, Kind: r.Kind, Life: r.Life, RequestSHA256: sha256.Sum256(f.Body), BaselineRevision: r.BaselineRevision, BaselineDigest: r.BaselineDigest, Status: wire.ZoneActionApplied}
	switch r.Kind {
	case wire.SceneActionSetTarget:
		a.Effects = wire.SceneActionTargetCommitted
	case wire.SceneActionClearTarget:
		a.Effects = wire.SceneActionTargetCleared
	case wire.SceneActionUseBasicSkill:
		a.Effects = wire.SceneActionSkillAccepted
	}
	b, err := wire.EncodeSceneActionAck(a)
	if err != nil {
		t.Fatal(err)
	}
	ack := wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: b[:]}
	if _, err = o.Handle(o.ticket, SideActor, ack, 0); err != nil {
		t.Fatal(err)
	}
	return ack
}

func TestSceneTargetRequestsBindBothLivesAndOnlyReceiptMetadata(t *testing.T) {
	o, _, npc, mobility := mobilityOwner(t)
	defer o.Close()
	player, _ := scenePlayerLife(t, o, 2)
	if _, err := o.RequestSceneTarget(o.ticket, npc.Ref, player.Ref, 0); err == nil {
		t.Fatal("target without H4 observation")
	}
	observeActionLife(t, o, player, 2, 1, 0, 0)
	beforeNPC, _ := o.engine.Observation(npc.Ref)
	beforePlayer, _ := o.engine.Observation(player.Ref)
	f, err := o.RequestSceneTarget(o.ticket, npc.Ref, player.Ref, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, err := wire.DecodeSceneActionRequest(f.Body)
	if err != nil {
		t.Fatal(err)
	}
	_, _, nd, _ := o.sceneBaseline(npc.Ref)
	_, _, pd, _ := o.sceneBaseline(player.Ref)
	if r.BaselineDigest != wire.ScenePairBaselineDigest(nd, pd) || r.Target.Token != player.Ref.WorldToken || r.Target.ObservationRevision != 1 {
		t.Fatal("pair baseline not frozen")
	}
	if _, ok := o.SceneTarget(npc.Ref); ok {
		t.Fatal("proposal assigned target before World receipt")
	}
	if _, err := o.RequestRemove(o.ticket, npc.Ref, 0, 0); err == nil {
		t.Fatal("second action while target pending")
	}
	ack := acknowledgeSceneAction(t, o, f)
	if target, ok := o.SceneTarget(npc.Ref); !ok || target != player.Ref {
		t.Fatal("exact target receipt missing")
	}
	if st, err := o.Handle(o.ticket, SideActor, ack, 0); err != nil || !st.ActionReplayed {
		t.Fatal("target ACK replay", st, err)
	}
	if _, err := o.Handle(o.ticket, SideActor, mobilityFrame(t, mobility), 0); err != nil {
		t.Fatal(err)
	}
	if target, ok := o.SceneTarget(npc.Ref); !ok || target != player.Ref {
		t.Fatal("mobility replaced target metadata")
	}
	f, err = o.RequestSceneBasicSkill(o.ticket, npc.Ref, player.Ref, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	acknowledgeSceneAction(t, o, f)
	afterNPC, _ := o.engine.Observation(npc.Ref)
	afterPlayer, _ := o.engine.Observation(player.Ref)
	if beforeNPC != afterNPC || beforePlayer != afterPlayer {
		t.Fatal("target/skill ACK changed authoritative H4 or HP")
	}
	stale := player.Ref
	stale.Generation++
	if _, err = o.RequestSceneBasicSkill(o.ticket, npc.Ref, stale, 2, 0); err == nil {
		t.Fatal("stale counterpart accepted")
	}
}

func TestSceneClearRetiredCounterpartAndOldNPCReceiptCannotRetargetNewLife(t *testing.T) {
	o, body, npc, _ := mobilityOwner(t)
	defer o.Close()
	player, contextPlayer := scenePlayerLife(t, o, 2)
	observeActionLife(t, o, player, 2, 1, 0, 0)
	f, err := o.RequestSceneTarget(o.ticket, npc.Ref, player.Ref, 0)
	if err != nil {
		t.Fatal(err)
	}
	acknowledgeSceneAction(t, o, f)
	contextPlayer.Operation, contextPlayer.Revision, contextPlayer.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, err = o.Handle(o.ticket, SideActor, context(t, contextPlayer), 0); err != nil {
		t.Fatal(err)
	}
	if _, err = o.RequestSceneBasicSkill(o.ticket, npc.Ref, player.Ref, 2, 0); err == nil {
		t.Fatal("retired target could be attacked")
	}
	f, err = o.RequestSceneClearTarget(o.ticket, npc.Ref, player.Ref, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := wire.DecodeSceneActionRequest(f.Body)
	_, _, nd, _ := o.sceneBaseline(npc.Ref)
	if r.Target.ObservationRevision != 0 || r.BaselineDigest != nd {
		t.Fatal("clear invented retired Player observation")
	}
	acknowledgeSceneAction(t, o, f)
	if _, ok := o.SceneTarget(npc.Ref); ok {
		t.Fatal("clear receipt left target metadata")
	}
	newPlayer, _ := scenePlayerLife(t, o, 3)
	observeActionLife(t, o, newPlayer, 3, 1, 0, 0)
	f, err = o.RequestSceneTarget(o.ticket, npc.Ref, newPlayer.Ref, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := begin(t, body, 1)
	c.Operation, c.Revision, c.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, err = o.Handle(o.ticket, SideActor, context(t, c), 0); err != nil {
		t.Fatal(err)
	}
	spawnActionLife(t, o, body, 4, 0)
	current, _ := o.Lookup(npc.Ref.ID)
	acknowledgeSceneAction(t, o, f)
	if _, ok := o.SceneTarget(current.Ref); ok {
		t.Fatal("old NPC target ACK retargeted replacement life")
	}
}

func TestSceneTargetAndBasicFreezeCurrentThreatRevision(t *testing.T) {
	o, _, npc, _ := mobilityOwner(t)
	defer o.Close()
	player, _ := scenePlayerLife(t, o, 2)
	observeActionLife(t, o, player, 2, 1, 0, 0)
	facts := wire.WorldThreatSnapshot{ZoneID: 129, InstanceID: 7, Epoch: 77, Sequence: 1, WorldRevision: 9, Baseline: true,
		Owner: actorWireLife(npc), Rows: []wire.WorldThreatRow{{Source: actorWireLife(player), Damage: 20}}}
	apply := func() {
		t.Helper()
		b, e := wire.EncodeWorldThreatSnapshot(facts)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.WorldThreatFactsSnapshotOpcode, Body: b}, 0); e != nil {
			t.Fatal(e)
		}
	}
	apply()
	f, e := o.RequestSceneTarget(o.ticket, npc.Ref, player.Ref, 0)
	if e != nil {
		t.Fatal(e)
	}
	r, e := wire.DecodeSceneActionRequest(f.Body)
	if e != nil || r.Target.ThreatRevision != 9 || string(f.Body[:8]) != "AA10ZSR2" {
		t.Fatal(r, e)
	}
	frozen := o.actionPending
	// Fresh H3 input while the request is pending cannot rewrite its digest or
	// advance acknowledged attention before the original correlated receipt.
	facts.Sequence = 2
	facts.PreviousRevision = 9
	facts.WorldRevision = 10
	facts.Baseline = false
	facts.Rows[0].Damage = 40
	apply()
	if o.actionPending != frozen {
		t.Fatal("H3 update rewrote pending request")
	}
	if _, ok := o.SceneTarget(npc.Ref); ok {
		t.Fatal("facts selected attention before World ACK")
	}
	acknowledgeSceneAction(t, o, f)
	f, e = o.RequestSceneBasicSkill(o.ticket, npc.Ref, player.Ref, 2, 0)
	if e != nil {
		t.Fatal(e)
	}
	r, e = wire.DecodeSceneActionRequest(f.Body)
	if e != nil || r.Target.ThreatRevision != 10 {
		t.Fatal(r, e)
	}
	acknowledgeSceneAction(t, o, f)
	f, e = o.RequestSceneClearTarget(o.ticket, npc.Ref, player.Ref, 0)
	if e != nil {
		t.Fatal(e)
	}
	r, e = wire.DecodeSceneActionRequest(f.Body)
	if e != nil || r.Target.ThreatRevision != 0 || string(f.Body[:8]) != "AA10ZSR1" {
		t.Fatal("Clear must remain valid after source retirement", r, e)
	}
}
