package lab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func actionsTestConfig() RuntimeConfig {
	c := runtimeTestConfig()
	c.Profile, c.ActionTimeoutMS = ZoneActionsProfile, 500
	c.Zones[0].WorldSpawnRouteInstanceID = c.Zones[0].RuntimeWorldID
	return c
}

// Real semantic owner, with only the existing synthetic original-writer NPC
// fixture. It tests socket/deadline plumbing, not the C# factory or gameplay.
func actionWriteOwner(t testing.TB) (*runtimeowner.Owner, wire.Frame) {
	t.Helper()
	c := actionsTestConfig()
	z := c.Zones[0]
	cat, err := catalog.Load(c.Catalog.Path, c.Catalog.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	ticket := RuntimeTicket{RuntimeMapping: z.RuntimeMapping, NormalSessionID: 19, Generation: 10, ControlSerial: 31, ActorEpoch: 77}.ownerTicket()
	hello := wire.GoActorHello{Kind: 1, Profile: wire.GoActorProfileWorldActionsV5, ZoneID: z.ZoneID,
		InstanceID: z.ActorInstanceID, Features: wire.GoActorWorldActionsFeaturesV5}
	ack := hello
	ack.Kind, ack.Epoch = 2, ticket.ActorEpoch
	o, err := runtimeowner.New(runtimeowner.Options{Ticket: ticket, Request: hello, Ack: ack, Content: content,
		Capacity: 4, Spawns: z.Spawns, WorldFacts: aggro.WorldThreatFactsLimitsLab{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16},
		BirthTimeout: time.Second, ActionTimeout: 30 * time.Millisecond, MaxHeldBytes: wire.MaxBodyBytes})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(o.Close)
	for _, f := range []wire.Frame{{Opcode: 0x13, Body: make([]byte, 5)}, {Opcode: 0x14, Body: make([]byte, 5)},
		{Opcode: 5, Body: []byte{1, 0}}, {Opcode: 0x85, Body: make([]byte, 4)}} {
		if _, err = o.Handle(ticket, runtimeowner.SideNormal, f, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = o.RequestBirth(ticket, 0, 0); err != nil {
		t.Fatal(err)
	}
	body := runtimeNPCBody(t)
	npc, err := entity.DecodeNPC(body)
	if err != nil {
		t.Fatal(err)
	}
	birth := wire.GoActorContext{Operation: wire.GoActorBegin, Epoch: 77, Token: 1, Revision: 1, ID: npc.ID,
		Kind: wire.GoActorNPC, SnapshotSHA256: sha256.Sum256(body), Stats: wire.GoActorStatContext{AggroGetterBits: math.Float32bits(100),
			IncomingGetterBits: math.Float32bits(100), AggroFactorBits: math.Float32bits(1), IncomingFactorBits: math.Float32bits(1)}}
	encoded, err := wire.EncodeGoActorContext(birth)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		side  runtimeowner.Side
		frame wire.Frame
	}{
		{runtimeowner.SideNormal, wire.Frame{Opcode: 2, Body: body}},
		{runtimeowner.SideActor, wire.Frame{Opcode: wire.GoActorContextOpcode, Body: encoded[:]}},
		{runtimeowner.SideActor, wire.Frame{Opcode: 2, Body: body}},
	} {
		if _, err = o.Handle(ticket, f.side, f.frame, 0); err != nil {
			t.Fatal(err)
		}
	}
	a, ok := o.Lookup(npc.ID)
	if !ok {
		t.Fatal("missing fixture actor")
	}
	frame, err := o.RequestRemove(ticket, a.Ref, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return o, frame
}

func TestRuntimeActionDeadlineBoundsEveryBlockedWrite(t *testing.T) {
	for _, kind := range []string{"action", "retire_receipt", "normal_heartbeat"} {
		t.Run(kind, func(t *testing.T) {
			o, frame := actionWriteOwner(t)
			if kind == "retire_receipt" {
				frame = wire.Frame{Opcode: wire.GoActorReceiptOpcode, Body: make([]byte, 80)}
			}
			if kind == "normal_heartbeat" {
				frame = wire.Frame{Opcode: wire.ZWHeartbeat}
			}
			left, right := net.Pipe()
			defer left.Close()
			defer right.Close()
			started := time.Now()
			err := writeRuntimeOwnerFrame(context.Background(), left, frame, time.Hour, started, o)
			elapsed := time.Since(started)
			n, ok := err.(net.Error)
			if !ok || !n.Timeout() || elapsed < 20*time.Millisecond || elapsed > 500*time.Millisecond {
				t.Fatalf("pending action did not bound blocked %s write: %v, %s", kind, err, elapsed)
			}
		})
	}
}

func TestRuntimeActionsExplicitProfileAndFullMapping(t *testing.T) {
	c := actionsTestConfig()
	if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err != nil {
		t.Fatal(err)
	}
	for i, mutate := range []func(*RuntimeConfig){
		func(c *RuntimeConfig) { c.ActionTimeoutMS = 0 },
		func(c *RuntimeConfig) { c.ActionTimeoutMS = 3600001 },
		func(c *RuntimeConfig) { c.Profile = ZoneRuntimeProfile },
		func(c *RuntimeConfig) { c.Zones[0].TransformInstanceID = 8 },
		func(c *RuntimeConfig) { c.Zones[0].WorldSpawnRouteInstanceID = 0 },
		func(c *RuntimeConfig) { c.Zones[0].NormalInstanceID = 8 },
	} {
		c := actionsTestConfig()
		mutate(&c)
		if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err == nil {
			t.Fatalf("invalid actions provisioning %d admitted", i)
		}
	}
	c = actionsTestConfig()
	copy := c.Zones[0]
	copy.NormalInstanceID, copy.ActorInstanceID, copy.RuntimeWorldID = 8, 8, 8
	copy.TransformInstanceID, copy.WorldSpawnRouteInstanceID = 8, 8
	c.Zones = append(c.Zones, copy)
	if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err != nil {
		t.Fatal("distinct original World mappings rejected", err)
	}
	c.Zones[1].NormalInstanceID = 0
	if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err == nil {
		t.Fatal("two normal-zero owners with the same logical key admitted")
	}
}

// Configuration decoding only: no catalog, physics or World factory is run.
func mainWorldZeroSceneConfig() RuntimeConfig {
	c := actionsTestConfig()
	c.Profile = ZoneSceneProfile
	c.Zones = []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 179, SpatialZoneID: 179}, Capacity: 2,
		Spawns: []entity.Spawn{{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 8172,
			Scale: 1.05, X: 1387.93, Y: 1768.73, Z: 126.146}}}}
	return c
}

func TestRuntimeSceneMainWorldZeroMapping(t *testing.T) {
	c := mainWorldZeroSceneConfig()
	got, err := decodeRuntimeConfig(runtimeJSON(t, c))
	if err != nil || len(got.Zones) != 1 || got.Profile != ZoneSceneProfile || got.Zones[0].RuntimeMapping != c.Zones[0].RuntimeMapping {
		t.Fatal("explicit coherent MainWorld0 mapping rejected or changed", got, err)
	}
	for name, mutate := range map[string]func(*RuntimeConfig){
		"normal-only":    func(c *RuntimeConfig) { c.Zones[0].NormalInstanceID = 7 },
		"actor-only":     func(c *RuntimeConfig) { c.Zones[0].ActorInstanceID = 7 },
		"runtime-only":   func(c *RuntimeConfig) { c.Zones[0].RuntimeWorldID = 7 },
		"transform-only": func(c *RuntimeConfig) { c.Zones[0].TransformInstanceID = 7 },
		"route-only":     func(c *RuntimeConfig) { c.Zones[0].WorldSpawnRouteInstanceID = 7 },
		"spatial-only":   func(c *RuntimeConfig) { c.Zones[0].SpatialZoneID = 129 },
		"zone-zero":      func(c *RuntimeConfig) { c.Zones[0].ZoneID, c.Zones[0].SpatialZoneID = 0, 0 },
		"sentinel": func(c *RuntimeConfig) {
			z := &c.Zones[0]
			z.NormalInstanceID, z.ActorInstanceID, z.RuntimeWorldID = math.MaxUint32, math.MaxUint32, math.MaxUint32
			z.TransformInstanceID, z.WorldSpawnRouteInstanceID = math.MaxUint32, math.MaxUint32
		},
		"duplicate-key": func(c *RuntimeConfig) { c.Zones = append(c.Zones, c.Zones[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := mainWorldZeroSceneConfig()
			mutate(&bad)
			if _, err := decodeRuntimeConfig(runtimeJSON(t, bad)); err == nil {
				t.Fatal("incoherent/sentinel/duplicate MainWorld0 mapping admitted")
			}
		})
	}
}

func TestRuntimeSceneMainWorldZeroActivationCounterBounds(t *testing.T) {
	for _, counter := range []uint64{1, wire.GoActorMaxCounter} {
		control := RuntimeControl{Command: "activate", RuntimeTicket: RuntimeTicket{
			RuntimeMapping: mainWorldZeroSceneConfig().Zones[0].RuntimeMapping,
			Generation:     counter, ControlSerial: counter, ActorEpoch: counter}}
		got, err := decodeRuntimeControl(runtimeJSON(t, control))
		if err != nil || got != control {
			t.Fatal("coherent MainWorld0 activation changed/rejected", got, err)
		}
		for _, invalid := range []uint64{0, wire.GoActorMaxCounter + 1} {
			for field := 0; field < 3; field++ {
				bad := control
				switch field {
				case 0:
					bad.Generation = invalid
				case 1:
					bad.ControlSerial = invalid
				case 2:
					bad.ActorEpoch = invalid
				}
				if _, err := decodeRuntimeControl(runtimeJSON(t, bad)); err == nil {
					t.Fatalf("MainWorld0 accepted invalid counter field %d value %d", field, invalid)
				}
			}
		}
	}
}

func actionTestControl(t testing.TB) RuntimeControl {
	t.Helper()
	c := actionsTestConfig()
	ticket := RuntimeTicket{RuntimeMapping: c.Zones[0].RuntimeMapping, NormalSessionID: 19,
		Generation: 10, ControlSerial: 31, ActorEpoch: 77}
	ref := entity.GoActorRef{Epoch: 77, WorldToken: 2, Generation: 3, LocalSession: 4,
		ZoneID: 129, InstanceID: 7, ID: 42, Kind: wire.GoActorNPC}
	f, err := wire.EncodeUnitMoves([]wire.UnitMove{{ID: 42, Flags: 2, ActorFlags: 4,
		X: 960.125, Y: 456.5, Z: 78.125, Velocity: [3]int16{128, -24, 0}, Rotation: [3]int8{0, 0, -128}}})
	if err != nil || len(f.Body) != 40 {
		t.Fatal("simple original movement fixture", err)
	}
	body := hex.EncodeToString(f.Body)
	return RuntimeControl{Command: "request_move", RuntimeTicket: ticket, ActorRef: &ref, MoveBodyHex: &body}
}

func TestRuntimeActionsControlRequiresExactReferenceAndWholeMove(t *testing.T) {
	good := actionTestControl(t)
	decoded, err := decodeRuntimeControl(runtimeJSON(t, good))
	if err != nil || *decoded.ActorRef != *good.ActorRef {
		t.Fatal(decoded, err)
	}
	m, err := decoded.unitMove()
	if err != nil || m.ID != 42 || m.X != 960.125 || m.Rotation[2] != -128 || m.Velocity[1] != -24 {
		t.Fatal("raw movement changed in control parser", m, err)
	}
	for i, mutate := range []func(*RuntimeControl){
		func(c *RuntimeControl) { c.ActorRef = nil },
		func(c *RuntimeControl) { c.ActorRef.LocalSession = 0 },
		func(c *RuntimeControl) { c.ActorRef.Generation = 0 },
		func(c *RuntimeControl) { c.ActorRef.WorldToken = 0 },
		func(c *RuntimeControl) { c.ActorRef.Epoch++ },
		func(c *RuntimeControl) { c.ActorRef.InstanceID = 0 },
		func(c *RuntimeControl) { c.ActorRef.ZoneID++ },
		func(c *RuntimeControl) { c.ActorRef.Kind = wire.GoActorCharacter },
		func(c *RuntimeControl) { c.ActorRef.ID++ },
		func(c *RuntimeControl) { c.Slot = new(int) },
		func(c *RuntimeControl) { c.RemoveDelayMS = new(int32) },
		func(c *RuntimeControl) { c.MoveBodyHex = nil },
		func(c *RuntimeControl) { *c.MoveBodyHex += "00" },
		func(c *RuntimeControl) { *c.MoveBodyHex = "zz" + (*c.MoveBodyHex)[2:] },
		func(c *RuntimeControl) { *c.MoveBodyHex = "02000000" + (*c.MoveBodyHex)[8:] },
		func(c *RuntimeControl) { *c.MoveBodyHex = (*c.MoveBodyHex)[:24] + "10" + (*c.MoveBodyHex)[26:] },
		func(c *RuntimeControl) { c.Command = "activate" },
	} {
		c := actionTestControl(t)
		mutate(&c)
		if _, err := decodeRuntimeControl(runtimeJSON(t, c)); err == nil {
			t.Fatalf("invalid action control %d admitted", i)
		}
	}
	good.Command, good.MoveBodyHex, good.RemoveDelayMS = "request_remove", nil, new(int32)
	for _, delay := range []int32{-1, 0, 1, 2147483647} {
		*good.RemoveDelayMS = delay // positive delays are a World policy rejection, not a malformed i32.
		if _, err := decodeRuntimeControl(runtimeJSON(t, good)); err != nil {
			t.Fatal("signed delay cannot cross controller unchanged", delay, err)
		}
	}
	good.RemoveDelayMS = nil
	if _, err := decodeRuntimeControl(runtimeJSON(t, good)); err == nil {
		t.Fatal("implicit remove delay admitted")
	}
	raw := runtimeJSON(t, actionTestControl(t))
	for _, b := range [][]byte{append(append([]byte{}, raw...), []byte(" {}")...),
		bytes.Replace(raw, []byte(`"LocalSession":4`), []byte(`"LocalSession":4,"another":0`), 1),
		bytes.Replace(raw, []byte(`"WorldToken":2,`), nil, 1)} {
		if _, err := decodeRuntimeControl(b); err == nil {
			t.Fatal("unknown fields, omitted incarnation or surplus admitted")
		}
	}
}

func TestRuntimeAimReadControlRequiresPairAndNoActionUnion(t *testing.T) {
	testRuntimePairReadControl(t, "request_aim_pair")
}
func TestRuntimeLevelReadControlRequiresPairAndNoActionUnion(t *testing.T) {
	testRuntimePairReadControl(t, "request_level_pair")
}
func testRuntimePairReadControl(t *testing.T, command string) {
	base := actionTestControl(t)
	witness := runtimeowner.ScenePairWitnessLab{Available: true,
		Caster:         wire.WorldThreatLife{Token: 1, ID: 42, Kind: wire.GoActorNPC, SnapshotSHA256: [32]byte{1}},
		Target:         wire.WorldThreatLife{Token: 2, ID: 43, Kind: wire.GoActorCharacter, SnapshotSHA256: [32]byte{2}},
		CasterRevision: 3, TargetRevision: 4, PairBaselineDigest: [32]byte{3}}
	good := RuntimeControl{Command: command, RuntimeTicket: base.RuntimeTicket, PairWitness: &witness}
	decoded, err := decodeRuntimeControl(runtimeJSON(t, good))
	if err != nil || decoded.PairWitness == nil || *decoded.PairWitness != witness {
		t.Fatal(decoded, err)
	}
	for _, mutate := range []func(*RuntimeControl){
		func(c *RuntimeControl) { c.PairWitness = nil }, func(c *RuntimeControl) { c.PairWitness.Available = false },
		func(c *RuntimeControl) { c.PairWitness.Target.Kind = wire.GoActorNPC }, func(c *RuntimeControl) { c.PairWitness.Target.ID = c.PairWitness.Caster.ID },
		func(c *RuntimeControl) { c.PairWitness.Caster.SnapshotSHA256 = [32]byte{} }, func(c *RuntimeControl) { c.PairWitness.PairBaselineDigest = [32]byte{} },
		func(c *RuntimeControl) { c.PairWitness.TargetRevision = 0 }, func(c *RuntimeControl) { c.PairWitness.CasterRevision = wire.GoActorMaxCounter + 1 },
		func(c *RuntimeControl) { c.ActorRef = base.ActorRef }, func(c *RuntimeControl) { c.MoveBodyHex = base.MoveBodyHex },
		func(c *RuntimeControl) { c.RemoveDelayMS = new(int32) }, func(c *RuntimeControl) { c.Slot = new(int) }, func(c *RuntimeControl) { c.Command = "request_birth" },
	} {
		w := witness
		c := good
		c.PairWitness = &w
		mutate(&c)
		if _, err := decodeRuntimeControl(runtimeJSON(t, c)); err == nil {
			t.Fatal("mixed or incomplete Aim read admitted", c)
		}
	}
	// An unavailable event retains only request identity, never default shapes
	// that an external observer could misread as a qualified zero-height model.
	raw := runtimeJSON(t, RuntimeAimReadEvent{Witness: witness})
	if bytes.Contains(raw, []byte(`"snapshot"`)) || bytes.Contains(raw, []byte(`"CasterFacts"`)) {
		t.Fatal(string(raw))
	}
}
