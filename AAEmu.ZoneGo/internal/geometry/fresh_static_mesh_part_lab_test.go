package geometry

import (
	"math"
	"os"
	"testing"
)

func freshPartOriginalFilesLab(t *testing.T) FreshStaticMeshPartFilesLab {
	t.Helper()
	if os.Getenv("ZONEGO_STATIC_PART_CELL") == "" || os.Getenv("ZONEGO_OBSTACLE_CGF") == "" {
		t.Skip("optional original static part cell/CGF not supplied")
	}
	return FreshStaticMeshPartFilesLab{Cell: os.Getenv("ZONEGO_STATIC_PART_CELL"), CGF: os.Getenv("ZONEGO_OBSTACLE_CGF"), Material: "testdata/aa10-obstacle-material-source.mtl", Surfaces: "testdata/aa10-obstacle-surface-source.xml"}
}

func TestFreshStaticPartOriginalBindingLeaseAndCandidateLab(t *testing.T) {
	s, err := LoadFreshStaticMeshPart137Lab(freshPartOriginalFilesLab(t))
	if err != nil {
		t.Fatal(err)
	}
	info, ok := s.Info()
	if !ok || info.RecordRow != 137 || info.NodeID != 35 || info.MeshID != 34 || info.PhysicalID != 33 || info.Slot != 0 || info.InitialFlags != 0x18fff {
		t.Fatal(info, ok)
	}
	_, blob, err := s.hierarchy.Part(0)
	if err != nil || blob != s.blob {
		t.Fatal("source geometry not shared", err)
	}
	first, err := NewFreshStaticMeshPartLeaseLab(s, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewFreshStaticMeshPartLeaseLab(s, [32]byte{2})
	if err != nil {
		t.Fatal(err)
	}
	if first.source != second.source || first.source.material != second.source.material {
		t.Fatal("leases copied the source")
	}
	center := info.Frame.Position
	q := FreshStaticMeshPartQueryLab{Ray: PhysicalRayIEEE{Origin: Vec3{float32(center.X + 40), center.Y, center.Z}, Delta: Vec3{-80, 0, 0}}, RayFlags: 0x2048f, RetainedDistance32: InitialSkillRayRetainedDistanceIEEELab(), TriangleBudget: 1724}
	c, found, err := first.Candidate([32]byte{1}, q)
	if err != nil || !found || !c.Progress.RootBVChecked || !c.Progress.RootBVOverlap || !c.Progress.Scan.Complete || c.Progress.ContactsDelivered != 2 || c.Surface.NativeID != 115 || !c.Surface.PhysicsFlagsKnown || c.Surface.PhysicsFlags != 3 || !c.Selection.Accepted || !c.Selection.Opaque || c.Selection.SurfacePierceability != 3 || c.Selection.RetainedDistance32 != float32(c.Contact.Distance64) {
		t.Fatal("installed Go candidate source chain", c, found, err)
	}
	if c.Contact.Distance64 <= 0 || c.Contact.Distance64 >= 80 {
		t.Fatal(c)
	}
	if _, found, err := first.Candidate([32]byte{2}, q); err == nil || found {
		t.Fatal("cross-epoch scope admitted", found, err)
	}
	detached, _ := first.Current([32]byte{1})
	detached.Frame.Position.X++
	if current, _ := first.Current([32]byte{1}); current != info {
		t.Fatal("returned value mutated shared source", current)
	}
	first.Close()
	first.Close()
	if first.source != nil {
		t.Fatal("closed lease retains geometry/material owner")
	}
	if _, found, err := first.Candidate([32]byte{1}, q); err == nil || found {
		t.Fatal("closed lease produced a candidate", found, err)
	}
	if _, found, err := second.Candidate([32]byte{2}, q); err != nil || !found {
		t.Fatal("closing one lease broke another", found, err)
	}
}

func TestFreshStaticPartSourceMismatchIsAtomicLab(t *testing.T) {
	files := freshPartOriginalFilesLab(t)
	for _, f := range []FreshStaticMeshPartFilesLab{
		{Cell: files.Material, CGF: files.CGF, Material: files.Material, Surfaces: files.Surfaces},
		{Cell: files.Cell, CGF: files.Material, Material: files.Material, Surfaces: files.Surfaces},
		{Cell: files.Cell, CGF: files.CGF, Material: files.Surfaces, Surfaces: files.Surfaces},
		{Cell: files.Cell, CGF: files.CGF, Material: files.Material, Surfaces: files.Material},
	} {
		if s, err := LoadFreshStaticMeshPart137Lab(f); err == nil || s != nil {
			t.Fatal("unverified source published", s, err)
		}
	}
}

func TestFreshStaticPartQueryErrorsAndSharedNoAllocLab(t *testing.T) {
	_, h := hierarchyTestInspectLab(t, hierarchyTestEntriesLab())
	m, err := LoadSourceMaterialSurfacesLab("testdata/aa10-obstacle-material-source.mtl", originalObstacleMaterialSHA, sourceSurfaceFixtureLab(t))
	if err != nil {
		t.Fatal(err)
	}
	//Explicit synthetic numerical control; only the file loader above certifies
	//the original brush137 source. No synthetic input receives native eligibility.
	s := &FreshStaticMeshPartSourceLab{hierarchy: h, material: m, blob: meshRayTestBlob(false, true), info: FreshStaticMeshPartInfoLab{Frame: genericWorldRayIdentityIEEELab(), InitialFlags: 2}}
	p, err := NewFreshStaticMeshPartLeaseLab(s, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	q := FreshStaticMeshPartQueryLab{Ray: PhysicalRayIEEE{Origin: Vec3{.25, .25, 3}, Delta: Vec3{0, 0, -4}}, RayFlags: 0x2048f, RetainedDistance32: 4, TriangleBudget: 3}
	if _, ok, err := p.Candidate([32]byte{1}, q); err != nil || !ok {
		t.Fatal(ok, err)
	}
	for _, change := range []func(*FreshStaticMeshPartQueryLab){func(v *FreshStaticMeshPartQueryLab) { v.TriangleBudget = 1 }, func(v *FreshStaticMeshPartQueryLab) { v.RayFlags = 0 }, func(v *FreshStaticMeshPartQueryLab) { v.RetainedDistance32 = float32(math.NaN()) }} {
		bad := q
		change(&bad)
		if r, found, err := p.Candidate([32]byte{1}, bad); err == nil || found || r != (FreshStaticMeshPartCandidateLab{}) {
			t.Fatal("partial candidate published after failure", r, found, err)
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		if _, found, err := p.Candidate([32]byte{1}, q); err != nil || !found {
			panic("candidate")
		}
	}); n != 0 {
		t.Fatal("per-query geometry allocation", n)
	}
	for _, source := range []*FreshStaticMeshPartSourceLab{nil, {}} {
		if p, err := NewFreshStaticMeshPartLeaseLab(source, [32]byte{1}); err == nil || p != nil {
			t.Fatal(p, err)
		}
	}
	if p, err := NewFreshStaticMeshPartLeaseLab(s, [32]byte{}); err == nil || p != nil {
		t.Fatal("zero scope", p, err)
	}
}
