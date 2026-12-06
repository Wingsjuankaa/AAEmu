"""Observe a Go clock against real World TCP bytes in the private no-player lab.

Packet capture shares only the worker network namespace. NET_RAW reads packets;
NET_ADMIN enlarges this socket's receive buffer, without changing global sysctls.
It never injects packets. Neither worker nor capture publishes a host port.
"""
from __future__ import annotations

import hashlib
import json
from pathlib import Path
import socket
import struct
import subprocess
import time

ROOT = Path(__file__).resolve().parent.parent.parent.parent
REPO = ROOT / "server/AAEmu"
OUT = ROOT / "artifacts/zonego/clock-world"
GO = "golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
WORKER = "aaemu10-zonego-clock-proof"
CAPTURE = "aaemu10-zonego-clock-capture"


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def write(path, data):
    path.write_text(json.dumps(data, indent=2)+"\n", encoding="utf-8")


def capture():
    # Only this function runs in the capture container. Imports of repository
    # orchestration are avoided by a separate entry path below.
    out = Path("/out")
    target = (out/"world-ip.txt").read_text().strip()
    packets, size = [], 0
    # ETH_P_ALL includes outgoing frames; an ETH_P_IP socket on this Linux
    # namespace observed only ingress, so it could not correlate Join identities.
    sock = socket.socket(socket.AF_PACKET, socket.SOCK_RAW, socket.htons(0x0003))
    sock.setsockopt(socket.SOL_SOCKET, getattr(socket,"SO_RCVBUFFORCE",33), 4*1024*1024)
    buffer_size=sock.getsockopt(socket.SOL_SOCKET,socket.SO_RCVBUF)
    require(buffer_size>=4*1024*1024,"Capture socket receive budget unavailable")
    write(out/"capture-settings.json",{"socket_receive_buffer_bytes":buffer_size,"global_sysctls_changed":False})
    sock.settimeout(.2)
    (out/"capture-ready").touch()
    deadline = time.monotonic()+40
    while time.monotonic()<deadline and not (out/"capture-stop").exists():
        try:
            raw = sock.recv(262144)
        except socket.timeout:
            continue
        if len(raw)<54 or raw[12:14]!=b"\x08\x00": continue
        ip=raw[14:]; ihl=(ip[0]&15)*4
        if ip[9]!=6 or len(ip)<ihl+20: continue
        src,dst=socket.inet_ntoa(ip[12:16]),socket.inet_ntoa(ip[16:20])
        total=struct.unpack_from("!H",ip,2)[0]
        tcp=ip[ihl:total]; a,b,seq=struct.unpack_from("!HHI",tcp)
        header=(tcp[12]>>4)*4
        if not ((src==target and a==1240) or (dst==target and b==1240)): continue
        payload=tcp[header:]
        if not payload: continue
        size+=len(payload)
        require(size<=4*1024*1024,"Capture exceeded 4 MiB budget")
        packets.append({"flow":[src,a,dst,b],"seq":seq,"hex":payload.hex()})
    sock.close()
    write(out/"capture.json",packets)


def frames(segments):
    base=segments[0]["seq"]
    stream=bytearray()
    for s in sorted(segments,key=lambda s:(s["seq"]-base)&0xffffffff):
        offset=(s["seq"]-base)&0xffffffff
        data=bytes.fromhex(s["hex"])
        require(offset<=len(stream),"TCP capture has a gap")
        overlap=min(len(data),len(stream)-offset)
        require(stream[offset:offset+overlap]==data[:overlap],"TCP overlap differs")
        stream.extend(data[overlap:])
    result=[]; at=0
    while at<len(stream):
        require(at+4<=len(stream),"Truncated frame header in capture")
        length,opcode=struct.unpack_from("<HH",stream,at)
        require(2<=length<=65534 and at+2+length<=len(stream),"Truncated frame in capture")
        result.append((opcode,bytes(stream[at+4:at+2+length])))
        at+=2+length
    return result


def verify():
    import collections
    flows=collections.defaultdict(list)
    for p in json.loads((OUT/"capture.json").read_text()): flows[tuple(p["flow"])].append(p)
    server={}; client={}
    target=(OUT/"world-ip.txt").read_text().strip()
    for flow,segments in flows.items():
        decoded=frames(segments)
        if flow[2]==target:
            require(decoded[0][0]==0 and len(decoded[0][1])==31,"Missing native Join body")
            zone=struct.unpack_from("<i",decoded[0][1],8)[0]
            require(all(op in (0,0x3c) for op,_ in decoded),"Worker sent a capability beyond Join/heartbeat")
            client[zone]=decoded
            reverse=(flow[2],flow[3],flow[0],flow[1])
            server[zone]=frames(flows[reverse])
    require(set(client)==set(server)=={178,179},"Capture does not cover both logical Zones")
    logs=[json.loads(s)["event"] for s in (OUT/"worker.jsonl").read_text().splitlines() if s]
    from math import fmod
    def bits(v): return struct.pack("<f",v)
    for zone in (178,179):
        incoming={op:body for op,body in server[zone] if op in (0x54,0x55,0x85)}
        require(set(incoming)=={0x54,0x55,0x85},"World did not supply all clock anchors")
        values=struct.unpack("<ffff",incoming[0x55]); wall=struct.unpack("<I",incoming[0x85])[0]
        require(values[2:]==(0.,24.),"Unsupported authored World period")
        events=[e for e in logs if e["ZoneID"]==zone]
        updates=[e for e in events if e["Kind"]=="world_clock_updated"]
        detail=next(e for e in updates if e["ClockUpdate"]["Opcode"]==0x55)
        observed=detail["ClockUpdate"]["Settings"]
        require(all(bits(observed[k])==bits(v) for k,v in zip(("Hour","Speed","Start","End"),values)),"Decoded clock differs from independent TCP bytes")
        seed=next(e["Clock"] for e in updates if e["ClockUpdate"]["Opcode"]==0x85)
        require(seed["WorldSeconds"]==wall,"UTC differs from wire capture")
        samples=[e["Clock"] for e in events if e["Kind"]=="heartbeat_sent" and e.get("Clock",{}).get("WorldSeeded")]
        require(len(samples)>=10,"Insufficient live clock observations")
        for s in samples:
            seconds=(s["MonotonicNS"]-seed["MonotonicNS"])/1e9
            expected=fmod(seed["Hour"]+seconds*values[1],24)
            require(abs(s["Hour"]-expected)<4e-6,"Game-hour rate differs from independently captured World rate")
            require(s["WorldSeconds"] in {(wall+int(seconds))%86400,(wall+int(seconds)+1)%86400},"UTC rate is coupled to game speed")
        require(samples[-1]["Hour"]!=samples[0]["Hour"],"Clock never advanced")
    require(all(e["gameplay_ready"] is False for e in [json.loads(s) for s in (OUT/"worker.jsonl").read_text().splitlines() if s]),"Unexpected gameplay acceptance")
    return {"zones":[178,179],"independent_tcp_clock_bodies_verified":True,"game_hour_and_utc_rates_verified":True,"gameplay_ready":False,"emitted_zone_loaded":False,"npc_lifecycle_connected_to_clock":False}


def main():
    global npc
    import RunAa10ZoneGoNpcProof as npc
    OUT.mkdir(parents=True,exist_ok=True)
    write(OUT/"clock-proof-latest.json",{"passed":False,"state":"running"})
    script_sha=hashlib.sha256(Path(__file__).read_bytes()).hexdigest()
    image_container=WORKER+"-image"
    for name in (WORKER,CAPTURE,image_container): require(not npc.command(["docker","ps","-aq","--filter","name=^/"+name+"$"]).stdout.strip(),"Owned proof already present; inspect its handle")
    world=json.loads(npc.command(["docker","inspect","aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(world["State"]["Running"] and world["Config"]["Labels"].get("aaemu.profile")==npc.LABEL and not world["HostConfig"]["PortBindings"],"Expected private World without published ports")
    before=npc.status(); require(before["PlayerCount"]==0 and not before["Zones"],"Private World is in use")
    sources=npc.worker_sources()
    npc.command(["docker","build","--pull=false","--network=none","--target","worker","-t","aaemu10-zonego:lab",str(REPO/"AAEmu.ZoneGo")])
    runtime_image=npc.command(["docker","image","inspect","aaemu10-zonego:lab","--format","{{.Id}}"]).stdout.decode().strip()
    npc.command(["docker","create","--name",image_container,"--label","aaemu.task=zonego",runtime_image])
    try:
        # Only the small static ELF is extracted, so the namespace barrier can
        # run a shell while testing the exact accepted runtime binary.
        npc.command(["docker","cp",image_container+":/zoneworker",str(OUT/"worker")])
    finally:
        npc.command(["docker","rm",image_container])
    require(sources==npc.worker_sources(),"Worker sources changed during build")
    ip=world["NetworkSettings"]["Networks"]["aaemu10-zonego-lab_default"]["IPAddress"]
    (OUT/"world-ip.txt").write_text(ip)
    for f in ("capture-ready","capture-stop","worker-go"):
        (OUT/f).unlink(missing_ok=True)
    write(OUT/"config.json",{"profile":"world-clock-lab-v1","world_endpoint":"world:1240","zones":[{"zone_id":178},{"zone_id":179}]})
    base=["docker","run","--rm","--pull","never","--read-only","--cap-drop","ALL","--security-opt","no-new-privileges","--pids-limit","64","--cpus","2","--memory","128m","--label","aaemu.task=zonego"]
    opts={"creationflags":subprocess.CREATE_NO_WINDOW} if hasattr(subprocess,"CREATE_NO_WINDOW") else {}
    with (OUT/"worker.jsonl").open("wb") as log,(OUT/"capture.log").open("wb") as capture_log:
        worker=subprocess.Popen([*base,"--name",WORKER,"--network","aaemu10-zonego-lab_default","-v",str(OUT)+":/out:ro",GO,"sh","-c","while [ ! -f /out/worker-go ]; do sleep 0.05; done; exec /out/worker --lab-world-config /out/config.json --run-seconds 20"],stdout=log,stderr=subprocess.STDOUT,**opts)
        collector=None
        try:
            deadline=time.monotonic()+15
            while time.monotonic()<deadline:
                if npc.command(["docker","ps","-q","--filter","name=^/"+WORKER+"$"]).stdout.strip():break
                require(worker.poll() is None,"Worker shell exited before capture")
                time.sleep(.1)
            collector=subprocess.Popen([*base,"--name",CAPTURE,"--cap-add","NET_RAW","--cap-add","NET_ADMIN","--network","container:"+WORKER,"-v",str(OUT)+":/out","-v",str(Path(__file__))+":/proof.py:ro",PYTHON,"python","-B","/proof.py","capture"],stdout=capture_log,stderr=subprocess.STDOUT,**opts)
            while not (OUT/"capture-ready").exists():
                require(time.monotonic()<deadline and collector.poll() is None,"Capture failed to initialize")
                time.sleep(.1)
            (OUT/"worker-go").touch()
            print(json.dumps({"owned_worker":WORKER,"owned_capture":CAPTURE,"worker_process":worker.pid}),flush=True)
            require(worker.wait(timeout=35)==0,"Clock worker failed")
        finally:
            (OUT/"capture-stop").touch()
            for name,process in ((CAPTURE,collector),(WORKER,worker)):
                if process is not None and process.poll() is None:
                    try: process.wait(timeout=3)
                    except subprocess.TimeoutExpired:
                        npc.command(["docker","stop","--timeout","2",name]);process.wait(timeout=5)
    require(collector is not None and collector.returncode==0,"Capture failed")
    after=npc.status();require(after["PlayerCount"]==0 and not after["Zones"],"Peer remains indexed")
    result=verify();result["passed"]=True;result["worker_source_files"]=sources;result["source_provenance_current"]=sources==npc.worker_sources()
    require(result["source_provenance_current"],"Source changed during clock proof")
    require(script_sha==hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),"Proof script changed during execution")
    result["proof_script_sha256"]=script_sha
    result["runtime_image"]=runtime_image
    result["runtime_binary_sha256"]=hashlib.sha256((OUT/"worker").read_bytes()).hexdigest()
    result["world_image"]=world["Image"];result["capture_sha256"]=hashlib.sha256((OUT/"capture.json").read_bytes()).hexdigest()
    write(OUT/"clock-proof-latest.json",result)
    print(json.dumps({"clock_world_proof":"passed","zones":result["zones"],"independent_tcp_capture":True,"clean_disconnect":True}),flush=True)


if __name__=="__main__":
    import sys
    if len(sys.argv)==2 and sys.argv[1]=="capture": capture()
    elif len(sys.argv)==1: main()
    else: raise SystemExit("Use no arguments on host")
