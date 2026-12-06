"""Controlled WZ clock drives real private-World NPC lifecycle, without changing World time.

The clock proxy is test input, explicitly not a capture of native timing or a
mutation of the actual TimeManager. NPC requests/replies and API observations
use the real unchanged private World. No Login, players or published ports.
"""
from __future__ import annotations

import datetime as dt
import contextlib
import hashlib
import json
from pathlib import Path
import subprocess
import time

PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"


def require(value, message):
    if not value:
        raise RuntimeError(message)


def atomic_json(path, value):
    temporary = path.with_name(path.name+".tmp")
    temporary.write_text(json.dumps(value)+"\n", encoding="utf-8")
    temporary.replace(path)


def controlled_world_config(raw):
    config = json.loads(raw)
    require(config.get("GameContentRoot") == "/app/game" and config.get("ZoneGameDataRoot") == "/native-game"
            and not config.get("ZoneHost", {}).get("Enabled", True), "Private World configuration differs")
    require(config.get("NpcScheduleGate", {}).get("Enabled", True), "World gate was already disabled")
    config["NpcScheduleGate"] = {**config.get("NpcScheduleGate", {}), "Enabled": False}
    return (json.dumps(config, indent=2)+"\n").encode()


@contextlib.contextmanager
def private_world_gate_override():
    """Controlled-clock input must not compete with the unchanged World clock.

    Disable the existing calendar/ToD gate only on the owned, drained private
    World, then restore its exact configuration bytes and restart in finally.
    This is explicitly not acceptance of calendar integration or native parity.
    """
    import RunAa10ZoneGoNpcProof as npc
    name = "aaemu10-zonego-lab-world-1"
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"], "Private profile differs")
    info = json.loads(npc.command(["docker", "inspect", name]).stdout)[0]
    require(info["State"]["Running"] and info["Config"]["Labels"].get("aaemu.profile") == npc.LABEL
            and info["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab"
            and not info["HostConfig"]["PortBindings"], "World identity/isolation differs")
    require(json.loads(npc.command(["docker", "network", "inspect", "aaemu10-zonego-lab_default"]).stdout)[0]["Internal"], "Private network differs")
    require(npc.status()["PlayerCount"] == 0 and not npc.status()["Zones"] and npc.observe_units()["TotalMirroredNpcs"] == 0, "Private World in use")
    path = npc.PROFILE / "world/Config.json"
    raw = path.read_bytes()
    require(npc.command(["docker", "exec", name, "cat", "/app/Config.json"]).stdout == raw, "World mount differs")
    override = controlled_world_config(raw)
    out = npc.ROOT / "artifacts/zonego/temporal"
    out.mkdir(parents=True, exist_ok=True)
    audit = {"world_image": info["Image"], "normal_config_sha256": hashlib.sha256(raw).hexdigest(),
             "controlled_config_sha256": hashlib.sha256(override).hexdigest(), "private_world_schedule_gate_temporarily_disabled": True,
             "production_lifecycle_changed": False, "restored": False}
    # Tiny exact recovery artifact, never a copy of runtime/client/database.
    (out / "world-config-before.json").write_bytes(raw)

    def restart_and_wait(expected):
        npc.command(["docker", "restart", "--time", "5", name], timeout=20)
        deadline = time.monotonic()+180
        while True:
            actual = json.loads(npc.command(["docker", "inspect", name]).stdout)[0]
            require(actual["State"]["Running"] and actual["Image"] == info["Image"]
                    and actual["Id"] == info["Id"], "Private World identity changed")
            try:
                s, u = npc.status(), npc.observe_units()
            except (subprocess.SubprocessError, ValueError):
                require(time.monotonic() < deadline, "Private World startup deadline")
                time.sleep(1)
                continue
            require(s["PlayerCount"] == 0 and not s["Zones"] and u["TotalMirroredNpcs"] == 0, "Private World not drained")
            require(npc.command(["docker", "exec", name, "cat", "/app/Config.json"]).stdout == expected, "Effective World config differs")
            startup = npc.command(["docker", "logs", "--since", actual["State"]["StartedAt"], name]).stdout
            enabled = json.loads(expected).get("NpcScheduleGate", {}).get("Enabled", True)
            require((b"NpcScheduleGate armed" if enabled else b"NpcScheduleGate disabled by configuration") in startup, "World did not apply the expected schedule gate")
            return

    try:
        path.write_bytes(override)
        npc.write(out / "world-gate-override.json", audit)
        restart_and_wait(override)
        print(json.dumps({"private_world_gate": "disabled_for_controlled_clock_only", "restoration_required": True}), flush=True)
        yield
    finally:
        require(path.read_bytes() == override, "Private config was concurrently modified; exact backup retained")
        path.write_bytes(raw)
        restart_and_wait(raw)
        audit["restored"] = True
        audit["normal_gate_startup_observed"] = True
        npc.write(out / "world-gate-override.json", audit)
        print(json.dumps({"private_world_gate": "restored", "normal_config_bytes_restored": True}), flush=True)


def main():
    import RunAa10ZoneGoBirthProof as birth
    import RunAa10ZoneGoNpcProof as npc
    import RunAa10ZoneGoPopulationProof as population
    import RunAa10ZoneGoLifecycleProof as lifecycle

    out = npc.ROOT / "artifacts/zonego/temporal"
    out.mkdir(parents=True, exist_ok=True)
    manifest = out / "temporal-proof-latest.json"
    npc.write(manifest, {"passed": False, "state": "running", "controlled_clock": True, "world_clock_mutated": False})
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"] and world["State"]["Running"] and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL
            and world["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab" and not world["HostConfig"]["PortBindings"], "Private World identity/isolation differs")
    net = "aaemu10-zonego-lab_default"
    require(json.loads(npc.command(["docker", "network", "inspect", net]).stdout)[0]["Internal"], "Lab network is not internal")
    status = npc.status()
    require(status["PlayerCount"] == 0 and not status["Zones"] and npc.observe_units()["TotalMirroredNpcs"] == 0, "Private World in use")
    sources = npc.worker_sources()
    paths = [Path(__file__), Path(__file__).with_name("aa10_zonego_clock_proxy.py"), Path(lifecycle.__file__), Path(birth.__file__), Path(npc.__file__), Path(population.__file__),
             Path(__file__).with_name("RunAa10ZoneGoSpawnScheduleProof.py"), Path(__file__).with_name("RunAa10ZoneGoTimeProof.py")]
    tooling = {str(p): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
    source, rosters, scales = lifecycle.load_source(npc.ROOT, birth.source_scene())
    timed = {sid for sid, d in source.items() if any(d["row"][k] != 0 for k in ("startTime", "endTime", "destroyTime"))}
    inactive = {sid for sid, d in source.items() if d["row"]["activation_state"] == "f"}
    require(len(source) == 329 and len(timed) == 16 and len(inactive) == 1, "Source coverage changed")
    require(all(tuple(source[sid]["row"][k] for k in ("startTime", "endTime", "destroyTime")) == (22., 7., 8.) for sid in timed), "Controlled scenario source window changed")
    targets = {(sid, 0) for sid in timed}
    with (out / "image-build-latest.log").open("wb") as log:
        result = subprocess.run(["docker", "build", "--pull=false", "--network=none", "--target", "worker", "-t", "aaemu10-zonego:lab", str(npc.REPO / "AAEmu.ZoneGo")], stdout=log, stderr=subprocess.STDOUT, timeout=180)
        require(result.returncode == 0, "Temporal image build failed")
    require(sources == npc.worker_sources(), "Source changed during build")
    image = npc.command(["docker", "image", "inspect", "aaemu10-zonego:lab", "--format", "{{.Id}}"]).stdout.decode().strip()
    control = out / "control"
    control.mkdir(exist_ok=True)
    for name in ("ready", "phase-ack.json"):
        (control / name).unlink(missing_ok=True)
    atomic_json(control / "phase.json", {"phase": 0, "hour": 6.})
    proxy, worker = "aaemu10-zonego-hour-proxy", "aaemu10-zonego-temporal-proof"
    for name in (proxy, worker):
        require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip(), "Temporal proof container already exists")
    world_ip = world["NetworkSettings"]["Networks"][net]["IPAddress"]
    common = ["docker", "run", "--rm", "--pull", "never", "--read-only", "--user", "65532:65532", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "64", "--memory", "128m", "--network", net, "--label", "aaemu.task=zonego"]
    process, driver_started = None, False
    observations, phases = [], []
    log_path = out / "temporal-world-latest.jsonl"
    baseline = None
    try:
        npc.command(common + ["-d", "--name", proxy, "--cpus", "1", "-e", "PYTHONDONTWRITEBYTECODE=1", "-v", str(Path(__file__).with_name("aa10_zonego_clock_proxy.py"))+":/driver.py:ro",
                              "-v", str(control)+":/control", PYTHON, "python", "-B", "/driver.py", world_ip])
        driver_started = True
        deadline = time.monotonic()+12
        while not (control / "ready").exists():
            require(time.monotonic() < deadline, "Clock driver did not become ready")
            require(json.loads(npc.command(["docker", "inspect", proxy]).stdout)[0]["State"]["Running"], "Clock driver exited")
            time.sleep(.1)
        driver_info = json.loads(npc.command(["docker", "inspect", proxy]).stdout)[0]
        require(not driver_info["HostConfig"]["PortBindings"], "Driver published a port")
        proxy_ip = driver_info["NetworkSettings"]["Networks"][net]["IPAddress"]
        config = npc.PROFILE / "go-temporal.json"
        npc.write(config, {"profile": "world-scheduled-lifecycle-lab-v1", "world_endpoint": "world:1240", "retire_after_seconds": 75,
                           "lab_unit_retirement": {"after_ms": 45000, "units": [{"spawner_id": 100200, "unit_key": 0}]},
                           "catalog": {"path": "/data/catalog.zgpack", "sha256": npc.CATALOG_SHA},
                           "zones": [{"zone_id": 179, "instance_id": 0, "placement_scene": {"path": "/data/npc_spawners.g", "sha256": population.SOURCE_SHA, "seed": 179}}]})
        args = common + ["--name", worker, "--cpus", "2", "--add-host", "world:"+proxy_ip, "-v", str(population.SOURCE)+":/data/npc_spawners.g:ro", "-v", str(npc.CATALOG)+":/data/catalog.zgpack:ro",
                         "-v", str(config)+":/config/temporal.json:ro", image, "--lab-world-config", "/config/temporal.json", "--run-seconds", "82"]
        with log_path.open("wb") as log:
            process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, **({"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}))
            print(json.dumps({"owned_worker": worker, "owned_clock_driver": proxy, "proof_process": process.pid, "controlled_clock": True, "world_clock_mutated": False}), flush=True)
            started = time.monotonic()

            def observe_until(predicate, description, seconds=10):
                deadline = time.monotonic()+seconds
                while True:
                    require(process.poll() is None, "Temporal worker exited during "+description)
                    s = npc.status()
                    require(s["PlayerCount"] == 0 and (not s["Zones"] or len(s["Zones"]) == 1 and s["Zones"][0]["ZoneId"] == 179 and s["Zones"][0]["State"] == "Joined"), "Unexpected owner/player/state")
                    events = lifecycle.events_at(log_path)
                    units = npc.observe_units()
                    if predicate(events, units):
                        return events, units
                    require(time.monotonic() < deadline, "Missing phase: "+description)
                    time.sleep(.2)

            def states(events, generation):
                current = lifecycle.target_states(events, targets)
                return current if len(current) == len(targets) and all(s["ref"][2] == generation for s in current.values()) else None

            def present(events, units, generation):
                current = states(events, generation)
                ids = {u["UnitId"] for u in units["Units"]}
                return current is not None and all(set(s["ids"].values()).issubset(ids) for s in current.values())

            initial_events, initial = observe_until(lambda e, u: time.monotonic()-started >= 22 and present(e, u, 1), "all 16 night actors and full startup", 35)
            initial_states = states(initial_events, 1)
            initial_ids = {uid for s in initial_states.values() for uid in s["ids"].values()}
            baseline = {u["UnitId"] for u in initial["Units"]}-initial_ids
            require(len(initial_ids) == 16 and len(baseline) == 527, "Unexpected initial night/static population with World gate disabled")
            diagnostic = lifecycle.target_states(initial_events, {(100200, 0)})[(100200, 0)]
            diagnostic_ids = set(diagnostic["ids"].values())
            baseline -= diagnostic_ids
            require(len(baseline) == 526 and len(diagnostic_ids) == 1, "Diagnostic retirement target differs")
            observations.append({"phase": 0, "hour": 6., "target_states": list(initial_states.values()), "world": initial})

            def phase(number, hour):
                atomic_json(control / "phase.json", {"phase": number, "hour": hour})
                deadline = time.monotonic()+10
                while not any(x.get("ClockUpdate", {}).get("Settings", {}).get("Hour") == hour for x in lifecycle.events_at(log_path) if x["Kind"] == "world_clock_updated"):
                    require(process.poll() is None and time.monotonic() < deadline, "Controlled clock input was not applied: "+str(hour))
                    time.sleep(.05)
                phases.append({"phase": number, "hour": hour})
                print(json.dumps({"controlled_phase": number, "hour": hour}), flush=True)

            phase(1, 7.5)
            _, after_end = observe_until(lambda e, u: initial_ids.issubset({x["UnitId"] for x in u["Units"]}), "end preserves actors")
            observations.append({"phase": 1, "hour": 7.5, "world": after_end})
            phase(2, 8.25)
            _, after_destroy = observe_until(lambda e, u: not initial_ids.intersection({x["UnitId"] for x in u["Units"]}) and len([x for x in e if x.get("PopulationNotice", {}).get("Kind") == "population_unit_closed:clock_destroy"]) == 16, "destroy removes night actors")
            require(baseline.issubset({x["UnitId"] for x in after_destroy["Units"]}), "Static actors changed at destroy")
            observations.append({"phase": 2, "hour": 8.25, "world": after_destroy})
            time.sleep(2)
            phase(3, 22.25)
            second_events, second = observe_until(lambda e, u: present(e, u, 2), "night reopens before ordinary delay")
            second_states = states(second_events, 2)
            second_ids = {uid for s in second_states.values() for uid in s["ids"].values()}
            require(baseline.issubset({x["UnitId"] for x in second["Units"]}), "Static actors changed during night recovery")
            for sid in timed:
                closed = next(x["PopulationNotice"] for x in second_events if x.get("PopulationNotice", {}).get("Kind") == "population_unit_closed:clock_destroy" and x["PopulationNotice"]["Ref"]["SpawnerID"] == sid)
                new = second_states[(sid, 0)]["notice"]
                require(0 < new["NowMS"]-closed["NowMS"] < 10000, "Destroy reset did not restore earliest work")
            observations.append({"phase": 3, "hour": 22.25, "target_states": list(second_states.values()), "world": second})
            phase(4, 24.)
            require(time.monotonic()-started < 45, "Literal-24 phase missed diagnostic retirement")
            observe_until(lambda e, u: time.monotonic()-started >= 57 and not diagnostic_ids.intersection({x["UnitId"] for x in u["Units"]}), "diagnostic work due while literal-24 gate is closed", 35)
            phase(5, .25)
            observe_until(lambda e, u: any(x.get("PopulationNotice", {}).get("Kind") == "population_unit_announced" and x["PopulationNotice"].get("GameHour") == .25 and x["PopulationNotice"]["Ref"]["SpawnerID"] not in timed for x in e), "all-day work resumes after literal 24")
            phase(6, 9.25)
            _, final_day = observe_until(lambda e, u: not second_ids.intersection({x["UnitId"] for x in u["Units"]}) and len([x for x in e if x.get("PopulationNotice", {}).get("Kind") == "population_unit_closed:clock_destroy"]) == 32, "second destroy")
            require(baseline.issubset({x["UnitId"] for x in final_day["Units"]}), "Static actors disappeared")
            observations.append({"phase": 6, "hour": 9.25, "world": final_day})
            while process.poll() is None:
                require(time.monotonic()-started < 90, "Temporal worker drain deadline")
                time.sleep(.25)
            require(process.returncode == 0, "Temporal worker failed")
    finally:
        if process is not None and process.poll() is None:
            own = json.loads(npc.command(["docker", "inspect", worker]).stdout)[0]
            require(own["Config"]["Labels"].get("aaemu.task") == "zonego", "Worker ownership differs")
            npc.command(["docker", "stop", "--timeout", "2", worker], timeout=10)
            process.wait(timeout=10)
        if driver_started:
            own = json.loads(npc.command(["docker", "inspect", proxy]).stdout)[0]
            require(own["Config"]["Labels"].get("aaemu.task") == "zonego", "Driver ownership differs")
            (out / "clock-driver.jsonl").write_bytes(npc.command(["docker", "logs", proxy]).stdout)
            npc.command(["docker", "stop", "--timeout", "2", proxy], timeout=10)
        deadline = time.monotonic()+10
        while True:
            status, units = npc.status(), npc.observe_units()
            if not status["Zones"] and units["TotalMirroredNpcs"] == 0:
                break
            require(time.monotonic() < deadline, "Temporal teardown left mirrors/session")
            time.sleep(.25)
        npc.write(out / "teardown-audit.json", {"zone_sessions": len(status["Zones"]), "mirrors": units["TotalMirroredNpcs"]})
    events = lifecycle.events_at(log_path)
    ledger, resolved, runtime = lifecycle.verify_events(events, source, rosters, scales, scheduled=True)
    require(runtime["Placements"] == 329 and runtime["TimedPlacements"] == 16 and runtime["InitiallyInactive"] == 1 and runtime["ClockSeeded"], "Full descriptor/time coverage differs")
    require(not any(n["Ref"]["SpawnerID"] not in timed and n.get("GameHour") == 24 for n in (e.get("PopulationNotice", {}) for e in events) if n.get("Kind") == "population_unit_announced"), "All-day spawned at literal 24")
    driver_events = [json.loads(line) for line in (out / "clock-driver.jsonl").read_text().splitlines() if line.startswith("{")]
    require(not any(x["kind"] == "driver_error" for x in driver_events) and [x["phase"] for x in driver_events if x["kind"] == "controlled_clock_injected"] == list(range(1, 7)), "Clock driver phases/errors differ")
    require(any(x["kind"] == "clock_replaced" and x["opcode"] == 0x55 for x in driver_events), "Actual World clock was not observed/replaced")
    origin, _ = population.source_regions()
    for observation in observations:
        units = {u["UnitId"]: u for u in observation["world"]["Units"]}
        for state in observation.get("target_states", []):
            for slot, s in zip(state["notice"]["Slots"], state["notice"]["Spawns"]):
                u = units[state["ids"][slot]]
                require(u["OwnerZoneId"] == 179 and u["OwnerInstanceId"] == u["TransformInstanceId"] == 0 and u["IsZoneMirror"] and u["TemplateId"] == s["template_id"], "World timed NPC identity differs")
                require(abs(u["X"]-s["x"]-origin[0]) < .003 and abs(u["Y"]-s["y"]-origin[1]) < .003, "World timed pose differs")
    require(sources == npc.worker_sources() and tooling == {str(p): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}, "Sources/tooling changed during temporal proof")
    require(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1", "--format", "{{.Id}} {{.Image}}"]).stdout.decode().strip() == world["Id"]+" "+world["Image"], "Private World changed")
    npc.write(out / "world-observations.json", observations)
    npc.write(out / "created-ledger.json", ledger)
    npc.write(manifest, {"passed": True, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "worker_image": image, "world_image": world["Image"], "worker_source_files": sources, "proof_source_files": tooling,
                        "controlled_clock": True, "world_clock_mutated": False, "world_schedule_gate_disabled_for_controlled_test": True, "calendar_integration_accepted": False, "source_hours_unchanged": True, "phases": phases, "resolved": resolved, "runtime": runtime, "timed_world_lifetimes": 32,
                        "static_world_ids_preserved": len(baseline or ()), "orphans": 0, "native_combat_retirement_exception_accepted": False, "signals_or_partial_group_or_gameplay_accepted": False, "functional_zone_memory_saving_measured": False})
    print(json.dumps({"temporal_proof": "passed", "controlled_clock": True, "world_clock_mutated": False, "timed_world_lifetimes": 32, "resolved": resolved, "runtime": runtime, "gameplay_ready": False}), flush=True)


if __name__ == "__main__":
    import RunAa10ZoneGoNpcProof as npc
    path = npc.ROOT / "artifacts/zonego/temporal/temporal-proof-latest.json"
    try:
        with private_world_gate_override():
            main()
    except BaseException as error:
        if path.exists():
            result = json.loads(path.read_text())
            npc.write(path, {**result, "passed": False, "state": "failed", "error": str(error)})
        raise
    else:
        audit = json.loads((path.parent / "world-gate-override.json").read_text())
        require(audit["restored"], "Private World gate restoration was not verified")
        result = json.loads(path.read_text())
        npc.write(path, {**result, "world_schedule_gate_restored": True})
