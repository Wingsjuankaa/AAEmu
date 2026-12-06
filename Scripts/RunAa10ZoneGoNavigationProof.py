"""Container-only retail triangle/vertex proof; does not connect to World."""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import shutil
import subprocess

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / "artifacts/zonego/navigation"
SOURCE = ROOT / "artifacts/zonego/assets-179/extracted/game/worlds/main_world/paths/061_060"
NET_SHA = "5368fe01d67ca96639ccc4ab3e3e5615a36c0238baea7655d54a307afbf1a5cf"
VERT_SHA = "b17991a5be61e9b4f04f09358363477746a5bccb8bfae8ccb8f5fe04763799bc"
SDK = "sha256:7dc8b4e3c693398da8c3a63b1258ada26a6b2dd0f8e388ebe3720ed719491458"
IMAGE = "aaemu10-zonego:navigation-lab"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def write(name, value):
    (OUT / name).write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def identities():
    return {name: hashlib.sha256((SOURCE / name).read_bytes()).hexdigest()
            for name in ("netmission0.bai", "vertsmission0.bai")}


def main():
    require(shutil.disk_usage(ROOT).free >= 10 * 1024**3, "Need 10 GiB free before build")
    expected = {"netmission0.bai": NET_SHA, "vertsmission0.bai": VERT_SHA}
    require(identities() == expected, "Reuse verified sparse 179 extraction; no full client copy")
    OUT.mkdir(parents=True, exist_ok=True)
    with (OUT / "validation-latest.log").open("wb") as log:
        def run(arguments, timeout=180):
            result = subprocess.run(["docker", *arguments], capture_output=True, timeout=timeout)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            require(result.returncode == 0, f"Container step failed; inspect {OUT / 'validation-latest.log'}")
            return result.stdout
        common = ["run", "--rm", "--pull", "never", "--network", "none", "--cpus", "2", "--memory", "1g",
                  "-e", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "-v", str(REPO) + ":/src:ro", "-v", str(OUT) + ":/out", "-w", "/src"]
        run(common + [SDK, "dotnet", "build", "Tools/AA10ZoneGoGeometryProbe/AA10ZoneGoGeometryProbe.csproj",
                      "-c", "Release", "--artifacts-path", "/out", "--configfile", "/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config"])
        run(common + ["-v", str(SOURCE) + ":/data:ro", SDK, "dotnet",
                      "/out/bin/AA10ZoneGoGeometryProbe/release/AA10ZoneGoGeometryProbe.dll",
                      "/data/netmission0.bai", "/out/csharp-netmission.json", "179", "/data/vertsmission0.bai", "/out/csharp-vertices.json"])
        run(["build", "--pull=false", "--network=none", "--target", "navigation-inspector", "-t", IMAGE, str(REPO / "AAEmu.ZoneGo")])
        reports = []
        for index in range(3):
            raw = run(["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
                       "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "2", "--memory", "64m",
                       "-v", str(SOURCE) + ":/data:ro", IMAGE,
                       "--netmission", "/data/netmission0.bai", "--net-sha256", NET_SHA,
                       "--vertices", "/data/vertsmission0.bai", "--vertices-sha256", VERT_SHA, "--radius", "0.25"])
            report = json.loads(raw)
            write(f"go-probe-{index + 1}.json", report)
            reports.append(report)
        image = run(["image", "inspect", IMAGE, "--format", "{{.Id}} {{.Config.User}} {{json .Config.Entrypoint}} {{len .RootFS.Layers}}"])
    go = reports[0]
    cs = json.loads((OUT / "csharp-vertices.json").read_text(encoding="utf-8-sig"))
    cs_net = json.loads((OUT / "csharp-netmission.json").read_text(encoding="utf-8-sig"))
    require(all(report == go for report in reports), "Non-deterministic route results")
    require(cs["input_sha256"] == VERT_SHA == cs["canonical_sha256"] == go["vertex_canonical_sha256"], "C#/Go vertex projection mismatch")
    require(cs["vertex_count"] == go["Vertices"] == 48, "Unexpected vertex count")
    require(cs_net["input_sha256"] == NET_SHA and cs_net["canonical_sha256"] == go["net_canonical_sha256"], "C#/Go NetMission projection mismatch")
    require(go["Nodes"] == 78 and go["Links"] == 218 and go["Queries"] == 6084, "Unexpected topology/query count")
    require(go["Reachable"] > 0 and go["Rejected"] > 0 and go["Reachable"] + go["Rejected"] == go["Queries"], "Missing positive/negative routes")
    require(go["Sample"] is not None and len(go["Sample"]["LinkRows"]) > 1 and not go["gameplay_ready"], "Missing transit route or incorrect readiness")
    require(identities() == expected, "Input geometry changed")
    proof = {"schema_version": 1, "completed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
             "inputs": expected, "container_image_user_entrypoint_layers": image.decode().strip(),
             "source_commit": subprocess.run(["git", "rev-parse", "HEAD"], cwd=REPO, capture_output=True, text=True, check=True).stdout.strip(),
             "reader_assembly_sha256": cs["reader_assembly_sha256"],
             "source_files": {name: hashlib.sha256((REPO / name).read_bytes()).hexdigest() for name in (
                 "AAEmu.ZoneGo/internal/geometry/navmesh.go", "AAEmu.ZoneGo/internal/geometry/vertices.go",
                 "AAEmu.ZoneGo/cmd/zonenavigation/main.go", "Tools/AA10ZoneGoGeometryProbe/Program.cs",
                 "Tools/AA10ZoneGoGeometryProbe/AA10ZoneGoGeometryProbe.csproj")},
             "identical_runs": 3, "queries_per_run": go["Queries"], "reachable_per_run": go["Reachable"],
             "rejected_per_run": go["Rejected"], "result_sha256": go["result_sha256"],
             "probe_radius_metres": go["Radius"], "input_bytes": go["InputBytes"], "logical_index_bytes": go["IndexBytes"],
             "native_route_parity": False, "static_model_collision": False, "vertical_clearance": False,
             "functional_zone_memory_saving_measured": False, "gameplay_ready": False, "full_input_copies": 0}
    write("proof-latest.json", proof)
    print(json.dumps(proof), flush=True)


if __name__ == "__main__":
    main()
