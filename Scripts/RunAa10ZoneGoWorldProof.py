"""Bounded integration proof against only the task-owned private World profile."""
from __future__ import annotations

import datetime as dt
import json
from pathlib import Path
import subprocess
import time

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
PROFILE = ROOT / "runtime/zonego-aa10"
OUT = ROOT / "artifacts/zonego/bootstrap"
LABEL = "aaemu10-zonego-lab-v1"


def command(arguments, **kwargs):
    return subprocess.run(arguments, check=True, capture_output=True, **kwargs)


def status():
    result = command(["docker", "run", "--rm", "--pull", "never", "--network", "aaemu10-zonego-lab_default",
                      "--read-only", "--cap-drop", "ALL", "--memory", "64m", "curlimages/curl:8.10.1",
                      "-fsS", "--max-time", "5", "http://world:1280/api/world/zone-manager-status"], timeout=10)
    return json.loads(result.stdout)


def write(name, value):
    (OUT / name).write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def main():
    marker = json.loads((PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    assert marker["profile_id"] == LABEL and not marker["players_allowed"]
    world = json.loads(command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    assert world["State"]["Running"] and world["Config"]["Labels"]["aaemu.profile"] == LABEL
    assert not world["HostConfig"]["PortBindings"], "Lab must not publish player/API ports"
    config = json.loads((PROFILE / "go-bootstrap.json").read_text())
    expected = {(z["zone_id"], z["instance_id"]) for z in config["zones"]}
    assert expected == {(178, 0), (179, 0)}
    before = status()
    assert before["PlayerCount"] == 0 and not before["Zones"], "Private World is already in use"
    OUT.mkdir(parents=True, exist_ok=True)
    write("world-before.json", before)
    name = "aaemu10-zonego-world-proof"
    existing = command(["docker", "ps", "-aq", "--filter", "name=^/" + name + "$"]).stdout.strip()
    assert not existing, "An owned proof is already active; inspect its handle instead of restarting"
    args = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
            "--network", "aaemu10-zonego-lab_default", "--read-only", "--cap-drop", "ALL",
            "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "2", "--memory", "128m",
            "-v", str(PROFILE / "go-bootstrap.json") + ":/config/go-bootstrap.json:ro", "aaemu10-zonego:lab",
            "--lab-world-config", "/config/go-bootstrap.json", "--run-seconds", "30"]
    during = None
    with (OUT / "world-bootstrap-latest.jsonl").open("wb") as log:
        options = {"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}
        process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, **options)
        print(json.dumps({"proof_process": process.pid, "owned_container": name}), flush=True)
        try:
            deadline = time.monotonic() + 20
            while process.poll() is None and time.monotonic() < deadline:
                snapshot = status()
                actual = {(z["ZoneId"], z["InstanceId"]) for z in snapshot["Zones"]}
                if actual == expected and all(z["State"] == "Joined" and z.get("LastHeartbeatAtUtc") for z in snapshot["Zones"]):
                    during = snapshot
                    write("world-during.json", during)
                    break
                time.sleep(0.5)
            if during is None:
                raise RuntimeError("No server-side Joined/heartbeat proof within the observation deadline")
            assert during["PlayerCount"] == 0
            assert all(z.get("LoadedAtUtc") is None and z["UnitCount"] == 0 for z in during["Zones"])
            code = process.wait(timeout=35)
            if code != 0:
                raise RuntimeError(f"Worker integration failed, exit={code}; inspect bounded log")
        finally:
            if process.poll() is None:
                own = json.loads(command(["docker", "inspect", name]).stdout)[0]
                assert own["Config"]["Labels"].get("aaemu.task") == "zonego"
                command(["docker", "stop", "--timeout", "2", name], timeout=10)
                process.wait(timeout=10)
    after = status()
    write("world-after.json", after)
    assert after["PlayerCount"] == 0 and not after["Zones"], "Disconnected peer remains indexed"
    events = [json.loads(line) for line in (OUT / "world-bootstrap-latest.jsonl").read_text().splitlines() if line]
    complete = {r["event"]["ZoneID"]: r["event"]["Bootstrap"] for r in events if r["event"]["Kind"] == "world_bootstrap_complete"}
    assert set(complete) == {178, 179}
    assert all(s["factions"] == 124 and s["relations"] == 2883 and s["complete"] for s in complete.values())
    assert all(s["persistent_spawners"] == 0 for s in complete.values()), "Open-world zones acquired instance persistence"
    assert all(not row["gameplay_ready"] for row in events)
    result = {"schema_version": 1, "profile": "world-bootstrap-lab-v1", "completed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
              "zones": [178, 179], "factions_per_zone": 124, "relations_per_zone": 2883,
              "persistent_spawners_per_zone": 0,
              "server_side_joined_and_heartbeats": True, "clean_disconnect": True,
              "world_has_no_players": True, "gameplay_ready": False, "emitted_zone_loaded": False,
              "full_client_or_db_copies": 0, "production_lifecycle_changed": False}
    write("world-proof-latest.json", result)
    print(json.dumps(result), flush=True)


if __name__ == "__main__":
    main()
