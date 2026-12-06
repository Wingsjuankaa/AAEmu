"""Synthetic activation cases; no retail data or running services required."""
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
    with closing(sqlite3.connect(source)) as db:
        db.executescript("""
          CREATE TABLE npcs (id INTEGER PRIMARY KEY, scale REAL);
          CREATE TABLE npc_spawners (id INTEGER PRIMARY KEY, activation_state TEXT,
            startTime REAL, endTime REAL, destroyTime REAL, maxPopulation INTEGER);
          CREATE TABLE npc_spawner_npcs (id INTEGER PRIMARY KEY, npc_spawner_id INTEGER,
            member_id INTEGER, member_type TEXT, weight REAL);
          INSERT INTO npcs VALUES (700, 1.25), (701, 0);
        """)
        for sid in range(1, 20):
            db.execute("INSERT INTO npc_spawners VALUES (?, 't', 0, 0, 0, 1)", (sid,))
            if sid != 6:
                db.execute("INSERT INTO npc_spawner_npcs VALUES (?, ?, 700, 'Npc', 1)", (sid, sid))
        for sid, column, value in [(2,"activation_state","bad"), (3,"activation_state","f"),
                (4,"startTime",None), (5,"endTime",10), (12,"maxPopulation",None),
                (13,"maxPopulation",2), (18,"destroyTime",5), (19,"maxPopulation",0)]:
            db.execute(f"UPDATE npc_spawners SET {column}=? WHERE id=?", (value,sid))
        db.execute("INSERT INTO npc_spawner_npcs VALUES (107, 7, 700, 'Npc', 2)")
        for sid, column, value in [(8,"member_type",None), (9,"member_type","NpcGroup"),
                (10,"member_type","Other"), (11,"weight",0), (14,"member_id",0),
                (15,"member_id",999), (16,"member_id",701)]:
            db.execute(f"UPDATE npc_spawner_npcs SET {column}=? WHERE npc_spawner_id=?", (value,sid))
        db.commit()
    result = catalog.compile_catalog(source, args.output, ("npcs", "npc_spawners", "npc_spawner_npcs"))
print(json.dumps({"bytes": result["output"]["bytes"], "sha256": result["output"]["sha256"]}))
