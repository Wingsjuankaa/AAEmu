"""Complete raw CGF/physical-stream projection checks; not collision parity."""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path


def require(condition, message):
    if not condition:
        raise ValueError(message)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def compare_cgf(expected, actual):
    for key, value in {"schema_version": 1, "profile": "raw-cgf-744-745-unique-ids",
                       "input_sha256": expected["file_sha256"], "input_bytes": expected["bytes"],
                       "magic_hex": "43727954656b0000", "file_type_raw_hex": expected["file_type_word"],
                       "file_version": int(expected["version_word"], 16), "table_offset": expected["table_offset"],
                       "chunk_count": expected["table_count"], "index_bytes": 8 * expected["table_count"],
                       "chunk_order": "signed-id-ascending"}.items():
        require(actual[key] == value, "CGF header differs: " + key)
    require(len(actual["chunks"]) == len(expected["chunks"]) == expected["table_count"], "CGF chunk count differs")
    ids = [r["id"] for r in actual["chunks"]]
    require(ids == sorted(set(ids)), "CGF ID ordering/uniqueness differs")
    rows = sorted(actual["chunks"], key=lambda r: r["table_row"])
    for i, (got, want) in enumerate(zip(rows, expected["chunks"])):
        raw = want["table_row_u32"]
        version, ident = int(raw[1], 16), int(raw[3], 16)
        ident = ident if ident < 0x80000000 else ident - 0x100000000
        for key, value in {"table_row": i, "type_raw_hex": raw[0], "version_raw_hex": raw[1],
                           "version_low31": version & 0x7fffffff, "version_high_bit": bool(version >> 31),
                           "id": ident, "offset": want["slot2_observed_offset"], "size": want["bytes"],
                           "raw_sha256": want["sha256"]}.items():
            require(got[key] == value, "CGF complete chunk projection differs: " + key)
    return {"chunks": len(rows), "complete_raw_projection_matches": True}


PHYSICAL_SECTIONS = {
    "metadata64": "descriptor_metadata64", "kind_word": "geometry_kind",
    "box64": "CBoxGeom_primitive64", "single_tree_box64": "CSingleBoxTree_box64",
    "single_tree_word": "CSingleBoxTree_field50", "vertex_map_u16": "vertex_map_u16",
    "vertices_xyz_f32": "embedded_vertices_xyz_f32", "archived_indices_u16": "embedded_triangle_indices_u16",
    "materials_u8": "embedded_triangle_materials_u8", "skipped16": "skipped_native16",
    "parameter_pairs": "four_interleaved_runtime_parameter_pairs", "cobb_nodes72": "COBBTree_raw_nodes_stride72",
    "cobb_trailer16": "COBBTree_trailer4words",
}


def compare_physical(expected, actual, blob):
    require(sha(blob) == expected["blob_sha256"] and len(blob) == expected["blob_bytes"], "Physical input identity differs")
    require(expected["bytes_remaining"] == 0 and expected["cursor"] == len(blob), "Reference did not close EOF")
    for key, value in {"schema_version": 1, "profile": "observed-physical-stream-box-or-embedded-trimesh",
                       "input_sha256": expected["blob_sha256"], "input_bytes": len(blob), "index_bytes": 0,
                       "kind_raw": expected["geometry_kind"], "descriptor_metadata64_hex": expected["descriptor_metadata64_hex"],
                       "collision_queries_enabled": False}.items():
        require(actual[key] == value, "Physical metadata differs: " + key)
    reads = {r["label"]: r for r in expected["reads"]}
    wanted = {name for name, label in PHYSICAL_SECTIONS.items() if label in reads and reads[label]["bytes"]}
    require(set(actual["sections"]) == wanted, "Physical section set differs")
    for name in wanted:
        native = reads[PHYSICAL_SECTIONS[name]]
        got = actual["sections"][name]
        require(got == {"offset": native["offset"], "bytes": native["bytes"], "sha256": native["sha256"]},
                "Physical read span differs: " + name)
        require(sha(blob[got["offset"]:got["offset"] + got["bytes"]]) == got["sha256"], "Physical raw bytes differ")
    if expected["geometry_kind"] == 0:
        require(actual["box64_hex"] == blob[72:136].hex(), "Physical box bits differ")
        require(actual["single_tree_box64_hex"] == expected["tree"]["box64_hex"], "Single-box tree bits differ")
        require(actual["single_tree_word_raw_hex"] == f"{expected['tree']['field50'] & 0xffffffff:08x}", "Single-box trailer differs")
    else:
        mesh, tree, got = expected["mesh"], expected["tree"], actual["mesh"]
        flag = lambda label: blob[reads[label]["offset"]]
        fields = {"vertex_count": mesh["vertex_count"], "triangle_count": mesh["triangle_count"],
                  "field_a8_raw_hex": f"{mesh['fieldA8'] & 0xffffffff:08x}",
                  "flags_raw_hex": f"{int(mesh['serialized_flags'], 16):08x}",
                  "has_vertex_map_raw": flag("has_vertex_map"), "external_selector_raw": flag("external_triangle_selector"),
                  "has_materials_raw": flag("has_material_bytes"), "mode_raw": mesh["mode"],
                  "tree_kind_raw": tree["kind"], "tree_node_count": tree["node_count"]}
        require(got == fields, "Physical mesh header differs")
        require(actual["mapped_indices_u32_sha256"] == mesh["mapped_indices_u32_sha256"], "Mapped triangle indices differ")
        require(actual["skipped16_hex"] == mesh["skipped16_hex"], "Opaque skipped bytes differ")
        require(actual["parameter_pairs_u32"] == mesh["parameter_pairs_words"], "Opaque parameter words differ")
        require(actual["tree_trailer16_hex"] == tree["trailer4words_hex"], "Tree trailer differs")
    return {"kind": expected["geometry_kind"], "bytes": len(blob), "complete_raw_projection_matches": True}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--kind", choices=["cgf", "physical"], required=True)
    parser.add_argument("--reference", type=Path, required=True)
    parser.add_argument("--report", type=Path, required=True)
    parser.add_argument("--asset", required=True)
    parser.add_argument("--blob", type=Path)
    args = parser.parse_args()
    for path in [args.reference, args.report]:
        require(path.stat().st_size <= 16 * 1024 * 1024, "JSON report budget exceeded")
    reference = json.loads(args.reference.read_text(encoding="utf-8-sig"))
    actual = json.loads(args.report.read_text(encoding="utf-8-sig"))
    source = reference["cgfs" if args.kind == "cgf" else "samples"]
    key = "archive_path" if args.kind == "cgf" else "path"
    matches = [row for row in source if row[key] == args.asset]
    require(len(matches) == 1, "Expected one unique pinned input")
    if args.kind == "physical":
        require(args.blob is not None and args.blob.stat().st_size <= 64 * 1024 * 1024, "Physical blob budget exceeded")
        result = compare_physical(matches[0], actual, args.blob.read_bytes())
    else:
        result = compare_cgf(matches[0], actual)
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
