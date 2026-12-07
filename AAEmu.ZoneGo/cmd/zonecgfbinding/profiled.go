package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func runProfiledBinding(path, sha, key string) error {
	if key == "" {
		return fmt.Errorf("explicit profile requires --primary-key")
	}
	p, e := geometry.LoadCGFProfiledBinding(path, sha, key)
	if e != nil {
		return e
	}
	out := struct {
		Schema               int                             `json:"schema_version"`
		Profile              string                          `json:"profile"`
		PrimaryKey           string                          `json:"primary_key"`
		SHA                  string                          `json:"input_sha256"`
		Bytes                int                             `json:"input_bytes"`
		Header               geometry.CGFHeader              `json:"source_cgf_header"`
		Node                 geometry.CGFNodeBinding         `json:"node"`
		Slots                [4]geometry.CGFPhysicsSlot      `json:"slots"`
		Evidence             *geometry.CGFNoGeometryEvidence `json:"no_geometry_evidence,omitempty"`
		Subsets              []geometry.CGFNoGeometrySubset  `json:"no_geometry_subsets,omitempty"`
		RuntimePreconditions bool                            `json:"runtime_preconditions_observed"`
		Collider             bool                            `json:"collider_constructed"`
		Queries              bool                            `json:"collision_queries_enabled"`
	}{Schema: 2, Profile: p.Profile().String(), PrimaryKey: key, SHA: p.Container().InputSHA256(), Bytes: p.Container().InputBytes(), Header: p.Container().Header(), Node: p.Node()}
	for i := 0; i < 4; i++ {
		out.Slots[i], e = p.Slot(i)
		if e != nil {
			return e
		}
	}
	if ev, ok := p.NoGeometryEvidence(); ok {
		out.Evidence = &ev
		for i := 0; i < int(ev.SubsetCount); i++ {
			s, e := p.NoGeometrySubset(i)
			if e != nil {
				return e
			}
			out.Subsets = append(out.Subsets, s)
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
