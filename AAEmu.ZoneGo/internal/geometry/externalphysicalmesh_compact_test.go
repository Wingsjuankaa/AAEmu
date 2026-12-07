package geometry

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestExternalPhysicalMeshCompactOwnedRoundTrip(t *testing.T) {
	for _, compact := range []bool{false, true} {
		original := externalRayFixture(t, compact)
		// Simulate a capacity-clipped payload within a larger shared catalog.
		backing := make([]byte, len(original.data)+31)
		copy(backing[17:], original.data)
		payload := backing[17 : 17+len(original.data) : 17+len(original.data)]
		loaded, err := parseExternalPhysicalMeshCompactOwned(payload, original.Provenance())
		if err != nil || &loaded.data[0] != &backing[17] || cap(loaded.data) != len(loaded.data) {
			t.Fatal("payload copied or invalid", err)
		}
		if loaded.Layout() != original.Layout() || loaded.VertexView() != original.VertexView() || loaded.Counts() != original.Counts() || loaded.Provenance() != original.Provenance() {
			t.Fatal("descriptor mismatch")
		}
		for row := 0; row < int(original.Counts().Triangles); row++ {
			a, _ := original.Triangle(row)
			b, _ := loaded.Triangle(row)
			if a != b {
				t.Fatal(row, a, b)
			}
			for _, id := range a {
				v, _ := original.VertexBits(int(id))
				w, _ := loaded.VertexBits(int(id))
				if v != w {
					t.Fatal("effective view differs")
				}
			}
		}
		path := filepath.Join(t.TempDir(), "external.pack")
		if err := os.WriteFile(path, original.data, 0600); err != nil {
			t.Fatal(err)
		}
		owned, err := LoadExternalPhysicalMeshCompact(path, original.CompactSHA256(), original.Provenance())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte{0}, 0600); err != nil {
			t.Fatal(err)
		}
		if owned.CompactSHA256() != original.CompactSHA256() {
			t.Fatal("public loader did not own input")
		}
		if _, err := LoadExternalPhysicalMeshCompact(path, original.CompactSHA256(), original.Provenance()); err == nil {
			t.Fatal("wrong SHA accepted")
		}
	}
}

func TestExternalPhysicalMeshCompactCorruptions(t *testing.T) {
	m := externalRayFixture(t, true)
	for _, mutate := range []func([]byte){
		func(b []byte) { b[0] ^= 1 }, func(b []byte) { catalogPut(b, 8, 2) }, func(b []byte) { catalogPut(b, 12, 0) },
		func(b []byte) { catalogPut(b, 16, 1) }, func(b []byte) { catalogPut(b, 20, 0) }, func(b []byte) { catalogPut(b, 24, 0xffffffff) },
		func(b []byte) { catalogPut(b, 28, 4) }, func(b []byte) { catalogPut(b, int(m.layout.ExternalVertices.Offset), 0x7fc12345) },
		func(b []byte) { b[m.layout.ExternalIndices.Offset] = 255; b[m.layout.ExternalIndices.Offset+1] = 255 },
		func(b []byte) { b[m.layout.ExternalMaterials.Offset] = 128 }, func(b []byte) { b[m.layout.NativeBlob.Offset+4] ^= 1 },
	} {
		b := append([]byte(nil), m.data...)
		mutate(b)
		if _, err := parseExternalPhysicalMeshCompactOwned(b, m.Provenance()); !errors.Is(err, ErrExternalPhysicalMesh) {
			t.Fatal("corrupt compact accepted", err)
		}
	}
	for _, mutate := range []func(*ExternalPhysicalMeshProvenance){
		func(p *ExternalPhysicalMeshProvenance) { p.SourceCGFSHA256 = [32]byte{} }, func(p *ExternalPhysicalMeshProvenance) { p.SourceCGFBytes = 0 },
		func(p *ExternalPhysicalMeshProvenance) { p.SourceHeader.TableOffset = 0 },
		func(p *ExternalPhysicalMeshProvenance) { p.SourceHeader.TableOffset = 0xffffffff },
		func(p *ExternalPhysicalMeshProvenance) { p.Slot.Present = false }, func(p *ExternalPhysicalMeshProvenance) { p.Slot.Header40Raw[8] ^= 1 },
		func(p *ExternalPhysicalMeshProvenance) { p.ChunkSHA256[1][0] ^= 1 }, func(p *ExternalPhysicalMeshProvenance) { p.Chunks[2].ID = p.Chunks[3].ID },
	} {
		p := m.Provenance()
		mutate(&p)
		if _, err := parseExternalPhysicalMeshCompactOwned(m.data, p); !errors.Is(err, ErrExternalPhysicalMesh) {
			t.Fatal("source corruption accepted", err)
		}
	}
	for end := 0; end < len(m.data); end++ {
		if _, err := parseExternalPhysicalMeshCompactOwned(m.data[:end], m.Provenance()); err == nil {
			t.Fatal("truncated compact", end)
		}
	}
	if _, err := parseExternalPhysicalMeshCompactOwned(append(append([]byte(nil), m.data...), 0), m.Provenance()); err == nil {
		t.Fatal("trailing byte")
	}
}

// The producer in the focused proof writes the accepted compact payload and
// provenance. This separate consumer receives no CGF mount.
func TestExternalPhysicalMeshCompactShieldWithoutCGF(t *testing.T) {
	path, metadata := os.Getenv("ZONEGO_EXTERNAL_COMPACT"), os.Getenv("ZONEGO_EXTERNAL_COMPACT_PROVENANCE")
	if path == "" || metadata == "" {
		t.Skip("explicit compact payload and declared provenance")
	}
	raw, err := os.ReadFile(metadata)
	if err != nil {
		t.Fatal(err)
	}
	var p ExternalPhysicalMeshProvenance
	if err = json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	m, err := LoadExternalPhysicalMeshCompact(path, os.Getenv("ZONEGO_EXTERNAL_COMPACT_SHA"), p)
	if err != nil {
		t.Fatal(err)
	}
	if m.InputBytes() != 5630 || m.Counts().Triangles != 74 || m.VertexView().Compacted {
		t.Fatal(m.Counts(), m.VertexView())
	}
	// These files are the complete consumer input. Validate every triangle and
	// geometry query through the same corpus used by the importer integration.
	if _, err := os.Stat("/shield.cgf"); !os.IsNotExist(err) {
		t.Fatal("CGF unexpectedly available", err)
	}
	before := m.CompactSHA256()
	for row := 0; row < 74; row++ {
		ids, e := m.Triangle(row)
		if e != nil {
			t.Fatal(e)
		}
		for _, id := range ids {
			if _, e = m.Vertex(int(id)); e != nil {
				t.Fatal(e)
			}
		}
	}
	if m.CompactSHA256() != before {
		t.Fatal("consumer changed payload")
	}
	var corpus struct {
		Cases []struct {
			Frame    [13]uint32 `json:"frame_words"`
			Ray      [6]uint32  `json:"world_ray_words"`
			Count    int        `json:"candidate_count"`
			Contacts []struct {
				Face   int        `json:"triangle"`
				Leaf   [10]uint32 `json:"leaf_output_words"`
				Point  [3]uint32  `json:"world_point_words"`
				Normal [3]uint32  `json:"world_normal_words"`
			} `json:"expected_candidates"`
		} `json:"cases"`
	}
	if err = json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_EXTERNAL_MESH_RAY_VECTORS"), &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Cases) != 9 {
		t.Fatal("consumer corpus count")
	}
	count := 0
	for _, q := range corpus.Cases {
		f := math.Float32frombits
		frame := PhysicalFrameIEEE{Position: Vec3{f(q.Frame[0]), f(q.Frame[1]), f(q.Frame[2])}, Scale: f(q.Frame[12])}
		for i := range frame.Basis {
			frame.Basis[i] = f(q.Frame[i+3])
		}
		ray := PhysicalRayIEEE{Origin: Vec3{f(q.Ray[0]), f(q.Ray[1]), f(q.Ray[2])}, Delta: Vec3{f(q.Ray[3]), f(q.Ray[4]), f(q.Ray[5])}}
		at := 0
		progress, e := ScanFramedExternalMeshRayIEEELab(m, frame, FramedMeshRayIEEEQuery{Ray: ray, TriangleBudget: 74}, func(c FramedMeshRayIEEEContact) bool {
			if at >= len(q.Contacts) {
				t.Fatal("extra compact consumer contact")
			}
			want := q.Contacts[at]
			at++
			point := [3]uint32{math.Float32bits(c.World.Point.X), math.Float32bits(c.World.Point.Y), math.Float32bits(c.World.Point.Z)}
			normal := [3]uint32{math.Float32bits(c.World.Normal.X), math.Float32bits(c.World.Normal.Y), math.Float32bits(c.World.Normal.Z)}
			if c.Local.Triangle != want.Face || c.Local.Leaf.RawOutputWords() != want.Leaf || point != want.Point || normal != want.Normal {
				t.Fatal("compact consumer query differs")
			}
			return true
		})
		if e != nil || !progress.Mesh.Complete || progress.Mesh.TrianglesProcessed != 74 || at != q.Count {
			t.Fatal(progress, e)
		}
		count += at
	}
	if count != 12 {
		t.Fatal("consumer candidate count", count)
	}
}

func TestExternalPhysicalMeshCompactProduceShield(t *testing.T) {
	input, out := os.Getenv("ZONEGO_EXTERNAL_SHIELD"), os.Getenv("ZONEGO_EXTERNAL_COMPACT_OUT")
	if input == "" || out == "" {
		t.Skip("explicit offline producer inputs")
	}
	c, err := LoadCGF(input, "394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ImportCGFExternalPhysicalMesh(c, 15, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(out, "external.pack"), m.data, 0600); err != nil {
		t.Fatal(err)
	}
	metadata, err := json.MarshalIndent(m.Provenance(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(out, "provenance.json"), append(metadata, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("compact SHA", m.CompactSHA256())
}

func TestCompiledMetadataProofConsumerWithoutCGF(t *testing.T) {
	base := os.Getenv("ZONEGO_COMPACT_METADATA_DIR")
	if base == "" {
		t.Skip("explicit compact metadata consumer files")
	}
	var rows []struct {
		Key                     string
		Accepted                bool
		SourceBytes, ProofBytes int
		Evidence                CGFCompiledSimpleNodeEvidence
	}
	if err := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_COMPACT_METADATA_OBSERVATIONS"), &rows); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/original"); !os.IsNotExist(err) {
		t.Fatal("original CGF directory available", err)
	}
	count, total, source := 0, 0, 0
	for _, row := range rows {
		if !row.Accepted {
			continue
		}
		b, err := os.ReadFile(filepath.Join(base, filepath.Base(row.Key)+".cmp"))
		if err != nil {
			t.Fatal(err)
		}
		p, err := parseCompiledModelMetadataProofOwned(b)
		if err != nil {
			t.Fatal(err)
		}
		evidence, err := p.Evidence()
		if err != nil || evidence != row.Evidence || p.ProofBytes() != row.ProofBytes || p.InputBytes() != row.SourceBytes {
			t.Fatal("runtime metadata differs", row.Key, err)
		}
		total += p.ProofBytes()
		source += p.InputBytes()
		count++
	}
	if count != 3 || total != 8694 || source != 72644 {
		t.Fatal(count, total, source)
	}
}

func FuzzExternalPhysicalMeshCompact(f *testing.F) {
	m := externalRayFixture(f, true)
	f.Add(bytes.Clone(m.data))
	p := m.Provenance()
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1024*1024 {
			return
		}
		m, err := parseExternalPhysicalMeshCompactOwned(b, p)
		if err != nil {
			return
		}
		for row := 0; row < int(m.Counts().Triangles); row++ {
			ids, err := m.Triangle(row)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range ids {
				if _, err = m.Vertex(int(id)); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
}
