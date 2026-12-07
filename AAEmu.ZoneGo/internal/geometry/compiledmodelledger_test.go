package geometry

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCompiledMetadataLedgerPreservesSingleProofBytes(t *testing.T) {
	for _, version := range []uint32{0x744, 0x745} {
		raw := cmpFixture(true, version)
		c, e := parseCGFOwned(raw)
		if e != nil {
			t.Fatal(e)
		}
		single, e := compileCompiledModelMetadataProof(c)
		if e != nil {
			t.Fatal(e)
		}
		ledger, e := compileCompiledModelMetadataLedger(c)
		if e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(single.data, ledger.data) || single.IndexBytes() != ledger.IndexBytes() || ledger.SourceSHA256() != c.inputSHA {
			t.Fatal("single proof encoding changed")
		}
		old, e := compileCompiledModelPayload(c, single)
		if e != nil {
			t.Fatal(e)
		}
		ev, e := single.Evidence()
		if e != nil {
			t.Fatal(e)
		}
		mesh, e := compileCompiledMeshPayload(c, ledger, ev.ArchivedMeshID)
		if e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(old.data, mesh.data) {
			t.Fatal("selected-Mesh payload changed single encoding")
		}
		parsed, e := parseCompiledMeshPayloadOwned(mesh.data, ledger, ev.ArchivedMeshID)
		if e != nil {
			t.Fatal(e)
		}
		blob, ok, e := parsed.Physical(0)
		if e != nil || !ok {
			t.Fatal(e)
		}
		before, _, _ := old.Physical(0)
		if blob.InputSHA256() != before.InputSHA256() {
			t.Fatal("physical bytes changed")
		}
	}
}

func TestCompiledMetadataLedgerMeshContextAndBindingRemainSeparate(t *testing.T) {
	raw := cmpFixture(false, 0x745)
	_, node := cgfbTestLocate(raw, 15)
	catalogPut(raw, node+0x58, 1) // Unsupported as a single root.
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	ledger, e := compileCompiledModelMetadataLedger(c)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = compileCompiledModelMetadataProof(c); e == nil {
		t.Fatal("single compiler widened")
	}
	if _, e = parseCompiledModelMetadataProofOwned(ledger.data); e == nil {
		t.Fatal("single parser widened")
	}
	if _, e = compileCompiledModelPayload(c, ledger); e == nil {
		t.Fatal("single payload wrapper bypassed Node binding")
	}
	// The private lower layer reads one explicitly selected Mesh. It does not
	// claim that this malformed parent graph is an accepted model/absence.
	payload, e := compileCompiledMeshPayload(c, ledger, 14)
	if e != nil || payload == nil {
		t.Fatal(e)
	}
	for _, meshID := range []int32{0, -1, 15, 999} {
		if _, e = compileCompiledMeshPayload(c, ledger, meshID); e == nil {
			t.Fatal("bad selected Mesh", meshID)
		}
		if _, e = parseCompiledMeshPayloadOwned(payload.data, ledger, meshID); e == nil {
			t.Fatal("bad Mesh parser context", meshID)
		}
	}
	if _, e = compiledMeshSourceSlot(ledger, compiledMeshPayloadContext{}, 4); e == nil {
		t.Fatal("slot bound")
	}
}

func TestCompiledMetadataLedgerOriginalCompositeMeshPayload(t *testing.T) {
	root := os.Getenv("ZONEGO_COMPILED_METADATA_CGF_ROOT")
	if root == "" {
		t.Skip("explicit original compound source required")
	}
	path := filepath.Join(root, "game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf")
	c, e := LoadCGF(path, "639fc9ddb336263df7dedf52633f331a53a01caa0b06d60300cba1079e176e02")
	if e != nil {
		t.Fatal(e)
	}
	ledger, e := compileCompiledModelMetadataLedger(c)
	if e != nil {
		t.Fatal(e)
	}
	if ledger.ProofBytes() >= c.InputBytes() {
		t.Fatal("visual source retained")
	}
	reloaded, e := parseCompiledModelMetadataLedgerOwned(ledger.data)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = parseCompiledModelMetadataProofOwned(ledger.data); e == nil {
		t.Fatal("old single proof accepted compound")
	}
	rootPayload, e := compileCompiledMeshPayload(c, reloaded, 18)
	if e != nil || rootPayload != nil {
		t.Fatal("root references", e)
	}
	child, e := compileCompiledMeshPayload(c, reloaded, 27)
	if e != nil {
		t.Fatal(e)
	}
	blob, ok, e := child.Physical(0)
	if e != nil || !ok || blob.Kind() != PhysicalBox || blob.InputBytes() != 204 || blob.InputSHA256() != "b584c1d4594da4b23dc2f3138057203297dbb1a24ebc2bdeb62544c41e65de0c" {
		t.Fatal("selected child physical bytes", e)
	}
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if noGeometryRequired(ch.TypeRaw) {
			a, e := reloaded.noGeometryBytes(ch)
			b, be := c.noGeometryBytes(ch)
			if e != nil || be != nil || !bytes.Equal(a, b) {
				t.Fatal("retained source mismatch")
			}
		}
	}
	t.Logf("compound originalBytes=%d ledgerBytes=%d nodes=2 selectedChildPayloadBytes=%d nativeBlobBytes=%d", c.InputBytes(), ledger.ProofBytes(), child.OwnBufferBytes(), blob.InputBytes())
}
