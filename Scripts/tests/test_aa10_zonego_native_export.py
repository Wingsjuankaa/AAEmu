"""Tampering and RVA mapping regressions; synthetic bytes are never executed."""
import copy
import hashlib
from pathlib import Path
import struct
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from VerifyAa10ZoneGoNativeExport import verify_rows


def fixture():
    raw = bytearray(1024)
    raw[:2] = b"MZ"
    struct.pack_into("<I",raw,60,128)
    raw[128:132] = b"PE\0\0"
    struct.pack_into("<HH",raw,132,0x8664,1)
    struct.pack_into("<H",raw,148,240)
    struct.pack_into("<H",raw,152,0x20b)
    struct.pack_into("<Q",raw,176,0x39000000)
    struct.pack_into("<IIII",raw,400,512,0x1000,512,512)
    raw[512:516] = b"\x48\x31\xc0\xc3"
    digest = hashlib.sha256(raw).hexdigest()
    data = {"binary_sha256":digest,"base":"39000000","functions":[{"entry":"39001000","rva":"1000","instructions":[
        {"address":"39001000","bytes":"4831c0"},{"address":"39001003","bytes":"c3"}]}]}
    return bytes(raw), data, digest


class NativeExportTests(unittest.TestCase):
    def test_exact_instructions_with_distinct_rva_and_file_offset(self):
        raw,data,digest=fixture()
        result=verify_rows(raw,data,digest)
        self.assertEqual((result["functions"],result["instructions"],result["instruction_bytes"]),(1,2,4))

    def test_patched_analysis_wrong_rva_and_unbacked_bytes_rejected(self):
        raw,data,digest=fixture()
        for field,value in [("bytes","4931c0"),("address","39001400"),("bytes","")]:
            changed=copy.deepcopy(data)
            changed["functions"][0]["instructions"][0][field]=value
            with self.subTest(field=field,value=value),self.assertRaises(ValueError):
                verify_rows(raw,changed,digest)
        for field,value in [("rva","1001"),("instructions",[])]:
            changed=copy.deepcopy(data);changed["functions"][0][field]=value
            with self.assertRaises(ValueError):verify_rows(raw,changed,digest)
        data["functions"][0]["instructions"].append(data["functions"][0]["instructions"][0])
        with self.assertRaises(ValueError):verify_rows(raw,data,digest)

    def test_wrong_identity_or_rebase_is_not_normalized_away(self):
        raw,data,digest=fixture()
        with self.assertRaises(ValueError):verify_rows(raw,data,"0"*64)
        data["base"]="180000000"
        with self.assertRaises(ValueError):verify_rows(raw,data,digest)


if __name__ == "__main__":unittest.main()
