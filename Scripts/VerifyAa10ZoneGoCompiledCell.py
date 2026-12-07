"""Independent raw cell framing reference; no object placement simulation."""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import struct


def require(condition, message):
    if not condition:
        raise ValueError(message)


def project(data):
    require(41 <= len(data) <= 64 * 1024 * 1024, "Cell byte budget")
    at, tables, nodes = 0, [], []
    for _ in range(2):
        require(at + 4 <= len(data), "Truncated count")
        count = struct.unpack_from("<i", data, at)[0]
        at += 4
        require(0 <= count <= 100_000 and count * 260 <= len(data) - at, "Name table range")
        tables.append({"row_count": count, "raw_records_hex": [data[at + i * 260:at + (i + 1) * 260].hex() for i in range(count)]})
        at += count * 260

    def node(parent, slot, depth):
        nonlocal at
        require(depth < 64 and len(nodes) < 200_000 and at + 33 <= len(data), "Node budget/header")
        offset = at
        version, *bounds, size = struct.unpack_from("<7Ii", data, at)
        mask = data[at + 32]
        at += 33
        require(version == 2 and 0 <= size <= len(data) - at, "Node version/payload range")
        row = len(nodes)
        nodes.append({"row": row, "parent": parent, "slot": slot, "depth": depth, "offset": offset,
                      "bounds_bits": bounds, "payload_offset": at, "payload_bytes": size,
                      "payload_sha256": hashlib.sha256(data[at:at + size]).hexdigest(), "children_mask": mask})
        at += size
        for child in range(8):
            if mask & (1 << child):
                node(row, child, depth + 1)

    node(-1, -1, 0)
    require(at == len(data), "Trailing bytes")
    return {"schema_version": 1, "profile": "compiled-cell-raw-framing-v2",
            "input_sha256": hashlib.sha256(data).hexdigest(), "input_bytes": len(data),
            "index_bytes": len(nodes) * 12, "collision_queries_enabled": False, "tables": tables, "nodes": nodes}


def compare(data, report):
    require(report == project(data), "Complete raw cell projection differs")
    return {"compiled_cell_framing": "passed", "nodes": len(report["nodes"]),
            "names": [t["row_count"] for t in report["tables"]],
            "payload_bytes": sum(n["payload_bytes"] for n in report["nodes"]),
            "collision_queries_enabled": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cell", type=Path, required=True)
    parser.add_argument("--sha256", required=True)
    parser.add_argument("--report", type=Path, required=True)
    args = parser.parse_args()
    require(args.cell.stat().st_size <= 64 * 1024 * 1024 and args.report.stat().st_size <= 256 * 1024 * 1024, "Input/report budget")
    data = args.cell.read_bytes()
    require(hashlib.sha256(data).hexdigest() == args.sha256, "Cell SHA differs")
    result = compare(data, json.loads(args.report.read_text(encoding="utf-8-sig")))
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    main()
