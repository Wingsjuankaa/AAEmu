package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"

// PrepareSelfRoamingSamplersLab authenticates the initial multiset before
// granting a sampler access to its shared immutable self-area. It neither
// authorizes a physics result nor enables a new World population profile.
// One sampler owns all keys for a placement in an owner loop.
func (c *Content) PrepareSelfRoamingSamplersLab(input NavigationAsset, initial []Spawn, origin [2]float32, seed uint64) (map[uint32]*PlacementSampler, error) {
	areas, err := c.PrepareSelfRoamingAreaCohortLab(input, initial, origin)
	if err != nil {
		return nil, err
	}
	c.motionMu.Lock()
	defer c.motionMu.Unlock()
	shared := c.selfRoamingAreas
	result := make(map[uint32]*PlacementSampler, len(areas))
	for id, area := range areas {
		p, ok := shared.scene.Find(id)
		if !ok || !p.Area {
			return nil, wire.ErrBody
		}
		sampler, reason, err := c.preparePlacementSampler(shared.scene, p, seed)
		if err != nil || reason != "eligible" || sampler.hasGroups || sampler.maxChildren != 1 {
			return nil, wire.ErrBody
		}
		sampler.selfArea = area
		result[id] = sampler
	}
	return result, nil
}

// SelfRoamingSourceForLeaseLab resolves only an occupied, exact source lease.
// Raw position/table/heading are rebuilt from that stored sample, never from
// the adjusted World descriptor or an arbitrary point inside the polygon.
func (s *PlacementSampler) SelfRoamingSourceForLeaseLab(lease SampleLease) (Spawn, *SelfRoamingWorldAreaLab, error) {
	if s == nil || s.selfArea == nil || lease.Key < 0 || lease.Key >= len(s.leases) ||
		!s.leases[lease.Key].occupied || s.leases[lease.Key].lease != lease ||
		!lease.Unit.Area || lease.Unit.GroupID != 0 || lease.Unit.GroupType != 0 ||
		int(lease.Unit.Member) >= len(s.choices) {
		return Spawn{}, nil, wire.ErrBody
	}
	u := s.leases[lease.Key].lease.Unit
	choice := s.choices[u.Member]
	if choice.group || choice.index != u.Member || s.maxChildren != 1 {
		return Spawn{}, nil, wire.ErrBody
	}
	return s.content.birthSpawn(s.placement, u, choice.id, u.Anchor), s.selfArea, nil
}

// ValidateSamplerForSlotLab prevents a same-ID sampler from another Content
// from replacing the catalog authority of the existing H4 slot pool.
func (p *GoNPCSlotPool) ValidateSamplerForSlotLab(slot int, s *PlacementSampler) error {
	if p == nil || p.closed || slot < 0 || slot >= len(p.requests) || s == nil ||
		p.content != s.content || s.maxChildren != 1 || s.hasGroups {
		return wire.ErrBody
	}
	d := p.requests[slot]
	if d.SpawnerID != s.placement.ID || d.SpawnerType != s.placement.SpawnerType ||
		d.GroupType != 0 || d.GroupID != 0 || d.GroupMember != 0 {
		return wire.ErrBody
	}
	return nil
}
