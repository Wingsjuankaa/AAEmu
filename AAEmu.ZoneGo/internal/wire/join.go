package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	ZWJoin         uint16 = 0x0000
	WZJoinResponse uint16 = 0x0000
	ZWHeartbeat    uint16 = 0x003C
	JoinBodyBytes         = 31
)

var ErrBody = errors.New("invalid zone message body")

// Join preserves raw wire fields; no native defaults are inferred. In particular
// IP is a raw u32, not net.IP with an assumed byte order.
type Join struct {
	PFrom      uint32
	PTo        uint32
	ZoneID     int32
	IP         uint32
	Port       uint16
	AccountID  uint64
	InstanceID uint32
	Dev        bool
}

func (j Join) Encode() Frame {
	b := make([]byte, JoinBodyBytes)
	binary.LittleEndian.PutUint32(b[0:4], j.PFrom)
	binary.LittleEndian.PutUint32(b[4:8], j.PTo)
	binary.LittleEndian.PutUint32(b[8:12], uint32(j.ZoneID))
	binary.LittleEndian.PutUint32(b[12:16], j.IP)
	binary.LittleEndian.PutUint16(b[16:18], j.Port)
	binary.LittleEndian.PutUint64(b[18:26], j.AccountID)
	binary.LittleEndian.PutUint32(b[26:30], j.InstanceID)
	if j.Dev {
		b[30] = 1
	}
	return Frame{Opcode: ZWJoin, Body: b}
}

func DecodeJoin(b []byte) (Join, error) {
	if len(b) != JoinBodyBytes {
		return Join{}, fmt.Errorf("%w: join length %d", ErrBody, len(b))
	}
	return Join{
		PFrom: binary.LittleEndian.Uint32(b[0:4]), PTo: binary.LittleEndian.Uint32(b[4:8]),
		ZoneID: int32(binary.LittleEndian.Uint32(b[8:12])), IP: binary.LittleEndian.Uint32(b[12:16]),
		Port: binary.LittleEndian.Uint16(b[16:18]), AccountID: binary.LittleEndian.Uint64(b[18:26]),
		InstanceID: binary.LittleEndian.Uint32(b[26:30]), Dev: b[30] != 0,
	}, nil
}

type JoinResponse struct {
	Reason   uint16
	Features []byte
	BF       byte
	Type1    uint16
	PVP      byte
	Duel     byte
	Type2    uint16
	PeaceMin uint32
	Filter   []byte
}

// DecodeJoinResponse rejects short and surplus bodies before returning state.
func DecodeJoinResponse(b []byte) (JoinResponse, error) {
	if len(b) < 4 {
		return JoinResponse{}, ErrBody
	}
	n := int(binary.LittleEndian.Uint16(b[2:4]))
	const tail = 15 // bf,type1,pvp,duel,type2,peaceMin,filterSize
	if n < 1 || n > 31 || len(b) < 4+n+tail {
		return JoinResponse{}, ErrBody
	}
	o := 4 + n
	filterSize := binary.LittleEndian.Uint32(b[o+11 : o+15])
	// Compare using uint64 before converting to int, including on 32-bit targets.
	if uint64(filterSize) != uint64(len(b)-(o+tail)) {
		return JoinResponse{}, ErrBody
	}
	return JoinResponse{
		Reason: binary.LittleEndian.Uint16(b[:2]), Features: append([]byte(nil), b[4:o]...),
		BF: b[o], Type1: binary.LittleEndian.Uint16(b[o+1 : o+3]), PVP: b[o+3], Duel: b[o+4],
		Type2: binary.LittleEndian.Uint16(b[o+5 : o+7]), PeaceMin: binary.LittleEndian.Uint32(b[o+7 : o+11]),
		Filter: append([]byte(nil), b[o+tail:]...),
	}, nil
}
