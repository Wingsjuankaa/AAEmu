"""Controlled WZ signal injection over real private-World TCP, in Linux Docker.

The bridge forwards complete World frames and injects current C# writer fixtures;
it is explicit laboratory input, not a claim that World emitted these commands.
No ZoneLoaded, player ports, AI/state-2 exception or other signal branches.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import select
import socket
import struct
import subprocess
import sys
import time

PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
TARGET = 113075


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def write(path, value):
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(value, indent=2)+"\n", encoding="utf-8")
    tmp.replace(path)


def split_frames(buffer):
    result = []
    while len(buffer) >= 2:
        length = struct.unpack_from("<H", buffer)[0]
        require(length >= 2, "Invalid World frame prefix")
        if len(buffer) < length+2:
            break
        result.append(bytes(buffer[:length+2]))
        del buffer[:length+2]
    require(len(buffer) <= 65537, "Bridge receive budget exceeded")
    return result


def bridge():
    out = Path("/out")
    with socket.socket() as listener:
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind(("0.0.0.0", 1240))
        listener.listen(1)
        listener.settimeout(20)
        write(out/"ready.json", {"ready": True})
        client, _ = listener.accept()
        with client, socket.create_connection(("world",1240),timeout=5) as world:
            client.settimeout(5)
            world.settimeout(5)
            pending = bytearray()
            sequence, transferred = 0, 0
            injected = []
            deadline = time.monotonic()+80
            while time.monotonic() < deadline:
                command = out/"command.json"
                if command.exists():
                    require(command.stat().st_size < 4096, "Oversized bridge command")
                    data = json.loads(command.read_text())
                    if data["sequence"] > sequence:
                        require(data["sequence"] == sequence+1 <= 32, "Invalid bridge sequence")
                        frame = bytes.fromhex(data["frame_hex"])
                        require(len(frame) == 37 and struct.unpack_from("<HHI",frame) == (35,0x70,TARGET)
                                and frame[8] in (1,2,4,6), "Unsupported bridge injection")
                        client.sendall(frame)
                        sequence += 1
                        injected.append(data)
                        write(out/"bridge-audit.json", {"injected":injected,"bytes_forwarded":transferred})
                ready, _, _ = select.select([client,world],[],[],.02)
                for source in ready:
                    raw = source.recv(65536)
                    if not raw:
                        require(not pending, "Truncated World frame at bridge EOF")
                        return
                    transferred += len(raw)
                    require(transferred <= 16*1024*1024, "Bridge traffic budget exceeded")
                    if source is client:
                        world.sendall(raw)
                    else:
                        pending.extend(raw)
                        for frame in split_frames(pending):
                            client.sendall(frame)
            raise RuntimeError("Bridge deadline exceeded")


def verify_events(events, injected_codes):
    signals = [e for e in events if e["Kind"] == "spawner_signal_applied"]
    require([e["SpawnerSignal"]["Event"]["Code"] for e in signals] == injected_codes, "Missing/reordered signal execution")
    require([e["SpawnerSignal"]["Plan"]["Disposition"] for e in signals] == ["accepted"]*8+["ignored_disabled"]*2, "Signal dispositions differ")
    require(not signals[1]["SpawnerSignal"]["After"]["Active"] and signals[1]["SpawnerSignal"]["After"]["Reserved"] > 0, "Deactivate lost reservations")
    for at in (3,5):
        s = signals[at]["SpawnerSignal"]
        require(not s["After"]["Active"] and s["After"]["Reserved"] == s["After"]["Queued"] == 0, "Retire did not drain/clear target")
    require(not signals[7]["SpawnerSignal"]["PolicyAfter"]["Enabled"] and signals[7]["SpawnerSignal"]["After"]["Reserved"] > 0, "Event 4 retired target or left handler open")
    retired = [e for e in events if e["Kind"] == "npc_lab_retired"]
    require(len(retired)==1, "Missing final signal population retirement")
    s, r = retired[0]["Entities"], retired[0]["RuntimePopulation"]
    require(s["created"]==s["removed"] and s["live"]==s["pending"]==0 and r["FreeSlots"]==r["ActorCapacity"]
            and r["ReservedUnits"]==r["QueuedWakeups"]==0 and r["AnnouncedUnits"]==r["ClosedUnits"], "Incomplete signal population drain")
    targets = {e["Entities"]["last_id"]:e["CreatedSpawn"] for e in events if e["Kind"]=="npc_snapshot_created" and e["CreatedSpawn"]["spawner_id"]==TARGET}
    require(targets and all(s["template_id"]==13012 and s["group_id"]==0 for s in targets.values()), "Unexpected target population")
    return signals, targets, s, r


def main():
    import RunAa10ZoneGoNpcProof as npc
    import RunAa10ZoneGoPopulationProof as population
    from RunAa10ZoneGoRearmProof import read_events, proof_sources

    out = npc.ROOT/"artifacts/zonego/signal-world"
    out.mkdir(parents=True,exist_ok=True)
    marker = json.loads((npc.PROFILE/"profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker","inspect","aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"]==npc.LABEL and not marker["players_allowed"] and world["State"]["Running"]
            and world["Config"]["Labels"].get("aaemu.profile")==npc.LABEL and not world["HostConfig"]["PortBindings"], "Private World identity/isolation differs")
    require(not npc.status()["Zones"] and npc.status()["PlayerCount"]==0 and npc.observe_units()["TotalMirroredNpcs"]==0,"Private World in use")
    sources = npc.worker_sources()
    tools = proof_sources([__file__,npc.__file__,population.__file__,npc.REPO/"Scripts/RunAa10ZoneGoRearmProof.py",npc.REPO/"Scripts/DeployAa10ZoneGoWorldLab.py"])
    control = npc.ROOT/"artifacts/zonego/control/control.zgpack"
    require(hashlib.sha256(control.read_bytes()).hexdigest()=="2e0883d9504c0c91bd0381f6672d448d7510c758108185962d0af79d4acd6953", "Control pack differs")
    fixture_path = npc.REPO/"AAEmu.ZoneGo/internal/entity/testdata/spawner-event-fixtures.json"
    fixture = json.loads(fixture_path.read_text())
    for path, digest in fixture["source_files"].items():
        require(hashlib.sha256((npc.REPO/path).read_bytes()).hexdigest()==digest,"C# fixture source stale")
    codes = [1,2,1,6,1,6,1,4,6,1]
    injected = [next(f for f in fixture["fixtures"] if f["code"]==code and f["creator_type"]==0 and f["trailing_type"]==0)["frame_hex"] for code in codes]
    with (out/"build-latest.log").open("wb") as log:
        subprocess.run(["docker","build","--pull=false","--network=none","--target","worker","-t","aaemu10-zonego:lab",str(npc.REPO/"AAEmu.ZoneGo")],stdout=log,stderr=subprocess.STDOUT,check=True)
    image = npc.command(["docker","image","inspect","aaemu10-zonego:lab","--format","{{.Id}}"]).stdout.decode().strip()
    config = npc.PROFILE/"go-spawner-signal.json"
    npc.write(config,{"profile":"world-spawner-signal-lab-v1","world_endpoint":"world:1240","retire_after_seconds":40,
              "catalog":{"path":"/data/catalog.zgpack","sha256":npc.CATALOG_SHA},"source_control":{"path":"/data/control.zgpack","sha256":hashlib.sha256(control.read_bytes()).hexdigest()},
              "zones":[{"zone_id":179,"instance_id":0,"placement_scene":{"path":"/data/npc_spawners.g","sha256":population.SOURCE_SHA,"seed":179}}]})
    names = ["aaemu10-zonego-signal-bridge","aaemu10-zonego-signal-world-proof"]
    for name in names:
        require(not npc.command(["docker","ps","-aq","--filter","name=^/"+name+"$"]).stdout.strip(), "Owned signal proof already active")
    for name in ("ready.json","command.json","bridge-audit.json"):
        (out/name).unlink(missing_ok=True)
    base = ["docker","run","--rm","--pull","never","--label","aaemu.task=zonego","--network","aaemu10-zonego-lab_default","--read-only","--cap-drop","ALL","--security-opt","no-new-privileges","--pids-limit","64","--cpus","2","--memory","128m"]
    processes, logs, snapshots = [], [], []
    worker_log = out/"worker-latest.jsonl"
    try:
        def launch(args,path):
            log=path.open("wb");logs.append(log)
            p=subprocess.Popen(args,stdout=log,stderr=subprocess.STDOUT,**({"creationflags":subprocess.CREATE_NO_WINDOW} if hasattr(subprocess,"CREATE_NO_WINDOW") else {}));processes.append(p)
            return p
        proxy = launch(base+["--name",names[0],"-v",str(Path(__file__).resolve())+":/proof.py:ro","-v",str(out)+":/out",PYTHON,"python","-B","/proof.py","--bridge"],out/"bridge-latest.log")
        def wait_until(predicate,timeout=10):
            deadline=time.monotonic()+timeout
            while time.monotonic()<deadline:
                require(proxy.poll() is None,"Signal bridge stopped; inspect bridge-latest.log")
                if predicate(): return
                time.sleep(.1)
            raise RuntimeError("Signal proof observation deadline exceeded")
        wait_until(lambda:(out/"ready.json").exists())
        proxy_info=json.loads(npc.command(["docker","inspect",names[0]]).stdout)[0]
        address=proxy_info["NetworkSettings"]["Networks"]["aaemu10-zonego-lab_default"]["IPAddress"]
        require(address.startswith("10.217.179.") and not proxy_info["HostConfig"]["PortBindings"],"Bridge isolation differs")
        worker=launch(base+["--name",names[1],"--add-host","world:"+address,"-v",str(npc.CATALOG)+":/data/catalog.zgpack:ro","-v",str(control)+":/data/control.zgpack:ro","-v",str(population.SOURCE)+":/data/npc_spawners.g:ro","-v",str(config)+":/config/signal.json:ro",image,"--lab-world-config","/config/signal.json","--run-seconds","46"],worker_log)
        print(json.dumps({"owned_worker":names[1],"owned_bridge":names[0],"worker_process":worker.pid}),flush=True)
        wait_until(lambda:any(e["Kind"]=="population_scheduling_started" for e in read_events(worker_log)))
        target_ids=set()
        births=[]
        for sequence,(code,frame) in enumerate(zip(codes,injected),1):
            write(out/"command.json",{"sequence":sequence,"frame_hex":frame})
            wait_until(lambda:sum(e["Kind"]=="spawner_signal_applied" for e in read_events(worker_log))==sequence)
            event=[e for e in read_events(worker_log) if e["Kind"]=="spawner_signal_applied"][-1]
            if sequence in (1,5,7):
                expected=event["SpawnerSignal"]["After"]["Queued"]
                old=set(target_ids)
                prior_births=set().union(*births)
                def created_and_observed():
                    nonlocal target_ids
                    events=read_events(worker_log)
                    new={e["Entities"]["last_id"] for e in events if e["Kind"]=="npc_snapshot_created" and e["CreatedSpawn"]["spawner_id"]==TARGET}-prior_births
                    if len(new)!=expected or not new:return False
                    obs=npc.observe_units();snapshots.append(obs)
                    if not new.issubset({u["UnitId"] for u in obs["Units"]}):return False
                    target_ids=new
                    return True
                wait_until(created_and_observed)
                require(not old.intersection(target_ids),"Retired target World IDs reused")
                births.append(set(target_ids))
            if sequence in (4,6):
                def target_absent():
                    obs=npc.observe_units();snapshots.append(obs)
                    return not target_ids.intersection(u["UnitId"] for u in obs["Units"])
                wait_until(target_absent)
            if sequence in (2,3,8,9,10):
                time.sleep(.3)
                obs=npc.observe_units();snapshots.append(obs)
                require(target_ids.issubset({u["UnitId"] for u in obs["Units"]}),"Queue control unexpectedly removed live target")
        require(worker.wait(timeout=55)==0,"Signal worker failed; inspect worker-latest.jsonl")
        require(proxy.wait(timeout=8)==0,"Signal bridge failed")
    finally:
        for name,process in reversed(list(zip(names,processes))):
            if process.poll() is None:
                owned=json.loads(npc.command(["docker","inspect",name]).stdout)[0]
                require(owned["Config"]["Labels"].get("aaemu.task")=="zonego","Owned container identity changed")
                npc.command(["docker","stop","--timeout","2",name],timeout=10);process.wait(timeout=10)
        for log in logs:log.close()
        deadline=time.monotonic()+10
        while True:
            state,units=npc.status(),npc.observe_units()
            if not state["Zones"] and units["TotalMirroredNpcs"]==0:break
            require(time.monotonic()<deadline,"Signal proof left peers/mirrors");time.sleep(.2)
        write(out/"teardown-audit.json",{"zone_sessions":len(state["Zones"]),"mirrors":units["TotalMirroredNpcs"],"players":state["PlayerCount"]})
        write(out/"world-observations.json",snapshots)
    events=read_events(worker_log)
    signals,targets,resolved,runtime=verify_events(events,codes)
    require(set(targets)==set().union(*births),"Extra/missing target birth outside authorized waves")
    audit=json.loads((out/"bridge-audit.json").read_text())
    require([c["frame_hex"] for c in audit["injected"]]==injected,"Bridge fixture bytes changed")
    require(npc.worker_sources()==sources and proof_sources(tools)==tools,"Sources changed during signal proof")
    require(npc.command(["docker","inspect","aaemu10-zonego-lab-world-1","--format","{{.Id}} {{.Image}}"]).stdout.decode().strip()==world["Id"]+" "+world["Image"],"World restarted/changed")
    proof={"schema_version":1,"passed":True,"observed_at_utc":dt.datetime.now(dt.timezone.utc).isoformat(),"worker_image":image,"world_image":world["Image"],"worker_source_files":sources,"proof_source_files":tools,
           "fixture_sha256":hashlib.sha256(fixture_path.read_bytes()).hexdigest(),"injected_codes":codes,"injection_is_lab_input_not_world_producer":True,"target_births_observed":len(targets),"resolved":resolved,"runtime":runtime,
           "orphans":0,"all_nine_signal_branches_accepted":False,"protected_state_retirement_accepted":False,"gameplay_ready":False,"functional_zone_memory_saving_measured":False}
    write(out/"signal-world-proof-latest.json",proof)
    print(json.dumps({k:proof[k] for k in ("passed","injected_codes","target_births_observed","resolved","orphans")}),flush=True)


if __name__=="__main__":
    if sys.argv[1:]==["--bridge"]:bridge()
    elif len(sys.argv)==1:main()
    else:raise SystemExit("Use no arguments on host")
