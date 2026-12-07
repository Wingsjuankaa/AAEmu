package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func cliReferenceFixture(t *testing.T, water bool) (*geometry.CompiledPlacements, []byte) {
	t.Helper()
	header, kind, count := 63, uint32(13), 4001
	if water {
		header, kind, count = 119, 11, 3001
	}
	body := make([]byte, header+count*12)
	for i := range body {
		body[i] = byte(i*37 + 11)
	}
	put := func(at int, v uint32) { binary.LittleEndian.PutUint32(body[at:], v) }
	if water {
		body[0x27] = 3
		put(0x33, 0)
		put(0x67, 2000)
		put(0x73, 1001)
	} else {
		put(0x27, uint32(count))
		put(0x3b, 0xff000000)
	}
	// The projection must preserve non-finite/signed-zero bit patterns; it
	// never converts these words to JSON floating point or a runtime shape.
	for i := 0; i < count; i++ {
		put(header+12*i, 0x7fc12345)
		put(header+12*i+4, 0x80000000)
		put(header+12*i+8, uint32(i))
	}
	record := make([]byte, 4+len(body))
	binary.LittleEndian.PutUint32(record, kind)
	copy(record[4:], body)
	cell := make([]byte, 8+520+33+len(record))
	binary.LittleEndian.PutUint32(cell, 1)
	binary.LittleEndian.PutUint32(cell[264:], 1)
	binary.LittleEndian.PutUint32(cell[528:], 2)
	binary.LittleEndian.PutUint32(cell[528+28:], uint32(len(record)))
	copy(cell[561:], record)
	h := sha256.Sum256(cell)
	path := filepath.Join(t.TempDir(), "synthetic-object.dat")
	if e := os.WriteFile(path, cell, 0600); e != nil {
		t.Fatal(e)
	}
	c, e := geometry.LoadCompiledObjectCell(path, hex.EncodeToString(h[:]))
	if e != nil {
		t.Fatal(e)
	}
	p, e := geometry.IndexCompiledPlacementsWaterRoadLab(c)
	if e != nil {
		t.Fatal(e)
	}
	return p, body
}

func TestReferenceProjectionHashesLargeBodiesAndStreamsAllPoints(t *testing.T) {
	for _, water := range []bool{false, true} {
		p, body := cliReferenceFixture(t, water)
		want := sha256.Sum256(body)
		for _, n := range []int{1, 31, 32 * 1024} {
			got, e := rawSHA(p, 0, make([]byte, n))
			if e != nil || got != hex.EncodeToString(want[:]) {
				t.Fatal("bounded hash changed body", water, n, e)
			}
		}
		if _, e := rawSHA(p, 0, nil); !errors.Is(e, io.ErrShortBuffer) {
			t.Fatal(e)
		}
		if _, e := rawSHA(p, -1, make([]byte, 31)); !errors.Is(e, geometry.ErrCompiledPlacements) {
			t.Fatal(e)
		}
		m, e := p.Record(0)
		if e != nil {
			t.Fatal(e)
		}
		var output bytes.Buffer
		w := bufio.NewWriterSize(&output, 31)
		common := placementRow{m.Node, m.FileOffset, m.PayloadOffset, m.Kind, m.Bytes, hex.EncodeToString(want[:])}
		if e = writeWaterRoadRow(w, json.NewEncoder(w), p, 0, common); e != nil {
			t.Fatal(e)
		}
		if e = w.Flush(); e != nil {
			t.Fatal(e)
		}
		var projection struct {
			placementRow
			Header      string        `json:"fixed_header_hex"`
			Offsets     []uint32      `json:"point_stream_body_offsets"`
			Points      [][][3]uint32 `json:"point_streams_bits"`
			RoadCount   int32         `json:"point_count_raw_i32"`
			WaterCounts [2]uint32     `json:"point_counts_u32"`
		}
		if e = json.Unmarshal(output.Bytes(), &projection); e != nil {
			t.Fatal(e)
		}
		header, counts := 63, []int{4001}
		if water {
			header, counts = 119, []int{2000, 1001}
		}
		if projection.placementRow != common || projection.Header != hex.EncodeToString(body[:header]) || len(projection.Points) != len(counts) || len(projection.Offsets) != len(counts) {
			t.Fatal("header/common projection")
		}
		at := header
		for s, n := range counts {
			if len(projection.Points[s]) != n || projection.Offsets[s] != uint32(at) {
				t.Fatal("stream count/offset")
			}
			for i, point := range projection.Points[s] {
				for k, word := range point {
					if word != binary.LittleEndian.Uint32(body[at+12*i+4*k:]) {
						t.Fatal("point bit pattern", s, i, k)
					}
				}
			}
			at += 12 * n
		}
		if at != len(body) {
			t.Fatal("projection omitted body tail")
		}
		if water && projection.WaterCounts != ([2]uint32{2000, 1001}) || !water && projection.RoadCount != 4001 {
			t.Fatal("raw point counts")
		}
	}
}

type cliReferenceFailWriter struct{ err error }

func (w cliReferenceFailWriter) Write([]byte) (int, error) { return 0, w.err }

func TestReferenceProjectionPropagatesWriterFailure(t *testing.T) {
	p, _ := cliReferenceFixture(t, true)
	m, _ := p.Record(0)
	want := errors.New("synthetic output failure")
	w := bufio.NewWriterSize(cliReferenceFailWriter{want}, 16)
	if e := writeWaterRoadRow(w, json.NewEncoder(w), p, 0, placementRow{Kind: m.Kind}); !errors.Is(e, want) {
		t.Fatal("write error lost", e)
	}
}
