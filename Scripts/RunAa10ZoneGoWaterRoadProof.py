"""Independent variable type11/13 projection against a frozen Linux Go CLI.

Only two sparse Pak cells enter sealed memfd. No World/CGF payload is persisted.
"""
from __future__ import annotations
import argparse,collections,copy,datetime as dt,hashlib,importlib.util,json,os
from pathlib import Path
import struct,subprocess,sys,time
sys.dont_write_bytecode=True
ROOT=Path('E:/AAEmu/rama_10');REPO=ROOT/'server/AAEmu';OUT=ROOT/'artifacts/zonego/water-road-reference-proof'
PIN='fac194c94b53b48c06d968aea6652b5c59ce792c'
GO='golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280'
PYTHON='python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e'
BASE_SHA='f8171c1d895cce3e0740c8596336e6aa145509bd8bcebe45d144bd5a76efa3ad'
FOOTER='60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17'
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/compiledplacements.go','AAEmu.ZoneGo/internal/geometry/compiledvegetation.go','AAEmu.ZoneGo/internal/geometry/compiledwaterroad.go','AAEmu.ZoneGo/cmd/zoneplacements/main.go']
SPECS=[('003_030',63670272512,36735,'3c42f626aeeb7458064c0e5df0245c83','325ea28e0178da83aebe1c9a0b6045ca8b7663cdb6cb71e54a133e44bc4eb057'),('024_025',65997159424,80832,'50d597317d31ede0099fe49d5cd82007','c10c4486cef95f7cc1c6996daf65cfa623cff09d9c0ae22fa659a66c5567644c')]
NATIVE={'30223480.json':'e3f30d1d5088a8a94afa5a737a4c2e905be89ba3b12dabf077e9ace7fdf662c4','30222aa0.json':'c6d03caad574737cae8cde22b5fe630ac5553cc9c2b99fcccc9b81d3c437c744'}
def digest(b):return hashlib.sha256(b).hexdigest()
def sha(p):return digest(p.read_bytes())
def require(ok,message):
 if not ok:raise ValueError(message)

def independent_projector(base):
 """Reuses frozen Python source framing; never loads or interprets Go as expected."""
 require(sha(base)==BASE_SHA,'frozen Python base SHA')
 source=base.read_text();fn=source[source.index('def project(data):'):source.index('def compare(')]
 width='''width = {1: 132, 2: 68, 9: 115}.get(kind)
            if kind == 11:
                require(end-cursor >= 123, 'water fixed header truncated')
                a,b = struct.unpack_from('<I',data,cursor+4+0x67)[0],struct.unpack_from('<I',data,cursor+4+0x73)[0]
                width = 123 + 12*(a+b)
            elif kind == 13:
                require(end-cursor >= 67, 'road fixed header truncated')
                count = struct.unpack_from('<i',data,cursor+4+0x27)[0]
                width = 67 + 12*max(count,0)'''
 before='width = {1: 132, 2: 68, 9: 115}.get(kind)';require(fn.count(before)==1,'base width location');fn=fn.replace(before,width)
 before='''            else:
                word = struct.unpack_from("<I", body, 107)[0]'''
 after='''            elif kind == 11:
                a,b = struct.unpack_from('<I',body,0x67)[0],struct.unpack_from('<I',body,0x73)[0]
                mat = struct.unpack_from('<i',body,0x33)[0]
                require(mat < tables[1]['row_count'],'water material range')
                common.update(fixed_header_hex=body[:119].hex(),bounds_bits=list(struct.unpack_from('<6I',body)),volume_type_raw=body[0x27],field2b_raw_hex=body[0x2b:0x33].hex(),material_index_i32=mat,field47_words=list(struct.unpack_from('<4I',body,0x47)),point_counts_u32=[a,b],point_stream_body_offsets=[119,119+12*a],point_streams_bits=[[list(p) for p in struct.iter_unpack('<3I',body[119:119+12*a])],[list(p) for p in struct.iter_unpack('<3I',body[119+12*a:])]])
            elif kind == 13:
                count=struct.unpack_from('<i',body,0x27)[0];word=struct.unpack_from('<I',body,0x3b)[0]
                require((word&0xffffff)<tables[1]['row_count'],'road material range')
                common.update(fixed_header_hex=body[:63].hex(),bounds_bits=list(struct.unpack_from('<6I',body)),point_count_raw_i32=count,field2b_words=list(struct.unpack_from('<4I',body,0x2b)),material_word=word,material_low24=word&0xffffff,material_high8=word>>24,point_stream_body_offsets=[63],point_streams_bits=[[list(p) for p in struct.iter_unpack('<3I',body[63:])]])
            else:
                word = struct.unpack_from("<I", body, 107)[0]'''
 require(fn.count(before)==1,'base row location');fn=fn.replace(before,after)
 fn=fn.replace('compiled-placement-records-types-1-2-9-reference-lab-v1','compiled-placement-records-types-1-2-9-11-13-reference-lab-v1')
 before='"vegetation_count": counts[2],';require(fn.count(before)==1,'base totals location');fn=fn.replace(before,'"vegetation_count": counts[2], "water_volume_count": counts[11], "road_count": counts[13], "water_road_geometry_queries_enabled": False,')
 namespace={'struct':struct,'collections':collections,'digest':digest,'require':require};exec(compile(fn,str(base)+'#water-road-extension','exec'),namespace)
 return namespace['project']

def worker():
 import fcntl
 O=Path('/out');project=independent_projector(Path('/baseline.py'));timings=[];negatives=[];results=[]
 for name,h in NATIVE.items():require(sha(Path('/native')/name)==h,'native function source SHA')
 def cli(data,label,profile='water-road',expected_sha=None,reason=None):
  fd=os.memfd_create('aa10-water-road',os.MFD_ALLOW_SEALING)
  try:
   with os.fdopen(os.dup(fd),'wb') as f:f.write(data)
   fcntl.fcntl(fd,fcntl.F_ADD_SEALS,fcntl.F_SEAL_WRITE|fcntl.F_SEAL_GROW|fcntl.F_SEAL_SHRINK|fcntl.F_SEAL_SEAL)
   args=['/zoneplacements','--cell','/proc/self/fd/'+str(fd),'--sha256',expected_sha or digest(data)]
   if profile!='strict':args.append('--allow-'+profile+'-references')
   start=dt.datetime.now(dt.timezone.utc).isoformat();clock=time.monotonic();p=subprocess.run(args,pass_fds=[fd],capture_output=True,timeout=30);timings.append({'name':label,'started_utc':start,'seconds':time.monotonic()-clock,'exit':p.returncode,'sealed_memfd':True})
   if reason:
    require(p.returncode==1 and not p.stdout and reason in p.stderr.decode(),label+' rejection reason/stdout: '+p.stderr.decode());negatives.append({'name':label,'exit':1,'stdout_bytes':0,'stderr':p.stderr.decode()});return None
   require(p.returncode==0,label+' CLI error: '+p.stderr.decode());return p.stdout
  finally:os.close(fd)
 def compare(a,b):require(a==b,'whole report field/span/point-bit mismatch')
 def comparator_negatives(expected):
  row=next(i for i,r in enumerate(expected['records']) if r['kind'] in [11,13]);record=expected['records'][row];cases=[]
  for key,value in [('node',0xffffffff),('offset',0xffffffff),('payload_relative_offset',0xffffffff),('bytes',0),('raw_sha256','0'*64),('fixed_header_hex','00'),('bounds_bits',[]),('point_stream_body_offsets',[0]),('point_streams_bits',[])]:
   b=copy.deepcopy(expected);b['records'][row][key]=value;cases.append((key,b))
  b=copy.deepcopy(expected);b['records'][row]['point_streams_bits'][0][0][0]^=1;cases.append(('single-point-bit',b))
  b=copy.deepcopy(expected);b['records'].pop();cases.append(('missing-record',b))
  key='point_counts_u32' if record['kind']==11 else 'point_count_raw_i32';b=copy.deepcopy(expected);b['records'][row][key]=None;cases.append(('raw-count',b))
  for name,b in cases:
   try:compare(expected,b)
   except ValueError:continue
   raise ValueError('comparator accepted '+name)
  return [n for n,_ in cases]
 before=Path('/pak').stat();require(before.st_size==68963258880,'package bytes');readbytes=0;real=[]
 with Path('/pak').open('rb') as f:
  f.seek(-512,2);footer=f.read(512);require(digest(footer)==FOOTER,'footer')
  for cell,base,N,md5,h in SPECS:
   f.seek(base);data=f.read(N);readbytes+=len(data);require(len(data)==N and hashlib.md5(data).hexdigest()==md5 and digest(data)==h,'source MD5/SHA')
   expected,spans=project(data);a=cli(data,cell+'-process1');b=cli(data,cell+'-process2');require(a==b,'fresh process determinism');compare(expected,json.loads(a))
   (O/(cell+'-projection.json')).write_bytes(a);(O/(cell+'-expected.json')).write_text(json.dumps(expected,indent=2)+'\n');(O/(cell+'-spans.json')).write_text(json.dumps(spans,indent=2)+'\n')
   cli(data,cell+'-strict-reject','strict',reason='unsupported type');cli(data,cell+'-vegetation-reject','vegetation',reason='unsupported type');cli(data,cell+'-SHA-reject',expected_sha='0'*64,reason='SHA-256 mismatch')
   variable=next(s for s in spans if s['kind'] in [11,13]);kind=variable['kind'];record=next(r for r in expected['records'] if r['offset']==variable['file_offset'])
   point_count=sum(len(p) for r in expected['records'] for p in r.get('point_streams_bits',[]))
   results.append({'cell':cell,'source_offset':base,'source_bytes':N,'source_MD5':md5,'source_SHA256':h,'node_count':expected['node_count'],'record_count':expected['record_count'],'brushes':expected['brush_count'],'waters':expected['water_volume_count'],'roads':expected['road_count'],'point_triplets':point_count,'all_field_header_point_bits_rawSHA_spans_equal':True,'projection_SHA256':digest(a),'comparator_negatives_rejected':comparator_negatives(expected)})
   # Only type/header/count changes below: native activation never runs.
   m=bytearray(data);struct.pack_into('<I',m,variable['file_offset'],6);cli(m,cell+'-unknown6',reason='unsupported type')
   m=bytearray(data);countoff=0x67 if kind==11 else 0x27;struct.pack_into('<I',m,variable['file_offset']+4+countoff,0xffffffff if kind==11 else 0x7fffffff);cli(m,cell+'-huge-count',reason='truncated water/road header or point streams')
   # Points/header NaN and signed zero are archival raw bits, not float gates.
   m=bytearray(data);struct.pack_into('<I',m,variable['file_offset']+4,0x7fc12345);pointoff=record['point_stream_body_offsets'][0];struct.pack_into('<3I',m,variable['file_offset']+4+pointoff,0x80000000,0x7fc12345,0x7f800000);e,_=project(m);compare(e,json.loads(cli(m,cell+'-synthetic-raw-NaN-signedzero')))
   if kind==13:
    # Negative count preserves signed value and consumes no tail; retain all
    # remaining records by removing this archived point span and fixing NodeN.
    start=variable['file_offset'];fixedend=start+67;end=start+variable['bytes'];m=bytearray(data[:fixedend]+data[end:]);struct.pack_into('<i',m,start+4+0x27,-1);struct.pack_into('<I',m,variable['node_header_offset']+28,variable['payload_bytes']-(end-fixedend));e,_=project(m);compare(e,json.loads(cli(m,'road-negative-count-empty-tail')))
   real.append((data,spans))
  f.seek(-512,2);require(f.read(512)==footer,'footer changed')
 after=Path('/pak').stat();require((before.st_size,before.st_mtime_ns,before.st_ino)==(after.st_size,after.st_mtime_ns,after.st_ino),'package changed')
 require(readbytes==117567 and sum(r['node_count'] for r in results)==2903 and sum(r['record_count'] for r in results)==63 and sum(r['point_triplets'] for r in results)==270,'known selected source totals')
 report={'schema_version':1,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'script_SHA256':sha(Path(__file__)),'base_Python_SHA256':BASE_SHA,'native_function_SHA256':NATIVE,'binary_SHA256':sha(Path('/zoneplacements')),'runtime_uid':os.getuid(),'source_package_stable':True,'footer_SHA256':FOOTER,'source_payload_bytes_read':readbytes,'footer_bytes_read':1024,'cells':results,'totals':{'nodes':2903,'records':63,'brushes':51,'waters':1,'roads':11,'point_triplets':270},'CLI_negatives':negatives,'synthetic_NaN_signedzero_and_negative_road_count_preserved':True,'timings':timings,'input_cells_only_in_sealed_memfd':True,'World_CGF_files_persisted':0,'Native_activation_queries_geometry_World_claimed':False}
 (O/'worker-proof.json').write_text(json.dumps(report,indent=2)+'\n');print(json.dumps({'status':'PASS','totals':report['totals'],'CLI_negatives':len(negatives),'worker_SHA256':sha(O/'worker-proof.json')}))

def host():
 sys.path.insert(0,str(REPO/'Scripts'));import BuildAa10ZoneGoImage as build
 OUT.mkdir(parents=True,exist_ok=True);script=REPO/'Scripts/RunAa10ZoneGoWaterRoadProof.py';baseline=REPO/'Scripts/RunAa10ZoneGoVegetationProof.py';require(sha(baseline)==BASE_SHA,'baseline immutable')
 source={n:sha(REPO/n) for n in OVERLAYS};helper=sha(REPO/'Scripts/BuildAa10ZoneGoImage.py');scriptsha=sha(script);original=build.git
 def pinned(*args):return (PIN+'\n').encode() if args==('rev-parse','HEAD') else original(*args)
 build.git=pinned
 try:payload,m=build.source_context(OVERLAYS)
 finally:build.git=original
 require(m['overlay_sha256']==source,'captured source hashes');(OUT/'source-context-manifest.json').write_text(json.dumps(m,indent=2)+'\n');started=dt.datetime.now(dt.timezone.utc).isoformat();clock=time.monotonic()
 cmd=['docker','run','--rm','-i','--network','none','--read-only','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m','--tmpfs','/src:rw,nosuid,size=32m','--mount','type=bind,source='+str(OUT)+',target=/out','--mount','type=bind,source='+str(ROOT/'artifacts/zonego/go-cache')+',target=/cache',GO,'sh','-c','tar -xf - -C /src && cd /src && GOCACHE=/cache GOMAXPROCS=2 CGO_ENABLED=0 GOTOOLCHAIN=local go build -o /out/zoneplacements ./cmd/zoneplacements']
 with (OUT/'build.log').open('wb') as log:r=subprocess.run(cmd,input=payload,stdout=log,stderr=subprocess.STDOUT,timeout=240)
 require(r.returncode==0,'build failed; see build.log');buildtime=time.monotonic()-clock
 native=ROOT/'artifacts/zonego/native-navigation/compiled-placement-type11-frontier'
 cmd=['docker','run','--rm','--network','none','--read-only','--user','65532:65532','--cap-drop','ALL','--security-opt','no-new-privileges','--cpus','2','--memory','1g','--pids-limit','64','-e','PYTHONDONTWRITEBYTECODE=1','--mount','type=bind,source='+str(ROOT/'zones/retail-zone-server-r575/game_pak')+',target=/pak,readonly','--mount','type=bind,source='+str(script)+',target=/proof.py,readonly','--mount','type=bind,source='+str(baseline)+',target=/baseline.py,readonly','--mount','type=bind,source='+str(native)+',target=/native,readonly','--mount','type=bind,source='+str(OUT/'zoneplacements')+',target=/zoneplacements,readonly','--mount','type=bind,source='+str(OUT)+',target=/out',PYTHON,'python','/proof.py','--worker']
 with (OUT/'worker.log').open('wb') as log:r=subprocess.run(cmd,stdout=log,stderr=subprocess.STDOUT,timeout=180)
 require(r.returncode==0,'independent worker failed; see worker.log')
 require(source=={n:sha(REPO/n) for n in OVERLAYS} and sha(script)==scriptsha and sha(baseline)==BASE_SHA and helper==sha(REPO/'Scripts/BuildAa10ZoneGoImage.py'),'source changed')
 report=json.loads((OUT/'worker-proof.json').read_text());files={p.name:{'bytes':p.stat().st_size,'SHA256':sha(p)} for p in sorted(OUT.iterdir()) if p.is_file() and p.name!='proof-latest.json'}
 proof={'schema_version':1,'started_utc':started,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'succeeded':True,'script_SHA256':scriptsha,'base_Python_SHA256':BASE_SHA,'helper_SHA256':helper,'source_context_commit':PIN,'explicit_overlays':source,'source_context_files':m['files'],'source_context_bytes_RAM':m['context_bytes'],'build_seconds':buildtime,'total_seconds':time.monotonic()-clock,'images':{'Go':GO,'Python':PYTHON},'totals':report['totals'],'sources_before_after_equal':True,'Go_Sources_edited':False,'World_CGF_files_extracted':0,'Git_runtime_changes':False,'artifacts':files}
 (OUT/'proof-latest.json').write_text(json.dumps(proof,indent=2)+'\n');print((OUT/'worker.log').read_text());print(json.dumps({'proof_SHA256':sha(OUT/'proof-latest.json'),'script_SHA256':scriptsha,'total_seconds':proof['total_seconds'],'source_context_files':m['files'],'source_context_bytes_RAM':m['context_bytes']}))

if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--worker',action='store_true',help=argparse.SUPPRESS);args=p.parse_args();worker() if args.worker else host()
