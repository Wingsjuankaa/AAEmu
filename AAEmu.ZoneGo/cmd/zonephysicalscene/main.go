// zonephysicalscene diagnoses archived references; it constructs no physics scene.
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

type modelNameReport struct {
	Index      uint32  `json:"model_name_index"`
	NameRaw    string  `json:"name_raw260_hex"`
	Key        *string `json:"exact_key,omitempty"`
	NameIssue  string  `json:"name_issue,omitempty"`
	Brushes    uint32  `json:"brush_references"`
	Status     string  `json:"reference_status"`
	CatalogRow int32   `json:"catalog_row"`
	SourceSHA  string  `json:"catalog_source_cgf_sha256,omitempty"`
}
type recordReport struct {
	Row        int                              `json:"row"`
	Record     geometry.CompiledPlacementRecord `json:"record"`
	RawSHA     string                           `json:"raw_body_sha256"`
	Brush      *geometry.CompiledBrushPlacement `json:"brush,omitempty"`
	Status     string                           `json:"reference_status"`
	CatalogRow *int32                           `json:"catalog_row,omitempty"`
	Decal      *geometry.CompiledDecalPlacement `json:"decal,omitempty"`
}

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	profiled := flag.Bool("allow-no-geometry-initial-simple", false, "explicit V2 scene profile; absence tags never count as geometry")
	resolved := flag.Bool("require-all-brush-references-resolved", false, "V2 only: report then fail on unresolved references; tagged absence is resolved provenance")
	cellPath := flag.String("cell", "", "verified object.dat input")
	cellSHA := flag.String("sha256", "", "required complete cell SHA-256")
	catPath := flag.String("catalog", "", "physical catalog pack, no CGF required")
	catSHA := flag.String("catalog-sha256", "", "required complete catalog SHA-256")
	require := flag.Bool("require-all-brush-models", false, "emit complete report then exit1 if any brush lacks a catalog model")
	flag.Parse()
	if flag.NArg() != 0 || *cellPath == "" || *cellSHA == "" || *catPath == "" || *catSHA == "" {
		return fmt.Errorf("pass --cell --sha256 --catalog --catalog-sha256")
	}
	if *profiled {
		return runProfiledScene(*cellPath, *cellSHA, *catPath, *catSHA, *require, *resolved)
	}
	if *resolved {
		return fmt.Errorf("reference-resolution gate requires explicit V2 profile")
	}
	cell, e := geometry.LoadCompiledObjectCell(*cellPath, *cellSHA)
	if e != nil {
		return e
	}
	placements, e := geometry.IndexCompiledPlacements(cell)
	if e != nil {
		return e
	}
	catalog, e := geometry.LoadPhysicalCatalog(*catPath, *catSHA)
	if e != nil {
		return e
	}
	plan, e := geometry.PlanPhysicalSceneReferences(placements, catalog)
	if e != nil {
		return e
	}
	w := bufio.NewWriter(os.Stdout)
	enc := json.NewEncoder(w)
	if _, e = fmt.Fprintf(w, "{\"schema_version\":1,\"profile\":\"archived-physical-reference-coverage-v1\",\"cell_sha256\":%q,\"cell_bytes\":%d,\"catalog_sha256\":%q,\"catalog_bytes\":%d,\"cell_node_count\":%d,\"placement_index_bytes\":%d,\"name_resolution_index_bytes\":%d,\"collision_queries_enabled\":false,\"native_runtime_readiness_accepted\":false,\"world_pose_resolved\":false,\"material_surfaces_resolved\":false,\"coverage\":", cell.InputSHA256(), cell.InputBytes(), catalog.InputSHA256(), catalog.InputBytes(), cell.NodeCount(), placements.IndexBytes(), plan.IndexBytes()); e != nil {
		return e
	}
	if e = enc.Encode(plan.Coverage()); e != nil {
		return e
	}
	if _, e = w.WriteString(",\"model_names\":["); e != nil {
		return e
	}
	for row := 0; row < int(plan.Coverage().ModelNames); row++ {
		if row != 0 {
			if _, e = w.WriteString(","); e != nil {
				return e
			}
		}
		m, e := plan.ModelName(row)
		if e != nil {
			return e
		}
		out := modelNameReport{Index: m.Index, NameRaw: hex.EncodeToString(m.NameRaw[:]), NameIssue: m.NameIssue, Brushes: m.BrushReferences, Status: m.Status.String(), CatalogRow: m.CatalogRow}
		if key, ok := m.Key(); ok {
			out.Key = &key
		}
		if m.Status == geometry.PhysicalSceneCatalogued {
			model, e := catalog.Model(int(m.CatalogRow))
			if e != nil {
				return e
			}
			source, e := model.Source()
			if e != nil {
				return e
			}
			out.SourceSHA = hex.EncodeToString(source.SHA256[:])
		}
		if e = enc.Encode(out); e != nil {
			return e
		}
	}
	if _, e = w.WriteString("],\"records\":["); e != nil {
		return e
	}
	for row := 0; row < placements.RecordCount(); row++ {
		if row != 0 {
			if _, e = w.WriteString(","); e != nil {
				return e
			}
		}
		record, e := plan.Record(row)
		if e != nil {
			return e
		}
		var raw [128]byte
		n, e := placements.ReadRawAt(row, raw[:record.Bytes-4], 0)
		if e != nil {
			return e
		}
		hash := sha256.Sum256(raw[:n])
		out := recordReport{Row: row, Record: record, RawSHA: hex.EncodeToString(hash[:])}
		if record.Kind == geometry.CompiledPlacementBrush {
			brush, e := plan.Brush(row)
			if e != nil {
				return e
			}
			out.Brush = &brush.Placement
			out.Status = brush.Status.String()
			out.CatalogRow = &brush.CatalogRow
		} else {
			decal, e := plan.Decal(row)
			if e != nil {
				return e
			}
			out.Decal = &decal
			out.Status = "decal_not_physical"
		}
		if e = enc.Encode(out); e != nil {
			return e
		}
	}
	if _, e = w.WriteString("]}\n"); e != nil {
		return e
	}
	if e = w.Flush(); e != nil {
		return e
	}
	if *require {
		return plan.RequireAllBrushModels()
	}
	return nil
}
