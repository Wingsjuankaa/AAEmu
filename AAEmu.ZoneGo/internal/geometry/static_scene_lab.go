package geometry

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const MaxCompiledStaticSceneSourceBytesLab = 3 << 20

// StaticSceneSpecLab explicitly names the immutable configured source set and
// WORLD rectangle. It does not declare neighbouring cells/dynamic objects absent
// in a retail World. Bounds in the source are already WORLD, never Zone-local.
type StaticSceneSpecLab struct {
	PartSelectionProfile string
	SHA256               string
	Records, Parts       int
	WorldMin, WorldMax   Vec2
	QueryEntityMask      uint32
}

// StaticMotionEntityMaskLab is the original AI ground ray/primitive entity
// mask. A source qualified for this channel cannot clear another channel.
const StaticMotionEntityMaskLab uint32 = 0x10107

type StaticSeparationLab uint8

const (
	StaticSeparationUnknownLab StaticSeparationLab = iota
	StaticEnclosureOverlapLab
	StaticEnclosuresSeparatedLab
)

type staticPartLab struct {
	queryExcluded    bool
	min, max         Vec2
	row              uint32
	physical         uint32
	node, mesh, slot uint32
	indexed          []staticIndexedBoxLab
}

type staticIndexedBoxLab struct{ min, max Vec2 }

type staticIndexedTrianglesLab struct {
	Profile string       `json:"profile"`
	BlobSHA string       `json:"blob_SHA256"`
	Count   int          `json:"count"`
	Bits    [][][]uint32 `json:"interval_bits"`
}

func staticIndexedBoxesLab(source *staticIndexedTrianglesLab, lo, hi [3]float32) ([]staticIndexedBoxLab, error) {
	if source == nil {
		return nil, nil
	}
	if source.Profile != "aa10-all-mapped-triangle-enclosures-rne-v1" || source.Count < 1 || source.Count > 8192 || len(source.Bits) != source.Count {
		return nil, fmt.Errorf("incomplete indexed static triangles")
	}
	if _, err := staticProjectionDigest(source.BlobSHA); err != nil {
		return nil, err
	}
	boxes := make([]staticIndexedBoxLab, source.Count)
	for face, bits := range source.Bits {
		if len(bits) != 3 {
			return nil, fmt.Errorf("indexed static triangle axes")
		}
		var a, b [3]float32
		for axis, pair := range bits {
			if len(pair) != 2 {
				return nil, fmt.Errorf("indexed static interval width")
			}
			a[axis], b[axis] = math.Float32frombits(pair[0]), math.Float32frombits(pair[1])
			if !sceneFinite(float64(a[axis])) || !sceneFinite(float64(b[axis])) || a[axis] > b[axis] || a[axis] < lo[axis] || b[axis] > hi[axis] {
				return nil, fmt.Errorf("indexed triangle outside original static part")
			}
		}
		boxes[face] = staticIndexedBoxLab{min: Vec2{a[0], a[1]}, max: Vec2{b[0], b[1]}}
	}
	return boxes, nil
}

// CompiledStaticSceneLab retains compact enclosures only, shared across actors.
// Separation is sufficient for this configured static set, not CanWalk, ground
// contact, native capsule parity or permission to ignore other World geometry.
type CompiledStaticSceneLab struct {
	identity        [32]byte
	min, max        Vec2
	radius, margin  float64
	parts           []staticPartLab
	projections     [2]*StaticMeshProjectionLab
	queryEntityMask uint32
}

// ContainsSourcePartLab checks a configured source-set edge at installation.
// It is not a native entity lookup, a collision result or a coverage certificate.
func (s *CompiledStaticSceneLab) ContainsSourcePartLab(row, physical, node, mesh, slot uint32) bool {
	if s == nil {
		return false
	}
	for _, p := range s.parts {
		if p.row == row && p.physical == physical && p.node == node && p.mesh == mesh && p.slot == slot {
			return true
		}
	}
	return false
}

type staticSceneDocumentLab struct {
	PartSelectionProfile         string `json:"part_selection_profile"`
	AuxiliaryCGFSHA256           string `json:"auxiliary_cgf_SHA256"`
	AdditionalAuxiliaryCGFSHA256 string `json:"additional_auxiliary_cgf_SHA256"`
	Schema                       string `json:"schema"`
	SourceRows                   int    `json:"source_records"`
	QueryEntityMask              uint32 `json:"query_entity_mask"`
	ActivationProfile            string `json:"activation_profile"`
	Records                      []struct {
		Row                   uint32  `json:"record_row"`
		Kind                  int     `json:"kind"`
		Key                   string  `json:"key"`
		Status                string  `json:"status"`
		All                   bool    `json:"all_helpers_and_slots_retained"`
		ExcludedClass         uint32  `json:"excluded_physical_class"`
		VolumeType            uint32  `json:"volume_type"`
		PrimaryPoints         *uint32 `json:"primary_points"`
		ArchivedPhysicsPoints *uint32 `json:"archived_physics_points"`
		Parts                 []struct {
			NativeFlags []uint32                   `json:"native_auxiliary_add_geometry_flags,omitempty"`
			Physical    uint32                     `json:"physical_id"`
			Node        uint32                     `json:"node_id"`
			Mesh        uint32                     `json:"mesh_id"`
			Slot        uint32                     `json:"slot"`
			Box         []float64                  `json:"enclosure"`
			Bits        [][]uint32                 `json:"interval_bits"`
			Indexed     *staticIndexedTrianglesLab `json:"indexed_triangles"`
		} `json:"parts"`
	} `json:"records"`
	Errors      map[string]json.RawMessage `json:"model_errors"`
	Conditional int                        `json:"conditional_terrain_records"`
	Unknown     int                        `json:"unknown_records"`
	RadiusBits  uint32                     `json:"radius_RNE32_bits"`
	Margin      float64                    `json:"additional_XY_margin_m"`
}

func sceneFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// LoadCompiledStaticSceneLab verifies the complete source SHA before decoding.
// Runtime does not load PE/CGF, keep a second NPC registry or trust an admission
// boolean from the certificate; it checks the actual enclosures on every query.
func LoadCompiledStaticSceneLab(path string, spec StaticSceneSpecLab) (*CompiledStaticSceneLab, error) {
	return LoadCompiledStaticSceneWithProjectionsLab(path, spec, nil)
}

// LoadCompiledStaticSceneWithProjectionsLab attaches the explicitly verified
// ROW197 projection and/or the fresh source137 projection before publication. The original source identity,
// complete part coverage and all other AABB tests remain mandatory. It does not
// mutate an already shared scene or replace a part based on row/physical alone.
func LoadCompiledStaticSceneWithProjectionsLab(path string, spec StaticSceneSpecLab, projections []*StaticMeshProjectionLab) (*CompiledStaticSceneLab, error) {
	if len(projections) > 2 {
		return nil, fmt.Errorf("static projection count budget")
	}
	if spec.Records < 1 || spec.Records > 4096 || spec.Parts < 1 || spec.Parts > 16384 ||
		!sceneFinite(float64(spec.WorldMin.X)) || !sceneFinite(float64(spec.WorldMin.Y)) ||
		!sceneFinite(float64(spec.WorldMax.X)) || !sceneFinite(float64(spec.WorldMax.Y)) ||
		spec.WorldMin.X >= spec.WorldMax.X || spec.WorldMin.Y >= spec.WorldMax.Y {
		return nil, fmt.Errorf("invalid explicit static source scope")
	}
	body, err := asset.Read(path, spec.SHA256, MaxCompiledStaticSceneSourceBytesLab)
	if err != nil {
		return nil, err
	}
	var document staticSceneDocumentLab
	if err := json.Unmarshal(body, &document); err != nil {
		return nil, err
	}
	legacy := document.Schema == "aa10-cell015014-route-static-enclosure-admission-v1"
	motionV3 := document.Schema == "aa10-compiled-static-motion-enclosure-v3"
	motionV4 := document.Schema == "aa10-compiled-static-motion-enclosure-v4"
	motionAuxiliary := motionV3 || motionV4
	motion := document.Schema == "aa10-compiled-static-motion-enclosure-v2" || motionAuxiliary
	if motionAuxiliary {
		expectedProfile, additionalSHA := StaticMotionAuxiliaryProfileLab, ""
		if motionV4 {
			expectedProfile, additionalSHA = StaticMotionTreeAuxiliaryProfileLab, StaticMotionBigFirAuxiliaryCGFSHA256Lab
		}
		if spec.PartSelectionProfile != expectedProfile || document.PartSelectionProfile != spec.PartSelectionProfile ||
			document.AuxiliaryCGFSHA256 != StaticMotionAuxiliaryCGFSHA256Lab || document.AdditionalAuxiliaryCGFSHA256 != additionalSHA {
			return nil, fmt.Errorf("unqualified static auxiliary query profile")
		}
	} else if spec.PartSelectionProfile != "" || document.PartSelectionProfile != "" || document.AuxiliaryCGFSHA256 != "" || document.AdditionalAuxiliaryCGFSHA256 != "" {
		return nil, fmt.Errorf("legacy source cannot opt into auxiliary query selection")
	}
	if (!legacy && !motion) ||
		document.SourceRows != spec.Records || len(document.Records) != spec.Records ||
		len(document.Errors) != 0 || document.Conditional != 0 || document.Unknown != 0 ||
		!sceneFinite(document.Margin) || document.Margin < 0.01 || document.Margin > 1 {
		return nil, fmt.Errorf("incomplete static source coverage")
	}
	if (legacy && (document.QueryEntityMask != 0 || spec.QueryEntityMask != 0)) ||
		(motion && (document.QueryEntityMask != StaticMotionEntityMaskLab || spec.QueryEntityMask != document.QueryEntityMask ||
			(document.ActivationProfile != "aa10-initial-water2-road13-v1" && document.ActivationProfile != "aa10-initial-water2-river3-road13-v1"))) {
		return nil, fmt.Errorf("static source query channel mismatch")
	}
	radius := float64(math.Float32frombits(document.RadiusBits))
	if !sceneFinite(radius) || radius <= 0 || radius > 100 {
		return nil, fmt.Errorf("invalid certified static radius")
	}
	scene := &CompiledStaticSceneLab{min: spec.WorldMin, max: spec.WorldMax,
		radius: radius, margin: document.Margin, parts: make([]staticPartLab, 0, spec.Parts), queryEntityMask: document.QueryEntityMask}
	digest, _ := hex.DecodeString(spec.SHA256) // asset.Read already checked exact SHA width/encoding.
	copy(scene.identity[:], digest)
	rows := make(map[uint32]bool, spec.Records)
	bindings := make(map[[5]uint32]bool, spec.Parts)
	excludedParts := 0
	excludedBigFirParts := 0
	indexedFaces := 0
	for index, row := range document.Records {
		if rows[row.Row] || row.Key == "" || len(row.Key) > 1024 ||
			(motion && row.Row != uint32(index)) ||
			(row.Kind != 1 && row.Kind != 2 && (!motion || (row.Kind != 9 && row.Kind != 11 && row.Kind != 13))) {
			return nil, fmt.Errorf("ambiguous static source record")
		}
		rows[row.Row] = true
		if motion && row.Kind != 1 && row.Kind != 2 {
			if len(row.Parts) != 0 {
				return nil, fmt.Errorf("non-CGF reference cannot impersonate a physical part")
			}
			switch row.Kind {
			case 9:
				if row.Status != "RenderDecalOutsideCompiledCollisionProfile" || row.ExcludedClass != 0 || row.VolumeType != 0 {
					return nil, fmt.Errorf("unqualified decal source")
				}
			case 11:
				// Original fresh CPhysArea+47=5 is packed into grid bits20..22;
				// the original ray/primitive enumerators exclude it for10107.
				// This says nothing about buoyancy or a mask including class5.
				water := row.Status == "PhysicalAreaExcludedByMotionEntityMask" && row.ExcludedClass == 5 && row.VolumeType == 2 &&
					row.PrimaryPoints == nil && row.ArchivedPhysicsPoints == nil && document.QueryEntityMask&(uint32(1)<<5) == 0
				riverProfile := document.ActivationProfile == "aa10-initial-water2-river3-road13-v1" && row.VolumeType == 3 &&
					row.PrimaryPoints != nil && *row.PrimaryPoints == 4 && row.ArchivedPhysicsPoints != nil
				riverEmpty := riverProfile && row.Status == "NoArchivedRiverPhysicsContour_FreshCompiledProfile" && row.ExcludedClass == 0 && *row.ArchivedPhysicsPoints == 0
				riverArea := riverProfile && row.Status == "PhysicalAreaExcludedByMotionEntityMask" && row.ExcludedClass == 5 &&
					*row.ArchivedPhysicsPoints >= 4 && *row.ArchivedPhysicsPoints <= 4096 && *row.ArchivedPhysicsPoints%2 == 0 && document.QueryEntityMask&(uint32(1)<<5) == 0
				if !water && !riverEmpty && !riverArea {
					return nil, fmt.Errorf("unqualified water/river source")
				}
			case 13:
				if row.Status != "NoArchivedRoadCollision_FreshCompiledProfile" || row.ExcludedClass != 0 || row.VolumeType != 0 {
					return nil, fmt.Errorf("unqualified fresh road source")
				}
			}
			continue
		}
		if row.ExcludedClass != 0 || row.VolumeType != 0 {
			return nil, fmt.Errorf("CGF physical source cannot use a query-class exclusion")
		}
		if len(row.Parts) == 0 {
			// No fallback renderer/procedural geometry is implemented by this
			// compiled-archive loader. This is not global NoCollision evidence.
			if row.Status != "NoArchivedPhysicalShapes_ConditionalKnownProducerAbsence" {
				return nil, fmt.Errorf("unaccounted empty static source record")
			}
			continue
		}
		if row.Status != "Bounded_CompiledArchive_RNE_Profile" || !row.All {
			return nil, fmt.Errorf("static parts/helpers incomplete")
		}
		for _, part := range row.Parts {
			key := [5]uint32{row.Row, part.Physical, part.Node, part.Mesh, part.Slot}
			if part.Physical == 0 || part.Node == 0 || part.Mesh == 0 || part.Slot > 3 ||
				len(part.Box) != 6 || len(part.Bits) != 3 || len(scene.parts) == spec.Parts || bindings[key] {
				return nil, fmt.Errorf("invalid static physical binding")
			}
			bindings[key] = true
			var lo, hi [3]float32
			for axis := 0; axis < 3; axis++ {
				if len(part.Bits[axis]) != 2 {
					return nil, fmt.Errorf("invalid static interval width")
				}
				lo[axis], hi[axis] = math.Float32frombits(part.Bits[axis][0]), math.Float32frombits(part.Bits[axis][1])
				if !sceneFinite(float64(lo[axis])) || !sceneFinite(float64(hi[axis])) || lo[axis] > hi[axis] ||
					float64(lo[axis]) != part.Box[axis] || float64(hi[axis]) != part.Box[axis+3] {
					return nil, fmt.Errorf("static enclosure bits/value disagreement")
				}
			}
			excluded := false
			if part.NativeFlags != nil {
				if !motionAuxiliary {
					return nil, fmt.Errorf("native auxiliary flags require their explicit source profile")
				}
				var err error
				excluded, err = staticMotionAuxiliaryExcludedForProfileLab(document.PartSelectionProfile, row.Kind, row.Key, part.Physical, part.Node, part.Mesh, part.Slot, part.NativeFlags)
				if err != nil {
					return nil, err
				}
				excludedParts++
				if excluded && row.Key == "game/objects/env/05_nature/04_subpol/sub_tree_bigfir01.cgf" {
					excludedBigFirParts++
				}
			}
			indexed, err := staticIndexedBoxesLab(part.Indexed, lo, hi)
			indexedFaces += len(indexed)
			if err != nil || indexedFaces > 16384 || (part.Indexed != nil && excluded) {
				return nil, fmt.Errorf("invalid indexed static source: %v", err)
			}
			scene.parts = append(scene.parts, staticPartLab{min: Vec2{lo[0], lo[1]}, max: Vec2{hi[0], hi[1]}, row: row.Row,
				physical: part.Physical, node: part.Node, mesh: part.Mesh, slot: part.Slot, queryExcluded: excluded, indexed: indexed})
		}
	}
	if motionAuxiliary && excludedParts == 0 || motionV4 && excludedBigFirParts == 0 {
		return nil, fmt.Errorf("auxiliary profile contains no qualified part")
	}
	if len(scene.parts) != spec.Parts {
		return nil, fmt.Errorf("static physical binding count mismatch")
	}
	seenProjections := make(map[[5]uint32]bool, len(projections))
	for i, p := range projections {
		if p == nil || p.scene != scene.identity || (p.binding != [5]uint32{197, 33, 35, 34, 0} && p.binding != [5]uint32{137, 33, 35, 34, 0}) || seenProjections[p.binding] {
			return nil, fmt.Errorf("static projection source mismatch")
		}
		seenProjections[p.binding] = true
		found := false
		for _, part := range scene.parts {
			if [5]uint32{part.row, part.physical, part.node, part.mesh, part.slot} == p.binding {
				if part.indexed != nil {
					return nil, fmt.Errorf("ambiguous static part refinements")
				}
				// The original coarse cull must contain every vertex from every frame.
				if float64(p.min.x)/1024 < float64(part.min.X) || float64(p.min.y)/1024 < float64(part.min.Y) || float64(p.max.x)/1024 > float64(part.max.X) || float64(p.max.y)/1024 > float64(part.max.Y) {
					return nil, fmt.Errorf("static projection outside source enclosure")
				}
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("static projection binding absent")
		}
		scene.projections[i] = p
	}
	return scene, nil
}

func (s *CompiledStaticSceneLab) Identity() [32]byte {
	if s == nil {
		return [32]byte{}
	}
	return s.identity
}

// SeparateSegment tests the axis-aligned superset of the swept XY disk against
// every selected part. Raw source parts remain retained; only an explicit
// native-qualified query profile can exclude one. Contact is overlap. Inflation rounds OUTWARD in float64;
// all source endpoints/bounds are exact float32 values. All raw parts stay retained.
// Z/height are irrelevant only for a proven disjoint XY projection. Unknown or
// overlap cannot be used as movement clearance, and other scene gates still apply.
func (s *CompiledStaticSceneLab) SeparateSegment(identity [32]byte, from, to Vec2, radius float32) StaticSeparationLab {
	return s.SeparateSegmentForQueryLab(identity, from, to, radius, 0)
}

// SeparateSegmentForQueryLab binds class exclusions to the exact qualified
// channel. The older unqualified API deliberately returns Unknown for v2.
func (s *CompiledStaticSceneLab) SeparateSegmentForQueryLab(identity [32]byte, from, to Vec2, radius float32, entityMask uint32) StaticSeparationLab {
	if s == nil || identity != s.identity || !sceneFinite(float64(radius)) || radius < 0 || float64(radius) > s.radius ||
		(s.queryEntityMask != 0 && entityMask != s.queryEntityMask) ||
		!sceneFinite(float64(from.X)) || !sceneFinite(float64(from.Y)) ||
		!sceneFinite(float64(to.X)) || !sceneFinite(float64(to.Y)) {
		return StaticSeparationUnknownLab
	}
	inflation := math.Nextafter(float64(radius)+s.margin, math.Inf(1))
	loX := math.Nextafter(math.Min(float64(from.X), float64(to.X))-inflation, math.Inf(-1))
	loY := math.Nextafter(math.Min(float64(from.Y), float64(to.Y))-inflation, math.Inf(-1))
	hiX := math.Nextafter(math.Max(float64(from.X), float64(to.X))+inflation, math.Inf(1))
	hiY := math.Nextafter(math.Max(float64(from.Y), float64(to.Y))+inflation, math.Inf(1))
	if loX < float64(s.min.X) || loY < float64(s.min.Y) || hiX > float64(s.max.X) || hiY > float64(s.max.Y) {
		return StaticSeparationUnknownLab
	}
	for _, part := range s.parts {
		if part.queryExcluded {
			continue
		}
		if hiX < float64(part.min.X) || loX > float64(part.max.X) || hiY < float64(part.min.Y) || loY > float64(part.max.Y) {
			continue
		}
		if part.indexed != nil {
			// All mapped source faces are retained. Disjoint XY supersets are
			// sufficient at any height; no normal/material/height is filtered.
			for _, box := range part.indexed {
				if !(hiX < float64(box.min.X) || loX > float64(box.max.X) || hiY < float64(box.min.Y) || loY > float64(box.max.Y)) {
					return StaticEnclosureOverlapLab
				}
			}
			continue
		}
		separated := false
		for _, p := range s.projections {
			if p != nil && p.binding == [5]uint32{part.row, part.physical, part.node, part.mesh, part.slot} {
				result := p.separateSegment(from, to, inflation)
				if result != StaticEnclosuresSeparatedLab {
					return result
				}
				separated = true
				break
			}
		}
		if !separated {
			return StaticEnclosureOverlapLab
		}
	}
	return StaticEnclosuresSeparatedLab
}
