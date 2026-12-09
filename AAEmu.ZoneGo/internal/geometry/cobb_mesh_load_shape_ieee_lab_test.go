package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

func TestCOBBMeshLoadOriginalObstacleBoundsControlAndWorldCandidateLab(t *testing.T) {
	path, vectors := os.Getenv("ZONEGO_OBSTACLE_CGF"), os.Getenv("ZONEGO_OBSTACLE_BBOX_VECTORS")
	if path == "" || vectors == "" {
		t.Skip("optional original obstacle/bbox corpus not supplied")
	}
	h, err := LoadCGFPartHierarchyLab(path, "359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8")
	if err != nil {
		t.Fatal(err)
	}
	_, blob, err := h.Part(0)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := asset.Read(vectors, os.Getenv("ZONEGO_OBSTACLE_BBOX_SHA"), 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Schema  string `json:"schema"`
		Box     string `json:"getter_Box64_hex"`
		Scalar  uint32 `json:"scalar10_bits"`
		Control uint32 `json:"generic_control10_bits"`
	}
	if err = json.Unmarshal(raw, &corpus); err != nil || corpus.Schema != "aa10-original-COBB-root-bbox-scalar-v1" {
		t.Fatal("independent source bbox corpus", err)
	}
	shape, err := COBBMeshLoadShapeIEEELab(blob)
	if err != nil || hex.EncodeToString(shape.Box64[:]) != corpus.Box || math.Float32bits(shape.Scalar10) != corpus.Scalar {
		t.Fatal("actual source getter/scalar", shape, err)
	}
	control, err := GenericRayTriangleControlIEEELab(shape.Scalar10, 1)
	if err != nil || math.Float32bits(control) != corpus.Control {
		t.Fatal("actual generic control", control, err)
	}
	//Use the independently verified brush137 source matrix from107. This is an
	//explicit numerical probe through the original obstacle, not an actor query.
	raw, err = asset.Read(os.Getenv("ZONEGO_OBSTACLE_POSE_VECTORS"), os.Getenv("ZONEGO_OBSTACLE_POSE_SHA"), 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	var poseCorpus struct {
		Matrix [12]uint32 `json:"brush137_translated_matrix34_bits"`
	}
	if err = json.Unmarshal(raw, &poseCorpus); err != nil {
		t.Fatal(err)
	}
	var matrix RawBrushMatrix34
	for i, word := range poseCorpus.Matrix {
		matrix[i] = math.Float32frombits(word)
	}
	brush, err := ExtractBrushPoseIEEELab(matrix)
	if err != nil {
		t.Fatal(err)
	}
	part, err := CompoundChildPartPoseIEEELab(h, 0, brush.Scale)
	if err != nil {
		t.Fatal(err)
	}
	composed, err := ComposePhysicalFrameIEEELab(PhysicalPoseIEEE{brush.EntityPose.Position, brush.EntityPose.Quaternion}, part)
	if err != nil {
		t.Fatal(err)
	}
	center := composed.Frame.Position
	query := MeshWorldPrimitiveRayIEEEQuery{Ray: PhysicalRayIEEE{Origin: Vec3{float32(center.X + 40), center.Y, center.Z}, Delta: Vec3{-80, 0, 0}}, Control10: control, TriangleBudget: 1724}
	contacts := 0
	progress, err := ScanMeshWorldPrimitiveRayIEEELab(blob, composed.Frame, query, func(c MeshWorldPrimitiveRayIEEEContact) bool {
		if c.Distance64 < 0 || c.Distance64 > 80 || !c.Candidate.MaterialPresent {
			t.Fatal("invalid original probe candidate", c)
		}
		contacts++
		return true
	})
	if err != nil || !progress.Scan.Complete || contacts == 0 || contacts != progress.ContactsDelivered {
		t.Fatal("source obstacle produced no numerical candidate", contacts, progress, err)
	}
	t.Logf("original brush137 numerical World-space probe: %d candidates, scalar=%08x control=%08x; no installed/current World hit claim", contacts, corpus.Scalar, corpus.Control)
}

func TestCOBBMeshLoadGetterPreservesRawWordsAndFloatBarriersLab(t *testing.T) {
	p := meshRayTestBlob(false, true)
	root := p.data[p.layout.TreeNodes.Offset:]
	for i := 0; i < 12; i++ {
		binary.LittleEndian.PutUint32(root[i*4:], uint32(i)+0x80000000)
	}
	binary.LittleEndian.PutUint32(root, 0x7fc01234) //Getter copies an unconsumed basis payload.
	for i, v := range []float32{math.Float32frombits(0x3f800001), 1, 0} {
		binary.LittleEndian.PutUint32(root[48+i*4:], math.Float32bits(v))
	}
	shape, err := COBBMeshLoadShapeIEEELab(p)
	if err != nil || !bytes.Equal(shape.Box64[:36], root[:36]) || !bytes.Equal(shape.Box64[40:], root[36:60]) || binary.LittleEndian.Uint32(shape.Box64[36:]) != 1 {
		t.Fatal("getter did not copy ROOT and set oriented1", shape, err)
	}
	//Rounded max-like graph produces1, whereas math.Max would retain1+1ulp.
	if math.Float32bits(shape.Scalar10) != 0x3951b717 {
		t.Fatal("native float barriers replaced by maximum", shape.Scalar10)
	}
	shape.Box64[0] ^= 1
	if binary.LittleEndian.Uint32(root) != 0x7fc01234 {
		t.Fatal("getter exposed shared buffer")
	}
}

func TestCOBBMeshLoadErrorsAndSharedZeroAllocLab(t *testing.T) {
	for _, p := range []*PhysicalBlob{nil, physicalTestParse(t, physicalTestBox()), physicalTestParse(t, physicalTestAABB(0x40))} {
		if shape, err := COBBMeshLoadShapeIEEELab(p); err == nil || shape != (COBBMeshLoadedShapeIEEELab{}) {
			t.Fatal("unsupported profile returned shape", shape, err)
		}
	}
	for _, v := range []float32{float32(math.NaN()), float32(math.Inf(1)), math.MaxFloat32} {
		p := meshRayTestBlob(false, true)
		for i := 0; i < 3; i++ {
			binary.LittleEndian.PutUint32(p.data[p.layout.TreeNodes.Offset+48+uint32(i)*4:], math.Float32bits(v))
		}
		if shape, err := COBBMeshLoadShapeIEEELab(p); err == nil || shape != (COBBMeshLoadedShapeIEEELab{}) {
			t.Fatal("executed nonfinite/intermediate returned shape", shape, err)
		}
	}
	p := meshRayTestBlob(false, true)
	before := sha256.Sum256(p.data)
	if n := testing.AllocsPerRun(100, func() {
		if _, err := COBBMeshLoadShapeIEEELab(p); err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatal(n)
	}
	if sha256.Sum256(p.data) != before {
		t.Fatal("source mutated")
	}
}
