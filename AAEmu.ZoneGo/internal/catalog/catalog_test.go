package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/synthetic.zgpack")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPythonCompilerExactValuesAndSharedCatalog(t *testing.T) {
	c, err := parse(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	table, ok := c.Table("npcs")
	if !ok || table.Rows() != 2 {
		t.Fatal("missing table/rows")
	}
	row, ok := table.FindID(5000)
	if !ok || row != 1 {
		t.Fatal("id lookup")
	}
	integer, err := table.Get(row, "optional")
	if err != nil || !integer.Valid || integer.Integer != -9007199254740993 {
		t.Fatalf("integer precision: %+v %v", integer, err)
	}
	missing, err := table.Get(0, "optional")
	if err != nil || missing.Valid {
		t.Fatal("null became a default value")
	}
	name, err := table.Get(row, "name")
	if err != nil || name.Text != "NPC de prueba ñ" {
		t.Fatal("UTF-8 changed")
	}
	aggression, err := table.Get(row, "aggression")
	if err != nil || aggression.Text != "t" || aggression.Kind != Text {
		t.Fatal("storage boolean coerced")
	}
	scale, err := table.Get(row, "scale")
	if err != nil || scale.Float != 2.5 {
		t.Fatal("float changed")
	}
	if _, ok := table.FindID(2); ok {
		t.Fatal("missing ID invented")
	}
	for _, r := range []int{-1, 2} {
		if _, err := table.Get(r, "id"); err == nil {
			t.Fatal("invalid row accepted")
		}
	}
	if _, err := table.Get(0, "absent"); err == nil {
		t.Fatal("missing column invented")
	}
	// Logical contexts point to the same immutable catalog; they do not reload it.
	contexts := make([]*Catalog, 16)
	for i := range contexts {
		contexts[i] = c
	}
	for _, instance := range contexts {
		shared, _ := instance.Table("npcs")
		if shared != table {
			t.Fatal("catalog duplicated")
		}
	}
}

func TestRejectTruncationAndBadPoolOffsets(t *testing.T) {
	b := fixture(t)
	for i := 0; i < len(b); i++ {
		if _, err := parse(b[:i]); err == nil {
			t.Fatalf("accepted truncated %d", i)
		}
	}
	if _, err := parse(append(append([]byte{}, b...), 0)); err == nil {
		t.Fatal("accepted surplus")
	}
	bad := append([]byte{}, b...)
	c, err := parse(bad)
	if err != nil {
		t.Fatal(err)
	}
	table, _ := c.Table("npcs")
	column := table.columns["name"]
	binary.LittleEndian.PutUint32(column.data[:4], 0xffffffff)
	if _, err := parse(bad); err == nil {
		t.Fatal("out-of-range string pool accepted")
	}
	bad = append([]byte{}, b...)
	c, _ = parse(bad)
	table, _ = c.Table("npcs")
	column = table.columns["id"]
	copy(column.data[8:16], column.data[:8])
	if _, err := parse(bad); err == nil {
		t.Fatal("duplicate ID accepted")
	}
}

func TestFileLoaderRequiresExpectedHashAndBounds(t *testing.T) {
	b := fixture(t)
	path := filepath.Join(t.TempDir(), "catalog.zgpack")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(b)
	expected := hex.EncodeToString(digest[:])
	if c, err := Load(path, expected); err != nil || c.Bytes() != len(b) {
		t.Fatalf("load: %v", err)
	}
	for _, bad := range []string{"", "x", string(bytes.Repeat([]byte{'0'}, 64))} {
		if _, err := Load(path, bad); err == nil {
			t.Fatal("unverified input accepted")
		}
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	// Sparse file checks the pre-allocation size guard without writing 128 MiB.
	if err := file.Truncate(MaxBytes + 1); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path, expected); err == nil {
		t.Fatal("oversize file accepted")
	}
}

func FuzzCatalog(f *testing.F) {
	valid, err := os.ReadFile("testdata/synthetic.zgpack")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(valid)
	f.Add([]byte("ZGCAT001\x00\x00\x00\x00"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		c, err := parse(b)
		if err != nil {
			return
		}
		if c.Bytes() != len(b) || !bytes.HasPrefix(b, []byte("ZGCAT001")) {
			t.Fatal("invalid catalog accepted")
		}
		for _, name := range c.Tables() {
			table, _ := c.Table(name)
			if table.Rows() > 0 {
				for _, column := range table.Columns() {
					if _, err := table.Get(0, column); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	})
}
