"""Reproducible source-reader + World path proof, all executables in Linux Docker."""
from __future__ import annotations

import datetime as dt
import json
from pathlib import Path
import shutil
import subprocess

import RunAa10ZoneGoNpcProof as npc

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / "artifacts/zonego/path-movement"
ASSETS = ROOT / "artifacts/zonego/assets-179/extracted/game/worlds/main_world"
SDK = "sha256:7dc8b4e3c693398da8c3a63b1258ada26a6b2dd0f8e388ebe3720ed719491458"
PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def main():
    require(shutil.disk_usage(ROOT).free >= 10 * 1024**3, "Need 10 GiB free before build")
    OUT.mkdir(parents=True, exist_ok=True)
    with (OUT / "source-readers-latest.log").open("wb") as log:
        def run(args, timeout=120):
            result = subprocess.run(["docker", *args], capture_output=True, timeout=timeout)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            require(result.returncode == 0, "Container step failed; inspect source-readers-latest.log")
            return result.stdout
        run(["run", "--rm", "--pull", "never", "--network", "none", "--cpus", "2", "--memory", "512m",
             "-e", "PYTHONDONTWRITEBYTECODE=1", "-v", str(REPO / "Scripts") + ":/scripts:ro",
             "-v", str(ROOT / "data/sqlite/authoritative/game_decrypted.sqlite3") + ":/input/game.sqlite3:ro",
             "-v", str(npc.CATALOG.parent) + ":/out", PYTHON, "python", "/scripts/BuildAa10ZoneGoCatalog.py",
             "--source", "/input/game.sqlite3", "--output", "/out/movement.zgpack", "--manifest", "/out/movement-manifest.json", "--profile", "movement-v1"])
        manifest = json.loads((npc.CATALOG.parent / "movement-manifest.json").read_text(encoding="utf-8"))
        require(manifest["source"]["sha256"] == "87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f", "Authoritative SQLite identity changed")
        require(manifest["output"]["sha256"] == "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61", "Motion catalog projection changed")
        for name in ("Terrain", "Geometry"):
            build_out = OUT / (name.lower() + "-reference")
            build_out.mkdir(exist_ok=True)
            project = "AA10ZoneGo" + name + "Probe"
            common = ["run", "--rm", "--pull", "never", "--network", "none", "--cpus", "2", "--memory", "1g",
                      "-e", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "-v", str(REPO) + ":/src:ro", "-v", str(build_out) + ":/out", "-w", "/src"]
            run(common + [SDK, "dotnet", "build", f"Tools/{project}/{project}.csproj", "-c", "Release", "--artifacts-path", "/out", "--configfile", "/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config"])
            arguments = ["/data/cells/015_014/client/terrain/heightmap.dat", "/out/csharp-terrain.json"] if name == "Terrain" else [
                "/data/paths/061_058/netmission0.bai", "/out/csharp-netmission.json", "179", "/data/paths/061_058/vertsmission0.bai", "/out/csharp-vertices.json"]
            run(common + ["-v", str(ASSETS) + ":/data:ro", SDK, "dotnet", f"/out/bin/{project}/release/{project}.dll", *arguments])
    npc.main(with_path=True)
    events = [json.loads(line) for line in (OUT / "npc-world-latest.jsonl").read_text(encoding="utf-8").splitlines() if line]
    evidence = next(e["event"]["Navigation"] for e in events if e["event"]["Kind"] == "npc_lab_paths_planned")
    terrain = json.loads((OUT / "terrain-reference/csharp-terrain.json").read_text(encoding="utf-8"))
    graph = json.loads((OUT / "geometry-reference/csharp-netmission.json").read_text(encoding="utf-8"))
    vertices = json.loads((OUT / "geometry-reference/csharp-vertices.json").read_text(encoding="utf-8"))
    require(evidence["NetCanonicalSHA256"] == graph["canonical_sha256"], "Complete C#/Go navigation mismatch")
    require(evidence["VertexCanonicalSHA256"] == vertices["canonical_sha256"], "Complete C#/Go vertices mismatch")
    require(evidence["TerrainCanonicalSHA256"] == terrain["canonical_sha256"], "Complete C#/Go original terrain samples mismatch")
    require(evidence["NetNodes"] == graph["node_count"] == 1547 and evidence["Vertices"] == vertices["vertex_count"] == 735, "Geometry coverage changed")
    require(evidence["TerrainNodes"] == terrain["node_count"] == 341 and evidence["TerrainSamples"] == terrain["sample_count"] == 230384, "Terrain coverage changed")
    require(terrain["node_sizes"].get("5") == 10, "Missing original 5x5 terrain grids")
    proof = {"schema_version": 1, "completed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
             "all_csharp_go_source_records_match": True, "environment": evidence,
             "reader_assembly_sha256": {"terrain": terrain["reader_assembly_sha256"], "geometry": graph["reader_assembly_sha256"]},
             "real_world_npc_path_proof": json.loads((OUT / "npc-proof-latest.json").read_text(encoding="utf-8")),
             "gameplay_ready": False, "functional_zone_memory_saving_measured": False}
    npc.write(OUT / "path-proof-latest.json", proof)
    print(json.dumps({"path_proof": "passed", "real_npcs": 2, "source_samples": 230384, "gameplay_ready": False}), flush=True)


if __name__ == "__main__":
    main()
