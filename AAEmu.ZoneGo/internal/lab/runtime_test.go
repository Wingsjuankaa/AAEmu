package lab

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/actorpeer"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func runtimeTestConfig() RuntimeConfig {
	return RuntimeConfig{Profile: ZoneRuntimeProfile, NormalEndpoint: "127.0.0.1:41001", ActorEndpoint: "127.0.0.1:41002",
		Catalog:            ActorPeerCatalogRef{Path: "../entity/testdata/content.zgpack", SHA256: "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485"},
		HandshakeTimeoutMS: 2000, WriteTimeoutMS: 2000, ReadTimeoutMS: 3000, BirthTimeoutMS: 2000, MaxHeldBytes: wire.MaxBodyBytes,
		WorldFacts: ActorPeerDirectLimits{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16},
		Zones: []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 129, NormalInstanceID: 0, ActorInstanceID: 7, RuntimeWorldID: 7, TransformInstanceID: 7, SpatialZoneID: 129, WorldSpawnRouteInstanceID: 0}, Capacity: 4,
			Spawns: []entity.Spawn{{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 0xf0e1d2c3, Scale: 1.25, X: -123.25, Y: 456.5, Z: 78.125}}}}}
}

func runtimeJSON(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRuntimeFactsCapacityRejectsUnrepresentableNPCCohortBeforePreparation(t *testing.T) {
	c := runtimeTestConfig()
	c.Zones[0].Capacity = 8
	for len(c.Zones[0].Spawns) < 5 {
		p := c.Zones[0].Spawns[0]
		p.SpawnerID += uint32(len(c.Zones[0].Spawns))
		c.Zones[0].Spawns = append(c.Zones[0].Spawns, p)
	}
	if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err == nil || !strings.Contains(err.Error(), "facts capacity") {
		t.Fatal("five configured NPCs exceeded four facts owners without an early rejection", err)
	}
	c.WorldFacts.MaxOwners = 5
	if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err != nil {
		t.Fatal("exact per-owner NPC capacity rejected", err)
	}
	other := c.Zones[0]
	other.ZoneID, other.SpatialZoneID = 130, 130
	c.Zones = append(c.Zones, other)
	if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err != nil {
		t.Fatal("independent owner tables were incorrectly summed", err)
	}
	c.WorldFacts.MaxOwners = 8 // Five NPCs plus explicitly provisioned ordinary Players.
	if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err != nil {
		t.Fatal("bounded population workload capacity rejected", err)
	}
}

func TestRuntimePreflightUsesOriginalPreparationWithoutConnections(t *testing.T) {
	c := runtimeTestConfig()
	// Occupied endpoints make any accidental connected startup fail. Preflight
	// prepares sources only; the hosting Tool separately checks port conflicts.
	normal, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer normal.Close()
	actor, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer actor.Close()
	c.NormalEndpoint, c.ActorEndpoint = normal.Addr().String(), actor.Addr().String()
	path := filepath.Join(t.TempDir(), "runtime.json")
	if err = os.WriteFile(path, runtimeJSON(t, c), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := PreflightZoneRuntime(path)
	if err != nil || !result.PreflightOnly || result.Owners != 1 || result.Placements != 1 || result.NetworkConnections != 0 || result.SimulatedActors != 0 {
		t.Fatal(result, err)
	}
	for _, mutate := range []func(*RuntimeConfig){
		func(c *RuntimeConfig) { c.Catalog.SHA256 = strings.Repeat("0", 64) },
		func(c *RuntimeConfig) { c.Zones[0].Spawns = nil },
	} {
		bad := runtimeTestConfig()
		mutate(&bad)
		if err = os.WriteFile(path, runtimeJSON(t, bad), 0600); err != nil {
			t.Fatal(err)
		}
		_, preflightErr := PreflightZoneRuntime(path)
		connectedErr := ConnectZoneRuntimes(context.Background(), path, time.Second, io.NopCloser(strings.NewReader("")), nil)
		if preflightErr == nil || connectedErr == nil || preflightErr.Error() != connectedErr.Error() {
			t.Fatal("preflight and startup validators diverged", preflightErr, connectedErr)
		}
	}
}

func TestRuntimeConfigRequiresExplicitNamespacesAndControl(t *testing.T) {
	if _, err := decodeRuntimeConfig(runtimeJSON(t, runtimeTestConfig())); err != nil {
		t.Fatal(err)
	}
	mutations := []func(*RuntimeConfig){
		func(c *RuntimeConfig) { c.NormalEndpoint = "localhost:41001" },
		func(c *RuntimeConfig) { c.ActorEndpoint = "192.0.2.1:41002" },
		func(c *RuntimeConfig) { c.ActorEndpoint = c.NormalEndpoint },
		func(c *RuntimeConfig) { c.Profile = WorldStatePeerProfile },
		func(c *RuntimeConfig) { c.Zones[0].RuntimeWorldID = 0 },
		func(c *RuntimeConfig) { c.Zones[0].SpatialZoneID = 221 },
		func(c *RuntimeConfig) { c.Zones = append(c.Zones, c.Zones[0]) },
		func(c *RuntimeConfig) { c.MaxHeldBytes = 0 },
		func(c *RuntimeConfig) { c.Zones[0].Spawns = nil },
	}
	for i, mutate := range mutations {
		c := runtimeTestConfig()
		mutate(&c)
		if _, err := decodeRuntimeConfig(runtimeJSON(t, c)); err == nil {
			t.Fatalf("invalid config %d accepted", i)
		}
	}
	b := runtimeJSON(t, runtimeTestConfig())
	for _, raw := range [][]byte{bytes.Replace(b, []byte(`"normal_instance_id":0,`), nil, 1), bytes.Replace(b, []byte(`"normal_instance_id":0`), []byte(`"normal_instance_id":null`), 1), append(append([]byte{}, b...), []byte(" {}")...)} {
		if _, err := decodeRuntimeConfig(raw); err == nil {
			t.Fatal("implicit namespace/surplus accepted")
		}
	}
	ticket := RuntimeTicket{RuntimeMapping: runtimeTestConfig().Zones[0].RuntimeMapping, NormalSessionID: 0, Generation: 10, ControlSerial: 31, ActorEpoch: 77}
	command := RuntimeControl{Command: "activate", RuntimeTicket: ticket}
	if _, err := decodeRuntimeControl(runtimeJSON(t, command)); err != nil {
		t.Fatal(err)
	}
	command.Slot = new(int)
	if _, err := decodeRuntimeControl(runtimeJSON(t, command)); err == nil {
		t.Fatal("activate with slot")
	}
	command.Command = "request_birth"
	if _, err := decodeRuntimeControl(runtimeJSON(t, command)); err != nil {
		t.Fatal(err)
	}
	command.Slot = nil
	if _, err := decodeRuntimeControl(runtimeJSON(t, command)); err == nil {
		t.Fatal("implicit slot0")
	}
	if _, err := decodeRuntimeControl(bytes.Replace(runtimeJSON(t, command), []byte(`"normal_session_id":0,`), nil, 1)); err == nil {
		t.Fatal("implicit connection identity")
	}
}

func TestRuntimeZeroReadTimeoutIsExplicitAndDoesNotDisableOtherLimits(t *testing.T) {
	for _, profile := range []string{ZoneRuntimeProfile, ZoneActionsProfile, ZoneSceneProfile} {
		c := runtimeTestConfig()
		if runtimeActionProfile(profile) {
			c = actionsTestConfig()
		}
		c.Profile, c.ReadTimeoutMS = profile, 0
		b := runtimeJSON(t, c)
		if _, err := decodeRuntimeConfig(b); err != nil {
			t.Fatal(profile, err)
		}
		for _, raw := range [][]byte{
			bytes.Replace(b, []byte(`"read_timeout_ms":0,`), nil, 1),
			bytes.Replace(b, []byte(`"read_timeout_ms":0`), []byte(`"read_timeout_ms":null`), 1),
		} {
			if _, err := decodeRuntimeConfig(raw); err == nil {
				t.Fatal("implicit zero inactivity deadline accepted", profile)
			}
		}
		for _, field := range []string{"handshake_timeout_ms", "write_timeout_ms", "birth_timeout_ms", "read_timeout_ms", "action_timeout_ms"} {
			if field == "action_timeout_ms" && !runtimeActionProfile(profile) {
				continue
			}
			for _, value := range []int{-1, 3600001, 0} {
				if field == "read_timeout_ms" && value == 0 {
					continue
				}
				var fields map[string]any
				if err := json.Unmarshal(b, &fields); err != nil {
					t.Fatal(err)
				}
				fields[field] = value
				if _, err := decodeRuntimeConfig(runtimeJSON(t, fields)); err == nil {
					t.Fatalf("%s %s=%d accepted", profile, field, value)
				}
			}
		}
	}
}

func TestRuntimeDurationBoundsCloseOwnedControl(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent-runtime.json")
	for _, duration := range []time.Duration{-time.Second, -time.Nanosecond, time.Nanosecond, time.Second - 1, time.Hour + 1, 0, time.Second, time.Hour} {
		reader, writer := io.Pipe()
		err := ConnectZoneRuntimes(context.Background(), missing, duration, reader, nil)
		valid := duration == 0 || duration >= time.Second && duration <= time.Hour
		if err == nil || (valid && !os.IsNotExist(err)) || (!valid && !strings.Contains(err.Error(), "duration")) {
			t.Fatalf("duration %v: %v", duration, err)
		}
		if _, err := writer.Write([]byte("x")); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal("control not closed on validation/open failure", err)
		}
		writer.Close()
	}
}

// The body is an existing synthetic original-writer fixture, normalized only
// to this ambient cohort, as in the entity/actorpeer tests. It is not retail
// traffic or a substitute for the separately linked original C# factory proof.
func runtimeNPCBody(t testing.TB) []byte {
	t.Helper()
	raw, err := os.ReadFile("../entity/testdata/entity-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Fixtures []struct {
			Name string `json:"name"`
			Body string `json:"body_hex"`
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range data.Fixtures {
		if fixture.Name != "npc-appearance-3" {
			continue
		}
		body, err := hex.DecodeString(fixture.Body)
		if err != nil || len(body) < 40 {
			t.Fatal("NPC fixture", err)
		}
		body[4], body[5] = 0, 0
		binary.LittleEndian.PutUint16(body[6:], 0)
		clear(body[8:31])
		clear(body[len(body)-9:])
		return body
	}
	t.Fatal("missing NPC fixture")
	return nil
}

func TestRuntimeTCPActivationBarrierRoutingAndPeerLoss(t *testing.T) {
	for _, scenario := range []struct {
		name                                                         string
		actorFirst, observerPanic, closedPanic, ownDeadline, actions bool
		permanent, cancelRun, actionTimeout                          bool
	}{
		{name: "normal-first-control-EOF"},
		{name: "actor-first-normal-EOF", actorFirst: true},
		{name: "observer-panic-after-ACK", actorFirst: true, observerPanic: true},
		{name: "observer-panic-during-cancelled-close", closedPanic: true},
		{name: "bounded-run-with-controller-open", ownDeadline: true},
		{name: "H5-actions-routing-with-controller-open", ownDeadline: true, actions: true},
		{name: "permanent-H4-zero-idle-context-cancel", permanent: true, cancelRun: true},
		{name: "permanent-H5-zero-idle-context-cancel", permanent: true, cancelRun: true, actions: true},
		{name: "permanent-zero-idle-control-EOF-still-fatal", permanent: true},
		{name: "permanent-zero-idle-action-timeout-still-fatal", permanent: true, actions: true, actionTimeout: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			actorFirst := scenario.actorFirst
			normalListener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer normalListener.Close()
			actorListener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer actorListener.Close()
			c := runtimeTestConfig()
			if scenario.actions {
				c = actionsTestConfig()
			}
			if scenario.permanent {
				c.ReadTimeoutMS = 0
			}
			c.NormalEndpoint = normalListener.Addr().String()
			c.ActorEndpoint = actorListener.Addr().String()
			path := filepath.Join(t.TempDir(), "runtime.json")
			if err = os.WriteFile(path, runtimeJSON(t, c), 0600); err != nil {
				t.Fatal(err)
			}
			reader, writer := io.Pipe()
			defer writer.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			events := make(chan RuntimeEvent, 128)
			finished := make(chan error, 1)
			runFor := 5 * time.Second
			if scenario.ownDeadline {
				runFor = time.Second
			}
			if scenario.permanent {
				runFor = 0
			}
			go func() {
				finished <- ConnectZoneRuntimes(ctx, path, runFor, reader, func(e RuntimeEvent) {
					if scenario.observerPanic && e.Kind == "birth_committed" {
						panic("observer fault after actual ACK write")
					}
					if scenario.closedPanic && e.Kind == "runtime_closed" {
						panic("observer fault during cancelled close")
					}
					events <- e
				})
			}()
			defer func() { cancel(); writer.Close() }()
			normalListener.(*net.TCPListener).SetDeadline(time.Now().Add(3 * time.Second))
			normal, err := normalListener.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer normal.Close()
			read := func(conn net.Conn) wire.Frame {
				t.Helper()
				conn.SetReadDeadline(time.Now().Add(2 * time.Second))
				f, e := wire.ReadFrame(conn)
				if e != nil {
					t.Fatal(e)
				}
				return f
			}
			write := func(conn net.Conn, f wire.Frame) {
				t.Helper()
				conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
				if e := wire.WriteFrame(conn, f); e != nil {
					t.Fatal(e)
				}
			}
			noFrame := func(conn net.Conn) {
				t.Helper()
				conn.SetReadDeadline(time.Now().Add(30 * time.Millisecond))
				_, e := wire.ReadFrame(conn)
				if timeout, ok := e.(net.Error); !ok || !timeout.Timeout() {
					t.Fatalf("unexpected frame/closure before barrier: %v", e)
				}
			}
			wait := func(kind string) RuntimeEvent {
				t.Helper()
				timer := time.NewTimer(2 * time.Second)
				defer timer.Stop()
				for {
					select {
					case e := <-events:
						if e.Kind == kind {
							return e
						}
					case err := <-finished:
						t.Fatalf("run ended before %s: %v", kind, err)
					case <-timer.C:
						t.Fatalf("no event %s", kind)
					}
				}
			}
			joinFrame := read(normal)
			join, err := wire.DecodeJoin(joinFrame.Body)
			if err != nil || join.ZoneID != 129 || join.InstanceID != 0 {
				t.Fatal(join, err)
			}
			response := make([]byte, 20)
			response[2], response[4] = 1, 1
			write(normal, wire.Frame{Opcode: wire.WZJoinResponse, Body: response})
			for _, f := range []wire.Frame{{Opcode: 0x13, Body: make([]byte, 5)}, {Opcode: 0x14, Body: make([]byte, 5)}, {Opcode: 5, Body: []byte{1, 0}}, {Opcode: 0x85, Body: make([]byte, 4)}} {
				write(normal, f)
			}
			actorListener.(*net.TCPListener).SetDeadline(time.Now().Add(3 * time.Second))
			actor, err := actorListener.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer actor.Close()
			hello, err := wire.DecodeGoActorHello(read(actor).Body)
			if err != nil {
				t.Fatal(err)
			}
			if (scenario.actions && (hello.Profile != wire.GoActorProfileWorldActionsV5 || hello.Features != wire.GoActorWorldActionsFeaturesV5)) ||
				(!scenario.actions && (hello.Profile != wire.GoActorProfileWorldStateV4 || hello.Features != wire.GoActorWorldStateFeaturesV4)) {
				t.Fatal("runtime selected an implicit action profile", hello)
			}
			hello.Kind, hello.Epoch = 2, 77
			ack, err := wire.EncodeGoActorHello(hello)
			if err != nil {
				t.Fatal(err)
			}
			write(actor, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: ack[:]})
			ready := wait("runtime_transports_ready")
			if ready.ActorEpoch != 77 || ready.GameplayReady || ready.Summary != nil {
				t.Fatal(ready)
			}
			noFrame(normal) // Both transports ready is insufficient authority to spawn.
			ticket := RuntimeTicket{RuntimeMapping: c.Zones[0].RuntimeMapping, NormalSessionID: 19, Generation: 10, ControlSerial: 31, ActorEpoch: 77}
			send := func(command RuntimeControl) {
				t.Helper()
				if e := json.NewEncoder(writer).Encode(command); e != nil {
					t.Fatal(e)
				}
			}
			send(RuntimeControl{Command: "activate", RuntimeTicket: ticket})
			wait("owner_activated")
			for {
				if e := wait("bootstrap"); e.Summary.Bootstrap.Complete {
					break
				}
			}
			slot := 0
			stale := ticket
			stale.Generation--
			send(RuntimeControl{Command: "request_birth", RuntimeTicket: stale, Slot: &slot})
			wait("control_rejected")
			noFrame(normal)
			send(RuntimeControl{Command: "request_birth", RuntimeTicket: ticket, Slot: &slot})
			request := read(normal)
			expected, err := c.Zones[0].Spawns[0].AmbientFrame()
			if err != nil || request.Opcode != expected.Opcode || !bytes.Equal(request.Body, expected.Body) {
				t.Fatal("not the native spawn request", err)
			}
			body := runtimeNPCBody(t)
			npc, err := entity.DecodeNPC(body)
			if err != nil {
				t.Fatal(err)
			}
			birth := wire.GoActorContext{Operation: wire.GoActorBegin, Epoch: 77, Token: 1, Revision: 1, ID: npc.ID, Kind: wire.GoActorNPC, SnapshotSHA256: sha256.Sum256(body), Stats: wire.GoActorStatContext{AggroGetterBits: math.Float32bits(100), IncomingGetterBits: math.Float32bits(100), AggroFactorBits: math.Float32bits(1), IncomingFactorBits: math.Float32bits(1)}}
			contextBody, err := wire.EncodeGoActorContext(birth)
			if err != nil {
				t.Fatal(err)
			}
			write(actor, wire.Frame{Opcode: wire.GoActorContextOpcode, Body: contextBody[:]})
			first, second := normal, actor
			firstKind := "normal_birth_matched"
			if actorFirst {
				first, second, firstKind = actor, normal, "actor_birth_held"
			}
			write(first, wire.Frame{Opcode: 2, Body: body})
			wait(firstKind)
			noFrame(actor)
			write(second, wire.Frame{Opcode: 2, Body: body})
			reply := read(actor)
			receipt, err := wire.DecodeGoActorReceipt(reply.Body)
			if err != nil || reply.Opcode != wire.GoActorReceiptOpcode || receipt.ID != npc.ID || receipt.SnapshotSHA256 != birth.SnapshotSHA256 {
				t.Fatal(receipt, err)
			}
			if !scenario.observerPanic {
				committed := wait("birth_committed")
				if committed.Summary.Actors.NPCs != 1 || committed.Summary.PendingBirths != 0 || committed.Summary.HeldBytes != 0 || committed.GameplayReady {
					t.Fatal(committed)
				}
				if committed.Profile != c.Profile || committed.Actor == nil || !committed.Actor.HasActor {
					t.Fatal("missing negotiated profile/full local actor reference", committed)
				}
				ref := committed.Actor.Actor.Ref
				delay := int32(1)
				send(RuntimeControl{Command: "request_remove", RuntimeTicket: ticket, ActorRef: &ref, RemoveDelayMS: &delay})
				if !scenario.actions {
					wait("control_rejected")
					noFrame(actor) // H4 does not gain actions from the new JSON decoder.
				} else {
					actionFrame := read(actor)
					action, e := wire.DecodeZoneActionRequest(actionFrame.Body)
					if e != nil || actionFrame.Opcode != wire.ZoneActionRequestOpcode || action.Life.ID != npc.ID ||
						action.Life.Token != birth.Token || action.Ticket.NormalInstanceID != 0 ||
						action.Ticket.RuntimeWorldID != 7 || action.Ticket.WorldSpawnRouteInstanceID != 7 ||
						action.RemoveDelayMilliseconds != 1 || action.Sequence != 1 {
						t.Fatal("action not routed through the provisioned H5 peer", action, e)
					}
					ack := wire.ZoneActionAck{Ticket: action.Ticket, Sequence: action.Sequence, Kind: action.Kind,
						Life: action.Life, RequestSHA256: sha256.Sum256(actionFrame.Body), Status: wire.ZoneActionRejectedBeforeCommit}
					ackBody, e := wire.EncodeZoneActionAck(ack)
					if e != nil {
						t.Fatal(e)
					}
					if !scenario.actionTimeout {
						write(actor, wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: ackBody[:]})
						ackEvent := wait("action_ack")
						if ackEvent.ActionAck == nil || *ackEvent.ActionAck != ack || ackEvent.Summary.Actors.NPCs != 1 {
							t.Fatal("action ACK failed to correlate without retiring NPC", ackEvent)
						}
					}
					noFrame(normal) // Actions never escape onto the ID-only normal stream.
				}
				noFrame(normal) // H4-first completion on normal must reply to ACTOR only.
				if scenario.permanent && !scenario.actionTimeout {
					// Both peers and the control writer remain open. There is no
					// lifetime or idle-read deadline to end this settled live owner.
					select {
					case err := <-finished:
						t.Fatal("permanent runtime ended before cancellation/control EOF", err)
					case <-time.After(80 * time.Millisecond):
					}
				}
				if scenario.actionTimeout {
					// No ACK: the action deadline must still fail closed, even
					// with lifetime=0 and no inactivity deadline on either reader.
				} else if scenario.cancelRun {
					cancel()
				} else if scenario.ownDeadline {
					// Keep the controller writer and both server sockets open:
					// only the worker's own bounded deadline may finish this case.
				} else if scenario.closedPanic {
					cancel()
				} else if actorFirst {
					normal.Close()
				} else {
					writer.Close()
				}
			}
			select {
			case err := <-finished:
				if (scenario.ownDeadline || scenario.cancelRun) && err != nil {
					t.Fatal("bounded shutdown returned a fault", err)
				}
				if !scenario.ownDeadline && !scenario.cancelRun && err == nil {
					t.Fatal("peer/control loss accepted")
				}
				if scenario.actionTimeout && (err == nil || !strings.Contains(err.Error(), "action timeout")) {
					t.Fatal("action deadline lost", err)
				}
				if (scenario.observerPanic || scenario.closedPanic) && !errors.Is(err, actorpeer.ErrObserver) {
					t.Fatal("observer failure lost", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("loss did not close and join readers")
			}
			actor.SetReadDeadline(time.Now().Add(time.Second))
			if _, e := wire.ReadFrame(actor); e == nil {
				t.Fatal("actor channel remained usable")
			} else if n, ok := e.(net.Error); ok && n.Timeout() {
				t.Fatal("actor channel not closed")
			}
			if !actorFirst || scenario.observerPanic {
				normal.SetReadDeadline(time.Now().Add(time.Second))
				if _, e := wire.ReadFrame(normal); e == nil {
					t.Fatal("normal channel remained usable")
				} else if n, ok := e.(net.Error); ok && n.Timeout() {
					t.Fatal("normal channel not closed")
				}
			}
		})
	}
}

func TestRuntimeHandshakeWriteUsesEarlierDeadline(t *testing.T) {
	for _, parentEarlier := range []bool{false, true} {
		t.Run(map[bool]string{false: "handshake", true: "parent"}[parentEarlier], func(t *testing.T) {
			left, right := net.Pipe()
			defer left.Close()
			defer right.Close()
			ctx := context.Background()
			var cancel context.CancelFunc
			upper := time.Now().Add(30 * time.Millisecond)
			if parentEarlier {
				ctx, cancel = context.WithTimeout(ctx, 30*time.Millisecond)
				defer cancel()
				upper = time.Now().Add(time.Second)
			}
			started := time.Now()
			// The peer does not read: even the header write must obey the earlier
			// absolute deadline, despite a much longer ordinary write timeout.
			err := writeRuntimeFrame(ctx, left, wire.Frame{Opcode: wire.GoActorHelloOpcode}, time.Second, upper)
			n, ok := err.(net.Error)
			if !ok || !n.Timeout() || time.Since(started) > 500*time.Millisecond {
				t.Fatal("handshake write extended its budget", err, time.Since(started))
			}
		})
	}
}
