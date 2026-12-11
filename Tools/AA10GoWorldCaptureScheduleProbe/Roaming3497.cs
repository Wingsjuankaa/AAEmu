#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Relay.GoActors;

static partial class ApplicationBootstrap
{
    static Task<Dictionary<string,object?>> RunRoamingDeathRespawnCharacterAsync(string output, Server game,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth original, HostedWorkerView view,
        CancellationToken token, Action<bool,string> check)
        => RunOriginalSingletonDeathRespawnCharacterAsync(output,game,backend,world,original,view,token,check,3497);

    static async Task<Dictionary<string,object?>> RunOriginalSingletonDeathRespawnCharacterAsync(string output, Server game,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth original, HostedWorkerView view,
        CancellationToken token, Action<bool,string> check,uint templateId,HoldLifecycleAttempt? holdAttempt=null)
    {
        check(templateId is 3497 or 3484 or 10584 or 7669,"only source-qualified original singleton lifecycle representatives");
        var armedNone=templateId==10584;
        var crossarm=templateId==7669;
        var hold=templateId is 3484 or 10584 or 7669;var slot=templateId is 3484 or 7669?2:1;var delayMs=crossarm?56000L:armedNone?54000L:hold?45000L:50000L;
        var requestedLevel=armedNone||crossarm?(byte)7:hold?(byte)5:CanonicalCharacterSession.RoamingLifecycleLevel;
        var deadlineKey=$"original{delayMs/1000}s_deadline_verified";
        check(hold==(holdAttempt!=null)&&(!hold||holdAttempt!.Number is 0 or 1),
            "AI15 lifecycle has at most two explicit ordinary Player attempts; roaming remains its original single cohort");
        var routePath=crossarm?"/hold-crossarm-route.json":armedNone?"/hold-armed-no-posture-route.json":hold?"/hold-position-route.json":"/roaming-route3497.json";
        using var witness=JsonDocument.Parse(File.ReadAllBytes(routePath));
        if(hold)check(witness.RootElement.GetProperty("OriginalRespawnDelaySeconds").GetSingle()==delayMs/1000,
            "selected original spawner witness retains its fixed source interval");
        var folder=hold?Path.Combine(output,"hold-death-respawn","attempt-"+holdAttempt!.Number):Path.Combine(output,"roaming-death-respawn"); Directory.CreateDirectory(folder);
        var start=view.Events.Length;
        Npc oldNpc=null!; Vector2 entry=default;
        Vector3 initialPosition=default,initialRotation=default;
        Npc replacementNpc=null!; GoZoneBackendHostBirth replacementBirth=default; DateTime corpseDeadline=default;
        WorldMutationGate.Run(world,()=>{
            check(Enumerable.Range(0,backend.Plan.InitialNpcSlots).All(i=>backend.Plan.IsDeathRespawnSlot(i)==(i==slot))&&
                backend.Owner.TryGetNpc(original.ObjId,out oldNpc,out var life)&&life==original.Life&&oldNpc.TemplateId==templateId&&oldNpc.Hp>0,
                "only the exact original singleton slot enables automatic population");
            var p=oldNpc.Transform.World.Position; entry=new(p.X+1,p.Y);
            var r=oldNpc.Transform.World.Rotation;initialPosition=new(p.X,p.Y,p.Z);initialRotation=new(r.X,r.Y,r.Z);
            if(hold){var point=witness.RootElement.GetProperty("PlayerStart");entry=new(point[0].GetSingle(),point[1].GetSingle());
                initialPosition=holdAttempt!.InitialPosition;initialRotation=holdAttempt.InitialRotation;
                check(GoSceneHoldPositionTemplateGuard.Matches(oldNpc)&&(armedNone?
                    oldNpc.AnimActionId==0&&oldNpc.ModelPostureType==ModelPostureType.None:oldNpc.GameDefaultPostureActiveLab),
                    "original AI15 begins in its unchanged authored/absent posture");}
        });
        var cohort=new CanonicalCharacterSession.Cohort(0,0,hold?0x7f000009u+(uint)holdAttempt!.Number:0x7f000007u,hold?"Holddeath"+holdAttempt!.Number:"Roamdeath",entry,
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(routePath))).ToLowerInvariant(),
            witness.RootElement.GetProperty("StaticSceneSHA").GetString()!,false,
            (_,_)=>Task.CompletedTask,()=>Task.CompletedTask,()=>Task.CompletedTask,0)
        {
            RequestedLevel=requestedLevel, EventStart=start,
            EntryControlScope=$"original Character.Create{requestedLevel} and CS Basic2 combat death, original{delayMs/1000}s singleton population, fresh NPC life, unchanged corpse deadline and EOF/SQL; no NPC HP/death setter or GM command",
            EntryControlWithInput=async(player,playerLife,send,eof)=>{
                var facts=new Dictionary<string,object?>{["passed"]=false,["NPC_A"]=original,
                    ["Player_life"]=playerLife,["NPC_template_id"]=templateId,["manual_NPC_pose_HP_target_or_DoDie"]=false,["GM_command_used"]=false};
                void Save()=>File.WriteAllText(Path.Combine(folder,"lifecycle.json"),JsonSerializer.Serialize(facts,Json));
                async Task Wait(Func<bool> ready,string label,int seconds=60)
                {
                    var clock=Stopwatch.StartNew();
                    while(!ready()){
                        token.ThrowIfCancellationRequested();
                        if(backend.Worker.HasExited){facts["worker_failure"]=backend.Worker.StderrTail;facts["owner_at_failure"]=backend.Owner.Summary;Save();throw new IOException("Worker exited awaiting "+label+": "+backend.Worker.StderrTail);}
                        if(clock.Elapsed.TotalSeconds>seconds){
                            facts["timeout"]=label;
                            WorldMutationGate.Run(world,()=>facts["timeout_world"]=new{
                                NPC_HP=oldNpc.Hp,Player_HP=player.Hp,oldNpc.GameActorLifeEnded,
                                NPC_current_target=oldNpc.CurrentTarget?.ObjId,NPC_aggro_target=oldNpc.CurrentAggroTarget?.ObjId,
                                oldNpc.GameDefaultPostureActiveLab,oldNpc.IsInBattle,
                                NPC_distance_to_Player=oldNpc.GetDistanceTo(player,true),elapsed_seconds=clock.Elapsed.TotalSeconds});
                            Save();throw new TimeoutException(label);
                        }
                        await Task.Delay(25,token).ConfigureAwait(false);
                    }
                }
                bool Read(Func<bool> action){var result=false;WorldMutationGate.Run(world,()=>result=action());return result;}
                await Wait(()=>Read(()=>oldNpc.Hp>0&&player.Hp>0&&oldNpc.GetDistanceTo(player,true)<=3&&player.CanAttack(oldNpc)),"original canonical attack range").ConfigureAwait(false);
                Character? expiredTagger=null;
                long expiredExperience=0;byte expiredLevel=0;
                Read(()=>{var tagger=oldNpc.CharacterTagging.Tagger;
                    if(tagger!=null&&(tagger.GameActorLifeUnavailable||!ReferenceEquals(tagger.Connection?.ActiveChar,tagger))){expiredTagger=tagger;expiredExperience=tagger.Experience;expiredLevel=tagger.Level;
                        facts["expired_tagger_before_combat"]=new{tagger.ObjId,tagger.Id,tagger.Experience,tagger.Level,tagger.GameActorLifeEnded,connection_still_binds_exact_Character=ReferenceEquals(tagger.Connection?.ActiveChar,tagger),
                            distinct_from_current_Character=!ReferenceEquals(tagger,player),same_reused_ObjId=tagger.ObjId==player.ObjId};}
                    return true;});
                facts["before"]=new{NPC_HP=oldNpc.Hp,oldNpc.Level,Player_HP=player.Hp,Player_Level=player.Level,player.AccessLevel};Save();
                var target=await send(CSOffsets.CSChangeTargetPacket,new PacketStream().WriteBc(original.ObjId)).ConfigureAwait(false);
                var attack=await send(CSOffsets.CSStartSkillPacket,new PacketStream().Write((uint)2).Write((byte)0).WriteBc(player.ObjId)
                    .Write((byte)0).WriteBc(original.ObjId).Write((byte)0).Write((byte)0)).ConfigureAwait(false);
                facts["original_CS_combat"]=new{target,attack,skill_id=2};
                // Original combat can still be progressing at60s (actual3484:
                // NPC113HP, Player328HP). This is only an observer deadline;
                // retain original skills, damage, stats and AI scheduling.
                await Wait(()=>Read(()=>(oldNpc.Hp==0&&backend.Owner.HasClaimedNpcCorpse(original.Life))||(hold&&player.Hp==0)),
                    "original Basic2 kills A and claims its corpse",seconds:hold?180:60).ConfigureAwait(false);
                if(hold&&Read(()=>player.Hp==0&&oldNpc.Hp>0))
                {
                    check(Read(()=>backend.Owner.TryGetNpc(original.ObjId,out var current,out var currentLife)&&
                        ReferenceEquals(current,oldNpc)&&currentLife==original.Life),"defeated Player leaves the same live original NPC, never a new controlled birth");
                    facts["Player_defeated"]=true;facts["NPC_survived_Player"]=true;
                    Read(()=>{facts["defeated_Player_HP"]=player.Hp;facts["surviving_NPC_HP"]=oldNpc.Hp;return true;});
                    await eof().ConfigureAwait(false);facts["Player_EOF_joined"]=true;facts["passed"]=true;Save();return facts;
                }
                await send(CSOffsets.CSChangeTargetPacket,new PacketStream().WriteBc(0u)).ConfigureAwait(false);
                if(expiredTagger!=null){
                    check(Read(()=>!ReferenceEquals(expiredTagger.Connection?.ActiveChar,expiredTagger)&&expiredTagger.Experience==expiredExperience&&expiredTagger.Level==expiredLevel),
                        "retired original tagger cannot receive XP/level mutations through a reused object id");
                    facts["expired_tagger_reward_mutation_rejected"]=true;Save();
                }
                var corpse=backend.Owner.GetCorpseSnapshots().Single(c=>c.Life==original.Life);
                var deadline=oldNpc.Despawn;
                facts["completed_Game_death"]=corpse;facts["original_corpse_deadline"]=deadline;Save();
                Read(()=>{var posture=new PacketStream();Unit.ModelPosture(posture,oldNpc,oldNpc.AnimActionId,oldNpc.GameDefaultPostureActiveLab);
                    facts["original_corpse_posture"]=new{oldNpc.AnimActionId,oldNpc.ModelPostureType,oldNpc.GameDefaultPostureActiveLab,
                        body_hex=Convert.ToHexString(posture.GetBytes()).ToLowerInvariant(),forced_None=false};return true;});Save();
                GoZoneBackendHostBirth replacement;
                try { replacement=await backend.WaitForAutomaticNpcBirthAsync(slot,original,token).ConfigureAwait(false); }
                catch { facts["owner_at_birth_failure"]=backend.Owner.Summary; facts["corpse_at_birth_failure"]=backend.Owner.CorpseSummary; Save(); throw; }
                facts["observed_replacement"]=replacement;Save();
                // SnapshotSHA256 hashes the original spawn body, not a life counter.
                // Reusing an ObjId with identical source bytes may retain that hash;
                // freshness is the full life token and Go generation. The host already
                // verifies the exact snapshot against the current World/Go binding.
                check(replacement.Life!=original.Life&&replacement.Life.Token!=original.Life.Token&&replacement.Life.SnapshotSha256!=default&&
                    replacement.ActorRef.GetProperty("Generation").GetUInt64()!=original.ActorRef.GetProperty("Generation").GetUInt64(),
                    "roaming replacement has a fresh full life without an explicit birth control");
                await Wait(()=>view.Events.Skip(start).Any(e=>e.TryGetProperty("population",out var p)&&p.ValueKind==JsonValueKind.Object&&
                    Probe.SameCanonicalGoRef(p.GetProperty("actor_ref"),original.ActorRef)&&p.GetProperty("event").GetString()=="respawn_requested"),
                    "read-only Tool observer catches the exact original-life respawn event",10).ConfigureAwait(false);
                var populations=view.Events.Skip(start).Where(e=>e.TryGetProperty("population",out var p)&&p.ValueKind==JsonValueKind.Object&&
                    Probe.SameCanonicalGoRef(p.GetProperty("actor_ref"),original.ActorRef)).Select(e=>e.GetProperty("population").Clone()).ToArray();
                var release=populations.Single(p=>p.GetProperty("event").GetString()=="death_release");
                var request=populations.Single(p=>p.GetProperty("event").GetString()=="respawn_requested");
                check(release.GetProperty("due_mono_ms").GetInt64()-release.GetProperty("death_mono_ms").GetInt64()==delayMs&&
                    request.GetProperty("due_mono_ms").GetInt64()==release.GetProperty("due_mono_ms").GetInt64()&&
                    request.GetProperty("actual_mono_ms").GetInt64()>=request.GetProperty("due_mono_ms").GetInt64(),
                    "singleton birth uses its original interval from first committed dead H4, without resetting on RETIRE");
                Npc fresh=null!;
                check(Read(()=>backend.Owner.TryGetNpc(replacement.ObjId,out fresh,out var life)&&life==replacement.Life&&
                    !ReferenceEquals(fresh,oldNpc)&&fresh.TemplateId==templateId&&fresh.Hp>0&&fresh.CurrentTarget==null&&fresh.CurrentAggroTarget==null&&fresh.AggroTable.IsEmpty&&
                    oldNpc.Despawn==deadline&&player.Hp>0&&player.IsInAggroListOf.Values.All(n=>!ReferenceEquals(n,oldNpc))),
                    "fresh roaming life starts without old target/credit while corpse timing and Player remain original");
                facts["NPC_B"]=replacement;facts["population"]=populations;
                facts[deadlineKey]=true;Save();
                await Wait(()=>view.Events.Skip(start).Any(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
                    Probe.SameCanonicalGoRef(s.GetProperty("NPC"),replacement.ActorRef)&&
                    (hold?s.GetProperty("phase").GetString()=="hold_wait"&&(armedNone?
                        !s.GetProperty("hold_position").GetProperty("default_posture_defined").GetBoolean()&&
                        s.GetProperty("hold_position").GetProperty("posture_known").GetBoolean()&&!s.GetProperty("hold_position").GetProperty("posture_enabled").GetBoolean():
                        s.GetProperty("hold_position").GetProperty("posture_enabled").GetBoolean()):
                        s.TryGetProperty("roaming",out var r)&&r.GetProperty("cycle").GetUInt64()>0)),
                    "fresh life starts its own original idle controller").ConfigureAwait(false);
                if(hold)check(Read(()=>{
                    var p=fresh.Transform.World.Position;var r=fresh.Transform.World.Rotation;
                    return GoSceneHoldPositionTemplateGuard.Matches(fresh)&&(armedNone?
                        fresh.AnimActionId==0&&fresh.ModelPostureType==ModelPostureType.None:fresh.GameDefaultPostureActiveLab)&&!fresh.IsInBattle&&
                        Vector3.Distance(new(p.X,p.Y,p.Z),initialPosition)<.01f&&
                        Math.Abs(Math.IEEERemainder(r.Z-initialRotation.Z,2*Math.PI))<Math.PI/64+.001;
                }),"AI15 fresh life restores its own source home/direction and active posture without old combat state");
                if(crossarm)Read(()=>{var posture=new PacketStream();Unit.ModelPosture(posture,fresh,fresh.AnimActionId,fresh.GameDefaultPostureActiveLab);
                    facts["fresh_original_posture"]=new{fresh.AnimActionId,fresh.ModelPostureType,fresh.GameDefaultPostureActiveLab,body_hex=Convert.ToHexString(posture.GetBytes()).ToLowerInvariant()};return true;});
                await eof().ConfigureAwait(false);
                replacementNpc=fresh; replacementBirth=replacement; corpseDeadline=deadline;
                facts[hold?"fresh_hold_state":"fresh_roaming_cycle"]=true;facts["Player_EOF_joined"]=true;
                facts["natural_corpse_expiry"]=false;facts["exact_B_retirement_joined"]=false;
                facts["passed"]=true;Save();return facts;
            }
        };
        var session=await CanonicalCharacterSession.RunAsync(folder,game,backend,world,original,token,check,view,
            routePath,cohort).ConfigureAwait(false);
        var control=(Dictionary<string,object?>)session["entry_control"]!;
        if(hold&&control.TryGetValue("Player_defeated",out var defeated)&&defeated is true)
            return session; // Canonical EOF/SQL has joined; the bounded wrapper admits the next fresh Player.
        var playerLife=(GoWorldDirectLifeHandle)control["Player_life"]!;
        var attack=JsonSerializer.SerializeToElement(control["original_CS_combat"],Json).GetProperty("attack").GetInt64();
        var fired=JsonSerializer.SerializeToElement(session["Game_frames"],Json).EnumerateArray().Where(frame=>{
            if(frame.GetProperty("Direction").GetString()!="S2C"||frame.GetProperty("Level").GetByte()!=1||
                frame.GetProperty("Opcode").GetUInt16()!=SCOffsets.SCSkillFiredPacket||frame.GetProperty("Sequence").GetInt64()<=attack)return false;
            var body=new PacketStream(Convert.FromHexString(frame.GetProperty("Hex").GetString()!)[8..]);
            return body.ReadUInt16()>0&&body.ReadByte()==0&&body.ReadBc()==playerLife.ObjId&&body.ReadByte()==0&&body.ReadBc()==original.ObjId;
        }).Select(frame=>frame.Clone()).ToArray();
        check(fired.Length>0,"original Basic2 fired over Game TCP for the exact killing Player/A pair");
        control["original_SC_Fired"]=fired;
        if(armedNone){var postureAcks=view.Events.Skip(start).Where(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object&&
                (MatchesObservedNpcActionLife(a,original)||MatchesObservedNpcActionLife(a,replacementBirth))&&
                a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.DefaultPosture).ToArray();
            check(postureAcks.Length==0,"None lifecycle does not invent a posture action for either exact life");
            control["posture_action_ACKs"]=postureAcks;control["fresh_None_posture"]=true;
            control["Game_private_posture_marker_not_assigned_or_compared_to_Go"]=true;}
        // Complete common Player RETIRE/SQL checks before the long original
        // loot deadline can evict their receipts from the production ring.
        // The Tool trace ends here, not the productive capture/World/worker.
        await view.StopReadOnlyRingAsync().ConfigureAwait(false);
        control["Tool_trace_ended_before_natural_expiry"]=true;
        var expiryWatch=Stopwatch.StartNew();
        while(true)
        {
            token.ThrowIfCancellationRequested();
            if(backend.Worker.HasExited||backend.Owner.Summary.Revoking)throw new IOException("Owner failed during original corpse expiry");
            var expired=false;
            WorldMutationGate.Run(world,()=>expired=oldNpc.GameActorLifeEnded&&!ReferenceEquals(world.GetBaseUnit(original.ObjId),oldNpc)&&
                !backend.Owner.HasClaimedNpcCorpse(original.Life));
            if(expired)break;
            if(expiryWatch.Elapsed>TimeSpan.FromSeconds(400))throw new TimeoutException("Original corpse expiry");
            await Task.Delay(100,token).ConfigureAwait(false);
        }
        check(oldNpc.Despawn==corpseDeadline,"original corpse deadline was never rewritten");
        control["natural_corpse_expiry"]=true;
        // Keep B alive through expiry; retiring it earlier would legitimately
        // schedule another original population birth during the long wait.
        Task? retirement=null;
        WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(replacementBirth.ObjId,out var npc,out var life)&&
                ReferenceEquals(npc,replacementNpc)&&life==replacementBirth.Life,"B retains its exact life through A's original expiry");
            retirement=backend.Owner.RetireNpcAsync(backend.Owner.Ticket,replacementNpc,replacementBirth.Life);
        });
        await retirement!.WaitAsync(token).ConfigureAwait(false);
        await backend.Owner.DrainAsync().WaitAsync(token).ConfigureAwait(false);
        WorldMutationGate.Run(world,()=>check(!backend.Owner.TryGetNpc(replacementBirth.ObjId,out _,out _)&&
            !ReferenceEquals(world.GetBaseUnit(replacementBirth.ObjId),replacementNpc)&&backend.Registry.PlayerSessionCount==0,
            "exact B retirement and canonical EOF leave no relationship or Player lease"));
        control["exact_B_retirement_joined"]=true;
        File.WriteAllText(Path.Combine(folder,"lifecycle.json"),JsonSerializer.Serialize(control,Json));
        File.WriteAllText(Path.Combine(folder,"canonical-character-session.json"),JsonSerializer.Serialize(session,Json));
        return session;
    }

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
        await using var retarget=Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REACTIVE_ROAMING3497")=="1"&&
            Environment.GetEnvironmentVariable("AAEMU_ZONEGO_FOCUS_SCENARIO")!="reactive-roaming"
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
                retarget==null ? null : ()=>retarget.ContinueAsync()).ConfigureAwait(false);
        await eof().ConfigureAwait(false);
        check(backend.Registry.PlayerSessionCount==0 && !backend.Directory.TryGetLive(playerLife.Assignment.Endpoint,playerLife.ObjId,out _),
            "nearby canonical EOF releases its exact Player life without retiring the other NPC");
        var retainForDeath=Environment.GetEnvironmentVariable("AAEMU_ZONEGO_ROAMING_DEATH_RESPAWN")=="1";
        JsonElement receipt=default;
        if(!retainForDeath)
        {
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
        receipt=await backend.Worker.WaitForEventAsync("actor",0,token,e=>e.TryGetProperty("actor",out var a)&&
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
        }
        var result=new Dictionary<string,object?>{["passed"]=true,["NPC_life"]=birth.Life,["Player_life"]=playerLife,
            ["World_samples"]=samples,["phases"]=phases,["action_receipts"]=actions,["cycle_ids"]=cycles,["nearest_Player_m"]=nearest,
            ["idle_applied_World_step_distances_m"]=idleSteps,["idle_source_Walk_mps"]=1.8f,
            ["reactive_combat"]=reactive,["exact_NPC_RETIRE_ACK"]=retainForDeath ? null : receipt,["retirement_joined"]=!retainForDeath,["retained_for_original_combat_death"]=retainForDeath,["Player_EOF_joined"]=true,
            ["manual_NPC_pose_HP_target_or_skill"]=false,["full_AI13_reactive_combat_or_native_scheduler_parity"]=false};
        File.WriteAllText(Path.Combine(output,"roaming3497.json"),JsonSerializer.Serialize(result,Json));
        return result;
    }
}
