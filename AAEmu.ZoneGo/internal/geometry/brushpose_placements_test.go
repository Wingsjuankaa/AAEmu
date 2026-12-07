package geometry

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
)

func brushPlacementTranslatedMatrix(words [12]uint32, xy [2]int32) RawBrushMatrix34 {
	var m RawBrushMatrix34
	for i, word := range words {
		m[i] = math.Float32frombits(word)
	}
	m[3] = float32(m[3] + float32(xy[0]<<10))
	m[7] = float32(m[7] + float32(xy[1]<<10))
	// The original caller adds +0 to Z too: this changes a source -0 to +0.
	m[11] = float32(m[11] + float32(0))
	return m
}

// Exercise actual archived matrices through the numeric pose/frame recipe.
// This does not resolve model eligibility or add those candidates to a World.
func TestBrushPoseIEEEArchivedPlacementsAndFrames(t *testing.T) {
	var corpus struct {
		Schema       int    `json:"schema_version"`
		CellSHA      string `json:"cell_sha256"`
		Records      int    `json:"record_count"`
		Brushes      int    `json:"brush_count"`
		Count        int    `json:"case_count"`
		BodyOffset   int    `json:"matrix_body_offset"`
		RecordOffset int    `json:"matrix_complete_record_offset"`
		Probe        struct {
			Raw        [12]uint32 `json:"raw_matrix_words"`
			Translated [12]uint32 `json:"translated_matrix_words"`
			Pose       []uint32   `json:"pose_words"`
		} `json:"positive_zero_translation_probe"`
		Cases []struct {
			Row          int        `json:"record_row"`
			Offset       uint32     `json:"record_offset"`
			Model        int32      `json:"model_index"`
			XY           [2]int32   `json:"cell_xy"`
			Raw          [12]uint32 `json:"raw_matrix_words"`
			Translated   [12]uint32 `json:"translated_matrix_words"`
			Pose         []uint32   `json:"pose_words"`
			Composed     []uint32   `json:"composition_words"`
			Ray          []uint32   `json:"ray_words"`
			WorldRay     []uint32   `json:"world_ray_words"`
			InverseRay   []uint32   `json:"inverse_ray_words"`
			Contact      []uint32   `json:"contact_words"`
			WorldContact []uint32   `json:"world_contact_words"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_BRUSH_PLACEMENT_VECTORS"), &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Schema != 1 || corpus.Records != 181 || corpus.Brushes != 116 || corpus.Count != 348 || len(corpus.Cases) != corpus.Count || corpus.BodyOffset != 67 || corpus.RecordOffset != 71 || corpus.CellSHA != "29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819" {
		t.Fatal("corpus provenance/counts")
	}
	probe := brushPlacementTranslatedMatrix(corpus.Probe.Raw, [2]int32{})
	for i, word := range probe {
		if math.Float32bits(word) != corpus.Probe.Translated[i] {
			t.Fatal("signed-zero caller probe", i)
		}
	}
	for _, at := range []int{3, 7, 11} {
		if corpus.Probe.Raw[at] != 0x80000000 || math.Float32bits(probe[at]) != 0 {
			t.Fatal("caller omitted +0", at)
		}
	}
	probePose, err := ExtractBrushPoseIEEELab(probe)
	if err != nil || !reflect.DeepEqual(brushPoseTestWords(probePose), corpus.Probe.Pose) {
		t.Fatal("signed-zero pose probe", err)
	}
	cell, err := LoadCompiledObjectCell(os.Getenv("ZONEGO_BRUSH_PLACEMENT_CELL"), corpus.CellSHA)
	if err != nil {
		t.Fatal(err)
	}
	placements, err := IndexCompiledPlacements(cell)
	if err != nil || placements.RecordCount() != corpus.Records {
		t.Fatal(err)
	}
	seen := make(map[int]int)
	for i, c := range corpus.Cases {
		record, err := placements.Record(c.Row)
		if err != nil || record.Kind != CompiledPlacementBrush || record.FileOffset != c.Offset {
			t.Fatal(i, record, err)
		}
		b, err := placements.Brush(c.Row)
		if err != nil || b.TransformBits != c.Raw || b.StatObjectIndex != c.Model {
			t.Fatal(i, "raw brush", err)
		}
		var encoded [48]byte
		if n, err := placements.ReadRecordAt(c.Row, encoded[:], 71); err != nil || n != len(encoded) {
			t.Fatal(i, n, err)
		}
		var matrix RawBrushMatrix34
		for j, word := range b.TransformBits {
			if binary.LittleEndian.Uint32(encoded[j*4:]) != word {
				t.Fatal(i, "record/body offset", j)
			}
			matrix[j] = math.Float32frombits(word)
		}
		// Cell displacement belongs to the caller, exactly once, before pose
		// extraction. The archived shared cell remains byte-for-byte unchanged.
		matrix = brushPlacementTranslatedMatrix(b.TransformBits, c.XY)
		for j, value := range matrix {
			if math.Float32bits(value) != c.Translated[j] {
				t.Fatal(i, "cell displacement", j)
			}
		}
		pose, err := ExtractBrushPoseIEEELab(matrix)
		if err != nil || !reflect.DeepEqual(brushPoseTestWords(pose), c.Pose) {
			t.Fatal(i, "extracted pose", err)
		}
		entity := PhysicalPoseIEEE{pose.EntityPose.Position, pose.EntityPose.Quaternion}
		part := PhysicalPartPoseIEEE{Quaternion: [4]float32{0, 0, 0, 1}, Scale: pose.Scale}
		composed, err := ComposePhysicalFrameIEEELab(entity, part)
		if err != nil {
			t.Fatal(i, "compose", err)
		}
		words := make([]uint32, 0, 17)
		for _, w := range composed.Quaternion {
			words = append(words, math.Float32bits(w))
		}
		words = append(words, physicalFrameTestWords(composed.Frame.Position)...)
		for _, w := range composed.Frame.Basis {
			words = append(words, math.Float32bits(w))
		}
		words = append(words, math.Float32bits(composed.Frame.Scale))
		if !reflect.DeepEqual(words, c.Composed) {
			t.Fatal(i, "frame bits", words, c.Composed)
		}
		for _, projection := range []struct {
			op              string
			input, expected []uint32
		}{
			{"world", c.Ray, c.WorldRay}, {"local", c.WorldRay, c.InverseRay}, {"contact", c.Contact, c.WorldContact},
		} {
			input := append(append([]uint32(nil), words[4:]...), projection.input...)
			got, err := physicalFrameTestRun(projection.op, input)
			if err != nil || !reflect.DeepEqual(got, projection.expected) {
				t.Fatal(i, projection.op, got, projection.expected, err)
			}
		}
		again, err := placements.Brush(c.Row)
		if err != nil || again != b {
			t.Fatal(i, "shared archive changed", err)
		}
		seen[c.Row]++
	}
	if len(seen) != 116 {
		t.Fatal("missing brush rows", len(seen))
	}
	for row, count := range seen {
		if count != 3 {
			t.Fatal("missing cell fixture", row, count)
		}
	}
}
