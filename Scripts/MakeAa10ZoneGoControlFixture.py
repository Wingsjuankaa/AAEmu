"""Small synthetic source-control graph; no retail database or runtime copied."""
from contextlib import closing
from pathlib import Path
import sqlite3
import sys
import tempfile

from BuildAa10ZoneGoCatalog import CONTROL_COLUMNS, compile_catalog


def make(out):
    out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        source = Path(tmp)/"control.sqlite3"
        with closing(sqlite3.connect(source)) as db:
            db.executescript("""
                CREATE TABLE npc_spawners(id INTEGER PRIMARY KEY, activation_state TEXT);
                CREATE TABLE npc_spawner_npcs(id INTEGER PRIMARY KEY, npc_spawner_id INTEGER);
                CREATE TABLE game_schedules(id INTEGER PRIMARY KEY, name TEXT);
                CREATE TABLE game_schedule_spawners(id INTEGER PRIMARY KEY, game_schedule_id INTEGER, spawner_id INTEGER);
                CREATE TABLE tower_defs(id INTEGER PRIMARY KEY, target_npc_spawner_id INTEGER);
                CREATE TABLE tower_def_progs(id INTEGER PRIMARY KEY, tower_def_id INTEGER);
                CREATE TABLE tower_def_prog_spawn_targets(id INTEGER PRIMARY KEY, tower_def_prog_id INTEGER, spawn_target_type TEXT, spawn_target_id INTEGER, despawn_on_next_step TEXT);
            """)
            db.executemany("INSERT INTO npc_spawners VALUES (?,?)", [(i, "f" if i==3 else "t") for i in range(1,9)])
            db.executemany("INSERT INTO npc_spawner_npcs VALUES (?,?)", [(i,i) for i in range(1,8)])
            db.executemany("INSERT INTO game_schedules VALUES (?,?)", [(10,"not projected"),(11,"not projected")])
            db.executemany("INSERT INTO game_schedule_spawners VALUES (?,?,?)", [(1,10,2),(2,999,3),(3,11,6),(4,10,6)])
            db.executemany("INSERT INTO tower_defs VALUES (?,?)", [(100,1),(101,7),(102,5),(103,None)])
            db.executemany("INSERT INTO tower_def_progs VALUES (?,?)", [(200,100),(201,101),(202,103),(204,999)])
            db.executemany("INSERT INTO tower_def_prog_spawn_targets VALUES (?,?,?,?,?)", [
                (1,200,"NpcSpawner",4,"t"), (2,200,"NpcSpawner",2,"f"), (3,200,"DoodadAlmighty",5,"t"),
                (4,200,"Unknown",7,"f"), (5,201,"NpcSpawner",3,"t"), (6,202,"NpcSpawner",5,None),
                (7,204,"NpcSpawner",6,"f"), (8,999,"NpcSpawner",4,"f")])
            db.commit()
        compile_catalog(source,out/"ambient.zgpack",("npc_spawners","npc_spawner_npcs"))
        compile_catalog(source,out/"control.zgpack",tuple(CONTROL_COLUMNS),CONTROL_COLUMNS)
        with closing(sqlite3.connect(source)) as db:
            db.execute("UPDATE tower_def_prog_spawn_targets SET spawn_target_id=999 WHERE id=1")
            db.commit()
        compile_catalog(source,out/"unresolved-npc.zgpack",tuple(CONTROL_COLUMNS),CONTROL_COLUMNS)
    print("Synthetic control graph: seed absence, repeated templates, overlap, orphan links/programs/targets, non-NPC targets")


if __name__ == "__main__":
    if len(sys.argv)!=2:
        raise SystemExit("Pass the exact owned fixture output directory")
    make(Path(sys.argv[1]))
