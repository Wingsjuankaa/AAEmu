package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

var ErrFreshStaticMeshPartLab = errors.New("fresh configured static mesh part lab profile")

// This first source installation profile binds one ACTUAL brush/model/material.
// Paths carry no identity by themselves. All four complete files are verified.
// It initializes Go-owned fresh state, never observes a retail CPhysicalEntity.
type FreshStaticMeshPartFilesLab struct {
	Cell, CGF, Material, Surfaces string
}

type FreshStaticMeshPartInfoLab struct {
	CellSHA256, CGFSHA256, BlobSHA256           [32]byte
	RecordRow, NodeID, MeshID, PhysicalID, Slot uint32
	Frame                                       PhysicalFrameIEEE
	InitialFlags                                uint32
}

// One verified CGF/blob and one material/catalog are shared by ALL instances.
// The source cell/index are temporary validation inputs and are not retained.
// No World vertices, per-actor triangle arrays or mutable lookup cache are kept.
type FreshStaticMeshPartSourceLab struct {
	hierarchy *CGFPartHierarchyLab
	material  *SourceMaterialSurfacesLab
	blob      *PhysicalBlob
	info      FreshStaticMeshPartInfoLab
	control   float32
}

func LoadFreshStaticMeshPart137Lab(files FreshStaticMeshPartFilesLab) (*FreshStaticMeshPartSourceLab, error) {
	cell, err := LoadCompiledObjectCell(files.Cell, "91270047979873596b7fb331a69d0724810d682d8a990b03fc746090d56e7871")
	if err != nil {
		return nil, err
	}
	placements, err := IndexCompiledPlacementsVegetationLab(cell)
	if err != nil {
		return nil, err
	}
	record, err := placements.Record(137)
	if err != nil || record.FileOffset != 425037 || record.Kind != CompiledPlacementBrush || record.Bytes != 132 {
		return nil, ErrFreshStaticMeshPartLab
	}
	var raw [132]byte
	if n, err := placements.ReadRecordAt(137, raw[:], 0); err != nil || n != len(raw) {
		return nil, ErrFreshStaticMeshPartLab
	}
	if sum := sha256.Sum256(raw[:]); sum != [32]byte{0xb3, 0xcf, 0x11, 0x50, 0xeb, 0x91, 0x05, 0xf1, 0xc9, 0x48, 0x19, 0xd9, 0x32, 0x16, 0x55, 0xb0, 0xdd, 0xec, 0x79, 0xcf, 0x1e, 0x64, 0x6f, 0x09, 0xbf, 0xf1, 0xd0, 0xd4, 0x84, 0xc4, 0x56, 0x75} {
		return nil, ErrFreshStaticMeshPartLab
	}
	brush, err := placements.Brush(137)
	if err != nil || brush.StatObjectIndex != 18 || brush.MaterialIndex != 16 {
		return nil, ErrFreshStaticMeshPartLab
	}
	modelName, err := cell.NameRaw(CompiledCellStatObjects, int(brush.StatObjectIndex))
	if err != nil {
		return nil, err
	}
	materialName, err := cell.NameRaw(CompiledCellMaterials, int(brush.MaterialIndex))
	if err != nil {
		return nil, err
	}
	modelKey := []byte("game/objects/env/05_nature/08_cry_source/rocks/cliff_rocks/cliff_rock_a_big.cgf")
	materialKey := []byte("game/objects/env/05_nature/08_cry_source/rocks/cliff_rocks/cliff_rock_a")
	//Existing30161ce0 name-table rule: four uninterpreted prefix bytes,
	//then the bounded path256. Preserve that source layout; do not use byte0.
	if n := physicalSceneKeyLength(&modelName); n == 0 || !bytes.Equal(modelName[4:4+n], modelKey) {
		return nil, ErrFreshStaticMeshPartLab
	}
	if n := physicalSceneKeyLength(&materialName); n == 0 || !bytes.Equal(materialName[4:4+n], materialKey) {
		return nil, ErrFreshStaticMeshPartLab
	}
	h, err := LoadCGFPartHierarchyLab(files.CGF, "359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8")
	if err != nil {
		return nil, err
	}
	catalog, err := LoadFreshSurfaceCatalogLab(files.Surfaces, "806662e89eafa0d7abf9167bccdb52e8ed6a7ec969ad84e4b4fc56362ae4881a")
	if err != nil {
		return nil, err
	}
	m, err := LoadSourceMaterialSurfacesLab(files.Material, "f242cdc39dde57f02a32a059805188fc430ba7f7f4d7dad17e0f77a1c12d560b", catalog)
	if err != nil {
		return nil, err
	}
	if h.NodeCount() != 4 || h.PartCount() != 1 {
		return nil, ErrFreshStaticMeshPartLab
	}
	for row := 0; row < h.NodeCount(); row++ {
		n, err := h.Node(row)
		if err != nil || n.Properties.Size != 0 || n.Name() == "colltype_player" {
			return nil, ErrFreshStaticMeshPartLab
		}
	}
	part, blob, err := h.Part(0)
	if err != nil || part.NodeRow != 1 || part.Slot != 0 || part.PhysicalChunk.ID != 33 {
		return nil, ErrFreshStaticMeshPartLab
	}
	node, err := h.Node(1)
	if err != nil || node.NodeChunk.ID != 35 || node.MeshID != 34 || node.Name() != "proxy" {
		return nil, ErrFreshStaticMeshPartLab
	}
	effects, err := ProjectMeshMaterialEffectsLab(blob, m)
	if err != nil || effects != (MeshMaterialEffectsLab{BreakableIndex: -1}) {
		return nil, ErrFreshStaticMeshPartLab
	}
	//Explicit Go fresh initialization: cleared relevant Model400, StatObj80/100
	//from ctor+empty properties, then the verified material effects. No retained
	//retail flags, cache/reload, extra material creation flags or breakage override.
	flags := ProjectCompoundPrimaryPartFlagsLab(CompoundPrimaryFlagsInputLab{PriorRequestFlags: 0x1fdff, StatObjFlags: effects.StatObjFlagsOR, ChildName: node.Name()})
	brushFlags := binary.LittleEndian.Uint32(raw[24:]) & 0xfffffcff
	materialFlags, known := m.RootFlagsRaw()
	if !known {
		return nil, ErrFreshStaticMeshPartLab
	}
	if materialFlags&0x2000 != 0 {
		brushFlags |= 0x400000
	} else {
		brushFlags &^= 0x400000
	}
	initialFlags, err := ProjectBrushMaterialPartFlagsLab(flags.Stored, brushFlags, m)
	if err != nil {
		return nil, err
	}
	pose, err := deriveArchivedBrushFrameLab(brush.TransformBits, 15, 14, 137)
	if err != nil || !pose.Pose.ColumnLengthsMatch {
		return nil, ErrFreshStaticMeshPartLab
	}
	partPose, err := CompoundChildPartPoseIEEELab(h, 0, pose.Pose.Scale)
	if err != nil {
		return nil, err
	}
	frame, err := ComposePhysicalFrameIEEELab(PhysicalPoseIEEE{pose.Pose.EntityPose.Position, pose.Pose.EntityPose.Quaternion}, partPose)
	if err != nil {
		return nil, err
	}
	shape, err := COBBMeshLoadShapeIEEELab(blob)
	if err != nil {
		return nil, err
	}
	control, err := GenericRayTriangleControlIEEELab(shape.Scalar10, 1)
	if err != nil {
		return nil, err
	}
	return &FreshStaticMeshPartSourceLab{hierarchy: h, material: m, blob: blob, control: control, info: FreshStaticMeshPartInfoLab{CellSHA256: cell.inputSHA, CGFSHA256: h.SourceSHA256(), BlobSHA256: part.StreamSHA256, RecordRow: 137, NodeID: 35, MeshID: 34, PhysicalID: 33, Slot: 0, Frame: frame.Frame, InitialFlags: initialFlags}}, nil
}

func (s *FreshStaticMeshPartSourceLab) Info() (FreshStaticMeshPartInfoLab, bool) {
	if s == nil || s.hierarchy == nil || s.blob == nil || s.material == nil {
		return FreshStaticMeshPartInfoLab{}, false
	}
	return s.info, true
}

// A lease owns only current Go state and an opaque nonzero session scope. It
// does not turn source IDs into native entity/part IDs. Owner-loop confined;
// sources are immutable and may be shared between independent leases/epochs.
type FreshStaticMeshPartLeaseLab struct {
	source *FreshStaticMeshPartSourceLab
	scope  [32]byte
	flags  uint32
}

func NewFreshStaticMeshPartLeaseLab(source *FreshStaticMeshPartSourceLab, scope [32]byte) (*FreshStaticMeshPartLeaseLab, error) {
	info, ok := source.Info()
	if !ok || scope == ([32]byte{}) {
		return nil, ErrFreshStaticMeshPartLab
	}
	return &FreshStaticMeshPartLeaseLab{source: source, scope: scope, flags: info.InitialFlags}, nil
}

func (p *FreshStaticMeshPartLeaseLab) Close() {
	if p != nil {
		p.source = nil
		p.scope = [32]byte{}
		p.flags = 0
	}
}

func (p *FreshStaticMeshPartLeaseLab) Current(scope [32]byte) (FreshStaticMeshPartInfoLab, bool) {
	if p == nil || p.source == nil || scope == ([32]byte{}) || scope != p.scope {
		return FreshStaticMeshPartInfoLab{}, false
	}
	info, ok := p.source.Info()
	info.InitialFlags = p.flags
	return info, ok
}

type FreshStaticMeshPartQueryLab struct {
	Ray                PhysicalRayIEEE
	RayFlags           uint32
	RetainedDistance32 float32
	TriangleBudget     int
}

type FreshStaticMeshPartCandidateLab struct {
	Route     COBBTriangleRouteIEEELab
	Selection SkillRayContactSelectionLab
	Contact   MeshWorldPrimitiveRayIEEEContact
	Surface   FreshSurfaceFlagsLab
	Progress  MeshWorldPrimitiveRayIEEEProgress
}

// Candidate validates the current lease, part mask, source material mapping and
// distance/facing/material reducer around the109 root/primitive scan. This remains a scoped
// Go candidate, NOT an accepted native World hit/clear: native traversal order/cached masks,
// arbitrary native clipping and exact actor-pair/exclusions are not supplied here.
// No positive result/error is promoted to complete World coverage or AI use.
func (p *FreshStaticMeshPartLeaseLab) Candidate(scope [32]byte, q FreshStaticMeshPartQueryLab) (FreshStaticMeshPartCandidateLab, bool, error) {
	info, ok := p.Current(scope)
	if !ok || q.RayFlags != 0x2048f || !physicalFrameFinite(q.RetainedDistance32) || q.RetainedDistance32 < 0 {
		return FreshStaticMeshPartCandidateLab{}, false, ErrFreshStaticMeshPartLab
	}
	if !DecodeRayPartMasksLab(q.RayFlags).Matches(info.InitialFlags) {
		return FreshStaticMeshPartCandidateLab{}, false, nil
	}
	s := p.source
	direction, err := NormalizePhysicsWorldRayIEEELab(q.Ray.Delta)
	if err != nil {
		return FreshStaticMeshPartCandidateLab{}, false, err
	}
	localBV, err := GenericWorldRayToMeshBVIEEELab(info.Frame, q.Ray)
	if err != nil {
		return FreshStaticMeshPartCandidateLab{}, false, err
	}
	var result FreshStaticMeshPartCandidateLab
	found := false
	retained := q.RetainedDistance32
	var failure error
	progress, err := ScanMeshWorldPrimitiveRayIEEELab(s.blob, info.Frame, MeshWorldPrimitiveRayIEEEQuery{Ray: q.Ray, Control10: s.control, TriangleBudget: q.TriangleBudget, UseCOBBRootBVLab: true}, func(c MeshWorldPrimitiveRayIEEEContact) bool {
		route, admitted, e := COBBTriangleRayRouteIEEELab(s.blob, c.Candidate.Triangle, localBV)
		if e != nil {
			failure = e
			return false
		}
		if !admitted {
			return true
		}
		surface, e := s.material.ResolveMeshByte(c.Candidate.MaterialRaw, c.Candidate.MaterialPresent)
		if e != nil {
			failure = e
			return false
		}
		selection, e := ReduceSkillRayContactIEEELab(SkillRayGatesIEEEInputLab{RayFlags: q.RayFlags, CurrentPartFlagsKnown: true, CurrentPartFlags: info.InitialFlags, NativeContactDistance64: c.Distance64, RetainedContactDistance32: retained, NativeContactNormal: c.Candidate.Leaf.Normal, NativeTransformedRayDirection: direction}, surface)
		if e != nil {
			failure = e
			return false
		}
		if selection.Accepted {
			result.Contact, result.Surface, result.Selection, result.Route = c, surface, selection, route
			retained = selection.RetainedDistance32
			found = true
		}
		return true
	})
	if failure != nil {
		return FreshStaticMeshPartCandidateLab{}, false, failure
	}
	if err != nil {
		return FreshStaticMeshPartCandidateLab{}, false, err
	}
	if _, ok := p.Current(scope); !ok {
		return FreshStaticMeshPartCandidateLab{}, false, ErrFreshStaticMeshPartLab
	}
	result.Progress = progress
	return result, found, nil
}

// StaticProjectionLab refines only this exact verified original137 source.
// The qualified installed frame is used directly; there is no ROW197/global
// group join, external pose witness or caller-supplied geometry/transform.
// XY separation remains conservative for every height and raw material face.
func (s *FreshStaticMeshPartSourceLab) StaticProjectionLab(sceneSHA256 string) (*StaticMeshProjectionLab, error) {
	if s == nil || s.blob == nil || s.info.RecordRow != 137 {
		return nil, ErrFreshStaticMeshPartLab
	}
	scene, err := staticProjectionDigest(sceneSHA256)
	if err != nil || scene == [32]byte{} {
		return nil, ErrFreshStaticMeshPartLab
	}
	frame := s.info.Frame
	return compileStaticMeshProjectionLab(s.blob, [4]PhysicalFrameIEEE{frame, frame, frame, frame}, scene, [5]uint32{137, 33, 35, 34, 0})
}
