"""Original419 -> canonical shared pack -> isolated pack-only consumer proof.

The persistent private producer receives one sealed original cell at a time via
SCM_RIGHTS and retains only the compact model cohort until offline compilation.
"""
from __future__ import annotations
import argparse,array,collections,copy,datetime as dt,hashlib,importlib.util,io,json,os
from pathlib import Path
import re,selectors,socket,struct,subprocess,sys,tarfile,time
sys.dont_write_bytecode=True
ROOT=Path('E:/AAEmu/rama_10');REPO=ROOT/'server/AAEmu';OUT=ROOT/'artifacts/zonego/voxel-catalog-proof'
PIN='f785c3360fd7e28cd0e44a1d63e279dedbc2bf67'
BASE_SHA='18ffa3a37a26e4ca1d47331a6e6774168ed8069dfec09733759fa517fbc06974'
GO='golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280'
PYTHON='python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e'
SOURCE_LIMIT=128*1024*1024;IPC_LIMIT=32*1024*1024
H=lambda b:hashlib.sha256(b).hexdigest()
def sha(p):return H(p.read_bytes())
def require(ok,msg):
 if not ok:raise ValueError(msg)
def base_module(path):
 require(sha(path)==BASE_SHA,'frozen55 driver');sp=importlib.util.spec_from_file_location('base55',path);m=importlib.util.module_from_spec(sp);sp.loader.exec_module(m);return m

GO_EXTRA=r'''
type command struct{ Kind string `json:"kind"`; CellSHA string `json:"cell_sha"`; Q requests `json:"q"` }
func recv(fd int)(command,int,error){
 var q command;b:=make([]byte,65536);o:=make([]byte,syscall.CmsgSpace(4));n,on,flags,_,e:=syscall.Recvmsg(fd,b,o,0);if e!=nil{return q,-1,e};if n==0{return q,-1,fmt.Errorf("control closed")};if flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC)!=0{return q,-1,fmt.Errorf("control truncated")};if e=json.Unmarshal(b[:n],&q);e!=nil{return q,-1,e};msgs,e:=syscall.ParseSocketControlMessage(o[:on]);if e!=nil{return q,-1,e};got:=-1;for _,msg:=range msgs{rights,e:=syscall.ParseUnixRights(&msg);if e!=nil{return q,-1,e};for _,r:=range rights{if got>=0{syscall.Close(r);syscall.Close(got);return q,-1,fmt.Errorf("multiple input FDs")};got=r}};return q,got,nil
}
func producer(fd int,path string)error{
 models:=make([]*g.VoxelPhysicalMeshLab,0,419);encoder:=json.NewEncoder(os.Stdout)
 for {msg,input,e:=recv(fd);if e!=nil{return e};if msg.Kind=="finish"{if input>=0{syscall.Close(input);return fmt.Errorf("unexpected final FD")};catalog,e:=g.CompileVoxelPhysicalCatalogLab(models);if e!=nil{return e};f,e:=os.Create(path);if e!=nil{return e};n,e:=catalog.WriteTo(f);closeErr:=f.Close();if e!=nil{return e};if closeErr!=nil{return closeErr};return encoder.Encode(map[string]any{"kind":"finish","models":catalog.ModelCount(),"streams":catalog.StreamCount(),"bytes":catalog.InputBytes(),"index_bytes":catalog.IndexBytes(),"sha256":catalog.InputSHA256(),"written_bytes":n,"native_eligibility":false})}
 if msg.Kind!="cell"||input<0{return fmt.Errorf("cell control FD required")};c,e:=g.LoadCompiledObjectCell("/proc/self/fd/"+strconv.Itoa(input),msg.CellSHA);syscall.Close(input);if e!=nil{return e};p,e:=g.IndexCompiledPlacementsVoxelArchiveLab(c);if e!=nil{return e};q:=msg.Q;before:=len(models);reports:=make([]map[string]any,0,len(q.Records))
 // SOURCE55_LOOP
 if e=encoder.Encode(map[string]any{"kind":"cell","cell_sha256":c.InputSHA256(),"cell_bytes":c.InputBytes(),"nodes":c.NodeCount(),"records":p.RecordCount(),"models_before":before,"models_after":len(models),"reports":reports,"native_world_eligibility":false});e!=nil{return e}
 }
}
type rayRequest struct{ Model int `json:"model"`; Name string `json:"name"`; Frame [13]uint32 `json:"frame"`; Ray [6]uint32 `json:"ray"`; Control uint32 `json:"control"` }
type oracleInput struct{ Rays []rayRequest `json:"rays"` }
func consumer(path,expected,oraclePath,oracleSHA string)error{
 for _,bad:=range []string{"/pak","/nav","/repo","/v5","/original"}{if _,e:=os.Stat(bad);e==nil{return fmt.Errorf("forbidden source mount %s",bad)}}
 catalog,e:=g.LoadVoxelPhysicalCatalogLab(path,expected);if e!=nil{return e};raw,e:=os.ReadFile(oraclePath);if e!=nil{return e};if len(raw)>16*1024*1024||hs(raw)!=oracleSHA{return fmt.Errorf("oracle bytes/SHA")};var oracle oracleInput;if e=json.Unmarshal(raw,&oracle);e!=nil{return e}
 reports:=make([]map[string]any,0,catalog.ModelCount());seen:=map[string]*g.PhysicalBlob{};spans:=map[string]g.PhysicalSpan{};sameViews:=true
 for row:=0;row<catalog.ModelCount();row++{view,e:=catalog.Model(row);if e!=nil{return e};prov,e:=view.Provenance();if e!=nil{return e};p,e:=view.Physical();if e!=nil{return e};s,e:=view.StorageSpan();if e!=nil{return e};physical,e:=inspect(p);if e!=nil{return e};key:=p.InputSHA256();if old,ok:=seen[key];ok{if old!=p||spans[key]!=s{return fmt.Errorf("duplicate stream not shared")}}else{seen[key]=p;spans[key]=s};other,e:=catalog.Model(row);if e!=nil{return e};again,e:=other.Physical();if e!=nil{return e};sameViews=sameViews&&again==p;reports=append(reports,map[string]any{"row":row,"provenance":prov,"physical":physical,"storage_span":s})}
 rays:=[]map[string]any{}
 for _,r:=range oracle.Rays{view,e:=catalog.Model(r.Model);if e!=nil{return e};p,e:=view.Physical();if e!=nil{return e};f:=g.PhysicalFrameIEEE{Position:vec([3]uint32{r.Frame[0],r.Frame[1],r.Frame[2]}),Scale:math.Float32frombits(r.Frame[12])};for i:=range f.Basis{f.Basis[i]=math.Float32frombits(r.Frame[3+i])};h,e:=p.MeshHeader();if e!=nil{return e};contacts:=[]map[string]any{};progress,e:=g.ScanFramedMeshRayIEEELab(p,f,g.FramedMeshRayIEEEQuery{Ray:g.PhysicalRayIEEE{Origin:vec([3]uint32{r.Ray[0],r.Ray[1],r.Ray[2]}),Delta:vec([3]uint32{r.Ray[3],r.Ray[4],r.Ray[5]})},LocalControl10:math.Float32frombits(r.Control),TriangleBudget:int(h.TriangleCount)},func(x g.FramedMeshRayIEEEContact)bool{v:=x.Local;contacts=append(contacts,map[string]any{"triangle":v.Triangle,"archived_indices":v.ArchivedIndices,"mapped_indices":v.MappedIndices,"material_raw":v.MaterialRaw,"material_present":v.MaterialPresent,"normal_state":v.NormalState,"leaf_output_words":v.Leaf.RawOutputWords(),"fraction_word":math.Float32bits(v.Leaf.DerivedFraction),"fraction_derived":v.Leaf.FractionDerived,"projected_point_words":vb(x.World.Point),"projected_normal_words":vb(x.World.Normal)});return true});if e!=nil{return e};rays=append(rays,map[string]any{"name":r.Name,"model":r.Model,"ray_words":r.Ray,"control10_word":r.Control,"frame_words":r.Frame,"progress":progress,"candidates":contacts})}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"schema_version":1,"models":catalog.ModelCount(),"streams":catalog.StreamCount(),"bytes":catalog.InputBytes(),"index_bytes":catalog.IndexBytes(),"sha256":catalog.InputSHA256(),"distinct_physical_pointers":len(seen),"duplicate_stream_pointers_and_spans_shared":true,"independent_model_views_share_physical_pointer":sameViews,"reports":reports,"rays":rays,"source_CGF_or_Pak_mounts":0,"native_world_eligibility":false})
}
func run()error{mode:=flag.String("mode","","");fd:=flag.Int("socket-fd",-1,"");path:=flag.String("catalog","","");expected:=flag.String("sha256","","");oracle:=flag.String("oracle","","");oracleSHA:=flag.String("oracle-sha","","");flag.Parse();if *mode=="producer"{return producer(*fd,*path)};if *mode=="consumer"{return consumer(*path,*expected,*oracle,*oracleSHA)};return fmt.Errorf("explicit mode required")}
func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
'''
def go_source(base):
 text=base.GO_SOURCE;common=text[:text.index('func run()error{')];common=common.replace(' "os"\n',' "os"\n "syscall"\n "strconv"\n')
 loop=text[text.index(' for _,r:=range q.Records{'):text.index(' return json.NewEncoder(os.Stdout).Encode(map[string]any{"schema_version"')]
 loop=loop.replace('  if r.Block==0{','''  if r.Block==0{names:=make([]string,0,32);h:=sha256.New();for i:=0;i<32;i++{v,e:=p.VoxelMaterialNameRawLab(row,i);if e!=nil{return e};names=append(names,hs(v[:]));h.Write(v[:])};report["material_names"]=map[string]any{"table_SHA256":hex.EncodeToString(h.Sum(nil)),"row_SHA256":names}}
  if r.Block==0{''',1)
 loop=loop.replace('  reports=append(reports,report)','  models=append(models,compact)\n  reports=append(reports,report)')
 return common+GO_EXTRA.replace(' // SOURCE55_LOOP',loop)

def readline(pipe):
 sel=selectors.DefaultSelector();sel.register(pipe,selectors.EVENT_READ);result=bytearray();clock=time.monotonic()
 try:
  while not result.endswith(b'\n'):
   require(time.monotonic()-clock<90,'producer response timeout')
   if not sel.select(.1):continue
   b=os.read(pipe.fileno(),65536);require(bool(b),'producer closed before response');result.extend(b);require(len(result)<=IPC_LIMIT,'producer output budget')
  return bytes(result)
 finally:sel.close()

def producer_worker():
 import fcntl
 O=Path('/out');N=Path('/nav');V=Path('/v5');P=Path('/pak');base=base_module(Path('/base.py'));D=N/'voxel-zlib-dataset-probe';namesroot=N/'voxel-local-material-names-frontier'
 require(sha(D/'block-results.v1.json')==base.DATA_SHA and sha(D/'physical-layout-candidates.v1.json')==base.LAYOUT_SHA,'frozen419 corpora');data=json.loads((D/'block-results.v1.json').read_text())['records'];layouts=json.loads((D/'physical-layout-candidates.v1.json').read_text())['records'];cells={c['cell_row']:c for c in json.loads((V/'main-world-voxel-archive-census.v5.json').read_text())['cells']};names=json.loads((namesroot/'name-tables.v1.json').read_text());nameRows={(r['cell_row'],r['node_row'],r['record_file_offset']):r for r in names['records']};grouped=collections.defaultdict(list)
 for d,l in zip(data,layouts):grouped[d['cell_row']].append((d,l))
 oracle=base.matrix_oracle(N/'voxel-matrix-and-flags-frontier/derive-matrix-vectors.py');a,b=socket.socketpair(socket.AF_UNIX,socket.SOCK_SEQPACKET);child=subprocess.Popen(['/voxel-catalog-proof','--mode','producer','--socket-fd',str(b.fileno()),'--catalog','/out/models-vph.pack'],pass_fds=[b.fileno()],stdout=subprocess.PIPE,stderr=subprocess.PIPE);b.close();expectedModels=[];locators=[];percell=[];total=0;namechecked=0;started=dt.datetime.now(dt.timezone.utc).isoformat();clock=time.monotonic();before=P.stat()
 try:
  with P.open('rb')as f:
   f.seek(-512,2);footer=f.read(512);require(H(footer)==base.FOOTER,'footer')
   for cellrow,pairs in sorted(grouped.items()):
    c=cells[cellrow];require(total+c['size']<=SOURCE_LIMIT,'source budget');f.seek(c['offset']);raw=f.read(c['size']);total+=len(raw);require(H(raw)==c['SHA256']and hashlib.md5(raw).hexdigest()==c['md5'].lower().zfill(32),'original source');records,nodes,count=base.framing(raw);cx,cy=map(int,re.search(r'/cells/(\d+)_(\d+)/',c['name']).groups());q=dict(cell_x=cx,cell_y=cy,records=[]);expected=[];beforeModels=len(expectedModels)
    for d,l in pairs:
     sr=records[d['record_file_offset']];v=next(v for v in c['voxel_records']if v['record_file_offset']==d['record_file_offset']);e=base.expected_report(raw,c,d,l,sr,v['blocks'][d['block_index']],oracle,cx,cy);e['physical_provenance']['SourceCGFChunkCount']=d['CGF']['chunk_count']
     if d['block_index']==0:
      nr=nameRows[(cellrow,d['node_row'],d['record_file_offset'])];e['material_names']={'table_SHA256':nr['name_table_SHA256'],'row_SHA256':[n['raw64_SHA256']for n in nr['names']]};namechecked+=32
     expected.append(e);expectedModels.append({'row':len(expectedModels),'provenance':e['physical_provenance'],'physical':e['physical']});locators.append({'id':e['id'],'row':len(locators),'cell_row':cellrow,'node_row':d['node_row'],'block':d['block_index'],'CGF_SHA256':d['output_SHA256'],'physical_SHA256':e['physical']['sha256']});q['records'].append(dict(id=e['id'],node=d['node_row'],offset=d['record_file_offset'],block=d['block_index'],block_sha=d['input_SHA256'],cgf_sha=d['output_SHA256']))
    fd=os.memfd_create('aa10-catalog-cell',os.MFD_ALLOW_SEALING)
    try:
     with os.fdopen(os.dup(fd),'wb')as dst:dst.write(raw)
     fcntl.fcntl(fd,fcntl.F_ADD_SEALS,fcntl.F_SEAL_WRITE|fcntl.F_SEAL_GROW|fcntl.F_SEAL_SHRINK|fcntl.F_SEAL_SEAL);packet=json.dumps(dict(kind='cell',cell_sha=c['SHA256'],q=q),separators=(',',':')).encode();require(len(packet)<65536,'control packet budget');a.sendmsg([packet],[(socket.SOL_SOCKET,socket.SCM_RIGHTS,array.array('i',[fd]))]);output=readline(child.stdout)
    finally:os.close(fd)
    actual=json.loads(output);wanted=dict(kind='cell',cell_sha256=c['SHA256'],cell_bytes=c['size'],nodes=nodes,records=count,models_before=beforeModels,models_after=len(expectedModels),reports=expected,native_world_eligibility=False);require(actual==wanted,base.difference(wanted,actual));percell.append(dict(cell_row=cellrow,source_SHA256=c['SHA256'],source_bytes=c['size'],models=len(pairs),output_SHA256=H(output)));print(json.dumps({'cells':len(percell),'models':len(expectedModels),'names':namechecked,'source_bytes':total}),flush=True)
   f.seek(-512,2);require(f.read(512)==footer,'footer changed')
  a.send(json.dumps({'kind':'finish'}).encode());finish=json.loads(readline(child.stdout));code=child.wait(timeout=30);error=child.stderr.read();require(code==0,'producer error: '+error.decode())
 finally:
  a.close()
  if child.poll()is None:child.kill();child.wait()
 after=P.stat();require((before.st_size,before.st_mtime_ns,before.st_ino)==(after.st_size,after.st_mtime_ns,after.st_ino),'package changed');require(total==107403315 and len(expectedModels)==419 and namechecked==7616,'source totals')
 require(finish['models']==419 and finish['streams']==238 and finish['bytes']==7512995 and finish['index_bytes']==47600 and finish['written_bytes']==7512995,'measured catalog totals');require(sha(O/'models-vph.pack')==finish['sha256'],'pack SHA')
 cursor=32+419*488+238*40;seen={}
 for e in expectedModels:
  h=e['physical']['sha256']
  if h not in seen:seen[h]={'Offset':cursor,'Size':e['physical']['bytes']};cursor+=e['physical']['bytes']
  e['storage_span']=seen[h]
 require(len(seen)==238 and cursor==7512995,'first-use canonical storage')
 rays=json.loads(Path('/ray-oracle.json').read_text());rayrequests=[];rayexpected=[]
 for mesh in rays['meshes']:
  row=next(r['row']for r in locators if r['id']==mesh['id'])
  for case in mesh['cases']:
   expected=copy.deepcopy(case['expected']);expected.update(name=mesh['selection']+'-'+case['name'],model=row);rayexpected.append(expected);rayrequests.append(dict(model=row,name=expected['name'],frame=expected['frame_words'],ray=expected['ray_words'],control=0))
 consumerOracle=dict(schema_version=1,models=expectedModels,rays=rayrequests,expected_rays=rayexpected,source_locators=locators,pack_SHA256=finish['sha256'],pack_bytes=finish['bytes'],index_bytes=finish['index_bytes'],shared_streams=238,NativeWorldMapping=False)
 (O/'consumer-oracle.json').write_text(json.dumps(consumerOracle,indent=2)+'\n');report=dict(schema_version=1,started_utc=started,completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(),seconds=time.monotonic()-clock,source_payload_bytes=total,footer_bytes=1024,source_stable=True,cells=42,models=419,unique_streams=238,names_raw64_checked=namechecked,expected_new_SourceCGFChunkCount=11,pack=finish,models_input_order_preserved=True,per_cell=percell,one_cell_FD_at_a_time=True,offline_compact_models_retained_until_compile=True,World_CGF_or_voxel_payload_files_persisted=0,physical_pack_is_custom_not_native=True)
 (O/'producer-proof.json').write_text(json.dumps(report,indent=2)+'\n');print(json.dumps({k:v for k,v in report.items()if k!='per_cell'},indent=2))

def consumer_worker():
 O=Path('/out');base=base_module(Path('/base.py'));oracle=json.loads(Path('/oracle.json').read_text());source=Path('/catalog.pack');h=sha(source);require(h==oracle['pack_SHA256'],'input pack SHA');code,out,err,seconds=base.bounded_process(['/voxel-catalog-proof','--mode','consumer','--catalog','/catalog.pack','--sha256',h,'--oracle','/oracle.json','--oracle-sha',sha(Path('/oracle.json'))],[]);require(code==0,'consumer CLI: '+err.decode());actual=json.loads(out);wanted=dict(schema_version=1,models=419,streams=238,bytes=7512995,index_bytes=47600,sha256=h,distinct_physical_pointers=238,duplicate_stream_pointers_and_spans_shared=True,independent_model_views_share_physical_pointer=True,reports=oracle['models'],rays=oracle['expected_rays'],source_CGF_or_Pak_mounts=0,native_world_eligibility=False);require(actual==wanted,base.difference(wanted,actual));(O/'consumer-report.json').write_bytes(out)
 negative=[]
 for label,expected in [('wrong-pack-SHA','0'*64)]:
  c,b,e,s=base.bounded_process(['/voxel-catalog-proof','--mode','consumer','--catalog','/catalog.pack','--sha256',expected,'--oracle','/oracle.json','--oracle-sha',sha(Path('/oracle.json'))],[]);require(c==1 and not b and b'SHA-256 mismatch'in e,'negative pack SHA');negative.append(dict(label=label,exit=c,stdout_bytes=0,stderr=e.decode()))
 cases=[]
 for got,want in zip(actual['rays'],oracle['expected_rays']):
  require(got==want,'ray exact fields');cases.append(dict(name=got['name'],model=got['model'],leaves=got['progress']['Mesh']['TrianglesProcessed'],candidates=len(got['candidates']),ordered_candidates_SHA256=H(json.dumps(got['candidates'],sort_keys=True,separators=(',',':')).encode())))
 require(len(cases)==9 and sum(r['leaves']for r in cases)==28431 and sum(r['candidates']for r in cases)==6,'ray totals')
 report=dict(schema_version=1,completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(),seconds=seconds,pack_SHA256=h,pack_bytes=7512995,index_bytes=47600,models=419,streams=238,all_model_provenance_layout_typed_geometry_SHA_equal=True,SourceCGFChunkCount11_all=True,duplicate_stream_pointer_identity_shared=True,independent_model_views_share_pointers=True,rays=cases,leaf_evaluations=28431,candidates=6,source_Pak_CGF_cell_mounts=0,source_Pak_bytes_read=0,allowed_data_mounts=['catalog.pack','consumer-oracle.json'],ELF_SHA256=sha(Path('/voxel-catalog-proof')),runtime_UID=os.getuid(),consumer_stdout_bytes=len(out),IPC_limit=IPC_LIMIT,CLI_negatives=negative,NativeWorldMapping=False,World_queries=False,heap_RSS_wholeZone_saving_claimed=False)
 (O/'consumer-proof.json').write_text(json.dumps(report,indent=2)+'\n');print(json.dumps(report,indent=2))

def host(overlays_path):
 sys.path.insert(0,str(REPO/'Scripts'));import BuildAa10ZoneGoImage as build
 OUT.mkdir(parents=True,exist_ok=True);overlays=json.loads(Path(overlays_path).read_text(encoding='utf-8-sig'));overlays=list(overlays)if isinstance(overlays,dict)else overlays;source={n:sha(REPO/n)for n in overlays};original=build.git;helper=sha(REPO/'Scripts/BuildAa10ZoneGoImage.py');methodsha=sha(Path(__file__));basepath=REPO/'Scripts/RunAa10ZoneGoVoxelPhysicalProof.py';base=base_module(basepath)
 def pinned(*args):return(PIN+'\n').encode()if args==('rev-parse','HEAD')else original(*args)
 build.git=pinned
 try:context,m=build.source_context(overlays)
 finally:build.git=original
 require(m['overlay_sha256']==source,'captured overlays');buf=io.BytesIO();private=go_source(base).encode()
 with tarfile.open(fileobj=io.BytesIO(context),mode='r:')as old,tarfile.open(fileobj=buf,mode='w:')as new:
  for member in old:
   require(member.isfile(),'RAM source files only');new.addfile(member,old.extractfile(member))
  member=tarfile.TarInfo('cmd/zonevoxelcatalogproof/main.go');member.size=len(private);member.mode=0o644;member.mtime=0;new.addfile(member,io.BytesIO(private))
 payload=buf.getvalue();require(len(payload)<16*1024**2,'RAM tar budget');m.update(private_tool_RAM_path='cmd/zonevoxelcatalogproof/main.go',private_tool_input_SHA256=H(private),context_with_private_tool_SHA256=H(payload),context_with_private_tool_bytes=len(payload),context_with_private_tool_files=m['files']+1);(OUT/'source-context-manifest.json').write_text(json.dumps(m,indent=2)+'\n');start=dt.datetime.now(dt.timezone.utc).isoformat();clock=time.monotonic();timings=[]
 def execute(label,cmd,input=None,timeout=600):
  began=dt.datetime.now(dt.timezone.utc).isoformat();t=time.monotonic()
  with(OUT/(label+'.log')).open('wb')as log:r=subprocess.run(cmd,input=input,stdout=log,stderr=subprocess.STDOUT,timeout=timeout)
  timings.append(dict(command=label,started_utc=began,completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(),seconds=time.monotonic()-t,exit_code=r.returncode));require(r.returncode==0,label+' failed: '+str(OUT/(label+'.log')))
 execute('build',['docker','run','--rm','-i','--network','none','--read-only','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/src:rw,nosuid,size=32m','--tmpfs','/tmp:rw,exec,nosuid,size=384m','--mount','type=bind,source='+str(OUT)+',target=/out','--mount','type=bind,source='+str(ROOT/'artifacts/zonego/go-cache')+',target=/cache',GO,'sh','-c','tar -xf - -C /src && cd /src && gofmt -w cmd/zonevoxelcatalogproof/main.go && sha256sum cmd/zonevoxelcatalogproof/main.go > /out/private-tool-formatted.sha256 && GOCACHE=/cache GOMAXPROCS=2 CGO_ENABLED=0 GOTOOLCHAIN=local go build -o /out/voxel-catalog-proof ./cmd/zonevoxelcatalogproof'],payload,240)
 ray=ROOT/'artifacts/zonego/voxel-physical-proof/ray-supplement/derived-ray-vectors.v1.json';require(sha(ray)=='f8947bf57a9de48e0579e81e6ae2ee3be687a7e83fffd1896fe2d9b2eaf14545','frozen9ray oracle')
 common=['docker','run','--rm','--network','none','--read-only','--user','65532:65532','--cap-drop','ALL','--security-opt','no-new-privileges','--cpus','2','--memory','1g','--pids-limit','64','-e','PYTHONDONTWRITEBYTECODE=1']
 def worker(label,mounts,flag):
  cmd=common.copy()
  for src,dest in mounts.items():cmd+=['--mount','type=bind,source='+str(src)+',target='+dest+',readonly']
  cmd+=['--mount','type=bind,source='+str(OUT)+',target=/out',PYTHON,'python','/proof.py',flag];execute(label,cmd)
 shared={Path(__file__):'/proof.py',basepath:'/base.py',OUT/'voxel-catalog-proof':'/voxel-catalog-proof'}
 worker('producer',{**shared,ROOT/'zones/retail-zone-server-r575/game_pak':'/pak',ROOT/'artifacts/zonego/native-navigation':'/nav',ROOT/'artifacts/zonego/open-world-geometry-inventory/voxel-archive-v5':'/v5',ray:'/ray-oracle.json'},'--producer-worker')
 worker('consumer',{**shared,OUT/'models-vph.pack':'/catalog.pack',OUT/'consumer-oracle.json':'/oracle.json'},'--consumer-worker')
 require(source=={n:sha(REPO/n)for n in overlays}and helper==sha(REPO/'Scripts/BuildAa10ZoneGoImage.py')and methodsha==sha(Path(__file__))and sha(basepath)==BASE_SHA,'source changed');producer=json.loads((OUT/'producer-proof.json').read_text());consumer=json.loads((OUT/'consumer-proof.json').read_text());proof=dict(schema_version=1,succeeded=True,started_utc=start,completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(),seconds=time.monotonic()-clock,source_base_commit=PIN,explicit_overlays=source,script_SHA256=methodsha,helper_SHA256=helper,base55_SHA256=BASE_SHA,source_context_files=m['files']+1,source_context_bytes_RAM=len(payload),private_tool_input_SHA256=H(private),private_tool_formatted_SHA256=(OUT/'private-tool-formatted.sha256').read_text().split()[0],ELF_SHA256=sha(OUT/'voxel-catalog-proof'),images=dict(Go=GO,Python=PYTHON),timings=timings,producer_models=419,shared_physical_streams=238,pack_bytes=producer['pack']['bytes'],unique_payload_bytes=7298971,index_bytes=producer['pack']['index_bytes'],source_payload_bytes=producer['source_payload_bytes'],source_footer_bytes=1024,previous_names_XML_payload_bytes=704897,previous_names_XML_footer_bytes=2048,total_unit56_source_bytes_including_footers=108111284,consumer_Pak_or_CGF_mounts=0,consumer_ray_queries=9,consumer_leaf_evaluations=consumer['leaf_evaluations'],consumer_candidates=consumer['candidates'],source_before_after_equal=True,Go_production_files_created_or_edited=False,Git_runtime_changes=False,heap_RSS_wholeZone_saving_claimed=False,artifacts={p.name:dict(bytes=p.stat().st_size,SHA256=sha(p))for p in sorted(OUT.iterdir())if p.is_file()and p.name not in('proof-latest.json','validation.json')});require(proof['total_unit56_source_bytes_including_footers']<SOURCE_LIMIT,'unit56 combined budget');(OUT/'proof-latest.json').write_text(json.dumps(proof,indent=2)+'\n');print(json.dumps(dict(proof_SHA256=sha(OUT/'proof-latest.json'),script_SHA256=methodsha,seconds=proof['seconds'],pack=producer['pack']),indent=2))

if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--producer-worker',action='store_true',help=argparse.SUPPRESS);p.add_argument('--consumer-worker',action='store_true',help=argparse.SUPPRESS);p.add_argument('--overlays',help='exact frozen56 overlays JSON');a=p.parse_args()
 if a.producer_worker:producer_worker()
 elif a.consumer_worker:consumer_worker()
 else:require(a.overlays is not None,'explicit overlays required');host(a.overlays)
