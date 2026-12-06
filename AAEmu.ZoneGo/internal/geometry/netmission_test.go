package geometry

import (
	"encoding/binary"
	"math"
	"testing"
)

func syntheticGraph() []byte {
	b := make([]byte, 36+2*60+2*44)
	put := func(offset int, value uint32) { binary.LittleEndian.PutUint32(b[offset:], value) }
	putFloat := func(offset int, value float32) { put(offset, math.Float32bits(value)) }
	put(0, 55)
	putFloat(16, 8192)
	putFloat(20, 8192)
	put(28, 2)
	for i, id := range []uint32{1, 10} {
		o := 32 + 60*i
		put(o, id)
		putFloat(o+4, 1)
		putFloat(o+24, 1)
		putFloat(o+28, float32(16*(i+1)))
		putFloat(o+32, float32(32*(i+1)))
		putFloat(o+36, 128)
		put(o+40, 42)
		put(o+44, 0xffffffff)
		put(o+48, 0xfffffffe)
		put(o+52, 0xfffffffd)
		b[o+56], b[o+57], b[o+58], b[o+59] = 2, 7, 255, 254
	}
	put(152, 2)
	for i, ends := range [][2]uint32{{1, 10}, {10, 1}} {
		o := 156 + 44*i
		put(o, ends[0])
		put(o+4, ends[1])
		putFloat(o+8, 24)
		putFloat(o+12, 48)
		putFloat(o+16, 128)
		putFloat(o+20, 1.5)
		putFloat(o+24, 2.5)
		putFloat(o+28, 20.5)
		putFloat(o+32, 4.5)
		putFloat(o+36, 0.5)
		b[o+40], b[o+41], b[o+42], b[o+43] = 3, 4, 1, 2
	}
	return b
}

func TestTemplateNodesAndLinksAreValuesWithRawFlags(t *testing.T) {
	g, err := parseNetMission(syntheticGraph())
	if err != nil {
		t.Fatal(err)
	}
	if g.NodeCount() != 2 || g.LinkCount() != 2 {
		t.Fatal("wrong counts")
	}
	row, ok := g.FindNode(10)
	if !ok || row != 1 {
		t.Fatal("sparse ID lookup")
	}
	if _, ok := g.FindNode(2); ok {
		t.Fatal("missing node invented")
	}
	n, err := g.Node(0)
	if err != nil || n.ID != 1 || n.Pos != (Vec3{16, 32, 128}) || n.Up.Z != 1 ||
		n.Index != 42 || n.Obstacles != [3]int32{-1, -2, -3} || uint16(n.Type) != 0x0702 || n.Flags0 != 255 || n.Flags1 != 254 {
		t.Fatalf("node: %+v %v", n, err)
	}
	// Native file bbox Z=0 is metadata, not proof all node heights are zero.
	if g.Bounds().Max.Z != 0 || n.Pos.Z == 0 {
		t.Fatal("bbox misused as placement bounds")
	}
	n.Pos.X = 999
	original, _ := g.Node(0)
	if original.Pos.X != 16 {
		t.Fatal("template mutated through returned value")
	}
	l, err := g.Link(0)
	if err != nil || l.Source != 1 || l.Target != 10 || l.Center != (Vec3{24, 48, 128}) ||
		l.MaxPassRadius != 1.5 || l.Exposure != 2.5 || l.Length != 20.5 || l.MaxWaterDepth != 4.5 ||
		l.MinWaterDepth != 0.5 || l.StartIndex != 3 || l.EndIndex != 4 || l.PureTriangular != 1 || l.SimplePassability != 2 {
		t.Fatalf("link: %+v %v", l, err)
	}
	if _, err := g.Node(2); err == nil {
		t.Fatal("invalid node row")
	}
	if _, err := g.Link(-1); err == nil {
		t.Fatal("invalid link row")
	}
}

func TestRejectUnknownVersionTruncationAndBrokenReferences(t *testing.T) {
	b := syntheticGraph()
	for n := 0; n < len(b); n++ {
		if _, err := parseNetMission(b[:n]); err == nil {
			t.Fatalf("accepted truncated %d", n)
		}
	}
	for _, version := range []uint32{0, 54, 56} {
		bad := syntheticGraph()
		binary.LittleEndian.PutUint32(bad, version)
		if _, err := parseNetMission(bad); err == nil {
			t.Fatal("unknown version accepted")
		}
	}
	for _, change := range []struct {
		offset int
		value  uint32
	}{{28, 0xffffffff}, {152, 0xffffffff}, {92, 1}, {156, 77}, {32 + 28, 0x7fc00000}} {
		bad := syntheticGraph()
		binary.LittleEndian.PutUint32(bad[change.offset:], change.value)
		if _, err := parseNetMission(bad); err == nil {
			t.Fatalf("accepted invalid offset %d", change.offset)
		}
	}
}

func FuzzNetMission(f *testing.F) {
	f.Add(syntheticGraph())
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		g, err := parseNetMission(b)
		if err != nil {
			return
		}
		for i := 0; i < g.NodeCount(); i++ {
			n, err := g.Node(i)
			if err != nil {
				t.Fatal(err)
			}
			if row, ok := g.FindNode(n.ID); !ok || row != i {
				t.Fatal("index lost node")
			}
		}
		for i := 0; i < g.LinkCount(); i++ {
			if _, err := g.Link(i); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestCanonicalProjectionCoversEveryRecord(t *testing.T) {
	base, err := parseNetMission(syntheticGraph())
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := base.CanonicalSHA256()
	if err != nil {
		t.Fatal(err)
	}
	// Changing a field outside the first node still changes the complete digest.
	changed := syntheticGraph()
	binary.LittleEndian.PutUint32(changed[92+40:], 43)
	other, err := parseNetMission(changed)
	if err != nil {
		t.Fatal(err)
	}
	got, err := other.CanonicalSHA256()
	if err != nil || got == fingerprint {
		t.Fatalf("missed changed record: %v", err)
	}
	// Match the existing C# reader's ==1 boolean projection while retaining raw
	// bytes in the immutable input API. This is a diagnostic normalization only.
	changed = syntheticGraph()
	changed[156+43] = 0
	other, err = parseNetMission(changed)
	if err != nil {
		t.Fatal(err)
	}
	got, err = other.CanonicalSHA256()
	if err != nil || got != fingerprint {
		t.Fatal("C# false-boolean projection differs")
	}
}
