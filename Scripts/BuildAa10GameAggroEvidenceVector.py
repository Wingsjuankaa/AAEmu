"""Independent Python struct-layout oracle for the private Scene Game-evidence fixture.

It never calls CSharp/Go codecs or native binaries. With no arguments, prints
JSON; --output explicitly writes the requested fixture file.
"""
from pathlib import Path
import argparse
import sys

import struct,hashlib,json,base64
f=lambda x:struct.unpack('<I',struct.pack('<f',x))[0]
def pose(x,y,z):return struct.pack('<IIIfff',7,7,179,x,y,z)
def witness(seq,kind,amount,applied,src=100,inc=125,position=1,known=True):
 return struct.pack('<QBBHiiIII',seq,kind,3 if known else 0,0,amount,applied,f(src),f(inc),0)+(pose(-0.0,2,3)+pose(position,2,3) if known else bytes(48))
a=witness(4,0,7,8);latest=witness(9,0,0,0,position=30)
b=witness(1,0,-200,-2,src=1);b_latest=witness(3,0,100,1,src=1)
slots=[struct.pack('<Q',42)+a+latest+a,struct.pack('<Q',42)+b+b_latest+b_latest]
def life(token,ident,kind):return struct.pack('<QIB3x32s',token,ident,kind,hashlib.sha256(('life-'+str(token)).encode()).digest())
body=struct.pack('<8sHHIQQiIQQII',b'AA10WTF2',1,1,728,7,1,179,7,37,0,1,2)+life(900,100,1)
body+=life(500,10,0)+struct.pack('<iii',7,0,0)+slots[0]
body+=life(501,11,0)+struct.pack('<iii',5,1,0)+slots[1]
assert len(body)==728 and len(slots[0])==248
root={'schema':'private-scene-Game-evidence-v1','snapshot_hex':body.hex(),'snapshot_sha256':hashlib.sha256(body).hexdigest(),'metadata_hex':b''.join(slots).hex(),'unknown_slot_hex':bytes(248).hex(),'native_selection_qualified':False}


def qualified_vector():
    a = witness(4, 0, 10, 10, inc=100)
    latest = witness(9, 0, 0, 0, inc=100, position=30)
    b = witness(1, 0, 20, 20, inc=100)
    last = witness(3, 0, 30, 30, inc=100)
    def slot(first, current, nonzero):
        value = bytearray(struct.pack("<Q", 42) + first + current + nonzero)
        for offset, flags in [(36, 7), (116, 1), (196, 1)]:
            struct.pack_into("<I", value, offset, flags)
        return bytes(value)
    slots = [slot(a, latest, a), slot(b, last, last)]
    frame = struct.pack("<8sHHIQQiIQQII", b"AA10WTF3", 1, 1, 728, 7, 1, 179, 7, 37, 0, 1, 2) + life(900, 100, 1)
    frame += life(500, 10, 0) + struct.pack("<iii", 10, 0, 0) + slots[0]
    frame += life(501, 11, 0) + struct.pack("<iii", 50, 0, 0) + slots[1]
    return {"schema": "private-scene-qualified-identity-damage-v1", "snapshot_hex": frame.hex(),
            "snapshot_sha256": hashlib.sha256(frame).hexdigest(), "metadata_hex": b"".join(slots).hex(),
            "native_identity_damage": True}

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--qualified", action="store_true")
    args = parser.parse_args()
    text = json.dumps(qualified_vector() if args.qualified else root, indent=2) + "\n"
    if args.output:
        args.output.write_text(text, encoding="utf-8", newline="\n")
    else:
        sys.stdout.buffer.write(text.encode("utf-8"))
