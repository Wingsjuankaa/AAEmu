"""Read real instance bootstrap in the private World; never spawn dungeon actors.

An independent Python TCP peer checks every saved row against read-only retail
source/SQLite. Then two Go sessions consume the same real instance bootstrap.
This is not a proof of persistent actor restoration, death or dungeon gameplay.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import re
import socket
import sqlite3
import struct
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
SQLITE_SHA = "87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f"
ZONE = 241
INSTANCES = (7001, 7002)


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def digest(path):
    with Path(path).open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def source_reference():
    require(digest("/source.sqlite3") == SQLITE_SHA, "Authoritative SQLite identity differs")
    scene = Path("/scene.g").read_bytes()
    rows = []
    placements = 0
    with sqlite3.connect("file:/source.sqlite3?mode=ro&immutable=1", uri=True) as db:
        groups = {r[0] for r in db.execute("SELECT group_id FROM zones WHERE zone_key=?", (ZONE,))}
        require(len(groups) == 1, "Ambiguous or missing authoritative zone group")
        group = next(iter(groups))
        indun = db.execute("SELECT client_driven FROM indun_zones WHERE zone_group_id=?", (group,)).fetchone()
        require(indun is not None and not str(indun[0]).lower().startswith(("t", "1")), "Expected catalog server dungeon")
        instances = [r[0] for r in db.execute("SELECT id FROM instances WHERE target_type='IndunZone' AND target_id=? ORDER BY id", (group,))]
        require(instances, "Missing instance-catalog identity")
        for block in re.split(r"(?m)^spawner\r?\n", scene.decode("utf-8"))[1:]:
            sid = int(re.search(r"spawnerId\s+(\d+)", block)[1])
            tpl = int(re.search(r"spawnerType\s+(\d+)", block)[1])
            placements += 1
            row = db.execute('SELECT save_indun,"maxPopulation",activation_state FROM npc_spawners WHERE id=?', (tpl,)).fetchone()
            if not row or not str(row[0]).lower().startswith(("t", "1")) or row[1] != 1:
                continue
            groups = db.execute("SELECT 1 FROM npc_spawner_npcs WHERE npc_spawner_id=? AND lower(member_type)='npcgroup' LIMIT 1", (tpl,)).fetchone()
            if not groups:
                rows.append([sid, 0, int(str(row[2]).lower().startswith(("t", "1")))])
    require(rows and len({row[0] for row in rows}) == len(rows), "No eligible or duplicate retail placements")
    return {"scene_sha256": hashlib.sha256(scene).hexdigest(), "sqlite_sha256": SQLITE_SHA,
            "placements": placements, "expected_rows": rows,
            "server_instance_source": {"zone_key": ZONE, "zone_group_id": group, "instance_catalog_ids": instances,
                                       "client_driven": False, "classification": "zones.group_id -> indun_zones"}}


def parse_chunk(body):
    require(len(body) >= 2, "Short persistent chunk")
    last, count = body[:2]
    require(last in (0, 1) and count <= 100 and len(body) == 2+9*count and (last or count), "Malformed persistent chunk")
    return last, [list(struct.unpack_from("<IIB", body, 2+9*i)) for i in range(count)]


def verify_rows(actual, expected):
    require(actual == expected, "Persistent rows differ in identity, NPC type, state or source order")


def verify_go_source(events, reference):
    for event in events:
        evidence = event.get("PersistentBootstrap")
        require(evidence and evidence["World"] == reference["world_definition"], "Go source-world identity/mode differs")
        actual = [[r["ID"], r["Type"], r["State"]] for r in evidence["Rows"]]
        verify_rows(actual, reference["expected_rows"])


def read_exact(stream, count, deadline):
    data = bytearray()
    while len(data) < count:
        remaining = deadline-time.monotonic()
        require(remaining > 0, "Independent bootstrap deadline expired")
        stream.settimeout(min(10, remaining))
        part = stream.recv(count-len(data))
        require(part, "World closed during bootstrap")
        data.extend(part)
    return bytes(data)


def wire_probe(expect_empty=False):
    reference = source_reference()
    xml = Path("/world.xml").read_bytes()
    world = ET.fromstring(xml)
    zones = [int(z.get("id")) for z in world.findall("ZoneList/Zone")]
    require(world.tag == "World" and world.get("name") == "instance_hadir_farm" and ZONE in zones, "Source world does not own the proof Zone")
    reference.update(world_xml_sha256=hashlib.sha256(xml).hexdigest(),
                     world_definition={"Name": world.get("name"), "Mode": 2, "XMLInstance": int(world.get("isInstance", "0")), "Zones": len(zones)})
    if expect_empty:
        require(world.get("isInstance") == "0", "Expected exact authored XML exclusion gate")
        reference.update(eligible_rows_without_world_gate=reference["expected_rows"],
                         expected_rows=[], world_xml_sha256=hashlib.sha256(xml).hexdigest(),
                         world_xml_is_instance=0, proof_kind="current-world-xml-exclusion-gate")
    else:
        reference["proof_kind"] = "positive-persistent-bootstrap"
    rows, chunks = [], []
    final = clock = joined = False
    # Explicit laboratory identity, same zero defaults as the accepted Go join.
    body = struct.pack("<IIiIHQIB", 0, 0, ZONE, 0, 0, 0, INSTANCES[0], 0)
    with socket.create_connection(("world", 1240), timeout=10) as stream:
        deadline = time.monotonic()+20
        stream.sendall(struct.pack("<HH", len(body)+2, 0)+body)
        for _ in range(4096):
            length, = struct.unpack("<H", read_exact(stream, 2, deadline))
            require(length >= 2, "Invalid World frame length")
            raw = read_exact(stream, length, deadline)
            opcode, = struct.unpack_from("<H", raw)
            payload = raw[2:]
            if opcode == 0:
                require(len(payload) >= 2 and struct.unpack_from("<H", payload)[0] == 0, "Join rejected")
                joined = True
            if opcode == 5:
                require(not final, "Persistent chunks after final")
                last, chunk = parse_chunk(payload)
                rows.extend(chunk)
                require(len(rows) <= 262144, "Persistent list exceeds bound")
                chunks.append({"last": last, "count": len(chunk), "frame_hex": (struct.pack("<H", length)+raw).hex()})
                final = bool(last)
            if opcode == 0x85:
                require(len(payload) == 4, "Invalid world clock body")
                clock = True
            if joined and final and clock:
                break
        require(joined and final and clock, "Incomplete independent wire bootstrap")
        verify_rows(rows, reference["expected_rows"])
        stream.sendall(struct.pack("<HH", 2, 0x3c))
    print(json.dumps({**reference, "wire_rows_verified": len(rows), "chunks": chunks}), flush=True)


def main(expect_empty=False):
    import RunAa10ZoneGoNpcProof as npc

    out = npc.ROOT / "artifacts/zonego/persistence-world"
    out.mkdir(parents=True, exist_ok=True)
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"], "Expected private no-player profile")
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(world["State"]["Running"] and not world["HostConfig"]["PortBindings"]
            and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL, "Expected owned private World")

    def drained():
        deadline = time.monotonic()+15
        while True:
            state, units = npc.status(), npc.observe_units()
            require(state["PlayerCount"] == 0 and units["TotalMirroredNpcs"] == 0, "World has actors/players")
            if not state["Zones"]:
                return
            require(time.monotonic() < deadline, "World peers did not drain")
            time.sleep(.2)

    def stop_owned(name):
        existing = npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip()
        if existing:
            owned = json.loads(npc.command(["docker", "inspect", name]).stdout)[0]
            require(owned["Config"]["Labels"].get("aaemu.task") == "zonego", "Cleanup found foreign container")
            subprocess.run(["docker", "stop", "--timeout", "2", name], check=False, capture_output=True, timeout=10)

    drained()
    scene = npc.ROOT / "zones/retail-zone-server-r575/game/worlds/instance_hadir_farm/level_design/zone/241/zone_server/npc_spawners.g"
    script = Path(__file__).resolve()
    source_sha = digest(script)
    wire_name = "aaemu10-zonego-persistence-wire"
    require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+wire_name+"$"]).stdout.strip(), "Wire proof already active")
    try:
        arguments = ["docker", "run", "--rm", "--pull", "never", "--name", wire_name, "--label", "aaemu.task=zonego",
                          "--network", "aaemu10-zonego-lab_default",
                          "--read-only", "--cap-drop", "ALL", "--user", "65532", "--memory", "128m", "--cpus", "2",
                          "-v", str(script)+":/proof.py:ro", "-v", str(scene)+":/scene.g:ro",
                          "-v", str(npc.ROOT / "data/sqlite/authoritative/game_decrypted.sqlite3")+":/source.sqlite3:ro"]
        xml = out / "source/extracted/game/worlds/instance_hadir_farm/world.xml"
        manifest = json.loads((out / "source/manifest.json").read_text())
        entry = next(e for e in manifest["records"] if e["entry"] == "game/worlds/instance_hadir_farm/world.xml")
        require(manifest["source_read_only"] and digest(xml) == entry["sha256"], "Sparse XML provenance differs")
        arguments += ["-v", str(xml)+":/world.xml:ro"]
        result = npc.command(arguments + [PYTHON, "python", "-B", "/proof.py", "--wire-empty" if expect_empty else "--wire"], timeout=60)
    except subprocess.CalledProcessError as exc:
        (out / "independent-wire-failed.log").write_bytes(exc.stdout + exc.stderr)
        raise RuntimeError("Independent wire proof failed; inspect " + str(out / "independent-wire-failed.log")) from exc
    finally:
        stop_owned(wire_name)
    reference = json.loads(result.stdout)
    npc.write(out / "independent-wire.json", reference)
    drained()
    config = out / "bootstrap.json"
    zones = [{"zone_id": ZONE, "instance_id": i} for i in INSTANCES]
    if not expect_empty:
        for zone in zones:
            zone["world_definition"] = {"path": "/data/world.xml", "sha256": reference["world_xml_sha256"]}
    npc.write(config, {"profile": "world-bootstrap-lab-v1" if expect_empty else "world-persistent-bootstrap-lab-v1",
                       "world_endpoint": "world:1240", "zones": zones})
    name = "aaemu10-zonego-persistence-world"
    require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/"+name+"$"]).stdout.strip(), "Proof already active")
    worker = npc.command(["docker", "image", "inspect", "aaemu10-zonego:lab", "--format", "{{.Id}}"]).stdout.decode().strip()
    # subprocess.run's deadline bounds the worker. Its own eight-second run ends
    # both peers; AutoRemove removes the container, with explicit fallback below.
    try:
        result = npc.command(["docker", "run", "--rm", "--pull", "never", "--name", name, "--label", "aaemu.task=zonego",
                              "--network", "aaemu10-zonego-lab_default", "--read-only", "--cap-drop", "ALL",
                              "--user", "65532", "--memory", "128m", "--cpus", "2",
                              "-v", str(config)+":/config/bootstrap.json:ro", "-v", str(xml)+":/data/world.xml:ro", worker,
                              "--lab-world-config", "/config/bootstrap.json", "--run-seconds", "8"], timeout=30)
        (out / "worker.jsonl").write_bytes(result.stdout)
    except subprocess.CalledProcessError as exc:
        (out / "worker-failed.jsonl").write_bytes(exc.stdout + exc.stderr)
        raise RuntimeError("Go persistent bootstrap failed; inspect " + str(out / "worker-failed.jsonl")) from exc
    finally:
        stop_owned(name)
    drained()
    events = [json.loads(line) for line in result.stdout.splitlines() if line]
    complete = [row["event"] for row in events if row["event"]["Kind"] == "world_bootstrap_complete"]
    require({(e["ZoneID"], e["InstanceID"]) for e in complete} == {(ZONE, i) for i in INSTANCES} and len(complete) == 2, "Missing Go instance bootstrap")
    require(all(e["Bootstrap"]["complete"] and e["Bootstrap"]["persistent_spawners"] == reference["wire_rows_verified"] for e in complete), "Go persistent row count differs")
    if not expect_empty:
        verify_go_source(complete, reference)
    require(all(not e["gameplay_ready"] for e in events), "Unexpected gameplay capability")
    require(digest(script) == source_sha and digest(scene) == reference["scene_sha256"], "Proof sources changed")
    current = json.loads(npc.command(["docker", "inspect", world["Id"]]).stdout)[0]
    require(current["State"]["Running"] and current["Image"] == world["Image"], "World changed during proof")
    report = {"passed": True, "observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "world_image": world["Image"],
              "worker_image": worker, "script_sha256": source_sha, "scene_sha256": reference["scene_sha256"], "sqlite_sha256": SQLITE_SHA,
              "zone_id": ZONE, "instance_ids": INSTANCES, "persistent_rows_per_instance": reference["wire_rows_verified"],
              "proof_kind": reference["proof_kind"], "eligible_rows_without_world_gate": len(reference.get("eligible_rows_without_world_gate", reference["expected_rows"])),
              "server_instance_source": reference["server_instance_source"],
              "world_definition": reference["world_definition"], "world_xml_sha256": reference["world_xml_sha256"],
              "go_exact_rows_and_native_mode_verified": not expect_empty,
              "positive_persistent_bootstrap_accepted": not expect_empty,
              "independent_wire_verified": True, "go_bootstrap_verified": True, "actor_restoration_accepted": False,
              "zones_after": 0, "mirrors_after": 0, "players": 0, "production_lifecycle_changed": False, "full_copies": 0}
    npc.write(out / "proof-latest.json", report)
    print(json.dumps(report), flush=True)


if __name__ == "__main__":
    if sys.argv[1:] == ["--wire"]:
        wire_probe()
    elif sys.argv[1:] == ["--wire-empty"]:
        wire_probe(expect_empty=True)
    elif sys.argv[1:] == ["--expect-empty"]:
        main(expect_empty=True)
    elif len(sys.argv) == 1:
        main()
    else:
        raise SystemExit("Use no arguments on the host")
