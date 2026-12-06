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


def scene(with_motion=False):
    """Explicit point-member experiment; never treats polygon vertices as NPCs."""
    zones, evidence = [], []
    db = ROOT / "data/sqlite/authoritative/game_decrypted.sqlite3"
    connection = sqlite3.connect(db.as_uri() + "?mode=ro&immutable=1", uri=True)
    connection.row_factory = sqlite3.Row
    try:
        for zone_id in (178, 179):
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
    write(PROFILE / "go-npc.json", config)
    return config


def main(with_motion=False):
    global OUT
    if with_motion:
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
    config = scene(with_motion)
    expected = {z["zone_id"]: len(z["ambient_spawns"]) for z in config["zones"]}
    name = "aaemu10-zonego-npc-proof"
    assert not command(["docker", "ps", "-aq", "--filter", "name=^/" + name + "$"]).stdout.strip()
    with (OUT / "image-build-latest.log").open("wb") as log:
        result = subprocess.run(["docker", "build", "--pull=false", "--network=none", "-t", "aaemu10-zonego:lab", str(REPO / "AAEmu.ZoneGo")],
                                stdout=log, stderr=subprocess.STDOUT, timeout=180)
        assert result.returncode == 0, "Worker build failed; inspect image-build-latest.log"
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
                            if all(abs(u["X"] - initial_units[id]["X"] - 2) < 0.01 and
                                   abs(u["Y"] - initial_units[id]["Y"]) < 0.01 and
                                   abs(u["Z"] - initial_units[id]["Z"]) < 0.01 and
                                   u["LastRelayedMoveWasStationary"] for id, u in current_units.items()):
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
            assert s["motion_complete"] and s["movement_samples"] == s["requested"] * 8 and s["stop_samples"] == s["requested"]
    if with_motion:
        assert motion_observed is not None, "World did not independently observe the intended displacement and stop"
        assert observe_units()["TotalMirroredNpcs"] == baseline_mirrors
    result = {"schema_version": 1, "completed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "zones": sorted(expected),
              "worker_image_id": worker_image, "world_image_id": world["Image"], "shared_catalog_sha256": CATALOG_SHA,
              "scene_evidence_sha256": hashlib.sha256((OUT / "scene-evidence.json").read_bytes()).hexdigest(),
              "real_ambient_npcs_created": len(created), "authoritative_world_snapshots_decoded": len(created),
              "server_observed_units_before_explicit_retirement": True, "server_observed_empty_before_disconnect": True,
              "shared_catalog_bytes": CATALOG.stat().st_size, "shared_catalog_instances": 1,
              "clean_disconnect": True, "gameplay_ready": False, "native_population_equivalence": False,
              "ai_or_movement_accepted": False, "full_input_copies": 0, "production_lifecycle_changed": False}
    result["scripted_motion_observed_in_world"] = with_motion and motion_observed is not None
    result["orphan_mirrors_checked"] = with_motion
    write(OUT / "npc-proof-latest.json", result)
    print(json.dumps(result), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--with-motion", action="store_true")
    main(parser.parse_args().with_motion)
