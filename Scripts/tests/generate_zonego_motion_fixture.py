"""Synthetic locomotion/geometry fixtures only; never reads retail inputs."""
import argparse
from contextlib import closing
from pathlib import Path
import sqlite3
import struct
import tempfile

from test_aa10_zonego_catalog import catalog

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--output", type=Path, required=True)
out = parser.parse_args().output
out.mkdir(parents=True, exist_ok=True)
with tempfile.TemporaryDirectory() as temp:
    source = Path(temp) / "synthetic.sqlite3"
    with closing(sqlite3.connect(source)) as db:
        db.executescript("""
            CREATE TABLE npcs(id INTEGER PRIMARY KEY,scale REAL,model_id INTEGER);
            CREATE TABLE npc_spawners(id INTEGER PRIMARY KEY);
            CREATE TABLE npc_spawner_npcs(id INTEGER PRIMARY KEY,npc_spawner_id INTEGER,member_id INTEGER,member_type TEXT);
            CREATE TABLE models(id INTEGER PRIMARY KEY,sub_id INTEGER,sub_type TEXT);
            CREATE TABLE actor_models(id INTEGER PRIMARY KEY,radius REAL,height REAL,movement_id INTEGER,fly_mode TEXT,underwater_creature TEXT);
            CREATE TABLE game_stances(id INTEGER PRIMARY KEY,actor_model_id INTEGER,stance_id INTEGER,ai_move_speed_walk REAL,max_speed REAL);
            INSERT INTO npc_spawners VALUES(9075);
            INSERT INTO npc_spawner_npcs VALUES(1,9075,1,'Npc');
        """)
        for i in range(1, 17):
            db.execute("INSERT INTO npcs VALUES(?,1,?)", (i, i * 10))
            if i != 12:
                db.execute("INSERT INTO models VALUES(?,?,?)", (i * 10, 9999 if i == 10 else i, "PrefabModel" if i == 2 else "ActorModel"))
            db.execute("INSERT INTO actor_models VALUES(?,?,?,?,?,?)", (i, 0 if i == 7 else 0.55, None if i == 13 else 1.5,
                       2 if i == 5 else 4 if i == 14 else 0, "t" if i == 3 else None if i == 6 else "x" if i == 11 else "f", "t" if i == 4 else "f"))
            if i != 8:
                db.execute("INSERT INTO game_stances VALUES(?,?,2,1.8,?)", (100 + i, i, None if i == 15 else 1.2 if i == 16 else 3.0))
        db.execute("INSERT INTO game_stances VALUES(999,9,2,1.8,3.0)")
        db.commit()
    result = catalog.compile_catalog(source, out / "motion.zgpack", ("npcs", "npc_spawners", "npc_spawner_npcs", "models", "actor_models", "game_stances"))
    # Separate small fixture: preserve every existing locomotion byte/hash.
    # Original spawn selection skips an uncapsulated stance2 rather than using
    # the AI helper's different selection. NPC/model scale is not consumed.
    with closing(sqlite3.connect(source)) as db:
        db.executescript("""
            ALTER TABLE game_stances ADD COLUMN height_collider REAL;
            ALTER TABLE game_stances ADD COLUMN size_x REAL;
            ALTER TABLE game_stances ADD COLUMN size_y REAL;
            ALTER TABLE game_stances ADD COLUMN size_z REAL;
            ALTER TABLE game_stances ADD COLUMN use_capsule TEXT;
            UPDATE game_stances SET height_collider=1.2,size_x=.4,size_y=99,size_z=.35,use_capsule='t';
            UPDATE game_stances SET use_capsule='f' WHERE id IN(101,109);
            INSERT INTO game_stances VALUES(1000,1,2,1.8,3.0,1.7,.7,99,.2,'t');
            UPDATE npcs SET scale=.5 WHERE id=1;
            UPDATE game_stances SET use_capsule='x' WHERE actor_model_id=14;
            UPDATE game_stances SET size_x=NULL WHERE actor_model_id=15;
            UPDATE game_stances SET size_z=-1 WHERE actor_model_id=16;
        """)
        db.commit()
    catalog.compile_catalog(source,out/"spawn-capsule-motion.zgpack",("npcs","npc_spawners","npc_spawner_npcs","models","actor_models","game_stances"))

points = [(0, 0), (10, 0), (10, 10), (0, 10)]
vertices = bytearray(struct.pack("<ii", 2, 4))
for x, y in points:
    vertices.extend(struct.pack("<7f4B", x, y, 0, 0, 0, 0, 0, 0, 0, 0, 0))
(out / "nav-vertices.bai").write_bytes(vertices)
net = bytearray(struct.pack("<i6fi", 55, 0, 0, 0, 10, 10, 0, 2))
for i, refs in enumerate([(0, 1, 2), (0, 2, 3)]):
    x = sum(points[j][0] for j in refs) / 3
    y = sum(points[j][1] for j in refs) / 3
    net.extend(struct.pack("<i9fi3i4B", i + 1, 0, 0, 0, 0, 0, 1, x, y, 0, 0, *refs, 2, 0, 0, 0))
net.extend(struct.pack("<i", 2))
for a, b, start, end in [(1, 2, 0, 2), (2, 1, 0, 1)]:
    net.extend(struct.pack("<II8f4B", a, b, 5, 5, 0, 10, 0, 0, 0, 0, start, end, 0, 0))
(out / "nav-net.bai").write_bytes(net)
height = bytearray(160)
height[0] = 24
struct.pack_into("<4i2f", height, 8, 4096, 2, 64, 128, .0625, 100)

def node(x, y, size):
    b = bytearray(101 + size * size * 2)
    b[0] = 5
    width = 64 if size else 1024
    struct.pack_into("<6f", b, 4, 1024 + x, 3072 + y, 0, 1024 + x + width, 3072 + y + width, 400)
    struct.pack_into("<ffi", b, 29, 10 + .1 * x + .2 * y, .1, size)
    for sx in range(size):
        for sy in range(size):
            struct.pack_into("<H", b, 45 + 2 * (sx * size + sy), (sx + 2 * sy) * 16)
    return b

height.extend(node(0, 0, 0))
for x in range(16):
    for y in range(16):
        height.extend(node(x * 64, y * 64, 5))
struct.pack_into("<I", height, 4, len(height))
(out / "nav-height.dat").write_bytes(height)
print(f"Synthetic movement catalog {result['output']['bytes']} B; geometry/terrain {len(net)+len(vertices)+len(height)} B")
