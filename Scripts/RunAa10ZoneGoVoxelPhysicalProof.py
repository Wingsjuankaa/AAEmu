"""Original-cell Python -> Go voxel CGF/compact-physics laboratory proof.

The private Go CLI exists only in the RAM tar context; no production Go file is
created. Source cells enter sealed memfd, decoded CGFs/physical bytes stay RAM.
"""
from __future__ import annotations
import argparse,collections,copy,datetime as dt,hashlib,io,json,os
from pathlib import Path
import re,selectors,struct,subprocess,sys,tarfile,time,zlib
sys.dont_write_bytecode=True
ROOT=Path('E:/AAEmu/rama_10');REPO=ROOT/'server/AAEmu';OUT=ROOT/'artifacts/zonego/voxel-physical-proof'
PIN='16fa0ab7c7d176bd831351810f05b76fd718d975'
GO='golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280'
PYTHON='python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e'
FOOTER='60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17'
SOURCE_LIMIT=128*1024*1024;IPC_LIMIT=32*1024*1024
DATA_SHA='9fb626acd7a315f7a8254bdfc7cea328cccce3cdf96a355ff62ccdbd45a1d432'
LAYOUT_SHA='66a3024a8b21a7492d8da34da319acdc209603a5fa20019a3992997fb4accf08'
V5_SHA='32e1a6f78199aeaf9ac70d804250bacfaa4a248ee38dc0d1d0d418071d2958e6'
MATRIX_METHOD_SHA='f76f84ab9056c2a1a3f8de2416a14d5cc76c9a2026d8c069464468404d06852e'
GO_SOURCE=r'''package main
import (
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "flag"
 "fmt"
 "hash"
 "math"
 "os"
 g "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)
type request struct { ID string `json:"id"`; Node uint32 `json:"node"`; Offset uint32 `json:"offset"`; Block int `json:"block"`; BlockSHA string `json:"block_sha"`; CGFSHA string `json:"cgf_sha"`; Rays [][6]uint32 `json:"rays,omitempty"` }
type requests struct { CellX int32 `json:"cell_x"`; CellY int32 `json:"cell_y"`; Records []request `json:"records"` }
func hs(b []byte)string{h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}
func word(h hash.Hash,v uint32){var b [4]byte;binary.LittleEndian.PutUint32(b[:],v);h.Write(b[:])}
func vb(v g.Vec3)[3]uint32{return [3]uint32{math.Float32bits(v.X),math.Float32bits(v.Y),math.Float32bits(v.Z)}}
func quaternion(v [4]float32)[4]uint32{return [4]uint32{math.Float32bits(v[0]),math.Float32bits(v[1]),math.Float32bits(v[2]),math.Float32bits(v[3])}}
func framebits(v g.PhysicalFrameIEEE)(r [13]uint32){a:=vb(v.Position);copy(r[:3],a[:]);for i,x:=range v.Basis{r[3+i]=math.Float32bits(x)};r[12]=math.Float32bits(v.Scale);return}
func vec(v [3]uint32)g.Vec3{return g.Vec3{X:math.Float32frombits(v[0]),Y:math.Float32frombits(v[1]),Z:math.Float32frombits(v[2])}}
func inspect(blob *g.PhysicalBlob)(map[string]any,error){
 h,e:=blob.MeshHeader();if e!=nil{return nil,e};vh,ah,mh,mat,tree:=sha256.New(),sha256.New(),sha256.New(),sha256.New(),sha256.New();counts:=map[byte]int{}
 for i:=uint32(0);i<h.VertexCount;i++{v,e:=blob.VertexBits(int(i));if e!=nil{return nil,e};for _,w:=range v{word(vh,w)}}
 for i:=uint32(0);i<h.TriangleCount;i++{a,e:=blob.ArchivedTriangle(int(i));if e!=nil{return nil,e};var b [6]byte;for k,v:=range a{binary.LittleEndian.PutUint16(b[k*2:],v)};ah.Write(b[:]);m,e:=blob.Triangle(int(i));if e!=nil{return nil,e};for _,v:=range m{word(mh,v)};v,ok,e:=blob.Material(int(i));if e!=nil||!ok{return nil,fmt.Errorf("material presence: %v",e)};mat.Write([]byte{v});counts[v]++}
 for i:=uint32(0);i<h.TreeNodeCount;i++{b,e:=blob.AABBNodeRaw(int(i));if e!=nil{return nil,e};tree.Write(b[:])}
 aabb,e:=blob.AABBLayout();if e!=nil{return nil,e};tag,e:=blob.AABBEncodingTag();if e!=nil{return nil,e};frame,e:=blob.AABBFrame60();if e!=nil{return nil,e};tail,e:=blob.TreeTrailer();if e!=nil{return nil,e}
 spans:=map[string]string{};l:=blob.Layout();for name,s:=range map[string]g.PhysicalSpan{"vertices":l.Vertices,"indices":l.Indices,"materials":l.Materials,"skipped16":l.Skipped16,"parameter_pairs":l.ParameterPairs,"tree_nodes":aabb.Nodes,"tree_frame60":aabb.Frame,"tree_trailer16":aabb.Trailer}{v,e:=blob.SpanSHA256(s);if e!=nil{return nil,e};spans[name]=v}
 return map[string]any{"sha256":blob.InputSHA256(),"bytes":blob.InputBytes(),"index_bytes":blob.IndexBytes(),"kind":uint32(blob.Kind()),"mesh_header":h,"layout":l,"aabb_layout":aabb,"aabb_tag":tag,"vertices_accessor_SHA256":hex.EncodeToString(vh.Sum(nil)),"archived_indices_accessor_SHA256":hex.EncodeToString(ah.Sum(nil)),"mapped_indices_accessor_SHA256":hex.EncodeToString(mh.Sum(nil)),"materials_accessor_SHA256":hex.EncodeToString(mat.Sum(nil)),"material_counts":counts,"tree_nodes_accessor_SHA256":hex.EncodeToString(tree.Sum(nil)),"tree_frame_SHA256":hs(frame[:]),"tree_trailer_SHA256":hs(tail[:]),"span_SHA256":spans},nil
}
func run()error{
 cell:=flag.String("cell","","");cellsha:=flag.String("cell-sha","","");reqfile:=flag.String("requests","","");reqsha:=flag.String("requests-sha","","");flag.Parse()
 f,e:=os.Open(*reqfile);if e!=nil{return e};st,e:=f.Stat();if e!=nil{f.Close();return e};if st.Size()>1024*1024{f.Close();return fmt.Errorf("request budget")};f.Close();b,e:=os.ReadFile(*reqfile);if e!=nil{return e};if hs(b)!=*reqsha{return fmt.Errorf("request SHA mismatch")};var q requests;if e=json.Unmarshal(b,&q);e!=nil{return e}
 c,e:=g.LoadCompiledObjectCell(*cell,*cellsha);if e!=nil{return e};p,e:=g.IndexCompiledPlacementsVoxelArchiveLab(c);if e!=nil{return e};reports:=make([]map[string]any,0,len(q.Records))
 for _,r:=range q.Records{
  row:=-1;for i:=0;i<p.RecordCount();i++{m,e:=p.Record(i);if e!=nil{return e};if m.FileOffset==r.Offset&&m.Node==r.Node{row=i;break}};if row<0{return fmt.Errorf("requested original record absent")}
  decoded,prov,e:=g.DecodeVoxelBlockCGFLab(p,row,r.Block,r.BlockSHA,r.CGFSHA);if e!=nil{return e};chunks:=make([]map[string]any,0,decoded.ChunkCount());node:=-1;for i:=0;i<decoded.ChunkCount();i++{m,e:=decoded.Chunk(i);if e!=nil{return e};s,e:=decoded.ChunkSHA256(i);if e!=nil{return e};chunks=append(chunks,map[string]any{"chunk":m,"sha256":s});if m.TypeRaw==0xcccc000b{if node>=0{return fmt.Errorf("multiple Nodes")};node=i}}
  compact,e:=g.CompileVoxelPhysicalMeshLab(decoded,node);if e!=nil{return e};physical,e:=inspect(compact.Physical());if e!=nil{return e};owned:=compact.OwnedBytes();metadata:=compact.Provenance()
  report:=map[string]any{"id":r.ID,"decoded_provenance":prov,"cgf":map[string]any{"sha256":decoded.InputSHA256(),"bytes":decoded.InputBytes(),"header":decoded.Header(),"chunks":chunks},"physical_provenance":metadata,"owned_bytes":owned,"physical":physical}
  if r.Block==0{
   pose,e:=g.CompiledVoxelPoseIEEELab(p,row,q.CellX,q.CellY);if e!=nil{return e};report["pose"]=map[string]any{"source_cell_sha256":hex.EncodeToString(pose.SourceCellSHA256[:]),"placement_row":pose.PlacementRow,"record":pose.Record,"cell_x":pose.CellX,"cell_y":pose.CellY,"raw_matrix_bits":pose.RawMatrixBits,"matrix_bits":pose.MatrixBits,"position_words":vb(pose.Pose.Pose.Position),"quaternion_words":quaternion(pose.Pose.Pose.Quaternion),"scale_word":math.Float32bits(pose.Pose.Scale),"branch":pose.Pose.QuaternionBranch.String(),"position_written":pose.Pose.PositionWritten,"rotation_scale_written":pose.Pose.RotationScaleWritten}
   if len(r.Rays)>0{
    composition,e:=g.ComposePhysicalFrameIEEELab(pose.Pose.Pose,g.PhysicalPartPoseIEEE{Quaternion:[4]float32{0,0,0,1},Scale:pose.Pose.Scale});if e!=nil{return e};rayreports:=make([]map[string]any,0,len(r.Rays));h,_:=compact.Physical().MeshHeader()
    for _,rw:=range r.Rays{contacts:=[]map[string]any{};progress,e:=g.ScanFramedMeshRayIEEELab(compact.Physical(),composition.Frame,g.FramedMeshRayIEEEQuery{Ray:g.PhysicalRayIEEE{Origin:vec([3]uint32{rw[0],rw[1],rw[2]}),Delta:vec([3]uint32{rw[3],rw[4],rw[5]})},LocalControl10:0,TriangleBudget:int(h.TriangleCount)},func(x g.FramedMeshRayIEEEContact)bool{v:=x.Local;contacts=append(contacts,map[string]any{"triangle":v.Triangle,"archived_indices":v.ArchivedIndices,"mapped_indices":v.MappedIndices,"material_raw":v.MaterialRaw,"material_present":v.MaterialPresent,"normal_state":v.NormalState,"leaf_output_words":v.Leaf.RawOutputWords(),"fraction_word":math.Float32bits(v.Leaf.DerivedFraction),"fraction_derived":v.Leaf.FractionDerived,"projected_point_words":vb(x.World.Point),"projected_normal_words":vb(x.World.Normal)});return true});if e!=nil{return e};rayreports=append(rayreports,map[string]any{"ray_words":rw,"control10_word":0,"frame_words":framebits(composition.Frame),"progress":progress,"candidates":contacts})};report["rays"]=rayreports
   }
  }
  reports=append(reports,report)
 }
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"schema_version":1,"cell_sha256":c.InputSHA256(),"cell_bytes":c.InputBytes(),"nodes":c.NodeCount(),"records":p.RecordCount(),"reports":reports,"native_world_eligibility":false})
}
func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
'''

def digest(b):return hashlib.sha256(b).hexdigest()
def sha(p):return digest(p.read_bytes())
def require(ok,msg):
 if not ok:raise ValueError(msg)
def chunk(c):return dict(TableRow=c['table_row'],TypeRaw=c['type_raw'],VersionRaw=c['version_raw'],ID=c['id_i32'],Offset=c['offset'],Size=c['bytes'])
def span(s):return {'Offset':s['offset'],'Size':s['bytes']} if s else {'Offset':0,'Size':0}
def arr(h):return list(bytes.fromhex(h))
def decode(blob):
 require(4<len(blob)<=4*1024**2,'compressed source profile');n=struct.unpack_from('<I',blob)[0];require(20<=n<=64*1024**2,'declaration profile');z=zlib.decompressobj();b=z.decompress(memoryview(blob)[4:],n+1);require(len(b)==n and z.eof and not z.unused_data and not z.unconsumed_tail,'strict independent zlib');return b
def framing(raw):
 at=0;tables=[]
 for _ in range(2):
  n=struct.unpack_from('<i',raw,at)[0];require(0<=n<=100000 and at+4+n*260<=len(raw),'tables');at+=4+n*260;tables.append(n)
 nodes=0;row=0;stack=[0];records={}
 while stack:
  depth=stack.pop();require(depth<64 and at+33<=len(raw),'node');version,length=struct.unpack_from('<I',raw,at)[0],struct.unpack_from('<i',raw,at+28)[0];mask=raw[at+32];require(version==2 and 0<=length<=len(raw)-at-33,'node payload');start=at+33;end=start+length;cursor=start
  while cursor<end:
   kind=struct.unpack_from('<I',raw,cursor)[0];width={1:132,2:68,9:115,14:83}.get(kind)
   if kind==11:a,b=struct.unpack_from('<I',raw,cursor+4+0x67)[0],struct.unpack_from('<I',raw,cursor+4+0x73)[0];width=123+12*(a+b)
   elif kind==13:width=67+12*max(struct.unpack_from('<i',raw,cursor+4+0x27)[0],0)
   elif kind==6:
    require(end-cursor>=198779 and struct.unpack_from('<i',raw,cursor+4+0x27)[0]==5,'voxel fixed');last=cursor+198779
    if raw[cursor+4+0x43]&32:
     require(end-last>=4,'voxel count');count=struct.unpack_from('<i',raw,last)[0];last+=4;require(count<=0 or count<=(end-last)//4,'voxel count fit')
     for _ in range(max(count,0)):
      require(end-last>=4,'voxel length');n=struct.unpack_from('<i',raw,last)[0];last+=4;require(0<=n<=end-last,'voxel span');last+=n
    width=last-cursor
   require(width is not None and width<=end-cursor,'record source grammar');records[cursor]={'row':row,'Record':dict(Node=nodes,PayloadOffset=cursor-start,FileOffset=cursor,Kind=kind,Bytes=width)};row+=1;cursor+=width
  nodes+=1;at=end
  for child in range(7,-1,-1):
   if mask&(1<<child):stack.append(depth+1)
 require(at==len(raw),'source EOF');return records,nodes,row

def matrix_oracle(path):
 require(sha(path)==MATRIX_METHOD_SHA,'matrix Fraction method pin');s=path.read_text();ns={};exec(compile(s[:s.index('initial=dict(')],str(path)+'#definitions','exec'),ns);return ns
def expected_pose(raw,entry,record,source_record,oracle,cx,cy):
 m=list(struct.unpack_from('<12I',raw,record['FileOffset']+4+0x30847));translated=m[:]
 for axis,value in [(3,cx),(7,cy),(11,0)]:
  shift=(value<<10)&0xffffffff;shift=shift-(1<<32) if shift&(1<<31) else shift;word=oracle['rounded'](oracle['Fraction'](shift));translated[axis]=oracle['add'](translated[axis],word)
 pose,meta=oracle['adapter'](translated,None,dict(position=[0,0,0],quaternion=[0,0,0,0],scale=0))
 return dict(source_cell_sha256=entry['SHA256'],placement_row=source_record['row'],record=record,cell_x=cx,cell_y=cy,raw_matrix_bits=m,matrix_bits=translated,position_words=pose['position'],quaternion_words=pose['quaternion'],scale_word=pose['scale'],branch=meta['quaternion_branch'],position_written=True,rotation_scale_written=True)

def expected_report(raw,entry,d,l,source_record,vblock,oracle,cx,cy):
 b=raw[d['source_file_offset']:d['source_file_offset']+d['input_bytes']];require(digest(b)==d['input_SHA256'],'block source SHA');decoded=decode(b);require(digest(decoded)==d['output_SHA256'],'output SHA pin');cgf=d['CGF'];pieces=cgf['chunks'];node=next(c for c in pieces if 'node823'in c);mesh=next(c for c in pieces if 'mesh800'in c);phys=next(c for c in pieces if 'physical800'in c);n=node['node823'];ph=phys['physical800'];p=l['physical'][0]['candidate'];r=source_record['Record'];bid=d['block_index'];header=dict(Magic=list(bytes.fromhex(cgf['magic_hex'])),FileType=cgf['file_type_raw'],Version=cgf['version_raw'],TableOffset=cgf['table_offset']);physicalheader=decoded[phys['offset']:phys['offset']+40]
 decprov=dict(SourceCellSHA256=arr(entry['SHA256']),SourceCellBytes=entry['size'],PlacementRow=source_record['row'],Record=r,Block=dict(Index=bid,LengthWordBodyOffset=vblock['length_word_file_offset']-r['FileOffset']-4,Data=dict(BodyOffset=vblock['data_body_offset'],Bytes=vblock['bytes'])),BlockFileOffset=d['source_file_offset'],DeclaredCGFBytes=d['output_bytes'],BlockSHA256=arr(d['input_SHA256']),CGFSHA256=arr(d['output_SHA256']))
 prov=dict(SourceCGFSHA256=arr(d['output_SHA256']),SourceCGFBytes=d['output_bytes'],SourceHeader=header,NodeChunkRow=sorted(pieces,key=lambda c:c['id_i32']).index(node),NodeChunk=chunk(node),MeshChunk=chunk(mesh),PhysicalChunk=chunk(phys),NodeSHA256=arr(node['raw_SHA256']),MeshSHA256=arr(mesh['raw_SHA256']),PhysicalChunkSHA256=arr(phys['raw_SHA256']),ArchivedMeshID=n['mesh_id_i32'],ArchivedParentID=n['parent_id_i32'],ArchivedMaterialID=n['material_id_i32'],NameRaw=list(bytes.fromhex(n['name64_hex'])),MatrixRaw16Bits=n['matrix16_words'],ArchivedSlotIDs=mesh['mesh800']['slot_ids_i32'],MeshVertexCountRaw=struct.unpack_from('<I',decoded,mesh['offset']+24)[0],MeshIndexCountRaw=struct.unpack_from('<I',decoded,mesh['offset']+28)[0],PhysicalHeader40Raw=list(physicalheader),PhysicalStream={'Offset':ph['stream_offset_in_CGF'],'Size':ph['data_size_i32']},PhysicalStreamSHA256=arr(ph['stream_SHA256']),PhysicalChunkSuffixBytes=ph['tail_bytes'],NativeEligibility=0)
 layout={key:{'Offset':0,'Size':0} for key in ['Metadata','KindWord','Box','SingleTreeBox','SingleTreeWord','VertexMap','Vertices','Indices','Materials','Skipped16','ParameterPairs','TreeNodes','TreeTrailer']};layout.update(Metadata={'Offset':4,'Size':64},KindWord={'Offset':68,'Size':4},Vertices=span(p['vertices']),Indices=span(p['archived_indices']),Materials=span(p['materials']),Skipped16=span(p['skipped16']),ParameterPairs=span(p['parameter_pairs']),TreeTrailer=span(p['tree_trailer16']))
 aabb=dict(Header={'Offset':p['tree_nodes']['offset']-8,'Size':8},Nodes=span(p['tree_nodes']),Frame=span(p['tree_frame60']),Trailer=span(p['tree_trailer16']))
 h=dict(VertexCount=p['vertex_count'],TriangleCount=p['triangle_count'],FieldA8Raw=p['fieldA8_raw'],FlagsRaw=p['flags_raw'],HasVertexMapRaw=p['has_vertex_map_raw'],ExternalSelectorRaw=p['external_selector_raw'],HasMaterialsRaw=p['has_materials_raw'],ModeRaw=p['mode_raw'],TreeKindRaw=p['tree_kind_raw'],TreeNodeCount=p['tree_node_count'])
 spans={name:p[key]['SHA256'] for name,key in [('vertices','vertices'),('indices','archived_indices'),('materials','materials'),('skipped16','skipped16'),('parameter_pairs','parameter_pairs'),('tree_nodes','tree_nodes'),('tree_frame60','tree_frame60'),('tree_trailer16','tree_trailer16')]}
 physical=dict(sha256=ph['stream_SHA256'],bytes=ph['data_size_i32'],index_bytes=0,kind=1,mesh_header=h,layout=layout,aabb_layout=aabb,aabb_tag=-1,vertices_accessor_SHA256=p['vertices']['SHA256'],archived_indices_accessor_SHA256=p['archived_indices']['SHA256'],mapped_indices_accessor_SHA256=p['mapped_indices_u32LE_SHA256'],materials_accessor_SHA256=p['materials']['SHA256'],material_counts=p['raw_triangle_material_counts'],tree_nodes_accessor_SHA256=p['tree_nodes']['SHA256'],tree_frame_SHA256=p['tree_frame60']['SHA256'],tree_trailer_SHA256=p['tree_trailer16']['SHA256'],span_SHA256=spans)
 result=dict(id=str(entry['cell_row'])+':'+str(d['node_row'])+':'+str(d['record_file_offset'])+':'+str(bid),decoded_provenance=decprov,cgf=dict(sha256=d['output_SHA256'],bytes=d['output_bytes'],header=header,chunks=[{'chunk':chunk(c),'sha256':c['raw_SHA256']} for c in sorted(pieces,key=lambda c:c['id_i32'])]),physical_provenance=prov,owned_bytes=ph['data_size_i32'],physical=physical)
 if bid==0:result['pose']=expected_pose(raw,entry,r,source_record,oracle,cx,cy)
 return result

def difference(a,b,path='report'):
 if type(a)!=type(b):return path+':type'
 if isinstance(a,dict):
  if set(a)!=set(b):return path+':keys '+str(sorted(set(a)^set(b)))
  for k in a:
   if a[k]!=b[k]:return difference(a[k],b[k],path+'.'+k)
 elif isinstance(a,list):
  if len(a)!=len(b):return path+':length'
  for i,(x,y) in enumerate(zip(a,b)):
   if x!=y:return difference(x,y,path+'['+str(i)+']')
 return path+':value'

def bounded_process(args,fds):
 p=subprocess.Popen(args,pass_fds=fds,stdout=subprocess.PIPE,stderr=subprocess.PIPE);sel=selectors.DefaultSelector();sel.register(p.stdout,selectors.EVENT_READ,0);sel.register(p.stderr,selectors.EVENT_READ,1);buf=[bytearray(),bytearray()];clock=time.monotonic()
 try:
  while sel.get_map():
   require(time.monotonic()-clock<90,'private CLI timeout')
   for key,_ in sel.select(.1):
    b=os.read(key.fileobj.fileno(),65536)
    if not b:sel.unregister(key.fileobj);continue
    buf[key.data].extend(b);require(len(buf[key.data])<=(IPC_LIMIT if key.data==0 else 65536),'bounded stdout/stderr')
  return p.wait(timeout=2),bytes(buf[0]),bytes(buf[1]),time.monotonic()-clock
 finally:
  sel.close()
  if p.poll() is None:p.kill();p.wait()

def worker():
 import fcntl
 O=Path('/out');P=Path('/pak');N=Path('/nav');V=Path('/v5');D=N/'voxel-zlib-dataset-probe'
 require(sha(D/'block-results.v1.json')==DATA_SHA and sha(D/'physical-layout-candidates.v1.json')==LAYOUT_SHA and sha(V/'main-world-voxel-archive-census.v5.json')==V5_SHA,'frozen source corpus')
 data=json.loads((D/'block-results.v1.json').read_text())['records'];layouts=json.loads((D/'physical-layout-candidates.v1.json').read_text())['records'];census=json.loads((V/'main-world-voxel-archive-census.v5.json').read_text());cells={r['cell_row']:r for r in census['cells']};grouped=collections.defaultdict(list)
 for d,l in zip(data,layouts):require(d['output_SHA256']==l['output_SHA256'],'corpus pairing');grouped[d['cell_row']].append((d,l))
 oracle=matrix_oracle(N/'voxel-matrix-and-flags-frontier/derive-matrix-vectors.py');total=0;summaries=[];blockreports=[];negatives=[];timings=[];largest_output=0;started=dt.datetime.now(dt.timezone.utc).isoformat();clock=time.monotonic()
 def sealed(b):
  fd=os.memfd_create('aa10-voxel-physical',os.MFD_ALLOW_SEALING)
  with os.fdopen(os.dup(fd),'wb') as f:f.write(b)
  fcntl.fcntl(fd,fcntl.F_ADD_SEALS,fcntl.F_SEAL_WRITE|fcntl.F_SEAL_GROW|fcntl.F_SEAL_SHRINK|fcntl.F_SEAL_SEAL);return fd
 def cli(raw,entry,requests,label,reason=None,cellsha=None):
  nonlocal largest_output
  rb=json.dumps(requests,separators=(',',':')).encode();fd=sealed(raw);rf=sealed(rb)
  try:
   args=['/voxel-physical-proof','--cell','/proc/self/fd/'+str(fd),'--cell-sha',cellsha or entry['SHA256'],'--requests','/proc/self/fd/'+str(rf),'--requests-sha',digest(rb)];start=dt.datetime.now(dt.timezone.utc).isoformat();code,out,err,seconds=bounded_process(args,[fd,rf]);largest_output=max(largest_output,len(out));timings.append(dict(label=label,started_utc=start,seconds=seconds,exit=code,stdout_bytes=len(out)))
   if reason:
    require(code==1 and not out and reason in err.decode(),label+' negative reason: '+err.decode());negatives.append(dict(label=label,exit=code,stdout_bytes=0,stderr=err.decode()));return None
   require(code==0,label+' private CLI: '+err.decode());return out
  finally:os.close(fd);os.close(rf)
 before=P.stat();require(before.st_size==68963258880,'package size')
 with P.open('rb') as f:
  f.seek(-512,2);footer=f.read(512);require(digest(footer)==FOOTER,'footer')
  for cellrow,pairs in sorted(grouped.items()):
   entry=cells[cellrow];require(total+entry['size']<=SOURCE_LIMIT,'source budget');f.seek(entry['offset']);raw=f.read(entry['size']);total+=len(raw);require(len(raw)==entry['size'] and digest(raw)==entry['SHA256'] and hashlib.md5(raw).hexdigest()==entry['md5'].lower().zfill(32),'original cell SHA/MD5');records,nodes,count=framing(raw);require(nodes==entry['node_count'] and count==entry['known_records'],'independent source framing');cx,cy=map(int,re.search(r'/cells/(\d+)_(\d+)/',entry['name']).groups());request=dict(cell_x=cx,cell_y=cy,records=[]);expected=[]
   for d,l in pairs:
    source=records[d['record_file_offset']];v=next(v for v in entry['voxel_records'] if v['record_file_offset']==d['record_file_offset']);vb=v['blocks'][d['block_index']];e=expected_report(raw,entry,d,l,source,vb,oracle,cx,cy);expected.append(e);request['records'].append(dict(id=e['id'],node=d['node_row'],offset=d['record_file_offset'],block=d['block_index'],block_sha=d['input_SHA256'],cgf_sha=d['output_SHA256']))
   output=cli(raw,entry,request,'cell-'+str(cellrow));actual=json.loads(output);wanted=dict(schema_version=1,cell_sha256=entry['SHA256'],cell_bytes=entry['size'],nodes=nodes,records=count,reports=expected,native_world_eligibility=False);require(actual==wanted,difference(wanted,actual))
   summaries.append(dict(cell_row=cellrow,name=entry['name'],source_SHA256=entry['SHA256'],source_bytes=entry['size'],blocks=len(pairs),poses=sum('pose'in e for e in expected),output_SHA256=digest(output),output_bytes=len(output),all_fields_equal=True))
   for e in expected:blockreports.append(dict(id=e['id'],cell_row=cellrow,block_index=e['decoded_provenance']['Block']['Index'],compressed_SHA256=bytes(e['decoded_provenance']['BlockSHA256']).hex(),CGF_SHA256=e['cgf']['sha256'],CGF_bytes=e['cgf']['bytes'],stream_SHA256=e['physical']['sha256'],owned_physical_bytes=e['owned_bytes'],vertex_count=e['physical']['mesh_header']['VertexCount'],triangle_count=e['physical']['mesh_header']['TriangleCount'],full_report_SHA256=digest(json.dumps(e,sort_keys=True,separators=(',',':')).encode()),pose=e.get('pose')))
   if len(summaries)==1:
    require(output==cli(raw,entry,request,'first-cell-fresh-process'),'deterministic private output');(O/'first-cell-report.json').write_bytes(output)
    cli(raw,entry,request,'bad-cell-SHA',reason='SHA-256 mismatch',cellsha='0'*64)
    for field,reason in [('block_sha','block SHA256 mismatch'),('cgf_sha','CGF SHA256 mismatch')]:
     bad=copy.deepcopy(request);bad['records'][0][field]='0'*64;cli(raw,entry,bad,'bad-'+field,reason=reason)
    bad=copy.deepcopy(request);bad['records'][0]['block']=999;cli(raw,entry,bad,'bad-block-index',reason='voxel block span')
    bad=copy.deepcopy(request);bad['records'][0]['offset']=0xffffffff;cli(raw,entry,bad,'bad-source-record',reason='requested original record absent')
    mutations=[]
    for path in [('cgf','sha256'),('physical_provenance','ArchivedMaterialID'),('physical','vertices_accessor_SHA256'),('physical','mapped_indices_accessor_SHA256'),('physical','materials_accessor_SHA256'),('physical','tree_nodes_accessor_SHA256')]:
     altered=copy.deepcopy(actual);target=altered['reports'][0][path[0]];target[path[1]]=None;require(altered!=wanted,'comparator mutation ignored');mutations.append('.'.join(path))
    (O/'comparator-negative-summary.json').write_text(json.dumps(dict(cases=mutations,rejected_by_whole_report_equality=True),indent=2)+'\n')
   print(json.dumps({'cells':len(summaries),'blocks':len(blockreports),'source_bytes':total}),flush=True)
  f.seek(-512,2);require(f.read(512)==footer,'footer changed')
 after=P.stat();require((before.st_size,before.st_mtime_ns,before.st_ino)==(after.st_size,after.st_mtime_ns,after.st_ino),'package changed');require(total==107403315 and len(summaries)==42 and len(blockreports)==419 and sum(r['pose']is not None for r in blockreports)==238,'primary totals')
 uniqueCGF={r['CGF_SHA256']:r['CGF_bytes'] for r in blockreports};uniquePhysical={r['stream_SHA256']:r['owned_physical_bytes'] for r in blockreports}
 report=dict(schema_version=1,completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(),started_utc=started,seconds=time.monotonic()-clock,script_SHA256=sha(Path(__file__)),binary_SHA256=sha(Path('/voxel-physical-proof')),runtime_UID=os.getuid(),source_payload_bytes=total,source_budget_bytes=SOURCE_LIMIT,footer_bytes=1024,source_stable=True,cells=42,blocks=419,block_ordinal_distribution=dict(collections.Counter(str(r['block_index']) for r in blockreports)),poses=238,logical_cellXY_context='explicit parsed archived filename indices, lab only; NativeWorldMapping Unknown',all_fields_source_SHA_NodeMeshSlot_material_layout_and_geometry_hashes_equal=True,vertex_count_occurrences=sum(r['vertex_count']for r in blockreports),triangle_count_occurrences=sum(r['triangle_count']for r in blockreports),bytes_comparison=dict(CGF_occurrences=sum(r['CGF_bytes']for r in blockreports),physical_owned_occurrences=sum(r['owned_physical_bytes']for r in blockreports),unique_CGF_sources=len(uniqueCGF),unique_CGF_bytes=sum(uniqueCGF.values()),unique_physical_streams=len(uniquePhysical),unique_physical_bytes=sum(uniquePhysical.values()),scope='payload bytes only; no runtime heap/RSS/wholeZone saving or cache retention measurement'),CLI_negatives=negatives,timings=timings,largest_stdout_bytes=largest_output,IPC_limit_bytes=IPC_LIMIT,World_CGF_or_voxel_payload_files_persisted=0,NativeEligibility=False,World_queries=False)
 (O/'main-cell-summaries.json').write_text(json.dumps(summaries,indent=2)+'\n');(O/'block-verification.v1.json').write_text(json.dumps(dict(schema_version=1,records=blockreports),indent=2)+'\n');(O/'worker-proof.json').write_text(json.dumps(report,indent=2)+'\n');print(json.dumps(report,indent=2))

def host(overlays_path):
 sys.path.insert(0,str(REPO/'Scripts'));import BuildAa10ZoneGoImage as build
 OUT.mkdir(parents=True,exist_ok=True);overlays=json.loads(Path(overlays_path).read_text(encoding='utf-8-sig'));overlays=list(overlays) if isinstance(overlays,dict) else overlays;source={n:sha(REPO/n) for n in overlays};original=build.git;helper=sha(REPO/'Scripts/BuildAa10ZoneGoImage.py');methodsha=sha(Path(__file__))
 def pinned(*args):return (PIN+'\n').encode() if args==('rev-parse','HEAD') else original(*args)
 build.git=pinned
 try:base,m=build.source_context(overlays)
 finally:build.git=original
 require(m['overlay_sha256']==source,'captured overlays');buf=io.BytesIO()
 with tarfile.open(fileobj=io.BytesIO(base),mode='r:') as old,tarfile.open(fileobj=buf,mode='w:') as new:
  for member in old:
   require(member.isfile(),'RAM source files only');new.addfile(member,old.extractfile(member))
  private=GO_SOURCE.encode();member=tarfile.TarInfo('cmd/zonevoxelphysicalproof/main.go');member.size=len(private);member.mode=0o644;member.mtime=0;new.addfile(member,io.BytesIO(private))
 payload=buf.getvalue();require(len(payload)<16*1024**2,'RAM source tar budget');m.update(private_tool_RAM_path='cmd/zonevoxelphysicalproof/main.go',private_tool_input_SHA256=digest(private),context_with_private_tool_SHA256=digest(payload),context_with_private_tool_bytes=len(payload),context_with_private_tool_files=m['files']+1);(OUT/'source-context-manifest.json').write_text(json.dumps(m,indent=2)+'\n');start=dt.datetime.now(dt.timezone.utc).isoformat();clock=time.monotonic()
 cmd=['docker','run','--rm','-i','--network','none','--read-only','--cpus','2','--memory','1g','--pids-limit','128','--tmpfs','/src:rw,nosuid,size=32m','--tmpfs','/tmp:rw,exec,nosuid,size=384m','--mount','type=bind,source='+str(OUT)+',target=/out','--mount','type=bind,source='+str(ROOT/'artifacts/zonego/go-cache')+',target=/cache',GO,'sh','-c','tar -xf - -C /src && cd /src && gofmt -w cmd/zonevoxelphysicalproof/main.go && sha256sum cmd/zonevoxelphysicalproof/main.go > /out/private-tool-formatted.sha256 && GOCACHE=/cache GOMAXPROCS=2 CGO_ENABLED=0 GOTOOLCHAIN=local go build -o /out/voxel-physical-proof ./cmd/zonevoxelphysicalproof']
 with (OUT/'build.log').open('wb') as log:r=subprocess.run(cmd,input=payload,stdout=log,stderr=subprocess.STDOUT,timeout=240)
 require(r.returncode==0,'private CLI build failed: build.log');buildseconds=time.monotonic()-clock
 cmd=['docker','run','--rm','--network','none','--read-only','--user','65532:65532','--cap-drop','ALL','--security-opt','no-new-privileges','--cpus','2','--memory','1g','--pids-limit','64','-e','PYTHONDONTWRITEBYTECODE=1']
 mounts={ROOT/'zones/retail-zone-server-r575/game_pak':'/pak',ROOT/'artifacts/zonego/native-navigation':'/nav',ROOT/'artifacts/zonego/open-world-geometry-inventory/voxel-archive-v5':'/v5',Path(__file__):'/proof.py',OUT/'voxel-physical-proof':'/voxel-physical-proof'}
 for src,dest in mounts.items():cmd+=['--mount','type=bind,source='+str(src)+',target='+dest+',readonly']
 cmd+=['--mount','type=bind,source='+str(OUT)+',target=/out',PYTHON,'python','/proof.py','--worker']
 with (OUT/'worker.log').open('wb') as log:r=subprocess.run(cmd,stdout=log,stderr=subprocess.STDOUT,timeout=600)
 require(r.returncode==0,'all419 independent worker failed: worker.log');require(source=={n:sha(REPO/n)for n in overlays} and helper==sha(REPO/'Scripts/BuildAa10ZoneGoImage.py') and methodsha==sha(Path(__file__)),'source changed')
 w=json.loads((OUT/'worker-proof.json').read_text());proof=dict(schema_version=1,succeeded=True,started_utc=start,completed_utc=dt.datetime.now(dt.timezone.utc).isoformat(),source_base_commit=PIN,explicit_overlays=source,script_SHA256=methodsha,helper_SHA256=helper,private_tool_input_SHA256=digest(private),private_tool_formatted_SHA256=(OUT/'private-tool-formatted.sha256').read_text().split()[0],source_context_files=m['files']+1,source_context_bytes_RAM=len(payload),build_seconds=buildseconds,total_seconds=time.monotonic()-clock,images=dict(Go=GO,Python=PYTHON),blocks=419,poses=238,bytes_comparison=w['bytes_comparison'],source_bytes=w['source_payload_bytes'],source_before_after_equal=True,Go_production_files_created_or_edited=False,Git_runtime_changes=False,artifacts={p.name:dict(bytes=p.stat().st_size,SHA256=sha(p))for p in sorted(OUT.iterdir())if p.is_file()and p.name!='proof-latest.json'})
 (OUT/'proof-latest.json').write_text(json.dumps(proof,indent=2)+'\n');print((OUT/'worker.log').read_text());print(json.dumps(dict(proof_SHA256=sha(OUT/'proof-latest.json'),script_SHA256=methodsha,total_seconds=proof['total_seconds']),indent=2))

if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--worker',action='store_true',help=argparse.SUPPRESS);p.add_argument('--overlays',help='JSON exact frozen55 overlay paths supplied by coordinator');a=p.parse_args()
 if a.worker:worker()
 else:require(a.overlays is not None,'explicit frozen overlays required');host(a.overlays)
