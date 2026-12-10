#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Relay.GoActors;

static partial class ApplicationBootstrap
{
    sealed class Reactive3497RetargetRun : IAsyncDisposable
    {
        readonly CancellationTokenSource stop;
        readonly TaskCompletionSource ready=new(TaskCreationOptions.RunContinuationsAsynchronously);
        readonly TaskCompletionSource begin=new(TaskCreationOptions.RunContinuationsAsynchronously);
        readonly Task<Dictionary<string,object?>> run;
        internal Task Ready=>ready.Task;
        internal Reactive3497RetargetRun(string output,Server game,GoZoneBackendHost backend,WorldInstance world,
            GoZoneBackendHostBirth birth,HostedWorkerView view,Character first,GoWorldDirectLifeHandle life,
            Func<ushort,PacketStream,Task<long>> firstSend,CancellationToken token,Action<bool,string> check)
        {
            stop=CancellationTokenSource.CreateLinkedTokenSource(token);
            run=Run();
            async Task<Dictionary<string,object?>> Run()
            {
                try{return await ObserveReactive3497RetargetAsync(output,game,backend,world,birth,view,first,life,
                    firstSend,stop.Token,check,begin.Task,ready).ConfigureAwait(false);}
                catch(Exception e){ready.TrySetException(e);throw;}
            }
        }
        internal Task<Dictionary<string,object?>> ContinueAsync(){begin.TrySetResult();return run;}
        public async ValueTask DisposeAsync()
        {
            stop.Cancel();
            try{await run.ConfigureAwait(false);}
            catch(OperationCanceledException) when(stop.IsCancellationRequested){}
            catch(AggregateException e) when(stop.IsCancellationRequested &&
                e.Flatten().InnerExceptions.All(inner=>inner is OperationCanceledException)){}
            finally{stop.Dispose();}
        }
    }

    // A second real canonical session joins the same existing encounter. All
    // hostility/damage inputs use its original CS handlers; no credit/HP setter.
    static async Task<Dictionary<string,object?>> ObserveReactive3497RetargetAsync(string output,Server game,
        GoZoneBackendHost backend,WorldInstance world,GoZoneBackendHostBirth birth,HostedWorkerView view,
        Character first,GoWorldDirectLifeHandle firstLife,Func<ushort,PacketStream,Task<long>> firstSend,
        CancellationToken token,Action<bool,string> check,
        Task beginControl,TaskCompletionSource ready)
    {
        var result=new Dictionary<string,object?>{["passed"]=false,["first_life"]=firstLife,
            ["NPC_life"]=birth.Life,["manual_HP_pose_target_credit_or_skill_assignment"]=false};
        void Save()=>File.WriteAllText(Path.Combine(output,"reactive3497-retarget.json"),JsonSerializer.Serialize(result,Json));
        T Read<T>(Func<Npc,T> action)
        {
            T value=default!;
            WorldMutationGate.Run(world,()=>{
                check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life&&
                    ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc)&&npc.Hp>0,"two-source control retains exact original3497 life");
                value=action(npc);
            });return value;
        }
        async Task Wait(Func<bool> ready,string label)
        {
            var clock=Stopwatch.StartNew();
            while(!ready())
            {
                token.ThrowIfCancellationRequested();
                if(clock.Elapsed>TimeSpan.FromSeconds(45)){result["timeout"]=label;Save();throw new TimeoutException(label);}
                await Task.Delay(50,token).ConfigureAwait(false);
            }
        }
        JsonElement[] Scenes(int start=0)=>view.Events.Skip(start).Where(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
            Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)).Select(e=>e.GetProperty("scene").Clone()).ToArray();
        static bool TargetIs(JsonElement scene,GoWorldDirectLifeHandle life)
        {
            var t=scene.GetProperty("Target");
            return t.GetProperty("ID").GetUInt32()==life.ObjId&&t.GetProperty("WorldToken").GetUInt64()==life.Token&&
                t.GetProperty("Kind").GetByte()==(byte)life.Kind&&t.GetProperty("Epoch").GetUInt64()==life.Assignment.Epoch&&
                t.GetProperty("InstanceID").GetUInt32()==life.Assignment.Endpoint.InstanceId;
        }
        var goal=Read(npc=>{
            check(backend.Registry.PlayerSessionCount==1&&first.Hp>0&&npc.AggroTable.IsEmpty,
                "second canonical entry precedes all provocation and retains original protection durations");
            var p=first.Transform.World.Position;return new Vector2(p.X,p.Y);
        });
        using var route=JsonDocument.Parse(File.ReadAllBytes("/roaming-route3497.json"));
        var cohort=new CanonicalCharacterSession.Cohort(0,1,0x7f000005,"Retargeter",goal,
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes("/roaming-route3497.json"))).ToLowerInvariant(),
            route.RootElement.GetProperty("StaticSceneSHA").GetString()!,false,
            (_,_)=>Task.CompletedTask,()=>Task.CompletedTask,()=>Task.CompletedTask,1)
        {
            EventStart=view.Events.Length,
            EntryControlScope="two concurrent canonical Players; certified Damage retarget, original Basic, first attention regained by original CS Damage, inactive source EOF and retained incumbent credit",
            EntryControlWithInput=async (second,secondLife,send,eof)=>{
                ready.TrySetResult();
                await beginControl.WaitAsync(token).ConfigureAwait(false);
                var initial=Read(npc=>{
                    check(backend.Registry.PlayerSessionCount==2&&ReferenceEquals(npc.CurrentTarget,first)&&
                        ReferenceEquals(npc.CurrentAggroTarget,first)&&!first.IsAutoAttack&&first.Hp>0&&npc.AggroTable.Count==1,
                        "first canonical source is acknowledged and both Players entered before its attack");
                    return (Row:npc.AggroTable[first.ObjId],Credit:npc.AggroTable[first.ObjId].GetComponents());
                });
                var initialScene=Scenes().Last(s=>TargetIs(s,firstLife)&&s.GetProperty("phase").GetString()=="chasing");
                var encounter=initialScene.GetProperty("encounter").GetUInt64();
                var completed=initialScene.GetProperty("completed_encounters").GetUInt64();
                var home=initialScene.GetProperty("encounter_home").Clone();
                result["encounter"]=encounter;result["completed_before"]=completed;result["encounter_home"]=home;
                result["first_credit_before"]=initial.Credit;Save();
                var secondStart=view.Events.Length;
                var initialHP=Read(_=>second.Hp);
                result["second_life"]=secondLife;
                await Wait(()=>Read(npc=>backend.Registry.PlayerSessionCount==2&&first.Hp>0&&second.Hp>0&&
                    second.Buffs.GetEffectFromBuffId(2423)==null&&npc.GetDistanceTo(second,true)<=3.5f&&second.CanAttack(npc)),
                    "unchanged second canonical entry immunity expires in real attack range").ConfigureAwait(false);
                result["CS_second_target"]=await send(CSOffsets.CSChangeTargetPacket,new PacketStream().WriteBc(birth.ObjId)).ConfigureAwait(false);
                var body=new PacketStream().Write((uint)2).Write((byte)0).WriteBc(second.ObjId)
                    .Write((byte)0).WriteBc(birth.ObjId).Write((byte)0).Write((byte)0);
                result["CS_second_attack"]=await send(CSOffsets.CSStartSkillPacket,body).ConfigureAwait(false);
                await Wait(()=>Read(npc=>{
                    check(first.Hp>0&&second.Hp>0,"both unchanged level1 Players remain alive while canonical Damage chooses attention");
                    return npc.AggroTable.Count==2&&npc.AggroTable.TryGetValue(first.ObjId,out var a)&&
                        ReferenceEquals(a,initial.Row)&&a.GetComponents().Damage>=initial.Credit.Damage&&
                        npc.AggroTable.TryGetValue(second.ObjId,out var b)&&ReferenceEquals(b.Owner,second)&&
                        b.GetComponents() is {Damage:>0,Heal:0,Direct:0}&&ReferenceEquals(npc.CurrentTarget,second)&&
                        ReferenceEquals(npc.CurrentAggroTarget,second)&&npc.IsInBattle;
                }),"original second-source Damage promotes World attention while both credits survive").ConfigureAwait(false);
                result["CS_second_selection_clear"]=await send(CSOffsets.CSChangeTargetPacket,new PacketStream().WriteBc(0u)).ConfigureAwait(false);
                await Wait(()=>Read(_=>second.CurrentTarget==null&&!second.IsAutoAttack&&second.AutoAttackTask==null&&second.SkillTask==null),"original second auto-attack and current skill finish").ConfigureAwait(false);
                await Wait(()=>Scenes().Any(s=>TargetIs(s,secondLife)&&s.GetProperty("phase").GetString()=="chasing"),
                    "Go records second attention only after World SetTarget receipt").ConfigureAwait(false);
                await Wait(()=>Read(npc=>{
                    var report=backend.Owner.LastSceneSkill;
                    return report.Available&&report.Caster==new GoWorldThreatLife(birth.Life.Token,birth.Life.ObjId,birth.Life.Kind,birth.Life.SnapshotSha256)&&report.Target==new GoWorldThreatLife(secondLife.Token,secondLife.ObjId,secondLife.Kind,secondLife.SnapshotSha256)&&
                        report.Outcome.UseAccepted&&report.Outcome.BodyEntered&&report.Outcome.Error.Length==0&&second.Hp<initialHP&&second.Hp>0;
                }),"original NPC Basic actually damages the second exact Player after retarget").ConfigureAwait(false);
                var retained=Read(npc=>{
                    var a=npc.AggroTable[first.ObjId];var b=npc.AggroTable[second.ObjId];
                    check(ReferenceEquals(a,initial.Row)&&ReferenceEquals(a.Owner,first)&&ReferenceEquals(b.Owner,second),
                        "retarget retained the original Aggro objects for both Players");
                    result["first_credit_while_second_targeted"]=a.GetComponents();result["second_credit_while_targeted"]=b.GetComponents();
                    result["second_HP_after_original_Basic"]=second.Hp;
                    return a.GetComponents();
                });
                await Wait(()=>view.Events.Skip(secondStart).Any(e=>{
                    if(!e.TryGetProperty("actor",out var a)||a.ValueKind!=JsonValueKind.Object||
                        !a.TryGetProperty("HasWorldFacts",out var h)||!h.GetBoolean()||
                        !a.TryGetProperty("Actor",out var av)||!Probe.SameCanonicalGoRef(av.GetProperty("Ref"),birth.ActorRef)||
                        !a.TryGetProperty("WorldThreatOwner",out var stored)||!stored.GetProperty("HasNativeQualification").GetBoolean())return false;
                    var rows=stored.GetProperty("Rows");if(rows.GetArrayLength()!=2)return false;
                    bool Has(GoWorldDirectLifeHandle life)=>rows.EnumerateArray().Any(row=>
                        row.GetProperty("Source").GetProperty("ID").GetUInt32()==life.ObjId&&
                        row.GetProperty("Source").GetProperty("Token").GetUInt64()==life.Token);
                    if(!Has(firstLife)||!Has(secondLife))return false;
                    var bytes=stored.GetProperty("GameEvidence").GetBytesFromBase64();
                    for(var i=0;i<2;i++)if(GoWorldThreatFactsProtocolWire.DecodeGameEvidenceSlot(bytes.AsSpan(i*248,248),true) is not
                        {NativeIdentityDamage:true,UnmodifiedDamageHistory:true})return false;
                    result["two_source_Go_snapshot"]=stored.Clone();return true;
                }),"both exact-life cumulative certificates reach the existing Go owner table").ConfigureAwait(false);
                // Reuse the FIRST real TCP peer: its ordinary Damage must win
                // attention while B is still live. No SetTarget/credit setter.
                var secondCredit=Read(npc=>(Row:npc.AggroTable[second.ObjId],Components:npc.AggroTable[second.ObjId].GetComponents()));
                var reacquireStart=view.Events.Length;
                result["CS_first_reselect"]=await firstSend(CSOffsets.CSChangeTargetPacket,new PacketStream().WriteBc(birth.ObjId)).ConfigureAwait(false);
                var firstBody=new PacketStream().Write((uint)2).Write((byte)0).WriteBc(first.ObjId)
                    .Write((byte)0).WriteBc(birth.ObjId).Write((byte)0).Write((byte)0);
                result["CS_first_attack_again"]=await firstSend(CSOffsets.CSStartSkillPacket,firstBody).ConfigureAwait(false);
                await Wait(()=>Read(npc=>{
                    check(first.Hp>0&&second.Hp>0&&backend.Registry.PlayerSessionCount==2,
                        "both canonical Players remain live while first Damage regains attention");
                    return npc.AggroTable.Count==2&&npc.AggroTable.TryGetValue(first.ObjId,out var a)&&ReferenceEquals(a,initial.Row)&&
                        a.GetComponents().Damage>initial.Credit.Damage&&npc.AggroTable.TryGetValue(second.ObjId,out var b)&&
                        ReferenceEquals(b,secondCredit.Row)&&b.GetComponents()==secondCredit.Components&&
                        ReferenceEquals(npc.CurrentTarget,first)&&ReferenceEquals(npc.CurrentAggroTarget,first)&&npc.IsInBattle;
                }),"original first Damage regains World attention without clearing the second credit").ConfigureAwait(false);
                result["CS_first_selection_clear_again"]=await firstSend(CSOffsets.CSChangeTargetPacket,new PacketStream().WriteBc(0u)).ConfigureAwait(false);
                await Wait(()=>Read(_=>first.CurrentTarget==null&&!first.IsAutoAttack&&first.AutoAttackTask==null&&first.SkillTask==null),
                    "original first auto-attack and skill finish before inactive EOF").ConfigureAwait(false);
                await Wait(()=>Scenes(reacquireStart).Any(s=>TargetIs(s,firstLife)&&s.GetProperty("phase").GetString()=="chasing"),
                    "fresh Go receipt confirms first attention before second EOF").ConfigureAwait(false);
                retained=Read(npc=>{
                    check(backend.Registry.PlayerSessionCount==2&&ReferenceEquals(npc.CurrentTarget,first)&&
                        ReferenceEquals(npc.CurrentAggroTarget,first)&&npc.AggroTable.Count==2&&
                        ReferenceEquals(npc.AggroTable[second.ObjId],secondCredit.Row)&&
                        npc.AggroTable[second.ObjId].GetComponents()==secondCredit.Components,
                        "second has exact live credit but no attention immediately before its EOF");
                    result["first_HP_before_second_EOF"]=first.Hp;
                    result["second_credit_before_inactive_EOF"]=secondCredit.Components;
                    return npc.AggroTable[first.ObjId].GetComponents();
                });
                result["first_credit_before_inactive_EOF"]=retained;
                result["first_attention_reacquired_before_EOF"]=true;
                result["Go_first_reacquisition"]=Scenes(reacquireStart).Last(s=>TargetIs(s,firstLife)&&s.GetProperty("phase").GetString()=="chasing");
                Save();
                var inactiveEofStart=view.Events.Length;
                await eof().ConfigureAwait(false);
                await Wait(()=>Read(npc=>backend.Registry.PlayerSessionCount==1&&first.Hp>0&&
                    npc.AggroTable.Count==1&&npc.AggroTable.TryGetValue(first.ObjId,out var a)&&ReferenceEquals(a,initial.Row)&&
                    a.GetComponents()==retained&&!npc.AggroTable.ContainsKey(secondLife.ObjId)&&
                    ReferenceEquals(npc.CurrentTarget,first)&&ReferenceEquals(npc.CurrentAggroTarget,first)&&npc.IsInBattle),
                    "inactive second EOF removes only its credit and preserves the surviving first full life").ConfigureAwait(false);
                await Wait(()=>view.Events.Skip(inactiveEofStart).Any(e=>{
                    if(!e.TryGetProperty("actor",out var a)||a.ValueKind!=JsonValueKind.Object||
                        !a.TryGetProperty("HasWorldFacts",out var h)||!h.GetBoolean()||
                        !a.TryGetProperty("Actor",out var av)||!Probe.SameCanonicalGoRef(av.GetProperty("Ref"),birth.ActorRef)||
                        !a.TryGetProperty("WorldThreatOwner",out var stored)||stored.GetProperty("OperationallyPruned").GetBoolean())return false;
                    var rows=stored.GetProperty("Rows");if(rows.GetArrayLength()!=1)return false;
                    var row=rows[0];var source=row.GetProperty("Source");
                    if(source.GetProperty("ID").GetUInt32()!=firstLife.ObjId||source.GetProperty("Token").GetUInt64()!=firstLife.Token||
                        row.GetProperty("Damage").GetInt32()!=retained.Damage||row.GetProperty("Heal").GetInt32()!=0||
                        row.GetProperty("Direct").GetInt32()!=0)return false;
                    result["Go_after_inactive_EOF"]=stored.Clone();return true;
                }),"fresh Go H3 after inactive EOF retains only the exact first credit").ConfigureAwait(false);
                var phases=Scenes().Where(s=>s.GetProperty("encounter").GetUInt64()==encounter).ToArray();
                check(phases.All(s=>s.GetProperty("encounter_home").GetRawText()==home.GetRawText()&&
                    s.GetProperty("completed_encounters").GetUInt64()==completed),
                    "all target changes preserve the same exact encounter home and ordinal");
                result["retarget_phases"]=phases.Where(s=>s.GetProperty("phase").GetString()=="retargeting"||
                    s.GetProperty("phase").GetString()=="chasing").ToArray();
                result["first_credit_after_second_EOF"]=retained;
                result["second_EOF_joined"]=true;result["surviving_first_target_confirmed"]=true;
                result["inactive_source_EOF"]=true;
                Save();return new Dictionary<string,object?>{["passed"]=true,["second_EOF_joined"]=true};
            }
        };
        var session=await CanonicalCharacterSession.RunAsync(Path.Combine(output,"retarget-player"),game,backend,world,birth,
            token,check,view,"/roaming-route3497.json",cohort).ConfigureAwait(false);
        check(session["passed"] is true,"second canonical session completes original SQL/EOF checks");
        result["second_canonical_session"]=session;result["passed"]=true;Save();return result;
    }
}
