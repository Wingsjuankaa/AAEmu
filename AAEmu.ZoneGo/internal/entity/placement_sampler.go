package entity

import (
	"math"
	"math/rand/v2"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

type SampleLease struct {
	Key        int
	Generation uint64
	Unit       BirthUnit
}
type sampleRecord struct {
	lease    SampleLease
	occupied bool
}

// PlacementSampler retains mutable occupancy and RNG for one source placement.
// Geometry/catalog remain shared. Pending announcements occupy the selected
// member/triangle until the complete population unit is released.
type PlacementSampler struct {
	content            *Content
	scene              *placement.Scene
	selfArea           *SelfRoamingWorldAreaLab // Set only by the authenticated source factory.
	placement          placement.Placement
	choices            []birthChoice
	weights            []float32
	memberCounts       []int
	triangleRates      []float32
	triangleCounts     []int
	leases             []sampleRecord
	total, maxChildren int
	hasGroups          bool
	pcg                rand.PCG
	random             *rand.Rand
}

// PlacementSampler currently accepts the same static manifest as initial birth.
// Timed/inactive placements retain explicit exclusion reasons; no signal/hour
// policy is inferred from the availability of a sampling primitive.
func (c *Content) PlacementSampler(scene *placement.Scene, index int, seed uint64) (*PlacementSampler, string, error) {
	if scene == nil {
		return nil, "", wire.ErrBody
	}
	p, ok := scene.Placement(index)
	if !ok {
		return nil, "", wire.ErrBody
	}
	return c.preparePlacementSampler(scene, p, seed)
}
func (s *PlacementSampler) Capacity() int { return len(s.leases) }

// ScheduledPlacementSampler validates dormant/timed descriptors without
// activating them. The owning runtime applies separate clock/active gates.
func (c *Content) ScheduledPlacementSampler(scene *placement.Scene, index int, seed uint64) (*PlacementSampler, string, error) {
	if scene == nil {
		return nil, "", wire.ErrBody
	}
	p, ok := scene.Placement(index)
	if !ok {
		return nil, "", wire.ErrBody
	}
	return c.preparePlacementSamplerMode(scene, p, seed, true)
}
func (s *PlacementSampler) MaxChildren() int               { return s.maxChildren }
func (s *PlacementSampler) Placement() placement.Placement { return s.placement }
func (s *PlacementSampler) Occupancy() int                 { return s.total }

// Sample validates budget/identity before consuming RNG and rolls RNG back on
// encoding/geometry failure. dst is caller-owned scratch, at least MaxChildren.
// A successful lease is a value token; stale/double releases cannot alter counts.
func (s *PlacementSampler) Sample(key int, groupID uint32, dst []Spawn) ([]Spawn, SampleLease, error) {
	return s.sample(key, groupID, dst, 0)
}

func (s *PlacementSampler) sample(key int, groupID uint32, dst []Spawn, preferredNPC uint32) ([]Spawn, SampleLease, error) {
	if key < 0 || key >= len(s.leases) || s.leases[key].occupied || s.leases[key].lease.Generation == math.MaxUint64 || cap(dst) < s.maxChildren || s.hasGroups && groupID == 0 {
		return nil, SampleLease{}, wire.ErrBody
	}
	before := s.pcg
	fail := func(err error) ([]Spawn, SampleLease, error) { s.pcg = before; return nil, SampleLease{}, err }
	p := s.placement
	at := -1
	if preferredNPC != 0 {
		for i, choice := range s.choices {
			if !choice.group && choice.id == preferredNPC {
				at = i
				break
			}
		}
	}
	if at < 0 {
		at = selectBirthMember(s.weights, s.memberCounts, s.total, s.random)
	}
	choice := s.choices[at]
	u := BirthUnit{SpawnerID: p.ID, Member: choice.index, Area: p.Area}
	if p.Area {
		triIndex := selectBirthTriangle(s.triangleRates, s.triangleCounts, s.total, s.random)
		tri, _ := s.scene.Triangle(int(p.TriangleStart) + triIndex)
		u.Triangle = uint16(triIndex)
		u.Anchor, u.Barycentric = sampleBirthTriangle(tri, s.random)
		u.Heading = float32(s.random.Uint64N(360)) * float32(math.Pi/180)
	} else {
		candidate := int(s.random.Uint64N(uint64(p.PointCount)))
		point, _ := s.scene.Point(int(p.PointStart) + candidate)
		u.Point = uint8(candidate)
		u.Anchor = [3]float32{point.Position.X, point.Position.Y, point.Position.Z}
		u.Heading = point.Heading
	}
	batch := dst[:0]
	if choice.group {
		u.GroupID, u.GroupType = groupID, choice.id
		for j := 0; j < choice.roster.Count(); j++ {
			m, _ := choice.roster.Member(j)
			if m.MoveLeader {
				u.MoveLeader = uint8(j)
			}
		}
		reference, _ := choice.roster.Member(int(u.MoveLeader))
		for j := 0; j < choice.roster.Count(); j++ {
			member, _ := choice.roster.Member(j)
			position := rotateBirthFormation(u.Anchor, u.Heading, reference.Offset, member.Offset)
			spawn := s.content.birthSpawn(p, u, member.NPCID, position)
			spawn.GroupMember = uint8(j)
			if err := s.content.ValidateSpawn(spawn); err != nil {
				return fail(err)
			}
			batch = append(batch, spawn)
		}
	} else {
		spawn := s.content.birthSpawn(p, u, choice.id, u.Anchor)
		if err := s.content.ValidateSpawn(spawn); err != nil {
			return fail(err)
		}
		batch = append(batch, spawn)
	}
	u.Requests = len(batch)
	lease := SampleLease{key, s.leases[key].lease.Generation + 1, u}
	s.leases[key] = sampleRecord{lease, true}
	s.total++
	s.memberCounts[at]++
	if p.Area {
		s.triangleCounts[u.Triangle]++
	}
	return batch, lease, nil
}
func (s *PlacementSampler) Release(lease SampleLease) error {
	if lease.Key < 0 || lease.Key >= len(s.leases) {
		return wire.ErrBody
	}
	r := &s.leases[lease.Key]
	if !r.occupied || r.lease != lease {
		return wire.ErrBody
	}
	r.occupied = false
	s.total--
	s.memberCounts[lease.Unit.Member]--
	if lease.Unit.Area {
		s.triangleCounts[lease.Unit.Triangle]--
	}
	return nil
}
