"""All-placement coverage and ordinary-point population in the private Linux lab."""
from __future__ import annotations

import hashlib
import argparse
import datetime as dt
import json
from pathlib import Path
import re
import sqlite3
import struct
import subprocess
import time
import xml.etree.ElementTree as ET

import RunAa10ZoneGoNpcProof as npc

REPO = npc.REPO
ROOT = npc.ROOT
OUT = ROOT / "artifacts/zonego/population"
SOURCE = ROOT / "zones/retail-zone-server-r575/game/worlds/main_world/level_design/zone/179/zone_server/npc_spawners.g"
SOURCE_SHA = "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf"
WORLD_XML = ROOT / "artifacts/zonego/assets-179/extracted/game/worlds/main_world/world.xml"
WORLD_XML_SHA = "83b94752055ff1750a3af8cb49fd5c57a5ac0afca8a82c419655904e6665005b"


def require(value, message):
    if not value:
        raise RuntimeError(message)


def source_regions():
    """Independent projection of XmlWorldSector / WorldManager.GetZoneId.

    A session owns its registry, whereas Region.AddObject samples spatial ZoneId.
    The two identities can legitimately differ for an outlying authored placement.
    """
    raw = WORLD_XML.read_bytes()
    require(hashlib.sha256(raw).hexdigest() == WORLD_XML_SHA, "World XML identity changed")
    zones = list(ET.fromstring(raw).iter("Zone"))
    owner = next(z for z in zones if z.get("id") == "179")
    origin = tuple(int(owner.get(k)) * 1024 for k in ("originX", "originY"))
    require(origin == (14336, 13312), "Zone origin changed")
    sectors = {}
    for zone in zones:
        for cell in zone.findall("cellList/cell"):
            cx, cy = int(cell.get("x")), int(cell.get("y"))
            for sector in cell.findall("sectorList/sector"):
                sectors[(cx * 16 + int(sector.get("x")), cy * 16 + int(sector.get("y")))] = int(zone.get("id"))
    return origin, sectors


def verify_scene(go):
    """Independent section/regex projection of every source field, plus SQLite joins."""
    raw = SOURCE.read_bytes()
    require(hashlib.sha256(raw).hexdigest() == SOURCE_SHA, "Scene identity changed")
    blocks = re.split(r"(?m)^spawner\r?$", raw.decode("utf-8"))[1:]
    canonical = bytearray(b"ZGSCENE1" + struct.pack("<I", len(blocks)))
    expected = {}
    counts = {"points": 0, "triangles": 0, "paths": 0}
    db = sqlite3.connect((ROOT / "data/sqlite/authoritative/game_decrypted.sqlite3").as_uri() + "?mode=ro&immutable=1", uri=True)
    db.row_factory = sqlite3.Row
    try:
        for block in blocks:
            def scalar(name):
                match = re.search(r"(?m)^    " + name + r" ([^\r\n]+)", block)
                return match[1] if match else None
            def section(name):
                match = re.search(r"(?ms)^    " + name + r"\r?\n(.*?)(?=^    \S|\Z)", block)
                return match[1] if match else ""
            def vector(line):
                match = re.fullmatch(r"\( x ([^,]+), y ([^,]+), z ([^)]+) \)", line)
                require(match is not None, "Unexpected reference vector")
                return tuple(float(x) for x in match.groups())
            sid, stype = int(scalar("spawnerId")), int(scalar("spawnerType"))
            area, roaming = scalar("spawnAreaType") == "area", scalar("roamingArea")
            roaming_bytes = (roaming or "").encode("utf-8")
            canonical.extend(struct.pack("<IIBBI", sid, stype, area, roaming is not None, len(roaming_bytes)) + roaming_bytes)
            points = [(vector(p), float(yaw)) for p, yaw in re.findall(r"(?m)^            pos ([^\r\n]+)\r?\n            zRot ([^\r\n]+)", section("points"))]
            canonical.extend(struct.pack("<I", len(points)))
            for p, yaw in points:
                canonical.extend(struct.pack("<4f", *p, yaw))
            triangles = re.findall(r"(?m)^            v1 ([^\r\n]+)\r?\n            v2 ([^\r\n]+)\r?\n            v3 ([^\r\n]+)\r?\n            areaRate ([^\r\n]+)", section("triInfos"))
            canonical.extend(struct.pack("<I", len(triangles)))
            for a, b, c, rate in triangles:
                canonical.extend(struct.pack("<10f", *vector(a), *vector(b), *vector(c), float(rate)))
            paths = re.findall(r"(?m)^        path \( pathName ([^,]+), pointNo (-?\d+) \)", section("paths"))
            canonical.extend(struct.pack("<I", len(paths)))
            for name, point in paths:
                value = name.encode("utf-8")
                canonical.extend(struct.pack("<I", len(value)) + value + struct.pack("<i", int(point)))
            counts["points"] += len(points); counts["triangles"] += len(triangles); counts["paths"] += len(paths)
            template = db.execute("SELECT * FROM npc_spawners WHERE id=?", (stype,)).fetchone()
            members = db.execute("SELECT * FROM npc_spawner_npcs WHERE npc_spawner_id=? ORDER BY id", (stype,)).fetchall()
            if (not area and len(points) == 1 and template is not None and template["maxPopulation"] == 1 and template["activation_state"] == "t"
                    and all(template[k] == 0 for k in ("startTime", "endTime", "destroyTime")) and len(members) == 1 and members[0]["member_type"] == "Npc" and members[0]["weight"] > 0):
                n = db.execute("SELECT id,scale FROM npcs WHERE id=?", (members[0]["member_id"],)).fetchone()
                require(n is not None and n["scale"] > 0, "Reference eligible template missing")
                expected[sid] = (stype, n["id"], *points[0][0], points[0][1], n["scale"])
    finally:
        db.close()
    require(hashlib.sha256(canonical).hexdigest() == go["SceneCanonicalSHA256"], "Complete source-field projection differs")
    summary = go["Plan"]["Summary"]
    require(summary["Placements"] == len(blocks) == 329 and summary["Eligible"] == len(expected) == 260, "Placement coverage mismatch")
    require((summary["SourcePoints"], summary["SourceTriangles"], summary["SourcePaths"]) == tuple(counts[k] for k in ("points", "triangles", "paths")), "Dropped geometry/path records")
    actual = {s["spawner_id"]: s for s in go["Plan"]["Spawns"]}
    require(actual.keys() == expected.keys(), "Missing/extra ordinary placements")
    for sid, (stype, template, *values) in expected.items():
        s = actual[sid]
        require(s["spawner_type"] == stype and s["template_id"] == template, "Catalog join mismatch")
        require(struct.pack("<5f", *(s[k] for k in ("x", "y", "z", "heading", "scale"))) == struct.pack("<5f", *values), "Source placement/scale differs")
        require(all(s[k] == 0 for k in ("member_index", "part_index", "table_index", "group_type", "group_id", "group_member_index")), "Guessed identity indices")
    npc.write(OUT / "source-reference.json", {"canonical_sha256": hashlib.sha256(canonical).hexdigest(), "placements": len(blocks), **counts, "eligible": len(expected)})


def main(fault_image=None):
    OUT.mkdir(parents=True, exist_ok=True)
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"], "Not the private lab")
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(world["State"]["Running"] and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL
            and world["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab"
            and not world["HostConfig"]["PortBindings"], "Private World identity/isolation differs")
    before = npc.status(); require(before["PlayerCount"] == 0 and not before["Zones"], "Private World already in use")
    baseline = npc.observe_units()["TotalMirroredNpcs"]
    require(baseline == 0, "Private World has orphan mirrors before proof")
    sources = npc.worker_sources()
    with (OUT / "image-build-latest.log").open("wb") as log:
        builds = [("population-inspector", "aaemu10-zonego:population-lab")]
        if fault_image is None:
            builds.append(("worker", "aaemu10-zonego:lab"))
        for target, tag in builds:
            result = subprocess.run(["docker", "build", "--pull=false", "--network=none", "--target", target, "-t", tag, str(REPO / "AAEmu.ZoneGo")], stdout=log, stderr=subprocess.STDOUT, timeout=180)
            require(result.returncode == 0, "Image build failed")
    require(npc.worker_sources() == sources, "Source changed during build")
    static_args = ["docker", "run", "--rm", "--pull", "never", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "2", "--memory", "128m",
                   "-v", str(SOURCE) + ":/data/npc_spawners.g:ro", "-v", str(npc.CATALOG) + ":/data/catalog.zgpack:ro"]
    probe = npc.command(static_args + ["--network", "none", "aaemu10-zonego:population-lab", "--scene", "/data/npc_spawners.g", "--scene-sha256", SOURCE_SHA,
                                      "--catalog", "/data/catalog.zgpack", "--catalog-sha256", npc.CATALOG_SHA, "--seed", "179"]).stdout
    go = json.loads(probe); npc.write(OUT / "go-plan.json", go); verify_scene(go)
    config = {"profile": "world-npc-population-lab-v1", "world_endpoint": "world:1240", "retire_after_seconds": 20,
              "catalog": {"path": "/data/catalog.zgpack", "sha256": npc.CATALOG_SHA}, "zones": [{"zone_id": 179, "instance_id": 0,
              "placement_scene": {"path": "/data/npc_spawners.g", "sha256": SOURCE_SHA, "seed": 179}}]}
    path = npc.PROFILE / "go-population.json"; npc.write(path, config)
    image = npc.command(["docker", "image", "inspect", fault_image or "aaemu10-zonego:lab", "--format", "{{.Id}}"]).stdout.decode().strip()
    name = "aaemu10-zonego-population-proof"
    require(not npc.command(["docker", "ps", "-aq", "--filter", "name=^/" + name + "$"]).stdout.strip(), "Proof already running")
    args = static_args + ["--name", name, "--label", "aaemu.task=zonego", "--network", "aaemu10-zonego-lab_default", "-v", str(path) + ":/config/population.json:ro", image,
                          "--lab-world-config", "/config/population.json", "--run-seconds", "30"]
    maximum = 0; empty_before_disconnect = False; poses = None
    with (OUT / "population-world-latest.jsonl").open("wb") as log:
        process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, **({"creationflags": subprocess.CREATE_NO_WINDOW} if hasattr(subprocess, "CREATE_NO_WINDOW") else {}))
        print(json.dumps({"owned_container": name, "proof_process": process.pid}), flush=True)
        try:
            deadline = time.monotonic() + 45
            while process.poll() is None and time.monotonic() < deadline:
                status = npc.status(); require(status["PlayerCount"] == 0, "Unexpected player")
                if status["Zones"]:
                    require(len(status["Zones"]) == 1 and status["Zones"][0]["ZoneId"] == 179 and status["Zones"][0]["State"] == "Joined", "Unexpected owner/state")
                    count = status["Zones"][0]["UnitCount"]
                    if count > maximum:
                        maximum = count; poses = npc.observe_units(); npc.write(OUT / "world-populated.json", poses)
                    if maximum and count == 0:
                        empty_before_disconnect = True
                time.sleep(.25)
            code = process.wait(timeout=5)
            if fault_image is None:
                require(code == 0, f"Population worker failed ({code}); inspect population-world-latest.jsonl")
        finally:
            if process.poll() is None:
                own = json.loads(npc.command(["docker", "inspect", name]).stdout)[0]
                require(own["Config"]["Labels"].get("aaemu.task") == "zonego", "Container ownership mismatch")
                npc.command(["docker", "stop", "--timeout", "2", name], timeout=10); process.wait(timeout=10)
            audit_deadline = time.monotonic() + 10
            while True:
                after_status, after_units = npc.status(), npc.observe_units()
                if not after_status["Zones"] and after_units["TotalMirroredNpcs"] == baseline:
                    break
                require(time.monotonic() < audit_deadline, "Failed disconnect left a session or orphan mirrors")
                time.sleep(.25)
            npc.write(OUT / "teardown-audit.json", {"zone_sessions": len(after_status["Zones"]), "mirrors": after_units["TotalMirroredNpcs"], "expected_mirrors": baseline})
    after = npc.status(); require(not after["Zones"] and after["PlayerCount"] == 0 and npc.observe_units()["TotalMirroredNpcs"] == baseline, "Orphan session/mirror")
    require(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1", "--format", "{{.Id}} {{.Image}}"]).stdout.decode().strip()
            == world["Id"] + " " + world["Image"], "Private World changed during proof")
    lines = (OUT / "population-world-latest.jsonl").read_text(encoding="utf-8").splitlines()
    events = [json.loads(line)["event"] for line in lines if line.startswith("{")]
    if fault_image is not None:
        require(code != 0 and any("full item in NPC slot 27" in line for line in lines), "Fault image did not reproduce the intended decoder boundary")
        last = events[-1]["Entities"]
        require(last["created"] > 0 and last["pending"] > 0, "No partially consumed burst to audit")
        npc.write(OUT / "disconnect-proof-latest.json", {"fault_image": image, "world_image": npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1", "--format", "{{.Image}}"]).stdout.decode().strip(),
                  "last_worker_state": last, "orphan_mirrors": False, "zone_sessions": 0, "original_failure_reproduced": True})
        (OUT / "verified-fault-disconnect.jsonl").write_text("\n".join(lines)+"\n", encoding="utf-8")
        print(json.dumps({"disconnect_fault_proof": "passed", "decoded_before_failure": last["created"], "pending_before_failure": last["pending"], "orphan_mirrors": 0}), flush=True)
        return
    retired = [e["Entities"] for e in events if e["Kind"] == "npc_lab_retired"]
    require(len(retired) == 1, "No explicit retirement")
    result = retired[0]
    require(result["requested"] == 260 and result["created"] + result["rejected"] == 260 and maximum == result["created"] > 0, "Unresolved/extra population requests")
    require(empty_before_disconnect and result["removed"] == result["created"] and result["live"] == result["pending"] == 0, "Incomplete retirement")
    require(poses is not None and len(poses["Units"]) == maximum, "Missing authoritative poses")
    rejected = [e["RejectedSpawn"] for e in events if e["Kind"] == "npc_spawn_rejected"]
    requests = {s["spawner_id"]: s for s in go["Plan"]["Spawns"]}
    require(len(rejected) == result["rejected"] and len({s["spawner_id"] for s in rejected}) == len(rejected), "Rejection ledger lost/duplicated identity")
    for s in rejected:
        require(requests.pop(s["spawner_id"], None) == s, "Rejected request differs from source plan")
    origin, sectors = source_regions()
    spatial_outliers = []
    for unit in poses["Units"]:
        require(unit["OwnerZoneId"] == 179 and unit["OwnerInstanceId"] == unit["TransformInstanceId"] == 0
                and unit["IsZoneMirror"] and unit["UnitId"] > 0, "Foreign World unit in population")
        matches = [sid for sid, s in requests.items() if s["template_id"] == unit["TemplateId"]
                   and abs(s["x"] + origin[0] - unit["X"]) < .003 and abs(s["y"] + origin[1] - unit["Y"]) < .003]
        require(len(matches) == 1, "World pose cannot be uniquely joined to its accepted source placement")
        expected_zone = sectors.get((int(unit["X"] / 64), int(unit["Y"] / 64)), 0)
        require(expected_zone > 0 and unit["TransformZoneId"] == expected_zone, "World spatial Zone differs from source sector map")
        source = requests.pop(matches[0])
        if expected_zone != 179:
            spatial_outliers.append({"placement": source, "world_unit": unit, "source_sector_zone": expected_zone})
    require(not requests, "Accepted placement missing from World observation")
    npc.write(OUT / "world-rejected-requests.json", {"requests": rejected, "reason_code": None,
              "note": "WZNpcSpawnFailed echoes the request only; live World gates remain authoritative"})
    npc.write(OUT / "world-spatial-outliers.json", {"world_xml_sha256": WORLD_XML_SHA, "outliers": spatial_outliers,
              "authoring_intent_accepted": False, "owner_unchanged": True})
    proof = {"observed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "source_sha256": SOURCE_SHA,
             "world_image": world["Image"], "world_container": world["Id"],
             "worker_image": image, "worker_source_files": sources, "scene_summary": go["Plan"]["Summary"],
             "world_observed_npcs": maximum, "resolved": result, "retired_before_disconnect": True, "orphan_mirrors": False,
             "every_world_pose_joined_to_source": True, "rejected_request_identities_preserved": True,
             "world_spatial_sectors_verified": True, "world_xml_sha256": WORLD_XML_SHA, "spatial_outliers": len(spatial_outliers),
             "native_population_equivalence": False, "ai_or_collision_accepted": False, "functional_zone_memory_saving_measured": False, "gameplay_ready": False}
    npc.write(OUT / "population-proof-latest.json", proof)
    print(json.dumps({"population_proof": "passed", "source_placements": 329, "eligible_requests": 260, "world_npcs": maximum, "rejected": result["rejected"]}), flush=True)


if __name__ == "__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fault-image", help="explicit immutable image that rejects slot 27, for disconnect regression")
    main(parser.parse_args().fault_image)
