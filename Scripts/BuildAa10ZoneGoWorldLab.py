"""Build a private World from committed source plus explicitly owned diagnostics.

No complete checkout/client/runtime copy and no deployment. Dirty unrelated C#
files remain solely in the canonical worktree, outside this build's source input.
"""
from __future__ import annotations

import hashlib
import io
import json
from pathlib import Path
import subprocess
import tarfile

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
OUT = ROOT / "artifacts/zonego/world-build"
BASE = "sha256:28822577d34954206a668ecdbf12c8a19431b577d89c62db65aaceb31f059fc0"
BASE_TAG = "aaemu10-zonego:world-base-28822577"
IMAGE = "aaemu10-zonego:world-lab"
SOURCE_PATHS = ["Directory.Build.props", "Directory.Packages.props", "AAEmu.Commons", "AAEmu.Game", "AAEmu.WorldServer"]
OVERLAYS = ["AAEmu.Commons/Network/Core/Server.cs", "AAEmu.Game/WorldIntegration.cs", "AAEmu.Game/WorldZoneUnitSnapshot.cs",
            "AAEmu.Game/Core/Managers/TransferManager.cs", "AAEmu.Game/Models/Game/World/WorldInstance.cs",
            "AAEmu.Game/Core/Managers/GimmickManager.cs", "AAEmu.Game/Core/Managers/World/SphereQuestManager.cs",
            "AAEmu.Game/Core/Managers/SlaveManager.cs", "AAEmu.Game/Models/Tasks/Slave/SendMySlaveTask.cs",
            "AAEmu.Game/Core/Managers/Id/SkillTlIdManager.cs",
            "AAEmu.Game/Models/CryEngine/Readers/AreasMissionReader.cs",
            "AAEmu.Game/WorldZoneGoLabRetiredSnapshot.cs", "AAEmu.Game/Services/WebApi/Controllers/ZoneGoLabMemoryController.cs",
            "AAEmu.Game/Services/WebApi/Controllers/WorldController.cs", "AAEmu.WorldServer/AAEmu.World/Program.cs",
            "AAEmu.WorldServer/AAEmu.World/Core/Relay/ZoneUnitDiagnostics.cs",
            "AAEmu.WorldServer/AAEmu.World/Core/Relay/ZoneGoLabInstances.cs",
            "AAEmu.WorldServer/AAEmu.World/Core/Relay/ZoneNpcSpawnerCatalog.cs",
            "AAEmu.WorldServer/AAEmu.World/Core/Network/ZoneConnection.cs",
            "AAEmu.WorldServer/AAEmu.World/Core/Zone/ZoneNpcLifetime.cs",
            "AAEmu.WorldServer/AAEmu.World/Core/Relay/NpcSpawnRelay.cs"]


def run(args, **kwargs):
    return subprocess.run(args, cwd=REPO, check=True, capture_output=True, **kwargs).stdout


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    assert run(["git", "branch", "--show-current"]).decode().strip() == "rama_10"
    head = run(["git", "rev-parse", "HEAD"]).decode().strip()
    assert run(["docker", "image", "inspect", BASE, "--format", "{{.Id}}"]).decode().strip() == BASE
    run(["docker", "image", "tag", BASE, BASE_TAG])
    original = io.BytesIO(run(["git", "archive", "--format=tar", head, *SOURCE_PATHS]))
    context = io.BytesIO()
    source_hashes = {}
    with tarfile.open(fileobj=original, mode="r:") as archive, tarfile.open(fileobj=context, mode="w:") as output:
        for member in archive:
            if not member.isfile() or member.name in OVERLAYS:
                continue
            data = archive.extractfile(member).read()
            info = tarfile.TarInfo(member.name)
            info.size, info.mode = len(data), 0o644
            output.addfile(info, io.BytesIO(data))
            source_hashes[member.name] = hashlib.sha256(data).hexdigest()
        for name in [*OVERLAYS, "AAEmu.ZoneGo/Dockerfile.world-lab"]:
            data = (REPO / name).read_bytes()
            info = tarfile.TarInfo(name)
            info.size, info.mode = len(data), 0o644
            output.addfile(info, io.BytesIO(data))
            source_hashes[name] = hashlib.sha256(data).hexdigest()
    payload = context.getvalue()
    assert len(payload) < 64 * 1024 * 1024, "Source-only context exceeds its explicit 64 MiB budget"
    manifest = {"schema_version": 1, "source_commit": head, "overlays": OVERLAYS,
                "source_files": source_hashes, "context_bytes": len(payload),
                "context_sha256": hashlib.sha256(payload).hexdigest(), "base_image_id": BASE,
                "full_client_or_database_copies": 0, "unrelated_dirty_source_included": False}
    (OUT / "source-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"source_commit": head, "context_bytes": len(payload), "files": len(source_hashes), "owned_overlay_files": len(OVERLAYS)}), flush=True)
    with (OUT / "build-latest.log").open("wb") as log:
        for target, tag in (("dependency-inspector", "aaemu10-zonego:world-deps"), ("world-lab", IMAGE)):
            result = subprocess.run(["docker", "build", "--pull=false", "--target", target, "-f", "AAEmu.ZoneGo/Dockerfile.world-lab", "-t", tag, "-"],
                                    cwd=REPO, input=payload, stdout=log, stderr=subprocess.STDOUT)
            if result.returncode:
                raise RuntimeError(f"World source build failed; inspect {OUT / 'build-latest.log'}")
            if target == "dependency-inspector":
                # Inspect just JSON, not an entire copied runtime or environment.
                deps_container = run(["docker", "create", "--entrypoint", "/unused", tag]).decode().strip()
                try:
                    tar = run(["docker", "cp", deps_container + ":/world.deps.json", "-"])
                    with tarfile.open(fileobj=io.BytesIO(tar)) as archive:
                        rebuilt = json.load(archive.extractfile(archive.getmembers()[0]))
                finally:
                    run(["docker", "rm", deps_container])
                baseline = json.loads(run(["docker", "run", "--rm", "--network", "none", "--read-only", "--entrypoint", "cat", BASE_TAG, "/app/AAEmu.World.deps.json"]))
                packages = lambda doc: {key for key, value in doc["libraries"].items() if value["type"] == "package"}
                if packages(rebuilt) != packages(baseline):
                    write = {"added": sorted(packages(rebuilt) - packages(baseline)), "removed": sorted(packages(baseline) - packages(rebuilt))}
                    (OUT / "dependency-diff.json").write_text(json.dumps(write, indent=2) + "\n")
                    raise RuntimeError("Dependency package sets differ; review before composing the runtime")
    image_id = run(["docker", "image", "inspect", IMAGE, "--format", "{{.Id}}"]).decode().strip()
    result = {"image": IMAGE, "image_id": image_id, "source_commit": head,
              "source_manifest_sha256": hashlib.sha256((OUT / "source-manifest.json").read_bytes()).hexdigest(),
              "package_set_matches_base": True, "deployed": False}
    (OUT / "image-manifest.json").write_text(json.dumps(result, indent=2) + "\n")
    print(json.dumps(result), flush=True)


if __name__ == "__main__":
    main()
