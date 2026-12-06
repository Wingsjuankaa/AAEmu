package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func areaTestShape(name string, points []Vec3) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, uint32(len(name)))
	b.WriteString(name)
	binary.Write(&b, binary.LittleEndian, uint32(len(points)))
	for _, point := range points {
		binary.Write(&b, binary.LittleEndian, point)
	}
	return b.Bytes()
}

func areaTestModifier(name string, points []Vec3) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, uint32(len(name)))
	b.WriteString(name)
	for _, value := range []any{uint64(0x1234567800000004), uint64(0xabcdef0100000002), byte(255), float32(3.5), float32(1.25), float32(9), float32(-2), int32(-17), byte(254), uint32(len(points))} {
		binary.Write(&b, binary.LittleEndian, value)
	}
	for _, point := range points {
		binary.Write(&b, binary.LittleEndian, point)
	}
	return b.Bytes()
}

func areaTestBlock(sections [4][][]byte, suffix []byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, uint32(22))
	for _, records := range sections {
		binary.Write(&b, binary.LittleEndian, uint32(len(records)))
		for _, record := range records {
			b.Write(record)
		}
	}
	b.Write(suffix)
	return b.Bytes()
}

func areaTestFixture() []byte {
	return areaTestBlock([4][][]byte{
		{areaTestShape("a\x00b\xff", []Vec3{{-4, 2, 9}, {3, -5, 1}})},
		{areaTestModifier("modifier", []Vec3{{1, 2, 3}})},
		{areaTestShape("designer", nil)},
		{areaTestShape("boundary", []Vec3{{9, 8, 7}})},
	}, nil)
}

func areaTestSHA(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

func TestAreaNativeWidthsRawFlagsNamesAndBounds(t *testing.T) {
	b, err := parseAreaBlock(areaTestFixture(), true)
	if err != nil {
		t.Fatal(err)
	}
	if b.Version() != 22 || b.RecordCount() != 4 || b.TotalPoints() != 4 || b.RemainingBytes() != 0 {
		t.Fatal("wrong profile totals")
	}
	r, err := b.Record(AreaNavigationModifiers, 0)
	if err != nil || !r.HasModifier || r.PointCount != 1 {
		t.Fatalf("modifier: %+v %v", r, err)
	}
	m := r.Modifier
	if m.MissionType != (AreaEnum64{4, 0x12345678}) || m.WaypointConnections != (AreaEnum64{2, 0xabcdef01}) || m.WaypointConnections.RawUint64() != 0xabcdef0100000002 || m.AlteredRaw != 255 || m.LightRaw != 254 || m.Height != 3.5 || m.NodeAutoConnectDistance != 1.25 || m.MaxZ != 9 || m.MinZ != -2 || m.ArchiveBuildingID != -17 {
		t.Fatalf("raw fields: %+v", m)
	}
	r, err = b.Record(AreaForbidden, 0)
	if err != nil || r.Name != "a\x00b\xff" || r.HasModifier {
		t.Fatal("name bytes or shape kind changed")
	}
	bounds, present, err := b.RecordBounds(AreaForbidden, 0)
	if err != nil || !present || bounds != (Bounds{Vec3{-4, -5, 1}, Vec3{3, 2, 9}}) {
		t.Fatalf("bounds %+v %v %v", bounds, present, err)
	}
	if _, present, err = b.RecordBounds(AreaDesignerForbidden, 0); err != nil || present {
		t.Fatal("empty points invented bounds")
	}
	if b.IndexBytes() != 16*4+8*4 {
		t.Fatal("unexpected logical index size")
	}
	if AreaNavigationModifiers.String() != "NavigationModifiers" || AreaSection(255).String() != "UNKNOWN" {
		t.Fatal("section labels")
	}
}

func TestAreaAllTruncationsAndUnsupportedVersions(t *testing.T) {
	raw := areaTestFixture()
	for length := 0; length < len(raw); length++ {
		for _, strict := range []bool{false, true} {
			if _, err := parseAreaBlock(raw[:length], strict); !errors.Is(err, ErrAreaBlock) {
				t.Fatalf("accepted truncation %d strict=%v: %v", length, strict, err)
			}
		}
	}
	for _, version := range []uint32{0, 16, 17, 18, 20, 23, 0xffffffff} {
		bad := bytes.Clone(raw)
		binary.LittleEndian.PutUint32(bad, version)
		if _, err := parseAreaBlock(bad, false); !errors.Is(err, ErrAreaBlock) {
			t.Fatalf("version %d", version)
		}
	}
	valid := bytes.Clone(raw)
	binary.LittleEndian.PutUint32(valid, 21)
	if _, err := parseAreaBlock(valid, true); err != nil {
		t.Fatal("observed version21 rejected", err)
	}
}

func TestAreaPrefixExplicitUnknownSuffixAndStrictEOF(t *testing.T) {
	prefix := areaTestFixture()
	suffix := []byte{0, 255, 1, 2, 3}
	raw := append(bytes.Clone(prefix), suffix...)
	if _, err := parseAreaBlock(raw, true); !errors.Is(err, ErrAreaBlockRemainder) || !errors.Is(err, ErrAreaBlock) {
		t.Fatalf("strict suffix: %v", err)
	}
	b, err := parseAreaBlock(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	if b.PrefixBytes() != len(prefix) || b.RemainingBytes() != len(suffix) || b.SHA256() != areaTestSHA(raw) || b.PrefixSHA256() != areaTestSHA(prefix) || b.RemainderSHA256() != areaTestSHA(suffix) {
		t.Fatal("lost or unverified remainder")
	}
	changed := bytes.Clone(raw)
	changed[len(changed)-1] ^= 1
	other, err := parseAreaBlock(changed, false)
	if err != nil || other.SHA256() == b.SHA256() || other.RemainderSHA256() == b.RemainderSHA256() || other.PrefixSHA256() != b.PrefixSHA256() {
		t.Fatal("suffix hash omitted")
	}
}

func TestAreaRejectCountsNamesPointsAndGlobalBudgets(t *testing.T) {
	bad := areaTestBlock([4][][]byte{}, nil)
	binary.LittleEndian.PutUint32(bad[4:], 0xffffffff)
	if _, err := parseAreaBlock(bad, false); err == nil {
		t.Fatal("unbounded section count")
	}
	for _, modifier := range []bool{false, true} {
		var sections [4][][]byte
		if modifier {
			sections[1] = [][]byte{areaTestModifier(string(make([]byte, 1024)), nil)}
		} else {
			sections[0] = [][]byte{areaTestShape(string(make([]byte, 1024)), nil)}
		}
		if _, err := parseAreaBlock(areaTestBlock(sections, nil), false); err == nil {
			t.Fatal("name limit")
		}
	}
	pointBad := areaTestShape("", nil)
	binary.LittleEndian.PutUint32(pointBad[4:], 10001)
	if _, err := parseAreaBlock(areaTestBlock([4][][]byte{{pointBad}}, nil), false); err == nil {
		t.Fatal("point limit")
	}
	points := make([]Vec3, MaxAreaRecordPoints)
	maximum := areaTestBlock([4][][]byte{{areaTestShape(string(make([]byte, 1023)), points)}}, nil)
	if _, err := parseAreaBlock(maximum, true); err != nil {
		t.Fatal("inclusive point/name limit", err)
	}
	var tooMany [4][][]byte
	for i := 0; i < MaxAreaPoints/MaxAreaRecordPoints+1; i++ {
		tooMany[0] = append(tooMany[0], areaTestShape("", points))
	}
	if _, err := parseAreaBlock(areaTestBlock(tooMany, nil), false); err == nil {
		t.Fatal("total point budget")
	}
	var tooManyRows [4][][]byte
	for _, section := range []int{0, 2, 3} {
		for i := 0; i < MaxAreaSectionRecords; i++ {
			tooManyRows[section] = append(tooManyRows[section], areaTestShape("", nil))
		}
	}
	if _, err := parseAreaBlock(areaTestBlock(tooManyRows, nil), false); err == nil {
		t.Fatal("total record budget")
	}
	if _, err := parseAreaBlock(make([]byte, MaxAreaBlockBytes+1), false); err == nil {
		t.Fatal("raw byte budget")
	}
}

func TestAreaRejectNonfinitePointsAndEveryModifierScalar(t *testing.T) {
	for _, bits := range []uint32{0x7fc00000, 0x7f800000, 0xff800000} {
		value := math.Float32frombits(bits)
		for axis := 0; axis < 3; axis++ {
			v := Vec3{}
			switch axis {
			case 0:
				v.X = value
			case 1:
				v.Y = value
			case 2:
				v.Z = value
			}
			if _, err := parseAreaBlock(areaTestBlock([4][][]byte{{areaTestShape("", []Vec3{v})}}, nil), false); err == nil {
				t.Fatal("nonfinite point")
			}
		}
		for _, offset := range []int{17, 21, 25, 29} {
			modifier := areaTestModifier("", nil)
			binary.LittleEndian.PutUint32(modifier[4+offset:], bits)
			if _, err := parseAreaBlock(areaTestBlock([4][][]byte{nil, {modifier}}, nil), false); err == nil {
				t.Fatalf("nonfinite modifier offset %d", offset)
			}
		}
	}
}

func TestAreaVerifiedLoaderOwnsBytesAndRejectsSHA(t *testing.T) {
	raw := areaTestFixture()
	path := filepath.Join(t.TempDir(), "areas.bai")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAreaBlock(path, ""); err == nil {
		t.Fatal("missing provenance")
	}
	if _, err := LoadAreaBlock(path, areaTestSHA(nil)); err == nil {
		t.Fatal("wrong provenance")
	}
	b, err := LoadAreaBlock(path, areaTestSHA(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := b.Record(AreaForbidden, 0)
	if err != nil || r.Name != "a\x00b\xff" || b.SHA256() != areaTestSHA(raw) {
		t.Fatal("file mutation aliased owned buffer")
	}
	withSuffix := append(bytes.Clone(raw), 1)
	if err = os.WriteFile(path, withSuffix, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = LoadAreaBlockPrefix(path, areaTestSHA(withSuffix)); err != nil {
		t.Fatal(err)
	}
	if _, err = LoadAreaBlock(path, areaTestSHA(withSuffix)); !errors.Is(err, ErrAreaBlockRemainder) {
		t.Fatal("strict public loader accepted suffix")
	}
	if err = os.Truncate(path, MaxAreaBlockBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err = LoadAreaBlockPrefix(path, areaTestSHA(raw)); err == nil {
		t.Fatal("loader byte limit")
	}
}

func TestAreaAccessorsRejectInvalidIndexesAndDoNotAlias(t *testing.T) {
	b, err := parseAreaBlock(areaTestFixture(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range []AreaSection{4, 255} {
		if _, err := b.SectionCount(section); err == nil {
			t.Fatal("section index")
		}
		if _, err := b.Record(section, 0); err == nil {
			t.Fatal("record section")
		}
	}
	for _, row := range []int{-1, 1} {
		if _, err := b.Record(AreaForbidden, row); err == nil {
			t.Fatal("record row")
		}
		if _, err := b.Point(AreaForbidden, row, 0); err == nil {
			t.Fatal("point row")
		}
		if _, _, err := b.RecordBounds(AreaForbidden, row); err == nil {
			t.Fatal("bounds row")
		}
		if _, err := b.RecordSHA256(AreaForbidden, row); err == nil {
			t.Fatal("record hash row")
		}
		if _, err := b.PointsSHA256(AreaForbidden, row); err == nil {
			t.Fatal("points hash row")
		}
	}
	for _, point := range []int{-1, 2} {
		if _, err := b.Point(AreaForbidden, 0, point); err == nil {
			t.Fatal("point index")
		}
	}
	r, _ := b.Record(AreaNavigationModifiers, 0)
	r.Modifier.Height = 999
	r.Name = "replaced"
	p, _ := b.Point(AreaNavigationModifiers, 0, 0)
	p.X = 999
	again, _ := b.Record(AreaNavigationModifiers, 0)
	actual, _ := b.Point(AreaNavigationModifiers, 0, 0)
	if again.Modifier.Height != 3.5 || again.Name != "modifier" || actual.X != 1 {
		t.Fatal("mutable accessor alias")
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				value, e := b.Point(AreaForbidden, 0, 1)
				if e != nil || value != (Vec3{3, -5, 1}) {
					t.Error("concurrent value changed")
				}
				r, e := b.Record(AreaNavigationModifiers, 0)
				if e != nil || r.Modifier.AlteredRaw != 255 {
					t.Error("concurrent modifier changed")
				}
			}
		}()
	}
	wg.Wait()
}

func TestAreaHashesIncludeEveryRecordAndPoint(t *testing.T) {
	raw := areaTestFixture()
	b, err := parseAreaBlock(raw, true)
	if err != nil {
		t.Fatal(err)
	}
	for section := AreaForbidden; section <= AreaForbiddenBoundary; section++ {
		index, _ := b.recordIndex(section, 0)
		got, _ := b.RecordSHA256(section, 0)
		if got != areaTestSHA(raw[int(index.start):int(index.points)+12*int(index.pointCount)]) {
			t.Fatal("record hash skipped bytes")
		}
		got, _ = b.PointsSHA256(section, 0)
		if got != areaTestSHA(raw[int(index.points):int(index.points)+12*int(index.pointCount)]) {
			t.Fatal("point hash skipped bytes")
		}
	}
}

func FuzzAreaBlock(f *testing.F) {
	f.Add(areaTestFixture())
	f.Add(areaTestBlock([4][][]byte{}, []byte{0, 1, 2}))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, raw []byte) {
		b, err := parseAreaBlock(raw, false)
		if err != nil {
			return
		}
		if b.PrefixBytes()+b.RemainingBytes() != len(raw) || b.SHA256() != areaTestSHA(raw) {
			t.Fatal("accepted inconsistent extent/hash")
		}
		for section := AreaForbidden; section <= AreaForbiddenBoundary; section++ {
			count, e := b.SectionCount(section)
			if e != nil {
				t.Fatal(e)
			}
			for row := 0; row < count; row++ {
				r, e := b.Record(section, row)
				if e != nil {
					t.Fatal(e)
				}
				for point := 0; point < r.PointCount; point++ {
					if _, e = b.Point(section, row, point); e != nil {
						t.Fatal(e)
					}
				}
				if _, _, e = b.RecordBounds(section, row); e != nil {
					t.Fatal(e)
				}
			}
		}
	})
}

var areaBenchBlock *AreaBlock
var areaBenchRecord AreaRecord
var areaBenchPoint Vec3

// Optional explicit mounted retail input; no discovery or copying in a benchmark.
func BenchmarkAreaBlockVerifiedLoad(b *testing.B) {
	path, expected := os.Getenv("AREA_BLOCK_BENCH_PATH"), os.Getenv("AREA_BLOCK_BENCH_SHA256")
	if path == "" || expected == "" {
		b.Skip("pass an explicit read-only retail path and SHA")
	}
	info, err := os.Stat(path)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(info.Size())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		block, e := LoadAreaBlockPrefix(path, expected)
		if e != nil {
			b.Fatal(e)
		}
		areaBenchBlock = block
	}
	b.StopTimer()
	b.ReportMetric(float64(areaBenchBlock.IndexBytes()), "logical-index-B")
	b.ReportMetric(float64(areaBenchBlock.Bytes()), "input-B")
}

func BenchmarkAreaBlockPointValue(b *testing.B) {
	block, err := parseAreaBlock(areaTestFixture(), true)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		value, e := block.Point(AreaNavigationModifiers, 0, 0)
		if e != nil {
			b.Fatal(e)
		}
		areaBenchPoint = value
	}
}

func BenchmarkAreaBlockRecordValue(b *testing.B) {
	block, err := parseAreaBlock(areaTestFixture(), true)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		value, e := block.Record(AreaNavigationModifiers, 0)
		if e != nil {
			b.Fatal(e)
		}
		areaBenchRecord = value
	}
}
