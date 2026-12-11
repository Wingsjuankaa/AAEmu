package entity

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	spawnclock "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
)

func TestOriginalSpawnCapsuleRetailRockPairSourceLab(t *testing.T) {
	root, cohortPath, terrainPath := os.Getenv("ZONEGO_SPAWN_ROCK_SOURCE"), os.Getenv("ZONEGO_SPAWN_COHORT_INPUT"), os.Getenv("ZONEGO_SPAWN_TERRAIN")
	basePath, motionPath := os.Getenv("ZONEGO_GUARD_CATALOG"), os.Getenv("ZONEGO_MOVEMENT_CATALOG")
	cellPath := os.Getenv("ZONEGO_SPAWN_CELL")
	if root == "" || cohortPath == "" || terrainPath == "" || basePath == "" || motionPath == "" || cellPath == "" {
		t.Skip("explicit original rock, cohort, terrain and definition sources required")
	}
	read := func(path, expected string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != expected {
			t.Fatal("source hash differs", path)
		}
		return raw
	}
	base, err := catalog.Load(basePath, "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := NewContent(base)
	if err != nil {
		t.Fatal(err)
	}
	movement, err := catalog.Load(motionPath, "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61")
	if err != nil {
		t.Fatal(err)
	}
	models, err := NewMotionModels(content, movement)
	if err != nil {
		t.Fatal(err)
	}
	shape, err := models.ActorSpawnCapsuleLab(7648)
	if err != nil || shape.ActorModelID != 77 || shape.StanceRowID != 1626 {
		t.Fatal(shape, err)
	}
	if _, err := models.Ground(7648, .6, 1); err != nil {
		t.Fatal("verified ground-source profile", err)
	}
	var cohort struct {
		Origin [2]float32 `json:"zone_origin"`
		Spawns []struct {
			X, Y, Z, Scale float32
			ID             uint32 `json:"spawner_id"`
			Template       uint32 `json:"template_id"`
		} `json:"source_cohort"`
	}
	if err := json.Unmarshal(read(cohortPath, "395dddc3d022ba970b25d616e849d46a47b6704e4fbcd9c6969a251414283884"), &cohort); err != nil || len(cohort.Spawns) != 5 || cohort.Origin != ([2]float32{14336, 13312}) {
		t.Fatal("original cohort", err)
	}
	spawn := cohort.Spawns[0]
	if spawn.ID != 4904 || spawn.Template != 7648 || spawn.Scale != .6 {
		t.Fatal("different representative", spawn)
	}
	var witness struct {
		Cell    string `json:"source_cell_SHA256"`
		Records []struct {
			Row      int        `json:"record_row"`
			Binding  [5]uint32  `json:"binding"`
			Matrix   [12]uint32 `json:"source_matrix34_bits"`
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
	framePath := filepath.Join(root, "original-rock-frames.v1.json")
	if err := json.Unmarshal(read(framePath, "278b26ed59224665feaab41a8fb2339438f63eb9cd94e6ce1680a1fed7a4bb84"), &witness); err != nil || len(witness.Records) != 2 || witness.Cell != "fc43db6c0058f3d6010342ebff4ca110887dff4dc037ebae291c132297856d90" {
		t.Fatal("original cell frame witness", err)
	}
	hierarchy, err := geometry.LoadCGFPartHierarchyLab(filepath.Join(root, "source/game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.cgf"), "42bc400a71df18b45a5b7787bac3f99138f0fb2eef3da9454108914498981d5c")
	if err != nil || hierarchy.NodeCount() != 4 || hierarchy.PartCount() != 1 {
		t.Fatal("complete original hierarchy", err)
	}
	part, blob, err := hierarchy.Part(0)
	if err != nil || part.PhysicalChunk.ID != 32 || part.Slot != 0 || blob.InputSHA256() != "a46beb302e9a175bc91c330fb6e21f6e44b1b624b01114fd53ac515503799908" {
		t.Fatal("original referenced physical stream", part, err)
	}
	node, err := hierarchy.Node(int(part.NodeRow))
	if err != nil || node.NodeChunk.ID != 34 || node.MeshID != 33 || node.ParentID != 24 {
		t.Fatal("physical binding", node, err)
	}
	var sourceMaterialName [128]byte
	if _, err := hierarchy.ReadSourceAt(sourceMaterialName[:], int64(node.MaterialChunk.Offset)+24); err != nil {
		t.Fatal(err)
	}
	if string(bytes.TrimRight(sourceMaterialName[:], "\x00")) != "jungle_rock_a_new" {
		t.Fatal("different referenced CGF material")
	}
	cell, err := geometry.LoadCompiledObjectCell(cellPath, witness.Cell)
	if err != nil {
		t.Fatal(err)
	}
	placements, err := geometry.IndexCompiledPlacementsVoxelArchiveLab(cell)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []struct {
		kind geometry.CompiledCellTable
		row  int
		key  string
	}{
		{geometry.CompiledCellStatObjects, 64, "game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.cgf"},
		{geometry.CompiledCellMaterials, 49, "game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new"},
	} {
		name, err := cell.NameRaw(table.kind, table.row)
		if err != nil {
			t.Fatal(err)
		}
		// The existing30161ce0 layout is prefix4 followed by bounded path256.
		end := bytes.IndexByte(name[4:], 0)
		if end <= 0 || string(name[4:4+end]) != table.key {
			t.Fatal("source name-table binding", table.row)
		}
	}
	surfaces, err := geometry.LoadFreshSurfaceCatalogLab(filepath.Join(root, "source/game/libs/materialeffects/surfacetypes.xml"), "806662e89eafa0d7abf9167bccdb52e8ed6a7ec969ad84e4b4fc56362ae4881a")
	if err != nil {
		t.Fatal(err)
	}
	material, err := geometry.LoadSourceMaterialSurfacesLab(filepath.Join(root, "source/game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.mtl"), "b22a6a122d88d47217f438a989ccfb69f0b9cefe9dc270671c16c903f73ff503", surfaces)
	if err != nil || material.Count() != 3 {
		t.Fatal("original flat rock material", err)
	}
	materialFlags, known := material.RootFlagsRaw()
	if !known || materialFlags != 0x80100 {
		t.Fatal("original material flags", materialFlags, known)
	}
	for i := 0; i < material.Count(); i++ {
		surface, found := material.Surface(i)
		if !found || surface.Name != "mat_rock" || surface.TypeFlags != 0 || !surface.PhysicsFlagsKnown || surface.PhysicsFlags != 3 {
			t.Fatal("original rock surface", i, surface)
		}
	}
	effects, err := geometry.ProjectMeshMaterialEffectsLab(blob, material)
	if err != nil || effects != (geometry.MeshMaterialEffectsLab{BreakableIndex: -1}) {
		t.Fatal("original mesh material effects", effects, err)
	}
	// Source local matrices in the proxy's complete ancestor chain are identity.
	// Preserve other nodes/LOD in the hierarchy instead of assigning them physics.
	for i := 0; i < hierarchy.NodeCount(); i++ {
		n, err := hierarchy.Node(i)
		if err != nil {
			t.Fatal(err)
		}
		if n.Properties.Size != 0 || n.Name() == "colltype_player" {
			t.Fatal("unqualified properties or extra collision child")
		}
		if n.NodeChunk.ID != 24 && n.NodeChunk.ID != 34 {
			continue
		}
		mapping := [12]int{0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14}
		identity := [12]uint32{0x3f800000, 0, 0, 0, 0, 0x3f800000, 0, 0, 0, 0, 0x3f800000, 0}
		for j, k := range mapping {
			if n.MatrixRaw16Bits[k] != identity[j] {
				t.Fatal("nonidentity source ancestor", n.NodeChunk.ID, j)
			}
		}
	}
	header, err := blob.MeshHeader()
	if err != nil || header.VertexCount != 686 || header.TriangleCount != 1182 || header.FlagsRaw != 32 {
		t.Fatal(header, err)
	}
	terrain, err := geometry.LoadNativeTerrainCellSamplesV1(terrainPath, "9f5e5041a37ae877f8d2aa59a9967eb860530f0b34307b3ec524d407bf8348e0", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	height, err := terrain.SourceHeightAt(spawn.X, spawn.Y)
	if err != nil {
		t.Fatal(err)
	}
	groundZ := float32(float32(height+float32(.1)) + float32(.4))
	var reports []map[string]any
	seenRows := make(map[int]bool)
	for _, record := range witness.Records {
		if record.Binding != ([5]uint32{uint32(record.Row), 32, 34, 33, 0}) || (record.Row != 1497 && record.Row != 1498) || len(record.Families) != 4 {
			t.Fatal("different original part/frame", record.Row)
		}
		if seenRows[record.Row] {
			t.Fatal("duplicate source row", record.Row)
		}
		seenRows[record.Row] = true
		brush, err := placements.Brush(record.Row)
		if err != nil || brush.StatObjectIndex != 64 || brush.MaterialIndex != 49 || brush.TransformBits != record.Matrix {
			t.Fatal("original cell/record/frame/material join", record.Row, err)
		}
		var raw [132]byte
		if n, err := placements.ReadRecordAt(record.Row, raw[:], 0); err != nil || n != len(raw) {
			t.Fatal("original brush raw fields", record.Row, err)
		}
		brushFlags := binary.LittleEndian.Uint32(raw[24:]) & 0xfffffcff
		if materialFlags&0x2000 != 0 {
			brushFlags |= 0x400000
		} else {
			brushFlags &^= 0x400000
		}
		// Source-based fresh installation ONLY. Check both breakage branches and
		// both Model400 values instead of fabricating current Native settings.
		var projectedFlags []uint32
		for _, disabled := range []bool{false, true} {
			for _, modelFlags := range []uint32{0, 0x400} {
				partFlags := geometry.ProjectCompoundPrimaryPartFlagsLab(geometry.CompoundPrimaryFlagsInputLab{PriorRequestFlags: 0x1fdff, StatObjFlags: effects.StatObjFlagsOR, ModelFlags: modelFlags, BreakageDisabled: disabled, ChildName: node.Name()})
				flags, err := geometry.ProjectBrushMaterialPartFlagsLab(partFlags.Stored, brushFlags, material)
				if err != nil || flags&3 == 0 {
					t.Fatal("source fresh part excluded by area requireAny3", record.Row, flags, err)
				}
				projectedFlags = append(projectedFlags, flags)
			}
		}
		var matrix geometry.RawBrushMatrix34
		for i, bits := range record.Matrix {
			matrix[i] = math.Float32frombits(bits)
		}
		matrix[3] = float32(matrix[3] + 14336)
		matrix[7] = float32(matrix[7] + 14336)
		matrix[11] = float32(matrix[11] + float32(0))
		pose, err := geometry.ExtractBrushPoseIEEELab(matrix)
		if err != nil {
			t.Fatal(err)
		}
		composed, err := geometry.ComposePhysicalFrameIEEELab(geometry.PhysicalPoseIEEE{Position: pose.EntityPose.Position, Quaternion: pose.EntityPose.Quaternion}, geometry.PhysicalPartPoseIEEE{Quaternion: [4]float32{0, 0, 0, 1}, Scale: pose.Scale})
		if err != nil {
			t.Fatal(err)
		}
		frame := composed.Frame
		for _, family := range record.Families {
			if !family.Collapsed {
				t.Fatal("unresolved pose interval", record.Row)
			}
			for i, pair := range family.Frame.Position {
				if pair[0] != pair[1] || math.Float32bits([3]float32{frame.Position.X, frame.Position.Y, frame.Position.Z}[i]) != pair[0] {
					t.Fatal("Go/source frame position mismatch", record.Row, i)
				}
			}
			for i, pair := range family.Frame.Basis {
				if pair[0] != pair[1] || math.Float32bits(frame.Basis[i]) != pair[0] {
					t.Fatal("Go/source frame basis mismatch", record.Row, i)
				}
			}
			if family.Frame.Scale[0] != family.Frame.Scale[1] || math.Float32bits(frame.Scale) != family.Frame.Scale[0] {
				t.Fatal("Go/source frame scale mismatch", record.Row)
			}
		}
		for _, increment := range []float32{0, 1} {
			groundCandidate := [3]float32{float32(spawn.X + cohort.Origin[0]), float32(spawn.Y + cohort.Origin[1]), groundZ}
			occupancy, err := NewOriginalSpawnOccupancyQueryLab(groundCandidate, shape, 1)
			if err != nil || occupancy.Center[2] != float32(groundZ+shape.CenterOffsetZ) || occupancy.EntityMask != 8 {
				t.Fatal("original occupancy preparation", occupancy, err)
			}
			// Both explicit physical-result branches, not an observed World answer.
			candidate, err := occupancy.ApplyPhysicalResult(true, increment)
			if err != nil || candidate[2] != float32(groundZ+increment) {
				t.Fatal("original conditional occupancy effect", candidate, err)
			}
			request, err := NewOriginalAreaSpawnSweepLab(candidate, shape)
			if err != nil {
				t.Fatal(err)
			}
			// Explicit successful fresh kind1 installation: constructor class0,
			// registration's low3 class bits and the ordinary enumerator test.
			// This says nothing about an observed Native entity or other gates.
			if !geometry.PrimitiveSpatialClassBitMatchesLab(request.EntityMask, 0) || geometry.PrimitiveSpatialClassBitMatchesLab(occupancy.EntityMask, 0) {
				t.Fatal("fresh brush must enter area mask5 and be absent from occupancy mask8")
			}
			retained := float64(1e10)
			leafHits, selected, rejectedFF := 0, 0, 0
			var closest map[string]any
			for triangle := 0; triangle < int(header.TriangleCount); triangle++ {
				material, present, err := blob.Material(triangle)
				if err != nil {
					t.Fatal(err)
				}
				if present && material == 0xff {
					rejectedFF++
					continue
				}
				ids, err := blob.Triangle(triangle)
				if err != nil {
					t.Fatal(err)
				}
				var vertices [3]geometry.Vec3
				for j, id := range ids {
					vertices[j], err = blob.Vertex(int(id))
					if err != nil {
						t.Fatal(err)
					}
				}
				normal, err := geometry.TriangleNormalIEEELab(blob, triangle)
				if err != nil {
					t.Fatal(err)
				}
				prepared, err := geometry.PrepareOriginalAreaCapsuleTrianglePairIEEELab(geometry.AreaCapsuleTrianglePairIEEEInput{SweepCenter: geometry.Vec3{X: request.Center[0], Y: request.Center[1], Z: request.Center[2]}, Radius: shape.Radius, HalfHeight: shape.HalfHeight, MeshFrame: frame, LocalVertices: vertices, LocalNormal: normal.Normal})
				if err != nil {
					t.Fatal(err)
				}
				leaf, hit, err := geometry.UnprojectCapsuleTriangleParallelIEEELab(prepared.Leaf)
				if err != nil {
					t.Fatal(triangle, err)
				}
				if !hit {
					continue
				}
				leafHits++
				travel, kept, err := geometry.ReduceCapsuleSweepContactIEEELab(leaf, prepared.CastDirection, prepared.CastLength, retained)
				if err != nil {
					t.Fatal(err)
				}
				if !kept {
					continue
				}
				selected++
				retained = travel
				closest = map[string]any{"triangle": triangle, "material_present": present, "material_byte": material, "leaf": leaf, "travel_double": travel, "travel_float32": float32(travel)}
			}
			var proposed [3]float32
			var admissible bool
			if closest != nil {
				proposed, admissible, err = request.ApplySourceResult(true, float32(retained))
				if err != nil {
					t.Fatal(err)
				}
			}
			// Pin the source-data decision, not incidental counts of intermediate
			// contacts. Eligibility and the occupancy branch remain conditional.
			if record.Row == 1498 {
				if closest == nil || closest["triangle"] != 411 || closest["material_byte"] != byte(1) || admissible || proposed != candidate {
					t.Fatal("original rock must reject this birth under either height branch", increment, closest, admissible, proposed)
				}
				rise := float32(500 - float32(retained))
				if rise < float32(2.89-increment) || rise > float32(2.91-increment) {
					t.Fatal("original rock obstruction height", increment, rise)
				}
				//39348a40 validates BEFORE emitting.39348af0's failure schedules
				//1000ms; it is distinct from the earlier intra-call spacing loop.
				controller, err := spawnclock.NewController(spawnclock.Rules{Min: 0, Max: 1})
				if err != nil {
					t.Fatal(err)
				}
				if err := controller.Activate(0, 1000); err != nil {
					t.Fatal(err)
				}
				attempt, ready, err := controller.Begin(0, true)
				if err != nil || !ready {
					t.Fatal("initial source preparation", ready, err)
				}
				if err := controller.Finish(attempt, spawnclock.RetryShort); err != nil {
					t.Fatal(err)
				}
				if state := controller.State(); state.Reserved != 0 || state.Queued != 1 || state.InFlight || state.RetryMS != 1000 {
					t.Fatal("physical rejection reserved a population unit", state)
				}
				if _, ready, err := controller.Begin(999, true); err != nil || ready {
					t.Fatal("physical rejection retried synchronously", ready, err)
				}
				retry, ready, err := controller.Begin(1000, true)
				if err != nil || !ready || retry.Key != attempt.Key || retry.Token <= attempt.Token {
					t.Fatal("delayed attempt must retain job with a fresh attempt token", retry, err)
				}
				if err := controller.Finish(retry, spawnclock.RetryShort); err != nil {
					t.Fatal(err)
				}
			} else if increment == 0 {
				if closest == nil || closest["triangle"] != 1118 || !admissible || proposed[2] <= candidate[2] || proposed[2] >= float32(candidate[2]+1) {
					t.Fatal("original lower rock must produce a sub-metre conditional adjustment", closest, admissible, proposed)
				}
			} else if closest != nil || leafHits != 0 {
				t.Fatal("original lower rock unexpectedly contacts the elevated sweep", closest, leafHits)
			}
			reports = append(reports, map[string]any{"row": record.Row, "frame": frame, "fresh_part_flags_conditional": projectedFlags, "source_fresh_requireAny3_matches_all_checked_branches": true, "column_lengths_match": pose.ColumnLengthsMatch, "occupancy_increment_conditional": increment, "candidate": candidate, "leaf_hits": leafHits, "selected_updates": selected, "rejected_material_FF": rejectedFF, "closest": closest, "height_rule_if_this_contact_is_eligible": admissible, "proposed_if_eligible": proposed, "no_contact_does_not_prove_World_Clear": true})
		}
	}
	report := map[string]any{"schema": "original4904-rock-numeric-pair-proof-v1", "template": 7648, "actor_model": 77, "capsule": shape, "source_height": height, "ground_candidate_Z": groundZ, "terrain_frame_explicit_logical_cell": [2]int{0, 1}, "Native_terrain_registration_accepted": false, "records": reports, "all4_source_pose_families_equal_Go_frames": true, "geometry_shared_one_CGF_one_blob": true, "source_material_and_cell_joins_verified": true, "fresh_class0_area_mask5_matches": true, "fresh_class0_occupancy_mask8_matches": false, "source_physical_occupancy_consumer_used": true, "source_rejection_existing_1000ms_controller_verified": true, "fresh_part_projection_matches_requireAny3": true, "current_part_flags_known": false, "entity_selection_known": false, "occupancy_branch_observed": false, "Native_CVar_value_observed": false, "Native_World_query_accepted": false, "World_actors_created": 0}
	body, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("ZONEGO_SPAWN_ROCK_RESULT"); path != "" {
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range reports {
		t.Log("original rock", row["row"], "conditional increment", row["occupancy_increment_conditional"], "leaf hits", row["leaf_hits"], "closest", row["closest"])
	}
}
