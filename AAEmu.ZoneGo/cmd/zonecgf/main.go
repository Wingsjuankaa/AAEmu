// zonecgf reports a verified raw CGF directory, without interpreting physics.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type chunkReport struct {
	TableRow   uint32 `json:"table_row"`
	TypeRaw    string `json:"type_raw_hex"`
	VersionRaw string `json:"version_raw_hex"`
	Version    uint32 `json:"version_low31"`
	HighBit    bool   `json:"version_high_bit"`
	ID         int32  `json:"id"`
	Offset     uint32 `json:"offset"`
	Size       uint32 `json:"size"`
	SHA        string `json:"raw_sha256"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	path := flag.String("cgf", "", "read-only raw CGF 744/745 input")
	expected := flag.String("sha256", "", "required complete input SHA-256")
	flag.Parse()
	if *path == "" || *expected == "" || flag.NArg() != 0 {
		return fmt.Errorf("pass --cgf and --sha256")
	}
	c, err := geometry.LoadCGF(*path, *expected)
	if err != nil {
		return err
	}
	h := c.Header()
	out := struct {
		Schema     int           `json:"schema_version"`
		Profile    string        `json:"profile"`
		SHA        string        `json:"input_sha256"`
		Bytes      int           `json:"input_bytes"`
		Magic      string        `json:"magic_hex"`
		FileType   string        `json:"file_type_raw_hex"`
		Version    uint32        `json:"file_version"`
		Table      uint32        `json:"table_offset"`
		Count      int           `json:"chunk_count"`
		IndexBytes int           `json:"index_bytes"`
		Order      string        `json:"chunk_order"`
		Chunks     []chunkReport `json:"chunks"`
	}{Schema: 1, Profile: "raw-cgf-744-745-unique-ids", SHA: c.InputSHA256(), Bytes: c.InputBytes(), Magic: hex.EncodeToString(h.Magic[:]), FileType: fmt.Sprintf("%08x", h.FileType), Version: h.Version, Table: h.TableOffset, Count: c.ChunkCount(), IndexBytes: c.IndexBytes(), Order: "signed-id-ascending", Chunks: make([]chunkReport, 0, c.ChunkCount())}
	for i := 0; i < c.ChunkCount(); i++ {
		r, e := c.Chunk(i)
		if e != nil {
			return e
		}
		s, e := c.ChunkSHA256(i)
		if e != nil {
			return e
		}
		out.Chunks = append(out.Chunks, chunkReport{r.TableRow, fmt.Sprintf("%08x", r.TypeRaw), fmt.Sprintf("%08x", r.VersionRaw), r.Version(), r.VersionHighBit(), r.ID, r.Offset, r.Size, s})
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(out)
}
