package lab

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/actorpeer"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func actorLabConfig() ActorPeerConfig {
	return ActorPeerConfig{Profile: ActorPeerProfile, Endpoint: "127.0.0.1:38060",
		HandshakeTimeoutMS: 1000, WriteTimeoutMS: 1000, ReadTimeoutMS: 1000,
		Zones: []ActorPeerAssignment{{ZoneID: 129, InstanceID: 7, Capacity: 8}}}
}
func actorLabJSON(t *testing.T, c ActorPeerConfig) []byte {
	t.Helper()
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func actorLabFile(t *testing.T, c ActorPeerConfig) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "actor.json")
	if err := os.WriteFile(p, actorLabJSON(t, c), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestActorPeerConfigStrictScopeAndLimits(t *testing.T) {
	c := actorLabConfig()
	if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err != nil {
		t.Fatal(err)
	}
	bad := []func(*ActorPeerConfig){
		func(c *ActorPeerConfig) { c.Profile = "world-bootstrap-lab-v1" },
		func(c *ActorPeerConfig) { c.Endpoint = "world:1240" },
		func(c *ActorPeerConfig) { c.Endpoint = "192.0.2.1:38060" },
		func(c *ActorPeerConfig) { c.Endpoint = "localhost:38060" },
		func(c *ActorPeerConfig) { c.Endpoint = "127.0.0.1:0" },
		func(c *ActorPeerConfig) { c.Endpoint = "127.0.0.1:65536" },
		func(c *ActorPeerConfig) { c.HandshakeTimeoutMS = 0 },
		func(c *ActorPeerConfig) { c.ReadTimeoutMS = 3600001 },
		func(c *ActorPeerConfig) { c.WriteTimeoutMS = -1 },
		func(c *ActorPeerConfig) { c.Zones = nil },
		func(c *ActorPeerConfig) { c.Zones[0].ZoneID = 0 },
		func(c *ActorPeerConfig) { c.Zones[0].Capacity = 0 },
		func(c *ActorPeerConfig) { c.Zones[0].Capacity = 10001 },
		func(c *ActorPeerConfig) { c.Zones = append(c.Zones, c.Zones[0]) },
		func(c *ActorPeerConfig) { c.Zones[0].Spawns = []entity.Spawn{{TemplateID: 1}} },
		func(c *ActorPeerConfig) {
			c.Catalog = &ActorPeerCatalogRef{Path: "/data/catalog.zgpack", SHA256: "bad"}
		},
	}
	for i, mutate := range bad {
		c := actorLabConfig()
		mutate(&c)
		if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
			t.Fatalf("invalid config %d admitted", i)
		}
	}
	b := actorLabJSON(t, actorLabConfig())
	for _, raw := range [][]byte{nil, append(append([]byte{}, b...), []byte(" {}")...),
		[]byte(strings.Replace(string(b), `"capacity":8`, `"capacity":8,"unknown":1`, 1)),
		bytes.Repeat([]byte(" "), maxActorPeerConfigBytes+1)} {
		if _, err := decodeActorPeerConfig(raw); err == nil {
			t.Fatal("invalid JSON admitted")
		}
	}
	c = actorLabConfig()
	c.Zones = append(c.Zones, ActorPeerAssignment{ZoneID: 129, InstanceID: 8, Capacity: 8})
	if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err != nil {
		t.Fatal("distinct instance", err)
	}
}

func TestActorPeerOptionsOwnPoolsAndCatalogPin(t *testing.T) {
	c := actorLabConfig()
	c.Catalog = &ActorPeerCatalogRef{Path: "../entity/testdata/content.zgpack", SHA256: "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485"}
	spawn := entity.Spawn{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 0xf0e1d2c3, Scale: 1.25, X: -123.25, Y: 456.5, Z: 78.125}
	c.Zones[0].Spawns = []entity.Spawn{spawn}
	c.Zones = append(c.Zones, ActorPeerAssignment{ZoneID: 129, InstanceID: 8, Capacity: 8, Spawns: []entity.Spawn{spawn}})
	opts, err := actorPeerOptions(c)
	if err != nil {
		t.Fatal(err)
	}
	if opts[0].NPCPool == opts[1].NPCPool || opts[0].NPCPool.Summary().Pending != 1 || opts[1].NPCPool.Summary().Pending != 1 {
		t.Fatal("pool ownership/pending")
	}
	ack := opts[0].Hello
	ack.Kind = 2
	ack.Epoch = 17
	s, err := entity.NewGoActorSession(opts[0].Hello, ack, opts[0].Capacity, opts[0].NPCPool)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if opts[0].NPCPool.Summary().Pending != 0 || opts[1].NPCPool.Summary().Pending != 1 {
		t.Fatal("close crossed assignment")
	}
	c.Catalog.SHA256 = strings.Repeat("0", 64)
	if _, err := actorPeerOptions(c); err == nil {
		t.Fatal("catalog hash mismatch admitted")
	}
}

func actorLabTCP(t *testing.T, invalidAck bool) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c := actorLabConfig()
	c.Endpoint = l.Addr().String()
	c.Zones = append(c.Zones, ActorPeerAssignment{ZoneID: 129, InstanceID: 8, Capacity: 8})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	helloRelease := make(chan struct{})
	serverErr := make(chan error, 2)
	hellos := make(chan wire.GoActorHello, 2)
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		for i := 0; i < 2; i++ {
			conn, e := l.Accept()
			if e != nil {
				serverErr <- e
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				f, e := wire.ReadFrame(conn)
				if e != nil {
					serverErr <- e
					return
				}
				h, e := wire.DecodeGoActorHello(f.Body)
				if e != nil {
					serverErr <- e
					return
				}
				if f.Opcode != wire.GoActorHelloOpcode {
					serverErr <- wire.ErrBody
					return
				}
				hellos <- h
				select {
				case <-helloRelease:
				case <-ctx.Done():
					return
				}
				ack := h
				ack.Kind = 2
				ack.Epoch = uint64(h.InstanceID) + 100
				body, e := wire.EncodeGoActorHello(ack)
				if e != nil {
					serverErr <- e
					return
				}
				if invalidAck {
					body[24] = 0
					body[25] = 0
					body[26] = 0
					body[27] = 0
					body[28] = 0
					body[29] = 0
					body[30] = 0
					body[31] = 0
				}
				if e = wire.WriteFrame(conn, wire.Frame{Opcode: wire.GoActorHelloOpcode, Body: body[:]}); e != nil {
					if !invalidAck {
						serverErr <- e
					}
					return
				}
				// EOF proves cancellation interrupted the client's idle receive.
				if _, e = wire.ReadFrame(conn); e == nil {
					serverErr <- wire.ErrBody
				} else if ne, ok := e.(net.Error); ok && ne.Timeout() {
					serverErr <- e
				}
			}()
		}
	}()
	done := make(chan error, 1)
	ready := make(chan ActorPeerEvent, 2)
	configPath := actorLabFile(t, c)
	go func() {
		done <- ConnectActorPeers(ctx, configPath, time.Second, func(e ActorPeerEvent) {
			if e.Event.Kind == actorpeer.EventReady {
				ready <- e
			}
		})
	}()
	helloScopes := map[uint32]bool{}
	for i := 0; i < 2; i++ {
		select {
		case h := <-hellos:
			if h.ZoneID != 129 || h.Kind != 1 || h.Epoch != 0 || h.Features != wire.GoActorFeaturesV1 {
				t.Fatal(h)
			}
			helloScopes[h.InstanceID] = true
		case <-time.After(3 * time.Second):
			t.Fatal("two Hello requests missing")
		}
	}
	if !helloScopes[7] || !helloScopes[8] {
		t.Fatal(helloScopes)
	}
	close(helloRelease)
	if !invalidAck {
		seen := map[uint32]bool{}
		for i := 0; i < 2; i++ {
			select {
			case e := <-ready:
				if e.GameplayReady || e.ZoneID != 129 || e.Event.Summary.Epoch != uint64(e.InstanceID)+100 {
					t.Fatal(e)
				}
				seen[e.InstanceID] = true
			case <-time.After(3 * time.Second):
				t.Fatal("two ready assignments missing")
			}
		}
		if !seen[7] || !seen[8] {
			t.Fatal(seen)
		}
		cancel()
	}
	select {
	case e := <-done:
		if (e != nil) != invalidAck {
			t.Fatalf("run error %v, invalidAck%v", e, invalidAck)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("peer group did not stop")
	}
	select {
	case <-accepted:
	case <-time.After(3 * time.Second):
		t.Fatal("accept loop leaked")
	}
	wg.Wait()
	select {
	case e := <-serverErr:
		t.Fatal(e)
	default:
	}
}
func TestActorPeerConnectTwoScopesAndCleanup(t *testing.T) { actorLabTCP(t, false) }
func TestActorPeerInvalidAckCancelsSiblings(t *testing.T)  { actorLabTCP(t, true) }

func TestActorPeerWorldDirectProfileAndLimitsAreExplicit(t *testing.T) {
	c := actorLabConfig()
	c.Profile = WorldDirectPeerProfile
	if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
		t.Fatal("missing Direct limits admitted")
	}
	c.WorldDirect = &ActorPeerDirectLimits{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16}
	parsed, err := decodeActorPeerConfig(actorLabJSON(t, c))
	if err != nil {
		t.Fatal(err)
	}
	opts, err := actorPeerOptions(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if opts[0].Hello.Profile != wire.GoActorProfileWorldDirectV2 || opts[0].Hello.Features != wire.GoActorWorldDirectFeaturesV2 || opts[0].WorldDirect == nil {
		t.Fatal(opts)
	}
	c.Profile = ActorPeerProfile
	if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
		t.Fatal("Direct limits silently enabled V1")
	}
	c.Profile = WorldDirectPeerProfile
	c.WorldDirect.MaxRelations = 4097
	if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
		t.Fatal("Direct relation budget exceeded")
	}
}

func TestActorPeerWorldThreatFactsProfileAndLimitsAreExplicit(t *testing.T) {
	c := actorLabConfig()
	c.Profile = WorldThreatFactsPeerProfile
	if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
		t.Fatal("missing H3 limits")
	}
	c.WorldFacts = &ActorPeerDirectLimits{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16}
	parsed, err := decodeActorPeerConfig(actorLabJSON(t, c))
	if err != nil {
		t.Fatal(err)
	}
	opts, err := actorPeerOptions(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if opts[0].Hello.Profile != wire.GoActorProfileWorldThreatFactsV3 || opts[0].Hello.Features != wire.GoActorWorldThreatFactsFeaturesV3 || opts[0].WorldFacts == nil || opts[0].WorldDirect != nil {
		t.Fatal(opts)
	}
	c.WorldDirect = &ActorPeerDirectLimits{MaxOwners: 1, MaxRowsPerOwner: 1, MaxRelations: 1}
	if _, err = decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
		t.Fatal("mixed numeric authorities")
	}
	c.WorldDirect = nil
	c.Profile = ActorPeerProfile
	if _, err = decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
		t.Fatal("facts silently enabled ActorV1")
	}
}
