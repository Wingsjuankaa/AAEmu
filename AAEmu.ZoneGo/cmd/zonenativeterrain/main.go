// zonenativeterrain inspects one verified native terrain source cell. It does
// not attach a heightfield, collider or experimental TerrainSurface to a world.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	path := flag.String("heightmap", "", "read-only v24 heightmap.dat")
	sha := flag.String("sha256", "", "required SHA-256 of the complete file")
	cellX := flag.Int("cell-x", 0, "required logical cell X, 0..7")
	cellY := flag.Int("cell-y", 0, "required logical cell Y, 0..7")
	qx := flag.Int("q-x", 0, "optional source sample coordinate X inside cell, 0..511")
	qy := flag.Int("q-y", 0, "optional source sample coordinate Y inside cell, 0..511")
	flag.Parse()
	seen := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if *path == "" || *sha == "" || !seen["cell-x"] || !seen["cell-y"] || flag.NArg() != 0 {
		return fmt.Errorf("pass --heightmap, --sha256, --cell-x and --cell-y")
	}
	if seen["q-x"] != seen["q-y"] {
		return fmt.Errorf("pass both --q-x and --q-y")
	}
	p, err := geometry.LoadNativeTerrainCellSamplesV1(*path, *sha, *cellX, *cellY)
	if err != nil {
		return err
	}
	h := p.Header160()
	out := map[string]any{"schema_version": 1, "profile": "NativeTerrainCellSamplesV1", "source_stage": "archived samples before physical factor, cache, material mapping and seam edits", "input_sha256": p.InputSHA256(), "input_bytes": p.InputBytes(), "index_bytes": p.IndexBytes(), "retained_payload_bytes": p.RetainedBytes(), "node_count": p.NodeCount(), "leaf_count": geometry.NativeTerrainLeafCount, "logical_cell": [2]int{*cellX, *cellY}, "runtime_profile": map[string]int{"world_meters": 8192, "unit_meters": 2, "sector_meters": 64, "sector_grid_side": 128, "cell_meters": 1024, "cell_q_side": 512}, "header160_hex": hex.EncodeToString(h[:]), "all_sample_u16_stream_sha256": p.SampleStreamSHA256(), "masked_height_then_low5_stream_sha256": p.SourceProjectionSHA256(), "world_collision_enabled": false}
	if seen["q-x"] {
		s, err := p.Sample(*qx, *qy)
		if err != nil {
			return err
		}
		ty, present := s.TypeLow5()
		q := map[string]any{"local_q": [2]int{*qx, *qy}, "global_q": s.GlobalQ, "node_index": s.NodeIndex, "has_samples": s.HasSamples, "type_present": present, "hole": s.Hole, "source_height": s.SourceHeight, "source_height_f32_bits": fmt.Sprintf("%08x", math.Float32bits(s.SourceHeight))}
		if present {
			q["type_low5"] = ty
		}
		out["query"] = q
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
