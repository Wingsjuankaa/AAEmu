// zonephysical reports a verified physical STREAM, not a CGF importer.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type physicalSectionReport struct {
	Offset uint32 `json:"offset"`
	Bytes  uint32 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	path := flag.String("blob", "", "read-only physical stream, starting with its outer marker")
	sha := flag.String("sha256", "", "required SHA-256 of the complete stream")
	flag.Parse()
	if *path == "" || *sha == "" || flag.NArg() != 0 {
		return fmt.Errorf("pass --blob and --sha256")
	}
	p, e := geometry.LoadPhysicalBlob(*path, *sha)
	if e != nil {
		return e
	}
	meta := p.Metadata64()
	out := map[string]any{"schema_version": 1, "profile": "observed-physical-stream-box-or-embedded-trimesh", "input_sha256": p.InputSHA256(), "input_bytes": p.InputBytes(), "index_bytes": p.IndexBytes(), "kind_raw": uint32(p.Kind()), "kind_name": p.Kind().String(), "descriptor_metadata64_hex": hex.EncodeToString(meta[:]), "collision_queries_enabled": false}
	l := p.Layout()
	spans := map[string]geometry.PhysicalSpan{"metadata64": l.Metadata, "kind_word": l.KindWord, "box64": l.Box, "single_tree_box64": l.SingleTreeBox, "single_tree_word": l.SingleTreeWord, "vertex_map_u16": l.VertexMap, "vertices_xyz_f32": l.Vertices, "archived_indices_u16": l.Indices, "materials_u8": l.Materials, "skipped16": l.Skipped16, "parameter_pairs": l.ParameterPairs, "cobb_nodes72": l.TreeNodes, "cobb_trailer16": l.TreeTrailer}
	if p.Kind() == geometry.PhysicalTriMesh {
		h, e := p.MeshHeader()
		if e != nil {
			return e
		}
		if h.TreeKindRaw == 1 {
			a, e := p.AABBLayout()
			if e != nil {
				return e
			}
			delete(spans, "cobb_nodes72")
			delete(spans, "cobb_trailer16")
			spans["caabb_header8"], spans["caabb_nodes12"], spans["caabb_frame60"], spans["caabb_trailer16"] = a.Header, a.Nodes, a.Frame, a.Trailer
			tag, e := p.AABBEncodingTag()
			if e != nil {
				return e
			}
			frame, e := p.AABBFrame60()
			if e != nil {
				return e
			}
			out["caabb_encoding_tag_raw"], out["caabb_frame60_hex"], out["archived_arrays_not_native_final"] = tag, hex.EncodeToString(frame[:]), true
		}
	}
	sections := make(map[string]physicalSectionReport)
	for name, s := range spans {
		if s.Size == 0 {
			continue
		}
		h, e := p.SpanSHA256(s)
		if e != nil {
			return e
		}
		sections[name] = physicalSectionReport{s.Offset, s.Size, h}
	}
	out["sections"] = sections
	if p.Kind() == geometry.PhysicalBox {
		box, e := p.Box64()
		if e != nil {
			return e
		}
		tree, word, e := p.SingleBoxTree()
		if e != nil {
			return e
		}
		out["box64_hex"] = hex.EncodeToString(box[:])
		out["single_tree_box64_hex"] = hex.EncodeToString(tree[:])
		out["single_tree_word_raw_hex"] = fmt.Sprintf("%08x", uint32(word))
	} else {
		h, e := p.MeshHeader()
		if e != nil {
			return e
		}
		out["mesh"] = map[string]any{"vertex_count": h.VertexCount, "triangle_count": h.TriangleCount, "field_a8_raw_hex": fmt.Sprintf("%08x", h.FieldA8Raw), "flags_raw_hex": fmt.Sprintf("%08x", h.FlagsRaw), "has_vertex_map_raw": h.HasVertexMapRaw, "external_selector_raw": h.ExternalSelectorRaw, "has_materials_raw": h.HasMaterialsRaw, "mode_raw": h.ModeRaw, "tree_kind_raw": h.TreeKindRaw, "tree_node_count": h.TreeNodeCount}
		digest, e := p.MappedIndicesSHA256()
		if e != nil {
			return e
		}
		out["mapped_indices_u32_sha256"] = digest
		skip, e := p.Skipped16()
		if e != nil {
			return e
		}
		pairs, e := p.ParameterPairs()
		if e != nil {
			return e
		}
		tail, e := p.TreeTrailer()
		if e != nil {
			return e
		}
		out["skipped16_hex"] = hex.EncodeToString(skip[:])
		out["parameter_pairs_u32"] = pairs
		out["tree_trailer16_hex"] = hex.EncodeToString(tail[:])
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
