package actorpeer

import (
	"context"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func directOptions() Options {
	o := testOptions()
	o.Hello.Profile = wire.GoActorProfileWorldDirectV2
	o.Hello.Features = wire.GoActorWorldDirectFeaturesV2
	o.WorldDirect = &aggro.WorldDirectLimitsLab{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16}
	return o
}
func directDescriptor(c wire.GoActorContext) wire.WorldDirectLife {
	return wire.WorldDirectLife{Token: c.Token, ContextRevision: c.Revision, ID: c.ID, Kind: c.Kind, SnapshotSHA256: c.SnapshotSHA256, Stats: c.Stats}
}
func directPeerUpdate(t *testing.T, r *running, c wire.GoActorContext, outgoing, incoming float32) wire.GoActorContext {
	t.Helper()
	c.Operation = wire.GoActorUpdate
	c.Revision++
	c.Stats = wire.GoActorStatContext{AggroGetterBits: math.Float32bits(outgoing), IncomingGetterBits: math.Float32bits(incoming), AggroFactorBits: math.Float32bits(float32(outgoing / 100)), IncomingFactorBits: math.Float32bits(float32(incoming / 100))}
	write(t, r.peer, contextFrame(t, c))
	receipt(t, r, c)
	r.event(t, EventContext)
	return c
}
func directPeerResult(t *testing.T, r *running, c wire.WorldDirectCommand) wire.WorldDirectResult {
	t.Helper()
	b, err := wire.EncodeWorldDirectCommand(c)
	if err != nil {
		t.Fatal(err)
	}
	write(t, r.peer, wire.Frame{Opcode: wire.WorldDirectCommandOpcode, Body: b[:]})
	f, err := wire.ReadFrame(r.peer)
	if err != nil {
		t.Fatal(err)
	}
	v, err := wire.DecodeWorldDirectResult(f.Body)
	if err != nil || f.Opcode != wire.WorldDirectResultOpcode {
		t.Fatal(v, err)
	}
	return v
}

func TestRunWorldDirectCommitsReplaysPurgesAndCloses(t *testing.T) {
	o := directOptions()
	o.NPCPool = testPool(t)
	r := start(t, o)
	handshake(t, r, o)
	nbody := testNPC(t)
	n, err := entity.DecodeNPC(nbody)
	if err != nil {
		t.Fatal(err)
	}
	pbody := testPlayer(t)
	p, err := wire.DecodeUnitStatePlayer(pbody)
	if err != nil {
		t.Fatal(err)
	}
	nctx := testBegin(nbody, n.ID, wire.GoActorNPC, 1)
	pctx := testBegin(pbody, p.ID, wire.GoActorCharacter, 2)
	for _, a := range []struct {
		ctx  wire.GoActorContext
		op   uint16
		body []byte
	}{{nctx, 2, nbody}, {pctx, 7, pbody}} {
		write(t, r.peer, contextFrame(t, a.ctx))
		e := r.event(t, EventContext)
		if e.HasReceipt || e.Threat.Table.Relations != 0 {
			t.Fatal(e)
		}
		write(t, r.peer, wire.Frame{Opcode: a.op, Body: a.body})
		receipt(t, r, a.ctx)
		r.event(t, EventSnapshot)
	}
	nctx = directPeerUpdate(t, r, nctx, 100, 150)
	pctx = directPeerUpdate(t, r, pctx, 150, 100)
	cmd := wire.WorldDirectCommand{ZoneID: 129, InstanceID: 7, Epoch: 77, Sequence: 1, Amount: 7, Owner: directDescriptor(nctx), Counterpart: directDescriptor(pctx)}
	v := directPeerResult(t, r, cmd)
	e := r.event(t, EventWorldDirect)
	if v.After[0] != 15 || !e.HasWorldDirect || e.WorldDirect != v || e.WorldDirectReplayed || e.Threat.Table.Relations != 1 || e.Actor.NPC.HP != n.HP || e.Actor.NPC.MP != n.MP {
		t.Fatal(v, e)
	}
	if again := directPeerResult(t, r, cmd); again != v {
		t.Fatal("replay result changed")
	}
	e = r.event(t, EventWorldDirect)
	if !e.WorldDirectReplayed || e.Threat.LastSequence != 1 || e.Threat.Table.Relations != 1 {
		t.Fatal(e)
	}
	pctx.Operation = wire.GoActorRetire
	pctx.Revision++
	pctx.Stats = wire.GoActorStatContext{}
	write(t, r.peer, contextFrame(t, pctx))
	receipt(t, r, pctx)
	e = r.event(t, EventContext)
	if e.Threat.Table.Relations != 0 || e.Threat.ReplayCached || e.Summary.Players != 0 {
		t.Fatal("ACK preceded purge", e)
	}
	r.cancel()
	if err = r.wait(t); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	e = r.event(t, EventClosed)
	if !e.Threat.Closed || !e.Threat.Table.Closed || e.Threat.Table.Owners != 0 || e.Threat.Table.Relations != 0 || e.Summary.NPCs != 0 {
		t.Fatal(e)
	}
}

func TestRunWorldDirectCannotEnterActorV1(t *testing.T) {
	o := testOptions()
	r := start(t, o)
	handshake(t, r, o)
	write(t, r.peer, wire.Frame{Opcode: wire.WorldDirectCommandOpcode})
	if err := r.wait(t); !errors.Is(err, ErrProtocol) {
		t.Fatal(err)
	}
	assertClosed(t, r)
}

func TestRunWorldDirectRequiresLimitsAndExactACK(t *testing.T) {
	for _, mode := range []string{"V1limits", "V2missing", "V2badlimit"} {
		t.Run(mode, func(t *testing.T) {
			o := directOptions()
			switch mode {
			case "V1limits":
				o.Hello = testOptions().Hello
			case "V2missing":
				o.WorldDirect = nil
			case "V2badlimit":
				o.WorldDirect.MaxRowsPerOwner = 129
			}
			r := start(t, o)
			if err := r.wait(t); !errors.Is(err, ErrOptions) {
				t.Fatal(err)
			}
			if _, err := wire.ReadFrame(r.peer); !errors.Is(err, io.EOF) {
				t.Fatal("invalid options sent bytes", err)
			}
		})
	}
	o := directOptions()
	o.NPCPool = testPool(t)
	r := start(t, o)
	hello(t, r, o)
	ack := testACK(testOptions())
	body, err := wire.EncodeGoActorHello(ack)
	if err != nil {
		t.Fatal(err)
	}
	write(t, r.peer, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: body[:]})
	if err = r.wait(t); err == nil {
		t.Fatal("V2 downgraded to V1")
	}
	assertClosed(t, r)
	if o.NPCPool.Summary().Pending != 1 {
		t.Fatal("invalid ACK claimed pool")
	}
}
