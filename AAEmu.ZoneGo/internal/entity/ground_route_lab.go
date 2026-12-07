package entity

import (
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

// GroundRoutePlannerLab reuses the prepared immutable mesh/terrain/models. One
// caller owns its existing RouteQuery workspace; it is not another actor store.
// A candidate is geometry input, never collision clearance or move authority.
type GroundRoutePlannerLab struct {
	environment *navigationEnvironment
	query       *geometry.RouteQuery
}

type GroundRouteRequestLab struct {
	UnitID, SpawnerID, TemplateID, ModelID uint32
	Scale                                  float32
	Stance                                 byte
	WorldStart                             [3]float32
	WorldGoal                              geometry.Vec2
	MaxDistance                            float64
}

// GroundRouteCandidateLab owns only route metadata and references shared source
// data. The runtime caller must bind it to the full current life, use confirmed
// WORLD observations, admit collision and advance only after World recapture.
type GroundRouteCandidateLab struct {
	environment *navigationEnvironment
	path        *actorPath
}

func (n *NavigationConfig) NewGroundRoutePlannerLab() (*GroundRoutePlannerLab, error) {
	if n == nil || n.environment == nil || n.environment.mesh == nil ||
		n.environment.surface == nil || n.environment.models == nil {
		return nil, fmt.Errorf("navigation not prepared")
	}
	return &GroundRoutePlannerLab{n.environment, n.environment.mesh.NewQuery()}, nil
}

func (p *GroundRoutePlannerLab) Plan(request GroundRouteRequestLab) (*GroundRouteCandidateLab, error) {
	if p == nil || p.environment == nil || p.query == nil || request.UnitID == 0 ||
		math.IsNaN(request.MaxDistance) || math.IsInf(request.MaxDistance, 0) ||
		request.MaxDistance <= 0 || request.MaxDistance > 100 {
		return nil, fmt.Errorf("bounded ground route request required")
	}
	for _, v := range request.WorldStart {
		if !finiteNumber(v) {
			return nil, fmt.Errorf("finite WORLD start required")
		}
	}
	if !finiteNumber(request.WorldGoal.X) || !finiteNumber(request.WorldGoal.Y) {
		return nil, fmt.Errorf("finite WORLD goal required")
	}
	env := p.environment
	props, err := env.models.Ground(request.TemplateID, request.Scale, request.Stance)
	if err != nil {
		return nil, err
	}
	if request.ModelID != props.ModelID {
		return nil, fmt.Errorf("World model differs from source closure")
	}
	start := geometry.Vec2{X: request.WorldStart[0], Y: request.WorldStart[1]}
	goal := request.WorldGoal
	route, err := p.query.Route(geometry.Vec2{X: start.X - env.block.X, Y: start.Y - env.block.Y},
		geometry.Vec2{X: goal.X - env.block.X, Y: goal.Y - env.block.Y},
		geometry.RoutePolicy{Radius: props.Radius, MaxVisited: env.coverage.TriangleNodes})
	if err != nil {
		return nil, fmt.Errorf("spawner %d: %w", request.SpawnerID, err)
	}
	if len(route.Points) < 2 {
		return nil, fmt.Errorf("ground route has no segment")
	}
	// The request is already WORLD-on-wire. Restore the block origin exactly
	// once and preserve the original float32 World-distance calculation.
	for i := range route.Points {
		route.Points[i].X += env.block.X
		route.Points[i].Y += env.block.Y
	}
	cumulative := make([]float64, len(route.Points))
	for i := 1; i < len(route.Points); i++ {
		cumulative[i] = cumulative[i-1] + math.Hypot(float64(route.Points[i].X-route.Points[i-1].X), float64(route.Points[i].Y-route.Points[i-1].Y))
	}
	route.Distance = cumulative[len(cumulative)-1]
	if route.Distance <= 0 || route.Distance > request.MaxDistance {
		return nil, fmt.Errorf("route exceeds explicit distance budget")
	}
	ground, ok := env.height(start)
	if !ok {
		return nil, fmt.Errorf("start outside supported source terrain")
	}
	goalGround, ok := env.height(goal)
	if !ok {
		return nil, fmt.Errorf("goal outside supported source terrain")
	}
	offset := request.WorldStart[2] - ground
	if !finiteNumber(offset) || math.Abs(float64(offset)) > 2 {
		return nil, fmt.Errorf("World/source terrain offset exceeds lab bound")
	}
	path := &actorPath{evidence: PathEvidence{request.UnitID, request.SpawnerID, props, env.coverage,
		route, offset, goalGround + offset}, cumulative: cumulative}
	return &GroundRouteCandidateLab{env, path}, nil
}

func (p *GroundRouteCandidateLab) PointCount() int {
	if p == nil || p.path == nil {
		return 0
	}
	return len(p.path.evidence.Route.Points)
}

func (p *GroundRoutePlannerLab) ScenePerceptionLab(template, model uint32, raw61 int32) (ScenePerceptionParametersLab, error) {
	if p == nil || p.environment == nil {
		return ScenePerceptionParametersLab{}, fmt.Errorf("scene planner absent")
	}
	return p.environment.models.ScenePerceptionLab(template, model, raw61)
}

func (p *GroundRouteCandidateLab) Agent() GroundAgent {
	if p == nil || p.path == nil {
		return GroundAgent{}
	}
	return p.path.evidence.Agent
}

func (p *GroundRouteCandidateLab) Evidence() PathEvidence {
	if p == nil || p.path == nil {
		return PathEvidence{}
	}
	e := p.path.evidence
	e.Route.Points = append([]geometry.Vec2(nil), e.Route.Points...)
	e.Route.NodeIDs = append([]int32(nil), e.Route.NodeIDs...)
	e.Route.LinkRows = append([]int(nil), e.Route.LinkRows...)
	return e
}

func (p *GroundRouteCandidateLab) sample(point geometry.Vec2) ([3]float32, error) {
	ground, ok := p.environment.height(point)
	if !ok {
		return [3]float32{}, fmt.Errorf("route crosses unsupported source terrain")
	}
	return [3]float32{point.X, point.Y, ground + p.path.evidence.GroundOffset}, nil
}

// Point returns values, never an alias of the path slices. Terrain validity is
// checked at the requested point; endpoints alone do not certify the corridor.
func (p *GroundRouteCandidateLab) Point(index int) ([3]float32, error) {
	if index < 0 || index >= p.PointCount() {
		return [3]float32{}, fmt.Errorf("ground route point outside budget")
	}
	return p.sample(p.path.evidence.Route.Points[index])
}

// SampleAtDistance samples geometry only. It does not store predicted pose,
// consume time, confirm progress, or permit a caller to skip collision checks.
func (p *GroundRouteCandidateLab) SampleAtDistance(distance float64) ([3]float32, error) {
	if p == nil || p.path == nil || math.IsNaN(distance) || math.IsInf(distance, 0) ||
		distance < 0 || distance > p.path.evidence.Route.Distance {
		return [3]float32{}, fmt.Errorf("ground route sample outside budget")
	}
	return p.sample(p.path.at(distance))
}
