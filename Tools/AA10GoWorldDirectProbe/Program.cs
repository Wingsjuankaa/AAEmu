using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Text.Json;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.Commons.Network.Core;
using System.Diagnostics;
using System.Reflection;

static class Probe
{
    static int checks; static readonly GoActorEndpoint E = new(129, 7);
    static void Check(bool x,string why){if(!x)throw new Exception(why);checks++;}
    static async Task<T> Wait<T>(Task<T> t)=>await t.WaitAsync(TimeSpan.FromSeconds(3));
    static async Task Fault(Task t){try{await t.WaitAsync(TimeSpan.FromSeconds(3));}catch{Check(t.IsCompleted&&!t.IsCompletedSuccessfully,"failed terminal task");return;}throw new Exception("expected failure");}
    static byte[] Ack(GoActorContext c)=>GoActorProtocolWire.Frame(GoActorProtocolWire.ReceiptOpcode,GoActorProtocolWire.EncodeReceipt(new(c.Operation,c.Epoch,c.Token,c.Revision,c.ObjId,c.ActorKind,GoActorReceiptStatus.Accepted,c.BodySha256)));
    static async Task<byte[]> Frame(NetworkStream s){using var timeout=new CancellationTokenSource(3000);byte[] n=new byte[2];await s.ReadExactlyAsync(n,timeout.Token);byte[] b=new byte[BinaryPrimitives.ReadUInt16LittleEndian(n)];await s.ReadExactlyAsync(b,timeout.Token);return b;}
    static async Task<GoActorContext> Context(NetworkStream s){var b=await Frame(s);Check(BinaryPrimitives.ReadUInt16LittleEndian(b)==GoActorProtocolWire.ContextOpcode,"actor context frame");return GoActorProtocolWire.ReadContext(b.AsSpan(2));}
    static async Task<GoWorldDirectCommand> Command(NetworkStream s){var b=await Frame(s);Check(BinaryPrimitives.ReadUInt16LittleEndian(b)==GoWorldDirectProtocolWire.CommandOpcode,"Direct command frame");return GoWorldDirectProtocolWire.ReadCommand(b.AsSpan(2));}
    static GoWorldDirectResult Result(GoWorldDirectCommand c,int before,int after,int first,int delta,float p,float q,bool created)=>new(c.Epoch,c.Sequence,c.ExpectedTableRevision,c.ExpectedTableRevision+1,c.Endpoint,GoActorDigest.Hash(GoWorldDirectProtocolWire.EncodeCommand(c)),c.Owner,c.Source,GoWorldDirectComponents.DirectOnly(before),GoWorldDirectComponents.DirectOnly(after),new(BitConverter.SingleToUInt32Bits(p),BitConverter.SingleToUInt32Bits(q),first,delta),created,c.Amount);
    static byte[] ResultFrame(GoWorldDirectResult r)=>GoActorProtocolWire.Frame(GoWorldDirectProtocolWire.ResultOpcode,GoWorldDirectProtocolWire.EncodeResult(r));
    static GoActorStatContext Stats(float outgoing=100,float incoming=100)=>GoActorStatContext.FromWorldGetters(outgoing,incoming);
    static void Golden(string file,string output)
    {
        using var d=JsonDocument.Parse(File.ReadAllText(file));var j=d.RootElement;
        byte[] H(string name)=>Convert.FromHexString(j.GetProperty(name).GetString()!);
        var h=GoWorldDirectProtocolWire.ReadHello(H("hello_v2_request_hex"));Check(GoWorldDirectProtocolWire.EncodeHello(h).SequenceEqual(H("hello_v2_request_hex")),"independent H2 bytes");
        try{GoActorProtocolWire.ReadHello(H("hello_v2_request_hex"));throw new Exception("V1 admitted V2");}catch(GoActorProtocolException){checks++;}
        try{GoWorldDirectProtocolWire.ReadHello(H("hello_v1_request_hex"));throw new Exception("V2 admitted V1");}catch(GoActorProtocolException){checks++;}
        var c=GoWorldDirectProtocolWire.ReadCommand(H("command_body_hex"));var r=GoWorldDirectProtocolWire.ReadResult(H("result_body_hex"));
        var owner=new GoWorldDirectLife(10,2,200,GoActorKind.Npc,GoActorDigest.Read(Enumerable.Repeat((byte)0xaa,32).ToArray()),Stats(100,125));var source=new GoWorldDirectLife(11,2,100,GoActorKind.Player,GoActorDigest.Read(Enumerable.Repeat((byte)0xbb,32).ToArray()),Stats(150,100));
        var manual=new GoWorldDirectCommand(2000,1,0,E,7,owner,source);var manualResult=Result(manual,0,12,10,12,10.5f,12.5f,true);
        Check(c==manual&&r==manualResult,"manual typed independent offset values");
        var bad=manual with{Owner=owner with{Revision=1}};try{GoWorldDirectProtocolWire.EncodeCommand(bad);throw new Exception("BEGIN life admitted");}catch(GoActorProtocolException){checks++;}
        var raw=H("command_body_hex");BinaryPrimitives.WriteUInt64LittleEndian(raw.AsSpan(64),1);try{GoWorldDirectProtocolWire.ReadCommand(raw);throw new Exception("BEGIN raw life admitted");}catch(GoActorProtocolException){checks++;}
        Check(GoWorldDirectProtocolWire.EncodeCommand(c).SequenceEqual(H("command_body_hex"))&&GoWorldDirectProtocolWire.EncodeResult(r).SequenceEqual(H("result_body_hex")),"independent Python command/result bytes");
        Check(r.After.Direct==12&&r.Before==default&&r.Arithmetic.Delta==12,"canonical arithmetic");
        File.WriteAllText(Path.Combine(output,"csharp-golden.json"),JsonSerializer.Serialize(new{hello_v2_request_hex=Convert.ToHexString(GoWorldDirectProtocolWire.EncodeHello(h)).ToLowerInvariant(),command_body_hex=Convert.ToHexString(GoWorldDirectProtocolWire.EncodeCommand(c)).ToLowerInvariant(),result_body_hex=Convert.ToHexString(GoWorldDirectProtocolWire.EncodeResult(r)).ToLowerInvariant()}));
    }
    static void ScaleCorpus(string file)
    {
        var bytes=File.ReadAllBytes(file);Check(Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(bytes)).ToLowerInvariant()=="56674aaf25f96eac550c3062584a3f7c923a450012e0737dfc8771e55ffbc4c4","original 50 actual Unit oracle source pin");using var d=JsonDocument.Parse(bytes);
        foreach(var c in d.RootElement.GetProperty("cases").EnumerateArray())
        {
            var expected=c.GetProperty("supported").GetBoolean();
            try
            {
                var a=GoWorldDirectProtocolWire.Scale(c.GetProperty("amount").GetInt32(),new(0,0,c.GetProperty("source_factor_bits").GetUInt32(),0),new(0,0,0,c.GetProperty("incoming_factor_bits").GetUInt32()));
                Check(expected&&a.SourceProductBits==c.GetProperty("source_product_bits").GetUInt32()&&a.IncomingProductBits==c.GetProperty("incoming_product_bits").GetUInt32()&&a.SourceTruncated==c.GetProperty("source_truncated").GetInt32()&&a.Delta==c.GetProperty("delta").GetInt32(),"independent Unit/Fraction scale words");
            }
            catch(GoActorProtocolException){Check(!expected,"out-of-profile cast rejects");}
        }
    }
    static async Task Run(byte[] player,byte[] npc)
    {
        var d=new GoPrivateActorDirectory([E],3000,GoActorProfile.WorldDirectV2);using var n=new GoPrivateActorNetwork(IPAddress.Loopback,38063,d,new(){HelloTimeout=TimeSpan.FromSeconds(3),ReceiptTimeout=TimeSpan.FromSeconds(2),DeadlinePoll=TimeSpan.FromMilliseconds(10)});n.Start();
        using var client=new TcpClient();await client.ConnectAsync(IPAddress.Loopback,38063);var s=client.GetStream();var waiting=d.WaitForAssignmentAsync(E);
        await s.WriteAsync(GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode,GoWorldDirectProtocolWire.EncodeHello(new(1,E,31,0))));var ack=await Frame(s);Check(GoWorldDirectProtocolWire.ReadHello(ack.AsSpan(2)).Kind==2,"exact V2 ACK");var ticket=await Wait(waiting);
        Check(ticket.Profile==GoActorProfile.WorldDirectV2&&n.Frontend.Summary.FrameBufferBytes==292,"profile+negotiated292 scratch");
        try{d.Begin(ticket,GoActorKind.Player,1698,player,100,100);throw new Exception("sync bypass admitted");}catch(GoActorProtocolException){checks++;}
        async Task<GoWorldDirectLifeHandle> Begin(GoActorKind k,uint id,byte[] b)
        {var t=d.BeginAsync(ticket,k,id,b,Stats());var c=await Context(s);var snapshot=await Frame(s);Check(snapshot.AsSpan(2).SequenceEqual(b),"full immutable snapshot");await s.WriteAsync(Ack(c));return GoWorldDirectLifeHandle.From((await Wait(t)).Live!.Value);}
        var owner=await Begin(GoActorKind.Npc,0x112233,npc);var source=await Begin(GoActorKind.Player,1698,player);
        async Task<GoWorldDirectCommand> Prepare(Task<GoWorldDirectResult> result,ulong revision,GoActorStatContext os,GoActorStatContext ss)
        {
            var a=await Context(s);Check(a.ObjId==owner.ObjId&&a.Stats==os,"fresh owner Update first");await s.WriteAsync(Ack(a));
            var b=await Context(s);Check(b.ObjId==source.ObjId&&b.Stats==ss,"fresh source Update second");await Task.Delay(25);Check(client.Available==0&&!result.IsCompleted,"no command before both ACKs");await s.WriteAsync(Ack(b));
            var c=await Command(s);Check(c.ExpectedTableRevision==revision&&c.Owner.Revision==a.Revision&&c.Source.Revision==b.Revision,"request binds current exact contexts/table");return c;
        }
        var captureCalls=0;
        Task<GoWorldDirectStatsSample> Capture(){captureCalls++;Check(d.Summary.ReadyPeers==1,"provider outside Dir gate usable");return Task.FromResult(new GoWorldDirectStatsSample(Stats(100,125),Stats(150,100)));}
        var operation=d.ApplyDirectAsync(owner,source,7,Capture);var command=await Prepare(operation,0,Stats(100,125),Stats(150,100));Check(command.Sequence==1&&!d.TryGetDirect(owner,source,out _),"no quiet row before applied result");
        var response=Result(command,0,12,10,12,10.5f,12.5f,true);var bytes=ResultFrame(response);await s.WriteAsync(bytes.AsMemory(0,3));await s.WriteAsync(bytes.AsMemory(3));Check((await Wait(operation))==response&&d.TryGetDirect(owner,source,out var row)&&row.Components.Direct==12&&row.TableRevision==1,"applied exact quiet row");
        var second=d.ApplyDirectAsync(owner,source,5,()=>Task.FromResult(new GoWorldDirectStatsSample(Stats(100,150),Stats(150,100))));command=await Prepare(second,1,Stats(100,150),Stats(150,100));response=Result(command,12,22,7,10,7.5f,10.5f,false);bytes=ResultFrame(response);await s.WriteAsync(bytes);await Wait(second);Check(d.TryGetDirect(owner,source,out row)&&row.TableRevision==2&&row.Components.Direct==22,"separate double truncation applied once");
        var retirement=d.RetireAsync(source);Check(!d.TryGetLive(E,source.ObjId,out _)&&!d.TryGetDirect(owner,source,out _),"local withdrawal hides quiet row immediately");var rc=await Context(s);await s.WriteAsync(Ack(rc));await Wait(retirement);Check(!d.TryGetDirect(owner,source,out _),"confirmed source purge");
        var self=d.ApplyDirectAsync(owner,owner,1,()=>Task.FromResult(new GoWorldDirectStatsSample(Stats(),Stats())));var one=await Context(s);await s.WriteAsync(Ack(one));command=await Command(s);Check(command.Owner==command.Source&&command.ExpectedTableRevision==3&&command.Sequence==3,"self update once and retained empty owner revision");response=Result(command,0,1,1,1,1,1,true);await s.WriteAsync(ResultFrame(response));await Wait(self);Check(d.TryGetDirect(owner,owner,out row)&&row.TableRevision==4,"self applied quiet row");
        source=await Begin(GoActorKind.Player,1698,player);
        var third=d.ApplyDirectAsync(owner,source,1,()=>Task.FromResult(new GoWorldDirectStatsSample(Stats(),Stats())));command=await Prepare(third,4,Stats(),Stats());response=Result(command,0,1,1,1,1,1,true);await s.WriteAsync(ResultFrame(response));await Wait(third);
        var replace=d.ReplaceAsync(source,GoActorKind.Player,player,Stats());var old=await Context(s);var fresh=await Context(s);await Frame(s);await s.WriteAsync(Ack(fresh));await Task.Delay(25);Check(!d.TryGetLive(E,1698,out _)&&!replace.IsCompleted,"new ACK held until old purge ACK");await s.WriteAsync(Ack(old));var replacement=(await Wait(replace)).Live!.Value;Check(replacement.Token!=source.Token&&!d.TryGetDirect(owner,source,out _),"replacement exact old life purged");
        var held=new TaskCompletionSource<GoWorldDirectStatsSample>(TaskCreationOptions.RunContinuationsAsynchronously);var entered=new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        var active=d.ApplyDirectAsync(owner,owner,1,()=>{entered.SetResult(true);return held.Task;});await Wait(entered.Task);
        var queued=Enumerable.Range(0,16).Select(_=>d.UpdateAsync(owner,()=>Task.FromResult(Stats()))).ToArray();var overflow=d.UpdateAsync(owner,()=>Task.FromResult(Stats()));await Fault(overflow);Check(d.TryGetLive(E,owner.ObjId,out _),"queue overflow does not revoke active life");
        n.Stop();await Fault(active);foreach(var t in queued)await Fault(t);Check(!d.TryGetDirect(owner,owner,out _)&&n.Frontend.Summary.PendingOperations==0,"Close purges quiet view/queued callbacks");held.TrySetResult(new(Stats(),Stats()));Check(captureCalls==1,"provider per operation once");
    }
    sealed class Fake : ISession
    {
        public IPAddress Ip=>IPAddress.Loopback;public uint SessionId=>42;public Socket Socket=>null!;
        public void SendPacket(byte[] p)=>throw new Exception("void transport");public void AddAttribute(string n,object a){}public object GetAttribute(string n)=>null!;public void ClearAttribute(string n){}public void Close(){}
    }
    static async Task Seams(byte[] npc)
    {
        foreach(var mode in new[]{"duplicate","hash","before","stop","preempt"})
        {
            var d=new GoPrivateActorDirectory([E],4000,GoActorProfile.WorldDirectV2);GoPrivateActorFrontend? f=null;var session=new Fake();int commands=0;
            f=new(d,new(){ReceiptTimeout=TimeSpan.FromSeconds(2)},(peer,batch)=>
            {
                for(int at=0;at<batch.Length;)
                {
                    var size=BinaryPrimitives.ReadUInt16LittleEndian(batch.AsSpan(at));var op=BinaryPrimitives.ReadUInt16LittleEndian(batch.AsSpan(at+2));
                    if(op==GoActorProtocolWire.ContextOpcode){var c=GoActorProtocolWire.ReadContext(batch.AsSpan(at+4,size-2));var a=Ack(c);f!.OnReceive(peer,a,0,a.Length);}
                    if(op==GoWorldDirectProtocolWire.CommandOpcode)
                    {
                        commands++;var c=GoWorldDirectProtocolWire.ReadCommand(batch.AsSpan(at+4,size-2));var r=Result(c,0,1,1,1,1,1,true);
                        if(mode=="hash")r=r with{RequestSha256=default};
                        if(mode=="before")r=r with{Before=GoWorldDirectComponents.DirectOnly(1),After=GoWorldDirectComponents.DirectOnly(2),Created=false};
                        if(mode=="stop")f!.Stop();
                        var b=ResultFrame(r);if(mode=="duplicate")b=GoActorProtocolWire.Batch(b,b);f!.OnReceive(peer,b,0,b.Length);
                    }
                    at+=size+2;
                }
                return true;
            });
            using(f)
            {
                f.OnConnect(session);var hello=GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode,GoWorldDirectProtocolWire.EncodeHello(new(1,E,31,0)));f.OnReceive(session,hello,0,hello.Length);var ticket=await Wait(d.WaitForAssignmentAsync(E));
                var live=(await Wait(d.BeginAsync(ticket,GoActorKind.Npc,0x112233,npc,Stats()))).Live!.Value;var life=GoWorldDirectLifeHandle.From(live);
                if(mode=="preempt")
                {
                    var entered=new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);var capture=new TaskCompletionSource<GoWorldDirectStatsSample>(TaskCreationOptions.RunContinuationsAsynchronously);
                    var pending=d.ApplyDirectAsync(life,life,1,()=>{entered.SetResult(true);return capture.Task;});await Wait(entered.Task);var retire=d.RetireAsync(life);Check(!d.IsLive(live),"queued retirement withdraws eligibility before send");await Fault(pending);Check((await Wait(retire)).Retired&&commands==0&&!capture.Task.IsCompleted,"unsent Direct capture wait preempted without waiting provider or consuming sequence");capture.SetResult(new(Stats(),Stats()));continue;
                }
                var operation=d.ApplyDirectAsync(life,life,1,()=>Task.FromResult(new GoWorldDirectStatsSample(Stats(),Stats())));
                if(mode=="duplicate")
                {await Wait(operation);Check(commands==1&&d.TryGetDirect(life,life,out var row)&&row.TableRevision==1&&row.Components.Direct==1,"inline duplicate result applied exactly once");}
                else
                {await Fault(operation);Check(!d.TryGetDirect(life,life,out _)&&f.Summary.Connections==0,"bad correlation/before or Stop closes and purges");}
            }
        }
    }
    static void PurgeExhaustion()
    {
        var t=new GoPrivateAssignment(1,1,E,1,GoActorProfile.WorldDirectV2);var oh=new GoWorldDirectLifeHandle(t,1,GoActorKind.Npc,1,default);var sh=new GoWorldDirectLifeHandle(t,2,GoActorKind.Player,2,default);
        var c=new GoWorldDirectCommand(1,1,0,E,1,new(1,2,1,GoActorKind.Npc,default,Stats()),new(2,2,2,GoActorKind.Player,default,Stats()));var view=new GoWorldDirectThreatView();view.Commit(oh,sh,Result(c,0,1,1,1,1,1,true),2);
        // Test-only seed of an otherwise 2^63-step boundary; descriptors and
        // accessors of production readers are never mutated.
        var tables=(System.Collections.IDictionary)typeof(GoWorldDirectThreatView).GetField("_tables",BindingFlags.Instance|BindingFlags.NonPublic)!.GetValue(view)!;var table=tables[oh]!;table.GetType().GetField("Revision")!.SetValue(table,GoActorProtocolWire.MaxSequence);
        try{view.RemoveLife(oh);throw new Exception("exhausted retiring owner admitted");}catch(GoActorProtocolException){Check(view.TryGet(oh,sh,out var row)&&row.TableRevision==GoActorProtocolWire.MaxSequence,"owner-only purge exhaustion atomic without selfrow");}
    }
    static async Task GoWorker(string binary,string output,byte[] player,byte[] npc,bool replayOnly)
    {
        var suffix=replayOnly?"-replay":"";var directory=new GoPrivateActorDirectory([E],replayOnly?6000u:5000u,GoActorProfile.WorldDirectV2);using var network=new GoPrivateActorNetwork(IPAddress.Loopback,38064,directory,new(){ActorCapacity=8,HelloTimeout=TimeSpan.FromSeconds(3),ReceiptTimeout=TimeSpan.FromSeconds(3)});network.Start();
        var config="/tmp/direct-actors.json";File.WriteAllText(config,JsonSerializer.Serialize(new{profile="go-private-world-direct-lab-v2",world_endpoint="127.0.0.1:38064",handshake_timeout_ms=2000,write_timeout_ms=2000,read_timeout_ms=10000,
            world_direct_limits=new{max_owners=4,max_rows_per_owner=8,max_relations=16},catalog=new{path="/catalog.zgpack",sha256="62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485"},
            zones=new[]{new{zone_id=129,instance_id=7,capacity=8,expected_npc_spawns=new[]{new{spawner_id=100200u,spawner_type=9075u,template_id=0xf0e1d2c3u,scale=1.25f,x=-123.25f,y=456.5f,z=78.125f}}}}}));
        using var process=new Process{StartInfo=new(binary){UseShellExecute=false,RedirectStandardOutput=true,RedirectStandardError=true}};process.StartInfo.ArgumentList.Add("--lab-actor-config");process.StartInfo.ArgumentList.Add(config);process.StartInfo.ArgumentList.Add("--run-seconds");process.StartInfo.ArgumentList.Add("4");Check(process.Start(),"actual V2 production Go client starts");var stdout=process.StandardOutput.ReadToEndAsync();var stderr=process.StandardError.ReadToEndAsync();
        try
        {
        var ticket=await Wait(directory.WaitForAssignmentAsync(E));var owner=GoWorldDirectLifeHandle.From((await Wait(directory.BeginAsync(ticket,GoActorKind.Npc,0x112233,npc,Stats()))).Live!.Value);var source=GoWorldDirectLifeHandle.From((await Wait(directory.BeginAsync(ticket,GoActorKind.Player,1698,player,Stats()))).Live!.Value);
        var applied=new List<GoWorldDirectResult>();
        async Task<GoWorldDirectResult> Direct(GoWorldDirectLifeHandle o,GoWorldDirectLifeHandle s,int amount,GoWorldDirectStatsSample sample,int after,ulong revision)
        {
            var r=await Wait(directory.ApplyDirectAsync(o,s,amount,()=>Task.FromResult(sample)));Check(directory.TryGetDirect(o,s,out var row)&&row.Components==r.After&&row.Components.Direct==after&&row.TableRevision==revision,"actual Go table result applied to quiet view");applied.Add(r);return r;
        }
        if(!replayOnly)
        {
        await Direct(owner,source,7,new(Stats(100,125),Stats(150,100)),12,1);
        await Direct(owner,source,5,new(Stats(100,150),Stats(150,100)),22,2);
        await Direct(owner,owner,-1,new(Stats(),Stats()),-1,3);
        await Wait(directory.RetireAsync(source));Check(!directory.TryGetDirect(owner,source,out _)&&directory.TryGetDirect(owner,owner,out var remaining)&&remaining.TableRevision==4,"actual purge of other counterpart advances cached owner revision");
        await Direct(owner,owner,1,new(Stats(),Stats()),0,5);
        await Wait(directory.RetireAsync(owner));Check(!directory.TryGetDirect(owner,owner,out _),"actual retiring owner table purged");
        }
        else
        {
        var last=await Direct(owner,owner,1,new(Stats(),Stats()),1,1);
        // Explicit probe-only low-level replay, not a production resend API.
        // It is the last command: no later UPDATE can race this cached reply.
        var server=(Server)typeof(GoPrivateActorNetwork).GetField("_server",BindingFlags.Instance|BindingFlags.NonPublic)!.GetValue(network)!;var session=server.GetSessions().Single();var command=new GoWorldDirectCommand(last.Epoch,last.Sequence,last.OldRevision,last.Endpoint,last.Amount,last.Owner,last.Source);
        Check(session.SendAsync(GoActorProtocolWire.Frame(GoWorldDirectProtocolWire.CommandOpcode,GoWorldDirectProtocolWire.EncodeCommand(command))),"probe exact last command replay sent");await Task.Delay(120);Check(directory.TryGetDirect(owner,owner,out var replayView)&&replayView.TableRevision==1&&replayView.Components.Direct==1,"replay never doubles quiet row");
        }
        File.WriteAllText(Path.Combine(output,"csharp-applied-results"+suffix+".json"),JsonSerializer.Serialize(applied,new JsonSerializerOptions{WriteIndented=true}));
        await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(8));Check(process.ExitCode==0,"actual Go own deadline clean exit");
        for(int i=0;i<100&&network.Frontend.Summary.Connections!=0;i++)await Task.Delay(5);Check(!directory.TryGetDirect(owner,owner,out _)&&network.Frontend.Summary.Connections==0,"actual Go Close revokes all quiet state");
        Console.WriteLine(JsonSerializer.Serialize(new{passed=true,checks,scope="production Go V2 client, new Commons C# frontend and applied quiet view; controlled stats provider, no original World producer"}));
        }
        finally
        {
            if(!process.HasExited)await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(8));
            File.WriteAllText(Path.Combine(output,"go-direct-events"+suffix+".jsonl"),await stdout);File.WriteAllText(Path.Combine(output,"go-direct-stderr"+suffix+".log"),await stderr);
        }
    }
    public static async Task Main(string[] args)
    {
        Golden(args[0],args[3]);ScaleCorpus(args[4]);PurgeExhaustion();using var p=JsonDocument.Parse(File.ReadAllText(args[1]));using var n=JsonDocument.Parse(File.ReadAllText(args[2]));var npc=Convert.FromHexString(n.RootElement.GetProperty("npc").GetProperty("body_hex").GetString()!);var player=Convert.FromHexString(p.RootElement.GetProperty("fixtures")[0].GetProperty("body_hex").GetString()!);
        if(args.Length>5){await GoWorker(args[5],args[3],player,npc,false);await GoWorker(args[5],args[3],player,npc,true);return;}
        await Run(player,npc);await Seams(npc);
        Console.WriteLine(JsonSerializer.Serialize(new{passed=true,checks,scope="V2 real Commons TCP, controlled C# peer, applied quiet view; not Go V2 interop"}));
    }
}
