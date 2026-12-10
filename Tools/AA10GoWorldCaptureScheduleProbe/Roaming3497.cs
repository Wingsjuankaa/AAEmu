#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Relay.GoActors;

static partial class ApplicationBootstrap
{
    static bool MatchesObservedNpcActionLife(JsonElement ack, GoZoneBackendHostBirth birth)
    {
        var life=ack.GetProperty("Life");
        return life.GetProperty("ID").GetUInt32()==birth.ObjId && life.GetProperty("Token").GetUInt64()==birth.Life.Token &&
            life.GetProperty("Kind").GetByte()==(byte)birth.Life.Kind &&
            GoActorDigest.Read(life.GetProperty("SnapshotSHA256").EnumerateArray().Select(x=>x.GetByte()).ToArray())==birth.Life.SnapshotSha256 &&
            ack.GetProperty("Ticket").GetProperty("ActorEpoch").GetUInt64()==birth.Life.Assignment.Epoch;
    }

    // Reuse the original canonical Character and actual Program/World. No NPC
    // movement/target/HP assignment or replacement simulation is introduced.
    static async Task<Dictionary<string,object?>> RunRoaming3497CharacterAsync(string output,Server game,
        GoZoneBackendHost backend,WorldInstance world,GoZoneBackendHostBirth birth,HostedWorkerView view,
        CancellationToken token,Action<bool,string> check)
    {
        using var witness=JsonDocument.Parse(File.ReadAllBytes("/roaming-route3497.json"));
        var source=witness.RootElement;
        check(source.GetProperty("SpawnerID").GetUInt32()==27103 && source.GetProperty("SpawnerType").GetUInt32()==3394 &&
            source.GetProperty("TemplateID").GetUInt32()==3497 && source.GetProperty("ZoneOrigin")[0].GetInt32()==14336 &&
            source.GetProperty("ZoneOrigin")[1].GetInt32()==13312,"roaming uses the retained original solo source27103/3394 in179");
        var idle=source.GetProperty("Idle");
        var home=new Vector3(idle[0].GetSingle(),idle[1].GetSingle(),idle[2].GetSingle());
        WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life) && life==birth.Life &&
                npc.TemplateId==3497 && npc.ModelId==10 &&
                ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc) && ReferenceEquals(npc.ParentWorld,world),
                "original3497 was created by the actual source factory with its canonical World index");
            check(Vector2.Distance(new(npc.Transform.World.Position.X,npc.Transform.World.Position.Y),new(home.X,home.Y))<=6,
                "original3497 remains around its source anchor rather than an easier relocated scene");
        });
        var folder=Path.Combine(output,"roaming3497");
        Directory.CreateDirectory(folder);
        var eventStart=view.Events.Length;
        var cohort=new CanonicalCharacterSession.Cohort(1,0,0x7f000004,"Roamhero",new Vector2(home.X+2,home.Y),
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes("/roaming-route3497.json"))).ToLowerInvariant(),
            source.GetProperty("StaticSceneSHA").GetString()!,false,
            (_,_)=>Task.CompletedTask,()=>Task.CompletedTask,()=>Task.CompletedTask,0)
        {
            EventStart=eventStart,
            EntryControlScope="actual original3497 roaming with nearby canonical Player, source geometry, no unprovoked target/skill, real EOF/SQL and exact NPC retirement",
            EntryControlWithInput=(player,life,send,eof)=>ObserveRoaming3497Async(folder,game,backend,world,birth,view,player,life,
                home,eventStart,send,eof,token,check)
        };
        var session=await CanonicalCharacterSession.RunAsync(folder,game,backend,world,birth,token,check,view,
            "/roaming-route3497.json",cohort).ConfigureAwait(false);
        check(session["passed"] is true,"nearby original canonical Player completed its unprovoked roaming/EOF consumer");
        return session;
    }

    static async Task<Dictionary<string,object?>> ObserveRoaming3497Async(string output,Server game,GoZoneBackendHost backend,
        WorldInstance world,GoZoneBackendHostBirth birth,HostedWorkerView view,Character player,
        GoWorldDirectLifeHandle playerLife,Vector3 home,int eventStart,Func<ushort,PacketStream,Task<long>> send,Func<Task> eof,CancellationToken token,
        Action<bool,string> check)
    {
        await using var retarget=Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REACTIVE_ROAMING3497")=="1"
            ? new Reactive3497RetargetRun(output,game,backend,world,birth,view,player,playerLife,send,token,check) : null;
        if(retarget!=null)await retarget.Ready.WaitAsync(token).ConfigureAwait(false);
        var clock=Stopwatch.StartNew();
        var samples=new List<object>();var positions=new HashSet<Vector3>();var initialHP=0;var nearest=float.MaxValue;
        WorldMutationGate.Run(world,()=>initialHP=player.Hp);
        while(clock.Elapsed<TimeSpan.FromSeconds(18))
        {
            token.ThrowIfCancellationRequested();
            WorldMutationGate.Run(world,()=>{
                check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life) && life==birth.Life &&
                    ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc) && npc.TemplateId==3497 && npc.Hp>0,
                    "roaming observations retain the exact original live NPC");
                check(ReferenceEquals(world.GetUnit(player.ObjId),player) && playerLife.Assignment==birth.Life.Assignment &&
                    player.Hp==initialHP && player.Hp>0 && !player.IsInBattle && npc.CurrentTarget==null &&
                    npc.CurrentAggroTarget==null && !npc.IsInBattle && npc.AggroTable.IsEmpty,
                    "nearby Player does not create an unprovoked3497 relationship or damage");
                check(npc.BaseMoveSpeed==1.8f&&npc.MoveSpeedMul==1f, "World itself selects the original idle Walk speed");
                var position=npc.Transform.World.Position;
                var point=new Vector3(position.X,position.Y,position.Z);
                var p=player.Transform.World.Position;
                nearest=Math.Min(nearest,Vector3.Distance(point,new(p.X,p.Y,p.Z)));
                positions.Add(point);
                check(samples.Count<128,"bounded original roaming World samples");
                samples.Add(new{seconds=clock.Elapsed.TotalSeconds,NPC=birth.Life,xyz=new[]{point.X,point.Y,point.Z},
                    npc.Hp,npc.Level,npc.BaseMoveSpeed,npc.MoveSpeedMul,player_hp=player.Hp,unprovoked_target=false,aggro_rows=npc.AggroTable.Count});
            });
            await Task.Delay(200,token).ConfigureAwait(false);
        }
        var events=view.Events.Skip(eventStart).ToArray();
        var actions=events.Where(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object&&MatchesObservedNpcActionLife(a,birth))
            .Select(e=>e.GetProperty("action_ack").Clone()).ToArray();
        var phases=events.Where(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
                Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)&&s.TryGetProperty("roaming",out _))
            .Select(e=>e.GetProperty("scene").Clone()).ToArray();
        var cycles=phases.Select(s=>s.GetProperty("roaming").GetProperty("cycle").GetUInt64()).Where(c=>c>0).Distinct().ToArray();
        File.WriteAllText(Path.Combine(output,"roaming3497-precombat.json"),JsonSerializer.Serialize(new {
            nearest_Player_m=nearest,World_samples=samples,distinct_positions=positions.Count,cycle_ids=cycles,
            action_receipts=actions,phases},Json));
        check(nearest<=4 && positions.Count>=4 && positions.Max(p=>Vector2.Distance(new(p.X,p.Y),new(home.X,home.Y)))>.3f,
            "actual original3497 changed World positions while a canonical Player was nearby");
        check(cycles.Length>=2 && actions.Count(a=>a.GetProperty("Kind").GetUInt16()==1&&a.GetProperty("Status").GetUInt16()==1)>=3 &&
            actions.All(a=>a.GetProperty("Kind").GetUInt16()==1) && phases.All(s=>s.GetProperty("roaming").GetProperty("idle_skill_goal_result").GetByte()==3),
            "same full life executed repeated original roaming cycles through World Move receipts, without SetTarget or Basic");
        check(phases.Where(s=>s.GetProperty("roaming").GetProperty("cycle").GetUInt64()>0).All(s=>{
            var r=s.GetProperty("roaming");
            return BitConverter.SingleToUInt32Bits(r.GetProperty("run_urgency").GetSingle())==0x3ecccccd &&
                r.GetProperty("speed_column").GetByte()==1;
        }),"original idle run0 selects Walk rather than attack run2/Sprint");
        var appliedPositions=actions.Where(a=>a.GetProperty("Kind").GetUInt16()==1&&a.GetProperty("Status").GetUInt16()==1)
            .OrderBy(a=>a.GetProperty("Sequence").GetUInt64()).Select(a=>{
                var p=a.GetProperty("WorldPosition");return new Vector3(p[0].GetSingle(),p[1].GetSingle(),p[2].GetSingle());
            }).ToArray();
        var idleSteps=appliedPositions.Skip(1).Zip(appliedPositions,(current,previous)=>Vector3.Distance(current,previous)).ToArray();
        // Applied ACK positions are sampled from World after the original move.
        // .095 includes a5mm quantization allowance at this WORLD coordinate;
        // this confirms the existing World-authoritative .09m Walk-step bound.
        check(idleSteps.Length>=3&&idleSteps.All(d=>d<=.095f)&&idleSteps.Any(d=>d>.05f),
            "World confirms original3497 Walk steps before canonical Damage activates combat");
        Dictionary<string,object?>? reactive=null;
        if(Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REACTIVE_ROAMING3497")=="1")
            reactive=await ObserveReactive3497Async(output,backend,world,birth,view,player,playerLife,send,eof,token,check,
                ()=>(retarget ?? throw new InvalidOperationException("second canonical session absent")).ContinueAsync()).ConfigureAwait(false);
        await eof().ConfigureAwait(false);
        check(backend.Registry.PlayerSessionCount==0 && !backend.Directory.TryGetLive(playerLife.Assignment.Endpoint,playerLife.ObjId,out _),
            "nearby canonical EOF releases its exact Player life without retiring the other NPC");
        Task? retirement=null;
        WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life &&
                npc.CurrentTarget==null&&npc.CurrentAggroTarget==null&&npc.AggroTable.IsEmpty,
                "roaming3497 retains no relationship after the Player's actual EOF");
            retirement=backend.Owner.RetireNpcAsync(backend.Owner.Ticket,npc,birth.Life);
        });
        await (retirement??throw new InvalidOperationException("roaming retirement absent")).WaitAsync(token).ConfigureAwait(false);
        // A Work Task completes before RunQueueAsync clears its processing
        // flag. Join the existing FIFO/action drain before requiring Pending0.
        await backend.Owner.DrainAsync().WaitAsync(token).ConfigureAwait(false);
        var receipt=await backend.Worker.WaitForEventAsync("actor",0,token,e=>e.TryGetProperty("actor",out var a)&&
            a.TryGetProperty("HasReceipt",out var h)&&h.GetBoolean()&&
            a.GetProperty("Receipt").GetProperty("Operation").GetUInt16()==4&&
            a.GetProperty("Receipt").GetProperty("Status").GetUInt16()==1&&
            a.GetProperty("Receipt").GetProperty("ID").GetUInt32()==birth.ObjId&&
            a.GetProperty("Receipt").GetProperty("Token").GetUInt64()==birth.Life.Token).ConfigureAwait(false);
        WorldMutationGate.Run(world,()=>{
            var remaining=backend.Owner.Summary;
            var stillOwned=backend.Owner.TryGetNpc(birth.ObjId,out _,out _);
            var worldPresent=world.GetBaseUnit(birth.ObjId)!=null;
            var directoryPresent=backend.Directory.TryGetLive(birth.Life.Assignment.Endpoint,birth.ObjId,out _);
            File.WriteAllText(Path.Combine(output,"retirement-after-drain.json"),JsonSerializer.Serialize(
                new{remaining,stillOwned,worldPresent,directoryPresent,worker_exited=backend.Worker.HasExited},Json));
            check(!stillOwned&&!worldPresent&&!directoryPresent&&remaining is {Births:1,Live:1,Pending:0}&&!backend.Worker.HasExited,
                "exact roaming retirement leaves the original guard owner/worker alive with no orphan NPC");
        });
        var result=new Dictionary<string,object?>{["passed"]=true,["NPC_life"]=birth.Life,["Player_life"]=playerLife,
            ["World_samples"]=samples,["phases"]=phases,["action_receipts"]=actions,["cycle_ids"]=cycles,["nearest_Player_m"]=nearest,
            ["idle_applied_World_step_distances_m"]=idleSteps,["idle_source_Walk_mps"]=1.8f,
            ["reactive_combat"]=reactive,["exact_NPC_RETIRE_ACK"]=receipt,["retirement_joined"]=true,["Player_EOF_joined"]=true,
            ["manual_NPC_pose_HP_target_or_skill"]=false,["full_AI13_reactive_combat_or_native_scheduler_parity"]=false};
        File.WriteAllText(Path.Combine(output,"roaming3497.json"),JsonSerializer.Serialize(result,Json));
        return result;
    }
}
