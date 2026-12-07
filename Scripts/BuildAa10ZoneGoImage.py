"""Build the committed Go module plus explicit owned overlays, entirely in RAM.

Unrelated work in progress stays outside the tested Docker source context.
No checkout, client, index or runtime copy is created.
"""
from __future__ import annotations

import hashlib
import io
import json
from pathlib import Path, PurePosixPath
import subprocess
import tarfile

REPO = Path(__file__).resolve().parents[1]
PREFIX = "AAEmu.ZoneGo/"


def digest(data):
    return hashlib.sha256(data).hexdigest()


def git(*args):
    return subprocess.run(["git", *args], cwd=REPO, check=True, capture_output=True).stdout


def require(condition, message):
    if not condition:
        raise ValueError(message)


def source_context(overlays):
    require(len(overlays) == len(set(overlays)), "Duplicate overlays")
    for name in overlays:
        path = PurePosixPath(name)
        require(name.startswith(PREFIX) and not path.is_absolute() and ".." not in path.parts,
                "Overlay must stay in the Go module")
        require((REPO / name).resolve().is_relative_to((REPO / "AAEmu.ZoneGo").resolve()) and
                (REPO / name).is_file() and (REPO / name).stat().st_size <= 4 * 1024 * 1024,
                "Overlay path or size differs")
    require(git("branch", "--show-current").decode().strip() == "rama_10", "Wrong branch")
    head = git("rev-parse", "HEAD").decode().strip()
    archive_bytes = git("archive", "--format=tar", head + ":AAEmu.ZoneGo")
    require(len(archive_bytes) <= 16 * 1024 * 1024, "Module archive budget exceeded")
    files = {}
    with tarfile.open(fileobj=io.BytesIO(archive_bytes), mode="r:") as archive:
        for member in archive:
            if member.isfile():
                name = PREFIX + member.name
                require(".." not in PurePosixPath(member.name).parts and not member.name.startswith("/"), "Archive path")
                files[name] = (archive.extractfile(member).read(), member.mode)
    overlay_sha = {}
    for name in overlays:
        data = (REPO / name).read_bytes()
        files[name] = (data, files.get(name, (None, 0o644))[1])
        overlay_sha[name] = digest(data)
    context = io.BytesIO()
    with tarfile.open(fileobj=context, mode="w:") as output:
        for name, (data, mode) in sorted(files.items()):
            info = tarfile.TarInfo(name[len(PREFIX):])
            info.size, info.mode, info.mtime = len(data), mode, 0
            output.addfile(info, io.BytesIO(data))
    payload = context.getvalue()
    require(len(payload) <= 16 * 1024 * 1024, "Module context budget exceeded")
    hashes = {name: digest(data) for name, (data, _) in files.items()}
    build_inputs = {name: value for name, value in hashes.items()
                    if name.startswith((PREFIX + "internal/", PREFIX + "cmd/")) or
                    name in (PREFIX + "Dockerfile", PREFIX + "go.mod", PREFIX + "go.sum")}
    manifest = {"source_commit": head, "overlay_sha256": overlay_sha, "source_sha256": build_inputs,
                "context_sha256": digest(payload), "context_bytes": len(payload), "files": len(files),
                "unrelated_dirty_source_included": False, "full_repo_client_index_runtime_copies": 0}
    return payload, manifest


def build_image(target, tag, overlays, output):
    output.mkdir(parents=True, exist_ok=True)
    payload, manifest = source_context(overlays)
    (output / "source-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    with (output / "build.log").open("wb") as log:
        result = subprocess.run(["docker", "build", "--pull=false", "--network=none", "--target", target,
                                 "-t", tag, "-"], cwd=REPO, input=payload, stdout=log, stderr=subprocess.STDOUT, timeout=240)
    if result.returncode:
        raise RuntimeError("Frozen Go image build failed: " + str(output / "build.log"))
    for name, expected in manifest["overlay_sha256"].items():
        if digest((REPO / name).read_bytes()) != expected:
            raise RuntimeError("Owned build overlay changed: " + name)
    image = json.loads(subprocess.run(["docker", "image", "inspect", tag], check=True, capture_output=True).stdout)[0]
    manifest.update(target=target, image_id=image["Id"], image_user=image["Config"]["User"],
                    image_entrypoint=image["Config"]["Entrypoint"])
    (output / "image-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    return manifest
