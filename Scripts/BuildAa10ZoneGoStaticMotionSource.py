"""Combine qualified cell enclosures with the exact fresh motion channel.

This stage does not derive physical shapes or native facts. Its three inputs
must be independently qualified and SHA pinned. It retains every source row,
refuses an incomplete brush/vegetation join, and scopes water-area exclusion to
the original AI entity mask. It never reads a package, PE or running World.
"""
import argparse
import hashlib
import json
import math
from pathlib import Path
import struct


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def read_declared(path, expected):
    if path.stat().st_size > 8 << 20:
        raise ValueError("qualified input budget")
    raw = path.read_bytes()
    if digest(raw) != expected:
        raise ValueError("qualified input SHA differs")
    return json.loads(raw)


def finite_points(row):
    counts = row.get("point_counts_u32", [row.get("point_count_raw_i32")])
    streams = row["point_streams_bits"]
    if len(streams) != len(counts) or any(len(stream) != count for stream, count in zip(streams, counts)):
        return False
    if any(len(point) != 3 for stream in streams for point in stream):
        return False
    return all(
        type(word) is int and 0 <= word <= 0xffffffff
        and math.isfinite(struct.unpack("<f", struct.pack("<I", word))[0])
        for stream in streams for point in stream for word in point
    )


def compile_source(placements, bounds, native, placement_sha, bounds_sha, radius):
    generic_cell = bounds["schema"] == "aa10-cell-brush-vegetation-enclosures-v1"
    if generic_cell and bounds.get("source_cell_SHA256") != placements["input_sha256"]:
        raise ValueError("qualified enclosures belong to another source cell")
    if (bounds["schema"] not in ("aa10-zone142-brush-vegetation-enclosures-v1", "aa10-cell-brush-vegetation-enclosures-v1")
            or bounds["unknown_models"] or bounds["whole_scene_admitted"]
            or native["schema"] != "aa10-initial-water2-road13-motion-channel-qualification-v1"
            or native["accepted_motion_source_component"] is not True
            or native["fresh_activation_profile"] != "aa10-initial-water2-road13-v1"
            or native["motion_entity_mask"] != 0x10107
            or native["placement_reference_SHA256"] != placement_sha
            or native["brush_vegetation_SHA256"] != bounds_sha
            or native["source_cell_SHA256"] != placements["input_sha256"]
            or native["water"]["physical_class"] != 5
            or native["water"]["class_selected"] is not False):
        raise ValueError("source qualification or exact channel differs")
    radius = struct.unpack("<f", struct.pack("<f", radius))[0]
    if not math.isfinite(radius) or radius <= 0 or radius > 100:
        raise ValueError("bounded positive motion radius required")
    source = placements["records"]
    if len(source) != placements["record_count"] or not 1 <= len(source) <= 4096:
        raise ValueError("complete bounded placement reference required")
    qualified = {}
    for row in bounds["records"]:
        index = row["record_row"]
        if index in qualified or not isinstance(index, int) or not 0 <= index < len(source):
            raise ValueError("ambiguous qualified source row")
        if row["kind"] not in (1, 2) or row["kind"] != source[index]["kind"]:
            raise ValueError("qualified enclosure belongs to another source record")
        qualified[index] = row
    if len(qualified) != bounds["source_records"]:
        raise ValueError("qualified source count differs")
    records, used = [], set()
    for index, row in enumerate(source):
        kind = row["kind"]
        if kind in (1, 2):
            if index not in qualified:
                raise ValueError("physical source row missing; cannot become empty")
            q = qualified[index]
            if kind == 1:
                raw = bytes.fromhex(placements["tables"][0]["raw_records_hex"][row["model_index"]])
                if q["key"] != raw[4:].split(b"\0", 1)[0].decode("ascii"):
                    raise ValueError("archived model identity differs")
            records.append({k: q[k] for k in ("record_row", "kind", "key", "status")}
                           | {"parts": [dict(part) for part in q["parts"]],
                              "all_helpers_and_slots_retained": q.get("all_helpers_and_slots_retained", False)})
            used.add(index)
            continue
        out = {"record_row": index, "kind": kind,
               "key": "source-cell:" + placements["input_sha256"] + ":record:" + str(index),
               "source_raw_sha256": row["raw_sha256"], "parts": []}
        if kind == 9:
            out["status"] = "RenderDecalOutsideCompiledCollisionProfile"
        elif kind == 11:
            if (row["volume_type_raw"] != 2 or len(row["point_counts_u32"]) != 2
                    or any(count < 3 or count > 4096 for count in row["point_counts_u32"])
                    or not finite_points(row)):
                raise ValueError("water reference outside qualified fresh type2 profile")
            out.update(status="PhysicalAreaExcludedByMotionEntityMask", excluded_physical_class=5, volume_type=2)
        elif kind == 13:
            if row["point_count_raw_i32"] < 4 or row["point_count_raw_i32"] % 2 or not finite_points(row):
                raise ValueError("road reference outside qualified fresh profile")
            out["status"] = "NoArchivedRoadCollision_FreshCompiledProfile"
        else:
            raise ValueError("unqualified source record kind")
        records.append(out)
    if used != set(qualified):
        raise ValueError("extra physical enclosure source rows")
    return {"schema": "aa10-compiled-static-motion-enclosure-v2", "source_records": len(records),
            "source_cell_SHA256": placements["input_sha256"], "source_reference_SHA256": placement_sha,
            "source_enclosures_SHA256": bounds_sha, "query_entity_mask": 0x10107,
            "activation_profile": native["fresh_activation_profile"], "records": records,
            "model_errors": {}, "conditional_terrain_records": 0, "unknown_records": 0,
            "radius_RNE32_bits": struct.unpack("<I", struct.pack("<f", radius))[0],
            "additional_XY_margin_m": .01,
            "scope": "Own immutable fresh compiled-archive motion source; exact AI10107 channel only. No native World parity, buoyancy, arbitrary callbacks or class overrides."}



AUX_PROFILE = "aa10-fresh-treefir-aux1-ray2-pwi3-v1"
AUX_CGF_SHA = "e7fa5bc9132dce208719b83751b945ec9cc930c582328c9f23766af119375f14"
AUX_KEY = "game/objects/env/05_nature/04_subpol/sub_tree_fir02.cgf"
AUX_FLAGS = [0x8000, 0x200000, 0x202000, 0x300000, 0x302000]


def apply_auxiliary_query_profile(source, qualification):
    # No names, unsupported slots or arbitrary booleans can erase geometry.
    if (source["schema"] != "aa10-compiled-static-motion-enclosure-v2"
            or qualification["schema"] != AUX_PROFILE
            or qualification["source_cgf_SHA256"] != AUX_CGF_SHA
            or qualification["binding"] != [69, 71, 70, 1]
            or qualification["key"] != AUX_KEY
            or qualification["native_auxiliary_add_geometry_flags"] != AUX_FLAGS
            or qualification["AddGeometry"] != {"primary_offset": 0x44, "stored_mask": 0xfffdffff, "optional_or": 0x400000}
            or qualification["PWI"] != {"requireAll": 0, "requireAny": 3}
            or qualification["RWI"] != {"requireAll": 2, "requireAny": 0xfdff}
            or any(f & 3 or (f & 2 == 2 and f & 0xfdff) for f in AUX_FLAGS)):
        raise ValueError("qualified auxiliary native query profile differs")
    count = 0
    for row in source["records"]:
        if row.get("kind") == 2 and row.get("key") == AUX_KEY:
            for part in row["parts"]:
                if [part["physical_id"], part["node_id"], part["mesh_id"], part["slot"]] == qualification["binding"]:
                    part["native_auxiliary_add_geometry_flags"] = list(AUX_FLAGS)
                    count += 1
    if count == 0:
        raise ValueError("qualified auxiliary binding absent from complete source")
    source.update(schema="aa10-compiled-static-motion-enclosure-v3", part_selection_profile=AUX_PROFILE,
                  auxiliary_cgf_SHA256=AUX_CGF_SHA)
    source["scope"] += " Explicit fresh treeFir auxiliary part selection for AI RWI2/fdff or passability PWI0/3; not floor-sphere, live flags or NoGeometry."
    return count


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("placements", "bounds", "native-qualification"):
        parser.add_argument("--" + name, type=Path, required=True)
        parser.add_argument("--" + name + "-sha256", required=True)
    parser.add_argument("--auxiliary-query-qualification", type=Path)
    parser.add_argument("--auxiliary-query-qualification-sha256")
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--radius", type=float, required=True)
    args = parser.parse_args()
    if args.output.resolve() in {args.placements.resolve(), args.bounds.resolve(), args.native_qualification.resolve()}:
        raise ValueError("output must preserve qualified source inputs")
    placements = read_declared(args.placements, args.placements_sha256)
    bounds = read_declared(args.bounds, args.bounds_sha256)
    native = read_declared(args.native_qualification, args.native_qualification_sha256)
    result = compile_source(placements, bounds, native, args.placements_sha256, args.bounds_sha256, args.radius)
    if bool(args.auxiliary_query_qualification) != bool(args.auxiliary_query_qualification_sha256):
        raise ValueError("auxiliary query qualification requires its exact SHA")
    if args.auxiliary_query_qualification:
        if args.output.resolve() == args.auxiliary_query_qualification.resolve():
            raise ValueError("output must preserve auxiliary qualification")
        auxiliary = read_declared(args.auxiliary_query_qualification, args.auxiliary_query_qualification_sha256)
        apply_auxiliary_query_profile(result, auxiliary)
        result["auxiliary_query_qualification_SHA256"] = args.auxiliary_query_qualification_sha256
    result["native_qualification_SHA256"] = args.native_qualification_sha256
    result["compiler_SHA256"] = digest(Path(__file__).read_bytes())
    raw = (json.dumps(result, separators=(",", ":"), ensure_ascii=False) + "\n").encode("utf-8")
    if len(raw) > 2 << 20:
        raise ValueError("runtime static source byte budget")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_bytes(raw)
    print(json.dumps({"records": len(result["records"]), "parts": sum(len(r["parts"]) for r in result["records"]),
                      "bytes": len(raw), "SHA256": digest(raw), "entity_mask": "10107", "runtime_accepted": False}))


if __name__ == "__main__":
    main()
