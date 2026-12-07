package geometry

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"testing"
)

func compiledNodeFixture(mask byte, payload []byte, children ...[]byte) []byte {
	b := make([]byte, 33)
	binary.LittleEndian.PutUint32(b, 2)
	// Preserve non-finite raw bounds: framing does not interpret geometry.
	binary.LittleEndian.PutUint32(b[4:], 0x7fc00001)
	binary.LittleEndian.PutUint32(b[28:], uint32(len(payload)))
	b[32] = mask
	b = append(b, payload...)
	for _, child := range children {
		b = append(b, child...)
	}
	return b
}

func compiledCellFixture(root []byte) []byte {
	b := make([]byte, 4+260+4)
	binary.LittleEndian.PutUint32(b, 1)
	for i := 4; i < 264; i++ {
		b[i] = 0xff
	}
	return append(b, root...)
}

func TestCompiledCellPreorderAndOpaqueOwnership(t *testing.T) {
	root := compiledNodeFixture(0x81, []byte{9, 0, 0, 0, 0xff},
		compiledNodeFixture(0, nil), compiledNodeFixture(0, []byte{1, 2, 3}))
	c, err := parseCompiledCellOwned(compiledCellFixture(root))
	if err != nil {
		t.Fatal(err)
	}
	if c.NodeCount() != 3 || c.IndexBytes() != 36 {
		t.Fatal("index framing")
	}
	wantParent := []int32{-1, 0, 0}
	wantSlot := []int8{-1, 0, 7}
	for row := 0; row < 3; row++ {
		n, err := c.Node(row)
		if err != nil || n.Parent != wantParent[row] || n.ChildSlot != wantSlot[row] || n.BoundsBits[0] != 0x7fc00001 {
			t.Fatalf("row%d: %+v %v", row, n, err)
		}
	}
	name, _ := c.NameRaw(CompiledCellStatObjects, 0)
	if !bytes.Equal(name[:], bytes.Repeat([]byte{0xff}, 260)) {
		t.Fatal("raw nonterminated name normalized")
	}
	name[0] = 0
	again, _ := c.NameRaw(CompiledCellStatObjects, 0)
	if again[0] != 0xff {
		t.Fatal("name alias")
	}
	buf := make([]byte, 6)
	read, err := c.ReadPayloadAt(0, buf, 0)
	if read != 5 || !errors.Is(err, io.EOF) || !bytes.Equal(buf[:read], []byte{9, 0, 0, 0, 255}) {
		t.Fatal(read, err, buf)
	}
	buf[0] = 42
	c.ReadPayloadAt(0, buf[:1], 0)
	if buf[0] != 9 {
		t.Fatal("payload alias")
	}
}

func TestCompiledCellRejectsMalformedAndBudgets(t *testing.T) {
	valid := compiledCellFixture(compiledNodeFixture(0, []byte{1, 2, 3}))
	for end := 0; end < len(valid); end++ {
		if _, err := parseCompiledCellOwned(append([]byte(nil), valid[:end]...)); err == nil {
			t.Fatalf("accepted prefix%d", end)
		}
	}
	mutate := func(name string, change func([]byte)) {
		t.Run(name, func(t *testing.T) {
			b := append([]byte(nil), valid...)
			change(b)
			if _, err := parseCompiledCellOwned(b); err == nil {
				t.Fatal("accepted malformed")
			}
		})
	}
	mutate("negative-name-count", func(b []byte) { binary.LittleEndian.PutUint32(b, ^uint32(0)) })
	mutate("name-budget", func(b []byte) { binary.LittleEndian.PutUint32(b, MaxCompiledCellNames+1) })
	mutate("version", func(b []byte) { binary.LittleEndian.PutUint32(b[268:], 3) })
	mutate("negative-payload", func(b []byte) { binary.LittleEndian.PutUint32(b[268+28:], ^uint32(0)) })
	mutate("payload-overflow", func(b []byte) { binary.LittleEndian.PutUint32(b[268+28:], 0x7fffffff) })
	mutate("missing-child", func(b []byte) { b[268+32] = 1 })
	if _, err := parseCompiledCellOwned(append(valid, 0)); err == nil {
		t.Fatal("accepted trailing byte")
	}
	deep := compiledNodeFixture(0, nil)
	for i := 1; i < MaxCompiledCellDepth; i++ {
		deep = compiledNodeFixture(1, nil, deep)
	}
	if _, err := parseCompiledCellOwned(compiledCellFixture(deep)); err != nil {
		t.Fatal("rejected max depth", err)
	}
	deep = compiledNodeFixture(1, nil, deep)
	if _, err := parseCompiledCellOwned(compiledCellFixture(deep)); err == nil {
		t.Fatal("accepted excessive depth")
	}
}

func TestCompiledCellAccessorRangesAndConcurrentReads(t *testing.T) {
	c, err := parseCompiledCellOwned(compiledCellFixture(compiledNodeFixture(0, []byte{4, 5})))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []int{-1, 1, 100} {
		if _, err := c.Node(row); err == nil {
			t.Fatal("node range")
		}
		if _, err := c.PayloadSHA256(row); err == nil {
			t.Fatal("hash range")
		}
		if _, err := c.ReadPayloadAt(row, nil, 0); err == nil {
			t.Fatal("read row range")
		}
		if _, err := c.NameRaw(CompiledCellStatObjects, row); err == nil {
			t.Fatal("name range")
		}
	}
	if _, err := c.NameCount(2); err == nil {
		t.Fatal("table range")
	}
	if _, err := c.NameRaw(CompiledCellMaterials, 0); err == nil {
		t.Fatal("empty table")
	}
	for _, off := range []int64{-1, 3} {
		if _, err := c.ReadPayloadAt(0, nil, off); err == nil {
			t.Fatal("offset range")
		}
	}
	if n, err := c.ReadPayloadAt(0, nil, 2); n != 0 || err != nil {
		t.Fatal("empty EOF read")
	}
	if n, err := c.ReadPayloadAt(0, make([]byte, 1), 2); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatal("EOF read")
	}
	before := c.InputSHA256()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				var b [2]byte
				c.ReadPayloadAt(0, b[:], 0)
				if b != [2]byte{4, 5} {
					t.Error("concurrent data")
				}
			}
		}()
	}
	wg.Wait()
	if before != c.InputSHA256() {
		t.Fatal("mutated input")
	}
	var b [2]byte
	if n := testing.AllocsPerRun(100, func() { c.ReadPayloadAt(0, b[:], 0); c.Node(0); c.NameRaw(0, 0) }); n != 0 {
		t.Fatal("accessor allocations", n)
	}
}

func FuzzCompiledCell(f *testing.F) {
	f.Add(compiledCellFixture(compiledNodeFixture(0, nil)))
	f.Add(compiledCellFixture(compiledNodeFixture(0x80, []byte{255}, compiledNodeFixture(0, nil))))
	f.Fuzz(func(t *testing.T, b []byte) {
		c, err := parseCompiledCellOwned(b)
		if err != nil {
			return
		}
		if c.InputBytes() != len(b) || c.NodeCount() < 1 {
			t.Fatal("published incomplete cell")
		}
		for i := 0; i < c.NodeCount(); i++ {
			n, err := c.Node(i)
			if err != nil || uint64(n.PayloadOffset)+uint64(n.PayloadBytes) > uint64(len(b)) {
				t.Fatal("published range")
			}
			c.PayloadSHA256(i)
		}
	})
}
