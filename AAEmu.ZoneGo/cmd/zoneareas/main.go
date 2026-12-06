// zoneareas inspects an explicit four-section archived area profile only.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type pointReport struct {
	Count  int    `json:"count"`
	SHA    string `json:"raw_xyz_sha256"`
	Bounds any    `json:"archive_coordinate_bounds"`
}
type recordReport struct {
	Name struct {
		RawHex  string `json:"raw_hex"`
		Display string `json:"display_utf8_replacement"`
		Bytes   int    `json:"byte_count"`
	} `json:"name"`
	HasModifier  bool                   `json:"has_modifier"`
	Modifier     *geometry.AreaModifier `json:"modifier,omitempty"`
	RawHeader17  string                 `json:"raw_header_17_hex,omitempty"`
	RawScalars20 string                 `json:"raw_scalar_20_hex,omitempty"`
	Points       pointReport            `json:"points"`
	SHA          string                 `json:"raw_record_sha256"`
}
type sectionReport struct {
	Name    string         `json:"name"`
	Count   int            `json:"count"`
	Records []recordReport `json:"records"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	path := flag.String("areas", "", "read-only AreasMission v21/v22 file")
	expected := flag.String("sha256", "", "required complete input SHA-256")
	prefix := flag.Bool("prefix", false, "allow and report an UNKNOWN suffix after four sections")
	flag.Parse()
	if flag.NArg() != 0 || *path == "" || *expected == "" {
		return fmt.Errorf("pass --areas and --sha256; --prefix explicitly permits UNKNOWN suffix")
	}
	load := geometry.LoadAreaBlock
	mode := "strict-four-section-block"
	if *prefix {
		load = geometry.LoadAreaBlockPrefix
		mode = "four-section-prefix-with-unknown-remainder"
	}
	block, err := load(*path, *expected)
	if err != nil {
		return err
	}
	canonical := sha256.New()
	write := func(value any) error { return binary.Write(canonical, binary.LittleEndian, value) }
	if err = write(block.Version()); err != nil {
		return err
	}
	sections := make([]sectionReport, 0, 4)
	for section := geometry.AreaForbidden; section <= geometry.AreaForbiddenBoundary; section++ {
		count, e := block.SectionCount(section)
		if e != nil {
			return e
		}
		if err = write(uint32(count)); err != nil {
			return err
		}
		report := sectionReport{Name: section.String(), Count: count, Records: make([]recordReport, 0, count)}
		for row := 0; row < count; row++ {
			record, e := block.Record(section, row)
			if e != nil {
				return e
			}
			if err = write(uint32(len(record.Name))); err != nil {
				return err
			}
			canonical.Write([]byte(record.Name))
			result := recordReport{HasModifier: record.HasModifier}
			result.Name.RawHex = hex.EncodeToString([]byte(record.Name))
			result.Name.Display = record.Name
			result.Name.Bytes = len(record.Name)
			if record.HasModifier {
				m := record.Modifier
				result.Modifier = &m
				var header [17]byte
				binary.LittleEndian.PutUint64(header[:], m.MissionType.RawUint64())
				binary.LittleEndian.PutUint64(header[8:], m.WaypointConnections.RawUint64())
				header[16] = m.AlteredRaw
				result.RawHeader17 = hex.EncodeToString(header[:])
				canonical.Write(header[:])
				// Encode the floats as exact archived bits; include signed building ID.
				var scalars [20]byte
				for i, value := range [...]float32{m.Height, m.NodeAutoConnectDistance, m.MaxZ, m.MinZ} {
					bits := math.Float32bits(value)
					binary.LittleEndian.PutUint32(scalars[4*i:], bits)
				}
				binary.LittleEndian.PutUint32(scalars[16:], uint32(m.ArchiveBuildingID))
				result.RawScalars20 = hex.EncodeToString(scalars[:])
				canonical.Write(scalars[:])
				if err = write(m.LightRaw); err != nil {
					return err
				}
			}
			if err = write(uint32(record.PointCount)); err != nil {
				return err
			}
			for point := 0; point < record.PointCount; point++ {
				value, e := block.Point(section, row, point)
				if e != nil {
					return e
				}
				if err = write(value); err != nil {
					return err
				}
			}
			bounds, present, e := block.RecordBounds(section, row)
			if e != nil {
				return e
			}
			var coords any
			if present {
				coords = map[string][3]float32{"min": {bounds.Min.X, bounds.Min.Y, bounds.Min.Z}, "max": {bounds.Max.X, bounds.Max.Y, bounds.Max.Z}}
			}
			pointsSHA, e := block.PointsSHA256(section, row)
			if e != nil {
				return e
			}
			recordSHA, e := block.RecordSHA256(section, row)
			if e != nil {
				return e
			}
			result.Points = pointReport{Count: record.PointCount, SHA: pointsSHA, Bounds: coords}
			result.SHA = recordSHA
			report.Records = append(report.Records, result)
		}
		sections = append(sections, report)
	}
	canonicalSHA := hex.EncodeToString(canonical.Sum(nil))
	if canonicalSHA != block.PrefixSHA256() {
		return fmt.Errorf("all-accessor prefix re-encoding differs from input")
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Profile          string          `json:"profile"`
		Mode             string          `json:"mode"`
		InputPath        string          `json:"input_path"`
		InputSHA         string          `json:"input_sha256"`
		InputBytes       int             `json:"input_bytes"`
		Version          uint32          `json:"version"`
		Records          int             `json:"prefix_records"`
		Points           int             `json:"prefix_points"`
		Consumed         int             `json:"bytes_consumed"`
		Remaining        int             `json:"bytes_remaining"`
		RemainderSHA     string          `json:"opaque_remainder_sha256"`
		RemainderMeaning string          `json:"remainder_interpretation"`
		PrefixSHA        string          `json:"prefix_sha256"`
		CanonicalSHA     string          `json:"accessor_prefix_sha256"`
		Sections         []sectionReport `json:"sections"`
		FullSemantics    bool            `json:"full_file_semantics_parsed"`
		GameplayReady    bool            `json:"gameplay_ready"`
	}{Profile: "native-area-four-section-block-v1", Mode: mode, InputPath: *path, InputSHA: block.SHA256(), InputBytes: block.Bytes(), Version: block.Version(), Records: block.RecordCount(), Points: block.TotalPoints(), Consumed: block.PrefixBytes(), Remaining: block.RemainingBytes(), RemainderSHA: block.RemainderSHA256(), RemainderMeaning: "UNKNOWN", PrefixSHA: block.PrefixSHA256(), CanonicalSHA: canonicalSHA, Sections: sections})
}
