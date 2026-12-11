package entity

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type NavigationAsset struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}
type NavigationGoal struct {
	SpawnerID uint32 `json:"spawner_id"`
	X, Y      float32
}

// Additional blocks bind explicit source placements, not nominal 256m bounds.
// Archived vertices can extend beyond that nominal block size.
type NavigationBlock struct {
	NetMission NavigationAsset `json:"netmission"`
	Vertices   NavigationAsset `json:"vertices"`
	Block      [2]int          `json:"path_block"`
	SpawnerIDs []uint32        `json:"spawner_ids"`
}
type NavigationConfig struct {
	NetMission       NavigationAsset   `json:"netmission"`
	Vertices         NavigationAsset   `json:"vertices"`
	Terrain          NavigationAsset   `json:"terrain"`
	Models           NavigationAsset   `json:"models"`
	Block            [2]int            `json:"path_block"`
	Cell             [2]int            `json:"terrain_cell"`
	Goals            []NavigationGoal  `json:"goals"`
	AdditionalBlocks []NavigationBlock `json:"additional_blocks,omitempty"`
	environment      *navigationEnvironment
}
type navigationBlock struct {
	mesh     *geometry.NavMesh
	coverage geometry.TriangleProfile
	origin   geometry.Vec2
	evidence NavigationBlockEvidence
}
type navigationEnvironment struct {
	// Legacy fields identify the primary block; all source data remains shared.
	mesh           *geometry.NavMesh
	surface        *geometry.TerrainSurface
	models         *MotionModels
	coverage       geometry.TriangleProfile
	goals          map[uint32]geometry.Vec2
	block, cell    geometry.Vec2
	evidence       NavigationEvidence
	blocks         []navigationBlock
	blockBySpawner map[uint32]int
}
type NavigationBlockEvidence struct {
	PathBlock                                 [2]int
	NetCanonicalSHA256, VertexCanonicalSHA256 string
	NetNodes, Vertices                        int
	Coverage                                  geometry.TriangleProfile
}
type NavigationEvidence struct {
	NetCanonicalSHA256, VertexCanonicalSHA256, TerrainCanonicalSHA256    string
	NetNodes, Vertices, TerrainNodes, TerrainSamples, MotionCatalogBytes int
	Coverage                                                             geometry.TriangleProfile
	AdditionalBlocks                                                     []NavigationBlockEvidence `json:",omitempty"`
}

func (n *NavigationConfig) Evidence() *NavigationEvidence {
	if n == nil || n.environment == nil {
		return nil
	}
	copy := n.environment.evidence
	copy.AdditionalBlocks = append([]NavigationBlockEvidence(nil), copy.AdditionalBlocks...)
	return &copy
}
func finiteNumber(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
func (n *NavigationConfig) validate() error {
	if len(n.Goals) < 1 || len(n.Goals) > 512 || len(n.AdditionalBlocks) >= geometry.MaxSharedRouteMeshes {
		return fmt.Errorf("bounded navigation goals/blocks required")
	}
	seen := map[uint32]bool{}
	for _, g := range n.Goals {
		if g.SpawnerID == 0 || seen[g.SpawnerID] || !finiteNumber(g.X) || !finiteNumber(g.Y) {
			return fmt.Errorf("invalid/duplicate navigation goal")
		}
		seen[g.SpawnerID] = true
	}
	blocks := map[[2]int]bool{}
	bound := map[uint32]bool{}
	refs := []NavigationAsset{n.NetMission, n.Vertices, n.Terrain, n.Models}
	checkBlock := func(block [2]int) error {
		if blocks[block] {
			return fmt.Errorf("duplicate navigation block")
		}
		blocks[block] = true
		for i := 0; i < 2; i++ {
			if block[i] < 0 || block[i] > 511 || n.Cell[i] < 0 || n.Cell[i] > 127 || block[i]/4 != n.Cell[i] {
				return fmt.Errorf("path block must belong to terrain cell")
			}
		}
		return nil
	}
	if err := checkBlock(n.Block); err != nil {
		return err
	}
	for _, block := range n.AdditionalBlocks {
		if err := checkBlock(block.Block); err != nil {
			return err
		}
		if len(block.SpawnerIDs) < 1 || len(block.SpawnerIDs) > len(n.Goals) {
			return fmt.Errorf("bounded additional block spawner bindings required")
		}
		for _, id := range block.SpawnerIDs {
			if !seen[id] || bound[id] {
				return fmt.Errorf("unknown/duplicate navigation spawner binding")
			}
			bound[id] = true
		}
		refs = append(refs, block.NetMission, block.Vertices)
	}
	for _, ref := range refs {
		if ref.Path == "" || len(ref.SHA256) != 64 {
			return fmt.Errorf("explicit navigation asset identity required")
		}
	}
	return nil
}
func prepareNavigationBlock(net, vertices NavigationAsset, block [2]int) (navigationBlock, error) {
	g, err := geometry.LoadNetMission(net.Path, net.SHA256)
	if err != nil {
		return navigationBlock{}, err
	}
	v, err := geometry.LoadVertices(vertices.Path, vertices.SHA256)
	if err != nil {
		return navigationBlock{}, err
	}
	mesh, coverage, err := geometry.NewTriangleProfile(g, v)
	if err != nil {
		return navigationBlock{}, fmt.Errorf("triangle profile: %w (%s)", err, coverage.Rejection)
	}
	netCanonical, err := g.CanonicalSHA256()
	if err != nil {
		return navigationBlock{}, err
	}
	vertexCanonical, err := v.CanonicalSHA256()
	if err != nil {
		return navigationBlock{}, err
	}
	evidence := NavigationBlockEvidence{block, netCanonical, vertexCanonical, g.NodeCount(), v.Count(), coverage}
	return navigationBlock{mesh, coverage, geometry.Vec2{X: float32(block[0] * 256), Y: float32(block[1] * 256)}, evidence}, nil
}

// PrepareNavigation publishes immutable blocks with one shared terrain/models
// environment. Nothing is copied per actor; publication follows all validation.
func (m *LabMotion) PrepareNavigation(content *Content) error {
	if m.Navigation == nil {
		return nil
	}
	n := m.Navigation
	if err := n.validate(); err != nil {
		return err
	}
	first, err := prepareNavigationBlock(n.NetMission, n.Vertices, n.Block)
	if err != nil {
		return err
	}
	blocks := make([]navigationBlock, 1, 1+len(n.AdditionalBlocks))
	blocks[0] = first
	for _, input := range n.AdditionalBlocks {
		block, err := prepareNavigationBlock(input.NetMission, input.Vertices, input.Block)
		if err != nil {
			return err
		}
		blocks = append(blocks, block)
	}
	h, err := geometry.LoadHeightmap(n.Terrain.Path, n.Terrain.SHA256)
	if err != nil {
		return err
	}
	surface, err := geometry.NewTerrainSurface(h)
	if err != nil {
		return err
	}
	mm, err := content.loadMotionModels(n.Models)
	if err != nil {
		return err
	}
	goals := make(map[uint32]geometry.Vec2, len(n.Goals))
	bindings := make(map[uint32]int, len(n.Goals))
	for _, p := range n.Goals {
		goals[p.SpawnerID] = geometry.Vec2{X: p.X, Y: p.Y}
		bindings[p.SpawnerID] = 0
	}
	for i, block := range n.AdditionalBlocks {
		for _, id := range block.SpawnerIDs {
			bindings[id] = i + 1
		}
	}
	samples := 0
	for row := 0; row < h.NodeCount(); row++ {
		node, _ := h.Node(row)
		samples += node.Size * node.Size
	}
	evidence := NavigationEvidence{NetCanonicalSHA256: first.evidence.NetCanonicalSHA256, VertexCanonicalSHA256: first.evidence.VertexCanonicalSHA256,
		TerrainCanonicalSHA256: h.CanonicalSHA256(), NetNodes: first.evidence.NetNodes, Vertices: first.evidence.Vertices,
		TerrainNodes: h.NodeCount(), TerrainSamples: samples, MotionCatalogBytes: mm.catalog.Bytes(), Coverage: first.coverage}
	for _, block := range blocks[1:] {
		evidence.AdditionalBlocks = append(evidence.AdditionalBlocks, block.evidence)
	}
	n.environment = &navigationEnvironment{mesh: first.mesh, surface: surface, models: mm, coverage: first.coverage, goals: goals, block: first.origin,
		cell: geometry.Vec2{X: float32(n.Cell[0] * 1024), Y: float32(n.Cell[1] * 1024)}, evidence: evidence, blocks: blocks, blockBySpawner: bindings}
	return nil
}
func (n *NavigationConfig) ValidateSpawns(spawns []Spawn) error {
	if n == nil || n.environment == nil || len(n.environment.goals) != len(spawns) {
		return fmt.Errorf("prepared navigation must match the session spawns")
	}
	return n.ValidateSpawnerCohortLab(spawns)
}

// ValidateSpawnerCohortLab checks navigation bindings by source spawner. It grants
// no actor or source multiplicity permission; the self-area caller authenticates
// that multiset first. Actual life anchors come from current World observations,
// not from this single per-spawner fallback goal.
func (n *NavigationConfig) ValidateSpawnerCohortLab(spawns []Spawn) error {
	if n == nil || n.environment == nil || len(spawns) == 0 || len(spawns) > 512 {
		return fmt.Errorf("prepared bounded navigation cohort required")
	}
	seen := make(map[uint32]bool)
	for _, s := range spawns {
		if _, ok := n.environment.goals[s.SpawnerID]; !ok {
			return fmt.Errorf("no navigation goal for spawner %d", s.SpawnerID)
		}
		seen[s.SpawnerID] = true
	}
	if len(seen) != len(n.environment.goals) {
		return fmt.Errorf("navigation cohort has unused spawner goals")
	}
	return nil
}
func (e *navigationEnvironment) height(p geometry.Vec2) (float32, bool) {
	s, ok := e.surface.At(p.X-e.cell.X, p.Y-e.cell.Y)
	return s.Height, ok
}

type PathEvidence struct {
	UnitID, SpawnerID                         uint32
	Agent                                     GroundAgent
	Coverage                                  geometry.TriangleProfile
	Route                                     geometry.Route2D
	GroundOffset, GoalZ                       float32
	PathBlock                                 [2]int
	NetCanonicalSHA256, VertexCanonicalSHA256 string
}
type actorPath struct {
	evidence         PathEvidence
	cumulative       []float64
	arrived, stopped bool
	heading          [3]int8
}

func (r *Registry) PathEvidence() []PathEvidence {
	out := make([]PathEvidence, 0, len(r.paths))
	for _, p := range r.paths {
		if p != nil {
			e := p.evidence
			e.Route.Points = append([]geometry.Vec2(nil), e.Route.Points...)
			e.Route.NodeIDs = append([]int32(nil), e.Route.NodeIDs...)
			e.Route.LinkRows = append([]int(nil), e.Route.LinkRows...)
			out = append(out, e)
		}
	}
	return out
}
func (r *Registry) preparePaths(m LabMotion) error {
	planner, err := m.Navigation.NewGroundRoutePlannerLab()
	if err != nil {
		return err
	}
	env := m.Navigation.environment
	paths := make([]*actorPath, len(r.ordered))
	for slot, a := range r.ordered {
		if a == nil || a.flying {
			return fmt.Errorf("ground path requires every live actor")
		}
		goal, ok := env.goals[a.snapshot.SpawnerID]
		if !ok {
			return fmt.Errorf("missing actor goal")
		}
		candidate, err := planner.Plan(GroundRouteRequestLab{UnitID: a.snapshot.ID, SpawnerID: a.snapshot.SpawnerID,
			TemplateID: a.snapshot.TemplateID, ModelID: a.snapshot.ModelID, Scale: a.snapshot.Scale, Stance: 1,
			WorldStart: [3]float32{a.x, a.y, a.z}, WorldGoal: goal, MaxDistance: 100})
		if err != nil {
			return err
		}
		path := candidate.path
		if math.Ceil(path.evidence.Route.Distance/(float64(path.evidence.Agent.WalkSpeed)*float64(m.IntervalMS)/1000)) > float64(m.Steps) {
			return fmt.Errorf("route does not fit the explicit lab duration")
		}
		paths[slot] = path
		paths[slot].heading = a.snapshot.Heading
	}
	r.paths = paths
	return nil
}
func (p *actorPath) at(d float64) geometry.Vec2 {
	points := p.evidence.Route.Points
	if d >= p.cumulative[len(p.cumulative)-1] {
		return points[len(points)-1]
	}
	for i := 1; i < len(points); i++ {
		if d <= p.cumulative[i] {
			span := p.cumulative[i] - p.cumulative[i-1]
			if span == 0 {
				continue
			}
			t := float32((d - p.cumulative[i-1]) / span)
			return geometry.Vec2{X: points[i-1].X + (points[i].X-points[i-1].X)*t, Y: points[i-1].Y + (points[i].Y-points[i-1].Y)*t}
		}
	}
	return points[len(points)-1]
}
func pathHeading(dx, dy float64) int8 {
	angle := math.Mod(math.Atan2(dy, dx)-math.Pi/2+2*math.Pi, 2*math.Pi)
	q := int(math.Round(angle * 128 / (2 * math.Pi)))
	if q >= 128 {
		q -= 128
	}
	if q > 85 {
		q = int(math.Round((angle - 2*math.Pi) * 128 / (2 * math.Pi)))
	}
	return int8(q)
}
func (r *Registry) stepNavigation(m LabMotion) ([]wire.Frame, error) {
	if len(r.paths) == 0 {
		if err := r.preparePaths(m); err != nil {
			return nil, err
		}
	}
	step := r.labMotionStep + 1
	if step > m.Steps+1 {
		return nil, fmt.Errorf("navigation exceeded lab step budget")
	}
	r.moveScratch = r.moveScratch[:0]
	nextArrived := make([]bool, len(r.paths))
	nextStopped := make([]bool, len(r.paths))
	allStopped := true
	for slot, a := range r.ordered {
		if a == nil {
			continue
		}
		if a.flying {
			return nil, fmt.Errorf("World changed actor to unsupported off-ground locomotion")
		}
		p := r.paths[slot]
		if p.stopped {
			continue
		}
		move := wire.UnitMove{ID: a.snapshot.ID, Time: uint32(step * m.IntervalMS), X: a.x, Y: a.y, Z: a.z, Rotation: p.heading, Stance: int8(p.evidence.Agent.WireStance), ActorFlags: 5}
		if p.arrived {
			move.Flags = 4
			nextStopped[slot] = true
		} else {
			d := min(float64(step)*float64(m.IntervalMS)/1000*float64(p.evidence.Agent.WalkSpeed), p.evidence.Route.Distance)
			point := p.at(d)
			ground, ok := m.Navigation.environment.height(point)
			if !ok {
				return nil, fmt.Errorf("path crossed unsupported source terrain")
			}
			move.X, move.Y, move.Z = point.X, point.Y, ground+p.evidence.GroundOffset
			dx, dy := float64(move.X-a.x), float64(move.Y-a.y)
			length := math.Hypot(dx, dy)
			if length == 0 {
				return nil, fmt.Errorf("path step has no representable progress")
			}
			magnitude := float64(m.WireVelocity[0])
			move.Flags = 2
			move.Velocity = [3]int16{int16(math.Round(magnitude * dx / length)), int16(math.Round(magnitude * dy / length)), 0}
			move.Delta = [3]int8{0, 63, 0}
			move.Rotation[2] = pathHeading(dx, dy)
			nextArrived[slot] = d >= p.evidence.Route.Distance
			allStopped = false
		}
		r.moveScratch = append(r.moveScratch, move)
	}
	var frames []wire.Frame
	for start := 0; start < len(r.moveScratch); start += 400 {
		frame, err := wire.EncodeUnitMoves(r.moveScratch[start:min(start+400, len(r.moveScratch))])
		if err != nil {
			return nil, err
		}
		frames = append(frames, frame)
	}
	// Commit positions/progress only after every actor and frame validates.
	for _, move := range r.moveScratch {
		a := r.actors[move.ID]
		a.x, a.y, a.z = move.X, move.Y, move.Z
		aPath := r.paths[a.slot]
		aPath.heading = move.Rotation
		if nextStopped[a.slot] {
			aPath.stopped = true
			r.stats.StopSamples++
		} else {
			aPath.arrived = nextArrived[a.slot]
			r.stats.MovementSamples++
		}
	}
	r.labMotionStep = step
	r.stats.MotionComplete = allStopped
	return frames, nil
}
