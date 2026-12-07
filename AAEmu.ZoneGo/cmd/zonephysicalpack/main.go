// zonephysicalpack compiles or inspects an offline physical-only model catalog.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type manifest struct {
	Schema  int                              `json:"schema_version"`
	Sources []geometry.PhysicalCatalogSource `json:"sources"`
}
type slotReport struct {
	Info     geometry.CGFPhysicsSlot      `json:"source_slot"`
	Storage  *geometry.PhysicalSpan       `json:"pack_storage_span,omitempty"`
	SHA      string                       `json:"physical_sha256,omitempty"`
	Bytes    int                          `json:"physical_bytes,omitempty"`
	Kind     *geometry.PhysicalKind       `json:"physical_kind,omitempty"`
	Layout   *geometry.PhysicalBlobLayout `json:"physical_layout,omitempty"`
	Metadata *[64]byte                    `json:"physical_metadata,omitempty"`
	Header   *geometry.PhysicalMeshHeader `json:"physical_mesh_header,omitempty"`
}
type modelReport struct {
	Key          string                  `json:"key"`
	SourceSHA    string                  `json:"source_cgf_sha256"`
	SourceBytes  int                     `json:"source_cgf_bytes"`
	SourceHeader geometry.CGFHeader      `json:"source_cgf_header"`
	Node         geometry.CGFNodeBinding `json:"node"`
	Slots        [4]slotReport           `json:"slots"`
}
type memoryReport struct {
	Repeat         int    `json:"retained_cohorts"`
	HeapBefore     uint64 `json:"heap_alloc_before"`
	HeapAfter      uint64 `json:"heap_alloc_after"`
	DeltaHeap      int64  `json:"delta_heap_signed"`
	ObjectsBefore  uint64 `json:"heap_objects_before"`
	ObjectsAfter   uint64 `json:"heap_objects_after"`
	TotalAllocated uint64 `json:"total_allocated_during_load"`
	Allocations    uint64 `json:"allocations_during_load"`
	GoVersion      string `json:"go_version"`
	GOOS           string `json:"goos"`
	GOARCH         string `json:"goarch"`
	Scope          string `json:"scope"`
}
type report struct {
	Schema           int           `json:"schema_version"`
	Profile          string        `json:"profile"`
	Mode             string        `json:"mode"`
	PackSHA          string        `json:"pack_sha256,omitempty"`
	PackBytes        int           `json:"pack_bytes,omitempty"`
	Streams          int           `json:"unique_streams,omitempty"`
	IndexBytes       int           `json:"stream_descriptor_bytes,omitempty"`
	Models           []modelReport `json:"models"`
	Memory           *memoryReport `json:"memory,omitempty"`
	CollisionQueries bool          `json:"collision_queries_enabled"`
	ZoneMemory       bool          `json:"functional_zone_memory_saving_measured"`
}

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func readManifest(path string) (manifest, error) {
	var m manifest
	f, e := os.Open(path)
	if e != nil {
		return m, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return m, e
	}
	if info.Size() < 0 || info.Size() > 4*1024*1024 {
		return m, fmt.Errorf("manifest byte budget")
	}
	d := json.NewDecoder(io.LimitReader(f, 4*1024*1024+1))
	d.DisallowUnknownFields()
	if e = d.Decode(&m); e != nil {
		return m, e
	}
	var tail any
	if e = d.Decode(&tail); e != io.EOF {
		return m, fmt.Errorf("manifest requires exact JSON EOF")
	}
	if m.Schema != 1 || len(m.Sources) == 0 || len(m.Sources) > geometry.MaxPhysicalCatalogModels {
		return m, fmt.Errorf("manifest schema/model budget")
	}
	return m, nil
}
func run() error {
	profiled := flag.Bool("allow-no-geometry-initial-simple", false, "explicit V2 catalog profile; absence is not a collider or live NoCollision")
	manifestPath := flag.String("manifest", "", "version1 source manifest: key/path/sha256")
	out := flag.String("out", "", "new pack output; must not exist")
	packPath := flag.String("pack", "", "verified existing pack input")
	expected := flag.String("sha256", "", "required pack SHA-256 for loading")
	measure := flag.Bool("measure", false, "measure retained pack Go heap; JSON follows snapshot")
	baseline := flag.Bool("measure-cgf", false, "measure equivalent retained CGF bindings from manifest")
	repeat := flag.Int("repeat", 1, "retained independent cohorts (1..16), never Zones")
	flag.Parse()
	if flag.NArg() != 0 || *repeat < 1 || *repeat > 16 {
		return fmt.Errorf("invalid arguments/repeat")
	}
	if *profiled {
		if *measure || *baseline || *repeat != 1 {
			return fmt.Errorf("V2 profile excludes V1 heap measurement modes")
		}
		return runProfiledPack(*manifestPath, *out, *packPath, *expected)
	}
	mode := "compile"
	if *baseline {
		mode = "cgf-baseline"
		if *manifestPath == "" || *packPath != "" || *out != "" || *expected != "" || *measure {
			return fmt.Errorf("baseline requires only --manifest --measure-cgf [--repeat]")
		}
	}
	if *packPath != "" {
		mode = "pack-load"
		if *manifestPath != "" || *out != "" || *expected == "" || *baseline {
			return fmt.Errorf("loader requires --pack --sha256 [--measure --repeat]")
		}
	}
	if mode == "compile" && (*manifestPath == "" || *out == "" || *expected != "" || *measure || *repeat != 1) {
		return fmt.Errorf("compiler requires --manifest --out")
	}
	if mode == "pack-load" && !*measure && *repeat != 1 {
		return fmt.Errorf("repeat requires --measure")
	}
	var inputs manifest
	var e error
	if *manifestPath != "" {
		inputs, e = readManifest(*manifestPath)
		if e != nil {
			return e
		}
	}
	// Input manifest/stat costs are excluded from heap deltas in both modes.
	// Bound retained input cohorts before starting the measurement.
	if *measure || *baseline {
		var size int64
		if *baseline {
			for _, s := range inputs.Sources {
				v, e := os.Stat(s.Path)
				if e != nil {
					return e
				}
				if v.Size() < 0 || v.Size() > geometry.MaxCGFBytes {
					return fmt.Errorf("CGF measurement source budget")
				}
				size += v.Size()
			}
		} else {
			v, e := os.Stat(*packPath)
			if e != nil {
				return e
			}
			size = v.Size()
		}
		if size < 0 || size*int64(*repeat) > 256*1024*1024 {
			return fmt.Errorf("retained measurement input budget256MiB")
		}
	}
	var before, after runtime.MemStats
	if *measure || *baseline {
		runtime.GC()
		runtime.ReadMemStats(&before)
	}
	var catalogs []*geometry.PhysicalCatalog
	var bindings []*geometry.CGFBinding
	var retainedBytes int64
	if mode == "compile" {
		c, e := geometry.CompilePhysicalCatalog(inputs.Sources)
		if e != nil {
			return e
		}
		catalogs = append(catalogs, c)
	} else {
		for i := 0; i < *repeat; i++ {
			if *baseline {
				for _, src := range inputs.Sources {
					b, e := geometry.LoadCGFBinding(src.Path, src.SHA256)
					if e != nil {
						return e
					}
					retainedBytes += int64(b.Container().InputBytes())
					if retainedBytes > 256*1024*1024 {
						return fmt.Errorf("retained verified CGF byte budget256MiB")
					}
					bindings = append(bindings, b)
				}
			} else {
				c, e := geometry.LoadPhysicalCatalog(*packPath, *expected)
				if e != nil {
					return e
				}
				retainedBytes += int64(c.InputBytes())
				if retainedBytes > 256*1024*1024 {
					return fmt.Errorf("retained verified pack byte budget256MiB")
				}
				catalogs = append(catalogs, c)
			}
		}
	}
	if *measure || *baseline {
		runtime.GC()
		runtime.ReadMemStats(&after)
	}
	// Projection/string/hash allocations occur only after the retained snapshot.
	r := report{Schema: 1, Profile: "archived-Node-Slot-Physical-v1", Mode: mode}
	if *measure || *baseline {
		r.Memory = &memoryReport{Repeat: *repeat, HeapBefore: before.HeapAlloc, HeapAfter: after.HeapAlloc, DeltaHeap: int64(after.HeapAlloc) - int64(before.HeapAlloc), ObjectsBefore: before.HeapObjects, ObjectsAfter: after.HeapObjects, TotalAllocated: after.TotalAlloc - before.TotalAlloc, Allocations: after.Mallocs - before.Mallocs, GoVersion: runtime.Version(), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Scope: "retained input cohort Go heap; manifest/stat costs excluded; projection after snapshot; no RSS, runtime colliders, or functional Zone"}
	}
	if *baseline {
		for i, src := range inputs.Sources {
			b := bindings[i]
			mr, e := project(b)
			if e != nil {
				return e
			}
			mr.Key = src.Key
			mr.SourceSHA = b.Container().InputSHA256()
			mr.SourceBytes = b.Container().InputBytes()
			mr.SourceHeader = b.Container().Header()
			r.Models = append(r.Models, mr)
		}
	} else {
		c := catalogs[0]
		r.PackSHA = c.InputSHA256()
		r.PackBytes = c.InputBytes()
		r.Streams = c.StreamCount()
		r.IndexBytes = c.IndexBytes()
		for i := 0; i < c.ModelCount(); i++ {
			m, e := c.Model(i)
			if e != nil {
				return e
			}
			src, e := m.Source()
			if e != nil {
				return e
			}
			mr, e := project(m)
			if e != nil {
				return e
			}
			mr.Key = src.Key
			mr.SourceSHA = fmt.Sprintf("%x", src.SHA256)
			mr.SourceBytes = int(src.Bytes)
			mr.SourceHeader = src.Header
			for slot := 0; slot < 4; slot++ {
				span, ok, e := m.StorageSpan(slot)
				if e != nil {
					return e
				}
				if ok {
					mr.Slots[slot].Storage = &span
				}
			}
			r.Models = append(r.Models, mr)
		}
		if mode == "compile" {
			f, e := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				return e
			}
			_, writeErr := c.WriteTo(f)
			closeErr := f.Close()
			if writeErr != nil {
				_ = os.Remove(*out)
				return writeErr
			}
			if closeErr != nil {
				_ = os.Remove(*out)
				return closeErr
			}
		}
	}
	runtime.KeepAlive(catalogs)
	runtime.KeepAlive(bindings)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}
func project(m geometry.ArchivedPhysicalModel) (modelReport, error) {
	r := modelReport{Node: m.Node()}
	for slot := 0; slot < 4; slot++ {
		s, e := m.Slot(slot)
		if e != nil {
			return r, e
		}
		sr := slotReport{Info: s}
		p, ok, e := m.Physical(slot)
		if e != nil {
			return r, e
		}
		if ok {
			k, l, meta := p.Kind(), p.Layout(), p.Metadata64()
			sr.Kind = &k
			sr.Layout = &l
			sr.Metadata = &meta
			sr.SHA = p.InputSHA256()
			sr.Bytes = p.InputBytes()
			if k == geometry.PhysicalTriMesh {
				h, e := p.MeshHeader()
				if e != nil {
					return r, e
				}
				sr.Header = &h
			}
		}
		r.Slots[slot] = sr
	}
	return r, nil
}
