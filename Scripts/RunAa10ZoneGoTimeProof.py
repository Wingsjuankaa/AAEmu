"""Offline native time predicates against every source spawner, in Linux Docker.

Does not connect to World or execute the native DLL. No live clock, events,
respawn queue or gameplay acceptance is implied by this predicate proof.
"""
from __future__ import annotations

import hashlib
import json
from pathlib import Path
import sqlite3
import struct
import subprocess

ROOT = Path(__file__).resolve().parent.parent.parent.parent
REPO = ROOT / "server/AAEmu"
OUT = ROOT / "artifacts/zonego/time"
GO = "golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
DATABASE_SHA = "87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f"
CATALOG_SHA = "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7"


def f32(value):
    return struct.unpack("<f", struct.pack("<f", value))[0]


def require(value, message):
    if not value:
        raise RuntimeError(message)


def reference(window, previous, hour):
    # Independent Python IEEE754 implementation of the verified AA10 operations.
    start, end, destroy = (f32(window[k]) for k in ("startTime", "endTime", "destroyTime"))
    now, previous = f32(hour), f32(previous)
    upper = f32(end + 24) if end <= start else end
    candidate = f32(now + 24) if now < start else now
    if f32(now - previous) < f32(-0.1):
        previous = f32(previous - 24)
    crossed = ((previous <= destroy < now) or
               (f32(previous + 24) <= destroy < f32(now + 24)))
    return {"SpawnWindowOpen": candidate < upper, "DestroyCrossed": destroy > f32(0.001) and crossed}


def prepare():
    source = Path("/data/game_decrypted.sqlite3")
    with source.open("rb") as stream:
        digest = hashlib.file_digest(stream, "sha256").hexdigest()
    require(digest == DATABASE_SHA, "Source SQLite identity differs")
    with sqlite3.connect(source.as_uri() + "?mode=ro&immutable=1", uri=True) as db:
        db.row_factory = sqlite3.Row
        rows = [dict(r) for r in db.execute("SELECT id,activation_state,startTime,endTime,destroyTime FROM npc_spawners ORDER BY id")]
    requests = [{"SpawnerType": r["id"], "PreviousHour": 0, "Hour": 0} for r in rows]
    shapes = {}
    for r in rows:
        require(r["activation_state"] in ("t", "f"), "Unknown source activation")
        key = (r["activation_state"], *(f32(r[k]) for k in ("startTime", "endTime", "destroyTime")))
        shapes.setdefault(key, r)
    for r in shapes.values():
        hours = {0., f32(.001), f32(.01), 5.5, 6., 12., 18., f32(23.9), 24.}
        for name in ("startTime", "endTime", "destroyTime"):
            h = f32(r[name])
            bits = struct.unpack("<I", struct.pack("<f", h))[0]
            hours.add(h)
            for adjacent in (bits - 1, bits + 1):
                if 0 <= adjacent <= 0xffffffff:
                    value = struct.unpack("<f", struct.pack("<I", adjacent))[0]
                    if 0 <= value <= 24:
                        hours.add(value)
        pairs = {(f32(p), h) for h in hours for p in (h, max(0, h-.01), min(24, h+.05), min(24, h+.2))}
        pairs.update({(f32(23.9), 0.), (f32(23.99), f32(.01)), (f32(10.2), f32(10.05))})
        for previous, hour in sorted(pairs):
            requests.append({"SpawnerType": r["id"], "PreviousHour": previous, "Hour": hour})
    path = Path("/out/samples.jsonl")
    path.write_text("".join(json.dumps(r, separators=(",", ":")) + "\n" for r in requests), encoding="utf-8")
    require(path.stat().st_size < 4*1024*1024, "Replay exceeds diagnostic input budget")
    Path("/out/source-windows.json").write_text(json.dumps(rows), encoding="utf-8")
    Path("/out/preparation.json").write_text(json.dumps({"source_spawners": len(rows), "distinct_time_and_activation_shapes": len(shapes), "samples": len(requests)}), encoding="utf-8")


def verify():
    rows = {r["id"]: r for r in json.loads(Path("/out/source-windows.json").read_text(encoding="utf-8"))}
    samples = Path("/out/samples.jsonl").read_text(encoding="utf-8").splitlines()
    results = Path("/out/results.jsonl").read_text(encoding="utf-8").splitlines()
    require(len(samples) == len(results), "Missing samples/results")
    for number, (a, b) in enumerate(zip(samples, results)):
        request, result = json.loads(a), json.loads(b)
        row = rows[request["SpawnerType"]]
        require(result["Sample"]["SpawnerType"] == request["SpawnerType"], "Sample owner differs")
        for name in ("PreviousHour", "Hour"):
            require(struct.pack("<f", result["Sample"][name]) == struct.pack("<f", request[name]), "Sample bits differ")
        for name in ("Start", "End", "Destroy"):
            field = name.lower() + "Time"
            require(struct.pack("<f", result["Window"][name]) == struct.pack("<f", row[field]), "Descriptor field differs")
        require(result["Window"]["InitiallyActive"] == (row["activation_state"] == "t"), "Activation differs")
        require(result["Decision"] == reference(row, request["PreviousHour"], request["Hour"]), f"Native time predicate differs at sample {number}")
        require(result["GameplayReady"] is False, "Predicate proof claimed gameplay")
    evidence = json.loads(Path("/out/preparation.json").read_text(encoding="utf-8"))
    evidence.update({"passed": False, "predicate_checks_passed": True, "profile": "offline-spawner-time-predicates-v1", "source_sqlite_sha256": DATABASE_SHA,
                     "catalog_sha256": CATALOG_SHA, "world_connections": 0, "gameplay_ready": False,
                     "live_clock_or_event_or_respawn_acceptance": False,
                     "hashes": {name: hashlib.sha256(Path("/out", name).read_bytes()).hexdigest() for name in ("samples.jsonl", "results.jsonl")}})
    Path("/out/time-proof-latest.json").write_text(json.dumps(evidence, indent=2)+"\n", encoding="utf-8")


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    (OUT / "time-proof-latest.json").write_text(json.dumps({"passed": False, "state": "running"})+"\n", encoding="utf-8")
    sources = [REPO / "Scripts/RunAa10ZoneGoTimeProof.py", *(REPO / "AAEmu.ZoneGo").rglob("*.go")]
    hashes = {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}
    base = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--cpus", "2", "--memory", "1g",
            "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "128"]
    mounts = ["-v", str(REPO / "Scripts/RunAa10ZoneGoTimeProof.py")+":/proof.py:ro", "-v", str(OUT)+":/out"]
    subprocess.run([*base, *mounts, "-v", str(ROOT / "data/sqlite/authoritative")+":/data:ro", PYTHON, "python", "-B", "/proof.py", "prepare"], check=True)
    subprocess.run([*base, "--tmpfs", "/tmp:rw,nosuid,size=256m", "-e", "GOTOOLCHAIN=local", "-e", "CGO_ENABLED=0", "-e", "GOMAXPROCS=2", "-e", "GOCACHE=/cache",
                    "-v", str(REPO / "AAEmu.ZoneGo")+":/src:ro", "-v", str(ROOT / "artifacts/zonego/go-cache")+":/cache",
                    "-v", str(OUT)+":/out", "-w", "/src", GO, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", "/out/zonetime", "./cmd/zonetime"], check=True)
    with (OUT / "results.jsonl").open("wb") as output, (OUT / "samples.jsonl").open("rb") as samples:
        subprocess.run([*base, "--user", "65532:65532", "-i", "-v", str(OUT)+":/out:ro",
                        "-v", str(ROOT / "artifacts/zonego/catalog")+":/catalog:ro", GO, "/out/zonetime",
                        "--catalog", "/catalog/catalog.zgpack", "--catalog-sha256", CATALOG_SHA], stdin=samples, stdout=output, check=True)
    subprocess.run([*base, *mounts, PYTHON, "python", "-B", "/proof.py", "verify"], check=True)
    require(hashes == {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sources}, "Source changed during proof")
    proof = json.loads((OUT / "time-proof-latest.json").read_text(encoding="utf-8"))
    proof["passed"] = True
    proof["source_provenance_verified"] = True
    proof["source_hashes"] = hashes
    proof["docker_images"] = {"go": GO, "python": PYTHON}
    proof["diagnostic_binary_sha256"] = hashlib.sha256((OUT / "zonetime").read_bytes()).hexdigest()
    (OUT / "time-proof-latest.json").write_text(json.dumps(proof, indent=2)+"\n", encoding="utf-8")
    print(json.dumps({k: proof[k] for k in ("passed", "source_spawners", "distinct_time_and_activation_shapes", "samples", "world_connections")}))


if __name__ == "__main__":
    import sys
    if len(sys.argv) == 2 and sys.argv[1] == "prepare":
        prepare()
    elif len(sys.argv) == 2 and sys.argv[1] == "verify":
        verify()
    elif len(sys.argv) == 1:
        main()
    else:
        raise SystemExit("Use no arguments on host; prepare/verify are container phases")
