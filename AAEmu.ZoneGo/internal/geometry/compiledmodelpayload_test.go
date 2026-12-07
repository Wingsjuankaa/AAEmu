package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func cmpdEmbedded(alias bool, absent bool) []byte {
	raw := cmpFixture(false, 0x745)
	_, at := cgfbTestLocate(raw, 14)
	if alias {
		cgfbTestPut(raw, at+0x70, 13)
	}
	if absent {
		for i, v := range []uint32{0, 0xffffffff, 0x80000000, 0} {
			cgfbTestPut(raw, at+0x6c+4*i, v)
		}
	}
	return raw
}
func cmpdExternal(alias bool) []byte {
	raw := xpmBasic()
	c, _ := parseCGFOwned(raw)
	var entries []cgfbTestEntry
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		b, _ := c.CopyChunk(i)
		if alias && ch.ID == 15 {
			cgfbTestPut(b, 0x70, 14)
		}
		entries = append(entries, cgfbTestEntry{ch.ID, ch.TypeRaw, ch.VersionRaw, b})
	}
	node := make([]byte, 220)
	copy(node[16:], "ordinary external node")
	cgfbTestPut(node, 0x50, 15)
	cgfbTestPut(node, 0x54, 0xffffffff)
	cgfbTestPut(node, 0x5c, 59)
	for _, at := range []int{0x64, 0x78, 0x8c} {
		cgfbTestPut(node, at, 0x3f999999)
	}
	mat := make([]byte, 424)
	copy(mat[24:], "external material")
	exp := make([]byte, 20)
	entries = append(entries, cgfbTestEntry{31, 0xcccc000b, 0x823, node}, cgfbTestEntry{59, 0xcccc0014, 0x800, mat}, cgfbTestEntry{91, 0xcccc0015, 1, exp})
	return cgfbTestBuild(entries)
}
func cmpdCompile(t testing.TB, raw []byte) (*CGF, *compiledModelMetadataProof, *compiledModelPayload) {
	t.Helper()
	c, p := cmpCompile(t, raw)
	d, e := compileCompiledModelPayload(c, p)
	if e != nil {
		t.Fatal(e)
	}
	return c, p, d
}
func cmpdRefresh(b []byte, slot int) {
	at := 16 + 64*slot
	off, n := catalogWord(b, at+8), catalogWord(b, at+12)
	h := sha256.Sum256(b[off : off+n])
	copy(b[at+16:at+48], h[:])
}
func cmpdCloneProof(t testing.TB, p *compiledModelMetadataProof, mutate func([]byte)) *compiledModelMetadataProof {
	t.Helper()
	b := append([]byte(nil), p.data...)
	mutate(b)
	out, e := parseCompiledModelMetadataProofOwned(b)
	if e != nil {
		t.Fatal(e)
	}
	return out
}

func TestCompiledModelPayloadEmbeddedExternalDedupAndOwnership(t *testing.T) {
	for _, external := range []bool{false, true} {
		raw := cmpdEmbedded(true, false)
		if external {
			raw = cmpdExternal(true)
		}
		c, p, d := cmpdCompile(t, raw)
		if d == nil {
			t.Fatal("nil present payload")
		}
		if catalogWord(d.data, 16+8) != compiledModelPayloadStart || catalogWord(d.data, 16+64+8) != compiledModelPayloadStart || !bytes.Equal(d.data[16+8:16+48], d.data[16+64+8:16+64+48]) {
			t.Fatal("dedup span")
		}
		if _, e := parseCompiledModelPayloadOwned(d.data, nil); e == nil {
			t.Fatal("no proof")
		}
		for i := 0; i < 2; i++ {
			s, e := d.Slot(i)
			if e != nil || !s.Present || s.Slot != uint32(i) || s.RegistrationType != 0x1000+uint32(i) {
				t.Fatal(s, e)
			}
		}
		if external {
			a, ok, e := d.External(0)
			b, ok1, e1 := d.External(1)
			if e != nil || e1 != nil || !ok || !ok1 || a != b || a.Provenance().Slot.Slot != 0 {
				t.Fatal("external canonical alias", e, e1)
			}
			orig, e := ImportCGFExternalPhysicalMesh(c, 15, 0)
			if e != nil {
				t.Fatal(e)
			}
			if a.Provenance() != orig.Provenance() || a.Layout() != orig.Layout() || a.VertexView() != orig.VertexView() {
				t.Fatal("external provenance/view differs")
			}
			for i := 0; i < 2; i++ {
				tr, _ := a.Triangle(i)
				want, _ := orig.Triangle(i)
				mat, _, _ := a.Material(i)
				wm, _, _ := orig.Material(i)
				if tr != want || mat != wm {
					t.Fatal(i, tr, want, mat, wm)
				}
			}
			if a.CompactSHA256() != orig.CompactSHA256() {
				t.Fatal("external raw bytes changed")
			}
			if b, ok, e := d.Physical(0); e != nil || ok || b != nil {
				t.Fatal("external forced into native blob")
			}
			off := catalogWord(d.data, 16+8)
			if &a.data[0] != &d.data[off] || cap(a.data) != len(a.data) {
				t.Fatal("external payload copied/unclipped")
			}
		} else {
			a, ok, e := d.Physical(0)
			b, ok1, e1 := d.Physical(1)
			if e != nil || e1 != nil || !ok || !ok1 || a != b {
				t.Fatal("embedded aliases")
			}
			info, _ := d.Slot(0)
			if a.InputSHA256() != cgfbTestSHA(c.data[info.Stream.Offset:info.Stream.Offset+info.Stream.Size]) {
				t.Fatal("native source bytes")
			}
			off := catalogWord(d.data, 16+8)
			if &a.data[0] != &d.data[off] || cap(a.data) != len(a.data) {
				t.Fatal("native payload copied/unclipped")
			}
			if a, ok, e := d.External(0); e != nil || ok || a != nil {
				t.Fatal("embedded misclassified")
			}
		}
		snapshot := append([]byte(nil), d.data...)
		clear(c.data)
		if !bytes.Equal(snapshot, d.data) {
			t.Fatal("retained CGF alias")
		}
		dst := make([]byte, len(d.data))
		if _, e := d.ReadAt(dst, 0); e != nil {
			t.Fatal(e)
		}
		clear(dst)
		if !bytes.Equal(snapshot, d.data) {
			t.Fatal("reader alias")
		}
		if _, e := d.WriteTo(cmpMutatingWriter{}); e != nil || !bytes.Equal(snapshot, d.data) {
			t.Fatal("writer alias", e)
		}
		if _, e := d.WriteTo(cmpShortWriter{}); !errors.Is(e, io.ErrShortWrite) {
			t.Fatal(e)
		}
		if d.NativeEligibility() != PhysicalNativeEligibilityUnknown {
			t.Fatal("native admission inferred")
		}
		for _, slot := range []int{-1, 4} {
			if _, e := d.Slot(slot); e == nil {
				t.Fatal("slot range")
			}
			if _, _, e := d.Physical(slot); e == nil {
				t.Fatal("slot range")
			}
			if _, _, e := d.External(slot); e == nil {
				t.Fatal("slot range")
			}
		}
		clone, e := parseCompiledModelPayloadOwned(append([]byte(nil), d.data...), p)
		if e != nil || clone.OwnBufferBytes() != len(d.data) {
			t.Fatal(e)
		}
	}
}

func TestCompiledModelPayloadAbsentAndSourceAuthentication(t *testing.T) {
	c, p, d := cmpdCompile(t, cmpdEmbedded(false, true))
	if d != nil {
		t.Fatal("all absent should have no serialized payload")
	}
	for i, want := range []int32{0, -1, -2147483648, 0} {
		s, e := compiledModelSourceSlot(p, i)
		if e != nil || s.Present || s.ArchivedChunkID != want {
			t.Fatal(s, e)
		}
	}
	if q, e := parseCompiledModelPayloadOwned(nil, p); e != nil || q != nil {
		t.Fatal(q, e)
	}
	if _, e := parseCompiledModelPayloadOwned(make([]byte, 272), p); e == nil {
		t.Fatal("noncanonical empty envelope")
	}
	// Unreferenced physical chunks remain in this synthetic proof. Nil geometry
	// payload therefore MUST NOT be taken as a NoGeometry predicate.
	found := false
	for i := 0; i < p.ChunkCount(); i++ {
		ch, _ := p.Chunk(i)
		found = found || ch.TypeRaw == 0xcccc0018
	}
	if !found {
		t.Fatal("fixture")
	}
	clear(c.data)
	if _, e := compileCompiledModelPayload(c, p); e == nil {
		t.Fatal("stale original SHA")
	}
	c, p, _ = cmpdCompile(t, cmpdExternal(false))
	table := cmpSourceTable(p, 8)
	altered := cmpdCloneProof(t, p, func(b []byte) {
		_, at, _ := cmpStoredRecord(b, table)
		catalogPut(b, int(at)+32+16, 3)
		cmpRefresh(b, table)
	})
	if a, _ := p.Evidence(); true {
		b, _ := altered.Evidence()
		if a != b {
			t.Fatal("test must alter metadata outside Node evidence")
		}
	}
	if _, e := compileCompiledModelPayload(c, altered); e == nil {
		t.Fatal("subset provenance did not bind to original CGF")
	}
	b := append([]byte(nil), p.data...)
	b[16] ^= 1
	other, e := parseCompiledModelMetadataProofOwned(b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := compileCompiledModelPayload(c, other); e == nil {
		t.Fatal("different source SHA")
	}
	missing := cmpdEmbedded(false, false)
	_, at := cgfbTestLocate(missing, 14)
	cgfbTestPut(missing, at+0x6c, 999)
	mc, mp := cmpCompile(t, missing)
	if _, e := compileCompiledModelPayload(mc, mp); e == nil {
		t.Fatal("positive missing slot silently absent")
	}
}

func TestCompiledModelPayloadCorruptionsAndExternalMetadata(t *testing.T) {
	_, p, d := cmpdCompile(t, cmpdExternal(true))
	cases := []struct {
		name   string
		mutate func([]byte)
	}{
		{"magic", func(b []byte) { b[0] ^= 1 }}, {"version", func(b []byte) { catalogPut(b, 8, 2) }}, {"slot count", func(b []byte) { catalogPut(b, 12, 3) }}, {"unknown kind", func(b []byte) { catalogPut(b, 16, 3) }}, {"wrong source table", func(b []byte) { catalogPut(b, 20, 0xffffffff) }}, {"body offset", func(b []byte) { catalogPut(b, 24, 0xffffffff) }}, {"body length", func(b []byte) { catalogPut(b, 28, 0xffffffff) }}, {"body digest", func(b []byte) { b[32] ^= 1 }}, {"reserved", func(b []byte) { b[64] = 1 }}, {"absent nonzero", func(b []byte) { b[16+2*64+63] = 1 }}, {"present hidden absent", func(b []byte) { clear(b[16:80]) }}, {"dedup kind", func(b []byte) { catalogPut(b, 16+64, 1) }}, {"dedup span", func(b []byte) { catalogPut(b, 16+64+8, 273) }}, {"dedup digest", func(b []byte) { b[16+64+16] ^= 1 }},
		{"external declared native", func(b []byte) { catalogPut(b, 16, 1); catalogPut(b, 16+64, 1) }},
		{"external material mismatch", func(b []byte) {
			off, n := catalogWord(b, 24), catalogWord(b, 28)
			b[off+n-1] ^= 1
			cmpdRefresh(b, 0)
			copy(b[16+64+16:16+64+48], b[16+16:16+48])
		}},
		{"external canonical slot", func(b []byte) {
			off := catalogWord(b, 24)
			catalogPut(b, int(off)+28, 1)
			cmpdRefresh(b, 0)
			copy(b[16+64+16:16+64+48], b[16+16:16+48])
		}},
		{"external vertex NaN", func(b []byte) {
			off := catalogWord(b, 24)
			blobN := catalogWord(b, int(off)+24)
			catalogPut(b, int(off+32+blobN), 0x7fc00001)
			cmpdRefresh(b, 0)
			copy(b[16+64+16:16+64+48], b[16+16:16+48])
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), d.data...)
			tc.mutate(b)
			if _, e := parseCompiledModelPayloadOwned(b, p); e == nil {
				t.Fatal("accepted invalid geometry payload")
			}
		})
	}
	for n := 0; n < len(d.data); n++ {
		if _, e := parseCompiledModelPayloadOwned(append([]byte(nil), d.data[:n]...), p); e == nil {
			t.Fatal("truncated", n)
		}
	}
	if _, e := parseCompiledModelPayloadOwned(append(append([]byte(nil), d.data...), 0), p); e == nil {
		t.Fatal("trailing")
	}
	for _, tc := range []struct {
		name         string
		id           int32
		field, value uint32
	}{{"position selector", 9, 20, 1}, {"position count", 9, 24, 5}, {"position stride", 9, 28, 8}, {"subset material", 8, 32 + 16, 3}} {
		t.Run(tc.name, func(t *testing.T) {
			table := cmpSourceTable(p, tc.id)
			q := cmpdCloneProof(t, p, func(b []byte) {
				_, at, _ := cmpStoredRecord(b, table)
				catalogPut(b, int(at+tc.field), tc.value)
				cmpRefresh(b, table)
			})
			if _, e := parseCompiledModelPayloadOwned(d.data, q); e == nil {
				t.Fatal("metadata/payload mismatch accepted")
			}
		})
	}
	// Unsupported/corrupt embedded data must not become an absent slot or a
	// successful external fallback merely because some physical parse failed.
	raw := cmpdEmbedded(false, false)
	_, at := cgfbTestLocate(raw, 13)
	catalogPut(raw, at+40, 2)
	c, q := cmpCompile(t, raw)
	if _, e := compileCompiledModelPayload(c, q); e == nil {
		t.Fatal("unsupported data silently absent")
	}
}

func TestCompiledModelPayloadSourceIntervalsBeyondPrefixes(t *testing.T) {
	_, p, d := cmpdCompile(t, cmpdEmbedded(false, false))
	phys, mat := cmpSourceTable(p, 13), cmpSourceTable(p, 4)
	q := cmpdCloneProof(t, p, func(b []byte) {
		off := p.word(mat, 8) + 256
		catalogPut(b, 80+4+int(phys)*20+8, off)
		_, phAt, _ := cmpStoredRecord(b, phys)
		catalogPut(b, int(phAt)+8, off)
		_, matAt, _ := cmpStoredRecord(b, mat)
		copy(b[matAt+256:matAt+296], b[phAt:phAt+40])
		cmpRefresh(b, phys)
		cmpRefresh(b, mat)
	})
	// Prefixes are consistent, but native geometry guard1 contradicts retained
	// material bytes immediately after that prefix. Full known spans must agree.
	if _, e := parseCompiledModelPayloadOwned(d.data, q); e == nil || !strings.Contains(e.Error(), "contradictory known source metadata/geometry") {
		t.Fatal("geometry body/source contradiction missed", e)
	}
}

func TestCompiledModelPayloadSharedAndOriginalThree(t *testing.T) {
	_, _, d := cmpdCompile(t, cmpdExternal(false))
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 1000 {
				x, ok, e := d.External(0)
				if e != nil || !ok {
					t.Error(e)
					return
				}
				tr, e := x.Triangle(0)
				if e != nil || tr != ([3]uint32{5, 3, 4}) {
					t.Error(tr, e)
					return
				}
			}
		}()
	}
	wg.Wait()
	if a := testing.AllocsPerRun(100, func() { x, _, _ := d.External(0); _, _ = x.Triangle(0); _, _ = d.Slot(0) }); a != 0 {
		t.Fatal(a)
	}
	base := os.Getenv("ZONEGO_COMPILED_PAYLOAD_CGF_ROOT")
	if base == "" {
		t.Skip("explicit original fixture mount required")
	}
	cases := []struct {
		key, sha string
		kind     uint32
		bytes    int
	}{{"game/objects/effects/test_magma.cgf", "86276b490f1ca857aba3309d3d12a8162d62eda87ce7121bfd97a5b39a388401", 0, 0}, {"game/objects/env/02_harihara/04_su/su_light_a.cgf", "87ea88e2754cd722dfdf5f2e24694b376c7ecd923a49eed1a52eec3a3890e080", 1, 10857}, {"game/objects/item/shield/shield_31_1/shield_31_1.cgf", "394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47", 2, 5902}}
	type reportRow struct {
		Key                string
		Kind               uint32
		PayloadBytes       int
		PayloadSHA         string
		NativeSourceSHA    string
		ExternalProvenance *ExternalPhysicalMeshProvenance
	}
	var report []reportRow
	for _, tc := range cases {
		c, e := LoadCGF(filepath.Join(base, filepath.FromSlash(tc.key)), tc.sha)
		if e != nil {
			t.Fatal(e)
		}
		p, e := compileCompiledModelMetadataProof(c)
		if e != nil {
			t.Fatal(e)
		}
		data, e := compileCompiledModelPayload(c, p)
		if e != nil {
			t.Fatal(e)
		}
		kind, e := data.Kind(0)
		if e != nil || kind != tc.kind || data.OwnBufferBytes() != tc.bytes {
			t.Fatal(tc.key, kind, data.OwnBufferBytes(), e)
		}
		rr := reportRow{Key: tc.key, Kind: kind, PayloadBytes: data.OwnBufferBytes()}
		if data != nil {
			rr.PayloadSHA = cgfbTestSHA(data.data)
			loaded, e := parseCompiledModelPayloadOwned(append([]byte(nil), data.data...), p)
			if e != nil {
				t.Fatal(e)
			}
			info, _ := loaded.Slot(0)
			native := c.data[info.Stream.Offset : info.Stream.Offset+info.Stream.Size]
			rr.NativeSourceSHA = cgfbTestSHA(native)
			if kind == 1 {
				x, ok, e := loaded.Physical(0)
				if e != nil || !ok || x.InputSHA256() != rr.NativeSourceSHA || x.InputBytes() != 10585 {
					t.Fatal("embedded real", e)
				}
			} else {
				x, ok, e := loaded.External(0)
				orig, oe := ImportCGFExternalPhysicalMesh(c, 15, 0)
				if e != nil || oe != nil || !ok || x.Provenance() != orig.Provenance() || x.CompactSHA256() != orig.CompactSHA256() {
					t.Fatal("external real", e, oe)
				}
				prov := x.Provenance()
				rr.ExternalProvenance = &prov
				for i := 0; i < 74; i++ {
					a, _ := x.Triangle(i)
					b, _ := orig.Triangle(i)
					if a != b {
						t.Fatal(i, a, b)
					}
					for _, idx := range a {
						va, _ := x.VertexBits(int(idx))
						vb, _ := orig.VertexBits(int(idx))
						if va != vb {
							t.Fatal("XYZ", i)
						}
					}
					ma, _, _ := x.Material(i)
					mb, _, _ := orig.Material(i)
					if ma != mb {
						t.Fatal("material", i)
					}
				}
			}
			if at := os.Getenv("ZONEGO_COMPILED_PAYLOAD_OUTPUT"); at != "" {
				name := filepath.Base(tc.key) + ".dta"
				f, e := os.Create(filepath.Join(at, name))
				if e != nil {
					t.Fatal(e)
				}
				_, e = data.WriteTo(f)
				ce := f.Close()
				if e != nil || ce != nil {
					t.Fatal(e, ce)
				}
			}
		}
		report = append(report, rr)
		t.Logf("%s kind%d payload%d", tc.key, kind, data.OwnBufferBytes())
	}
	if at := os.Getenv("ZONEGO_COMPILED_PAYLOAD_OUTPUT"); at != "" {
		b, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(at, "original-payload-observations.json"), append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func FuzzCompiledModelPayload(f *testing.F) {
	c, _ := parseCGFOwned(cmpdExternal(false))
	p, e := compileCompiledModelMetadataProof(c)
	if e != nil {
		f.Fatal(e)
	}
	d, e := compileCompiledModelPayload(c, p)
	if e != nil {
		f.Fatal(e)
	}
	f.Add(d.data)
	f.Add([]byte{})
	f.Add([]byte("AA10DTA\x00"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > MaxCGFBytes {
			return
		}
		m, e := parseCompiledModelPayloadOwned(append([]byte(nil), b...), p)
		if e != nil {
			return
		}
		if m == nil {
			t.Fatal("present source accepted absent payload")
		}
		for i := 0; i < 4; i++ {
			kind, e := m.Kind(i)
			if e != nil {
				t.Fatal(e)
			}
			if kind == compiledModelSlotExternal {
				x, ok, e := m.External(i)
				if e != nil || !ok {
					t.Fatal(e)
				}
				if _, e = x.Triangle(0); e != nil {
					t.Fatal(e)
				}
			}
		}
	})
}
