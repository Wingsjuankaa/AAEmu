"""Restore saved NPCs in two real, task-owned Hadir World copies.

Private container laboratory only. Abrupt disconnect preserves the World
memory cache; explicit retirement clears it. This is not durable DB recovery,
ordinary population, AI, collision or a player-ready dungeon proof.
"""
from __future__ import annotations

import argparse
import datetime as dt
import json
from pathlib import Path
import subprocess
import time

from RunAa10ZoneGoPersistenceWorldProof import digest, require, SQLITE_SHA, ZONE

NETWORK = "aaemu10-zonego-lab_default"
LABEL = "aaemu10-zonego-lab-v1"


def instances(action="list", instance_id=None, expect_success=True):
    import RunAa10ZoneGoNpcProof as npc
    url = "http://world:1280/api/world/zonego-lab-instances"
    args = ["docker", "run", "--rm", "--pull", "never", "--network", NETWORK,
            "--read-only", "--cap-drop", "ALL", "--memory", "64m", "curlimages/curl:8.10.1",
            "-sS", "--max-time", "5", "-w", "\n%{http_code}"]
    if action != "list":
        args += ["-X", "POST", "-H", "Content-Type: application/json", "--data-binary", "{}"]
        url += "?action="+action
        if instance_id is not None:
            url += "&instance_id="+str(instance_id)
    raw = npc.command(args+[url], timeout=10).stdout
    body, status = raw.rsplit(b"\n", 1)
    result = json.loads(body)
    require((status == b"200") == expect_success and result.get("Success", False) == expect_success,
            "Unexpected private instance API result: "+raw.decode()[:1024])
    return result


def events(path):
    result = []
    for line in path.read_bytes().splitlines():
        try:
            row = json.loads(line)
        except json.JSONDecodeError:
            continue  # A running writer may have an incomplete final line.
        require(not row["gameplay_ready"], "Unexpected gameplay readiness")
        result.append(row["event"])
    return result


def verify_events(rows, expected_rows, expected_active):
    complete = [e for e in rows if e["Kind"] == "world_bootstrap_complete"]
    restored = [e for e in rows if e["Kind"] == "persistent_population_restored"]
    require(len(complete) == len(restored) == 1, "Missing or repeated persistent bootstrap")
    actual = [[r["ID"], r["Type"], r["State"]] for r in complete[0]["PersistentBootstrap"]["Rows"]]
    require(actual == expected_rows, "Saved NPC identity/state/order differs")
    summary = restored[0]["PersistentRestore"]
    require(summary["Rows"] == len(expected_rows) and summary["Announced"] == expected_active and
            summary["Inactive"] == len(expected_rows)-expected_active and
            all(summary[k] == 0 for k in ("MissingPlacements", "Incompatible", "Gated")), "Persistent population differs")
    require(not any(e["Kind"] == "population_unit_announced" for e in rows), "Ordinary population escaped persistent-only proof")
    created = [e for e in rows if e["Kind"] == "npc_snapshot_created"]
    require(not any(e["Kind"] == "npc_spawn_rejected" for e in rows), "World rejected saved actors")
    require(len(created) == expected_active, "Not every saved actor reached World")
    by_spawner = {e["CreatedSpawn"]["spawner_id"]: (e["CreatedSpawn"]["template_id"], e["Entities"]["last_id"]) for e in created}
    require(len(by_spawner) == expected_active, "Duplicate persistent placement creation")
    return by_spawner


def verify_snapshot(snapshot, instance_id, created):
    units = snapshot["Units"]
    require(len(units) == len(created), "World mirror count differs")
    by_id = {u["UnitId"]: u for u in units}
    require(len(by_id) == len(units), "Duplicate World unit IDs")
    for template, unit_id in created.values():
        u = by_id.get(unit_id)
        require(u and u["TemplateId"] == template and u["IsZoneMirror"] and
                u["OwnerZoneId"] == u["TransformZoneId"] == ZONE and
                u["OwnerInstanceId"] == u["TransformInstanceId"] == instance_id,
                "NPC was mirrored into a different real World copy")


def drained():
    import RunAa10ZoneGoNpcProof as npc
    deadline = time.monotonic()+30
    while True:
        state, snapshot = npc.status(), npc.observe_units()
        require(state["PlayerCount"] == 0, "Player entered the private lab")
        if not state["Zones"] and snapshot["TotalMirroredNpcs"] == 0:
            return
        require(time.monotonic() < deadline, "Owned peers or mirrors failed to drain")
        time.sleep(.2)


def verify_collection(snapshot):
    require(snapshot.get("Success") is True and snapshot.get("RetiredCopies", 0) >= 2 and
            snapshot.get("RetainedRetiredCopies", -1) == 0, "Deleted World copies are still retained after collection")


def collect_retired():
    import RunAa10ZoneGoNpcProof as npc
    raw = npc.command(["docker", "run", "--rm", "--pull", "never", "--network", NETWORK,
                       "--read-only", "--cap-drop", "ALL", "--memory", "64m", "curlimages/curl:8.10.1",
                       "-fsS", "--max-time", "15", "-X", "POST", "-H", "Content-Type: application/json",
                       "--data-binary", "{}", "http://world:1280/api/world/zonego-lab-retired"], timeout=20).stdout
    return json.loads(raw)


def stop_owned(name):
    import RunAa10ZoneGoNpcProof as npc
    ids = npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip()
    if ids:
        actual = json.loads(npc.command(["docker", "inspect", name]).stdout)[0]
        require(actual["Config"]["Labels"].get("aaemu.task") == "zonego" and
                actual["Config"]["Labels"].get("aaemu.proof") == "persistent-lifecycle", "Refusing foreign cleanup")
        npc.command(["docker", "rm", "-f", name], timeout=15)


def main(image="aaemu10-zonego:lab"):
    import RunAa10ZoneGoNpcProof as npc
    OUT = npc.ROOT / "artifacts/zonego/persistent-lifecycle"
    OUT.mkdir(parents=True, exist_ok=True)
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    require(marker["profile_id"] == LABEL and marker["players_allowed"] is False, "Expected owned private lab")
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(world["State"]["Running"] and not world["HostConfig"]["PortBindings"] and
            world["Config"]["Labels"].get("aaemu.profile") == LABEL and
            "AAEMU_ZONEGO_LAB_INSTANCES=1" in world["Config"]["Env"], "World is not the private instance lab")
    worker = npc.command(["docker", "image", "inspect", image, "--format", "{{.Id}}"]).stdout.decode().strip()
    reference = json.loads((npc.ROOT / "artifacts/zonego/persistence-world/independent-wire.json").read_text())
    scene = npc.ROOT / "zones/retail-zone-server-r575/game/worlds/instance_hadir_farm/level_design/zone/241/zone_server/npc_spawners.g"
    xml = npc.ROOT / "artifacts/zonego/persistence-world/source/extracted/game/worlds/instance_hadir_farm/world.xml"
    require(reference["sqlite_sha256"] == digest(npc.ROOT / "data/sqlite/authoritative/game_decrypted.sqlite3") == SQLITE_SHA and
            reference["scene_sha256"] == digest(scene) and reference["world_xml_sha256"] == digest(xml), "Independent source provenance changed")
    cold_rows = reference["expected_rows"]
    active = sum(row[2] == 1 for row in cold_rows)
    require(active > 0 and len(cold_rows) == 172, "Expected known Hadir population")
    require(digest(npc.CATALOG) == npc.CATALOG_SHA, "Ambient catalog changed")
    control = npc.ROOT / "artifacts/zonego/control/control.zgpack"
    control_sha = "2e0883d9504c0c91bd0381f6672d448d7510c758108185962d0af79d4acd6953"
    require(digest(control) == control_sha, "Control catalog changed")
    drained()
    require(instances()["Instances"] == [], "A previous owned copy is still present; inspect before reusing")
    instances("delete", 0, expect_success=False)
    running = []
    owned_ids = []
    snapshots = {}

    def launch(phase, ids, retire, seconds, seed):
        name = "aaemu10-zonego-persistent-"+phase
        require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip(), "Proof handle already exists")
        config = OUT / (phase+".json")
        npc.write(config, {"profile": "world-persistent-lifecycle-lab-v1", "world_endpoint": "world:1240",
                           "catalog": {"path": "/data/catalog.zgpack", "sha256": npc.CATALOG_SHA},
                           "source_control": {"path": "/data/control.zgpack", "sha256": control_sha},
                           "retire_after_seconds": retire,
                           "zones": [{"zone_id": ZONE, "instance_id": i,
                                      "placement_scene": {"path": "/data/scene.g", "sha256": reference["scene_sha256"], "seed": seed+n},
                                      "world_definition": {"path": "/data/world.xml", "sha256": reference["world_xml_sha256"]}}
                                     for n, i in enumerate(ids)]})
        path = OUT / (phase+".jsonl")
        stream = path.open("wb")
        args = ["docker", "run", "--rm", "--pull", "never", "--name", name,
                "--label", "aaemu.task=zonego", "--label", "aaemu.proof=persistent-lifecycle", "--network", NETWORK,
                "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "64", "--memory", "128m", "--cpus", "2"]
        for source, target in ((config, "/config/lab.json"), (npc.CATALOG, "/data/catalog.zgpack"),
                               (control, "/data/control.zgpack"), (scene, "/data/scene.g"), (xml, "/data/world.xml")):
            args += ["-v", str(source)+":"+target+":ro"]
        flags = {"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}
        process = subprocess.Popen(args+[worker, "--lab-world-config", "/config/lab.json", "--run-seconds", str(seconds)],
                                   stdout=stream, stderr=subprocess.STDOUT, **flags)
        running.append((name, process, stream))
        return name, process, path

    def wait_created(process, path, ids, count):
        deadline = time.monotonic()+30
        while True:
            rows = events(path)
            if all(sum(e["Kind"] == "npc_snapshot_created" and e["InstanceID"] == i for e in rows) == count and
                   any(e["Kind"] == "persistent_population_restored" and e["InstanceID"] == i for e in rows) for i in ids):
                return rows
            require(process.poll() is None, "Worker exited before actor restoration; inspect "+str(path))
            require(time.monotonic() < deadline, "Restored actor deadline expired; inspect "+str(path))
            time.sleep(.2)

    try:
        owned_ids = [copy["InstanceId"] for copy in instances("create")["Instances"]]
        owned_ids = [copy["InstanceId"] for copy in instances("create")["Instances"]]
        require(len(owned_ids) == len(set(owned_ids)) == 2 and all(owned_ids), "Expected two fresh real World IDs")
        instances("create", expect_success=False)
        a, b = owned_ids
        name, process, path = launch("cold", [a], 120, 122, 179)
        rows = wait_created(process, path, [a], active)
        first = verify_events(rows, cold_rows, active)
        snapshots["cold"] = npc.observe_units(ZONE, a)
        verify_snapshot(snapshots["cold"], a, first)
        # An intentional crash closes the transport without sending RemoveNpc.
        # World must discard mirrors but retain the saved active NPC identity.
        npc.command(["docker", "kill", "--signal", "KILL", name], timeout=10)
        require(process.wait(timeout=15) != 0, "Intentional crash unexpectedly reported clean completion")
        drained()
        alive_rows = [[sid, first[sid][0], state] if sid in first else [sid, tpl, state] for sid, tpl, state in cold_rows]
        name, process, path = launch("reentry-isolation", [a, b], 15, 20, 987654)
        rows = wait_created(process, path, [a, b], active)
        second = verify_events([e for e in rows if e["InstanceID"] == a], alive_rows, active)
        other = verify_events([e for e in rows if e["InstanceID"] == b], cold_rows, active)
        require({sid: pair[0] for sid, pair in second.items()} == {sid: pair[0] for sid, pair in first.items()}, "Reentry lost saved NPC identity")
        require(not ({pair[1] for pair in second.values()} & {pair[1] for pair in other.values()}), "Live copies share World NPC IDs")
        for label, iid, created in (("reentry-a", a, second), ("isolated-b", b, other)):
            snapshots[label] = npc.observe_units(ZONE, iid)
            verify_snapshot(snapshots[label], iid, created)
        require(process.wait(timeout=30) == 0, "Persistent retirement phase failed; inspect "+str(path))
        rows = events(path)
        for iid in (a, b):
            retired = [e for e in rows if e["InstanceID"] == iid and e["Kind"] == "npc_lab_retired"]
            require(len(retired) == 1, "Missing owned retirement")
            state, runtime = retired[0]["Entities"], retired[0]["RuntimePopulation"]
            require(state["requested"] == state["created"] == state["removed"] == active and
                    state["live"] == state["pending"] == state["rejected"] == runtime["ReservedUnits"] == 0 and
                    runtime["FreeSlots"] == runtime["ActorCapacity"], "Persistent actor ownership did not drain")
        drained()
        dead_rows = [[sid, tpl, 0] for sid, tpl, _ in alive_rows]
        _, process, path = launch("inactive-reentry", [a], 1, 4, 5555)
        require(process.wait(timeout=15) == 0, "Inactive reentry failed; inspect "+str(path))
        verify_events(events(path), dead_rows, 0)
        drained()
        npc.write(OUT / "world-snapshots.json", snapshots)
        current = json.loads(npc.command(["docker", "inspect", world["Id"]]).stdout)[0]
        require(current["State"]["Running"] and current["Image"] == world["Image"], "World changed during proof")
        report = {"passed": True, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
                  "world_image": world["Image"], "worker_image": worker, "actual_world_copy_ids": owned_ids,
                  "persistent_rows": len(cold_rows), "active_rows": active, "created_npcs_across_phases": 3*active,
                  "intentional_transport_crash_verified": True, "saved_npc_identity_on_reentry_verified": True,
                  "real_transform_instance_isolation_verified": True, "explicit_retirement_and_inactive_reentry_verified": True,
                  "ordinary_population_enabled": False, "durable_database_recovery_accepted": False,
                  "players": 0, "full_copies": 0, "production_lifecycle_changed": False,
                  "source_scene_sha256": digest(scene), "source_world_sha256": digest(xml), "sqlite_sha256": SQLITE_SHA,
                  "worker_source_sha256": npc.worker_sources(), "proof_script_sha256": digest(__file__)}
    finally:
        for name, process, stream in running:
            stop_owned(name)
            process.wait(timeout=15)
            stream.close()
        drained()
        for iid in owned_ids:
            instances("delete", iid)
        require(instances()["Instances"] == [], "Owned World copies leaked")
    deadline = time.monotonic()+20
    while True:
        collection = collect_retired()
        if collection.get("RetainedRetiredCopies") == 0 or time.monotonic() >= deadline:
            break
        time.sleep(.2)  # Let already-dispatched asynchronous callbacks finish.
    npc.write(OUT / "collection-attempt-latest.json", collection)
    verify_collection(collection)
    report["deleted_world_weak_references"] = collection
    report["deleted_world_copies_collected_verified"] = True
    report.update(zones_after=0, mirrors_after=0, owned_world_copies_after=0, owned_worker_containers_after=0)
    npc.write(OUT / "proof-latest.json", report)
    print(json.dumps({k: v for k, v in report.items() if k != "worker_source_sha256"}), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image", default="aaemu10-zonego:lab")
    main(parser.parse_args().image)
