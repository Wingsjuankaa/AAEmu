"""Compile a partial, lossless columnar data bundle. Never a complete gameplay catalog.

Reads the authoritative SQLite in immutable read-only mode. No client/runtime copy.
Binary format ZGCAT001: tables/columns with null bitmaps, 8-byte values and one
interned UTF-8 pool. Boolean storage strings remain strings (no guessed coercion).
"""
from __future__ import annotations

import argparse
import hashlib
import json
import math
import sqlite3
import struct
import tempfile
import os
from pathlib import Path

TABLES = ("npcs", "npc_spawners", "npc_spawner_npcs", "npc_groups", "npc_group_members")
MOVEMENT_TABLES = ("models", "actor_models", "game_stances")
CONTROL_COLUMNS = {
    "game_schedules": ("id",),
    "game_schedule_spawners": ("id", "game_schedule_id", "spawner_id"),
    "tower_defs": ("id", "target_npc_spawner_id"),
    "tower_def_progs": ("id", "tower_def_id"),
    "tower_def_prog_spawn_targets": ("id", "tower_def_prog_id", "spawn_target_type", "spawn_target_id", "despawn_on_next_step"),
}
MAGIC = b"ZGCAT001"
MAX_PACK = 128 * 1024 * 1024


def quoted(name: str) -> str:
    return '"' + name.replace('"', '""') + '"'


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as source:
        for block in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def compile_catalog(source: Path, output: Path, tables=TABLES, projected_columns=None) -> dict:
    source = source.resolve(strict=True)
    output = output.resolve()
    if source == output:
        raise ValueError("Output cannot replace input")
    if projected_columns is not None and set(projected_columns) != set(tables):
        raise ValueError("Projection must specify every selected table exactly")
    connection = sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True)
    connection.execute("PRAGMA query_only=ON")
    pool = bytearray()
    interned: dict[str, tuple[int, int]] = {}
    body = bytearray(MAGIC + struct.pack("<I", len(tables)))
    manifest_tables = []

    def text(value: str) -> None:
        encoded = value.encode("utf-8")
        if len(encoded) > 65535:
            raise ValueError("Metadata string too long")
        body.extend(struct.pack("<H", len(encoded)))
        body.extend(encoded)

    try:
        for table in tables:
            schema = list(connection.execute(f"PRAGMA table_info({quoted(table)})"))
            if not schema or schema[0][1] != "id":
                raise ValueError(f"Expected first column id: {table}")
            source_column_count = len(schema)
            if projected_columns is not None:
                names = projected_columns[table]
                available = {r[1]: r for r in schema}
                if not names or names[0] != "id" or len(set(names)) != len(names) or set(names) - set(available):
                    raise ValueError(f"Invalid projected columns: {table}")
                schema = [available[name] for name in names]
            rows = connection.execute(f"SELECT COUNT(*) FROM {quoted(table)}").fetchone()[0]
            if rows * len(schema) * 8 + len(body) > MAX_PACK:
                raise ValueError("Table exceeds prototype data budget")
            text(table)
            body.extend(struct.pack("<IH", rows, len(schema)))
            column_manifest = []
            columns = [{"name": r[1], "declared": r[2], "kind": 0,
                        "nulls": bytearray((rows + 7) // 8), "values": bytearray(),
                        "storage": set(), "null_count": 0} for r in schema]
            count, previous_id = 0, -1
            # One sequential pass: rescanning a wide table per column is very
            # expensive through Docker Desktop's read-only Windows bind mount.
            fields = ",".join(quoted(r[1]) for r in schema)
            for count, record in enumerate(connection.execute(f"SELECT {fields} FROM {quoted(table)} ORDER BY id"), 1):
                identity = record[0]
                if not isinstance(identity, int) or identity <= previous_id or identity < 0:
                    raise ValueError(f"Invalid or duplicate identity: {table}")
                previous_id = identity
                if count > rows:
                    raise ValueError(f"Input changed while reading {table}")
                for column, value in zip(columns, record, strict=True):
                    values = column["values"]
                    if value is None:
                        column["nulls"][(count - 1) // 8] |= 1 << ((count - 1) % 8)
                        column["null_count"] += 1
                        values.extend(b"\0" * 8)
                        continue
                    if isinstance(value, int):
                        actual = 1
                        column["storage"].add("integer")
                    elif isinstance(value, float):
                        actual = 2
                        column["storage"].add("real")
                    elif isinstance(value, str):
                        actual = 3
                        column["storage"].add("text")
                    else:
                        raise ValueError(f"Unsupported blob/storage: {table}.{column['name']}")
                    kind = column["kind"]
                    if kind == 0:
                        column["kind"] = kind = actual
                    elif kind != actual:
                        if {kind, actual} - {1, 2}:
                            raise ValueError(f"Mixed storage: {table}.{column['name']}")
                        if kind == 1:
                            # Promote numeric columns only when all prior integers
                            # fit exactly in f64; never round a large integer ID.
                            for offset in range(0, len(values), 8):
                                old = struct.unpack_from("<q", values, offset)[0]
                                if int(float(old)) != old:
                                    raise ValueError("Lossy numeric promotion")
                                struct.pack_into("<d", values, offset, old)
                            column["kind"] = kind = 2
                    if kind == 1:
                        values.extend(struct.pack("<q", value))
                    elif kind == 2:
                        if not math.isfinite(value):
                            raise ValueError(f"Nonfinite value: {table}.{column['name']}")
                        if isinstance(value, int) and int(float(value)) != value:
                            raise ValueError(f"Lossy numeric conversion: {table}.{column['name']}")
                        values.extend(struct.pack("<d", value))
                    else:
                        if value not in interned:
                            encoded = value.encode("utf-8")
                            interned[value] = (len(pool), len(encoded))
                            pool.extend(encoded)
                        values.extend(struct.pack("<II", *interned[value]))
            if count != rows:
                raise ValueError(f"Input changed while reading {table}")
            for column in columns:
                # All-null columns use a placeholder kind, retaining every null.
                kind = column["kind"] or 1
                text(column["name"])
                body.extend(struct.pack("<BI", kind, len(column["nulls"])))
                body.extend(column["nulls"])
                body.extend(struct.pack("<Q", len(column["values"])))
                body.extend(column["values"])
                column_manifest.append({"name": column["name"], "declared_type": column["declared"],
                                        "observed_storage_types": sorted(column["storage"]),
                                        "kind": {1: "int64", 2: "float64", 3: "utf8_pool_ref"}[kind],
                                        "null_count": column["null_count"]})
                if len(body) + len(pool) > MAX_PACK:
                    raise ValueError("Catalog exceeds 128 MiB prototype budget")
            manifest_tables.append({"name": table, "rows": rows, "columns": column_manifest,
                                    "source_column_count": source_column_count})
    finally:
        connection.close()
    body.extend(struct.pack("<Q", len(pool)))
    body.extend(pool)
    if len(body) > MAX_PACK:
        raise ValueError("Catalog exceeds 128 MiB prototype budget")
    output.parent.mkdir(parents=True, exist_ok=True)
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(dir=output.parent, prefix=output.name + ".", suffix=".tmp", delete=False) as target:
            temporary = Path(target.name)
            target.write(body)
        os.chmod(temporary, 0o644)  # Static public catalog must be readable by the non-root worker.
        os.replace(temporary, output)
    finally:
        if temporary is not None and temporary.exists():
            temporary.unlink()  # Only this operation's exact, owned temporary file.
    return {"schema_version": 1, "format": MAGIC.decode(), "scope": "partial_catalog_experiment",
            "gameplay_ready": False, "dependency_closure_complete": False,
            "source": {"file_name": source.name, "bytes": source.stat().st_size, "sha256": sha256(source)},
            "decoder_sha256": sha256(Path(__file__)),
            "output": {"file_name": output.name, "bytes": len(body), "sha256": hashlib.sha256(body).hexdigest()},
            "string_pool_bytes": len(pool), "interned_strings": len(interned), "tables": manifest_tables,
            "column_projection": projected_columns is not None,
            "excluded": ["all other source tables", "assets and geometry", "AI behavior", "skill/effect/buff dependency closure", "Zone placements and activation rules"],
            "meaning": "Exact values/nulls from selected tables; no inference of runtime defaults or native mechanics"}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--profile", choices=("ambient-v1", "movement-v1", "source-control-v1"), default="ambient-v1")
    args = parser.parse_args()
    if args.source.resolve() == args.manifest.resolve() or args.output.resolve() == args.manifest.resolve():
        parser.error("Source, pack and manifest paths must differ")
    columns = CONTROL_COLUMNS if args.profile == "source-control-v1" else None
    tables = tuple(columns) if columns is not None else TABLES if args.profile == "ambient-v1" else MOVEMENT_TABLES
    result = compile_catalog(args.source, args.output, tables, columns)
    result["projection_profile"] = args.profile
    args.manifest.parent.mkdir(parents=True, exist_ok=True)
    args.manifest.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")
    print(json.dumps({"pack_bytes": result["output"]["bytes"], "sha256": result["output"]["sha256"],
                      "tables": {t["name"]: t["rows"] for t in result["tables"]}, "gameplay_ready": False}))


if __name__ == "__main__":
    main()
