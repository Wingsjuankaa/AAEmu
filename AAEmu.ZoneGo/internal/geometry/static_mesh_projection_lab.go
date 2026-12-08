package geometry

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

// This is a deliberately bounded refinement of one archived part, not a native
// capsule, surface/material filter, dynamic collider or general mesh importer.
type StaticMeshProjectionSpecLab struct {
	SceneSHA256, CGFSHA256, BlobSHA256, FrameSourceSHA256 string
	Binding                                               [5]uint32 // record row, physical ID, Node ID, Mesh ID, slot
	Vertices, Triangles                                   int
}

type staticProjectionPointLab struct{ x, y int32 }

// StaticMeshProjectionLab owns only detached XY vertices, mapped face indices
// and raw material bytes. No CGF/blob, witness JSON, actor or mutable cache is
// retained. Compile once and share the same instance across owners/actors.
type StaticMeshProjectionLab struct {
	scene     [32]byte
	binding   [5]uint32
	vertices  [4][]staticProjectionPointLab
	triangles [][3]uint32
	materials []byte
	min, max  staticProjectionPointLab
}

type staticProjectionWitnessLab struct {
	Schema   string `json:"schema"`
	BlobSHA  string `json:"blob_SHA256"`
	Geometry struct {
		Kind, Vertices, Triangles, Flags int
	} `json:"source_geometry"`
	Transform struct {
		Record struct {
			Row uint32 `json:"record_row"`
		} `json:"record"`
		Nodes []struct {
			ID     int32    `json:"id"`
			Mesh   int32    `json:"mesh_id"`
			Parent int32    `json:"parent_id"`
			Matrix []uint32 `json:"matrix34_bits"`
		} `json:"nodes"`
	} `json:"transform_source"`
	Families []struct {
		Policy string `json:"policy"`
		CPU    string `json:"CPU_normalization"`
		Frame  struct {
			Position [][]uint32 `json:"position"`
			Basis    [][]uint32 `json:"basis"`
			Scale    []uint32   `json:"scale"`
		} `json:"frame_intervals_bits"`
	} `json:"families"`
}

func staticProjectionBad(reason string) error {
	return fmt.Errorf("invalid static mesh projection: %s", reason)
}

func staticProjectionDigest(s string) ([32]byte, error) {
	var out [32]byte
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != len(out) {
		return out, staticProjectionBad("SHA256 width/encoding")
	}
	copy(out[:], b)
	return out, nil
}

// LoadStaticMeshProjectionLab reads and verifies the actual source CGF and
// frame-witness bytes. It does not trust a supplied hash next to unchecked data,
// nor use any distance/admission boolean stored in the witness. The already
// reviewed four RNE pose families must ALL have collapsed finite intervals.
func LoadStaticMeshProjectionLab(cgfPath, frameWitnessPath string, spec StaticMeshProjectionSpecLab) (*StaticMeshProjectionLab, error) {
	if spec.Binding != [5]uint32{197, 33, 35, 34, 0} || spec.Vertices < 3 || spec.Vertices > 4096 || spec.Triangles < 1 || spec.Triangles > 8192 {
		return nil, staticProjectionBad("unsupported binding/count budget")
	}
	scene, err := staticProjectionDigest(spec.SceneSHA256)
	if err != nil {
		return nil, err
	}
	if _, err = staticProjectionDigest(spec.BlobSHA256); err != nil {
		return nil, err
	}
	cgf, err := LoadCGF(cgfPath, spec.CGFSHA256)
	if err != nil {
		return nil, err
	}
	body, err := asset.Read(frameWitnessPath, spec.FrameSourceSHA256, 256<<10)
	if err != nil {
		return nil, err
	}
	var w staticProjectionWitnessLab
	if err = json.Unmarshal(body, &w); err != nil {
		return nil, err
	}
	if w.Schema != "row197-all-triangle-XY-disc-source-witness-v1" || w.BlobSHA != spec.BlobSHA256 || w.Transform.Record.Row != spec.Binding[0] ||
		w.Geometry.Kind != 1 || w.Geometry.Vertices != spec.Vertices || w.Geometry.Triangles != spec.Triangles || w.Geometry.Flags != 32 || len(w.Families) != 4 {
		return nil, staticProjectionBad("source/witness disagreement")
	}
	// Check the exact Node->Mesh->slot->physical edge against the original CGF,
	// and every ancestor used by the source pose. No name/ordinal join is used.
	if len(w.Transform.Nodes) < 1 || len(w.Transform.Nodes) > 8 {
		return nil, staticProjectionBad("ancestor budget")
	}
	parents := make(map[int32]int32, len(w.Transform.Nodes))
	for _, n := range w.Transform.Nodes {
		if n.ID <= 0 || len(n.Matrix) != 12 {
			return nil, staticProjectionBad("Node metadata")
		}
		if _, exists := parents[n.ID]; exists {
			return nil, staticProjectionBad("duplicate Node")
		}
		ch, e := cgfBindingFind(cgf, n.ID)
		if e != nil {
			return nil, e
		}
		raw, e := cgfBindingChunk(cgf, ch, 0xcccc000b, 0x823)
		if e != nil {
			return nil, e
		}
		if len(raw) < 220 || int32(binary.LittleEndian.Uint32(raw[0x50:])) != n.Mesh || int32(binary.LittleEndian.Uint32(raw[0x54:])) != n.Parent {
			return nil, staticProjectionBad("Node source edge")
		}
		for i, at := range [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c} {
			if binary.LittleEndian.Uint32(raw[at:]) != n.Matrix[i] {
				return nil, staticProjectionBad("Node matrix bits")
			}
		}
		if uint32(n.ID) == spec.Binding[2] && uint32(n.Mesh) != spec.Binding[3] {
			return nil, staticProjectionBad("bound Mesh ID")
		}
		parents[n.ID] = n.Parent
	}
	node := int32(spec.Binding[2])
	for visited := 0; ; visited++ {
		parent, ok := parents[node]
		if !ok || visited >= len(parents) {
			return nil, staticProjectionBad("missing/cyclic ancestor")
		}
		if parent <= 0 {
			// Other original Nodes (for example LOD children) are checked
			// above too, but need not belong to this part's ancestor chain.
			break
		}
		node = parent
	}
	mch, err := cgfBindingFind(cgf, int32(spec.Binding[3]))
	if err != nil {
		return nil, err
	}
	mesh, err := cgfBindingChunk(cgf, mch, 0xcccc0000, 0x800)
	if err != nil {
		return nil, err
	}
	if len(mesh) != 276 || binary.LittleEndian.Uint32(mesh[0x6c+4*spec.Binding[4]:]) != spec.Binding[1] {
		return nil, staticProjectionBad("physical slot edge")
	}
	pch, err := cgfBindingFind(cgf, int32(spec.Binding[1]))
	if err != nil {
		return nil, err
	}
	physical, err := cgfBindingChunk(cgf, pch, 0xcccc0018, 0x800)
	if err != nil {
		return nil, err
	}
	if len(physical) < 40 {
		return nil, staticProjectionBad("physical header")
	}
	size := int32(binary.LittleEndian.Uint32(physical[16:]))
	if size <= 0 || int64(size) != int64(len(physical)-40) {
		return nil, staticProjectionBad("complete physical stream")
	}
	blob, err := parsePhysicalBlobOwned(physical[40:])
	if err != nil {
		return nil, err
	}
	if blob.InputSHA256() != spec.BlobSHA256 {
		return nil, staticProjectionBad("physical blob SHA")
	}
	header, err := blob.MeshHeader()
	if err != nil || header.VertexCount != uint32(spec.Vertices) || header.TriangleCount != uint32(spec.Triangles) || header.FlagsRaw != 32 || header.ExternalSelectorRaw != 0 {
		return nil, staticProjectionBad("complete mesh profile")
	}
	var frames [4]PhysicalFrameIEEE
	seen := make(map[string]bool, 4)
	for _, family := range w.Families {
		index := -1
		switch family.Policy + "/" + family.CPU {
		case "compiled_simple_identity/scalar":
			index = 0
		case "compiled_simple_identity/packed":
			index = 1
		case "compiled_compound_Node/scalar":
			index = 2
		case "compiled_compound_Node/packed":
			index = 3
		}
		key := family.Policy + "/" + family.CPU
		if index < 0 || seen[key] || len(family.Frame.Position) != 3 || len(family.Frame.Basis) != 9 {
			return nil, staticProjectionBad("four complete frame families")
		}
		seen[key] = true
		read := func(bits []uint32) (float32, error) {
			if len(bits) != 2 || bits[0] != bits[1] {
				return 0, staticProjectionBad("noncollapsed frame interval")
			}
			v := math.Float32frombits(bits[0])
			if !physicalFrameFinite(v) {
				return 0, staticProjectionBad("nonfinite frame")
			}
			return v, nil
		}
		var position [3]float32
		for i := range position {
			position[i], err = read(family.Frame.Position[i])
			if err != nil {
				return nil, err
			}
		}
		frames[index].Position = Vec3{position[0], position[1], position[2]}
		for i := range frames[index].Basis {
			frames[index].Basis[i], err = read(family.Frame.Basis[i])
			if err != nil {
				return nil, err
			}
		}
		frames[index].Scale, err = read(family.Frame.Scale)
		if err != nil || frames[index].Scale <= 0 {
			return nil, staticProjectionBad("frame scale")
		}
	}
	return compileStaticMeshProjectionLab(blob, frames, scene, spec.Binding)
}

func staticProjectionGridLab(v float32) (int32, bool) {
	x := float64(v) * 1024
	// An explicit lab numerical domain, not a new native coordinate limit.
	if !sceneFinite(x) || math.Abs(x) > 1<<30 || math.Trunc(x) != x {
		return 0, false
	}
	return int32(x), true
}

func compileStaticMeshProjectionLab(blob *PhysicalBlob, frames [4]PhysicalFrameIEEE, scene [32]byte, binding [5]uint32) (*StaticMeshProjectionLab, error) {
	if blob == nil {
		return nil, staticProjectionBad("missing mesh")
	}
	h, err := blob.MeshHeader()
	if err != nil || h.VertexCount < 3 || h.VertexCount > 4096 || h.TriangleCount < 1 || h.TriangleCount > 8192 {
		return nil, staticProjectionBad("mesh budget")
	}
	p := &StaticMeshProjectionLab{scene: scene, binding: binding, triangles: make([][3]uint32, h.TriangleCount)}
	if blob.HasMaterials() {
		p.materials = make([]byte, h.TriangleCount)
	}
	for face := range p.triangles {
		p.triangles[face], err = blob.Triangle(face) // applies the archived map exactly ONCE
		if err != nil {
			return nil, err
		}
		if p.materials != nil {
			p.materials[face], _, err = blob.Material(face)
			if err != nil {
				return nil, err
			}
		}
	}
	first := true
	for f, frame := range frames {
		if !physicalFrameValid(frame) || frame.Scale <= 0 {
			return nil, staticProjectionBad("invalid frame")
		}
		p.vertices[f] = make([]staticProjectionPointLab, h.VertexCount)
		for i := range p.vertices[f] {
			local, e := blob.Vertex(i)
			if e != nil {
				return nil, e
			}
			world, e := PhysicalFrameContactToWorldIEEELab(frame, PhysicalContactIEEE{Point: local})
			if e != nil {
				return nil, e
			}
			x, okX := staticProjectionGridLab(world.Point.X)
			y, okY := staticProjectionGridLab(world.Point.Y)
			if !okX || !okY {
				return nil, staticProjectionBad("WORLD XY grid domain")
			}
			v := staticProjectionPointLab{x, y}
			p.vertices[f][i] = v
			if first {
				p.min, p.max, first = v, v, false
			}
			if x < p.min.x {
				p.min.x = x
			}
			if y < p.min.y {
				p.min.y = y
			}
			if x > p.max.x {
				p.max.x = x
			}
			if y > p.max.y {
				p.max.y = y
			}
		}
		// Establish the integer-product bound BEFORE any orientation product.
		if int64(p.max.x)-int64(p.min.x) > 1<<21 || int64(p.max.y)-int64(p.min.y) > 1<<21 {
			return nil, staticProjectionBad("mesh diameter domain")
		}
		for _, face := range p.triangles {
			if staticProjectionOrientLab(p.vertices[f][face[0]], p.vertices[f][face[1]], p.vertices[f][face[2]]) == 0 {
				return nil, staticProjectionBad("degenerate XY triangle")
			}
		}
	}
	if int64(p.max.x)-int64(p.min.x) > 1<<21 || int64(p.max.y)-int64(p.min.y) > 1<<21 {
		return nil, staticProjectionBad("mesh diameter domain")
	}
	return p, nil
}

func staticProjectionOrientLab(a, b, c staticProjectionPointLab) int64 {
	return (int64(b.x)-int64(a.x))*(int64(c.y)-int64(a.y)) - (int64(b.y)-int64(a.y))*(int64(c.x)-int64(a.x))
}

func staticProjectionBetweenLab(a, b, p staticProjectionPointLab) bool {
	return int64(p.x) >= min(int64(a.x), int64(b.x)) && int64(p.x) <= max(int64(a.x), int64(b.x)) && int64(p.y) >= min(int64(a.y), int64(b.y)) && int64(p.y) <= max(int64(a.y), int64(b.y))
}

func staticProjectionEdgesMeetLab(a, b, c, d staticProjectionPointLab) bool {
	u, v, w, x := staticProjectionOrientLab(a, b, c), staticProjectionOrientLab(a, b, d), staticProjectionOrientLab(c, d, a), staticProjectionOrientLab(c, d, b)
	opposite := func(a, b int64) bool { return (a < 0 && b > 0) || (a > 0 && b < 0) }
	return opposite(u, v) && opposite(w, x) || u == 0 && staticProjectionBetweenLab(a, b, c) || v == 0 && staticProjectionBetweenLab(a, b, d) || w == 0 && staticProjectionBetweenLab(c, d, a) || x == 0 && staticProjectionBetweenLab(c, d, b)
}

// Every difference is <=2^21 grid units. Dot, cross and norm are exact int64
// integers with magnitude <=2^43, hence their float64 conversions are exact.
// Only cross^2 and the division can round: round DOWN after EACH operation.
// Dividing by 2^20 converts grid-distance squared to metres squared exactly.
// No sqrt, cancellation-prone projected point, FMA or guessed epsilon is used.
func staticProjectionPointDistanceLowerLab(p, a, b staticProjectionPointLab) float64 {
	dx, dy, vx, vy := int64(b.x)-int64(a.x), int64(b.y)-int64(a.y), int64(p.x)-int64(a.x), int64(p.y)-int64(a.y)
	norm, dot := dx*dx+dy*dy, vx*dx+vy*dy
	if norm == 0 || dot <= 0 {
		return float64(vx*vx+vy*vy) / (1 << 20)
	}
	if dot >= norm {
		x, y := int64(p.x)-int64(b.x), int64(p.y)-int64(b.y)
		return float64(x*x+y*y) / (1 << 20)
	}
	cross := vx*dy - vy*dx
	if cross == 0 {
		return 0
	}
	x := float64(cross)
	squareLower := math.Nextafter(x*x, math.Inf(-1))
	return math.Nextafter(squareLower/float64(norm), math.Inf(-1)) / (1 << 20)
}

func staticProjectionTriangleDistanceLowerLab(from, to, a, b, c staticProjectionPointLab) float64 {
	inside := func(p staticProjectionPointLab) bool {
		x, y, z := staticProjectionOrientLab(a, b, p), staticProjectionOrientLab(b, c, p), staticProjectionOrientLab(c, a, p)
		return x >= 0 && y >= 0 && z >= 0 || x <= 0 && y <= 0 && z <= 0
	}
	if inside(from) || inside(to) {
		return 0
	}
	minimum := math.Inf(1)
	for _, edge := range [3][2]staticProjectionPointLab{{a, b}, {b, c}, {c, a}} {
		if staticProjectionEdgesMeetLab(from, to, edge[0], edge[1]) {
			return 0
		}
		minimum = math.Min(minimum, staticProjectionPointDistanceLowerLab(from, edge[0], edge[1]))
		minimum = math.Min(minimum, staticProjectionPointDistanceLowerLab(to, edge[0], edge[1]))
		minimum = math.Min(minimum, staticProjectionPointDistanceLowerLab(edge[0], from, to))
	}
	return minimum
}

func (p *StaticMeshProjectionLab) separateSegment(from, to Vec2, inflationUpper float64) StaticSeparationLab {
	if p == nil || !sceneFinite(inflationUpper) || inflationUpper < 0 {
		return StaticSeparationUnknownLab
	}
	fx, ok1 := staticProjectionGridLab(from.X)
	fy, ok2 := staticProjectionGridLab(from.Y)
	tx, ok3 := staticProjectionGridLab(to.X)
	ty, ok4 := staticProjectionGridLab(to.Y)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return StaticSeparationUnknownLab
	}
	loX, hiX := min(int64(p.min.x), int64(fx), int64(tx)), max(int64(p.max.x), int64(fx), int64(tx))
	loY, hiY := min(int64(p.min.y), int64(fy), int64(ty)), max(int64(p.max.y), int64(fy), int64(ty))
	if hiX-loX > 1<<21 || hiY-loY > 1<<21 {
		return StaticSeparationUnknownLab
	}
	// inflationUpper already encloses the rounded addition radius+margin.
	// Its product may round down, so round the squared threshold UP as well.
	radiusSquaredUpper := math.Nextafter(inflationUpper*inflationUpper, math.Inf(1))
	a, b := staticProjectionPointLab{fx, fy}, staticProjectionPointLab{tx, ty}
	for _, vertices := range p.vertices {
		for _, face := range p.triangles {
			if staticProjectionTriangleDistanceLowerLab(a, b, vertices[face[0]], vertices[face[1]], vertices[face[2]]) <= radiusSquaredUpper {
				return StaticEnclosureOverlapLab
			}
		}
	}
	return StaticEnclosuresSeparatedLab
}
