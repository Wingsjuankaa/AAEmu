// Package gametime owns the game-hour clock; World UTC time is an independent
// anchor. It neither creates NPCs nor publishes Zone readiness.
package gametime

import (
	"encoding/binary"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

const (
	WZHour     uint16 = 0x54
	WZDetailed uint16 = 0x55
	WZWorldUTC uint16 = 0x85
	ZWHour     uint16 = 0x1d
	ZWDetailed uint16 = 0x1e
)

type Settings struct{ Hour, Speed, Start, End float32 }
type Update struct {
	Opcode       uint16
	Settings     Settings
	WorldSeconds uint32
}

func IsClockOpcode(op uint16) bool { return op == WZHour || op == WZDetailed || op == WZWorldUTC }

// Decode preserves finite float32 wire values. Semantic range/clock policies
// belong to the consumer. Surplus/truncated bodies never produce an update.
func Decode(frame wire.Frame) (Update, error) {
	d := wire.NewDecoder(frame.Body)
	u := Update{Opcode: frame.Opcode}
	switch frame.Opcode {
	case WZHour:
		u.Settings.Hour = d.F32()
	case WZDetailed:
		u.Settings = Settings{d.F32(), d.F32(), d.F32(), d.F32()}
	case WZWorldUTC:
		u.WorldSeconds = d.U32()
		if u.WorldSeconds >= 86400 {
			d.Fail()
		}
	default:
		return Update{}, wire.ErrBody
	}
	if !d.Done() {
		return Update{}, wire.ErrBody
	}
	return u, nil
}

// Report is the native ZW body order (hour,speed,start,end), not an authority
// decision. The session must independently authorize any outbound report.
func Report(s Settings, detailed bool) (wire.Frame, error) {
	values := []float32{s.Hour}
	op := ZWHour
	if detailed {
		values = []float32{s.Hour, s.Speed, s.Start, s.End}
		op = ZWDetailed
	}
	b := make([]byte, len(values)*4)
	for i, v := range values {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return wire.Frame{}, wire.ErrBody
		}
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(v))
	}
	return wire.Frame{Opcode: op, Body: b}, nil
}
