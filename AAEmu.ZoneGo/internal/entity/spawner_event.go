package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"

const WZNpcSpawnerEvent uint16 = 0x70

// SpawnReason is the native discriminated union at event-data offset +8.
// Scalar16 in arm 1 is preserved without inventing its gameplay meaning.
// Arms 3/6 retain their complete CastAction wire, not an inferred skill model.
type SpawnReason struct {
	Type            byte
	Scalar32        uint32
	Scalar16        uint16
	CastAction      [15]byte
	CastActionBytes int
}

type SpawnerEvent struct {
	SpawnerID              uint32
	Code                   byte
	Reason                 SpawnReason
	Creator                Creator
	SpawnType              int32
	DespawnOnCreatorDeath  bool
	UseSummonerAggroTarget bool
	LifeTime               float32
}

// readSpawnReason follows r575 RVA 0x38de50. Native unknown/default arms have
// no sub-payload. This is a wire statement, not acceptance of their gameplay.
func readSpawnReason(d *wire.Decoder) SpawnReason {
	r := SpawnReason{Type: d.U8()}
	switch r.Type {
	case 1:
		r.Scalar32, r.Scalar16 = d.U32(), d.U16()
	case 2, 4, 9:
		r.Scalar32 = d.U32()
	case 3, 6:
		// CastAction RVA 0x38daf0: u8 discriminator, then fixed primitive
		// fields. Binary optional groups carry no presence byte. Bc is u24.
		start := d.Pos()
		kind := d.U8()
		sizes := [...]int{6, 14, 13, 11, 7}
		if int(kind) >= len(sizes) {
			d.Fail() // Other CastAction arms are not part of this contract.
			return SpawnReason{}
		}
		payload := d.Take(sizes[kind])
		if d.Err() != nil {
			return SpawnReason{}
		}
		r.CastActionBytes = d.Pos() - start
		r.CastAction[0] = kind
		copy(r.CastAction[1:], payload)
	}
	return r
}

// DecodeSpawnerEvent parses only the producer-supported character/NPC creator
// arms. It preserves the unsigned native event byte and keeps trailing "type"
// separate from Reason.Type. It performs no lookup, activation or actor work.
func DecodeSpawnerEvent(body []byte) (SpawnerEvent, error) {
	if len(body) > 48 {
		return SpawnerEvent{}, wire.ErrBody
	}
	d := wire.NewDecoder(body)
	p := SpawnerEvent{SpawnerID: d.U32(), Code: d.U8()}
	p.Reason = readSpawnReason(d)
	p.Creator = readCreator(d)
	p.SpawnType = int32(d.U32())
	p.DespawnOnCreatorDeath = d.Bool()
	p.UseSummonerAggroTarget = d.Bool()
	p.LifeTime = d.F32()
	if !d.Done() {
		return SpawnerEvent{}, wire.ErrBody
	}
	return p, nil
}
