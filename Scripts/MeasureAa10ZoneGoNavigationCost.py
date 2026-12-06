"""Three-run Linux benchmark of route allocations; not a functional Zone A/B."""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import io
import json
from pathlib import Path
import re
import statistics
import subprocess
import tarfile

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parents[1]
MODULE = REPO / "AAEmu.ZoneGo"
OUT = ROOT / "artifacts/zonego/navigation-cost"
DATA = ROOT / "artifacts/zonego/assets-179/extracted/game/worlds/main_world/paths/061_058"
GO = "golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
BASELINE_NAV_SHA = "da25b313763d88841b3c20fccc450b9c1443192b581d2cf04646840a74669616"
BASELINE_REV = "3c7f28ac0a7119397d4c8ca117f212211325cd10"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def write(name, value):
    (OUT / name).write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def main(phase):
    OUT.mkdir(parents=True, exist_ok=True)
    if phase != "before":
        require((OUT / "before.json").is_file(), "Measure the original source before applying the optimization")
    production = ("go.mod", "internal/asset/verified.go", "internal/geometry/netmission.go", "internal/geometry/vertices.go",
                  "internal/geometry/heightmap.go", "internal/geometry/navmesh.go")
    content = {}
    for name in production:
        if phase == "before":
            content[name] = subprocess.run(["git", "show", f"{BASELINE_REV}:AAEmu.ZoneGo/{name}"], cwd=REPO, capture_output=True, check=True).stdout
        else:
            content[name] = (MODULE / name).read_bytes()
    common_benchmark = "internal/geometry/navigation_benchmark_test.go"
    content[common_benchmark] = (MODULE / common_benchmark).read_bytes()
    if phase == "after":
        for name in ("internal/geometry/route_query.go", "internal/geometry/route_query_benchmark_test.go"):
            content[name] = (MODULE / name).read_bytes()
    require(phase != "before" or hashlib.sha256(content["internal/geometry/navmesh.go"]).hexdigest() == BASELINE_NAV_SHA, "Wrong baseline source")
    source_hashes = {"AAEmu.ZoneGo/" + name: hashlib.sha256(data).hexdigest() for name, data in content.items()}
    archive = io.BytesIO()
    with tarfile.open(fileobj=archive, mode="w") as tar:
        for name, data in content.items():
            entry = tarfile.TarInfo(name); entry.size = len(data); entry.mode = 0o644
            tar.addfile(entry, io.BytesIO(data))
    require(len(archive.getvalue()) <= 128 * 1024, "Minimal benchmark source exceeds 128 KiB budget")
    binary = OUT / f"nav-{phase}.test"
    with (OUT / f"{phase}-build.log").open("wb") as log:
        result = subprocess.run(["docker", "run", "--rm", "-i", "--pull", "never", "--network", "none", "--cpus", "2", "--memory", "1g",
                                 "-e", "GOTOOLCHAIN=local", "-e", "CGO_ENABLED=0", "-e", "GOMAXPROCS=2", "-e", "GOCACHE=/cache",
                                 "-v", str(ROOT / "artifacts/zonego/go-cache") + ":/cache", "-v", str(OUT) + ":/out", GO, "sh", "-c",
                                 f"mkdir -p /tmp/nav-module && tar -xf - -C /tmp/nav-module && cd /tmp/nav-module && go test -c -trimpath -o /out/nav-{phase}.test ./internal/geometry"],
                                input=archive.getvalue(), stdout=log, stderr=subprocess.STDOUT, timeout=120)
        require(result.returncode == 0, f"Container build failed; inspect {phase}-build.log")
    runtime_image = subprocess.run(["docker", "image", "inspect", "aaemu10-zonego:lab", "--format", "{{.Id}}"], capture_output=True, text=True, check=True).stdout.strip()
    records = []
    signatures = {}
    for run in range(1, 4):
        args = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
                "--pids-limit", "64", "--cpus", "2", "--memory", "64m", "-e", "GOMAXPROCS=2", "-e", "GOMEMLIMIT=48MiB", "-e", "ZONEGO_RETAIL_NAV_DIR=/data",
                "-v", str(OUT) + ":/bench:ro", "-v", str(DATA) + ":/data:ro", "--entrypoint", f"/bench/nav-{phase}.test", runtime_image,
                "-test.run=^$", "-test.bench=BenchmarkRetail", "-test.benchtime=100x", "-test.benchmem", "-test.count=1", "-test.timeout=45s"]
        result = subprocess.run(args, capture_output=True, timeout=60)
        (OUT / f"{phase}-run-{run}.log").write_bytes(result.stdout + result.stderr)
        require(result.returncode == 0, f"Benchmark failed; inspect {phase}-run-{run}.log")
        output = result.stdout.decode("utf-8")
        rows = re.findall(r"^(BenchmarkRetail\w+/[^\s]+)-2\s+(\d+)\s+([\d.]+) ns/op\s+(\d+) B/op\s+(\d+) allocs/op", output, re.M)
        require(len(rows) == (4 if phase == "before" else 8), "Missing benchmark cases")
        records.extend({"run": run, "case": case, "iterations": int(n), "queries_per_iteration": 500 if "Batch500" in case else 1,
                        "ns_per_iteration": float(ns), "bytes_per_iteration": int(size), "allocations_per_iteration": int(allocs)} for case, n, ns, size, allocs in rows)
        for case, reusable, digest in re.findall(r"nav_signature case=(\S+) reusable=(true|false) sha256=([a-f0-9]{64})", output):
            key = case + ("/reused" if reusable == "true" else "/default")
            require(key not in signatures or signatures[key] == digest, "Route signature changed within a phase")
            signatures[key] = digest
    require(len(signatures) == (4 if phase == "before" else 8), "Missing route/negative signatures")
    report = {"schema_version": 2, "phase": phase, "measured_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
              "go_image": GO, "runtime_base_image": runtime_image, "binary_sha256": sha(binary), "binary_bytes": binary.stat().st_size,
              "source_files": source_hashes, "inputs": {name: sha(DATA / name) for name in ("netmission0.bai", "vertsmission0.bai")},
              "source_context_bytes": len(archive.getvalue()), "baseline_commit": BASELINE_REV,
              "runtime_limits": {"memory_bytes": 64 * 1024**2, "gomemlimit": "48MiB", "cpus": 2, "pids": 64, "read_only": True, "network": "none"},
              "fixed_iterations": 100, "runs": 3, "records": records, "signatures": signatures, "functional_zone_memory_saving_measured": False}
    write(phase + ".json", report)
    medians = {name: {field: statistics.median(r[field] for r in records if r["case"] == name) for field in ("ns_per_iteration", "bytes_per_iteration", "allocations_per_iteration")}
               for name in sorted({r["case"] for r in records})}
    if phase == "after":
        before = json.loads((OUT / "before.json").read_text(encoding="utf-8"))
        require(before["inputs"] == report["inputs"] and before["go_image"] == GO, "A/B input/compiler identity mismatch")
        require(before["runtime_base_image"] == report["runtime_base_image"], "A/B runtime base image changed")
        require(before["source_files"]["AAEmu.ZoneGo/" + common_benchmark] == source_hashes["AAEmu.ZoneGo/" + common_benchmark], "A/B benchmark code changed")
        for case in ("npc8172", "npc11974", "search_limit", "planning_batch_500"):
            require(before["signatures"][case + "/default"] == signatures[case + "/default"] == signatures[case + "/reused"], "A/B route geometry, visited count or error changed")
        write("comparison-latest.json", {"before": before, "after": report, "route_signatures_equal": True, "functional_zone_memory_saving_measured": False})
    print(json.dumps({"phase": phase, "medians": medians, "functional_zone_memory_saving_measured": False}), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--phase", choices=("before", "after"), required=True)
    main(parser.parse_args().phase)
