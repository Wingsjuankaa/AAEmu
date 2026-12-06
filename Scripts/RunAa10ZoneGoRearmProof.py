"""Selected-slot generations against private World, preserving other live NPCs.

Diagnostic birth replay only; no gameplay death/respawn/timed policy is claimed.
All executables/builds run Linux Docker; host Python only orchestrates/compares.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess
import time

def proof_sources(paths):
    return {str(p): hashlib.sha256(Path(p).read_bytes()).hexdigest() for p in paths}


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def read_events(path):
    # Docker may still be appending the final JSON line during an observation.
    lines = path.read_text(encoding="utf-8").splitlines(keepends=True)
    return [json.loads(line)["event"] for line in lines if line.startswith("{") and line.endswith("\n")]


def resolved_cycle(events, selected):
    cycle = max((e["Rearm"]["Cycle"] for e in events if e["Kind"] == "npc_lab_rearmed"), default=0)
    resolved = {(e["RequestSlot"], e["RequestGeneration"]) for e in events if e["Kind"] == "npc_snapshot_created"}
    return cycle if all((s, cycle+1) in resolved for s in selected) else None


def verify_events(events, plan, selected, cycles):
    requests = plan["Spawns"]
    generations = {}
    live = {}
    created = {}
    group_ids = {s["group_id"] for s in requests if s["group_id"]}
    cycle_events = 0
    retired = None
    for event in events:
        kind = event["Kind"]
        if kind == "npc_lab_rearmed":
            cycle_events += 1
            evidence = event["Rearm"]
            require(evidence["Cycle"] == cycle_events and evidence["Slots"] == selected
                    and evidence["Generations"] == [cycle_events + 1] * len(selected), "Cycle identity differs")
            for slot in selected:
                require(slot in live, "Replay did not retire a previously live selected actor")
                del live[slot]
        elif kind in ("npc_snapshot_created", "npc_spawn_rejected"):
            slot, generation = event["RequestSlot"], event["RequestGeneration"]
            require(0 <= slot < len(requests) and generation == generations.get(slot, 0) + 1, "Lost/duplicate generation")
            require(generation == 1 or slot in selected, "Unselected slot was respawned")
            actual = event.get("CreatedSpawn", event.get("RejectedSpawn"))
            expected = dict(requests[slot])
            if generation > 1 and expected["group_id"]:
                expected["group_id"] = max(s["group_id"] for s in requests) + generation - 1
            require(actual == expected, "Replay changed source placement/template/formation")
            generations[slot] = generation
            if kind == "npc_snapshot_created":
                uid = event["Entities"]["last_id"]
                # World ID reuse across lifetimes is valid; concurrent collision is not.
                require(uid > 0 and uid not in live.values(), "Concurrent World ID collision")
                live[slot] = uid
                created[(slot, generation)] = uid
                if generation > 1 and expected["group_id"]:
                    group_ids.add(expected["group_id"])
            else:
                require(slot not in selected, "Selected source request was rejected")
        elif kind == "npc_lab_retired":
            require(retired is None, "Duplicate retirement")
            retired = event["Entities"]
        elif kind == "npc_late_snapshot_retired":
            raise RuntimeError("Unexpected late creation in the normal replay")
    require(cycle_events == cycles and len(generations) == len(requests), "Incomplete resolution/cycles")
    require(all(g == (cycles + 1 if slot in selected else 1) for slot, g in generations.items()), "Generation ledger differs")
    require(len(group_ids) == plan["Summary"]["GroupInstances"] + cycles, "Group runtime identities reused")
    require(retired is not None and retired["requested"] == len(requests) + len(selected)*cycles
            and retired["created"]+retired["rejected"] == retired["requested"]
            and retired["created"] == retired["removed"] and retired["live"] == retired["pending"] == 0,
            "Incomplete lifecycle cleanup")
    return created, retired


def main():
    import RunAa10ZoneGoBirthProof as birth
    import RunAa10ZoneGoNpcProof as npc
    import RunAa10ZoneGoPopulationProof as population

    OUT = npc.ROOT / "artifacts/zonego/rearm"
    tooling_paths = [__file__, birth.__file__, npc.__file__, population.__file__]
    OUT.mkdir(parents=True, exist_ok=True)
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"]
            and world["State"]["Running"] and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL
            and world["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab"
            and not world["HostConfig"]["PortBindings"], "Private lab identity/isolation differs")
    before = npc.status()
    require(before["PlayerCount"] == 0 and not before["Zones"] and npc.observe_units()["TotalMirroredNpcs"] == 0, "Private World in use")
    sources = npc.worker_sources()
    tooling = proof_sources(tooling_paths)
    with (OUT / "image-build-latest.log").open("wb") as log:
        for target, tag in [("population-inspector", "aaemu10-zonego:population-lab"), ("worker", "aaemu10-zonego:lab")]:
            result = subprocess.run(["docker", "build", "--pull=false", "--network=none", "--target", target, "-t", tag, str(npc.REPO / "AAEmu.ZoneGo")], stdout=log, stderr=subprocess.STDOUT, timeout=180)
            require(result.returncode == 0, "Rearm image build failed")
    require(npc.worker_sources() == sources, "Worker source changed during build")
    common = ["docker", "run", "--rm", "--pull", "never", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "2", "--memory", "128m",
              "-v", str(population.SOURCE)+":/data/npc_spawners.g:ro", "-v", str(npc.CATALOG)+":/data/catalog.zgpack:ro"]
    go = json.loads(npc.command(common + ["--network", "none", "aaemu10-zonego:population-lab", "--scene", "/data/npc_spawners.g", "--scene-sha256", population.SOURCE_SHA,
                                         "--catalog", "/data/catalog.zgpack", "--catalog-sha256", npc.CATALOG_SHA, "--seed", "179", "--initial-birth"]).stdout)
    birth.OUT = OUT
    birth.verify_plan(go)
    npc.write(OUT / "go-plan.json", go)
    plan = go["Plan"]
    ordinary = next(u for u in plan["Units"] if u["Requests"] == 1 and not u["GroupID"])
    group = next(u for u in plan["Units"] if u["GroupID"] and u["Requests"] == 3)
    selected = [ordinary["FirstRequest"]] + list(range(group["FirstRequest"], group["FirstRequest"] + group["Requests"]))
    cycles, start_ms, interval_ms = 3, 6000, 4000
    config = {"profile": "world-npc-rearm-lab-v1", "world_endpoint": "world:1240", "retire_after_seconds": 23,
              "lab_rearm": {"slots": selected, "cycles": cycles, "start_delay_ms": start_ms, "interval_ms": interval_ms},
              "catalog": {"path": "/data/catalog.zgpack", "sha256": npc.CATALOG_SHA},
              "zones": [{"zone_id": 179, "instance_id": 0, "placement_scene": {"path": "/data/npc_spawners.g", "sha256": population.SOURCE_SHA, "seed": 179}}]}
    path = npc.PROFILE / "go-rearm.json"
    npc.write(path, config)
    image = npc.command(["docker", "image", "inspect", "aaemu10-zonego:lab", "--format", "{{.Id}}"]).stdout.decode().strip()
    name = "aaemu10-zonego-rearm-proof"
    require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip(), "Rearm proof already active")
    args = common + ["--name", name, "--label", "aaemu.task=zonego", "--network", "aaemu10-zonego-lab_default", "-v", str(path)+":/config/rearm.json:ro", image, "--lab-world-config", "/config/rearm.json", "--run-seconds", "29"]
    snapshots = []
    with (OUT / "rearm-world-latest.jsonl").open("wb") as log:
        process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, **({"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}))
        print(json.dumps({"owned_container": name, "proof_process": process.pid}), flush=True)
        try:
            deadline = time.monotonic() + 45
            while process.poll() is None and time.monotonic() < deadline:
                status = npc.status()
                require(status["PlayerCount"] == 0, "Unexpected player")
                if status["Zones"]:
                    require(len(status["Zones"]) == 1 and status["Zones"][0]["ZoneId"] == 179 and status["Zones"][0]["State"] == "Joined", "Unexpected owner/state")
                    observed = npc.observe_units()
                    observed["ReplayCycle"] = resolved_cycle(read_events(OUT / "rearm-world-latest.jsonl"), selected)
                    if observed["Units"] and observed["ReplayCycle"] is not None:
                        snapshots.append(observed)
                time.sleep(.4)
            require(process.wait(timeout=5) == 0, "Rearm worker failed; inspect rearm-world-latest.jsonl")
        finally:
            if process.poll() is None:
                own = json.loads(npc.command(["docker", "inspect", name]).stdout)[0]
                require(own["Config"]["Labels"].get("aaemu.task") == "zonego", "Container ownership differs")
                npc.command(["docker", "stop", "--timeout", "2", name], timeout=10)
                process.wait(timeout=10)
            deadline = time.monotonic()+10
            while True:
                status, units = npc.status(), npc.observe_units()
                if not status["Zones"] and units["TotalMirroredNpcs"] == 0:
                    break
                require(time.monotonic() < deadline, "Rearm disconnect left orphans")
                time.sleep(.25)
            npc.write(OUT / "teardown-audit.json", {"zone_sessions": len(status["Zones"]), "mirrors": units["TotalMirroredNpcs"]})
    events = read_events(OUT / "rearm-world-latest.jsonl")
    created, retired = verify_events(events, plan, selected, cycles)
    npc.write(OUT / "world-observations.json", snapshots)
    initial = {slot: uid for (slot, generation), uid in created.items() if generation == 1}
    stable = {uid for slot, uid in initial.items() if slot not in selected}
    require(stable and snapshots, "Missing independent World observations")
    witnessed = set()
    for snapshot in snapshots:
        units = {u["UnitId"]: u for u in snapshot["Units"]}
        for slot in selected:
            for generation in (snapshot["ReplayCycle"]+1,):
                uid = created.get((slot, generation))
                if uid not in units:
                    continue
                if generation == 1 and not stable.issubset(units):
                    continue  # Initial snapshots may precede the rest of the bootstrap burst.
                u, s = units[uid], plan["Spawns"][slot]
                require(u["OwnerZoneId"] == 179 and u["OwnerInstanceId"] == 0 and u["IsZoneMirror"] and u["TemplateId"] == s["template_id"], "Foreign/stale World generation")
                require(stable.issubset(units), "Unselected live actors disappeared during rearm")
                witnessed.add((slot, generation))
    require(witnessed == {(s, g) for s in selected for g in range(1, cycles+2)}, "A generation was never independently observed at World")
    require(npc.worker_sources() == sources, "Worker source changed during proof")
    require(proof_sources(tooling_paths) == tooling, "Proof tooling changed during observation")
    require(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1", "--format", "{{.Id}} {{.Image}}"]).stdout.decode().strip() == world["Id"]+" "+world["Image"], "Private World changed")
    npc.write(OUT / "rearm-proof-latest.json", {"schema_version": 1, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "worker_image": image, "world_image": world["Image"], "worker_source_files": sources,
              "proof_source_files": tooling, "selected_slots": selected, "cycles": cycles, "resolved": retired, "independently_observed_generations": len(witnessed), "unselected_live_ids_preserved": len(stable), "orphans": 0,
              "gameplay_respawn_or_time_policy_accepted": False, "functional_zone_memory_saving_measured": False, "gameplay_ready": False})
    print(json.dumps({"rearm_proof": "passed", "cycles": cycles, "selected_slots": selected, "resolved": retired, "preserved_live_ids": len(stable), "gameplay_ready": False}), flush=True)


if __name__ == "__main__":
    main()
