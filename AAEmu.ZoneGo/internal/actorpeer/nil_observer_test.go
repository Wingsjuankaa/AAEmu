package actorpeer

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Existing start() always installs an event recorder. This helper deliberately
// passes a real nil callback into Run and asserts cleanup via transport/pool.
func startNilObserver(t *testing.T, o Options) *running {
	t.Helper()
	client, server := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{peer: server, result: make(chan error, 1), finished: make(chan struct{}), cancel: cancel}
	o.Observe = nil
	server.SetDeadline(time.Now().Add(3 * time.Second))
	go func() { defer close(r.finished); r.result <- Run(ctx, client, o) }()
	t.Cleanup(func() {
		cancel()
		server.Close()
		select {
		case <-r.finished:
		case <-time.After(3 * time.Second):
			t.Error("nil-observer Run leaked")
		}
	})
	hello(t, r, o)
	ack, err := wire.EncodeGoActorHello(testACK(o))
	if err != nil {
		t.Fatal(err)
	}
	write(t, server, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: ack[:]})
	return r
}

func TestRunNilObserverProfilesPreserveReceiptsAndCleanup(t *testing.T) {
	for _, options := range []Options{testOptions(), directOptions(), factsOptions(), observationOptions()} {
		t.Run(string(rune('1'+options.Hello.Profile)), func(t *testing.T) {
			o := options
			o.NPCPool = testPool(t)
			r := startNilObserver(t, o)
			nbody, pbody := testNPC(t), testPlayer(t)
			n, err := entity.DecodeNPC(nbody)
			if err != nil {
				t.Fatal(err)
			}
			p, err := wire.DecodeUnitStatePlayer(pbody)
			if err != nil {
				t.Fatal(err)
			}
			nctx, pctx := testBegin(nbody, n.ID, wire.GoActorNPC, 1), testBegin(pbody, p.ID, wire.GoActorCharacter, 2)
			for _, a := range []struct {
				ctx    wire.GoActorContext
				opcode uint16
				body   []byte
			}{{nctx, 2, nbody}, {pctx, 7, pbody}} {
				write(t, r.peer, contextFrame(t, a.ctx))
				write(t, r.peer, wire.Frame{Opcode: a.opcode, Body: a.body})
				receipt(t, r, a.ctx)
			}
			var observed wire.ActorObservation
			var observationAck wire.ActorObservationAck
			if o.Hello.Profile == wire.GoActorProfileWorldStateV4 {
				observed = wire.ActorObservation{Epoch: 77, Sequence: 1, ZoneID: 129, InstanceID: 7, WorldStateRevision: 1, Actor: factsDescriptor(pctx), State: wire.ActorObservationState{RuntimeWorldID: 7, CoordinateFrame: 1, Flags: wire.ActorObservationVisible, HP: 1, MP: -2, Scale: 1}}
				observationAck = observationPeerAck(t, r, observed)
			}
			nctx.Operation = wire.GoActorUpdate
			nctx.Revision++
			pctx.Operation = wire.GoActorUpdate
			pctx.Revision++
			for _, ctx := range []wire.GoActorContext{nctx, pctx} {
				write(t, r.peer, contextFrame(t, ctx))
				receipt(t, r, ctx)
			}
			if o.Hello.Profile == wire.GoActorProfileWorldDirectV2 {
				cmd := wire.WorldDirectCommand{Epoch: 77, Sequence: 1, ZoneID: 129, InstanceID: 7, Amount: 7, Owner: directDescriptor(nctx), Counterpart: directDescriptor(pctx)}
				result := directPeerResult(t, r, cmd)
				if result.After[0] != 7 {
					t.Fatal(result)
				}
				if replay := directPeerResult(t, r, cmd); replay != result {
					t.Fatal("nil observer Direct replay changed")
				}
			}
			if o.Hello.Profile == wire.GoActorProfileWorldThreatFactsV3 || o.Hello.Profile == wire.GoActorProfileWorldStateV4 {
				f := wire.WorldThreatSnapshot{Epoch: 77, Sequence: 1, ZoneID: 129, InstanceID: 7, WorldRevision: 1, Baseline: true, Owner: factsDescriptor(nctx), Rows: []wire.WorldThreatRow{{Source: factsDescriptor(pctx), Damage: 3, Heal: -2, Direct: 7}}}
				ack := factsPeerAck(t, r, f)
				if replay := factsPeerAck(t, r, f); replay != ack {
					t.Fatal("nil observer facts replay changed")
				}
				f.Sequence = 2
				f.WorldRevision = 2
				f.PreviousRevision = 1
				f.Baseline = false
				f.OwnerDead = true
				f.Rows = nil
				if ack := factsPeerAck(t, r, f); !ack.OwnerDead || ack.RowCount != 0 {
					t.Fatal("empty terminal owner", ack)
				}
			}
			if o.Hello.Profile == wire.GoActorProfileWorldStateV4 {
				if replay := observationPeerAck(t, r, observed); replay != observationAck {
					t.Fatal("UPDATE/facts changed observation")
				}
			}
			for _, ctx := range []wire.GoActorContext{pctx, nctx} {
				ctx.Operation = wire.GoActorRetire
				ctx.Revision++
				ctx.Stats = wire.GoActorStatContext{}
				write(t, r.peer, contextFrame(t, ctx))
				receipt(t, r, ctx)
			}
			r.cancel()
			if err := r.wait(t); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if state := o.NPCPool.Summary(); state.Pending != 0 || state.Removed != 1 {
				t.Fatal("nil observer pool not purged", state)
			}
			if _, err := wire.ReadFrame(r.peer); !errors.Is(err, io.EOF) {
				t.Fatal("connection still live", err)
			}
			if _, err := entity.NewGoActorSession(o.Hello, testACK(o), o.Capacity, o.NPCPool); err == nil {
				t.Fatal("closed pool reusable")
			}
		})
	}
}

func TestRunNilObserverBadFrameFailsClosedWithoutReceipt(t *testing.T) {
	for _, options := range []Options{testOptions(), directOptions(), factsOptions(), observationOptions()} {
		t.Run(string(rune('1'+options.Hello.Profile)), func(t *testing.T) {
			o := options
			o.NPCPool = testPool(t)
			r := startNilObserver(t, o)
			write(t, r.peer, wire.Frame{Opcode: 0xeeee, Body: []byte{1}})
			if err := r.wait(t); !errors.Is(err, ErrProtocol) {
				t.Fatal(err)
			}
			if _, err := wire.ReadFrame(r.peer); !errors.Is(err, io.EOF) {
				t.Fatal("bad frame emitted receipt/connection live", err)
			}
			if state := o.NPCPool.Summary(); state.Pending != 0 {
				t.Fatal("failed run retained pending pool", state)
			}
			if _, err := entity.NewGoActorSession(o.Hello, testACK(o), o.Capacity, o.NPCPool); err == nil {
				t.Fatal("failed pool reusable")
			}
		})
	}
}
