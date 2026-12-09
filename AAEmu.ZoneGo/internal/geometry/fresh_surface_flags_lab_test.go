package geometry

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const originalSurfaceSHA = "806662e89eafa0d7abf9167bccdb52e8ed6a7ec969ad84e4b4fc56362ae4881a"
const originalObstacleMaterialSHA = "f242cdc39dde57f02a32a059805188fc430ba7f7f4d7dad17e0f77a1c12d560b"

func sourceSurfaceFixtureLab(t *testing.T) *FreshSurfaceCatalogLab {
	t.Helper()
	c, err := LoadFreshSurfaceCatalogLab("testdata/aa10-obstacle-surface-source.xml", originalSurfaceSHA)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sourceSurfaceTestFileLab(t *testing.T, text string) (string, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "source.xml")
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(text))
	return p, hex.EncodeToString(h[:])
}

func TestFreshSurfaceFlagsOriginalObstacleSourceLab(t *testing.T) {
	c := sourceSurfaceFixtureLab(t)
	if c.Count() != 41 || fmt.Sprintf("%x", c.SourceSHA256()) != originalSurfaceSHA {
		t.Fatal("source identity/count", c.Count())
	}
	rock, found := c.LookupExact("mat_rock")
	if !found || rock.NativeID != 115 || rock.TypeFlags != 0 || !rock.PhysicsFlagsKnown || rock.PhysicsFlags != 3 {
		t.Fatal("original source rock flags", rock, found)
	}
	byID, found := c.LookupID(115)
	if !found || byID != rock {
		t.Fatal("name to registered ID", byID)
	}
	def, found := c.LookupID(0)
	if !found || def.Name != "mat_default" || def.PhysicsFlagsKnown {
		t.Fatal("missing Physics is not a World zero default", def)
	}
	rock.TypeFlags, rock.Name = 8, "mutated copy"
	unchanged, _ := c.LookupExact("mat_rock")
	if unchanged.TypeFlags != 0 || unchanged.Name != "mat_rock" {
		t.Fatal("returned value aliased shared catalog")
	}
	for _, name := range []string{"", "MAT_ROCK", "missing"} {
		if _, found := c.LookupExact(name); found {
			t.Fatal("unknown name silently resolved", name)
		}
	}
	for _, id := range []uint16{1, 99, 140, 255, 65535} {
		if _, found := c.LookupID(id); found {
			t.Fatal("unqualified ID silently resolved", id)
		}
	}
}

func TestFreshSurfaceFlagsOriginalIntegerWordLab(t *testing.T) {
	// Explicit numeric source controls, not retail observations. Default may
	// occur later in XML; the register counter does not allocate an ID for it.
	text := `<SurfaceTypes><SurfaceType name="x"><Physics pierceability="7" breakable_id="2" break_energy="125" no_collide="1" vehicle_only_collisions="1" can_shatter="1"/></SurfaceType><SurfaceType name="mat_default"/><SurfaceType name="y"><Physics/></SurfaceType></SurfaceTypes>`
	p, h := sourceSurfaceTestFileLab(t, text)
	c, err := LoadFreshSurfaceCatalogLab(p, h)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := c.LookupExact("x")
	y, _ := c.LookupExact("y")
	if x.NativeID != 100 || x.TypeFlags != 0x1c || !x.PhysicsFlagsKnown || x.PhysicsFlags != 0x30407 || y.NativeID != 101 || !y.PhysicsFlagsKnown || y.PhysicsFlags != 0 {
		t.Fatal(x, y)
	}
	text = `<SurfaceTypes><SurfaceType name="mat_default"/><SurfaceType name="x"><Physics breakable_id="2147483647" pierceability="-1"/></SurfaceType></SurfaceTypes>`
	p, h = sourceSurfaceTestFileLab(t, text)
	c, err = LoadFreshSurfaceCatalogLab(p, h)
	if err != nil {
		t.Fatal(err)
	}
	x, _ = c.LookupExact("x")
	if x.PhysicsFlags != 0xffffffff {
		t.Fatal("original word wraps/ORs, no invented nibble clamp", x)
	}
}

func TestFreshSurfaceFlagsRejectAmbiguousAndUnknownSourceLab(t *testing.T) {
	valid := `<SurfaceTypes><SurfaceType name="mat_default"/><SurfaceType name="x"><Physics/></SurfaceType></SurfaceTypes>`
	cases := []string{
		`<Wrong/>`, `<SurfaceTypes/>`, `<SurfaceTypes><SurfaceType name="x"/></SurfaceTypes>`,
		strings.Replace(valid, `name="x"`, `name="mat_default"`, 1),
		strings.Replace(valid, `name="x"`, `name="x" name="y"`, 1),
		strings.Replace(valid, `<Physics/>`, `<Physics/><Physics/>`, 1),
		strings.Replace(valid, `<Physics/>`, `<Physics vehicle_only_collisions="true"/>`, 1),
		strings.Replace(valid, `<Physics/>`, `<Physics no_collide="1" no_collide="0"/>`, 1),
		strings.Replace(valid, `<Physics/>`, `<Physics pierceability="2147483648"/>`, 1),
		strings.Replace(valid, `<Physics/>`, `<Physics break_energy="bad"/>`, 1),
		strings.Replace(valid, `<SurfaceTypes>`, `<SurfaceTypes xmlns="foreign">`, 1),
	}
	for i, text := range cases {
		p, h := sourceSurfaceTestFileLab(t, text)
		c, err := LoadFreshSurfaceCatalogLab(p, h)
		if c != nil || !errors.Is(err, ErrFreshSurfaceFlagsLab) {
			t.Fatal(i, c, err)
		}
	}
	p, _ := sourceSurfaceTestFileLab(t, valid)
	if c, err := LoadFreshSurfaceCatalogLab(p, originalSurfaceSHA); c != nil || err == nil {
		t.Fatal("stale/corrupted source accepted")
	}
	var rows strings.Builder
	rows.WriteString(`<SurfaceTypes><SurfaceType name="mat_default"/>`)
	for i := 0; i < 156; i++ {
		fmt.Fprintf(&rows, `<SurfaceType name="x%d"/>`, i)
	}
	rows.WriteString(`</SurfaceTypes>`)
	p, h := sourceSurfaceTestFileLab(t, rows.String())
	if c, err := LoadFreshSurfaceCatalogLab(p, h); c != nil || err == nil {
		t.Fatal("unusable ID255/budget accepted")
	}
}

func TestSourceMaterialSurfacesOriginalObstacleAndSharedCatalogLab(t *testing.T) {
	c := sourceSurfaceFixtureLab(t)
	m, err := LoadSourceMaterialSurfacesLab("testdata/aa10-obstacle-material-source.mtl", originalObstacleMaterialSHA, c)
	if err != nil || m.Count() != 3 || m.catalog != c || fmt.Sprintf("%x", m.SourceSHA256()) != originalObstacleMaterialSHA || m.SurfaceSourceSHA256() != c.SourceSHA256() {
		t.Fatal(m, err)
	}
	for i := 0; i < m.Count(); i++ {
		v, found := m.Surface(i)
		if !found || v.Name != "mat_rock" || v.NativeID != 115 || v.TypeFlags != 0 || v.PhysicsFlags != 3 || !v.PhysicsFlagsKnown {
			t.Fatal(i, v, found)
		}
	}
	for _, raw := range []byte{0, 1, 2, 3, 127} {
		v, err := m.ResolveMeshByte(raw, true)
		if err != nil || v.NativeID != 115 {
			t.Fatal(raw, v, err)
		}
	}
	for _, raw := range []byte{128, 255} {
		if _, err := m.ResolveMeshByte(raw, true); err == nil {
			t.Fatal("negative native byte index accepted", raw)
		}
	}
	if _, err := m.ResolveMeshByte(0, false); err == nil {
		t.Fatal("missing material bytes fabricated entry0")
	}
}

func TestSourceMaterialSurfacesFlatProfileAndRejectionsLab(t *testing.T) {
	c := sourceSurfaceFixtureLab(t)
	// Empty multi-material skips the leaf SurfaceType setter and keepsID0,
	// even when the source carries a surface reference on that root.
	for _, text := range []string{`<Material MtlFlags="0"/>`, `<Material MtlFlags="256" SurfaceType="mat_rock"/>`} {
		p, h := sourceSurfaceTestFileLab(t, text)
		m, err := LoadSourceMaterialSurfacesLab(p, h, c)
		if err != nil || m.Count() != 1 {
			t.Fatal(m, err)
		}
		v, found := m.Surface(0)
		if !found || v.NativeID != 0 || v.PhysicsFlagsKnown {
			t.Fatal("source default vs unknown World Physics", v)
		}
	}
	cases := []string{
		`<Material/>`, `<Material MtlFlags="0" SurfaceType="missing"/>`,
		`<Material MtlFlags="0" MtlFlags="256"/>`, `<Wrong MtlFlags="0"/>`,
		`<Material MtlFlags="0"><SubMaterials><Material MtlFlags="0"/></SubMaterials></Material>`,
		`<Material MtlFlags="256"><SubMaterials><Material MtlFlags="256"/></SubMaterials></Material>`,
		`<Material MtlFlags="256"><SubMaterials><Material MtlFlags="0"><SubMaterials/></Material></SubMaterials></Material>`,
		`<Material MtlFlags="0" xmlns="foreign"/>`,
		`<Material MtlFlags="256"><SubMaterials/><SubMaterials/></Material>`,
		`<Material MtlFlags="256"><SubMaterials>` + strings.Repeat(`<Material MtlFlags="0"/>`, 33) + `</SubMaterials></Material>`,
	}
	for i, text := range cases {
		p, h := sourceSurfaceTestFileLab(t, text)
		if m, err := LoadSourceMaterialSurfacesLab(p, h, c); m != nil || !errors.Is(err, ErrFreshSurfaceFlagsLab) {
			t.Fatal(i, m, err)
		}
	}
	var absent *FreshSurfaceCatalogLab
	if _, found := absent.LookupID(0); found || absent.Count() != 0 || absent.SourceSHA256() != [32]byte{} {
		t.Fatal("nil catalog qualified")
	}
	var missing *SourceMaterialSurfacesLab
	if _, found := missing.Surface(0); found || missing.Count() != 0 || missing.SourceSHA256() != [32]byte{} || missing.SurfaceSourceSHA256() != [32]byte{} {
		t.Fatal("nil material qualified")
	}
	if _, err := missing.ResolveMeshByte(0, true); err == nil {
		t.Fatal("nil material accepted")
	}
}
