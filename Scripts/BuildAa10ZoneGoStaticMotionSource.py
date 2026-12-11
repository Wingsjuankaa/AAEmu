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
    river_profile = native.get("fresh_activation_profile") == "aa10-initial-water2-river3-road13-v1"
    if river_profile and native.get("river3_empty_contour") != {
            "constructor": "300f6cf0", "primary": "300f8730", "primary_create_physics": 0,
            "secondary_physics_stream_count": 0, "fresh_physics_data_null": True,
            "fresh_physical_entity_null": True, "global_NoGeometry": False}:
        raise ValueError("original fresh river3 empty-contour contract required")
    if river_profile and native.get("river3_physics_contour") != {
            "secondary": "300f9a80", "minimum_points": 4, "even_points": True,
            "physicalize": "300f5e90", "physical_class": 5, "global_NoGeometry": False}:
        raise ValueError("original river3 secondary-contour/class5 contract required")
    generic_cell = bounds["schema"] == "aa10-cell-brush-vegetation-enclosures-v1"
    if generic_cell and bounds.get("source_cell_SHA256") != placements["input_sha256"]:
        raise ValueError("qualified enclosures belong to another source cell")
    if (bounds["schema"] not in ("aa10-zone142-brush-vegetation-enclosures-v1", "aa10-cell-brush-vegetation-enclosures-v1")
            or bounds["unknown_models"] or bounds["whole_scene_admitted"]
            or native["schema"] != "aa10-initial-water2-road13-motion-channel-qualification-v1"
            or native["accepted_motion_source_component"] is not True
            or native["fresh_activation_profile"] not in ("aa10-initial-water2-road13-v1", "aa10-initial-water2-river3-road13-v1")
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
            counts = row["point_counts_u32"]
            if row["volume_type_raw"] == 2 and len(counts) == 2 and all(3 <= count <= 4096 for count in counts) and finite_points(row):
                out.update(status="PhysicalAreaExcludedByMotionEntityMask", excluded_physical_class=5, volume_type=2)
            elif (river_profile and row["volume_type_raw"] == 3 and len(counts) == 2 and counts[0] == 4
                    and 4 <= counts[1] <= 4096 and counts[1] % 2 == 0 and finite_points(row)):
                out.update(status="PhysicalAreaExcludedByMotionEntityMask", excluded_physical_class=5, volume_type=3,
                    primary_points=4, archived_physics_points=counts[1])
            elif river_profile and row["volume_type_raw"] == 3 and counts == [4, 0] and finite_points(row):
                out.update(status="NoArchivedRiverPhysicsContour_FreshCompiledProfile", volume_type=3,
                    primary_points=4, archived_physics_points=0)
            else:
                raise ValueError("water reference outside qualified fresh type2 or river3 empty-contour profile")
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
BIGFIR_PROFILE = "aa10-fresh-bigfir-aux-pwi3-ray2-v1"
TREE_AUX_PROFILE = "aa10-fresh-treefir-bigfir-aux-pwi3-ray2-v1"
BIGFIR_CGF_SHA = "b3878f9f3c950e07fbd1fa7c044ec5e58d05a7524ec00605c0e2a97bfc5211be"
BIGFIR_KEY = "game/objects/env/05_nature/04_subpol/sub_tree_bigfir01.cgf"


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


def apply_bigfir_auxiliary_query_profile(source, qualification):
    if (source['schema']!='aa10-compiled-static-motion-enclosure-v3' or source.get('part_selection_profile')!=AUX_PROFILE
            or source.get('auxiliary_cgf_SHA256')!=AUX_CGF_SHA
            or qualification['schema']!=BIGFIR_PROFILE or qualification['key']!=BIGFIR_KEY
            or qualification['source_cgf_SHA256']!=BIGFIR_CGF_SHA or qualification['binding']!=[56,58,57,1]
            or qualification['native_auxiliary_add_geometry_flags']!=[0x8000]
            or qualification['top_binding']!=[35,37,36,1]
            or qualification['top_native_auxiliary_add_geometry_flags']!=[0x8000,0x200000,0x202000,0x300000,0x302000,0x304000,0x306000]
            or qualification['AddGeometry']!={'primary_offset':0x44,'stored_mask':0xfffdffff,'optional_or':0x400000}
            or qualification['PWI']!={'requireAll':0,'requireAny':3} or qualification['RWI']!={'requireAll':2,'requireAny':0xfdff}):
        raise ValueError('qualified bigfir56 native query profile differs')
    count=0
    for row in source['records']:
        if row.get('kind')==2 and row.get('key')==BIGFIR_KEY:
            for part in row['parts']:
                if [part['physical_id'],part['node_id'],part['mesh_id'],part['slot']]==[56,58,57,1]:
                    part['native_auxiliary_add_geometry_flags']=[0x8000];count+=1
                elif [part['physical_id'],part['node_id'],part['mesh_id'],part['slot']]==[35,37,36,1]:
                    if 'indexed_triangles' in part:raise ValueError('query-excluded bigfir35 retains raw bounds, not an indexed query refinement')
                    part['native_auxiliary_add_geometry_flags']=list(qualification['top_native_auxiliary_add_geometry_flags'])
    if not count:raise ValueError('qualified bigfir56 binding absent from complete source')
    source.update(schema='aa10-compiled-static-motion-enclosure-v4',part_selection_profile=TREE_AUX_PROFILE,
                  additional_auxiliary_cgf_SHA256=BIGFIR_CGF_SHA)
    source['scope']+=' Exact bigfir56 picking and35 top auxiliary fresh1001 flags cannot satisfy PWI0/3 or RWI2/fdff; raw parts/bounds retained,34 and other parts remain obstacles.'
    return count


def apply_indexed_triangle_enclosures(source, refinement):
    """Install a complete, independently projected source mesh, never selected faces.

    The compiler keeps the original part and its broad bounds. The query may use
    these smaller supersets only after checking every original mapped triangle.
    Profiles are limited to the measured source parts below.
    """
    profiles = {
        "0275451b7b4f1f36aefa30c98bc7267c2eccd8eade3f4d52e000cb553fd2df38":
            ((1592, 1884), [35, 37, 36, 0], "game/objects/env/01_nuia/01_sol/sol_crescent_slum_c.cgf",
             "7964c7e83712f260b54c0901f72fe1c222ce8ffd2f46adef29bb8f554e7bc52c", 190, 110, 1),
        "f4feb3aa9d442dbf34eaa9dade5850c0511b155bc2a69ed733edef0f598b30d1":
            ((809,), [33, 35, 34, 0], "game/objects/env/01_nuia/01_sol/sol_silohouse_a.cgf",
             "cff2956a6366b913e14a1f9fdd636abf036b29e5298a6e99f8bd4eff9de52009", 1466, 929, 1),
        "fc43db6c0058f3d6010342ebff4ca110887dff4dc037ebae291c132297856d90":
            ((1649,), [24, 26, 25, 0], "game/objects/env/05_nature/03_temp/temp_tree_oak02.cgf",
             "deee583a215c941df7b46f6824624e27b6685300fd1827af03e079d844bdb6d0", 2907, 168, 2),
    }
    old = profiles.get(refinement.get("cell_SHA256"))
    if (refinement.get("cell_SHA256")=="fc43db6c0058f3d6010342ebff4ca110887dff4dc037ebae291c132297856d90"
            and len(refinement.get("records",[]))==3):
        # Same original oak mesh, independently projected through each measured
        # vegetation instance. Preserve the accepted single1649 profile too.
        old=((1649,1657,1658),*old[1:])
    # Independently measured014013 ship parts: keep every part/LOD and all mapped
    # source triangles, rather than treating unused vertex extrema as a wall.
    if refinement.get("cell_SHA256")=="13ba1e2736fd39a8b002f747fa44affd902cc1cf54510f13ba95685a6363678b":
        key="game/objects/env/06_unit/01_ship/galleon/galleon_body.cgf"
        profile={
            (181,216,218,217,0):(key,"03543031b87852e022ffd439b327110a36d8b91db0f6c811b2d7d57271d4d858",2890,20,1),
            (181,226,228,227,0):(key,"27f033eeb0e37043c7b25ce551a705511f931e74f8f26afabe0433f93517f84a",6675,20,1),
            (181,236,238,237,0):(key,"7210c7aa8c556d5539aa90a2cc78e30c5f7cacf30424efd6102cc34e7501c91d",12961,68,1)}
    else:
        profile=None if old is None else {(row,*old[1]):old[2:] for row in old[0]}
        if (refinement.get('cell_SHA256')=='fc43db6c0058f3d6010342ebff4ca110887dff4dc037ebae291c132297856d90'
                and len(refinement.get('records',[])) in (4,5,8)):
            oak=profiles[refinement['cell_SHA256']]
            profile={(row,*oak[1]):oak[2:] for row in (1649,1657,1658)}
            key='game/objects/env/05_nature/04_subpol/sub_tree_bigfir01.cgf'
            profile[(1681,34,37,36,0)]=(key,'77c58de6d904e9f7902e57ca3b79bdadaba5e1476a2fd1f1dee3c780c8c20505',1437,80,2)
            if len(refinement['records'])==5:profile[(1681,35,37,36,1)]=(key,'e1054a668d5e24a55d26fcc7ef6a63654892439c454c510d1b95b5a659fdb176',1469,24,2)
            if len(refinement['records'])==8:
                # Original4904 births overlap these broad source boxes. Reuse
                # the same oak mesh and project both original rock instances;
                # every mapped face remains required, including rock tops.
                for row in (1489,1496):profile[(row,*oak[1])]=oak[2:]
                rock='game/objects/env/05_nature/08_cry_source/rocks/jungle_rocks/jungle_rock_a_new.cgf'
                for row in (1497,1498):
                    profile[(row,32,34,33,0)]=(rock,'a46beb302e9a175bc91c330fb6e21f6e44b1b624b01114fd53ac515503799908',686,1182,1)
    if (refinement.get("schema")!="source-indexed-part-triangle-enclosures-v1" or profile is None
            or refinement.get("cell_SHA256")!=source.get("source_cell_SHA256")
            or refinement.get("source_bounds_SHA256")!=source.get("source_enclosures_SHA256")
            or len(refinement.get("records",[]))!=len(profile)):
        raise ValueError("indexed source/cell qualification differs")
    seen=set()
    for record in refinement["records"]:
        row=record["record_row"];binding=tuple(record["binding"])
        expected=profile.get(binding)
        if (expected is None or binding in seen or binding[0]!=row
                or record["blob_SHA256"]!=expected[1]
                or record["source_vertices"]!=expected[2] or record["source_triangles"]!=expected[3]
                or record["vertex_map_applied"] is not True or record["pose_families"]!=4
                or len(record["triangles"])!=expected[3]):
            raise ValueError("complete original indexed part required")
        seen.add(binding)
        original = source["records"][row]
        if (original["record_row"] != row or original["kind"] != expected[4]
                or original["key"] != expected[0]):
            raise ValueError("indexed model/placement differs")
        parts = [p for p in original["parts"] if [p["physical_id"], p["node_id"], p["mesh_id"], p["slot"]] == record["binding"][1:]]
        if len(parts) != 1:
            raise ValueError("indexed part binding absent or ambiguous")
        part = parts[0]
        intervals = []
        for face, triangle in enumerate(record["triangles"]):
            bits, box = triangle["interval_bits"], triangle["enclosure"]
            if triangle["face"] != face or len(bits) != 3 or len(box) != 6:
                raise ValueError("indexed triangle missing or reordered")
            for axis, pair in enumerate(bits):
                if len(pair) != 2 or any(type(v) is not int or not 0 <= v <= 0xffffffff for v in pair):
                    raise ValueError("indexed interval words")
                lo, hi = (struct.unpack("<f", struct.pack("<I", word))[0] for word in pair)
                if (not math.isfinite(lo) or not math.isfinite(hi) or lo > hi
                        or [lo, hi] != [box[axis], box[axis+3]]
                        or lo < part["enclosure"][axis] or hi > part["enclosure"][axis+3]):
                    raise ValueError("indexed triangle outside original enclosure")
            intervals.append(bits)
        part["indexed_triangles"] = {"profile": "aa10-all-mapped-triangle-enclosures-rne-v1",
            "blob_SHA256": record["blob_SHA256"], "count": expected[3], "interval_bits": intervals}
    return len(seen)



# Exact already-qualified cell015014 archive. Changing query budget does not
# derive, resize, filter or repair any physical enclosure.
ARCHIVED_SOURCE_SHA256 = "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b"


def requalify_archived_query_budget(document, source_sha256, radius):
    if source_sha256 != ARCHIVED_SOURCE_SHA256 or document.get("schema") != "aa10-cell015014-route-static-enclosure-admission-v1":
        raise ValueError("Require the exact previously qualified015014 archive source")
    if (document.get("source_records") != len(document.get("records", [])) or not document.get("records") or
        document.get("model_errors") != {} or document.get("conditional_terrain_records") != 0 or document.get("unknown_records") != 0):
        raise ValueError("Incomplete original archived enclosures")
    if type(radius) not in (int, float) or not math.isfinite(radius) or not 0 < radius <= 100:
        raise ValueError("Bounded positive query radius required")
    radius = struct.unpack("<f", struct.pack("<f", radius))[0]
    if not math.isfinite(radius) or not 0 < radius <= 100:
        raise ValueError("Bounded positive query radius required")
    result = json.loads(json.dumps(document))
    # Keep earlier route evidence at its ORIGINAL radius, never re-label it.
    result["previous_route_evidence"] = {"source_SHA256": source_sha256,
        "radius_RNE32_bits": result["radius_RNE32_bits"],
        **{key: result.pop(key) for key in ("route_source", "segments", "all_segments_admitted")}}
    result["radius_RNE32_bits"] = struct.unpack("<I", struct.pack("<f", radius))[0]
    result["all_segments_admitted"] = False
    result["segments"] = []
    result["query_budget_source_SHA256"] = source_sha256
    result["scope"] = "Same qualified original015014 archived enclosures, all helpers/parts/bounds unchanged. Bounded query radius only; every route and collision query must be revalidated. Prior route claims retain their old radius. No Native World equivalence or clearance granted by this artifact."
    return result


def write_compiled_source(output, result):
    result["compiler_SHA256"] = digest(Path(__file__).read_bytes())
    raw = (json.dumps(result, separators=(",", ":"), ensure_ascii=False) + "\n").encode("utf-8")
    if len(raw) > 3 << 20:
        raise ValueError("runtime static source byte budget")
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_bytes(raw)
    print(json.dumps({"records": len(result["records"]), "parts": sum(len(r["parts"]) for r in result["records"]),
        "bytes": len(raw), "SHA256": digest(raw), "entity_mask": "10107" if result.get("query_entity_mask") == 0x10107 else "unfiltered-archive", "runtime_accepted": False}))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("placements", "bounds", "native-qualification"):
        parser.add_argument("--" + name, type=Path)
        parser.add_argument("--" + name + "-sha256")
    parser.add_argument("--auxiliary-query-qualification", type=Path)
    parser.add_argument("--auxiliary-query-qualification-sha256")
    parser.add_argument("--bigfir-auxiliary-query-qualification", type=Path)
    parser.add_argument("--bigfir-auxiliary-query-qualification-sha256")
    parser.add_argument("--indexed-part-enclosures", type=Path)
    parser.add_argument("--indexed-part-enclosures-sha256")
    parser.add_argument("--archived-source", type=Path)
    parser.add_argument("--archived-source-sha256")
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--radius", type=float, required=True)
    args = parser.parse_args()
    if args.archived_source is not None:
        if not args.archived_source_sha256 or any(getattr(args,key) is not None for key in ("placements", "placements_sha256", "bounds", "bounds_sha256", "native_qualification", "native_qualification_sha256", "indexed_part_enclosures", "indexed_part_enclosures_sha256", "auxiliary_query_qualification", "auxiliary_query_qualification_sha256", "bigfir_auxiliary_query_qualification", "bigfir_auxiliary_query_qualification_sha256")):
            parser.error("Archive budget uses only its declared original source, radius and output")
        if args.output.resolve() == args.archived_source.resolve():
            raise ValueError("output must preserve original archived source")
        if args.archived_source_sha256 != ARCHIVED_SOURCE_SHA256:
            raise ValueError("Unqualified original archive source")
        document = read_declared(args.archived_source, args.archived_source_sha256)
        write_compiled_source(args.output, requalify_archived_query_budget(document, args.archived_source_sha256, args.radius))
        return
    if args.archived_source_sha256 or any(getattr(args,key) is None for key in ("placements", "placements_sha256", "bounds", "bounds_sha256", "native_qualification", "native_qualification_sha256")):
        parser.error("Fresh motion source requires declared placements, bounds and native qualification")
    if args.output.resolve() in {args.placements.resolve(), args.bounds.resolve(), args.native_qualification.resolve()}:
        raise ValueError("output must preserve qualified source inputs")
    placements = read_declared(args.placements, args.placements_sha256)
    bounds = read_declared(args.bounds, args.bounds_sha256)
    native = read_declared(args.native_qualification, args.native_qualification_sha256)
    result = compile_source(placements, bounds, native, args.placements_sha256, args.bounds_sha256, args.radius)
    if bool(args.indexed_part_enclosures) != bool(args.indexed_part_enclosures_sha256):
        raise ValueError("indexed part enclosures require their exact SHA")
    if args.indexed_part_enclosures:
        if args.output.resolve() == args.indexed_part_enclosures.resolve():
            raise ValueError("output must preserve indexed source")
        refinement = read_declared(args.indexed_part_enclosures, args.indexed_part_enclosures_sha256)
        apply_indexed_triangle_enclosures(result, refinement)
        result["indexed_part_enclosures_SHA256"] = args.indexed_part_enclosures_sha256
    if bool(args.auxiliary_query_qualification) != bool(args.auxiliary_query_qualification_sha256):
        raise ValueError("auxiliary query qualification requires its exact SHA")
    if args.auxiliary_query_qualification:
        if args.output.resolve() == args.auxiliary_query_qualification.resolve():
            raise ValueError("output must preserve auxiliary qualification")
        auxiliary = read_declared(args.auxiliary_query_qualification, args.auxiliary_query_qualification_sha256)
        apply_auxiliary_query_profile(result, auxiliary)
        result["auxiliary_query_qualification_SHA256"] = args.auxiliary_query_qualification_sha256
    if bool(args.bigfir_auxiliary_query_qualification)!=bool(args.bigfir_auxiliary_query_qualification_sha256):
        raise ValueError('bigfir query qualification requires its exact SHA')
    if args.bigfir_auxiliary_query_qualification:
        if args.output.resolve()==args.bigfir_auxiliary_query_qualification.resolve():raise ValueError('output must preserve bigfir qualification')
        bigfir=read_declared(args.bigfir_auxiliary_query_qualification,args.bigfir_auxiliary_query_qualification_sha256)
        apply_bigfir_auxiliary_query_profile(result,bigfir)
        result['bigfir_auxiliary_query_qualification_SHA256']=args.bigfir_auxiliary_query_qualification_sha256
    result["native_qualification_SHA256"] = args.native_qualification_sha256
    write_compiled_source(args.output, result)


if __name__ == "__main__":
    main()
