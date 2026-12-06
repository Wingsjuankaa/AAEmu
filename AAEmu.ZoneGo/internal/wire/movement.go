package wire

import (
	"encoding/binary"
	"math"
)

// EncodePosition matches the current C# Helpers fixed-point conversion. The
// supported coordinates cover the measured worlds, without relying on overflow
// behavior outside signed 32-bit fixed-point XY or the 22-bit height interval.
func EncodePosition(x, y, z float32) ([11]byte, error) {
	var b [11]byte
	for _, v := range []float32{x, y, z} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return b, ErrBody
		}
	}
	if x <= -524288 || x >= 524288 || y <= -524288 || y >= 524288 || z < -100 || z >= 4096 {
		return b, ErrBody
	}
	xy := func(v float32) uint32 {
		fixed := int64(v*4096) << 32
		pre := fixed >> 31
		extra := int64(0)
		if pre < 0 {
			extra = 1
		}
		magnitude := (pre ^ (fixed + pre + extra)) >> 3
		return uint32(magnitude >> 32)
	}
	binary.LittleEndian.PutUint32(b[:], xy(x))
	binary.LittleEndian.PutUint32(b[4:], xy(y))
	scaled := float32((z+100)/4196) * 4194304
	q := int64(math.Floor(float64(scaled) + 0.5))
	if q < 0 || q >= 1<<22 {
		return [11]byte{}, ErrBody
	}
	b[8] = byte(q)
	b[9] = byte(q >> 8)
	b[10] = byte(q>>16) & 0x3f
	if x < 0 {
		b[10] |= 0x80
	}
	if y < 0 {
		b[10] |= 0x40
	}
	return b, nil
}

type UnitMove struct {
	ID                                 uint32
	Time                               uint32
	Flags                              byte
	SkillController                    uint32
	Phase                              byte
	X, Y, Z                            float32
	Velocity                           [3]int16
	Rotation, Delta                    [3]int8
	Stance                             int8
	Alertness                          byte
	ActorFlags                         uint16
	FallVelocity                       uint16
	GroundFlags                        byte
	GroundPart, GroundPartID           uint16
	X2, Y2, Z2                         float32
	Rotation2                          [3]int8
	GroundID, ClimbData, MaxPushedUnit uint32
}

func EncodeUnitMoves(moves []UnitMove) (Frame, error) {
	if len(moves) < 1 || len(moves) > 400 {
		return Frame{}, ErrBody
	}
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(moves)))
	for _, m := range moves {
		if m.ID == 0 || m.ID > 0xffffff || m.ActorFlags & ^uint16(0x1ff) != 0 {
			return Frame{}, ErrBody
		}
		position, err := EncodePosition(m.X, m.Y, m.Z)
		if err != nil {
			return Frame{}, err
		}
		b = append(b, byte(m.ID), byte(m.ID>>8), byte(m.ID>>16), 1) // Bc + Unit MoveType discriminator.
		b = binary.LittleEndian.AppendUint32(b, m.Time)
		b = append(b, m.Flags)
		if m.Flags&0x10 != 0 {
			b = binary.LittleEndian.AppendUint32(b, m.SkillController)
			b = append(b, m.Phase)
		}
		b = append(b, position[:]...)
		for _, v := range m.Velocity {
			b = binary.LittleEndian.AppendUint16(b, uint16(v))
		}
		for _, v := range m.Rotation {
			b = append(b, byte(v))
		}
		for _, v := range m.Delta {
			b = append(b, byte(v))
		}
		b = append(b, byte(m.Stance), m.Alertness)
		b = binary.LittleEndian.AppendUint16(b, m.ActorFlags)
		if m.ActorFlags&0x80 != 0 {
			b = binary.LittleEndian.AppendUint16(b, m.FallVelocity)
		}
		if m.ActorFlags&0x20 != 0 {
			p2, err := EncodePosition(m.X2, m.Y2, m.Z2)
			if err != nil {
				return Frame{}, err
			}
			b = append(b, m.GroundFlags)
			b = binary.LittleEndian.AppendUint16(b, m.GroundPart)
			b = binary.LittleEndian.AppendUint16(b, m.GroundPartID)
			b = append(b, p2[:]...)
			for _, v := range m.Rotation2 {
				b = append(b, byte(v))
			}
		}
		if m.ActorFlags&0x60 != 0 {
			b = binary.LittleEndian.AppendUint32(b, m.GroundID)
		}
		if m.ActorFlags&0x40 != 0 {
			b = binary.LittleEndian.AppendUint32(b, m.ClimbData)
		}
		if m.ActorFlags&0x100 != 0 {
			b = binary.LittleEndian.AppendUint32(b, m.MaxPushedUnit)
		}
	}
	return Frame{Opcode: 0x0008, Body: b}, nil
}

func DecodeUnitMoves(b []byte) ([]UnitMove, error) {
	if len(b) > MaxBodyBytes {
		return nil, ErrBody
	}
	d := NewDecoder(b)
	count := d.U32()
	if count < 1 || count > 400 {
		return nil, ErrBody
	}
	moves := make([]UnitMove, int(count))
	for i := range moves {
		m := &moves[i]
		m.ID = d.U24()
		if d.U8() != 1 {
			return nil, ErrBody
		}
		m.Time = d.U32()
		m.Flags = d.U8()
		if m.Flags&0x10 != 0 {
			m.SkillController = d.U32()
			m.Phase = d.U8()
		}
		p := d.Position()
		m.X, m.Y, m.Z = p.X, p.Y, p.Z
		for i := range m.Velocity {
			m.Velocity[i] = int16(d.U16())
		}
		for i := range m.Rotation {
			m.Rotation[i] = int8(d.U8())
		}
		for i := range m.Delta {
			m.Delta[i] = int8(d.U8())
		}
		m.Stance = int8(d.U8())
		m.Alertness = d.U8()
		m.ActorFlags = d.U16()
		if m.ID == 0 || m.ActorFlags & ^uint16(0x1ff) != 0 {
			return nil, ErrBody
		}
		if m.ActorFlags&0x80 != 0 {
			m.FallVelocity = d.U16()
		}
		if m.ActorFlags&0x20 != 0 {
			m.GroundFlags = d.U8()
			m.GroundPart = d.U16()
			m.GroundPartID = d.U16()
			p = d.Position()
			m.X2, m.Y2, m.Z2 = p.X, p.Y, p.Z
			for i := range m.Rotation2 {
				m.Rotation2[i] = int8(d.U8())
			}
		}
		if m.ActorFlags&0x60 != 0 {
			m.GroundID = d.U32()
		}
		if m.ActorFlags&0x40 != 0 {
			m.ClimbData = d.U32()
		}
		if m.ActorFlags&0x100 != 0 {
			m.MaxPushedUnit = d.U32()
		}
	}
	if !d.Done() {
		return nil, ErrBody
	}
	return moves, nil
}
