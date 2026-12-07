package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func runProfiledScene(cellPath, cellSHA, catPath, catSHA string, requireGeometry, requireResolved bool) error {
	cell, e := geometry.LoadCompiledObjectCell(cellPath, cellSHA)
	if e != nil {
		return e
	}
	placements, e := geometry.IndexCompiledPlacements(cell)
	if e != nil {
		return e
	}
	catalog, e := geometry.LoadProfiledPhysicalCatalog(catPath, catSHA)
	if e != nil {
		return e
	}
	plan, e := geometry.PlanProfiledPhysicalSceneReferences(placements, catalog)
	if e != nil {
		return e
	}
	w := bufio.NewWriter(os.Stdout)
	enc := json.NewEncoder(w)
	if _, e = fmt.Fprintf(w, "{\"schema_version\":2,\"profile\":\"archived-physical-reference-coverage-v2-with-explicit-initial-simple-absence\",\"cell_sha256\":%q,\"cell_bytes\":%d,\"catalog_sha256\":%q,\"catalog_bytes\":%d,\"models_with_geometry\":%d,\"models_no_geometry_initial_simple\":%d,\"cell_node_count\":%d,\"placement_index_bytes\":%d,\"name_resolution_index_bytes\":%d,\"collision_queries_enabled\":false,\"native_runtime_readiness_accepted\":false,\"world_pose_resolved\":false,\"material_surfaces_resolved\":false,\"no_geometry_runtime_preconditions_observed\":false,\"coverage\":", cell.InputSHA256(), cell.InputBytes(), catalog.InputSHA256(), catalog.InputBytes(), catalog.GeometryModelCount(), catalog.NoGeometryModelCount(), cell.NodeCount(), placements.IndexBytes(), plan.IndexBytes()); e != nil {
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
		if m.CatalogRow >= 0 {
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
		h := sha256.Sum256(raw[:n])
		out := recordReport{Row: row, Record: record, RawSHA: hex.EncodeToString(h[:])}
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
	if requireGeometry {
		if e = plan.RequireAllBrushGeometry(); e != nil {
			return e
		}
	}
	if requireResolved {
		return plan.RequireAllBrushReferencesResolved()
	}
	return nil
}
