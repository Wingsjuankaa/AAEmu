package gametime

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func clockFixtures(t *testing.T) []wire.Frame {
	t.Helper()
	b, err := os.ReadFile("../bootstrap/testdata/bootstrap-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Fixtures []struct {
			Name string `json:"name"`
			Hex  string `json:"frame_hex"`
		}
	}
	if err = json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	var out []wire.Frame
	for _, f := range file.Fixtures {
		raw, e := hex.DecodeString(f.Hex)
		if e != nil {
			t.Fatal(e)
		}
		frame, e := wire.ReadFrame(bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		if IsClockOpcode(frame.Opcode) {
			out = append(out, frame)
		}
	}
	if len(out) != 3 {
		t.Fatal("expected three actual C# clock producers", len(out))
	}
	return out
}

func TestClockNativeBodyOrderAndProductionCSharpSentinels(t *testing.T) {
	all := clockFixtures(t)
	want := []Update{{Opcode: WZHour, Settings: Settings{Hour: 6.25}}, {Opcode: WZDetailed, Settings: Settings{6.25, .0012, 0, 24}}, {Opcode: WZWorldUTC, WorldSeconds: 45555}}
	for i, f := range all {
		u, err := Decode(f)
		if err != nil || u != want[i] {
			t.Fatal(i, u, err)
		}
		if i < 2 {
			report, err := Report(u.Settings, i == 1)
			if err != nil || report.Opcode != []uint16{ZWHour, ZWDetailed}[i] || !bytes.Equal(report.Body, f.Body) {
				t.Fatal("ZW order differs", report, err)
			}
		}
	}
}

func TestMalformedClockFramesHaveNoPartialUpdate(t *testing.T) {
	for _, frame := range clockFixtures(t) {
		for i := 0; i < len(frame.Body); i++ {
			u, err := Decode(wire.Frame{Opcode: frame.Opcode, Body: frame.Body[:i]})
			if err == nil || u != (Update{}) {
				t.Fatal("truncated clock accepted", i, u, err)
			}
		}
		if _, err := Decode(wire.Frame{Opcode: frame.Opcode, Body: append(append([]byte{}, frame.Body...), 0)}); err == nil {
			t.Fatal("surplus accepted")
		}
	}
	if _, err := Decode(wire.Frame{Opcode: 0x42, Body: make([]byte, 4)}); err == nil {
		t.Fatal("unknown mutator accepted")
	}
	for _, v := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		for offset := 0; offset < 16; offset += 4 {
			b := make([]byte, 16)
			binary.LittleEndian.PutUint32(b[offset:], math.Float32bits(v))
			if _, err := Decode(wire.Frame{Opcode: WZDetailed, Body: b}); err == nil {
				t.Fatal("nonfinite setting accepted")
			}
		}
	}
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, 86400)
	if _, err := Decode(wire.Frame{Opcode: WZWorldUTC, Body: b}); err == nil {
		t.Fatal("invalid UTC seed")
	}
}

func FuzzClockDecode(f *testing.F) {
	f.Add(WZHour, []byte{0, 0, 200, 64})
	f.Add(WZDetailed, []byte{0, 0, 200, 64, 82, 73, 157, 58, 0, 0, 0, 0, 0, 0, 192, 65})
	f.Add(WZWorldUTC, []byte{243, 177, 0, 0})
	f.Add(uint16(0x42), []byte{0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, opcode uint16, body []byte) {
		u, err := Decode(wire.Frame{Opcode: opcode, Body: body})
		if err != nil {
			if u != (Update{}) {
				t.Fatal("partial clock update on rejection", u)
			}
			return
		}
		if u.Opcode != opcode || !IsClockOpcode(opcode) {
			t.Fatal("unknown opcode accepted", u)
		}
		if opcode == WZWorldUTC {
			if len(body) != 4 || u.WorldSeconds >= 86400 || u.WorldSeconds != binary.LittleEndian.Uint32(body) {
				t.Fatal("invalid UTC", u)
			}
			return
		}
		report, err := Report(u.Settings, opcode == WZDetailed)
		if err != nil || !bytes.Equal(report.Body, body) {
			t.Fatal("clock body changed", u, err)
		}
	})
}
