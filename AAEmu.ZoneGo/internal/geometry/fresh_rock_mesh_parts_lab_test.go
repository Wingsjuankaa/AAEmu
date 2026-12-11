package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func originalFreshRockFilesLab(t *testing.T) (FreshStaticMeshPartFilesLab, string) {
	t.Helper()
	root, cell := os.Getenv("ZONEGO_SPAWN_ROCK_SOURCE"), os.Getenv("ZONEGO_SPAWN_CELL")
	if root == "" || cell == "" {
		t.Skip("optional original rock source/cell not supplied")
	}
	return FreshStaticMeshPartFilesLab{Cell: cell,
		CGF:      filepath.Join(root, "source/game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.cgf"),
		Material: filepath.Join(root, "source/game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.mtl"),
		Surfaces: filepath.Join(root, "source/game/libs/materialeffects/surfacetypes.xml")}, root
}

func TestFreshRockPartsOriginalBindingsFramesAndSharingLab(t *testing.T) {
	files, root := originalFreshRockFilesLab(t)
	sources, err := LoadFreshRockMeshParts1497And1498Lab(files)
	if err != nil {
		t.Fatal(err)
	}
	if sources[0].hierarchy != sources[1].hierarchy || sources[0].material != sources[1].material || sources[0].blob != sources[1].blob {
		t.Fatal("two placements duplicated their immutable source")
	}
	part, blob, err := sources[0].hierarchy.Part(0)
	if err != nil || blob != sources[0].blob || part.Slot != 0 {
		t.Fatal("definition replaced the borrowed physics stream", err)
	}
	header, err := blob.MeshHeader()
	if err != nil || header.VertexCount != 686 || header.TriangleCount != 1182 || header.FlagsRaw != 32 {
		t.Fatal(header, err)
	}
	// Independent source033 membership/path evidence. This checks STRUCTURE,
	// not capsule swept-volume filtering or actual delivery of triangle411.
	if header.TreeNodeCount != 800 {
		t.Fatal("source tree size changed", header.TreeNodeCount)
	}
	first, count, err := blob.TreeNodeRange(522)
	if err != nil || first != 410 || count != 4 {
		t.Fatal("source leaf range changed", first, count, err)
	}
	path := [...]int{0, 2, 391, 393, 394, 438, 488, 511, 512, 518, 522}
	for i := 1; i < len(path); i++ {
		node, err := blob.TreeNode(path[i])
		start, children, parentErr := blob.TreeNodeRange(path[i-1])
		if err != nil || parentErr != nil || int32(binary.LittleEndian.Uint32(node[60:])) != int32(path[i-1]) || children != 0 || (int32(path[i]) != start && int32(path[i]) != start+1) {
			t.Fatal("source child/backlink changed", i, start, children, err, parentErr)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "original-rock-frames.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != "278b26ed59224665feaab41a8fb2339438f63eb9cd94e6ce1680a1fed7a4bb84" {
		t.Fatal("source frame evidence changed")
	}
	var witness struct {
		Records []struct {
			Row      uint32    `json:"record_row"`
			Binding  [5]uint32 `json:"binding"`
			Families []struct {
				Collapsed bool `json:"all_components_collapsed"`
				Frame     struct {
					Position [3][2]uint32 `json:"position"`
					Basis    [9][2]uint32 `json:"basis"`
					Scale    [2]uint32    `json:"scale"`
				} `json:"frame_intervals_bits"`
			} `json:"families"`
		} `json:"records"`
	}
	if err := json.Unmarshal(raw, &witness); err != nil || len(witness.Records) != 2 {
		t.Fatal(err)
	}
	for i, source := range sources {
		info, ok := source.Info()
		if !ok || info.RecordRow != uint32(1497+i) || info.NodeID != 34 || info.MeshID != 33 || info.PhysicalID != 32 || info.Slot != 0 || info.InitialFlags&3 == 0 {
			t.Fatal(info, ok)
		}
		if info.CellSHA256 != sources[1-i].info.CellSHA256 || info.CGFSHA256 != sources[1-i].info.CGFSHA256 || info.BlobSHA256 != sources[1-i].info.BlobSHA256 {
			t.Fatal("placement split changed shared definition identity")
		}
		matched := false
		for _, record := range witness.Records {
			if record.Row != info.RecordRow {
				continue
			}
			matched = true
			if record.Binding != ([5]uint32{info.RecordRow, info.PhysicalID, info.NodeID, info.MeshID, info.Slot}) || len(record.Families) != 4 {
				t.Fatal("source binding changed", record)
			}
			position := [3]float32{info.Frame.Position.X, info.Frame.Position.Y, info.Frame.Position.Z}
			for _, family := range record.Families {
				if !family.Collapsed || family.Frame.Scale != ([2]uint32{math.Float32bits(info.Frame.Scale), math.Float32bits(info.Frame.Scale)}) {
					t.Fatal("source scale family", record.Row)
				}
				for axis, value := range position {
					if family.Frame.Position[axis] != ([2]uint32{math.Float32bits(value), math.Float32bits(value)}) {
						t.Fatal("source position family", record.Row, axis)
					}
				}
				for at, value := range info.Frame.Basis {
					if family.Frame.Basis[at] != ([2]uint32{math.Float32bits(value), math.Float32bits(value)}) {
						t.Fatal("source basis family", record.Row, at)
					}
				}
			}
		}
		if !matched {
			t.Fatal("missing source record", info.RecordRow)
		}
	}
	if sources[0].info.Frame == sources[1].info.Frame {
		t.Fatal("instances collapsed to one pose")
	}
	firstLease, err := NewFreshStaticMeshPartLeaseLab(sources[0], [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewFreshStaticMeshPartLeaseLab(sources[1], [32]byte{2})
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the EXISTING ray candidate consumer with both fresh instances.
	// This proves neither a capsule tree path nor complete World coverage.
	for i, lease := range []*FreshStaticMeshPartLeaseLab{firstLease, second} {
		info := sources[i].info
		shape, err := COBBMeshLoadShapeIEEELab(sources[i].blob)
		if err != nil {
			t.Fatal(err)
		}
		read := func(at int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(shape.Box64[at:])) }
		center, err := PhysicalFrameContactToWorldIEEELab(info.Frame, PhysicalContactIEEE{Point: Vec3{read(40), read(44), read(48)}})
		if err != nil {
			t.Fatal(err)
		}
		q := FreshStaticMeshPartQueryLab{Ray: PhysicalRayIEEE{Origin: Vec3{center.Point.X + 40, center.Point.Y, center.Point.Z}, Delta: Vec3{X: -80}}, RayFlags: 0x2048f, RetainedDistance32: InitialSkillRayRetainedDistanceIEEELab(), TriangleBudget: 1182}
		candidate, found, err := lease.Candidate([32]byte{byte(i + 1)}, q)
		if err != nil || !found || !candidate.Progress.Scan.Complete || !candidate.Selection.Accepted || candidate.Surface.NativeID != 115 || candidate.Contact.Distance64 <= 0 || candidate.Contact.Distance64 >= 80 {
			t.Fatal("fresh original part did not reach existing ray consumer", i, candidate, found, err)
		}
	}
	firstLease.flags &^= 3 // Explicit current-state change, confined to this lease.
	if got, ok := second.Current([32]byte{2}); !ok || got.InitialFlags&3 == 0 || sources[0].info.InitialFlags&3 == 0 {
		t.Fatal("one instance changed its definition or another instance", got, ok)
	}
	firstLease.Close()
	firstLease.Close()
	if _, ok := firstLease.Current([32]byte{1}); ok {
		t.Fatal("closed lease still exposes current state")
	}
	if _, ok := second.Current([32]byte{1}); ok {
		t.Fatal("foreign scope accepted")
	}
	if _, ok := second.Current([32]byte{2}); !ok {
		t.Fatal("closing first instance broke second")
	}
	second.Close()
}

func TestFreshRockPartsSourceMismatchPublishesNeitherInstanceLab(t *testing.T) {
	files, _ := originalFreshRockFilesLab(t)
	for _, wrong := range []FreshStaticMeshPartFilesLab{
		{Cell: files.Material, CGF: files.CGF, Material: files.Material, Surfaces: files.Surfaces},
		{Cell: files.Cell, CGF: files.Material, Material: files.Material, Surfaces: files.Surfaces},
		{Cell: files.Cell, CGF: files.CGF, Material: files.Surfaces, Surfaces: files.Surfaces},
		{Cell: files.Cell, CGF: files.CGF, Material: files.Material, Surfaces: files.Material},
	} {
		got, err := LoadFreshRockMeshParts1497And1498Lab(wrong)
		if err == nil || got != ([2]*FreshStaticMeshPartSourceLab{}) {
			t.Fatal("unqualified definition published a partial pair", got, err)
		}
	}
}
