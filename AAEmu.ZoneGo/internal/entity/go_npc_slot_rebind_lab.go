package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"

// RebindVacantNPCSlotLab changes a vacant expectation on its owning loop. The
// caller must have sampled/admitted the descriptor through its source sampler;
// this method grants no geometry or provenance authority. Existing template,
// placement, member and ungrouped capability remain fixed; a new area triangle,
// pose and heading may differ. The caller excludes outstanding birth requests;
// this method itself rejects replacement of a live actor.
func (p *GoNPCSlotPool) RebindVacantNPCSlotLab(slot int, next Spawn) error {
	if !p.NPCSlotAvailable(slot) || !p.claimed || p.owner == nil || p.owner.closed {
		return wire.ErrBody
	}
	old := p.requests[slot]
	if old.SpawnerID != next.SpawnerID || old.SpawnerType != next.SpawnerType || old.TemplateID != next.TemplateID || old.Member != next.Member || old.Part != next.Part || old.Scale != next.Scale || old.GroupType != 0 || old.GroupID != 0 || old.GroupMember != 0 || next.GroupType != 0 || next.GroupID != 0 || next.GroupMember != 0 {
		return wire.ErrBody
	}
	if _, err := next.FrameWithContext(p.context); err != nil {
		return err
	}
	oldKey, nextKey := keyOf(old), keyOf(next)
	if oldKey != nextKey {
		rows := p.byKey[oldKey]
		at := -1
		for i, value := range rows {
			if value == slot {
				at = i
				break
			}
		}
		if at < 0 {
			return wire.ErrBody
		}
		copy(rows[at:], rows[at+1:])
		rows = rows[:len(rows)-1]
		if len(rows) == 0 {
			delete(p.byKey, oldKey)
		} else {
			p.byKey[oldKey] = rows
		}
		rows = p.byKey[nextKey]
		at = 0
		for at < len(rows) && rows[at] < slot {
			at++
		}
		rows = append(rows, 0)
		copy(rows[at+1:], rows[at:])
		rows[at] = slot
		p.byKey[nextKey] = rows
	}
	p.requests[slot] = next
	return nil
}
