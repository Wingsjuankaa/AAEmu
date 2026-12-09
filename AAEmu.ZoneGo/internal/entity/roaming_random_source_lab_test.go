package entity

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"
)

// Expected MT streams come from the independent CPython MT kernel initialized
// with the seed state read from3301a940, not from the Go generator. Both streams
// cross first/second twist boundaries, 32-bit wrap and unsigned high-bit seeds.
func TestOriginalRoamingRandomNativeVectorsLab(t *testing.T) {
	raw, err := os.ReadFile("testdata/roaming-random-native.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Schema string
		Rows   []struct {
			Seed     uint32
			Count    int
			CrySHA   string `json:"cry_sha256"`
			LuaSHA   string `json:"lua_sha256"`
			Selected []struct {
				Index int
				Value uint32
			} `json:"cry_selected"`
			LuaFirst []uint64 `json:"lua_first_bits"`
		}
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Schema != "aa10-native-roaming-random-vectors-v1" || len(fixture.Rows) != 6 {
		t.Fatal("native fixture coverage")
	}
	for _, row := range fixture.Rows {
		cry := NewOriginalCryRandomLab(row.Seed)
		compatible := NewOriginalCryRandomLab(row.Seed)
		lua := NewOriginalLuaRoamingRandomLab(row.Seed)
		cryHash, luaHash := sha256.New(), sha256.New()
		if row.Count != 1300 || len(row.Selected) != 14 || len(row.LuaFirst) != 8 {
			t.Fatal("native vector extent")
		}
		var encoded [8]byte
		for i := 0; i < row.Count; i++ {
			word, e := cry.NextLab()
			if e != nil {
				t.Fatal(e)
			}
			value, e := compatible.NextCompatibleLab()
			if e != nil || value != word&0x7fff {
				t.Fatal("compatible must consume same next MT word", row.Seed, i, e)
			}
			for _, selected := range row.Selected {
				if selected.Index == i && selected.Value != word {
					t.Fatal("MT native word", row.Seed, i, word, selected.Value)
				}
			}
			binary.LittleEndian.PutUint32(encoded[:4], word)
			cryHash.Write(encoded[:4])
			draw, e := lua.NextLab()
			if e != nil || draw < 0 || draw >= 1 {
				t.Fatal("Lua noarg domain", row.Seed, i, draw, e)
			}
			bits := math.Float64bits(draw)
			if i < len(row.LuaFirst) && bits != row.LuaFirst[i] {
				t.Fatal("Lua native bits", row.Seed, i, bits, row.LuaFirst[i])
			}
			binary.LittleEndian.PutUint64(encoded[:], bits)
			luaHash.Write(encoded[:])
		}
		if hex.EncodeToString(cryHash.Sum(nil)) != row.CrySHA || hex.EncodeToString(luaHash.Sum(nil)) != row.LuaSHA {
			t.Fatal("native sequence hash", row.Seed)
		}
	}
}

func TestOriginalRoamingRandomSeparateStreamsAndOrderLab(t *testing.T) {
	lua, cry := NewOriginalLuaRoamingRandomLab(1), NewOriginalCryRandomLab(5489)
	luaCopy, cryCopy := lua, cry
	// Missing either producer consumes neither state; zero seed is valid ONLY
	// through explicit construction, never through the zero value.
	var missingLua OriginalLuaRoamingRandomLab
	var missingCry OriginalCryRandomLab
	if _, e := NextOriginalRoamingDrawsLab(&lua, &missingCry); e == nil || lua != luaCopy {
		t.Fatal("partial Lua stream consumed")
	}
	if _, e := NextOriginalRoamingDrawsLab(&missingLua, &cry); e == nil || cry != cryCopy {
		t.Fatal("partial Cry stream consumed")
	}
	if _, e := (*OriginalCryRandomLab)(nil).NextLab(); e == nil {
		t.Fatal("nil Cry seed")
	}
	if _, e := missingCry.NextCompatibleLab(); e == nil {
		t.Fatal("missing Cry seed")
	}
	if _, e := missingLua.NextLab(); e == nil {
		t.Fatal("missing Lua seed")
	}
	if _, e := (*OriginalLuaRoamingRandomLab)(nil).NextLab(); e == nil {
		t.Fatal("nil Lua seed")
	}
	for cycle := 0; cycle < 3; cycle++ {
		draws, e := NextOriginalRoamingDrawsLab(&lua, &cry)
		if e != nil {
			t.Fatal(e)
		}
		for i := 0; i < 2; i++ {
			want, _ := luaCopy.NextLab()
			if draws.XY[i] != want {
				t.Fatal("X/Y order")
			}
		}
		want, _ := luaCopy.NextLab()
		if draws.Branch != want {
			t.Fatal("branch order")
		}
		for i := 0; i < 2; i++ {
			word, _ := cryCopy.NextLab()
			if draws.Timeouts[i] != word&0x7fff {
				t.Fatal("timeout order")
			}
		}
		if lua != luaCopy || cry != cryCopy {
			t.Fatal("shared-stream word count")
		}
		pipe, e := BuildOriginalRoamingPipeLab([2]float64{1, 6}, draws.Branch, draws.Timeouts)
		if e != nil || pipe.ApproachBlocking {
			t.Fatal("original native-drawn pipe", e)
		}
		xy, e := OriginalGroundRoamingXYLab([3]float32{15151.012, 14862.69, 151.477}, [2]float64{1, 6}, draws.XY)
		if e != nil || xy[2] != 151.477 {
			t.Fatal("original native-drawn XY", e)
		}
	}
	// A Cry-only call must not advance CRT, and vice versa. These are independent
	// TLS producers in the original, even though the controller consumes both.
	luaBefore, cryBefore := lua, cry
	_, _ = cry.NextLab()
	if lua != luaBefore || cry == cryBefore {
		t.Fatal("Cry advanced Lua")
	}
	cryBefore = cry
	_, _ = lua.NextLab()
	if cry != cryBefore || lua == luaBefore {
		t.Fatal("Lua advanced Cry")
	}
}

func TestOriginalLuaRoamingRandomModuloEndpointLab(t *testing.T) {
	// Native rand returns32767 for this pre-state: math.random maps it to0,
	// rather than1. The reciprocal is the exact original f64 data bytes.
	// Multiplicative inverse modulo2^32 derives the previous CRT word.
	const inverse uint32 = 0xb9b33155
	previous := uint32(0x7fff0000)
	previous -= 2531011
	previous *= inverse
	r := NewOriginalLuaRoamingRandomLab(previous)
	value, e := r.NextLab()
	if e != nil || r.state != 0x7fff0000 || math.Float64bits(value) != 0 {
		t.Fatal("32767 endpoint", value, r.state, e)
	}
}
