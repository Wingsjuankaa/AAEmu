"""Compare Go accessor samples to the exact original SQLite, without copying it."""
import argparse
from contextlib import closing
import json
from pathlib import Path
import sqlite3

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--source", type=Path, required=True)
parser.add_argument("--probe", type=Path, required=True)
args = parser.parse_args()
probe = json.loads(args.probe.read_text(encoding="utf-8-sig"))
assert probe["profile"] == "partial-catalog-experiment"
assert probe["catalog_copies"] == 1 and probe["logical_contexts"] >= 2
assert not probe["gameplay_ready"] and probe["simulated_zones"] == 0
checked_cells = 0
checked_rows = 0
with closing(sqlite3.connect(args.source.resolve().as_uri() + "?mode=ro&immutable=1", uri=True)) as db:
    db.execute("PRAGMA query_only=ON")
    for table, count in probe["table_rows"].items():
        # Identifiers originate in a local generated artifact; quote, never interpolate raw SQL.
        quoted = '"' + table.replace('"', '""') + '"'
        columns = [r[1] for r in db.execute(f"PRAGMA table_info({quoted})")]
        assert db.execute(f"SELECT COUNT(*) FROM {quoted}").fetchone()[0] == count
        for sample in probe["samples"][table]:
            row = db.execute(f"SELECT * FROM {quoted} WHERE id=?", (sample["id"],)).fetchone()
            assert row is not None
            assert set(sample["values"]) == set(columns)
            for name, value in zip(columns, row, strict=True):
                actual = sample["values"][name]
                assert actual["valid"] == (value is not None), (table, sample["id"], name, "null")
                if value is not None:
                    field = {1: "integer", 2: "float", 3: "text"}[actual["kind"]]
                    assert actual[field] == value, (table, sample["id"], name, actual[field], value)
                checked_cells += 1
            checked_rows += 1
print(json.dumps({"tables": len(probe["table_rows"]), "checked_rows": checked_rows,
                  "checked_cells": checked_cells, "sqlite_open_mode": "read_only_immutable",
                  "catalog_copies": probe["catalog_copies"], "logical_contexts": probe["logical_contexts"],
                  "gameplay_ready": False}))
