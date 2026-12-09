package runtimeowner

import (
	"crypto/sha256"
	"fmt"
	"math"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type pendingAimPairLab struct {
	active   bool
	deadline time.Duration
	request  wire.AimPairRequestLab
	digest   [32]byte
	pair     ScenePairBindingLab
}

// Only a matching response to this owner's read may create this value. It is
// rechecked against both exact local lives and H4 revisions on every use.
// World qualified its model/pose at capture; this is not a lock on World state.
type SceneAimPairBindingLab struct {
	pair           ScenePairBindingLab
	caster, target wire.AimSphereLab
}

type SceneAimPairReadLab struct {
	Witness   ScenePairWitnessLab
	Available bool
	Binding   SceneAimPairBindingLab
}

type SceneAimPairSnapshotLab struct {
	Pair                     ScenePairSnapshotLab
	Source, Target           entity.AIAimSphereLab
	CasterFacts, TargetFacts wire.AimSphereLab
}

func (o *Owner) RequestSceneAimPairLab(t Ticket, pair ScenePairBindingLab, now time.Duration) (wire.Frame, error) {
	if err := o.check(t, now); err != nil {
		return wire.Frame{}, err
	}
	if o.aimPending.active || o.aimSequence == wire.GoActorMaxCounter || now > time.Duration(math.MaxInt64)-o.actionTimeout {
		return wire.Frame{}, ErrOwner
	}
	current, err := o.CurrentScenePairLab(t, pair)
	if err != nil {
		return wire.Frame{}, err
	}
	w := current.Witness
	q := wire.AimPairRequestLab{Ticket: t.actionTicket(), Sequence: o.aimSequence + 1, Caster: w.Caster, Target: w.Target, CasterRevision: w.CasterRevision, TargetRevision: w.TargetRevision, PairBaselineDigest: w.PairBaselineDigest}
	b, err := wire.EncodeAimPairRequestLab(q)
	if err != nil {
		return wire.Frame{}, err
	}
	o.aimSequence = q.Sequence
	o.aimPending = pendingAimPairLab{active: true, deadline: now + o.actionTimeout, request: q, digest: sha256.Sum256(b[:]), pair: pair}
	return wire.Frame{Opcode: wire.AimPairRequestOpcodeLab, Body: b[:]}, nil
}

func (o *Owner) receiveSceneAimPairLab(frame wire.Frame) (Step, error) {
	var zero Step
	if len(o.sceneSlots) == 0 {
		return zero, ErrOwner
	}
	r, err := wire.DecodeAimPairResponseLab(frame.Body)
	if err != nil {
		return zero, err
	}
	p := o.aimPending
	if !p.active || r.Request != p.request || r.RequestSHA256 != p.digest || r.Request.Ticket != o.ticket.actionTicket() {
		return zero, fmt.Errorf("%w: unmatched Scene Aim response", ErrOwner)
	}
	// A delayed read or retired counterpart is a normal unavailable result,
	// not a newer-life lookup. Never keep its shapes or publish a partial pair.
	st := Step{Kind: "scene_aim_read", HasAimPairRead: true, AimPairRead: SceneAimPairReadLab{Witness: p.pair.Witness()}}
	if r.Available {
		current, e := o.CurrentScenePairLab(o.ticket, p.pair)
		if e == nil {
			if _, e = checkedAimSphereLab(r.CasterSphere, current.CasterObservation.State, wire.GoActorNPC); e != nil {
				return zero, e
			}
			if _, e = checkedAimSphereLab(r.TargetSphere, current.TargetObservation.State, wire.GoActorCharacter); e != nil {
				return zero, e
			}
			st.AimPairRead = SceneAimPairReadLab{Witness: p.pair.Witness(), Available: true, Binding: SceneAimPairBindingLab{pair: p.pair, caster: r.CasterSphere, target: r.TargetSphere}}
		}
	}
	o.aimPending = pendingAimPairLab{}
	return st, nil
}

// Validate the bounded World no-character-instance branch (392656d0), including
// the original double-intermediate center and f32 radius scaling. Model/parent/
// posture qualification comes from World, never inferred from H4 or an ObjID.
func checkedAimSphereLab(s wire.AimSphereLab, state wire.ActorObservationState, kind wire.GoActorKind) (entity.AIAimSphereLab, error) {
	bad := func() (entity.AIAimSphereLab, error) {
		return entity.AIAimSphereLab{}, fmt.Errorf("%w: Aim words do not match qualified H4 projection", ErrOwner)
	}
	if s.Validate(kind) != nil || state.Validate() != nil || state.HP <= 0 || state.WorldRotationRadians[0] != 0 || state.WorldRotationRadians[1] != 0 {
		return bad()
	}
	h := math.Float32frombits(s.DefinitionHeightWord)
	r := math.Float32frombits(s.DefinitionRadiusWord)
	z := float32(float64(float32(float64(h)*float64(state.Scale))) + float64(state.WorldPosition[2]))
	radius := float32(r * state.Scale)
	center := [3]float32{float32(0.0 + float64(state.WorldPosition[0])), float32(0.0 + float64(state.WorldPosition[1])), z}
	if math.Float32bits(center[0]) != s.XWord || math.Float32bits(center[1]) != s.YWord || math.Float32bits(center[2]) != s.ZWord || math.Float32bits(radius) != s.RadiusWord {
		return bad()
	}
	return entity.AIAimSphereLab{Center: center, Radius: radius}, nil
}

func (o *Owner) CurrentSceneAimPairLab(t Ticket, b SceneAimPairBindingLab) (SceneAimPairSnapshotLab, error) {
	p, err := o.CurrentScenePairLab(t, b.pair)
	if err != nil {
		return SceneAimPairSnapshotLab{}, err
	}
	source, err := checkedAimSphereLab(b.caster, p.CasterObservation.State, wire.GoActorNPC)
	if err != nil {
		return SceneAimPairSnapshotLab{}, err
	}
	target, err := checkedAimSphereLab(b.target, p.TargetObservation.State, wire.GoActorCharacter)
	if err != nil {
		return SceneAimPairSnapshotLab{}, err
	}
	return SceneAimPairSnapshotLab{Pair: p, Source: source, Target: target, CasterFacts: b.caster, TargetFacts: b.target}, nil
}
