package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestBoxRayIEEEArchivedBoxCorpus(t *testing.T) {
	path, pack := os.Getenv("AAEMU_BOXRAY_RETAIL_VECTORS"), os.Getenv("AAEMU_BOXRAY_CATALOG")
	if path == "" || pack == "" {
		t.Skip("optional independently derived archived Box64 queries")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	digest := sha256.Sum256(b)
	if expected := os.Getenv("AAEMU_BOXRAY_RETAIL_SHA"); expected == "" || hex.EncodeToString(digest[:]) != expected {
		t.Fatal("retail corpus SHA")
	}
	type expectation struct {
		Status   string     `json:"status"`
		Words    [10]uint32 `json:"output_words_u32"`
		Fraction *uint32    `json:"derived_fraction_word_u32"`
	}
	var corpus struct {
		Schema   int        `json:"schema_version"`
		Key      string     `json:"key"`
		BlobSHA  string     `json:"blob_sha256"`
		BoxWords [16]uint32 `json:"box_words"`
		BoxSHA   string     `json:"box64_sha256"`
		Export   string     `json:"export_sha256"`
		Cases    []struct {
			Name            string     `json:"name"`
			Query           [6]uint32  `json:"query_words"`
			Previous        [10]uint32 `json:"previous"`
			Direct, Reverse expectation
		} `json:"cases"`
	}
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	if corpus.Schema != 1 || len(corpus.Cases) != 21 || corpus.Key != "game/objects/env/01_nuia/001_ncom/proxy_box.cgf" || corpus.Export != "9afe5f9e52bf462450cd3bc7866acf6e97310ca79efea280f2c9d691a684dca3" {
		t.Fatal("retail corpus provenance")
	}
	catalog, e := LoadPhysicalCatalog(pack, "30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0")
	if e != nil {
		t.Fatal(e)
	}
	var blob *PhysicalBlob
	for row := 0; row < catalog.ModelCount(); row++ {
		model, me := catalog.Model(row)
		if me != nil {
			t.Fatal(me)
		}
		info, ie := model.Source()
		if ie != nil {
			t.Fatal(ie)
		}
		if info.Key == corpus.Key {
			var present bool
			blob, present, e = model.Physical(0)
			if e != nil || !present {
				t.Fatal(e, present)
			}
			break
		}
	}
	if blob == nil || blob.Kind() != PhysicalBox || blob.InputSHA256() != corpus.BlobSHA {
		t.Fatal("archived box identity")
	}
	box, e := blob.Box64()
	if e != nil {
		t.Fatal(e)
	}
	boxDigest := sha256.Sum256(box[:])
	if hex.EncodeToString(boxDigest[:]) != corpus.BoxSHA {
		t.Fatal("archived Box64 SHA")
	}
	for i, want := range corpus.BoxWords {
		if binary.LittleEndian.Uint32(box[i*4:]) != want {
			t.Fatal("archived Box64 words")
		}
	}
	for _, c := range corpus.Cases {
		f := func(i int) float32 { return math.Float32frombits(c.Query[i]) }
		in := BoxRayIEEEInput{Box64: box, Origin: Vec3{f(0), f(1), f(2)}, Delta: Vec3{f(3), f(4), f(5)}}
		r, hit, e := IntersectBoxRayIEEELab(in)
		if e != nil || hit != (c.Direct.Status == "hit") {
			t.Fatal(c.Name, hit, e)
		}
		if hit {
			if r.RawOutputWords() != c.Direct.Words || !r.FractionDerived || c.Direct.Fraction == nil || math.Float32bits(r.DerivedFraction) != *c.Direct.Fraction {
				t.Fatal("direct archived leaf", c.Name, r)
			}
		} else if r != (BoxRayIEEEResult{}) {
			t.Fatal("miss output policy", c.Name, r)
		}
		out, rhit, re := IntersectRayBoxIEEEInOutLab(in, c.Previous)
		if re != nil || rhit != hit || out != c.Reverse.Words {
			t.Fatal("reverse archived leaf", c.Name, out, rhit, re)
		}
	}
	again, e := blob.Box64()
	if e != nil || again != box {
		t.Fatal("shared box mutated", e)
	}
}
