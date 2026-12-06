// Package placement reads bounded, immutable npc_spawners.g scene data. Polygon
// vertices and triangle records are geometry, never additional NPC placements.
package placement

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

const MaxBytes = 16 * 1024 * 1024

var ErrScene = errors.New("invalid or unsupported NPC placement scene")

type Vec3 struct{ X, Y, Z float32 }
type Point struct {
	Position Vec3
	Heading  float32
}
type Triangle struct {
	A, B, C Vec3
	Rate    float32
}
type Path struct {
	Name  string
	Point int32
}
type Placement struct {
	ID, SpawnerType                                                            uint32
	RoamingArea                                                                string // Shipped data uses both numeric-looking IDs and named references.
	PointStart, PointCount, TriangleStart, TriangleCount, PathStart, PathCount uint32
	Area, HasRoamingArea                                                       bool
}
type reference struct{ id, row uint32 }
type combatReference struct {
	row  uint32
	name string
}
type Scene struct {
	placements  []Placement
	points      []Point
	triangles   []Triangle
	paths       []Path
	index       []reference
	combatAreas []combatReference // Rare metadata; no new string field on every placement.
}

func Load(path, sha string) (*Scene, error) {
	raw, err := asset.Read(path, sha, MaxBytes)
	if err != nil {
		return nil, err
	}
	return parse(raw)
}
func (s *Scene) Count() int         { return len(s.placements) }
func (s *Scene) PointCount() int    { return len(s.points) }
func (s *Scene) TriangleCount() int { return len(s.triangles) }
func (s *Scene) PathCount() int     { return len(s.paths) }
func (s *Scene) LogicalBytes() int {
	return len(s.placements)*56 + len(s.points)*16 + len(s.triangles)*40 + len(s.index)*8 + len(s.paths)*24 + len(s.combatAreas)*24
}
func (s *Scene) CombatAreaCount() int { return len(s.combatAreas) }
func (s *Scene) CombatArea(row int) (string, bool) {
	i := sort.Search(len(s.combatAreas), func(i int) bool { return int(s.combatAreas[i].row) >= row })
	if row < 0 || i == len(s.combatAreas) || int(s.combatAreas[i].row) != row {
		return "", false
	}
	return s.combatAreas[i].name, true
}
func (s *Scene) Placement(row int) (Placement, bool) {
	if row < 0 || row >= len(s.placements) {
		return Placement{}, false
	}
	return s.placements[row], true
}
func (s *Scene) Point(row int) (Point, bool) {
	if row < 0 || row >= len(s.points) {
		return Point{}, false
	}
	return s.points[row], true
}
func (s *Scene) Triangle(row int) (Triangle, bool) {
	if row < 0 || row >= len(s.triangles) {
		return Triangle{}, false
	}
	return s.triangles[row], true
}
func (s *Scene) Path(row int) (Path, bool) {
	if row < 0 || row >= len(s.paths) {
		return Path{}, false
	}
	return s.paths[row], true
}
func (s *Scene) Find(id uint32) (Placement, bool) {
	row, ok := s.FindRow(id)
	if !ok {
		return Placement{}, false
	}
	return s.Placement(row)
}

// FindRow reuses the scene's immutable ID index; consumers need not duplicate it.
func (s *Scene) FindRow(id uint32) (int, bool) {
	i := sort.Search(len(s.index), func(i int) bool { return s.index[i].id >= id })
	if i == len(s.index) || s.index[i].id != id {
		return 0, false
	}
	return int(s.index[i].row), true
}
func number(text string) (float32, error) {
	f, err := strconv.ParseFloat(text, 32)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, ErrScene
	}
	return float32(f), nil
}
func unsigned(text string) (uint32, error) {
	n, err := strconv.ParseUint(text, 10, 32)
	if err != nil {
		return 0, ErrScene
	}
	return uint32(n), nil
}
func vector(tokens []string) (Vec3, error) {
	if len(tokens) != 9 || tokens[1] != "(" || tokens[2] != "x" || tokens[4] != "y" || tokens[6] != "z" || tokens[8] != ")" || !strings.HasSuffix(tokens[3], ",") || !strings.HasSuffix(tokens[5], ",") {
		return Vec3{}, ErrScene
	}
	x, e := number(strings.TrimSuffix(tokens[3], ","))
	if e != nil {
		return Vec3{}, e
	}
	y, e := number(strings.TrimSuffix(tokens[5], ","))
	if e != nil {
		return Vec3{}, e
	}
	z, e := number(tokens[7])
	return Vec3{x, y, z}, e
}

func parse(raw []byte) (*Scene, error) {
	if len(raw) == 0 || len(raw) > MaxBytes || !utf8.Valid(raw) {
		return nil, ErrScene
	}
	s := &Scene{}
	var current Placement
	var combatArea string
	fields := uint16(0)
	section, record := "", ""
	recordFields := byte(0)
	var point Point
	var triangle Triangle
	started := false
	finishRecord := func() error {
		switch record {
		case "point":
			if recordFields != 3 || len(s.points) >= 1_000_000 {
				return ErrScene
			}
			s.points = append(s.points, point)
		case "triInfo":
			if recordFields != 15 || len(s.triangles) >= 262144 {
				return ErrScene
			}
			s.triangles = append(s.triangles, triangle)
		}
		record = ""
		recordFields = 0
		return nil
	}
	finishPlacement := func() error {
		if !started {
			return nil
		}
		if len(s.placements) >= 65536 {
			return ErrScene
		}
		if err := finishRecord(); err != nil {
			return err
		}
		if fields&15 != 15 {
			return ErrScene
		}
		current.PointCount = uint32(len(s.points)) - current.PointStart
		current.TriangleCount = uint32(len(s.triangles)) - current.TriangleStart
		current.PathCount = uint32(len(s.paths)) - current.PathStart
		if current.PointCount == 0 || (!current.Area && current.TriangleCount != 0) || current.Area && current.TriangleCount == 0 {
			return ErrScene
		}
		if fields&128 != 0 {
			s.combatAreas = append(s.combatAreas, combatReference{uint32(len(s.placements)), combatArea})
		}
		s.placements = append(s.placements, current)
		return nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 4096)
	lineNo := 0
	indentUnit := 0 // Shipped scenes use either one or four spaces per level.
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		if strings.ContainsAny(line, "\t\x00") {
			return nil, fmt.Errorf("%w: line %d", ErrScene, lineNo)
		}
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent > 0 {
			if indentUnit == 0 {
				if indent != 1 && indent != 4 {
					return nil, fmt.Errorf("%w: line %d", ErrScene, lineNo)
				}
				indentUnit = indent
			}
			if indent%indentUnit != 0 {
				return nil, fmt.Errorf("%w: line %d", ErrScene, lineNo)
			}
			indent = indent / indentUnit * 4
		}
		tokens := strings.Fields(trim)
		fail := func() (*Scene, error) { return nil, fmt.Errorf("%w: line %d", ErrScene, lineNo) }
		if indent <= 8 {
			if err := finishRecord(); err != nil {
				return fail()
			}
		}
		if indent == 0 {
			if trim != "spawner" || len(s.placements) >= 65536 {
				return fail()
			}
			if err := finishPlacement(); err != nil {
				return fail()
			}
			current = Placement{PointStart: uint32(len(s.points)), TriangleStart: uint32(len(s.triangles)), PathStart: uint32(len(s.paths))}
			fields = 0
			combatArea = ""
			section = ""
			started = true
			continue
		}
		if !started {
			return fail()
		}
		if indent == 4 {
			if len(tokens) == 1 {
				var bit uint16
				switch trim {
				case "points":
					bit = 8
				case "triInfos":
					bit = 32
				case "paths":
					bit = 64
				default:
					return fail()
				}
				if fields&bit != 0 {
					return fail()
				}
				fields |= bit
				section = trim
				continue
			}
			if len(tokens) != 2 || section != "" {
				return fail()
			}
			var bit uint16
			var err error
			switch tokens[0] {
			case "spawnerId":
				bit = 1
				current.ID, err = unsigned(tokens[1])
			case "spawnAreaType":
				bit = 2
				if tokens[1] != "point" && tokens[1] != "area" {
					return fail()
				}
				current.Area = tokens[1] == "area"
			case "spawnerType":
				bit = 4
				current.SpawnerType, err = unsigned(tokens[1])
			case "roamingArea":
				bit = 16
				if len(tokens[1]) > 255 {
					return fail()
				}
				current.RoamingArea = tokens[1]
				current.HasRoamingArea = true
			case "combatArea":
				bit = 128
				if len(tokens[1]) > 255 {
					return fail()
				}
				combatArea = tokens[1]
			default:
				return fail()
			}
			if err != nil || fields&bit != 0 {
				return fail()
			}
			fields |= bit
			continue
		}
		if indent == 8 {
			if section == "points" && trim == "point" {
				record = "point"
				point = Point{}
				continue
			}
			if section == "triInfos" && trim == "triInfo" {
				record = "triInfo"
				triangle = Triangle{}
				continue
			}
			if section == "paths" && len(tokens) == 7 && tokens[0] == "path" && tokens[1] == "(" && tokens[2] == "pathName" && strings.HasSuffix(tokens[3], ",") && tokens[4] == "pointNo" && tokens[6] == ")" {
				name := strings.TrimSuffix(tokens[3], ",")
				n, err := strconv.ParseInt(tokens[5], 10, 32)
				if err != nil || len(name) == 0 || len(name) > 255 {
					return fail()
				}
				s.paths = append(s.paths, Path{name, int32(n)})
				if len(s.paths) > 65536 {
					return fail()
				}
				continue
			}
			return fail()
		}
		if indent != 12 || record == "" {
			return fail()
		}
		var bit byte
		var err error
		if record == "point" {
			switch tokens[0] {
			case "pos":
				bit = 1
				point.Position, err = vector(tokens)
			case "zRot":
				bit = 2
				if len(tokens) != 2 {
					return fail()
				}
				point.Heading, err = number(tokens[1])
			default:
				return fail()
			}
		} else {
			switch tokens[0] {
			case "v1":
				bit = 1
				triangle.A, err = vector(tokens)
			case "v2":
				bit = 2
				triangle.B, err = vector(tokens)
			case "v3":
				bit = 4
				triangle.C, err = vector(tokens)
			case "areaRate":
				bit = 8
				if len(tokens) != 2 {
					return fail()
				}
				triangle.Rate, err = number(tokens[1])
			default:
				return fail()
			}
		}
		if err != nil || recordFields&bit != 0 {
			return fail()
		}
		recordFields |= bit
		if len(s.points) > 1_000_000 || len(s.triangles) > 262144 {
			return fail()
		}
	}
	if scanner.Err() != nil {
		return nil, ErrScene
	}
	if err := finishPlacement(); err != nil {
		return nil, err
	}
	if len(s.placements) == 0 {
		return nil, ErrScene
	}
	s.index = make([]reference, len(s.placements))
	for row, p := range s.placements {
		s.index[row] = reference{p.ID, uint32(row)}
	}
	sort.Slice(s.index, func(i, j int) bool { return s.index[i].id < s.index[j].id })
	for i, r := range s.index {
		if r.id == 0 || i > 0 && s.index[i-1].id == r.id {
			return nil, ErrScene
		}
	}
	return s, nil
}
