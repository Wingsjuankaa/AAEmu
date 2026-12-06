package entity

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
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
type NavigationConfig struct {
	NetMission  NavigationAsset  `json:"netmission"`
	Vertices    NavigationAsset  `json:"vertices"`
	Terrain     NavigationAsset  `json:"terrain"`
	Models      NavigationAsset  `json:"models"`
	Block       [2]int           `json:"path_block"`
	Cell        [2]int           `json:"terrain_cell"`
	Goals       []NavigationGoal `json:"goals"`
	environment *navigationEnvironment
}
type navigationEnvironment struct {
	mesh        *geometry.NavMesh
	surface     *geometry.TerrainSurface
	models      *MotionModels
	coverage    geometry.TriangleProfile
	goals       map[uint32]geometry.Vec2
	block, cell geometry.Vec2
	evidence    NavigationEvidence
}
type NavigationEvidence struct {
	NetCanonicalSHA256, VertexCanonicalSHA256, TerrainCanonicalSHA256    string
	NetNodes, Vertices, TerrainNodes, TerrainSamples, MotionCatalogBytes int
	Coverage                                                             geometry.TriangleProfile
}

func (n *NavigationConfig) Evidence() *NavigationEvidence {
	if n.environment == nil {
		return nil
	}
	copy := n.environment.evidence
	return &copy
}

func finiteNumber(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
func (n *NavigationConfig) validate() error {
	if len(n.Goals) < 1 || len(n.Goals) > 512 {
		return fmt.Errorf("bounded navigation goals required")
	}
	for i := 0; i < 2; i++ {
		if n.Block[i] < 0 || n.Block[i] > 511 || n.Cell[i] < 0 || n.Cell[i] > 127 || n.Block[i]/4 != n.Cell[i] {
			return fmt.Errorf("path block must belong to terrain cell")
		}
	}
	seen := map[uint32]bool{}
	for _, g := range n.Goals {
		if g.SpawnerID == 0 || seen[g.SpawnerID] || !finiteNumber(g.X) || !finiteNumber(g.Y) {
			return fmt.Errorf("invalid/duplicate navigation goal")
		}
		seen[g.SpawnerID] = true
	}
	for _, ref := range []NavigationAsset{n.NetMission, n.Vertices, n.Terrain, n.Models} {
		if ref.Path == "" || len(ref.SHA256) != 64 {
			return fmt.Errorf("explicit navigation asset identity required")
		}
	}
	return nil
}

// PrepareNavigation publishes one immutable environment for every session using
// this explicit lab input. No per-NPC copy of the catalog, mesh or terrain exists.
func (m *LabMotion) PrepareNavigation(content *Content) error {
	if m.Navigation == nil {
		return nil
	}
	n := m.Navigation
	if err := n.validate(); err != nil {
		return err
	}
	g, err := geometry.LoadNetMission(n.NetMission.Path, n.NetMission.SHA256)
	if err != nil {
		return err
	}
	v, err := geometry.LoadVertices(n.Vertices.Path, n.Vertices.SHA256)
	if err != nil {
		return err
	}
	mesh, coverage, err := geometry.NewTriangleProfile(g, v)
	if err != nil {
		return fmt.Errorf("triangle profile: %w", err)
	}
	h, err := geometry.LoadHeightmap(n.Terrain.Path, n.Terrain.SHA256)
	if err != nil {
		return err
	}
	surface, err := geometry.NewTerrainSurface(h)
	if err != nil {
		return err
	}
	models, err := catalog.Load(n.Models.Path, n.Models.SHA256)
	if err != nil {
		return err
	}
	mm, err := NewMotionModels(content, models)
	if err != nil {
		return err
	}
	goals := make(map[uint32]geometry.Vec2, len(n.Goals))
	for _, p := range n.Goals {
		goals[p.SpawnerID] = geometry.Vec2{X: p.X, Y: p.Y}
	}
	netCanonical, err := g.CanonicalSHA256()
	if err != nil {
		return err
	}
	vertexCanonical, err := v.CanonicalSHA256()
	if err != nil {
		return err
	}
	samples := 0
	for row := 0; row < h.NodeCount(); row++ {
		node, _ := h.Node(row)
		samples += node.Size * node.Size
	}
	n.environment = &navigationEnvironment{mesh: mesh, surface: surface, models: mm, coverage: coverage, goals: goals, block: geometry.Vec2{X: float32(n.Block[0] * 256), Y: float32(n.Block[1] * 256)}, cell: geometry.Vec2{X: float32(n.Cell[0] * 1024), Y: float32(n.Cell[1] * 1024)}, evidence: NavigationEvidence{netCanonical, vertexCanonical, h.CanonicalSHA256(), g.NodeCount(), v.Count(), h.NodeCount(), samples, models.Bytes(), coverage}}
	return nil
}
func (n *NavigationConfig) ValidateSpawns(spawns []Spawn) error {
	if n.environment == nil || len(n.environment.goals) != len(spawns) {
		return fmt.Errorf("prepared navigation must match the session spawns")
	}
	for _, s := range spawns {
		if _, ok := n.environment.goals[s.SpawnerID]; !ok {
			return fmt.Errorf("no navigation goal for spawner %d", s.SpawnerID)
		}
	}
	return nil
}
func (e *navigationEnvironment) height(p geometry.Vec2) (float32, bool) {
	s, ok := e.surface.At(p.X-e.cell.X, p.Y-e.cell.Y)
	return s.Height, ok
}

type PathEvidence struct {
	UnitID, SpawnerID   uint32
	Agent               GroundAgent
	Coverage            geometry.TriangleProfile
	Route               geometry.Route2D
	GroundOffset, GoalZ float32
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
	env := m.Navigation.environment
	if env == nil {
		return fmt.Errorf("navigation not prepared")
	}
	paths := make([]*actorPath, len(r.ordered))
	query := env.mesh.NewQuery() // One bounded workspace for this planning batch, not per NPC.
	for slot, a := range r.ordered {
		if a == nil || a.flying {
			return fmt.Errorf("ground path requires every live actor")
		}
		props, err := env.models.Ground(a.snapshot.TemplateID, a.snapshot.Scale, 1)
		if err != nil {
			return err
		}
		if a.snapshot.ModelID != props.ModelID {
			return fmt.Errorf("World model differs from source closure")
		}
		start := geometry.Vec2{X: a.x, Y: a.y}
		goal, ok := env.goals[a.snapshot.SpawnerID]
		if !ok {
			return fmt.Errorf("missing actor goal")
		}
		route, err := query.Route(geometry.Vec2{X: start.X - env.block.X, Y: start.Y - env.block.Y}, geometry.Vec2{X: goal.X - env.block.X, Y: goal.Y - env.block.Y}, geometry.RoutePolicy{Radius: props.Radius, MaxVisited: env.coverage.TriangleNodes})
		if err != nil {
			return fmt.Errorf("spawner %d: %w", a.snapshot.SpawnerID, err)
		}
		// Keep output points in World coordinates. The native snapshot is already
		// World-owned world-on-wire, so no Zone origin may be added a second time.
		for i := range route.Points {
			route.Points[i].X += env.block.X
			route.Points[i].Y += env.block.Y
		}
		cumulative := make([]float64, len(route.Points))
		for i := 1; i < len(route.Points); i++ {
			cumulative[i] = cumulative[i-1] + math.Hypot(float64(route.Points[i].X-route.Points[i-1].X), float64(route.Points[i].Y-route.Points[i-1].Y))
		}
		route.Distance = cumulative[len(cumulative)-1]
		if route.Distance <= 0 || route.Distance > 100 || math.Ceil(route.Distance/(float64(props.WalkSpeed)*float64(m.IntervalMS)/1000)) > float64(m.Steps) {
			return fmt.Errorf("route does not fit the explicit lab duration")
		}
		ground, ok := env.height(start)
		if !ok {
			return fmt.Errorf("start outside supported source terrain")
		}
		goalGround, ok := env.height(goal)
		if !ok {
			return fmt.Errorf("goal outside supported source terrain")
		}
		offset := a.z - ground
		if !finiteNumber(offset) || math.Abs(float64(offset)) > 2 {
			return fmt.Errorf("World/source terrain offset exceeds lab bound")
		}
		paths[slot] = &actorPath{evidence: PathEvidence{a.snapshot.ID, a.snapshot.SpawnerID, props, env.coverage, route, offset, goalGround + offset}, cumulative: cumulative}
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
