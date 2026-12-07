package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// These are NEW Go-private protocol IDs, not reconstructed native WZ/ZW IDs.
// They require the separate opt-in frontend/Hello and cannot enable ZoneLoaded.
const (
	GoActorHelloOpcode                uint16 = 0x7f00
	GoActorContextOpcode              uint16 = 0x7f01
	GoActorReceiptOpcode              uint16 = 0x7f02
	GoActorFeaturesV1                 uint32 = 0xf
	GoActorWorldDirectFeaturesV2      uint32 = 0x1f
	GoActorWorldThreatFactsFeaturesV3 uint32 = 0x2f
	GoActorWorldStateFeaturesV4       uint32 = 0x6f
	GoActorWorldActionsFeaturesV5     uint32 = 0xef
	GoActorWorldSceneFeaturesV6       uint32 = 0x1ef
	GoActorHelloBytes                        = 32
	GoActorContextBytes                      = 96
	GoActorReceiptBytes                      = 80
	GoActorMaxCounter                 uint64 = 1<<63 - 1
)

var ErrGoActorProtocol = errors.New("invalid Go-private actor protocol v1")
var goHelloMagic = [8]byte{'A', 'A', '1', '0', 'G', 'O', 'H', '1'}
var goHelloWorldDirectMagic = [8]byte{'A', 'A', '1', '0', 'G', 'O', 'H', '2'}
var goHelloWorldThreatFactsMagic = [8]byte{'A', 'A', '1', '0', 'G', 'O', 'H', '3'}
var goHelloWorldStateMagic = [8]byte{'A', 'A', '1', '0', 'G', 'O', 'H', '4'}
var goHelloWorldActionsMagic = [8]byte{'A', 'A', '1', '0', 'G', 'O', 'H', '5'}
var goHelloWorldSceneMagic = [8]byte{'A', 'A', '1', '0', 'G', 'O', 'H', '6'}
var goContextMagic = [8]byte{'A', 'A', '1', '0', 'A', 'G', 'C', '1'}
var goReceiptMagic = [8]byte{'A', 'A', '1', '0', 'A', 'G', 'R', '1'}

type GoActorKind uint8

const (
	GoActorCharacter GoActorKind = iota
	GoActorNPC
)

type GoActorOperation uint16

const (
	GoActorBegin  GoActorOperation = 1
	GoActorUpdate GoActorOperation = 2
	GoActorRetire GoActorOperation = 4
)

type GoActorReceiptStatus uint8

const (
	GoActorAccepted GoActorReceiptStatus = 1
	GoActorRejected GoActorReceiptStatus = 2
)

type GoActorProfile uint8

const (
	GoActorProfileV1 GoActorProfile = iota
	GoActorProfileWorldDirectV2
	GoActorProfileWorldThreatFactsV3
	GoActorProfileWorldStateV4
	GoActorProfileWorldActionsV5
	GoActorProfileWorldSceneV6
)

func (p GoActorProfile) SupportsWorldState() bool {
	return p == GoActorProfileWorldStateV4 || p == GoActorProfileWorldActionsV5 || p == GoActorProfileWorldSceneV6
}
func (p GoActorProfile) SupportsWorldFacts() bool {
	return p == GoActorProfileWorldThreatFactsV3 || p.SupportsWorldState()
}
func (p GoActorProfile) SupportsWorldActions() bool {
	return p == GoActorProfileWorldActionsV5 || p == GoActorProfileWorldSceneV6
}

type GoActorHello struct {
	Profile              GoActorProfile // Zero preserves the exact ActorV1 wire representation.
	Kind                 uint16         // Hello1 has epoch0; Ack2 has a World-generated nonzero epoch.
	ZoneID               int32
	InstanceID, Features uint32
	Epoch                uint64
}

// Float words are the managed World percentage getters and their separately
// rounded f32 /100 factors. They are not native signed32 bonus/stat values.
type GoActorStatContext struct{ AggroGetterBits, IncomingGetterBits, AggroFactorBits, IncomingFactorBits uint32 }

type GoActorContext struct {
	Operation              GoActorOperation
	Epoch, Token, Revision uint64
	ID                     uint32
	Kind                   GoActorKind
	SnapshotSHA256         [32]byte
	Stats                  GoActorStatContext
}

type GoActorReceipt struct {
	Operation              GoActorOperation
	Epoch, Token, Revision uint64
	ID                     uint32
	Kind                   GoActorKind
	Status                 GoActorReceiptStatus
	SnapshotSHA256         [32]byte
}

func goActorBad(reason string) error {
	return fmt.Errorf("%w: %w: %s", ErrBody, ErrGoActorProtocol, reason)
}
func goActorCounter(v uint64) bool { return v > 0 && v <= GoActorMaxCounter }
func goActorIdentity(epoch, token, revision uint64, id uint32, kind GoActorKind) bool {
	return goActorCounter(epoch) && goActorCounter(token) && goActorCounter(revision) && id > 0 && id <= 0xffffff && (kind == GoActorCharacter || kind == GoActorNPC)
}
func goActorOperation(op GoActorOperation) bool {
	return op == GoActorBegin || op == GoActorUpdate || op == GoActorRetire
}
func goActorFinite(bits uint32) bool { return bits&0x7f800000 != 0x7f800000 }

func (h GoActorHello) Validate() error {
	featuresOK := h.Profile == GoActorProfileV1 && h.Features == GoActorFeaturesV1 ||
		h.Profile == GoActorProfileWorldDirectV2 && h.Features == GoActorWorldDirectFeaturesV2 ||
		h.Profile == GoActorProfileWorldThreatFactsV3 && h.Features == GoActorWorldThreatFactsFeaturesV3 ||
		h.Profile == GoActorProfileWorldStateV4 && h.Features == GoActorWorldStateFeaturesV4 && h.InstanceID != math.MaxUint32 ||
		h.Profile == GoActorProfileWorldActionsV5 && h.Features == GoActorWorldActionsFeaturesV5 && h.InstanceID != math.MaxUint32 ||
		h.Profile == GoActorProfileWorldSceneV6 && h.Features == GoActorWorldSceneFeaturesV6 && h.InstanceID != math.MaxUint32
	if h.ZoneID <= 0 || !featuresOK || !((h.Kind == 1 && h.Epoch == 0) || (h.Kind == 2 && goActorCounter(h.Epoch))) {
		return goActorBad("Hello kind/assignment/features/epoch")
	}
	return nil
}
func (s GoActorStatContext) Validate() error {
	if !goActorFinite(s.AggroGetterBits) || !goActorFinite(s.IncomingGetterBits) || !goActorFinite(s.AggroFactorBits) || !goActorFinite(s.IncomingFactorBits) {
		return goActorBad("non-finite World getter/factor")
	}
	if math.Float32bits(float32(math.Float32frombits(s.AggroGetterBits)/float32(100))) != s.AggroFactorBits || math.Float32bits(float32(math.Float32frombits(s.IncomingGetterBits)/float32(100))) != s.IncomingFactorBits {
		return goActorBad("World getter/100f factor relation")
	}
	return nil
}
func (c GoActorContext) Validate() error {
	if !goActorOperation(c.Operation) || !goActorIdentity(c.Epoch, c.Token, c.Revision, c.ID, c.Kind) {
		return goActorBad("context identity/operation/counter")
	}
	if c.Operation == GoActorBegin && c.Revision != 1 {
		return goActorBad("BEGIN revision1")
	}
	if c.Operation != GoActorBegin && c.Revision < 2 {
		return goActorBad("UPDATE/RETIRE revision at least2")
	}
	if c.Operation != GoActorRetire && c.Revision == GoActorMaxCounter {
		return goActorBad("reserve last revision for retirement")
	}
	if c.Operation == GoActorRetire {
		if c.Stats != (GoActorStatContext{}) {
			return goActorBad("RETIRE stat words must be positive zero")
		}
		return nil
	}
	return c.Stats.Validate()
}
func (r GoActorReceipt) Validate() error {
	if !goActorOperation(r.Operation) || !goActorIdentity(r.Epoch, r.Token, r.Revision, r.ID, r.Kind) || (r.Status != GoActorAccepted && r.Status != GoActorRejected) {
		return goActorBad("receipt operation/identity/status")
	}
	if r.Operation == GoActorBegin && r.Revision != 1 {
		return goActorBad("receipt BEGIN revision1")
	}
	if r.Operation != GoActorBegin && r.Revision < 2 {
		return goActorBad("receipt UPDATE/RETIRE revision at least2")
	}
	if r.Operation != GoActorRetire && r.Revision == GoActorMaxCounter {
		return goActorBad("receipt reserves retirement revision")
	}
	return nil
}

func EncodeGoActorHello(h GoActorHello) ([GoActorHelloBytes]byte, error) {
	var b [GoActorHelloBytes]byte
	if e := h.Validate(); e != nil {
		return b, e
	}
	copy(b[:8], goHelloMagic[:])
	binary.LittleEndian.PutUint16(b[8:], 1)
	if h.Profile == GoActorProfileWorldDirectV2 {
		copy(b[:8], goHelloWorldDirectMagic[:])
		binary.LittleEndian.PutUint16(b[8:], 2)
	}
	if h.Profile == GoActorProfileWorldThreatFactsV3 {
		copy(b[:8], goHelloWorldThreatFactsMagic[:])
		binary.LittleEndian.PutUint16(b[8:], 3)
	}
	if h.Profile == GoActorProfileWorldStateV4 {
		copy(b[:8], goHelloWorldStateMagic[:])
		binary.LittleEndian.PutUint16(b[8:], 4)
	}
	if h.Profile == GoActorProfileWorldActionsV5 {
		copy(b[:8], goHelloWorldActionsMagic[:])
		binary.LittleEndian.PutUint16(b[8:], 5)
	}
	if h.Profile == GoActorProfileWorldSceneV6 {
		copy(b[:8], goHelloWorldSceneMagic[:])
		binary.LittleEndian.PutUint16(b[8:], 6)
	}
	binary.LittleEndian.PutUint16(b[10:], h.Kind)
	binary.LittleEndian.PutUint32(b[12:], uint32(h.ZoneID))
	binary.LittleEndian.PutUint32(b[16:], h.InstanceID)
	binary.LittleEndian.PutUint32(b[20:], h.Features)
	binary.LittleEndian.PutUint64(b[24:], h.Epoch)
	return b, nil
}
func DecodeGoActorHello(b []byte) (GoActorHello, error) {
	if len(b) != GoActorHelloBytes {
		return GoActorHello{}, goActorBad("Hello envelope")
	}
	h := GoActorHello{Kind: binary.LittleEndian.Uint16(b[10:]), ZoneID: int32(binary.LittleEndian.Uint32(b[12:])), InstanceID: binary.LittleEndian.Uint32(b[16:]), Features: binary.LittleEndian.Uint32(b[20:]), Epoch: binary.LittleEndian.Uint64(b[24:])}
	switch {
	case string(b[:8]) == string(goHelloMagic[:]) && binary.LittleEndian.Uint16(b[8:]) == 1:
		h.Profile = GoActorProfileV1
	case string(b[:8]) == string(goHelloWorldDirectMagic[:]) && binary.LittleEndian.Uint16(b[8:]) == 2:
		h.Profile = GoActorProfileWorldDirectV2
	case string(b[:8]) == string(goHelloWorldThreatFactsMagic[:]) && binary.LittleEndian.Uint16(b[8:]) == 3:
		h.Profile = GoActorProfileWorldThreatFactsV3
	case string(b[:8]) == string(goHelloWorldStateMagic[:]) && binary.LittleEndian.Uint16(b[8:]) == 4:
		h.Profile = GoActorProfileWorldStateV4
	case string(b[:8]) == string(goHelloWorldActionsMagic[:]) && binary.LittleEndian.Uint16(b[8:]) == 5:
		h.Profile = GoActorProfileWorldActionsV5
	case string(b[:8]) == string(goHelloWorldSceneMagic[:]) && binary.LittleEndian.Uint16(b[8:]) == 6:
		h.Profile = GoActorProfileWorldSceneV6
	default:
		return GoActorHello{}, goActorBad("Hello magic/version profile")
	}
	if e := h.Validate(); e != nil {
		return GoActorHello{}, e
	}
	return h, nil
}

func goActorPutIdentity(b []byte, op GoActorOperation, epoch, token, revision uint64, id uint32, kind GoActorKind) {
	binary.LittleEndian.PutUint16(b[8:], 1)
	binary.LittleEndian.PutUint16(b[10:], uint16(op))
	binary.LittleEndian.PutUint32(b[12:], uint32(len(b)))
	binary.LittleEndian.PutUint64(b[16:], epoch)
	binary.LittleEndian.PutUint64(b[24:], token)
	binary.LittleEndian.PutUint64(b[32:], revision)
	binary.LittleEndian.PutUint32(b[40:], id)
	b[44] = byte(kind)
}
func EncodeGoActorContext(c GoActorContext) ([GoActorContextBytes]byte, error) {
	var b [GoActorContextBytes]byte
	if e := c.Validate(); e != nil {
		return b, e
	}
	copy(b[:8], goContextMagic[:])
	goActorPutIdentity(b[:], c.Operation, c.Epoch, c.Token, c.Revision, c.ID, c.Kind)
	copy(b[48:80], c.SnapshotSHA256[:])
	for i, v := range [4]uint32{c.Stats.AggroGetterBits, c.Stats.IncomingGetterBits, c.Stats.AggroFactorBits, c.Stats.IncomingFactorBits} {
		binary.LittleEndian.PutUint32(b[80+4*i:], v)
	}
	return b, nil
}
func DecodeGoActorContext(b []byte) (GoActorContext, error) {
	if len(b) != GoActorContextBytes || string(b[:8]) != string(goContextMagic[:]) || binary.LittleEndian.Uint16(b[8:]) != 1 || binary.LittleEndian.Uint32(b[12:]) != GoActorContextBytes || b[45] != 0 || b[46] != 0 || b[47] != 0 {
		return GoActorContext{}, goActorBad("context envelope/reserved")
	}
	c := GoActorContext{Operation: GoActorOperation(binary.LittleEndian.Uint16(b[10:])), Epoch: binary.LittleEndian.Uint64(b[16:]), Token: binary.LittleEndian.Uint64(b[24:]), Revision: binary.LittleEndian.Uint64(b[32:]), ID: binary.LittleEndian.Uint32(b[40:]), Kind: GoActorKind(b[44]), Stats: GoActorStatContext{binary.LittleEndian.Uint32(b[80:]), binary.LittleEndian.Uint32(b[84:]), binary.LittleEndian.Uint32(b[88:]), binary.LittleEndian.Uint32(b[92:])}}
	copy(c.SnapshotSHA256[:], b[48:80])
	if e := c.Validate(); e != nil {
		return GoActorContext{}, e
	}
	return c, nil
}
func EncodeGoActorReceipt(r GoActorReceipt) ([GoActorReceiptBytes]byte, error) {
	var b [GoActorReceiptBytes]byte
	if e := r.Validate(); e != nil {
		return b, e
	}
	copy(b[:8], goReceiptMagic[:])
	goActorPutIdentity(b[:], r.Operation, r.Epoch, r.Token, r.Revision, r.ID, r.Kind)
	b[45] = byte(r.Status)
	copy(b[48:80], r.SnapshotSHA256[:])
	return b, nil
}
func DecodeGoActorReceipt(b []byte) (GoActorReceipt, error) {
	if len(b) != GoActorReceiptBytes || string(b[:8]) != string(goReceiptMagic[:]) || binary.LittleEndian.Uint16(b[8:]) != 1 || binary.LittleEndian.Uint32(b[12:]) != GoActorReceiptBytes || b[46] != 0 || b[47] != 0 {
		return GoActorReceipt{}, goActorBad("receipt envelope/reserved")
	}
	r := GoActorReceipt{Operation: GoActorOperation(binary.LittleEndian.Uint16(b[10:])), Epoch: binary.LittleEndian.Uint64(b[16:]), Token: binary.LittleEndian.Uint64(b[24:]), Revision: binary.LittleEndian.Uint64(b[32:]), ID: binary.LittleEndian.Uint32(b[40:]), Kind: GoActorKind(b[44]), Status: GoActorReceiptStatus(b[45])}
	copy(r.SnapshotSHA256[:], b[48:80])
	if e := r.Validate(); e != nil {
		return GoActorReceipt{}, e
	}
	return r, nil
}
