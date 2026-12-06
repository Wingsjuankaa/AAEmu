"""Live source scheduling, occupancy, shared slot pool and real World IDs.

Private diagnostic whole-unit retirement; no combat/corpse, timed activation,
partial group recovery, collision or gameplay readiness is claimed.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
import math
from pathlib import Path
import sqlite3
import struct
import subprocess
import time


def require(value, message):
    if not value:
        raise RuntimeError(message)


def f32(value):
    return struct.unpack("<f", struct.pack("<f", value))[0]


def events_at(path):
    return [json.loads(line)["event"] for line in path.read_text(encoding="utf-8").splitlines(keepends=True)
            if line.startswith("{") and line.endswith("\n")]


def identity(ref):
    return ref["SpawnerID"], ref["Key"], ref["Generation"]


def target_states(events, targets):
    """Correlate current target lives with replies, never by an ID for all time."""
    current, resolved = {}, {}
    for event in events:
        notice = event.get("PopulationNotice")
        if notice and notice["Kind"] == "population_unit_announced":
            ref = identity(notice["Ref"])
            if ref[:2] in targets:
                current[ref[:2]] = {"ref": ref, "notice": notice, "ids": {}}
        if event["Kind"] == "npc_snapshot_created":
            resolved[(event["RequestSlot"], event["RequestGeneration"])] = event["Entities"]["last_id"]
            for state in current.values():
                if event["RequestSlot"] in state["notice"]["Slots"] and event["CreatedSpawn"] in state["notice"]["Spawns"]:
                    state["ids"][event["RequestSlot"]] = event["Entities"]["last_id"]
    return {key: state for key, state in current.items() if len(state["ids"]) == len(state["notice"]["Slots"])}


def load_source(root, scene):
    database = root / "data/sqlite/authoritative/game_decrypted.sqlite3"
    with database.open("rb") as stream:
        require(hashlib.file_digest(stream, "sha256").hexdigest() == "87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f", "Source SQLite changed")
    db = sqlite3.connect(database.as_uri()+"?mode=ro&immutable=1", uri=True)
    db.row_factory = sqlite3.Row
    result, rosters, scales = {}, {}, {}
    try:
        for sid, geometry in scene.items():
            row = dict(db.execute("SELECT * FROM npc_spawners WHERE id=?", (geometry["type"],)).fetchone())
            members = [dict(r) for r in db.execute("SELECT * FROM npc_spawner_npcs WHERE npc_spawner_id=? ORDER BY id", (geometry["type"],))]
            reason = "activation_signal_pending" if row["activation_state"] == "f" else (
                "timed_lifecycle_pending" if any(row[k] != 0 for k in ("startTime", "endTime", "destroyTime")) else "eligible")
            result[sid] = {"row": row, "members": members, "geometry": geometry, "reason": reason}
            for m in members:
                if m["member_type"] == "NpcGroup":
                    roster = [dict(r) for r in db.execute("SELECT * FROM npc_group_members WHERE npc_group_id=? ORDER BY id", (m["member_id"],))]
                    rosters[m["member_id"]] = roster
                    ids = [r["npc_id"] for r in roster]
                else:
                    ids = [m["member_id"]]
                for template in ids:
                    if template not in scales:
                        r = db.execute("SELECT scale FROM npcs WHERE id=?", (template,)).fetchone()
                        require(r is not None, "Missing NPC dependency")
                        scales[template] = f32(r[0])
    finally:
        db.close()
    return result, rosters, scales


def verify_geometry(notice, source, rosters, scales):
    unit, batch = notice["Lease"]["Unit"], notice["Spawns"]
    sid = notice["Ref"]["SpawnerID"]
    data, g = source[sid], source[sid]["geometry"]
    require(0 <= unit["Member"] < len(data["members"]), "Member index outside descriptor")
    member = data["members"][unit["Member"]]
    anchor, heading = unit["Anchor"], unit["Heading"]
    require(unit["SpawnerID"] == sid and unit["Area"] == g["area"] and unit["FirstRequest"] == 0, "Unit provenance differs")
    if g["area"]:
        require(unit["Point"] == 0 and 0 <= unit["Triangle"] < len(g["triangles"]), "Triangle index differs")
        a, b, c, _ = g["triangles"][unit["Triangle"]]
        w = unit["Barycentric"]
        require(all(0 <= x <= 1 for x in w) and abs(sum(w)-1) < .000001, "Invalid barycentric sample")
        require(max(abs(anchor[i]-(a[i]*w[0]+b[i]*w[1]+c[i]*w[2])) for i in range(3)) < .0005, "Anchor left triangle")
        angle = heading*180/math.pi
        require(0 <= round(angle) < 360 and abs(angle-round(angle)) < .0001, "Area heading policy differs")
    else:
        require(unit["Triangle"] == 0 and 0 <= unit["Point"] < len(g["points"]), "Point index differs")
        point, angle = g["points"][unit["Point"]]
        require(struct.pack("<4f", *anchor, heading) == struct.pack("<4f", *point, angle), "Point changed")
    if member["member_type"] == "NpcGroup":
        roster = rosters[member["member_id"]]
        moving = [i for i, m in enumerate(roster) if m["is_move_leader"] == "t"]
        require(moving == [unit["MoveLeader"]] and unit["GroupType"] == member["member_id"] and unit["GroupID"] > 0, "Group context differs")
        ref = roster[moving[0]]
        poses = []
        for m in roster:
            dx, dy = m["formation_offset_x"]-ref["formation_offset_x"], m["formation_offset_y"]-ref["formation_offset_y"]
            poses.append((m["npc_id"], [anchor[0]+dx*math.cos(heading)-dy*math.sin(heading), anchor[1]+dx*math.sin(heading)+dy*math.cos(heading), anchor[2]+m["formation_offset_z"]-ref["formation_offset_z"]]))
    else:
        require(member["member_type"] == "Npc" and unit["GroupType"] == unit["GroupID"] == 0, "Ordinary/group join differs")
        poses = [(member["member_id"], anchor)]
    require(unit["Requests"] == len(batch) == len(poses), "Wrong actor count per unit")
    for child, (s, (template, pose)) in enumerate(zip(batch, poses)):
        require((s["spawner_id"], s["spawner_type"], s["template_id"]) == (sid, data["row"]["id"], template), "Catalog joins differ")
        require((s["member_index"], s["part_index"], s["table_index"]) == (unit["Member"], unit["Point"], unit["Triangle"]), "Native geometric indices differ")
        require((s["group_type"], s["group_id"], s["group_member_index"]) == (unit["GroupType"], unit["GroupID"], child if unit["GroupType"] else 0), "Child identity differs")
        require(struct.pack("<2f", s["scale"], s["heading"]) == struct.pack("<2f", scales[template], heading), "Scale/heading differs")
        require(max(abs(s[k]-pose[i]) for i, k in enumerate(("x", "y", "z"))) < .0005, "Formation/source pose differs")


def verify_events(events, source, rosters, scales, scheduled=False):
    from RunAa10ZoneGoSpawnScheduleProof import Reference, delay
    from RunAa10ZoneGoTimeProof import reference as time_reference

    eligible = dict(source) if scheduled else {sid: d for sid, d in source.items() if d["reason"] == "eligible"}
    capacity = sum(d["row"]["maxPopulation"] * max((len(rosters[m["member_id"]]) if m["member_type"] == "NpcGroup" else 1) for m in d["members"]) for d in eligible.values())
    models = {sid: Reference(d["row"]) for sid, d in eligible.items()}
    for sid, model in models.items():
        if not scheduled or eligible[sid]["row"]["activation_state"] == "t":
            model.apply({"Op": "activate", "NowMS": 0, "RetryMS": 1000})
    destroying, opened = set(), set()
    active, generations, slots, slot_generations, pending, live = {}, {}, {}, {}, {}, {}
    members = {sid: [0]*len(d["members"]) for sid, d in eligible.items()}
    triangles = {sid: [0]*len(d["geometry"]["triangles"]) for sid, d in eligible.items()}
    stopping, group_id, actor_requests, created, rejected, closed = False, 0, 0, 0, 0, 0
    created_ledger = []
    for event in events:
        n = event.get("PopulationNotice")
        clock = event.get("SpawnerClock")
        if clock:
            require(scheduled and clock["SpawnerID"] in eligible, "Unexpected spawner clock event")
            sid = clock["SpawnerID"]
            d = time_reference(eligible[sid]["row"], clock["PreviousHour"], clock["Hour"])
            require(clock["Active"] == models[sid].active and clock["WindowOpen"] == d["SpawnWindowOpen"] and clock["DestroyCrossed"] == d["DestroyCrossed"], "Source time predicate differs")
            require(clock["ReservedBefore"] == len(models[sid].owned), "Destroy count ignored pending ownership")
            if clock["Active"] and clock["WindowOpen"]:
                opened.add(sid)
            if clock["DestroyCrossed"] and clock["ReservedBefore"]:
                destroying.add(sid)
        if event.get("RuntimePopulation", {}).get("Stopping") and not stopping:
            require(n is not None and n["Kind"].startswith("population_unit_closed:"), "Missing shutdown phase provenance")
            for m in models.values():
                m.apply({"Op": "deactivate", "NowMS": n["NowMS"]})
            live.clear()
            stopping = True
        if n:
            ref = identity(n["Ref"])
            sid, key, generation = ref
            require(sid in eligible and n["Lease"]["Key"] == key and n["Lease"]["Generation"] == generation, "Unknown/mismatched unit identity")
            model, unit = models[sid], n["Lease"]["Unit"]
            if n["Kind"] == "population_unit_announced":
                require(not stopping and ref[:2] not in active and generation == generations.get(ref[:2], 0)+1, "Duplicate/stale population unit")
                verify_geometry(n, source, rosters, scales)
                if scheduled:
                    require(eligible[sid]["row"]["activation_state"] == "t" and "GameHour" in n
                            and time_reference(eligible[sid]["row"], n["GameHour"], n["GameHour"])["SpawnWindowOpen"], "Announcement outside active/hour gate")
                    require(event.get("Clock", {}).get("Hour") == n["GameHour"], "Population did not consume sampled clock")
                    opened.add(sid)
                total = sum(members[sid])
                rows = eligible[sid]["members"]
                if total:
                    weights = [f32(r["weight"]) for r in rows]
                    weight_sum = 0.
                    for w in weights:
                        weight_sum = f32(weight_sum+w)
                    best, score = 0, 2**-126
                    for i, w in enumerate(weights):
                        deficit = f32(f32(w/weight_sum)-f32(members[sid][i]/total))
                        if score < deficit:
                            best, score = i, deficit
                    require(unit["Member"] == best, "Dynamic member deficit balancing differs")
                require(rows[unit["Member"]]["weight"] > 0, "Zero weight selected")
                if unit["Area"]:
                    rates = [r[3] for r in eligible[sid]["geometry"]["triangles"]]
                    deficits = [f32(r-f32(triangles[sid][i]/total)) if total else r for i, r in enumerate(rates)]
                    require(deficits[unit["Triangle"]] >= max(deficits)-.00101, "Triangle selection ignored live occupancy")
                    triangles[sid][unit["Triangle"]] += 1
                members[sid][unit["Member"]] += 1
                if unit["GroupID"]:
                    group_id += 1
                    require(unit["GroupID"] == group_id, "Group runtime identity reused/lost")
                attempt, state, _ = model.apply({"Op": "attempt", "NowMS": n["NowMS"], "WindowOpen": True, "Result": 0})
                require(attempt is not None and attempt["Key"] == key and attempt == n["Attempt"] and state == n["Scheduler"], "Live scheduling differs from independent model")
                generations[ref[:2]] = generation
                active[ref[:2]] = n
                require(len(n["Slots"]) == len(n["Spawns"]) and len(set(n["Slots"])) == len(n["Slots"]), "Duplicated/missing actor slots")
                for slot, s in zip(n["Slots"], n["Spawns"]):
                    require(0 <= slot < capacity and slot not in slots, "Slot outside pool or leased by two units")
                    slots[slot] = ref
                    slot_generations[slot] = slot_generations.get(slot, 0)+1
                    pending[(slot, slot_generations[slot])] = s
                    actor_requests += 1
            else:
                require(n["Kind"].startswith("population_unit_closed:") and ref[:2] in active, "Unknown close")
                old = active.pop(ref[:2])
                require(old["Lease"] == n["Lease"] and old["Slots"] == n["Slots"], "Closing a different unit lease")
                for slot in n["Slots"]:
                    require(not any(k[0] == slot for k in pending) and slots.pop(slot) == ref, "Pending reply released/slot owner changed")
                    if n["Kind"].endswith((":lab_retire", ":clock_destroy")) or stopping:
                        live.pop(slot, None)
                    require(slot not in live, "Live actor's unit freed early")
                members[sid][unit["Member"]] -= 1
                if unit["Area"]:
                    triangles[sid][unit["Triangle"]] -= 1
                require(n["ReleaseDelayMS"] == delay(eligible[sid]["row"], n["ReleaseUniform"]), "Runtime delay rounding/source differs")
                model.apply({"Op": "release", "NowMS": n["NowMS"], "Key": key, "Uniform": n["ReleaseUniform"]})
                if stopping:
                    model.apply({"Op": "deactivate", "NowMS": n["NowMS"]})
                if sid in destroying and not model.owned:
                    front = model.front()
                    if front:
                        model.push(front["Key"], n["NowMS"], front["RetryMS"])
                    destroying.remove(sid)
                require(model.observed == n["NowMS"], "Reference time differs")
                # State after release/deactivate, independently reconstructed.
                expected = {"Active": model.active, "Reserved": len(model.owned), "Queued": len(model.jobs), "Vacant": model.row["maxPopulation"]-len(model.owned)-len(model.jobs), "LastObservedMS": model.observed, "LastAttemptMS": model.last, "RetryMS": model.retry, "InFlight": False}
                require(n["Scheduler"] == expected, "Unit release scheduling differs")
                closed += 1
        kind = event["Kind"]
        if kind in ("npc_snapshot_created", "npc_spawn_rejected", "npc_late_snapshot_retired"):
            slot, generation = event["RequestSlot"], event["RequestGeneration"]
            require((slot, generation) in pending, "Lost/duplicate/stale reply")
            s = pending.pop((slot, generation))
            require(event.get("CreatedSpawn", event.get("RejectedSpawn")) == s, "Reply/request identity changed")
            if kind == "npc_spawn_rejected":
                rejected += 1
            else:
                uid = event["Entities"]["last_id"]
                require(0 < uid <= 0xffffff and uid not in [x[0] for x in live.values()], "Invalid/concurrent World ID collision")
                created += 1
                created_ledger.append({"slot": slot, "slot_generation": generation, "unit": slots[slot], "id": uid, "spawn": s})
                if kind == "npc_snapshot_created":
                    live[slot] = (uid, s)
        elif kind in ("npc_slot_removed", "npc_despawn_acknowledged") and "RequestSlot" in event:
            live.pop(event["RequestSlot"], None)
    retired = [e for e in events if e["Kind"] == "npc_lab_retired"]
    require(len(retired) == 1 and stopping and not active and not slots and not pending and not live, "Incomplete drain/ownership cleanup")
    summary = retired[0]["Entities"]
    require(summary["requested"] == actor_requests == created+rejected and summary["created"] == summary["removed"] == created and summary["pending"] == summary["live"] == 0, "Runtime accounting differs")
    require(all(v == 0 for counts in members.values() for v in counts) and all(v == 0 for counts in triangles.values() for v in counts), "Sampler occupancy leaked")
    require(set(generations) == {(sid, key) for sid, d in eligible.items() if not scheduled or sid in opened for key in range(d["row"]["maxPopulation"])}, "Initial capacity units omitted for an observed open source window")
    runtime = retired[0]["RuntimePopulation"]
    require(runtime["ActorCapacity"] == capacity and runtime["Placements"] == len(eligible) and runtime["Units"] == sum(d["row"]["maxPopulation"] for d in eligible.values()), "Source capacity/coverage differs")
    require(runtime["ReservedUnits"] == runtime["QueuedWakeups"] == 0 and runtime["FreeSlots"] == runtime["ActorCapacity"] and runtime["AnnouncedUnits"] == runtime["ClosedUnits"] == closed, "Bounded pool/controller cleanup differs")
    return created_ledger, summary, runtime


def main():
    import RunAa10ZoneGoBirthProof as birth
    import RunAa10ZoneGoNpcProof as npc
    import RunAa10ZoneGoPopulationProof as population

    out = npc.ROOT / "artifacts/zonego/lifecycle"
    out.mkdir(parents=True, exist_ok=True)
    manifest = out / "lifecycle-proof-latest.json"
    npc.write(manifest, {"passed": False, "state": "running"})
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"] and world["State"]["Running"] and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL
            and world["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab" and not world["HostConfig"]["PortBindings"], "Private lab identity/isolation differs")
    before = npc.status()
    require(before["PlayerCount"] == 0 and not before["Zones"] and npc.observe_units()["TotalMirroredNpcs"] == 0, "Private World in use")
    sources = npc.worker_sources()
    tooling_paths = [Path(__file__), Path(birth.__file__), Path(npc.__file__), Path(population.__file__), Path(__file__).with_name("RunAa10ZoneGoSpawnScheduleProof.py")]
    tooling = {str(p): hashlib.sha256(p.read_bytes()).hexdigest() for p in tooling_paths}
    source, rosters, scales = load_source(npc.ROOT, birth.source_scene())
    with (out / "image-build-latest.log").open("wb") as log:
        result = subprocess.run(["docker", "build", "--pull=false", "--network=none", "--target", "worker", "-t", "aaemu10-zonego:lab", str(npc.REPO / "AAEmu.ZoneGo")], stdout=log, stderr=subprocess.STDOUT, timeout=180)
        require(result.returncode == 0, "Lifecycle worker image build failed")
    require(npc.worker_sources() == sources, "Worker source changed during build")
    image = npc.command(["docker", "image", "inspect", "aaemu10-zonego:lab", "--format", "{{.Id}}"]).stdout.decode().strip()
    targets = {(100200, 0), (94251, 0)}
    retire_after = 185
    path = npc.PROFILE / "go-lifecycle.json"
    npc.write(path, {"profile": "world-source-lifecycle-lab-v1", "world_endpoint": "world:1240", "retire_after_seconds": retire_after,
                    "catalog": {"path": "/data/catalog.zgpack", "sha256": npc.CATALOG_SHA},
                    "lab_unit_retirement": {"after_ms": 25000, "units": [{"spawner_id": sid, "unit_key": key} for sid, key in sorted(targets)]},
                    "zones": [{"zone_id": 179, "instance_id": 0, "placement_scene": {"path": "/data/npc_spawners.g", "sha256": population.SOURCE_SHA, "seed": 179}}]})
    name = "aaemu10-zonego-lifecycle-proof"
    require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip(), "Lifecycle proof already active")
    args = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "2", "--memory", "128m",
            "--network", "aaemu10-zonego-lab_default", "-v", str(population.SOURCE)+":/data/npc_spawners.g:ro", "-v", str(npc.CATALOG)+":/data/catalog.zgpack:ro", "-v", str(path)+":/config/lifecycle.json:ro", image,
            "--lab-world-config", "/config/lifecycle.json", "--run-seconds", str(retire_after+7)]
    log_path = out / "lifecycle-world-latest.jsonl"
    observations, witnessed, stable = [], set(), None
    with log_path.open("wb") as log:
        process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, **({"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}))
        print(json.dumps({"owned_container": name, "proof_process": process.pid, "source_group_delay_seconds": 150}), flush=True)
        started = time.monotonic()
        try:
            deadline = started+retire_after+25
            while process.poll() is None and time.monotonic() < deadline:
                status = npc.status()
                require(status["PlayerCount"] == 0, "Unexpected player")
                if status["Zones"]:
                    require(len(status["Zones"]) == 1 and status["Zones"][0]["ZoneId"] == 179 and status["Zones"][0]["State"] == "Joined", "Unexpected owner/state")
                if time.monotonic()-started >= 22:
                    events = events_at(log_path)
                    states = target_states(events, targets)
                    need = [s for s in states.values() if s["ref"] not in witnessed and s["ref"][2] in (1, 2)]
                    if need:
                        observed = npc.observe_units()
                        ids = {u["UnitId"] for u in observed["Units"]}
                        for state in need:
                            if not set(state["ids"].values()).issubset(ids):
                                continue
                            if stable is None:
                                require(len(states) == len(targets) and all(s["ref"][2] == 1 for s in states.values()), "Initial target phase lost")
                                stable = ids-{uid for s in states.values() for uid in s["ids"].values()}
                            require(stable.issubset(ids), "Unselected live World IDs disappeared")
                            observations.append({"ref": state["ref"], "slots_to_ids": state["ids"], "spawns": state["notice"]["Spawns"], "slots": state["notice"]["Slots"], "world": observed})
                            witnessed.add(state["ref"])
                time.sleep(.7)
            require(process.wait(timeout=5) == 0, "Lifecycle worker failed; inspect lifecycle-world-latest.jsonl")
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
                require(time.monotonic() < deadline, "Lifecycle disconnect left orphans")
                time.sleep(.25)
            npc.write(out / "teardown-audit.json", {"zone_sessions": len(status["Zones"]), "mirrors": units["TotalMirroredNpcs"]})
    events = events_at(log_path)
    ledger, summary, runtime = verify_events(events, source, rosters, scales)
    require(witnessed == {(sid, key, g) for sid, key in targets for g in (1, 2)}, "Missing independently observed replacement generation")
    origin, _ = population.source_regions()
    for observation in observations:
        units = {u["UnitId"]: u for u in observation["world"]["Units"]}
        for slot, s in zip(observation["slots"], observation["spawns"]):
            u = units[observation["slots_to_ids"][slot]]
            require(u["OwnerZoneId"] == 179 and u["OwnerInstanceId"] == u["TransformInstanceId"] == 0 and u["IsZoneMirror"] and u["TemplateId"] == s["template_id"], "Observed World lifetime differs")
            require(abs(u["X"]-s["x"]-origin[0]) < .003 and abs(u["Y"]-s["y"]-origin[1]) < .003, "World source pose differs")
    require(npc.worker_sources() == sources and tooling == {str(p): hashlib.sha256(p.read_bytes()).hexdigest() for p in tooling_paths}, "Sources/tooling changed during proof")
    require(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1", "--format", "{{.Id}} {{.Image}}"]).stdout.decode().strip() == world["Id"]+" "+world["Image"], "Private World changed")
    npc.write(out / "world-observations.json", observations)
    npc.write(out / "created-ledger.json", ledger)
    npc.write(manifest, {"passed": True, "schema_version": 1, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "worker_image": image, "world_image": world["Image"],
                        "worker_source_files": sources, "proof_source_files": tooling, "resolved": summary, "runtime": runtime, "independent_target_lifetimes": len(witnessed), "preserved_live_ids": len(stable or ()),
                        "source_group_delay_seconds": 150, "orphans": 0, "combat_or_corpse_or_partial_group_respawn_accepted": False, "timed_activation_accepted": False, "functional_zone_memory_saving_measured": False, "gameplay_ready": False})
    print(json.dumps({"lifecycle_proof": "passed", "resolved": summary, "runtime": runtime, "independent_target_lifetimes": len(witnessed), "preserved_live_ids": len(stable or ()), "gameplay_ready": False}), flush=True)


if __name__ == "__main__":
    main()
