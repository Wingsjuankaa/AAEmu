"""Validate the current autonomous-owner building blocks in a bounded Linux container.

The source tar exists only in RAM. This proves Go contracts/adapter behavior;
real World factory/effects require the separate connected SDK probe.
"""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import io
import json
from pathlib import Path
import re
import subprocess
import struct
import tarfile

from BuildAa10ZoneGoImage import REPO, source_context

def same_spawn_descriptor(actual, expected):
    # These descriptor fields are float32 on both producer and wire. Compare
    # their exact bits rather than Python double renderings of the same value.
    if actual.keys() != expected.keys():
        return False
    floats = {"x", "y", "z", "heading", "scale"}
    return all(struct.pack("<f", actual[key]) == struct.pack("<f", expected[key])
               if key in floats else actual[key] == expected[key] for key in actual)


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


def load_hold_defined_fist3_inputs(path, expected):
    """Shared input validation for this proof and the existing World runner."""
    path = path.resolve()
    assert path.is_relative_to(ROOT / "artifacts/zonego") and path.stat().st_size <= 32 << 10 and sha(path) == expected
    document = json.loads(path.read_text(encoding="utf-8"))
    assert document["schema"] == "source-qualified-hold-defined-fist3-population-v1"
    assert set(document) == {"schema", "files"} and 1 <= len(document["files"]) <= 32
    sources = {path: expected}
    by_sha = {}
    for record in document["files"].values():
        p = Path(record["path"]).resolve()
        limit = {"ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61":5039255,"50e705b998e09505b314a944c2fa298eb811df55c5cb02a8521665da447f2f9a":3<<20}.get(record["sha256"],2<<20)
        assert p.is_relative_to(ROOT) and p.stat().st_size <= limit and sha(p) == record["sha256"]
        sources[p] = record["sha256"]
        by_sha[record["sha256"]] = dict(path=str(p), sha256=record["sha256"])
    assert document["files"]["definition"]["sha256"] == "c390083e34743fcdc4b92bce7cb4a100321351745d178b0c15053bb522984267"
    qualification_sha=document["files"]["qualification"]["sha256"]
    assert qualification_sha in ("f4a045cde39d36190033e59c420abe5d8a10fc1ee0aabbf6ec1a4cac24465c27","fe0105ddb0100b6b168cf44b399d0c7150557fb499e41b6397311829b8c6333b")
    assert (qualification_sha=="fe0105ddb0100b6b168cf44b399d0c7150557fb499e41b6397311829b8c6333b")==("geometry133_inputs" in document["files"])
    certificate = json.loads(Path(document["files"]["qualification"]["path"]).read_text(encoding="utf-8"))
    assert certificate["DefinitionSHA"] == document["files"]["definition"]["sha256"]
    geometry = json.loads(Path(document["files"]["geometry_inputs"]["path"]).read_text(encoding="utf-8"))
    geometry = map_hold_defined_fist3_geometry(geometry,by_sha)
    return document, certificate, sources, by_sha, geometry


def map_hold_defined_fist3_geometry(value,by_sha):
    if isinstance(value,dict):
        if set(value)=={"path","sha256"}:
            digest=value["sha256"]
            if digest=="3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7":
                return dict(path="/inputs/guard-catalog.zgpack",sha256=digest)
            assert digest in by_sha
            return dict(path="/hold-defined-fist3/"+digest,sha256=digest)
        return {k:map_hold_defined_fist3_geometry(v,by_sha) for k,v in value.items()}
    if isinstance(value,list):return [map_hold_defined_fist3_geometry(v,by_sha) for v in value]
    return value


def hold_defined_fist_descriptors(certificate):
    next_slot={179:10}
    result=[]
    for group in certificate["Groups"]:
        owner=group.get("OwnerZoneID",179)
        for spawn in group["Spawns"]:
            slot=next_slot.get(owner,0);next_slot[owner]=slot+1
            result.append(dict(owner_zone_id=owner,slot=slot,spawner_id=spawn["spawner_id"],template_id=spawn["template_id"]))
    return result


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--source-freeze", required=True, type=Path)
    parser.add_argument("--base-commit", default=BASE)
    parser.add_argument("--with-static-part-fixture", action="store_true")
    parser.add_argument("--roaming-navigation", type=Path)
    parser.add_argument("--roaming-static", type=Path)
    parser.add_argument("--roaming-static-sha256")
    parser.add_argument("--hold-position-placements", type=Path)
    parser.add_argument("--hold-population-static", type=Path)
    parser.add_argument("--hold-no-posture-inputs", type=Path)
    parser.add_argument("--hold-no-posture-sha256")
    parser.add_argument("--hold-armed-no-posture-inputs", type=Path)
    parser.add_argument("--hold-armed-no-posture-sha256")
    parser.add_argument("--hold-crossarm-inputs",type=Path)
    parser.add_argument("--hold-crossarm-sha256")
    parser.add_argument("--hold-priest-inputs",type=Path)
    parser.add_argument("--hold-priest-sha256")
    parser.add_argument("--hold-defined-fist3-inputs", type=Path)
    parser.add_argument("--hold-defined-fist3-sha256")
    parser.add_argument("--solo-roaming-inputs", type=Path)
    parser.add_argument("--solo-roaming-sha256")
    parser.add_argument("--second-zone-assets", type=Path)
    parser.add_argument("--second-zone-static", type=Path)
    parser.add_argument("--second-zone-static-sha256")
    parser.add_argument("--second-zone-part-selection-profile", default="")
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
    defined_sources, defined_geometry, defined_by_sha, defined_geometry133 = {}, None, {}, None
    assert bool(args.hold_defined_fist3_inputs) == bool(args.hold_defined_fist3_sha256)
    if args.hold_defined_fist3_inputs:
        defined_document, _, defined_sources, defined_by_sha, defined_geometry = load_hold_defined_fist3_inputs(args.hold_defined_fist3_inputs, args.hold_defined_fist3_sha256)
        if "geometry133_inputs" in defined_document["files"]:
            extra=Path(defined_document["files"]["geometry133_inputs"]["path"])
            defined_geometry133=map_hold_defined_fist3_geometry(json.loads(extra.read_text(encoding="utf-8")),defined_by_sha)
    second_sources = {}
    assert bool(args.second_zone_assets) == bool(args.second_zone_static) == bool(args.second_zone_static_sha256)
    assert args.second_zone_part_selection_profile in ("", "aa10-fresh-treefir-aux1-ray2-pwi3-v1")
    assert not args.second_zone_part_selection_profile or args.second_zone_assets
    if args.second_zone_assets:
        assert args.with_static_part_fixture
        second_root = args.second_zone_assets.resolve()
        second_static = args.second_zone_static.resolve()
        assert second_root.is_relative_to(ROOT / "artifacts/zonego") and second_static.is_relative_to(ROOT / "artifacts/zonego")
        second_sources = {second_root / "056_058/netmission0.bai": "2e79f6470321fec5c1ecc4a827d1802fd41b3731be8126530244376225119df8",
                          second_root / "056_058/vertsmission0.bai": "84a9b8c7ccb20e722ef5b47eac6f5b2c74c06b25bddb0320152907a75e4fcccd",
                          second_root / "014_014/heightmap.dat": "9f5e5041a37ae877f8d2aa59a9967eb860530f0b34307b3ec524d407bf8348e0",
                          second_static: args.second_zone_static_sha256}
        assert all(path.is_file() and path.stat().st_size <= 2 << 20 and sha(path) == expected for path, expected in second_sources.items())
    roaming_sources = {}
    assert bool(args.roaming_navigation) == bool(args.roaming_static) == bool(args.roaming_static_sha256)
    if args.roaming_navigation:
        assert second_sources, "roaming3497 reuses the admitted original014014 static and terrain"
        roaming_root = args.roaming_navigation.resolve()
        assert roaming_root.is_relative_to(ROOT / "artifacts/zonego")
        roaming_sources = {roaming_root / name: expected for name, expected in {
            "059_057/netmission0.bai": "92d16c0b1de4a8ae787dc740d709417095513fef52014bbeb7c27c5f106e8a75",
            "059_057/vertsmission0.bai": "12a8c3a392527641a7ec2975471138363d75de7b0cde62c1ea1f46ec67252178",
            "059_058/netmission0.bai": "781200b811513e302eadb0c858eea2db4ab929e42e5323a1270669d9179a90cf",
            "059_058/vertsmission0.bai": "4f4589ddd1b93d95a642c27d041d8785ae719416cc98367348744204fddb6515"}.items()}
        roaming_static=args.roaming_static.resolve()
        assert roaming_static.is_relative_to(ROOT / "artifacts/zonego")
        roaming_sources[roaming_static]=args.roaming_static_sha256
        assert all(path.is_file() and path.stat().st_size <= 2 << 20 and sha(path) == expected for path, expected in roaming_sources.items())
    solo_sources, solo_inputs = {}, None
    aggressive_solo = False
    hold_source = None
    if args.hold_position_placements:
        assert roaming_sources, "AI15 reuses the qualified014014/059058 sources"
        hold_source = args.hold_position_placements.resolve()
        assert hold_source == ROOT / "zones/retail-zone-server-r575/game/worlds/main_world/level_design/zone/179/zone_server/npc_spawners.g"
        assert sha(hold_source) == "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf"
        roaming_sources[hold_source] = sha(hold_source)
    hold_population_static = None
    if args.hold_population_static:
        assert hold_source, "population geometry requires original hold placements"
        hold_population_static = args.hold_population_static.resolve()
        assert hold_population_static.is_relative_to(ROOT / "artifacts/zonego")
        assert sha(hold_population_static) == "380f8f59d27e4d1b927a1ed43b20d68f6f12798bce2b7b87bbd2a713f0b93d62"
        roaming_sources[hold_population_static] = sha(hold_population_static)
    no_posture_inputs, no_posture_sources = None, {}
    assert bool(args.hold_no_posture_inputs) == bool(args.hold_no_posture_sha256)
    if args.hold_no_posture_inputs:
        assert hold_source, "no-posture source requires original179 placements"
        p = args.hold_no_posture_inputs.resolve()
        assert p.is_relative_to(ROOT / "artifacts/zonego") and p.stat().st_size <= 32 << 10 and sha(p) == args.hold_no_posture_sha256
        no_posture_inputs = json.loads(p.read_text(encoding="utf-8"))
        assert no_posture_inputs["schema"] == "source-qualified-hold-no-posture-inputs-v1"
        assert set(no_posture_inputs["files"]) == {"net", "vertices", "terrain", "static", "definition"}
        no_posture_sources[p] = args.hold_no_posture_sha256
        for record in no_posture_inputs["files"].values():
            path = Path(record["path"]).resolve()
            assert path.is_relative_to(ROOT) and path.stat().st_size <= 2 << 20 and sha(path) == record["sha256"]
            no_posture_sources[path] = record["sha256"]
    armed_hold_inputs, armed_hold_sources = None, {}
    assert bool(args.hold_armed_no_posture_inputs) == bool(args.hold_armed_no_posture_sha256)
    if args.hold_armed_no_posture_inputs:
        p = args.hold_armed_no_posture_inputs.resolve()
        assert p.is_relative_to(ROOT / "artifacts/zonego") and p.stat().st_size <= 32 << 10 and sha(p) == args.hold_armed_no_posture_sha256
        armed_hold_inputs = json.loads(p.read_text(encoding="utf-8"))
        assert armed_hold_inputs["schema"] == "source-qualified-hold-no-posture-armed-inputs-v1"
        assert set(armed_hold_inputs["files"]) == ({"definition","placements","net","vertices","terrain","static"}|({"population_static","net_057052","vertices_057052"} if armed_hold_inputs.get("additional_placements") is True else set()))
        assert armed_hold_inputs["files"]["definition"]["sha256"] == "563dd5466969e4ca38b4cc4b6474a4a6a636a1a7097f615bff3a0ea514cb0b01"
        armed_hold_sources[p] = args.hold_armed_no_posture_sha256
        for record in armed_hold_inputs["files"].values():
            path = Path(record["path"]).resolve()
            assert path.is_relative_to(ROOT) and path.stat().st_size <= 2 << 20 and sha(path) == record["sha256"]
            armed_hold_sources[path] = record["sha256"]
    crossarm_inputs,crossarm_sources=None,{}
    assert bool(args.hold_crossarm_inputs)==bool(args.hold_crossarm_sha256)
    if args.hold_crossarm_inputs:
        assert armed_hold_inputs,"existing142 sources required"
        p=args.hold_crossarm_inputs.resolve()
        assert p.is_relative_to(ROOT/"artifacts/zonego") and p.stat().st_size<=32<<10 and sha(p)==args.hold_crossarm_sha256
        crossarm_inputs=json.loads(p.read_text(encoding="utf-8"))
        assert crossarm_inputs["schema"]=="source-qualified-hold-crossarm-inputs-v1"
        assert set(crossarm_inputs["files"])==({"definition","placements","net","vertices","terrain","static"}|({"net_057052","vertices_057052"} if crossarm_inputs.get("additional_placements") is True else set()))
        assert crossarm_inputs["files"]["definition"]["sha256"]=="eb12d1da029cac283d5b333d5d5d4e864d886d1302ebcf02df8bd9a55c858c49"
        assert crossarm_inputs["files"]["static"]["sha256"]=="1907ebd5f1f4c2f6baf510b22dc0a871c914b2124cab5d7bbc73f4ffc3380b78"
        assert crossarm_inputs["spawner_id"]==32643
        crossarm_sources[p]=args.hold_crossarm_sha256
        for record in crossarm_inputs["files"].values():
            q=Path(record["path"]).resolve();assert q.is_relative_to(ROOT) and q.stat().st_size<=2<<20 and sha(q)==record["sha256"]
            crossarm_sources[q]=record["sha256"]
    priest_inputs,priest_sources=None,{}
    assert bool(args.hold_priest_inputs)==bool(args.hold_priest_sha256)
    if args.hold_priest_inputs:
        assert hold_source,"original179 placements and navigation required"
        p=args.hold_priest_inputs.resolve()
        assert p.is_relative_to(ROOT/"artifacts/zonego") and p.stat().st_size<=32<<10 and sha(p)==args.hold_priest_sha256
        priest_inputs=json.loads(p.read_text(encoding="utf-8"))
        assert priest_inputs["schema"]=="source-qualified-hold-priest-inputs-v1" and set(priest_inputs["files"])==({"definition","static"} | ({f"{kind}_{block}" for kind in ("net","vertices") for block in ("057056","059059","056059","058058")} if priest_inputs.get("additional_placements") is True else set()))
        assert priest_inputs["files"]["definition"]["sha256"]=="303965a574db27b4d5027c4aef943aad2e33e5dbb7ae0e1a9836b57394de9012"
        assert priest_inputs["files"]["static"]["sha256"]=="8b74db58865477f87ef7259ed6b2267b85e319c1af61f99de1616f82bcc46940"
        priest_sources[p]=args.hold_priest_sha256
        for record in priest_inputs["files"].values():
            q=Path(record["path"]).resolve();assert q.is_relative_to(ROOT) and q.stat().st_size<=2<<20 and sha(q)==record["sha256"]
            priest_sources[q]=record["sha256"]
    assert bool(args.solo_roaming_inputs) == bool(args.solo_roaming_sha256)
    if args.solo_roaming_inputs:
        assert args.with_static_part_fixture, "shared original catalogs required"
        path = args.solo_roaming_inputs.resolve()
        assert path.is_relative_to(ROOT / "artifacts/zonego") and path.stat().st_size <= 128 << 10
        assert sha(path) == args.solo_roaming_sha256
        solo_inputs = json.loads(path.read_text(encoding="utf-8"))
        aggressive_solo = solo_inputs["schema"] == "source-qualified-aggressive-solo-roaming-scene-v1"
        assert aggressive_solo or solo_inputs["schema"] == "source-qualified-solo-roaming-scene-v1"
        assert set(solo_inputs["files"]) in ({"definition", "static", "net", "vertices", "terrain"}, {"definition", "static", "net", "vertices", "terrain", "placements"})
        solo_sources[path] = args.solo_roaming_sha256
        for name, record in solo_inputs["files"].items():
            asset = Path(record["path"]).resolve()
            assert asset.is_relative_to(ROOT / ("zones/retail-zone-server-r575" if name == "placements" else "artifacts/zonego")) and asset.stat().st_size <= ((3 if name == "static" else 2) << 20)
            assert sha(asset) == record["sha256"]
            solo_sources[asset] = record["sha256"]
    assert 1 <= len(overlays) <= 48
    assert all(p.startswith("AAEmu.ZoneGo/") and sha(REPO / p) == h for p, h in overlays.items())
    payload, manifest = source_context(list(overlays))
    assert manifest["source_commit"] == base and manifest["overlay_sha256"] == overlays
    assert all(sha(REPO / p) == h for p, h in manifest["source_sha256"].items()), "Compiled Go context differs from working source; complete the explicit source freeze before building"
    static_fixture = None
    if args.with_static_part_fixture:
        pak = ROOT / "client/ArcheAge-Returns-10.0.2.13-r575/game_pak"
        before = pak.stat()
        assert before.st_size == 68963258880
        inputs = [("inputs/static-part.cgf", 37680892416, 234440,
                   "359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8"),
                  ("inputs/static-part-cell.dat", 64744966656, 539137,
                   "91270047979873596b7fb331a69d0724810d682d8a990b03fc746090d56e7871"),
                  ("inputs/route137/netmission0.bai",67195799552,238716,
                   "3d96b098c8cfb072cb1f9edf8590cfcd175a3c62c7ac8e81da72150a0580b8c8"),
                  ("inputs/route137/vertsmission0.bai",67196038656,20520,
                   "9241f45e471989b5f65056a41787b00ccb3dd5c16adfc2a04847f3b97ca36ceb")]
        stream = io.BytesIO(payload)
        with pak.open("rb") as source, tarfile.open(fileobj=stream, mode="a") as archive:
            source.seek(-512, 2)
            assert hashlib.sha256(source.read(512)).hexdigest() == "60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17"
            for name, offset, size, expected in inputs:
                source.seek(offset)
                data = source.read(size)
                assert len(data) == size and hashlib.sha256(data).hexdigest() == expected
                entry = tarfile.TarInfo(name)
                entry.size, entry.mode = size, 0o644
                archive.addfile(entry, io.BytesIO(data))
            static_source = ROOT / "artifacts/zonego/npc-autonomous-owner-frontier/cell-015014-lot2/route-static-enclosure-admission.v1.json"
            body = static_source.read_bytes()
            assert hashlib.sha256(body).hexdigest() == "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b"
            entry = tarfile.TarInfo("inputs/route137/static.json")
            entry.size, entry.mode = len(body), 0o644
            archive.addfile(entry, io.BytesIO(body))
            height_source=ROOT / "artifacts/zonego/assets-179/extracted/game/worlds/main_world/cells/015_014/client/terrain/heightmap.dat"
            height_body=height_source.read_bytes()
            assert hashlib.sha256(height_body).hexdigest()=="a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5"
            entry=tarfile.TarInfo("inputs/route137/heightmap.dat")
            entry.size,entry.mode=len(height_body),0o644
            archive.addfile(entry,io.BytesIO(height_body))
        after = pak.stat()
        assert (before.st_size, before.st_mtime_ns) == (after.st_size, after.st_mtime_ns)
        payload = stream.getvalue()
        static_fixture = dict(inputs={name: expected for name, _, _, expected in inputs},
                              payload_SHA256=hashlib.sha256(payload).hexdigest(),
                              raw_assets_saved_to_disk=False, package_metadata_stable=True, route137_static_SHA256=hashlib.sha256(body).hexdigest(), route137_height_SHA256=hashlib.sha256(height_body).hexdigest())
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
    if solo_inputs:
        mapped = json.loads(json.dumps(solo_inputs))
        for name, record in mapped["files"].items():
            record["path"] = "/inputs/solo-" + name
        save(run / "solo-roaming-inputs.json", mapped)
    shell = """set -eu
tar -xf - -C /src
cd /src
go version
go test ./internal/asset ./internal/wire ./internal/entity ./internal/aggro ./internal/actorpeer ./internal/runtimeowner ./internal/lab ./cmd/zoneworker -count=1 -v
go vet ./...
go build -trimpath -o /out/zoneworker ./cmd/zoneworker
sha256sum /out/zoneworker
"""
    geometry_scene_tests = "AAEmu.ZoneGo/internal/geometry/static_scene_lab.go" in manifest["source_sha256"]
    if geometry_scene_tests:
        shell = shell.replace("go vet ./...", "go test ./internal/geometry -run '^Test(StaticAuxiliaryQuery|CompiledStaticScene|CompiledStaticMotion|SharedQuery|QueryReuses|IndexedQueue|WorkspaceAllocation|IndependentQueries|StaticMeshProjection|MixedProfile|ExcludedCenterKeepsOverlappingSourceEdgesAsBarriers|RejectUnsupportedTopology|RouteGoesAroundHoleWithoutCrossingItsBoundary)' -count=1 -v\ngo vet ./...")
    # Separate explicit source censuses. This runner mounts neither the retail
    # rock capsule assets nor its source-selection inputs; those are validated
    # by the dedicated entity focal, never credited to an omitted scenario.
    skipped_source_tests = ["TestOriginalGroundRoamingBodyGeometrySourceLab",
                            "TestOriginalSpawnCapsuleRetailRockPairSourceLab",
                            "TestSceneSampledOriginalSelfAreaBirthPreservesProvenanceAndLifeLab"]
    if defined_geometry133 is None:
        skipped_source_tests.extend(("TestOriginalHoldDefinedFist3Geometry133SourceLab","TestOriginalHoldDefinedFist3Admission133Lab"))
    if defined_geometry is None:
        skipped_source_tests.extend(("TestOriginalHoldDefinedFist3GeometrySourceLab", "TestOriginalHoldDefinedFist3AdmissionLab"))
    if not (armed_hold_inputs and armed_hold_inputs.get("additional_placements")):
        skipped_source_tests.append("TestRuntimeOriginalArmedNonePopulationGeometryLab")
    if not (crossarm_inputs and crossarm_inputs.get("additional_placements")):
        skipped_source_tests.append("TestRuntimeOriginalHoldCrossarmPopulationGeometryLab")
    if not crossarm_inputs:
        skipped_source_tests.append("TestRuntimeOriginalHoldCrossarm7669SourceLab")
    if not priest_inputs:
        skipped_source_tests.extend(("TestRuntimeOriginalHoldPriestAdditionalPlacementsLab", "TestRuntimeOriginalHold502GeometrySourceLab"))
    if not hold_source:
        skipped_source_tests.append("TestRuntimeOriginalHoldPosition3484SourceLab")
        skipped_source_tests.append("TestOriginalSceneStaticAliasesVerifyBytesBeforeReusingPhysicsLab")
    if not hold_population_static:
        skipped_source_tests.append("TestRuntimeOriginalHoldBasic4PopulationSourceLab")
    if not no_posture_inputs:
        skipped_source_tests.append("TestRuntimeOriginalHoldNoPosture3597SourceLab")
    if not armed_hold_inputs:
        skipped_source_tests.append("TestRuntimeOriginalHoldNoPosture10584SourceLab")
    if not second_sources:
        skipped_source_tests.append("TestRuntimeSceneOriginal142MotionCorridorLab")
    if not roaming_sources:
        skipped_source_tests.append("TestRuntimeOriginalGroundRoaming3497SourceLab")
    if not solo_inputs or aggressive_solo:
        skipped_source_tests.append("TestRuntimeSharedSoloRoamingOriginalOtherCellSourceLab")
    if not aggressive_solo:
        skipped_source_tests.append("TestRuntimeAggressiveRoaming1598OriginalGroundSourceLab")
    if skipped_source_tests:
        pattern = "^(" + "|".join(skipped_source_tests) + ")$"
        shell = shell.replace("./cmd/zoneworker -count=1 -v", "./cmd/zoneworker -skip '" + pattern + "' -count=1 -v")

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
    if static_fixture:
        at = command.index("--entrypoint")
        command[at:at] = ["--mount", f"type=bind,source={ROOT}/artifacts/zonego/catalog/catalog.zgpack,target=/inputs/guard-catalog.zgpack,readonly",
                         "--mount", f"type=bind,source={ROOT}/artifacts/zonego/catalog/movement.zgpack,target=/inputs/movement.zgpack,readonly",
                         "-e", "ZONEGO_GUARD_CATALOG=/inputs/guard-catalog.zgpack",
                         "-e", "ZONEGO_MOVEMENT_CATALOG=/inputs/movement.zgpack",
                         "-e", "ZONEGO_OBSTACLE_CGF=/src/inputs/static-part.cgf",
                         "-e", "ZONEGO_STATIC_PART_CELL=/src/inputs/static-part-cell.dat",
                         "-e", "ZONEGO_ROUTE137_INPUTS=/src/inputs/route137",
                         "-e", "ZONEGO_ROUTE137_RESULT=/out/route137.json"]
    if second_sources:
        at = command.index("--entrypoint")
        command[at:at] = ["--mount", f"type=bind,source={second_root},target=/inputs/second-zone-assets,readonly",
                         "--mount", f"type=bind,source={second_static},target=/inputs/second-static.json,readonly",
                         "-e", "ZONEGO_ROUTE142_INPUTS=/inputs/second-zone-assets",
                         "-e", "ZONEGO_ROUTE142_STATIC=/inputs/second-static.json",
                         "-e", "ZONEGO_ROUTE142_STATIC_SHA="+args.second_zone_static_sha256,
                         "-e", "ZONEGO_ROUTE142_PART_SELECTION_PROFILE="+args.second_zone_part_selection_profile,
                         "-e", "ZONEGO_ROUTE142_RESULT=/out/route142.json"]
    if roaming_sources:
        at = command.index("--entrypoint")
        command[at:at] = ["--mount", f"type=bind,source={roaming_root},target=/inputs/roaming-nav,readonly",
                         "--mount", f"type=bind,source={roaming_static},target=/inputs/roaming-static.json,readonly",
                         "-e", "ZONEGO_ROAMING_STATIC=/inputs/roaming-static.json",
                         "-e", "ZONEGO_ROAMING_STATIC_SHA="+args.roaming_static_sha256,
                         "-e", "ZONEGO_ROAMING_NAV_INPUTS=/inputs/roaming-nav",
                         "-e", "ZONEGO_ROAMING_RESULT=/out/roaming3497.json"]
    if hold_source:
        at = command.index("--entrypoint")
        command[at:at] = ["--mount", f"type=bind,source={hold_source},target=/inputs/hold-placements.g,readonly",
                         "-e", "ZONEGO_HOLD_PLACEMENTS=/inputs/hold-placements.g", "-e", "ZONEGO_HOLD_RESULT=/out/hold-position.json"]
    if hold_population_static:
        at = command.index("--entrypoint")
        command[at:at] = ["--mount", f"type=bind,source={hold_population_static},target=/inputs/hold-population-static.json,readonly",
                         "-e", "ZONEGO_HOLD_POPULATION_STATIC=/inputs/hold-population-static.json",
                         "-e", "ZONEGO_HOLD_POPULATION_RESULT=/out/hold-population.json"]
    if no_posture_inputs:
        mounts = []
        targets = {"net":"/inputs/no-posture-nav/060_059/netmission0.bai", "vertices":"/inputs/no-posture-nav/060_059/vertsmission0.bai",
                   "terrain":"/inputs/no-posture-heightmap.dat", "static":"/inputs/no-posture-static.json"}
        for key, target in targets.items():
            mounts += ["--mount", f"type=bind,source={Path(no_posture_inputs['files'][key]['path']).resolve()},target={target},readonly"]
        mounts += ["-e", "ZONEGO_NO_POSTURE_NAV_INPUTS=/inputs/no-posture-nav", "-e", "ZONEGO_NO_POSTURE_TERRAIN=/inputs/no-posture-heightmap.dat",
                   "-e", "ZONEGO_NO_POSTURE_STATIC=/inputs/no-posture-static.json", "-e", "ZONEGO_NO_POSTURE_RESULT=/out/hold-no-posture.json"]
        at = command.index("--entrypoint"); command[at:at] = mounts
    if armed_hold_inputs:
        mounts=[]
        targets={"net":"/inputs/no-posture-armed-nav/057_053/netmission0.bai","vertices":"/inputs/no-posture-armed-nav/057_053/vertsmission0.bai",
            "terrain":"/inputs/no-posture-armed-heightmap.dat","static":"/inputs/no-posture-armed-static.json","placements":"/inputs/no-posture-armed-placements.g"}
        for key,target in targets.items():
            mounts += ["--mount",f"type=bind,source={Path(armed_hold_inputs['files'][key]['path']).resolve()},target={target},readonly"]
        mounts += ["-e","ZONEGO_NO_POSTURE_ARMED_NAV_INPUTS=/inputs/no-posture-armed-nav",
            "-e","ZONEGO_NO_POSTURE_ARMED_TERRAIN=/inputs/no-posture-armed-heightmap.dat",
            "-e","ZONEGO_NO_POSTURE_ARMED_STATIC=/inputs/no-posture-armed-static.json",
            "-e","ZONEGO_NO_POSTURE_ARMED_PLACEMENTS=/inputs/no-posture-armed-placements.g",
            "-e","ZONEGO_NO_POSTURE_ARMED_RESULT=/out/hold-no-posture-armed.json"]
        at=command.index("--entrypoint");command[at:at]=mounts
    if crossarm_inputs:
        q=Path(crossarm_inputs["files"]["static"]["path"]).resolve();at=command.index("--entrypoint")
        command[at:at]=["--mount",f"type=bind,source={q},target=/inputs/crossarm-static.json,readonly",
            "-e","ZONEGO_CROSSARM_STATIC=/inputs/crossarm-static.json","-e","ZONEGO_CROSSARM_SPAWNER=32643","-e","ZONEGO_CROSSARM_RESULT=/out/hold-crossarm.json"]
        if crossarm_inputs.get("additional_placements"):
            at=command.index("--entrypoint")
            for key,name in (("net_057052","netmission0.bai"),("vertices_057052","vertsmission0.bai")):
                q=Path(crossarm_inputs["files"][key]["path"]).resolve()
                command[at:at]=["--mount",f"type=bind,source={q},target=/inputs/crossarm-population-nav/{name},readonly"]
            command[at:at]=["-e","ZONEGO_CROSSARM_POPULATION_NAV=/inputs/crossarm-population-nav","-e","ZONEGO_CROSSARM_POPULATION_RESULT=/out/hold-crossarm-population.json"]
    if armed_hold_inputs and armed_hold_inputs.get("additional_placements"):
        assert crossarm_inputs and crossarm_inputs.get("additional_placements")
        for key,other in (("population_static","static"),("net_057052","net_057052"),("vertices_057052","vertices_057052")):
            assert armed_hold_inputs["files"][key]["sha256"]==crossarm_inputs["files"][other]["sha256"]
        at=command.index("--entrypoint");command[at:at]=["-e","ZONEGO_ARMED_NONE_POPULATION_RESULT=/out/hold-armed-no-posture-population.json"]
    if priest_inputs:
        q=Path(priest_inputs["files"]["static"]["path"]).resolve();at=command.index("--entrypoint")
        command[at:at]=["--mount",f"type=bind,source={q},target=/inputs/hold-priest-static.json,readonly",
            "-e","ZONEGO_HOLD_502_RADIUS_STATIC=/inputs/hold-priest-static.json","-e","ZONEGO_HOLD_502_RESULT=/out/hold-priest.json"]
        if priest_inputs.get("additional_placements"):
            at=command.index("--entrypoint")
            for key,record in priest_inputs["files"].items():
                if key in ("definition","static"):continue
                kind,block=key.split("_")
                target=f"/inputs/extra-priest-nav/{block[:3]}_{block[3:]}/{'netmission0.bai' if kind=='net' else 'vertsmission0.bai'}"
                command[at:at]=["--mount",f"type=bind,source={Path(record['path']).resolve()},target={target},readonly"]
            command[at:at]=["-e","ZONEGO_HOLD_PRIEST_POPULATION_NAV=/inputs/extra-priest-nav","-e","ZONEGO_HOLD_PRIEST_POPULATION_RESULT=/out/hold-priest-population.json"]
    if solo_inputs:
        at = command.index("--entrypoint")
        mounts = ["--mount", f"type=bind,source={run}/solo-roaming-inputs.json,target=/inputs/solo-scene-inputs.json,readonly",
                  "-e", ("ZONEGO_AGGRESSIVE_ROAMING_INPUTS" if aggressive_solo else "ZONEGO_SOLO_ROAMING_INPUTS") + "=/inputs/solo-scene-inputs.json",
                  "-e", ("ZONEGO_AGGRESSIVE_ROAMING_RESULT" if aggressive_solo else "ZONEGO_SOLO_ROAMING_RESULT") + "=/out/solo-roaming.json"]
        for name, record in solo_inputs["files"].items():
            mounts += ["--mount", f"type=bind,source={Path(record['path']).resolve()},target=/inputs/solo-{name},readonly"]
        command[at:at] = mounts
    if defined_geometry is not None:
        save(run / "hold-defined-fist3-inputs.json", defined_geometry)
        at = command.index("--entrypoint")
        mounts = ["--mount", f"type=bind,source={run}/hold-defined-fist3-inputs.json,target=/inputs/hold-defined-fist3-inputs.json,readonly",
            "-e", "ZONEGO_HOLD_DEFINED_FIST3_INPUTS=/inputs/hold-defined-fist3-inputs.json",
            "-e", "ZONEGO_HOLD_DEFINED_FIST3_RESULT=/out/hold-defined-fist3.json"]
        if defined_geometry133 is not None:
            save(run/"hold-defined-fist3-133-inputs.json",defined_geometry133)
            mounts += ["--mount",f"type=bind,source={run}/hold-defined-fist3-133-inputs.json,target=/inputs/hold-defined-fist3-133-inputs.json,readonly",
                "-e","ZONEGO_HOLD_DEFINED_FIST3_133_INPUTS=/inputs/hold-defined-fist3-133-inputs.json",
                "-e","ZONEGO_HOLD_DEFINED_FIST3_133_RESULT=/out/hold-defined-fist3-133.json"]
        for digest, record in defined_by_sha.items():
            mounts += ["--mount", f"type=bind,source={record['path']},target=/hold-defined-fist3/{digest},readonly"]
        command[at:at] = mounts
    started = dt.datetime.now(dt.timezone.utc).isoformat()
    with (run / "execution.log").open("wb") as log:
        result = subprocess.run(command, input=payload, stdout=log, stderr=subprocess.STDOUT, timeout=240)
    log = (run / "execution.log").read_bytes()
    stable = (all(sha(REPO / p) == h for p, h in manifest["source_sha256"].items()) and
              all(sha(REPO / p) == h for p, h in overlays.items()) and
              sha(FACT_VECTOR) == FACT_SHA and sha(RNE_VECTOR) == RNE_SHA)
    stable = stable and all(sha(path) == expected for path, expected in {**second_sources, **roaming_sources, **solo_sources, **no_posture_sources, **armed_hold_sources, **priest_sources, **crossarm_sources, **defined_sources}.items())
    passed = [n.decode() for n in re.findall(rb"^--- PASS: (Test\w+)", log, re.M)]
    skipped = [n.decode() for n in re.findall(rb"^--- SKIP: (\w+)", log, re.M)]
    ok = result.returncode == 0 and stable and not skipped and b"go version go1.27.4 linux/amd64" in log
    corridor_result=None
    second_corridor_result=None
    if second_sources and result.returncode == 0:
        second_corridor = run / "route142.json"
        parsed = json.loads(second_corridor.read_text(encoding="utf-8"))
        assert parsed["schema"] == "source142-scene-motion-corridor-v1" and parsed["ConfiguredStaticSetSeparated"]
        assert parsed["QueryEntityMask"] == 0x10107 and not parsed["ObservedActorsOrWorldEncounter"]
        assert parsed["Input"]["StaticSceneSHA"] == args.second_zone_static_sha256
        assert parsed["Evidence"]["Route"]["Distance"] <= 100 and parsed["ReturnRoute"]["Distance"] <= 100
        second_corridor_result = dict(file="route142.json", SHA256=sha(second_corridor), actual_actor_encounter=False)
    if static_fixture and result.returncode==0:
        corridor=run / "route137.json"
        parsed=json.loads(corridor.read_text(encoding="utf-8"))
        assert parsed["schema"]=="source137-scene-corridor-v1" and parsed["ConfiguredStaticSetSeparated"] and parsed["Source137OpaquePositive"]
        assert not parsed["ObservedActorsOrWorldEncounter"] and parsed["AcquisitionDistance"]<=25
        assert parsed["Evidence"]["Route"]["Distance"]<=100 and parsed["ReturnRoute"]["Distance"]<=100
        assert sha(static_source)==static_fixture["route137_static_SHA256"] and sha(height_source)==static_fixture["route137_height_SHA256"]
        corridor_result=dict(file="route137.json",SHA256=sha(corridor),actual_actor_encounter=False)
    roaming_result = None
    if roaming_sources and result.returncode == 0:
        path = run / "roaming3497.json"
        roaming = json.loads(path.read_text(encoding="utf-8"))
        assert roaming["schema"] == "source3497-original-roaming-ground-routes-v1" and len(roaming["Reports"]) == 3
        assert not roaming["ObservedActorsOrWorldEncounter"] and not roaming["NativeRNGReplay"]
        assert roaming["StaticSceneSHA"] == args.roaming_static_sha256
        assert roaming["PartSelectionProfile"] == "aa10-fresh-treefir-aux1-ray2-pwi3-v1"
        roaming_result = dict(file=path.name, SHA256=sha(path), actual_actor_encounter=False)
    solo_result = None
    if solo_inputs and result.returncode == 0:
        path = run / "solo-roaming.json"
        solo = json.loads(path.read_text(encoding="utf-8"))
        assert solo["schema"] == ("source1598-original-roaming-ground-routes-v1" if aggressive_solo else "shared-solo-original-roaming-ground-routes-v1")
        assert len(solo["Reports"]) == (25 if aggressive_solo else 3)
        assert not solo["ObservedActorsOrWorldEncounter"] and not solo["NativeRNGReplay"]
        assert same_spawn_descriptor(solo["Spawn"], solo_inputs["spawn"]) and solo["OwnerZoneID"] == solo_inputs["owner_zone_id"]
        assert solo["StaticSceneSHA"] == solo_inputs["files"]["static"]["sha256"]
        assert ("TestRuntimeAggressiveRoaming1598OriginalGroundSourceLab" if aggressive_solo else "TestRuntimeSharedSoloRoamingOriginalOtherCellSourceLab") in passed
        if aggressive_solo:
            assert solo["accepted"] == 25 and solo["OriginalPlacementVerified"] and solo["PlayerPursuit"]["BidirectionalStaticSeparation"] and solo["PlayerPursuit"]["DirectConservativeEnclosureOverlap"]
        population_idle_only = solo_inputs.get("population_idle_only", False)
        assert type(population_idle_only) is bool and population_idle_only == solo.get("PopulationIdleOnly", False)
        if population_idle_only:
            assert solo["OriginalPlacementVerified"] and solo["PlayerReturnPull"] is None
        solo_result = dict(file=path.name, SHA256=sha(path), actual_actor_encounter=False,
                           population_idle_only=population_idle_only, acquisition_family="aggressive-near" if aggressive_solo else "passive")
    hold_result = None
    hold_population_result = None
    if hold_source and result.returncode == 0:
        path = run / "hold-position.json"
        hold = json.loads(path.read_text(encoding="utf-8"))
        assert hold["schema"] == "source3484-original-hold-ground-routes-v1" and hold["OriginalPlacementVerified"]
        assert hold["Spawn"]["template_id"] == 3484 and hold["Spawn"]["spawner_id"] == 4795
        assert not hold["ObservedActorsOrWorldEncounter"] and not hold["GameplayReady"]
        hold_result = dict(file=path.name, SHA256=sha(path), actual_actor_encounter=False)
    if hold_population_static and result.returncode == 0:
        population_path = run / "hold-population.json"
        population = json.loads(population_path.read_text(encoding="utf-8"))
        assert population["schema"] == "source-original-hold-basic4-population-v1" and population["OriginalPlacementVerified"]
        assert not population["ObservedActorsOrWorldEncounter"] and not population["GameplayReady"]
        assert [s["template_id"] for s in population["Spawns"]] == [3484,3529,7651]
        assert population["DefinitionSHA"] == "e656ff92c0f5f4b519dfdac222b2a99ddb02edbf3152721bc6378cf0065f7a07"
        hold_population_result = dict(file=population_path.name,SHA256=sha(population_path),actual_actor_encounter=False)
    no_posture_result = None
    if no_posture_inputs and result.returncode == 0:
        path = run / "hold-no-posture.json"; value = json.loads(path.read_text(encoding="utf-8"))
        assert value["schema"] == "original-no-default-posture3597-source-v1" and value["OriginalPlacementVerified"]
        assert value["Spawn"]["template_id"] == 3597 and value["Spawn"]["spawner_id"] == 4859
        assert value["DefaultPostureDefined"] is False and value["DefaultPostureChangesExpected"] == 0
        assert not value["ObservedActorsOrWorldEncounter"] and not value["GameplayReady"]
        assert value["DefinitionSHA"] == no_posture_inputs["files"]["definition"]["sha256"]
        no_posture_result = dict(file=path.name,SHA256=sha(path),actual_actor_encounter=False)
    armed_hold_result=None
    if armed_hold_inputs and result.returncode == 0:
        path=run/"hold-no-posture-armed.json";hold=json.loads(path.read_text(encoding="utf-8"))
        assert hold["schema"]=="source10584-original-hold-ground-routes-v1" and hold["OriginalPlacementVerified"]
        assert hold["Spawn"]["template_id"]==10584 and hold["Spawn"]["spawner_id"]==66016
        assert not hold["DefaultPostureDefined"] and hold["DefaultPostureChangesExpected"]==0
        assert hold["DefinitionSHA"]==armed_hold_inputs["files"]["definition"]["sha256"]
        assert hold["StaticSceneSHA"]==armed_hold_inputs["files"]["static"]["sha256"]
        assert hold["OriginalRespawnDelaySeconds"]==54
        assert hold["PlayerReturnPull"]["BidirectionalStaticSeparation"] and len(hold["PlayerReturnPull"]["Points"])>=2
        assert not hold["ObservedActorsOrWorldEncounter"] and not hold["GameplayReady"]
        armed_hold_result=dict(file=path.name,SHA256=sha(path),actual_actor_encounter=False)
    armed_population_result=None
    if armed_hold_inputs and armed_hold_inputs.get("additional_placements") and result.returncode==0:
        q=run/"hold-armed-no-posture-population.json";v=json.loads(q.read_text(encoding="utf-8"))
        assert v["schema"]=="source10584-original-population-geometry-v1" and v["OriginalPlacementVerified"] and v["SharedPhysicalSourceVerified"] and v["DifferentStateEnvironmentsVerified"]
        assert v["DefinitionSHA"]==armed_hold_inputs["files"]["definition"]["sha256"] and v["PlacementSHA"]==armed_hold_inputs["files"]["placements"]["sha256"]
        base_variant,refined=v["variants"]
        assert base_variant["StaticSceneSHA"]==armed_hold_inputs["files"]["static"]["sha256"] and refined["StaticSceneSHA"]==armed_hold_inputs["files"]["population_static"]["sha256"]
        assert [row["Spawn"]["spawner_id"] for row in base_variant["qualified"]]==[66016,66018] and [row["Spawn"]["spawner_id"] for row in base_variant["rejected"]]==[66020]
        assert [row["Spawn"]["spawner_id"] for row in refined["qualified"]]==[66016,66020,66018] and refined["rejected"]==[]
        assert not v["ObservedActorsOrWorldEncounter"] and not v["GameplayReady"]
        armed_population_result=dict(file=q.name,SHA256=sha(q),actual_actor_encounter=False)
    priest_result=None
    if priest_inputs and result.returncode==0:
        q=run/"hold-priest.json";v=json.loads(q.read_text(encoding="utf-8"))
        assert v["schema"]=="source502-original-geometry-query-v1" and v["OriginalPlacementVerified"]
        assert v["Spawn"]["template_id"]==502 and v["Spawn"]["spawner_id"]==4846
        assert v["Agent"]["ModelID"]==11 and v["Agent"]["ActorModelID"]==2
        assert not v["ObservedActorsOrWorldEncounter"] and not v["GameplayReady"]
        priest_result=dict(file=q.name,SHA256=sha(q),actual_actor_encounter=False)
    priest_population_result=None
    if priest_inputs and priest_inputs.get("additional_placements") and result.returncode==0:
        q=run/"hold-priest-population.json";v=json.loads(q.read_text(encoding="utf-8"))
        assert v["schema"]=="source502-additional-placement-geometry-v1"
        assert [row["Spawn"]["spawner_id"] for row in v["qualified"]]==[4846,41199,41198,167879]
        assert [row["Spawn"]["spawner_id"] for row in v["rejected"]]==[4865,4797]
        assert v["DefinitionSHA"]==priest_inputs["files"]["definition"]["sha256"] and v["StaticSceneSHA"]==priest_inputs["files"]["static"]["sha256"]
        assert not v["ObservedActorsOrWorldEncounter"] and not v["GameplayReady"]
        priest_population_result=dict(file=q.name,SHA256=sha(q),actual_actor_encounter=False)
    crossarm_result=None
    if crossarm_inputs and result.returncode==0:
        q=run/"hold-crossarm.json";v=json.loads(q.read_text(encoding="utf-8"))
        assert v["schema"]=="source7669-original-hold-ground-routes-v1" and v["OriginalPlacementVerified"]
        assert v["Spawn"]["template_id"]==7669 and v["Spawn"]["spawner_id"]==32643
        assert v["DefaultPostureDefined"] is True and v["DefaultAnimActionID"]==50 and v["DefaultPostureSetID"]==5
        assert v["DefinitionSHA"]==crossarm_inputs["files"]["definition"]["sha256"] and v["StaticSceneSHA"]==crossarm_inputs["files"]["static"]["sha256"]
        assert v["OriginalRespawnDelaySeconds"]==56
        assert v["PlayerReturnPull"]["BidirectionalStaticSeparation"] and len(v["PlayerReturnPull"]["Points"])>=2
        assert not v["ObservedActorsOrWorldEncounter"] and not v["GameplayReady"]
        crossarm_result=dict(file=q.name,SHA256=sha(q),actual_actor_encounter=False)
    crossarm_population_result=None
    if crossarm_inputs and crossarm_inputs.get("additional_placements") and result.returncode==0:
        q=run/"hold-crossarm-population.json";v=json.loads(q.read_text(encoding="utf-8"))
        assert v["schema"]=="source7669-original-population-geometry-v1" and v["OriginalPlacementVerified"] and v["SharedEnvironmentVerified"]
        assert [row["Spawn"]["spawner_id"] for row in v["qualified"]]==[32643,32641] and v["rejected"]==[]
        assert v["DefinitionSHA"]==crossarm_inputs["files"]["definition"]["sha256"] and v["StaticSceneSHA"]==crossarm_inputs["files"]["static"]["sha256"]
        assert not v["ObservedActorsOrWorldEncounter"] and not v["GameplayReady"]
        crossarm_population_result=dict(file=q.name,SHA256=sha(q),actual_actor_encounter=False)
    assert isinstance(base,str) and base==manifest["source_commit"]==freeze["base_head"], "proof base must remain the exact compiled commit"
    proof = dict(source137_corridor_result=corridor_result, source142_corridor_result=second_corridor_result,
        hold_defined_fist3_sources={str(p):h for p,h in defined_sources.items()},
        hold_defined_fist3_133_result=dict(file="hold-defined-fist3-133.json",SHA256=sha(run/"hold-defined-fist3-133.json"),actual_actor_encounter=False) if defined_geometry133 is not None and result.returncode==0 else None,
        hold_defined_fist3_result=dict(file="hold-defined-fist3.json",SHA256=sha(run/"hold-defined-fist3.json"),actual_actor_encounter=False) if defined_geometry is not None and result.returncode==0 else None,
        hold_crossarm_population_result=crossarm_population_result,hold_crossarm_result=crossarm_result,hold_crossarm_sources={str(p):h for p,h in crossarm_sources.items()},
        hold_priest_population_result=priest_population_result,hold_priest_result=priest_result,hold_priest_sources={str(p):h for p,h in priest_sources.items()},
        hold_armed_no_posture_population_result=armed_population_result,hold_armed_no_posture_result=armed_hold_result,hold_armed_no_posture_sources={str(p):h for p,h in armed_hold_sources.items()},
        hold_no_posture_result=no_posture_result,hold_no_posture_sources={str(p):h for p,h in no_posture_sources.items()},
        hold_position_result=hold_result,hold_population_result=hold_population_result,
        solo_roaming_result=solo_result, solo_roaming_sources={str(path): expected for path, expected in solo_sources.items()},
        roaming3497_result=roaming_result, roaming_navigation_sources={str(p): h for p,h in roaming_sources.items()},
        second_zone_sources={str(path): expected for path, expected in second_sources.items()},
        optional_second_zone_test_not_executed=not bool(second_sources), omitted_source_tests=skipped_source_tests,
        schema_version=1, succeeded=ok, source_base_commit=base,
        static_part_fixture=static_fixture,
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
