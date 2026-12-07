package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func sceneTargetRequestFixture(kind ZoneActionKind) ZoneActionRequest {
	r := actionRequestFixture()
	r.Kind, r.Move = kind, UnitMove{}
	r.Target = SceneActionTarget{Token: 2, ID: 1698, Kind: GoActorCharacter, ObservationRevision: 7}
	if kind == SceneActionClearTarget {
		r.Target.ObservationRevision = 0
	}
	if kind == SceneActionUseBasicSkill {
		r.Target.SkillID = 2
	}
	return r
}

func TestSceneTargetLifeUnionAndACKAreExplicit(t *testing.T) {
	for _, kind := range []ZoneActionKind{SceneActionSetTarget, SceneActionClearTarget, SceneActionUseBasicSkill} {
		r := sceneTargetRequestFixture(kind)
		b, err := EncodeSceneActionRequest(r)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeSceneActionRequest(b[:])
		if err != nil || got != r {
			t.Fatal(got, err)
		}
		if binary.LittleEndian.Uint32(b[168:]) != 40 || binary.LittleEndian.Uint64(b[176:]) != r.Target.Token || binary.LittleEndian.Uint64(b[192:]) != r.Target.ObservationRevision {
			t.Fatal("target union layout")
		}
		if _, err := EncodeZoneActionRequest(r); err == nil {
			t.Fatal("H5 encoded target operation")
		}
		if _, err := DecodeZoneActionRequest(b[:]); err == nil {
			t.Fatal("H5 decoded scene operation")
		}
		a := ZoneActionAck{Ticket: r.Ticket, Sequence: r.Sequence, Kind: r.Kind, Life: r.Life, RequestSHA256: sha256.Sum256(b[:]), BaselineRevision: r.BaselineRevision, BaselineDigest: r.BaselineDigest, Status: ZoneActionApplied}
		switch kind {
		case SceneActionSetTarget:
			a.Effects = SceneActionTargetCommitted
		case SceneActionClearTarget:
			a.Effects = SceneActionTargetCleared
		case SceneActionUseBasicSkill:
			a.Effects = SceneActionSkillAccepted
		}
		ack, err := EncodeSceneActionAck(a)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := DecodeSceneActionAck(ack[:])
		if err != nil || decoded != a {
			t.Fatal(decoded, err)
		}
		if _, err := DecodeZoneActionAck(ack[:]); err == nil {
			t.Fatal("H5 accepted scene target ACK")
		}
		for _, status := range []ZoneActionStatus{ZoneActionNoChange, ZoneActionRejectedBeforeCommit} {
			a.Status, a.Effects = status, 0
			if _, err := EncodeSceneActionAck(a); err != nil {
				t.Fatal(err)
			}
		}
		for _, off := range []int{172, 189, 190, 191, 204, 215} {
			bad := b
			bad[off] = 1
			if _, err := DecodeSceneActionRequest(bad[:]); err == nil {
				t.Fatal("nonzero target reserved", off)
			}
		}
	}
	old := actionRequestFixture()
	old.Target = SceneActionTarget{Token: 2, ID: 1698}
	if _, err := EncodeZoneActionRequest(old); err == nil {
		t.Fatal("H5 silently discarded target union")
	}
}

func TestSceneTargetRejectsStaleShapeAndNoPoseOrDamageACK(t *testing.T) {
	for _, change := range []func(*ZoneActionRequest){
		func(r *ZoneActionRequest) { r.Target.Token = 0 },
		func(r *ZoneActionRequest) { r.Target.ID = r.Life.ID },
		func(r *ZoneActionRequest) { r.Target.Kind = GoActorNPC },
		func(r *ZoneActionRequest) { r.BaselineRevision = 0 },
		func(r *ZoneActionRequest) { r.Target.ObservationRevision = 0 },
		func(r *ZoneActionRequest) { r.Target.SkillID = 2 },
		func(r *ZoneActionRequest) { r.Move = actionRequestFixture().Move },
		func(r *ZoneActionRequest) { r.RemoveDelayMilliseconds = 1 },
	} {
		r := sceneTargetRequestFixture(SceneActionSetTarget)
		change(&r)
		if _, err := EncodeSceneActionRequest(r); err == nil {
			t.Fatal("invalid scene target union", r)
		}
	}
	r := sceneTargetRequestFixture(SceneActionClearTarget)
	r.Target.ObservationRevision = 1
	if _, err := EncodeSceneActionRequest(r); err == nil {
		t.Fatal("clear must bind recorded prior key")
	}
	r = sceneTargetRequestFixture(SceneActionUseBasicSkill)
	r.Target.SkillID = 0
	if _, err := EncodeSceneActionRequest(r); err == nil {
		t.Fatal("basic skill must be explicit")
	}
	r = sceneTargetRequestFixture(SceneActionSetTarget)
	a := ZoneActionAck{Ticket: r.Ticket, Sequence: r.Sequence, Kind: r.Kind, Life: r.Life, BaselineRevision: r.BaselineRevision, Status: ZoneActionApplied, Effects: SceneActionTargetCommitted}
	for _, change := range []func(*ZoneActionAck){
		func(a *ZoneActionAck) { a.Effects = SceneActionSkillAccepted },
		func(a *ZoneActionAck) { a.WorldPosition[0] = 1 },
		func(a *ZoneActionAck) { a.Rotation[2] = 1 },
		func(a *ZoneActionAck) { a.BaselineRevision = 0 },
	} {
		bad := a
		change(&bad)
		if _, err := EncodeSceneActionAck(bad); err == nil {
			t.Fatal("target ACK has no pose/damage arm", bad)
		}
	}
}

func TestScenePairBaselineBindsBothOrderedFullLifeObservations(t *testing.T) {
	n := sha256.Sum256([]byte("NPC H5 baseline"))
	p := sha256.Sum256([]byte("Player H5 baseline"))
	want := sha256.Sum256(append(append([]byte("AA10ZSB1"), n[:]...), p[:]...))
	if ScenePairBaselineDigest(n, p) != want || ScenePairBaselineDigest(p, n) == want {
		t.Fatal("ordered pair baseline domain")
	}
	n[0] ^= 1
	if ScenePairBaselineDigest(n, p) == want {
		t.Fatal("changed NPC life/state not bound")
	}
}

func TestScenePlayerBaselineExtendsKindWithoutRelaxingH5(t *testing.T) {
	r := actionRequestFixture()
	state := ActorObservationState{RuntimeWorldID: 7, CoordinateFrame: 1, Scale: 1, HP: 100, WorldPosition: [3]float32{10, 20, 30}}
	base, err := EncodeZoneActionBaseline(77, 129, 7, r.Life, 1, state)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := SceneActorBaselineDigest(77, 129, 7, r.Life, 1, state)
	if err != nil || digest != sha256.Sum256(base[:]) {
		t.Fatal("NPC bytes changed", err)
	}
	r.Life.Kind = GoActorCharacter
	if _, err := EncodeZoneActionBaseline(77, 129, 7, r.Life, 1, state); err == nil {
		t.Fatal("H5 admitted Player baseline")
	}
	digest, err = SceneActorBaselineDigest(77, 129, 7, r.Life, 1, state)
	base[36] = 0
	if err != nil || digest != sha256.Sum256(base[:]) {
		t.Fatal("Scene full Player life baseline", err)
	}
}
