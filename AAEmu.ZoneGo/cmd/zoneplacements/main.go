// zoneplacements projects archived type-1/9 records without instantiating them.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

type placementRow struct {
	Node          uint32 `json:"node"`
	Offset        uint32 `json:"offset"`
	PayloadOffset uint32 `json:"payload_relative_offset"`
	Kind          uint32 `json:"kind"`
	Bytes         uint32 `json:"bytes"`
	RawSHA        string `json:"raw_sha256"`
}

func run() error {
	path := flag.String("cell", "", "compiled object.dat file")
	sha := flag.String("sha256", "", "required expected SHA256")
	vegetation := flag.Bool("allow-vegetation-references", false, "include archived type2 global-group references; no model binding or collider")
	waterRoad := flag.Bool("allow-water-road-references", false, "include archived type2/11/13 references and raw point streams; no water/road geometry queries")
	voxelArchive := flag.Bool("allow-voxel-archive", false, "include type6 archived skip-v5 blocks and type14 raw references; active voxel loader and geometry queries remain unknown")
	flag.Parse()
	if *path == "" || *sha == "" || flag.NArg() != 0 {
		return fmt.Errorf("use --cell and --sha256")
	}
	c, err := geometry.LoadCompiledObjectCell(*path, *sha)
	if err != nil {
		return err
	}
	index := geometry.IndexCompiledPlacements
	if *vegetation {
		index = geometry.IndexCompiledPlacementsVegetationLab
	}
	if *waterRoad {
		index = geometry.IndexCompiledPlacementsWaterRoadLab
	}
	if *voxelArchive {
		index = geometry.IndexCompiledPlacementsVoxelArchiveLab
	}
	p, err := index(c)
	if err != nil {
		return err
	}
	brushes, decals, vegetations, waters, roads := 0, 0, 0, 0, 0
	voxels, clouds := 0, 0
	for row := 0; row < p.RecordCount(); row++ {
		m, _ := p.Record(row)
		if m.Kind == geometry.CompiledPlacementBrush {
			brushes++
		} else if m.Kind == geometry.CompiledPlacementDecal {
			decals++
		} else if m.Kind == geometry.CompiledPlacementVegetation {
			vegetations++
		} else if m.Kind == geometry.CompiledPlacementWaterVolume {
			waters++
		} else if m.Kind == geometry.CompiledPlacementRoad {
			roads++
		} else if m.Kind == geometry.CompiledPlacementVoxel {
			voxels++
		} else if m.Kind == geometry.CompiledPlacementDistanceCloud {
			clouds++
		}
	}
	w := bufio.NewWriter(os.Stdout)
	e := json.NewEncoder(w)
	profile, extra := "compiled-placement-records-types-1-9-v1", ""
	if *vegetation {
		profile = "compiled-placement-records-types-1-2-9-reference-lab-v1"
		extra = fmt.Sprintf(",\"vegetation_count\":%d,\"global_group_bindings_resolved\":false", vegetations)
	}
	if *waterRoad {
		profile = "compiled-placement-records-types-1-2-9-11-13-reference-lab-v1"
		extra = fmt.Sprintf(",\"vegetation_count\":%d,\"water_volume_count\":%d,\"road_count\":%d,\"global_group_bindings_resolved\":false,\"water_road_geometry_queries_enabled\":false", vegetations, waters, roads)
	}
	if *voxelArchive {
		profile = "compiled-placement-records-types-1-2-6-9-11-13-14-voxel-skip-v5-lab-v1"
		extra = fmt.Sprintf(",\"vegetation_count\":%d,\"water_volume_count\":%d,\"road_count\":%d,\"voxel_count\":%d,\"distance_cloud_count\":%d,\"global_group_bindings_resolved\":false,\"water_road_geometry_queries_enabled\":false,\"voxel_active_loader_equivalence_proven\":false,\"voxel_geometry_queries_enabled\":false", vegetations, waters, roads, voxels, clouds)
	}
	if _, err := fmt.Fprintf(w, "{\"schema_version\":1,\"profile\":%q,\"input_sha256\":%q,\"input_bytes\":%d,\"node_count\":%d,\"cell_index_bytes\":%d,\"record_index_bytes\":%d,\"record_count\":%d,\"brush_count\":%d,\"decal_count\":%d%s,\"collision_queries_enabled\":false,\"tables\":[", profile, c.InputSHA256(), c.InputBytes(), c.NodeCount(), c.IndexBytes(), p.IndexBytes(), p.RecordCount(), brushes, decals, extra); err != nil {
		return err
	}
	for table := geometry.CompiledCellStatObjects; table <= geometry.CompiledCellMaterials; table++ {
		if table != 0 {
			if _, err := w.WriteString(","); err != nil {
				return err
			}
		}
		n, _ := c.NameCount(table)
		if _, err := fmt.Fprintf(w, "{\"row_count\":%d,\"raw_records_hex\":[", n); err != nil {
			return err
		}
		for row := 0; row < n; row++ {
			if row != 0 {
				if _, err := w.WriteString(","); err != nil {
					return err
				}
			}
			name, err := c.NameRaw(table, row)
			if err != nil {
				return err
			}
			if err := e.Encode(hex.EncodeToString(name[:])); err != nil {
				return err
			}
		}
		if _, err := w.WriteString("]}"); err != nil {
			return err
		}
	}
	if _, err := w.WriteString("],\"records\":["); err != nil {
		return err
	}
	var scratch [32 * 1024]byte
	for row := 0; row < p.RecordCount(); row++ {
		if row != 0 {
			if _, err := w.WriteString(","); err != nil {
				return err
			}
		}
		m, err := p.Record(row)
		if err != nil {
			return err
		}
		h, err := rawSHA(p, row, scratch[:])
		if err != nil {
			return err
		}
		common := placementRow{m.Node, m.FileOffset, m.PayloadOffset, m.Kind, m.Bytes, h}
		if m.Kind == geometry.CompiledPlacementBrush {
			b, err := p.Brush(row)
			if err != nil {
				return err
			}
			// Marshal a single row; no second complete projection is retained.
			if err := e.Encode(struct {
				placementRow
				ModelIndex    int32      `json:"model_index"`
				MaterialIndex int32      `json:"material_index"`
				Bounds        [6]uint32  `json:"bounds_bits"`
				Matrix        [12]uint32 `json:"matrix12_words"`
			}{common, b.StatObjectIndex, b.MaterialIndex, b.BoundsBits, b.TransformBits}); err != nil {
				return err
			}
		} else if m.Kind == geometry.CompiledPlacementVegetation {
			v, err := p.Vegetation(row)
			if err != nil {
				return err
			}
			if err := e.Encode(struct {
				placementRow
				Bounds   [6]uint32 `json:"bounds_bits"`
				Position [3]uint32 `json:"position_raw_bits"`
				Scale    uint32    `json:"scale_raw_bits"`
				Group    int16     `json:"global_group_index_i16"`
				Tail     [7]byte   `json:"tail_raw"`
			}{common, v.BoundsBits, v.PositionBits, v.ScaleBits, v.GlobalGroupIndex, v.TailRaw}); err != nil {
				return err
			}
		} else if m.Kind == geometry.CompiledPlacementWaterVolume || m.Kind == geometry.CompiledPlacementRoad {
			if err := writeWaterRoadRow(w, e, p, row, common); err != nil {
				return err
			}
		} else if m.Kind == geometry.CompiledPlacementVoxel || m.Kind == geometry.CompiledPlacementDistanceCloud {
			if err := writeVoxelCloudRow(w, e, p, row, common, scratch[:]); err != nil {
				return err
			}
		} else {
			d, err := p.Decal(row)
			if err != nil {
				return err
			}
			if err := e.Encode(struct {
				placementRow
				Word uint32 `json:"material_word"`
				Low  uint32 `json:"material_low24"`
				High uint8  `json:"material_high8"`
			}{common, d.MaterialWord, d.MaterialIndex, d.MaterialHighByte}); err != nil {
				return err
			}
		}
	}
	if _, err := w.WriteString("]}\n"); err != nil {
		return err
	}
	return w.Flush()
}

// Hash an arbitrary verified record body with fixed scratch storage. Large
// point streams do not require a second body buffer or expanded point array.
func rawSHA(p *geometry.CompiledPlacements, row int, scratch []byte) (string, error) {
	body, err := p.RawBody(row)
	if err != nil {
		return "", err
	}
	return bodySpanSHA(body, 0, body.Bytes(), scratch)
}

func bodySpanSHA(body geometry.CompiledPlacementBody, start, size uint32, scratch []byte) (string, error) {
	if len(scratch) == 0 {
		return "", io.ErrShortBuffer
	}
	if uint64(start)+uint64(size) > uint64(body.Bytes()) {
		return "", geometry.ErrCompiledPlacements
	}
	h := sha256.New()
	for offset := uint32(0); offset < size; {
		n := min(uint32(len(scratch)), size-offset)
		got, err := body.ReadAt(scratch[:n], int64(start)+int64(offset))
		if err != nil {
			return "", err
		}
		if got != int(n) {
			return "", io.ErrUnexpectedEOF
		}
		if _, err = h.Write(scratch[:n]); err != nil {
			return "", err
		}
		offset += n
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeVoxelCloudRow(w *bufio.Writer, e *json.Encoder, p *geometry.CompiledPlacements, row int, common placementRow, scratch []byte) error {
	body, err := p.RawBody(row)
	if err != nil {
		return err
	}
	if common.Kind == geometry.CompiledPlacementDistanceCloud {
		v, err := p.DistanceCloud(row)
		if err != nil {
			return err
		}
		var fixed [geometry.CompiledDistanceCloudBodyBytes]byte
		if _, err = body.ReadAt(fixed[:], 0); err != nil {
			return err
		}
		return e.Encode(struct {
			placementRow
			Header   string    `json:"fixed_header_hex"`
			Bounds   [6]uint32 `json:"bounds_bits"`
			Position [3]uint32 `json:"position_raw_bits"`
			Fields   [6]uint32 `json:"field33_words"`
			Material int32     `json:"material_index_i32"`
		}{common, hex.EncodeToString(fixed[:]), v.BoundsBits, v.PositionBits, v.Field33Words, v.MaterialIndex})
	}
	v, err := p.Voxel(row)
	if err != nil {
		return err
	}
	headerSHA, err := bodySpanSHA(body, 0, geometry.CompiledVoxelHeaderBytes, scratch)
	if err != nil {
		return err
	}
	var prefix [128]byte
	if _, err = body.ReadAt(prefix[:], 0); err != nil {
		return err
	}
	var count *int32
	if v.HasBlockCount {
		count = &v.BlockCountRaw
	}
	metadata, err := json.Marshal(struct {
		placementRow
		HeaderBytes uint32    `json:"fixed_header_bytes"`
		HeaderSHA   string    `json:"fixed_header_sha256"`
		Prefix      string    `json:"fixed_header_prefix128_hex"`
		Bounds      [6]uint32 `json:"bounds_bits"`
		Version     int32     `json:"version_raw_i32"`
		Flags       byte      `json:"flags_raw_u8"`
		HasCount    bool      `json:"has_block_count"`
		Count       *int32    `json:"block_count_raw_i32"`
		Effective   uint32    `json:"block_count_effective"`
	}{common, geometry.CompiledVoxelHeaderBytes, headerSHA, hex.EncodeToString(prefix[:]), v.BoundsBits, v.VersionRaw, v.FlagsRaw, v.HasBlockCount, count, v.BlockCount})
	if err != nil {
		return err
	}
	if _, err = w.Write(metadata[:len(metadata)-1]); err != nil {
		return err
	}
	if _, err = w.WriteString(",\"blocks\":["); err != nil {
		return err
	}
	it, err := p.VoxelBlocks(row)
	if err != nil {
		return err
	}
	for {
		b, ok, err := it.Next()
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		if b.Index != 0 {
			if _, err = w.WriteString(","); err != nil {
				return err
			}
		}
		digest, err := bodySpanSHA(body, b.Data.BodyOffset, b.Data.Bytes, scratch)
		if err != nil {
			return err
		}
		if err = e.Encode(struct {
			Index      uint32 `json:"index"`
			LengthWord uint32 `json:"length_word_body_offset"`
			Offset     uint32 `json:"body_offset"`
			Bytes      uint32 `json:"bytes"`
			SHA        string `json:"sha256"`
		}{b.Index, b.LengthWordBodyOffset, b.Data.BodyOffset, b.Data.Bytes, digest}); err != nil {
			return err
		}
	}
	_, err = w.WriteString("]}")
	return err
}

func writeWaterRoadRow(w *bufio.Writer, e *json.Encoder, p *geometry.CompiledPlacements, row int, common placementRow) error {
	var fixed [geometry.CompiledWaterVolumeHeaderBytes]byte
	var metadata []byte
	var streams []geometry.CompiledPlacementPointStream
	var point func(int, int) ([3]uint32, error)
	if common.Kind == geometry.CompiledPlacementWaterVolume {
		v, err := p.WaterVolume(row)
		if err != nil {
			return err
		}
		if _, err = p.ReadRawAt(row, fixed[:], 0); err != nil {
			return err
		}
		metadata, err = json.Marshal(struct {
			placementRow
			Header   string    `json:"fixed_header_hex"`
			Bounds   [6]uint32 `json:"bounds_bits"`
			Type     byte      `json:"volume_type_raw"`
			Field2B  string    `json:"field2b_raw_hex"`
			Material int32     `json:"material_index_i32"`
			Field47  [4]uint32 `json:"field47_words"`
			Counts   [2]uint32 `json:"point_counts_u32"`
			Offsets  [2]uint32 `json:"point_stream_body_offsets"`
		}{common, hex.EncodeToString(fixed[:]), v.BoundsBits, v.VolumeTypeRaw, hex.EncodeToString(fixed[0x2b:0x33]), v.MaterialIndex, v.Field47Words,
			[2]uint32{v.PointStreams[0].Count, v.PointStreams[1].Count}, [2]uint32{v.PointStreams[0].BodyOffset, v.PointStreams[1].BodyOffset}})
		if err != nil {
			return err
		}
		streams = v.PointStreams[:]
		point = func(stream, i int) ([3]uint32, error) { return p.WaterVolumePointBits(row, stream, i) }
	} else {
		v, err := p.Road(row)
		if err != nil {
			return err
		}
		if _, err = p.ReadRawAt(row, fixed[:geometry.CompiledRoadHeaderBytes], 0); err != nil {
			return err
		}
		metadata, err = json.Marshal(struct {
			placementRow
			Header   string    `json:"fixed_header_hex"`
			Bounds   [6]uint32 `json:"bounds_bits"`
			Count    int32     `json:"point_count_raw_i32"`
			Field2B  [4]uint32 `json:"field2b_words"`
			Material uint32    `json:"material_word"`
			Low      uint32    `json:"material_low24"`
			High     byte      `json:"material_high8"`
			Offsets  [1]uint32 `json:"point_stream_body_offsets"`
		}{common, hex.EncodeToString(fixed[:geometry.CompiledRoadHeaderBytes]), v.BoundsBits, v.PointCountRaw, v.Field2BWords, v.MaterialWord, v.MaterialIndex, v.MaterialHighByte, [1]uint32{v.PointStream.BodyOffset}})
		if err != nil {
			return err
		}
		streams = []geometry.CompiledPlacementPointStream{v.PointStream}
		point = func(_ int, i int) ([3]uint32, error) { return p.RoadPointBits(row, i) }
	}
	// The fixed metadata is small. Points are written individually, not marshaled
	// into a second complete record-sized buffer, even for large native tails.
	if _, err := w.Write(metadata[:len(metadata)-1]); err != nil {
		return err
	}
	if _, err := w.WriteString(",\"point_streams_bits\":["); err != nil {
		return err
	}
	for s, span := range streams {
		if s != 0 {
			if _, err := w.WriteString(","); err != nil {
				return err
			}
		}
		if _, err := w.WriteString("["); err != nil {
			return err
		}
		for i := uint32(0); i < span.Count; i++ {
			if i != 0 {
				if _, err := w.WriteString(","); err != nil {
					return err
				}
			}
			v, err := point(s, int(i))
			if err != nil {
				return err
			}
			if err = e.Encode(v); err != nil {
				return err
			}
		}
		if _, err := w.WriteString("]"); err != nil {
			return err
		}
	}
	_, err := w.WriteString("]}")
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
