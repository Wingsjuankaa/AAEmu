package geometry

import (
	"bytes"
	"encoding/binary"
)

// LoadFreshRockMeshParts1497And1498Lab initializes two Go-owned fresh parts
// from the pinned source193 records. It reuses the existing immutable source
// and lease types; both instances share ONE hierarchy, material and physics blob.
// This does not register a Native/Go World entity or prove BV delivery, candidate
// completeness, capsule intersection or World admission. No file path is proof
// of identity and an unsuccessful load publishes neither instance.
func LoadFreshRockMeshParts1497And1498Lab(files FreshStaticMeshPartFilesLab) ([2]*FreshStaticMeshPartSourceLab, error) {
	fail := func() ([2]*FreshStaticMeshPartSourceLab, error) {
		return [2]*FreshStaticMeshPartSourceLab{}, ErrFreshStaticMeshPartLab
	}
	cell, err := LoadCompiledObjectCell(files.Cell, "fc43db6c0058f3d6010342ebff4ca110887dff4dc037ebae291c132297856d90")
	if err != nil {
		return [2]*FreshStaticMeshPartSourceLab{}, err
	}
	placements, err := IndexCompiledPlacementsVoxelArchiveLab(cell)
	if err != nil {
		return [2]*FreshStaticMeshPartSourceLab{}, err
	}
	for _, entry := range []struct {
		kind CompiledCellTable
		row  int
		key  string
	}{
		{CompiledCellStatObjects, 64, "game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.cgf"},
		{CompiledCellMaterials, 49, "game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new"},
	} {
		name, err := cell.NameRaw(entry.kind, entry.row)
		if err != nil {
			return [2]*FreshStaticMeshPartSourceLab{}, err
		}
		if n := physicalSceneKeyLength(&name); n == 0 || !bytes.Equal(name[4:4+n], []byte(entry.key)) {
			return fail()
		}
	}
	h, err := LoadCGFPartHierarchyLab(files.CGF, "42bc400a71df18b45a5b7787bac3f99138f0fb2eef3da9454108914498981d5c")
	if err != nil {
		return [2]*FreshStaticMeshPartSourceLab{}, err
	}
	if h.NodeCount() != 4 || h.PartCount() != 1 {
		return fail()
	}
	for row := 0; row < h.NodeCount(); row++ {
		n, err := h.Node(row)
		if err != nil || n.Properties.Size != 0 || n.Name() == "colltype_player" {
			return fail()
		}
		if n.NodeChunk.ID != 24 && n.NodeChunk.ID != 34 {
			continue
		}
		mapping := [12]int{0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14}
		identity := [12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}
		for i, at := range mapping {
			if n.MatrixRaw16Bits[at] != identity[i] {
				return fail()
			}
		}
	}
	part, blob, err := h.Part(0)
	if err != nil || part.PhysicalChunk.ID != 32 || part.Slot != 0 || blob.InputSHA256() != "a46beb302e9a175bc91c330fb6e21f6e44b1b624b01114fd53ac515503799908" {
		return fail()
	}
	node, err := h.Node(int(part.NodeRow))
	if err != nil || node.NodeChunk.ID != 34 || node.MeshID != 33 || node.ParentID != 24 {
		return fail()
	}
	var materialName [128]byte
	if _, err := h.ReadSourceAt(materialName[:], int64(node.MaterialChunk.Offset)+24); err != nil {
		return [2]*FreshStaticMeshPartSourceLab{}, err
	}
	if !bytes.Equal(bytes.TrimRight(materialName[:], "\x00"), []byte("jungle_rock_a_new")) {
		return fail()
	}
	surfaces, err := LoadFreshSurfaceCatalogLab(files.Surfaces, "806662e89eafa0d7abf9167bccdb52e8ed6a7ec969ad84e4b4fc56362ae4881a")
	if err != nil {
		return [2]*FreshStaticMeshPartSourceLab{}, err
	}
	material, err := LoadSourceMaterialSurfacesLab(files.Material, "b22a6a122d88d47217f438a989ccfb69f0b9cefe9dc270671c16c903f73ff503", surfaces)
	if err != nil {
		return [2]*FreshStaticMeshPartSourceLab{}, err
	}
	materialFlags, known := material.RootFlagsRaw()
	if !known || materialFlags != 0x80100 || material.Count() != 3 {
		return fail()
	}
	for i := 0; i < material.Count(); i++ {
		surface, ok := material.Surface(i)
		if !ok || surface.Name != "mat_rock" || surface.TypeFlags != 0 || !surface.PhysicsFlagsKnown || surface.PhysicsFlags != 3 {
			return fail()
		}
	}
	effects, err := ProjectMeshMaterialEffectsLab(blob, material)
	if err != nil || effects != (MeshMaterialEffectsLab{BreakableIndex: -1}) {
		return fail()
	}
	shape, err := COBBMeshLoadShapeIEEELab(blob)
	if err != nil {
		return [2]*FreshStaticMeshPartSourceLab{}, err
	}
	control, err := GenericRayTriangleControlIEEELab(shape.Scalar10, 1)
	if err != nil {
		return [2]*FreshStaticMeshPartSourceLab{}, err
	}
	var result [2]*FreshStaticMeshPartSourceLab
	for i, row := range [2]int{1497, 1498} {
		record, err := placements.Record(row)
		if err != nil || record.Kind != CompiledPlacementBrush || record.Bytes != 132 {
			return fail()
		}
		brush, err := placements.Brush(row)
		if err != nil || brush.StatObjectIndex != 64 || brush.MaterialIndex != 49 {
			return fail()
		}
		var raw [132]byte
		if n, err := placements.ReadRecordAt(row, raw[:], 0); err != nil || n != len(raw) {
			return fail()
		}
		// Same explicit fresh initialization as source137. All relevant cache/
		// Model400 bits start clear, then the verified source material is applied.
		// This is Go-owned state, not a guess at retained retail runtime flags.
		flags := ProjectCompoundPrimaryPartFlagsLab(CompoundPrimaryFlagsInputLab{PriorRequestFlags: 0x1fdff, StatObjFlags: effects.StatObjFlagsOR, ChildName: node.Name()})
		brushFlags := binary.LittleEndian.Uint32(raw[24:]) & 0xfffffcff
		if materialFlags&0x2000 != 0 {
			brushFlags |= 0x400000
		} else {
			brushFlags &^= 0x400000
		}
		initial, err := ProjectBrushMaterialPartFlagsLab(flags.Stored, brushFlags, material)
		if err != nil {
			return [2]*FreshStaticMeshPartSourceLab{}, err
		}
		pose, err := deriveArchivedBrushFrameLab(brush.TransformBits, 14, 14, row)
		if err != nil || !pose.Pose.ColumnLengthsMatch {
			return fail()
		}
		partPose, err := CompoundChildPartPoseIEEELab(h, 0, pose.Pose.Scale)
		if err != nil {
			return [2]*FreshStaticMeshPartSourceLab{}, err
		}
		frame, err := ComposePhysicalFrameIEEELab(PhysicalPoseIEEE{pose.Pose.EntityPose.Position, pose.Pose.EntityPose.Quaternion}, partPose)
		if err != nil {
			return [2]*FreshStaticMeshPartSourceLab{}, err
		}
		result[i] = &FreshStaticMeshPartSourceLab{hierarchy: h, material: material, blob: blob, control: control, info: FreshStaticMeshPartInfoLab{CellSHA256: cell.inputSHA, CGFSHA256: h.SourceSHA256(), BlobSHA256: part.StreamSHA256, RecordRow: uint32(row), NodeID: 34, MeshID: 33, PhysicalID: 32, Slot: 0, Frame: frame.Frame, InitialFlags: initial}}
	}
	return result, nil
}
