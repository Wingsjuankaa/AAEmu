package wire

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"unicode/utf8"
)

// ErrUnitStatePlayerUnsupported distinguishes a known, unsupported union arm
// from an admitted Player. Both unsupported and malformed bodies wrap ErrBody.
var ErrUnitStatePlayerUnsupported = errors.New("unsupported Player UnitState profile")

// UnitStatePlayer is a detached projection of one complete WZUnitState0x0007
// Character body. It is neither an actor lease nor a stat/aggro calculation.
// Position is the existing WZ position codec; no global/zone transform is added.
// HP and MP are authoritative World snapshots in hundredths, never mutations.
type UnitStatePlayer struct {
	ID, TargetID, ParentID uint32
	CharacterID            uint64
	IdentityValue          int64
	Name, MasterName       string
	WorldID, RegionID      int8
	GlobalWorld            bool
	Position               Position
	Scale                  float32
	Level, Heir            int8
	ModelID                uint32
	HP, MP                 uint64
	AttachPoint            int8
	EquipmentMask          uint64
	ActivationMask         uint64
	Flags                  uint16
	ActionState            int32
	BodyBytes              uint32
	BodySHA256             [32]byte
}

func playerUnsupported(what string) error {
	return fmt.Errorf("%w: %w: %s", ErrBody, ErrUnitStatePlayerUnsupported, what)
}

// DecodeUnitStatePlayer consumes the complete current World Character grammar,
// including uninterpreted visual/tail/buff/action data, before publishing a
// value. Item detail0/1 and unbonded characters are the supported union profile.
// It retains no body slice, items, buffs, appearance arrays or Character model.
// Other BaseUnitTypes require their own grammar, never this prefix projection.
func DecodeUnitStatePlayer(body []byte) (UnitStatePlayer, error) {
	if len(body) > MaxBodyBytes {
		return UnitStatePlayer{}, ErrBody
	}
	d := NewDecoder(body)
	p := UnitStatePlayer{ID: d.U24(), Name: playerText(d)}
	p.WorldID, p.RegionID, p.GlobalWorld = int8(d.U8()), int8(d.U8()), d.Bool()
	if d.U8() != 0 {
		return UnitStatePlayer{}, playerUnsupported("identity is not Character")
	}
	p.CharacterID, p.IdentityValue = d.U64(), int64(d.U64())
	p.MasterName = playerText(d)
	p.Position, p.Scale = d.Position(), d.F32()
	p.Level, p.Heir = int8(d.U8()), int8(d.U8())
	// These six bytes are the current Character override pair and selectors.
	// They are consumed as raw fields, not used to infer effective attributes.
	d.Take(6)
	p.ModelID = d.U32()
	p.EquipmentMask = d.U64()
	const gearMask = uint64(1<<34) - 1
	if p.EquipmentMask & ^gearMask != 0 {
		return UnitStatePlayer{}, playerUnsupported("equipment mask outside34 slots")
	}
	for slot := 0; slot < 34; slot++ {
		if p.EquipmentMask&(uint64(1)<<slot) == 0 {
			continue
		}
		if slot >= 19 && slot <= 25 {
			d.U32()
		} else if !playerFullItem(d) {
			return UnitStatePlayer{}, playerUnsupported("FullItem detail outside0/1")
		}
	}
	p.ActivationMask = d.U64()
	if p.ActivationMask & ^gearMask != 0 {
		return UnitStatePlayer{}, playerUnsupported("activation mask outside34 slots")
	}
	if !playerAppearance(d) {
		return UnitStatePlayer{}, playerUnsupported("appearance tag outside0..3")
	}
	p.TargetID, p.HP, p.MP = d.U24(), d.U64(), d.U64()
	p.AttachPoint = int8(d.U8())
	if p.AttachPoint != -1 {
		p.ParentID = d.U24()
	}
	if int8(d.U8()) != -1 {
		return UnitStatePlayer{}, playerUnsupported("bonded Character")
	}
	posture := d.U8()
	d.U8() // looted bool is consumed, never applied
	switch posture {
	case 0:
	case 1:
		d.Take(1)
	case 4:
		d.Take(5)
	case 7:
		d.Take(13)
	case 8:
		d.Take(8)
	default:
		return UnitStatePlayer{}, playerUnsupported("model posture")
	}
	d.U8() // active weapon
	skills, passives := int(d.U8()), int(d.U8())
	d.Take(13) // state i32, appellation u32, vehicle dye i32, temp faction bool
	playerPISC(d, skills)
	playerPISC(d, passives)
	d.Take(4) // heading3 and race/gender
	playerPISC(d, 4)
	playerPISC(d, 3)
	playerPISC(d, 4)
	p.Flags = d.U16()
	d.U8() // attack faction
	if p.Flags & ^uint16(0x21e0) != 0 {
		return UnitStatePlayer{}, playerUnsupported("Character optional flags")
	}
	if p.Flags&0x100 != 0 {
		d.Take(7) // first hitter bc24 and signed team i32
	}
	if p.Flags&0x80 != 0 {
		d.Take(8) // four ushort high-ability values
	}
	if p.Flags&0x40 != 0 {
		d.Take(9) // nine signed GM values
	}
	d.Take(29 * 5)      // expertise Exp u32 + Order u8
	d.Take(int(d.U8())) // active abilities
	d.Take(5 + 8 + 4)   // duel bc/team/camp, visual options8, premium grade u32
	pages := d.U32()
	if pages < 1 || pages > 3 {
		d.Fail()
	} else {
		d.Take(int(pages)*28 + 12)
	}
	playerFixedRows(d, d.U32(), 9) // slot i32 + level u8 + exp i32
	playerFixedRows(d, d.U32(), 6) // slot u8 + milestone i8 + modifier u32
	for _, maximum := range [3]int{32, 20, 28} {
		count := int(d.U8())
		if count > maximum {
			d.Fail()
		}
		for i := 0; i < count && d.Err() == nil; i++ {
			if !playerBuff(d) {
				return UnitStatePlayer{}, playerUnsupported("buff SkillCaster")
			}
		}
	}
	p.ActionState = int32(d.U32())
	if p.ActionState != 0 {
		d.Take(16) // time/duration i32 and horizontal/vertical f32, uninterpreted
	}
	if !d.Done() {
		return UnitStatePlayer{}, ErrBody
	}
	p.BodyBytes, p.BodySHA256 = uint32(len(body)), sha256.Sum256(body)
	return p, nil
}

func playerText(d *Decoder) string {
	n := d.U16()
	if n > 32767 {
		d.Fail()
		return ""
	}
	b := d.Take(int(n))
	if !utf8.Valid(b) {
		d.Fail()
		return ""
	}
	// Keep embedded/edge NUL bytes. Name is data, never an identity key.
	return string(b)
}

func playerPISC(d *Decoder, count int) {
	for i := 0; i < count && d.Err() == nil; i += 4 {
		header := d.U8()
		for j := 0; j < min(4, count-i); j++ {
			d.Take(int((header>>(2*j))&3) + 1)
		}
	}
}

func playerFixedRows(d *Decoder, count uint32, width int) {
	if uint64(count)*uint64(width) > uint64(len(d.data)-d.pos) {
		d.Fail()
		return
	}
	d.Take(int(count) * width)
}

func playerFullItem(d *Decoder) bool {
	if d.U32() == 0 {
		return true
	}
	d.Take(14) // id64, grade8, flags8, count32
	switch d.U8() {
	case 0:
	case 1:
		d.Take(25) // durability1,charge2,start8,scaled2,evolve2,proc8,fail1,element1
		playerPISC(d, 18)
	default:
		return false
	}
	d.Take(45) // created8,lifespan4,made8,world1,unsecure8,unpack8,skill8
	return true
}

func playerAppearance(d *Decoder) bool {
	tag := d.U8()
	if tag > 3 {
		return false
	}
	if tag == 0 {
		return true
	}
	d.Take(36) // race2,expires8,visual2,colors16,widths8
	if tag < 2 {
		return true
	}
	d.Take(16) // three maps u32 + body weight f32
	if tag < 3 {
		return true
	}
	d.Take(20) // decal u32, three f32 and two i16
	playerPISC(d, 6)
	playerPISC(d, 3)
	d.Take(7*4 + 5*4) // seven weights and five color u32
	n := d.U16()
	if n > 128 {
		d.Fail()
	} else {
		d.Take(int(n))
	}
	return true
}

func playerBuff(d *Decoder) bool {
	d.U32() // buff instance index
	tag := d.U8()
	d.U24() // caster object ID
	switch tag {
	case 0, 1, 4:
	case 2:
		d.Take(21) // itemID8,template4,type1,value8
	case 3:
		d.Take(4)
	default:
		return false
	}
	d.Take(11) // caster persistentID8,level1,abilityLevel2
	playerPISC(d, 4)
	playerPISC(d, 4)
	return true
}
