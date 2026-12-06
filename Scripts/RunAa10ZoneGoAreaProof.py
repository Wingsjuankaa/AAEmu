"""Container-only three-reader area projection proof; no services or gameplay.

Reuses three sparse, pinned inputs; never copies a complete client or database.
"""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import shutil
import subprocess

from VerifyAa10ZoneGoAreaBlock import decode_json

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / "artifacts/zonego/native-navigation/area-proof"
SDK = "sha256:7dc8b4e3c693398da8c3a63b1258ada26a6b2dd0f8e388ebe3720ed719491458"
PYTHON = "sha256:67fd5f7b4b120eaa3308775fe87aff98a2492287576bd6656ef785d54a1b5605"
IMAGE = "aaemu10-zonego:areas-lab"
INPUTS = [
    ("paths-061_060", "artifacts/zonego/assets-179/extracted/game/worlds/main_world/paths/061_060/areasmission0.bai",
     "d06b26caa8824c433d4c5beaaec99c95a22d43c87b1f7a2cc243f8e8e4fc7961", False),
    ("paths-061_058", "artifacts/zonego/native-navigation/area-assets/game/worlds/main_world/paths/061_058/areasmission0.bai",
     "822eb4e5daa16a277acfd1d031588a9c2d1420858f931a1bf3faf4ddcd64b8d5", False),
    ("zone-406-prefix", "forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/zone/406/areasmission0.bai",
     "6931fe87dca64a0a780505f8dc86e31ea4826ac81dda94cd65a9b7423a18b3d4", True),
]


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write(name, value):
    (OUT / name).write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def sources():
    paths = [Path(__file__), REPO / "Scripts/VerifyAa10ZoneGoAreaBlock.py",
             REPO / "Scripts/InspectAa10ZoneGoAreaRecords.py", REPO / "AAEmu.ZoneGo/Dockerfile",
             REPO / "AAEmu.ZoneGo/internal/geometry/areasmission.go", REPO / "AAEmu.ZoneGo/cmd/zoneareas/main.go",
             REPO / "AAEmu.Game/Models/CryEngine/Readers/AreasMissionReader.cs",
             REPO / "AAEmu.Game/Models/CryEngine/Readers/BaiReader.cs"]
    paths += sorted((REPO / "Tools/AA10ZoneGoAreaProbe").glob("*.cs*"))
    return {p.relative_to(REPO).as_posix(): sha(p) for p in paths}


def main():
    require(shutil.disk_usage(ROOT).free >= 10 * 1024**3, "Need 10 GiB free")
    require(all(sha(ROOT / path) == expected for _, path, expected, _ in INPUTS), "Sparse input identity differs")
    original_sources = sources()
    OUT.mkdir(parents=True, exist_ok=True)
    started = dt.datetime.now(dt.timezone.utc).isoformat()
    with (OUT / "validation-latest.log").open("wb") as log:
        def run(arguments, expected_code=0, timeout=240):
            result = subprocess.run(["docker", *arguments], capture_output=True, timeout=timeout)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            require(result.returncode == expected_code, "Container step failed; inspect area-proof/validation-latest.log")
            return result.stdout
        common = ["run", "--rm", "--pull", "never", "--network", "none", "--cpus", "2", "--memory", "1g",
                  "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "128",
                  "-v", str(REPO) + ":/src:ro", "-v", str(ROOT) + ":/project:ro", "-v", str(OUT) + ":/out"]
        py = common + ["--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=16m", "-e", "PYTHONDONTWRITEBYTECODE=1", PYTHON]
        run(py + ["python", "/src/Scripts/InspectAa10ZoneGoAreaRecords.py", "--project-root", "/project",
                  "--area-assets", "/project/artifacts/zonego/native-navigation/area-assets", "--output", "/out/inspection.json"])
        sdk = common + ["-e", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "-e", "DOTNET_PROCESSOR_COUNT=2", "-w", "/src", SDK]
        run(sdk + ["dotnet", "build", "Tools/AA10ZoneGoAreaProbe/AA10ZoneGoAreaProbe.csproj", "-c", "Release",
                   "--artifacts-path", "/out/build", "--configfile", "/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config"])
        run(sdk + ["dotnet", "/out/build/bin/AA10ZoneGoAreaProbe/release/AA10ZoneGoAreaProbe.dll", "/project",
                   "/out/inspection.json", "/out/csharp-areas.json", "--measure"])
        run(["build", "--pull=false", "--network=none", "--target", "areas-inspector", "-t", IMAGE, str(REPO / "AAEmu.ZoneGo")])
        config = json.loads(run(["image", "inspect", IMAGE]))[0]
        require(config["Config"]["User"] == "65532:65532" and config["Config"]["Entrypoint"] == ["/zoneareas"], "Inspector runtime differs")
        inspector = common + ["--read-only", "--memory", "64m", config["Id"]]
        summaries = []
        for name, path, expected, prefix in INPUTS:
            arguments = ["--areas", "/project/" + path, "--sha256", expected] + (["--prefix"] if prefix else [])
            first_raw = run(inspector + arguments)
            first = decode_json(first_raw)
            require(first_raw == run(inspector + arguments), "Non-deterministic area accessors")
            write(name + "-go.json", first)
            comparison = json.loads(run(py + ["python", "/src/Scripts/VerifyAa10ZoneGoAreaBlock.py", "--inspection",
                                              "/out/inspection.json", "--go-probe", "/out/" + name + "-go.json"]))
            summaries.append({"name": name, "input_sha256": expected, **comparison, "remaining_unknown_bytes": first["bytes_remaining"]})
            if prefix:
                run(inspector + arguments[:-1], expected_code=1)
            run(inspector + ["--areas", "/project/" + path, "--sha256", "0" * 64], expected_code=1)
    require(sources() == original_sources, "Sources changed during proof")
    require(all(sha(ROOT / path) == expected for _, path, expected, _ in INPUTS), "Input changed during proof")
    write("proof-latest.json", {"schema_version": 1, "started_at_utc": started,
          "completed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True,
          "source_sha256": original_sources, "inspector_image_id": config["Id"], "results": summaries,
          "csharp_probe_sha256": sha(OUT / "csharp-areas.json"), "inspection_sha256": sha(OUT / "inspection.json"),
          "native_spatial_query_parity": False, "gameplay_ready": False, "functional_zone_memory_saving_measured": False,
          "full_client_or_database_copies": 0, "existing_service_lifecycle_changed": False})
    print(json.dumps({"area_projection_proof": "passed", "results": summaries}, sort_keys=True))


if __name__ == "__main__":
    main()
