"""Bounded EventPipe heap graph from only the empty task-owned private World.

Uses pinned dotnet-gcdump in Linux; never creates a full process,
client, database or runtime copy. Only tool payload and GC graph are copied.
"""
from __future__ import annotations

import hashlib
import json
import subprocess
from pathlib import Path


def sha(path):
    with Path(path).open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def main(expanded=False):
    import RunAa10ZoneGoNpcProof as npc
    from RunAa10ZoneGoPersistentLifecycleProof import drained, instances
    from RunAa10ZoneGoPersistenceWorldProof import require
    out = npc.ROOT / "artifacts/zonego/managed-memory"
    payload = out / "tools/gcdump/.store/dotnet-gcdump/9.0.661903/dotnet-gcdump/9.0.661903/tools/net8.0/any"
    if expanded:
        payload = out / "tools/v10cap20m"
        require(sha(payload / "dotnet-gcdump.dll") == "f07517288ff11443757b38906759a89c02184a20b0e488f68140929c3092d004", "Expanded 10.0.750501 reader identity differs")
    require((payload / "dotnet-gcdump.dll").is_file(), "Install pinned dotnet-gcdump in the owned tool directory")
    require(sum(p.stat().st_size for p in payload.rglob("*") if p.is_file()) < 64*1024*1024, "Diagnostic payload exceeds 64 MiB")
    marker = json.loads((npc.PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    world = json.loads(npc.command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    require(marker["profile_id"] == npc.LABEL and marker["players_allowed"] is False and
            world["State"]["Running"] and not world["HostConfig"]["PortBindings"] and
            world["Config"]["Labels"].get("aaemu.profile") == npc.LABEL, "Refusing a foreign or published World")
    drained()
    require(instances()["Instances"] == [], "Delete task-owned copies before capturing retained references")
    filename = "world-retained-cap20m.gcdump" if expanded else "world-retained.gcdump"
    graph = out / filename
    require(not graph.exists(), "Owned graph already exists; inspect it instead of collecting again")
    name = world["Id"]
    target = "/tmp/aaemu-zonego-gcdump"
    npc.command(["docker", "exec", name, "mkdir", "-p", target], timeout=10)
    npc.command(["docker", "cp", str(payload)+"/.", name+":"+target], timeout=30)
    tool_version = npc.command(["docker", "exec", "-e", "DOTNET_ROLL_FORWARD=Major", name,
                                "dotnet", target+"/dotnet-gcdump.dll", "--version"], timeout=15).stdout.decode().strip()
    # The pinned Alpine BusyBox shell uses 512-byte blocks (verified against
    # /proc/self/limits). Refuse a different shell convention before collecting.
    command = "ulimit -f 1048576; grep '^Max file size' /proc/self/limits | grep -q '536870912 *536870912' || exit 72; exec timeout -s KILL 90 dotnet /tmp/aaemu-zonego-gcdump/dotnet-gcdump.dll collect -p 1 -o /tmp/aaemu-zonego-gcdump/"+filename+" -t 60 -v"
    previous_limit = world["HostConfig"]["Memory"]
    if expanded:
        require(previous_limit == 6*1024**3, "Expected the private profile's 6 GiB limit")
        npc.command(["docker", "update", "--memory", "8g", name], timeout=10)
    try:
        try:
            result = npc.command(["docker", "exec", "-e", "DOTNET_ROLL_FORWARD=Major", name, "sh", "-c", command], timeout=110)
        except subprocess.CalledProcessError as error:
            (out / ("collection-failed-"+sha(payload / "dotnet-gcdump.dll")[:12]+".log")).write_bytes((error.stdout or b"")+(error.stderr or b""))
            raise
    finally:
        if expanded:
            npc.command(["docker", "update", "--memory", str(previous_limit), name], timeout=10)
    (out / ("collection-cap20m.log" if expanded else "collection-latest.log")).write_bytes(result.stdout+result.stderr)
    size = int(npc.command(["docker", "exec", name, "stat", "-c", "%s", target+"/"+filename], timeout=10).stdout)
    require(0 < size <= 512*1024*1024, "GC graph exceeded the file budget")
    npc.command(["docker", "cp", name+":"+target+"/"+filename, str(graph)], timeout=30)
    require(graph.stat().st_size == size, "Graph copy size differs")
    manifest = {"passed": True, "world_image": world["Image"], "container_id": name,
                "tool_version": tool_version, "tool_sha256": sha(payload / "dotnet-gcdump.dll"),
                "graph_bytes": size, "graph_sha256": sha(graph), "maximum_graph_bytes": 512*1024*1024,
                "players": 0, "zone_peers": 0, "owned_copies_in_registry": 0,
                "diagnostic_node_cap": 20000000 if expanded else 10000000,
                "diagnostic_tool_cap_patched": expanded, "temporary_memory_budget_restored_bytes": previous_limit,
                "full_process_dump": False, "full_client_database_runtime_copies": 0,
                "source": "https://learn.microsoft.com/en-us/dotnet/core/diagnostics/dotnet-gcdump"}
    npc.write(out / ("graph-manifest-cap20m.json" if expanded else "graph-manifest.json"), manifest)
    print(json.dumps(manifest), flush=True)


if __name__ == "__main__":
    import argparse
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--expanded", action="store_true")
    main(parser.parse_args().expanded)
