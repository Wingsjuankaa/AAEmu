package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func cmpFixture(props bool, version uint32) []byte {
	entries := cgfbTestEntries()
	if props {
		for i := range entries {
			if entries[i].kind == 0xcccc000b {
				entries[i].data = append(entries[i].data, []byte("LastPose = undefined\r\n")...)
				cgfbTestPut(entries[i].data, 0xd8, 22)
				cgfbTestPut(entries[i].data, 0x64, 0x3f999999)
			}
		}
	}
	ds := make([]byte, 108)
	cgfbTestPut(ds, 20, 2)
	cgfbTestPut(ds, 24, 17)
	cgfbTestPut(ds, 28, 4)
	for i := 40; i < len(ds); i++ {
		ds[i] = byte(i)
	}
	emptyDS := make([]byte, 40)
	cgfbTestPut(emptyDS, 20, 77)
	cgfbTestPut(emptyDS, 28, 4)
	sub := make([]byte, 68)
	cgfbTestPut(sub, 20, 1)
	export := make([]byte, 20)
	entries = append(entries, cgfbTestEntry{88, 0xcccc0016, 0x800, ds}, cgfbTestEntry{89, 0xcccc0016, 0x800, emptyDS}, cgfbTestEntry{90, 0xcccc0017, 0x800, sub}, cgfbTestEntry{91, 0xcccc0015, 1, export})
	raw := cgfbTestBuild(entries)
	if version == 0x744 {
		// Convert directory width without holes; offsets/embedded offsets move by4
		// bytes per original row, preserving the actual744 range convention.
		n := len(entries)
		delta := 4 * n
		out := make([]byte, len(raw)-delta)
		copy(out, raw[:24])
		cgfbTestPut(out, 12, 0x744)
		for i, e := range entries {
			old := 24 + 20*i
			at := 24 + 16*i
			copy(out[at:at+16], raw[old:old+16])
			cgfbTestPut(out, at+8, catalogWord(raw, old+8)-uint32(delta))
			_ = e
		}
		copy(out[24+16*n:], raw[24+20*n:])
		for i := range entries {
			at := 24 + 16*i
			off := int(catalogWord(out, at+8))
			cgfbTestPut(out, off+8, uint32(off))
		}
		return out
	}
	return raw
}
func cmpCompile(t testing.TB, raw []byte) (*CGF, *compiledModelMetadataProof) {
	t.Helper()
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	p, e := compileCompiledModelMetadataProof(c)
	if e != nil {
		t.Fatal(e)
	}
	return c, p
}
func cmpStoredRecord(b []byte, table uint32) (int, uint32, uint32) {
	dir, count := catalogWord(b, 68), catalogWord(b, 72)
	for row := uint32(0); row < count; row++ {
		at := 80 + int(dir+row*44)
		if catalogWord(b, at) == table {
			return at, catalogWord(b, at+4), catalogWord(b, at+8)
		}
	}
	panic("fixture payload absent")
}
func cmpRefresh(b []byte, table uint32) {
	at, off, n := cmpStoredRecord(b, table)
	h := sha256.Sum256(b[off : off+n])
	copy(b[at+12:at+44], h[:])
}
func cmpSourceTable(p *compiledModelMetadataProof, id int32) uint32 {
	ch, e := noGeometryFind(p, id)
	if e != nil {
		panic(e)
	}
	return ch.TableRow
}

type cmpMutatingWriter struct{}

func (cmpMutatingWriter) Write(b []byte) (int, error) { clear(b); return len(b), nil }

type cmpShortWriter struct{}

func (cmpShortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestCompiledModelMetadataProofSourceEquivalentAndCopies(t *testing.T) {
	for _, version := range []uint32{0x744, 0x745} {
		for _, props := range []bool{false, true} {
			c, p := cmpCompile(t, cmpFixture(props, version))
			want, e := InspectCGFCompiledSimpleNode(c)
			if e != nil {
				t.Fatal(e)
			}
			got, e := p.Evidence()
			if e != nil || got != want {
				t.Fatal("evidence differs", e, got, want)
			}
			if p.SourceSHA256() != c.inputSHA || p.InputBytes() != len(c.data) || p.ProofBytes() != len(p.data) || p.IndexBytes() != 8*p.ChunkCount() {
				t.Fatal("source/storage identity")
			}
			for i := 0; i < c.ChunkCount(); i++ {
				ch, _ := c.Chunk(i)
				copych, e := p.Chunk(i)
				if e != nil || copych != ch {
					t.Fatal(ch, copych, e)
				}
				if ch.TypeRaw == 0xcccc0016 || ch.TypeRaw == 0xcccc0018 {
					header, e := p.Header40(ch.TableRow, ch.TypeRaw)
					if e != nil || !bytes.Equal(header[:], c.data[ch.Offset:ch.Offset+40]) {
						t.Fatal(ch, e)
					}
					if _, e := p.noGeometryBytes(ch); e == nil {
						t.Fatal("prefix masqueraded as full source chunk")
					}
					header[16] ^= 255
					again, _ := p.Header40(ch.TableRow, ch.TypeRaw)
					if header == again {
						t.Fatal("prefix mutable alias")
					}
				} else if noGeometryRequired(ch.TypeRaw) {
					a, e := p.noGeometryBytes(ch)
					b, _ := c.noGeometryBytes(ch)
					if e != nil || !bytes.Equal(a, b) || cap(a) != len(a) {
						t.Fatal(ch, e)
					}
				}
			}
			node, _ := p.noGeometryBytes(want.NodeChunk)
			if props && (len(node) != 242 || !bytes.Equal(node[220:], []byte("LastPose = undefined\r\n"))) {
				t.Fatal("Node properties truncated")
			}
			snapshot := append([]byte(nil), p.data...)
			for i := range c.data {
				c.data[i] = 0
			}
			if !bytes.Equal(snapshot, p.data) {
				t.Fatal("retained CGF backing")
			}
			dst := make([]byte, len(p.data))
			if n, e := p.ReadAt(dst, 0); e != nil || n != len(dst) {
				t.Fatal(n, e)
			}
			dst[0] = 0
			if !bytes.Equal(snapshot, p.data) {
				t.Fatal("read mutable alias")
			}
			var out bytes.Buffer
			if n, e := p.WriteTo(&out); e != nil || n != int64(len(snapshot)) || !bytes.Equal(out.Bytes(), snapshot) {
				t.Fatal(n, e)
			}
			if _, e := p.WriteTo(cmpMutatingWriter{}); e != nil || !bytes.Equal(snapshot, p.data) {
				t.Fatal("writer borrowed private buffer", e)
			}
			if _, e := p.WriteTo(cmpShortWriter{}); !errors.Is(e, io.ErrShortWrite) {
				t.Fatal(e)
			}
			if _, e := p.ReadAt(make([]byte, 1), int64(len(p.data))); !errors.Is(e, io.EOF) {
				t.Fatal(e)
			}
			if _, e := p.Header40(0, 0xcccc000b); e == nil {
				t.Fatal("non-prefix type")
			}
			forged := want.NodeChunk
			forged.Size--
			if _, e := p.noGeometryBytes(forged); e == nil {
				t.Fatal("forged descriptor")
			}
		}
	}
	for _, p := range []*compiledModelMetadataProof{nil, {}} {
		if _, e := p.Evidence(); e == nil {
			t.Fatal("zero value evidence")
		}
		if _, e := p.Header40(0, 0xcccc0016); e == nil {
			t.Fatal("zero prefix")
		}
		if _, e := p.ReadAt(nil, 0); e == nil {
			t.Fatal("zero reader")
		}
	}
	c, _ := parseCGFOwned(cmpFixture(false, 0x745))
	c.data[len(c.data)-1] ^= 1
	if _, e := compileCompiledModelMetadataProof(c); e == nil {
		t.Fatal("compile did not check original SHA")
	}
}

func TestCompiledModelMetadataProofKnownSourceIntervals(t *testing.T) {
	_, p := cmpCompile(t, cmpFixture(false, 0x745))
	physical := cmpSourceTable(p, 7)
	other := cmpSourceTable(p, 13)
	mat := cmpSourceTable(p, 4)
	for _, tc := range []struct {
		name string
		off  uint32
	}{{"header", 0}, {"directory", p.header.TableOffset}, {"full metadata", p.word(mat, 8)}, {"prefix", p.word(other, 8)}, {"partial prefix", p.word(other, 8) + 20}} {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), p.data...)
			width := 20
			dir := 80 + 4 + int(physical)*width
			catalogPut(b, dir+8, tc.off)
			_, storage, _ := cmpStoredRecord(b, physical)
			catalogPut(b, int(storage)+8, tc.off)
			cmpRefresh(b, physical)
			_, e := parseCompiledModelMetadataProofOwned(b)
			if e == nil || !strings.Contains(e.Error(), "contradictory known source") {
				t.Fatal("overlap not rejected at interval gate", e)
			}
		})
	}
	// A physical prefix can occupy unused material bytes consistently. Preserve
	// this compatible partial overlap rather than banning all source overlaps.
	b := append([]byte(nil), p.data...)
	off := p.word(mat, 8) + 256
	catalogPut(b, 80+4+int(physical)*20+8, off)
	_, phAt, _ := cmpStoredRecord(b, physical)
	catalogPut(b, int(phAt)+8, off)
	_, matAt, _ := cmpStoredRecord(b, mat)
	copy(b[matAt+256:matAt+296], b[phAt:phAt+40])
	cmpRefresh(b, physical)
	cmpRefresh(b, mat)
	if _, e := parseCompiledModelMetadataProofOwned(b); e != nil {
		t.Fatal("compatible source overlap rejected", e)
	}
}

func TestCompiledModelMetadataProofNegativesAndTruncation(t *testing.T) {
	_, p := cmpCompile(t, cmpFixture(true, 0x745))
	node := cmpSourceTable(p, 15)
	phys := cmpSourceTable(p, 13)
	ds := cmpSourceTable(p, 88)
	cases := []struct {
		name   string
		mutate func([]byte)
	}{
		{"magic", func(b []byte) { b[0] ^= 1 }}, {"version", func(b []byte) { catalogPut(b, 8, 2) }}, {"source byte budget", func(b []byte) { catalogPut(b, 12, MaxCGFBytes+1) }}, {"zero source SHA", func(b []byte) { clear(b[16:48]) }}, {"source header", func(b []byte) { b[48] ^= 1 }}, {"source type", func(b []byte) { catalogPut(b, 56, 0xffff0001) }}, {"source version", func(b []byte) { catalogPut(b, 60, 0x746) }}, {"directory range", func(b []byte) { catalogPut(b, 64, MaxCGFBytes) }}, {"directory count0", func(b []byte) { catalogPut(b, 80, 0) }}, {"directory count budget", func(b []byte) { catalogPut(b, 80, 10001) }}, {"payload count", func(b []byte) { catalogPut(b, 72, p.payloads-1) }}, {"payload span", func(b []byte) { catalogPut(b, 80+int(p.dirBytes)+4, uint32(len(b))) }}, {"payload digest", func(b []byte) { b[len(b)-1] ^= 1 }}, {"duplicate IDs", func(b []byte) { catalogPut(b, 80+4+20+12, catalogWord(b, 80+4+12)) }}, {"negative source offset", func(b []byte) { catalogPut(b, 80+4+8, 0xffffffff) }}, {"source size", func(b []byte) { catalogPut(b, 80+4+16, MaxCGFBytes) }},
		{"Node raw NaN", func(b []byte) {
			_, at, _ := cmpStoredRecord(b, node)
			catalogPut(b, int(at)+0x64, 0x7fc00001)
			cmpRefresh(b, node)
		}},
		{"Node props altered", func(b []byte) { _, at, _ := cmpStoredRecord(b, node); b[at+220] = 'x'; cmpRefresh(b, node) }},
		{"physical dataSize", func(b []byte) {
			_, at, _ := cmpStoredRecord(b, phys)
			catalogPut(b, int(at)+16, 0xffffffff)
			cmpRefresh(b, phys)
		}},
		{"DataStream source range", func(b []byte) {
			_, at, _ := cmpStoredRecord(b, ds)
			catalogPut(b, int(at)+24, 0xffffffff)
			cmpRefresh(b, ds)
		}},
		{"prefix header ID", func(b []byte) { _, at, _ := cmpStoredRecord(b, ds); catalogPut(b, int(at)+12, 999); cmpRefresh(b, ds) }},
		{"prefix stored length", func(b []byte) { at, _, _ := cmpStoredRecord(b, ds); catalogPut(b, at+8, 41) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), p.data...)
			tc.mutate(b)
			if _, e := parseCompiledModelMetadataProofOwned(b); e == nil {
				t.Fatal("accepted invalid proof")
			}
		})
	}
	for n := 0; n < len(p.data); n++ {
		b := append([]byte(nil), p.data[:n]...)
		if len(b) >= 80 {
			catalogPut(b, 76, uint32(len(b)))
		}
		if _, e := parseCompiledModelMetadataProofOwned(b); e == nil {
			t.Fatal("truncation", n)
		}
	}
	b := append(append([]byte(nil), p.data...), 0)
	catalogPut(b, 76, uint32(len(b)))
	if _, e := parseCompiledModelMetadataProofOwned(b); e == nil {
		t.Fatal("trailing bytes")
	}
	// A changed nonzero source SHA remains provenance: without omitted payloads
	// the compact loader cannot rehash the original CGF. Pack SHA is its trust gate.
	b = append([]byte(nil), p.data...)
	b[16] ^= 1
	q, e := parseCompiledModelMetadataProofOwned(b)
	if e != nil || q.SourceSHA256() == p.SourceSHA256() {
		t.Fatal("provenance boundary", e)
	}
}

func TestCompiledModelMetadataProofSharedSource(t *testing.T) {
	_, p := cmpCompile(t, cmpFixture(true, 0x745))
	want, e := p.Evidence()
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				ev, e := p.Evidence()
				if e != nil || ev != want {
					t.Error("shared evidence", e)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestCompiledModelMetadataProofOriginalThreeAndCompositeRejected(t *testing.T) {
	base := os.Getenv("ZONEGO_COMPILED_METADATA_CGF_ROOT")
	if base == "" {
		t.Skip("explicit read-only original metadata corpus required")
	}
	cases := []struct {
		key, sha string
		accept   bool
	}{{"game/objects/effects/test_magma.cgf", "86276b490f1ca857aba3309d3d12a8162d62eda87ce7121bfd97a5b39a388401", true}, {"game/objects/item/shield/shield_31_1/shield_31_1.cgf", "394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47", true}, {"game/objects/env/02_harihara/04_su/su_light_a.cgf", "87ea88e2754cd722dfdf5f2e24694b376c7ecd923a49eed1a52eec3a3890e080", true}, {"game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf", "639fc9ddb336263df7dedf52633f331a53a01caa0b06d60300cba1079e176e02", false}}
	type row struct {
		Key                                                         string
		Accepted                                                    bool
		SourceBytes, ProofBytes, IndexBytes, PrefixBytes, FullBytes int
		Evidence                                                    CGFCompiledSimpleNodeEvidence
	}
	var report []row
	for _, tc := range cases {
		c, e := LoadCGF(filepath.Join(base, filepath.FromSlash(tc.key)), tc.sha)
		if e != nil {
			t.Fatal(e)
		}
		p, e := compileCompiledModelMetadataProof(c)
		if !tc.accept {
			if e == nil {
				t.Fatal("accepted composite", tc.key)
			}
			report = append(report, row{Key: tc.key})
			continue
		}
		if e != nil {
			t.Fatal(tc.key, e)
		}
		want, e := InspectCGFCompiledSimpleNode(c)
		if e != nil {
			t.Fatal(e)
		}
		got, e := p.Evidence()
		if e != nil || !reflect.DeepEqual(got, want) {
			t.Fatal(tc.key, "evidence", e)
		}
		r := row{Key: tc.key, Accepted: true, SourceBytes: c.InputBytes(), ProofBytes: p.ProofBytes(), IndexBytes: p.IndexBytes(), Evidence: got}
		for i := 0; i < c.ChunkCount(); i++ {
			ch, _ := c.Chunk(i)
			if ch.TypeRaw == 0xcccc0016 || ch.TypeRaw == 0xcccc0018 {
				h, e := p.Header40(ch.TableRow, ch.TypeRaw)
				if e != nil || !bytes.Equal(h[:], c.data[ch.Offset:ch.Offset+40]) {
					t.Fatal(tc.key, ch, e)
				}
				r.PrefixBytes += 40
				if _, e := p.noGeometryBytes(ch); e == nil {
					t.Fatal("prefix full read")
				}
			} else if noGeometryRequired(ch.TypeRaw) {
				a, e := p.noGeometryBytes(ch)
				b, _ := c.noGeometryBytes(ch)
				if e != nil || !bytes.Equal(a, b) {
					t.Fatal(tc.key, ch, e)
				}
				r.FullBytes += len(a)
			}
		}
		if os.Getenv("ZONEGO_COMPILED_METADATA_OUTPUT") != "" {
			at := os.Getenv("ZONEGO_COMPILED_METADATA_OUTPUT")
			name := filepath.Base(tc.key) + ".cmp"
			f, e := os.Create(filepath.Join(at, name))
			if e != nil {
				t.Fatal(e)
			}
			_, e = p.WriteTo(f)
			closeErr := f.Close()
			if e != nil || closeErr != nil {
				t.Fatal(e, closeErr)
			}
		}
		report = append(report, r)
		t.Logf("%s source%d proof%d index%d prefixes%d full%d", tc.key, r.SourceBytes, r.ProofBytes, r.IndexBytes, r.PrefixBytes, r.FullBytes)
	}
	if at := os.Getenv("ZONEGO_COMPILED_METADATA_OUTPUT"); at != "" {
		b, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(at, "original-proof-observations.json"), append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func FuzzCompiledModelMetadataProof(f *testing.F) {
	c, _ := parseCGFOwned(cmpFixture(true, 0x745))
	p, e := compileCompiledModelMetadataProof(c)
	if e != nil {
		f.Fatal(e)
	}
	f.Add(p.data)
	f.Add([]byte{})
	f.Add([]byte("AA10CMP\x00"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > MaxCGFBytes {
			return
		}
		p, e := parseCompiledModelMetadataProofOwned(append([]byte(nil), b...))
		if e != nil {
			return
		}
		if _, e := p.Evidence(); e != nil {
			t.Fatal(e)
		}
		for i := 0; i < p.ChunkCount(); i++ {
			ch, e := p.Chunk(i)
			if e != nil {
				t.Fatal(e)
			}
			if ch.TypeRaw == 0xcccc0016 || ch.TypeRaw == 0xcccc0018 {
				if _, e := p.Header40(ch.TableRow, ch.TypeRaw); e != nil {
					t.Fatal(e)
				}
				if _, e := p.noGeometryBytes(ch); e == nil {
					t.Fatal("prefix fabricated full chunk")
				}
			}
		}
	})
}
