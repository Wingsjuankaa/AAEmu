package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"testing"
)

func materialEffectsTableLab(t *testing.T, surfaces, material string) *SourceMaterialSurfacesLab {
	t.Helper()
	p, h := sourceSurfaceTestFileLab(t, surfaces)
	c, err := LoadFreshSurfaceCatalogLab(p, h)
	if err != nil {
		t.Fatal(err)
	}
	p, h = sourceSurfaceTestFileLab(t, material)
	m, err := LoadSourceMaterialSurfacesLab(p, h, c)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func materialEffectsBlobLab(materials [3]byte) *PhysicalBlob {
	p := meshRayTestBlob(false, true)
	copy(p.data[p.layout.Materials.Offset:], materials[:])
	return p
}

func TestMeshMaterialEffectsOriginalObstacleAndPartFiltersLab(t *testing.T) {
	path := os.Getenv("ZONEGO_OBSTACLE_CGF")
	if path == "" {
		t.Skip("optional original obstacle CGF corpus not supplied")
	}
	c, err := LoadCGF(path, "359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8")
	if err != nil {
		t.Fatal(err)
	}
	chunk, err := cgfBindingFind(c, 33)
	if err != nil {
		t.Fatal(err)
	}
	body, err := cgfBindingChunk(c, chunk, 0xcccc0018, 0x800)
	if err != nil || len(body) < 40 || binary.LittleEndian.Uint32(body[16:]) != 110301 || len(body) < 110341 {
		t.Fatal("original physical chunk framing", len(body), err)
	}
	stream := body[40:110341]
	hash := sha256.Sum256(stream)
	if hex.EncodeToString(hash[:]) != "d6bdf9c857078488b3cef2376df4b33cc490eedcd7b096bbdfdcfe8821c3f5f8" {
		t.Fatal("original physical stream identity")
	}
	blob, err := parsePhysicalBlobOwned(stream)
	if err != nil {
		t.Fatal(err)
	}
	header, _ := blob.MeshHeader()
	if header.VertexCount != 967 || header.TriangleCount != 1724 {
		t.Fatal(header)
	}
	material, err := LoadSourceMaterialSurfacesLab("testdata/aa10-obstacle-material-source.mtl", originalObstacleMaterialSHA, sourceSurfaceFixtureLab(t))
	if err != nil {
		t.Fatal(err)
	}
	effects, err := ProjectMeshMaterialEffectsLab(blob, material)
	if err != nil || effects != (MeshMaterialEffectsLab{BreakableIndex: -1}) {
		t.Fatal(effects, err)
	}
	flags, known := material.RootFlagsRaw()
	if !known || flags != 0x80100 || flags&0x2000 != 0 {
		t.Fatal("original root flags used by brush material setter", flags, known)
	}
	// Compose the real mesh/material inputs under EXPLICIT fresh child branch
	// controls. ModelFlags=0 and successful installation are not inferred from
	// the CGF or this test. Current registry/life/path qualification stays open.
	for _, disabled := range []bool{false, true} {
		part := ProjectCompoundPrimaryPartFlagsLab(CompoundPrimaryFlagsInputLab{
			PriorRequestFlags: 0x1fdff, StatObjFlags: effects.StatObjFlagsOR,
			BreakageDisabled: disabled, ChildName: "proxy",
		})
		final, err := ProjectBrushMaterialPartFlagsLab(part.Stored, 0x20000008, material)
		if err != nil || !DecodeRayPartMasksLab(0x2048f).Matches(final) {
			t.Fatal("source material falsely removed ray-selected bit", part, final, err)
		}
	}
	if sha256.Sum256(stream) != hash {
		t.Fatal("shared original stream mutated")
	}
}

func TestMeshMaterialEffectsUsedEntriesAndAtomicRejectionLab(t *testing.T) {
	surfaces := `<SurfaceTypes><SurfaceType name="mat_default"><Physics/></SurfaceType><SurfaceType name="x"><Physics breakable_id="2" vehicle_only_collisions="1" break_energy="1"/></SurfaceType><SurfaceType name="unknown"/></SurfaceTypes>`
	m := materialEffectsTableLab(t, surfaces, `<Material MtlFlags="256"><SubMaterials><Material MtlFlags="0" SurfaceType="x"/><Material MtlFlags="0" SurfaceType="unknown"/></SubMaterials></Material>`)
	p := materialEffectsBlobLab([3]byte{0, 5, 0}) //5 uses entry0; entry1 is not consumed.
	before := sha256.Sum256(p.data)
	got, err := ProjectMeshMaterialEffectsLab(p, m)
	if err != nil || got != (MeshMaterialEffectsLab{StatObjFlagsOR: 0x180, BreakableIndex: 2}) {
		t.Fatal(got, err)
	}
	for _, tc := range []struct {
		blob *PhysicalBlob
		mtl  *SourceMaterialSurfacesLab
	}{
		{nil, m}, {p, nil}, {meshRayTestBlob(false, false), m},
		{materialEffectsBlobLab([3]byte{0, 1, 0}), m},
		{materialEffectsBlobLab([3]byte{0, 128, 0}), m},
	} {
		got, err := ProjectMeshMaterialEffectsLab(tc.blob, tc.mtl)
		if !errors.Is(err, ErrFreshSurfaceFlagsLab) || got != (MeshMaterialEffectsLab{}) {
			t.Fatal("failed projection leaked accumulated effects", got, err)
		}
	}
	if sha256.Sum256(p.data) != before {
		t.Fatal("shared mesh changed")
	}
	if n := testing.AllocsPerRun(50, func() {
		if _, err := ProjectMeshMaterialEffectsLab(p, m); err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatal("per-query material copies", n)
	}
}

func TestCompoundPrimaryFlagsOriginalOrderedBranchesLab(t *testing.T) {
	for _, tc := range []struct {
		in      CompoundPrimaryFlagsInputLab
		request uint32
		stored  uint32
	}{
		{CompoundPrimaryFlagsInputLab{}, 0x18fff, 0x18fff},
		{CompoundPrimaryFlagsInputLab{PriorRequestFlags: 0x20002, BreakageDisabled: true}, 0x20002, 2},
		{CompoundPrimaryFlagsInputLab{StatObjFlags: 0x80}, 0x40, 0x40},
		{CompoundPrimaryFlagsInputLab{StatObjFlags: 0x180, ModelFlags: 0x400}, 0x800040, 0x800040},
		{CompoundPrimaryFlagsInputLab{StatObjFlags: 0x100}, 0x818fff, 0x818fff},
		{CompoundPrimaryFlagsInputLab{HasPlayerCollisionChild: true, ChildName: "proxy"}, 0x18ffd, 0x18ffd},
		{CompoundPrimaryFlagsInputLab{HasPlayerCollisionChild: true, ChildName: "colltype_player"}, 2, 2},
		{CompoundPrimaryFlagsInputLab{HasPlayerCollisionChild: true, ChildName: "colltype_player_extra"}, 0x18ffd, 0x18ffd},
		{CompoundPrimaryFlagsInputLab{HasPlayerCollisionChild: true, ChildName: "COLLTYPE_PLAYER"}, 0x18ffd, 0x18ffd},
		{CompoundPrimaryFlagsInputLab{HasPlayerCollisionChild: true, ChildName: "colltype_player", ModelFlags: 0x400}, 0, 0},
		{CompoundPrimaryFlagsInputLab{PriorRequestFlags: 0x1fdff, BreakageDisabled: true, ModelFlags: 0x400}, 0x1fdfd, 0x1fdfd},
	} {
		got := ProjectCompoundPrimaryPartFlagsLab(tc.in)
		if got != (PrimaryPartFlagsLab{Request: tc.request, Stored: tc.stored}) {
			t.Fatal(tc, got)
		}
	}
}

func TestBrushMaterialPartFlagsAllEntriesAndResetBeforeANDLab(t *testing.T) {
	surfaces := `<SurfaceTypes><SurfaceType name="mat_default"><Physics/></SurfaceType><SurfaceType name="plain"><Physics/></SurfaceType><SurfaceType name="vehicle"><Physics vehicle_only_collisions="1"/></SurfaceType></SurfaceTypes>`
	m := materialEffectsTableLab(t, surfaces, `<Material MtlFlags="256"><SubMaterials><Material MtlFlags="0" SurfaceType="plain"/><Material MtlFlags="0" SurfaceType="vehicle"/></SubMaterials></Material>`)
	// Only plain is used by the mesh, but the override checks both table IDs.
	effects, err := ProjectMeshMaterialEffectsLab(materialEffectsBlobLab([3]byte{}), m)
	if err != nil || effects.StatObjFlagsOR != 0 {
		t.Fatal(effects, err)
	}
	got, err := ProjectBrushMaterialPartFlagsLab(0x18fff, 0x400000, m)
	if err != nil || got != 0 || DecodeRayPartMasksLab(0x2048f).Matches(got) {
		t.Fatal("override ignored unused surface or applied reset after AND", got, err)
	}
	if got, err := ProjectBrushMaterialPartFlagsLab(2, 0, nil); !errors.Is(err, ErrFreshSurfaceFlagsLab) || got != 0 {
		t.Fatal("unknown override silently preserved flags", got, err)
	}
}

func TestSourceRootFlagsAndOriginalOverridePreserveFlagsLab(t *testing.T) {
	var absent *SourceMaterialSurfacesLab
	if _, known := absent.RootFlagsRaw(); known {
		t.Fatal("nil source flags became known")
	}
	m, err := LoadSourceMaterialSurfacesLab("testdata/aa10-obstacle-material-source.mtl", originalObstacleMaterialSHA, sourceSurfaceFixtureLab(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ stored, brush, expected uint32 }{{0x1fdff, 0, 0x1fdff}, {0, 0x400000, 0xa}, {0x18fff, 0x400000, 0xa}, {0x40, 0x400000, 0xa}, {2, 0, 2}} {
		got, err := ProjectBrushMaterialPartFlagsLab(tc.stored, tc.brush, m)
		if err != nil || got != tc.expected {
			t.Fatal(tc, got, err)
		}
	}
}
