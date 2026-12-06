// Package entity decodes authoritative World NPC snapshots. It owns no damage,
// inventory or durable state authority; unsupported union arms fail closed.
package entity

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type Spawn struct {
	SpawnerID   uint32  `json:"spawner_id"`
	SpawnerType uint32  `json:"spawner_type"`
	Member      byte    `json:"member_index"`
	Part        byte    `json:"part_index"`
	Table       uint16  `json:"table_index"`
	TemplateID  uint32  `json:"template_id"`
	GroupType   uint32  `json:"group_type"`
	GroupID     uint32  `json:"group_id"`
	GroupMember byte    `json:"group_member_index"`
	X           float32 `json:"x"`
	Y           float32 `json:"y"`
	Z           float32 `json:"z"`
	Heading     float32 `json:"heading"`
	Scale       float32 `json:"scale"`
}

// AmbientFrame is the explicitly scoped default-reason/no-creator contract.
// Names/faction/lifetime defaults are wire decisions for ambient requests, not
// replacements for the authoritative values in the subsequent WZNpcState.
func (s Spawn) AmbientFrame() (wire.Frame, error) {
	if s.SpawnerID == 0 || s.SpawnerType == 0 || s.TemplateID == 0 || s.Scale <= 0 {
		return wire.Frame{}, wire.ErrBody
	}
	b := make([]byte, 78)
	for i, v := range []uint32{s.SpawnerID, s.SpawnerType} {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	b[8] = s.Member
	b[9] = s.Part
	binary.LittleEndian.PutUint16(b[10:], s.Table)
	binary.LittleEndian.PutUint32(b[12:], s.TemplateID)
	binary.LittleEndian.PutUint32(b[16:], s.GroupType)
	binary.LittleEndian.PutUint32(b[20:], s.GroupID)
	b[24] = s.GroupMember
	for i, v := range []float32{s.X, s.Y, s.Z, s.Heading, s.Scale} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return wire.Frame{}, wire.ErrBody
		}
		binary.LittleEndian.PutUint32(b[25+4*i:], math.Float32bits(v))
	}
	return wire.Frame{Opcode: 0x0002, Body: b}, nil
}

type Creator struct {
	Type               byte
	CharacterID, Value uint64
	NPCID, TemplateID  uint32
	OwnerID            uint64
	Flag               byte
}

func readCreator(d *wire.Decoder) Creator {
	c := Creator{Type: d.U8()}
	switch c.Type {
	case 0:
		c.CharacterID = d.U64()
		c.Value = d.U64()
	case 1:
		c.NPCID = d.U24()
		c.TemplateID = d.U32()
		c.OwnerID = d.U64()
		c.Flag = d.U8()
	default:
		d.Fail()
	}
	return c
}

type Equipment struct {
	Slot       byte
	TemplateID uint32
	ID         uint64
	Grade      byte
	Full       *FullItem
}
type Appearance struct {
	Type, Race, Gender       byte
	Expires                  int64
	VisualRace, VisualGender byte
	Colors                   [4]uint32
	Widths                   [2]float32
	BodyMaps                 [3]uint32
	BodyWeight               float32
	Face                     *Face
}
type Face struct {
	DecalID                 uint32
	Weight, Scale, Rotation float32
	Move                    [2]int16
	FixedDecals             [6]uint32
	Maps                    [3]uint32
	Weights                 [7]float32
	Colors                  [5]uint32
	Modifiers               []byte
}

func readAppearance(d *wire.Decoder) Appearance {
	a := Appearance{Type: d.U8()}
	if a.Type > 3 {
		d.Fail()
		return a
	}
	if a.Type == 0 {
		return a
	}
	a.Race = d.U8()
	a.Gender = d.U8()
	a.Expires = int64(d.U64())
	a.VisualRace = d.U8()
	a.VisualGender = d.U8()
	for i := range a.Colors {
		a.Colors[i] = d.U32()
	}
	for i := range a.Widths {
		a.Widths[i] = d.F32()
	}
	if a.Type < 2 {
		return a
	}
	for i := range a.BodyMaps {
		a.BodyMaps[i] = d.U32()
	}
	a.BodyWeight = d.F32()
	if a.Type < 3 {
		return a
	}
	f := &Face{DecalID: d.U32(), Weight: d.F32(), Scale: d.F32(), Rotation: d.F32(), Move: [2]int16{int16(d.U16()), int16(d.U16())}}
	copy(f.FixedDecals[:], d.PISC(6))
	copy(f.Maps[:], d.PISC(3))
	for i := range f.Weights {
		f.Weights[i] = d.F32()
	}
	for i := range f.Colors {
		f.Colors[i] = d.U32()
	}
	n := d.U16()
	if n > 128 {
		d.Fail()
	} else {
		f.Modifiers = append([]byte(nil), d.Take(int(n))...)
	}
	a.Face = f
	return a
}

type Caster struct {
	Type         byte
	ID           uint32
	ItemID       uint64
	ItemTemplate uint32
	ItemType     byte
	ItemValue    uint64
	MountSkill   uint32
}
type Buff struct {
	Index          uint32
	Caster         Caster
	CasterID       uint64
	Level          byte
	AbilityLevel   uint16
	Timing, Values [4]uint32
}

func readBuff(d *wire.Decoder) Buff {
	b := Buff{Index: d.U32(), Caster: Caster{Type: d.U8(), ID: d.U24()}}
	switch b.Caster.Type {
	case 0, 1, 4:
	case 2:
		b.Caster.ItemID = d.U64()
		b.Caster.ItemTemplate = d.U32()
		b.Caster.ItemType = d.U8()
		b.Caster.ItemValue = d.U64()
	case 3:
		b.Caster.MountSkill = d.U32()
	default:
		d.Fail()
	}
	b.CasterID = d.U64()
	b.Level = d.U8()
	b.AbilityLevel = d.U16()
	copy(b.Timing[:], d.PISC(4))
	copy(b.Values[:], d.PISC(4))
	return b
}

type Posture struct {
	Type             byte
	Looted           bool
	Openings         byte
	Animation        uint32
	Active           bool
	FarmID, FarmType uint32
	FarmTime         float32
	FarmState        byte
	Pitch, Yaw       float32
}
type NPC struct {
	SpawnerID                                uint32
	Member, Part                             byte
	Table                                    uint16
	Creator                                  Creator
	DespawnOnCreatorDeath, UseSummonerAggro  bool
	LifeTime                                 float32
	Reason                                   int8
	ID                                       uint32
	Name                                     string
	WorldID, RegionID                        int8
	GlobalWorld                              bool
	TemplateID                               uint32
	OwnerID                                  uint64
	Flag                                     byte
	MasterName                               string
	Position                                 wire.Position
	Scale                                    float32
	Level, Heir, OverrideLevel, OverrideHeir int8
	Slots                                    [4]int8
	ModelID                                  uint32
	Equipment                                []Equipment
	Appearance                               Appearance
	TargetID                                 uint32
	HP, MP                                   uint64 // Wire units are hundredths; World remains resource authority.
	AttachPoint, BondingPoint                int8
	ParentID                                 uint32
	Posture                                  Posture
	ActiveWeapon                             int8
	Skills, Passives                         []uint32
	StateType                                int32
	Appellation                              uint32
	VehicleDye                               int32
	TemporaryFaction                         bool
	Heading                                  [3]int8
	RaceGender                               byte
	PackedA                                  [4]uint32
	PackedB                                  [3]uint32
	PackedC                                  [4]uint32
	Flags                                    uint16
	AttackFaction                            byte
	Buffs                                    [3][]Buff
	SpawnEffect                              float32
	GroupType, GroupID                       uint32
	GroupMember                              byte
}

func DecodeNPC(body []byte) (NPC, error) {
	if len(body) > wire.MaxBodyBytes {
		return NPC{}, wire.ErrBody
	}
	d := wire.NewDecoder(body)
	n := NPC{SpawnerID: d.U32(), Member: d.U8(), Part: d.U8(), Table: d.U16()}
	n.Creator = readCreator(d)
	n.DespawnOnCreatorDeath = d.Bool()
	n.UseSummonerAggro = d.Bool()
	n.LifeTime = d.F32()
	n.Reason = int8(d.U8())
	if n.Reason != 0 {
		return NPC{}, fmt.Errorf("%w: NPC spawn reason %d", wire.ErrBody, n.Reason)
	}
	n.ID = d.U24()
	n.Name = d.Text()
	n.WorldID = int8(d.U8())
	n.RegionID = int8(d.U8())
	n.GlobalWorld = d.Bool()
	if t := d.U8(); t != 1 {
		return NPC{}, fmt.Errorf("%w: expected NPC identity, got %d", wire.ErrBody, t)
	}
	identityID := d.U24()
	n.TemplateID = d.U32()
	n.OwnerID = d.U64()
	n.Flag = d.U8()
	n.MasterName = d.Text()
	n.Position = d.Position()
	n.Scale = d.F32()
	n.Level = int8(d.U8())
	n.Heir = int8(d.U8())
	n.OverrideLevel = int8(d.U8())
	n.OverrideHeir = int8(d.U8())
	for i := range n.Slots {
		n.Slots[i] = int8(d.U8())
	}
	n.ModelID = d.U32()
	gear := d.U64()
	if gear>>34 != 0 {
		d.Fail()
	}
	for slot := byte(0); slot < 34; slot++ {
		if gear&(uint64(1)<<slot) == 0 {
			continue
		}
		e := Equipment{Slot: slot}
		if slot == 27 || slot >= 31 {
			full, err := readFullItem(d)
			if err != nil {
				return NPC{}, err
			}
			e.Full = full
			e.TemplateID, e.ID, e.Grade = full.TemplateID, full.ID, full.Grade
			n.Equipment = append(n.Equipment, e)
			continue
		}
		e.TemplateID = d.U32()
		if slot < 19 || slot > 25 {
			e.ID = d.U64()
			e.Grade = d.U8()
		}
		n.Equipment = append(n.Equipment, e)
	}
	n.Appearance = readAppearance(d)
	n.TargetID = d.U24()
	n.HP = d.U64()
	n.MP = d.U64()
	n.AttachPoint = int8(d.U8())
	if n.AttachPoint != -1 {
		n.ParentID = d.U24()
	}
	n.BondingPoint = int8(d.U8())
	if n.BondingPoint != -1 {
		return NPC{}, fmt.Errorf("%w: NPC bonding union", wire.ErrBody)
	}
	n.Posture = Posture{Type: d.U8(), Looted: d.Bool()}
	switch n.Posture.Type {
	case 0:
	case 1:
		n.Posture.Openings = d.U8()
	case 4:
		n.Posture.Animation = d.U32()
		n.Posture.Active = d.Bool()
	case 7:
		n.Posture.FarmID = d.U32()
		n.Posture.FarmTime = d.F32()
		n.Posture.FarmType = d.U32()
		n.Posture.FarmState = d.U8()
	case 8:
		n.Posture.Pitch = d.F32()
		n.Posture.Yaw = d.F32()
	default:
		d.Fail()
	}
	n.ActiveWeapon = int8(d.U8())
	skills, passives := int(d.U8()), int(d.U8())
	n.StateType = int32(d.U32())
	n.Appellation = d.U32()
	n.VehicleDye = int32(d.U32())
	n.TemporaryFaction = d.Bool()
	n.Skills = d.PISC(skills)
	n.Passives = d.PISC(passives)
	for i := range n.Heading {
		n.Heading[i] = int8(d.U8())
	}
	n.RaceGender = d.U8()
	copy(n.PackedA[:], d.PISC(4))
	copy(n.PackedB[:], d.PISC(3))
	copy(n.PackedC[:], d.PISC(4))
	n.Flags = d.U16()
	n.AttackFaction = d.U8()
	if n.Flags != 0 {
		return NPC{}, fmt.Errorf("%w: NPC optional flags 0x%x", wire.ErrBody, n.Flags)
	}
	for i, max := range [3]int{32, 20, 28} {
		count := int(d.U8())
		if count > max {
			return NPC{}, wire.ErrBody
		}
		for j := 0; j < count; j++ {
			n.Buffs[i] = append(n.Buffs[i], readBuff(d))
		}
	}
	n.SpawnEffect = d.F32()
	n.GroupType = d.U32()
	n.GroupID = d.U32()
	n.GroupMember = d.U8()
	if len(body) > wire.MaxBodyBytes || !d.Done() || n.ID == 0 || n.ID != identityID || n.TemplateID == 0 {
		return NPC{}, fmt.Errorf("%w: NPC snapshot at %d/%d", wire.ErrBody, d.Pos(), len(body))
	}
	return n, nil
}
