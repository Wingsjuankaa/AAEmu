"""Read bounded native packet vtables from the pinned PE, in Linux Docker."""
from __future__ import annotations

import hashlib
import json
from pathlib import Path
import struct
import subprocess
import sys

SHA="8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a"
PYTHON="python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e"


def inspect(path,addresses):
    raw=path.read_bytes()
    if hashlib.sha256(raw).hexdigest()!=SHA:raise ValueError("Native PE identity differs")
    pe=struct.unpack_from("<I",raw,60)[0]
    if raw[:2]!=b"MZ" or raw[pe:pe+4]!=b"PE\0\0":raise ValueError("Invalid PE")
    machine,count=struct.unpack_from("<HH",raw,pe+4)
    optional=pe+24;size=struct.unpack_from("<H",raw,pe+20)[0]
    base=struct.unpack_from("<Q",raw,optional+24)[0]
    if machine!=0x8664 or base!=0x39000000:raise ValueError("Unexpected x64 image base")
    sections=[]
    for i in range(count):
        at=optional+size+i*40
        _,rva,length,offset=struct.unpack_from("<IIII",raw,at+8)
        flags=struct.unpack_from("<I",raw,at+36)[0]
        if offset+length>len(raw):raise ValueError("Truncated PE section")
        sections.append((rva,length,offset,flags))
    result=[]
    for address in addresses:
        relative=int(address,16)-base
        hits=[s for s in sections if s[0]<=relative and relative+80<=s[0]+s[1]]
        if len(hits)!=1 or hits[0][3]&0x80000000:raise ValueError("Vtable is not read-only PE data")
        rva,_,offset,_=hits[0]
        values=struct.unpack_from("<10Q",raw,offset+relative-rva)
        rows=[]
        stop=None
        for i,target in enumerate(values):
            executable=any(r<=target-base<r+n and flags&0x20000000 for r,n,_,flags in sections)
            if not executable:
                stop={"slot_offset":hex(i*8),"target":hex(target)}
                break
            rows.append({"slot_offset":hex(i*8),"target":hex(target),"executable":executable})
        result.append({"address":address,"read_only_window_hex":raw[offset+relative-rva:offset+relative-rva+80].hex(),"executable_prefix":rows,"first_nonexecutable":stop})
    return {"schema_version":1,"binary_sha256":SHA,"base":hex(base),"tables":result,"game_dll_executed":False,"full_copies":0}


def main():
    addresses=sys.argv[1:]
    if not 1<=len(addresses)<=8 or any(len(a)>16 or any(c not in "0123456789abcdefABCDEF" for c in a) for a in addresses):raise SystemExit("Pass up to eight explicit hex vtable addresses")
    repo=Path(__file__).resolve().parents[1];root=repo.parents[1]
    out=root/"artifacts/zonego/native-population"
    source_hash=hashlib.sha256(Path(__file__).read_bytes()).hexdigest()
    args=["docker","run","--rm","--pull","never","--network","none","--read-only","--cap-drop","ALL","--user","65532","--memory","128m","--cpus","2",
          "-v",str(Path(__file__).resolve())+":/inspect.py:ro","-v",str(root/"zones/retail-zone-server-r575/Bin64/x2game-dev_dedicate.dll")+":/native.dll:ro",
          PYTHON,"python","-B","/inspect.py","--inspect",*addresses]
    data=json.loads(subprocess.run(args,check=True,capture_output=True).stdout)
    if hashlib.sha256(Path(__file__).read_bytes()).hexdigest()!=source_hash:raise RuntimeError("Vtable tool changed")
    data.update(image=PYTHON,source_sha256=source_hash)
    out.mkdir(parents=True,exist_ok=True)
    key=hashlib.sha256(" ".join(addresses).encode()).hexdigest()[:10]
    (out/("vtables-"+key+".json")).write_text(json.dumps(data,indent=2)+"\n",encoding="utf-8")
    print(json.dumps(data),flush=True)


if __name__=="__main__":
    if sys.argv[1:2]==["--inspect"]:print(json.dumps(inspect(Path("/native.dll"),sys.argv[2:])))
    else:main()
