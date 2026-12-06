// Package geometry decodes portable template geometry without per-node object
// graphs. The experimental 2D triangle queries do not imply full collision,
// native pathfinding parity or production gameplay readiness.
package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const MaxGeometryBytes = 64 * 1024 * 1024
const nodeStride = 60
const linkStride = 44

var ErrGeometry = errors.New("invalid or unsupported NetMission geometry")

type Vec3 struct{ X, Y, Z float32 }
type Bounds struct{ Min, Max Vec3 }
type Node struct {
	ID                            int32
	Dir, Up, Pos                  Vec3
	Index                         int32
	Obstacles                     [3]int32
	Type, Unknown, Flags0, Flags1 byte
}
type Link struct {
	Source, Target                                                uint32
	Center                                                        Vec3
	MaxPassRadius, Exposure, Length, MaxWaterDepth, MinWaterDepth float32
	StartIndex, EndIndex, PureTriangular, SimplePassability       byte
}
type nodeRef struct {
	id  int32
	row uint32
}
type NetMission struct {
	data                     []byte
	nodes, links, linkOffset int
	index                    []nodeRef
}

func LoadNetMission(path, sha256 string) (*NetMission, error) {
	b, err := asset.Read(path, sha256, MaxGeometryBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrGeometry, err)
	}
	return parseNetMission(b)
}

func f32(b []byte, offset int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(b[offset:]))
}
func vector(b []byte, offset int) Vec3 {
	return Vec3{f32(b, offset), f32(b, offset+4), f32(b, offset+8)}
}
func finite(f float32) bool    { return !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) }
func finiteVector(v Vec3) bool { return finite(v.X) && finite(v.Y) && finite(v.Z) }

func parseNetMission(b []byte) (*NetMission, error) {
	if len(b) < 36 || len(b) > MaxGeometryBytes || binary.LittleEndian.Uint32(b) != 55 {
		return nil, ErrGeometry
	}
	nodes := uint64(binary.LittleEndian.Uint32(b[28:]))
	endNodes := uint64(32) + nodes*nodeStride
	if nodes > 1_000_000 || endNodes+4 > uint64(len(b)) {
		return nil, ErrGeometry
	}
	links := uint64(binary.LittleEndian.Uint32(b[endNodes:]))
	if links > 2_000_000 || endNodes+4+links*linkStride != uint64(len(b)) {
		return nil, ErrGeometry
	}
	g := &NetMission{data: b, nodes: int(nodes), links: int(links), linkOffset: int(endNodes) + 4,
		index: make([]nodeRef, int(nodes))}
	bounds := g.Bounds()
	if !finiteVector(bounds.Min) || !finiteVector(bounds.Max) {
		return nil, ErrGeometry
	}
	for i := 0; i < g.nodes; i++ {
		n, _ := g.Node(i)
		if !finiteVector(n.Dir) || !finiteVector(n.Up) || !finiteVector(n.Pos) {
			return nil, ErrGeometry
		}
		g.index[i] = nodeRef{n.ID, uint32(i)}
	}
	sort.Slice(g.index, func(i, j int) bool { return g.index[i].id < g.index[j].id })
	for i := 1; i < len(g.index); i++ {
		if g.index[i-1].id == g.index[i].id {
			return nil, ErrGeometry
		}
	}
	for i := 0; i < g.links; i++ {
		link, _ := g.Link(i)
		if _, ok := g.FindNode(int32(link.Source)); !ok {
			return nil, ErrGeometry
		}
		if _, ok := g.FindNode(int32(link.Target)); !ok {
			return nil, ErrGeometry
		}
		if !finiteVector(link.Center) || !finite(link.MaxPassRadius) || !finite(link.Exposure) ||
			!finite(link.Length) || !finite(link.MaxWaterDepth) || !finite(link.MinWaterDepth) {
			return nil, ErrGeometry
		}
	}
	return g, nil
}

func (g *NetMission) NodeCount() int { return g.nodes }
func (g *NetMission) LinkCount() int { return g.links }
func (g *NetMission) Bytes() int     { return len(g.data) }
func (g *NetMission) Bounds() Bounds { return Bounds{vector(g.data, 4), vector(g.data, 16)} }

// Node returns a value, preserving raw template-local coordinates. A Zone context
// applies its own origin on access; sharing a template never changes these bytes.
func (g *NetMission) Node(row int) (Node, error) {
	if row < 0 || row >= g.nodes {
		return Node{}, ErrGeometry
	}
	b := g.data[32+row*nodeStride:]
	return Node{int32(binary.LittleEndian.Uint32(b)), vector(b, 4), vector(b, 16), vector(b, 28),
		int32(binary.LittleEndian.Uint32(b[40:])),
		[3]int32{int32(binary.LittleEndian.Uint32(b[44:])), int32(binary.LittleEndian.Uint32(b[48:])), int32(binary.LittleEndian.Uint32(b[52:]))},
		b[56], b[57], b[58], b[59]}, nil
}

func (g *NetMission) FindNode(id int32) (int, bool) {
	i := sort.Search(len(g.index), func(i int) bool { return g.index[i].id >= id })
	if i == len(g.index) || g.index[i].id != id {
		return 0, false
	}
	return int(g.index[i].row), true
}

func (g *NetMission) Link(row int) (Link, error) {
	if row < 0 || row >= g.links {
		return Link{}, ErrGeometry
	}
	b := g.data[g.linkOffset+row*linkStride:]
	return Link{binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]), vector(b, 8),
		f32(b, 20), f32(b, 24), f32(b, 28), f32(b, 32), f32(b, 36), b[40], b[41], b[42], b[43]}, nil
}

// CanonicalSHA256 is a diagnostic projection of the C# reader's complete model:
// nodes sorted by ID, link order preserved, and its ==1 boolean interpretation.
// Raw flags stay available through Link; this does not define gameplay semantics.
func (g *NetMission) CanonicalSHA256() (string, error) {
	h := sha256.New()
	write := func(v any) error { return binary.Write(h, binary.LittleEndian, v) }
	for _, v := range []any{uint32(55), g.Bounds(), uint32(g.nodes)} {
		if err := write(v); err != nil {
			return "", err
		}
	}
	for _, ref := range g.index {
		n, _ := g.Node(int(ref.row))
		if err := write(n); err != nil {
			return "", err
		}
	}
	if err := write(uint32(g.links)); err != nil {
		return "", err
	}
	for i := 0; i < g.links; i++ {
		link, _ := g.Link(i)
		if link.PureTriangular != 1 {
			link.PureTriangular = 0
		}
		if link.SimplePassability != 1 {
			link.SimplePassability = 0
		}
		if err := write(link); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
