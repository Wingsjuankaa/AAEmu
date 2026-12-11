package entity

import (
	"fmt"
	"sort"
	"sync"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type memberRef struct{ spawner, row uint32 }

// Content holds a single shared catalog and an eight-byte-per-member lookup,
// without copying every NPC/spawner into a second object model.
type Content struct {
	motionMu                sync.Mutex
	holdPosition            *SharedHoldPositionSourceLab
	holdPositionAssets      map[NavigationAsset]bool
	holdDefinedFist3        *SharedHoldPositionSourceLab
	holdDefinedFist3Assets  map[NavigationAsset]bool
	holdBasic4BySHA         map[string]*SharedHoldPositionSourceLab
	holdBasic4Assets        map[NavigationAsset]bool
	holdNoPostureBySHA      map[string]*SharedHoldPositionSourceLab
	holdNoPostureAssets     map[NavigationAsset]bool
	soloRoamingUnarmed      *SharedSoloRoamingSourceLab       // Separate original empty-mainhand definitions, not actors.
	soloRoamingAggressive   *SharedSoloRoamingSourceLab       // Separate original aggressive armed definitions, not actors.
	soloRoamingGround       *SharedSoloRoamingSourceLab       // Independent source-qualified ground bodies.
	selfRoamingAreas        *sharedSelfRoamingAreasLab        // One immutable original scene and reusable area views; no actor state.
	soloRoamingArmed        *SharedSoloRoamingSourceLab       // Separate immutable armed subset; never aliases the full idle cohort.
	soloRoaming             *SharedSoloRoamingSourceLab       // One immutable definition per shared catalog.
	soloRoamingAssets       map[NavigationAsset]bool          // Preflight identities, never per-actor state.
	motionCatalogs          map[NavigationAsset]*MotionModels // Preflight-only shared immutable sources, not actor state.
	motionCatalogsBySHA     map[string]*MotionModels          // One decoded payload across verified path aliases.
	catalog                 *catalog.Catalog
	npcs, spawners, members *catalog.Table
	index                   []memberRef
	groups, groupMembers    *catalog.Table
	groupIndex              []groupRef
}

func NewContent(c *catalog.Catalog) (*Content, error) {
	if c == nil {
		return nil, wire.ErrBody
	}
	n, nok := c.Table("npcs")
	s, sok := c.Table("npc_spawners")
	m, mok := c.Table("npc_spawner_npcs")
	if !nok || !sok || !mok {
		return nil, wire.ErrBody
	}
	x := &Content{catalog: c, npcs: n, spawners: s, members: m, index: make([]memberRef, m.Rows())}
	for row := 0; row < m.Rows(); row++ {
		v, err := m.Get(row, "npc_spawner_id")
		if err != nil || !v.Valid || v.Kind != catalog.Integer || v.Integer <= 0 || v.Integer > 0xffffffff {
			return nil, wire.ErrBody
		}
		x.index[row] = memberRef{uint32(v.Integer), uint32(row)}
	}
	sort.Slice(x.index, func(i, j int) bool {
		a, b := x.index[i], x.index[j]
		return a.spawner < b.spawner || a.spawner == b.spawner && a.row < b.row
	})
	if err := x.prepareGroupIndex(c); err != nil {
		return nil, err
	}
	return x, nil
}
func (c *Content) CatalogBytes() int { return c.catalog.Bytes() }
func (c *Content) ValidateSpawn(s Spawn) error {
	if _, err := s.AmbientFrame(); err != nil {
		return err
	}
	row, ok := c.npcs.FindID(int64(s.TemplateID))
	if !ok {
		return fmt.Errorf("%w: missing NPC %d", wire.ErrBody, s.TemplateID)
	}
	if _, ok := c.spawners.FindID(int64(s.SpawnerType)); !ok {
		return fmt.Errorf("%w: missing spawner %d", wire.ErrBody, s.SpawnerType)
	}
	scale, err := c.npcs.Get(row, "scale")
	if err != nil || !scale.Valid {
		return wire.ErrBody
	}
	var value float32
	switch scale.Kind {
	case catalog.Integer:
		value = float32(scale.Integer)
	case catalog.Float:
		value = float32(scale.Float)
	default:
		return wire.ErrBody
	}
	if s.Scale != value {
		return fmt.Errorf("%w: scale differs from source NPC", wire.ErrBody)
	}
	start := sort.Search(len(c.index), func(i int) bool { return c.index[i].spawner >= s.SpawnerType })
	at := start + int(s.Member)
	if at >= len(c.index) || c.index[at].spawner != s.SpawnerType {
		return wire.ErrBody
	}
	id, err := c.members.Get(int(c.index[at].row), "member_id")
	if err != nil || !id.Valid || id.Kind != catalog.Integer {
		return wire.ErrBody
	}
	typeValue, err := c.members.Get(int(c.index[at].row), "member_type")
	if err != nil || !typeValue.Valid || typeValue.Kind != catalog.Text {
		return wire.ErrBody
	}
	if typeValue.Text == "Npc" {
		if id.Integer != int64(s.TemplateID) || s.GroupType != 0 || s.GroupID != 0 || s.GroupMember != 0 {
			return fmt.Errorf("%w: ordinary descriptor/group mismatch", wire.ErrBody)
		}
	} else if typeValue.Text == "NpcGroup" {
		if id.Integer != int64(s.GroupType) || s.GroupID == 0 {
			return wire.ErrBody
		}
		group, err := c.Group(s.GroupType)
		if err != nil {
			return err
		}
		member, err := group.Member(int(s.GroupMember))
		if err != nil || member.NPCID != s.TemplateID {
			return fmt.Errorf("%w: group member differs from catalog", wire.ErrBody)
		}
	} else {
		return fmt.Errorf("%w: unknown spawner member type", wire.ErrBody)
	}
	return nil
}
