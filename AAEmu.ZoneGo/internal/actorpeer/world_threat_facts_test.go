package actorpeer

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func factsOptions() Options {
	o := testOptions()
	o.Hello.Profile, o.Hello.Features = wire.GoActorProfileWorldThreatFactsV3, wire.GoActorWorldThreatFactsFeaturesV3
	o.WorldFacts = &aggro.WorldThreatFactsLimitsLab{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16}
	return o
}
func factsDescriptor(c wire.GoActorContext) wire.WorldThreatLife {
	return wire.WorldThreatLife{Token: c.Token, ID: c.ID, Kind: c.Kind, SnapshotSHA256: c.SnapshotSHA256}
}
func factsPeerAck(t *testing.T, r *running, s wire.WorldThreatSnapshot) wire.WorldThreatAck {
	t.Helper()
	b, err := wire.EncodeWorldThreatSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	write(t, r.peer, wire.Frame{Opcode: wire.WorldThreatFactsSnapshotOpcode, Body: b})
	f, err := wire.ReadFrame(r.peer)
	if err != nil {
		t.Fatal(err)
	}
	ack, err := wire.DecodeWorldThreatAck(f.Body)
	if err != nil || f.Opcode != wire.WorldThreatFactsAckOpcode {
		t.Fatal(ack, err)
	}
	return ack
}

func TestRunWorldThreatFactsCommitsAbsoluteStateAndTerminal(t *testing.T) {
	o := factsOptions()
	o.NPCPool = testPool(t)
	r := start(t, o)
	handshake(t, r, o)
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
	nctx.Stats.IncomingGetterBits, nctx.Stats.IncomingFactorBits = math.Float32bits(125), math.Float32bits(1.25)
	pctx.Stats.AggroGetterBits, pctx.Stats.AggroFactorBits = math.Float32bits(150), math.Float32bits(1.5)
	for _, a := range []struct {
		ctx    wire.GoActorContext
		opcode uint16
		body   []byte
	}{{nctx, 2, nbody}, {pctx, 7, pbody}} {
		write(t, r.peer, contextFrame(t, a.ctx))
		r.event(t, EventContext)
		write(t, r.peer, wire.Frame{Opcode: a.opcode, Body: a.body})
		receipt(t, r, a.ctx)
		r.event(t, EventSnapshot)
	}
	s := wire.WorldThreatSnapshot{ZoneID: 129, InstanceID: 7, Epoch: 77, Sequence: 1, WorldRevision: 19, Baseline: true,
		Owner: factsDescriptor(nctx), Rows: []wire.WorldThreatRow{{Source: factsDescriptor(pctx), Damage: 5, Heal: 3, Direct: 12}}}
	ack := factsPeerAck(t, r, s)
	event := r.event(t, EventWorldThreatFacts)
	if !event.HasWorldFacts || event.WorldFactsAck != ack || event.WorldFactsReplayed || event.WorldThreatOwner.WorldRevision != 19 ||
		len(event.WorldThreatOwner.Rows) != 1 || event.WorldThreatOwner.Rows[0].Direct != 12 || event.WorldThreatOwner.Rows[0].Damage != 5 ||
		event.WorldThreatOwner.Rows[0].Heal != 3 || event.Actor.NPC.HP != n.HP || event.Actor.NPC.MP != n.MP {
		t.Fatal(event)
	}
	event.WorldThreatOwner.Rows[0].Direct = 900
	if replay := factsPeerAck(t, r, s); replay != ack {
		t.Fatal("replay ACK changed")
	}
	event = r.event(t, EventWorldThreatFacts)
	if !event.WorldFactsReplayed || event.WorldThreatOwner.Rows[0].Direct != 12 || event.WorldFacts.Table.LastSequence != 1 {
		t.Fatal(event)
	}
	s.Sequence, s.PreviousRevision, s.WorldRevision, s.Baseline, s.OwnerDead, s.Rows = 2, 19, 27, false, true, nil
	factsPeerAck(t, r, s)
	event = r.event(t, EventWorldThreatFacts)
	if !event.WorldThreatOwner.OwnerDead || len(event.WorldThreatOwner.Rows) != 0 || event.WorldFacts.Table.TerminalOwners != 1 {
		t.Fatal(event)
	}
	r.cancel()
	if err = r.wait(t); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	event = r.event(t, EventClosed)
	if !event.WorldFacts.Closed || !event.WorldFacts.Table.Closed || event.WorldFacts.Table.Owners != 0 || event.WorldFacts.Table.Relations != 0 || event.WorldFacts.Table.Lives != 0 {
		t.Fatal(event)
	}
}

func TestRunWorldThreatFactsRequiresExactProfileAndLimits(t *testing.T) {
	for _, mode := range []string{"missing", "V1limits", "badlimit", "mixed"} {
		t.Run(mode, func(t *testing.T) {
			o := factsOptions()
			switch mode {
			case "missing":
				o.WorldFacts = nil
			case "V1limits":
				o.Hello = testOptions().Hello
			case "badlimit":
				o.WorldFacts.MaxRelations = 4097
			case "mixed":
				o.WorldDirect = directOptions().WorldDirect
			}
			r := start(t, o)
			if err := r.wait(t); !errors.Is(err, ErrOptions) {
				t.Fatal(err)
			}
		})
	}
	for _, facts := range []bool{false, true} {
		o := testOptions()
		opcode := wire.WorldThreatFactsSnapshotOpcode
		if facts {
			o = factsOptions()
			opcode = wire.WorldDirectCommandOpcode
		}
		r := start(t, o)
		handshake(t, r, o)
		write(t, r.peer, wire.Frame{Opcode: opcode})
		if err := r.wait(t); !errors.Is(err, ErrProtocol) {
			t.Fatal("cross-profile command admitted", err)
		}
		assertClosed(t, r)
	}
}
