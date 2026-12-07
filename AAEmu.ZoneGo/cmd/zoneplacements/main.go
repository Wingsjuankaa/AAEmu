// zoneplacements projects archived type-1/9 records without instantiating them.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type placementRow struct {
	Node          uint32 `json:"node"`
	Offset        uint32 `json:"offset"`
	PayloadOffset uint32 `json:"payload_relative_offset"`
	Kind          uint32 `json:"kind"`
	Bytes         uint32 `json:"bytes"`
	RawSHA        string `json:"raw_sha256"`
}

func run() error {
	path := flag.String("cell", "", "compiled object.dat file")
	sha := flag.String("sha256", "", "required expected SHA256")
	vegetation := flag.Bool("allow-vegetation-references", false, "include archived type2 global-group references; no model binding or collider")
	flag.Parse()
	if *path == "" || *sha == "" || flag.NArg() != 0 {
		return fmt.Errorf("use --cell and --sha256")
	}
	c, err := geometry.LoadCompiledObjectCell(*path, *sha)
	if err != nil {
		return err
	}
	index := geometry.IndexCompiledPlacements
	if *vegetation {
		index = geometry.IndexCompiledPlacementsVegetationLab
	}
	p, err := index(c)
	if err != nil {
		return err
	}
	brushes, decals, vegetations := 0, 0, 0
	for row := 0; row < p.RecordCount(); row++ {
		m, _ := p.Record(row)
		if m.Kind == geometry.CompiledPlacementBrush {
			brushes++
		} else if m.Kind == geometry.CompiledPlacementDecal {
			decals++
		} else if m.Kind == geometry.CompiledPlacementVegetation {
			vegetations++
		}
	}
	w := bufio.NewWriter(os.Stdout)
	e := json.NewEncoder(w)
	profile, extra := "compiled-placement-records-types-1-9-v1", ""
	if *vegetation {
		profile = "compiled-placement-records-types-1-2-9-reference-lab-v1"
		extra = fmt.Sprintf(",\"vegetation_count\":%d,\"global_group_bindings_resolved\":false", vegetations)
	}
	if _, err := fmt.Fprintf(w, "{\"schema_version\":1,\"profile\":%q,\"input_sha256\":%q,\"input_bytes\":%d,\"node_count\":%d,\"cell_index_bytes\":%d,\"record_index_bytes\":%d,\"record_count\":%d,\"brush_count\":%d,\"decal_count\":%d%s,\"collision_queries_enabled\":false,\"tables\":[", profile, c.InputSHA256(), c.InputBytes(), c.NodeCount(), c.IndexBytes(), p.IndexBytes(), p.RecordCount(), brushes, decals, extra); err != nil {
		return err
	}
	for table := geometry.CompiledCellStatObjects; table <= geometry.CompiledCellMaterials; table++ {
		if table != 0 {
			if _, err := w.WriteString(","); err != nil {
				return err
			}
		}
		n, _ := c.NameCount(table)
		if _, err := fmt.Fprintf(w, "{\"row_count\":%d,\"raw_records_hex\":[", n); err != nil {
			return err
		}
		for row := 0; row < n; row++ {
			if row != 0 {
				if _, err := w.WriteString(","); err != nil {
					return err
				}
			}
			name, err := c.NameRaw(table, row)
			if err != nil {
				return err
			}
			if err := e.Encode(hex.EncodeToString(name[:])); err != nil {
				return err
			}
		}
		if _, err := w.WriteString("]}"); err != nil {
			return err
		}
	}
	if _, err := w.WriteString("],\"records\":["); err != nil {
		return err
	}
	for row := 0; row < p.RecordCount(); row++ {
		if row != 0 {
			if _, err := w.WriteString(","); err != nil {
				return err
			}
		}
		m, err := p.Record(row)
		if err != nil {
			return err
		}
		var raw [128]byte
		n, err := p.ReadRawAt(row, raw[:m.Bytes-4], 0)
		if err != nil {
			return err
		}
		h := sha256.Sum256(raw[:n])
		common := placementRow{m.Node, m.FileOffset, m.PayloadOffset, m.Kind, m.Bytes, hex.EncodeToString(h[:])}
		if m.Kind == geometry.CompiledPlacementBrush {
			b, err := p.Brush(row)
			if err != nil {
				return err
			}
			// Marshal a single row; no second complete projection is retained.
			if err := e.Encode(struct {
				placementRow
				ModelIndex    int32      `json:"model_index"`
				MaterialIndex int32      `json:"material_index"`
				Bounds        [6]uint32  `json:"bounds_bits"`
				Matrix        [12]uint32 `json:"matrix12_words"`
			}{common, b.StatObjectIndex, b.MaterialIndex, b.BoundsBits, b.TransformBits}); err != nil {
				return err
			}
		} else if m.Kind == geometry.CompiledPlacementVegetation {
			v, err := p.Vegetation(row)
			if err != nil {
				return err
			}
			if err := e.Encode(struct {
				placementRow
				Bounds   [6]uint32 `json:"bounds_bits"`
				Position [3]uint32 `json:"position_raw_bits"`
				Scale    uint32    `json:"scale_raw_bits"`
				Group    int16     `json:"global_group_index_i16"`
				Tail     [7]byte   `json:"tail_raw"`
			}{common, v.BoundsBits, v.PositionBits, v.ScaleBits, v.GlobalGroupIndex, v.TailRaw}); err != nil {
				return err
			}
		} else {
			d, err := p.Decal(row)
			if err != nil {
				return err
			}
			if err := e.Encode(struct {
				placementRow
				Word uint32 `json:"material_word"`
				Low  uint32 `json:"material_low24"`
				High uint8  `json:"material_high8"`
			}{common, d.MaterialWord, d.MaterialIndex, d.MaterialHighByte}); err != nil {
				return err
			}
		}
	}
	if _, err := w.WriteString("]}\n"); err != nil {
		return err
	}
	return w.Flush()
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
