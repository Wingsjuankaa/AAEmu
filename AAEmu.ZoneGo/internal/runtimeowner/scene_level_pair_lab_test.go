package runtimeowner

import (
	"crypto/sha256"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
	"time"
)

func levelResponseForPairLab(t *testing.T, o *Owner, p ScenePairBindingLab, f wire.Frame) wire.LevelPairResponseLab {
	t.Helper()
	q, e := wire.DecodeLevelPairRequestLab(f.Body)
	if e != nil {
		t.Fatal(e)
	}
	return wire.LevelPairResponseLab{Request: q, RequestSHA256: sha256.Sum256(f.Body), Available: true, Value: wire.LevelPairValueLab{Domain: 1, Caster: 8, Target: 55}}
}
func receiveLevelForTestLab(t *testing.T, o *Owner, r wire.LevelPairResponseLab) (Step, error) {
	t.Helper()
	b, e := wire.EncodeLevelPairResponseLab(r)
	if e != nil {
		t.Fatal(e)
	}
	return o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.LevelPairResponseOpcodeLab, Body: b[:]}, 0)
}
func TestSceneLevelReadCorrelatesCurrentPairWithoutActionRightsLab(t *testing.T) {
	o, npc, player, _, pair := scenePairFixtureLab(t)
	f, err := o.RequestSceneLevelPairLab(o.ticket, pair, 0)
	if err != nil {
		t.Fatal(err)
	}
	if o.actionSequence != 0 || o.actionPending.active || f.Opcode != wire.LevelPairRequestOpcodeLab {
		t.Fatal("read mutated action state")
	}
	if _, err = o.RequestSceneLevelPairLab(o.ticket, pair, 0); err == nil {
		t.Fatal("second pending read accepted")
	}
	r := levelResponseForPairLab(t, o, pair, f)
	st, err := receiveLevelForTestLab(t, o, r)
	if err != nil || !st.HasLevelPairRead || !st.LevelPairRead.Available || o.levelPending.active {
		t.Fatal(st, err)
	}
	value, err := o.CurrentSceneLevelPairLab(o.ticket, st.LevelPairRead.Binding)
	if err != nil || value.Pair.Caster != npc.Ref || value.Pair.Target != player.Ref || value.Value != (wire.LevelPairValueLab{Domain: 1, Caster: 8, Target: 55}) {
		t.Fatal(value, err)
	}
	if _, ok := o.SceneTarget(npc.Ref); ok || o.actionSequence != 0 {
		t.Fatal("read assigned target or issued action")
	}
	if allocations := testing.AllocsPerRun(100, func() {
		if _, err := o.CurrentSceneLevelPairLab(o.ticket, st.LevelPairRead.Binding); err != nil {
			panic(err)
		}
	}); allocations != 0 {
		t.Fatal("per-query body copy/allocation", allocations)
	}
	observeActionLife(t, o, player, 3, 2, 1, 0)
	if v, err := o.CurrentSceneLevelPairLab(o.ticket, st.LevelPairRead.Binding); err == nil || v != (SceneLevelPairSnapshotLab{}) {
		t.Fatal("saved Level survived newer H4", v, err)
	}
	if _, err = receiveLevelForTestLab(t, o, r); err == nil {
		t.Fatal("unsolicited replay accepted")
	}
}

func TestSceneLevelReadRejectsMismatchAndInvalidProjectionLab(t *testing.T) {
	for _, mutate := range []func(*wire.LevelPairResponseLab){
		func(r *wire.LevelPairResponseLab) { r.Request.Sequence++ }, func(r *wire.LevelPairResponseLab) { r.Request.Ticket.ControlSerial++ },
		func(r *wire.LevelPairResponseLab) { r.Request.Target.SnapshotSHA256[0] ^= 1 },
		func(r *wire.LevelPairResponseLab) { r.Request.CasterRevision++ },
	} {
		o, _, _, _, pair := scenePairFixtureLab(t)
		f, err := o.RequestSceneLevelPairLab(o.ticket, pair, 0)
		if err != nil {
			t.Fatal(err)
		}
		r := levelResponseForPairLab(t, o, pair, f)
		mutate(&r)
		request, err := wire.EncodeLevelPairRequestLab(r.Request)
		if err != nil {
			t.Fatal(err)
		}
		r.RequestSHA256 = sha256.Sum256(request[:])
		if st, err := receiveLevelForTestLab(t, o, r); err == nil || st.HasLevelPairRead || st.LevelPairRead != (SceneLevelPairReadLab{}) || !o.closed || o.levelPending.active {
			t.Fatal("partial or uncorrelated levels published", st, err)
		}
	}
}

func TestSceneLevelReadUnavailableAndDelayedH4AreEmptyLab(t *testing.T) {
	for _, worldUnavailable := range []bool{true, false} {
		o, _, player, _, pair := scenePairFixtureLab(t)
		f, err := o.RequestSceneLevelPairLab(o.ticket, pair, 0)
		if err != nil {
			t.Fatal(err)
		}
		r := levelResponseForPairLab(t, o, pair, f)
		if worldUnavailable {
			r.Available = false
			r.Value = wire.LevelPairValueLab{}
		} else {
			observeActionLife(t, o, player, 3, 2, 1, 0)
		}
		st, err := receiveLevelForTestLab(t, o, r)
		if err != nil || !st.HasLevelPairRead || st.LevelPairRead.Available || st.LevelPairRead.Binding != (SceneLevelPairBindingLab{}) || st.LevelPairRead.Witness != pair.Witness() || o.levelPending.active {
			t.Fatal("unavailable/stale leaked levels", st, err)
		}
	}
}

func TestSceneLevelReadRetireABAAndDeadlineCloseReleasePendingLab(t *testing.T) {
	o, _, _, ctx, pair := scenePairFixtureLab(t)
	f, err := o.RequestSceneLevelPairLab(o.ticket, pair, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := levelResponseForPairLab(t, o, pair, f)
	ctx.Operation, ctx.Revision, ctx.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, err = o.Handle(o.ticket, SideActor, context(t, ctx), 0); err != nil {
		t.Fatal(err)
	}
	replacement, _ := scenePlayerLife(t, o, 3)
	observeActionLife(t, o, replacement, 3, 1, 0, 0)
	st, err := receiveLevelForTestLab(t, o, r)
	if err != nil || !st.HasLevelPairRead || st.LevelPairRead.Available {
		t.Fatal("retired pair rebound", st, err)
	}
	other, _, _, _, current := scenePairFixtureLab(t)
	if _, err = other.RequestSceneLevelPairLab(other.ticket, current, 0); err != nil {
		t.Fatal(err)
	}
	d, ok := other.ActionDeadline()
	if !ok || d != other.actionTimeout {
		t.Fatal("read deadline invisible to transport", d, ok)
	}
	if err = other.Expire(other.ticket, d); err == nil || !other.closed || other.levelPending != (pendingLevelPairLab{}) {
		t.Fatal("read timeout retained life/state", err)
	}
	if _, err = other.RequestSceneLevelPairLab(other.ticket, current, d+time.Millisecond); err == nil {
		t.Fatal("read after close")
	}
}
