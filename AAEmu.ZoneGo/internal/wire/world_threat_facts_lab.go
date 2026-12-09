package wire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// World facts are private H3 bodies. Negotiation and life resolution belong to
// the coordinator; these codecs do not authorize a session or actor.
const (
	WorldThreatFactsSnapshotOpcode           uint16 = 0x7f05
	WorldThreatFactsAckOpcode                uint16 = 0x7f06
	WorldThreatFactsSnapshotHeaderBytes             = 112
	WorldThreatFactsRowBytes                        = 60
	WorldThreatFactsLifeBytes                       = 48
	WorldThreatFactsAckBytes                        = 144
	WorldThreatFactsMaxRows                         = 128
	WorldThreatFactsMaxSnapshotBytes                = WorldThreatFactsSnapshotHeaderBytes + WorldThreatFactsRowBytes*WorldThreatFactsMaxRows
	WorldThreatFactsMaxEvidenceSnapshotBytes        = WorldThreatFactsSnapshotHeaderBytes + (WorldThreatFactsRowBytes+GameAggroEvidenceSlotBytes)*WorldThreatFactsMaxRows
)

var ErrWorldThreatFactsWireLab = errors.New("invalid private World threat facts body")
var worldThreatSnapshotMagic = [8]byte{'A', 'A', '1', '0', 'W', 'T', 'F', '1'}
var worldThreatQualifiedMagic = [8]byte{'A', 'A', '1', '0', 'W', 'T', 'F', '3'}
var worldThreatEvidenceMagic = [8]byte{'A', 'A', '1', '0', 'W', 'T', 'F', '2'}
var worldThreatAckMagic = [8]byte{'A', 'A', '1', '0', 'W', 'T', 'A', '1'}

type WorldThreatLife struct {
	Token          uint64
	ID             uint32
	Kind           GoActorKind
	SnapshotSHA256 [32]byte
}
type WorldThreatRow struct {
	Source               WorldThreatLife
	Damage, Heal, Direct int32
}

// Total preserves signed low-32-bit World component addition. It is not a
// target-selection rule and is deliberately absent from the wire body.
func (r WorldThreatRow) Total() int32 {
	return int32(uint32(r.Damage) + uint32(r.Heal) + uint32(r.Direct))
}

type WorldThreatSnapshot struct {
	ZoneID                                           int32
	InstanceID                                       uint32
	Epoch, Sequence, WorldRevision, PreviousRevision uint64
	Baseline, OwnerDead                              bool
	Owner                                            WorldThreatLife
	Rows                                             []WorldThreatRow
	HasGameEvidence                                  bool
	HasNativeQualification                           bool
	GameEvidence                                     []byte
}
type WorldThreatAck struct {
	ZoneID                                           int32
	InstanceID                                       uint32
	Epoch, Sequence, WorldRevision, PreviousRevision uint64
	Baseline, OwnerDead                              bool
	Owner                                            WorldThreatLife
	SnapshotSHA256                                   [32]byte
	RowCount                                         uint32
}

func worldThreatWireBad(s string) error {
	return fmt.Errorf("%w: %w: %s", ErrBody, ErrWorldThreatFactsWireLab, s)
}
func (l WorldThreatLife) Validate() error {
	if !goActorCounter(l.Token) || l.ID == 0 || l.ID > 0xffffff || (l.Kind != GoActorCharacter && l.Kind != GoActorNPC) {
		return worldThreatWireBad("life")
	}
	return nil
}
func worldThreatHeader(zone int32, epoch, seq, rev, prev uint64, baseline, dead bool, owner WorldThreatLife, count int) error {
	if zone <= 0 || !goActorCounter(epoch) || !goActorCounter(seq) || !goActorCounter(rev) || prev > GoActorMaxCounter {
		return worldThreatWireBad("scope or revision")
	}
	if baseline {
		if prev != 0 {
			return worldThreatWireBad("baseline previous revision")
		}
	} else if prev == 0 || rev <= prev {
		return worldThreatWireBad("normal revisions")
	}
	if err := owner.Validate(); err != nil {
		return err
	}
	if owner.Kind != GoActorNPC {
		return worldThreatWireBad("owner must be NPC")
	}
	if count < 0 || count > WorldThreatFactsMaxRows || (dead && count != 0) {
		return worldThreatWireBad("row count or terminal rows")
	}
	return nil
}
func (s WorldThreatSnapshot) Validate() error {
	if s.HasNativeQualification && !s.HasGameEvidence {
		return worldThreatWireBad("qualification requires Game evidence")
	}
	if s.HasGameEvidence {
		if err := ValidateGameAggroEvidence(s.GameEvidence, len(s.Rows), s.HasNativeQualification); err != nil {
			return err
		}
	} else if len(s.GameEvidence) != 0 {
		return worldThreatWireBad("Game evidence outside versioned envelope")
	}
	if err := worldThreatHeader(s.ZoneID, s.Epoch, s.Sequence, s.WorldRevision, s.PreviousRevision, s.Baseline, s.OwnerDead, s.Owner, len(s.Rows)); err != nil {
		return err
	}
	for i, r := range s.Rows {
		if s.HasNativeQualification {
			e, err := DecodeGameAggroEvidenceSlot(s.GameEvidence[i*248:(i+1)*248], true)
			if err != nil {
				return err
			}
			if e.UnmodifiedDamageHistory {
				minimum := int64(e.Creation.AppliedAmount)
				if e.LastNonzero.Sequence > e.Creation.Sequence {
					minimum += int64(e.LastNonzero.AppliedAmount)
				}
				if r.Damage < 0 || r.Heal != 0 || r.Direct != 0 || int64(r.Damage) < minimum ||
					(e.LastNonzero.Sequence <= e.Creation.Sequence && r.Damage != e.Creation.AppliedAmount) {
					return worldThreatWireBad("cumulative history contradicts components")
				}
			}
		}
		if err := r.Source.Validate(); err != nil {
			return err
		}
		if i > 0 && s.Rows[i-1].Source.ID >= r.Source.ID {
			return worldThreatWireBad("rows must be strictly ObjID ordered")
		}
		if (r.Source.ID == s.Owner.ID || r.Source.Token == s.Owner.Token) && r.Source != s.Owner {
			return worldThreatWireBad("inconsistent self life")
		}
		for j := 0; j < i; j++ {
			if s.Rows[j].Source.Token == r.Source.Token {
				return worldThreatWireBad("duplicate source token")
			}
		}
	}
	return nil
}
func (a WorldThreatAck) Validate() error {
	return worldThreatHeader(a.ZoneID, a.Epoch, a.Sequence, a.WorldRevision, a.PreviousRevision, a.Baseline, a.OwnerDead, a.Owner, int(a.RowCount))
}
func worldThreatFlags(base, dead bool) uint32 {
	var f uint32
	if base {
		f |= 1
	}
	if dead {
		f |= 2
	}
	return f
}
func worldThreatPutLife(b []byte, l WorldThreatLife) {
	binary.LittleEndian.PutUint64(b, l.Token)
	binary.LittleEndian.PutUint32(b[8:], l.ID)
	b[12] = byte(l.Kind)
	copy(b[16:48], l.SnapshotSHA256[:])
}
func worldThreatGetLife(b []byte) (WorldThreatLife, error) {
	var l WorldThreatLife
	if b[13] != 0 || b[14] != 0 || b[15] != 0 {
		return l, worldThreatWireBad("life reserved bytes")
	}
	l.Token = binary.LittleEndian.Uint64(b)
	l.ID = binary.LittleEndian.Uint32(b[8:])
	l.Kind = GoActorKind(b[12])
	copy(l.SnapshotSHA256[:], b[16:48])
	return l, l.Validate()
}
func worldThreatPutHeader(b []byte, magic [8]byte, epoch, seq uint64, zone int32, instance uint32, rev, prev uint64) {
	copy(b, magic[:])
	binary.LittleEndian.PutUint16(b[8:], 1)
	binary.LittleEndian.PutUint16(b[10:], 1)
	binary.LittleEndian.PutUint32(b[12:], uint32(len(b)))
	binary.LittleEndian.PutUint64(b[16:], epoch)
	binary.LittleEndian.PutUint64(b[24:], seq)
	binary.LittleEndian.PutUint32(b[32:], uint32(zone))
	binary.LittleEndian.PutUint32(b[36:], instance)
	binary.LittleEndian.PutUint64(b[40:], rev)
	binary.LittleEndian.PutUint64(b[48:], prev)
}
func worldThreatReadHeader(b []byte, magic [8]byte) error {
	if !bytes.Equal(b[:8], magic[:]) || binary.LittleEndian.Uint16(b[8:]) != 1 || binary.LittleEndian.Uint16(b[10:]) != 1 || uint64(binary.LittleEndian.Uint32(b[12:])) != uint64(len(b)) {
		return worldThreatWireBad("magic, schema, operation/status or body size")
	}
	return nil
}
func EncodeWorldThreatSnapshot(s WorldThreatSnapshot) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	stride := WorldThreatFactsRowBytes
	magic := worldThreatSnapshotMagic
	if s.HasGameEvidence {
		stride += GameAggroEvidenceSlotBytes
		magic = worldThreatEvidenceMagic
		if s.HasNativeQualification {
			magic = worldThreatQualifiedMagic
		}
	}
	b := make([]byte, WorldThreatFactsSnapshotHeaderBytes+stride*len(s.Rows))
	worldThreatPutHeader(b, magic, s.Epoch, s.Sequence, s.ZoneID, s.InstanceID, s.WorldRevision, s.PreviousRevision)
	binary.LittleEndian.PutUint32(b[56:], worldThreatFlags(s.Baseline, s.OwnerDead))
	binary.LittleEndian.PutUint32(b[60:], uint32(len(s.Rows)))
	worldThreatPutLife(b[64:112], s.Owner)
	for i, r := range s.Rows {
		p := b[112+stride*i : 112+stride*(i+1)]
		if s.HasGameEvidence {
			copy(p[60:], s.GameEvidence[i*GameAggroEvidenceSlotBytes:(i+1)*GameAggroEvidenceSlotBytes])
		}
		worldThreatPutLife(p, r.Source)
		binary.LittleEndian.PutUint32(p[48:], uint32(r.Damage))
		binary.LittleEndian.PutUint32(p[52:], uint32(r.Heal))
		binary.LittleEndian.PutUint32(p[56:], uint32(r.Direct))
	}
	return b, nil
}
func DecodeWorldThreatSnapshot(b []byte) (WorldThreatSnapshot, error) {
	var s WorldThreatSnapshot
	if len(b) < 112 || len(b) > WorldThreatFactsMaxEvidenceSnapshotBytes {
		return s, worldThreatWireBad("snapshot length")
	}
	magic := worldThreatSnapshotMagic
	stride := WorldThreatFactsRowBytes
	qualified := bytes.Equal(b[:8], worldThreatQualifiedMagic[:])
	hasEvidence := qualified || bytes.Equal(b[:8], worldThreatEvidenceMagic[:])
	if hasEvidence {
		magic = worldThreatEvidenceMagic
		if qualified {
			magic = worldThreatQualifiedMagic
		}
		stride += GameAggroEvidenceSlotBytes
	}
	if err := worldThreatReadHeader(b, magic); err != nil {
		return s, err
	}
	flags := binary.LittleEndian.Uint32(b[56:])
	n := binary.LittleEndian.Uint32(b[60:])
	if flags&^uint32(3) != 0 || n > 128 || uint64(len(b)) != 112+uint64(stride)*uint64(n) {
		return s, worldThreatWireBad("flags, count or exact EOF")
	}
	s = WorldThreatSnapshot{ZoneID: int32(binary.LittleEndian.Uint32(b[32:])), InstanceID: binary.LittleEndian.Uint32(b[36:]), Epoch: binary.LittleEndian.Uint64(b[16:]), Sequence: binary.LittleEndian.Uint64(b[24:]), WorldRevision: binary.LittleEndian.Uint64(b[40:]), PreviousRevision: binary.LittleEndian.Uint64(b[48:]), Baseline: flags&1 != 0, OwnerDead: flags&2 != 0}
	var err error
	s.Owner, err = worldThreatGetLife(b[64:112])
	if err != nil {
		return WorldThreatSnapshot{}, err
	}
	s.HasGameEvidence = hasEvidence
	s.HasNativeQualification = qualified
	if hasEvidence {
		s.GameEvidence = make([]byte, int(n)*GameAggroEvidenceSlotBytes)
	}
	// Decode owns its rows and evidence; no aliases into caller bytes survive.
	s.Rows = make([]WorldThreatRow, int(n))
	for i := range s.Rows {
		p := b[112+stride*i : 112+stride*(i+1)]
		if hasEvidence {
			copy(s.GameEvidence[i*GameAggroEvidenceSlotBytes:(i+1)*GameAggroEvidenceSlotBytes], p[60:])
		}
		l, e := worldThreatGetLife(p)
		if e != nil {
			return WorldThreatSnapshot{}, e
		}
		s.Rows[i] = WorldThreatRow{Source: l, Damage: int32(binary.LittleEndian.Uint32(p[48:])), Heal: int32(binary.LittleEndian.Uint32(p[52:])), Direct: int32(binary.LittleEndian.Uint32(p[56:]))}
	}
	if err = s.Validate(); err != nil {
		return WorldThreatSnapshot{}, err
	}
	return s, nil
}
func EncodeWorldThreatAck(a WorldThreatAck) ([WorldThreatFactsAckBytes]byte, error) {
	var b [WorldThreatFactsAckBytes]byte
	if err := a.Validate(); err != nil {
		return b, err
	}
	worldThreatPutHeader(b[:], worldThreatAckMagic, a.Epoch, a.Sequence, a.ZoneID, a.InstanceID, a.WorldRevision, a.PreviousRevision)
	copy(b[56:88], a.SnapshotSHA256[:])
	worldThreatPutLife(b[88:136], a.Owner)
	binary.LittleEndian.PutUint32(b[136:], a.RowCount)
	binary.LittleEndian.PutUint32(b[140:], worldThreatFlags(a.Baseline, a.OwnerDead))
	return b, nil
}
func DecodeWorldThreatAck(b []byte) (WorldThreatAck, error) {
	var a WorldThreatAck
	if len(b) != 144 {
		return a, worldThreatWireBad("ACK length")
	}
	if err := worldThreatReadHeader(b, worldThreatAckMagic); err != nil {
		return a, err
	}
	f := binary.LittleEndian.Uint32(b[140:])
	if f&^uint32(3) != 0 {
		return a, worldThreatWireBad("ACK flags")
	}
	a = WorldThreatAck{ZoneID: int32(binary.LittleEndian.Uint32(b[32:])), InstanceID: binary.LittleEndian.Uint32(b[36:]), Epoch: binary.LittleEndian.Uint64(b[16:]), Sequence: binary.LittleEndian.Uint64(b[24:]), WorldRevision: binary.LittleEndian.Uint64(b[40:]), PreviousRevision: binary.LittleEndian.Uint64(b[48:]), Baseline: f&1 != 0, OwnerDead: f&2 != 0, RowCount: binary.LittleEndian.Uint32(b[136:])}
	copy(a.SnapshotSHA256[:], b[56:88])
	var err error
	a.Owner, err = worldThreatGetLife(b[88:136])
	if err != nil {
		return WorldThreatAck{}, err
	}
	if err = a.Validate(); err != nil {
		return WorldThreatAck{}, err
	}
	return a, nil
}
