"""Compare explicit archived bindings, without promoting them to colliders."""
from __future__ import annotations

import argparse
import copy
import json
from pathlib import Path


def require(condition, message):
    if not condition:
        raise ValueError(message)


def chunk(row, ordinal):
    raw = [int(x, 16) for x in row["table_row_u32"]]
    ident = raw[3] if raw[3] < 0x80000000 else raw[3] - 0x100000000
    return {"TableRow": ordinal, "TypeRaw": raw[0], "VersionRaw": raw[1], "ID": ident,
            "Offset": row["slot2_observed_offset"], "Size": row["bytes"]}


def compare(sample, inventory, vectors, report):
    require(len(sample["nodes"]) == 1, "Reference single-node scope")
    node = sample["nodes"][0]
    require(report["schema_version"] == 1 and report["profile"] == "single-node823-mesh800-identity-compiled-streams", "Profile differs")
    for key in ["native_runtime_path_selected", "material_surfaces_resolved", "collider_constructed", "collision_queries_enabled"]:
        require(report[key] is False, "Unsupported runtime claim: " + key)
    expected = {"input_sha256": sample["cgf_sha256"], "input_bytes": inventory["bytes"],
                "cgf_index_bytes": inventory["table_count"] * 8,
                "buffer_ownership": "shared immutable complete CGF buffer; private physical subspans",
                "node_name64_raw_hex": node["name"]["raw_hex"], "node_name_cstring_hex": node["name"]["cstring_hex"],
                "node_name_display_utf8_replacement": node["name"]["display_utf8_replacement"],
                "archived_mesh_id": node["mesh_chunk_id"], "archived_parent_id": node["parent_chunk_id_raw"],
                "archived_material_id": node["material_chunk_id"],
                "local_matrix34_bits": [int(x, 16) for x in node["local_matrix34_bits_before_zero_translation_scale"]]}
    for key, value in expected.items():
        require(report[key] == value, "Node/input differs: " + key)
    chunks = {r["slot3_raw_id"]: chunk(r, i) for i, r in enumerate(inventory["chunks"])}
    for key, ident in [("node_chunk", node["node_chunk_id"]), ("mesh_chunk", node["mesh_chunk_id"]),
                       ("direct_material_chunk_raw", node["material_chunk_id"])]:
        require(report[key] == chunks[ident], "Complete selected chunk metadata differs")
    require(len(report["physics_slots"]) == len(node["physics_slots"]) == 4, "Four slots required")
    kinds = {row["blob_sha256"]: row["geometry_kind"] for row in vectors["samples"]}
    unique = {}
    for got, want in zip(report["physics_slots"], node["physics_slots"]):
        expected = {"slot": want["slot"], "registration_type_raw": int(want["statobj_registration_type_hex"], 16),
                    "archived_physics_chunk_id": want["chunk_id_raw"], "present": want["present"]}
        if want["present"]:
            expected.update(source_chunk=chunks[want["chunk_id_raw"]],
                            stream_file_span={"Offset": want["stream_file_offset"], "Size": want["stream_bytes"]},
                            header40_raw_hex=want["embedded_header16_hex"] + want["data_size"].to_bytes(4, "little").hex() + want["opaque_header20_hex"],
                            stream_sha256=want["stream_sha256"], physical_kind_raw=kinds[want["stream_sha256"]])
            unique[want["chunk_id_raw"]] = want["stream_bytes"]
        require(got == expected, "Complete slot projection differs")
    require(report["unique_stream_view_bytes"] == sum(unique.values()), "Retained stream view accounting differs")
    return {"cgf_binding": "passed", "node_id": node["node_chunk_id"], "referenced_streams": len(unique),
            "collision_queries_enabled": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ["bindings", "inventory", "vectors", "report"]:
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--asset", required=True)
    parser.add_argument("--negative-self-check", action="store_true")
    args = parser.parse_args()
    def read(path):
        require(path.stat().st_size <= 16 * 1024 * 1024, "Report budget")
        return json.loads(path.read_text(encoding="utf-8-sig"))
    def select(rows):
        rows = [r for r in rows if r["archive_path"] == args.asset]
        require(len(rows) == 1, "Unique archived asset required")
        return rows[0]
    sample, inventory = select(read(args.bindings)["samples"]), select(read(args.inventory)["cgfs"])
    vectors, report = read(args.vectors), read(args.report)
    result = compare(sample, inventory, vectors, report)
    if args.negative_self_check:
        mutations = [lambda r: r.update(collider_constructed=True),
                     lambda r: r["node_chunk"].update(ID=r["node_chunk"]["ID"] + 1),
                     lambda r: r["physics_slots"][0]["stream_file_span"].update(Offset=0),
                     lambda r: r["physics_slots"][0].pop("physical_kind_raw")]
        for mutate in mutations:
            bad = copy.deepcopy(report)
            mutate(bad)
            try:
                compare(sample, inventory, vectors, bad)
            except (ValueError, KeyError):
                continue
            raise ValueError("Negative comparison accepted")
        result["negative_comparison_checks"] = len(mutations)
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
