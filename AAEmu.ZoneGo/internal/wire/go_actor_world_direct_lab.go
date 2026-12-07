package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// These NEW private laboratory opcodes require an explicitly negotiated
// WorldDirectV2 session. A body codec cannot authorize a connection or life.
const (
	WorldDirectCommandOpcode uint16 = 0x7f03
	WorldDirectResultOpcode  uint16 = 0x7f04
	WorldDirectCommandBytes         = 200
	WorldDirectResultBytes          = 288
)

var ErrWorldDirectWireLab = errors.New("invalid private World Direct wire laboratory body")
var worldDirectCommandMagic = [8]byte{'A', 'A', '1', '0', 'D', 'T', 'C', '1'}
var worldDirectResultMagic = [8]byte{'A', 'A', '1', '0', 'D', 'T', 'R', '1'}

type WorldDirectLife struct {
	Token, ContextRevision uint64
	ID                     uint32
	Kind                   GoActorKind
	SnapshotSHA256         [32]byte
	Stats                  GoActorStatContext
}

type WorldDirectCommand struct {
	ZoneID                                 int32
	InstanceID                             uint32
	Epoch, Sequence, ExpectedTableRevision uint64
	Amount                                 int32
	Owner, Counterpart                     WorldDirectLife
}

type WorldDirectArithmetic struct {
	SourceProductBits, IncomingProductBits uint32
	SourceTruncated, Delta                 int32
}

type WorldDirectResult struct {
	ZoneID                                                int32
	InstanceID                                            uint32
	Epoch, Sequence, PreviousTableRevision, TableRevision uint64
	Amount                                                int32
	Owner, Counterpart                                    WorldDirectLife
	RequestSHA256                                         [32]byte
	Before, After                                         [3]int32 // Direct, Damage, Heal; latter two MUST remain zero.
	BeforeTotal, AfterTotal                               int32
	Arithmetic                                            WorldDirectArithmetic
	Created                                               bool
}

func worldDirectWireBad(reason string) error {
	return fmt.Errorf("%w: %w: %s", ErrBody, ErrWorldDirectWireLab, reason)
}
func (l WorldDirectLife) Validate() error {
	if !goActorCounter(l.Token) || l.ContextRevision < 2 || !goActorCounter(l.ContextRevision) || l.ID == 0 || l.ID > 0xffffff || (l.Kind != GoActorCharacter && l.Kind != GoActorNPC) {
		return worldDirectWireBad("life identity or UPDATE revision")
	}
	if err := l.Stats.Validate(); err != nil {
		return worldDirectWireBad("World getter/factor words")
	}
	return nil
}
func worldDirectWireScope(zone int32, epoch, sequence uint64, owner, counterpart WorldDirectLife) error {
	if zone <= 0 || !goActorCounter(epoch) || !goActorCounter(sequence) {
		return worldDirectWireBad("assignment or sequence")
	}
	if err := owner.Validate(); err != nil {
		return err
	}
	if err := counterpart.Validate(); err != nil {
		return err
	}
	if owner.Kind != GoActorNPC {
		return worldDirectWireBad("owner must be NPC")
	}
	// The actor core has one shared ObjID namespace. A self-row has ONE exact
	// life/context; an ID cannot name two different tokens, kinds or contexts.
	if owner.ID == counterpart.ID && owner != counterpart {
		return worldDirectWireBad("inconsistent self life")
	}
	return nil
}
func (c WorldDirectCommand) Validate() error {
	if err := worldDirectWireScope(c.ZoneID, c.Epoch, c.Sequence, c.Owner, c.Counterpart); err != nil {
		return err
	}
	if c.ExpectedTableRevision >= GoActorMaxCounter {
		return worldDirectWireBad("table revision exhausted")
	}
	return nil
}
func worldDirectWireProduct(bits uint32, truncated int32) bool {
	v := math.Float32frombits(bits)
	// Binary32 values at these endpoints are integral. Do NOT compare against
	// float32(INT_MAX), which rounds to the excluded +2^31 endpoint.
	return goActorFinite(bits) && float64(v) >= -2147483648 && float64(v) < 2147483648 && int32(v) == truncated
}
func (v WorldDirectResult) Validate() error {
	if err := worldDirectWireScope(v.ZoneID, v.Epoch, v.Sequence, v.Owner, v.Counterpart); err != nil {
		return err
	}
	if v.PreviousTableRevision >= GoActorMaxCounter || v.TableRevision != v.PreviousTableRevision+1 {
		return worldDirectWireBad("result revision")
	}
	if v.Before[1] != 0 || v.Before[2] != 0 || v.After[1] != 0 || v.After[2] != 0 || v.BeforeTotal != v.Before[0] || v.AfterTotal != v.After[0] {
		return worldDirectWireBad("Direct-only components or total")
	}
	if v.Created && v.Before != [3]int32{} {
		return worldDirectWireBad("created row has before components")
	}
	if int32(uint32(v.Before[0])+uint32(v.Arithmetic.Delta)) != v.After[0] {
		return worldDirectWireBad("wrapped Direct delta")
	}
	if !worldDirectWireProduct(v.Arithmetic.SourceProductBits, v.Arithmetic.SourceTruncated) || !worldDirectWireProduct(v.Arithmetic.IncomingProductBits, v.Arithmetic.Delta) {
		return worldDirectWireBad("product or truncation")
	}
	// This verifies the scalar result shape, NOT its relationship to amount and
	// factors. The exclusive coordinator computes those using the World kernel;
	// the receiver correlates the request, current lives and table revision.
	return nil
}
func putWorldDirectLife(b []byte, l WorldDirectLife) {
	binary.LittleEndian.PutUint64(b[0:8], l.Token)
	binary.LittleEndian.PutUint64(b[8:16], l.ContextRevision)
	binary.LittleEndian.PutUint32(b[16:20], l.ID)
	b[20] = byte(l.Kind)
	copy(b[24:56], l.SnapshotSHA256[:])
	words := [4]uint32{l.Stats.AggroGetterBits, l.Stats.IncomingGetterBits, l.Stats.AggroFactorBits, l.Stats.IncomingFactorBits}
	for i, w := range words {
		binary.LittleEndian.PutUint32(b[56+4*i:60+4*i], w)
	}
}
func readWorldDirectLife(b []byte) (WorldDirectLife, error) {
	var l WorldDirectLife
	if b[21] != 0 || b[22] != 0 || b[23] != 0 {
		return l, worldDirectWireBad("life reserved bytes")
	}
	l.Token = binary.LittleEndian.Uint64(b[0:8])
	l.ContextRevision = binary.LittleEndian.Uint64(b[8:16])
	l.ID = binary.LittleEndian.Uint32(b[16:20])
	l.Kind = GoActorKind(b[20])
	copy(l.SnapshotSHA256[:], b[24:56])
	l.Stats = GoActorStatContext{binary.LittleEndian.Uint32(b[56:60]), binary.LittleEndian.Uint32(b[60:64]), binary.LittleEndian.Uint32(b[64:68]), binary.LittleEndian.Uint32(b[68:72])}
	return l, nil
}
func putWorldDirectHeader(b []byte, magic [8]byte) {
	copy(b[:8], magic[:])
	binary.LittleEndian.PutUint16(b[8:10], 1)
	binary.LittleEndian.PutUint16(b[10:12], 1)
	binary.LittleEndian.PutUint32(b[12:16], uint32(len(b)))
}
func worldDirectHeader(b []byte, n int, magic [8]byte) error {
	if len(b) != n {
		return worldDirectWireBad("exact body size")
	}
	var got [8]byte
	copy(got[:], b[:8])
	if got != magic || binary.LittleEndian.Uint16(b[8:10]) != 1 || binary.LittleEndian.Uint16(b[10:12]) != 1 || binary.LittleEndian.Uint32(b[12:16]) != uint32(n) {
		return worldDirectWireBad("magic/schema/operation/body size")
	}
	return nil
}
func EncodeWorldDirectCommand(c WorldDirectCommand) ([WorldDirectCommandBytes]byte, error) {
	var b [WorldDirectCommandBytes]byte
	if err := c.Validate(); err != nil {
		return b, err
	}
	putWorldDirectHeader(b[:], worldDirectCommandMagic)
	binary.LittleEndian.PutUint64(b[16:24], c.Epoch)
	binary.LittleEndian.PutUint64(b[24:32], c.Sequence)
	binary.LittleEndian.PutUint64(b[32:40], c.ExpectedTableRevision)
	binary.LittleEndian.PutUint32(b[40:44], uint32(c.ZoneID))
	binary.LittleEndian.PutUint32(b[44:48], c.InstanceID)
	binary.LittleEndian.PutUint32(b[48:52], uint32(c.Amount))
	putWorldDirectLife(b[56:128], c.Owner)
	putWorldDirectLife(b[128:200], c.Counterpart)
	return b, nil
}
func DecodeWorldDirectCommand(b []byte) (WorldDirectCommand, error) {
	var c WorldDirectCommand
	if err := worldDirectHeader(b, WorldDirectCommandBytes, worldDirectCommandMagic); err != nil {
		return c, err
	}
	if binary.LittleEndian.Uint32(b[52:56]) != 0 {
		return c, worldDirectWireBad("command reserved")
	}
	c.Epoch = binary.LittleEndian.Uint64(b[16:24])
	c.Sequence = binary.LittleEndian.Uint64(b[24:32])
	c.ExpectedTableRevision = binary.LittleEndian.Uint64(b[32:40])
	c.ZoneID = int32(binary.LittleEndian.Uint32(b[40:44]))
	c.InstanceID = binary.LittleEndian.Uint32(b[44:48])
	c.Amount = int32(binary.LittleEndian.Uint32(b[48:52]))
	var err error
	if c.Owner, err = readWorldDirectLife(b[56:128]); err != nil {
		return WorldDirectCommand{}, err
	}
	if c.Counterpart, err = readWorldDirectLife(b[128:200]); err != nil {
		return WorldDirectCommand{}, err
	}
	if err = c.Validate(); err != nil {
		return WorldDirectCommand{}, err
	}
	return c, nil
}
func EncodeWorldDirectResult(v WorldDirectResult) ([WorldDirectResultBytes]byte, error) {
	var b [WorldDirectResultBytes]byte
	if err := v.Validate(); err != nil {
		return b, err
	}
	putWorldDirectHeader(b[:], worldDirectResultMagic)
	binary.LittleEndian.PutUint64(b[16:24], v.Epoch)
	binary.LittleEndian.PutUint64(b[24:32], v.Sequence)
	binary.LittleEndian.PutUint64(b[32:40], v.PreviousTableRevision)
	binary.LittleEndian.PutUint64(b[40:48], v.TableRevision)
	binary.LittleEndian.PutUint32(b[48:52], uint32(v.ZoneID))
	binary.LittleEndian.PutUint32(b[52:56], v.InstanceID)
	copy(b[56:88], v.RequestSHA256[:])
	putWorldDirectLife(b[88:160], v.Owner)
	putWorldDirectLife(b[160:232], v.Counterpart)
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(b[232+4*i:236+4*i], uint32(v.Before[i]))
		binary.LittleEndian.PutUint32(b[248+4*i:252+4*i], uint32(v.After[i]))
	}
	binary.LittleEndian.PutUint32(b[244:248], uint32(v.BeforeTotal))
	binary.LittleEndian.PutUint32(b[260:264], uint32(v.AfterTotal))
	binary.LittleEndian.PutUint32(b[264:268], v.Arithmetic.SourceProductBits)
	binary.LittleEndian.PutUint32(b[268:272], v.Arithmetic.IncomingProductBits)
	binary.LittleEndian.PutUint32(b[272:276], uint32(v.Arithmetic.SourceTruncated))
	binary.LittleEndian.PutUint32(b[276:280], uint32(v.Arithmetic.Delta))
	if v.Created {
		binary.LittleEndian.PutUint32(b[280:284], 1)
	}
	binary.LittleEndian.PutUint32(b[284:288], uint32(v.Amount))
	return b, nil
}
func DecodeWorldDirectResult(b []byte) (WorldDirectResult, error) {
	var v WorldDirectResult
	if err := worldDirectHeader(b, WorldDirectResultBytes, worldDirectResultMagic); err != nil {
		return v, err
	}
	flags := binary.LittleEndian.Uint32(b[280:284])
	if flags > 1 {
		return v, worldDirectWireBad("result flags")
	}
	v.Epoch = binary.LittleEndian.Uint64(b[16:24])
	v.Sequence = binary.LittleEndian.Uint64(b[24:32])
	v.PreviousTableRevision = binary.LittleEndian.Uint64(b[32:40])
	v.TableRevision = binary.LittleEndian.Uint64(b[40:48])
	v.ZoneID = int32(binary.LittleEndian.Uint32(b[48:52]))
	v.InstanceID = binary.LittleEndian.Uint32(b[52:56])
	copy(v.RequestSHA256[:], b[56:88])
	var err error
	if v.Owner, err = readWorldDirectLife(b[88:160]); err != nil {
		return WorldDirectResult{}, err
	}
	if v.Counterpart, err = readWorldDirectLife(b[160:232]); err != nil {
		return WorldDirectResult{}, err
	}
	for i := 0; i < 3; i++ {
		v.Before[i] = int32(binary.LittleEndian.Uint32(b[232+4*i : 236+4*i]))
		v.After[i] = int32(binary.LittleEndian.Uint32(b[248+4*i : 252+4*i]))
	}
	v.BeforeTotal = int32(binary.LittleEndian.Uint32(b[244:248]))
	v.AfterTotal = int32(binary.LittleEndian.Uint32(b[260:264]))
	v.Arithmetic = WorldDirectArithmetic{binary.LittleEndian.Uint32(b[264:268]), binary.LittleEndian.Uint32(b[268:272]), int32(binary.LittleEndian.Uint32(b[272:276])), int32(binary.LittleEndian.Uint32(b[276:280]))}
	v.Created = flags == 1
	v.Amount = int32(binary.LittleEndian.Uint32(b[284:288]))
	if err = v.Validate(); err != nil {
		return WorldDirectResult{}, err
	}
	return v, nil
}
