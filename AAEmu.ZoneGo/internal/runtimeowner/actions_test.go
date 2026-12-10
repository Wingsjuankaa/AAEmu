package runtimeowner

import (
	"crypto/sha256"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
	"time"
)

func actionOwner(t testing.TB) (*Owner, []byte, entity.GoActorView) {
	t.Helper()
	c, body := fixture(t)
	op := opts(c, 1)
	op.Request.Profile = wire.GoActorProfileWorldActionsV5
	op.Request.Features = wire.GoActorWorldActionsFeaturesV5
	op.Ack.Profile = op.Request.Profile
	op.Ack.Features = op.Request.Features
	op.ActionTimeout = time.Second
	op.Ticket.RuntimeWorldID = 7
	op.Ticket.TransformInstanceID = 7
	op.Ticket.SpatialZoneID = 129
	op.Ticket.WorldSpawnRouteInstanceID = 7
	op.Ticket.NormalSessionID = 19
	o, e := New(op)
	if e != nil {
		t.Fatal(e)
	}
	boot(t, o)
	spawnActionLife(t, o, body, 1, 0)
	a, ok := o.Lookup(begin(t, body, 1).ID)
	if !ok {
		t.Fatal("actor")
	}
	return o, body, a
}
func spawnActionLife(t testing.TB, o *Owner, body []byte, token uint64, now time.Duration) {
	t.Helper()
	if _, e := o.RequestBirth(o.ticket, 0, now); e != nil {
		t.Fatal(e)
	}
	if _, e := o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 2, Body: body}, now); e != nil {
		t.Fatal(e)
	}
	if _, e := o.Handle(o.ticket, SideActor, context(t, begin(t, body, token)), now); e != nil {
		t.Fatal(e)
	}
	if _, e := o.Handle(o.ticket, SideActor, wire.Frame{Opcode: 2, Body: body}, now); e != nil {
		t.Fatal(e)
	}
}
func observeActionLife(t testing.TB, o *Owner, a entity.GoActorView, seq, rev, prev uint64, now time.Duration) {
	t.Helper()
	s := wire.ActorObservation{Epoch: 77, ZoneID: 129, InstanceID: 7, Sequence: seq, WorldStateRevision: rev, PreviousStateRevision: prev, Actor: wire.WorldThreatLife{Token: a.Context.Token, ID: a.Ref.ID, Kind: a.Ref.Kind, SnapshotSHA256: a.Context.SnapshotSHA256}, State: wire.ActorObservationState{RuntimeWorldID: 7, CoordinateFrame: 1, Flags: wire.ActorObservationVisible, HP: 100, MP: -2, Scale: 1.25, WorldPosition: [3]float32{1024, 20, 4}}}
	b, e := wire.EncodeActorObservation(s)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.ActorObservationOpcode, Body: b[:]}, now); e != nil {
		t.Fatal(e)
	}
}
func actionAckFor(t testing.TB, f wire.Frame, status wire.ZoneActionStatus) (wire.ZoneActionAck, wire.Frame) {
	t.Helper()
	r, e := wire.DecodeZoneActionRequest(f.Body)
	if e != nil {
		t.Fatal(e)
	}
	a := wire.ZoneActionAck{Ticket: r.Ticket, Sequence: r.Sequence, Kind: r.Kind, Life: r.Life, RequestSHA256: sha256.Sum256(f.Body), BaselineRevision: r.BaselineRevision, BaselineDigest: r.BaselineDigest, Status: status}
	if status == wire.ZoneActionApplied {
		if r.Kind == wire.ZoneActionMove {
			a.Effects = wire.ZoneActionWorldPoseCommitted
		} else {
			a.Effects = wire.ZoneActionRetireCompleted
		}
	}
	if r.Kind == wire.ZoneActionMove {
		a.WorldPosition = [3]float32{1024.25, 20, 4}
		a.Rotation = [3]int8{1, 2, 3}
	}
	b, e := wire.EncodeZoneActionAck(a)
	if e != nil {
		t.Fatal(e)
	}
	return a, wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: b[:]}
}
func actionMove(id uint32) wire.UnitMove {
	return wire.UnitMove{ID: id, Flags: 2, ActorFlags: 4, X: 1024.25, Y: 20, Z: 4}
}
func TestRuntimeOwnerActionsPendingACKReplayNoSecondStore(t *testing.T) {
	o, _, a := actionOwner(t)
	defer o.Close()
	if _, e := o.RequestMove(o.ticket, a.Ref, actionMove(a.Ref.ID), 0); e == nil {
		t.Fatal("missing baseline")
	}
	observeActionLife(t, o, a, 1, 3, 0, 0)
	before, _ := o.Lookup(a.Ref.ID)
	f, e := o.RequestMove(o.ticket, a.Ref, actionMove(a.Ref.ID), 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = o.RequestRemove(o.ticket, a.Ref, 0, 0); e == nil {
		t.Fatal("second pending")
	}
	observeActionLife(t, o, a, 2, 4, 3, 1)
	expected, _ := o.Lookup(a.Ref.ID)
	_, ack := actionAckFor(t, f, wire.ZoneActionApplied)
	st, e := o.Handle(o.ticket, SideActor, ack, 2)
	if e != nil || !st.HasActionAck || st.ActionReplayed || st.ActionActorRef != a.Ref {
		t.Fatal(st, e)
	}
	if st.ActionRequestedAt != 0 {
		t.Fatal("ACK lost the original zero-time request clock", st.ActionRequestedAt)
	}
	after, _ := o.Lookup(a.Ref.ID)
	if after != expected || after.Context != before.Context {
		t.Fatal("ACK mutated observation or birth")
	}
	st, e = o.Handle(o.ticket, SideActor, ack, 3)
	if e != nil || !st.ActionReplayed {
		t.Fatal(st, e)
	}
	next, e := o.RequestRemove(o.ticket, a.Ref, 10, 4)
	if e != nil {
		t.Fatal("positive delay must reach World", e)
	}
	if _, e = o.Handle(o.ticket, SideActor, ack, 5); e != nil || !o.actionPending.active {
		t.Fatal("last replay disturbed new pending", e)
	}
	_, reject := actionAckFor(t, next, wire.ZoneActionRejectedBeforeCommit)
	if st, e = o.Handle(o.ticket, SideActor, reject, 6); e != nil || st.ActionReplayed || st.ActionRequestedAt != 4 {
		t.Fatal("replay changed the new request clock", st, e)
	}
}
func TestRuntimeOwnerActionsRetireReadmitBeforeACK(t *testing.T) {
	o, body, a := actionOwner(t)
	defer o.Close()
	f, e := o.RequestRemove(o.ticket, a.Ref, -1, 0)
	if e != nil {
		t.Fatal(e)
	}
	ret := a.Context
	ret.Operation = wire.GoActorRetire
	ret.Revision = 2
	ret.Stats = wire.GoActorStatContext{}
	st, e := o.Handle(o.ticket, SideActor, context(t, ret), 1)
	if e != nil || !st.Actor.HasReply || !o.actionPending.active {
		t.Fatal(st, e)
	}
	spawnActionLife(t, o, body, 2, 2)
	fresh, _ := o.Lookup(a.Ref.ID)
	if fresh.Ref.Generation == a.Ref.Generation || fresh.Ref.WorldToken == a.Ref.WorldToken {
		t.Fatal("ABA fixture")
	}
	_, ack := actionAckFor(t, f, wire.ZoneActionApplied)
	st, e = o.Handle(o.ticket, SideActor, ack, 3)
	if e != nil || !st.HasActionAck || st.ActionActorRef != a.Ref || st.ActionActorRef == fresh.Ref {
		t.Fatal(st, e)
	}
	after, _ := o.Lookup(a.Ref.ID)
	if after != fresh {
		t.Fatal("old ACK affected new life")
	}
	if _, e = o.RequestRemove(o.ticket, a.Ref, 0, 4); e == nil {
		t.Fatal("stale ref")
	}
	if _, e = o.RequestRemove(o.ticket, fresh.Ref, 0, 4); e != nil {
		t.Fatal(e)
	}
}
func TestRuntimeOwnerActionsFailClosedAndOptions(t *testing.T) {
	for _, mode := range []string{"wronghash", "before-retire", "timeout", "wrongticket", "wrongseq"} {
		t.Run(mode, func(t *testing.T) {
			o, _, a := actionOwner(t)
			f, e := o.RequestRemove(o.ticket, a.Ref, 0, 0)
			if e != nil {
				t.Fatal(e)
			}
			ack, _ := actionAckFor(t, f, wire.ZoneActionApplied)
			switch mode {
			case "timeout":
				if e = o.Expire(o.ticket, time.Second); e == nil || !o.Summary().Closed {
					t.Fatal(e)
				}
				return
			case "wronghash":
				ack.RequestSHA256[0] ^= 1
			case "wrongticket":
				ack.Ticket.ControlSerial++
			case "wrongseq":
				ack.Sequence++
			}
			raw, e := wire.EncodeZoneActionAck(ack)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: raw[:]}, 1); e == nil || !o.Summary().Closed || o.Summary().Actors.NPCs != 0 {
				t.Fatal("bad ACK not closed", e)
			}
		})
	}
	c, _ := fixture(t)
	op := opts(c, 1)
	op.ActionTimeout = time.Second
	if _, e := New(op); e == nil {
		t.Fatal("H4 timeout optin")
	}
	o, _, a := actionOwner(t)
	defer o.Close()
	bad := a.Ref
	bad.Generation++
	if _, e := o.RequestRemove(o.ticket, bad, 0, 0); e == nil || o.actionSequence != 0 {
		t.Fatal("bad local ref consumed sequence")
	}
}

func FuzzRuntimeOwnerActionAck(f *testing.F) {
	o, _, a := actionOwner(f)
	req, e := o.RequestRemove(o.ticket, a.Ref, 0, 0)
	if e != nil {
		f.Fatal(e)
	}
	_, seed := actionAckFor(f, req, wire.ZoneActionNoChange)
	f.Add(seed.Body)
	o.Close()
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > wire.ZoneActionAckBytes+1 {
			return
		}
		o, _, a := actionOwner(t)
		defer o.Close()
		req, e := o.RequestRemove(o.ticket, a.Ref, 0, 0)
		if e != nil {
			t.Fatal(e)
		}
		before, _ := o.Lookup(a.Ref.ID)
		st, e := o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: b}, 0)
		if e != nil {
			if !o.Summary().Closed {
				t.Fatal("error not fail-closed")
			}
			return
		}
		r, _ := wire.DecodeZoneActionRequest(req.Body)
		if !st.HasActionAck || st.ActionAck.RequestSHA256 != sha256.Sum256(req.Body) || st.ActionAck.Life != r.Life || st.ActionAck.Ticket != r.Ticket || st.ActionAck.Kind != r.Kind || st.ActionAck.Sequence != r.Sequence || st.ActionAck.Status == wire.ZoneActionApplied {
			t.Fatal("uncorrelated ACK accepted")
		}
		after, ok := o.Lookup(a.Ref.ID)
		if !ok || after != before {
			t.Fatal("ACK changed store")
		}
	})
}

func TestRuntimeOwnerActionsExplicitProfileCapacityAndCounter(t *testing.T) {
	c, body := fixture(t)
	h4, e := New(opts(c, 1))
	if e != nil {
		t.Fatal(e)
	}
	boot(t, h4)
	spawnActionLife(t, h4, body, 1, 0)
	a, _ := h4.Lookup(begin(t, body, 1).ID)
	if _, e = h4.RequestRemove(h4.ticket, a.Ref, 0, 0); e == nil || h4.actionSequence != 0 {
		t.Fatal("H4 admitted action")
	}
	h4.Close()
	for _, which := range []string{"timeout0", "timeoutMax", "mapping"} {
		op := opts(c, 1)
		op.Request.Profile = wire.GoActorProfileWorldActionsV5
		op.Request.Features = wire.GoActorWorldActionsFeaturesV5
		op.Ack.Profile = op.Request.Profile
		op.Ack.Features = op.Request.Features
		op.ActionTimeout = time.Second
		op.Ticket.RuntimeWorldID = 7
		op.Ticket.TransformInstanceID = 7
		op.Ticket.SpatialZoneID = 129
		op.Ticket.WorldSpawnRouteInstanceID = 7
		op.Ticket.NormalSessionID = 19
		switch which {
		case "timeout0":
			op.ActionTimeout = 0
		case "timeoutMax":
			op.ActionTimeout = time.Hour + 1
		case "mapping":
			op.Ticket.TransformInstanceID = 8
		}
		if o, e := New(op); e == nil {
			o.Close()
			t.Fatal("invalid H5 option", which)
		}
	}
	o, _, a := actionOwner(t)
	defer o.Close()
	o.actionSequence = wire.GoActorMaxCounter
	if _, e = o.RequestRemove(o.ticket, a.Ref, 0, 0); e == nil || !o.Summary().Closed {
		t.Fatal("counter exhaustion not closed")
	}
}
func TestRuntimeOwnerActionsDelayedRemoveCannotClaimApplied(t *testing.T) {
	o, _, a := actionOwner(t)
	defer o.Close()
	f, e := o.RequestRemove(o.ticket, a.Ref, 250, 0)
	if e != nil {
		t.Fatal(e)
	}
	_, ack := actionAckFor(t, f, wire.ZoneActionNoChange)
	if _, e = o.Handle(o.ticket, SideActor, ack, 0); e == nil || !o.Summary().Closed {
		t.Fatal("delay unsupported but ACK claimed NoChange")
	}
}

func TestRuntimeOwnerActionDeadlineIsFixedThroughRetireClearedByACKAndClose(t *testing.T) {
	var nilOwner *Owner
	if _, ok := nilOwner.ActionDeadline(); ok {
		t.Fatal("nil deadline")
	}
	o, _, a := actionOwner(t)
	if _, ok := o.ActionDeadline(); ok {
		t.Fatal("empty deadline")
	}
	f, e := o.RequestRemove(o.ticket, a.Ref, 0, 5)
	if e != nil {
		t.Fatal(e)
	}
	end, ok := o.ActionDeadline()
	if !ok || end != time.Second+5 {
		t.Fatal(end, ok)
	}
	if _, e = o.RequestRemove(o.ticket, a.Ref, 0, 6); e == nil {
		t.Fatal("second action")
	}
	if again, _ := o.ActionDeadline(); again != end {
		t.Fatal("deadline extended")
	}
	ret := a.Context
	ret.Operation = wire.GoActorRetire
	ret.Revision = 2
	ret.Stats = wire.GoActorStatContext{}
	if _, e = o.Handle(o.ticket, SideActor, context(t, ret), 7); e != nil {
		t.Fatal(e)
	}
	if again, ok := o.ActionDeadline(); !ok || again != end {
		t.Fatal("RETIRE cleared action deadline")
	}
	_, ack := actionAckFor(t, f, wire.ZoneActionApplied)
	if _, e = o.Handle(o.ticket, SideActor, ack, 8); e != nil {
		t.Fatal(e)
	}
	if _, ok = o.ActionDeadline(); ok {
		t.Fatal("ACK did not clear deadline")
	}
	o.Close()
	if _, ok = o.ActionDeadline(); ok {
		t.Fatal("closed deadline")
	}
	p, _, a := actionOwner(t)
	if _, e = p.RequestRemove(p.ticket, a.Ref, 0, 0); e != nil {
		t.Fatal(e)
	}
	p.Close()
	if _, ok = p.ActionDeadline(); ok {
		t.Fatal("Close retained pending deadline")
	}
}

func TestRuntimeOwnerActionsZeroNormalSessionHash(t *testing.T) {
	c, body := fixture(t)
	op := opts(c, 1)
	op.Request.Profile = wire.GoActorProfileWorldActionsV5
	op.Request.Features = wire.GoActorWorldActionsFeaturesV5
	op.Ack.Profile = op.Request.Profile
	op.Ack.Features = op.Request.Features
	op.ActionTimeout = time.Second
	op.Ticket.RuntimeWorldID = 7
	op.Ticket.TransformInstanceID = 7
	op.Ticket.SpatialZoneID = 129
	op.Ticket.WorldSpawnRouteInstanceID = 7
	op.Ticket.NormalSessionID = 0
	o, e := New(op)
	if e != nil {
		t.Fatal(e)
	}
	defer o.Close()
	boot(t, o)
	spawnActionLife(t, o, body, 1, 0)
	a, _ := o.Lookup(begin(t, body, 1).ID)
	f, e := o.RequestRemove(o.ticket, a.Ref, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	r, e := wire.DecodeZoneActionRequest(f.Body)
	if e != nil || r.Ticket.NormalSessionID != 0 {
		t.Fatal(r, e)
	}
}
