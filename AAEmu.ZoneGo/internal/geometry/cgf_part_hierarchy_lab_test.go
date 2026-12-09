package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"testing"
)

func hierarchyTestEntriesLab() []cgfbTestEntry {
	var entries []cgfbTestEntry
	for _, e := range cgfbTestEntries() {
		if e.id != 7 { //The old binding fixture intentionally contains an unreferenced decoy.
			entries = append(entries, e)
		}
	}
	var root, mesh []byte
	for _, e := range entries {
		if e.id == 15 {
			root = e.data
		}
		if e.id == 14 {
			mesh = e.data
		}
	}
	cgfbTestPut(root, 0x58, 2)
	cgfbTestPut(root, 0x68, 0x33800000) //Raw nonidentity matrix word, never normalized by reader.
	cgfbTestPut(mesh, 0x6c, 0)
	for i, name := range []string{"proxy", "$LOD1 original-name"} {
		n := append([]byte(nil), root...)
		clear(n[16:80])
		copy(n[16:80], name)
		cgfbTestPut(n, 0x50, uint32(101+100*i))
		cgfbTestPut(n, 0x54, 15)
		cgfbTestPut(n, 0x58, 0)
		m := append([]byte(nil), mesh...)
		if i == 0 {
			cgfbTestPut(m, 0x6c, 13)
		}
		entries = append(entries, cgfbTestEntry{int32(100 + 100*i), 0xcccc000b, 0x823, n}, cgfbTestEntry{int32(101 + 100*i), 0xcccc0000, 0x800, m})
	}
	return entries
}

func hierarchyTestInspectLab(t *testing.T, entries []cgfbTestEntry) (*CGF, *CGFPartHierarchyLab) {
	t.Helper()
	c, err := parseCGFOwned(cgfbTestBuild(entries))
	if err != nil {
		t.Fatal(err)
	}
	h, err := InspectCGFPartHierarchyLab(c)
	if err != nil {
		t.Fatal(err)
	}
	return c, h
}

func TestCGFPartHierarchyOriginalObstaclePreservesProxyLODsAndSharedBlobLab(t *testing.T) {
	path := os.Getenv("ZONEGO_OBSTACLE_CGF")
	if path == "" {
		t.Skip("optional original obstacle CGF corpus not supplied")
	}
	h, err := LoadCGFPartHierarchyLab(path, "359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8")
	if err != nil || h.NodeCount() != 4 || h.PartCount() != 1 {
		t.Fatal(h, err)
	}
	for row, id := range []int32{25, 35, 44, 53} {
		n, err := h.Node(row)
		if err != nil || n.NodeChunk.ID != id || n.MaterialID != 5 || n.Properties.Size != 0 || n.MatrixRaw16Bits[9] != 3023813934 || n.MatrixRaw16Bits[6] != 876330286 {
			t.Fatal("actual source Node/matrix/property words", row, n, err)
		}
		if row > 0 && (n.ParentID != 25 || n.ChildCount != 0) {
			t.Fatal("actual parent/child edge", n)
		}
		if row > 1 && (!bytes.HasPrefix(n.NameRaw[:], []byte("$LOD")) || n.SlotIDs != [4]int32{}) {
			t.Fatal("LOD was discarded or assigned proxy geometry", n)
		}
	}
	info, blob, err := h.Part(0)
	if err != nil || info.NodeRow != 1 || info.Slot != 0 || info.PhysicalChunk.ID != 33 || info.Stream.Size != 110301 || blob.Kind() != PhysicalTriMesh {
		t.Fatal(info, err)
	}
	if hex.EncodeToString(info.StreamSHA256[:]) != "d6bdf9c857078488b3cef2376df4b33cc490eedcd7b096bbdfdcfe8821c3f5f8" || &blob.data[0] != &h.source.data[info.Stream.Offset] {
		t.Fatal("original shared stream identity/ownership", info)
	}
	m, err := LoadSourceMaterialSurfacesLab("testdata/aa10-obstacle-material-source.mtl", originalObstacleMaterialSHA, sourceSurfaceFixtureLab(t))
	if err != nil {
		t.Fatal(err)
	}
	effects, err := ProjectMeshMaterialEffectsLab(blob, m)
	if err != nil || effects != (MeshMaterialEffectsLab{BreakableIndex: -1}) {
		t.Fatal("actual hierarchy part did not reach original material projection", effects, err)
	}
	if _, err := InspectCGFCompiledCompound(h.source); !errors.Is(err, ErrCGFCompiledCompoundProfile) {
		t.Fatal("the existing strict profile was silently widened", err)
	}
}

func TestCGFPartHierarchySourceOrderMatricesPropertiesAndSlotsLab(t *testing.T) {
	entries := hierarchyTestEntriesLab()
	for i := range entries {
		if entries[i].id == 100 {
			cgfbTestPut(entries[i].data, 0xd8, 4)
			entries[i].data = append(entries[i].data, []byte{'r', 'a', 'w', 0}...)
			cgfbTestPut(entries[i].data, 0x64, 0x7fc01234) //Raw NaN payload is data, not a usable pose.
		}
	}
	// File order is intentionally different from sorted chunk-ID order.
	entries[0], entries[len(entries)-2] = entries[len(entries)-2], entries[0]
	c, h := hierarchyTestInspectLab(t, entries)
	before := sha256.Sum256(c.data)
	var previous uint32
	for row := 0; row < h.NodeCount(); row++ {
		n, err := h.Node(row)
		if err != nil || row > 0 && n.NodeChunk.TableRow <= previous {
			t.Fatal("source table order", row, n, err)
		}
		previous = n.NodeChunk.TableRow
		if n.NodeChunk.ID == 100 {
			if n.MatrixRaw16Bits[0] != 0x7fc01234 || n.Properties.Size != 4 {
				t.Fatal(n)
			}
			var prop [4]byte
			if _, err := h.ReadSourceAt(prop[:], int64(n.Properties.Offset)); err != nil || string(prop[:]) != "raw\x00" {
				t.Fatal(prop, err)
			}
		}
	}
	root, err := h.RootRow()
	if err != nil {
		t.Fatal(err)
	}
	n, err := h.Node(int(root))
	if err != nil || n.NodeChunk.ID != 15 || n.ChildCount != 2 {
		t.Fatal("root is not inferred from ordinal0", n, err)
	}
	if sha256.Sum256(c.data) != before {
		t.Fatal("indexing mutated original source")
	}
}

func TestCGFPartHierarchyRejectsBrokenGraphAndBindingsAtomicallyLab(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int32
		edit func([]byte)
	}{
		{"missing_parent", 100, func(b []byte) { cgfbTestPut(b, 0x54, 9999) }},
		{"second_root", 100, func(b []byte) { cgfbTestPut(b, 0x54, 0xffffffff) }},
		{"self_cycle", 100, func(b []byte) { cgfbTestPut(b, 0x54, 100) }},
		{"child_count", 15, func(b []byte) { cgfbTestPut(b, 0x58, 1) }},
		{"mesh_reference", 100, func(b []byte) { cgfbTestPut(b, 0x50, 9999) }},
		{"material_reference", 100, func(b []byte) { cgfbTestPut(b, 0x5c, 9999) }},
		{"physical_reference", 101, func(b []byte) { cgfbTestPut(b, 0x6c, 9999) }},
		{"signed_slot", 101, func(b []byte) { cgfbTestPut(b, 0x6c, 0xffffffff) }},
		{"physical_range", 13, func(b []byte) { cgfbTestPut(b, 16, 0x7fffffff) }},
		{"physical_marker", 13, func(b []byte) { cgfbTestPut(b, 40, 2) }},
		{"property_range", 100, func(b []byte) { cgfbTestPut(b, 0xd8, 8) }},
		{"name_termination", 100, func(b []byte) { copy(b[16:80], bytes.Repeat([]byte{'x'}, 64)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := hierarchyTestEntriesLab()
			for i := range entries {
				if entries[i].id == tc.id {
					tc.edit(entries[i].data)
				}
			}
			c, err := parseCGFOwned(cgfbTestBuild(entries))
			if err != nil {
				t.Fatal("fixture container failed before hierarchy gate", err)
			}
			if h, err := InspectCGFPartHierarchyLab(c); err == nil || h != nil {
				t.Fatal("published partial hierarchy", h, err)
			}
		})
	}
	entries := hierarchyTestEntriesLab()
	entries = append(entries, cgfbTestEntry{9999, 0xcccc0018, 0x800, append([]byte(nil), entries[0].data...)})
	c, err := parseCGFOwned(cgfbTestBuild(entries))
	if err != nil {
		t.Fatal(err)
	}
	if h, err := InspectCGFPartHierarchyLab(c); err == nil || h != nil {
		t.Fatal("unreferenced physics silently omitted", h, err)
	}
}

func TestCGFPartHierarchySharesAliasedStreamsAndDetachedMetadataLab(t *testing.T) {
	entries := hierarchyTestEntriesLab()
	for i := range entries {
		if entries[i].id == 201 {
			cgfbTestPut(entries[i].data, 0x6c, 13)
		}
	}
	_, h := hierarchyTestInspectLab(t, entries)
	a, pa, err := h.Part(0)
	if err != nil {
		t.Fatal(err)
	}
	b, pb, err := h.Part(1)
	if err != nil || h.PartCount() != 2 || a.NodeRow == b.NodeRow || pa != pb {
		t.Fatal("shared physical chunk copied per Node", a, b, err)
	}
	n, _ := h.Node(0)
	n.NameRaw[0], n.MatrixRaw16Bits[0] = 'X', 0
	a.StreamSHA256[0] ^= 0xff
	unchanged, _ := h.Node(0)
	info, _, _ := h.Part(0)
	if unchanged.NameRaw[0] == 'X' || unchanged.MatrixRaw16Bits[0] == 0 || info.StreamSHA256 == a.StreamSHA256 {
		t.Fatal("returned metadata aliases source")
	}
	var buf [4]byte
	if n := testing.AllocsPerRun(50, func() {
		if _, err := h.Node(0); err != nil {
			panic(err)
		}
		if _, _, err := h.Part(0); err != nil {
			panic(err)
		}
		if _, err := h.ReadSourceAt(buf[:], 0); err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatal("read-only getters allocate", n)
	}
}

func TestCGFPartHierarchyAbsentAndOutOfRangeAreErrorsLab(t *testing.T) {
	var absent *CGFPartHierarchyLab
	if absent.NodeCount() != 0 || absent.PartCount() != 0 || absent.SourceSHA256() != [32]byte{} {
		t.Fatal("nil source fabricated metadata")
	}
	if _, err := absent.RootRow(); err == nil {
		t.Fatal("nil root became known")
	}
	if h, err := InspectCGFPartHierarchyLab(nil); err == nil || h != nil {
		t.Fatal(h, err)
	}
	_, h := hierarchyTestInspectLab(t, hierarchyTestEntriesLab())
	for _, row := range []int{-1, h.NodeCount()} {
		if _, err := h.Node(row); !errors.Is(err, ErrCGFPartHierarchyLab) {
			t.Fatal(row, err)
		}
	}
	for _, row := range []int{-1, h.PartCount()} {
		if _, _, err := h.Part(row); !errors.Is(err, ErrCGFPartHierarchyLab) {
			t.Fatal(row, err)
		}
	}
}
