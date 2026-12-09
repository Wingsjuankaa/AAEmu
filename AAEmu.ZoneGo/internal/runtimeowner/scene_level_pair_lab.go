package runtimeowner

import (
	"crypto/sha256"
	"fmt"
	"math"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type pendingLevelPairLab struct {
	active   bool
	deadline time.Duration
	request  wire.LevelPairRequestLab
	digest   [32]byte
	pair     ScenePairBindingLab
}

// Only a matching response to this owner's read may create this value. It is
// rechecked against both exact local lives and H4 revisions on every use.
// World qualified its primary levels at capture; this is not a lock on World state.
type SceneLevelPairBindingLab struct {
	pair  ScenePairBindingLab
	value wire.LevelPairValueLab
}

type SceneLevelPairReadLab struct {
	Sequence  uint64
	Witness   ScenePairWitnessLab
	Available bool
	Binding   SceneLevelPairBindingLab
}

type SceneLevelPairSnapshotLab struct {
	Pair  ScenePairSnapshotLab
	Value wire.LevelPairValueLab
}

func (o *Owner) RequestSceneLevelPairLab(t Ticket, pair ScenePairBindingLab, now time.Duration) (wire.Frame, error) {
	if err := o.check(t, now); err != nil {
		return wire.Frame{}, err
	}
	if o.levelPending.active || o.levelSequence == wire.GoActorMaxCounter || now > time.Duration(math.MaxInt64)-o.actionTimeout {
		return wire.Frame{}, ErrOwner
	}
	current, err := o.CurrentScenePairLab(t, pair)
	if err != nil {
		return wire.Frame{}, err
	}
	w := current.Witness
	q := wire.LevelPairRequestLab{Ticket: t.actionTicket(), Sequence: o.levelSequence + 1, Caster: w.Caster, Target: w.Target, CasterRevision: w.CasterRevision, TargetRevision: w.TargetRevision, PairBaselineDigest: w.PairBaselineDigest}
	b, err := wire.EncodeLevelPairRequestLab(q)
	if err != nil {
		return wire.Frame{}, err
	}
	o.levelSequence = q.Sequence
	o.levelPending = pendingLevelPairLab{active: true, deadline: now + o.actionTimeout, request: q, digest: sha256.Sum256(b[:]), pair: pair}
	return wire.Frame{Opcode: wire.LevelPairRequestOpcodeLab, Body: b[:]}, nil
}

func (o *Owner) receiveSceneLevelPairLab(frame wire.Frame) (Step, error) {
	var zero Step
	if len(o.sceneSlots) == 0 {
		return zero, ErrOwner
	}
	r, err := wire.DecodeLevelPairResponseLab(frame.Body)
	if err != nil {
		return zero, err
	}
	p := o.levelPending
	if !p.active || r.Request != p.request || r.RequestSHA256 != p.digest || r.Request.Ticket != o.ticket.actionTicket() {
		return zero, fmt.Errorf("%w: unmatched Scene Level response", ErrOwner)
	}
	// A delayed read or retired counterpart is a normal unavailable result,
	// not a newer-life lookup. Never keep its levels or publish a partial pair.
	st := Step{Kind: "scene_level_read", HasLevelPairRead: true, LevelPairRead: SceneLevelPairReadLab{Sequence: p.request.Sequence, Witness: p.pair.Witness()}}
	if r.Available {
		if _, e := o.CurrentScenePairLab(o.ticket, p.pair); e == nil {
			st.LevelPairRead = SceneLevelPairReadLab{Sequence: p.request.Sequence, Witness: p.pair.Witness(), Available: true, Binding: SceneLevelPairBindingLab{pair: p.pair, value: r.Value}}
		}
	}
	o.levelPending = pendingLevelPairLab{}
	return st, nil
}

// Current local lives/H4 are necessary, not sufficient for World freshness.
// A level-only change need not advance H4. The consumer must revalidate these
// current primary level bytes within the World dispatcher at mutation time.
func (o *Owner) CurrentSceneLevelPairLab(t Ticket, b SceneLevelPairBindingLab) (SceneLevelPairSnapshotLab, error) {
	p, err := o.CurrentScenePairLab(t, b.pair)
	if err != nil {
		return SceneLevelPairSnapshotLab{}, err
	}
	if err = b.value.Validate(); err != nil {
		return SceneLevelPairSnapshotLab{}, err
	}
	return SceneLevelPairSnapshotLab{Pair: p, Value: b.value}, nil
}
