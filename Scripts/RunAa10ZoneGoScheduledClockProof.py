"""Scheduled source population with the actual unmodified private World clock/gate.

Separate from the controlled-clock temporal proof: no proxy, no config writes,
no World restarts. Source window predicates, live mirrors and cleanup are checked.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess
import time


def require(value, message):
    if not value:
        raise RuntimeError(message)


def main():
    import RunAa10ZoneGoBirthProof as birth
    import RunAa10ZoneGoNpcProof as npc
    import RunAa10ZoneGoPopulationProof as population
    import RunAa10ZoneGoLifecycleProof as lifecycle

    name = "aaemu10-zonego-scheduled-clock-proof"
    out = npc.ROOT / "artifacts/zonego/scheduled-clock"
    out.mkdir(parents=True, exist_ok=True)
    manifest = out / "scheduled-clock-proof-latest.json"
    npc.write(manifest, {"passed": False, "state": "running", "controlled_clock": False})
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"] and world["State"]["Running"]
            and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL
            and world["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab"
            and not world["HostConfig"]["PortBindings"], "Private World identity/isolation differs")
    require(json.loads(npc.command(["docker", "network", "inspect", "aaemu10-zonego-lab_default"]).stdout)[0]["Internal"], "Private network differs")
    config_path = npc.PROFILE / "world/Config.json"
    normal = config_path.read_bytes()
    require(json.loads(normal).get("NpcScheduleGate", {}).get("Enabled", True), "World gate must remain enabled")
    require(npc.command(["docker", "exec", "aaemu10-zonego-lab-world-1", "cat", "/app/Config.json"]).stdout == normal, "Mounted World config differs")
    require(npc.status()["PlayerCount"] == 0 and not npc.status()["Zones"] and npc.observe_units()["TotalMirroredNpcs"] == 0, "Private World in use")
    require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip(), "Scheduled clock proof already exists")
    source, rosters, scales = lifecycle.load_source(npc.ROOT, birth.source_scene())
    sources = npc.worker_sources()
    paths = [Path(__file__), Path(lifecycle.__file__), Path(birth.__file__), Path(npc.__file__), Path(population.__file__),
             Path(__file__).with_name("RunAa10ZoneGoSpawnScheduleProof.py"), Path(__file__).with_name("RunAa10ZoneGoTimeProof.py")]
    tooling = {str(p): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
    with (out / "image-build-latest.log").open("wb") as log:
        result = subprocess.run(["docker", "build", "--pull=false", "--network=none", "--target", "worker", "-t", "aaemu10-zonego:lab", str(npc.REPO / "AAEmu.ZoneGo")], stdout=log, stderr=subprocess.STDOUT, timeout=180)
        require(result.returncode == 0, "Scheduled clock image build failed")
    image = npc.command(["docker", "image", "inspect", "aaemu10-zonego:lab", "--format", "{{.Id}}"]).stdout.decode().strip()
    config = npc.PROFILE / "go-scheduled-clock.json"
    npc.write(config, {"profile": "world-scheduled-lifecycle-lab-v1", "world_endpoint": "world:1240", "retire_after_seconds": 28,
                       "catalog": {"path": "/data/catalog.zgpack", "sha256": npc.CATALOG_SHA},
                       "zones": [{"zone_id": 179, "instance_id": 0, "placement_scene": {"path": "/data/npc_spawners.g", "sha256": population.SOURCE_SHA, "seed": 179}}]})
    log_path = out / "scheduled-clock-world-latest.jsonl"
    observations = []
    with log_path.open("wb") as log:
        args = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
                "--pids-limit", "64", "--memory", "128m", "--cpus", "2", "--network", "aaemu10-zonego-lab_default",
                "-v", str(population.SOURCE)+":/data/npc_spawners.g:ro", "-v", str(npc.CATALOG)+":/data/catalog.zgpack:ro", "-v", str(config)+":/config/clock.json:ro",
                image, "--lab-world-config", "/config/clock.json", "--run-seconds", "35"]
        process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, **({"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}))
        print(json.dumps({"owned_worker": name, "proof_process": process.pid, "controlled_clock": False, "world_schedule_gate_enabled": True}), flush=True)
        started = time.monotonic()
        try:
            while process.poll() is None:
                require(time.monotonic()-started < 45, "Scheduled clock worker deadline")
                status = npc.status()
                require(status["PlayerCount"] == 0 and (not status["Zones"] or len(status["Zones"]) == 1 and status["Zones"][0]["ZoneId"] == 179 and status["Zones"][0]["State"] == "Joined"), "Unexpected World owner/player/state")
                if 22 <= time.monotonic()-started < 27 and not observations:
                    events = lifecycle.events_at(log_path)
                    snapshot = npc.observe_units()
                    states = lifecycle.target_states(events, {(sid, key) for sid, d in source.items() for key in range(d["row"]["maxPopulation"])})
                    ids = {u["UnitId"] for u in snapshot["Units"]}
                    require(len(ids) >= 511 and all(uid in ids for s in states.values() for uid in s["ids"].values()), "World source population does not match current lifetimes")
                    observations.append(snapshot)
                time.sleep(.4)
            require(process.returncode == 0 and observations, "Scheduled clock worker failed or missed observation")
        finally:
            if process.poll() is None:
                own = json.loads(npc.command(["docker", "inspect", name]).stdout)[0]
                require(own["Config"]["Labels"].get("aaemu.task") == "zonego", "Worker identity differs")
                npc.command(["docker", "stop", "--timeout", "2", name], timeout=10)
                process.wait(timeout=10)
            deadline = time.monotonic()+10
            while True:
                status, units = npc.status(), npc.observe_units()
                if not status["Zones"] and units["TotalMirroredNpcs"] == 0:
                    break
                require(time.monotonic() < deadline, "Scheduled clock teardown left mirrors/session")
                time.sleep(.25)
            npc.write(out / "teardown-audit.json", {"zone_sessions": 0, "mirrors": 0})
    events = lifecycle.events_at(log_path)
    ledger, resolved, runtime = lifecycle.verify_events(events, source, rosters, scales, scheduled=True)
    samples = [e["Clock"] for e in events if e["Kind"] == "heartbeat_sent" and e.get("Clock", {}).get("SettingsSeeded")]
    require(len(samples) >= 20 and samples[-1]["MonotonicNS"] > samples[0]["MonotonicNS"] and samples[-1]["Hour"] != samples[0]["Hour"], "Actual World game clock did not advance")
    require(runtime["Placements"] == 329 and runtime["TimedPlacements"] == 16 and runtime["InitiallyInactive"] == 1 and runtime["ClockSeeded"], "Clock/source coverage differs")
    require(sources == npc.worker_sources() and tooling == {str(p): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}, "Sources/tooling changed during proof")
    current = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(current["Id"] == world["Id"] and current["Image"] == world["Image"] and current["State"]["StartedAt"] == world["State"]["StartedAt"] and config_path.read_bytes() == normal, "World process/configuration changed")
    npc.write(out / "world-observations.json", observations)
    npc.write(out / "created-ledger.json", ledger)
    result = {"passed": True, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "worker_image": image, "world_image": world["Image"], "worker_source_files": sources, "proof_source_files": tooling,
              "controlled_clock": False, "world_schedule_gate_enabled": True, "world_clock_mutated": False, "world_process_changed": False,
              "sampled_hour_first": samples[0]["Hour"], "sampled_hour_last": samples[-1]["Hour"], "resolved": resolved, "runtime": runtime, "orphans": 0,
              "full_calendar_or_gameplay_accepted": False, "functional_zone_memory_saving_measured": False}
    npc.write(manifest, result)
    print(json.dumps({"scheduled_world_clock_proof": "passed", "resolved": resolved, "hour_first": samples[0]["Hour"], "hour_last": samples[-1]["Hour"], "gameplay_ready": False}), flush=True)


if __name__ == "__main__":
    main()
