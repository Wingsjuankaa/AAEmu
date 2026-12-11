package entity

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

func TestOriginalSpawnCapsuleRetailRockPairSourceLab(t *testing.T) {
	root, cohortPath, terrainPath := os.Getenv("ZONEGO_SPAWN_ROCK_SOURCE"), os.Getenv("ZONEGO_SPAWN_COHORT_INPUT"), os.Getenv("ZONEGO_SPAWN_TERRAIN")
	basePath, motionPath := os.Getenv("ZONEGO_GUARD_CATALOG"), os.Getenv("ZONEGO_MOVEMENT_CATALOG")
	cellPath := os.Getenv("ZONEGO_SPAWN_CELL")
	placementsPath := os.Getenv("ZONEGO_SPAWN_PLACEMENTS")
	if root == "" || cohortPath == "" || terrainPath == "" || basePath == "" || motionPath == "" || cellPath == "" || placementsPath == "" {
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
	groundZ, err := OriginalAreaSpawnGroundZLab(height)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := placement.Load(placementsPath, "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf")
	if err != nil {
		t.Fatal(err)
	}
	exerciseRuntimeReject := func(request OriginalAreaSpawnSweepLab, retained float64) {
		t.Helper()
		runtime, err := NewPopulationRuntime(content, scene, 1)
		if err != nil {
			t.Fatal(err)
		}
		index := runtime.signalPlacement(4904)
		if index < 0 {
			t.Fatal("original4904 runtime placement missing")
		}
		// Explicit test scope, preserving the complete source scene/catalog.
		// This does not activate or announce the other original placements.
		for i := range runtime.placements {
			runtime.placements[i].coldActive = i == index
		}
		r := &runtime.placements[index]
		oracle, reason, err := content.preparePlacementSampler(scene, r.sampler.placement, 1)
		if err != nil || reason != "eligible" {
			t.Fatal(reason, err)
		}
		prepareGround := func(s Spawn, _ int64) ([3]float32, error) {
			h, err := terrain.SourceHeightAt(s.X, s.Y)
			if err != nil {
				return [3]float32{}, err
			}
			z, err := OriginalAreaSpawnGroundZLab(h)
			return [3]float32{s.X, s.Y, z}, err
		}
		if err := runtime.SetAreaSpawnPreparationLab(4904, prepareGround); err != nil {
			t.Fatal(err)
		}
		var seen []Spawn
		unqualified := errors.New("second candidate not covered by this exact contact witness")
		if err := runtime.SetSpawnAdmissionLab(4904, func(s Spawn, _ int64) ([3]float32, bool, error) {
			seen = append(seen, s)
			if len(seen) > 1 {
				return [3]float32{}, false, unqualified
			}
			if s.SpawnerID != 4904 || s.TemplateID != 7648 || s.X != spawn.X || s.Y != spawn.Y || s.Z != groundZ || s.Scale != spawn.Scale {
				return [3]float32{}, false, errors.New("source sampler does not match original birth0 witness")
			}
			position, accepted, err := request.ApplySourceResult(true, float32(retained))
			return [3]float32{s.X, s.Y, position[2]}, accepted, err
		}); err != nil {
			t.Fatal(err)
		}
		if err := runtime.Start(0); err != nil {
			t.Fatal(err)
		}
		before := make([]SlotState, runtime.registry.Capacity())
		for i := range before {
			before[i], _ = runtime.registry.SlotState(i)
		}
		frames, notices, err := runtime.Step(0)
		if err != nil || len(frames) != 0 || len(notices) != 1 || notices[0].Kind != "population_candidate_rejected" || len(seen) != 1 {
			t.Fatal("real source contact escaped preannouncement rejection", notices, err)
		}
		if state := r.controller.State(); state.Reserved != 0 || state.Queued != r.rules.Max || state.InFlight || state.RetryMS != 1000 {
			t.Fatal("real source rejection changed population", state)
		}
		if runtime.registry.Summary().Requested != 0 || runtime.Summary().AnnouncedUnits != 0 {
			t.Fatal("real rejected candidate generated a World request")
		}
		buffer := make([]Spawn, 0, oracle.MaxChildren())
		first, lease, err := oracle.Sample(notices[0].Attempt.Key, 1, buffer)
		firstPrepared := first[0]
		firstPosition, prepErr := prepareGround(firstPrepared, 0)
		firstPrepared.X, firstPrepared.Y, firstPrepared.Z = firstPosition[0], firstPosition[1], firstPosition[2]
		if err != nil || prepErr != nil || firstPrepared != seen[0] {
			t.Fatal("original first sampler candidate", err)
		}
		if err := oracle.Release(lease); err != nil {
			t.Fatal(err)
		}
		if r.sampler.pcg != oracle.pcg {
			t.Fatal("physical rejection restored source sampler RNG")
		}
		if due, ok := runtime.NextWakeMS(); !ok || due != 1000 {
			t.Fatal("original delayed retry", due, ok)
		}
		if f, n, err := runtime.Step(999); err != nil || len(f)+len(n) != 0 || len(seen) != 1 {
			t.Fatal("real rejected candidate retried too early", err)
		}
		next, _, err := oracle.Sample(lease.Key, 1, buffer)
		if err != nil {
			t.Fatal(err)
		}
		nextPrepared := next[0]
		nextPosition, prepErr := prepareGround(nextPrepared, 1000)
		nextPrepared.X, nextPrepared.Y, nextPrepared.Z = nextPosition[0], nextPosition[1], nextPosition[2]
		frames, _, err = runtime.Step(1000)
		if !errors.Is(err, ErrSpawnAdmissionUnavailableLab) || !errors.Is(err, unqualified) || prepErr != nil || len(frames) != 0 || len(seen) != 2 || seen[1] != nextPrepared || r.sampler.pcg != oracle.pcg {
			t.Fatal("source retry did not resample/fail closed", seen, err)
		}
		for i, old := range before {
			current, _ := runtime.registry.SlotState(i)
			if current != old {
				t.Fatal("source rejection consumed a World life/slot", i)
			}
		}
		checkPopulation(t, runtime)
		if _, _, err := runtime.Stop(1001); err != nil || !runtime.Clean() {
			t.Fatal("source rejection/unknown cleanup", err)
		}
		checkPopulation(t, runtime)
	}
	var reports []map[string]any
	freshSources, err := geometry.LoadFreshRockMeshParts1497And1498Lab(geometry.FreshStaticMeshPartFilesLab{
		Cell:     cellPath,
		CGF:      filepath.Join(root, "source/game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.cgf"),
		Material: filepath.Join(root, "source/game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.mtl"),
		Surfaces: filepath.Join(root, "source/game/libs/materialeffects/surfacetypes.xml"),
	})
	if err != nil {
		t.Fatal("Go-owned fresh source initialization", err)
	}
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
		// Read the source through its existing current-state lease, with a scope
		// and independent instance flags. This initializes actual Go-owned fresh
		// state, not a Native entity or a World selection/completeness proof.
		scope := [32]byte{213, byte(record.Row)}
		lease, err := geometry.NewFreshStaticMeshPartLeaseLab(freshSources[record.Row-1497], scope)
		if err != nil {
			t.Fatal(err)
		}
		defer lease.Close()
		current, ok := lease.Current(scope)
		if !ok || current.RecordRow != uint32(record.Row) || current.Frame != frame || current.InitialFlags&3 == 0 {
			t.Fatal("fresh source instance differs from original witness", current, ok)
		}
		frame = current.Frame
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
			spatial, err := NewOriginalSpawnOccupancySpatialQueryLab(groundCandidate, shape)
			if err != nil || spatial.Radius() != 2 || spatial.Candidate() != groundCandidate || spatial.Bank() != 1 {
				t.Fatal("original7648 spatial request must use candidate rather than collider center", spatial, err)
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
			retained := float64(500) // source039 pair seed; World minimum is separate
			leafHits, selected, rejectedFF, rejectedBoxTriangle := 0, 0, 0, 0
			var closest map[string]any
			var retainedPoint, retainedOrigin geometry.Vec3
			// Candidate projection on the original swept COBB route, not an
			// exhaustive triangle loop. Leaf effects/World eligibility remain
			// conditional; the roster alone is never a World Clear.
			sweptA, frameA, err := geometry.PrepareOriginalAreaCapsuleBVIEEELab(geometry.Vec3{X: request.Center[0], Y: request.Center[1], Z: request.Center[2]}, shape.Radius, shape.HalfHeight)
			if err != nil {
				t.Fatal(err)
			}
			relative, err := geometry.RelativeSweptMeshFrameIEEELab(frameA, frame)
			if err != nil {
				t.Fatal(err)
			}
			candidates, err := geometry.EnumerateCOBBSweptCandidatesIEEELab(blob, sweptA, relative)
			if err != nil {
				t.Fatal(record.Row, increment, err)
			}
			var candidateTriangles []int
			for _, leaf := range candidates.Leaves {
				for j := int32(0); j < leaf.Count; j++ {
					candidateTriangles = append(candidateTriangles, int(leaf.First+j))
				}
			}
			t.Logf("row=%d increment=%g BV visits=%d candidate triangles=%d/%d", record.Row, increment, candidates.VisitedNodes, len(candidateTriangles), header.TriangleCount)
			for _, triangle := range candidateTriangles {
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
				// 351c4204 sees the relative PRE-materialization triangle. The
				// contact leaf below uses its distinct recentered preparation.
				var temporary [3]geometry.Vec3
				var temporaryNormal geometry.Vec3
				for j, v := range vertices {
					transformed, err := geometry.PhysicalFrameContactToWorldIEEELab(relative, geometry.PhysicalContactIEEE{Point: v, Normal: normal.Normal})
					if err != nil {
						t.Fatal(err)
					}
					temporary[j], temporaryNormal = transformed.Point, transformed.Normal
				}
				boxTriangle, err := geometry.OverlapOrientedBoxTriangleBVIEEELab(sweptA, temporary, temporaryNormal)
				if err != nil {
					t.Fatal(record.Row, increment, triangle, err)
				}
				if !boxTriangle {
					rejectedBoxTriangle++
					continue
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
				retainedPoint, retainedOrigin = leaf.Point, prepared.Origin
				closest = map[string]any{"triangle": triangle, "material_present": present, "material_byte": material, "leaf": leaf, "travel_double": travel, "travel_float32": float32(travel)}
			}
			var proposed [3]float32
			var admissible bool
			// Conditional pair postprocess projection, not a World traversal or
			// its ordered-box point seed. No contact reads no contact fields.
			pairWorld, err := geometry.RestoreAreaSweepPairWorldResultIEEELab(closest != nil, retained, retainedPoint, [3]float64{float64(retainedOrigin.X), float64(retainedOrigin.Y), float64(retainedOrigin.Z)})
			if err != nil {
				t.Fatal(err)
			}
			if closest != nil {
				proposed, admissible, err = request.ApplySourceResult(true, float32(pairWorld.Travel64))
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
				exerciseRuntimeReject(request, retained)
			} else if increment == 0 {
				if closest == nil || closest["triangle"] != 1118 || !admissible || proposed[2] <= candidate[2] || proposed[2] >= float32(candidate[2]+1) {
					t.Fatal("original lower rock must produce a sub-metre conditional adjustment", closest, admissible, proposed)
				}
			} else if closest != nil || leafHits != 0 {
				t.Fatal("original lower rock unexpectedly contacts the elevated sweep", closest, leafHits)
			}
			reports = append(reports, map[string]any{"row": record.Row, "frame": frame, "BV_candidate_projection": candidates, "candidate_triangle_count": len(candidateTriangles), "box_triangle_filtered_count": rejectedBoxTriangle, "box_triangle_filter_used": true, "conditional_pair_World_projection": pairWorld, "all_triangles_enumerated": false, "leaf_callback_effects_replayed": false, "effective_Native_leaf_delivery_known": false, "fresh_part_flags_conditional": projectedFlags, "source_fresh_requireAny3_matches_all_checked_branches": true, "Go_fresh_source_scope_checked": true, "Go_current_fresh_part_flags": current.InitialFlags, "column_lengths_match": pose.ColumnLengthsMatch, "occupancy_increment_conditional": increment, "candidate": candidate, "leaf_hits": leafHits, "selected_updates": selected, "rejected_material_FF": rejectedFF, "closest": closest, "height_rule_if_this_contact_is_eligible": admissible, "proposed_if_eligible": proposed, "no_contact_does_not_prove_World_Clear": true})
		}
	}
	report := map[string]any{"schema": "original4904-rock-numeric-pair-proof-v1", "template": 7648, "actor_model": 77, "capsule": shape, "source_height": height, "ground_candidate_Z": groundZ, "terrain_frame_explicit_logical_cell": [2]int{0, 1}, "Native_terrain_registration_accepted": false, "records": reports, "all4_source_pose_families_equal_Go_frames": true, "geometry_shared_one_CGF_one_blob": true, "source_material_and_cell_joins_verified": true, "fresh_class0_area_mask5_matches": true, "fresh_class0_occupancy_mask8_matches": false, "source_physical_occupancy_consumer_used": true, "source_rejection_existing_1000ms_controller_verified": true, "source_runtime_preannouncement_hook_used": true, "source_unconditional_terrain_preparation_before_validation_used": true, "source_runtime_second_unqualified_candidate_fails_closed": true, "fresh_part_projection_matches_requireAny3": true, "current_part_flags_known": false, "entity_selection_known": false, "occupancy_branch_observed": false, "Native_CVar_value_observed": false, "Native_World_query_accepted": false, "World_actors_created": 0}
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
