"""Synthetic group, weighted birth and area data; never reads retail SQLite."""
import argparse
from contextlib import closing
import json
from pathlib import Path
import sqlite3
import tempfile

from test_aa10_zonego_catalog import catalog

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument("--output",type=Path,required=True)
args=parser.parse_args()
with tempfile.TemporaryDirectory() as temp:
    source=Path(temp)/"synthetic.sqlite3"
    with closing(sqlite3.connect(source)) as db:
        db.executescript("""
        CREATE TABLE npcs(id INTEGER PRIMARY KEY,scale REAL);
        CREATE TABLE npc_spawners(id INTEGER PRIMARY KEY,activation_state TEXT,startTime REAL,endTime REAL,destroyTime REAL,maxPopulation INTEGER);
        CREATE TABLE npc_spawner_npcs(id INTEGER PRIMARY KEY,npc_spawner_id INTEGER,member_id INTEGER,member_type TEXT,weight REAL);
        CREATE TABLE npc_groups(id INTEGER PRIMARY KEY,aggro_rule_id INTEGER,enable_respawn TEXT);
        CREATE TABLE npc_group_members(id INTEGER PRIMARY KEY,npc_group_id INTEGER,npc_id INTEGER,is_leader TEXT,is_move_leader TEXT,formation_offset_x REAL,formation_offset_y REAL,formation_offset_z REAL,formation_tension REAL);
        INSERT INTO npcs VALUES(700,1.25),(701,2.0);
        INSERT INTO npc_groups VALUES(90,2,'t'),(91,0,'f'),(92,1,'f');
        INSERT INTO npc_group_members VALUES
          (1,90,700,'f','f',1,2,3,1.25),
          (2,90,701,'t','f',3,4,7,2),
          (3,90,700,'f','t',5,8,13,4),
          (4,91,700,'t','f',0,0,0,1),
          (5,92,999,'t','t',0,0,0,1);
        """)
        for sid,count in [(1,3),(2,7),(3,2),(4,1),(5,1),(6,1),(7,1),(8,1),(9,0),(10,1),(11,2048),(12,1)]:
            db.execute("INSERT INTO npc_spawners VALUES(?,'t',0,0,0,?)",(sid,count))
            member,kind={3:(90,'NpcGroup'),6:(91,'NpcGroup'),7:(92,'NpcGroup')}.get(sid,(700,'Npc'))
            db.execute("INSERT INTO npc_spawner_npcs VALUES(?,?,?, ?,1)",(sid,sid,member,kind))
        db.execute("INSERT INTO npc_spawner_npcs VALUES(102,2,701,'Npc',0.4)")
        db.execute("UPDATE npc_spawners SET activation_state='f' WHERE id=4")
        db.execute("UPDATE npc_spawners SET startTime=10 WHERE id=5")
        db.execute("UPDATE npc_spawner_npcs SET weight=-1 WHERE id=8")
        db.execute("UPDATE npc_spawner_npcs SET weight=0 WHERE id=12")
        db.executescript("""
        INSERT INTO npc_groups VALUES(93,0,'t');
        INSERT INTO npc_group_members VALUES
          (6,93,700,'t','t',0,0,0,1),
          (7,93,701,'f','f',1,1,0,1);
        INSERT INTO npc_spawners VALUES(13,'t',0,0,0,2);
        INSERT INTO npc_spawner_npcs VALUES(13,13,90,'NpcGroup',1),(113,13,93,'NpcGroup',1),(213,13,701,'Npc',1);
        ALTER TABLE npc_spawners ADD COLUMN min_population INTEGER NOT NULL DEFAULT 0;
        ALTER TABLE npc_spawners ADD COLUMN spawn_delay_min REAL NOT NULL DEFAULT 10;
        ALTER TABLE npc_spawners ADD COLUMN spawn_delay_max REAL NOT NULL DEFAULT 20;
        INSERT INTO npc_spawners VALUES(14,'t',22,7,8,1,0,10,10),(15,'t',0,0,12,2,1,10,10);
        INSERT INTO npc_spawner_npcs VALUES(14,14,700,'Npc',1),(15,15,700,'Npc',1);
        ALTER TABLE npc_spawners ADD COLUMN save_indun TEXT NOT NULL DEFAULT 't';
        INSERT INTO npc_spawners(id,activation_state,startTime,endTime,destroyTime,maxPopulation,save_indun)
          VALUES(16,'t',0,0,0,1,'t'),(17,'t',0,0,0,1,'f'),(18,'t',0,0,0,1,'t'),(19,'t',0,0,0,1,'t');
        INSERT INTO npc_spawner_npcs VALUES(16,16,700,'Npc',1),(116,16,701,'Npc',0.4),(17,17,700,'Npc',1),(18,18,90,'NpcGroup',1);
        """)
        db.commit()
    result=catalog.compile_catalog(source,args.output,("npcs","npc_spawners","npc_spawner_npcs","npc_groups","npc_group_members"))
print(json.dumps({"bytes":result["output"]["bytes"],"sha256":result["output"]["sha256"]}))
