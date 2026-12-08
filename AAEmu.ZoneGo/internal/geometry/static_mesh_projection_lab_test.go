package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"testing"
)

func staticProjectionTestFrames() [4]PhysicalFrameIEEE {
	var frames [4]PhysicalFrameIEEE
	for i := range frames {
		frames[i] = PhysicalFrameIEEE{Position: Vec3{5, 5, 0}, Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
	}
	return frames
}

// Build a tiny complete CGF containing the exact binding IDs, not retail data.
func staticProjectionTestSources(t *testing.T, withLOD ...bool) ([]byte, map[string]any, StaticMeshProjectionSpecLab) {
	t.Helper()
	blob := append([]byte(nil), meshRayTestBlob(true, true).data...)
	binary.LittleEndian.PutUint32(blob[84:], 32)
	digest := sha256.Sum256(blob)
	physical := make([]byte, 40+len(blob))
	copy(physical[40:], blob)
	binary.LittleEndian.PutUint32(physical[16:], uint32(len(blob)))
	mesh, node := make([]byte, 276), make([]byte, 220)
	binary.LittleEndian.PutUint32(mesh[0x6c:], 33)
	binary.LittleEndian.PutUint32(node[0x50:], 34)
	binary.LittleEndian.PutUint32(node[0x54:], 0xffffffff)
	matrix := [12]uint32{math.Float32bits(1), 0, 0, 0, 0, math.Float32bits(1), 0, 0, 0, 0, math.Float32bits(1), 0}
	for i, at := range [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c} {
		binary.LittleEndian.PutUint32(node[at:], matrix[i])
	}
	chunks := [][]byte{physical, mesh, node}
	ids := []uint32{33, 34, 35}
	boundParent := int32(-1)
	nodes := []any{}
	if len(withLOD) > 0 && withLOD[0] {
		root, lod := append([]byte(nil), node...), append([]byte(nil), node...)
		binary.LittleEndian.PutUint32(node[0x54:], 25)
		binary.LittleEndian.PutUint32(lod[0x54:], 25)
		chunks = append(chunks, root, lod)
		ids = append(ids, 25, 44)
		boundParent = 25
		nodes = append(nodes, map[string]any{"id": 25, "mesh_id": 34, "parent_id": -1, "matrix34_bits": matrix}, map[string]any{"id": 44, "mesh_id": 34, "parent_id": 25, "matrix34_bits": matrix})
	}
	nodes = append(nodes, map[string]any{"id": 35, "mesh_id": 34, "parent_id": boundParent, "matrix34_bits": matrix})
	tableEnd := 24 + 20*len(chunks)
	total := tableEnd
	for _, chunk := range chunks {
		total += len(chunk)
	}
	raw := make([]byte, total)
	copy(raw, "CryTek\x00\x00")
	put := func(at int, v uint32) { binary.LittleEndian.PutUint32(raw[at:], v) }
	put(8, 0xffff0000)
	put(12, 0x745)
	put(16, 20)
	put(20, uint32(len(chunks)))
	at := tableEnd
	for i, c := range chunks {
		kind, version := uint32(0xcccc0018), uint32(0x800)
		if i == 1 {
			kind = 0xcccc0000
		}
		if i >= 2 {
			kind, version = 0xcccc000b, 0x823
		}
		for j, v := range []uint32{kind, version, uint32(at), ids[i]} {
			binary.LittleEndian.PutUint32(c[j*4:], v)
			put(24+i*20+j*4, v)
		}
		put(24+i*20+16, uint32(len(c)))
		copy(raw[at:], c)
		at += len(c)
	}
	families := make([]any, 0, 4)
	for i, f := range staticProjectionTestFrames() {
		position := [][]uint32{{math.Float32bits(f.Position.X), math.Float32bits(f.Position.X)}, {math.Float32bits(f.Position.Y), math.Float32bits(f.Position.Y)}, {0, 0}}
		basis := make([][]uint32, 9)
		for j, v := range f.Basis {
			basis[j] = []uint32{math.Float32bits(v), math.Float32bits(v)}
		}
		policy, cpu := "compiled_simple_identity", "scalar"
		if i >= 2 {
			policy = "compiled_compound_Node"
		}
		if i%2 == 1 {
			cpu = "packed"
		}
		families = append(families, map[string]any{"policy": policy, "CPU_normalization": cpu, "frame_intervals_bits": map[string]any{"position": position, "basis": basis, "scale": []uint32{math.Float32bits(1), math.Float32bits(1)}}})
	}
	witness := map[string]any{"schema": "row197-all-triangle-XY-disc-source-witness-v1", "blob_SHA256": hex.EncodeToString(digest[:]),
		"source_geometry":  map[string]any{"kind": 1, "vertices": 9, "triangles": 3, "flags": 32},
		"transform_source": map[string]any{"record": map[string]any{"record_row": 197}, "nodes": nodes}, "families": families}
	spec := StaticMeshProjectionSpecLab{Binding: [5]uint32{197, 33, 35, 34, 0}, Vertices: 9, Triangles: 3, BlobSHA256: hex.EncodeToString(digest[:]), SceneSHA256: hex.EncodeToString(make([]byte, 32))}
	return raw, witness, spec
}

func staticProjectionTestLoad(t *testing.T, raw []byte, witness map[string]any, spec StaticMeshProjectionSpecLab) (*StaticMeshProjectionLab, error) {
	t.Helper()
	path := t.TempDir()
	cgf, frames := filepath.Join(path, "source.cgf"), filepath.Join(path, "frames.json")
	if err := os.WriteFile(cgf, raw, 0600); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(witness)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(frames, body, 0600); err != nil {
		t.Fatal(err)
	}
	c, f := sha256.Sum256(raw), sha256.Sum256(body)
	spec.CGFSHA256, spec.FrameSourceSHA256 = hex.EncodeToString(c[:]), hex.EncodeToString(f[:])
	return LoadStaticMeshProjectionLab(cgf, frames, spec)
}

func TestStaticMeshProjectionAllFacesFramesAndConservativeContact(t *testing.T) {
	raw, w, spec := staticProjectionTestSources(t)
	p, err := staticProjectionTestLoad(t, raw, w, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.triangles) != 3 || len(p.vertices[0]) != 9 || len(p.materials) != 3 || p.materials[0] != 11 || p.triangles[0] != [3]uint32{2, 1, 0} {
		t.Fatal("source map/material/coverage changed")
	}
	for _, q := range []struct {
		a, b Vec2
		r    float64
		want StaticSeparationLab
	}{
		{Vec2{5.8, 5.8}, Vec2{5.9, 5.9}, .1, StaticSeparationUnknownLab}, // not a 1/1024-grid input; never rounded into acceptance
		{Vec2{5.75, 5.75}, Vec2{5.875, 5.875}, .1, StaticEnclosuresSeparatedLab},
		{Vec2{5.25, 5.25}, Vec2{5.25, 5.25}, 0, StaticEnclosureOverlapLab},
		{Vec2{4, 5.5}, Vec2{7, 5.5}, 0, StaticEnclosureOverlapLab},
		{Vec2{4, 4}, Vec2{5, 5}, 0, StaticEnclosureOverlapLab},
		{Vec2{5.5, 4.5}, Vec2{5.5, 4.5}, .5, StaticEnclosureOverlapLab},
		{Vec2{5.5, 4.5}, Vec2{5.5, 4.5}, .499, StaticEnclosuresSeparatedLab},
		{Vec2{3000, 5}, Vec2{3001, 5}, .1, StaticSeparationUnknownLab},
	} {
		if got := p.separateSegment(q.a, q.b, q.r); got != q.want {
			t.Fatalf("query %+v got %v", q, got)
		}
		if got := p.separateSegment(q.b, q.a, q.r); got != q.want {
			t.Fatalf("reverse %+v got %v", q, got)
		}
	}
	// A later frame can block even when the first three are separated.
	frames := staticProjectionTestFrames()
	frames[3].Position = Vec3{6, 6, 0}
	blob, err := parsePhysicalBlobOwned(append([]byte(nil), meshRayTestBlob(true, true).data...))
	if err != nil {
		t.Fatal(err)
	}
	later, err := compileStaticMeshProjectionLab(blob, frames, p.scene, p.binding)
	if err != nil {
		t.Fatal(err)
	}
	if later.separateSegment(Vec2{6.25, 6.25}, Vec2{6.25, 6.25}, 0) != StaticEnclosureOverlapLab {
		t.Fatal("later frame omitted")
	}
	frames[0].Basis = [9]float32{}
	if _, err := compileStaticMeshProjectionLab(blob, frames, p.scene, p.binding); err == nil {
		t.Fatal("XY degenerate accepted")
	}
	// Face1 has material0; it still blocks. A face beyond face0 must be tested.
	shifted := append([]byte(nil), blob.data...)
	for i := 3; i < 6; i++ {
		for axis := 0; axis < 2; axis++ {
			at := int(blob.layout.Vertices.Offset) + i*12 + axis*4
			v := math.Float32frombits(binary.LittleEndian.Uint32(shifted[at:]))
			binary.LittleEndian.PutUint32(shifted[at:], math.Float32bits(v+2))
		}
	}
	shiftedBlob, err := parsePhysicalBlobOwned(shifted)
	if err != nil {
		t.Fatal(err)
	}
	allFaces, err := compileStaticMeshProjectionLab(shiftedBlob, staticProjectionTestFrames(), p.scene, p.binding)
	if err != nil {
		t.Fatal(err)
	}
	if allFaces.separateSegment(Vec2{7.25, 7.25}, Vec2{7.25, 7.25}, 0) != StaticEnclosureOverlapLab {
		t.Fatal("material0/later face omitted")
	}
	frames = staticProjectionTestFrames()
	frames[0].Position.X = math.SmallestNonzeroFloat32
	// The actual transformed first vertex is off-grid, with no quantization fallback.
	if _, err := compileStaticMeshProjectionLab(blob, frames, p.scene, p.binding); err == nil {
		t.Fatal("off-grid vertex accepted")
	}
}

func TestStaticMeshProjectionRejectsSourceBindingAndFrameChanges(t *testing.T) {
	// Original LOD siblings are verified but are not ancestors of bound Node35.
	lodRaw, lodWitness, lodSpec := staticProjectionTestSources(t, true)
	if _, err := staticProjectionTestLoad(t, lodRaw, lodWitness, lodSpec); err != nil {
		t.Fatalf("valid LOD source rejected: %v", err)
	}
	lodWitness["transform_source"].(map[string]any)["nodes"].([]any)[1].(map[string]any)["parent_id"] = 35
	if _, err := staticProjectionTestLoad(t, lodRaw, lodWitness, lodSpec); err == nil {
		t.Fatal("LOD parent mismatch accepted")
	}
	changes := []func([]byte, map[string]any, *StaticMeshProjectionSpecLab){
		func(_ []byte, _ map[string]any, s *StaticMeshProjectionSpecLab) { s.Binding[0]++ },
		func(_ []byte, _ map[string]any, s *StaticMeshProjectionSpecLab) {
			s.BlobSHA256 = hex.EncodeToString(make([]byte, 32))
		},
		func(_ []byte, w map[string]any, _ *StaticMeshProjectionSpecLab) { w["schema"] = "different" },
		func(_ []byte, w map[string]any, _ *StaticMeshProjectionSpecLab) {
			w["families"] = w["families"].([]any)[:3]
		},
		func(_ []byte, w map[string]any, _ *StaticMeshProjectionSpecLab) {
			w["families"].([]any)[3] = w["families"].([]any)[0]
		},
		func(_ []byte, w map[string]any, _ *StaticMeshProjectionSpecLab) {
			w["families"].([]any)[0].(map[string]any)["frame_intervals_bits"].(map[string]any)["scale"] = []uint32{0x3f800000, 0x3f800001}
		},
		func(_ []byte, w map[string]any, _ *StaticMeshProjectionSpecLab) {
			w["transform_source"].(map[string]any)["record"].(map[string]any)["record_row"] = 198
		},
		func(_ []byte, w map[string]any, _ *StaticMeshProjectionSpecLab) {
			w["transform_source"].(map[string]any)["nodes"].([]any)[0].(map[string]any)["parent_id"] = 25
		},
		func(raw []byte, _ map[string]any, _ *StaticMeshProjectionSpecLab) {
			at := binary.LittleEndian.Uint32(raw[24+20+8:])
			binary.LittleEndian.PutUint32(raw[int(at)+0x6c:], 32)
		},
	}
	for i, change := range changes {
		raw, w, spec := staticProjectionTestSources(t)
		change(raw, w, &spec)
		if p, err := staticProjectionTestLoad(t, raw, w, spec); err == nil || p != nil {
			t.Fatalf("change %d accepted", i)
		}
	}
	// The file hashes themselves are checked, not just the embedded provenance.
	raw, w, spec := staticProjectionTestSources(t)
	dir := t.TempDir()
	cgf, frames := filepath.Join(dir, "cgf"), filepath.Join(dir, "frames")
	body, _ := json.Marshal(w)
	if err := os.WriteFile(cgf, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(frames, body, 0600); err != nil {
		t.Fatal(err)
	}
	spec.CGFSHA256 = hex.EncodeToString(make([]byte, 32))
	spec.FrameSourceSHA256 = spec.CGFSHA256
	if _, err := LoadStaticMeshProjectionLab(cgf, frames, spec); err == nil {
		t.Fatal("unchecked file hashes")
	}
	c := sha256.Sum256(raw)
	spec.CGFSHA256 = hex.EncodeToString(c[:])
	if _, err := LoadStaticMeshProjectionLab(cgf, frames, spec); err == nil {
		t.Fatal("unchecked frame file hash")
	}
}

func TestStaticMeshProjectionDistanceLowerBoundLargeEdges(t *testing.T) {
	// Compare the rounded implementation against exact rational arithmetic,
	// including non-dyadic division and the largest admitted integer products.
	for _, v := range [][3]staticProjectionPointLab{
		{{1, 1}, {0, 0}, {3, 2}}, {{1 << 20, 1 << 20}, {0, 0}, {1 << 21, (1 << 21) - 1}},
		{{0, 1}, {0, 0}, {1 << 21, 1}}, {{17, -29}, {-100, -100}, {400, 311}},
	} {
		p, a, b := v[0], v[1], v[2]
		dx, dy := int64(b.x)-int64(a.x), int64(b.y)-int64(a.y)
		vx, vy := int64(p.x)-int64(a.x), int64(p.y)-int64(a.y)
		norm, dot := dx*dx+dy*dy, vx*dx+vy*dy
		var want *big.Rat
		if dot <= 0 || norm == 0 {
			want = new(big.Rat).SetInt64(vx*vx + vy*vy)
		} else if dot >= norm {
			x, y := int64(p.x)-int64(b.x), int64(p.y)-int64(b.y)
			want = new(big.Rat).SetInt64(x*x + y*y)
		} else {
			cross := big.NewInt(vx*dy - vy*dx)
			want = new(big.Rat).SetFrac(new(big.Int).Mul(cross, cross), big.NewInt(norm))
		}
		want.Quo(want, new(big.Rat).SetInt64(1<<20))
		got := new(big.Rat).SetFloat64(staticProjectionPointDistanceLowerLab(p, a, b))
		if got.Sign() < 0 || got.Cmp(want) > 0 {
			t.Fatalf("lower bound exceeded exact rational for %+v", v)
		}
	}
}

func TestStaticMeshProjectionRefinesOnlyExactPartAndPreservesCoverage(t *testing.T) {
	fixture := staticFixture()
	row := fixture["records"].([]any)[0].(map[string]any)
	row["record_row"] = 197
	part := row["parts"].([]any)[0].(map[string]any)
	part["physical_id"], part["node_id"], part["mesh_id"] = 33, 35, 34
	body, _ := json.Marshal(fixture)
	sha := sha256.Sum256(body)
	path := filepath.Join(t.TempDir(), "scene.json")
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	sceneSpec := StaticSceneSpecLab{SHA256: hex.EncodeToString(sha[:]), Records: 2, Parts: 1, WorldMin: Vec2{0, 0}, WorldMax: Vec2{10, 10}}
	raw, w, spec := staticProjectionTestSources(t)
	spec.SceneSHA256 = sceneSpec.SHA256
	p, err := staticProjectionTestLoad(t, raw, w, spec)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := LoadCompiledStaticSceneWithProjectionsLab(path, sceneSpec, []*StaticMeshProjectionLab{p})
	if err != nil {
		t.Fatal(err)
	}
	from, to := Vec2{5.75, 5.75}, Vec2{5.875, 5.875}
	if got := scene.SeparateSegment(scene.Identity(), from, to, .1); got != StaticEnclosuresSeparatedLab {
		t.Fatalf("refined separation %v", got)
	}
	legacy, err := LoadCompiledStaticSceneLab(path, sceneSpec)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.SeparateSegment(legacy.Identity(), from, to, .1) != StaticEnclosureOverlapLab {
		t.Fatal("legacy AABB path changed")
	}
	for _, bad := range []*StaticMeshProjectionLab{nil, {scene: [32]byte{}, binding: p.binding}, {scene: p.scene, binding: [5]uint32{197, 33, 35, 34, 1}}} {
		if _, err := LoadCompiledStaticSceneWithProjectionsLab(path, sceneSpec, []*StaticMeshProjectionLab{bad}); err == nil {
			t.Fatal("projection source/binding mismatch accepted")
		}
	}
	if _, err := LoadCompiledStaticSceneWithProjectionsLab(path, sceneSpec, []*StaticMeshProjectionLab{p, p}); err == nil {
		t.Fatal("multiple refinements")
	}
	outside := *p
	outside.max.x = 7 * 1024
	if _, err := LoadCompiledStaticSceneWithProjectionsLab(path, sceneSpec, []*StaticMeshProjectionLab{&outside}); err == nil {
		t.Fatal("projection outside coarse enclosure accepted")
	}
	// The refined part cannot erase another part whose original AABB overlaps.
	other := map[string]any{}
	for k, v := range part {
		other[k] = v
	}
	other["physical_id"] = 99
	row["parts"] = []any{part, other}
	body, _ = json.Marshal(fixture)
	sha = sha256.Sum256(body)
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	sceneSpec.SHA256, sceneSpec.Parts = hex.EncodeToString(sha[:]), 2
	spec.SceneSHA256 = sceneSpec.SHA256
	p, err = staticProjectionTestLoad(t, raw, w, spec)
	if err != nil {
		t.Fatal(err)
	}
	scene, err = LoadCompiledStaticSceneWithProjectionsLab(path, sceneSpec, []*StaticMeshProjectionLab{p})
	if err != nil {
		t.Fatal(err)
	}
	if scene.SeparateSegment(scene.Identity(), from, to, .1) != StaticEnclosureOverlapLab {
		t.Fatal("another part was omitted")
	}
}
