package geometry

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A synthetic compiled CGF envelope around the supplied archived bytes. When
// the bytes are retail, this remains a hybrid fixture, never a retail Node or
// a claim that the selected source model passes the single-Node profile.
func simplePayloadCGF(t testing.TB, blob []byte, alias bool) []byte {
	t.Helper()
	c, e := parseCGFOwned(cmpdEmbedded(alias, false))
	if e != nil {
		t.Fatal(e)
	}
	var entries []cgfbTestEntry
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		b, _ := c.CopyChunk(i)
		if ch.ID == 13 {
			b = make([]byte, 40+len(blob))
			catalogPut(b, 16, uint32(len(blob)))
			copy(b[40:], blob)
		}
		entries = append(entries, cgfbTestEntry{ch.ID, ch.TypeRaw, ch.VersionRaw, b})
	}
	return cgfbTestBuild(entries)
}

func TestCompiledSimplePayloadTypedStorageAndAliases(t *testing.T) {
	for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
		for _, alias := range []bool{false, true} {
			blob := simpleTestBytes(kind)
			c, proof, payload := cmpdCompile(t, simplePayloadCGF(t, blob, alias))
			if payload == nil || len(payload.data) != compiledModelPayloadStart+len(blob) || catalogWord(payload.data, 16) != compiledModelSlotSimpleNative {
				t.Fatal("simple bytes must have a distinct compact row kind")
			}
			count := 1
			if alias {
				count = 2
			}
			var first *PhysicalBlob
			for slot := 0; slot < count; slot++ {
				info, e := payload.Slot(slot)
				p, present, pe := payload.Physical(slot)
				if e != nil || pe != nil || !present || !info.Present || p.Kind() != kind || !bytes.Equal(p.data, blob) || p.Layout().Box != (PhysicalSpan{}) {
					t.Fatal("raw primitive is present, not absent or fabricated Box", slot, e, pe)
				}
				if slot == 0 {
					first = p
				} else if first != p {
					t.Fatal("source alias duplicated geometry")
				}
				off := catalogWord(payload.data, 16+64*slot+8)
				if &p.data[0] != &payload.data[off] || len(p.data) != cap(p.data) {
					t.Fatal("body must be clipped shared storage")
				}
				if x, ok, e := payload.External(slot); e != nil || ok || x != nil {
					t.Fatal("primitive became external mesh", e)
				}
			}
			if k, stage := archivedCatalogV3Kinds(payload); k != ArchivedPhysicalEmbedded || stage != ArchivedPhysicalRawPrimitiveRuntimeUnknown {
				t.Fatal(k, stage)
			}
			if _, e := parsePhysicalBlobOwned(first.data); !errors.Is(e, ErrPhysicalBlobProfile) {
				t.Fatal("strict kind0/1 reader expanded", e)
			}
			round, e := parseCompiledModelPayloadOwned(payload.data, proof)
			if e != nil || !bytes.Equal(round.data, payload.data) {
				t.Fatal("round trip", e)
			}
			if kind == PhysicalSphere && kind.String() != "CSphereGeom" || kind == PhysicalCylinder && kind.String() != "CCylinderGeom" {
				t.Fatal("native RTTI name")
			}
			clear(c.data)
			if !bytes.Equal(first.data, blob) {
				t.Fatal("retained original CGF buffer")
			}
		}
	}
}

func TestCompiledSimplePayloadRejectsRetaggedAndMalformedStreams(t *testing.T) {
	for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
		_, proof, payload := cmpdCompile(t, simplePayloadCGF(t, simpleTestBytes(kind), true))
		for _, tag := range []uint32{compiledModelSlotEmbedded, compiledModelSlotExternal, 4, 0xffffffff} {
			b := append([]byte(nil), payload.data...)
			catalogPut(b, 16, tag)
			catalogPut(b, 80, tag)
			if _, e := parseCompiledModelPayloadOwned(b, proof); e == nil {
				t.Fatal("relabelled primitive", tag)
			}
		}
		for _, nativeKind := range []uint32{0, 1, 6, 0xffffffff} {
			b := append([]byte(nil), payload.data...)
			catalogPut(b, compiledModelPayloadStart+68, nativeKind)
			cmpdRefresh(b, 0)
			copy(b[80+8:80+48], b[16+8:16+48])
			if _, e := parseCompiledModelPayloadOwned(b, proof); e == nil {
				t.Fatal("DTA3 accepted unsupported native kind", nativeKind)
			}
		}
		for _, size := range []int{0, 1, 71, len(simpleTestBytes(kind)) - 1, len(simpleTestBytes(kind)) + 1} {
			blob := append(simpleTestBytes(kind), 0)[:size]
			c, e := parseCGFOwned(simplePayloadCGF(t, blob, false))
			if e != nil {
				continue
			}
			proof, e := compileCompiledModelMetadataProof(c)
			if e != nil {
				continue
			}
			if _, e := compileCompiledModelPayload(c, proof); e == nil {
				t.Fatal("malformed primitive fell through to external", kind, size)
			}
		}
		// An old kind0 payload cannot be retagged simple even with valid SHA and
		// correct source size; the new discriminator is independently checked.
		_, p, old := cmpdCompile(t, cmpdEmbedded(true, false))
		b := append([]byte(nil), old.data...)
		catalogPut(b, 16, compiledModelSlotSimpleNative)
		catalogPut(b, 80, compiledModelSlotSimpleNative)
		if _, e := parseCompiledModelPayloadOwned(b, p); e == nil {
			t.Fatal("kind0 under simple tag")
		}
	}
}

func simplePayloadCatalog(t testing.TB, kind PhysicalKind) *ArchivedPhysicalCatalogV3 {
	t.Helper()
	base, _ := profiledCatalogFixture(t)
	raw := simplePayloadCGF(t, simpleTestBytes(kind), true)
	path := filepath.Join(t.TempDir(), "simple.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	c, e := CompileArchivedPhysicalCatalogV3(base, []PhysicalCatalogSource{{"archive/simple.cgf", path, cgfbTestSHA(raw)}, {"archive/simple-alias.cgf", path, cgfbTestSHA(raw)}})
	if e != nil {
		t.Fatal(e)
	}
	return c
}

func TestCompiledSimpleCatalogRuntimeStageAndCompactOwnership(t *testing.T) {
	for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
		c := simplePayloadCatalog(t, kind)
		m, _ := c.Model(c.base.ModelCount())
		alias, _ := c.Model(c.base.ModelCount() + 1)
		p, ok, e := m.Physical(0)
		a, aok, ae := alias.Physical(1)
		if e != nil || ae != nil || !ok || !aok || p != a || m.NativeEligibility() != PhysicalNativeEligibilityUnknown || m.SourceStage() != ArchivedPhysicalRawPrimitiveRuntimeUnknown || m.DataKind() != ArchivedPhysicalEmbedded {
			t.Fatal("compact catalog", e, ae)
		}
		at := int(c.rows)
		for _, stage := range []ArchivedPhysicalSourceStage{0, ArchivedPhysicalBlobStage, ArchivedPhysicalPostRenderUnknown, ArchivedPhysicalConditionalAbsenceStage} {
			b := append([]byte(nil), c.data...)
			catalogPut(b, at+36, uint32(stage))
			catalogPut(b, at+128+36, uint32(stage))
			if _, e := parseArchivedPhysicalCatalogV3Owned(b); e == nil {
				t.Fatal("runtime stage relabelled", stage)
			}
		}
		if _, e := parseProfiledPhysicalCatalogOwned(c.data); e == nil {
			t.Fatal("V2 accepted V3 raw primitive")
		}
		if _, e := parsePhysicalCatalogOwned(c.data); e == nil {
			t.Fatal("V1 accepted V3 raw primitive")
		}
		snapshot := append([]byte(nil), c.data...)
		var out bytes.Buffer
		if _, e := c.WriteTo(&out); e != nil || !bytes.Equal(out.Bytes(), snapshot) {
			t.Fatal("archive output", e)
		}
		loaded, e := parseArchivedPhysicalCatalogV3Owned(out.Bytes())
		if e != nil || loaded.InputSHA256() != c.InputSHA256() || c.IndexBytes() <= c.base.IndexBytes() {
			t.Fatal("archive round trip", e)
		}
		if c.EmbeddedV2SHA256() != c.base.InputSHA256() || !bytes.Equal(c.data[64:c.rows], c.base.data) {
			t.Fatal("legacy bytes changed")
		}
	}
}

func TestCompiledSimplePayloadRetailBlobInSyntheticEnvelope(t *testing.T) {
	root := os.Getenv("ZONEGO_SIMPLE_ROOT")
	if root == "" {
		t.Skip("frozen retail primitive blobs")
	}
	for _, input := range []struct{ name, sha string }{{"kind4.blob", "96ca6a5e7c29a60c15515967971cddbc82e79ceabc12575c5f10b5f6707ef1e8"}, {"kind5.blob", "c24d78b82b416a6fd27439a05282ca592e18c28f9d2d20bb6e6871e5c9015155"}} {
		blob, e := os.ReadFile(filepath.Join(root, input.name))
		if e != nil || simpleTestSHA(blob) != input.sha {
			t.Fatal("retail blob identity", e)
		}
		_, proof, payload := cmpdCompile(t, simplePayloadCGF(t, blob, true))
		b, ok, e := payload.Physical(0)
		if e != nil || !ok || b.InputSHA256() != input.sha || !bytes.Equal(blob, b.data) {
			t.Fatal("retail bytes not preserved", e)
		}
		if _, e = parseCompiledModelPayloadOwned(payload.data, proof); e != nil {
			t.Fatal(e)
		}
		t.Logf("hybrid envelope retail_blob=%s compact_payload_bytes=%d no_native_binding_claim=true", input.name, len(payload.data))
	}
}

func FuzzCompiledSimplePayload(f *testing.F) {
	_, sphereProof, sphere := cmpdCompile(f, simplePayloadCGF(f, simpleTestBytes(PhysicalSphere), true))
	_, cylinderProof, cylinder := cmpdCompile(f, simplePayloadCGF(f, simpleTestBytes(PhysicalCylinder), false))
	f.Add(sphere.data)
	f.Add(cylinder.data)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 4096 {
			return
		}
		for _, proof := range []*compiledModelMetadataProof{sphereProof, cylinderProof} {
			owned := append([]byte(nil), b...)
			p, e := parseCompiledModelPayloadOwned(owned, proof)
			if e != nil {
				continue
			}
			before := sha256.Sum256(owned)
			for i := 0; i < 4; i++ {
				blob, present, e := p.Physical(i)
				if e != nil {
					t.Fatal(e)
				}
				if !present {
					continue
				}
				if blob.Kind() != PhysicalSphere && blob.Kind() != PhysicalCylinder {
					t.Fatal("simple fixture type changed")
				}
				if _, e := blob.ShapeSpan(); e != nil {
					t.Fatal(e)
				}
				if _, _, e := blob.SimpleSingleBoxTree(); e != nil {
					t.Fatal(e)
				}
			}
			if sha256.Sum256(owned) != before {
				t.Fatal("getter mutated storage")
			}
		}
	})
}

func FuzzCompiledSimpleCatalog(f *testing.F) {
	f.Add(simplePayloadCatalog(f, PhysicalSphere).data)
	f.Add(simplePayloadCatalog(f, PhysicalCylinder).data)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			return
		}
		owned := append([]byte(nil), b...)
		catalog, e := parseArchivedPhysicalCatalogV3Owned(owned)
		if e != nil {
			return
		}
		before := sha256.Sum256(owned)
		for row := 0; row < catalog.ModelCount(); row++ {
			model, e := catalog.Model(row)
			if e != nil {
				t.Fatal(e)
			}
			for partRow := 0; partRow < model.PartCount(); partRow++ {
				part, e := model.Part(partRow)
				if e != nil {
					t.Fatal(e)
				}
				for slot := 0; slot < 4; slot++ {
					blob, present, e := part.Physical(slot)
					if e != nil {
						t.Fatal(e)
					}
					if !present || blob.Kind() != PhysicalSphere && blob.Kind() != PhysicalCylinder {
						continue
					}
					if _, e := blob.ShapeSpan(); e != nil {
						t.Fatal(e)
					}
					if _, _, e := blob.SimpleSingleBoxTree(); e != nil {
						t.Fatal(e)
					}
					if model.SourceStage() == ArchivedPhysicalBlobStage || model.NativeEligibility() != PhysicalNativeEligibilityUnknown {
						t.Fatal("raw primitive advertised collider stage")
					}
				}
			}
		}
		if sha256.Sum256(owned) != before {
			t.Fatal("catalog getter mutated storage")
		}
	})
}
