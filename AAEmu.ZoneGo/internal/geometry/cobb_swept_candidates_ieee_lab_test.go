package geometry

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestCOBBSweptOriginalAreaInputAndSourceRangesLab(t *testing.T) {
	files, _ := originalFreshRockFilesLab(t)
	sources, err := LoadFreshRockMeshParts1497And1498Lab(files)
	if err != nil {
		t.Fatal(err)
	}
	for i, source := range sources {
		info, _ := source.Info()
		for z := 0; z < 2; z++ {
			candidateZ := float32(144.91234) + float32(z)
			center := Vec3{15090.354, 14952.853, float32(candidateZ + 500)}
			a, frame, err := PrepareOriginalAreaCapsuleBVIEEELab(center, 1.5, .1)
			if err != nil {
				t.Fatal(err)
			}
			_, c, h, _ := sweptBVRead(a)
			if c != ([3]float32{0, 0, -250}) || math.Float32bits(h[2]) != 0x437b999a || h[0] != 1.5 || h[1] != 1.5 {
				t.Fatal(c, h)
			}
			// REA-036 literal signed zeros, not a substitute axis-aligned box.
			for j, want := range [9]uint32{0, 0x3f800000, 0, 0x3f800000, 0x80000000, 0, 0, 0, 0xbf800000} {
				if got := binary.LittleEndian.Uint32(a[j*4:]); got != want {
					t.Fatalf("source A basis[%d]=%08x want%08x", j, got, want)
				}
			}
			if got := math.Float32bits(center.Z); got != ([2]uint32{0x44213a64, 0x44217a64})[z] {
				t.Fatalf("centerZ %08x", got)
			}
			r, err := RelativeSweptMeshFrameIEEELab(frame, info.Frame)
			if err != nil {
				t.Fatal(err)
			}
			if i == 1 && math.Float32bits(r.Position.Z) != ([2]uint32{0xc3fabeca, 0xc3fb3eca})[z] {
				t.Fatal(r)
			}
			roster, err := EnumerateCOBBSweptCandidatesIEEELab(source.blob, a, r)
			if err != nil {
				t.Fatal(info.RecordRow, z, err)
			}
			found411, found1118, triangles := false, false, int32(0)
			for _, leaf := range roster.Leaves {
				triangles += leaf.Count
				if leaf.First <= 411 && 411 < leaf.First+leaf.Count {
					found411 = true
					if leaf.Node != 522 || leaf.First != 410 || leaf.Count != 4 {
						t.Fatal(leaf)
					}
				}
				if leaf.First <= 1118 && 1118 < leaf.First+leaf.Count {
					found1118 = true
				}
			}
			if i == 1 && !found411 {
				t.Fatal("source411 absent from geometric candidates", z, roster)
			}
			if i == 0 && z == 0 && !found1118 {
				t.Fatal("source1118 absent from geometric candidates", roster)
			}
			t.Logf("row=%d increment=%d visited=%d leaves=%d triangles=%d contains411=%t; candidate coverage only", info.RecordRow, z, roster.VisitedNodes, len(roster.Leaves), triangles, found411)
			// Detached output does not mutate the shared physical definition.
			again, err := EnumerateCOBBSweptCandidatesIEEELab(source.blob, a, r)
			if err != nil || again.VisitedNodes != roster.VisitedNodes || len(again.Leaves) != len(roster.Leaves) {
				t.Fatal(err)
			}
			for j := range again.Leaves {
				if again.Leaves[j] != roster.Leaves[j] {
					t.Fatal("unstable source traversal")
				}
			}
		}
	}
}

func TestCOBBSweptInvalidInputDoesNotPublishRosterLab(t *testing.T) {
	files, _ := originalFreshRockFilesLab(t)
	sources, err := LoadFreshRockMeshParts1497And1498Lab(files)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := sources[1].Info()
	a, frame, err := PrepareOriginalAreaCapsuleBVIEEELab(Vec3{15090.354, 14952.853, 644.91235}, 1.5, .1)
	if err != nil {
		t.Fatal(err)
	}
	r, err := RelativeSweptMeshFrameIEEELab(frame, info.Frame)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(a[0:], 0x7fc00000)
	got, err := EnumerateCOBBSweptCandidatesIEEELab(sources[1].blob, a, r)
	if err == nil || got.Leaves != nil || got.VisitedNodes != 0 {
		t.Fatal(got, err)
	}
	if _, _, err := PrepareOriginalAreaCapsuleBVIEEELab(Vec3{}, 0, .1); err == nil {
		t.Fatal("zero radius accepted")
	}
}
