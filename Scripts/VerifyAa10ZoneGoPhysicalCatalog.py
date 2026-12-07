"""Compare the retained physical consumer and every packed stream to its source."""
from __future__ import annotations

import argparse
import copy
import hashlib
import json
from pathlib import Path
import statistics
import struct


def require(condition, message):
    if not condition:
        raise ValueError(message)


def read(path):
    require(path.stat().st_size <= 16 * 1024 * 1024, "JSON report budget")
    return json.loads(path.read_text(encoding="utf-8-sig"))


def sha(data):
    return hashlib.sha256(data).hexdigest()


def common(models):
    models = copy.deepcopy(models)
    for model in models:
        for slot in model["slots"]:
            slot.pop("pack_storage_span", None)
    return models


def verify(root, bindings):
    compiled = read(root / "compile-a.json")
    require(compiled["mode"] == "compile" and compiled["profile"] == "archived-Node-Slot-Physical-v1" and
            compiled["collision_queries_enabled"] is False and compiled["functional_zone_memory_saving_measured"] is False,
            "Unsupported compiled profile/scope")
    require(compiled == read(root / "compile-b.json"), "Compiler fresh-process reports differ")
    pack = (root / "models-a.pack").read_bytes()
    require(pack == (root / "models-b.pack").read_bytes(), "Compiler fresh-process bytes differ")
    require(compiled["pack_sha256"] == sha(pack) and compiled["pack_bytes"] == len(pack), "Pack identity differs")
    inputs = read(root / "inputs.json")["sources"]
    require(len(inputs) == len(compiled["models"]) == 3, "Explicit three-model scope differs")
    expected, measurements, reports = common(compiled["models"]), {}, []
    for mode in ["cgf-baseline", "pack-load"]:
        deltas = []
        for index in range(1, 4):
            report = read(root / (mode + "-" + str(index) + ".json"))
            require(report["mode"] == mode and report["profile"] == "archived-Node-Slot-Physical-v1", "Consumer profile differs")
            require(report["collision_queries_enabled"] is False and report["functional_zone_memory_saving_measured"] is False, "Unsupported scope claim")
            require(common(report["models"]) == expected, "Complete common consumer differs")
            memory = report["memory"]
            require(memory["retained_cohorts"] == 1, "Measurement cohort differs")
            require(memory["delta_heap_signed"] == memory["heap_alloc_after"] - memory["heap_alloc_before"], "Signed delta differs")
            require(memory["goos"] == "linux" and memory["goarch"] == "amd64", "Measurement platform differs")
            deltas.append(memory["delta_heap_signed"])
            reports.append(report)
        measurements[mode] = {"signed_heap_deltas": deltas, "median": statistics.median(deltas), "range": max(deltas) - min(deltas)}
    streams = set()
    for source, model in zip(inputs, compiled["models"], strict=True):
        raw = Path(source["path"]).read_bytes()
        prior = read(bindings / (Path(source["key"]).stem + ".json"))
        require(source["key"] == model["key"] and sha(raw) == model["source_cgf_sha256"] == source["sha256"] == prior["input_sha256"], "Original source identity differs")
        require(len(raw) == model["source_cgf_bytes"] == prior["input_bytes"], "Original source size differs")
        header = model["source_cgf_header"]
        require(header == {"Magic": list(raw[:8]), "FileType": struct.unpack_from("<I", raw, 8)[0],
                           "Version": struct.unpack_from("<I", raw, 12)[0], "TableOffset": struct.unpack_from("<I", raw, 16)[0]}, "Source header differs")
        node = model["node"]
        for key, old in [("NodeChunk", "node_chunk"), ("MeshChunk", "mesh_chunk"), ("MaterialChunk", "direct_material_chunk_raw"),
                         ("ArchivedMeshID", "archived_mesh_id"), ("ArchivedParentID", "archived_parent_id"),
                         ("ArchivedMaterialID", "archived_material_id"), ("LocalMatrix34Bits", "local_matrix34_bits")]:
            require(node[key] == prior[old], "Original node field differs: " + key)
        require(bytes(node["NameRaw"]).hex() == prior["node_name64_raw_hex"], "Original Node name differs")
        require(len(model["slots"]) == len(prior["physics_slots"]) == 4, "Four slots required")
        for got, old in zip(model["slots"], prior["physics_slots"], strict=True):
            slot = got["source_slot"]
            require(slot["Slot"] == old["slot"] and slot["RegistrationType"] == old["registration_type_raw"] and
                    slot["ArchivedChunkID"] == old["archived_physics_chunk_id"] and slot["Present"] == old["present"], "Slot identity/absence differs")
            if slot["Present"]:
                require(slot["SourceChunk"] == old["source_chunk"] and slot["Stream"] == old["stream_file_span"], "Original CGF span differs")
                require(bytes(slot["Header40Raw"]).hex() == old["header40_raw_hex"], "Physical source header differs")
                original, stored = slot["Stream"], got["pack_storage_span"]
                body = pack[stored["Offset"]:stored["Offset"] + stored["Size"]]
                require(body == raw[original["Offset"]:original["Offset"] + original["Size"]], "Packed bytes differ from original CGF")
                require(sha(body) == got["physical_sha256"] == old["stream_sha256"] and got["physical_kind"] == old["physical_kind_raw"], "Physical identity/kind differs")
                streams.add(got["physical_sha256"])
    require(len(streams) == compiled["unique_streams"], "Unique streams differ")
    negative_checks = 0
    for mutate in [lambda r: r[0]["node"].update(ArchivedParentID=1),
                   lambda r: r[0]["slots"][0]["source_slot"]["Stream"].update(Offset=0),
                   lambda r: r[0]["slots"][0].pop("physical_kind")]:
        bad = copy.deepcopy(reports[0]["models"])
        mutate(bad)
        require(common(bad) != expected, "Consumer comparator accepted a negative")
        negative_checks += 1
    return {"succeeded": True, "models": 3, "common_profiles_compared": 6, "all_stream_bytes_equal_to_original_cgf": True,
            "pack_sha256": sha(pack), "pack_bytes": len(pack), "unique_streams": len(streams),
            "measurements": measurements, "negative_comparison_checks": negative_checks,
            "measurement_scope": "Go heap of one retained physical-input cohort, not RSS or a functional Zone",
            "functional_zone_memory_saving_measured": False, "collision_queries_enabled": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--bindings", type=Path, required=True)
    args = parser.parse_args()
    print(json.dumps(verify(args.root, args.bindings), sort_keys=True))


if __name__ == "__main__":
    main()
