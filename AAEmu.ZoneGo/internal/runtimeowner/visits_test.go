package runtimeowner

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestRuntimeOwnerCachedDeadlineDoesNotHideNewPendingWork(t *testing.T) {
	for _, kind := range []string{"context", "birth"} {
		t.Run(kind, func(t *testing.T) {
			content, body := fixture(t)
			o, err := New(opts(content, 1))
			if err != nil {
				t.Fatal(err)
			}
			defer o.Close()
			boot(t, o)
			c := visitBirth(t, o, 0, body, 1)
			if o.nextExpiry != time.Second {
				t.Fatal("initial pending deadline not cached")
			}
			if kind == "birth" {
				c.Operation, c.Revision, c.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
				if _, err := o.Handle(o.ticket, SideActor, context(t, c), time.Second/2); err != nil {
					t.Fatal(err)
				}
				if _, err := o.RequestBirth(o.ticket, 0, 3*time.Second/4); err != nil {
					t.Fatal(err)
				}
			} else {
				c = begin(t, body, 2)
				c.ID, c.Kind = 0x2200, wire.GoActorCharacter // Pending Player body has not arrived.
				if _, err := o.Handle(o.ticket, SideActor, context(t, c), 3*time.Second/4); err != nil {
					t.Fatal(err)
				}
			}
			if o.nextExpiry != time.Second {
				t.Fatal("completion cache should remain a safe earlier bound")
			}
			if err := o.Expire(o.ticket, time.Second); err != nil || o.nextExpiry != 7*time.Second/4 {
				t.Fatal("obsolete deadline closed live owner or hid new pending work", err, o.nextExpiry)
			}
			if err := o.Expire(o.ticket, 7*time.Second/4-1); err != nil {
				t.Fatal("expired too early", err)
			}
			err = o.Expire(o.ticket, 7*time.Second/4)
			if err == nil || !strings.Contains(err.Error(), kind+" timeout") || !o.Summary().Closed {
				t.Fatal("new deadline not enforced", err)
			}
		})
	}
	o, _, a := actionOwner(t)
	defer o.Close()
	o.actionTimeout = 20 * time.Millisecond
	if _, err := o.RequestRemove(o.ticket, a.Ref, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := o.Expire(o.ticket, 20*time.Millisecond); err == nil || !strings.Contains(err.Error(), "action timeout") {
		t.Fatal("cached birth/context bound hid action deadline", err)
	}
}

func visitBirth(t testing.TB, o *Owner, slot int, body []byte, token uint64) wire.GoActorContext {
	t.Helper()
	if _, err := o.RequestBirth(o.ticket, slot, 0); err != nil {
		t.Fatal(err)
	}
	c := begin(t, body, token)
	for _, f := range []struct {
		side  Side
		frame wire.Frame
	}{
		{SideNormal, wire.Frame{Opcode: 2, Body: body}}, {SideActor, context(t, c)}, {SideActor, wire.Frame{Opcode: 2, Body: body}},
	} {
		if _, err := o.Handle(o.ticket, f.side, f.frame, 0); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestNPCObservationScanIsFairAcrossEmptySlotsAndKeepsWorldFrame(t *testing.T) {
	content, body := fixture(t)
	o, err := New(opts(content, 3))
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	boot(t, o)
	c0 := visitBirth(t, o, 0, replaceNPCID(t, body, 0x1101), 1)
	visitBirth(t, o, 1, replaceNPCID(t, body, 0x1102), 2)
	a, _ := o.Lookup(c0.ID)
	observeActionLife(t, o, a, 1, 1, 0, 0)
	var scratch [3]NPCObservation
	before := o.Summary()
	for i, expectedSlot := range []int{0, 1, -1, 0, 1, -1} {
		visited, sampled, err := o.ScanNPCObservations(o.ticket, 0, 1, scratch[:1])
		if err != nil || visited != 1 {
			t.Fatal(i, visited, sampled, err)
		}
		if expectedSlot < 0 {
			if sampled != 0 || scratch[0] != (NPCObservation{}) {
				t.Fatal("hole must consume budget and clear old scratch reference")
			}
			continue
		}
		v := scratch[0]
		if sampled != 1 || v.Slot != expectedSlot {
			t.Fatal(i, v)
		}
		if expectedSlot == 0 {
			if !v.HasObservation || v.Ref != a.Ref || v.Observation.WorldStateRevision != 1 ||
				v.Observation.State.WorldPosition[0] != 1024 {
				t.Fatal("world observation replaced by birth-local pose", v)
			}
		} else if v.HasObservation || v.Observation != (entity.GoActorObservationView{}) {
			t.Fatal("missing observation manufactured from snapshot")
		}
	}
	if o.Summary() != before {
		t.Fatal("scanning changed actor/bootstrap state")
	}
	if n := testing.AllocsPerRun(100, func() {
		if _, _, e := o.ScanNPCObservations(o.ticket, 0, 3, scratch[:]); e != nil {
			panic(e)
		}
	}); n != 0 {
		t.Fatalf("bounded decision scan allocated: %v", n)
	}
}

func TestNPCObservationScanFencesTicketBudgetAndSlotReuse(t *testing.T) {
	content, body := fixture(t)
	o, err := New(opts(content, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	boot(t, o)
	c := visitBirth(t, o, 0, body, 1)
	var scratch [1]NPCObservation
	if _, _, err := o.ScanNPCObservations(o.ticket, 0, 1, scratch[:]); err != nil {
		t.Fatal(err)
	}
	old := scratch[0].Ref
	for _, b := range []int{-1, 0, 2} {
		if _, _, err := o.ScanNPCObservations(o.ticket, 0, b, scratch[:]); err == nil {
			t.Fatal("bad visit budget")
		}
	}
	if _, _, err := o.ScanNPCObservations(o.ticket, 0, 1, nil); err == nil {
		t.Fatal("unbounded scratch requirement")
	}
	stale := o.ticket
	stale.Generation++
	if _, _, err := o.ScanNPCObservations(stale, 0, 1, scratch[:]); !errors.Is(err, ErrStaleTicket) {
		t.Fatal("stale ticket accepted", err)
	}
	c.Operation, c.Revision, c.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, err := o.Handle(o.ticket, SideActor, context(t, c), 0); err != nil {
		t.Fatal(err)
	}
	if _, n, err := o.ScanNPCObservations(o.ticket, 0, 1, scratch[:]); err != nil || n != 0 || scratch[0] != (NPCObservation{}) {
		t.Fatal("retired slot retained old life", err)
	}
	visitBirth(t, o, 0, body, 2)
	if _, n, err := o.ScanNPCObservations(o.ticket, 0, 1, scratch[:]); err != nil || n != 1 || scratch[0].Ref == old || scratch[0].HasObservation {
		t.Fatal("readmission inherited reference/state", scratch[0], err)
	}
	o.Close()
	if _, _, err := o.ScanNPCObservations(o.ticket, 0, 1, scratch[:]); err == nil {
		t.Fatal("closed owner scanned")
	}
}
