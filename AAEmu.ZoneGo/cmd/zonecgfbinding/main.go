// zonecgfbinding reports explicit archived references, without scene construction.
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type slotReport struct {
	Slot             uint32                 `json:"slot"`
	RegistrationType uint32                 `json:"registration_type_raw"`
	ArchivedID       int32                  `json:"archived_physics_chunk_id"`
	Present          bool                   `json:"present"`
	Source           *geometry.CGFChunk     `json:"source_chunk,omitempty"`
	Stream           *geometry.PhysicalSpan `json:"stream_file_span,omitempty"`
	Header40Hex      string                 `json:"header40_raw_hex,omitempty"`
	SHA              string                 `json:"stream_sha256,omitempty"`
	Kind             *uint32                `json:"physical_kind_raw,omitempty"`
}

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	profiled := flag.Bool("allow-no-geometry-initial-simple", false, "explicit tagged profile; never live NoCollision")
	primaryKey := flag.String("primary-key", "", "exact primary archive key required for the explicit tagged profile")
	path := flag.String("cgf", "", "read-only CGF input")
	expected := flag.String("sha256", "", "required complete CGF SHA-256")
	flag.Parse()
	if *path == "" || *expected == "" || flag.NArg() != 0 {
		return fmt.Errorf("pass --cgf and --sha256")
	}
	if *profiled {
		return runProfiledBinding(*path, *expected, *primaryKey)
	}
	if *primaryKey != "" {
		return fmt.Errorf("--primary-key requires explicit tagged profile")
	}
	b, e := geometry.LoadCGFBinding(*path, *expected)
	if e != nil {
		return e
	}
	c := b.Container()
	n := b.Node()
	end := bytes.IndexByte(n.NameRaw[:], 0)
	if end < 0 {
		return geometry.ErrCGFBinding
	}
	out := struct {
		Schema            int               `json:"schema_version"`
		Profile           string            `json:"profile"`
		InputSHA          string            `json:"input_sha256"`
		InputBytes        int               `json:"input_bytes"`
		CGFIndexBytes     int               `json:"cgf_index_bytes"`
		UniqueStreamBytes int               `json:"unique_stream_view_bytes"`
		BufferOwnership   string            `json:"buffer_ownership"`
		NodeChunk         geometry.CGFChunk `json:"node_chunk"`
		MeshChunk         geometry.CGFChunk `json:"mesh_chunk"`
		MaterialChunk     geometry.CGFChunk `json:"direct_material_chunk_raw"`
		NameRaw           string            `json:"node_name64_raw_hex"`
		NameCString       string            `json:"node_name_cstring_hex"`
		NameDisplay       string            `json:"node_name_display_utf8_replacement"`
		MeshID            int32             `json:"archived_mesh_id"`
		ParentID          int32             `json:"archived_parent_id"`
		MaterialID        int32             `json:"archived_material_id"`
		Matrix            [12]uint32        `json:"local_matrix34_bits"`
		Slots             []slotReport      `json:"physics_slots"`
		RuntimePath       bool              `json:"native_runtime_path_selected"`
		MaterialSurfaces  bool              `json:"material_surfaces_resolved"`
		Collider          bool              `json:"collider_constructed"`
		Queries           bool              `json:"collision_queries_enabled"`
	}{Schema: 1, Profile: "single-node823-mesh800-identity-compiled-streams", InputSHA: c.InputSHA256(), InputBytes: c.InputBytes(), CGFIndexBytes: c.IndexBytes(), UniqueStreamBytes: b.UniqueStreamBytes(), BufferOwnership: "shared immutable complete CGF buffer; private physical subspans", NodeChunk: n.NodeChunk, MeshChunk: n.MeshChunk, MaterialChunk: n.MaterialChunk, NameRaw: hex.EncodeToString(n.NameRaw[:]), NameCString: hex.EncodeToString(n.NameRaw[:end]), NameDisplay: n.Name(), MeshID: n.ArchivedMeshID, ParentID: n.ArchivedParentID, MaterialID: n.ArchivedMaterialID, Matrix: n.LocalMatrix34Bits, Slots: make([]slotReport, 0, 4)}
	for i := 0; i < 4; i++ {
		s, e := b.Slot(i)
		if e != nil {
			return e
		}
		r := slotReport{Slot: s.Slot, RegistrationType: s.RegistrationType, ArchivedID: s.ArchivedChunkID, Present: s.Present}
		if s.Present {
			p, present, e := b.Physical(i)
			if e != nil || !present {
				return geometry.ErrCGFBinding
			}
			kind := uint32(p.Kind())
			r.Source = &s.SourceChunk
			r.Stream = &s.Stream
			r.Header40Hex = hex.EncodeToString(s.Header40Raw[:])
			r.SHA = p.InputSHA256()
			r.Kind = &kind
		}
		out.Slots = append(out.Slots, r)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
