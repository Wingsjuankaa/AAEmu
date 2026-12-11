"""Validate the native terrain source profile with frozen Go sources in Linux."""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
from pathlib import Path
import re
import subprocess
import time

from BuildAa10ZoneGoImage import REPO, build_image
from RunAa10ZoneGoCompiledAssetsProof import ROOT, NAV, PYTHON

OUT = ROOT / "artifacts/zonego/native-terrain-proof"
ASSET = ROOT / "forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/cells/000_000/client/terrain/heightmap.dat"
VECTORS = NAV / "terrain-inputs/derived-native-terrain-inputs.v1.json"
SHA = "230524b2111fda2bc45093cf834a6a6aa34d9bad1ae471e7c37614a4c3e98943"
OVERLAYS = ["AAEmu.ZoneGo/Dockerfile", "AAEmu.ZoneGo/internal/geometry/nativeterrain.go",
            "AAEmu.ZoneGo/internal/geometry/nativeterrain_test.go", "AAEmu.ZoneGo/cmd/zonenativeterrain/main.go",
            "AAEmu.ZoneGo/internal/geometry/nativeterrain_height.go", "AAEmu.ZoneGo/internal/geometry/nativeterrain_height_test.go"]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--scene-inputs',type=Path,help='optional authenticated source cohort for height queries; no Native level registration or actor mutation')
    args=parser.parse_args()
    OUT.mkdir(exist_ok=True)
    run_out = OUT / dt.datetime.now(dt.timezone.utc).strftime("run-%Y%m%dT%H%M%S%fZ")
    run_out.mkdir()
    scripts = {name: sha(REPO / name) for name in ["Scripts/RunAa10ZoneGoNativeTerrainProof.py", "Scripts/BuildAa10ZoneGoImage.py", "Scripts/RunAa10ZoneGoCompiledAssetsProof.py"]}
    assert sha(ASSET) == SHA
    vector_sha = sha(VECTORS)
    reference = json.loads(VECTORS.read_text())
    assert reference["asset_sha256"] == SHA and len(reference["queries"]) == 6400
    scene_inputs=args.scene_inputs.resolve() if args.scene_inputs else None
    scene_inputs_sha=None;scene=None;scene_asset=None;terrain=None;origin=None;scene_cell=None
    if scene_inputs:
        assert scene_inputs.is_relative_to(ROOT/'artifacts/zonego') and scene_inputs.stat().st_size<=128<<10
        scene_inputs_sha=sha(scene_inputs)
        scene=json.loads(scene_inputs.read_text())
        terrain=scene['files']['terrain'];scene_asset=Path(terrain['path']).resolve()
        assert scene_asset.is_relative_to(ROOT/'artifacts/zonego')
        assert terrain['sha256']=='9f5e5041a37ae877f8d2aa59a9967eb860530f0b34307b3ec524d407bf8348e0'
        assert sha(scene_asset)==terrain['sha256']
    compiler = build_image("build", "aaemu10-zonego:native-terrain-build", OVERLAYS, run_out / "compiler")
    image = build_image("native-terrain-inspector", "aaemu10-zonego:native-terrain-lab", OVERLAYS, run_out / "image")
    assert compiler["source_sha256"] == image["source_sha256"]
    assert image["image_user"] == "65532:65532" and image["image_entrypoint"] == ["/zonenativeterrain"]
    assert set(image["overlay_sha256"]) == set(OVERLAYS)
    timings = []
    with (run_out / "validation.log").open("wb") as log:
        def run(args, step, expected=0):
            started, begin = dt.datetime.now(dt.timezone.utc).isoformat(), time.monotonic()
            result = subprocess.run(["docker", *args], capture_output=True, timeout=240)
            log.write(result.stdout); log.write(result.stderr); log.flush()
            timings.append({"step": step, "started_utc": started, "elapsed_seconds": time.monotonic() - begin, "exit_code": result.returncode, "stdout_bytes": len(result.stdout)})
            if result.returncode != expected or (expected and result.stdout):
                raise RuntimeError("Container step failed: " + step)
            return result.stdout
        base = ["run", "--rm", "--pull", "never", "--network", "none", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--pids-limit", "128"]
        fixture = ["-v", str(ASSET) + ":/input/heightmap.dat:ro"]
        version = run(base + ["--memory", "128m", "--entrypoint", "go", compiler["image_id"], "version"], "compiler-version").decode().strip()
        assert version == "go version go1.27.4 linux/amd64"
        test = run(base + fixture + ["--memory", "1g", "--tmpfs", "/tmp:rw,exec,nosuid,size=128m", "-v", str(ROOT / "artifacts/zonego/go-cache") + ":/cache",
                   "-v", str(VECTORS) + ":/input/vectors.json:ro", "-e", "GOCACHE=/cache", "-e", "AAEMU_NATIVE_TERRAIN_ASSET=/input/heightmap.dat",
                   "-e", "AAEMU_NATIVE_TERRAIN_VECTORS=/input/vectors.json", "--entrypoint", "sh", compiler["image_id"], "-c",
                   "go test ./internal/geometry -run '^TestNativeTerrain(OriginalDerivedVectors|SourceHeight)' -count=1 -v && go test ./internal/geometry -run '^$' -fuzz '^FuzzNativeTerrain$' -fuzztime 5s"], "derived-6400-height-and-fuzz-go1274")
        (run_out / "derived-and-fuzz.log").write_bytes(test)
        fuzz_counts = re.findall(rb"execs: ([0-9]+)", test)
        assert fuzz_counts and b"--- PASS: TestNativeTerrainOriginalDerivedVectors" in test
        def cli(cx, cy, *extra):
            return base + fixture + ["--memory", "128m", image["image_id"], "--heightmap", "/input/heightmap.dat", "--sha256", SHA, "--cell-x", str(cx), "--cell-y", str(cy), *extra]
        metadata = json.loads(run(cli(0, 0), "metadata"))
        assert metadata["input_sha256"] == SHA and metadata["node_count"] == 341 and metadata["index_bytes"] == 1876
        assert metadata["all_sample_u16_stream_sha256"] == reference["all_sample_stream_sha256"]
        assert metadata["masked_height_then_low5_stream_sha256"] == reference["masked_height_then_low5_stream_sha256"]
        assert metadata["world_collision_enabled"] is False and metadata["runtime_profile"]["unit_meters"] == 2
        cases = []
        for index in [0, 2048, 6399]:
            want = reference["queries"][index]
            qx, qy = want["qxy"]
            for cell in [(0, 0), (7, 7)]:
                report = json.loads(run(cli(*cell, "--q-x", str(qx), "--q-y", str(qy)), "query:" + str(index) + ":" + str(cell)))
                got = report["query"]
                expected_bits = format(int.from_bytes(bytes.fromhex(want["height_bits_le"]), "little"), "08x")
                assert got["source_height_f32_bits"] == expected_bits and got["node_index"] == want["node"]
                assert got["type_present"] is True and got["type_low5"] == want["type_low5"] and got["hole"] == want["hole"]
                assert got["global_q"] == [cell[0]*512+qx, cell[1]*512+qy]
                cases.append({"logical_cell": cell, "query": got})
        height_cases=[]
        for x,y in [(1,1),(305.25,467.75)]:
            report=json.loads(run(cli(0,0,"--height-x",str(x),"--height-y",str(y)),"source-height:"+str((x,y))))
            q=report['height_query'];assert q['source_only'] and not q['object_queries'] and not q['spawn_position_adjusted']
            assert report['world_collision_enabled'] is False
            if x==1:assert q['source_height']==0 and q['source_height_f32_bits']=='00000000'
            height_cases.append(q)
        for args, label in [(cli(8, 0), "bad-cell"), (cli(0, 0, "--q-x", "-1", "--q-y", "0"), "bad-query"),
                            (cli(0,0,"--height-x","3"),"unpaired-height-query"),
                            (cli(0,0,"--height-x","NaN","--height-y","3"),"non-finite-height-query"),
                            (cli(0,0,"--height-x","1024","--height-y","3"),"outside-height-cell"),
                            (base + fixture + ["--memory", "128m", image["image_id"], "--heightmap", "/input/heightmap.dat", "--sha256", "0"*64, "--cell-x", "0", "--cell-y", "0"], "bad-sha")]:
            run(args, label, expected=1)
        # Explicit portable source frame only. This does not prove the Native
        # level loader's frame registration or change any original birth XYZ.
        scene_cases=[]
        if scene:
            origin=scene['zone_origin'];assert all(v%1024==0 for v in origin)
            scene_cell=[scene['terrain_cell'][i]-origin[i]//1024 for i in range(2)]
            assert scene_cell==[0,1] and len(scene['source_cohort'])==5
            for ordinal,spawn in enumerate(scene['source_cohort']):
                command=base+['--memory','128m','-v',str(scene_asset)+':/input.dat:ro',image['image_id'],
                    '--heightmap','/input.dat','--sha256',terrain['sha256'],'--cell-x',str(scene_cell[0]),'--cell-y',str(scene_cell[1]),
                    '--height-x',str(spawn['x']),'--height-y',str(spawn['y'])]
                report=json.loads(run(command,'original4904-source-height:'+str(ordinal)))
                q=report['height_query'];assert q['source_only'] and not q['spawn_position_adjusted'] and not q['object_queries']
                assert report['input_sha256']==terrain['sha256'] and not report['world_collision_enabled']
                scene_cases.append(dict(birth_ordinal=ordinal,original_spawn=spawn,height_query=q))
    assert sha(VECTORS) == vector_sha and all(sha(REPO / n) == h for n, h in scripts.items())
    assert not scene_inputs or (sha(scene_inputs)==scene_inputs_sha and sha(scene_asset)==terrain['sha256'])
    assert all(sha(REPO / n) == h for n, h in image["overlay_sha256"].items())
    proof = {"completed_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "succeeded": True,
             "source_base_commit": image["source_commit"], "source_sha256": {**image["source_sha256"], **scripts},
             "image_id": image["image_id"], "compiler_image_id": compiler["image_id"], "compiler_version": version,
             "input_sha256": SHA, "reference_sha256": vector_sha, "derived_query_vectors_verified": 6400,
             "raw_sample_stream_sha256": reference["all_sample_stream_sha256"], "fuzz_executions": int(fuzz_counts[-1]),
             "cli_query_cases": cases, "cli_height_cases":height_cases,"cli_negative_cases": 6, "timings": timings,
             "scene_source_input_SHA256":scene_inputs_sha,"scene_heightmap_SHA256":terrain['sha256'] if terrain else None,
             "scene_logical_source_cell":scene_cell,"scene_logical_source_origin":origin,"scene_source_height_cases":scene_cases,
             "Native_level_frame_registration_accepted":False,"spawn_positions_changed":False,
             "runtime_lifecycle_changed": False, "world_collision_enabled": False, "functional_zone_memory_saving_measured": False}
    (run_out / "proof.json").write_text(json.dumps(proof, indent=2) + "\n", encoding="utf-8")
    (OUT / "proof-latest.json").write_text(json.dumps({**proof, "run_relative": run_out.relative_to(OUT).as_posix()}, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({"native_terrain_source": "passed", "derived_vectors": 6400, "cli_queries": len(cases), "fuzz_executions": int(fuzz_counts[-1]), "world_collision_enabled": False}))


if __name__ == "__main__":
    main()
