"""Project and independently classify source-control flags for all main-world scenes.

One shared Go binding projection, one flag byte per placement. No World peers,
actors, timers or gameplay acceptance. All compilers/inspectors use Linux Docker.
"""
from __future__ import annotations

from collections import Counter, defaultdict
from contextlib import closing
import datetime as dt
import hashlib
import json
from pathlib import Path
import re
import sqlite3
import subprocess
import sys

PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
SOURCE_SHA = "87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f"
CATALOG_SHA = "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7"


def digest(path):
    with Path(path).open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def native_bool(value):
    return value is not None and str(value)[:1] in ("T", "t", "1")


def reference(db, scenes):
    schedules = {r[0] for r in db.execute("SELECT id FROM game_schedules")}
    towers = dict(db.execute("SELECT id,target_npc_spawner_id FROM tower_defs"))
    active = dict(db.execute("SELECT id,activation_state FROM npc_spawners"))
    members = {r[0] for r in db.execute("SELECT DISTINCT npc_spawner_id FROM npc_spawner_npcs")}
    programs = defaultdict(list)
    for key, parent in db.execute("SELECT id,tower_def_id FROM tower_def_progs"):
        if parent in towers:
            programs[parent].append(key)
    targets = defaultdict(list)
    for parent, kind, target in db.execute("SELECT tower_def_prog_id,spawn_target_type,spawn_target_id FROM tower_def_prog_spawn_targets"):
        if kind == "NpcSpawner":
            targets[parent].append(target)
    scheduled = {tpl for parent, tpl in db.execute("SELECT game_schedule_id,spawner_id FROM game_schedule_spawners") if parent in schedules}
    zones = []
    for scene in scenes:
        raw = Path(scene["Path"]).read_text()
        records = []
        for block in re.split(r"(?m)^spawner\r?$", raw)[1:]:
            sid = int(re.search(r"(?m)^ +spawnerId (\d+)\s*$", block)[1])
            tpl = int(re.search(r"(?m)^ +spawnerType (\d+)\s*$", block)[1])
            records.append((sid, tpl))
        local = {tpl for _, tpl in records if tpl in active and tpl in members}
        tower_templates = set()
        selected = 0
        for key, seed in towers.items():
            if seed not in local or not programs[key]:
                continue
            selected += 1
            tower_templates.add(seed)
            for program in programs[key]:
                tower_templates.update(t for t in targets[program] if t in local)
        policies = []
        for sid, tpl in records:
            available = tpl in active and tpl in members
            on, tower, schedule = native_bool(active.get(tpl)), available and tpl in tower_templates, available and tpl in scheduled
            policies.append({"SpawnerID": sid, "TemplateID": tpl, "Enabled": available, "SourceActive": on,
                             "TowerDefense": tower, "GameSchedule": schedule, "Active": available and on and not tower and not schedule,
                             "Initializable": available})
        summary = {"Placements": len(records), "SourceInactive": sum(not p["SourceActive"] and p["TemplateID"] in active for p in policies),
                   "TowerPlacements": sum(p["TowerDefense"] for p in policies), "SchedulePlacements": sum(p["GameSchedule"] for p in policies),
                   "OverlapPlacements": sum(p["TowerDefense"] and p["GameSchedule"] for p in policies),
                   "ActivePlacements": sum(p["Active"] for p in policies), "SelectedTowerDefinitions": selected, "FlagBytes": len(records),
                   "MissingDescriptors": sum(tpl not in active for _,tpl in records),
                   "EmptyMemberPlacements": sum(tpl in active and tpl not in members for _,tpl in records)}
        zones.append({"ZoneID": scene["ZoneID"], "SourceSHA256": scene["SHA256"], "Summary": summary, "Policies": policies})
    return zones


def reference_mode():
    path = Path("/control/inspector.json")
    manifest = json.loads(path.read_text())
    if digest("/data/source.sqlite3") != SOURCE_SHA:
        raise ValueError("Authoritative source changed")
    with closing(sqlite3.connect("file:/data/source.sqlite3?mode=ro&immutable=1", uri=True)) as db:
        print(json.dumps(reference(db, manifest["Scenes"])))


def main():
    repo = Path(__file__).resolve().parents[1]
    root = repo.parents[1]
    out = root/"artifacts/zonego/control"
    out.mkdir(parents=True, exist_ok=True)
    source = root/"data/sqlite/authoritative/game_decrypted.sqlite3"
    ambient = root/"artifacts/zonego/catalog/catalog.zgpack"
    zone_root = root/"zones/retail-zone-server-r575/game/worlds/main_world/level_design/zone"
    scenes = sorted(zone_root.glob("*/zone_server/npc_spawners.g"), key=lambda p: int(p.parents[1].name))
    if digest(source) != SOURCE_SHA or digest(ambient) != CATALOG_SHA or not scenes:
        raise ValueError("Pinned source/catalog/scenes differ")
    worker_files = sorted(p for p in (repo/"AAEmu.ZoneGo").rglob("*.go") if not p.name.endswith("_test.go"))
    tools = [Path(__file__), repo/"Scripts/BuildAa10ZoneGoCatalog.py", repo/"AAEmu.ZoneGo/Dockerfile", repo/"AAEmu.ZoneGo/go.mod"]
    sources = {str(p): digest(p) for p in worker_files+tools}
    common = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
              "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "128m",
              "-v", str(source)+":/data/source.sqlite3:ro", "-v", str(ambient)+":/data/catalog.zgpack:ro",
              "-v", str(zone_root)+":/zones:ro", "-v", str(out)+":/control"]
    subprocess.run(common+["-v", str(repo/"Scripts/BuildAa10ZoneGoCatalog.py")+":/compiler.py:ro", PYTHON,
                            "python", "-B", "/compiler.py", "--source", "/data/source.sqlite3", "--output", "/control/control.zgpack",
                            "--manifest", "/control/control-manifest.json", "--profile", "source-control-v1"], check=True)
    pack = out/"control.zgpack"
    manifest = {"Profile": "source-control-inspector-v1", "Ambient": {"Path": "/data/catalog.zgpack", "SHA256": CATALOG_SHA},
                "Control": {"Path": "/control/control.zgpack", "SHA256": digest(pack)},
                "Scenes": [{"ZoneID": int(p.parents[1].name), "Path": "/zones/"+p.relative_to(zone_root).as_posix(), "SHA256": digest(p)} for p in scenes]}
    (out/"inspector.json").write_text(json.dumps(manifest, indent=2)+"\n")
    with (out/"build-latest.log").open("wb") as log:
        subprocess.run(["docker", "build", "--pull=false", "--network=none", "--target", "control-inspector", "-t", "aaemu10-zonego:control-lab", str(repo/"AAEmu.ZoneGo")], stdout=log, stderr=subprocess.STDOUT, check=True)
    image = subprocess.check_output(["docker", "image", "inspect", "aaemu10-zonego:control-lab", "--format", "{{.Id}}"]).decode().strip()
    expected = json.loads(subprocess.check_output(common+["-v", str(Path(__file__))+":/proof.py:ro", PYTHON, "python", "-B", "/proof.py", "--reference"]))
    samples = []
    for trial in range(3):
        result = json.loads(subprocess.check_output(common+[image, "--manifest", "/control/inspector.json"]))
        if result["Zones"] != expected or result["GameplayReady"] or result["TotalFlagBytes"] != sum(len(z["Policies"]) for z in expected):
            raise ValueError("Go source-control flags differ from independent SQLite/scene model")
        samples.append(result["AdditionalControlHeapBytes"])
        if trial == 0:
            (out/"go-all-scenes.json").write_text(json.dumps(result, separators=(",", ":"))+"\n")
    if sources != {str(p): digest(p) for p in worker_files+tools} or any(digest(p)!=s["SHA256"] for p,s in zip(scenes,manifest["Scenes"], strict=True)):
        raise ValueError("Sources/scenes changed during proof")
    totals = dict(Counter({key: sum(z["Summary"][key] for z in expected) for key in expected[0]["Summary"]}))
    proof = {"schema_version": 1, "passed": True, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
             "image": image, "sources": sources, "sqlite_sha256": SOURCE_SHA, "ambient_sha256": CATALOG_SHA,
             "control_sha256": digest(pack), "control_bytes": pack.stat().st_size, "shared": result["Shared"],
             "scene_count": len(scenes), "totals": totals, "additional_control_heap_bytes_three_containers": samples,
             "ambient_and_scenes_excluded_from_heap_delta": True, "go_output_sha256": digest(out/"go-all-scenes.json"),
             "world_connections": 0, "gameplay_ready": False, "functional_zone_memory_saving_measured": False}
    (out/"control-proof-latest.json").write_text(json.dumps(proof, indent=2)+"\n")
    print(json.dumps({k:proof[k] for k in ["passed","scene_count","control_bytes","totals","additional_control_heap_bytes_three_containers"]}), flush=True)


if __name__ == "__main__":
    if sys.argv[1:] == ["--reference"]:
        reference_mode()
    elif len(sys.argv) == 1:
        main()
    else:
        raise SystemExit("Use no arguments on host")
