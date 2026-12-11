package entity

import (
	"fmt"
	"math"
	"sort"
	"strings"

	verifiedasset "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

// MotionModels shares both catalogs. It does not copy NPC/model/stance rows.
type MotionModels struct {
	base                    *Content
	catalog                 *catalog.Catalog
	models, actors, stances *catalog.Table
	stanceIndex             []modelStanceRef
}
type modelStanceRef struct{ actor, row uint32 }
type GroundAgent struct {
	ModelID, ActorModelID, StanceID uint32
	Radius, Height, WalkSpeed       float32
	WireStance                      byte
}

func NewMotionModels(base *Content, source *catalog.Catalog) (*MotionModels, error) {
	if base == nil || source == nil {
		return nil, fmt.Errorf("missing motion catalogs")
	}
	m, a, b := false, false, false
	result := &MotionModels{base: base, catalog: source}
	result.models, m = source.Table("models")
	result.actors, a = source.Table("actor_models")
	result.stances, b = source.Table("game_stances")
	if !m || !a || !b {
		return nil, fmt.Errorf("missing motion tables")
	}
	result.stanceIndex = make([]modelStanceRef, result.stances.Rows())
	for row := 0; row < result.stances.Rows(); row++ {
		id, err := integer(result.stances, row, "actor_model_id")
		if err != nil {
			return nil, err
		}
		result.stanceIndex[row] = modelStanceRef{id, uint32(row)}
	}
	sort.Slice(result.stanceIndex, func(i, j int) bool {
		a, b := result.stanceIndex[i], result.stanceIndex[j]
		return a.actor < b.actor || a.actor == b.actor && a.row < b.row
	})
	return result, nil
}
func integer(t *catalog.Table, row int, name string) (uint32, error) {
	v, e := t.Get(row, name)
	if e != nil || !v.Valid || v.Kind != catalog.Integer || v.Integer < 0 || v.Integer > math.MaxUint32 {
		return 0, fmt.Errorf("invalid motion integer %s", name)
	}
	return uint32(v.Integer), nil
}
func number(t *catalog.Table, row int, name string) (float32, error) {
	v, e := t.Get(row, name)
	if e != nil || !v.Valid {
		return 0, fmt.Errorf("missing motion number %s", name)
	}
	var f float64
	switch v.Kind {
	case catalog.Integer:
		f = float64(v.Integer)
	case catalog.Float:
		f = v.Float
	default:
		return 0, fmt.Errorf("invalid motion number %s", name)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > math.MaxFloat32 {
		return 0, fmt.Errorf("non-finite motion number %s", name)
	}
	return float32(f), nil
}
func sourceBool(t *catalog.Table, row int, name string) (bool, error) {
	v, e := t.Get(row, name)
	if e != nil || !v.Valid || v.Kind != catalog.Text || (v.Text != "t" && v.Text != "f") {
		return false, fmt.Errorf("unknown source boolean %s", name)
	}
	return v.Text == "t", nil
}

// Ground resolves npcs.model_id -> models.sub_id -> actor_models, then the exact
// requested DB stance. No fallback speed/model/boolean is invented on missing data.
func (m *MotionModels) Ground(template uint32, scale float32, wireStance byte) (GroundAgent, error) {
	fail := func() (GroundAgent, error) {
		return GroundAgent{}, fmt.Errorf("NPC %d has no supported ground locomotion closure", template)
	}
	n, ok := m.base.npcs.FindID(int64(template))
	if !ok || scale <= 0 || wireStance > 8 {
		return fail()
	}
	modelID, e := integer(m.base.npcs, n, "model_id")
	if e != nil {
		return fail()
	}
	row, ok := m.models.FindID(int64(modelID))
	if !ok {
		return fail()
	}
	kind, e := m.models.Get(row, "sub_type")
	if e != nil || !kind.Valid || kind.Kind != catalog.Text || kind.Text != "ActorModel" {
		return fail()
	}
	actorID, e := integer(m.models, row, "sub_id")
	if e != nil {
		return fail()
	}
	row, ok = m.actors.FindID(int64(actorID))
	if !ok {
		return fail()
	}
	movement, e := integer(m.actors, row, "movement_id")
	if e != nil || movement > 3 || movement == 2 {
		return fail()
	}
	fly, e := sourceBool(m.actors, row, "fly_mode")
	if e != nil || fly {
		return fail()
	}
	swim, e := sourceBool(m.actors, row, "underwater_creature")
	if e != nil || swim {
		return fail()
	}
	radius, e := number(m.actors, row, "radius")
	if e != nil || radius <= 0 {
		return fail()
	}
	height, e := number(m.actors, row, "height")
	if e != nil || height <= 0 {
		return fail()
	}
	start := sort.Search(len(m.stanceIndex), func(i int) bool { return m.stanceIndex[i].actor >= actorID })
	stanceRow := -1
	for i := start; i < len(m.stanceIndex) && m.stanceIndex[i].actor == actorID; i++ {
		r := int(m.stanceIndex[i].row)
		id, e := integer(m.stances, r, "stance_id")
		if e != nil {
			return fail()
		}
		if id == uint32(wireStance)+1 {
			if stanceRow != -1 {
				return fail()
			}
			stanceRow = r
		}
	}
	if stanceRow < 0 {
		return fail()
	}
	walk, e := number(m.stances, stanceRow, "ai_move_speed_walk")
	if e != nil || walk <= 0 {
		return fail()
	}
	maxSpeed, e := number(m.stances, stanceRow, "max_speed")
	if e != nil || maxSpeed <= 0 {
		return fail()
	}
	stanceID, e := integer(m.stances, stanceRow, "id")
	if e != nil {
		return fail()
	}
	radius *= scale
	height *= scale
	if radius <= 0 || height <= 0 || math.IsNaN(float64(radius)) || math.IsInf(float64(radius), 0) || math.IsNaN(float64(height)) || math.IsInf(float64(height), 0) {
		return fail()
	}
	// Scaling the capsule is an explicit Go policy. Speed follows C# stance lookup
	// min(walk,max), without scaling or claiming native animation/velocity parity.
	return GroundAgent{modelID, actorID, stanceID, radius, height, min(walk, maxSpeed), wireStance}, nil
}

// A worker's shared Content owns each exact motion source once, even when
// different zone scenes use different terrain/navigation. Publication follows
// hash/schema validation; a failed source never enters the cache. Runtime
// queries read immutable models and never take this preparation-only mutex.
func (c *Content) loadMotionModels(asset NavigationAsset) (*MotionModels, error) {
	if c == nil {
		return nil, fmt.Errorf("missing shared content")
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	if m := c.motionCatalogs[asset]; m != nil {
		return m, nil
	}
	key := strings.ToLower(asset.SHA256)
	if m := c.motionCatalogsBySHA[key]; m != nil {
		if err := verifiedasset.Verify(asset.Path, asset.SHA256, catalog.MaxBytes); err != nil {
			return nil, fmt.Errorf("%w: %w", catalog.ErrCatalog, err)
		}
		c.motionCatalogs[asset] = m
		return m, nil
	}
	source, err := catalog.Load(asset.Path, asset.SHA256)
	if err != nil {
		return nil, err
	}
	m, err := NewMotionModels(c, source)
	if err != nil {
		return nil, err
	}
	if c.motionCatalogs == nil {
		c.motionCatalogs = make(map[NavigationAsset]*MotionModels)
	}
	c.motionCatalogs[asset] = m
	if c.motionCatalogsBySHA == nil {
		c.motionCatalogsBySHA = make(map[string]*MotionModels)
	}
	c.motionCatalogsBySHA[key] = m
	return m, nil
}
