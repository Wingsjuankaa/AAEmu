package gametime

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func detailed(s Settings) wire.Frame { f, _ := Report(s, true); f.Opcode = WZDetailed; return f }
func simple(h float32) wire.Frame {
	f, _ := Report(Settings{Hour: h}, false)
	f.Opcode = WZHour
	return f
}
func utc(s uint32) wire.Frame {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, s)
	return wire.Frame{Opcode: WZWorldUTC, Body: b}
}

func TestNativeSimpleCorrection(t *testing.T) {
	for _, tc := range []struct {
		old, next, want      float32
		initialized, applied bool
	}{
		{6, 18, 18, false, true}, {10, 9.95, 10, true, false}, {10, 10.5, 10.475, true, true},
		{10, 9.5, 9.525, true, true}, {23.9, .1, .09, true, true}, {.1, 23.9, 23.91, true, true},
		{3, 8, 8, true, true}, {24, 0, 24, true, true}, {23, 1, 25, true, true},
	} {
		h, applied, err := CorrectSimple(tc.old, tc.next, tc.initialized)
		if err != nil || applied != tc.applied || math.Abs(float64(h-tc.want)) > 3e-6 {
			t.Fatal(tc, h, applied, err)
		}
	}
}

func TestWorldSeedAdvancePauseAndReseedWithoutUTCCoupling(t *testing.T) {
	var c Clock
	if err := c.Apply(simple(6), 0); err != nil {
		t.Fatal(err)
	}
	s, _ := c.Sample(1e9)
	if s.Hour != 6 || s.SettingsSeeded {
		t.Fatal("invented unseeded rate", s)
	}
	if err := c.Apply(detailed(Settings{23.5, .5, 0, 24}), 1e9); err != nil {
		t.Fatal(err)
	}
	if err := c.Apply(utc(86399), 1e9); err != nil {
		t.Fatal(err)
	}
	s, _ = c.Sample(3e9)
	if s.Hour != .5 || s.WorldSeconds != 1 {
		t.Fatal("game/wall wrap", s)
	}
	if err := c.Apply(utc(100), 3e9); err != nil {
		t.Fatal(err)
	}
	s, _ = c.Sample(4e9)
	if s.Hour != 1 || s.WorldSeconds != 101 {
		t.Fatal("UTC rebased game hour", s)
	}
	if err := c.Apply(detailed(Settings{24, 0, 0, 24}), 4e9); err != nil {
		t.Fatal(err)
	}
	s, _ = c.Sample(8e9)
	if s.Hour != 24 {
		t.Fatal("paused literal seed changed", s)
	}
	if err := c.Apply(detailed(Settings{6, .125, 0, 24}), 8e9); err != nil {
		t.Fatal(err)
	}
	s, _ = c.Sample(16e9)
	if s.Hour != 7 || s.Revision != 4 {
		t.Fatal(s)
	}
}

func TestAnalyticClockDoesNotDependOnSamplePartitionsOrAllocate(t *testing.T) {
	var a, b Clock
	f := detailed(Settings{6, .0016666, 0, 24})
	if a.Apply(f, 0) != nil || b.Apply(f, 0) != nil {
		t.Fatal("seed")
	}
	for now := int64(1); now <= 10000; now++ {
		if _, err := a.Sample(now * 1000000); err != nil {
			t.Fatal(err)
		}
	}
	x, _ := a.Sample(10e9)
	y, _ := b.Sample(10e9)
	if x != y {
		t.Fatal("sample frequency changed time", x, y)
	}
	var s Snapshot
	var err error
	if n := testing.AllocsPerRun(100, func() { s, err = a.Sample(10e9) }); n != 0 || err != nil || s.Hour != x.Hour {
		t.Fatal(n, s, err)
	}
}

func TestClockInvalidCommandsAndBackwardsTimeAreAtomic(t *testing.T) {
	var c Clock
	if c.Apply(detailed(Settings{6, .1, 0, 24}), 100) != nil {
		t.Fatal("seed")
	}
	for _, f := range []wire.Frame{simple(25), detailed(Settings{7, -1, 0, 24}), detailed(Settings{7, .1, 6, 18}), utc(86400), {Opcode: 0x42}} {
		before := c
		if err := c.Apply(f, 100); err == nil || c != before {
			t.Fatal("invalid command mutated clock", f, c, before)
		}
	}
	before := c
	if c.Apply(simple(7), 99) == nil || c != before {
		t.Fatal("backwards apply")
	}
	if _, err := c.Sample(99); err == nil || c != before {
		t.Fatal("backwards sample")
	}
}

func TestLargeMidnightResyncUsesCanonicalGoDay(t *testing.T) {
	var c Clock
	if c.Apply(detailed(Settings{23, .1, 0, 24}), 0) != nil || c.Apply(simple(1), 0) != nil {
		t.Fatal("seed")
	}
	s, err := c.Sample(0)
	if err != nil || s.Hour != 1 {
		t.Fatal(s, err)
	}
}

func FuzzClockState(f *testing.F) {
	f.Add([]byte{1, 0, 0, 192, 64, 0, 0, 0, 63, 3, 1, 2, 3, 4, 5, 6, 7, 8})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 256 {
			return
		}
		var c Clock
		var now int64
		for len(data) >= 9 {
			now += int64(data[8]) * 1000000
			bits := binary.LittleEndian.Uint32(data[1:5])
			var command wire.Frame
			switch data[0] & 3 {
			case 0:
				command = simple(math.Float32frombits(bits))
			case 1:
				command = detailed(Settings{float32(data[1] % 25), math.Float32frombits(binary.LittleEndian.Uint32(data[4:8])), 0, 24})
			case 2:
				command = utc(bits)
			case 3:
				command = wire.Frame{Opcode: 0x42, Body: data[1:8]}
			}
			before := c
			if err := c.Apply(command, now); err != nil && c != before {
				t.Fatal("rejected command mutated state")
			}
			a, err := c.Sample(now)
			b, again := c.Sample(now)
			if err != nil || again != nil || a != b || !validHour(a.Hour) || a.WorldSeconds >= 86400 {
				t.Fatal(a, b, err, again)
			}
			data = data[9:]
		}
	})
}
