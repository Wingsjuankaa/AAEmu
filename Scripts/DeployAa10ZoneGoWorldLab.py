"""Deploy only the owned private World image, with no players or Zone peers."""
from __future__ import annotations

import hashlib
import json
from pathlib import Path
import subprocess
import time

from PrepareAa10ZoneGoLab import prepare, PROFILE_ID
from RunAa10ZoneGoWorldProof import command, status

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
PROFILE = ROOT / "runtime/zonego-aa10"
BUILD = ROOT / "artifacts/zonego/world-build"


def units(zone=179, instance=0, limit=1024):
    raw = command(["docker", "run", "--rm", "--pull", "never", "--network", "aaemu10-zonego-lab_default",
                   "--read-only", "--cap-drop", "ALL", "--memory", "64m", "curlimages/curl:8.10.1",
                   "-fsS", "--max-time", "5", f"http://world:1280/api/world/zone-units?zone_id={zone}&instance_id={instance}&limit={limit}"], timeout=10).stdout
    return json.loads(raw)


def main():
    marker = json.loads((PROFILE / "profile.json").read_text(encoding="utf-8-sig"))
    assert marker["profile_id"] == PROFILE_ID and not marker["players_allowed"]
    manifest = json.loads((BUILD / "image-manifest.json").read_text())
    source = json.loads((BUILD / "source-manifest.json").read_text())
    assert manifest["package_set_matches_base"]
    assert hashlib.sha256((BUILD / "source-manifest.json").read_bytes()).hexdigest() == manifest["source_manifest_sha256"]
    for path in source["overlays"]:
        assert hashlib.sha256((REPO / path).read_bytes()).hexdigest() == source["source_files"][path], "Owned source changed since build"
    existing = json.loads(command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
    assert existing["Config"]["Labels"]["aaemu.profile"] == PROFILE_ID
    assert existing["Config"]["Labels"]["com.docker.compose.project"] == "aaemu10-zonego-lab"
    assert not existing["HostConfig"]["PortBindings"]
    if existing["State"]["Running"]:
        before = status()
        assert before["PlayerCount"] == 0 and not before["Zones"], "Drain owned peers before restarting the private World"
    else:
        # A crashed owned World has no live peers to drain. Identity, private
        # profile and no-published-port checks above still apply; never infer
        # drainage from a failed HTTP request to a running process.
        assert existing["State"]["Status"] == "exited", "Expected a running or exited owned World"
    prepare()
    result = command(["docker", "compose", "-p", "aaemu10-zonego-lab", "-f", str(PROFILE / "compose.json"), "up", "-d", "--no-deps", "world"], timeout=120)
    print(json.dumps({"private_world_recreated": True, "expected_image_id": manifest["image_id"], "production_lifecycle_changed": False}), flush=True)
    deadline = time.monotonic() + 180
    while time.monotonic() < deadline:
        actual = json.loads(command(["docker", "inspect", "aaemu10-zonego-lab-world-1"]).stdout)[0]
        assert actual["Image"] == manifest["image_id"]
        if not actual["State"]["Running"]:
            raise RuntimeError("Private World exited during startup; inspect its bounded container log")
        try:
            current, snapshot = status(), units()
            assert current["PlayerCount"] == 0 and not current["Zones"] and not snapshot["Units"]
            deployed = {**manifest, "deployed": True, "container_id": actual["Id"],
                        "zone_unit_observation_api_ready": True, "total_mirrored_npcs": snapshot["TotalMirroredNpcs"],
                        "production_lifecycle_changed": False}
            (BUILD / "deployment-latest.json").write_text(json.dumps(deployed, indent=2) + "\n")
            print(json.dumps(deployed), flush=True)
            return
        except (subprocess.SubprocessError, ValueError):
            time.sleep(2)
    raise RuntimeError("Private World API did not become ready within its observation deadline")


if __name__ == "__main__":
    main()
