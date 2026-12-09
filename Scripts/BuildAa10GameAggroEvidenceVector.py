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


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    text = json.dumps(root, indent=2) + "\n"
    if args.output:
        args.output.write_text(text, encoding="utf-8", newline="\n")
    else:
        sys.stdout.buffer.write(text.encode("utf-8"))
