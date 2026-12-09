"""Resolve archived model identities to verified index entries, never geometry.

AA10 Open3655a250 ->3654aaf0 lowercases ASCII and removes trailing isspace.
This bounded input domain covers printable ASCII normalized virtual CGF paths
and the observed suffix0x20 only. Raw identity is never replaced by lookup.
Missing/unsupported input cannot be classified NoGeometry: LoadStatObj may
return its default CGF after a failed load. No package, DLL or service is opened.
"""
import argparse
import csv
import hashlib
import json
from pathlib import Path

NATIVE_RULE = {
 "profile":"aa10-ascii-model-open-space-v1",
 "engine_SHA256":"5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf",
 "system_SHA256":"960eb685dfcb509fc78fe3dfefc23e4d08f5e5add6c53a31beb8c93ff006c88a",
 "normalize_module_SHA256":"d81ba53e5df0dc6b5031d3d423a6a2720288d6ca40be0768aae85e2f30ea4113",
 "Open_RVA":"5a250","suffix_helper_RVA":"4aaf0","isspace_call_RVA":"4ab48",
 "scope":"printable ASCII normalized virtual paths; lowercase A-Z and remove suffix ASCII0x20 only; raw/cache identity retained",
}

def open_lookup_key(raw):
 if not isinstance(raw,str) or not raw or len(raw)>255:
  raise ValueError("bounded nonempty archived model identity required")
 # Locale/Unicode, controls and earlier XlNormalizePath transformations are not
 # silently guessed by this specific observed-file-open component.
 if any(ord(c)<32 or ord(c)>126 for c in raw) or "\\" in raw or ":" in raw or raw.startswith("/") or "//" in raw:
  raise ValueError("outside normalized printable-ASCII virtual-path profile")
 trimmed=raw.rstrip(" ")
 if not trimmed or any(part in ("", ".", "..") for part in trimmed.split("/")):
  raise ValueError("unsupported virtual-path components")
 return "".join(chr(ord(c)+32) if "A"<=c<="Z" else c for c in trimmed)

def resolve_sources(keys,index,expected_sha):
 if not isinstance(keys,list) or not keys or len(keys)>65536:
  raise ValueError("bounded distinct source identities required")
 if any(not isinstance(key,str) for key in keys) or len(set(keys))!=len(keys):
  raise ValueError("bounded distinct source identities required")
 names={};report=[]
 for key in keys:
  if not isinstance(key,str):raise ValueError("model identities must be strings")
  item={"key":key,"status":"unresolved"}
  try:
   item["lookup_key"]=open_lookup_key(key);names.setdefault(item["lookup_key"],[]).append(item)
  except ValueError as error:item.update(status="unsupported_lookup_profile",reason=str(error))
  report.append(item)
 before=index.stat();digest=hashlib.sha256();row_count=0
 class Lines:
  def __init__(self,f):self.f=f;self.first=True
  def __iter__(self):return self
  def __next__(self):
   b=self.f.readline(65537)
   if not b:raise StopIteration
   if len(b)>65536:raise ValueError("index line budget")
   digest.update(b);s=b.decode("utf-8-sig" if self.first else "utf-8");self.first=False;return s
 with index.open("rb") as stream:
  for row_count,row in enumerate(csv.DictReader(Lines(stream),delimiter="\t"),1):
   if row_count>2000000:raise ValueError("index row budget")
   if row["name"] not in names:continue
   entry={"name":row["name"],"offset":int(row["offset"]),"size":int(row["size"]),"md5":row["md5"].lower()}
   if entry["offset"]<0 or entry["size"]<=0 or len(entry["md5"])!=32 or any(c not in "0123456789abcdef" for c in entry["md5"]):
    raise ValueError("invalid selected index metadata")
   for item in names[row["name"]]:
    if "source_index" in item:raise ValueError("ambiguous duplicate index entry")
    item.update(status="resolved_index_entry",source_index=entry,index_row=row_count)
 after=index.stat()
 if digest.hexdigest()!=expected_sha or (before.st_size,before.st_mtime_ns)!=(after.st_size,after.st_mtime_ns):
  raise ValueError("index SHA/stability differs from declared source")
 for item in report:
  if item["status"]=="unresolved":item["status"]="missing_index_entry_unknown_default"
 return {"schema":"aa10-model-source-lookup-v1","native_rule":NATIVE_RULE,"index_SHA256":digest.hexdigest(),
  "index_bytes":before.st_size,"index_rows":row_count,"models":report,
  "all_model_sources_resolved":all(x["status"]=="resolved_index_entry" for x in report),
  "raw_identity_preserved":True,"physical_geometry_or_NoGeometry_accepted":False,
  "package_payload_bytes_read":0,"runtime_collision_queries_enabled":False}

def main():
 parser=argparse.ArgumentParser(description=__doc__)
 for name in ("keys","index","output"):parser.add_argument("--"+name,type=Path,required=True)
 for name in ("keys-sha256","index-sha256"):parser.add_argument("--"+name,required=True)
 parser.add_argument("--require-all",action="store_true");args=parser.parse_args()
 if args.keys.stat().st_size>4*1024*1024:raise ValueError("source-key input budget")
 raw=args.keys.read_bytes()
 if hashlib.sha256(raw).hexdigest()!=args.keys_sha256:raise ValueError("source-key SHA differs")
 result=resolve_sources(json.loads(raw),args.index,args.index_sha256)
 result["source_keys_SHA256"]=args.keys_sha256
 result["method_SHA256"]=hashlib.sha256(Path(__file__).read_bytes()).hexdigest()
 encoded=(json.dumps(result,ensure_ascii=False,indent=2)+"\n").encode("utf-8")
 args.output.parent.mkdir(parents=True,exist_ok=True);args.output.write_bytes(encoded)
 print(json.dumps({"model_identities":len(result["models"]),"resolved":sum(x["status"]=="resolved_index_entry" for x in result["models"]),
  "all_resolved":result["all_model_sources_resolved"],"output_SHA256":hashlib.sha256(encoded).hexdigest(),"geometry_admitted":False}))
 if args.require_all and not result["all_model_sources_resolved"]:raise SystemExit(1)

if __name__=="__main__":main()
