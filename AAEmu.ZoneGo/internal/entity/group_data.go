package entity

import (
	"fmt"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

type groupRef struct{ group, row uint32 }
type GroupView struct {
	content       *Content
	start, end    int
	ID, AggroRule uint32
	EnableRespawn bool
}
type GroupMember struct {
	ID, NPCID          uint32
	Leader, MoveLeader bool
	Offset             [3]float32
	Tension            float32
}

func (c *Content) prepareGroupIndex(source *catalog.Catalog) error {
	groups, a := source.Table("npc_groups")
	members, b := source.Table("npc_group_members")
	if !a && !b {
		return nil
	} // The earlier three-table synthetic profile has no groups.
	if !a || !b {
		return fmt.Errorf("incomplete group projection")
	}
	c.groups, c.groupMembers = groups, members
	c.groupIndex = make([]groupRef, members.Rows())
	for row := 0; row < members.Rows(); row++ {
		id, err := integer(members, row, "npc_group_id")
		if err != nil || id == 0 {
			return fmt.Errorf("invalid group member owner at row %d", row)
		}
		c.groupIndex[row] = groupRef{id, uint32(row)}
	}
	sort.Slice(c.groupIndex, func(i, j int) bool {
		a, b := c.groupIndex[i], c.groupIndex[j]
		return a.group < b.group || a.group == b.group && a.row < b.row
	})
	return nil
}
func (c *Content) Group(id uint32) (GroupView, error) {
	if c.groups == nil || c.groupMembers == nil {
		return GroupView{}, fmt.Errorf("group projection missing")
	}
	row, ok := c.groups.FindID(int64(id))
	if !ok {
		return GroupView{}, fmt.Errorf("group %d missing", id)
	}
	aggro, err := integer(c.groups, row, "aggro_rule_id")
	if err != nil {
		return GroupView{}, err
	}
	respawn, err := sourceBool(c.groups, row, "enable_respawn")
	if err != nil {
		return GroupView{}, err
	}
	start := sort.Search(len(c.groupIndex), func(i int) bool { return c.groupIndex[i].group >= id })
	end := sort.Search(len(c.groupIndex), func(i int) bool { return c.groupIndex[i].group > id })
	if end == start || end-start > 256 {
		return GroupView{}, fmt.Errorf("group %d member extent unsupported", id)
	}
	return GroupView{c, start, end, id, aggro, respawn}, nil
}
func (g GroupView) Count() int { return g.end - g.start }
func (g GroupView) Member(index int) (GroupMember, error) {
	if g.content == nil || index < 0 || index >= g.Count() {
		return GroupMember{}, fmt.Errorf("group member out of range")
	}
	t := g.content.groupMembers
	row := int(g.content.groupIndex[g.start+index].row)
	var m GroupMember
	var err error
	if m.ID, err = integer(t, row, "id"); err != nil {
		return m, err
	}
	if m.NPCID, err = integer(t, row, "npc_id"); err != nil || m.NPCID == 0 {
		return m, fmt.Errorf("invalid group NPC")
	}
	if m.Leader, err = sourceBool(t, row, "is_leader"); err != nil {
		return m, err
	}
	if m.MoveLeader, err = sourceBool(t, row, "is_move_leader"); err != nil {
		return m, err
	}
	for i, name := range []string{"formation_offset_x", "formation_offset_y", "formation_offset_z"} {
		if m.Offset[i], err = number(t, row, name); err != nil {
			return m, err
		}
	}
	if m.Tension, err = number(t, row, "formation_tension"); err != nil {
		return m, err
	}
	return m, nil
}
