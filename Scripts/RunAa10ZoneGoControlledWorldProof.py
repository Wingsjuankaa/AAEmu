"""Cold source-control flags applied to the real private World population.

No open-calendar replay, live spawner signals, protected-state retirement or
ZoneLoaded acceptance. World retains its normal gate and clock throughout.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess
import time

from RunAa10ZoneGoRearmProof import read_events, proof_sources, require


def verify_events(events, policies):
    ledger = {}
    retired = None
    runtime = None
    announced = 0
    for e in events:
        if e["Kind"] in ("npc_snapshot_created", "npc_spawn_rejected"):
            s = e.get("CreatedSpawn", e.get("RejectedSpawn"))
            p = policies[s["spawner_id"]]
            require(p["Initializable"] and p["Active"] and not p["TowerDefense"] and not p["GameSchedule"], "Controlled dormant placement announced")
            if e["Kind"] == "npc_snapshot_created":
                uid = e["Entities"]["last_id"]
                require(uid not in ledger, "Duplicate World identity")
                ledger[uid] = s
        notice = e.get("PopulationNotice")
        if notice and notice["Kind"] == "population_unit_announced":
            announced += 1
            require(policies[notice["Ref"]["SpawnerID"]]["Active"], "Native cold withholding bypassed")
        if e["Kind"] == "npc_lab_retired":
            require(retired is None, "Duplicate retirement")
            retired, runtime = e["Entities"], e["RuntimePopulation"]
    require(retired is not None and ledger and announced > 0, "Missing real controlled population/retirement")
    require(retired["created"] == retired["removed"] == len(ledger) and retired["live"] == retired["pending"] == 0
            and retired["requested"] == retired["created"]+retired["rejected"], "Incomplete controlled drain")
    require(runtime["SourceControlled"] and runtime["Scheduled"] and runtime["ControlWithheldPlacements"] == 32
            and runtime["InitiallyInactive"] == 1 and runtime["Placements"] == 329
            and runtime["FreeSlots"] == runtime["ActorCapacity"] == 544
            and runtime["ReservedUnits"] == runtime["QueuedWakeups"] == 0
            and runtime["AnnouncedUnits"] == runtime["ClosedUnits"], "Source-control pool/state differs")
    return ledger, retired, runtime


def main():
    import RunAa10ZoneGoNpcProof as npc
    import RunAa10ZoneGoPopulationProof as population

    out = npc.ROOT/"artifacts/zonego/controlled-world"
    out.mkdir(parents=True, exist_ok=True)
    control_root = npc.ROOT/"artifacts/zonego/control"
    proof = json.loads((control_root/"control-proof-latest.json").read_text())
    require(proof["passed"] and proof["scene_count"] == 115, "All-scene independent proof required first")
    require(all(hashlib.sha256(Path(p).read_bytes()).hexdigest() == h for p,h in proof["sources"].items()), "Control proof sources stale")
    scene = next(z for z in json.loads((control_root/"go-all-scenes.json").read_text())["Zones"] if z["ZoneID"] == 179)
    policies = {p["SpawnerID"]: p for p in scene["Policies"]}
    require(scene["Summary"]["SchedulePlacements"] == 32 and scene["Summary"]["ActivePlacements"] == 296, "Known source-control set differs")
    marker = json.loads((npc.PROFILE/"profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker","inspect","aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and not marker["players_allowed"] and world["State"]["Running"]
            and world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL and not world["HostConfig"]["PortBindings"], "Private World identity/isolation differs")
    state=npc.status();require(state["PlayerCount"]==0 and not state["Zones"] and npc.observe_units()["TotalMirroredNpcs"]==0,"Private World in use")
    sources=npc.worker_sources()
    tools=[__file__,npc.__file__,population.__file__,npc.REPO/"Scripts/RunAa10ZoneGoRearmProof.py",npc.REPO/"Scripts/DeployAa10ZoneGoWorldLab.py"]
    tooling=proof_sources(tools)
    with (out/"build-latest.log").open("wb") as log:
        subprocess.run(["docker","build","--pull=false","--network=none","--target","worker","-t","aaemu10-zonego:lab",str(npc.REPO/"AAEmu.ZoneGo")],stdout=log,stderr=subprocess.STDOUT,check=True)
    image=npc.command(["docker","image","inspect","aaemu10-zonego:lab","--format","{{.Id}}"]).stdout.decode().strip()
    path=npc.PROFILE/"go-controlled-source.json"
    npc.write(path,{"profile":"world-controlled-source-lifecycle-lab-v1","world_endpoint":"world:1240","retire_after_seconds":24,
                    "catalog":{"path":"/data/catalog.zgpack","sha256":npc.CATALOG_SHA},
                    "source_control":{"path":"/data/control.zgpack","sha256":proof["control_sha256"]},
                    "zones":[{"zone_id":179,"instance_id":0,"placement_scene":{"path":"/data/npc_spawners.g","sha256":population.SOURCE_SHA,"seed":179}}]})
    name="aaemu10-zonego-controlled-world-proof"
    require(not npc.command(["docker","ps","-aq","--filter","name=^/"+name+"$"]).stdout.strip(),"Controlled World proof already active")
    args=["docker","run","--rm","--pull","never","--name",name,"--label","aaemu.task=zonego","--network","aaemu10-zonego-lab_default",
          "--read-only","--cap-drop","ALL","--security-opt","no-new-privileges","--pids-limit","64","--cpus","2","--memory","128m",
          "-v",str(npc.CATALOG)+":/data/catalog.zgpack:ro","-v",str(control_root/"control.zgpack")+":/data/control.zgpack:ro",
          "-v",str(population.SOURCE)+":/data/npc_spawners.g:ro","-v",str(path)+":/config/controlled.json:ro",image,
          "--lab-world-config","/config/controlled.json","--run-seconds","30"]
    observations=[];log_path=out/"worker-latest.jsonl"
    with log_path.open("wb") as log:
        process=subprocess.Popen(args,stdout=log,stderr=subprocess.STDOUT,**({"creationflags":subprocess.CREATE_NO_WINDOW} if hasattr(subprocess,"CREATE_NO_WINDOW") else {}))
        print(json.dumps({"owned_container":name,"proof_process":process.pid,"source_control_withheld":32}),flush=True)
        try:
            deadline=time.monotonic()+50
            while process.poll() is None and time.monotonic()<deadline:
                state=npc.status();require(state["PlayerCount"]==0,"Unexpected player")
                if state["Zones"]:
                    require(len(state["Zones"])==1 and state["Zones"][0]["ZoneId"]==179 and state["Zones"][0]["State"]=="Joined","Unexpected owner/readiness")
                    obs=npc.observe_units()
                    if obs["Units"]:observations.append(obs)
                time.sleep(.2)
            require(process.wait(timeout=5)==0,"Controlled worker failed; inspect worker-latest.jsonl")
        finally:
            if process.poll() is None:
                own=json.loads(npc.command(["docker","inspect",name]).stdout)[0];require(own["Config"]["Labels"].get("aaemu.task")=="zonego","Ownership changed")
                npc.command(["docker","stop","--timeout","2",name],timeout=10);process.wait(timeout=10)
            deadline=time.monotonic()+10
            while True:
                state,units=npc.status(),npc.observe_units()
                if not state["Zones"] and units["TotalMirroredNpcs"]==0:break
                require(time.monotonic()<deadline,"Controlled profile left orphans");time.sleep(.2)
            npc.write(out/"teardown-audit.json",{"zone_sessions":len(state["Zones"]),"mirrors":units["TotalMirroredNpcs"]})
    npc.write(out/"world-observations.json",observations)
    ledger,resolved,runtime=verify_events(read_events(log_path),policies)
    seen=set()
    for obs in observations:
        for u in obs["Units"]:
            require(u["UnitId"] in ledger and u["OwnerZoneId"]==179 and u["OwnerInstanceId"]==0 and u["IsZoneMirror"] and u["TemplateId"]==ledger[u["UnitId"]]["template_id"],"Foreign controlled actor")
            seen.add(u["UnitId"])
    require(seen==set(ledger),"Created actors missing from independent World observations")
    require(npc.worker_sources()==sources and proof_sources(tools)==tooling,"Sources changed during controlled proof")
    require(npc.command(["docker","inspect","aaemu10-zonego-lab-world-1","--format","{{.Id}} {{.Image}}"]).stdout.decode().strip()==world["Id"]+" "+world["Image"],"World changed")
    npc.write(out/"controlled-world-proof-latest.json",{"schema_version":1,"passed":True,"observed_at_utc":dt.datetime.now(dt.timezone.utc).isoformat(),
              "worker_image":image,"world_image":world["Image"],"worker_source_files":sources,"proof_source_files":tooling,
              "control_pack_sha256":proof["control_sha256"],"resolved":resolved,"runtime":runtime,"independently_observed_npcs":len(seen),
              "source_controlled_placements_withheld":32,"orphans":0,"live_signal_or_calendar_execution_accepted":False,
              "gameplay_ready":False,"functional_zone_memory_saving_measured":False})
    npc.write(out/"world-observations.json",observations)
    print(json.dumps({"controlled_world_proof":"passed","resolved":resolved,"runtime":runtime,"observed_npcs":len(seen),"orphans":0}),flush=True)


if __name__=="__main__":main()
