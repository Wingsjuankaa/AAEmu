"""Cross-check Go geometry samples against the existing C# production reader."""
import argparse
import json
from pathlib import Path
import struct

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--go-probe", type=Path, required=True)
parser.add_argument("--csharp-probe", type=Path, required=True)
args = parser.parse_args()
go = json.loads(args.go_probe.read_text(encoding="utf-8-sig"))
cs = json.loads(args.csharp_probe.read_text(encoding="utf-8-sig"))
assert go["profile"] == "geometry-format-spike"
assert cs["profile"] == "geometry-format-spike-csharp-reference"
assert not go["gameplay_ready"] and not cs["gameplay_ready"]
assert (go["nodes"], go["links"]) == (cs["node_count"], cs["link_count"])
assert go["canonical_sha256"] == cs["canonical_sha256"], "complete C#/Go reader projection differs"


def bits(value):
    return struct.unpack("<I", struct.pack("<f", value))[0]


def vector(value):
    return [bits(value[k]) for k in ("X", "Y", "Z")]


assert vector(go["bounds"]["Min"]) == cs["bounds_min"]
assert vector(go["bounds"]["Max"]) == cs["bounds_max"]
byid = {n["ID"]: n for n in go["node_samples"].values()}
for expected in cs["node_samples"]:
    actual = byid[expected["id"]]
    assert vector(actual["Dir"]) == expected["dir"]
    assert vector(actual["Up"]) == expected["up"]
    assert vector(actual["Pos"]) == expected["pos"]
    assert actual["Index"] == expected["index"]
    assert actual["Obstacles"] == expected["obstacles"]
    # C# projects the two raw type bytes separately; Go retains the native word.
    assert [actual["Type"] & 255, actual["Type"] >> 8, actual["Flags0"], actual["Flags1"]] == expected["flags"]
for expected in cs["link_samples"]:
    actual = go["link_samples"][str(expected["row"])]
    assert actual["Source"] == expected["source"] and actual["Target"] == expected["target"]
    assert vector(actual["Center"]) == expected["center"]
    assert [bits(actual[k]) for k in ("MaxPassRadius", "Exposure", "Length", "MaxWaterDepth", "MinWaterDepth")] == expected["metric_bits"]
    assert actual["StartIndex"] == expected["start"] and actual["EndIndex"] == expected["end"]
    assert (actual["PureTriangular"] == 1) == expected["pure_triangular"]
    assert (actual["SimplePassability"] == 1) == expected["simple_passability"]
print(json.dumps({"nodes": go["nodes"], "links": go["links"], "node_samples_checked": len(cs["node_samples"]),
                  "link_samples_checked": len(cs["link_samples"]), "float32_bits_match": True,
                  "all_records_canonical_hash_match": True, "canonical_sha256": go["canonical_sha256"], "gameplay_ready": False}))
