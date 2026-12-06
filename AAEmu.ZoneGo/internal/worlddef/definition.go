// Package worlddef shares a minimal immutable world definition across logical
// Zones. It does not retain cells/sectors or infer native mode from isInstance.
package worlddef

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"sort"
	"strconv"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const MaxBytes = 4 << 20
const MaxZones = 4096

var ErrDefinition = errors.New("invalid or unsupported source world definition")

type Mode byte

const (
	NonDedicated   Mode = 1
	DedicatedLocal Mode = 2
	DedicatedMain  Mode = 3
)

type Summary struct {
	Name        string
	Mode        Mode
	XMLInstance uint32
	Zones       int
}

type Definition struct {
	name        string
	xmlInstance uint32
	zones       []uint32
}

func Load(path, expectedSHA256 string) (*Definition, error) {
	raw, err := asset.Read(path, expectedSHA256, MaxBytes)
	if err != nil {
		return nil, err
	}
	return Decode(raw)
}

// Mode follows r575 ZoneClient Init RVA 0x3654B0, dedicate SHA256
// 8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a.
// Accepted source names are canonical lowercase ASCII; comparison case variants
// are outside this parser's contract. The XML instance flag is independent.
func (d *Definition) Mode(dedicated bool) Mode {
	if !dedicated {
		return NonDedicated
	}
	if d.name == "main_world" {
		return DedicatedMain
	}
	return DedicatedLocal
}

func (d *Definition) Summary(dedicated bool) Summary {
	return Summary{d.name, d.Mode(dedicated), d.xmlInstance, len(d.zones)}
}

func (d *Definition) ContainsZone(id uint32) bool {
	i := sort.Search(len(d.zones), func(i int) bool { return d.zones[i] >= id })
	return i < len(d.zones) && d.zones[i] == id
}

func attr(element xml.StartElement, name string) (string, bool) {
	value, found := "", false
	for _, a := range element.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			if found {
				return "", false
			}
			value, found = a.Value, true
		}
	}
	return value, found
}

func canonicalName(name string) bool {
	if len(name) == 0 || len(name) > 128 {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

// Decode streams through geometry XML, retaining only its name, independent
// XML flag and sorted Zone keys. It bounds depth/size/count and rejects partial,
// duplicate or multiple-root input before publishing a definition.
func Decode(raw []byte) (*Definition, error) {
	if len(raw) == 0 || len(raw) > MaxBytes {
		return nil, ErrDefinition
	}
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	d := &Definition{}
	depth, lists := 0, 0
	rootSeen, finished, inList := false, false, false
	seen := map[uint32]bool{}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ErrDefinition
		}
		switch value := token.(type) {
		case xml.Directive:
			return nil, ErrDefinition
		case xml.StartElement:
			depth++
			if depth > 32 || finished {
				return nil, ErrDefinition
			}
			if len(value.Attr) > 64 {
				return nil, ErrDefinition
			}
			for i, a := range value.Attr {
				for _, prior := range value.Attr[:i] {
					if a.Name == prior.Name {
						return nil, ErrDefinition
					}
				}
			}
			if depth == 1 {
				if rootSeen || value.Name.Space != "" || value.Name.Local != "World" {
					return nil, ErrDefinition
				}
				rootSeen = true
				name, ok := attr(value, "name")
				if !ok || !canonicalName(name) {
					return nil, ErrDefinition
				}
				d.name = name
				if flag, ok := attr(value, "isInstance"); ok {
					n, err := strconv.ParseUint(flag, 10, 32)
					if err != nil {
						return nil, ErrDefinition
					}
					d.xmlInstance = uint32(n)
				}
			}
			if depth == 2 && value.Name.Space == "" && value.Name.Local == "ZoneList" {
				lists++
				if lists != 1 {
					return nil, ErrDefinition
				}
				inList = true
			}
			if depth == 3 && inList && value.Name.Space == "" && value.Name.Local == "Zone" {
				id, ok := attr(value, "id")
				n, err := strconv.ParseUint(id, 10, 32)
				if !ok || err != nil || n == 0 || seen[uint32(n)] || len(d.zones) == MaxZones {
					return nil, ErrDefinition
				}
				seen[uint32(n)] = true
				d.zones = append(d.zones, uint32(n))
			}
		case xml.EndElement:
			if depth == 2 && value.Name.Space == "" && value.Name.Local == "ZoneList" {
				inList = false
			}
			depth--
			if depth == 0 {
				finished = true
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(value)) != 0 {
				return nil, ErrDefinition
			}
		}
	}
	if !rootSeen || !finished || depth != 0 || lists != 1 || len(d.zones) == 0 {
		return nil, ErrDefinition
	}
	sort.Slice(d.zones, func(i, j int) bool { return d.zones[i] < d.zones[j] })
	return d, nil
}
