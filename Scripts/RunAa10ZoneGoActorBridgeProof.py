"""Frozen C# sender -> private TCP -> real GoActorSession, no World services.

Private CLI sources are bounded method artifacts, not production Go edits.
No author unit/vet/fuzz suites are repeated by this integration proof.
"""
from __future__ import annotations

import datetime as dt
import argparse
import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import time

sys.dont_write_bytecode = True
REPO = Path(__file__).resolve().parents[1]
ROOT = REPO.parent.parent
OUT = ROOT / "artifacts/zonego/go-actor-bridge-proof"
PRIVATE = OUT / "private"
GO = "golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
SDK = "mcr.microsoft.com/dotnet/sdk@sha256:cc02b814237a76c4735fb6eeee87181597b5e56f2ce458a435e527674d91f4d7"
FROZEN = ROOT / "artifacts/zonego/go-actor-session-lab/proof-latest.json"
CS_SEAL = ROOT / "artifacts/zonego/go-actor-bridge-lab/validation.json"


def sha(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def require(condition, message):
    if not condition:
        raise ValueError(message)


def main(reuse_go=None):
    sys.path.insert(0, str(REPO / "Scripts"))
    import BuildAa10ZoneGoImage as build
    frozen = json.loads(FROZEN.read_text(encoding="utf-8"))
    cs = json.loads(CS_SEAL.read_text(encoding="utf-8"))
    overlay = frozen["source_hashes"]
    require(len(overlay) == 6, "exact Root six Go overlays required")
    require(all(sha(REPO / n) == h for n, h in overlay.items()), "receiver source freeze changed")
    csharp = {n: h for n, h in cs["source_hashes"].items() if n.startswith("AAEmu.WorldServer/")}
    require(len(csharp) == 3 and all(sha(REPO / n) == h for n, h in csharp.items()), "C# frozen production changed")
    method = Path(__file__)
    inputs = [*PRIVATE.glob("*"), method, FROZEN, CS_SEAL, REPO / "Scripts/BuildAa10ZoneGoImage.py",
              REPO / "AAEmu.ZoneGo/internal/wire/testdata/player-fixtures.json",
              REPO / "AAEmu.ZoneGo/internal/entity/testdata/content.zgpack",
              REPO / "AAEmu.Game/bin/Release/net10.0/AAEmu.Game.dll",
              REPO / "AAEmu.Commons/bin/Release/net10.0/AAEmu.Commons.dll"]
    before = {str(p): sha(p) for p in inputs if p.is_file()}
    require(sha(inputs[-4]) == "806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2", "Player source fixture pin")
    require(sha(inputs[-3]) == "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485", "synthetic NPC content pin")
    OUT.mkdir(parents=True, exist_ok=True)
    run = OUT / dt.datetime.now(dt.timezone.utc).strftime("run-%Y%m%dT%H%M%S%fZ")
    run.mkdir()
    original_git = build.git
    def pin(*args):
        return (frozen["source_base_commit"] + "\n").encode() if args == ("rev-parse", "HEAD") else original_git(*args)
    build.git = pin
    try:
        context, manifest = build.source_context(list(overlay))
    finally:
        build.git = original_git
    require(manifest["overlay_sha256"] == overlay, "Root context overlay mismatch")
    private_go = (PRIVATE / "go-main.go").read_bytes()
    buf = io.BytesIO()
    with tarfile.open(fileobj=io.BytesIO(context), mode="r:") as old, tarfile.open(fileobj=buf, mode="w:") as new:
        for member in old:
            require(member.isfile(), "source RAM context file only")
            new.addfile(member, old.extractfile(member))
        info = tarfile.TarInfo("cmd/zoneactorbridgeproof/main.go")
        info.size, info.mode, info.mtime = len(private_go), 0o644, 0
        new.addfile(info, io.BytesIO(private_go))
    payload = buf.getvalue()
    require(len(payload) < 16 * 1024 * 1024, "RAM context budget")
    manifest.update(private_CLI_source_SHA256=hashlib.sha256(private_go).hexdigest(),
                    context_with_private_bytes=len(payload), context_with_private_SHA256=hashlib.sha256(payload).hexdigest(),
                    source_CSharp=csharp, input_hashes=before)
    (run / "source-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    timings = []
    def execute(name, command, data=None, timeout=240):
        start = dt.datetime.now(dt.timezone.utc); clock = time.monotonic()
        with (run / (name + ".log")).open("wb") as log:
            result = subprocess.run(command, input=data, stdout=log, stderr=subprocess.STDOUT, timeout=timeout)
        timings.append(dict(name=name, started_utc=start.isoformat(), completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(), seconds=time.monotonic()-clock, exit=result.returncode))
        (run / "timings.json").write_text(json.dumps(timings, indent=2) + "\n", encoding="utf-8")
        require(result.returncode == 0, name + " failed: " + str(run / (name + ".log")))
    base = ["docker", "run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "1g", "--pids-limit", "128", "--tmpfs", "/tmp:rw,exec,nosuid,size=384m"]
    go_binary = run / "actor-go"
    if reuse_go is not None:
        previous = Path(reuse_go).resolve()
        previous.relative_to(OUT.resolve())
        prior = json.loads((previous / "source-manifest.json").read_text(encoding="utf-8"))
        require(prior["source_sha256"] == manifest["source_sha256"] and prior["private_CLI_source_SHA256"] == manifest["private_CLI_source_SHA256"] and
                prior["context_with_private_SHA256"] == manifest["context_with_private_SHA256"], "reused Go ELF source differs")
        go_binary = previous / "actor-go"
        require(go_binary.is_file(), "reused Go ELF missing")
        manifest["reused_Go_build"] = {"path":str(go_binary), "sha256":sha(go_binary), "source_manifest_sha256":sha(previous / "source-manifest.json")}
        (run / "source-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    else:
        execute("build-go", [*base, "-i", "--tmpfs", "/src:rw,nosuid,size=32m", "--mount", "type=bind,source="+str(run)+",target=/out", "--mount", "type=bind,source="+str(ROOT/"artifacts/zonego/go-cache")+",target=/cache", GO, "sh", "-c",
                             "tar -xf - -C /src && cd /src && gofmt -w cmd/zoneactorbridgeproof/main.go && sha256sum cmd/zoneactorbridgeproof/main.go > /out/private-go-formatted.sha256 && GOCACHE=/cache GOMAXPROCS=2 CGO_ENABLED=0 GOTOOLCHAIN=local go build -o /out/actor-go ./cmd/zoneactorbridgeproof"], payload)
    dotnet = [*base, "-e", "DOTNET_CLI_HOME=/tmp/cli", "-e", "NUGET_PACKAGES=/tmp/nuget", "-e", "DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1", "-e", "DOTNET_CLI_TELEMETRY_OPTOUT=1",
              "--mount", "type=bind,source="+str(PRIVATE)+",target=/proofsrc,readonly", "--mount", "type=bind,source="+str(REPO)+",target=/repo,readonly", "--mount", "type=bind,source="+str(run)+",target=/out"]
    execute("build-csharp", [*dotnet, SDK, "dotnet", "build", "/proofsrc/ActorInterop.csproj", "--configfile", "/proofsrc/NuGet.Config", "-p:BaseIntermediateOutputPath=/tmp/obj/", "-p:MSBuildProjectExtensionsPath=/tmp/obj/", "-o", "/out/bin"])
    execute("interop", [*base, "--mount", "type=bind,source="+str(run)+",target=/out", "--mount", "type=bind,source="+str(go_binary)+",target=/actor-go,readonly", "--mount", "type=bind,source="+str(REPO/"AAEmu.Game/bin/Release/net10.0")+",target=/repo/AAEmu.Game/bin/Release/net10.0,readonly", "--mount", "type=bind,source="+str(REPO/"AAEmu.Commons/bin/Release/net10.0")+",target=/repo/AAEmu.Commons/bin/Release/net10.0,readonly", "--mount", "type=bind,source="+str(REPO/"AAEmu.ZoneGo/internal/wire/testdata/player-fixtures.json")+",target=/players.json,readonly", "--mount", "type=bind,source="+str(REPO/"AAEmu.ZoneGo/internal/entity/testdata/content.zgpack")+",target=/catalog.zgpack,readonly", SDK, "dotnet", "/out/bin/ActorInterop.dll", "/actor-go", "/players.json", "/out"])
    result = json.loads((run / "interop-result.json").read_text(encoding="utf-8"))
    require(result["succeeded"] and len(result["sessions"]) == 4, "actual interop scenario totals")
    require(before == {n:sha(Path(n)) for n in before} and overlay == {n:sha(REPO/n) for n in overlay} and csharp == {n:sha(REPO/n) for n in csharp}, "source changed during proof")
    proof = dict(schema_version=1, succeeded=True, completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(), run_relative=run.relative_to(OUT).as_posix(),
                 source_base_commit=frozen["source_base_commit"], source_hashes={**overlay, **csharp, method.relative_to(REPO).as_posix():sha(method)},
                 source_context_RAM_bytes=len(payload), source_context_SHA256=hashlib.sha256(payload).hexdigest(), private_inputs=before, timings=timings,
                 actual_receiver="entity.GoActorSession with wire full Player/NPC codecs and owned public Registry pool",
                 fresh_NPC_managed_writer=True, CSharp_Player_bodies=11, TCP_sessions=4, assertions=result["assertions"],
                 Go_ELF_SHA256=sha(go_binary), Go_ELF_path=str(go_binary), Go_ELF_reused=bool(reuse_go), CSharp_DLL_SHA256=sha(run/"bin/ActorInterop.dll"),
                 existing_services_connected=False, World_or_ZoneLoaded_or_aggro_table_enabled=False, source_before_after_equal=True,
                 author_unit_vet_fuzz_repeated=False, root87_scope_separate=True,
                 artifacts={p.relative_to(run).as_posix():dict(bytes=p.stat().st_size,sha256=sha(p)) for p in sorted(run.rglob("*")) if p.is_file()})
    (run/"proof.json").write_text(json.dumps(proof,indent=2)+"\n",encoding="utf-8")
    (OUT/"proof-latest.json").write_text(json.dumps(proof,indent=2)+"\n",encoding="utf-8")
    print(json.dumps({k:proof[k] for k in ["succeeded","run_relative","TCP_sessions","assertions","fresh_NPC_managed_writer"]}))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--reuse-go", help="previous owned run with exactly identical Go sources/context")
    main(parser.parse_args().reuse_go)
