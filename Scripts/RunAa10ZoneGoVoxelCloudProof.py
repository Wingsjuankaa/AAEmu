"""Bounded Pak -> independent Python -> Go archive-grammar proof (no geometry).

Two original cells and all 1,225 primary main cells remain in sealed memfd/RAM.
Only the two selected projections and per-cell summaries are persisted.
"""
from __future__ import annotations
import argparse, collections, copy, datetime as dt, hashlib, importlib.util, json, os
from pathlib import Path
import selectors, struct, subprocess, sys, time
sys.dont_write_bytecode=True
ROOT=Path('E:/AAEmu/rama_10');REPO=ROOT/'server/AAEmu';OUT=ROOT/'artifacts/zonego/voxel-cloud-reference-proof'
PIN='cb02b9b4d9119be9b1819b92536ba080da6e6f15'
GO='golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280'
PYTHON='python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e'
FOOTER='60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17'
BASE_SHA='f8171c1d895cce3e0740c8596336e6aa145509bd8bcebe45d144bd5a76efa3ad'
WATER_SHA='05f043b827fe2ac5490c711abbe4b6e3f917ac297e36a7f3e0cf433dcb732574'
V5_SHA='32e1a6f78199aeaf9ac70d804250bacfaa4a248ee38dc0d1d0d418071d2958e6'
NATIVE_SHA='5e3c9fdc4ea06524f967d587d7ff9fb68b1e016789c3a96b2139abdc7f544ade'
OVERLAYS=['AAEmu.ZoneGo/internal/geometry/compiledplacements.go','AAEmu.ZoneGo/internal/geometry/compiledbody.go','AAEmu.ZoneGo/internal/geometry/compiledvoxelcloud.go','AAEmu.ZoneGo/cmd/zoneplacements/main.go']
IPC_MAX=32*1024*1024;SOURCE_MAX=512*1024*1024
SAMPLES=['016_019','025_005']
def digest(b):return hashlib.sha256(b).hexdigest()
def sha(p):return digest(p.read_bytes())
def require(ok,msg):
 if not ok:raise ValueError(msg)

def voxel_extent(data,start,end):
 require(end-start>=198779,'voxel fixed header truncated')
 require(struct.unpack_from('<i',data,start+4+0x27)[0]==5,'voxel version unsupported')
 at=start+198779
 if data[start+4+0x43]&0x20:
  require(end-at>=4,'voxel count truncated');count=struct.unpack_from('<i',data,at)[0];at+=4
  require(count<=0 or count<=(end-at)//4,'voxel count cannot fit length words')
  for _ in range(max(count,0)):
   require(end-at>=4,'voxel length truncated');n=struct.unpack_from('<i',data,at)[0];at+=4
   require(0<=n<=end-at,'voxel negative or truncated block');at+=n
 return at-start

def voxel_fields(body):
 flag=body[0x43];count=None;at=198775;blocks=[]
 if flag&0x20:
  count=struct.unpack_from('<i',body,at)[0];at+=4
  for i in range(max(count,0)):
   word=at;n=struct.unpack_from('<i',body,at)[0];at+=4
   blocks.append({'index':i,'length_word_body_offset':word,'body_offset':at,'bytes':n,'sha256':digest(memoryview(body)[at:at+n])});at+=n
 require(at==len(body),'voxel extent/field disagreement')
 return dict(fixed_header_bytes=198775,fixed_header_sha256=digest(memoryview(body)[:198775]),fixed_header_prefix128_hex=body[:128].hex(),bounds_bits=list(struct.unpack_from('<6I',body)),version_raw_i32=struct.unpack_from('<i',body,0x27)[0],flags_raw_u8=flag,has_block_count=bool(flag&0x20),block_count_raw_i32=count,block_count_effective=len(blocks),blocks=blocks)

def independent_projector(base,water):
 require(sha(base)==BASE_SHA and sha(water)==WATER_SHA,'frozen independent Python sources')
 src=water.read_text();src=src[src.index('def independent_projector(base):'):src.index('def worker():')]
 def extend(fn):
  needle="width = {1: 132, 2: 68, 9: 115}.get(kind)"
  fn=fn.replace(needle,needle+"\n            if kind == 6: width=voxel_extent(data,cursor,end)\n            elif kind == 14: width=83")
  needle="            elif kind == 11:\n                a,b ="
  inject="""            elif kind == 6:
                common.update(voxel_fields(body))
            elif kind == 14:
                mat=struct.unpack_from('<i',body,0x4b)[0]
                require(mat<tables[1]['row_count'],'cloud material range')
                common.update(fixed_header_hex=body.hex(),bounds_bits=list(struct.unpack_from('<6I',body)),position_raw_bits=list(struct.unpack_from('<3I',body,0x27)),field33_words=list(struct.unpack_from('<6I',body,0x33)),material_index_i32=mat)
            elif kind == 11:
                a,b ="""
  require(fn.count(needle)==1,'water row anchor');fn=fn.replace(needle,inject)
  fn=fn.replace('compiled-placement-records-types-1-2-9-11-13-reference-lab-v1','compiled-placement-records-types-1-2-6-9-11-13-14-voxel-skip-v5-lab-v1')
  fn=fn.replace('"vegetation_count": counts[2],','"vegetation_count": counts[2], "voxel_count":counts[6], "distance_cloud_count":counts[14], "voxel_active_loader_equivalence_proven":False, "voxel_geometry_queries_enabled":False,')
  return fn
 src=src.replace(" namespace={'struct':struct", " fn=extend(fn)\n namespace={'voxel_extent':voxel_extent,'voxel_fields':voxel_fields,'struct':struct")
 scope=globals().copy();scope['extend']=extend;exec(compile(src,str(water)+'#voxel-cloud-extension','exec'),scope)
 return scope['independent_projector'](base)

def bounded_process(args,fd):
 p=subprocess.Popen(args,pass_fds=[fd],stdout=subprocess.PIPE,stderr=subprocess.PIPE)
 sel=selectors.DefaultSelector();sel.register(p.stdout,selectors.EVENT_READ,0);sel.register(p.stderr,selectors.EVENT_READ,1)
 buffers=[bytearray(),bytearray()];began=time.monotonic()
 try:
  while sel.get_map():
   require(time.monotonic()-began<45,'CLI timeout45s')
   for key,_ in sel.select(.1):
    chunk=os.read(key.fileobj.fileno(),65536)
    if not chunk:sel.unregister(key.fileobj);continue
    b=buffers[key.data];b.extend(chunk)
    require(len(b)<=(IPC_MAX if key.data==0 else 65536),'CLI bounded IPC exceeded')
  return p.wait(timeout=2),bytes(buffers[0]),bytes(buffers[1]),time.monotonic()-began
 finally:
  sel.close()
  if p.poll() is None:p.kill();p.wait()

def worker():
 import fcntl
 O=Path('/out');require(sha(Path('/native/validation.json'))==NATIVE_SHA,'native54 manifest')
 require(sha(Path('/v5/main-world-voxel-archive-census.v5.json'))==V5_SHA,'frozen V5 census')
 c=json.loads(Path('/v5/main-world-voxel-archive-census.v5.json').read_text());project=independent_projector(Path('/baseline.py'),Path('/water.py'))
 timings=[];negatives=[];selected=[];cells=[];gaps=[];readbytes=0;maximum_stdout=0
 def cli(data,label,profile='voxel',expected_sha=None,reason=None):
  nonlocal maximum_stdout
  fd=os.memfd_create('aa10-archive',os.MFD_ALLOW_SEALING)
  try:
   with os.fdopen(os.dup(fd),'wb') as f:f.write(data)
   fcntl.fcntl(fd,fcntl.F_ADD_SEALS,fcntl.F_SEAL_WRITE|fcntl.F_SEAL_GROW|fcntl.F_SEAL_SHRINK|fcntl.F_SEAL_SEAL)
   args=['/zoneplacements','--cell','/proc/self/fd/'+str(fd),'--sha256',expected_sha or digest(data)]
   flag={'voxel':'--allow-voxel-archive','vegetation':'--allow-vegetation-references','water-road':'--allow-water-road-references'}.get(profile)
   if flag:args.append(flag)
   start=dt.datetime.now(dt.timezone.utc).isoformat();code,out,err,seconds=bounded_process(args,fd);maximum_stdout=max(maximum_stdout,len(out));timings.append({'name':label,'started_utc':start,'seconds':seconds,'exit':code,'stdout_bytes':len(out)})
   if reason:
    require(code==1 and not out and reason in err.decode(),label+' rejection: '+err.decode());negatives.append({'name':label,'exit':code,'stdout_bytes':0,'stderr':err.decode()});return None
   require(code==0,label+' CLI error: '+err.decode());return out
  finally:os.close(fd)
 def compare(expected,out,label):
  require(expected==json.loads(out),label+' complete projection differs')
 def read(f,entry):
  nonlocal readbytes
  require(readbytes+entry['size']<=SOURCE_MAX,'source read budget');f.seek(entry['offset']);data=f.read(entry['size']);readbytes+=len(data)
  require(len(data)==entry['size'] and digest(data)==entry['SHA256'] and hashlib.md5(data).hexdigest()==entry['md5'].lower().zfill(32),'source SHA/MD5 '+entry['name']);return data
 def compare_v5(entry,expected,spans):
  require(expected['node_count']==entry['node_count'] and expected['record_count']==entry['known_records'],'V5 total node/record')
  for field,key in [('brush_count','known_brushes'),('decal_count','known_decals'),('vegetation_count','known_vegetation_references'),('water_volume_count','known_water_volume_references'),('road_count','known_road_references'),('voxel_count','known_voxel_skip_archive_references'),('distance_cloud_count','known_distance_cloud_references')]:require(expected[field]==entry[key],'V5 count '+field)
  byoffset={r['offset']:r for r in expected['records']};spanby={s['file_offset']:s for s in spans}
  for v in entry['voxel_records']:
   r=byoffset[v['record_file_offset']];require(r['fixed_header_sha256']==v['fixed_body_SHA256'] and spanby[r['offset']]['full_record_SHA256']==v['record_SHA256'] and r['bytes']==v['record_bytes'],'V5 voxel headers/raw/span')
   require(len(r['blocks'])==len(v['blocks']),'V5 blocks count')
   for a,b in zip(r['blocks'],v['blocks']):require(a['index']==b['index'] and a['body_offset']==b['data_body_offset'] and a['length_word_body_offset']+r['offset']+4==b['length_word_file_offset'] and a['body_offset']+r['offset']+4==b['data_file_offset'] and a['bytes']==b['bytes'] and a['sha256']==b['SHA256'],'V5 block extent/hash')
  for d in entry['cloud_records']:
   r=byoffset[d['record_file_offset']];require(r['fixed_header_hex']==d['body79_hex'] and r['raw_sha256']==d['body79_SHA256'] and spanby[r['offset']]['full_record_SHA256']==d['record_SHA256'],'V5 cloud raw79')
 before=Path('/pak').stat();require(before.st_size==68963258880,'Pak size')
 with Path('/pak').open('rb') as f:
  f.seek(-512,2);footer=f.read(512);require(digest(footer)==FOOTER,'footer')
  for name in SAMPLES:
   entry=next(e for e in c['cells'] if '/'+name+'/' in e['name']);data=read(f,entry);expected,spans=project(data);compare_v5(entry,expected,spans)
   a=cli(data,name+'-process1');b=cli(data,name+'-process2');require(a==b,'fresh process determinism');compare(expected,a,name)
   (O/(name+'-projection.json')).write_bytes(a);(O/(name+'-expected.json')).write_text(json.dumps(expected,indent=2)+'\n');(O/(name+'-spans.json')).write_text(json.dumps(spans,indent=2)+'\n')
   for profile in ['strict','vegetation','water-road']:cli(data,name+'-'+profile,profile,reason='unsupported type' if profile!='strict' or name=='025_005' else 'requires explicit vegetation')
   cli(data,name+'-SHA',expected_sha='0'*64,reason='SHA-256 mismatch')
   r=next(s for s in spans if s['kind'] in [6,14]);start=r['file_offset'];body=start+4
   changes=[('unknown',start,0xffffffff)]
   if r['kind']==6:changes += [('version',body+0x27,4),('count',body+198775,0x7fffffff),('negativeLength',body+198779,0xffffffff)]
   else:changes += [('materialRange',body+0x4b,0x7fffffff)]
   for label,at,value in changes:
    raw=bytearray(data);struct.pack_into('<I',raw,at,value);reason='unsupported type' if label=='unknown' else 'cloud material reference' if label=='materialRange' else 'invalid voxel/cloud archive';cli(raw,name+'-'+label,reason=reason)
   if r['kind']==6:
    # Modify an opaque dense byte and opaque block byte: both MUST be accepted
    # with changed body/header/block hashes, not ignored by comparison.
    v=next(x for x in expected['records'] if x['kind']==6);raw=bytearray(data);raw[body+1000]^=0x55;raw[body+v['blocks'][0]['body_offset']]^=0x80;e,_=project(raw);compare(e,cli(raw,'opaque-header-and-block-bit-change'),'syntheticopaque')
   mutations=[]
   for key,val in [('offset',0xffffffff),('raw_sha256','0'*64),('bounds_bits',[]),('fixed_header_sha256' if r['kind']==6 else 'fixed_header_hex','00')]:
    m=copy.deepcopy(expected);row=next(x for x in m['records'] if x['offset']==start);row[key]=val
    require(m!=expected,'negative comparator accidentally identical');mutations.append(key)
   selected.append({'cell':name,'source_SHA256':entry['SHA256'],'source_MD5':entry['actual_MD5'],'source_offset':entry['offset'],'source_bytes':len(data),'nodes':expected['node_count'],'records':expected['record_count'],'voxels':expected['voxel_count'],'clouds':expected['distance_cloud_count'],'projection_SHA256':digest(a),'full_projection_equal':True,'comparator_mutations_distinguished':mutations})
  counts=collections.Counter();began=dt.datetime.now(dt.timezone.utc).isoformat();clock=time.monotonic()
  for i,entry in enumerate(c['cells']):
   data=read(f,entry);row={'cell_row':entry['cell_row'],'name':entry['name'],'input_SHA256':entry['SHA256'],'input_bytes':len(data)}
   try:
    expected,spans=project(data);compare_v5(entry,expected,spans);a=cli(data,'main-'+str(i));compare(expected,a,entry['name'])
    row.update(succeeded=True,output_SHA256=digest(a),output_bytes=len(a),nodes=expected['node_count'],records=expected['record_count'],counts={str(k):sum(r['kind']==k for r in expected['records']) for k in [1,2,6,9,11,13,14]})
    counts.update(row['counts'])
   except ValueError as e:
    row.update(succeeded=False,gap=str(e));gaps.append(row.copy())
   cells.append(row)
   if (i+1)%200==0:print(json.dumps({'cells':i+1,'gaps':len(gaps),'payload_bytes':readbytes}),flush=True)
  allseconds=time.monotonic()-clock;ended=dt.datetime.now(dt.timezone.utc).isoformat();f.seek(-512,2);require(f.read(512)==footer,'footer changed')
 after=Path('/pak').stat();require((before.st_size,before.st_mtime_ns,before.st_ino)==(after.st_size,after.st_mtime_ns,after.st_ino),'Pak changed')
 require(readbytes==416770892,'source budget exact');require(len(cells)==1225,'main selection')
 report={'schema_version':1,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'script_SHA256':sha(Path(__file__)),'binary_SHA256':sha(Path('/zoneplacements')),'source_V5_SHA256':V5_SHA,'native_manifest_SHA256':NATIVE_SHA,'runtime_uid':os.getuid(),'source_package_stable':True,'footer_SHA256':FOOTER,'source_payload_bytes_read':readbytes,'source_budget_bytes':SOURCE_MAX,'footer_bytes_read':1024,'IPC_max_bytes':IPC_MAX,'largest_output_bytes':maximum_stdout,'selected_cells':selected,'CLI_negatives':negatives,'all_main':{'started_utc':began,'completed_utc':ended,'seconds':allseconds,'cells':len(cells),'passed':len(cells)-len(gaps),'gaps':gaps,'counts':dict(counts),'per_cell_summary':'main-cell-summaries.json'},'input_only_sealed_memfd':True,'World_CGF_payload_files_persisted':0,'all_main_projections_persisted':False,'native_active_cursor_or_load_equivalence_claimed':False,'World_geometry_queries_enabled':False,'timings':timings}
 (O/'main-cell-summaries.json').write_text(json.dumps(cells,indent=2)+'\n');(O/'worker-proof.json').write_text(json.dumps(report,indent=2)+'\n')
 print(json.dumps({'status':'PASS' if not gaps else 'GAPS','main_passed':len(cells)-len(gaps),'gaps':len(gaps),'counts':dict(counts),'source_read_bytes':readbytes,'max_stdout_bytes':maximum_stdout}),flush=True)

def host():
 sys.path.insert(0,str(REPO/'Scripts'));import BuildAa10ZoneGoImage as build
 OUT.mkdir(parents=True,exist_ok=True);script=REPO/'Scripts/RunAa10ZoneGoVoxelCloudProof.py';baseline=REPO/'Scripts/RunAa10ZoneGoVegetationProof.py';water=REPO/'Scripts/RunAa10ZoneGoWaterRoadProof.py'
 require(sha(baseline)==BASE_SHA and sha(water)==WATER_SHA,'frozen projectors')
 source={n:sha(REPO/n) for n in OVERLAYS};scriptsha=sha(script);helper=sha(REPO/'Scripts/BuildAa10ZoneGoImage.py');original=build.git
 def pinned(*args):return (PIN+'\n').encode() if args==('rev-parse','HEAD') else original(*args)
 build.git=pinned
 try:payload,m=build.source_context(OVERLAYS)
 finally:build.git=original
 require(m['overlay_sha256']==source,'source captured exactly');(OUT/'source-context-manifest.json').write_text(json.dumps(m,indent=2)+'\n');start=dt.datetime.now(dt.timezone.utc).isoformat();clock=time.monotonic()
 cmd=['docker','run','--rm','-i','--network','none','--read-only','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/tmp:rw,exec,nosuid,size=384m','--tmpfs','/src:rw,nosuid,size=32m','--mount','type=bind,source='+str(OUT)+',target=/out','--mount','type=bind,source='+str(ROOT/'artifacts/zonego/go-cache')+',target=/cache',GO,'sh','-c','tar -xf - -C /src && cd /src && GOCACHE=/cache GOMAXPROCS=2 CGO_ENABLED=0 GOTOOLCHAIN=local go build -o /out/zoneplacements ./cmd/zoneplacements']
 with (OUT/'build.log').open('wb') as log:r=subprocess.run(cmd,input=payload,stdout=log,stderr=subprocess.STDOUT,timeout=240)
 require(r.returncode==0,'build failed; see build.log');buildseconds=time.monotonic()-clock
 mounts={ROOT/'zones/retail-zone-server-r575/game_pak':'/pak',script:'/proof.py',baseline:'/baseline.py',water:'/water.py',OUT/'zoneplacements':'/zoneplacements',ROOT/'artifacts/zonego/native-navigation/compiled-placement-type6-14-frontier':'/native',ROOT/'artifacts/zonego/open-world-geometry-inventory/voxel-archive-v5':'/v5'}
 cmd=['docker','run','--rm','--network','none','--read-only','--user','65532:65532','--cap-drop','ALL','--security-opt','no-new-privileges','--cpus','2','--memory','1g','--pids-limit','64','-e','PYTHONDONTWRITEBYTECODE=1']
 for src,dest in mounts.items():cmd+=['--mount','type=bind,source='+str(src)+',target='+dest+',readonly']
 cmd+=['--mount','type=bind,source='+str(OUT)+',target=/out',PYTHON,'python','/proof.py','--worker']
 with (OUT/'worker.log').open('wb') as log:r=subprocess.run(cmd,stdout=log,stderr=subprocess.STDOUT,timeout=600)
 require(r.returncode==0,'worker failed; see worker.log');require(source=={n:sha(REPO/n) for n in OVERLAYS} and sha(script)==scriptsha,'source changed')
 worker=json.loads((OUT/'worker-proof.json').read_text());proof={'schema_version':1,'started_utc':start,'completed_utc':dt.datetime.now(dt.timezone.utc).isoformat(),'succeeded':not worker['all_main']['gaps'],'script_SHA256':scriptsha,'helper_SHA256':helper,'base_Python_SHA256':BASE_SHA,'water_Python_SHA256':WATER_SHA,'source_context_commit':PIN,'explicit_overlays':source,'source_context_files':m['files'],'source_context_bytes_RAM':m['context_bytes'],'build_seconds':buildseconds,'total_seconds':time.monotonic()-clock,'images':{'Go':GO,'Python':PYTHON},'source_bytes':worker['source_payload_bytes_read'],'all_main':worker['all_main'],'selected_cells':worker['selected_cells'],'sources_before_after_equal':True,'Go_Git_runtime_changes':False,'artifacts':{p.name:{'bytes':p.stat().st_size,'SHA256':sha(p)} for p in sorted(OUT.iterdir()) if p.is_file() and p.name!='proof-latest.json'}}
 (OUT/'proof-latest.json').write_text(json.dumps(proof,indent=2)+'\n');print((OUT/'worker.log').read_text());print(json.dumps({'proof_SHA256':sha(OUT/'proof-latest.json'),'script_SHA256':scriptsha,'succeeded':proof['succeeded'],'seconds':proof['total_seconds']}))

if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--worker',action='store_true',help=argparse.SUPPRESS);a=p.parse_args();worker() if a.worker else host()
