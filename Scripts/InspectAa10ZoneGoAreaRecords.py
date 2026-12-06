"""Inspect only the first four AreasMission sections using original native layout.

Linux/Docker forensic reader: no area queries, coordinate transforms or runtime IDs.
The unparsed suffix remains UNKNOWN even when it is empty in a particular input.
"""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import math
import os
from pathlib import Path
import struct
import sys
import tempfile

MAX_BYTES = 16 * 1024 * 1024
MAX_NAME_BYTES = 1023
MAX_SECTION_RECORDS = 4096
MAX_TOTAL_RECORDS = 8192
MAX_POINTS = 10_000
MAX_TOTAL_POINTS = 200_000
MAX_JSON_BYTES = 2 * 1024 * 1024
SECTIONS = ("ForbiddenArea", "NavigationModifiers", "DesignerForbiddenArea", "ForbiddenBoundary")
BASE = "artifacts/zonego/native-navigation"
INVENTORY = BASE + "/area-assets/inventory.json"
BINARY_SHA = "a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921"
PREVIOUS_CSHARP_SHA = "1b2eb7d15410a7d8f8fdf225c11ceccea170f37a09266bef2cc9f991ed6f7a36"
EVIDENCE = {
    "decompile-94ee09e747.json": ["31060ab8"],
    "decompile-7895a978e9.json": ["3105b558"],
    "decompile-12b97fa468.json": ["3107ab58"],
}


class AreaError(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise AreaError(message)


class Reader:
    def __init__(self, stream, size):
        require(20 <= size <= MAX_BYTES, "input size limit or truncated section counts")
        self.stream, self.size, self.offset = stream, size, 0
        self.sha = hashlib.sha256()
        self.record_sha = None
        self.total_records = 0
        self.total_points = 0

    def read(self, count):
        require(0 <= count <= self.size - self.offset, "truncated record")
        raw = self.stream.read(count)
        require(len(raw) == count, "truncated record")
        self.offset += count
        self.sha.update(raw)
        if self.record_sha is not None:
            self.record_sha.update(raw)
        return raw

    def u32(self):
        return struct.unpack("<I", self.read(4))[0]

    def name(self):
        count = self.u32()
        require(count <= MAX_NAME_BYTES, "name length limit")
        raw = self.read(count)
        c_name = raw.split(b"\0", 1)[0]
        return {"byte_count": count, "raw_hex": raw.hex(),
                "display_utf8_replacement": raw.decode("utf-8", errors="replace"),
                "contains_nul": b"\0" in raw,
                "native_c_string_prefix_hex": c_name.hex()}

    def points(self):
        count = self.u32()
        require(count <= MAX_POINTS, "point count limit")
        require(self.total_points + count <= MAX_TOTAL_POINTS, "total point limit")
        require(count * 12 <= self.size - self.offset, "truncated points")
        self.total_points += count
        digest = hashlib.sha256()
        minimum, maximum = None, None
        for _ in range(count):
            raw = self.read(12)
            digest.update(raw)
            point = struct.unpack("<3f", raw)
            require(all(math.isfinite(value) for value in point), "nonfinite point")
            if minimum is None:
                minimum, maximum = list(point), list(point)
            else:
                minimum = [min(a, b) for a, b in zip(minimum, point)]
                maximum = [max(a, b) for a, b in zip(maximum, point)]
        return {"count": count, "raw_xyz_sha256": digest.hexdigest(),
                "archive_coordinate_bounds": None if not count else {"min": minimum, "max": maximum}}

    def record(self, modifier):
        require(self.total_records < MAX_TOTAL_RECORDS, "total record limit")
        self.total_records += 1
        start = self.offset
        self.record_sha = hashlib.sha256()
        result = {"offset": start, "name": self.name()}
        if modifier:
            raw17 = self.read(17)
            mission, mission_high, connections, connection_high, altered = struct.unpack("<4IB", raw17)
            scalar_raw = self.read(20)
            height, connect_distance, max_z, min_z, building_id = struct.unpack("<4fi", scalar_raw)
            require(all(math.isfinite(value) for value in (height, connect_distance, max_z, min_z)),
                    "nonfinite modifier scalar")
            light = self.read(1)[0]
            result.update({"raw_header_17_hex": raw17.hex(),
                           "mission_type_low_u32": mission, "mission_type_high_u32_opaque": mission_high,
                           "waypoint_connections_low_u32": connections,
                           "waypoint_connections_high_u32_opaque": connection_high,
                           "altered_raw_u8": altered, "altered_nonzero": altered != 0,
                           "raw_scalar_20_hex": scalar_raw.hex(), "height_f32": height,
                           "node_auto_connect_distance_f32": connect_distance, "max_z_f32": max_z,
                           "min_z_f32": min_z, "archive_building_id_i32": building_id,
                           "light_raw_u8": light,
                           "previous_csharp_17_byte_interpretation": {
                               "mission_type_i32": struct.unpack_from("<i", raw17, 0)[0],
                               "waypoint_connections_i32": struct.unpack_from("<i", raw17, 4)[0],
                               "altered_raw_u8": raw17[8], "altered_nonzero": raw17[8] != 0,
                               "discarded_8_bytes_hex": raw17[9:17].hex(),
                               "connections_same_bits": mission_high == connections,
                               "altered_same_raw_byte": raw17[8] == altered,
                               "altered_same_boolean": (raw17[8] != 0) == (altered != 0)}})
        result["points"] = self.points()
        result["bytes"] = self.offset - start
        result["raw_record_sha256"] = self.record_sha.hexdigest()
        self.record_sha = None
        return result


def inspect(stream, size, expected_sha256):
    require(len(expected_sha256) == 64 and all(c in "0123456789abcdef" for c in expected_sha256),
            "expected SHA-256 must be lowercase hexadecimal")
    reader = Reader(stream, size)
    version = reader.u32()
    require(version in (21, 22), "unsupported version: only observed 21/22")
    sections = []
    for name in SECTIONS:
        start = reader.offset
        count = reader.u32()
        require(count <= MAX_SECTION_RECORDS, "section record count limit")
        require(reader.total_records + count <= MAX_TOTAL_RECORDS, "total record limit")
        records = [reader.record(name == "NavigationModifiers") for _ in range(count)]
        sections.append({"name": name, "offset": start, "count": count,
                         "bytes": reader.offset - start, "records": records})
    consumed = reader.offset
    prefix_sha256 = reader.sha.hexdigest()
    remaining = size - consumed
    suffix = hashlib.sha256()
    while reader.offset < size:
        suffix.update(reader.read(min(65536, size - reader.offset)))
    require(not stream.read(1), "size differs from stream")
    require(reader.sha.hexdigest() == expected_sha256, "input SHA-256 mismatch")
    modifiers = sections[1]["records"]
    return {"version": version, "input_bytes": size, "input_sha256": reader.sha.hexdigest(),
            "sections": sections, "prefix_records": reader.total_records, "prefix_points": reader.total_points,
            "bytes_consumed": consumed, "bytes_remaining": remaining, "prefix_sha256": prefix_sha256,
            "opaque_remainder_sha256": suffix.hexdigest(), "remainder_interpretation": "UNKNOWN",
            "full_file_semantics_parsed": False,
            "previous_csharp_comparison": {"modifier_count": len(modifiers),
                "connections_different_bits": sum(not m["previous_csharp_17_byte_interpretation"]["connections_same_bits"] for m in modifiers),
                "altered_different_raw_byte": sum(not m["previous_csharp_17_byte_interpretation"]["altered_same_raw_byte"] for m in modifiers),
                "altered_different_boolean": sum(not m["previous_csharp_17_byte_interpretation"]["altered_same_boolean"] for m in modifiers)}}


def json_source(path):
    require(path.stat().st_size <= MAX_JSON_BYTES, "JSON provenance size limit")
    raw = path.read_bytes()
    return json.loads(raw), hashlib.sha256(raw).hexdigest()


def resolve_input(project, assets, input_path):
    # The source inventory records the extraction container's two explicit mounts.
    if input_path.startswith("/project/"):
        root, relative = project, input_path[len("/project/"):]
    elif input_path.startswith("/out/"):
        root, relative = assets, input_path[len("/out/"):]
    else:
        raise AreaError("unknown input path mapping")
    require(not Path(relative).is_absolute() and ".." not in Path(relative).parts, "unsafe input path mapping")
    resolved = (root / relative).resolve()
    require(resolved.is_relative_to(root.resolve()), "input path escapes mapped root")
    return resolved


def inventory_source(project, assets, source):
    path = resolve_input(project, assets, source["input_path"])
    with path.open("rb") as stream:
        before = os.fstat(stream.fileno())
        require(before.st_size == source["bytes"], "provenance size mismatch")
        result = inspect(stream, before.st_size, source["sha256"].lower())
        after = os.fstat(stream.fileno())
        require((before.st_size, before.st_mtime_ns, before.st_ino) ==
                (after.st_size, after.st_mtime_ns, after.st_ino), "input changed during read")
    require(result["version"] == source["version_u32_le"], "provenance version mismatch")
    result["source_entry"] = source["entry"]
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project-root", type=Path, required=True)
    parser.add_argument("--area-assets", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    require(sys.platform == "linux", "execute only in Linux Docker")
    start = dt.datetime.now(dt.timezone.utc).isoformat()
    source_inventory, source_sha = json_source(args.project_root / INVENTORY)
    sources = source_inventory["records"]
    expected = {"game/worlds/main_world/paths/061_060/areasmission0.bai",
                "game/worlds/main_world/paths/061_058/areasmission0.bai",
                "game/worlds/instance_training_camp_1on1_ga/zone/406/areasmission0.bai"}
    require(len(sources) == 3 and {s["entry"] for s in sources} == expected, "unexpected input inventory scope")
    evidence = []
    for file, entries in EVIDENCE.items():
        proof, sha = json_source(args.project_root / BASE / file)
        require(proof["binary_sha256"] == BINARY_SHA, "native binary identity mismatch")
        require(set(entries).issubset({f["entry"] for f in proof["functions"]}), "missing native function")
        evidence.append({"relative_path": BASE + "/" + file, "sha256": sha,
                         "binary_sha256": BINARY_SHA, "entries_va": entries,
                         "entries_rva": [format(int(entry, 16) - 0x31000000, "x") for entry in entries]})
    results = [inventory_source(args.project_root, args.area_assets, source) for source in sources]
    report = {"schema_version": 1, "profile": "native-area-four-section-prefix-v1",
              "timestamps": {"started_utc": start, "completed_utc": dt.datetime.now(dt.timezone.utc).isoformat()},
              "provenance": {"source_inventory_relative": INVENTORY, "source_inventory_sha256": source_sha,
                             "inputs": sources, "native_evidence": evidence,
                             "previous_csharp_comparison_source": {
                                 "relative_path": "server/AAEmu/AAEmu.Game/Models/CryEngine/Readers/AreasMissionReader.cs",
                                 "commit": "ee8faaf49233832d71a951f06cfc997128d984ee",
                                 "sha256": PREVIOUS_CSHARP_SHA,
                                 "comparison": "explicit simulation of the previous 4+4+1+8 layout; not an execution of the current C# reader"},
                             "reader_sha256": hashlib.sha256(Path(__file__).read_bytes()).hexdigest()},
              "results": results,
              "limits": {"input_bytes": MAX_BYTES, "name_bytes": MAX_NAME_BYTES,
                         "records_per_section": MAX_SECTION_RECORDS, "total_records": MAX_TOTAL_RECORDS,
                         "points_per_record": MAX_POINTS, "total_points": MAX_TOTAL_POINTS},
              "synthetic_inputs_in_retail_results": 0, "input_copies": 0,
              "runtime_building_ids_resolved": False, "area_queries_implemented": False,
              "physics_implemented": False, "npc_association_implemented": False,
              "functional_zone_memory_saving_measured": False}
    args.output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", dir=args.output.parent, delete=False) as stream:
        pending = Path(stream.name)
        json.dump(report, stream, ensure_ascii=False, indent=2)
        stream.write("\n")
    pending.replace(args.output)
    print(json.dumps({"output": str(args.output), "inputs": len(results),
                      "prefix_records": sum(r["prefix_records"] for r in results),
                      "modifiers": sum(r["sections"][1]["count"] for r in results)}))


if __name__ == "__main__":
    try:
        main()
    except (AreaError, OSError, KeyError, json.JSONDecodeError) as exc:
        print(f"Area prefix rejected: {exc}", file=sys.stderr)
        sys.exit(1)
