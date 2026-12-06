package entity

import (
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// FullItem retains World-owned equipment data. This is a snapshot codec, not an
// inventory/stat implementation. Detail variants beyond 0/1 remain explicit gaps.
type FullItem struct {
	TemplateID                                uint32
	ID                                        uint64
	Grade, Flags                              byte
	Count                                     int32
	DetailType                                byte
	Equipment                                 *FullEquipmentDetail
	Created, Unsecure, Unpack, ChargeUseSkill int64
	LifespanMinutes                           int32
	MadeUnitID                                uint64
	WorldID                                   byte
}
type FullEquipmentDetail struct {
	Durability                     byte
	ChargeCount                    uint16
	ChargeStart                    int64
	ScaledA, EvolveChance          uint16
	ChargeProc                     int64
	MappingFailBonus, ElementLevel byte
	Values                         []uint32 // Exact 18-value PISC block, including uninterpreted values.
}

func readFullItem(d *wire.Decoder) (*FullItem, error) {
	item := &FullItem{TemplateID: d.U32()}
	if item.TemplateID == 0 {
		return item, d.Err()
	}
	item.ID = d.U64()
	item.Grade = d.U8()
	item.Flags = d.U8()
	item.Count = int32(d.U32())
	item.DetailType = d.U8()
	switch item.DetailType {
	case 0:
	case 1:
		item.Equipment = &FullEquipmentDetail{Durability: d.U8(), ChargeCount: d.U16(), ChargeStart: int64(d.U64()), ScaledA: d.U16(), EvolveChance: d.U16(), ChargeProc: int64(d.U64()), MappingFailBonus: d.U8(), ElementLevel: d.U8(), Values: d.PISC(18)}
	default:
		return nil, fmt.Errorf("%w: full NPC item detail type %d", wire.ErrBody, item.DetailType)
	}
	item.Created = int64(d.U64())
	item.LifespanMinutes = int32(d.U32())
	item.MadeUnitID = d.U64()
	item.WorldID = d.U8()
	item.Unsecure = int64(d.U64())
	item.Unpack = int64(d.U64())
	item.ChargeUseSkill = int64(d.U64())
	if d.Err() != nil {
		return nil, d.Err()
	}
	return item, nil
}
