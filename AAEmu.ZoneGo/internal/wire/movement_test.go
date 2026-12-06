package wire

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"
)

type movementFixture struct {
	Name       string
	ActorFlags uint16 `json:"actor_flags"`
	Flags      byte
	Body       string `json:"body_hex"`
	X, Y, Z    float32
}

func movementFixtures(t testing.TB) []movementFixture {
	t.Helper()
	b, err := os.ReadFile("testdata/movement-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Fixtures []movementFixture }
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Fixtures
}
func sentinelMove(actorFlags uint16, flags byte) UnitMove {
	return UnitMove{ID: 0x112233, Time: 0xfedcba98, Flags: flags, SkillController: 0x89abcdef, Phase: 5,
		X: -123.25, Y: 456.5, Z: 78.125, Velocity: [3]int16{1024, -512, 17}, Rotation: [3]int8{-127, 126, -31}, Delta: [3]int8{7, -8, 9}, Stance: 1, Alertness: 2,
		ActorFlags: actorFlags, FallVelocity: 0xfedc, GroundFlags: 3, GroundPart: 0x3456, GroundPartID: 0x789a, X2: 12.75, Y2: -3.5, Z2: -10.25,
		Rotation2: [3]int8{11, -22, 33}, GroundID: 0x76543210, ClimbData: 0xf1e2d3c4, MaxPushedUnit: 0xdeadbeef}
}
func TestProductionMovementWriterAndReader(t *testing.T) {
	for _, f := range movementFixtures(t) {
		expected, err := hex.DecodeString(f.Body)
		if err != nil {
			t.Fatal(err)
		}
		frame, err := EncodeUnitMoves([]UnitMove{sentinelMove(f.ActorFlags, f.Flags)})
		if err != nil {
			t.Fatal(err)
		}
		if frame.Opcode != 8 || !bytes.Equal(frame.Body, expected) {
			t.Fatalf("%s wire mismatch\nGo %x\nC# %x", f.Name, frame.Body, expected)
		}
		moves, err := DecodeUnitMoves(expected)
		if err != nil || len(moves) != 1 {
			t.Fatalf("%s decode: %v", f.Name, err)
		}
		m := moves[0]
		if m.X != f.X || m.Y != f.Y || m.Z != f.Z || m.ActorFlags != f.ActorFlags || m.Flags != f.Flags || m.ID != 0x112233 || m.Time != 0xfedcba98 || m.Velocity != [3]int16{1024, -512, 17} || m.Rotation != [3]int8{-127, 126, -31} {
			t.Fatalf("%s decoded fields %+v", f.Name, m)
		}
		if m.ActorFlags&0x20 != 0 && (m.GroundPart != 0x3456 || m.GroundPartID != 0x789a || m.GroundFlags != 3 || m.Rotation2 != [3]int8{11, -22, 33}) {
			t.Fatal("ground/object arms")
		}
		if m.ActorFlags&0x60 != 0 && m.GroundID != 0x76543210 {
			t.Fatal("ground ID")
		}
		if m.ActorFlags&0x40 != 0 && m.ClimbData != 0xf1e2d3c4 {
			t.Fatal("climb data")
		}
		if m.ActorFlags&0x80 != 0 && m.FallVelocity != 0xfedc {
			t.Fatal("fall velocity")
		}
		if m.ActorFlags&0x100 != 0 && m.MaxPushedUnit != 0xdeadbeef {
			t.Fatal("wide pushed ID")
		}
		if m.Flags&0x10 != 0 && (m.SkillController != 0x89abcdef || m.Phase != 5) {
			t.Fatal("controller/phase")
		}
		for n := 0; n < len(expected); n++ {
			if _, err := DecodeUnitMoves(expected[:n]); err == nil {
				t.Fatalf("truncation %d", n)
			}
		}
	}
}
func TestMovementBatchesAndFailClosedLimits(t *testing.T) {
	m := sentinelMove(4, 2)
	moves := make([]UnitMove, 400)
	for i := range moves {
		moves[i] = m
		moves[i].ID = uint32(i + 1)
	}
	f, err := EncodeUnitMoves(moves)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeUnitMoves(f.Body)
	if err != nil || len(decoded) != 400 || decoded[399].ID != 400 {
		t.Fatal("batch framing")
	}
	for _, bad := range [][]UnitMove{nil, append(moves, m)} {
		if _, err := EncodeUnitMoves(bad); err == nil {
			t.Fatal("batch bound")
		}
	}
	for _, change := range []func(*UnitMove){func(m *UnitMove) { m.ID = 0 }, func(m *UnitMove) { m.ID = 0x1000000 }, func(m *UnitMove) { m.ActorFlags = 0x8000 }, func(m *UnitMove) { m.X = float32(math.NaN()) }, func(m *UnitMove) { m.Z = 4096 }} {
		x := m
		change(&x)
		if _, err := EncodeUnitMoves([]UnitMove{x}); err == nil {
			t.Fatal("invalid/unsupported movement")
		}
	}
}
func FuzzUnitMoves(f *testing.F) {
	for _, v := range movementFixtures(f) {
		b, _ := hex.DecodeString(v.Body)
		f.Add(b)
	}
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		moves, err := DecodeUnitMoves(b)
		if err != nil {
			return
		}
		if len(moves) < 1 || len(moves) > 400 {
			t.Fatal("count")
		}
		for _, m := range moves {
			if m.ID == 0 || m.ID > 0xffffff || m.ActorFlags & ^uint16(0x1ff) != 0 {
				t.Fatal("invalid accepted move")
			}
		}
	})
}
