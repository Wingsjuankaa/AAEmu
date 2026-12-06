package entity

import (
	"fmt"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type memberRef struct{ spawner, row uint32 }

// Content holds a single shared catalog and an eight-byte-per-member lookup,
// without copying every NPC/spawner into a second object model.
type Content struct {
	catalog                 *catalog.Catalog
	npcs, spawners, members *catalog.Table
	index                   []memberRef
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
	return x, nil
}
func (c *Content) CatalogBytes() int { return c.catalog.Bytes() }
func (c *Content) ValidateSpawn(s Spawn) error {
	if _, err := s.AmbientFrame(); err != nil {
		return err
	}
	if s.GroupType != 0 || s.GroupID != 0 || s.GroupMember != 0 || s.Part != 0 || s.Table != 0 {
		return fmt.Errorf("%w: ambient point-member profile only", wire.ErrBody)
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
	if err != nil || !id.Valid || id.Kind != catalog.Integer || id.Integer != int64(s.TemplateID) {
		return wire.ErrBody
	}
	typeValue, err := c.members.Get(int(c.index[at].row), "member_type")
	if err != nil || !typeValue.Valid || typeValue.Kind != catalog.Text || typeValue.Text != "Npc" {
		return fmt.Errorf("%w: group expansion required", wire.ErrBody)
	}
	return nil
}
