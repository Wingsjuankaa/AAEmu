package geometry

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

func compoundChildTestHierarchyLab(t *testing.T, parent, child RawBrushMatrix34) *CGFPartHierarchyLab {
	t.Helper()
	entries := hierarchyTestEntriesLab()
	for _, e := range entries {
		var m RawBrushMatrix34
		if e.id == 15 {
			m = parent
		} else if e.id == 100 {
			m = child
		} else {
			continue
		}
		for i, at := range [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c} {
			cgfbTestPut(e.data, at, math.Float32bits(m[i]))
		}
	}
	_, h := hierarchyTestInspectLab(t, entries)
	return h
}

func TestCompoundChildPoseOriginalObstacleIndependentRNEAndBrushFrameLab(t *testing.T) {
	path, vectors := os.Getenv("ZONEGO_OBSTACLE_CGF"), os.Getenv("ZONEGO_OBSTACLE_POSE_VECTORS")
	if path == "" || vectors == "" {
		t.Skip("optional original obstacle CGF/independent pose corpus not supplied")
	}
	h, err := LoadCGFPartHierarchyLab(path, "359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := asset.Read(vectors, os.Getenv("ZONEGO_OBSTACLE_POSE_SHA"), 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Schema   string     `json:"schema"`
		Entity   [7]uint32  `json:"brush137_entity_pose_bits"`
		RawBrush [12]uint32 `json:"brush137_translated_matrix34_bits"`
		Scale    uint32     `json:"brush137_entity_scale_bits"`
		Cases    []struct {
			Scale uint32     `json:"entity_scale_bits"`
			Pose  [8]uint32  `json:"part_pose_words"`
			Frame [13]uint32 `json:"frame_words"`
		} `json:"cases"`
	}
	if err = json.Unmarshal(raw, &corpus); err != nil || corpus.Schema != "aa10-original-flat-compound-child-pose-RNE-v1" || len(corpus.Cases) != 5 {
		t.Fatal("independent source corpus", err)
	}
	var brush RawBrushMatrix34
	for i, b := range corpus.RawBrush {
		brush[i] = math.Float32frombits(b)
	}
	entity, err := ExtractBrushPoseIEEELab(brush)
	if err != nil || !entity.ColumnLengthsMatch || math.Float32bits(entity.Scale) != corpus.Scale {
		t.Fatal("actual brush source pose", entity, err)
	}
	pose := PhysicalPoseIEEE{entity.EntityPose.Position, entity.EntityPose.Quaternion}
	if got := [7]uint32{math.Float32bits(pose.Position.X), math.Float32bits(pose.Position.Y), math.Float32bits(pose.Position.Z), math.Float32bits(pose.Quaternion[0]), math.Float32bits(pose.Quaternion[1]), math.Float32bits(pose.Quaternion[2]), math.Float32bits(pose.Quaternion[3])}; got != corpus.Entity {
		t.Fatal("Engine brush extraction changed", got, corpus.Entity)
	}
	for _, c := range corpus.Cases {
		part, err := CompoundChildPartPoseIEEELab(h, 0, math.Float32frombits(c.Scale))
		if err != nil || compoundPoseBitsLab(part) != c.Pose {
			t.Fatal("actual source parent/child part pose", c.Scale, compoundPoseBitsLab(part), c.Pose, err)
		}
		// The source's tiny nonidentity basis must survive, never snap to identity.
		if math.Float32bits(part.Quaternion[0]) != 876330286 {
			t.Fatal("original parent/child rotation lost", part)
		}
		frame, err := ComposePhysicalFrameIEEELab(pose, part)
		if err != nil {
			t.Fatal(err)
		}
		f := frame.Frame
		got := [13]uint32{math.Float32bits(f.Position.X), math.Float32bits(f.Position.Y), math.Float32bits(f.Position.Z)}
		for i, v := range f.Basis {
			got[3+i] = math.Float32bits(v)
		}
		got[12] = math.Float32bits(f.Scale)
		if got != c.Frame {
			t.Fatal("actual brush137 World frame", got, c.Frame)
		}
	}
}

func TestCompoundChildPoseParentTranslationAndEntityScaleOnceLab(t *testing.T) {
	parent := RawBrushMatrix34{1, 0, 0, 100, 0, 1, 0, 200, 0, 0, 1, 300}
	child := RawBrushMatrix34{1, 0, 0, 50, 0, 1, 0, 100, 0, 0, 1, -100}
	h := compoundChildTestHierarchyLab(t, parent, child)
	p, err := CompoundChildPartPoseIEEELab(h, 0, 2)
	if err != nil || p.Position != (Vec3{3, 6, 4}) || p.Scale != 2 || p.Quaternion != ([4]float32{0, 0, 0, 1}) {
		t.Fatal(p, err)
	}
	f, err := ComposePhysicalFrameIEEELab(PhysicalPoseIEEE{Vec3{10, 20, 30}, [4]float32{0, 0, 0, 1}}, p)
	if err != nil || f.Frame.Position != (Vec3{13, 26, 34}) || f.Frame.Scale != 2 {
		t.Fatal("entity scale reapplied", f, err)
	}
}

func TestCompoundChildPoseRejectsUnsupportedWithoutPartialPoseLab(t *testing.T) {
	id := RawBrushMatrix34{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}
	h := compoundChildTestHierarchyLab(t, id, id)
	for _, row := range []int{-1, 1, 100} {
		if p, err := CompoundChildPartPoseIEEELab(h, row, 1); err == nil || p != (PhysicalPartPoseIEEE{}) {
			t.Fatal("bad row returned pose", row, p, err)
		}
	}
	if p, err := CompoundChildPartPoseIEEELab(nil, 0, 1); err == nil || p != (PhysicalPartPoseIEEE{}) {
		t.Fatal(p, err)
	}
	for _, scale := range []float32{float32(math.Inf(1)), float32(math.NaN())} {
		if p, err := CompoundChildPartPoseIEEELab(h, 0, scale); err == nil || p != (PhysicalPartPoseIEEE{}) {
			t.Fatal(p, err)
		}
	}
	for _, m := range []RawBrushMatrix34{{}, {-1, 0, 0, 0, 0, 1, 0, 0, 0, 0, -1, 0}, {float32(math.Inf(1))}} {
		bad := compoundChildTestHierarchyLab(t, id, m)
		if p, err := CompoundChildPartPoseIEEELab(bad, 0, 1); err == nil || p != (PhysicalPartPoseIEEE{}) {
			t.Fatal("unsupported source returned partial pose", m, p, err)
		}
	}
	h.parts[0].info.NodeRow = h.root
	if p, err := CompoundChildPartPoseIEEELab(h, 0, 1); !errors.Is(err, ErrCompoundChildPoseProfileLab) || p != (PhysicalPartPoseIEEE{}) {
		t.Fatal("root is not a flat physical child", p, err)
	}
	//A valid deeper source hierarchy remains outside this flat-child profile.
	entries := hierarchyTestEntriesLab()
	for _, e := range entries {
		switch e.id {
		case 15:
			cgfbTestPut(e.data, 0x58, 1)
		case 100:
			cgfbTestPut(e.data, 0x58, 1)
		case 101:
			cgfbTestPut(e.data, 0x6c, 0)
		case 200:
			cgfbTestPut(e.data, 0x54, 100)
		case 201:
			cgfbTestPut(e.data, 0x6c, 13)
		}
	}
	_, deeper := hierarchyTestInspectLab(t, entries)
	if p, err := CompoundChildPartPoseIEEELab(deeper, 0, 1); !errors.Is(err, ErrCompoundChildPoseProfileLab) || p != (PhysicalPartPoseIEEE{}) {
		t.Fatal("deeper hierarchy was silently flattened", p, err)
	}
}

func TestCompoundChildPoseCPUDisagreementDoesNotChooseBranchLab(t *testing.T) {
	id := RawBrushMatrix34{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}
	m := RawBrushMatrix34{1, .498, -.255, 0, .42, 1, .347, 0, -.01, -.971, 1, 0}
	h := compoundChildTestHierarchyLab(t, id, m)
	if p, err := CompoundChildPartPoseIEEELab(h, 0, 1); !errors.Is(err, ErrCompoundChildPoseCPUDisagreementLab) || p != (PhysicalPartPoseIEEE{}) {
		t.Fatal("unknown CPU must not silently select a result", p, err)
	}
}

func TestCompoundChildPoseSharedSourceUnchangedAndZeroAllocLab(t *testing.T) {
	id := RawBrushMatrix34{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}
	h := compoundChildTestHierarchyLab(t, id, id)
	before := sha256.Sum256(h.source.data)
	if n := testing.AllocsPerRun(100, func() {
		if _, err := CompoundChildPartPoseIEEELab(h, 0, 1); err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatal("per-instance temporary allocation", n)
	}
	if sha256.Sum256(h.source.data) != before {
		t.Fatal("shared source mutated")
	}
}
