package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const (
	PhysicalSphere   PhysicalKind = 4
	PhysicalCylinder PhysicalKind = 5
)

// LoadPhysicalSimpleBlob verifies the complete archived stream before parsing
// the separate kind4/5 raw profile. It does not run native descriptor finalizers,
// materialize a collider or extend the kind0/1 LoadPhysicalBlob profile.
func LoadPhysicalSimpleBlob(path, expectedSHA string) (*PhysicalBlob, error) {
	b, err := asset.Read(path, expectedSHA, MaxPhysicalBlobBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPhysicalBlob, err)
	}
	return parsePhysicalSimpleBlobOwned(b)
}

// parsePhysicalSimpleBlobOwned takes ownership of private immutable bytes. A
// caller may share an immutable parent buffer, but must not retain a mutable
// alias. Capacity is clipped; the parent storage is still retained by the view.
// Exact EOF is a portable observed-profile restriction, not a native EOF check.
func parsePhysicalSimpleBlobOwned(b []byte) (*PhysicalBlob, error) {
	if len(b) < 72 || len(b) > MaxPhysicalBlobBytes {
		return nil, physicalBad("simple stream byte budget or envelope")
	}
	if binary.LittleEndian.Uint32(b) != 1 {
		return nil, physicalUnsupported("simple stream outer marker must be 1")
	}
	kind := PhysicalKind(binary.LittleEndian.Uint32(b[68:72]))
	var shape uint32
	switch kind {
	case PhysicalSphere:
		shape = 16
	case PhysicalCylinder:
		shape = 36
	default:
		return nil, physicalUnsupported("simple raw profile requires kind4 or kind5")
	}
	end := uint32(72) + shape + 68
	if len(b) != int(end) {
		return nil, physicalBad("simple raw profile requires exact shape/tree EOF")
	}
	p := &PhysicalBlob{
		data:     b[:len(b):len(b)],
		inputSHA: sha256.Sum256(b),
		kind:     kind,
		layout: PhysicalBlobLayout{
			Metadata:       PhysicalSpan{4, 64},
			KindWord:       PhysicalSpan{68, 4},
			SingleTreeBox:  PhysicalSpan{72 + shape, 64},
			SingleTreeWord: PhysicalSpan{end - 4, 4},
		},
	}
	return p, nil
}

// ShapeSpan is raw archived shape storage, not Box or mesh ParameterPairs.
// It does not attach semantics to the cylinder's ninth word or check finitude.
func (p *PhysicalBlob) ShapeSpan() (PhysicalSpan, error) {
	if p == nil {
		return PhysicalSpan{}, ErrPhysicalBlob
	}
	var size uint32
	switch p.kind {
	case PhysicalSphere:
		size = 16
	case PhysicalCylinder:
		size = 36
	default:
		return PhysicalSpan{}, ErrPhysicalBlobProfile
	}
	if len(p.data) != int(72+size+68) || binary.LittleEndian.Uint32(p.data[:4]) != 1 {
		return PhysicalSpan{}, ErrPhysicalBlob
	}
	return PhysicalSpan{72, size}, nil
}

func (p *PhysicalBlob) Sphere16Raw() ([16]byte, error) {
	var raw [16]byte
	s, err := p.ShapeSpan()
	if err != nil {
		return raw, err
	}
	if p.kind != PhysicalSphere {
		return raw, ErrPhysicalBlobProfile
	}
	copy(raw[:], p.data[s.Offset:s.Offset+s.Size])
	return raw, nil
}

func (p *PhysicalBlob) Cylinder36Raw() ([36]byte, error) {
	var raw [36]byte
	s, err := p.ShapeSpan()
	if err != nil {
		return raw, err
	}
	if p.kind != PhysicalCylinder {
		return raw, ErrPhysicalBlobProfile
	}
	copy(raw[:], p.data[s.Offset:s.Offset+s.Size])
	return raw, nil
}

// SimpleSingleBoxTree copies the raw64-byte tree box and opaque signed word.
// Neither this tree nor the shape bytes imply a runtime descriptor or a Box
// collider. The existing SingleBoxTree getter keeps its kind0-only contract.
func (p *PhysicalBlob) SimpleSingleBoxTree() ([64]byte, int32, error) {
	var raw [64]byte
	s, err := p.ShapeSpan()
	if err != nil {
		return raw, 0, err
	}
	off := s.Offset + s.Size
	copy(raw[:], p.data[off:off+64])
	return raw, int32(binary.LittleEndian.Uint32(p.data[off+64 : off+68])), nil
}
