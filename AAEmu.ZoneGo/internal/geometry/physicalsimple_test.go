package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func simpleTestBytes(kind PhysicalKind) []byte {
	n := 156
	if kind == PhysicalCylinder {
		n = 176
	}
	b := make([]byte, n)
	binary.LittleEndian.PutUint32(b, 1)
	binary.LittleEndian.PutUint32(b[68:], uint32(kind))
	for at := 4; at < len(b); at++ {
		if at < 68 || at >= 72 {
			b[at] = byte(at*37 + 11)
		}
	}
	return b
}

func simpleTestSHA(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func TestPhysicalSimpleRawLayoutAndBits(t *testing.T) {
	for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
		b := simpleTestBytes(kind)
		for _, off := range []int{4, 72, len(b) - 8} {
			binary.LittleEndian.PutUint32(b[off:], 0x7fc12345)
		}
		binary.LittleEndian.PutUint32(b[76:], 0xff800000)
		binary.LittleEndian.PutUint32(b[len(b)-4:], 0x80000000)
		if kind == PhysicalCylinder {
			binary.LittleEndian.PutUint32(b[104:], 0xffffffff)
		}
		p, err := parsePhysicalSimpleBlobOwned(b)
		if err != nil || p.Kind() != kind || p.InputBytes() != len(b) || p.InputSHA256() != simpleTestSHA(b) {
			t.Fatal("raw stream", err)
		}
		s, err := p.ShapeSpan()
		if err != nil || s.Offset != 72 || s.Size != uint32(len(b)-140) {
			t.Fatal("shape span", s, err)
		}
		want := PhysicalBlobLayout{Metadata: PhysicalSpan{4, 64}, KindWord: PhysicalSpan{68, 4}, SingleTreeBox: PhysicalSpan{72 + s.Size, 64}, SingleTreeWord: PhysicalSpan{uint32(len(b) - 4), 4}}
		if p.Layout() != want || p.IndexBytes() != 0 {
			t.Fatal("no fabricated Box/mesh layout", p.Layout())
		}
		if kind == PhysicalSphere {
			r, e := p.Sphere16Raw()
			if e != nil || !bytes.Equal(r[:], b[72:88]) {
				t.Fatal("sphere bits", e)
			}
			if _, e = p.Cylinder36Raw(); e == nil {
				t.Fatal("wrong typed getter")
			}
		} else {
			r, e := p.Cylinder36Raw()
			if e != nil || !bytes.Equal(r[:], b[72:108]) {
				t.Fatal("cylinder bits", e)
			}
			if _, e = p.Sphere16Raw(); e == nil {
				t.Fatal("wrong typed getter")
			}
		}
		box, tail, e := p.SimpleSingleBoxTree()
		if e != nil || tail != -2147483648 || !bytes.Equal(box[:], b[len(b)-68:len(b)-4]) {
			t.Fatal("raw tree", e)
		}
		meta := p.Metadata64()
		if !bytes.Equal(meta[:], b[4:68]) {
			t.Fatal("opaque metadata")
		}
		if _, e = p.Box64(); e == nil {
			t.Fatal("simple treated as Box")
		}
		if _, _, e = p.SingleBoxTree(); e == nil {
			t.Fatal("old tree getter enlarged")
		}
		if _, e = p.MeshHeader(); e == nil || p.HasVertexMap() || p.HasMaterials() {
			t.Fatal("simple treated as mesh")
		}
		if _, e = parsePhysicalBlobOwned(append([]byte(nil), b...)); !errors.Is(e, ErrPhysicalBlobProfile) {
			t.Fatal("V1 reader enlarged", e)
		}
	}
}

func TestPhysicalSimpleTruncationProfilesAndZero(t *testing.T) {
	for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
		b := simpleTestBytes(kind)
		for n := 0; n < len(b); n++ {
			if p, e := parsePhysicalSimpleBlobOwned(b[:n]); p != nil || !errors.Is(e, ErrPhysicalBlob) {
				t.Fatal("truncation", kind, n, e)
			}
		}
		for _, mutated := range [][]byte{append(append([]byte(nil), b...), 0), append(append([]byte(nil), b...), make([]byte, 4096)...)} {
			if p, e := parsePhysicalSimpleBlobOwned(mutated); p != nil || !errors.Is(e, ErrPhysicalBlob) {
				t.Fatal("strict EOF", e)
			}
		}
		for _, word := range []uint32{0, 2, 0xffffffff} {
			m := append([]byte(nil), b...)
			binary.LittleEndian.PutUint32(m, word)
			if _, e := parsePhysicalSimpleBlobOwned(m); !errors.Is(e, ErrPhysicalBlobProfile) {
				t.Fatal("marker", word, e)
			}
		}
		for _, word := range []uint32{0, 1, 6, 0xffffffff} {
			m := append([]byte(nil), b...)
			binary.LittleEndian.PutUint32(m[68:], word)
			if _, e := parsePhysicalSimpleBlobOwned(m); !errors.Is(e, ErrPhysicalBlobProfile) {
				t.Fatal("kind", word, e)
			}
		}
	}
	for _, p := range []*PhysicalBlob{nil, {}, {kind: PhysicalSphere}, {kind: PhysicalCylinder}, {kind: PhysicalSphere, data: make([]byte, 156)}} {
		if _, e := p.ShapeSpan(); e == nil {
			t.Fatal("zero/span")
		}
		if _, e := p.Sphere16Raw(); e == nil {
			t.Fatal("zero/sphere")
		}
		if _, e := p.Cylinder36Raw(); e == nil {
			t.Fatal("zero/cylinder")
		}
		if _, _, e := p.SimpleSingleBoxTree(); e == nil {
			t.Fatal("zero/tree")
		}
	}
}

func TestPhysicalSimpleOwnedLoadAndSharing(t *testing.T) {
	for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
		raw := simpleTestBytes(kind)
		b := make([]byte, len(raw), len(raw)+100)
		copy(b, raw)
		p, e := parsePhysicalSimpleBlobOwned(b)
		if e != nil || len(p.data) != cap(p.data) || &p.data[0] != &b[0] {
			t.Fatal("owned no-copy clipped", e)
		}
		path := filepath.Join(t.TempDir(), "simple.blob")
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		v, e := LoadPhysicalSimpleBlob(path, simpleTestSHA(raw))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = LoadPhysicalSimpleBlob(path, simpleTestSHA([]byte("wrong"))); e == nil {
			t.Fatal("SHA gate")
		}
		if e = os.WriteFile(path, []byte("changed on disk"), 0600); e != nil {
			t.Fatal(e)
		}
		if v.InputSHA256() != simpleTestSHA(raw) {
			t.Fatal("input changed")
		}
		tree, tail, _ := v.SimpleSingleBoxTree()
		wantTree := tree
		tree[0] ^= 255
		meta := v.Metadata64()
		meta[0] ^= 255
		if v.Metadata64()[0] == meta[0] {
			t.Fatal("metadata alias")
		}
		copied := make([]byte, len(raw))
		if n, err := v.ReadAt(copied, 0); err != nil || n != len(raw) || !bytes.Equal(copied, raw) {
			t.Fatal("reader copy", err)
		}
		copied[0] ^= 255
		if v.data[0] != raw[0] {
			t.Fatal("ReadAt alias")
		}
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for n := 0; n < 64; n++ {
					got, w, e := v.SimpleSingleBoxTree()
					if e != nil || got != wantTree || w != tail {
						t.Error("shared tree", e)
						return
					}
					if kind == PhysicalSphere {
						r, e := v.Sphere16Raw()
						if e != nil || !bytes.Equal(r[:], raw[72:88]) {
							t.Error("shared sphere", e)
							return
						}
						r[0] ^= 255
					} else {
						r, e := v.Cylinder36Raw()
						if e != nil || !bytes.Equal(r[:], raw[72:108]) {
							t.Error("shared cylinder", e)
							return
						}
						r[0] ^= 255
					}
				}
			}()
		}
		wg.Wait()
		if a := testing.AllocsPerRun(100, func() {
			_, _ = v.ShapeSpan()
			_, _, _ = v.SimpleSingleBoxTree()
			if kind == PhysicalSphere {
				_, _ = v.Sphere16Raw()
			} else {
				_, _ = v.Cylinder36Raw()
			}
		}); a != 0 {
			t.Fatal("value getter allocation", a)
		}
	}
}

func TestPhysicalSimpleFrozenRawVectors(t *testing.T) {
	path, expected := os.Getenv("ZONEGO_SIMPLE_VECTORS"), os.Getenv("ZONEGO_SIMPLE_VECTORS_SHA")
	root := os.Getenv("ZONEGO_SIMPLE_ROOT")
	if path == "" || expected == "" || root == "" {
		t.Skip("explicit frozen raw vectors and original blobs")
	}
	b, e := os.ReadFile(path)
	if e != nil || simpleTestSHA(b) != expected {
		t.Fatal("vector SHA", e)
	}
	var corpus struct {
		Cases []struct {
			Name      string
			Synthetic bool
			BlobHex   string `json:"blob_hex"`
			SourceSHA string `json:"source_blob_SHA256"`
			Expected  struct {
				Kind     uint32   `json:"kind_raw"`
				Words    []uint32 `json:"primitive_words_u32"`
				Tree     []uint32 `json:"tree_box_words_u32"`
				Tail     int32    `json:"tree_field50_raw_i32"`
				Metadata string   `json:"descriptor_metadata64_hex"`
				Consumed int      `json:"bytes_consumed"`
			}
		}
	}
	if e = json.Unmarshal(b, &corpus); e != nil || len(corpus.Cases) != 4 {
		t.Fatal("corpus", e)
	}
	for _, v := range corpus.Cases {
		var raw []byte
		if v.Synthetic {
			raw, e = hex.DecodeString(v.BlobHex)
		} else {
			raw, e = os.ReadFile(filepath.Join(root, v.Name[len("retail-"):]+".blob"))
			if e == nil && simpleTestSHA(raw) != v.SourceSHA {
				t.Fatal("original SHA")
			}
		}
		if e != nil {
			t.Fatal(e)
		}
		p, e := parsePhysicalSimpleBlobOwned(raw)
		if e != nil || uint32(p.Kind()) != v.Expected.Kind || p.InputBytes() != v.Expected.Consumed {
			t.Fatal(v.Name, e)
		}
		s, _ := p.ShapeSpan()
		for i, w := range v.Expected.Words {
			if binary.LittleEndian.Uint32(raw[int(s.Offset)+i*4:]) != w {
				t.Fatal("shape word")
			}
		}
		tree, tail, e := p.SimpleSingleBoxTree()
		if e != nil || tail != v.Expected.Tail {
			t.Fatal("tail", e)
		}
		for i, w := range v.Expected.Tree {
			if binary.LittleEndian.Uint32(tree[i*4:]) != w {
				t.Fatal("tree word")
			}
		}
		meta := p.Metadata64()
		if hex.EncodeToString(meta[:]) != v.Expected.Metadata {
			t.Fatal("metadata bits")
		}
	}
}

func FuzzPhysicalSimpleBlob(f *testing.F) {
	f.Add(simpleTestBytes(PhysicalSphere))
	f.Add(simpleTestBytes(PhysicalCylinder))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 4096 {
			return
		}
		owned := append([]byte(nil), b...)
		p, e := parsePhysicalSimpleBlobOwned(owned)
		if e != nil {
			return
		}
		before := sha256.Sum256(p.data)
		if len(p.data) != cap(p.data) {
			t.Fatal("capacity")
		}
		s, e := p.ShapeSpan()
		if e != nil || s.Offset != 72 || int(s.Offset+s.Size+68) != len(b) {
			t.Fatal("span", e)
		}
		tree, _, e := p.SimpleSingleBoxTree()
		if e != nil {
			t.Fatal(e)
		}
		tree[0] ^= 1
		if p.kind == PhysicalSphere {
			r, e := p.Sphere16Raw()
			if e != nil {
				t.Fatal(e)
			}
			r[0] ^= 1
		} else {
			r, e := p.Cylinder36Raw()
			if e != nil {
				t.Fatal(e)
			}
			r[0] ^= 1
		}
		if sha256.Sum256(p.data) != before {
			t.Fatal("mutation")
		}
		if _, e := parsePhysicalBlobOwned(append([]byte(nil), b...)); !errors.Is(e, ErrPhysicalBlobProfile) {
			t.Fatal("V1 enlarged", e)
		}
	})
}
