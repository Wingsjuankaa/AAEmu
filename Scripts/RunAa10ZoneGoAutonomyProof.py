"""Validate the current autonomous-owner building blocks in a bounded Linux container.

The source tar exists only in RAM. This proves Go contracts/adapter behavior;
real World factory/effects require the separate connected SDK probe.
"""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
from pathlib import Path
import re
import subprocess

from BuildAa10ZoneGoImage import REPO, source_context

ROOT = REPO.parents[1]
BASE = "bbcca4ab119443f2e0f71bdac72376a694a750b0"
GO = "golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
FACT_VECTOR = ROOT / "artifacts/zonego/world-threat-facts-lab/wire-vectors.json"
FACT_SHA = "b01812c947e8c5f5e4b6d198cbd5b65d725632d65221736322bb08276c9f972c"
RNE_VECTOR = ROOT / "artifacts/zonego/aggro-contract-frontier/mutation-v4/numeric-vectors.v4.json"
RNE_SHA = "bc8c0d8a6c3613474ed592881969ee5bacd4da011fd40a9ca5ba84a53f2d08b7"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def save(path, value):
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--source-freeze", required=True, type=Path)
    parser.add_argument("--base-commit", default=BASE)
    parser.add_argument("--output", type=Path, default=ROOT / "artifacts/zonego/autonomous-owner-go-proof")
    args = parser.parse_args()
    output = args.output.resolve()
    assert output.is_relative_to(ROOT / "artifacts/zonego")
    freeze_path = args.source_freeze.resolve()
    freeze = json.loads(freeze_path.read_text(encoding="utf-8-sig"))
    base = args.base_commit
    assert len(base) == 40 and all(c in "0123456789abcdef" for c in base)
    assert freeze["base_head"] == base and sha(FACT_VECTOR) == FACT_SHA and sha(RNE_VECTOR) == RNE_SHA
    overlays = freeze["source_hashes"]
    assert 1 <= len(overlays) <= 48
    assert all(p.startswith("AAEmu.ZoneGo/") and sha(REPO / p) == h for p, h in overlays.items())
    payload, manifest = source_context(list(overlays))
    assert manifest["source_commit"] == base and manifest["overlay_sha256"] == overlays
    assert all(sha(REPO / p) == h for p, h in manifest["source_sha256"].items()), "Compiled Go context differs from working source; complete the explicit source freeze before building"
    registry = REPO / "AAEmu.ZoneGo/scripts/test.sh"
    declared = []
    for p in manifest["source_sha256"]:
        if p.endswith("_test.go"):
            declared.extend(re.findall(r"^func (Fuzz\w+)\(", (REPO / p).read_text(encoding="utf-8"), re.M))
    registered = re.findall(r"-fuzz=\^?(Fuzz\w+)", registry.read_text(encoding="utf-8"))
    assert len(declared) == len(set(declared)) == len(registered) == len(set(registered)) == 84
    assert set(declared) == set(registered)
    method = Path(__file__).resolve()
    method_sha, freeze_sha = sha(method), sha(freeze_path)
    output.mkdir(parents=True, exist_ok=True)
    run = output / dt.datetime.now(dt.timezone.utc).strftime("run-%Y%m%dT%H%M%S%fZ")
    run.mkdir()
    save(run / "source-manifest.json", manifest)
    (run / "source-freeze-input.json").write_bytes(freeze_path.read_bytes())
    shell = """set -eu
tar -xf - -C /src
cd /src
go version
go test ./internal/wire ./internal/entity ./internal/aggro ./internal/actorpeer ./internal/runtimeowner ./internal/lab ./cmd/zoneworker -count=1 -v
go vet ./...
go build -trimpath -o /out/zoneworker ./cmd/zoneworker
sha256sum /out/zoneworker
"""
    geometry_scene_tests = "AAEmu.ZoneGo/internal/geometry/static_scene_lab.go" in manifest["source_sha256"]
    if geometry_scene_tests:
        shell = shell.replace("go vet ./...", "go test ./internal/geometry -run '^Test(CompiledStaticScene|SharedQuery|QueryReuses|IndexedQueue|WorkspaceAllocation|IndependentQueries|StaticMeshProjection)' -count=1 -v\ngo vet ./...")
    (run / "run.sh").write_text(shell, encoding="utf-8", newline="\n")
    command = ["docker", "run", "--rm", "-i", "--pull", "never", "--network", "none", "--read-only",
        "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "1g", "--pids-limit", "128",
        "--tmpfs", "/src:rw,exec,nosuid,size=32m", "--tmpfs", "/tmp:rw,exec,nosuid,size=256m",
        "--mount", f"type=bind,source={ROOT}/artifacts/zonego/go-cache,target=/cache",
        "--mount", f"type=bind,source={FACT_VECTOR},target=/inputs/world-threat-vectors.json,readonly",
        "--mount", f"type=bind,source={RNE_VECTOR},target=/inputs/rne-vectors.json,readonly",
        "--mount", f"type=bind,source={run},target=/out",
        "-e", "GOCACHE=/cache", "-e", "GOMAXPROCS=2", "-e", "CGO_ENABLED=0", "-e", "GOTOOLCHAIN=local",
        "-e", "ZONEGO_WORLD_THREAT_FACTS_VECTORS=/inputs/world-threat-vectors.json",
        "-e", "ZONEGO_AGGRO_COMPONENT_VECTORS=/inputs/rne-vectors.json",
        "--entrypoint", "sh", GO, "-c", shell]
    started = dt.datetime.now(dt.timezone.utc).isoformat()
    with (run / "execution.log").open("wb") as log:
        result = subprocess.run(command, input=payload, stdout=log, stderr=subprocess.STDOUT, timeout=240)
    log = (run / "execution.log").read_bytes()
    stable = (all(sha(REPO / p) == h for p, h in manifest["source_sha256"].items()) and
              all(sha(REPO / p) == h for p, h in overlays.items()) and
              sha(FACT_VECTOR) == FACT_SHA and sha(RNE_VECTOR) == RNE_SHA)
    passed = [n.decode() for n in re.findall(rb"^--- PASS: (Test\w+)", log, re.M)]
    skipped = [n.decode() for n in re.findall(rb"^--- SKIP: (\w+)", log, re.M)]
    ok = result.returncode == 0 and stable and not skipped and b"go version go1.27.4 linux/amd64" in log
    proof = dict(schema_version=1, succeeded=ok, source_base_commit=base,
        geometry_scene_tests_included=geometry_scene_tests,
        started_utc=started, completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(),
        run_relative=run.name, method_sha256=method_sha, source_freeze_sha256=freeze_sha,
        source_sha256=manifest["source_sha256"], own_overlays=overlays,
        source_context_sha256=manifest["context_sha256"], source_context_bytes=manifest["context_bytes"],
        source_manifest_sha256=sha(run / "source-manifest.json"), execution_log_sha256=sha(run / "execution.log"),
        command=command, exit_code=result.returncode, sources_stable=stable,
        test_names=passed, total_focal_tests_passed=len(passed), skipped_tests=skipped,
        registered_fuzz_targets=len(registered), fuzz_registry_sha256=sha(registry),
        fuzz_campaigns_repeated_by_this_runner=False,
        mandatory_World_facts_vectors_SHA256=FACT_SHA,
        mandatory_aggro_RNE_vectors_SHA256=RNE_SHA,
        CLI_ELF_SHA256=sha(run / "zoneworker") if (run / "zoneworker").exists() else None,
        real_World_effects_proven_by_this_runner=False, functional_zone_memory_saving_measured=False,
        full_goal_complete=False)
    save(run / "proof.json", proof)
    save(output / "proof-latest.json", proof)
    assert sha(method) == method_sha and sha(freeze_path) == freeze_sha
    print(json.dumps({k: proof[k] for k in ("succeeded", "total_focal_tests_passed", "exit_code", "CLI_ELF_SHA256")}))
    assert ok, str(run / "execution.log")


if __name__ == "__main__":
    main()
