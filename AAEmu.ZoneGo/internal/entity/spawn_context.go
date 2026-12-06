package entity

import (
	"encoding/binary"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// SpawnContext is one immutable event context for a batch, not a mutable actor
// owner. Lifetime/creator-death/aggro execution remains a separate capability.
// The event's trailing type is copied to ZWSpawnNpc's faction field by native
// Spawn (RVA 0x348af0); it is never used as a reason gate.
type SpawnContext struct {
	Creator                Creator
	Reason                 SpawnReason
	TrailingType           int32 // Native packet faction bits, despite the C# event producer's name.
	DespawnOnCreatorDeath  bool
	UseSummonerAggroTarget bool
	LifeTime               float32
}

func (e SpawnerEvent) Context() SpawnContext {
	return SpawnContext{e.Creator, e.Reason, e.SpawnType, e.DespawnOnCreatorDeath, e.UseSummonerAggroTarget, e.LifeTime}
}

func knownActorReason(kind byte) bool {
	switch kind {
	case 0, 1, 2, 3, 4, 6, 9:
		return true
	}
	return false
}

// reasonBytes validates canonical value storage so no unused data is silently
// discarded. Its fixed scratch owns the complete union, including CastAction.
func reasonBytes(r SpawnReason) ([16]byte, int, error) {
	var b [16]byte
	b[0] = r.Type
	n := 1
	canonical := SpawnReason{Type: r.Type}
	switch r.Type {
	case 0:
	case 1:
		binary.LittleEndian.PutUint32(b[1:], r.Scalar32)
		binary.LittleEndian.PutUint16(b[5:], r.Scalar16)
		n = 7
		canonical.Scalar32, canonical.Scalar16 = r.Scalar32, r.Scalar16
	case 2, 4, 9:
		binary.LittleEndian.PutUint32(b[1:], r.Scalar32)
		n = 5
		canonical.Scalar32 = r.Scalar32
	case 3, 6:
		kind := r.CastAction[0]
		sizes := [...]int{7, 15, 14, 12, 8}
		if int(kind) >= len(sizes) || r.CastActionBytes != sizes[kind] {
			return b, 0, wire.ErrBody
		}
		n += r.CastActionBytes
		copy(b[1:], r.CastAction[:r.CastActionBytes])
		copy(canonical.CastAction[:], r.CastAction[:r.CastActionBytes])
		canonical.CastActionBytes = r.CastActionBytes
	default:
		return b, 0, wire.ErrBody
	}
	if canonical != r {
		return b, 0, wire.ErrBody
	}
	return b, n, nil
}

func (c SpawnContext) validate() error {
	if math.IsNaN(float64(c.LifeTime)) || math.IsInf(float64(c.LifeTime), 0) {
		return wire.ErrBody
	}
	v := c.Creator
	switch v.Type {
	case 0:
		if v.NPCID != 0 || v.TemplateID != 0 || v.OwnerID != 0 || v.Flag != 0 {
			return wire.ErrBody
		}
	case 1:
		if v.NPCID > 0xffffff || v.CharacterID != 0 || v.Value != 0 {
			return wire.ErrBody
		}
	default:
		return wire.ErrBody
	}
	_, _, err := reasonBytes(c.Reason)
	return err
}

func writeCreator(b []byte, c Creator) {
	b[0] = c.Type
	if c.Type == 0 {
		binary.LittleEndian.PutUint64(b[1:], c.CharacterID)
		binary.LittleEndian.PutUint64(b[9:], c.Value)
	} else {
		b[1], b[2], b[3] = byte(c.NPCID), byte(c.NPCID>>8), byte(c.NPCID>>16)
		binary.LittleEndian.PutUint32(b[4:], c.TemplateID)
		binary.LittleEndian.PutUint64(b[8:], c.OwnerID)
		b[16] = c.Flag
	}
}

// FrameWithContext emits the same ZWSpawnNpc identity/pose as AmbientFrame,
// preserving the event context and its variable reason. Empty names and faction
// permission=false are the existing lab contract, not inferred authority.
func (s Spawn) FrameWithContext(c SpawnContext) (wire.Frame, error) {
	if s.SpawnerID == 0 || s.SpawnerType == 0 || s.TemplateID == 0 || s.Scale <= 0 || c.validate() != nil {
		return wire.Frame{}, wire.ErrBody
	}
	for _, v := range [...]float32{s.X, s.Y, s.Z, s.Heading, s.Scale} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return wire.Frame{}, wire.ErrBody
		}
	}
	reason, count, _ := reasonBytes(c.Reason)
	b := make([]byte, 77+count)
	binary.LittleEndian.PutUint32(b, s.SpawnerID)
	binary.LittleEndian.PutUint32(b[4:], s.SpawnerType)
	b[8], b[9] = s.Member, s.Part
	binary.LittleEndian.PutUint16(b[10:], s.Table)
	binary.LittleEndian.PutUint32(b[12:], s.TemplateID)
	binary.LittleEndian.PutUint32(b[16:], s.GroupType)
	binary.LittleEndian.PutUint32(b[20:], s.GroupID)
	b[24] = s.GroupMember
	for i, v := range [...]float32{s.X, s.Y, s.Z, s.Heading, s.Scale} {
		binary.LittleEndian.PutUint32(b[25+4*i:], math.Float32bits(v))
	}
	writeCreator(b[45:62], c.Creator)
	// The two zero-length names occupy b[62:66].
	binary.LittleEndian.PutUint32(b[66:], uint32(c.TrailingType))
	copy(b[70:], reason[:count])
	at := 70 + count
	if c.DespawnOnCreatorDeath {
		b[at] = 1
	}
	if c.UseSummonerAggroTarget {
		b[at+1] = 1
	}
	binary.LittleEndian.PutUint32(b[at+2:], math.Float32bits(c.LifeTime))
	return wire.Frame{Opcode: 2, Body: b}, nil
}

func (c SpawnContext) matches(n NPC) bool {
	return c.Creator == n.Creator && c.Reason == n.ReasonData &&
		c.DespawnOnCreatorDeath == n.DespawnOnCreatorDeath && c.UseSummonerAggroTarget == n.UseSummonerAggro &&
		math.Float32bits(c.LifeTime) == math.Float32bits(n.LifeTime)
}
