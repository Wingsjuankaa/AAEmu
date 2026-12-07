package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func compiledSimpleNoGeometryEntries(flags uint32, props string) []cgfbTestEntry {
	entries := noGeometryTestEntries()
	// One direct material permits the bit0 CommonMaterial replacement to be
	// proven identical without inventing a default material or selector.
	entries = append(entries[:3], entries[4:]...)
	cgfbTestPut(entries[2].data, 0x98, 0xffffffff)
	cgfbTestPut(entries[2].data, 0x9c, 0)
	for i := 0xa0; i < len(entries[2].data); i++ {
		entries[2].data[i] = 0
	}
	for i := range entries {
		if entries[i].kind == 0xcccc0016 {
			// A valid archived DataStream prefix for the metadata-only source reader.
			clear(entries[i].data[16:40])
			cgfbTestPut(entries[i].data, 24, 1)
			cgfbTestPut(entries[i].data, 28, 12)
		}
	}
	for i := range entries {
		if entries[i].kind == 0xcccc0015 {
			cgfbTestPut(entries[i].data, 16, flags)
		}
	}
	n := append([]byte(nil), entries[0].data...)
	cgfbTestPut(n, 0x94, 0xc04fab6f)
	cgfbTestPut(n, 0x64, 0x3f999999)
	cgfbTestPut(n, 0x78, 0x3f999999)
	cgfbTestPut(n, 0x8c, 0x3f999999)
	cgfbTestPut(n, 0xd8, uint32(len(props)))
	n = append(n, []byte(props)...)
	entries[0].data = n
	return entries
}
func compiledSimpleNoGeometryValidate(t testing.TB, raw []byte, key string) (*CGF, noGeometryValidation) {
	t.Helper()
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	v, e := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, key)
	if e != nil {
		t.Fatal(e)
	}
	return c, v
}
func TestCompiledSimpleNoGeometryOriginalAndMetadata(t *testing.T) {
	base := os.Getenv("ZONEGO_COMPILED_SIMPLE_NOGEOM_CGF_ROOT")
	if base == "" {
		t.Skip("original selected CGFs supplied by focused proof")
	}
	cases := []struct {
		key, sha string
		accept   bool
	}{
		{"game/objects/effects/test_magma.cgf", "86276b490f1ca857aba3309d3d12a8162d62eda87ce7121bfd97a5b39a388401", true},
		{"game/objects/env/02_harihara/04_su/su_light_a.cgf", "87ea88e2754cd722dfdf5f2e24694b376c7ecd923a49eed1a52eec3a3890e080", false},
		{"game/objects/item/shield/shield_31_1/shield_31_1.cgf", "394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47", false},
		{"game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf", "", false},
	}
	// Use the immutable original inspector vectors to obtain the illuminator SHA;
	// no assumptions about its geometry are used to obtain expected acceptance.
	vecPath := os.Getenv("ZONEGO_SIMPLE_NODE_VECTORS")
	if vecPath == "" {
		t.Fatal("missing inspector vectors")
	}
	b, e := os.ReadFile(vecPath)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != os.Getenv("ZONEGO_SIMPLE_NODE_VECTORS_SHA") {
		t.Fatal("vector SHA")
	}
	var corpus struct {
		Cases []struct{ Key, SHA256 string }
	}
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	for i := range cases {
		for _, v := range corpus.Cases {
			if cases[i].key == v.Key {
				cases[i].sha = v.SHA256
			}
		}
	}
	for _, tc := range cases {
		c, e := LoadCGF(filepath.Join(base, "extracted", filepath.FromSlash(tc.key)), tc.sha)
		if e != nil {
			t.Fatal(e)
		}
		before := sha256.Sum256(c.data)
		got, e := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, tc.key)
		if tc.accept {
			if e != nil {
				t.Fatal(e)
			}
			if got.node.LocalMatrix34Bits[7] != 0xc04fab6f || got.evidence.ExportFlagsRaw != 5 || got.evidence.SubsetCount != 1 || got.evidence.MaterialRecordVisits != 1 || got.evidence.MeshVertices != 121 || got.evidence.MeshIndices != 600 {
				t.Fatal("magma evidence", got)
			}
			if _, e := validateNoGeometrySource(c, tc.key); e == nil {
				t.Fatal("V2 accepted nonidentity/bit0 magma")
			}
			p, e := compileCompiledModelMetadataProof(c)
			if e != nil {
				t.Fatal(e)
			}
			want, e := validateCompiledSimpleNoGeometrySource(p, p.SourceSHA256(), tc.key)
			if e != nil || want != got {
				t.Fatal("metadata-only source differs", e)
			}
		} else if e == nil {
			t.Fatal("unsupported NoGeometry accepted", tc.key)
		}
		if sha256.Sum256(c.data) != before {
			t.Fatal("original modified")
		}
	}
}
func TestCompiledSimpleNoGeometryRawNodeAndMaskSeparation(t *testing.T) {
	for _, version := range []uint32{0x744, 0x745} {
		for _, flags := range []uint32{0, 1, 4, 5} {
			for _, props := range []string{"", "LastPose = undefined\r\n"} {
				entries := compiledSimpleNoGeometryEntries(flags, props)
				raw := cgfbTestBuild(entries)
				if version == 0x744 {
					raw = noGeometryTest744(entries)
				}
				c, got := compiledSimpleNoGeometryValidate(t, raw, "generic/ordinary.cgf")
				inspected, e := InspectCGFCompiledSimpleNode(c)
				if e != nil || inspected.NativeEligibility != PhysicalNativeEligibilityUnknown {
					t.Fatal(e)
				}
				if got.node.LocalMatrix34Bits != inspected.MatrixRaw34Bits || got.node.NameRaw != inspected.NameRaw || got.evidence.ExportFlagsRaw != flags {
					t.Fatal("raw Node projected/flags changed")
				}
				if _, e := validateNoGeometrySource(c, "generic/ordinary.cgf"); e == nil {
					t.Fatal("V2 identity/properties invariant changed")
				}
				p, e := compileCompiledModelMetadataProof(c)
				if e != nil {
					t.Fatal(e)
				}
				fromProof, e := validateCompiledSimpleNoGeometrySource(p, p.SourceSHA256(), "generic/ordinary.cgf")
				if e != nil || fromProof != got {
					t.Fatal("compact metadata", e)
				}
			}
		}
	}
	// Existing V2 accepts its identity fixture with mask4; adding bit0 must not
	// alter its behavior even when the new one-material profile can accept it.
	entries := compiledSimpleNoGeometryEntries(4, "")
	for i, o := range [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c} {
		cgfbTestPut(entries[0].data, o, [12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}[i])
	}
	raw := cgfbTestBuild(entries)
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := validateNoGeometrySource(c, "generic.cgf"); e != nil {
		t.Fatal(e)
	}
	for i := range entries {
		if entries[i].kind == 0xcccc0015 {
			cgfbTestPut(entries[i].data, 16, 5)
		}
	}
	c, e = parseCGFOwned(cgfbTestBuild(entries))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := validateNoGeometrySource(c, "generic.cgf"); e == nil {
		t.Fatal("V2 mask4 relaxed")
	}
	if _, e := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, "generic.cgf"); e != nil {
		t.Fatal(e)
	}
}
func TestCompiledSimpleNoGeometryNegativeKernelGates(t *testing.T) {
	if _, e := validateCompiledSimpleNoGeometrySource(nil, [32]byte{}, "generic.cgf"); e == nil {
		t.Fatal("nil")
	}
	tests := []struct {
		name   string
		mutate func([]cgfbTestEntry) []cgfbTestEntry
	}{
		{"negative slot", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[1].data, 0x6c, 0xffffffff); return a }},
		{"positive dangling slot", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[1].data, 0x6c, 99); return a }},
		{"unreferenced physical prefix", func(a []cgfbTestEntry) []cgfbTestEntry {
			return append(a, cgfbTestEntry{77, 0xcccc0018, 0x800, make([]byte, 40)})
		}},
		{"selects geometry", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[2].data, 0x98, 0x1000); return a }},
		{"selects physical auxiliary", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[2].data, 0x98, 0x1100); return a }},
		{"missing material child", func(a []cgfbTestEntry) []cgfbTestEntry {
			cgfbTestPut(a[2].data, 0x9c, 1)
			cgfbTestPut(a[2].data, 0xa0, 99)
			return a
		}},
		{"material cycle", func(a []cgfbTestEntry) []cgfbTestEntry {
			cgfbTestPut(a[2].data, 0x9c, 1)
			cgfbTestPut(a[2].data, 0xa0, 4)
			return a
		}},
		{"subset material default", func(a []cgfbTestEntry) []cgfbTestEntry {
			cgfbTestPut(a[2].data, 0x9c, 1)
			cgfbTestPut(a[2].data, 0xa0, 4)
			cgfbTestPut(a[3].data, 48, 0xffffffff)
			return a
		}},
		{"subset indices", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[3].data, 32, 3); return a }},
		{"subset vertices", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[3].data, 44, 4); return a }},
		{"subset flags", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[3].data, 16, 1); return a }},
		{"Mesh flags", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[1].data, 16, 1); return a }},
		{"duplicate export", func(a []cgfbTestEntry) []cgfbTestEntry {
			return append(a, cgfbTestEntry{72, 0xcccc0015, 1, make([]byte, 20)})
		}},
		{"unknown chunk", func(a []cgfbTestEntry) []cgfbTestEntry {
			return append(a, cgfbTestEntry{73, 0xfedcba98, 0, make([]byte, 16)})
		}},
		{"children", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[0].data, 0x58, 1); return a }},
		{"nonfinite matrix", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[0].data, 0x64, 0x7f800000); return a }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := cgfbTestBuild(tc.mutate(compiledSimpleNoGeometryEntries(5, "")))
			c, e := parseCGFOwned(raw)
			if e != nil {
				t.Fatal(e)
			}
			if _, e := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, "generic.cgf"); e == nil {
				t.Fatal("accepted")
			}
		})
	}
	for _, flags := range []uint32{2, 3, 6, 7, 8, 0x100, 0xffffffff} {
		a := compiledSimpleNoGeometryEntries(flags, "")
		c, _ := parseCGFOwned(cgfbTestBuild(a))
		if _, e := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, "generic.cgf"); e == nil {
			t.Fatal("unproved flags", flags)
		}
	}
	// Bit0 with multiple materials is outside the proven no-replacement case.
	a := noGeometryTestEntries()
	for i := range a {
		if a[i].kind == 0xcccc0015 {
			cgfbTestPut(a[i].data, 16, 5)
		}
	}
	c, e := parseCGFOwned(cgfbTestBuild(a))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, "generic.cgf"); e == nil {
		t.Fatal("bit0 multiple materials accepted")
	}
	c, _ = parseCGFOwned(cgfbTestBuild(compiledSimpleNoGeometryEntries(5, "")))
	for _, key := range []string{"", "model_LOD1.cgf", "x\x00.cgf", string([]byte{255})} {
		if _, e := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, key); e == nil {
			t.Fatal("primary key", key)
		}
	}
	p, e := compileCompiledModelMetadataProof(c)
	if e != nil {
		t.Fatal(e)
	}
	node, e := noGeometryFind(p, 15)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := p.noGeometryBytes(node)
	if e != nil {
		t.Fatal(e)
	}
	raw[8] ^= 1
	if _, e := validateCompiledSimpleNoGeometrySource(p, p.SourceSHA256(), "generic.cgf"); e == nil {
		t.Fatal("metadata embedded prefix mismatch")
	}
}
func TestCompiledSimpleNoGeometrySharedRead(t *testing.T) {
	c, want := compiledSimpleNoGeometryValidate(t, cgfbTestBuild(compiledSimpleNoGeometryEntries(5, "")), "generic.cgf")
	p, e := compileCompiledModelMetadataProof(c)
	if e != nil {
		t.Fatal(e)
	}
	before := sha256.Sum256(p.data)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 32; j++ {
				got, e := validateCompiledSimpleNoGeometrySource(p, p.SourceSHA256(), "generic.cgf")
				if e != nil || got != want {
					t.Error("shared evidence", e)
					return
				}
			}
		}()
	}
	wg.Wait()
	if sha256.Sum256(p.data) != before {
		t.Fatal("mutated")
	}
}
func TestCompiledSimpleNoGeometryV2RetailByteExact(t *testing.T) {
	inputs := os.Getenv("ZONEGO_COMPILED_SIMPLE_NOGEOM_V2_INPUTS")
	path := os.Getenv("ZONEGO_COMPILED_SIMPLE_NOGEOM_V2_PACK")
	if inputs == "" || path == "" {
		t.Skip("frozen V2 corpus supplied by focused proof")
	}
	raw, e := os.ReadFile(inputs)
	if e != nil {
		t.Fatal(e)
	}
	var in struct{ Sources []PhysicalCatalogSource }
	if e = json.Unmarshal(raw, &in); e != nil {
		t.Fatal(e)
	}
	baseline, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(baseline)
	if hex.EncodeToString(h[:]) != os.Getenv("ZONEGO_COMPILED_SIMPLE_NOGEOM_V2_SHA") {
		t.Fatal("baseline SHA")
	}
	built, e := CompileProfiledPhysicalCatalog(in.Sources)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(built.data, baseline) {
		t.Fatal("published V2 pack bytes changed")
	}
	if built.NoGeometryModelCount() != 6 || built.GeometryModelCount() != 13 {
		t.Fatal("V2 model profiles changed")
	}
	t.Logf("published V2 byte-exact: %d bytes, 13 geometry/6 absence models", len(baseline))
}
func FuzzCompiledSimpleNoGeometry(f *testing.F) {
	f.Add(cgfbTestBuild(compiledSimpleNoGeometryEntries(5, "")))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 32*1024 {
			return
		}
		c, e := parseCGFOwned(append([]byte(nil), b...))
		if e != nil {
			return
		}
		before := sha256.Sum256(c.data)
		a, e := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, "generic.cgf")
		z, g := validateCompiledSimpleNoGeometrySource(c, c.inputSHA, "generic.cgf")
		if (e == nil) != (g == nil) || e == nil && a != z || before != sha256.Sum256(c.data) {
			t.Fatal("determinism/mutation")
		}
	})
}
