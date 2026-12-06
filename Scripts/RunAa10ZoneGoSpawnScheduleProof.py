"""Source delay rules and bounded population scheduling, entirely offline Linux.

No World connection, actor creation, native DLL execution or gameplay acceptance.
"""
from __future__ import annotations

import hashlib
import json
from pathlib import Path
import sqlite3
import struct
import subprocess
import sys

GO = "golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
PYTHON = "python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"
DATABASE_SHA = "87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f"
CATALOG_SHA = "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7"


def require(value, message):
    if not value:
        raise RuntimeError(message)


def f32(value):
    return struct.unpack("<f", struct.pack("<f", value))[0]


def delay(row, uniform):
    lo, hi, u = f32(row["spawn_delay_min"]), f32(row["spawn_delay_max"]), f32(uniform)
    return int(f32(f32(f32(u * f32(hi-lo)) + lo) * 1000))


class Reference:
    """Exhaustive sorted dictionary model; no heap/index code shared with Go."""
    def __init__(self, row):
        self.row = row
        self.owned, self.jobs = set(), {}
        self.active = False
        self.order = self.token = self.last = self.retry = self.observed = 0

    def push(self, key, due, retry):
        self.order += 1
        self.jobs[key] = {"Key": key, "DueMS": due, "RetryMS": retry, "Order": self.order}

    def front(self):
        return min(self.jobs.values(), key=lambda j: (j["DueMS"], -j["Order"])) if self.jobs else None

    def apply(self, action):
        now, op = action["NowMS"], action["Op"]
        require(now >= self.observed, "Reference clock regression")
        attempt = None
        if op == "activate":
            self.jobs.clear()
            self.order = 0
            for key in range(self.row["maxPopulation"]):
                if key not in self.owned:
                    self.push(key, now, action["RetryMS"])
            self.active = True
        elif op == "deactivate":
            self.jobs.clear()
            self.order = 0
            self.active = False
        elif op == "release":
            key = action["Key"]
            require(key in self.owned, "Reference released an unowned unit")
            self.owned.remove(key)
            self.push(key, now+delay(self.row, action["Uniform"]), 1000)
        elif op == "attempt":
            front = self.front()
            force = len(self.owned) < self.row["min_population"]
            if self.active and action["WindowOpen"] and len(self.owned) < self.row["maxPopulation"] and now-self.last >= self.retry and front is not None and (force or now >= front["DueMS"]):
                self.token += 1
                attempt = {"Key": front["Key"], "Token": self.token, "StartedMS": now, "RetryMS": front["RetryMS"], "ForceMinimum": force}
                self.last = now
                result = action["Result"]
                if result == 0:
                    del self.jobs[front["Key"]]
                    self.owned.add(front["Key"])
                    self.retry = front["RetryMS"]
                else:
                    self.retry = {1: 1000, 2: 60000, 3: 600000}[result]
        else:
            raise RuntimeError("Unknown reference action")
        self.observed = now
        state = {"Active": self.active, "Reserved": len(self.owned), "Queued": len(self.jobs), "Vacant": self.row["maxPopulation"]-len(self.owned)-len(self.jobs),
                 "LastObservedMS": now, "LastAttemptMS": self.last, "RetryMS": self.retry, "InFlight": False}
        return attempt, state, self.front()


def trace(row):
    def action(op, now, **fields):
        return {"Op": op, "NowMS": now, "RetryMS": 0, "WindowOpen": True, "Key": 0, "Uniform": 0, "Result": 0, **fields}
    key = row["maxPopulation"]-1
    a = action
    beyond_i32 = 2147483647+10000
    return [a("activate", 0, RetryMS=1000), a("attempt", 0), a("attempt", 999), a("attempt", 1000, WindowOpen=False),
            a("release", 1000, Key=key, Uniform=.5), a("activate", 1000, RetryMS=100), a("attempt", 1000, Result=1), a("attempt", 1999),
            a("attempt", 2000, Result=2), a("attempt", 61999), a("attempt", 62000, Result=3), a("attempt", 661999), a("attempt", 662000),
            a("deactivate", 662000), a("release", 662000, Key=key, Uniform=.25), a("activate", 662000, RetryMS=100),
            a("attempt", 662099), a("attempt", 662100), a("attempt", 662200), a("activate", beyond_i32, RetryMS=100), a("attempt", beyond_i32)]


def prepare():
    source = Path("/data/game_decrypted.sqlite3")
    with source.open("rb") as stream:
        require(hashlib.file_digest(stream, "sha256").hexdigest() == DATABASE_SHA, "Source SQLite identity differs")
    db = sqlite3.connect(source.as_uri()+"?mode=ro&immutable=1", uri=True)
    db.row_factory = sqlite3.Row
    try:
        rows = [dict(r) for r in db.execute("SELECT id,min_population,maxPopulation,spawn_delay_min,spawn_delay_max FROM npc_spawners ORDER BY id")]
    finally:
        db.close()
    uniforms = [0., struct.unpack("<f", struct.pack("<I", 1))[0], f32(.0001), f32(.1234567), .5, struct.unpack("<f", struct.pack("<I", 0x3f7fffff))[0], 1.]
    shapes = {}
    requests = []
    for row in rows:
        shape = tuple(row[k] for k in ("min_population", "maxPopulation", "spawn_delay_min", "spawn_delay_max"))
        actions = trace(row) if shape not in shapes else []
        shapes.setdefault(shape, row)
        requests.append({"SpawnerType": row["id"], "Uniforms": uniforms, "Actions": actions})
    Path("/out/source-rules.json").write_text(json.dumps(rows), encoding="utf-8")
    path = Path("/out/samples.jsonl")
    path.write_text("".join(json.dumps(r, separators=(",", ":"))+"\n" for r in requests), encoding="utf-8")
    require(path.stat().st_size < 16*1024*1024, "Replay exceeds input budget")
    Path("/out/preparation.json").write_text(json.dumps({"source_spawners": len(rows), "distinct_rule_shapes": len(shapes), "delay_samples": len(rows)*len(uniforms), "trace_steps": len(shapes)*len(trace(rows[0]))}), encoding="utf-8")


def verify():
    rows = {r["id"]: r for r in json.loads(Path("/out/source-rules.json").read_text())}
    seen = set()
    with Path("/out/samples.jsonl").open() as inputs, Path("/out/results.jsonl").open() as results:
        for line in inputs:
            s, result = json.loads(line), json.loads(next(results))
            row = rows[s["SpawnerType"]]
            require(result["Sample"]["SpawnerType"] == s["SpawnerType"] and s["SpawnerType"] not in seen, "Lost/duplicate owner")
            seen.add(s["SpawnerType"])
            r = result["Rules"]
            require(r["Min"] == row["min_population"] and r["Max"] == row["maxPopulation"], "Population limits differ")
            for field, column in (("DelayMin", "spawn_delay_min"), ("DelayMax", "spawn_delay_max")):
                require(struct.pack("<f", r[field]) == struct.pack("<f", row[column]), "Source delay bits differ")
            require(len(result["Sample"]["Uniforms"]) == len(s["Uniforms"]), "Uniform samples lost")
            for actual, expected in zip(result["Sample"]["Uniforms"], s["Uniforms"]):
                require(struct.pack("<f", actual) == struct.pack("<f", expected), "Uniform sample bits differ")
            require(result["DelaysMS"] == [delay(row, u) for u in s["Uniforms"]], "Delay/truncation differs")
            steps = result.get("Steps", [])
            require(len(steps) == len(s["Actions"]), "Trace steps lost")
            model = Reference(row)
            for action, step in zip(s["Actions"], steps):
                attempt, state, front = model.apply(action)
                require(step["Action"] == action and step["Ready"] == (attempt is not None), "Attempt gate/action differs")
                require(step.get("Attempt") == attempt and step["State"] == state and step.get("Front") == front, "Independent controller model differs")
            require(result["GameplayReady"] is False, "Offline scheduling claimed gameplay")
        require(not results.read(), "Extra replay results")
    require(seen == set(rows), "Source spawners omitted")
    evidence = json.loads(Path("/out/preparation.json").read_text())
    evidence.update({"passed": False, "delay_and_trace_checks_passed": True, "live_respawn_accepted": False, "world_connections": 0, "functional_memory_saving_measured": False})
    Path("/out/spawn-schedule-proof-latest.json").write_text(json.dumps(evidence, indent=2)+"\n")


def main():
    REPO = Path(__file__).resolve().parents[1]
    ROOT = REPO.parents[1]
    OUT = ROOT / "artifacts/zonego/spawn-schedule"
    OUT.mkdir(parents=True, exist_ok=True)
    manifest = OUT / "spawn-schedule-proof-latest.json"
    manifest.write_text(json.dumps({"passed": False, "state": "running"})+"\n")
    paths = [Path(__file__), *(REPO / "AAEmu.ZoneGo").rglob("*.go")]
    hashes = {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
    base = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "128", "--cpus", "2", "--memory", "1g"]
    mounts = ["-v", str(Path(__file__))+":/proof.py:ro", "-v", str(OUT)+":/out"]
    subprocess.run([*base, *mounts, "-v", str(ROOT / "data/sqlite/authoritative")+":/data:ro", PYTHON, "python", "-B", "/proof.py", "prepare"], check=True)
    subprocess.run([*base, "--tmpfs", "/tmp:rw,nosuid,size=256m", "-e", "GOTOOLCHAIN=local", "-e", "CGO_ENABLED=0", "-e", "GOMAXPROCS=2", "-e", "GOCACHE=/cache",
                    "-v", str(REPO / "AAEmu.ZoneGo")+":/src:ro", "-v", str(ROOT / "artifacts/zonego/go-cache")+":/cache", "-v", str(OUT)+":/out", "-w", "/src", GO,
                    "go", "build", "-trimpath", "-ldflags=-s -w", "-o", "/out/zonespawn", "./cmd/zonespawn"], check=True)
    with (OUT / "samples.jsonl").open("rb") as inputs, (OUT / "results.jsonl").open("wb") as results:
        subprocess.run([*base, "--user", "65532:65532", "-i", "-v", str(OUT)+":/out:ro", "-v", str(ROOT / "artifacts/zonego/catalog")+":/catalog:ro", GO, "/out/zonespawn",
                        "--catalog", "/catalog/catalog.zgpack", "--catalog-sha256", CATALOG_SHA], stdin=inputs, stdout=results, check=True)
    subprocess.run([*base, *mounts, PYTHON, "python", "-B", "/proof.py", "verify"], check=True)
    require(hashes == {str(p.relative_to(REPO)): hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}, "Source changed during proof")
    evidence = json.loads(manifest.read_text())
    evidence.update({"passed": True, "source_hashes": hashes, "source_provenance_verified": True, "source_sqlite_sha256": DATABASE_SHA, "catalog_sha256": CATALOG_SHA,
                     "docker_images": {"go": GO, "python": PYTHON}, "binary_sha256": hashlib.sha256((OUT / "zonespawn").read_bytes()).hexdigest(),
                     "artifacts": {name: hashlib.sha256((OUT / name).read_bytes()).hexdigest() for name in ("samples.jsonl", "results.jsonl", "source-rules.json")}})
    manifest.write_text(json.dumps(evidence, indent=2)+"\n")
    print(json.dumps({"spawn_schedule_proof": "passed", **{k: evidence[k] for k in ("source_spawners", "distinct_rule_shapes", "delay_samples", "trace_steps")}, "live_respawn_accepted": False}), flush=True)


if __name__ == "__main__":
    if len(sys.argv) == 2 and sys.argv[1] in ("prepare", "verify"):
        globals()[sys.argv[1]]()
    else:
        main()
