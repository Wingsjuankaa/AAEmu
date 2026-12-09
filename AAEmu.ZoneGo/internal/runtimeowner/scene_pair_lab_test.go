package runtimeowner

import (
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func scenePairFixtureLab(t *testing.T) (*Owner, entity.GoActorView, entity.GoActorView, wire.GoActorContext, ScenePairBindingLab) {
	t.Helper()
	o, _, npc, _ := mobilityOwner(t)
	t.Cleanup(o.Close)
	player, ctx := scenePlayerLife(t, o, 2)
	observeActionLife(t, o, player, 2, 1, 0, 0)
	pair, err := o.CaptureScenePairLab(o.ticket, npc.Ref, player.Ref)
	if err != nil {
		t.Fatal(err)
	}
	return o, npc, player, ctx, pair
}

func TestScenePairCurrentWitnessUsesBothLivesAndDetachedH4Lab(t *testing.T) {
	o, npc, player, _, pair := scenePairFixtureLab(t)
	before := o.actionSequence
	w := pair.Witness()
	bound, err := o.BindScenePairWitnessLab(o.ticket, w)
	if err != nil || bound != pair {
		t.Fatal("current World witness not bound", bound, err)
	}
	snapshot, err := o.CurrentScenePairLab(o.ticket, bound)
	if err != nil || snapshot.Caster != npc.Ref || snapshot.Target != player.Ref || snapshot.Witness != w || snapshot.CasterObservation.WorldStateRevision != 1 || snapshot.TargetObservation.WorldStateRevision != 1 {
		t.Fatal(snapshot, err)
	}
	snapshot.CasterObservation.State.HP = 0
	snapshot.TargetObservation.State.WorldPosition[0]++
	snapshot.Witness.Available = false
	current, err := o.CurrentScenePairLab(o.ticket, pair)
	if err != nil || current.CasterObservation.State.HP != 100 || current.TargetObservation.State.WorldPosition[0] != 1024 || !current.Witness.Available {
		t.Fatal("snapshot aliased canonical state", current, err)
	}
	if o.actionSequence != before {
		t.Fatal("read capture mutated actions")
	}
	if _, ok := o.SceneTarget(npc.Ref); ok {
		t.Fatal("read capture assigned target")
	}
}

func TestScenePairRejectsUnavailableTamperedAndWrongRoleWitnessLab(t *testing.T) {
	o, _, _, _, pair := scenePairFixtureLab(t)
	w := pair.Witness()
	for _, change := range []func(*ScenePairWitnessLab){
		func(v *ScenePairWitnessLab) { v.Available = false }, func(v *ScenePairWitnessLab) { v.Caster.Token++ }, func(v *ScenePairWitnessLab) { v.Target.Token++ },
		func(v *ScenePairWitnessLab) { v.Caster.SnapshotSHA256[0] ^= 1 }, func(v *ScenePairWitnessLab) { v.Target.SnapshotSHA256[0] ^= 1 },
		func(v *ScenePairWitnessLab) { v.CasterRevision = 0 }, func(v *ScenePairWitnessLab) { v.TargetRevision++ }, func(v *ScenePairWitnessLab) { v.PairBaselineDigest[0] ^= 1 },
		func(v *ScenePairWitnessLab) { v.Caster, v.Target = v.Target, v.Caster }, func(v *ScenePairWitnessLab) { v.Target = v.Caster },
	} {
		bad := w
		change(&bad)
		if bound, err := o.BindScenePairWitnessLab(o.ticket, bad); err == nil || bound != (ScenePairBindingLab{}) {
			t.Fatal("unqualified witness published", bad, bound, err)
		}
	}
	stale := o.ticket
	stale.ActorEpoch++
	if bound, err := o.BindScenePairWitnessLab(stale, w); err == nil || bound != (ScenePairBindingLab{}) {
		t.Fatal(bound, err)
	}
	if snapshot, err := o.CurrentScenePairLab(o.ticket, ScenePairBindingLab{}); err == nil || snapshot != (ScenePairSnapshotLab{}) {
		t.Fatal(snapshot, err)
	}
}

func TestScenePairRevisionAdvanceAndRetirementInvalidateBeforeReuseLab(t *testing.T) {
	o, _, player, ctx, pair := scenePairFixtureLab(t)
	//Identical pose/HP, newer accepted H4 revision: saved pair must expire.
	observeActionLife(t, o, player, 3, 2, 1, 0)
	if snapshot, err := o.CurrentScenePairLab(o.ticket, pair); err == nil || snapshot != (ScenePairSnapshotLab{}) {
		t.Fatal("revision aliased equal values", snapshot, err)
	}
	if _, err := o.BindScenePairWitnessLab(o.ticket, pair.Witness()); err == nil {
		t.Fatal("old witness rebound")
	}
	current, err := o.CaptureScenePairLab(o.ticket, pair.caster, pair.target)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Operation, ctx.Revision, ctx.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, err = o.Handle(o.ticket, SideActor, context(t, ctx), 0); err != nil {
		t.Fatal(err)
	}
	replacement, _ := scenePlayerLife(t, o, 3)
	observeActionLife(t, o, replacement, 4, 1, 0, 0)
	if replacement.Ref.ID != player.Ref.ID || replacement.Ref == player.Ref {
		t.Fatal("ABA fixture did not reuse ID", replacement.Ref, player.Ref)
	}
	if snapshot, err := o.CurrentScenePairLab(o.ticket, current); err == nil || snapshot != (ScenePairSnapshotLab{}) {
		t.Fatal("retired life rebound by ID", snapshot, err)
	}
	if _, err := o.BindScenePairWitnessLab(o.ticket, current.Witness()); err == nil {
		t.Fatal("retired World handle rebound")
	}
	if _, err := o.CaptureScenePairLab(o.ticket, pair.caster, replacement.Ref); err != nil {
		t.Fatal("new exact life unavailable", err)
	}
}

func TestScenePairOwnerSessionCloseAndZeroAllocationLab(t *testing.T) {
	o, _, _, _, pair := scenePairFixtureLab(t)
	if n := testing.AllocsPerRun(100, func() {
		if _, err := o.CurrentScenePairLab(o.ticket, pair); err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatal("per-read pair allocation", n)
	}
	other, npc, player, _, _ := scenePairFixtureLab(t)
	if other.ticket != o.ticket {
		t.Fatal("fixture must isolate local session with equal World ticket")
	}
	if _, err := other.CurrentScenePairLab(other.ticket, pair); err == nil {
		t.Fatal("binding crossed local owner session")
	}
	if _, err := other.CaptureScenePairLab(other.ticket, npc.Ref, player.Ref); err != nil {
		t.Fatal(err)
	}
	o.Close()
	if snapshot, err := o.CurrentScenePairLab(o.ticket, pair); err == nil || snapshot != (ScenePairSnapshotLab{}) {
		t.Fatal("closed owner returned pair", snapshot, err)
	}
}
