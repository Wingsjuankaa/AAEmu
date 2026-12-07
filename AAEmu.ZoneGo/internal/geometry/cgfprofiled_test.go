package geometry

import (
	"bytes"
	"errors"
	"math"
	"testing"
)

func noGeometryTestEntries() []cgfbTestEntry {
	src := cgfbTestEntries()
	node := append([]byte(nil), src[1].data...)
	copy(node[16:80], make([]byte, 64))
	copy(node[16:80], "ordinary-visual-model")
	mesh := make([]byte, 276)
	cgfbTestPut(mesh, 24, 3)
	cgfbTestPut(mesh, 28, 3)
	cgfbTestPut(mesh, 32, 1)
	cgfbTestPut(mesh, 36, 30)
	root := append([]byte(nil), src[2].data...)
	cgfbTestPut(root, 0x98, 0x1000)
	cgfbTestPut(root, 0x9c, 1)
	cgfbTestPut(root, 0xa0, 5)
	child := make([]byte, 424)
	copy(child[24:], "unselected-physical-name-is-not-a-selector")
	cgfbTestPut(child, 0x98, 0xffffffff)
	subsets := make([]byte, 68)
	cgfbTestPut(subsets, 20, 1)
	cgfbTestPut(subsets, 36, 3)
	cgfbTestPut(subsets, 44, 3)
	export := make([]byte, 20)
	cgfbTestPut(export, 16, 4)
	visual := bytes.Repeat([]byte{0x63, 0x91, 0xab, 0xe7}, 4096)
	return []cgfbTestEntry{{15, 0xcccc000b, 0x823, node}, {14, 0xcccc0000, 0x800, mesh}, {4, 0xcccc0014, 0x800, root}, {5, 0xcccc0014, 0x800, child}, {30, 0xcccc0017, 0x800, subsets}, {31, 0xcccc0015, 1, export}, {32, 0xcccc0016, 0x800, visual}}
}
func noGeometryTestBind(t testing.TB, raw []byte, key string) *CGFProfiledBinding {
	t.Helper()
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	p, e := BindCGFPhysicsProfiled(c, key)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func noGeometryTest744(entries []cgfbTestEntry) []byte {
	old := cgfbTestBuild(entries)
	delta := 4 * len(entries)
	out := make([]byte, len(old)-delta)
	copy(out[:24], old[:24])
	cgfbTestPut(out, 12, 0x744)
	for i := range entries {
		from, to := 24+20*i, 24+16*i
		off := int(catalogWord(old, from+8))
		n := int(catalogWord(old, from+16))
		copy(out[to:to+16], old[from:from+16])
		cgfbTestPut(out, to+8, uint32(off-delta))
		copy(out[off-delta:off-delta+n], old[off:off+n])
		cgfbTestPut(out, off-delta+8, uint32(off-delta))
	}
	return out
}
func TestCGFProfiledNoGeometryExplicitAndCompact(t *testing.T) {
	for _, version := range []uint32{0x744, 0x745} {
		raw := cgfbTestBuild(noGeometryTestEntries())
		if version == 0x744 {
			raw = noGeometryTest744(noGeometryTestEntries())
		}
		c, e := parseCGFOwned(raw)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = BindCGFPhysics(c); !errors.Is(e, ErrCGFBindingProfile) {
			t.Fatal("V1 empty stream gate changed", e)
		}
		p, e := BindCGFPhysicsProfiled(c, "archive/ordinary.cgf")
		if e != nil || p.Profile() != PhysicalModelNoGeometryInitialSimple {
			t.Fatal(e)
		}
		ev, ok := p.NoGeometryEvidence()
		if !ok || ev.SubsetCount != 1 || ev.MaterialRecordVisits != 2 || ev.ExportFlagsRaw != 4 {
			t.Fatal(ev)
		}
		subset, e := p.NoGeometrySubset(0)
		if e != nil || subset.SelectorRaw != 0xffffffff || subset.SelectedMaterial.ID != 5 {
			t.Fatal("root selector replaced child", subset, e)
		}
		for i := 0; i < 4; i++ {
			s, e := p.Slot(i)
			blob, present, pe := p.Physical(i)
			if e != nil || pe != nil || blob != nil || present || s.ArchivedChunkID != 0 || s.Present || s.RegistrationType != 0x1000+uint32(i) {
				t.Fatal("fabricated PhysicalBlob", i)
			}
		}
		compact, e := compileNoGeometryProof(p, "archive/ordinary.cgf")
		if e != nil {
			t.Fatal(e)
		}
		if compact.validated.node != p.Node() || compact.validated.evidence != ev || len(compact.data) >= len(raw) || bytes.Contains(compact.data, bytes.Repeat([]byte{0x63, 0x91, 0xab, 0xe7}, 128)) {
			t.Fatal("compact proof retains visual data or changes provenance")
		}
		copyRaw := append([]byte(nil), compact.data...)
		again, e := parseNoGeometryProofOwned(copyRaw, "archive/ordinary.cgf")
		if e != nil {
			t.Fatal(e)
		}
		projected, e := cgfProfiledSubset(again, again.validated.node, again.validated.evidence, 0)
		if e != nil || projected != subset {
			t.Fatal("compact selector differs", e)
		}
		value := p.Node()
		value.NameRaw[0] ^= 255
		subset.Raw36[0] ^= 255
		if p.Node() == value {
			t.Fatal("mutable Node alias")
		}
		r, _ := p.NoGeometrySubset(0)
		if r == subset {
			t.Fatal("mutable subset alias")
		}
		if _, e = p.NoGeometrySubset(-1); e == nil {
			t.Fatal("negative subset accepted")
		}
	}
	physical := noGeometryTestBind(t, cgfbTestBuild(cgfbTestEntries()), "archive/physical.cgf")
	if physical.Profile() != PhysicalModelEmbeddedStreamsV1 {
		t.Fatal("physical model relabelled")
	}
	if _, ok := physical.NoGeometryEvidence(); ok {
		t.Fatal("physical model got absence evidence")
	}
}
func TestCGFProfiledNoGeometryGenericNegativeGates(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]cgfbTestEntry) []cgfbTestEntry
	}{
		{"negative slot is not exact zero", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[1].data, 0x6c, math.MaxUint32); return e }},
		{"unreferenced physical chunk", func(e []cgfbTestEntry) []cgfbTestEntry { return append(e, cgfbTestEntries()[0]) }},
		{"properties", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[0].data, 0xd8, 1); return e }},
		{"children", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[0].data, 0x58, 1); return e }},
		{"parent", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[0].data, 0x54, 5); return e }},
		{"nonidentity", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[0].data, 0x94, 0x80000000); return e }},
		{"special name", func(e []cgfbTestEntry) []cgfbTestEntry { e[0].data[16] = '$'; return e }},
		{"proxy name", func(e []cgfbTestEntry) []cgfbTestEntry { copy(e[0].data[16:], "PhysicsProxy"); return e }},
		{"mesh flags", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[1].data, 16, 1); return e }},
		{"mesh count", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[1].data, 28, 4); return e }},
		{"subset count budget", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[1].data, 32, 10001); return e }},
		{"missing subsets", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[1].data, 36, 99); return e }},
		{"subset count mismatch", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[4].data, 20, 2); return e }},
		{"subset flags", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[4].data, 16, 1); return e }},
		{"subset range", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[4].data, 32, 3); return e }},
		{"subset vertex range", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[4].data, 44, 4); return e }},
		{"negative MatID", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[4].data, 48, math.MaxUint32); return e }},
		{"MatID out of range retains default", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[4].data, 48, 1); return e }},
		{"child selector1000", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[3].data, 0x98, 0x1000); return e }},
		{"child selector1100", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[3].data, 0x98, 0x1100); return e }},
		{"other unproved selector", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[3].data, 0x98, 0); return e }},
		{"material cycle", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[2].data, 0xa0, 4); return e }},
		{"missing material child", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[2].data, 0xa0, 123); return e }},
		{"child count budget", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[2].data, 0x9c, 65); return e }},
		{"negative child count", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[2].data, 0x9c, math.MaxUint32); return e }},
		{"forced material replacement", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[5].data, 16, 1); return e }},
		{"unknown export bits", func(e []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(e[5].data, 16, 8); return e }},
		{"duplicate export", func(e []cgfbTestEntry) []cgfbTestEntry {
			return append(e, cgfbTestEntry{33, 0xcccc0015, 1, make([]byte, 20)})
		}},
		{"unknown chunk", func(e []cgfbTestEntry) []cgfbTestEntry { e[6].kind = 0xfedcba98; return e }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := cgfbTestBuild(tc.mutate(noGeometryTestEntries()))
			c, e := parseCGFOwned(raw)
			if e != nil {
				t.Fatal("container fixture failed before predicate", e)
			}
			if _, e = BindCGFPhysicsProfiled(c, "archive/ordinary.cgf"); e == nil {
				t.Fatal("unsupported absence accepted")
			}
		})
	}
	for _, key := range []string{"", "x_lod1.cgf", "x_LOD1.cgf", "nul\x00key", string([]byte{255})} {
		c, _ := parseCGFOwned(cgfbTestBuild(noGeometryTestEntries()))
		if _, e := BindCGFPhysicsProfiled(c, key); e == nil {
			t.Fatal("unsafe primary key", key)
		}
	}
	// Root material's direct selector is used when it has no children.
	entries := noGeometryTestEntries()
	cgfbTestPut(entries[2].data, 0x9c, 0)
	cgfbTestPut(entries[2].data, 0x98, 0xffffffff)
	_ = noGeometryTestBind(t, cgfbTestBuild(entries), "generic-renamed-model.cgf")
	for _, id := range []int32{0, -1, math.MinInt32} {
		entries := noGeometryTestEntries()
		entries[0].id = id
		_ = noGeometryTestBind(t, cgfbTestBuild(entries), "generic-name.cgf")
	}
}
func FuzzCGFProfiled(f *testing.F) {
	f.Add(cgfbTestBuild(noGeometryTestEntries()))
	f.Add(cgfbTestBuild(cgfbTestEntries()))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1024*1024 {
			return
		}
		c, e := parseCGFOwned(b)
		if e != nil {
			return
		}
		p, e := BindCGFPhysicsProfiled(c, "archive/primary.cgf")
		if e != nil {
			return
		}
		if p.Profile() == PhysicalModelNoGeometryInitialSimple {
			for i := 0; i < 4; i++ {
				v, ok, e := p.Physical(i)
				if e != nil || ok || v != nil {
					t.Fatal("absence fabricated blob")
				}
			}
			proof, e := compileNoGeometryProof(p, "archive/primary.cgf")
			if e != nil {
				t.Fatal(e)
			}
			if proof.validated.node != p.Node() {
				t.Fatal("evidence changed Node")
			}
		}
	})
}
