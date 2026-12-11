package geometry

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestOriginalSpawnAreaNavigationPrioritySourceLab(t *testing.T) {
	polygon := []Vec3{{0, 0, 0}, {10, 0, 0}, {10, 10, 0}, {0, 10, 0}}
	modifier := func(mission uint32) []byte {
		r := areaTestModifier("m", polygon)
		binary.LittleEndian.PutUint32(r[5:], mission)
		return r
	}
	block := func(missions ...uint32) *AreaBlock {
		var rows [][]byte
		for _, mission := range missions {
			rows = append(rows, modifier(mission))
		}
		b, err := parseAreaBlock(areaTestBlock([4][][]byte{{areaTestShape("forbidden", polygon)}, rows}, nil), true)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	point, offset := Vec3{105, 205, 0}, Vec2{100, 200}
	for _, tc := range []struct {
		missions               []uint32
		nav                    uint16
		forbidden, unsupported bool
	}{
		{nil, 2, true, false}, {[]uint32{5, 2, 1, 4, 0}, 4, false, false},
		{[]uint32{0}, 4, false, false}, {[]uint32{5, 2, 1}, 32, false, false},
		{[]uint32{5, 2}, 16, false, false}, {[]uint32{5}, 256, false, false},
		{[]uint32{3, 7}, 2, true, false}, {[]uint32{4}, 0, false, true},
	} {
		got, err := block(tc.missions...).OriginalSpawnAreaGateSourceIEEE(point, offset)
		if tc.unsupported {
			if err == nil {
				t.Fatal("unknown Waypoint3DSurface became fallback", got)
			}
		} else if err != nil || got.NavigationType != tc.nav || got.Forbidden != tc.forbidden {
			t.Fatal(tc, got, err)
		}
	}
	// Forbidden membership ignores Z; modifier Height keeps its original Z gate.
	got, err := block(0).OriginalSpawnAreaGateSourceIEEE(Vec3{105, 205, 1000}, offset)
	if err != nil || got.NavigationType != 2 || !got.Forbidden {
		t.Fatal(got, err)
	}
	got, err = block().OriginalSpawnAreaGateSourceIEEE(Vec3{110, 205, 0}, offset)
	if err != nil || got.NavigationType != 2 || got.Forbidden {
		t.Fatal("half-open bbox", got, err)
	}
	b := block()
	if n := testing.AllocsPerRun(100, func() { _, err = b.OriginalSpawnAreaGateSourceIEEE(point, offset) }); n != 0 || err != nil {
		t.Fatal("shared source query", n, err)
	}
	for _, p := range []Vec3{{float32(math.NaN()), 205, 0}, {105, 205, float32(math.Inf(1))}} {
		if _, err := b.OriginalSpawnAreaGateSourceIEEE(p, offset); err == nil {
			t.Fatal("nonfinite query")
		}
	}
	var absent *AreaBlock
	if _, err := absent.OriginalSpawnAreaGateSourceIEEE(point, offset); err == nil {
		t.Fatal("missing source")
	}
}

func TestOriginalSpawnAreaNavigationRetailSourceLab(t *testing.T) {
	root, input := os.Getenv("ZONEGO_SPAWN_AREAS"), os.Getenv("ZONEGO_SPAWN_AREA_INPUTS")
	if root == "" || input == "" {
		t.Skip("explicit original area blocks and authenticated4904 cohort required")
	}
	raw, err := os.ReadFile(input)
	if err != nil || areaTestSHA(raw) != "395dddc3d022ba970b25d616e849d46a47b6704e4fbcd9c6969a251414283884" {
		t.Fatal("original cohort source differs", err)
	}
	var source struct {
		Origin [2]float32 `json:"zone_origin"`
		Cohort []struct {
			X, Y, Z float32
			Spawner uint32 `json:"spawner_id"`
		} `json:"source_cohort"`
	}
	if err := json.Unmarshal(raw, &source); err != nil || len(source.Cohort) != 5 {
		t.Fatal("source cohort", err)
	}
	hashes := map[string]string{"058_058": "c9f7ecadd60665c22fbabff5fc81f73ba0be3b23fea46b5d9a56fe2d32ae678a", "059_058": "ed7f38922631a2be3620cb39f355c3f29b71805f70c90218ea70899914459b87"}
	blocks := make(map[string]*AreaBlock)
	for name, sha := range hashes {
		blocks[name], err = LoadAreaBlock(filepath.Join(root, name, "areasmission0.bai"), sha)
		if err != nil {
			t.Fatal(err)
		}
	}
	var results []map[string]any
	for i, spawn := range source.Cohort {
		if spawn.Spawner != 4904 {
			t.Fatal("different original area")
		}
		point := Vec3{float32(spawn.X + source.Origin[0]), float32(spawn.Y + source.Origin[1]), spawn.Z}
		block := "058_058"
		offset := Vec2{14848, 14848}
		if i == 3 {
			block = "059_058"
			offset.X = 15104
		}
		gate, err := blocks[block].OriginalSpawnAreaGateSourceIEEE(point, offset)
		if err != nil || gate.NavigationType != 2 || gate.Forbidden {
			t.Fatal(i, gate, err)
		}
		results = append(results, map[string]any{"birth": i, "point": point, "block": block, "explicit_source_offset": offset, "gate": gate})
	}
	body, err := json.Marshal(map[string]any{"source_only": true, "Native_frame_registration_accepted": false, "accelerated_forbidden_bins_accepted": false, "physics_query_executed": false, "spawn_position_changed": false, "births": results})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(string(body))
	if path := os.Getenv("ZONEGO_SPAWN_AREA_RESULT"); path != "" {
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
