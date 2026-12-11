package entity

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func fixtureAsset(t *testing.T, name string) NavigationAsset {
	t.Helper()
	path := "testdata/" + name
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	sha := sha256.Sum256(b)
	return NavigationAsset{path, hex.EncodeToString(sha[:])}
}

func TestNavigationCohortSharesSpawnerBindingWithoutRelaxingLegacyDuplicateGuardLab(t *testing.T) {
	_, motion := navigationRegistry(t, 1)
	n := motion.Navigation
	spawns := []Spawn{{SpawnerID: 100200}, {SpawnerID: 100200, Table: 24}, {SpawnerID: 100200, Table: 25}}
	if e := n.ValidateSpawnerCohortLab(spawns); e != nil {
		t.Fatal("shared navigation binding rejected", e)
	}
	if e := n.ValidateSpawns(spawns); e == nil {
		t.Fatal("legacy point duplicate guard relaxed")
	}
	for _, input := range [][]Spawn{nil, {{SpawnerID: 999}}, {{SpawnerID: 100200}, {SpawnerID: 999}}} {
		if e := n.ValidateSpawnerCohortLab(input); e == nil {
			t.Fatal("unknown navigation cohort admitted")
		}
	}
	_, two := navigationRegistry(t, 2)
	if e := two.Navigation.ValidateSpawnerCohortLab(spawns); e == nil {
		t.Fatal("unused second navigation goal admitted")
	}
	var missing *NavigationConfig
	if missing.ValidateSpawnerCohortLab(spawns) == nil || missing.ValidateSpawns(spawns) == nil {
		t.Fatal("nil navigation admitted")
	}
}
func movementContent(t *testing.T) *Content {
	t.Helper()
	ref := fixtureAsset(t, "motion.zgpack")
	c, e := catalog.Load(ref.Path, ref.SHA256)
	if e != nil {
		t.Fatal(e)
	}
	base, e := NewContent(c)
	if e != nil {
		t.Fatal(e)
	}
	return base
}
func TestMotionModelsRequireCompleteGroundClosure(t *testing.T) {
	c := movementContent(t)
	models, e := NewMotionModels(c, c.catalog)
	if e != nil {
		t.Fatal(e)
	}
	agent, e := models.Ground(1, 1.25, 1)
	if e != nil || agent.ModelID != 10 || agent.ActorModelID != 1 || agent.StanceID != 101 || math.Abs(float64(agent.Radius-.6875)) > 1e-6 || agent.Height != 1.875 || agent.WalkSpeed != 1.8 {
		t.Fatalf("agent %+v %v", agent, e)
	}
	capped, e := models.Ground(16, 1, 1)
	if e != nil || capped.WalkSpeed != 1.2 {
		t.Fatalf("max speed ignored %+v %v", capped, e)
	}
	for _, id := range []uint32{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 999} {
		if _, e := models.Ground(id, 1, 1); e == nil {
			t.Fatalf("invented ground locomotion for unsupported NPC %d", id)
		}
	}
	for _, scale := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
		if _, e := models.Ground(1, scale, 1); e == nil {
			t.Fatal("invalid scale")
		}
	}
	if _, e := models.Ground(1, 1, 0); e == nil {
		t.Fatal("invented missing stance")
	}
}
func navigationRegistry(t *testing.T, count int) (*Registry, LabMotion) {
	t.Helper()
	c := movementContent(t)
	s := Spawn{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 1, Scale: 1, X: 8, Y: 2, Z: 11}
	spawns := []Spawn{s}
	goals := []NavigationGoal{{SpawnerID: s.SpawnerID, X: 2, Y: 8}}
	if count == 2 {
		s.SpawnerID++
		spawns = append(spawns, s)
		goals = append(goals, NavigationGoal{SpawnerID: s.SpawnerID, X: 2, Y: 8})
	}
	r, e := NewRegistry(c, spawns)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.Start(); e != nil {
		t.Fatal(e)
	}
	clear(r.pending)
	for slot, s := range spawns {
		id := uint32(100 + slot)
		npc := NPC{ID: id, SpawnerID: s.SpawnerID, TemplateID: 1, ModelID: 10, Scale: 1, HP: 4500, MP: 1200, Position: wire.Position{X: s.X, Y: s.Y, Z: s.Z}}
		a := &actor{snapshot: npc, slot: slot, x: s.X, y: s.Y, z: s.Z}
		r.actors[id] = a
		r.ordered[slot] = a
	}
	r.stats.Created = count
	m := LabMotion{IntervalMS: 100, Steps: 100, WireVelocity: [3]int16{4000, 0, 0}, Navigation: &NavigationConfig{NetMission: fixtureAsset(t, "nav-net.bai"), Vertices: fixtureAsset(t, "nav-vertices.bai"), Terrain: fixtureAsset(t, "nav-height.dat"), Models: fixtureAsset(t, "motion.zgpack"), Goals: goals}}
	if e = m.Validate(20 * time.Second); e != nil {
		t.Fatal(e)
	}
	if e = m.PrepareNavigation(c); e != nil {
		t.Fatal(e)
	}
	if e = m.Navigation.ValidateSpawns(spawns); e != nil {
		t.Fatal(e)
	}
	return r, m
}
func TestNavigationMotionFollowsTerrainAndStopsOnce(t *testing.T) {
	var recordings [][]byte
	for run := 0; run < 2; run++ {
		r, m := navigationRegistry(t, 1)
		original := r.actors[100].snapshot
		previousX, previousY, previousZ := float32(8), float32(2), float32(11)
		var recording []byte
		var lastFacing [3]int8
		for tick := 0; !r.Summary().MotionComplete && tick < 101; tick++ {
			logicalX, logicalY := r.actors[100].x, r.actors[100].y
			frames, e := r.StepLabMotion(m)
			if e != nil || len(frames) != 1 {
				t.Fatalf("tick %d: %v", tick, e)
			}
			recording = append(recording, frames[0].Body...)
			moves, e := wire.DecodeUnitMoves(frames[0].Body)
			if e != nil || len(moves) != 1 {
				t.Fatal("invalid movement frame")
			}
			move := moves[0]
			if move.Flags == 4 {
				if move.Velocity != [3]int16{} || move.Delta != [3]int8{} || move.Rotation != lastFacing {
					t.Fatal("stand reset direction or retained velocity")
				}
			} else {
				// Wire XY has an 8/4096 m quantum; two endpoint errors add at most sqrt(2)/512 m.
				if math.Hypot(float64(move.X-previousX), float64(move.Y-previousY)) > .183 {
					t.Fatalf("unbounded/teleport step: %v,%v -> %v,%v", previousX, previousY, move.X, move.Y)
				}
				if math.Hypot(float64(r.actors[100].x-logicalX), float64(r.actors[100].y-logicalY)) > .18001 {
					t.Fatal("logical step exceeds stance speed")
				}
				lastFacing = move.Rotation
			}
			if math.Abs(float64((move.Z-previousZ)-.1*(move.X-previousX)-.2*(move.Y-previousY))) > .003 {
				t.Fatal("terrain following/offset mismatch")
			}
			previousX, previousY, previousZ = move.X, move.Y, move.Z
		}
		a := r.actors[100]
		if a.x != 2 || a.y != 8 || math.Abs(float64(a.z-11.6)) > .0001 || a.snapshot.HP != original.HP || a.snapshot.MP != original.MP || a.snapshot.Position != original.Position {
			t.Fatal("goal/resource authority mismatch")
		}
		state := r.Summary()
		if !state.MotionComplete || state.StopSamples != 1 || state.MovementSamples != 48 {
			t.Fatalf("motion accounting %+v", state)
		}
		paths := r.PathEvidence()
		if len(paths) != 1 || len(paths[0].Route.LinkRows) != 1 {
			t.Fatal("no actual portal route")
		}
		paths[0].Route.Points[0].X = 999
		if r.PathEvidence()[0].Route.Points[0].X != 8 {
			t.Fatal("published writable path storage")
		}
		if _, e := r.StepLabMotion(m); e == nil {
			t.Fatal("repeated idle stand")
		}
		if _, e := r.RetireLabActors(); e != nil {
			t.Fatal(e)
		}
		if r.paths[0] != nil {
			t.Fatal("retired path retained")
		}
		recordings = append(recordings, recording)
	}
	if !bytes.Equal(recordings[0], recordings[1]) {
		t.Fatal("path replay changed")
	}
}
func TestPathFailureDoesNotPartiallyMoveOtherActors(t *testing.T) {
	r, m := navigationRegistry(t, 2)
	goal := m.Navigation.environment.goals[100201]
	goal.X = 1000
	goal.Y = 1000
	m.Navigation.environment.goals[100201] = goal
	if _, e := r.StepLabMotion(m); e == nil {
		t.Fatal("fabricated route outside navigation")
	}
	if len(r.paths) != 0 || r.labMotionStep != 0 || r.Summary().MovementSamples != 0 {
		t.Fatal("partial path publication")
	}
	for _, a := range r.ordered {
		if a.x != 8 || a.y != 2 || a.z != 11 {
			t.Fatal("other actor moved before failed plan")
		}
	}
}
func TestPathHeadingsAndExplicitProfileInputs(t *testing.T) {
	for _, x := range []struct {
		dx, dy float64
		facing int8
	}{{1, 0, -32}, {0, 1, 0}, {-1, 0, 32}, {0, -1, 64}} {
		if p := pathHeading(x.dx, x.dy); p != x.facing {
			t.Fatalf("heading %+v = %d", x, p)
		}
	}
	_, m := navigationRegistry(t, 1)
	for _, change := range []func(*LabMotion){func(x *LabMotion) { x.Delta[0] = 1 }, func(x *LabMotion) { x.WireVelocity[1] = 1 }, func(x *LabMotion) { x.Navigation.Block[0] = 4 }, func(x *LabMotion) { x.Navigation.Goals = append(x.Navigation.Goals, x.Navigation.Goals[0]) }} {
		copy := m
		n := *m.Navigation
		n.Goals = append([]NavigationGoal(nil), n.Goals...)
		copy.Navigation = &n
		change(&copy)
		if e := copy.Validate(20 * time.Second); e == nil {
			t.Fatal("implicit/contradictory path input accepted")
		}
	}
}

func TestWorldFlightUpdateRejectsGroundStepWithoutMutation(t *testing.T) {
	r, m := navigationRegistry(t, 1)
	if _, err := r.StepLabMotion(m); err != nil {
		t.Fatal(err)
	}
	a := r.actors[100]
	x, y, z := a.x, a.y, a.z
	state := r.Summary()
	a.flying = true
	if _, err := r.StepLabMotion(m); err == nil {
		t.Fatal("ignored World flight update")
	}
	if a.x != x || a.y != y || a.z != z || r.Summary() != state {
		t.Fatal("partial movement on unsupported locomotion")
	}
}

func TestAdditionalNavigationBlocksRejectInvalidBindingsSourcesAndBounds(t *testing.T) {
	for name, change := range map[string]func(*NavigationConfig){
		"duplicate block":   func(n *NavigationConfig) { n.AdditionalBlocks[0].Block = n.Block },
		"other cell":        func(n *NavigationConfig) { n.AdditionalBlocks[0].Block = [2]int{4, 0} },
		"negative block":    func(n *NavigationConfig) { n.AdditionalBlocks[0].Block = [2]int{-1, 0} },
		"unknown spawner":   func(n *NavigationConfig) { n.AdditionalBlocks[0].SpawnerIDs = []uint32{999} },
		"duplicate binding": func(n *NavigationConfig) { n.AdditionalBlocks[0].SpawnerIDs = []uint32{100201, 100201} },
		"empty bindings":    func(n *NavigationConfig) { n.AdditionalBlocks[0].SpawnerIDs = nil },
		"missing source":    func(n *NavigationConfig) { n.AdditionalBlocks[0].Vertices.Path = "" },
		"wrong SHA":         func(n *NavigationConfig) { n.AdditionalBlocks[0].NetMission.SHA256 = string(make([]byte, 64)) },
		"too many blocks":   func(n *NavigationConfig) { n.AdditionalBlocks = make([]NavigationBlock, 16) },
	} {
		t.Run(name, func(t *testing.T) {
			r, m := navigationRegistry(t, 2)
			n := m.Navigation
			prior := n.environment
			n.AdditionalBlocks = []NavigationBlock{{NetMission: fixtureAsset(t, "nav-net.bai"), Vertices: fixtureAsset(t, "nav-vertices.bai"), Block: [2]int{1, 0}, SpawnerIDs: []uint32{100201}}}
			change(n)
			if err := m.PrepareNavigation(r.content); err == nil {
				t.Fatal("invalid additional block accepted")
			}
			if n.environment != prior {
				t.Fatal("failed preparation partially published replacement")
			}
		})
	}
}

// translateNavigationFixture shifts every source X coordinate, retaining the
// actual record topology. This tests raw coordinates outside a nominal block,
// not admission of a real archive or cross-block traversal.
func translateNavigationFixture(t *testing.T, name string, dx float32) NavigationAsset {
	t.Helper()
	raw, err := os.ReadFile(fixtureAsset(t, name).Path)
	if err != nil {
		t.Fatal(err)
	}
	shift := func(offset int) {
		value := math.Float32frombits(binary.LittleEndian.Uint32(raw[offset:]))
		binary.LittleEndian.PutUint32(raw[offset:], math.Float32bits(value+dx))
	}
	if name == "nav-net.bai" {
		shift(4)
		shift(16)
		count := int(binary.LittleEndian.Uint32(raw[28:]))
		for i := 0; i < count; i++ {
			shift(32 + i*60 + 28)
		}
		end := 32 + count*60
		links := int(binary.LittleEndian.Uint32(raw[end:]))
		for i := 0; i < links; i++ {
			shift(end + 4 + i*44 + 8)
		}
	} else if name == "nav-vertices.bai" {
		count := int(binary.LittleEndian.Uint32(raw[4:]))
		for i := 0; i < count; i++ {
			shift(8 + i*32)
		}
	} else {
		t.Fatal("unsupported test record layout")
	}
	path := filepath.Join(t.TempDir(), name)
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	return NavigationAsset{Path: path, SHA256: hex.EncodeToString(digest[:])}
}

func TestSeparateZoneNavigationSharesMotionSourceWithoutSharingMutableGoals(t *testing.T) {
	r, m := navigationRegistry(t, 1)
	first := m.Navigation
	second := *first
	second.environment = nil
	second.Goals = []NavigationGoal{{SpawnerID: 100200, X: 3, Y: 7}}
	other := LabMotion{Navigation: &second}
	if err := other.PrepareNavigation(r.content); err != nil {
		t.Fatal(err)
	}
	if first.environment == second.environment || first.environment.models != second.environment.models || first.environment.models.catalog != second.environment.models.catalog || len(r.content.motionCatalogs) != 1 {
		t.Fatal("zone navigation duplicated shared motion catalog or environment")
	}
	if first.environment.goals[100200] == second.environment.goals[100200] {
		t.Fatal("separate zone goals were overwritten")
	}
	bad := second
	bad.environment = nil
	bad.Models.SHA256 = "bad"
	if err := (&LabMotion{Navigation: &bad}).PrepareNavigation(r.content); err == nil || bad.environment != nil || len(r.content.motionCatalogs) != 1 {
		t.Fatal("invalid source reused or partially entered shared cache")
	}
}

func TestNavigationAliasesShareVerifiedMotionBytesAndKeepIndependentGoals(t *testing.T) {
	r, m := navigationRegistry(t, 1)
	first := m.Navigation
	raw, err := os.ReadFile(first.Models.Path)
	if err != nil {
		t.Fatal(err)
	}
	alias := NavigationAsset{Path: filepath.Join(t.TempDir(), "alias.zgpack"), SHA256: first.Models.SHA256}
	if err = os.WriteFile(alias.Path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	second := *first
	second.environment = nil
	second.Models = alias
	second.Goals = []NavigationGoal{{SpawnerID: 100200, X: 3, Y: 7}}
	if err = (&LabMotion{Navigation: &second}).PrepareNavigation(r.content); err != nil {
		t.Fatal(err)
	}
	if first.environment == second.environment || first.environment.models != second.environment.models ||
		first.environment.goals[100200] == second.environment.goals[100200] || len(r.content.motionCatalogs) != 2 || len(r.content.motionCatalogsBySHA) != 1 {
		t.Fatal("immutable source duplicated or mutable environment aliased")
	}
	bad := second
	bad.environment = nil
	bad.Models.Path = filepath.Join(t.TempDir(), "corrupt.zgpack")
	if err = os.WriteFile(bad.Models.Path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = (&LabMotion{Navigation: &bad}).PrepareNavigation(r.content); err == nil || bad.environment != nil || len(r.content.motionCatalogs) != 2 || len(r.content.motionCatalogsBySHA) != 1 {
		t.Fatal("same declared digest trusted an unverified alias")
	}
	if err = os.WriteFile(bad.Models.Path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = (&LabMotion{Navigation: &bad}).PrepareNavigation(r.content); err != nil || bad.environment.models != first.environment.models || len(r.content.motionCatalogs) != 3 || len(r.content.motionCatalogsBySHA) != 1 {
		t.Fatal("failed alias polluted or replaced immutable source", err)
	}
}
