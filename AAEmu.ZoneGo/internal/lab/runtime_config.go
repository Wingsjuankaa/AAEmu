package lab

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

const ZoneRuntimeProfile = "go-zone-runtime-lab-v1"
const ZoneActionsProfile = "go-zone-actions-lab-v1"
const ZoneSceneProfile = "go-zone-scene-lab-v1"
const maxRuntimeConfigBytes = 128 * 1024
const maxRuntimeControlBytes = 4096

// RuntimeMapping is explicit provisioning data. Native Join and runtime World
// instance numbers are separate namespaces; no zero/primary alias is inferred.
type RuntimeMapping struct {
	ZoneID                    int32  `json:"owner_zone_id"`
	NormalInstanceID          uint32 `json:"normal_instance_id"`
	ActorInstanceID           uint32 `json:"actor_instance_id"`
	RuntimeWorldID            uint32 `json:"runtime_world_id"`
	TransformInstanceID       uint32 `json:"transform_instance_id"`
	SpatialZoneID             uint32 `json:"spatial_zone_id"`
	WorldSpawnRouteInstanceID uint32 `json:"world_spawn_route_instance_id"`
}

type RuntimeAssignment struct {
	RuntimeMapping
	Capacity                    int                        `json:"capacity"`
	Spawns                      []entity.Spawn             `json:"expected_npc_spawns"`
	Scene                       *RuntimeSceneConfig        `json:"scene,omitempty"`
	SpawnScenes                 []RuntimeSpawnSceneBinding `json:"spawn_scenes,omitempty"`
	sceneEnvironment            *runtimeSceneEnvironment
	spawnEnvironments           map[uint32]*runtimeSceneEnvironment
	qualifiedAggressiveNeighbor bool // Derived from the full original owner before partitioning; never decoded from JSON.
}

type RuntimeConfig struct {
	Profile            string                `json:"profile"`
	NormalEndpoint     string                `json:"normal_endpoint"`
	ActorEndpoint      string                `json:"actor_endpoint"`
	Catalog            ActorPeerCatalogRef   `json:"catalog"`
	HandshakeTimeoutMS int                   `json:"handshake_timeout_ms"`
	WriteTimeoutMS     int                   `json:"write_timeout_ms"`
	ReadTimeoutMS      int                   `json:"read_timeout_ms"`
	BirthTimeoutMS     int                   `json:"birth_timeout_ms"`
	ActionTimeoutMS    int                   `json:"action_timeout_ms,omitempty"`
	MaxHeldBytes       int                   `json:"max_held_bytes"`
	WorldFacts         ActorPeerDirectLimits `json:"world_threat_facts_limits"`
	Zones              []RuntimeAssignment   `json:"zones"`
	Scene              *RuntimeSceneConfig   `json:"scene,omitempty"`
	sceneEnvironment   *runtimeSceneEnvironment
}

// RuntimeTicket is detached from the controller's exact World connection and
// full private assignment. This local trusted control plane is a lab startup
// barrier, not an authenticated production service or a new H4 wire opcode.
type RuntimeTicket struct {
	RuntimeMapping
	NormalSessionID uint32 `json:"normal_session_id"`
	Generation      uint64 `json:"generation"`
	ControlSerial   uint64 `json:"control_serial"`
	ActorEpoch      uint64 `json:"actor_epoch"`
}

type RuntimeControl struct {
	PairWitness *runtimeowner.ScenePairWitnessLab `json:"pair_witness,omitempty"`
	Command     string                            `json:"command"`
	RuntimeTicket
	Slot          *int               `json:"slot,omitempty"`
	ActorRef      *entity.GoActorRef `json:"actor_ref,omitempty"`
	MoveBodyHex   *string            `json:"move_body_hex,omitempty"`
	RemoveDelayMS *int32             `json:"remove_delay_ms,omitempty"`
}

func strictRuntimeJSON(data []byte, limit int, target any) error {
	if len(data) > limit {
		return errors.New("Zone runtime JSON exceeds its byte budget")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("surplus Zone runtime JSON")
	}
	return nil
}

func runtimeEndpoint(value string) bool {
	host, port, err := net.SplitHostPort(value)
	ip := net.ParseIP(host)
	p, e := strconv.Atoi(port)
	return err == nil && ip != nil && ip.IsLoopback() && e == nil && p > 0 && p <= 65535
}

func (m RuntimeMapping) valid() bool {
	return m.ZoneID > 0 && m.SpatialZoneID == uint32(m.ZoneID) &&
		m.RuntimeWorldID == m.ActorInstanceID && m.ActorInstanceID != ^uint32(0) &&
		m.TransformInstanceID != ^uint32(0) && m.WorldSpawnRouteInstanceID != ^uint32(0)
}

func (t RuntimeTicket) ownerTicket() runtimeowner.Ticket {
	return runtimeowner.Ticket{ZoneID: t.ZoneID, NormalInstanceID: t.NormalInstanceID,
		ActorInstanceID: t.ActorInstanceID, Generation: t.Generation,
		ControlSerial: t.ControlSerial, ActorEpoch: t.ActorEpoch,
		RuntimeWorldID: t.RuntimeWorldID, TransformInstanceID: t.TransformInstanceID,
		SpatialZoneID: t.SpatialZoneID, WorldSpawnRouteInstanceID: t.WorldSpawnRouteInstanceID,
		NormalSessionID: t.NormalSessionID}
}

func requireRuntimeFields(data []byte, ticket bool) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	names := []string{"owner_zone_id", "normal_instance_id", "actor_instance_id", "runtime_world_id", "transform_instance_id", "spatial_zone_id", "world_spawn_route_instance_id"}
	if ticket {
		names = append(names, "normal_session_id", "generation", "control_serial", "actor_epoch")
	}
	for _, name := range names {
		value, ok := fields[name]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errors.New("Zone runtime mapping/ticket fields must be explicit, including zero values")
		}
	}
	return nil
}

func decodeRuntimeConfig(data []byte) (c RuntimeConfig, err error) {
	if err = strictRuntimeJSON(data, maxRuntimeConfigBytes, &c); err != nil {
		return
	}
	var raw struct {
		Zones         []json.RawMessage `json:"zones"`
		ReadTimeoutMS json.RawMessage   `json:"read_timeout_ms"`
	}
	if err = json.Unmarshal(data, &raw); err != nil {
		return
	}
	for _, zone := range raw.Zones {
		if err = requireRuntimeFields(zone, false); err != nil {
			return
		}
	}
	bad := func() (RuntimeConfig, error) { return c, errors.New("invalid explicit Zone runtime lab configuration") }
	// Zero disables only the post-handshake inactivity deadline. It must be
	// explicit; an omitted or null field must not silently disable a deadline.
	if len(raw.ReadTimeoutMS) == 0 || bytes.Equal(bytes.TrimSpace(raw.ReadTimeoutMS), []byte("null")) ||
		c.ReadTimeoutMS < 0 || c.ReadTimeoutMS > 3600000 {
		return bad()
	}
	if c.Scene != nil && c.Profile != ZoneSceneProfile {
		return bad()
	}
	if (c.Profile != ZoneRuntimeProfile && !runtimeActionProfile(c.Profile)) || !runtimeEndpoint(c.NormalEndpoint) || !runtimeEndpoint(c.ActorEndpoint) ||
		c.NormalEndpoint == c.ActorEndpoint || len(c.Zones) < 1 || len(c.Zones) > 32 || c.Catalog.Path == "" {
		return bad()
	}
	if (c.Profile == ZoneRuntimeProfile && c.ActionTimeoutMS != 0) ||
		(runtimeActionProfile(c.Profile) && (c.ActionTimeoutMS < 1 || c.ActionTimeoutMS > 3600000)) {
		return bad()
	}
	h, e := hex.DecodeString(c.Catalog.SHA256)
	if e != nil || len(h) != 32 {
		return bad()
	}
	for _, ms := range []int{c.HandshakeTimeoutMS, c.WriteTimeoutMS, c.BirthTimeoutMS} {
		if ms < 1 || ms > 3600000 {
			return bad()
		}
	}
	l := c.WorldFacts
	if c.MaxHeldBytes < 1 || c.MaxHeldBytes > 16<<20 || l.MaxOwners < 1 || l.MaxOwners > 10000 ||
		l.MaxRowsPerOwner < 1 || l.MaxRowsPerOwner > 128 || l.MaxRelations < 1 || l.MaxRelations > 4096 {
		return bad()
	}
	normalKeys, actorKeys := map[[2]uint32]bool{}, map[[2]uint32]bool{}
	for _, z := range c.Zones {
		if z.Scene != nil && c.Profile != ZoneSceneProfile {
			return bad()
		}
		nk, ak := [2]uint32{uint32(z.ZoneID), z.NormalInstanceID}, [2]uint32{uint32(z.ZoneID), z.ActorInstanceID}
		if runtimeActionProfile(c.Profile) && (z.TransformInstanceID != z.RuntimeWorldID || z.WorldSpawnRouteInstanceID != z.RuntimeWorldID ||
			(z.NormalInstanceID != 0 && z.NormalInstanceID != z.RuntimeWorldID)) {
			return bad()
		}
		if !z.RuntimeMapping.valid() || normalKeys[nk] || actorKeys[ak] || z.Capacity < 1 || z.Capacity > 10000 ||
			len(z.Spawns) < 1 || len(z.Spawns) > entity.MaxLabActors || len(z.Spawns) > z.Capacity {
			return bad()
		}
		// Every configured initial NPC may be requested. Its first H3 baseline
		// owns a facts row even with no threat sources. Reject an impossible
		// cohort before opening World transports, not on its fifth live birth.
		// Tables are per owner; do not sum independent owners here. Additional
		// Player capacity remains an explicit workload configuration decision.
		if len(z.Spawns) > l.MaxOwners {
			return RuntimeConfig{}, fmt.Errorf("World threat facts capacity smaller than configured NPC cohort in owner %d", z.ZoneID)
		}
		normalKeys[nk], actorKeys[ak] = true, true
	}
	return c, nil
}

func runtimeActionProfile(profile string) bool {
	return profile == ZoneActionsProfile || profile == ZoneSceneProfile
}

func decodeRuntimeControl(data []byte) (c RuntimeControl, err error) {
	if err = strictRuntimeJSON(data, maxRuntimeControlBytes, &c); err != nil {
		return
	}
	if err = requireRuntimeFields(data, true); err != nil {
		return
	}
	if !c.RuntimeMapping.valid() || c.Generation == 0 || c.Generation > wire.GoActorMaxCounter ||
		c.ControlSerial == 0 || c.ControlSerial > wire.GoActorMaxCounter || c.ActorEpoch == 0 || c.ActorEpoch > wire.GoActorMaxCounter ||
		!validRuntimeControlPayload(c) {
		err = errors.New("invalid explicit Zone runtime control command")
	}
	return
}

func validRuntimeControlPayload(c RuntimeControl) bool {
	// A read contains an exact World pair baseline, never shapes or actions.
	if c.Command == "request_aim_pair" || c.Command == "request_level_pair" {
		w := c.PairWitness
		return w != nil && c.ActorRef == nil && c.Slot == nil && c.MoveBodyHex == nil && c.RemoveDelayMS == nil &&
			w.Available && w.Caster.Validate() == nil && w.Target.Validate() == nil && w.Caster.Kind == wire.GoActorNPC && w.Target.Kind == wire.GoActorCharacter &&
			w.Caster.ID != w.Target.ID && w.Caster.SnapshotSHA256 != ([32]byte{}) && w.Target.SnapshotSHA256 != ([32]byte{}) &&
			w.CasterRevision > 0 && w.CasterRevision <= wire.GoActorMaxCounter && w.TargetRevision > 0 && w.TargetRevision <= wire.GoActorMaxCounter && w.PairBaselineDigest != ([32]byte{})
	}
	if c.PairWitness != nil {
		return false
	}

	action := c.Command == "request_move" || c.Command == "request_remove"
	if !action {
		return c.ActorRef == nil && c.MoveBodyHex == nil && c.RemoveDelayMS == nil &&
			((c.Command == "activate" && c.Slot == nil) ||
				(c.Command == "request_birth" && c.Slot != nil && *c.Slot >= 0 && *c.Slot < entity.MaxLabActors))
	}
	if c.Slot != nil || c.ActorRef == nil {
		return false
	}
	r := *c.ActorRef
	if r.ID == 0 || r.ID > 0xffffff || r.Kind != wire.GoActorNPC || r.Epoch != c.ActorEpoch ||
		r.ZoneID != c.ZoneID || r.InstanceID != c.ActorInstanceID ||
		r.WorldToken == 0 || r.WorldToken > wire.GoActorMaxCounter ||
		r.Generation == 0 || r.Generation > wire.GoActorMaxCounter ||
		r.LocalSession == 0 || r.LocalSession > wire.GoActorMaxCounter {
		return false
	}
	if c.Command == "request_remove" {
		return c.MoveBodyHex == nil && c.RemoveDelayMS != nil
	}
	if c.MoveBodyHex == nil || c.RemoveDelayMS != nil || len(*c.MoveBodyHex) != 80 {
		return false
	}
	m, err := c.unitMove()
	return err == nil && m.ID == r.ID
}

func (c RuntimeControl) unitMove() (wire.UnitMove, error) {
	if c.MoveBodyHex == nil {
		return wire.UnitMove{}, errors.New("explicit original movement body required")
	}
	b, err := hex.DecodeString(*c.MoveBodyHex)
	if err != nil || len(b) != 40 {
		return wire.UnitMove{}, errors.New("movement body must be exactly 40 bytes")
	}
	return wire.DecodeZoneActionMoveBody(b)
}
