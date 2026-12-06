"""Bounded, read-only inventory of three existing AA10 NetMission extractions.

Run in Linux Docker. Numeric types/flags/Index are observations, not semantics.
No package extraction, geometry conversion, runtime connection or data copying.
"""
from __future__ import annotations

import argparse
from collections import Counter
import datetime as dt
import hashlib
import json
import math
import os
from pathlib import Path
import struct
import sys
import tempfile

VERSION = 55
NODE_STRIDE = 60
LINK_STRIDE = 44
MAX_BYTES = 64 * 1024 * 1024
MAX_NODES = 200_000
MAX_LINKS = 1_000_000
MAX_KEYS = 4096
MAX_MANIFEST_BYTES = 2 * 1024 * 1024
DONOR = "forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029/assets"
ASSETS = "artifacts/zonego/assets-179"
SOURCES = (
    (f"{ASSETS}/extracted/game/worlds/main_world/paths/061_060/netmission0.bai",
     f"{ASSETS}/extracted-manifest.json", "records", "entry", "bytes",
     "game/worlds/main_world/paths/061_060/netmission0.bai"),
    (f"{ASSETS}/extracted/game/worlds/main_world/paths/061_058/netmission0.bai",
     f"{ASSETS}/route-extracted-manifest.json", "records", "entry", "bytes",
     "game/worlds/main_world/paths/061_058/netmission0.bai"),
    (f"{DONOR}/donor-ga/worlds/instance_training_camp_1on1_ga/zone/406/netmission0.bai",
     f"{DONOR}/donor-analysis.json", "manifest", "relative", "size", "zone/406/netmission0.bai"),
)


class InventoryError(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise InventoryError(message)


def increment(counter, key):
    require(key in counter or len(counter) < MAX_KEYS, "histogram cardinality limit")
    counter[key] += 1


def histogram(counter):
    return [{"value": key, "count": count} for key, count in sorted(counter.items())]


def inventory(stream, size, expected_sha256):
    """One sequential hashed record pass; retain only bounded ID->type and counters.

    Seekable input permits checking counts/extent before allocating the ID index.
    IDs use their raw uint32 bit pattern to resolve uint32 link endpoints. Index
    and obstacles are reported as int32, matching the archived field widths.
    """
    require(36 <= size <= MAX_BYTES, "input size limit or truncated header")
    require(len(expected_sha256) == 64 and all(c in "0123456789abcdef" for c in expected_sha256),
            "expected SHA-256 must be lowercase hexadecimal")
    stream.seek(0)
    header = stream.read(32)
    require(len(header) == 32, "truncated header")
    version = struct.unpack_from("<I", header)[0]
    require(version == VERSION, "unsupported version (only 55)")
    require(all(math.isfinite(v) for v in struct.unpack_from("<6f", header, 4)), "nonfinite bounds")
    node_count = struct.unpack_from("<I", header, 28)[0]
    require(node_count <= MAX_NODES, "node count limit")
    end_nodes = 32 + node_count * NODE_STRIDE
    require(end_nodes + 4 <= size, "node extent exceeds input")
    stream.seek(end_nodes)
    raw = stream.read(4)
    require(len(raw) == 4, "truncated link count")
    link_count = struct.unpack("<I", raw)[0]
    require(link_count <= MAX_LINKS, "link count limit")
    require(end_nodes + 4 + link_count * LINK_STRIDE == size, "link extent or trailing bytes")

    digest = hashlib.sha256()
    stream.seek(0)

    def read(count):
        raw = stream.read(count)
        require(len(raw) == count, "truncated record")
        digest.update(raw)
        return raw

    require(read(32) == header, "header changed during read")
    ids = {}
    kinds = {}
    high_bytes = Counter()
    for _ in range(node_count):
        raw = read(NODE_STRIDE)
        node_id = struct.unpack_from("<I", raw)[0]
        require(node_id not in ids, "duplicate node ID")
        require(all(math.isfinite(v) for v in struct.unpack_from("<9f", raw, 4)), "nonfinite node vector")
        kind, flag58, flag59 = struct.unpack_from("<HBB", raw, 56)
        index = struct.unpack_from("<i", raw, 40)[0]
        require(kind in kinds or len(kinds) < MAX_KEYS, "kind cardinality limit")
        state = kinds.setdefault(kind, {"count": 0, "index": Counter(), "flag58": Counter(),
                                       "flag59": Counter(), "flag_pair": Counter()})
        state["count"] += 1
        increment(state["index"], index)
        increment(state["flag58"], flag58)
        increment(state["flag59"], flag59)
        increment(state["flag_pair"], (flag58, flag59))
        increment(high_bytes, kind >> 8)
        ids[node_id] = kind

    require(struct.unpack("<I", read(4))[0] == link_count, "link count changed during read")
    pairs, link_tail = Counter(), Counter()
    self_links = 0
    for _ in range(link_count):
        raw = read(LINK_STRIDE)
        source, target = struct.unpack_from("<II", raw)
        require(source in ids and target in ids, "unresolved link endpoint")
        require(all(math.isfinite(v) for v in struct.unpack_from("<8f", raw, 8)), "nonfinite link field")
        increment(pairs, (ids[source], ids[target]))
        increment(link_tail, tuple(raw[40:44]))
        self_links += source == target
    require(not stream.read(1), "trailing bytes")
    require(digest.hexdigest() == expected_sha256, "input SHA-256 mismatch")
    observed = []
    for kind, state in sorted(kinds.items()):
        observed.append({"type_u16": kind, "low_byte": kind & 255, "high_byte": kind >> 8,
                         "count": state["count"], "index_i32": histogram(state["index"]),
                         "raw_byte_58": histogram(state["flag58"]),
                         "raw_byte_59": histogram(state["flag59"]),
                         "raw_bytes_58_59": histogram(state["flag_pair"])})
    return {"version": version, "bytes": size, "sha256": digest.hexdigest(),
            "node_stride": NODE_STRIDE, "link_stride": LINK_STRIDE,
            "node_count": node_count, "link_count": link_count,
            "node_types": observed, "type_high_byte_distribution": histogram(high_bytes),
            "links_by_directed_type_pair": [{"source_type_u16": a, "target_type_u16": b, "count": count}
                                            for (a, b), count in sorted(pairs.items())],
            "raw_link_bytes_40_43": histogram(link_tail), "self_links": self_links}


def load_manifest(path):
    require(path.stat().st_size <= MAX_MANIFEST_BYTES, "manifest size limit")
    raw = path.read_bytes()
    return json.loads(raw), hashlib.sha256(raw).hexdigest()


def inventory_source(root, spec):
    relative, manifest_path, collection, entry_key, size_key, entry = spec
    manifest, manifest_sha = load_manifest(root / manifest_path)
    matches = [row for row in manifest[collection] if row[entry_key] == entry]
    require(len(matches) == 1, "missing or ambiguous provenance entry")
    source = matches[0]
    with (root / relative).open("rb") as stream:
        before = os.fstat(stream.fileno())
        require(before.st_size == source[size_key], "provenance size mismatch")
        result = inventory(stream, before.st_size, source["sha256"].lower())
        after = os.fstat(stream.fileno())
        require((before.st_size, before.st_mtime_ns, before.st_ino) ==
                (after.st_size, after.st_mtime_ns, after.st_ino), "input changed during read")
    result["input_relative_to_project"] = relative
    result["provenance"] = {"manifest_relative_to_project": manifest_path,
                            "manifest_sha256": manifest_sha, "entry": source,
                            "source_identity_metadata": {key: manifest[key] for key in (
                                "source_bytes", "source_mtime_utc", "source_footer_sha256",
                                "whole_package_hash", "source_read_only") if key in manifest},
                            "role": "existing retail extraction; not custom411"}
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project-root", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    require(sys.platform == "linux", "execute the inventory only in Linux Docker")
    started = dt.datetime.now(dt.timezone.utc).isoformat()
    results = [inventory_source(args.project_root, spec) for spec in SOURCES]
    require(len({result["sha256"] for result in results}) == len(results), "duplicate input payload")
    report = {"schema_version": 1, "profile": "existing-retail-netmission-kinds-v1",
              "started_at_utc": started, "completed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
              "reader_sha256": hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
              "execution_platform": sys.platform, "inputs": results,
              "limits": {"input_bytes": MAX_BYTES, "nodes": MAX_NODES, "links": MAX_LINKS,
                         "keys_per_histogram": MAX_KEYS, "manifest_bytes": MAX_MANIFEST_BYTES},
              "coverage": {"existing_payloads": len(results), "input_bytes": sum(r["bytes"] for r in results),
                           "nodes": sum(r["node_count"] for r in results),
                           "links": sum(r["link_count"] for r in results)},
              "synthetic_inputs_in_retail_counts": 0, "full_input_copies": 0,
              "native_route_parity": False, "map_complete": False,
              "functional_zone_memory_saving_measured": False}
    args.output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", dir=args.output.parent, delete=False) as stream:
        pending = Path(stream.name)
        json.dump(report, stream, ensure_ascii=False, indent=2)
        stream.write("\n")
    pending.replace(args.output)
    print(json.dumps({"output": str(args.output), "coverage": report["coverage"]}))


if __name__ == "__main__":
    try:
        main()
    except (InventoryError, OSError, KeyError, json.JSONDecodeError) as exc:
        print(f"Inventory rejected: {exc}", file=sys.stderr)
        sys.exit(1)
