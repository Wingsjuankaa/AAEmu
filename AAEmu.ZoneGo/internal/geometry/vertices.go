package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

// CanonicalSHA256 re-encodes every accessor field for comparison with C#.
func (v *Vertices) CanonicalSHA256() (string, error) {
	h := sha256.New()
	var header [8]byte
	binary.LittleEndian.PutUint32(header[:], 2)
	binary.LittleEndian.PutUint32(header[4:], uint32(v.count))
	h.Write(header[:])
	for i := 0; i < v.count; i++ {
		p, err := v.Vertex(i)
		if err != nil {
			return "", err
		}
		var b [32]byte
		for j, f := range []float32{p.Pos.X, p.Pos.Y, p.Pos.Z, p.Dir.X, p.Dir.Y, p.Dir.Z, p.ApproxRadius} {
			binary.LittleEndian.PutUint32(b[4*j:], math.Float32bits(f))
		}
		b[28], b[29], b[30], b[31] = p.Flags, p.ApproxHeight, p.Unknown1, p.Unknown2
		h.Write(b[:])
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type Vertex struct {
	Pos, Dir                                Vec3
	ApproxRadius                            float32
	Flags, ApproxHeight, Unknown1, Unknown2 byte
}
type Vertices struct {
	data  []byte
	count int
}

func LoadVertices(path, expectedSHA string) (*Vertices, error) {
	b, err := asset.Read(path, expectedSHA, MaxGeometryBytes)
	if err != nil {
		return nil, err
	}
	return parseVertices(b)
}
func parseVertices(b []byte) (*Vertices, error) {
	if len(b) < 8 || len(b) > MaxGeometryBytes || binary.LittleEndian.Uint32(b) != 2 {
		return nil, ErrGeometry
	}
	count := uint64(binary.LittleEndian.Uint32(b[4:]))
	if 8+count*32 != uint64(len(b)) {
		return nil, ErrGeometry
	}
	v := &Vertices{data: b, count: int(count)}
	for i := 0; i < v.count; i++ {
		p, _ := v.Vertex(i)
		if !finiteVector(p.Pos) || !finiteVector(p.Dir) || !finite(p.ApproxRadius) {
			return nil, ErrGeometry
		}
	}
	return v, nil
}
func (v *Vertices) Count() int { return v.count }
func (v *Vertices) Bytes() int { return len(v.data) }
func (v *Vertices) Vertex(row int) (Vertex, error) {
	if row < 0 || row >= v.count {
		return Vertex{}, ErrGeometry
	}
	b := v.data[8+row*32:]
	return Vertex{vector(b, 0), vector(b, 12), f32(b, 24), b[28], b[29], b[30], b[31]}, nil
}
