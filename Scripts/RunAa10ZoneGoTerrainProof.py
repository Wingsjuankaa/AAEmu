"""Container-only source-sample and cell-surface proof; no collision claim."""
from __future__ import annotations

import datetime as dt
import hashlib
import json
from pathlib import Path
import subprocess

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / "artifacts/zonego/terrain"
SOURCE = ROOT / "artifacts/zonego/assets-179/extracted/game/worlds/main_world/cells/015_015/client/terrain/heightmap.dat"
EXPECTED_SHA = "daf456703b00c0f774de5cf4cd28291358b2429dafa2b4991cedf2eae19ea803"
SDK = "sha256:7dc8b4e3c693398da8c3a63b1258ada26a6b2dd0f8e388ebe3720ed719491458"
IMAGE = "aaemu10-zonego:terrain-lab"


def write(name, value):
    (OUT / name).write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def main():
    assert SOURCE.is_file(), "Reuse verified sparse 179 extraction; do not copy the client"
    assert hashlib.sha256(SOURCE.read_bytes()).hexdigest() == EXPECTED_SHA
    OUT.mkdir(parents=True, exist_ok=True)
    with (OUT / "validation-latest.log").open("wb") as log:
        def run(arguments, timeout=120):
            result = subprocess.run(["docker", *arguments], capture_output=True, timeout=timeout)
            log.write(result.stdout)
            log.write(result.stderr)
            log.flush()
            if result.returncode:
                raise RuntimeError(f"Container step failed ({result.returncode}); inspect {OUT / 'validation-latest.log'}")
            return result.stdout
        common = ["run", "--rm", "--pull", "never", "--network", "none", "--cpus", "2", "--memory", "1g",
                  "-e", "DOTNET_CLI_TELEMETRY_OPTOUT=1", "-v", str(REPO) + ":/src:ro", "-v", str(OUT) + ":/out", "-w", "/src"]
        run(common + [SDK, "dotnet", "build", "Tools/AA10ZoneGoTerrainProbe/AA10ZoneGoTerrainProbe.csproj",
                      "-c", "Release", "--artifacts-path", "/out", "--configfile", "/src/Tools/AA10ZoneGoWireFixtures/NuGet.Config"])
        run(common + ["-v", str(SOURCE) + ":/data/heightmap.dat:ro", SDK, "dotnet",
                      "/out/bin/AA10ZoneGoTerrainProbe/release/AA10ZoneGoTerrainProbe.dll", "/data/heightmap.dat", "/out/csharp-probe.json"])
        run(["build", "--pull=false", "--network=none", "--target", "terrain-inspector", "-t", IMAGE, str(REPO / "AAEmu.ZoneGo")], timeout=180)
        raw = run(["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL",
                   "--security-opt", "no-new-privileges", "--pids-limit", "64", "--cpus", "2", "--memory", "64m",
                   "-v", str(SOURCE) + ":/data/heightmap.dat:ro", IMAGE, "--input", "/data/heightmap.dat", "--sha256", EXPECTED_SHA])
    go = json.loads(raw)
    cs = json.loads((OUT / "csharp-probe.json").read_text(encoding="utf-8-sig"))
    write("go-probe.json", go)
    assert cs["input_sha256"] == EXPECTED_SHA
    assert go["canonical_sha256"] == cs["canonical_sha256"]
    assert go["node_count"] == cs["node_count"] == 341
    assert go["sample_count"] == cs["sample_count"] == 271968
    assert go["node_sizes"] == cs["node_sizes"] == {"0": 85, "9": 2, "17": 6, "33": 248}
    assert all(q["Found"] for q in go["queries"])
    assert go["logical_contexts"] == 16 and go["shared_heightmap_instances"] == 1
    assert not go["gameplay_ready"]
    assert hashlib.sha256(SOURCE.read_bytes()).hexdigest() == EXPECTED_SHA
    result = {"schema_version": 1, "completed_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
              "input_sha256": EXPECTED_SHA, "all_original_samples_match_csharp": True,
              "canonical_sha256": go["canonical_sha256"], "node_count": go["node_count"],
              "sample_count": go["sample_count"], "shared_contexts": 16,
              "heightmap_buffer_and_index_bytes": go["heightmap_buffer_and_index_bytes"],
              "cell_local_source_queries": len(go["queries"]), "collision_or_native_height_parity": False,
              "functional_zone_memory_saving_measured": False, "gameplay_ready": False, "full_input_copies": 0}
    write("proof-latest.json", result)
    print(json.dumps(result), flush=True)


if __name__ == "__main__":
    main()
