package placement

import (
	"strings"
	"testing"
)

const pointScene = "spawner\n    spawnerId 7\n    spawnAreaType point\n    spawnerType 9075\n    roamingArea 42\n    points\n        point\n            pos ( x 1.25, y -2.5, z 3e1 )\n            zRot -0.5\n    paths\n        path ( pathName AIPath_fixture, pointNo 2 )\n"
const areaScene = "spawner\n    spawnerId 19\n    spawnAreaType area\n    spawnerType 100\n    points\n        point\n            pos ( x 0, y 0, z 1 )\n            zRot 0\n        point\n            pos ( x 2, y 0, z 1 )\n            zRot 0\n        point\n            pos ( x 0, y 2, z 1 )\n            zRot 0\n    triInfos\n        triInfo\n            v1 ( x 0, y 0, z 1 )\n            v2 ( x 2, y 0, z 1 )\n            v3 ( x 0, y 2, z 1 )\n            areaRate 1\n"

func TestCombatReferenceIsSparseRetainedAndPartOfCanonicalIdentity(t *testing.T) {
	base, err := parse([]byte(pointScene))
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Replace(pointScene, "    points\n", "    combatArea NpcCombatArea_214_clay02_1\n    points\n", 1)
	s, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	name, ok := s.CombatArea(0)
	if !ok || name != "NpcCombatArea_214_clay02_1" || s.CombatAreaCount() != 1 || s.LogicalBytes()-base.LogicalBytes() != 24 {
		t.Fatal(name, ok)
	}
	for _, row := range []int{-1, 1, 999} {
		if _, ok := s.CombatArea(row); ok {
			t.Fatal("invented combat reference")
		}
	}
	if s.CanonicalSHA256() == base.CanonicalSHA256() {
		t.Fatal("combat reference omitted from identity")
	}
	other, err := parse([]byte(strings.Replace(raw, "clay02_1", "clay02_2", 1)))
	if err != nil || other.CanonicalSHA256() == s.CanonicalSHA256() {
		t.Fatal("combat identity collision", err)
	}
	if _, err := parse([]byte(strings.Replace(raw, "    combatArea NpcCombatArea_214_clay02_1\n", "    combatArea a\n    combatArea b\n", 1))); err == nil {
		t.Fatal("duplicate combat field")
	}
}

func TestRetailSingleSpaceIndentationPreservesTheSameTree(t *testing.T) {
	raw := pointScene + areaScene
	base, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	compact, err := parse([]byte(strings.ReplaceAll(raw, "    ", " ")))
	if err != nil {
		t.Fatal(err)
	}
	if base.CanonicalSHA256() != compact.CanonicalSHA256() {
		t.Fatal("indentation changed source identity")
	}
	if _, err := parse([]byte(strings.Replace(raw, "    spawnerId 7", " spawnerId 7", 1))); err == nil {
		t.Fatal("mixed indentation silently normalized")
	}
}

func TestScenePreservesDistinctPlacementsGeometryAndPathHints(t *testing.T) {
	raw := []byte(strings.ReplaceAll(pointScene+areaScene, "\n", "\r\n"))
	s, err := parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if s.Count() != 2 || s.PointCount() != 4 || s.TriangleCount() != 1 || s.PathCount() != 1 {
		t.Fatal("polygon vectors became placements or records were lost")
	}
	p, ok := s.Find(7)
	if !ok || p.Area || !p.HasRoamingArea || p.RoamingArea != "42" || p.PointStart != 0 || p.PointCount != 1 || p.PathCount != 1 {
		t.Fatalf("point %+v", p)
	}
	v, _ := s.Point(0)
	if v.Position != (Vec3{1.25, -2.5, 30}) || v.Heading != -.5 {
		t.Fatal(v)
	}
	path, _ := s.Path(0)
	if path != (Path{"AIPath_fixture", 2}) {
		t.Fatal(path)
	}
	p, ok = s.Find(19)
	if !ok || !p.Area || p.PointStart != 1 || p.PointCount != 3 || p.TriangleCount != 1 || p.PathCount != 0 {
		t.Fatal(p)
	}
	tri, _ := s.Triangle(0)
	if tri != (Triangle{Vec3{0, 0, 1}, Vec3{2, 0, 1}, Vec3{0, 2, 1}, 1}) {
		t.Fatal(tri)
	}
	p.ID = 999
	v.Position.X = 999
	tri.Rate = 999
	if original, _ := s.Find(19); original.ID != 19 {
		t.Fatal("mutable placement alias")
	}
	if original, _ := s.Point(0); original.Position.X != 1.25 {
		t.Fatal("mutable point alias")
	}
	if _, ok = s.Find(999); ok {
		t.Fatal("missing identity invented")
	}
	if _, ok = s.Placement(-1); ok {
		t.Fatal("negative row")
	}
	if _, ok = s.Point(4); ok {
		t.Fatal("invalid point")
	}
	if _, ok = s.Triangle(1); ok {
		t.Fatal("invalid triangle")
	}
	if _, ok = s.Path(1); ok {
		t.Fatal("invalid path")
	}
}
func TestSceneRejectsMalformedOrDroppedFields(t *testing.T) {
	for _, raw := range []string{"", pointScene + pointScene, strings.Replace(pointScene, "spawnerId 7", "spawnerId 0", 1), strings.Replace(pointScene, "spawnerId 7", "spawnerId -7", 1), strings.Replace(pointScene, "    spawnerType 9075\n", "", 1), strings.Replace(pointScene, "    points", "    ignored 42\n    points", 1), strings.Replace(pointScene, "            zRot -0.5\n", "", 1), strings.Replace(pointScene, "x 1.25,", "x NaN,", 1), strings.Replace(pointScene, "zRot -0.5", "zRot +Inf", 1), strings.Replace(pointScene, "    points", "\tpoints", 1), strings.Replace(areaScene, "            areaRate 1\n", "", 1), strings.Replace(areaScene, "spawnAreaType area", "spawnAreaType point", 1), strings.Replace(pointScene, "            zRot -0.5", "            zRot -0.5\n            zRot 1", 1), strings.Replace(pointScene, "    roamingArea 42", "    spawnerId 8", 1), pointScene + "unknown\n", string([]byte{0xff}), pointScene + "\x00"} {
		if _, err := parse([]byte(raw)); err == nil {
			t.Fatalf("accepted malformed input %q", raw)
		}
	}
}
func TestNamedRoamingReferenceAndCanonicalIdentity(t *testing.T) {
	raw := strings.Replace(pointScene, "roamingArea 42", "roamingArea NpcRoamingArea_179_moang_3", 1)
	s, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.Find(7)
	if !p.HasRoamingArea || p.RoamingArea != "NpcRoamingArea_179_moang_3" {
		t.Fatal(p)
	}
	same, err := parse([]byte(strings.ReplaceAll(raw, "\n", "\r\n")))
	if err != nil || same.CanonicalSHA256() != s.CanonicalSHA256() {
		t.Fatal("formatting changed canonical identity", err)
	}
	changed, err := parse([]byte(strings.Replace(raw, "pointNo 2", "pointNo 3", 1)))
	if err != nil || changed.CanonicalSHA256() == s.CanonicalSHA256() {
		t.Fatal("path reference missing from identity", err)
	}
}
func FuzzScene(f *testing.F) {
	f.Add([]byte(pointScene + areaScene))
	f.Add([]byte(strings.Replace(pointScene, "    points\n", "    combatArea NpcCombatArea_214_clay02_1\n    points\n", 1)))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 131072 {
			return
		}
		s, err := parse(raw)
		if err != nil {
			return
		}
		var points, triangles, paths uint32
		for row := 0; row < s.Count(); row++ {
			p, ok := s.Placement(row)
			if !ok || p.PointStart != points || p.TriangleStart != triangles || p.PathStart != paths {
				t.Fatal("broken column ranges")
			}
			found, ok := s.Find(p.ID)
			if !ok || found != p {
				t.Fatal("lost identity")
			}
			points += p.PointCount
			triangles += p.TriangleCount
			paths += p.PathCount
		}
		if int(points) != s.PointCount() || int(triangles) != s.TriangleCount() || int(paths) != s.PathCount() {
			t.Fatal("dropped geometry/path records")
		}
	})
}
