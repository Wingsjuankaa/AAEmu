"""Compare every portable area record with the independent native-layout reader.

This proves archived data projection, not native spatial queries or physics.
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path
import struct


def require(condition, message):
    if not condition:
        raise ValueError(message)


def f32(value):
    return struct.pack("<f", value)


def compare(expected, actual):
    for field in ("input_sha256", "input_bytes", "version", "prefix_records", "prefix_points",
                  "bytes_consumed", "bytes_remaining", "opaque_remainder_sha256", "prefix_sha256"):
        require(actual[field] == expected[field], "Area metadata differs: " + field)
    require(actual["profile"] == "native-area-four-section-block-v1", "Unexpected decoder profile")
    require(actual["remainder_interpretation"] == "UNKNOWN", "Opaque remainder was given semantics")
    require(actual["full_file_semantics_parsed"] is False and actual["gameplay_ready"] is False,
            "Data-only proof must not claim native gameplay")
    require(actual["accessor_prefix_sha256"] == actual["prefix_sha256"], "Accessor bytes differ")
    if actual["bytes_remaining"] == 0:
        require(actual["prefix_sha256"] == expected["input_sha256"], "Whole block bytes differ")
    require(actual["mode"] in ("four-section-prefix-with-unknown-remainder", "strict-four-section-block"), "Unknown decoder mode")
    require(not actual["bytes_remaining"] or actual["mode"] == "four-section-prefix-with-unknown-remainder", "Strict mode retained a suffix")
    require(len(expected["sections"]) == len(actual["sections"]) == 4, "Exactly four sections required")
    records = points = modifiers = 0
    for es, gs in zip(expected["sections"], actual["sections"]):
        require(es["name"] == gs["name"] and es["count"] == gs["count"], "Area section differs")
        require(len(es["records"]) == len(gs["records"]) == es["count"], "Record count differs")
        for er, gr in zip(es["records"], gs["records"]):
            records += 1
            for field in ("raw_hex", "byte_count"):
                require(er["name"][field] == gr["name"][field], "Raw area name differs")
            require(er["raw_record_sha256"] == gr["raw_record_sha256"], "Complete record bytes differ")
            for field in ("count", "raw_xyz_sha256"):
                require(er["points"][field] == gr["points"][field], "Point projection differs")
            points += er["points"]["count"]
            eb, gb = er["points"]["archive_coordinate_bounds"], gr["points"]["archive_coordinate_bounds"]
            require((eb is None) == (gb is None), "Empty bounds differ")
            if eb is not None:
                for side in ("min", "max"):
                    require(len(eb[side]) == len(gb[side]) == 3, "Bounds dimensions differ")
                    # Extents are derived diagnostics: Python and Go choose
                    # opposite signed zeros on tied min/max. Raw point hashes
                    # still compare every archived IEEE754 bit exactly.
                    require(all((e == g == 0) or f32(e) == f32(g) for e, g in zip(eb[side], gb[side])), "Bounds bits differ")
            modifier = es["name"] == "NavigationModifiers"
            require(gr["has_modifier"] is modifier, "Modifier section differs")
            if not modifier:
                require("modifier" not in gr, "Shape has unexpected modifier")
                continue
            modifiers += 1
            m = gr["modifier"]
            for field, key in (("MissionType", "mission_type"), ("WaypointConnections", "waypoint_connections")):
                require(m[field]["Low32"] == er[key + "_low_u32"] and
                        m[field]["High32"] == er[key + "_high_u32_opaque"], "Native enum width differs")
            for field in ("raw_header_17_hex", "raw_scalar_20_hex"):
                require(er[field] == gr[field], "Modifier byte layout differs")
            for field, key in (("AlteredRaw", "altered_raw_u8"), ("ArchiveBuildingID", "archive_building_id_i32"),
                               ("LightRaw", "light_raw_u8")):
                require(m[field] == er[key], "Modifier scalar differs: " + field)
            for field, key in (("Height", "height_f32"), ("NodeAutoConnectDistance", "node_auto_connect_distance_f32"),
                               ("MaxZ", "max_z_f32"), ("MinZ", "min_z_f32")):
                require(f32(m[field]) == f32(er[key]), "Modifier float bits differ: " + field)
    require(records == expected["prefix_records"] and points == expected["prefix_points"], "Aggregate differs")
    return {"records": records, "points": points, "modifiers": modifiers, "all_record_and_point_hashes_match": True}


def decode_json(raw):
    # Go encodes float32 negative zero as -0. Python's default integer parser
    # would erase that IEEE754 sign before the exact f32 comparison.
    return json.loads(raw, parse_int=lambda value: -0.0 if value == "-0" else int(value))


def read(path):
    require(path.stat().st_size <= 16 * 1024 * 1024, "Area report exceeds bounded JSON size")
    return decode_json(path.read_text(encoding="utf-8-sig"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--inspection", type=Path, required=True)
    parser.add_argument("--go-probe", type=Path, required=True)
    args = parser.parse_args()
    actual = read(args.go_probe)
    matches = [row for row in read(args.inspection)["results"] if row["input_sha256"] == actual["input_sha256"]]
    require(len(matches) == 1, "Expected exactly one independently verified source")
    print(json.dumps(compare(matches[0], actual), sort_keys=True))


if __name__ == "__main__":
    main()
