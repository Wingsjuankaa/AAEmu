"""Source-derived initial population: areas, weights, groups and real World IDs.

This is a private no-player lifecycle proof, not accepted AI/collision/respawn.
"""
from __future__ import annotations

import collections
import datetime as dt
import hashlib
import json
import math
import re
import sqlite3
import struct
import subprocess
import time

import RunAa10ZoneGoPopulationProof as population
import RunAa10ZoneGoNpcProof as npc

ROOT, REPO = npc.ROOT, npc.REPO
OUT = ROOT / "artifacts/zonego/birth"
require = population.require


def f32(value):
    return struct.unpack("<f", struct.pack("<f", value))[0]


def source_scene():
    raw = population.SOURCE.read_bytes()
    require(hashlib.sha256(raw).hexdigest() == population.SOURCE_SHA, "Scene changed")
    result = {}
    for block in re.split(r"(?m)^spawner\r?$", raw.decode("utf-8"))[1:]:
        def scalar(name):
            return re.search(r"(?m)^    " + name + r" ([^\r\n]+)", block)[1]
        def vector(text):
            return tuple(f32(float(x)) for x in re.fullmatch(r"\( x ([^,]+), y ([^,]+), z ([^)]+) \)", text).groups())
        sid = int(scalar("spawnerId"))
        points = [(vector(p), f32(float(h))) for p, h in re.findall(r"(?m)^            pos ([^\r\n]+)\r?\n            zRot ([^\r\n]+)", block)]
        triangles = [(vector(a), vector(b), vector(c), f32(float(rate))) for a,b,c,rate in re.findall(
            r"(?m)^            v1 ([^\r\n]+)\r?\n            v2 ([^\r\n]+)\r?\n            v3 ([^\r\n]+)\r?\n            areaRate ([^\r\n]+)", block)]
        require(sid not in result, "Duplicate placement")
        result[sid] = {"type": int(scalar("spawnerType")), "area": scalar("spawnAreaType") == "area", "points": points, "triangles": triangles}
    return result


def verify_plan(go):
    source = source_scene()
    plan = go["Plan"]
    require(go["SceneCanonicalSHA256"] == "719185b8b5d91ab77728b2ec73d96495391630ec30f97f9bdf76a934adf0041f", "Scene projection differs")
    db = sqlite3.connect((ROOT / "data/sqlite/authoritative/game_decrypted.sqlite3").as_uri() + "?mode=ro&immutable=1", uri=True)
    db.row_factory = sqlite3.Row
    expected = {}
    decisions = {}
    groups = {}
    units_by_id = collections.defaultdict(list)
    for u in plan["Units"]:
        units_by_id[u["SpawnerID"]].append(u)
    try:
        for sid, scene in source.items():
            template = dict(db.execute("SELECT * FROM npc_spawners WHERE id=?", (scene["type"],)).fetchone())
            members = [dict(x) for x in db.execute("SELECT * FROM npc_spawner_npcs WHERE npc_spawner_id=? ORDER BY id", (scene["type"],))]
            require(template["activation_state"] in ("t", "f"), "Unknown source activation")
            reason = "activation_signal_pending" if template["activation_state"] == "f" else (
                "timed_lifecycle_pending" if any(template[k] != 0 for k in ("startTime", "endTime", "destroyTime")) else "eligible")
            decisions[sid] = reason
            if reason != "eligible":
                require(not units_by_id[sid], "Excluded placement was activated")
                continue
            require(len(units_by_id[sid]) == template["maxPopulation"], "Population units differ from source maximum")
            expected[sid] = template["maxPopulation"]
            weights = [f32(m["weight"]) for m in members]
            total_weight = 0.0
            for w in weights:
                total_weight = f32(total_weight + w)
            normalized = [f32(w / total_weight) for w in weights]
            counts = [0] * len(members)
            for n,u in enumerate(units_by_id[sid]):
                require(0 <= u["Member"] < len(members), "Invented member index")
                if n:
                    best,score = 0,2**-126
                    for i,w in enumerate(normalized):
                        deficit = f32(w - f32(counts[i] / n))
                        if score < deficit:
                            best,score = i,deficit
                    require(u["Member"] == best, "Member deficit balancing differs")
                member = members[u["Member"]]
                counts[u["Member"]] += 1
                require(u["Area"] == scene["area"] and member["weight"] > 0, "Source member/geometry kind differs")
                anchor = u["Anchor"]
                if scene["area"]:
                    require(u["Point"] == 0 and 0 <= u["Triangle"] < len(scene["triangles"]), "Triangle index differs")
                    a,b,c,rate = scene["triangles"][u["Triangle"]]
                    w = u["Barycentric"]
                    require(all(0 <= v <= 1 for v in w) and abs(sum(w)-1) < 1e-6 and rate >= 0, "Invalid triangle sample")
                    projected = [a[i]*w[0]+b[i]*w[1]+c[i]*w[2] for i in range(3)]
                    require(max(abs(anchor[i]-projected[i]) for i in range(3)) < .0005, "Anchor left source triangle")
                    angle = u["Heading"] * 180 / math.pi
                    require(0 <= round(angle) < 360 and abs(angle-round(angle)) < .0001, "Area heading differs from integer-degree policy")
                else:
                    require(u["Triangle"] == 0 and 0 <= u["Point"] < len(scene["points"]), "Point index differs")
                    point,heading = scene["points"][u["Point"]]
                    require(struct.pack("<4f", *anchor,u["Heading"]) == struct.pack("<4f", *point,heading), "Point candidate changed")
                if member["member_type"] == "NpcGroup":
                    roster = [dict(x) for x in db.execute("SELECT * FROM npc_group_members WHERE npc_group_id=? ORDER BY id", (member["member_id"],))]
                    moving = [i for i,m in enumerate(roster) if m["is_move_leader"] == "t"]
                    require(len(moving) == 1 and u["MoveLeader"] == moving[0], "Move leader differs")
                    require(u["GroupType"] == member["member_id"] and u["GroupID"] > 0 and u["GroupID"] not in groups, "Group identity collision")
                    groups[u["GroupID"]] = member["member_id"]
                    reference = roster[moving[0]]
                    positions = []
                    for m in roster:
                        dx = m["formation_offset_x"] - reference["formation_offset_x"]
                        dy = m["formation_offset_y"] - reference["formation_offset_y"]
                        positions.append((m["npc_id"], [anchor[0]+dx*math.cos(u["Heading"])-dy*math.sin(u["Heading"]),
                            anchor[1]+dx*math.sin(u["Heading"])+dy*math.cos(u["Heading"]),
                            anchor[2]+m["formation_offset_z"]-reference["formation_offset_z"]]))
                else:
                    require(member["member_type"] == "Npc" and u["GroupType"] == u["GroupID"] == 0, "Unknown/guessed group binding")
                    positions = [(member["member_id"],anchor)]
                require(u["Requests"] == len(positions), "Group children lost or polygon vertices became actors")
                for child,(template_id,position) in enumerate(positions):
                    slot = u["FirstRequest"] + child
                    s = plan["Spawns"][slot]
                    require(s["spawner_id"] == sid and s["spawner_type"] == scene["type"] and s["template_id"] == template_id, "Birth catalog join differs")
                    require((s["member_index"],s["part_index"],s["table_index"]) == (u["Member"],u["Point"],u["Triangle"]), "Birth wire indices differ")
                    require((s["group_type"],s["group_id"],s["group_member_index"]) == (u["GroupType"],u["GroupID"],child if u["GroupType"] else 0), "Group child context differs")
                    scale = db.execute("SELECT scale FROM npcs WHERE id=?", (template_id,)).fetchone()[0]
                    require(struct.pack("<2f",s["scale"],s["heading"]) == struct.pack("<2f",scale,u["Heading"]), "Birth scale/heading differs")
                    require(max(abs(s[k]-position[i]) for i,k in enumerate(("x","y","z"))) < .0005, "Formation/source position differs")
    finally:
        db.close()
    require({d["SpawnerID"]:d["Reason"] for d in plan["Decisions"]} == decisions, "Placement decision ledger differs")
    ordered = 0
    for u in plan["Units"]:
        require(u["FirstRequest"] == ordered, "Birth occurrence ranges overlap or omit actors")
        ordered += u["Requests"]
    require(ordered == len(plan["Spawns"]) == 527 and len(expected) == 312 and sum(expected.values()) == 485 and len(groups) == 19, "Full static birth coverage changed")
    require(plan["Summary"]["Actors"] == ordered and plan["Summary"]["PopulationUnits"] == 485 and plan["Summary"]["GroupInstances"] == 19, "Summary differs from source ledger")
    npc.write(OUT / "source-reference.json", {"all_329_placements_classified": True, "static_placements": len(expected), "population_units": 485,
              "actor_requests": ordered, "group_instances": len(groups), "source_field_projection_sha256": go["SceneCanonicalSHA256"],
              "native_rng_or_floor_parity": False, "ai_implemented": False})


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"] and world["State"]["Running"]
            and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL
            and world["Config"]["Labels"].get("com.docker.compose.project") == "aaemu10-zonego-lab"
            and not world["HostConfig"]["PortBindings"], "Private lab identity/isolation differs")
    before = npc.status()
    require(before["PlayerCount"] == 0 and not before["Zones"] and npc.observe_units()["TotalMirroredNpcs"] == 0, "Private World in use or orphaned")
    sources = npc.worker_sources()
    with (OUT / "image-build-latest.log").open("wb") as log:
        for target,tag in [("population-inspector","aaemu10-zonego:population-lab"),("worker","aaemu10-zonego:lab")]:
            result = subprocess.run(["docker","build","--pull=false","--network=none","--target",target,"-t",tag,str(REPO / "AAEmu.ZoneGo")], stdout=log, stderr=subprocess.STDOUT, timeout=180)
            require(result.returncode == 0, "Birth image build failed")
    require(npc.worker_sources() == sources, "Worker source changed during build")
    common = ["docker","run","--rm","--pull","never","--read-only","--cap-drop","ALL","--security-opt","no-new-privileges","--pids-limit","64","--cpus","2","--memory","128m",
              "-v",str(population.SOURCE)+":/data/npc_spawners.g:ro","-v",str(npc.CATALOG)+":/data/catalog.zgpack:ro"]
    inspector = common + ["--network","none","aaemu10-zonego:population-lab","--scene","/data/npc_spawners.g","--scene-sha256",population.SOURCE_SHA,"--catalog","/data/catalog.zgpack","--catalog-sha256",npc.CATALOG_SHA,"--seed","179"]
    ordinary = json.loads(npc.command(inspector).stdout)
    population.verify_scene(ordinary)
    go = json.loads(npc.command(inspector+["--initial-birth"]).stdout)
    npc.write(OUT / "go-plan.json",go)
    verify_plan(go)
    path = npc.PROFILE / "go-birth.json"
    npc.write(path,{"profile":"world-npc-birth-lab-v1","world_endpoint":"world:1240","retire_after_seconds":25,
                   "catalog":{"path":"/data/catalog.zgpack","sha256":npc.CATALOG_SHA},"zones":[{"zone_id":179,"instance_id":0,
                   "placement_scene":{"path":"/data/npc_spawners.g","sha256":population.SOURCE_SHA,"seed":179}}]})
    image = npc.command(["docker","image","inspect","aaemu10-zonego:lab","--format","{{.Id}}"]).stdout.decode().strip()
    name = "aaemu10-zonego-birth-proof"
    require(not npc.command(["docker","ps","-aq","--filter","name=^/"+name+"$"]).stdout.strip(), "Birth proof already active")
    args = common + ["--name",name,"--label","aaemu.task=zonego","--network","aaemu10-zonego-lab_default","-v",str(path)+":/config/birth.json:ro",image,"--lab-world-config","/config/birth.json","--run-seconds","40"]
    maximum,empty,poses = 0,False,None
    with (OUT / "birth-world-latest.jsonl").open("wb") as log:
        process = subprocess.Popen(args,stdout=log,stderr=subprocess.STDOUT,**({"creationflags":subprocess.CREATE_NO_WINDOW} if hasattr(subprocess,"CREATE_NO_WINDOW") else {}))
        print(json.dumps({"owned_container":name,"proof_process":process.pid}),flush=True)
        try:
            deadline = time.monotonic()+55
            while process.poll() is None and time.monotonic()<deadline:
                status = npc.status()
                require(status["PlayerCount"]==0,"Unexpected player")
                if status["Zones"]:
                    require(len(status["Zones"])==1 and status["Zones"][0]["ZoneId"]==179 and status["Zones"][0]["State"]=="Joined","Unexpected owner/state")
                    count = status["Zones"][0]["UnitCount"]
                    if count>maximum:
                        maximum=count;poses=npc.observe_units();npc.write(OUT / "world-populated.json",poses)
                    if maximum and count==0:empty=True
                time.sleep(.5)
            code=process.wait(timeout=5)
            require(code==0,f"Birth worker failed ({code}); inspect birth-world-latest.jsonl")
        finally:
            if process.poll() is None:
                own=json.loads(npc.command(["docker","inspect",name]).stdout)[0]
                require(own["Config"]["Labels"].get("aaemu.task")=="zonego","Container ownership differs")
                npc.command(["docker","stop","--timeout","2",name],timeout=10);process.wait(timeout=10)
            deadline=time.monotonic()+10
            while True:
                status,units=npc.status(),npc.observe_units()
                if not status["Zones"] and units["TotalMirroredNpcs"]==0:break
                require(time.monotonic()<deadline,"Birth disconnect left orphan mirrors/session")
                time.sleep(.25)
            npc.write(OUT / "teardown-audit.json",{"zone_sessions":len(status["Zones"]),"mirrors":units["TotalMirroredNpcs"]})
    events=[json.loads(line)["event"] for line in (OUT / "birth-world-latest.jsonl").read_text(encoding="utf-8").splitlines() if line.startswith("{")]
    retired=[e["Entities"] for e in events if e["Kind"]=="npc_lab_retired"]
    require(len(retired)==1,"No explicit retirement")
    result=retired[0]
    require(result["requested"]==527 and result["created"]+result["rejected"]==527 and result["removed"]==result["created"]==maximum>0
            and result["pending"]==result["live"]==0 and empty,"Incomplete/extra birth lifecycle")
    require(poses is not None and len(poses["Units"])==maximum,"Incomplete World observation")
    requests=go["Plan"]["Spawns"];seen=set();created={};rejected=[]
    for e in events:
        if e["Kind"] not in ("npc_snapshot_created","npc_spawn_rejected"):continue
        slot=e["RequestSlot"]
        require(0<=slot<len(requests) and slot not in seen,"Duplicate/invented request occurrence")
        seen.add(slot)
        require(e.get("CreatedSpawn",e.get("RejectedSpawn"))==requests[slot],"Resolved request changed")
        if e["Kind"]=="npc_snapshot_created":
            uid=e["Entities"]["last_id"];require(uid>0 and uid not in created,"Duplicate/invented World ID");created[uid]=(slot,requests[slot])
        else:rejected.append({"slot":slot,"spawn":requests[slot]})
    require(len(seen)==527 and len(created)==maximum and len(rejected)==result["rejected"],"Lost occurrence resolution")
    origin,sectors=population.source_regions();spatial=[]
    for unit in poses["Units"]:
        require(unit["OwnerZoneId"]==179 and unit["OwnerInstanceId"]==unit["TransformInstanceId"]==0 and unit["IsZoneMirror"],"Foreign World NPC")
        slot,s=created.pop(unit["UnitId"])
        require(unit["TemplateId"]==s["template_id"] and abs(s["x"]+origin[0]-unit["X"])<.003 and abs(s["y"]+origin[1]-unit["Y"])<.003,"World birth pose differs from request")
        spatial_zone=sectors.get((int(unit["X"]/64),int(unit["Y"]/64)),0)
        require(spatial_zone>0 and unit["TransformZoneId"]==spatial_zone,"World spatial sector differs")
        if spatial_zone!=179:spatial.append({"slot":slot,"world_unit":unit})
    require(not created,"Accepted World ID missing")
    npc.write(OUT / "world-rejected-requests.json",{"requests":rejected,"reason_code":None})
    npc.write(OUT / "world-spatial-outliers.json",{"world_xml_sha256":population.WORLD_XML_SHA,"outliers":spatial})
    require(npc.command(["docker","inspect","aaemu10-zonego-lab-world-1","--format","{{.Id}} {{.Image}}"]).stdout.decode().strip()==world["Id"]+" "+world["Image"],"Private World changed during proof")
    proof={"schema_version":1,"observed_at_utc":dt.datetime.now(dt.timezone.utc).isoformat(),"source_sha256":population.SOURCE_SHA,"world_image":world["Image"],"worker_image":image,
           "worker_source_files":sources,"summary":go["Plan"]["Summary"],"resolved":result,"world_observed_npcs":maximum,"all_occurrences_and_world_ids_accounted":True,
           "every_world_pose_and_sector_verified":True,"orphan_mirrors":False,"retired_before_disconnect":True,"spatial_outliers":len(spatial),
           "native_rng_floor_collision_or_ai_parity":False,"timed_activation_or_respawn_implemented":False,"functional_zone_memory_saving_measured":False,"gameplay_ready":False}
    npc.write(OUT / "birth-proof-latest.json",proof)
    print(json.dumps({"birth_proof":"passed","requests":527,"world_npcs":maximum,"rejected":result["rejected"],"groups":19,"gameplay_ready":False}),flush=True)


if __name__=="__main__":main()
