package geometry

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"runtime"
	"sync"
	"testing"
)

// Offsets here come from the native caller/header parameter lineage, not from
// the production accessor constant. Body begins after the type word.
func voxelMaterialNamesFixture(flags byte) ([]byte, [32][64]byte) {
	record := voxelCloudVoxel(flags, 0)
	var names [32][64]byte
	for slot := range names {
		for j := range names[slot] {
			names[slot][j] = byte(17*slot + j)
		}
		copy(record[4+0x10047+64*slot:], names[slot][:])
	}
	// Old mistaken body10020 starts39 bytes early; ensure it cannot pass by
	// finding an accidentally identical prefix in the opaque dense header.
	for i := 0; i < 0x27; i++ {
		record[4+0x10020+i] = 0xee
	}
	return record, names
}
func TestCompiledVoxelMaterialNamesLabNativeBodyBoundary(t *testing.T) {
	if CompiledVoxelMaterialNamesBodyOffset != 0x10047 || CompiledVoxelMaterialNameBytes != 64 || CompiledVoxelMaterialNameCount != 32 || CompiledVoxelMaterialNamesBodyOffset+CompiledVoxelMaterialNameCount*CompiledVoxelMaterialNameBytes != 0x10847 {
		t.Fatal("native parameter/body conversion")
	}
	raw, want := voxelMaterialNamesFixture(0x20)
	prefix := voxelCloudCloud(-1)
	suffix := placementBrushFixture(0, 0)
	cell, p := voxelCloudIndex(t, bytes.Join([][]byte{prefix, raw, suffix}, nil), 1)
	before := sha256.Sum256(cell.data)
	rec, e := p.Record(1)
	if e != nil || rec.Kind != 6 || rec.Bytes != uint32(len(raw)) {
		t.Fatal(rec, e)
	}
	for slot := range want {
		got, e := p.VoxelMaterialNameRawLab(1, slot)
		if e != nil || got != want[slot] || !bytes.Equal(got[:], cell.data[int(rec.FileOffset)+4+0x10047+slot*64:int(rec.FileOffset)+4+0x10047+(slot+1)*64]) {
			t.Fatal("native-body span", slot, got, e)
		}
	}
	if before != sha256.Sum256(cell.data) || p.IndexBytes() != 24 {
		t.Fatal("input/index mutation")
	}
}
func TestCompiledVoxelMaterialNamesLabRawTerminationAndPresence(t *testing.T) {
	for _, flags := range []byte{0, 0x20, 0xff} {
		raw, _ := voxelMaterialNamesFixture(flags)
		var want [4][64]byte
		copy(want[0][:], []byte("__default__"))
		want[1][63] = 0xa5 // empty CString with opaque nonzero suffix
		for i := range want[2] {
			want[2][i] = 0xff
		} // no terminator, preserved rather than fabricated
		want[3][0] = 0x80
		want[3][1] = 0
		want[3][2] = 0xfe
		for slot := range want {
			copy(raw[4+0x10047+64*slot:], want[slot][:])
		}
		_, p := voxelCloudIndex(t, raw, 0)
		for slot := range want {
			got, e := p.VoxelMaterialNameRawLab(0, slot)
			if e != nil || got != want[slot] {
				t.Fatal("raw/empty/suffix/NUL semantics changed", flags, slot, e)
			}
		}
		got, _ := p.VoxelMaterialNameRawLab(0, 2)
		if bytes.IndexByte(got[:], 0) != -1 {
			t.Fatal("invented terminator")
		}
	}
}
func TestCompiledVoxelMaterialNamesLabErrorsAndTruncation(t *testing.T) {
	raw, _ := voxelMaterialNamesFixture(0x20)
	_, p := voxelCloudIndex(t, append(raw, voxelCloudCloud(-1)...), 0)
	for _, x := range []struct{ row, index int }{{-1, 0}, {2, 0}, {int(^uint(0) >> 1), 0}, {1, 0}, {0, -1}, {0, 32}, {0, int(^uint(0) >> 1)}} {
		got, e := p.VoxelMaterialNameRawLab(x.row, x.index)
		if got != ([64]byte{}) || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("row/type/index bounds", x, e)
		}
	}
	for _, p := range []*CompiledPlacements{nil, {}, {cell: &CompiledObjectCell{}}} {
		if got, e := p.VoxelMaterialNameRawLab(0, 0); got != ([64]byte{}) || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("nil/zero-value", e)
		}
	}
	for _, end := range []int{4, 4 + 0x27, 4 + 0x10047 - 1, 4 + 0x10047 + 63, 4 + 0x10847 - 1, 4 + CompiledVoxelHeaderBytes - 1, len(raw) - 1} {
		cell, e := parseCompiledCellOwned(placementCellFixture(0, 0, compiledNodeFixture(0, bytes.Clone(raw[:end]))))
		if e != nil {
			continue
		}
		if p, e := IndexCompiledPlacementsVoxelArchiveLab(cell); p != nil || !errors.Is(e, ErrCompiledPlacements) {
			t.Fatal("truncated header/blockcount admitted", end, e)
		}
	}
	// An empty payload is a valid index with no rows, not a truncated voxel.
	_, empty := voxelCloudIndex(t, nil, 0)
	if got, e := empty.VoxelMaterialNameRawLab(0, 0); got != ([64]byte{}) || !errors.Is(e, ErrCompiledPlacements) {
		t.Fatal("empty valid index has no name row", e)
	}
	// Keep the old profiles closed to type6; this accessor adds no parser path.
	cell, e := parseCompiledCellOwned(placementCellFixture(0, 0, compiledNodeFixture(0, raw)))
	if e != nil {
		t.Fatal(e)
	}
	if old, e := IndexCompiledPlacements(cell); old != nil || !errors.Is(e, ErrCompiledPlacements) {
		t.Fatal("old profile broadened", e)
	}
}

var voxelMaterialNameSink [64]byte

func TestCompiledVoxelMaterialNamesLabSharingLifetimeAndZeroAlloc(t *testing.T) {
	raw, want := voxelMaterialNamesFixture(0x20)
	cell, p := voxelCloudIndex(t, raw, 0)
	before := sha256.Sum256(cell.data)
	if n := testing.AllocsPerRun(100, func() {
		var e error
		voxelMaterialNameSink, e = p.VoxelMaterialNameRawLab(0, 31)
		if e != nil {
			panic(e)
		}
	}); n != 0 {
		t.Fatal("getter allocation", n)
	}
	a, _ := p.VoxelMaterialNameRawLab(0, 31)
	a[0] ^= 255
	b, _ := p.VoxelMaterialNameRawLab(0, 31)
	if b != want[31] || sha256.Sum256(cell.data) != before {
		t.Fatal("returned value aliases owner")
	}
	cell = nil
	runtime.GC()
	var wg sync.WaitGroup
	for n := 0; n < 4; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < 100; k++ {
				i := k % 32
				got, e := p.VoxelMaterialNameRawLab(0, i)
				if e != nil || got != want[i] {
					t.Error("shared immutable name value", e)
					return
				}
			}
		}()
	}
	wg.Wait()
}
func FuzzCompiledVoxelMaterialNamesLab(f *testing.F) {
	f.Add([]byte("raw_name\x00suffix"), 0, 0)
	f.Add(bytes.Repeat([]byte{255}, 64), 31, 0)
	f.Add([]byte{}, 32, 0)
	f.Add([]byte{0}, -1, 1)
	f.Fuzz(func(t *testing.T, input []byte, index, row int) {
		if len(input) > 1024 {
			return
		}
		raw, _ := voxelMaterialNamesFixture(0x20)
		var want [64]byte
		copy(want[:], input)
		if index >= 0 && index < 32 {
			copy(raw[4+0x10047+64*index:], want[:])
		}
		cell, p := voxelCloudIndex(t, append(raw, voxelCloudCloud(-1)...), 0)
		before := sha256.Sum256(cell.data)
		got, e := p.VoxelMaterialNameRawLab(row, index)
		if row != 0 || index < 0 || index >= 32 {
			if got != ([64]byte{}) || !errors.Is(e, ErrCompiledPlacements) {
				t.Fatal("invalid row/index published", e)
			}
		} else if e != nil || got != want {
			t.Fatal("raw slot/provenance", got, want, e)
		}
		if sha256.Sum256(cell.data) != before {
			t.Fatal("input mutation")
		}
	})
}
