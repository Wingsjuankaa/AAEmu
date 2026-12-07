package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type profiledModelReport struct {
	modelReport
	ModelProfile  string                               `json:"model_profile"`
	Evidence      *geometry.CGFNoGeometryEvidence      `json:"no_geometry_evidence,omitempty"`
	Subsets       []geometry.CGFNoGeometrySubset       `json:"no_geometry_subsets,omitempty"`
	EvidenceBytes int                                  `json:"no_geometry_evidence_bytes,omitempty"`
	Payloads      []geometry.NoGeometryEvidencePayload `json:"no_geometry_payloads,omitempty"`
}

func runProfiledPack(manifestPath, out, packPath, expected string) error {
	var c *geometry.ProfiledPhysicalCatalog
	var e error
	mode := "compile"
	if packPath != "" {
		mode = "pack-load"
		if manifestPath != "" || out != "" || expected == "" {
			return fmt.Errorf("V2 loader requires --pack --sha256 and explicit profile")
		}
		c, e = geometry.LoadProfiledPhysicalCatalog(packPath, expected)
	} else {
		if manifestPath == "" || out == "" || expected != "" {
			return fmt.Errorf("V2 compiler requires --manifest --out and explicit profile")
		}
		m, err := readManifest(manifestPath)
		if err != nil {
			return err
		}
		c, e = geometry.CompileProfiledPhysicalCatalog(m.Sources)
	}
	if e != nil {
		return e
	}
	report := struct {
		Schema               int                   `json:"schema_version"`
		Profile              string                `json:"profile"`
		Mode                 string                `json:"mode"`
		PackSHA              string                `json:"pack_sha256"`
		PackBytes            int                   `json:"pack_bytes"`
		EmbeddedV1SHA        string                `json:"embedded_v1_sha256"`
		GeometryModels       int                   `json:"models_with_geometry"`
		NoGeometryModels     int                   `json:"models_no_geometry_initial_simple"`
		Streams              int                   `json:"unique_streams"`
		IndexBytes           int                   `json:"descriptor_and_chunk_index_bytes"`
		Models               []profiledModelReport `json:"models"`
		Queries              bool                  `json:"collision_queries_enabled"`
		Readiness            bool                  `json:"native_runtime_readiness_accepted"`
		RuntimePreconditions bool                  `json:"no_geometry_runtime_preconditions_observed"`
		ZoneMemory           bool                  `json:"functional_zone_memory_saving_measured"`
	}{Schema: 2, Profile: "archived-physical-catalog-v2-with-explicit-initial-simple-absence", Mode: mode, PackSHA: c.InputSHA256(), PackBytes: c.InputBytes(), EmbeddedV1SHA: c.EmbeddedV1SHA256(), GeometryModels: c.GeometryModelCount(), NoGeometryModels: c.NoGeometryModelCount(), Streams: c.StreamCount(), IndexBytes: c.IndexBytes(), Models: make([]profiledModelReport, 0, c.ModelCount())}
	for i := 0; i < c.ModelCount(); i++ {
		m, _ := c.Model(i)
		s, e := m.Source()
		if e != nil {
			return e
		}
		r, e := project(m)
		if e != nil {
			return e
		}
		r.Key = s.Key
		r.SourceSHA = fmt.Sprintf("%x", s.SHA256)
		r.SourceBytes = int(s.Bytes)
		r.SourceHeader = s.Header
		for slot := 0; slot < 4; slot++ {
			span, ok, e := m.StorageSpan(slot)
			if e != nil {
				return e
			}
			if ok {
				r.Slots[slot].Storage = &span
			}
		}
		pr := profiledModelReport{modelReport: r, ModelProfile: m.Profile().String()}
		if ev, ok := m.NoGeometryEvidence(); ok {
			pr.Evidence = &ev
			pr.EvidenceBytes = m.EvidenceBytes()
			for j := 0; j < int(ev.SubsetCount); j++ {
				s, e := m.NoGeometrySubset(j)
				if e != nil {
					return e
				}
				pr.Subsets = append(pr.Subsets, s)
			}
			for j := 0; j < m.EvidencePayloadCount(); j++ {
				p, e := m.EvidencePayload(j)
				if e != nil {
					return e
				}
				pr.Payloads = append(pr.Payloads, p)
			}
		}
		report.Models = append(report.Models, pr)
	}
	if mode == "compile" {
		f, e := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, we := c.WriteTo(f)
		ce := f.Close()
		if we != nil || ce != nil {
			_ = os.Remove(out)
			if we != nil {
				return we
			}
			return ce
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
