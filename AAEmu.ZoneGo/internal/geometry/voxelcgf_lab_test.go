package geometry

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unsafe"
)

func voxelCGFTestWrap(t testing.TB, raw []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	if _, e := w.Write(raw); e != nil {
		t.Fatal(e)
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(raw))), b.Bytes()...)
}

func voxelCGFTestIndex(t testing.TB, blocks ...[]byte) (*CompiledObjectCell, *CompiledPlacements) {
	t.Helper()
	payload := voxelCloudVoxel(0x24, int32(len(blocks)), blocks...)
	// A parent cloud gives the selected child nonzero node/file offsets.
	root := compiledNodeFixture(1, voxelCloudCloud(-1), compiledNodeFixture(0, payload))
	c, e := parseCompiledCellOwned(placementCellFixture(0, 0, root))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsVoxelArchiveLab(c)
	if e != nil {
		t.Fatal(e)
	}
	return c, p
}

func TestVoxelBlockCGFSyntheticContainersAndProvenance(t *testing.T) {
	// These are raw synthetic CGFs, not captured voxel output or physical meshes.
	a, b := cgfTestFixture(0x744), cgfTestFixture(0x745)
	blocks := [][]byte{voxelCGFTestWrap(t, a), voxelCGFTestWrap(t, b)}
	cell, p := voxelCGFTestIndex(t, blocks...)
	for i, raw := range [][]byte{a, b} {
		c, v, e := DecodeVoxelBlockCGFLab(p, 1, i, cgfTestSHA(blocks[i]), cgfTestSHA(raw))
		if e != nil || c == nil || !bytes.Equal(c.data, raw) || c.InputSHA256() != cgfTestSHA(raw) || c.ChunkCount() != 3 {
			t.Fatal(i, e)
		}
		rec, _ := p.Record(1)
		span, _ := p.VoxelBlockSpan(1, i)
		if v.SourceCellSHA256 != cell.inputSHA || v.SourceCellBytes != uint32(len(cell.data)) || v.PlacementRow != 1 || v.Record != rec || v.Block != span || v.BlockFileOffset != rec.FileOffset+4+span.Data.BodyOffset || v.DeclaredCGFBytes != uint32(len(raw)) || v.BlockSHA256 != sha256.Sum256(blocks[i]) || v.CGFSHA256 != sha256.Sum256(raw) {
			t.Fatal("provenance", v)
		}
		if v.Record.Node != 1 || v.Block.Index != uint32(i) || v.BlockFileOffset <= v.Record.FileOffset {
			t.Fatal("node/slot context")
		}
		if len(c.data) != cap(c.data) {
			t.Fatal("output not capacity clipped")
		}
		parent := uintptr(unsafe.Pointer(&cell.data[0]))
		child := uintptr(unsafe.Pointer(&c.data[0]))
		if child >= parent && child < parent+uintptr(len(cell.data)) {
			t.Fatal("output retains source buffer")
		}
		for n := 0; n < c.ChunkCount(); n++ {
			r, _ := c.Chunk(n)
			got, _ := c.CopyChunk(n)
			if !bytes.Equal(got, raw[r.Offset:r.Offset+r.Size]) {
				t.Fatal("raw container semantics changed")
			}
			if len(got) > 0 {
				got[0] ^= 255
				again, _ := c.CopyChunk(n)
				if bytes.Equal(got, again) {
					t.Fatal("mutable chunk alias")
				}
			}
		}
	}
	// Block hashes are contextual: block0 SHA cannot authorize block1.
	if c, v, e := DecodeVoxelBlockCGFLab(p, 1, 1, cgfTestSHA(blocks[0]), cgfTestSHA(b)); c != nil || v != (VoxelBlockCGFProvenance{}) || !errors.Is(e, ErrVoxelBlockCGF) {
		t.Fatal("cross-block SHA", e)
	}
}

func TestVoxelBlockCGFStrictStreamHashesAndFailureAtomicity(t *testing.T) {
	raw := cgfTestFixture(0x745)
	good := voxelCGFTestWrap(t, raw)
	goodSHA := cgfTestSHA(raw)
	bad := func(name string, blob []byte, inputSHA, outputSHA string) {
		t.Helper()
		_, p := voxelCGFTestIndex(t, blob)
		c, v, e := DecodeVoxelBlockCGFLab(p, 1, 0, inputSHA, outputSHA)
		if c != nil || v != (VoxelBlockCGFProvenance{}) || !errors.Is(e, ErrVoxelBlockCGF) {
			t.Fatalf("%s accepted/partial: %v", name, e)
		}
	}
	for _, h := range []string{"", "00", strings.Repeat("z", 64), strings.Repeat("0", 64)} {
		bad("input SHA", good, h, goodSHA)
		bad("output SHA", good, cgfTestSHA(good), h)
	}
	cases := map[string][]byte{"zero": nil, "typeword_only": {1, 2, 3, 4}, "raw_CGF": raw, "trailing": append(append([]byte(nil), good...), 0), "multistream": append(append([]byte(nil), good...), good[4:]...), "checksum_short": append([]byte(nil), good[:len(good)-1]...)}
	for name, n := range map[string]uint32{"zero_declared": 0, "too_short_CGF": 19, "giant_declared": MaxCGFBytes + 1, "minus1": uint32(len(raw) - 1), "plus1": uint32(len(raw) + 1), "signed_negative_declared": 0xffffffff} {
		b := append([]byte(nil), good...)
		binary.LittleEndian.PutUint32(b, n)
		cases[name] = b
	}
	corrupt := append([]byte(nil), good...)
	corrupt[len(corrupt)-1] ^= 1
	cases["checksum_bit"] = corrupt
	var deflated bytes.Buffer
	fw, _ := flate.NewWriter(&deflated, flate.DefaultCompression)
	_, _ = fw.Write(raw)
	_ = fw.Close()
	cases["raw_deflate"] = append(binary.LittleEndian.AppendUint32(nil, uint32(len(raw))), deflated.Bytes()...)
	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	_, _ = gw.Write(raw)
	_ = gw.Close()
	cases["gzip"] = append(binary.LittleEndian.AppendUint32(nil, uint32(len(raw))), gz.Bytes()...)
	invalid := append([]byte(nil), raw...)
	invalid[0] = 'X'
	cases["decoded_not_CGF"] = voxelCGFTestWrap(t, invalid)
	oversized := make([]byte, MaxVoxelCGFBlockBytes+1)
	binary.LittleEndian.PutUint32(oversized, uint32(len(raw)))
	cases["compressed_input_budget"] = oversized
	for name, b := range cases {
		t.Run(name, func(t *testing.T) { bad(name, b, cgfTestSHA(b), goodSHA) })
	}
	// Correct output SHA still must pass the raw CGF parser, not merely a codec.
	bad("invalid CGF authorized by its own SHA", cases["decoded_not_CGF"], cgfTestSHA(cases["decoded_not_CGF"]), cgfTestSHA(invalid))
	_, p := voxelCGFTestIndex(t, good)
	for _, q := range []*CompiledPlacements{nil, {}, p} {
		for _, indices := range [][2]int{{-1, 0}, {1, -1}, {999, 0}, {0, 0}, {1, 999}} {
			c, v, e := DecodeVoxelBlockCGFLab(q, indices[0], indices[1], cgfTestSHA(good), goodSHA)
			if c != nil || v != (VoxelBlockCGFProvenance{}) || !errors.Is(e, ErrVoxelBlockCGF) {
				t.Fatal("nil/index/type", indices, e)
			}
		}
	}
	// Flags without a count and explicit zero/negative counts contain no blocks.
	for _, record := range [][]byte{voxelCloudVoxel(0, 0), voxelCloudVoxel(32, 0), voxelCloudVoxel(32, -1)} {
		_, q := voxelCloudIndex(t, record, 0)
		c, v, e := DecodeVoxelBlockCGFLab(q, 0, 0, cgfTestSHA(good), goodSHA)
		if c != nil || v != (VoxelBlockCGFProvenance{}) || e == nil {
			t.Fatal("fabricated empty-block output")
		}
	}
}

func TestVoxelBlockCGFOwnedOutputAndConcurrentSource(t *testing.T) {
	raw := cgfTestFixture(0x745)
	blob := voxelCGFTestWrap(t, raw)
	cell, p := voxelCGFTestIndex(t, blob)
	c, prov, e := DecodeVoxelBlockCGFLab(p, 1, 0, cgfTestSHA(blob), cgfTestSHA(raw))
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for n := 0; n < 4; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 12; i++ {
				x, v, e := DecodeVoxelBlockCGFLab(p, 1, 0, cgfTestSHA(blob), cgfTestSHA(raw))
				if e != nil || v != prov || x.InputSHA256() != c.InputSHA256() {
					t.Error("shared decoder", e)
					return
				}
				r, _ := x.CopyChunk(0)
				r[0] ^= 1
			}
		}()
	}
	wg.Wait()
	if sha256.Sum256(cell.data) != cell.inputSHA {
		t.Fatal("source mutated")
	}
	// Private test-only mutation demonstrates separate output ownership. Public
	// APIs never expose the source slice; no supported caller can make this write.
	for i := range cell.data {
		cell.data[i] = 0
	}
	p = nil
	cell = nil
	runtime.GC()
	if !bytes.Equal(c.data, raw) || c.InputSHA256() != cgfTestSHA(raw) {
		t.Fatal("output depends on source lifetime/content")
	}
	runtime.KeepAlive(c)
}

func TestVoxelBlockCGFRetailSealedCellCorpus(t *testing.T) {
	path, cellSHA, corpusPath := os.Getenv("ZONEGO_VOXEL_CGF_CELL"), os.Getenv("ZONEGO_VOXEL_CGF_CELL_SHA"), os.Getenv("ZONEGO_VOXEL_CGF_CORPUS")
	if path == "" || cellSHA == "" || corpusPath == "" {
		t.Skip("explicit sealed original cell and frozen dataset corpus")
	}
	b, e := os.ReadFile(corpusPath)
	if e != nil || cgfTestSHA(b) != "9fb626acd7a315f7a8254bdfc7cea328cccce3cdf96a355ff62ccdbd45a1d432" {
		t.Fatal("dataset corpus SHA", e)
	}
	var corpus struct {
		Records []struct {
			CellSHA      string `json:"source_cell_SHA256_reused_not_recomputed"`
			Node         uint32 `json:"node_row"`
			RecordOffset uint32 `json:"record_file_offset"`
			Block        int    `json:"block_index"`
			FileOffset   uint32 `json:"source_file_offset"`
			InputSHA     string `json:"input_SHA256"`
			OutputSHA    string `json:"output_SHA256"`
			OutputBytes  int    `json:"output_bytes"`
			CGF          struct {
				Magic    string `json:"magic_hex"`
				FileType uint32 `json:"file_type_raw"`
				Version  uint32 `json:"version_raw"`
				Table    uint32 `json:"table_offset"`
				Count    int    `json:"chunk_count"`
				Chunks   []struct {
					Row     uint32 `json:"table_row"`
					Type    uint32 `json:"type_raw"`
					Version uint32 `json:"version_raw"`
					ID      int32  `json:"id_i32"`
					Offset  uint32 `json:"offset"`
					Bytes   uint32 `json:"bytes"`
					SHA     string `json:"raw_SHA256"`
				} `json:"chunks"`
			} `json:"CGF"`
		} `json:"records"`
	}
	if e = json.Unmarshal(b, &corpus); e != nil || len(corpus.Records) != 419 {
		t.Fatal("dataset419", e)
	}
	cell, e := LoadCompiledObjectCell(path, cellSHA)
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacementsVoxelArchiveLab(cell)
	if e != nil {
		t.Fatal(e)
	}
	checked := 0
	for _, want := range corpus.Records {
		if want.CellSHA != cellSHA {
			continue
		}
		row := -1
		for i := 0; i < p.RecordCount(); i++ {
			r, _ := p.Record(i)
			if r.FileOffset == want.RecordOffset && r.Node == want.Node {
				row = i
				break
			}
		}
		if row < 0 {
			t.Fatal("original placement absent")
		}
		c, v, e := DecodeVoxelBlockCGFLab(p, row, want.Block, want.InputSHA, want.OutputSHA)
		if e != nil {
			t.Fatal(e)
		}
		if c.InputSHA256() != want.OutputSHA || c.InputBytes() != want.OutputBytes || c.ChunkCount() != want.CGF.Count || v.BlockFileOffset != want.FileOffset || v.Record.Node != want.Node || v.SourceCellSHA256 != cell.inputSHA {
			t.Fatal("original metadata", v)
		}
		h := c.Header()
		if hex.EncodeToString(h.Magic[:]) != want.CGF.Magic || h.FileType != want.CGF.FileType || h.Version != want.CGF.Version || h.TableOffset != want.CGF.Table {
			t.Fatal("original header")
		}
		for _, a := range want.CGF.Chunks {
			found := false
			for i := 0; i < c.ChunkCount(); i++ {
				r, _ := c.Chunk(i)
				if r.TableRow == a.Row {
					got, _ := c.ChunkSHA256(i)
					if r.TypeRaw != a.Type || r.VersionRaw != a.Version || r.ID != a.ID || r.Offset != a.Offset || r.Size != a.Bytes || got != a.SHA {
						t.Fatal("original chunk", a.Row)
					}
					found = true
					break
				}
			}
			if !found {
				t.Fatal("original chunk absent")
			}
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no original records for selected cell")
	}
	t.Logf("original verified cell blocks=%d; all raw CGF chunks match independent Python; no Physics admission", checked)
}

func FuzzVoxelBlockCGFLab(f *testing.F) {
	a, b := cgfTestFixture(0x744), cgfTestFixture(0x745)
	f.Add(voxelCGFTestWrap(f, a), cgfTestSHA(a))
	f.Add(voxelCGFTestWrap(f, b), cgfTestSHA(b))
	f.Add([]byte{}, cgfTestSHA(a))
	f.Fuzz(func(t *testing.T, blob []byte, outputSHA string) {
		if len(blob) > 4096 || len(outputSHA) > 128 {
			return
		}
		// Fuzz-only work cap prevents repeated64MiB allocations. Unit tests cover
		// the public64MiB declaration bound and all strict checksum/EOF branches.
		if len(blob) >= 4 && binary.LittleEndian.Uint32(blob) > 1024*1024 {
			return
		}
		before := sha256.Sum256(blob)
		cell, p := voxelCGFTestIndex(t, blob)
		sourceSHA := cell.inputSHA
		a, pa, ea := DecodeVoxelBlockCGFLab(p, 1, 0, cgfTestSHA(blob), outputSHA)
		b, pb, eb := DecodeVoxelBlockCGFLab(p, 1, 0, cgfTestSHA(blob), outputSHA)
		if (ea == nil) != (eb == nil) || pa != pb {
			t.Fatal("nondeterministic")
		}
		if ea != nil {
			if a != nil || b != nil || pa != (VoxelBlockCGFProvenance{}) {
				t.Fatal("partial failure")
			}
		} else if a == nil || b == nil || a.InputSHA256() != strings.ToLower(outputSHA) || !bytes.Equal(a.data, b.data) || len(a.data) != cap(a.data) {
			t.Fatal("invalid success")
		}
		if sha256.Sum256(blob) != before || sha256.Sum256(cell.data) != sourceSHA {
			t.Fatal("input mutation")
		}
	})
}
