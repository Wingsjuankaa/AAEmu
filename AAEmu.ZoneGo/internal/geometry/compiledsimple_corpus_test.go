package geometry

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type compiledSimpleCorpusRow struct {
	Name      string       `json:"name"`
	Kind      PhysicalKind `json:"kind"`
	BlobSHA   string       `json:"blob_sha256"`
	PackSHA   string       `json:"pack_sha256"`
	PackBytes int          `json:"pack_bytes"`
	SourceSHA string       `json:"synthetic_envelope_sha256"`
}

func TestCompiledSimpleOfflineProducer(t *testing.T) {
	root, out := os.Getenv("ZONEGO_SIMPLE_ROOT"), os.Getenv("ZONEGO_SIMPLE_OUT")
	if root == "" || out == "" {
		t.Skip("offline raw primitive producer")
	}
	var evidence []compiledSimpleCorpusRow
	for _, item := range []struct {
		kind PhysicalKind
		sha  string
	}{{PhysicalSphere, "96ca6a5e7c29a60c15515967971cddbc82e79ceabc12575c5f10b5f6707ef1e8"}, {PhysicalCylinder, "c24d78b82b416a6fd27439a05282ca592e18c28f9d2d20bb6e6871e5c9015155"}} {
		name := "kind4"
		if item.kind == PhysicalCylinder {
			name = "kind5"
		}
		blob, e := os.ReadFile(filepath.Join(root, name+".blob"))
		if e != nil || simpleTestSHA(blob) != item.sha {
			t.Fatal("raw source identity", e)
		}
		raw := simplePayloadCGF(t, blob, true)
		path := filepath.Join(t.TempDir(), "synthetic-envelope.cgf")
		if e := os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		base, _ := profiledCatalogFixture(t)
		catalog, e := CompileArchivedPhysicalCatalogV3(base, []PhysicalCatalogSource{{"hybrid/" + name + ".cgf", path, cgfbTestSHA(raw)}})
		if e != nil {
			t.Fatal(e)
		}
		file, e := os.OpenFile(filepath.Join(out, name+".pack"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		_, e = catalog.WriteTo(file)
		closeErr := file.Close()
		if e != nil || closeErr != nil {
			t.Fatal(e, closeErr)
		}
		evidence = append(evidence, compiledSimpleCorpusRow{name, item.kind, item.sha, catalog.InputSHA256(), catalog.InputBytes(), cgfbTestSHA(raw)})
	}
	b, e := json.MarshalIndent(evidence, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(out, "hybrid-evidence.json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestCompiledSimpleConsumerWithoutCGF(t *testing.T) {
	root, evidenceSHA := os.Getenv("ZONEGO_SIMPLE_PACK_ROOT"), os.Getenv("ZONEGO_SIMPLE_EVIDENCE_SHA")
	if root == "" || evidenceSHA == "" {
		t.Skip("compact raw primitive consumer")
	}
	b, e := os.ReadFile(filepath.Join(root, "hybrid-evidence.json"))
	if e != nil || simpleTestSHA(b) != evidenceSHA {
		t.Fatal("evidence identity", e)
	}
	var evidence []compiledSimpleCorpusRow
	if e = json.Unmarshal(b, &evidence); e != nil || len(evidence) != 2 {
		t.Fatal("evidence shape", e)
	}
	for _, item := range evidence {
		catalog, e := LoadArchivedPhysicalCatalogV3(filepath.Join(root, item.Name+".pack"), item.PackSHA)
		if e != nil || catalog.InputBytes() != item.PackBytes {
			t.Fatal("pack identity", e)
		}
		model, _ := catalog.Model(catalog.ModelCount() - 1)
		source, e := model.Source()
		if e != nil || source.SHA256 != catalog.additional[0].proof.sourceSHA || source.Key != "hybrid/"+item.Name+".cgf" || hex.EncodeToString(source.SHA256[:]) != item.SourceSHA {
			t.Fatal("synthetic Node provenance", e)
		}
		if model.SourceStage() != ArchivedPhysicalRawPrimitiveRuntimeUnknown || model.NativeEligibility() != PhysicalNativeEligibilityUnknown {
			t.Fatal("runtime finalizer inferred")
		}
		for slot := 0; slot < 2; slot++ {
			info, e := model.Slot(slot)
			blob, present, pe := model.Physical(slot)
			if e != nil || pe != nil || !info.Present || !present || blob.InputSHA256() != item.BlobSHA || blob.Kind() != item.Kind {
				t.Fatal("compact native source", e, pe)
			}
			if _, e = blob.ShapeSpan(); e != nil {
				t.Fatal(e)
			}
			if _, _, e = blob.SimpleSingleBoxTree(); e != nil {
				t.Fatal(e)
			}
		}
		t.Logf("compact_consumer=%s bytes=%d raw_native_sha=%s runtime_CGF_mounts=0 binding_fixture=synthetic", item.Name, item.PackBytes, item.BlobSHA)
	}
}
