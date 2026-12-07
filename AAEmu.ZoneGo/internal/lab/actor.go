package lab

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/actorpeer"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

const ActorPeerProfile = "go-private-actors-lab-v1"
const WorldDirectPeerProfile = "go-private-world-direct-lab-v2"
const WorldThreatFactsPeerProfile = "go-private-world-threat-facts-lab-v3"
const WorldStatePeerProfile = "go-private-world-state-lab-v4"
const maxActorPeerConfigBytes = 128 * 1024

// ActorPeerConfig selects a separate, trusted loopback listener, not a native
// World bootstrap. Configured NPC requests are local validation expectations;
// their legacy spawn frames are never sent on this actor-only protocol.
type ActorPeerConfig struct {
	Profile            string                 `json:"profile"`
	Endpoint           string                 `json:"world_endpoint"`
	HandshakeTimeoutMS int                    `json:"handshake_timeout_ms"`
	WriteTimeoutMS     int                    `json:"write_timeout_ms"`
	ReadTimeoutMS      int                    `json:"read_timeout_ms"`
	Catalog            *ActorPeerCatalogRef   `json:"catalog,omitempty"`
	Zones              []ActorPeerAssignment  `json:"zones"`
	WorldDirect        *ActorPeerDirectLimits `json:"world_direct_limits,omitempty"`
	WorldFacts         *ActorPeerDirectLimits `json:"world_threat_facts_limits,omitempty"`
}

type ActorPeerDirectLimits struct {
	MaxOwners       int `json:"max_owners"`
	MaxRowsPerOwner int `json:"max_rows_per_owner"`
	MaxRelations    int `json:"max_relations"`
}

type ActorPeerCatalogRef struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type ActorPeerAssignment struct {
	ZoneID        int32          `json:"zone_id"`
	InstanceID    uint32         `json:"instance_id"`
	Capacity      int            `json:"capacity"`
	Spawns        []entity.Spawn `json:"expected_npc_spawns,omitempty"`
	ReuseNPCSlots bool           `json:"reuse_npc_slots,omitempty"` // H4 closed-cohort policy; World remains spawn authority.
}

type ActorPeerEvent struct {
	Profile       string          `json:"profile"`
	ZoneID        int32           `json:"zone_id"`
	InstanceID    uint32          `json:"instance_id"`
	Event         actorpeer.Event `json:"event"`
	GameplayReady bool            `json:"gameplay_ready"`
}

func decodeActorPeerConfig(data []byte) (ActorPeerConfig, error) {
	var c ActorPeerConfig
	if len(data) > maxActorPeerConfigBytes {
		return c, errors.New("actor peer config exceeds 128 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return c, errors.New("surplus actor peer config JSON")
	}
	if (c.Profile != ActorPeerProfile && c.Profile != WorldDirectPeerProfile && c.Profile != WorldThreatFactsPeerProfile && c.Profile != WorldStatePeerProfile) || len(c.Zones) < 1 || len(c.Zones) > 32 {
		return c, errors.New("actor peer requires its explicit profile and 1..32 assignments")
	}
	if (c.Profile == WorldDirectPeerProfile) != (c.WorldDirect != nil) {
		return c, errors.New("World Direct limits require its exact V2 profile")
	}
	if (c.Profile == WorldThreatFactsPeerProfile || c.Profile == WorldStatePeerProfile) != (c.WorldFacts != nil) {
		return c, errors.New("World facts limits require H3 or H4 profile")
	}
	if l := c.WorldDirect; l != nil && (l.MaxOwners < 1 || l.MaxOwners > 10000 || l.MaxRowsPerOwner < 1 || l.MaxRowsPerOwner > 128 || l.MaxRelations < 1 || l.MaxRelations > 4096) {
		return c, errors.New("invalid World Direct table limits")
	}
	if l := c.WorldFacts; l != nil && (l.MaxOwners < 1 || l.MaxOwners > 10000 || l.MaxRowsPerOwner < 1 || l.MaxRowsPerOwner > 128 || l.MaxRelations < 1 || l.MaxRelations > 4096) {
		return c, errors.New("invalid World facts table limits")
	}
	host, port, err := net.SplitHostPort(c.Endpoint)
	ip := net.ParseIP(host)
	p, portErr := strconv.Atoi(port)
	if err != nil || ip == nil || !ip.IsLoopback() || portErr != nil || p < 1 || p > 65535 {
		return c, errors.New("actor peer endpoint must be an explicit loopback IP and port")
	}
	for _, ms := range []int{c.HandshakeTimeoutMS, c.WriteTimeoutMS, c.ReadTimeoutMS} {
		if ms < 1 || ms > 3600000 {
			return c, errors.New("actor peer timeouts must be 1..3600000 milliseconds")
		}
	}
	if c.Catalog != nil {
		b, e := hex.DecodeString(c.Catalog.SHA256)
		if c.Catalog.Path == "" || e != nil || len(b) != 32 {
			return c, errors.New("actor peer catalog requires path and SHA256")
		}
	}
	seen := make(map[[2]uint64]bool, len(c.Zones))
	for _, z := range c.Zones {
		if z.ReuseNPCSlots && (c.Profile != WorldStatePeerProfile || len(z.Spawns) == 0) {
			return c, errors.New("reusable NPC slots require H4 and explicit spawn expectations")
		}
		key := [2]uint64{uint64(z.ZoneID), uint64(z.InstanceID)}
		if c.Profile == WorldStatePeerProfile && z.InstanceID == ^uint32(0) {
			return c, errors.New("H4 assignment cannot use the unplaced instance sentinel")
		}
		if z.ZoneID <= 0 || z.Capacity < 1 || z.Capacity > 10000 || seen[key] || len(z.Spawns) > entity.MaxLabActors || len(z.Spawns) > z.Capacity {
			return c, errors.New("invalid or duplicate actor peer assignment/capacity")
		}
		if len(z.Spawns) > 0 && c.Catalog == nil {
			return c, errors.New("NPC expectations require the shared catalog")
		}
		seen[key] = true
	}
	return c, nil
}

func actorPeerOptions(c ActorPeerConfig) ([]actorpeer.Options, error) {
	var content *entity.Content
	if c.Catalog != nil {
		cat, err := catalog.Load(c.Catalog.Path, c.Catalog.SHA256)
		if err != nil {
			return nil, err
		}
		content, err = entity.NewContent(cat)
		if err != nil {
			return nil, err
		}
	}
	opts := make([]actorpeer.Options, 0, len(c.Zones))
	for _, z := range c.Zones {
		var pool *entity.Registry
		var slots *entity.GoNPCSlotPool
		if z.ReuseNPCSlots {
			var err error
			slots, err = entity.NewGoNPCSlotPool(content, z.Spawns, entity.SpawnContext{})
			if err != nil {
				return nil, err
			}
		} else if len(z.Spawns) != 0 {
			var err error
			pool, err = entity.NewRegistry(content, z.Spawns)
			if err != nil {
				return nil, err
			}
			// Start binds pending requests locally. Its legacy frames belong to
			// another protocol and are deliberately not written to this peer.
			if _, err = pool.Start(); err != nil {
				return nil, err
			}
		}
		o := actorpeer.Options{
			Hello:    wire.GoActorHello{Kind: 1, ZoneID: z.ZoneID, InstanceID: z.InstanceID, Features: wire.GoActorFeaturesV1},
			Capacity: z.Capacity, NPCPool: pool, NPCSlots: slots,
			HandshakeTimeout: time.Duration(c.HandshakeTimeoutMS) * time.Millisecond,
			WriteTimeout:     time.Duration(c.WriteTimeoutMS) * time.Millisecond,
			ReadTimeout:      time.Duration(c.ReadTimeoutMS) * time.Millisecond,
		}
		if c.WorldDirect != nil {
			o.Hello.Profile = wire.GoActorProfileWorldDirectV2
			o.Hello.Features = wire.GoActorWorldDirectFeaturesV2
			o.WorldDirect = &aggro.WorldDirectLimitsLab{MaxOwners: c.WorldDirect.MaxOwners, MaxRowsPerOwner: c.WorldDirect.MaxRowsPerOwner, MaxRelations: c.WorldDirect.MaxRelations}
		}
		if c.WorldFacts != nil {
			o.Hello.Profile = wire.GoActorProfileWorldThreatFactsV3
			o.Hello.Features = wire.GoActorWorldThreatFactsFeaturesV3
			o.WorldFacts = &aggro.WorldThreatFactsLimitsLab{MaxOwners: c.WorldFacts.MaxOwners, MaxRowsPerOwner: c.WorldFacts.MaxRowsPerOwner, MaxRelations: c.WorldFacts.MaxRelations}
		}
		if c.Profile == WorldStatePeerProfile {
			o.Hello.Profile = wire.GoActorProfileWorldStateV4
			o.Hello.Features = wire.GoActorWorldStateFeaturesV4
			if z.InstanceID == ^uint32(0) {
				return nil, errors.New("H4 assignment cannot use the unplaced instance sentinel")
			}
		}
		opts = append(opts, o)
	}
	return opts, nil
}

// ConnectActorPeers runs independently owned logical sessions over one shared
// immutable content catalog. A peer failure cancels its siblings; no automatic
// retry, native fallback, shared mutable registry or ZoneLoaded is involved.
func ConnectActorPeers(ctx context.Context, path string, runFor time.Duration, observe func(ActorPeerEvent)) error {
	if ctx == nil || runFor < time.Second || runFor > time.Hour {
		return errors.New("actor peer duration must be 1 second..1 hour and context nonnil")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, maxActorPeerConfigBytes+1))
	closeErr := f.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	c, err := decodeActorPeerConfig(data)
	if err != nil {
		return err
	}
	opts, err := actorPeerOptions(c) // Validate every assignment before any dial.
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithTimeout(ctx, runFor)
	defer cancel()
	var wg sync.WaitGroup
	var first sync.Once
	var firstErr error
	for _, opt := range opts {
		o := opt
		wg.Add(1)
		go func() {
			defer wg.Done()
			fail := func(err error) {
				if err != nil && runCtx.Err() == nil {
					first.Do(func() { firstErr = err; cancel() })
				}
			}
			dialer := net.Dialer{Timeout: o.HandshakeTimeout}
			conn, err := dialer.DialContext(runCtx, "tcp", c.Endpoint)
			if err != nil {
				fail(fmt.Errorf("actor peer %d/%d dial: %w", o.Hello.ZoneID, o.Hello.InstanceID, err))
				return
			}
			if observe != nil {
				o.Observe = func(e actorpeer.Event) {
					observe(ActorPeerEvent{Profile: c.Profile, ZoneID: o.Hello.ZoneID, InstanceID: o.Hello.InstanceID, Event: e})
				}
			}
			fail(actorpeer.Run(runCtx, conn, o))
		}()
	}
	wg.Wait()
	return firstErr
}
