"""Complete archived type-1/9 projection against a separately parsed cell."""
from __future__ import annotations

import argparse
import copy
import hashlib
import json
from pathlib import Path
import struct

from VerifyAa10ZoneGoCompiledCell import project as project_cell, require


def project(data):
    cell = project_cell(data)
    records = []
    for node in cell["nodes"]:
        start, length = node["payload_offset"], node["payload_bytes"]
        at, end = start, start + length
        while at < end:
            require(end - at >= 4, "Partial record type")
            kind = struct.unpack_from("<I", data, at)[0]
            require(kind in (1, 9), "Unsupported record type")
            size = 132 if kind == 1 else 115
            require(size <= end - at, "Partial record")
            raw = data[at + 4:at + size]
            row = {"node": node["row"], "offset": at, "payload_relative_offset": at - start,
                   "kind": kind, "bytes": size, "raw_sha256": hashlib.sha256(raw).hexdigest()}
            if kind == 1:
                model, material = struct.unpack_from("<i", raw, 123)[0], struct.unpack_from("<i", raw, 115)[0]
                require(model < cell["tables"][0]["row_count"] and material < cell["tables"][1]["row_count"], "Brush references")
                row.update(model_index=model, material_index=material,
                           bounds_bits=list(struct.unpack_from("<6I", raw)),
                           matrix12_words=list(struct.unpack_from("<12I", raw, 67)))
            else:
                material = struct.unpack_from("<I", raw, 107)[0]
                require((material & 0xffffff) < cell["tables"][1]["row_count"], "Decal material")
                row.update(material_word=material, material_low24=material & 0xffffff, material_high8=material >> 24)
            records.append(row)
            at += size
        require(at == end, "Record framing did not close payload")
    return {"schema_version": 1, "profile": "compiled-placement-records-types-1-9-v1",
            "input_sha256": cell["input_sha256"], "input_bytes": len(data), "node_count": len(cell["nodes"]),
            "cell_index_bytes": cell["index_bytes"], "record_index_bytes": len(records) * 8,
            "record_count": len(records), "brush_count": sum(r["kind"] == 1 for r in records),
            "decal_count": sum(r["kind"] == 9 for r in records), "collision_queries_enabled": False,
            "tables": cell["tables"], "records": records}


def compare(data, report):
    require(report == project(data), "Complete placement record projection differs")
    return {"compiled_placements": "passed", "records": report["record_count"],
            "brushes": report["brush_count"], "decals": report["decal_count"],
            "collision_queries_enabled": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cell", type=Path, required=True)
    parser.add_argument("--sha256", required=True)
    parser.add_argument("--report", type=Path, required=True)
    parser.add_argument("--negative-self-check", action="store_true")
    args = parser.parse_args()
    require(args.cell.stat().st_size <= 64 * 1024 * 1024 and args.report.stat().st_size <= 256 * 1024 * 1024, "Input/report budget")
    data = args.cell.read_bytes()
    require(hashlib.sha256(data).hexdigest() == args.sha256, "Cell SHA differs")
    report = json.loads(args.report.read_text(encoding="utf-8-sig"))
    result = compare(data, report)
    if args.negative_self_check:
        brush = next(i for i, r in enumerate(report["records"]) if r["kind"] == 1)
        decal = next(i for i, r in enumerate(report["records"]) if r["kind"] == 9)
        mutations = [lambda r: r.update(collision_queries_enabled=True),
                     lambda r: r["records"][brush].update(model_index=r["records"][brush]["model_index"] + 1),
                     lambda r: r["records"][brush]["matrix12_words"].__setitem__(0, r["records"][brush]["matrix12_words"][0] ^ 1),
                     lambda r: r["records"][decal].update(material_high8=256),
                     lambda r: r["records"].pop()]
        for mutate in mutations:
            bad = copy.deepcopy(report)
            mutate(bad)
            try:
                compare(data, bad)
            except ValueError:
                continue
            raise ValueError("Negative comparison accepted")
        result["negative_comparison_checks"] = len(mutations)
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
