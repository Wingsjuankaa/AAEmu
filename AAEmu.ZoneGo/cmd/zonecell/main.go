// zonecell projects raw compiled-cell framing; it never instantiates objects.
package main

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func run() error {
	path := flag.String("cell", "", "compiled object.dat file")
	sha := flag.String("sha256", "", "required expected SHA256")
	flag.Parse()
	if *path == "" || *sha == "" || flag.NArg() != 0 {
		return fmt.Errorf("use --cell and --sha256")
	}
	c, err := geometry.LoadCompiledObjectCell(*path, *sha)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(os.Stdout)
	e := json.NewEncoder(w)
	// Stream each row rather than retaining a second complete JSON projection.
	if _, err = fmt.Fprintf(w, "{\"schema_version\":1,\"profile\":\"compiled-cell-raw-framing-v2\",\"input_sha256\":%q,\"input_bytes\":%d,\"index_bytes\":%d,\"collision_queries_enabled\":false,\"tables\":[", c.InputSHA256(), c.InputBytes(), c.IndexBytes()); err != nil {
		return err
	}
	for table := geometry.CompiledCellStatObjects; table <= geometry.CompiledCellMaterials; table++ {
		if table != 0 {
			if _, err = w.WriteString(","); err != nil {
				return err
			}
		}
		n, _ := c.NameCount(table)
		if _, err = fmt.Fprintf(w, "{\"row_count\":%d,\"raw_records_hex\":[", n); err != nil {
			return err
		}
		for row := 0; row < n; row++ {
			if row != 0 {
				if _, err = w.WriteString(","); err != nil {
					return err
				}
			}
			name, err := c.NameRaw(table, row)
			if err != nil {
				return err
			}
			if err = e.Encode(hex.EncodeToString(name[:])); err != nil {
				return err
			}
		}
		if _, err = w.WriteString("]}"); err != nil {
			return err
		}
	}
	if _, err = w.WriteString("],\"nodes\":["); err != nil {
		return err
	}
	for row := 0; row < c.NodeCount(); row++ {
		if row != 0 {
			if _, err = w.WriteString(","); err != nil {
				return err
			}
		}
		n, err := c.Node(row)
		if err != nil {
			return err
		}
		hash, err := c.PayloadSHA256(row)
		if err != nil {
			return err
		}
		v := struct {
			Row           int       `json:"row"`
			Parent        int32     `json:"parent"`
			Slot          int8      `json:"slot"`
			Depth         uint8     `json:"depth"`
			Offset        uint32    `json:"offset"`
			Bounds        [6]uint32 `json:"bounds_bits"`
			PayloadOffset uint32    `json:"payload_offset"`
			PayloadBytes  uint32    `json:"payload_bytes"`
			PayloadSHA    string    `json:"payload_sha256"`
			Mask          uint8     `json:"children_mask"`
		}{row, n.Parent, n.ChildSlot, n.Depth, n.HeaderOffset, n.BoundsBits, n.PayloadOffset, n.PayloadBytes, hash, n.ChildrenMask}
		if err = e.Encode(v); err != nil {
			return err
		}
	}
	if _, err = w.WriteString("]}\n"); err != nil {
		return err
	}
	return w.Flush()
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
