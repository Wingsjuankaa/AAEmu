package placement

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
)

// CanonicalSHA256 covers every retained source field, in placement/file order.
// Formatting is ignored; input bytes are separately protected by Load's hash.
func (s *Scene) CanonicalSHA256() string {
	h := sha256.New()
	version2 := len(s.combatAreas) > 0
	if version2 {
		h.Write([]byte("ZGSCENE2"))
	} else {
		h.Write([]byte("ZGSCENE1"))
	}
	var word [4]byte
	u32 := func(v uint32) { binary.LittleEndian.PutUint32(word[:], v); h.Write(word[:]) }
	f32 := func(v float32) { u32(math.Float32bits(v)) }
	vec := func(v Vec3) { f32(v.X); f32(v.Y); f32(v.Z) }
	u32(uint32(s.Count()))
	for row, p := range s.placements {
		u32(p.ID)
		u32(p.SpawnerType)
		flags := [2]byte{}
		if p.Area {
			flags[0] = 1
		}
		if p.HasRoamingArea {
			flags[1] = 1
		}
		h.Write(flags[:])
		u32(uint32(len(p.RoamingArea)))
		h.Write([]byte(p.RoamingArea))
		if version2 {
			name, present := s.CombatArea(row)
			flag := byte(0)
			if present {
				flag = 1
			}
			h.Write([]byte{flag})
			u32(uint32(len(name)))
			h.Write([]byte(name))
		}
		u32(p.PointCount)
		for row := p.PointStart; row < p.PointStart+p.PointCount; row++ {
			v := s.points[row]
			vec(v.Position)
			f32(v.Heading)
		}
		u32(p.TriangleCount)
		for row := p.TriangleStart; row < p.TriangleStart+p.TriangleCount; row++ {
			t := s.triangles[row]
			vec(t.A)
			vec(t.B)
			vec(t.C)
			f32(t.Rate)
		}
		u32(p.PathCount)
		for row := p.PathStart; row < p.PathStart+p.PathCount; row++ {
			v := s.paths[row]
			u32(uint32(len(v.Name)))
			h.Write([]byte(v.Name))
			u32(uint32(v.Point))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
