"""Exercise simultaneous TCP accepts/closes only on the owned private World.

No Join, ZoneLoaded, player/login messages or published ports. The linked C#
probe tests registry semantics; this proof tests its real transport callbacks.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import re
import sys
import time


def burst():
    from concurrent.futures import ThreadPoolExecutor
    import socket
    import threading

    width, cycles = 16, 8
    for _ in range(cycles):
        barrier = threading.Barrier(width)

        def connect(_):
            with socket.create_connection(("world", 1240), timeout=5):
                barrier.wait(timeout=5)
                time.sleep(.03)

        with ThreadPoolExecutor(max_workers=width) as pool:
            list(pool.map(connect, range(width)))
    print(json.dumps({"tcp_connections": width*cycles, "concurrency": width, "cycles": cycles, "join_messages": 0}), flush=True)


def main():
    import RunAa10ZoneGoNpcProof as npc
    from RunAa10ZoneGoRearmProof import require

    out = npc.ROOT / "artifacts/zonego/session-probe"
    out.mkdir(parents=True, exist_ok=True)
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"] and world["State"]["Running"]
            and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL and not world["HostConfig"]["PortBindings"]
            and world["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab", "Expected isolated owned World")
    state = npc.status()
    require(state["PlayerCount"] == 0 and not state["Zones"] and npc.observe_units()["TotalMirroredNpcs"] == 0, "Private World in use")
    paths = [Path(__file__), npc.REPO / "AAEmu.Commons/Network/Core/Server.cs"]
    sources = {str(p): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
    started = dt.datetime.now(dt.timezone.utc).isoformat()
    image = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
    name = "aaemu10-zonego-session-burst"
    require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip(), "Session burst already active")
    result = npc.command(["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
                          "--network", "aaemu10-zonego-lab_default", "--read-only", "--cap-drop", "ALL",
                          "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "2", "--memory", "128m",
                          "-v", str(Path(__file__))+":/proof.py:ro", image, "python", "-B", "/proof.py", "--burst"], timeout=60)
    report = json.loads(result.stdout)
    require(report == {"tcp_connections": 128, "concurrency": 16, "cycles": 8, "join_messages": 0}, "TCP burst coverage differs")
    deadline = time.monotonic() + 15
    while True:
        actual = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
        require(actual["State"]["Running"] and actual["Id"] == world["Id"] and actual["Image"] == world["Image"], "World exited/restarted during simultaneous accepts")
        log = npc.command(["docker", "logs", "--since", started, "--tail", "5000", world["Id"]]).stdout.decode("utf-8")
        connected = set(re.findall(r"AAEmu\.Commons\.Network\.Core\.Server\|Connect from .* established, session id: ([0-9a-f-]+)", log))
        disconnected = set(re.findall(r"AAEmu\.Commons\.Network\.Core\.Server\|Connect from session id: ([0-9a-f-]+) disconnected", log))
        if len(connected) == 128 and connected == disconnected:
            break
        require(time.monotonic() < deadline, "Missing accept/close callbacks or extra transport peers")
        time.sleep(.15)
    state, units = npc.status(), npc.observe_units()
    require(state["PlayerCount"] == 0 and not state["Zones"] and units["TotalMirroredNpcs"] == 0, "Burst left indexed peers/mirrors")
    require(sources == {str(p): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}, "Session proof sources changed")
    npc.write(out / "tcp-callbacks-latest.json", {"passed": True, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
              "world_image": world["Image"], "world_container": world["Id"], "burst_image": image, "sources": sources,
              **report, "accepted_callbacks": len(connected), "closed_callbacks": len(disconnected),
              "world_restarted_during_proof": False, "zone_sessions": 0, "mirrors": 0, "players": 0})
    print(json.dumps({"real_tcp_session_proof": "passed", **report, "closed_callbacks": len(disconnected), "world_restarted": False}), flush=True)


if __name__ == "__main__":
    if sys.argv[1:] == ["--burst"]:
        burst()
    elif len(sys.argv) == 1:
        main()
    else:
        raise SystemExit("Use no arguments on host")
