"""Real ambient NPC lifecycle in the owned World lab; no players or ZoneLoaded."""
from __future__ import annotations

import datetime as dt
import argparse
import hashlib
import json
from pathlib import Path
import re
import secrets
import sqlite3
import subprocess
import time
import xml.etree.ElementTree as ET

from RunAa10ZoneGoWorldProof import command, status
from DeployAa10ZoneGoWorldLab import units as observe_units

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
PROFILE = ROOT / "runtime/zonego-aa10"
OUT = ROOT / "artifacts/zonego/entities"
CATALOG = ROOT / "artifacts/zonego/catalog/catalog.zgpack"
CATALOG_SHA = "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7"
LABEL = "aaemu10-zonego-lab-v1"


def write(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def worker_sources():
    module = REPO / "AAEmu.ZoneGo"
    paths = sorted(p for p in module.rglob("*.go") if not p.name.endswith("_test.go"))
    paths += [module / "go.mod", module / "Dockerfile"]
    return {p.relative_to(REPO).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}


def scene(with_motion=False, with_path=False):
    """Explicit point-member experiment; never treats polygon vertices as NPCs."""
    zones, evidence = [], []
    db = ROOT / "data/sqlite/authoritative/game_decrypted.sqlite3"
    connection = sqlite3.connect(db.as_uri() + "?mode=ro&immutable=1", uri=True)
    connection.row_factory = sqlite3.Row
    try:
        for zone_id in ((179,) if with_path else (178, 179)):
            path = ROOT / f"zones/retail-zone-server-r575/game/worlds/main_world/level_design/zone/{zone_id}/zone_server/npc_spawners.g"
            raw = path.read_bytes()
            selected = []
            for block in re.split(r"(?m)^spawner\r?$", raw.decode("utf-8"))[1:]:
                if not re.search(r"(?m)^    spawnAreaType point\s*$", block):
                    continue
                points = re.findall(r"pos \( x ([-\d.]+), y ([-\d.]+), z ([-\d.]+) \)\r?\n            zRot ([-\d.]+)", block)
                if len(points) != 1:
                    continue
                placement = int(re.search(r"spawnerId (\d+)", block)[1])
                spawner = int(re.search(r"spawnerType (\d+)", block)[1])
                template = connection.execute("SELECT * FROM npc_spawners WHERE id=?", (spawner,)).fetchone()
                members = connection.execute("SELECT * FROM npc_spawner_npcs WHERE npc_spawner_id=? ORDER BY id", (spawner,)).fetchall()
                if template is None or len(members) != 1 or members[0]["member_type"] != "Npc":
                    continue
                if template["maxPopulation"] != 1 or template["activation_state"] != "t" or any(template[k] != 0 for k in ("startTime", "endTime", "destroyTime")):
                    continue
                npc = connection.execute("SELECT id,scale FROM npcs WHERE id=?", (members[0]["member_id"],)).fetchone()
                if npc is None or npc["scale"] is None or npc["scale"] <= 0:
                    continue
                x, y, z, heading = map(float, points[0])
                selected.append({"spawner_id": placement, "spawner_type": spawner, "template_id": npc["id"],
                                 "member_index": 0, "part_index": 0, "table_index": 0,
                                 "group_type": 0, "group_id": 0, "group_member_index": 0,
                                 "x": x, "y": y, "z": z, "heading": heading, "scale": npc["scale"]})
                if len(selected) == 2:
                    break
            assert len(selected) == 2, "No two verified single-point/single-member ambient placements"
            zones.append({"zone_id": zone_id, "instance_id": 0, "ambient_spawns": selected})
            evidence.append({"zone_id": zone_id, "placement_file": str(path), "sha256": hashlib.sha256(raw).hexdigest(),
                             "selected": selected, "scope": "two ordinary point placements; not native population equivalence"})
    finally:
        connection.close()
    write(OUT / "scene-evidence.json", {"zones": evidence, "sqlite_mode": "read_only_immutable"})
    config = {"profile": "world-npc-lab-v1", "world_endpoint": "world:1240", "retire_after_seconds": 10,
              "catalog": {"path": "/data/catalog.zgpack", "sha256": CATALOG_SHA}, "zones": zones}
    if with_motion:
        config["profile"] = "world-npc-motion-lab-v1"
        config["retire_after_seconds"] = 20
        config["lab_motion"] = {"start_delay_ms": 0, "interval_ms": 100, "steps": 8,
                                "delta_metres": [0.25, 0, 0], "wire_velocity": [4000, 0, 0],
                                "start_file": "/control/start.json", "start_nonce": secrets.token_hex(16)}
    if with_path:
        assets = ROOT / "artifacts/zonego/assets-179/extracted/game/worlds/main_world"
        world_xml = assets / "world.xml"
        assert hashlib.sha256(world_xml.read_bytes()).hexdigest() == "83b94752055ff1750a3af8cb49fd5c57a5ac0afca8a82c419655904e6665005b"
        zone = next(n for n in ET.parse(world_xml).getroot().iter("Zone") if n.get("id") == "179")
        origin = [int(zone.get("originX")) * 1024, int(zone.get("originY")) * 1024]
        assert origin == [14336, 13312]
        refs = {"netmission": (assets / "paths/061_058/netmission0.bai", "a7c645b249fc4ed637923cbe2c79cc21d0026e257ef6590c301bb9e7aff44fca"),
                "vertices": (assets / "paths/061_058/vertsmission0.bai", "85fed777559c5481bfb02ac6119dfe3f4cd5f23246325d807305862a73f8e2a6"),
                "terrain": (assets / "cells/015_014/client/terrain/heightmap.dat", "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5"),
                "models": (CATALOG.parent / "movement.zgpack", "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61")}
        for path, expected_sha in refs.values():
            assert hashlib.sha256(path.read_bytes()).hexdigest() == expected_sha
        config["profile"] = "world-npc-path-lab-v1"
        motion = config["lab_motion"]
        motion.update({"steps": 100, "delta_metres": [0, 0, 0]})
        motion["navigation"] = {**{name: {"path": "/navigation/" + name, "sha256": sha} for name, (_, sha) in refs.items()},
                                "path_block": [61, 58], "terrain_cell": [15, 14],
                                "goals": [{"spawner_id": s["spawner_id"], "X": s["x"] + origin[0] + 4, "Y": s["y"] + origin[1]}
                                          for s in zones[0]["ambient_spawns"]]}
        write(OUT / "navigation-source-evidence.json", {"world_xml_sha256": hashlib.sha256(world_xml.read_bytes()).hexdigest(),
                                                       "zone_origin_metres": origin, "assets": {k: {"path": str(p), "sha256": sha} for k, (p, sha) in refs.items()},
                                                       "goals_are_explicit_lab_input": True})
    write(PROFILE / "go-npc.json", config)
    return config


def main(with_motion=False, with_path=False):
    global OUT
    if with_path:
        with_motion = True
        OUT = ROOT / "artifacts/zonego/path-movement"
    elif with_motion:
        OUT = ROOT / "artifacts/zonego/movement"
    OUT.mkdir(parents=True, exist_ok=True)
    marker = json.loads((PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    assert marker["profile_id"] == LABEL and not marker["players_allowed"]
    world = json.loads(command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    assert world["State"]["Running"] and world["Config"]["Labels"]["aaemu.profile"] == LABEL
    assert world["Config"]["Labels"]["com.docker.compose.project"] == "aaemu10-zonego-lab"
    assert not world["HostConfig"]["PortBindings"]
    assert hashlib.sha256(CATALOG.read_bytes()).hexdigest() == CATALOG_SHA
    before = status()
    assert before["PlayerCount"] == 0 and not before["Zones"], "Private World already in use"
    baseline_mirrors = observe_units()["TotalMirroredNpcs"] if with_motion else None
    config = scene(with_motion, with_path)
    expected = {z["zone_id"]: len(z["ambient_spawns"]) for z in config["zones"]}
    name = "aaemu10-zonego-npc-proof"
    assert not command(["docker", "ps", "-aq", "--filter", "name=^/" + name + "$"]).stdout.strip()
    built_sources = worker_sources()
    with (OUT / "image-build-latest.log").open("wb") as log:
        result = subprocess.run(["docker", "build", "--pull=false", "--network=none", "-t", "aaemu10-zonego:lab", str(REPO / "AAEmu.ZoneGo")],
                                stdout=log, stderr=subprocess.STDOUT, timeout=180)
        assert result.returncode == 0, "Worker build failed; inspect image-build-latest.log"
    assert worker_sources() == built_sources, "Worker source changed during container build"
    worker_image = command(["docker", "image", "inspect", "aaemu10-zonego:lab", "--format", "{{.Id}}"]).stdout.decode().strip()
    write(OUT / "world-before.json", before)
    args = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
            "--network", "aaemu10-zonego-lab_default", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
            "--pids-limit", "64", "--cpus", "2", "--memory", "128m", "-v", str(PROFILE / "go-npc.json") + ":/config/go-npc.json:ro",
            "-v", str(CATALOG) + ":/data/catalog.zgpack:ro", worker_image, "--lab-world-config", "/config/go-npc.json", "--run-seconds", "30"]
    control = PROFILE / "motion-control"
    if with_motion:
        control.mkdir(exist_ok=True)
        args[args.index(worker_image):args.index(worker_image)] = ["-v", str(control) + ":/control:ro"]
    if with_path:
        evidence = json.loads((OUT / "navigation-source-evidence.json").read_text(encoding="utf-8"))
        for key, ref in evidence["assets"].items():
            args[args.index(worker_image):args.index(worker_image)] = ["-v", ref["path"] + ":/navigation/" + key + ":ro"]
    populated = drained = None
    initial_units = None
    motion_observed = None
    with (OUT / "npc-world-latest.jsonl").open("wb") as log:
        options = {"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}
        process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, **options)
        print(json.dumps({"proof_process": process.pid, "owned_container": name}), flush=True)
        try:
            deadline = time.monotonic() + 40
            while process.poll() is None and time.monotonic() < deadline:
                snapshot = status()
                by_zone = {z["ZoneId"]: z for z in snapshot["Zones"]}
                if set(by_zone) == set(expected):
                    assert snapshot["PlayerCount"] == 0
                    assert all(z["State"] == "Joined" and z.get("LoadedAtUtc") is None for z in by_zone.values())
                    if populated is None and all(by_zone[k]["UnitCount"] == count for k, count in expected.items()):
                        populated = snapshot
                        write(OUT / "world-populated.json", populated)
                    elif populated is not None and drained is None and all(z["UnitCount"] == 0 for z in by_zone.values()):
                        drained = snapshot
                        write(OUT / "world-drained-before-disconnect.json", drained)
                    if with_motion and populated is not None:
                        observed = {k: observe_units(k) for k in expected}
                        current_units = {u["UnitId"]: u for value in observed.values() for u in value["Units"]}
                        if initial_units is None and len(current_units) == sum(expected.values()):
                            initial_units = current_units
                            write(OUT / "world-initial-unit-poses.json", observed)
                            assert not observe_units(179, 999)["Units"], "Instance filter leaked another copy"
                            assert len(observe_units(179, 0, 1)["Units"]) == 1, "Observation limit ignored"
                            signal = control / "start.new.json"
                            write(signal, {"nonce": config["lab_motion"]["start_nonce"]})
                            signal.replace(control / "start.json")
                        elif initial_units and current_units.keys() == initial_units.keys():
                            for zone, value in observed.items():
                                assert all(u["OwnerZoneId"] == zone and u["OwnerInstanceId"] == 0 and u["IsZoneMirror"] for u in value["Units"])
                            path_stopped = with_path and all(u["LastRelayedMoveWasStationary"] and
                                                            ((u["X"] - initial_units[id]["X"])**2 + (u["Y"] - initial_units[id]["Y"])**2)**0.5 > 1
                                                            for id, u in current_units.items())
                            if path_stopped or (not with_path and all(abs(u["X"] - initial_units[id]["X"] - 2) < 0.01 and
                                   abs(u["Y"] - initial_units[id]["Y"]) < 0.01 and
                                   abs(u["Z"] - initial_units[id]["Z"]) < 0.01 and
                                   u["LastRelayedMoveWasStationary"] for id, u in current_units.items())):
                                motion_observed = observed
                                write(OUT / "world-moved-and-stopped-unit-poses.json", observed)
                        if drained is not None:
                            assert all(not value["Units"] and value["TotalMirroredNpcs"] == baseline_mirrors for value in observed.values()), "NPC mirror remained after retirement"
                        write(OUT / "world-last-unit-poses.json", observed)
                time.sleep(0.25)
            code = process.wait(timeout=5)
            if code != 0:
                raise RuntimeError(f"NPC proof failed ({code}); inspect {OUT / 'npc-world-latest.jsonl'}")
        finally:
            if process.poll() is None:
                own = json.loads(command(["docker", "inspect", name]).stdout)[0]
                assert own["Config"]["Labels"].get("aaemu.task") == "zonego"
                command(["docker", "stop", "--timeout", "2", name], timeout=10)
                process.wait(timeout=10)
    after = status()
    write(OUT / "world-after.json", after)
    assert populated is not None and drained is not None, "No server-side spawn and explicit retirement proof"
    assert not after["Zones"] and after["PlayerCount"] == 0
    events = [json.loads(line) for line in (OUT / "npc-world-latest.jsonl").read_text().splitlines() if line]
    assert all(e["profile"] == config["profile"] and not e["gameplay_ready"] for e in events)
    created = [e["event"] for e in events if e["event"]["Kind"] == "npc_snapshot_created"]
    retired = [e["event"] for e in events if e["event"]["Kind"] == "npc_lab_retired"]
    assert len(created) == sum(expected.values()) and len(retired) == len(expected)
    assert len({e["Entities"]["last_id"] for e in created}) == len(created), "World IDs collided across zones"
    for event in retired:
        s = event["Entities"]
        assert s["created"] == s["removed"] == s["requested"] == expected[event["ZoneID"]]
        assert s["live"] == s["pending"] == s["rejected"] == 0
        if with_motion:
            assert s["motion_complete"] and s["stop_samples"] == s["requested"]
            assert s["movement_samples"] >= s["requested"] if with_path else s["movement_samples"] == s["requested"] * 8
    if with_motion:
        assert motion_observed is not None, "World did not independently observe the intended displacement and stop"
        assert observe_units()["TotalMirroredNpcs"] == baseline_mirrors
    result = {"schema_version": 1, "completed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "zones": sorted(expected),
              "worker_image_id": worker_image, "world_image_id": world["Image"], "shared_catalog_sha256": CATALOG_SHA,
              "worker_source_files": built_sources,
              "scene_evidence_sha256": hashlib.sha256((OUT / "scene-evidence.json").read_bytes()).hexdigest(),
              "real_ambient_npcs_created": len(created), "authoritative_world_snapshots_decoded": len(created),
              "server_observed_units_before_explicit_retirement": True, "server_observed_empty_before_disconnect": True,
              "shared_catalog_bytes": CATALOG.stat().st_size, "shared_catalog_instances": 1,
              "clean_disconnect": True, "gameplay_ready": False, "native_population_equivalence": False,
              "ai_or_movement_accepted": False, "full_input_copies": 0, "production_lifecycle_changed": False}
    result["scripted_motion_observed_in_world"] = with_motion and motion_observed is not None
    result["orphan_mirrors_checked"] = with_motion
    if with_path:
        plans = [p for e in events if e["event"]["Kind"] == "npc_lab_paths_planned" for p in e["event"]["Paths"]]
        assert len(plans) == len(created)
        final = {u["UnitId"]: u for value in motion_observed.values() for u in value["Units"]}
        for plan in plans:
            unit = final[plan["UnitID"]]
            initial = initial_units[plan["UnitID"]]
            points = plan["Route"]["Points"]
            assert abs(points[0]["X"] - initial["X"]) < 0.003 and abs(points[0]["Y"] - initial["Y"]) < 0.003
            assert abs(points[-1]["X"] - unit["X"]) < 0.003 and abs(points[-1]["Y"] - unit["Y"]) < 0.003
            assert abs(plan["GoalZ"] - unit["Z"]) < 0.003 and abs(unit["Z"] - initial["Z"]) > 0.01
            assert unit["Hp"] == initial["Hp"] and unit["Mp"] == initial["Mp"]
            assert plan["Agent"]["WalkSpeed"] == 1.8 and plan["Agent"]["Radius"] > 0.54
        write(OUT / "verified-path-plans.json", plans)
        result.update({"retail_paths_observed_in_world": True, "terrain_following_with_initial_world_offset": True,
                       "ground_model_closure_verified": True, "native_pathfinding_parity": False})
    write(OUT / "npc-proof-latest.json", result)
    print(json.dumps(result), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--with-motion", action="store_true")
    parser.add_argument("--with-path", action="store_true")
    args = parser.parse_args()
    main(args.with_motion, args.with_path)
