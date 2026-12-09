package runtimeowner

import (
	"crypto/sha256"
	"math"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func aimResponseForPairLab(t *testing.T, o *Owner, pair ScenePairBindingLab, frame wire.Frame) wire.AimPairResponseLab {
	t.Helper()
	q, err := wire.DecodeAimPairRequestLab(frame.Body)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := o.CurrentScenePairLab(o.ticket, pair)
	if err != nil {
		t.Fatal(err)
	}
	shape := func(s wire.ActorObservationState, model, actor uint32) wire.AimSphereLab {
		// Independent fixed mathematical fixture: height1.5 and radius0.5,
		// scale1.25 give exact localZ1.875/radius0.625 before f32 addition.
		return wire.AimSphereLab{ModelID: model, ActorModelID: actor, DefinitionHeightWord: 0x3fc00000, DefinitionRadiusWord: 0x3f000000, XWord: math.Float32bits(s.WorldPosition[0]), YWord: math.Float32bits(s.WorldPosition[1]), ZWord: math.Float32bits(s.WorldPosition[2] + 1.875), RadiusWord: 0x3f200000, PoseDomain: 1}
	}
	return wire.AimPairResponseLab{Request: q, RequestSHA256: sha256.Sum256(frame.Body), Available: true, CasterSphere: shape(snapshot.CasterObservation.State, 10, 1), TargetSphere: shape(snapshot.TargetObservation.State, 18, 9)}
}
func receiveAimForTestLab(t *testing.T, o *Owner, r wire.AimPairResponseLab) (Step, error) {
	t.Helper()
	raw, err := wire.EncodeAimPairResponseLab(r)
	if err != nil {
		t.Fatal(err)
	}
	return o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.AimPairResponseOpcodeLab, Body: raw[:]}, 0)
}

func TestSceneAimReadCorrelatesCurrentPairWithoutActionRightsLab(t *testing.T) {
	o, npc, player, _, pair := scenePairFixtureLab(t)
	f, err := o.RequestSceneAimPairLab(o.ticket, pair, 0)
	if err != nil {
		t.Fatal(err)
	}
	if o.actionSequence != 0 || o.actionPending.active || f.Opcode != wire.AimPairRequestOpcodeLab {
		t.Fatal("read mutated action state")
	}
	if _, err = o.RequestSceneAimPairLab(o.ticket, pair, 0); err == nil {
		t.Fatal("second pending read accepted")
	}
	r := aimResponseForPairLab(t, o, pair, f)
	st, err := receiveAimForTestLab(t, o, r)
	if err != nil || !st.HasAimPairRead || !st.AimPairRead.Available || o.aimPending.active {
		t.Fatal(st, err)
	}
	value, err := o.CurrentSceneAimPairLab(o.ticket, st.AimPairRead.Binding)
	if err != nil || value.Pair.Caster != npc.Ref || value.Pair.Target != player.Ref || value.Source.Radius != .625 || value.Source.Center[2] != 5.875 {
		t.Fatal(value, err)
	}
	if _, ok := o.SceneTarget(npc.Ref); ok || o.actionSequence != 0 {
		t.Fatal("read assigned target or issued action")
	}
	if allocations := testing.AllocsPerRun(100, func() {
		if _, err := o.CurrentSceneAimPairLab(o.ticket, st.AimPairRead.Binding); err != nil {
			panic(err)
		}
	}); allocations != 0 {
		t.Fatal("per-query body copy/allocation", allocations)
	}
	observeActionLife(t, o, player, 3, 2, 1, 0)
	if v, err := o.CurrentSceneAimPairLab(o.ticket, st.AimPairRead.Binding); err == nil || v != (SceneAimPairSnapshotLab{}) {
		t.Fatal("saved Aim survived newer H4", v, err)
	}
	if _, err = receiveAimForTestLab(t, o, r); err == nil {
		t.Fatal("unsolicited replay accepted")
	}
}

func TestSceneAimReadRejectsMismatchAndInvalidProjectionLab(t *testing.T) {
	for _, mutate := range []func(*wire.AimPairResponseLab){
		func(r *wire.AimPairResponseLab) { r.Request.Sequence++ }, func(r *wire.AimPairResponseLab) { r.Request.Ticket.ControlSerial++ },
		func(r *wire.AimPairResponseLab) { r.Request.Target.SnapshotSHA256[0] ^= 1 },
		func(r *wire.AimPairResponseLab) { r.CasterSphere.ZWord++ }, func(r *wire.AimPairResponseLab) { r.TargetSphere.RadiusWord++ },
	} {
		o, _, _, _, pair := scenePairFixtureLab(t)
		f, err := o.RequestSceneAimPairLab(o.ticket, pair, 0)
		if err != nil {
			t.Fatal(err)
		}
		r := aimResponseForPairLab(t, o, pair, f)
		mutate(&r)
		request, err := wire.EncodeAimPairRequestLab(r.Request)
		if err != nil {
			t.Fatal(err)
		}
		r.RequestSHA256 = sha256.Sum256(request[:])
		if st, err := receiveAimForTestLab(t, o, r); err == nil || st.HasAimPairRead || st.AimPairRead != (SceneAimPairReadLab{}) || !o.closed || o.aimPending.active {
			t.Fatal("partial or uncorrelated Aim published", st, err)
		}
	}
}

func TestSceneAimReadUnavailableAndDelayedH4AreEmptyLab(t *testing.T) {
	for _, worldUnavailable := range []bool{true, false} {
		o, _, player, _, pair := scenePairFixtureLab(t)
		f, err := o.RequestSceneAimPairLab(o.ticket, pair, 0)
		if err != nil {
			t.Fatal(err)
		}
		r := aimResponseForPairLab(t, o, pair, f)
		if worldUnavailable {
			r.Available = false
			r.CasterSphere = wire.AimSphereLab{}
			r.TargetSphere = wire.AimSphereLab{}
		} else {
			observeActionLife(t, o, player, 3, 2, 1, 0)
		}
		st, err := receiveAimForTestLab(t, o, r)
		if err != nil || !st.HasAimPairRead || st.AimPairRead.Available || st.AimPairRead.Binding != (SceneAimPairBindingLab{}) || st.AimPairRead.Witness != pair.Witness() || o.aimPending.active {
			t.Fatal("unavailable/stale leaked shapes", st, err)
		}
	}
}

func TestSceneAimReadRetireABAAndDeadlineCloseReleasePendingLab(t *testing.T) {
	o, _, _, ctx, pair := scenePairFixtureLab(t)
	f, err := o.RequestSceneAimPairLab(o.ticket, pair, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := aimResponseForPairLab(t, o, pair, f)
	ctx.Operation, ctx.Revision, ctx.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, err = o.Handle(o.ticket, SideActor, context(t, ctx), 0); err != nil {
		t.Fatal(err)
	}
	replacement, _ := scenePlayerLife(t, o, 3)
	observeActionLife(t, o, replacement, 3, 1, 0, 0)
	st, err := receiveAimForTestLab(t, o, r)
	if err != nil || !st.HasAimPairRead || st.AimPairRead.Available {
		t.Fatal("retired pair rebound", st, err)
	}
	other, _, _, _, current := scenePairFixtureLab(t)
	if _, err = other.RequestSceneAimPairLab(other.ticket, current, 0); err != nil {
		t.Fatal(err)
	}
	d, ok := other.ActionDeadline()
	if !ok || d != other.actionTimeout {
		t.Fatal("read deadline invisible to transport", d, ok)
	}
	if err = other.Expire(other.ticket, d); err == nil || !other.closed || other.aimPending != (pendingAimPairLab{}) {
		t.Fatal("read timeout retained life/state", err)
	}
	if _, err = other.RequestSceneAimPairLab(other.ticket, current, d+time.Millisecond); err == nil {
		t.Fatal("read after close")
	}
}

func TestSceneAimNoCharacterProjectionRejectsDomainAndDeadH4Lab(t *testing.T) {
	state := wire.ActorObservationState{RuntimeWorldID: 7, CoordinateFrame: 1, HP: 100, Scale: 1, WorldPosition: [3]float32{math.Float32frombits(0x80000000), 0, 4}}
	s := wire.AimSphereLab{ModelID: 10, ActorModelID: 1, DefinitionHeightWord: 0x3fc00000, DefinitionRadiusWord: 0x3f000000, ZWord: 0x40b00000, RadiusWord: 0x3f000000, PoseDomain: 1}
	if got, err := checkedAimSphereLab(s, state, wire.GoActorNPC); err != nil || math.Float32bits(got.Center[0]) != 0 {
		t.Fatal("native signed-zero addition", got, err)
	}
	for _, mutate := range []func(*wire.ActorObservationState){func(v *wire.ActorObservationState) { v.WorldRotationRadians[0] = .1 }, func(v *wire.ActorObservationState) { v.Flags = wire.ActorObservationDead; v.HP = 0 }, func(v *wire.ActorObservationState) { v.Scale = math.MaxFloat32 }} {
		bad := state
		mutate(&bad)
		if got, err := checkedAimSphereLab(s, bad, wire.GoActorNPC); err == nil || got.Center != ([3]float32{}) || got.Radius != 0 {
			t.Fatal(got, err)
		}
	}
}
