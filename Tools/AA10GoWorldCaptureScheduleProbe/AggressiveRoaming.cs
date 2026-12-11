#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Relay.GoActors;

static partial class ApplicationBootstrap
{
    static async Task<Dictionary<string,object?>> RunAggressiveRoamingCharacterAsync(string output,Server game,
        GoZoneBackendHost root,WorldInstance world,HostedWorkerView view,CancellationToken token,Action<bool,string> check,Action<string>? mark=null)
    {
        using var inputs=JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-inputs.json"));
        using var witness=JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-route.json"));
        var source=inputs.RootElement;var route=witness.RootElement;
        check(source.GetProperty("schema").GetString()=="source-qualified-aggressive-solo-roaming-scene-v1" &&
            route.GetProperty("schema").GetString()=="source1598-original-roaming-ground-routes-v1" &&
            route.GetProperty("OriginalPlacementVerified").GetBoolean() && !route.GetProperty("ObservedActorsOrWorldEncounter").GetBoolean() &&
            route.GetProperty("accepted").GetInt32()==25,"aggressive source witness is explicit source-only preparation");
        var spawn=source.GetProperty("spawn");
        check(source.GetProperty("owner_zone_id").GetUInt32()==149 && spawn.GetProperty("template_id").GetUInt32()==1598 &&
            spawn.GetProperty("spawner_id").GetUInt32()==36554 && spawn.GetProperty("spawner_type").GetUInt32()==1574,
            "exact original1598/36554/type1574 owner149");
        var backend=root.ForZone(149);
        var mixed=backend.Plan.InitialNpcSlots==2;
        var descriptor=backend.Plan.InitialNpcSpawns[0];
        check(backend.Plan.InitialNpcSlots==(mixed?2:1) && descriptor.TemplateId==1598 && descriptor.SpawnerId==36554 && descriptor.SpawnerType==1574 &&
            descriptor.X==spawn.GetProperty("x").GetSingle() && descriptor.Y==spawn.GetProperty("y").GetSingle() &&
            descriptor.Z==spawn.GetProperty("z").GetSingle() && descriptor.Heading==spawn.GetProperty("heading").GetSingle() && descriptor.Scale==1,
            "productive host preserves the original point and one-Player source scope");
        var birth=await backend.RequestInitialNpcAsync(0,token).ConfigureAwait(false);
        WorldMutationGate.Run(world,()=>check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life) && life==birth.Life &&
            npc.Level==28 && GoSceneAggressiveRoamingTemplateGuard.Matches(npc),"actual factory preserves original aggressive NPC and weapon"));
        Dictionary<string,object?>? population=null;
        if(mixed)population=await ObserveOriginalSoloPopulationAsync(output,backend,world,birth,view,token,check,mark,aggressiveMixed:true).ConfigureAwait(false);
        var entry=route.GetProperty("PlayerEntryGoal");var folder=Path.Combine(output,"aggressive-roaming");Directory.CreateDirectory(folder);
        var eventStart=view.Events.Length;
        var cohort=new CanonicalCharacterSession.Cohort(0,0,0x7f000016,"Nearroamer",new(entry[0].GetSingle(),entry[1].GetSingle()),
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes("/solo-roaming-route.json"))).ToLowerInvariant(),
            route.GetProperty("StaticSceneSHA").GetString()!,false,(_,_)=>Task.CompletedTask,()=>Task.CompletedTask,()=>Task.CompletedTask,0)
        {
            RequestedLevel=28,EventStart=eventStart,
            EntryControlScope="original aggressive1598: current-level near acquisition before Damage, original World Basic, CS pursuit around retained geometry, return/EOFSQL/retirement; no native external-perception parity claim",
            EntryControlWithInput=(player,life,send,eof)=>ObserveAggressiveRoamingAsync(folder,backend,world,birth,view,player,life,route,eventStart,send,eof,token,check,mark)
        };
        var canonical=await CanonicalCharacterSession.RunAsync(folder,game,backend,world,birth,token,check,view,"/solo-roaming-route.json",cohort).ConfigureAwait(false);
        if(population!=null)canonical["original_population"]=population;
        return canonical;
    }

    static async Task<Dictionary<string,object?>> ObserveAggressiveRoamingAsync(string output,GoZoneBackendHost backend,WorldInstance world,
        GoZoneBackendHostBirth birth,HostedWorkerView view,Character player,GoWorldDirectLifeHandle playerLife,JsonElement route,int eventStart,
        Func<ushort,PacketStream,Task<long>> send,Func<Task> eof,CancellationToken token,Action<bool,string> check,Action<string>? mark)
    {
        var result=new Dictionary<string,object?>{["passed"]=false,["NPC_template_id"]=1598,["NPC_life"]=birth.Life,["Player_life"]=playerLife,
            ["manual_NPC_pose_HP_target_aggro_skill_or_level_assignment"]=false,["player_attack_skill_sent"]=false,
            ["native_external_perception_cache_parity"]=false};
        var samples=new List<object>();var inputs=new List<object>();var npcPositions=new List<Vector3>();var clock=Stopwatch.StartNew();
        void Save(){result["World_samples"]=samples;result["CS_movement"]=inputs;result["seconds"]=clock.Elapsed.TotalSeconds;
            File.WriteAllText(Path.Combine(output,"aggressive-roaming.json"),JsonSerializer.Serialize(result,Json));}
        T Read<T>(Func<Npc,T> read){T answer=default!;WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life) && life==birth.Life && ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc) &&
                GoSceneAggressiveRoamingTemplateGuard.Matches(npc),"aggressive observation retains exact original NPC life/source");answer=read(npc);});return answer;}
        static Vector3 Position(Npc npc){var p=npc.Transform.World.Position;return new(p.X,p.Y,p.Z);}
        var initialNpcHP=Read(n=>n.Hp);var initialPlayerHP=Read(_=>player.Hp);
        var npcWire=Probe.InputWireLife(birth.Life);var playerWire=Probe.InputWireLife(playerLife);
        GoZoneSceneSkillReport acceptedBasic=default;
        void CaptureBasic(){var report=backend.Owner.LastSceneSkill;
            if(report.Available&&report.Caster==npcWire&&report.Target==playerWire&&report.Outcome.UseAccepted&&
                report.Outcome.BodyEntered&&!report.Outcome.Cancelled&&report.Outcome.Error.Length==0)
                acceptedBasic=report;}
        bool HasAcceptedBasicReceipt()=>acceptedBasic.Available&&view.Events.Skip(eventStart).Any(e=>
            e.TryGetProperty("action_ack",out var a)&&a.GetProperty("Kind").GetUInt16()==5&&
            a.GetProperty("Status").GetUInt16()==1&&a.GetProperty("Effects").GetUInt16()==16&&
            a.GetProperty("Sequence").GetUInt64()==acceptedBasic.Sequence&&Probe.CombatJsonLife(a.GetProperty("Life"))==npcWire);
        check(Read(_=>player.Level==28 && player.AccessLevel==0 && player.Hp>0),"ordinary canonical original Character28; no GM fixture");
        void Sample(string phase){
            check(samples.Count<1024,"bounded aggressive World samples");
            samples.Add(Read(n=>{CaptureBasic();var p=Position(n);var c=player.Transform.World.Position;
                if(npcPositions.Count==0||npcPositions[^1]!=p)npcPositions.Add(p);
                return new{phase,seconds=clock.Elapsed.TotalSeconds,NPC_HP=n.Hp,Player_HP=player.Hp,
                    NPC_position=new[]{p.X,p.Y,p.Z},Player_position=new[]{c.X,c.Y,c.Z},NPC_in_battle=n.IsInBattle,
                    target=n.CurrentTarget?.ObjId,aggro_target=n.CurrentAggroTarget?.ObjId,rows=n.AggroTable.Count};}));Save();
        }
        async Task Wait(Func<bool> predicate,string label,double seconds){var until=Stopwatch.StartNew();
            while(!predicate()){token.ThrowIfCancellationRequested();if(until.Elapsed.TotalSeconds>seconds)throw new TimeoutException(label);
                Sample(label);await Task.Delay(100,token).ConfigureAwait(false);}Sample(label+"-confirmed");}
        JsonElement[] Scenes()=>view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
            Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)).Select(e=>e.GetProperty("scene")).ToArray();
        await Wait(()=>Read(n=>n.Hp==initialNpcHP && n.IsInBattle && ReferenceEquals(n.CurrentTarget,player) && ReferenceEquals(n.CurrentAggroTarget,player) &&
            n.AggroTable.TryGetValue(player.ObjId,out var row) && ReferenceEquals(row.Owner,player) && row.GetComponents() is {Damage:0,Heal:0,Direct:1}),
            "original-near-Direct-before-Damage",40).ConfigureAwait(false);
        result["Direct_before_Damage"]=true;
        await Wait(()=>Scenes().Any(s=>s.GetProperty("phase").GetString()=="chasing" && s.GetProperty("encounter").GetUInt64()==1),"Go-observes-World-target-commit",10).ConfigureAwait(false);
        var acquired=Scenes().First(s=>s.GetProperty("phase").GetString()=="chasing" && s.GetProperty("encounter").GetUInt64()==1);
        var home=acquired.GetProperty("encounter_home");var encounterHome=new Vector3(home[0].GetSingle(),home[1].GetSingle(),home[2].GetSingle());
        result["encounter_home"]=new[]{encounterHome.X,encounterHome.Y,encounterHome.Z};mark?.Invoke("aggressive-near-acquired");
        var pursuit=route.GetProperty("PlayerPursuit");check(pursuit.GetProperty("BidirectionalStaticSeparation").GetBoolean()&&
            pursuit.GetProperty("DirectConservativeEnclosureOverlap").GetBoolean(),"pursuit uses a retained-obstacle detour, not an invented straight positive");
        var points=pursuit.GetProperty("Points").EnumerateArray().Select(p=>new Vector2(p[0].GetSingle(),p[1].GetSingle())).ToArray();
        check(points.Length>=3,"qualified pursuit has intermediate original mesh points");
        var previous=Stopwatch.GetTimestamp();
        foreach(var destination in points){
            var deadline=Stopwatch.StartNew();
            while(Read(_=>Vector2.Distance(new(player.Transform.World.Position.X,player.Transform.World.Position.Y),destination))>.15f){
                check(deadline.Elapsed.TotalSeconds<25,"bounded canonical path segment");await Task.Delay(80,token).ConfigureAwait(false);
                var prepared=Read(n=>{
                    check(n.Hp==initialNpcHP&&player.Hp>0&&ReferenceEquals(n.CurrentTarget,player),"ordinary movement keeps original undamaged NPC and live canonical target");
                    var p=player.Transform.World.Position;var delta=destination-new Vector2(p.X,p.Y);var distance=delta.Length();
                    var now=Stopwatch.GetTimestamp();var elapsed=(double)(now-previous)/Stopwatch.Frequency;var speed=player.BaseMoveSpeed*player.MoveSpeedMul;
                    check(float.IsFinite(speed)&&speed>0,"movement uses current original Player speed");
                    var xy=new Vector2(p.X,p.Y)+delta/distance*MathF.Min(distance,MathF.Min(.5f,(float)(speed*elapsed*.95)));
                    var z=world.Template.GetHeight(xy.X,xy.Y);check(float.IsFinite(z)&&z!=0,"canonical path uses original World terrain");
                    var move=new UnitMoveType{Type=MoveTypeEnum.Unit,Time=unchecked((uint)Environment.TickCount64),Flags=MoveTypeFlags.Moving,
                        X=xy.X,Y=xy.Y,Z=z,ActorFlags=4,DeltaMovement=[0,0,0]};
                    var packet=new PacketStream();packet.WriteBc(player.ObjId);packet.Write((byte)MoveTypeEnum.Unit);packet.Write(move);
                    var raw=packet.GetBytes();var decoder=new PacketStream(raw){StrictReads=true};
                    check(decoder.ReadBc()==player.ObjId&&decoder.ReadByte()==(byte)MoveTypeEnum.Unit,"CS movement names only the canonical Player");
                    var quantized=new UnitMoveType();quantized.Read(decoder);var expected=new Vector3(quantized.X,quantized.Y,quantized.Z);
                    check(raw.Length==36&&decoder.LeftBytes==0&&Vector3.Distance(p,expected)<=speed*elapsed,"unchanged actual-elapsed XYZ movement budget");
                    return(raw,expected,now,speed,elapsed);
                });
                var seq=await send(CSOffsets.CSMoveUnitPacket,new PacketStream(prepared.raw)).ConfigureAwait(false);
                await Wait(()=>Read(_=>player.Transform.World.Position==prepared.expected),"canonical-CS-movement",5).ConfigureAwait(false);
                inputs.Add(new{sequence=seq,body_hex=Convert.ToHexString(prepared.raw),World=new[]{prepared.expected.X,prepared.expected.Y,prepared.expected.Z},prepared.speed,prepared.elapsed});previous=prepared.now;
            }
        }
        mark?.Invoke("aggressive-pursuit-input-completed");
        await Wait(()=>Read(n=>n.Hp==initialNpcHP&&player.Hp>0&&player.Hp<initialPlayerHP)&&HasAcceptedBasicReceipt(),
            "original-World-Basic-damage",30).ConfigureAwait(false);
        check(Read(n=>Vector3.Distance(Position(n),encounterHome)>5),"actual NPC pursues away from its recorded encounter home");
        var last=Read(Position);var chord=new Vector2(last.X-encounterHome.X,last.Y-encounterHome.Y);
        var deviation=chord.Length()>.01f?npcPositions.Max(p=>MathF.Abs(chord.X*(p.Y-encounterHome.Y)-chord.Y*(p.X-encounterHome.X))/chord.Length()):0;
        check(npcPositions.Count>=3&&deviation>1&&Scenes().Any(s=>s.GetProperty("configured_static_segments").GetInt32()>1),
            "confirmed World NPC movement follows a nonstraight route with the retained static query active");
        result["pursuit_around_retained_obstacle"]=true;result["confirmed_NPC_path_max_chord_deviation_m"]=deviation;
        var skill=acceptedBasic;result["original_NPC_Basic_damage_seen"]=true;result["original_Basic_outcome"]=skill;
        result["NPC_HP_unchanged"]=Read(n=>n.Hp==initialNpcHP);result["Player_HP_after_original_damage"]=Read(_=>player.Hp);
        await eof().ConfigureAwait(false);result["Player_EOF_joined"]=true;
        await Wait(()=>Scenes().Any(s=>s.GetProperty("phase").GetString()=="returned"&&s.GetProperty("encounter").GetUInt64()==1),"original-translated-return",35).ConfigureAwait(false);
        check(Read(n=>n.Hp==initialNpcHP&&n.AggroTable.IsEmpty&&n.CurrentTarget==null&&n.CurrentAggroTarget==null&&!n.IsInBattle&&
            Vector3.Distance(Position(n),encounterHome)<=2.1f),"same undamaged NPC returns with no relationship after exact Player EOF");
        result["return_completed"]=true;
        Task? retirement=null;WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life,"retire original exact returned life");
            retirement=backend.Owner.RetireNpcAsync(backend.Owner.Ticket,npc,birth.Life);
        });
        await (retirement??throw new InvalidOperationException("retirement absent")).WaitAsync(token).ConfigureAwait(false);
        await backend.Owner.DrainAsync().WaitAsync(token).ConfigureAwait(false);
        WorldMutationGate.Run(world,()=>check(!backend.Owner.TryGetNpc(birth.ObjId,out _,out _)&&world.GetBaseUnit(birth.ObjId)==null&&
            !backend.Directory.TryGetLive(birth.Life.Assignment.Endpoint,birth.ObjId,out _)&&backend.Owner.Summary is {Births:0,Live:0,Pending:0},"aggressive owner empties after exact retirement"));
        result["retirement_joined"]=true;result["NPC_retired"]=true;result["passed"]=true;Save();mark?.Invoke("aggressive-return-retirement-completed");
        return result;
    }
}
