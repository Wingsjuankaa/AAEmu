"""Tiny synthetic NPC content for lifecycle invariants; no retail database access."""
import argparse
from contextlib import closing
import json
from pathlib import Path
import sqlite3
import tempfile

from test_aa10_zonego_catalog import catalog

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--output", type=Path, required=True)
args = parser.parse_args()
with tempfile.TemporaryDirectory() as temp:
    source = Path(temp) / "synthetic.sqlite3"
    with closing(sqlite3.connect(source)) as connection:
        connection.executescript("""
          CREATE TABLE npcs (id INTEGER PRIMARY KEY, scale REAL);
          CREATE TABLE npc_spawners (id INTEGER PRIMARY KEY);
          CREATE TABLE npc_spawner_npcs (id INTEGER PRIMARY KEY, npc_spawner_id INTEGER, member_id INTEGER, member_type TEXT);
          INSERT INTO npcs VALUES (4041331395, 1.25);
          INSERT INTO npc_spawners VALUES (9075);
          INSERT INTO npc_spawner_npcs VALUES (1, 9075, 4041331395, 'Npc');
        """)
        connection.commit()
    result = catalog.compile_catalog(source, args.output, ("npcs", "npc_spawners", "npc_spawner_npcs"))
print(json.dumps({"bytes": result["output"]["bytes"], "sha256": result["output"]["sha256"]}))
