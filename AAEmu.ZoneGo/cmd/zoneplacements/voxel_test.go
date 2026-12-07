package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func cliVoxelFixture(t *testing.T, hasCount bool, count int32) (*geometry.CompiledPlacements, []byte, [][]byte) {
	t.Helper()
	body := make([]byte, geometry.CompiledVoxelHeaderBytes)
	for i := range body {
		body[i] = byte(29*i + 17)
	}
	binary.LittleEndian.PutUint32(body[0x27:], 5)
	body[0x43] &= ^byte(0x20)
	var blocks [][]byte
	if hasCount {
		body[0x43] |= 0x20
		var word [4]byte
		binary.LittleEndian.PutUint32(word[:], uint32(count))
		body = append(body, word[:]...)
		for i := int32(0); i < count; i++ {
			n := 32769
			if i != 0 {
				n = 8193
			}
			b := make([]byte, n)
			for j := range b {
				b[j] = byte(31*j + 7*int(i))
			}
			binary.LittleEndian.PutUint32(word[:], uint32(n))
			body = append(body, word[:]...)
			body = append(body, b...)
			blocks = append(blocks, b)
		}
	}
	record := make([]byte, 4+len(body))
	binary.LittleEndian.PutUint32(record, 6)
	copy(record[4:], body)
	// A following valid cloud must remain outside the voxel extent/body view.
	cloud := make([]byte, 83)
	binary.LittleEndian.PutUint32(cloud, 14)
	binary.LittleEndian.PutUint32(cloud[4+0x4b:], 0xffffffff)
	record = append(record, cloud...)
	cell := make([]byte, 528+33+len(record))
	binary.LittleEndian.PutUint32(cell, 1)
	binary.LittleEndian.PutUint32(cell[264:], 1)
	binary.LittleEndian.PutUint32(cell[528:], 2)
	binary.LittleEndian.PutUint32(cell[528+28:], uint32(len(record)))
	copy(cell[561:], record)
	h := sha256.Sum256(cell)
	path := filepath.Join(t.TempDir(), "synthetic-voxel.dat")
	if e := os.WriteFile(path, cell, 0600); e != nil {
		t.Fatal(e)
	}
	c, e := geometry.LoadCompiledObjectCell(path, hex.EncodeToString(h[:]))
	if e != nil {
		t.Fatal(e)
	}
	p, e := geometry.IndexCompiledPlacementsVoxelArchiveLab(c)
	if e != nil {
		t.Fatal(e)
	}
	return p, body, blocks
}

func TestVoxelProjectionOpaqueHeaderBlockHashesAndCountPresence(t *testing.T) {
	for _, c := range []struct {
		has bool
		n   int32
	}{{false, 0}, {true, 0}, {true, -1}, {true, 2}} {
		p, body, blocks := cliVoxelFixture(t, c.has, c.n)
		m, e := p.Record(0)
		if e != nil {
			t.Fatal(e)
		}
		whole := sha256.Sum256(body)
		common := placementRow{m.Node, m.FileOffset, m.PayloadOffset, m.Kind, m.Bytes, hex.EncodeToString(whole[:])}
		var output bytes.Buffer
		w := bufio.NewWriterSize(&output, 31)
		if e = writeVoxelCloudRow(w, json.NewEncoder(w), p, 0, common, make([]byte, 32768)); e != nil {
			t.Fatal(e)
		}
		if e = w.Flush(); e != nil {
			t.Fatal(e)
		}
		var v struct {
			placementRow
			HeaderBytes uint32          `json:"fixed_header_bytes"`
			HeaderSHA   string          `json:"fixed_header_sha256"`
			Prefix      string          `json:"fixed_header_prefix128_hex"`
			HasCount    bool            `json:"has_block_count"`
			RawCount    json.RawMessage `json:"block_count_raw_i32"`
			Effective   uint32          `json:"block_count_effective"`
			Blocks      []struct {
				Index  uint32 `json:"index"`
				Length uint32 `json:"length_word_body_offset"`
				Offset uint32 `json:"body_offset"`
				Bytes  uint32 `json:"bytes"`
				SHA    string `json:"sha256"`
			} `json:"blocks"`
		}
		if e = json.Unmarshal(output.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		h := sha256.Sum256(body[:geometry.CompiledVoxelHeaderBytes])
		if v.placementRow != common || v.HeaderBytes != geometry.CompiledVoxelHeaderBytes || v.HeaderSHA != hex.EncodeToString(h[:]) || v.Prefix != hex.EncodeToString(body[:128]) || v.HasCount != c.has || len(v.Blocks) != len(blocks) || v.Effective != uint32(len(blocks)) {
			t.Fatal("voxel header/provenance/count")
		}
		if !c.has {
			if string(v.RawCount) != "null" {
				t.Fatal("absent count fabricated as zero")
			}
		} else {
			var n int32
			if e = json.Unmarshal(v.RawCount, &n); e != nil || n != c.n {
				t.Fatal("signed raw count", e)
			}
		}
		at := uint32(geometry.CompiledVoxelHeaderBytes + 4)
		for i, b := range blocks {
			got := v.Blocks[i]
			h := sha256.Sum256(b)
			if got.Index != uint32(i) || got.Length != at || got.Offset != at+4 || got.Bytes != uint32(len(b)) || got.SHA != hex.EncodeToString(h[:]) {
				t.Fatal("block descriptor/hash", i)
			}
			at += 4 + uint32(len(b))
		}
		view, e := p.RawBody(0)
		if e != nil || view.Bytes() != uint32(len(body)) {
			t.Fatal("voxel body borrowed following cloud", e)
		}
		if got, e := bodySpanSHA(view, 0, view.Bytes(), make([]byte, 31)); e != nil || got != common.RawSHA {
			t.Fatal("shared body chunk hash", e)
		}
		if _, e := bodySpanSHA(view, view.Bytes(), 1, make([]byte, 31)); !errors.Is(e, geometry.ErrCompiledPlacements) {
			t.Fatal("body span beyond record accepted", e)
		}
		m, e = p.Record(1)
		if e != nil || m.Kind != 14 || m.Bytes != 83 {
			t.Fatal("following cloud lost", e)
		}
	}
}

func TestVoxelCloudProjectionWriterFailureAndCloudBody(t *testing.T) {
	p, _, _ := cliVoxelFixture(t, true, 2)
	want := errors.New("synthetic voxel output failure")
	w := bufio.NewWriterSize(cliReferenceFailWriter{want}, 16)
	if e := writeVoxelCloudRow(w, json.NewEncoder(w), p, 0, placementRow{Kind: 6}, make([]byte, 31)); !errors.Is(e, want) {
		t.Fatal("voxel writer error lost", e)
	}
	var output bytes.Buffer
	w = bufio.NewWriter(&output)
	if e := writeVoxelCloudRow(w, json.NewEncoder(w), p, 1, placementRow{Kind: 14}, make([]byte, 31)); e != nil {
		t.Fatal(e)
	}
	if e := w.Flush(); e != nil {
		t.Fatal(e)
	}
	var v struct {
		Header   string `json:"fixed_header_hex"`
		Material int32  `json:"material_index_i32"`
	}
	if e := json.Unmarshal(output.Bytes(), &v); e != nil || len(v.Header) != 158 || v.Material != -1 {
		t.Fatal("cloud79/signed material", e)
	}
}
