package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"
)

func cgfTestPut(b []byte, offset int, v uint32) { binary.LittleEndian.PutUint32(b[offset:], v) }
func cgfTestSHA(b []byte) string                { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// All fixtures here are synthetic. Directory order differs from ID and offset
// orders; payloads deliberately contain no repeated 16-byte chunk header.
func cgfTestFixture(version uint32) []byte {
	width := 16
	if version == 0x745 {
		width = 20
	}
	start := 24 + 3*width + 4
	b := make([]byte, start+12)
	copy(b, "CryTek\x00\x00")
	cgfTestPut(b, 8, 0xffff0000)
	cgfTestPut(b, 12, version)
	cgfTestPut(b, 16, 20)
	cgfTestPut(b, 20, 3)
	for i, delta := range []int{8, 0, 4} {
		r := 24 + i*width
		cgfTestPut(b, r, 0xdeadbeef+uint32(i))
		cgfTestPut(b, r+4, []uint32{0x80000800, 0, 7}[i])
		cgfTestPut(b, r+8, uint32(start+delta))
		cgfTestPut(b, r+12, []uint32{2, 0xfffffff7, 0}[i])
		if version == 0x745 {
			cgfTestPut(b, r+16, []uint32{2, 4, 1}[i])
		}
	}
	copy(b[start:], "abcdefghijkl")
	return b
}

func TestCGFNativeDirectoryWidthsSignedIDsAndRawPayloads(t *testing.T) {
	for _, version := range []uint32{0x744, 0x745} {
		for _, filetype := range []uint32{0xffff0000, 0xffff0001} {
			input := cgfTestFixture(version)
			cgfTestPut(input, 8, filetype)
			c, err := parseCGFOwned(input)
			if err != nil {
				t.Fatal(err)
			}
			h := c.Header()
			if h.FileType != filetype || h.Version != version || h.TableOffset != 20 || c.ChunkCount() != 3 || c.IndexBytes() != 24 || c.InputSHA256() != cgfTestSHA(input) {
				t.Fatal("header/count/hash")
			}
			for i, id := range []int32{-9, 0, 2} {
				r, e := c.Chunk(i)
				if e != nil || r.ID != id {
					t.Fatalf("signed order %v %v", r, e)
				}
				if r.TableRow != []uint32{1, 2, 0}[i] || r.TypeRaw != 0xdeadbeef+r.TableRow {
					t.Fatal("original row/type lost")
				}
				wantSize := uint32(4)
				if version == 0x745 {
					wantSize = []uint32{4, 1, 2}[i]
				}
				if r.Size != wantSize {
					t.Fatalf("size %d, want%d", r.Size, wantSize)
				}
				got, e := c.CopyChunk(i)
				if e != nil || !bytes.Equal(got, input[r.Offset:r.Offset+r.Size]) {
					t.Fatal("raw payload changed")
				}
				sha, e := c.ChunkSHA256(i)
				if e != nil || sha != cgfTestSHA(got) {
					t.Fatal("chunk hash")
				}
			}
			r, _ := c.Chunk(2)
			if r.VersionRaw != 0x80000800 || r.Version() != 0x800 || !r.VersionHighBit() {
				t.Fatal("high version flag lost")
			}
			if unsafe.Sizeof(cgfChunkIndex{}) != 8 {
				t.Fatal("index width")
			}
		}
	}
}

func TestCGFRejectsMalformedRangesAndExplicitProfileAmbiguities(t *testing.T) {
	cases := []struct {
		name    string
		version uint32
		offset  int
		value   uint32
	}{
		{"file type", 0x745, 8, 0x0000ffff}, {"version", 0x745, 12, 0x746},
		{"big endian version", 0x745, 12, 0x45070000}, {"table in header", 0x745, 16, 12},
		{"negative table", 0x745, 16, 0xffffffff}, {"table beyond EOF", 0x745, 16, 1000},
		{"count budget", 0x745, 20, 10001}, {"count overflow", 0x745, 20, 0xffffffff},
		{"negative offset", 0x745, 32, 0xffffffff}, {"offset beyond EOF", 0x745, 32, 101},
		{"negative size", 0x745, 40, 0xffffffff}, {"oversized range", 0x745, 40, 0x7fffffff},
		{"duplicate ID745", 0x745, 56, 2}, {"duplicate ID744", 0x744, 52, 2},
		{"negative offset744", 0x744, 32, 0x80000000}, {"duplicate offset744", 0x744, 48, 84},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := cgfTestFixture(tc.version)
			cgfTestPut(b, tc.offset, tc.value)
			if _, err := parseCGFOwned(b); !errors.Is(err, ErrCGF) {
				t.Fatalf("accepted malformed/profile input: %v", err)
			}
		})
	}
	for _, version := range []uint32{0x744, 0x745} {
		b := cgfTestFixture(version)
		width := 16
		if version == 0x745 {
			width = 20
		}
		for n := 0; n < 24+3*width; n++ {
			if _, e := parseCGFOwned(b[:n]); !errors.Is(e, ErrCGF) {
				t.Fatalf("accepted truncated table v%x n%d", version, n)
			}
		}
		b[7] = 1
		if _, e := parseCGFOwned(b); !errors.Is(e, ErrCGF) {
			t.Fatal("bad eighth magic byte")
		}
	}
	b := cgfTestFixture(0x745)
	if _, e := parseCGFOwned(b[:97]); !errors.Is(e, ErrCGF) {
		t.Fatal("accepted truncated explicit payload")
	}
}

func TestCGFZeroCountsBoundaryRangesAnd745Aliases(t *testing.T) {
	b := cgfTestFixture(0x745)
	// Equal offsets with unique IDs are unambiguous in745: sizes are explicit.
	cgfTestPut(b, 52, binary.LittleEndian.Uint32(b[32:]))
	c, err := parseCGFOwned(b)
	if err != nil {
		t.Fatal(err)
	}
	if c.ChunkCount() != 3 {
		t.Fatal("alias lost")
	}
	b = cgfTestFixture(0x745)
	cgfTestPut(b, 32, uint32(len(b)))
	cgfTestPut(b, 40, 0)
	c, err = parseCGFOwned(b)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := c.Chunk(2)
	if r.Size != 0 {
		t.Fatal("EOF empty range")
	}
	empty := append([]byte(nil), b[:24]...)
	cgfTestPut(empty, 20, 0)
	c, err = parseCGFOwned(empty)
	if err != nil || c.ChunkCount() != 0 {
		t.Fatal("empty table", err)
	}
	// Maximum count is valid without payload allocation or one object per chunk.
	max := make([]byte, 24+20*MaxCGFChunks)
	copy(max, empty)
	cgfTestPut(max, 20, MaxCGFChunks)
	for i := 0; i < MaxCGFChunks; i++ {
		cgfTestPut(max, 24+20*i+8, uint32(len(max)))
		cgfTestPut(max, 24+20*i+12, uint32(i))
	}
	c, err = parseCGFOwned(max)
	if err != nil || c.IndexBytes() != 8*MaxCGFChunks {
		t.Fatal("max count", err)
	}
}

func TestCGFVerifiedOwnershipCopyAndConcurrentAccess(t *testing.T) {
	b := cgfTestFixture(0x745)
	path := filepath.Join(t.TempDir(), "sample.cgf")
	if e := os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	for _, hash := range []string{"", "bad", string(bytes.Repeat([]byte{'0'}, 64))} {
		if _, e := LoadCGF(path, hash); !errors.Is(e, ErrCGF) {
			t.Fatal("unverified input accepted", e)
		}
	}
	c, e := LoadCGF(path, cgfTestSHA(b))
	if e != nil {
		t.Fatal(e)
	}
	before, _ := c.ChunkSHA256(0)
	copyBytes, _ := c.CopyChunk(0)
	copyBytes[0] ^= 255
	r, _ := c.Chunk(0)
	r.Offset = 0
	h := c.Header()
	h.Magic[0] = 0
	if e = os.WriteFile(path, bytes.Repeat([]byte{0}, len(b)), 0600); e != nil {
		t.Fatal(e)
	}
	after, _ := c.ChunkSHA256(0)
	if before != after || c.Header().Magic[0] != 'C' {
		t.Fatal("mutable alias or file ownership")
	}
	var dst [6]byte
	if n, e := c.ReadChunkAt(0, dst[:], 0); n != 4 || !errors.Is(e, io.EOF) || string(dst[:4]) != "abcd" {
		t.Fatal("partial read", n, e)
	}
	if n, e := c.ReadChunkAt(0, nil, 4); n != 0 || e != nil {
		t.Fatal("empty boundary read")
	}
	for _, off := range []int64{-1, 5} {
		if _, e := c.ReadChunkAt(0, dst[:], off); !errors.Is(e, ErrCGF) {
			t.Fatal("invalid read offset")
		}
	}
	for _, i := range []int{-1, 3} {
		if _, e := c.Chunk(i); !errors.Is(e, ErrCGF) {
			t.Fatal("invalid index")
		}
		if _, e := c.CopyChunk(i); !errors.Is(e, ErrCGF) {
			t.Fatal("copy index")
		}
		if _, e := c.ChunkSHA256(i); !errors.Is(e, ErrCGF) {
			t.Fatal("hash index")
		}
	}
	if n := testing.AllocsPerRun(100, func() { c.ReadChunkAt(0, dst[:4], 0) }); n != 0 {
		t.Fatalf("ReadChunkAt allocated: %v", n)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				got, e := c.ChunkSHA256(0)
				if e != nil || got != before {
					t.Error("concurrent value changed")
				}
			}
		}()
	}
	wg.Wait()
	large := filepath.Join(t.TempDir(), "oversize.cgf")
	f, e := os.Create(large)
	if e != nil {
		t.Fatal(e)
	}
	e = f.Truncate(MaxCGFBytes + 1)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = LoadCGF(large, string(bytes.Repeat([]byte{'0'}, 64))); !errors.Is(e, ErrCGF) {
		t.Fatal("byte budget")
	}
}

func FuzzCGF(f *testing.F) {
	f.Add(cgfTestFixture(0x744))
	f.Add(cgfTestFixture(0x745))
	f.Add([]byte("CryTek"))
	f.Fuzz(func(t *testing.T, b []byte) {
		c, e := parseCGFOwned(b)
		if e != nil {
			return
		}
		if c.ChunkCount() > MaxCGFChunks || c.InputBytes() > MaxCGFBytes {
			t.Fatal("budget")
		}
		var previous int32
		for i := 0; i < c.ChunkCount(); i++ {
			r, e := c.Chunk(i)
			if e != nil || uint64(r.Offset)+uint64(r.Size) > uint64(len(b)) || (i > 0 && r.ID <= previous) {
				t.Fatal("accepted invariant")
			}
			previous = r.ID
			got, e := c.CopyChunk(i)
			if e != nil || !bytes.Equal(got, b[r.Offset:r.Offset+r.Size]) {
				t.Fatal("payload")
			}
		}
	})
}
