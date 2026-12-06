"""Round-trip all accepted creator/reason unions through the private World lab.

Metadata transport/correlation only: no lifetime, creator-death, aggro or event
execution is accepted. Builds/executables stay in Linux Docker, with no players.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess
import time

from RunAa10ZoneGoRearmProof import proof_sources, read_events, require


def contexts():
    reasons = [{}, {"Type": 1, "Scalar32": 0xfedcba98, "Scalar16": 0x7654}]
    reasons += [{"Type": k, "Scalar32": 0xabcdef01} for k in (2, 4, 9)]
    for typ in (3, 6):
        for kind, count in enumerate((7, 15, 14, 12, 8)):
            action = [kind] + list(range(1, count)) + [0] * (15-count)
            if kind == 2:
                action[12:14] = [1, 0]
            reasons.append({"Type": typ, "CastAction": action, "CastActionBytes": count})
    creators = [{"CharacterID": 0xfedcba9876543210, "Value": 0x0123456789abcdef},
                {"Type": 1, "NPCID": 0xabcdef, "TemplateID": 0x87654321,
                 "OwnerID": 0xfedcba9876543210, "Flag": 0x98}]
    result = []
    for creator in creators:
        for reason in reasons:
            i = len(result)
            result.append({"Creator": creator, "Reason": reason,
                           "TrailingType": (0, -1, 2, 0x12345678)[i % 4],
                           "DespawnOnCreatorDeath": bool(i & 1),
                           "UseSummonerAggroTarget": bool(i & 2),
                           "LifeTime": -0.0 if i == 0 else 120.25 + i})
    return result


def verify_events(events, spawns):
    created = [e for e in events if e["Kind"] == "npc_snapshot_created"]
    require(len(created) == len(spawns), "World did not echo every exact creator/reason/flag/lifetime context")
    require({e["RequestSlot"] for e in created} == set(range(len(spawns))), "Lost/duplicate context slot")
    for e in created:
        require(e["RequestGeneration"] == 1 and e["CreatedSpawn"] == spawns[e["RequestSlot"]], "Context changed placement identity")
    retired = [e["Entities"] for e in events if e["Kind"] == "npc_lab_retired"]
    require(len(retired) == 1, "Missing bounded context retirement")
    summary = retired[0]
    require(summary["requested"] == summary["created"] == summary["removed"] == len(spawns)
            and summary["pending"] == summary["live"] == summary["rejected"] == 0,
            "Context round-trip did not close its actor/pending storage")
    return created, summary


def main():
    # Runtime paths require the canonical checkout depth; pure verifier tests
    # also run in a shallow read-only /src Docker mount.
    import RunAa10ZoneGoNpcProof as npc

    out = npc.ROOT / "artifacts/zonego/contexts"
    out.mkdir(parents=True, exist_ok=True)
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"]
            and world["State"]["Running"] and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL
            and world["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab"
            and not world["HostConfig"]["PortBindings"], "Private lab identity/isolation differs")
    state = npc.status()
    require(state["PlayerCount"] == 0 and not state["Zones"] and npc.observe_units()["TotalMirroredNpcs"] == 0, "Private World in use")
    require(hashlib.sha256(npc.CATALOG.read_bytes()).hexdigest() == npc.CATALOG_SHA, "Catalog identity differs")
    evidence_path = npc.ROOT / "artifacts/zonego/entities/scene-evidence.json"
    evidence = json.loads(evidence_path.read_text())
    zone = next(z for z in evidence["zones"] if z["zone_id"] == 179)
    scene_sha = "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf"
    require(zone["sha256"] == scene_sha and hashlib.sha256(Path(zone["placement_file"]).read_bytes()).hexdigest() == scene_sha,
            "Source scene identity differs")
    spawns = zone["selected"]
    require(len(spawns) == 2 and spawns[0]["spawner_id"] == 100200 and spawns[0]["template_id"] == 8172, "Known source placements differ")
    sources = npc.worker_sources()
    tooling_paths = [__file__, npc.__file__, npc.REPO / "Scripts/RunAa10ZoneGoRearmProof.py",
                     npc.REPO / "Scripts/RunAa10ZoneGoWorldProof.py", npc.REPO / "Scripts/DeployAa10ZoneGoWorldLab.py"]
    tooling = proof_sources(tooling_paths)
    with (out / "image-build-latest.log").open("wb") as log:
        code = subprocess.run(["docker", "build", "--pull=false", "--network=none", "--target", "worker",
                               "-t", "aaemu10-zonego:lab", str(npc.REPO / "AAEmu.ZoneGo")],
                              stdout=log, stderr=subprocess.STDOUT, timeout=180).returncode
        require(code == 0, "Context worker build failed")
    require(npc.worker_sources() == sources, "Worker source changed during build")
    image = npc.command(["docker", "image", "inspect", "aaemu10-zonego:lab", "--format", "{{.Id}}"]).stdout.decode().strip()
    name = "aaemu10-zonego-context-proof"
    require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip(), "Context proof already active")
    cases = contexts()
    rows = []
    for i, context in enumerate(cases):
        config = {"profile": "world-npc-context-lab-v1", "world_endpoint": "world:1240", "retire_after_seconds": 4,
                  "catalog": {"path": "/data/catalog.zgpack", "sha256": npc.CATALOG_SHA},
                  "spawn_context": context, "zones": [{"zone_id": 179, "instance_id": 0, "ambient_spawns": spawns}]}
        config_path = npc.PROFILE / "go-context.json"
        npc.write(config_path, config)
        log_path = out / f"context-{i:02}.jsonl"
        args = ["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
                "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "2", "--memory", "128m",
                "--network", "aaemu10-zonego-lab_default", "-v", str(npc.CATALOG)+":/data/catalog.zgpack:ro",
                "-v", str(config_path)+":/config/context.json:ro", image, "--lab-world-config", "/config/context.json", "--run-seconds", "6"]
        observed = []
        with log_path.open("wb") as log:
            process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT,
                                       **({"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}))
            try:
                deadline = time.monotonic() + 20
                while process.poll() is None and time.monotonic() < deadline:
                    state = npc.status()
                    require(state["PlayerCount"] == 0, "Unexpected player")
                    if state["Zones"]:
                        require(len(state["Zones"]) == 1 and state["Zones"][0]["ZoneId"] == 179
                                and state["Zones"][0]["State"] == "Joined", "Unexpected Zone ownership/state")
                        units = npc.observe_units()
                        if units["Units"]:
                            observed.append(units)
                    time.sleep(.15)
                require(process.wait(timeout=3) == 0, f"Context worker failed: {log_path}")
            finally:
                if process.poll() is None:
                    own = json.loads(npc.command(["docker", "inspect", name]).stdout)[0]
                    require(own["Config"]["Labels"].get("aaemu.task") == "zonego", "Container ownership differs")
                    npc.command(["docker", "stop", "--timeout", "2", name], timeout=10)
                    process.wait(timeout=10)
                deadline = time.monotonic() + 10
                while True:
                    state, units = npc.status(), npc.observe_units()
                    if not state["Zones"] and units["TotalMirroredNpcs"] == 0:
                        break
                    require(time.monotonic() < deadline, "Context disconnect left orphans")
                    time.sleep(.15)
                npc.write(out / "teardown-audit.json", {"zone_sessions": len(state["Zones"]), "mirrors": units["TotalMirroredNpcs"]})
        created, summary = verify_events(read_events(log_path), spawns)
        expected = {e["Entities"]["last_id"]: e["CreatedSpawn"]["template_id"] for e in created}
        witnessed = set()
        for observation in observed:
            for unit in observation["Units"]:
                require(unit["UnitId"] in expected and unit["OwnerZoneId"] == 179 and unit["OwnerInstanceId"] == 0
                        and unit["IsZoneMirror"] and unit["TemplateId"] == expected[unit["UnitId"]], "Foreign/stale context actor")
                witnessed.add(unit["UnitId"])
        require(witnessed == set(expected), "Every context actor must be independently observed at World")
        rows.append({"case": i, "context": context, "resolved": summary, "world_ids": sorted(witnessed), "world_observations": observed})
        print(json.dumps({"context_case": i+1, "of": len(cases), "created_and_retired": len(created), "orphans": 0}), flush=True)
    require(npc.worker_sources() == sources and proof_sources(tooling_paths) == tooling, "Proof sources changed during execution")
    require(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1", "--format", "{{.Id}} {{.Image}}"]).stdout.decode().strip()
            == world["Id"]+" "+world["Image"], "Private World changed")
    npc.write(out / "context-proof-latest.json", {"schema_version": 1, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
              "worker_image": image, "world_image": world["Image"], "worker_source_files": sources, "proof_source_files": tooling,
              "scene_sha256": scene_sha, "scene_evidence_sha256": hashlib.sha256(evidence_path.read_bytes()).hexdigest(),
              "catalog_sha256": npc.CATALOG_SHA, "cases": rows, "roundtrip_cases": len(rows), "created_and_retired": 2*len(rows),
              "orphans": 0, "event_execution_accepted": False, "lifetime_or_creator_death_or_aggro_execution_accepted": False,
              "faction_change_accepted": False, "functional_zone_memory_saving_measured": False, "gameplay_ready": False})
    print(json.dumps({"context_proof": "passed", "roundtrip_cases": len(rows), "created_and_retired": 2*len(rows), "orphans": 0}), flush=True)


if __name__ == "__main__":
    main()
