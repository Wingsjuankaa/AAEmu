"""Compare every archived name/record and expose incomplete catalog coverage."""
from __future__ import annotations

import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path

from VerifyAa10ZoneGoPlacements import project as project_placements
from VerifyAa10ZoneGoCompiledCell import require


def verify(cell, catalog, compiled, report):
    raw = cell.read_bytes()
    placements = project_placements(raw)
    models = compiled["models"]
    lookup = {m["key"]: (i, m["source_cgf_sha256"]) for i, m in enumerate(models)}
    require(len(lookup) == len(models), "Unique catalog keys")
    expected = {"schema_version": 1, "profile": "archived-physical-reference-coverage-v1",
                "cell_sha256": hashlib.sha256(raw).hexdigest(), "cell_bytes": len(raw),
                "catalog_sha256": hashlib.sha256(catalog.read_bytes()).hexdigest(), "catalog_bytes": catalog.stat().st_size,
                "cell_node_count": placements["node_count"], "placement_index_bytes": placements["record_index_bytes"],
                "name_resolution_index_bytes": placements["tables"][0]["row_count"] * 8,
                "collision_queries_enabled": False, "native_runtime_readiness_accepted": False,
                "world_pose_resolved": False, "material_surfaces_resolved": False}
    use = Counter(r["model_index"] for r in placements["records"] if r["kind"] == 1 and r["model_index"] >= 0)
    names, records, statuses = [], [], Counter()
    for index, hex260 in enumerate(placements["tables"][0]["raw_records_hex"]):
        data = bytes.fromhex(hex260)
        name = data[4:].split(b"\0", 1)
        issue = ""
        if not name[0]:
            issue = "empty_archived_name_native_skips_lookup"
        elif len(name) != 2:
            issue = "no_nul_within_path256_portable_gate"
        else:
            try:
                key = name[0].decode("utf-8")
            except UnicodeDecodeError:
                issue = "non_utf8_catalog_key_portable_gate"
        row, source_sha = lookup.get(key, (-1, None)) if not issue else (-1, None)
        status = "unsupported_name_profile" if issue else "catalogued" if row >= 0 else "missing_catalog_model"
        item = {"model_name_index": index, "name_raw260_hex": hex260, "brush_references": use[index],
                "reference_status": status, "catalog_row": row}
        if issue:
            item["name_issue"] = issue
        else:
            item["exact_key"] = key
        if source_sha:
            item["catalog_source_cgf_sha256"] = source_sha
        names.append(item)
    for index, record in enumerate(placements["records"]):
        meta = {"Node": record["node"], "PayloadOffset": record["payload_relative_offset"], "FileOffset": record["offset"],
                "Kind": record["kind"], "Bytes": record["bytes"]}
        item = {"row": index, "record": meta, "raw_body_sha256": record["raw_sha256"]}
        if record["kind"] == 1:
            reference = record["model_index"]
            status, row = ("absent_archived_reference", -1) if reference < 0 else (names[reference]["reference_status"], names[reference]["catalog_row"])
            item.update(brush={"BoundsBits": record["bounds_bits"], "TransformBits": record["matrix12_words"],
                               "StatObjectIndex": reference, "MaterialIndex": record["material_index"]},
                        reference_status=status, catalog_row=row)
            statuses[status] += 1
        else:
            item.update(decal={"MaterialWord": record["material_word"], "MaterialIndex": record["material_low24"],
                               "MaterialHighByte": record["material_high8"]}, reference_status="decal_not_physical")
        records.append(item)
    name_statuses = Counter(n["reference_status"] for n in names)
    expected["coverage"] = {"Records": len(records), "BrushRecords": placements["brush_count"], "DecalRecords": placements["decal_count"],
                            "ModelNames": len(names), "ReferencedModelNames": len(use), "CataloguedModelNames": name_statuses["catalogued"],
                            "MissingModelNames": name_statuses["missing_catalog_model"], "UnsupportedModelNames": name_statuses["unsupported_name_profile"],
                            "BrushCatalogued": statuses["catalogued"], "BrushMissingModel": statuses["missing_catalog_model"],
                            "BrushUnsupportedName": statuses["unsupported_name_profile"], "BrushAbsentReference": statuses["absent_archived_reference"],
                            "AllBrushModelsCatalogued": statuses["catalogued"] == placements["brush_count"]}
    expected.update(model_names=names, records=records)
    require(report == expected, "Complete physical reference coverage projection differs")
    return {"physical_scene_references": "passed", "records": len(records), "model_names": len(names),
            "brushes_catalogued": statuses["catalogued"], "brushes_missing": statuses["missing_catalog_model"],
            "decals_separate": placements["decal_count"], "all_brush_models_catalogued": expected["coverage"]["AllBrushModelsCatalogued"],
            "collision_queries_enabled": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ["cell", "catalog", "compiled", "report"]:
        parser.add_argument("--" + name, type=Path, required=True)
    args = parser.parse_args()
    require(args.cell.stat().st_size <= 64*1024*1024 and args.catalog.stat().st_size <= 128*1024*1024 and
            args.compiled.stat().st_size <= 16*1024*1024 and args.report.stat().st_size <= 256*1024*1024, "Input/report budgets")
    print(json.dumps(verify(args.cell, args.catalog, json.loads(args.compiled.read_text()), json.loads(args.report.read_text())), sort_keys=True))


if __name__ == "__main__":
    main()
