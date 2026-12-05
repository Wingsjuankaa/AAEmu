// Package catalog loads a bounded, immutable, shared columnar bundle.
// Format v1 is a partial data experiment, not a complete gameplay dependency set.
package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"unicode/utf8"
)

const MaxBytes = 128 * 1024 * 1024
const (
	Integer byte = 1
	Float   byte = 2
	Text    byte = 3
)

var ErrCatalog = errors.New("invalid ZoneGo catalog")

type Catalog struct {
	tables map[string]*Table
	pool   []byte
	size   int
}

type Table struct {
	name    string
	rows    int
	columns map[string]column
	pool    []byte
}

type column struct {
	kind        byte
	nulls, data []byte
}

type Value struct {
	Valid   bool    `json:"valid"`
	Kind    byte    `json:"kind"`
	Integer int64   `json:"integer"`
	Float   float64 `json:"float"`
	Text    string  `json:"text"`
}

// Load owns its backing bytes and never exposes writable storage to callers.
func Load(path, expectedSHA256 string) (*Catalog, error) {
	expected, err := hex.DecodeString(expectedSHA256)
	if err != nil || len(expected) != sha256.Size {
		return nil, fmt.Errorf("%w: expected SHA-256 required", ErrCatalog)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxBytes {
		return nil, fmt.Errorf("%w: file exceeds budget", ErrCatalog)
	}
	// One bounded allocation, avoiding ReadAll's growth/copy peak at startup.
	b := make([]byte, int(info.Size()))
	if _, err := io.ReadFull(f, b); err != nil {
		return nil, err
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("%w: input changed during load", ErrCatalog)
	}
	actual := sha256.Sum256(b)
	if !bytes.Equal(actual[:], expected) {
		return nil, fmt.Errorf("%w: SHA-256 mismatch", ErrCatalog)
	}
	return parse(b)
}

type cursor struct {
	data   []byte
	pos    int
	failed bool
}

func (r *cursor) take(n uint64) []byte {
	if n > uint64(len(r.data)-r.pos) {
		r.failed = true
		return nil
	}
	b := r.data[r.pos : r.pos+int(n)]
	r.pos += int(n)
	return b
}
func (r *cursor) number(n int) uint64 {
	b := r.take(uint64(n))
	if r.failed {
		return 0
	}
	switch n {
	case 1:
		return uint64(b[0])
	case 2:
		return uint64(binary.LittleEndian.Uint16(b))
	case 4:
		return uint64(binary.LittleEndian.Uint32(b))
	case 8:
		return binary.LittleEndian.Uint64(b)
	}
	r.failed = true
	return 0
}
func (r *cursor) text() string {
	b := r.take(r.number(2))
	if !utf8.Valid(b) || len(b) == 0 {
		r.failed = true
	}
	return string(b)
}

func parse(b []byte) (*Catalog, error) {
	if len(b) > MaxBytes {
		return nil, ErrCatalog
	}
	r := cursor{data: b}
	if !bytes.Equal(r.take(8), []byte("ZGCAT001")) {
		return nil, ErrCatalog
	}
	nTables := r.number(4)
	if nTables < 1 || nTables > 64 {
		return nil, ErrCatalog
	}
	c := &Catalog{tables: make(map[string]*Table), size: len(b)}
	var totalColumns uint64
	for range nTables {
		name := r.text()
		rows := r.number(4)
		nColumns := r.number(2)
		totalColumns += nColumns
		if r.failed || rows > 2_000_000 || nColumns < 1 || nColumns > 256 || totalColumns > 4096 {
			return nil, ErrCatalog
		}
		if _, exists := c.tables[name]; exists {
			return nil, ErrCatalog
		}
		t := &Table{name: name, rows: int(rows), columns: make(map[string]column)}
		for range nColumns {
			field := r.text()
			kind := byte(r.number(1))
			nNulls := r.number(4)
			if nNulls != (rows+7)/8 || kind < Integer || kind > Text {
				return nil, ErrCatalog
			}
			nulls := r.take(nNulls)
			nData := r.number(8)
			if nData != rows*8 {
				return nil, ErrCatalog
			}
			data := r.take(nData)
			if r.failed {
				return nil, ErrCatalog
			}
			if _, exists := t.columns[field]; exists {
				return nil, ErrCatalog
			}
			t.columns[field] = column{kind, nulls, data}
		}
		c.tables[name] = t
	}
	c.pool = r.take(r.number(8))
	if r.failed || r.pos != len(b) || !utf8.Valid(c.pool) {
		return nil, ErrCatalog
	}
	for _, t := range c.tables {
		t.pool = c.pool
		ids, exists := t.columns["id"]
		if !exists || ids.kind != Integer {
			return nil, ErrCatalog
		}
		var previous int64 = -1
		for i := 0; i < t.rows; i++ {
			id := int64(binary.LittleEndian.Uint64(ids.data[i*8:]))
			if ids.null(i) || id < 0 || id <= previous {
				return nil, ErrCatalog
			}
			previous = id
		}
		for _, col := range t.columns {
			for i := 0; i < t.rows; i++ {
				if col.null(i) {
					continue
				}
				v := col.data[i*8 : i*8+8]
				if col.kind == Text {
					offset := uint64(binary.LittleEndian.Uint32(v))
					size := uint64(binary.LittleEndian.Uint32(v[4:]))
					if offset+size > uint64(len(c.pool)) || !utf8.Valid(c.pool[offset:offset+size]) {
						return nil, ErrCatalog
					}
				} else if col.kind == Float {
					value := math.Float64frombits(binary.LittleEndian.Uint64(v))
					if math.IsNaN(value) || math.IsInf(value, 0) {
						return nil, ErrCatalog
					}
				}
			}
		}
	}
	return c, nil
}

func (c *Catalog) Table(name string) (*Table, bool) { t, ok := c.tables[name]; return t, ok }
func (c *Catalog) Bytes() int                       { return c.size }
func (c *Catalog) Tables() []string {
	names := make([]string, 0, len(c.tables))
	for name := range c.tables {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
func (t *Table) Rows() int { return t.rows }
func (t *Table) Columns() []string {
	names := make([]string, 0, len(t.columns))
	for name := range t.columns {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
func (c column) null(row int) bool { return c.nulls[row/8]&(1<<uint(row%8)) != 0 }

func (t *Table) FindID(id int64) (int, bool) {
	col := t.columns["id"]
	i := sort.Search(t.rows, func(i int) bool { return int64(binary.LittleEndian.Uint64(col.data[i*8:])) >= id })
	return i, i < t.rows && int64(binary.LittleEndian.Uint64(col.data[i*8:])) == id
}

func (t *Table) Get(row int, name string) (Value, error) {
	col, exists := t.columns[name]
	if row < 0 || row >= t.rows || !exists {
		return Value{}, ErrCatalog
	}
	value := Value{Valid: !col.null(row), Kind: col.kind}
	if !value.Valid {
		return value, nil
	}
	b := col.data[row*8 : row*8+8]
	switch col.kind {
	case Integer:
		value.Integer = int64(binary.LittleEndian.Uint64(b))
	case Float:
		value.Float = math.Float64frombits(binary.LittleEndian.Uint64(b))
	case Text:
		offset, size := int(binary.LittleEndian.Uint32(b)), int(binary.LittleEndian.Uint32(b[4:]))
		value.Text = string(t.pool[offset : offset+size])
	}
	return value, nil
}
