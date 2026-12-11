#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Relay.GoActors;

static partial class ApplicationBootstrap
{
    sealed record HoldLifecycleAttempt(int Number,Vector3 InitialPosition,Vector3 InitialRotation);

    // A normal level5 Player can lose the original fight (observed NPC56HP,
    // Player0). Preserve that outcome, join EOF/SQL, and allow one fresh ordinary
    // Player to finish the SAME NPC life. No retry of World or reroll of NPC stats.
    static async Task<Dictionary<string,object?>> RunHoldDeathRespawnCharacterAsync(string output,Server game,
        GoZoneBackendHost backend,WorldInstance world,GoZoneBackendHostBirth original,HostedWorkerView view,
        CancellationToken token,Action<bool,string> check)
    {
        var crossarm=File.Exists("/hold-crossarm-route.json");
        var armedNone=!crossarm&&File.Exists("/hold-armed-no-posture-route.json");
        uint template=crossarm?7669u:armedNone?10584u:3484u;
        var deadlineKey=crossarm?"original56s_deadline_verified":armedNone?"original54s_deadline_verified":"original45s_deadline_verified";
        if(crossarm||armedNone){backend=backend.ForZone(142);original=await backend.RequestInitialNpcAsync(crossarm?2:1,token).ConfigureAwait(false);}
        var folder=Path.Combine(output,"hold-death-respawn");Directory.CreateDirectory(folder);
        Vector3 home=default,direction=default;
        WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(original.ObjId,out var npc,out var life)&&life==original.Life&&
                GoSceneHoldPositionTemplateGuard.Matches(npc)&&npc.Hp>0,"AI15 lifecycle starts at its exact original live NPC");
            var p=npc.Transform.World.Position;var r=npc.Transform.World.Rotation;
            home=new(p.X,p.Y,p.Z);direction=new(r.X,r.Y,r.Z);
        });
        var preceding=new List<Dictionary<string,object?>>();
        for(var attempt=0;attempt<2;attempt++)
        {
            var clock=Stopwatch.StartNew();
            while(true)
            {
                token.ThrowIfCancellationRequested();
                var ready=false;WorldMutationGate.Run(world,()=>{
                    check(backend.Owner.TryGetNpc(original.ObjId,out var npc,out var life)&&life==original.Life&&
                        GoSceneHoldPositionTemplateGuard.Matches(npc)&&npc.Hp>0,"sequential Players keep the same original NPC life");
                    ready=(armedNone?npc.AnimActionId==0&&npc.ModelPostureType==ModelPostureType.None:npc.GameDefaultPostureActiveLab)&&
                        !npc.IsInBattle&&npc.CurrentTarget==null&&npc.CurrentAggroTarget==null&&npc.AggroTable.IsEmpty;
                });
                var latest=view.Events.LastOrDefault(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
                    Probe.SameCanonicalGoRef(s.GetProperty("NPC"),original.ActorRef));
                if(ready&&latest.ValueKind==JsonValueKind.Object&&latest.GetProperty("scene").GetProperty("phase").GetString()=="hold_wait")break;
                if(backend.Worker.HasExited)throw new IOException("AI15 worker ended before the next ordinary Player");
                if(clock.Elapsed>TimeSpan.FromSeconds(40))throw new TimeoutException("AI15 clears defeated Player and restores its own idle state");
                await Task.Delay(50,token).ConfigureAwait(false);
            }
            check(backend.Registry.PlayerSessionCount==0,"prior ordinary Player EOF leaves no session before the next cohort");
            var session=await RunOriginalSingletonDeathRespawnCharacterAsync(output,game,backend,world,original,view,token,check,template,
                new HoldLifecycleAttempt(attempt,home,direction)).ConfigureAwait(false);
            var control=(Dictionary<string,object?>)session["entry_control"]!;
            check(session["passed"] is true&&control["passed"] is true&&control["Player_EOF_joined"] is true,
                "each ordinary lifecycle cohort joins original EOF/SQL");
            if(control.TryGetValue("Player_defeated",out var defeated)&&defeated is true)
            {
                check(control["defeated_Player_HP"] is int hp&&hp==0&&control["surviving_NPC_HP"] is int left&&left>0&&
                    control["NPC_survived_Player"] is true,"original combat outcome is retained without healing or overriding either participant");
                preceding.Add(session);
                File.WriteAllText(Path.Combine(folder,"preceding-defeated-Players.json"),JsonSerializer.Serialize(preceding,Json));
                continue;
            }
            check(control[deadlineKey] is true&&control["fresh_hold_state"] is true&&
                control["natural_corpse_expiry"] is true&&control["exact_B_retirement_joined"] is true,
                "bounded ordinary cohorts complete actual AI15 death and its original lifecycle");
            session["preceding_defeated_Player_sessions"]=preceding;
            session["maximum_sequential_ordinary_Players"]=2;
            File.WriteAllText(Path.Combine(folder,"lifecycle.json"),JsonSerializer.Serialize(control,Json));
            File.WriteAllText(Path.Combine(folder,"canonical-character-session.json"),JsonSerializer.Serialize(session,Json));
            return session;
        }
        throw new InvalidOperationException("Both bounded ordinary Players lost; preserve their evidence instead of rerolling the NPC or World");
    }

    static async Task<Dictionary<string,object?>> RunHoldPositionCharacterAsync(string output,Server game,
        GoZoneBackendHost backend,WorldInstance world,HostedWorkerView view,CancellationToken token,Action<bool,string> check,Action<string>? mark=null,bool crossarm=false)
    {
        var armedNone=!crossarm&&File.Exists("/hold-armed-no-posture-route.json")&&!File.Exists("/hold-population-route.json");
        var routePath=crossarm?"/hold-crossarm-route.json":armedNone?"/hold-armed-no-posture-route.json":"/hold-position-route.json";
        uint template=crossarm?7669u:armedNone?10584u:3484u,spawner=crossarm?32643u:armedNone?66016u:4795u;
        byte level=crossarm||armedNone?(byte)7:(byte)5;
        if(crossarm||armedNone)backend=backend.ForZone(142);
        using var inputDocument=JsonDocument.Parse(File.ReadAllBytes(crossarm?"/hold-crossarm-inputs.json":armedNone?"/hold-armed-no-posture-inputs.json":"/hold-position-inputs.json"));
        using var routeDocument=JsonDocument.Parse(File.ReadAllBytes(routePath));
        var input=inputDocument.RootElement;var route=routeDocument.RootElement;
        check(input.GetProperty("schema").GetString()==(crossarm?"source-qualified-hold-crossarm-inputs-v1":armedNone?"source-qualified-hold-no-posture-armed-inputs-v1":"source-qualified-hold-position-scene-v1")&&
            route.GetProperty("schema").GetString()==(crossarm?"source7669-original-hold-ground-routes-v1":armedNone?"source10584-original-hold-ground-routes-v1":"source3484-original-hold-ground-routes-v1")&&
            route.GetProperty("OriginalPlacementVerified").GetBoolean()&&!route.GetProperty("ObservedActorsOrWorldEncounter").GetBoolean(),
            "AI15 uses its own original source/geometry witness without an AI13 alias");
        var slots=backend.Plan.InitialNpcSpawns.Select((s,i)=>(Spawn:s,Slot:i)).Where(x=>x.Spawn.SpawnerId==spawner&&x.Spawn.TemplateId==template).ToArray();
        check(slots.Length==1&&backend.Plan.Mapping.SpatialZoneId==((crossarm||armedNone)?142u:179u),"selected original AI15 has one distinct slot in its existing owner");
        var eventStart=view.Events.Length;
        var birth=await backend.RequestInitialNpcAsync(slots[0].Slot,token).ConfigureAwait(false);
        check(birth==await backend.RequestInitialNpcAsync(slots[0].Slot,token).ConfigureAwait(false),"original hold birth is idempotent");
        var folder=Path.Combine(output,crossarm?"hold-crossarm":"hold-position");Directory.CreateDirectory(folder);
        var facts=new Dictionary<string,object?>{["passed"]=false,["NPC_life"]=birth.Life,
            ["scope"]="original3484/AI15 nongroup posture, canonical Damage/chase/World Basic/EOF, original home/direction reentry and exact retirement; no NPC death/groups/parameters or fullAI15 parity",
            ["manual_NPC_pose_HP_target_aggro_skill_or_level_assignment"]=false};
        facts["NPC_template_id"]=template;
        if(crossarm)facts["scope"]="original7669/32643/AI15 source-posture50, ordinary Character7 Damage/chase/World Basic/EOF, original home/direction/posture return and exact retirement; no death/groups/quest97 or fullAI15 parity";
        if(armedNone)facts["scope"]="original10584/66016/AI15 with sourceNone posture and explicit original weapon, canonical Damage/chase/World Basic/EOF, original home/direction and exact retirement; no NPC death/groups/parameters or fullAI15 parity";
        void Save()=>File.WriteAllText(Path.Combine(folder,"hold-position.json"),JsonSerializer.Serialize(facts,Json));
        T Read<T>(Func<Npc,T> action){T value=default!;WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life&&
                ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc)&&npc.TemplateId==template&&GoSceneHoldPositionTemplateGuard.Matches(npc),
                "actual AI15 retains its original source fields/equipment/posture and exact World life");
            if(armedNone)check(npc.AnimActionId==0&&npc.ModelPostureType==ModelPostureType.None,"original absent posture remains None without comparing or assigning the private Game marker");
            value=action(npc);});return value;}
        bool Idle()=>Read(npc=>(armedNone?npc.AnimActionId==0&&npc.ModelPostureType==ModelPostureType.None:npc.GameDefaultPostureActiveLab)&&!npc.IsInBattle&&npc.CurrentTarget==null&&npc.CurrentAggroTarget==null&&npc.AggroTable.IsEmpty)&&
            view.Events.Any(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)&&s.GetProperty("phase").GetString()=="hold_wait");
        async Task Wait(Func<bool> ready,string label){var clock=Stopwatch.StartNew();while(!ready()){
            token.ThrowIfCancellationRequested();check(!backend.Worker.HasExited,"AI15 worker remains live: "+backend.Worker.StderrTail);
            if(clock.Elapsed>TimeSpan.FromSeconds(40)){facts["timeout"]=label;facts["last_events"]=view.Events.TakeLast(24).ToArray();Save();throw new TimeoutException(label);}
            await Task.Delay(50,token).ConfigureAwait(false);}}
        object Capture(Npc npc){var p=npc.Transform.World.Position;var r=npc.Transform.World.Rotation;var nested=new PacketStream();
            Unit.ModelPosture(nested,npc,npc.AnimActionId,npc.GameDefaultPostureActiveLab);
            var full=new PacketStream();new SCUnitStatePacket(npc).Write(full);
            return new{position=new[]{p.X,p.Y,p.Z},rotation=new[]{r.X,r.Y,r.Z},npc.Level,npc.AnimActionId,npc.ModelPostureType,npc.GameDefaultPostureActiveLab,
                posture_body_hex=Convert.ToHexString(nested.GetBytes()).ToLowerInvariant(),full_state_hex=Convert.ToHexString(full.GetBytes()).ToLowerInvariant()};}
        await Wait(Idle,"original3484 idle posture reaches World after its correlated intent").ConfigureAwait(false);
        var initial=Read(npc=>{var p=npc.Transform.World.Position;var r=npc.Transform.World.Rotation;
            check(npc.Level==level&&(armedNone?npc.AnimActionId==0&&npc.ModelPostureType==ModelPostureType.None:npc.AnimActionId==(crossarm?50u:75u)&&npc.GameDefaultPostureActiveLab),"selected original AI15 keeps its source level and authored/absent posture");
            return(Position:new Vector3(p.X,p.Y,p.Z),Rotation:new Vector3(r.X,r.Y,r.Z));});
        facts["idle_before_Character"]=Read(Capture);Save();
        Dictionary<string,object?>? population=null;
        var noPosture=File.Exists("/hold-no-posture-route.json");
        var definedPopulation=input.TryGetProperty("population",out _);
        if(!crossarm&&(definedPopulation||noPosture))
            population=await ObserveOriginalHoldPopulationAsync(output,backend,world,birth,view,token,check,mark,noPosture,definedPopulation).ConfigureAwait(false);
        var start=route.GetProperty("PlayerStart");var goal=new Vector2(start[0].GetSingle(),start[1].GetSingle());
        var staticSha=route.GetProperty("StaticSceneSHA").GetString()!;
        // EntryOrder counts concurrent leases; the preceding cohort already joined EOF.
        var cohort=new CanonicalCharacterSession.Cohort(crossarm?1:0,0,crossarm?0x7f000009u:0x7f000008u,crossarm?"Crossarm":"Holdtester",goal,
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(routePath))).ToLowerInvariant(),staticSha,false,
            (_,_)=>Task.CompletedTask,()=>Task.CompletedTask,()=>Task.CompletedTask,0){RequestedLevel=level,
            EntryControlScope=$"original{template}/AI15 with unchanged source posture/default direction and current full-life World authority",
            EntryControlWithInput=async(player,life,send,eof)=>{
                var combat=await ObserveReactive3497Async(folder,backend,world,birth,view,player,life,send,eof,token,check,null,template,routePath).ConfigureAwait(false);
                check(combat["passed"] is true&&combat["return_completed"] is true&&combat["original_NPC_Basic_damage_seen"] is true&&
                    combat["translated_return_after_ClearTarget"] is true,"original3484 canonical Damage/World Basic and translated return complete");
                await Wait(Idle,"original3484 re-enables its default posture only after World return").ConfigureAwait(false);
                Read(npc=>{var p=npc.Transform.World.Position;var r=npc.Transform.World.Rotation;
                    check(Vector3.Distance(new(p.X,p.Y,p.Z),initial.Position)<=2.1f,"AI15 returns to its saved original position");
                    check(Math.Abs(Math.IEEERemainder(r.Z-initial.Rotation.Z,2*Math.PI))<Math.PI/64+.001,"AI15 restores original idle direction at wire precision");return true;});
                facts["reactive_combat"]=combat;facts["idle_after_return"]=Read(Capture);facts["Player_life"]=life;Save();
                return new Dictionary<string,object?>{["passed"]=true,["Player_life"]=life,["reactive_combat"]=combat};
            }};
        var session=await CanonicalCharacterSession.RunAsync(folder,game,backend,world,birth,token,check,view,routePath,cohort).ConfigureAwait(false);
        if(population!=null)session["original_population"]=population;
        check(session["passed"] is true&&backend.Registry.PlayerSessionCount==0,"AI15 canonical EOF/SQL leaves no Player session");
        Task? retirement=null;WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life&&npc.AggroTable.IsEmpty&&npc.CurrentTarget==null,
                "AI15 withdrawal starts from its exact idle World Unit/full life");
            retirement=backend.Owner.RetireNpcAsync(backend.Owner.Ticket,npc,birth.Life);
        });
        await retirement!.WaitAsync(token).ConfigureAwait(false);
        await backend.Owner.DrainAsync().WaitAsync(token).ConfigureAwait(false);
        check(!backend.Owner.TryGetNpc(birth.ObjId,out _,out _)&&!backend.Directory.TryGetLive(birth.Life.Assignment.Endpoint,birth.ObjId,out _),"AI15 withdrawal removes its exact old World/directory life");
        var control=(Dictionary<string,object?>)session["entry_control"]!;
        control["retirement_joined"]=true;control["Player_EOF_joined"]=true;control["hold_position_restored"]=true;
        control["original_idle_direction_restored"]=true;control["NPC_retired"]=true;
        if(armedNone){
            var postureAcks=view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object&&
                MatchesObservedNpcActionLife(a,birth)&&a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.DefaultPosture).ToArray();
            check(postureAcks.Length==0,"sourceNone emits no posture action across birth, combat, return and retirement");
            control["posture_action_ACKs"]=postureAcks;control["original_None_posture_preserved"]=true;
            control["Game_private_posture_marker_not_assigned_or_compared_to_Go"]=true;
        }
        facts["canonical_character"]=session;facts["NPC_retired"]=true;facts["passed"]=true;Save();
        return session;
    }

    // Existing population observer: the additional original friendly templates
    // prove idle/posture/withdrawal only. Their combat and return are not credited.
    static async Task<Dictionary<string,object?>> ObserveOriginalHoldPopulationAsync(string output,GoZoneBackendHost backend,
        WorldInstance world,GoZoneBackendHostBirth primary,HostedWorkerView view,CancellationToken token,
        Action<bool,string> check,Action<string>? mark,bool noPosture,bool definedPopulation)
    {
        var armedExtra=File.Exists("/hold-armed-no-posture-route.json")&&definedPopulation&&noPosture;
        var priest=File.Exists("/hold-priest-route.json");
        var priestSpawners=OriginalHoldPriestSpawners();
        var rootHoldCount=OriginalHoldInitialSlots()-2;
        var definedFist=OriginalHoldDefinedFistSpawns();
        var crossarmExtra=File.Exists("/hold-crossarm-population-route.json");
        var armedPopulation=File.Exists("/hold-armed-no-posture-population-route.json");
        var holdCount=rootHoldCount+(armedExtra?1:0)+(crossarmExtra?1:0)+(armedPopulation?2:0)+definedFist.Count(s=>s.Owner!=179);
        var mixedAi=File.Exists("/solo-roaming-inputs.json");
        if(mixedAi){
            using var inputs=JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-inputs.json"));
            using var proof=JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-route.json"));
            check(holdCount==12+definedFist.Length&&inputs.RootElement.GetProperty("schema").GetString()=="source-qualified-aggressive-solo-roaming-scene-v1"&&
                proof.RootElement.GetProperty("MixedNeighbor").GetProperty("SharedImmutableStatic").GetBoolean()&&backend.ForZone(149).Plan.InitialNpcSlots==2,
                "combined population reuses exactly the accepted12 hold and original149pair sources");
        }
        var totalCount=holdCount+(mixedAi?2:0);
        var roamingLives=new List<GoZoneBackendHostBirth>();var roamingPositions=new Dictionary<uint,HashSet<Vector3>>();
        GoZoneBackendHost Host(GoZoneBackendHostBirth birth)=>backend.ForZone((uint)birth.Life.Assignment.Endpoint.ZoneId);
        check(backend.Plan.Mapping.SpatialZoneId==179&&backend.Plan.InitialNpcSlots==rootHoldCount+2,"original hold sources share the179 owner");
        var result=new Dictionary<string,object?>{["schema"]=mixedAi?"original-multi-ai-population-v1":priest?"original-hold-priest-population-v1":armedExtra?"original-hold-multi-owner-population-v1":noPosture&&definedPopulation?"original-hold-mixed-population-v1":noPosture?"original-hold-no-posture-population-v1":"original-hold-population-v1",["passed"]=false,
            ["simultaneous_original_NPCs"]=totalCount,["owner_zone_ids"]=(mixedAi?new[]{179,142,149}:armedExtra?new[]{179,142}:new[]{179}).Concat(definedFist.Select(s=>(int)s.Owner)).Distinct().ToArray(),["primary_life"]=primary.Life,["extra_combat_or_return_claimed"]=false,
            ["manual_NPC_pose_HP_target_or_skill"]=false};
        if(mixedAi){result["hold_original_NPCs"]=holdCount;result["roaming_original_NPCs"]=2;}
        // Three10s windows sampled every200ms: one actor, the full population, one actor.
        // Bound by population, retaining headroom above50 samples per actor/window.
        var sampleLimit=checked(64*(totalCount+2));
        var samples=new List<object>();var initial=new Dictionary<uint,(Vector3 Position,Vector3 Rotation,int HP)>();
        var clock=Stopwatch.StartNew();
        void Save(){result["samples"]=samples;result["seconds"]=clock.Elapsed.TotalSeconds;
            File.WriteAllText(Path.Combine(output,"original-population.json"),JsonSerializer.Serialize(result,Json));}
        bool Idle(GoZoneBackendHostBirth birth){var idle=false;WorldMutationGate.Run(world,()=>{
            check(Host(birth).Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life&&
                ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc)&&ReferenceEquals(npc.ParentWorld,world)&&
                npc.Transform.ZoneId==birth.Life.Assignment.Endpoint.ZoneId&&
                (mixedAi&&birth.Life.Assignment.Endpoint.ZoneId==149?
                    npc.TemplateId==1598&&npc.Level==28&&GoSceneAggressiveRoamingTemplateGuard.Matches(npc)||
                    npc.TemplateId==1599&&npc.Level==29&&GoSceneSoloRoamingTemplateGuard.Matches(npc)&&GoSceneSoloRoamingTemplateGuard.HasExplicitBasic4Weapon(npc):GoSceneHoldPositionTemplateGuard.Matches(npc)),"each original hold life retains source, equipment and World identity");
            // Game initializes its private marker true even for None. It is
            // not serialized for None and is neither set nor compared to Go.
            idle=npc.Hp>0&&((mixedAi&&birth.Life.Assignment.Endpoint.ZoneId==149)||npc.TemplateId is 3597 or 10584?npc.AnimActionId==0&&npc.ModelPostureType==ModelPostureType.None:npc.GameDefaultPostureActiveLab)&&
                !npc.IsInBattle&&npc.CurrentTarget==null&&npc.CurrentAggroTarget==null&&npc.AggroTable.IsEmpty;
        });return idle&&view.Events.Any(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
            Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)&&(mixedAi&&birth.Life.Assignment.Endpoint.ZoneId==149?s.TryGetProperty("roaming",out _):s.GetProperty("phase").GetString()=="hold_wait"));}
        async Task Ready(GoZoneBackendHostBirth birth){var wait=Stopwatch.StartNew();while(!Idle(birth)){
            check(wait.Elapsed<TimeSpan.FromSeconds(20)&&!backend.Worker.HasExited,"source hold posture reaches World without a pose setter");
            await Task.Delay(50,token).ConfigureAwait(false);}}
        void Sample(string phase,params GoZoneBackendHostBirth[] births){WorldMutationGate.Run(world,()=>{
            check(samples.Count+births.Length<=sampleLimit,"hold population samples stay within the population-derived bound");
            check(backend.Registry.PlayerSessionCount==0,"hold population window has no Character workload");
            foreach(var birth in births){check(Idle(birth),"each measured hold actor remains idle with no target or aggro");
                Host(birth).Owner.TryGetNpc(birth.ObjId,out var npc,out _);var p=npc.Transform.World.Position;var r=npc.Transform.World.Rotation;
                var position=new Vector3(p.X,p.Y,p.Z);var rotation=new Vector3(r.X,r.Y,r.Z);
                if(!initial.TryGetValue(birth.ObjId,out var first))initial[birth.ObjId]=first=(position,rotation,npc.Hp);
                var roaming=mixedAi&&birth.Life.Assignment.Endpoint.ZoneId==149;
                check(npc.Hp==first.HP&&(roaming||position==first.Position&&rotation==first.Rotation),"unprovoked original life preserves HP and hold actors keep home/direction");
                if(roaming){if(!roamingPositions.TryGetValue(birth.ObjId,out var points))roamingPositions[birth.ObjId]=points=[];points.Add(position);}
                var posture=new PacketStream();Unit.ModelPosture(posture,npc,npc.AnimActionId,npc.GameDefaultPostureActiveLab);
                var full=new PacketStream();new SCUnitStatePacket(npc).Write(full);
                samples.Add(new{ai_family=roaming?"roaming":"hold_position",phase,utc=DateTime.UtcNow,seconds=clock.Elapsed.TotalSeconds,birth.ObjId,birth.Life,npc.TemplateId,npc.Level,npc.Hp,
                    npc.AnimActionId,npc.ModelPostureType,npc.GameDefaultPostureActiveLab,position=new[]{p.X,p.Y,p.Z},rotation=new[]{r.X,r.Y,r.Z},
                    posture_body_hex=Convert.ToHexString(posture.GetBytes()).ToLowerInvariant(),full_state_hex=Convert.ToHexString(full.GetBytes()).ToLowerInvariant()});
            }});}
        async Task Window(string phase,string metric,params GoZoneBackendHostBirth[] births){mark?.Invoke(metric);var wait=Stopwatch.StartNew();
            while(wait.Elapsed<TimeSpan.FromSeconds(10)){token.ThrowIfCancellationRequested();Sample(phase,births);Save();await Task.Delay(200,token).ConfigureAwait(false);}}
        await Ready(primary).ConfigureAwait(false);
        await Window("one-original-idle","metrics-original-population-one-idle",primary).ConfigureAwait(false);
        var extras=new List<GoZoneBackendHostBirth>();
        var absent=new List<GoZoneBackendHostBirth>();
        var eventStart=view.Events.Length;
        var descriptors=new List<(uint Owner,int Slot,uint Spawner,uint Template)>();
        if(definedPopulation)descriptors.AddRange([(179u,3,15755u,3529u),(179u,4,15821u,7651u)]);
        if(noPosture)descriptors.Add((179u,definedPopulation?5:3,4859u,3597u));
        for(var i=0;i<priestSpawners.Length;i++)descriptors.Add((179u,6+i,priestSpawners[i],502u));
        if(armedExtra)descriptors.Add((142u,1,66016u,10584u));
        if(crossarmExtra)descriptors.Add((142u,3,32641u,7669u));
        if(armedPopulation)descriptors.AddRange([(142u,4,66020u,10584u),(142u,5,66018u,10584u)]);
        var nextDefinedSlot=new Dictionary<uint,int>{{179,OriginalHoldInitialSlots()-definedFist.Count(s=>s.Owner==179)}};
        var definedDescriptors=definedFist.Select(s=>{
            var slot=nextDefinedSlot.GetValueOrDefault(s.Owner);nextDefinedSlot[s.Owner]=slot+1;
            return(Owner:s.Owner,Slot:slot,Spawner:s.Spawner,Template:s.Template);
        }).ToArray();
        descriptors.AddRange(definedDescriptors);
        if(definedDescriptors.Length>0)result["defined_fist3_descriptors"]=definedDescriptors.Select(x=>new{owner_zone_id=x.Owner,slot=x.Slot,spawner_id=x.Spawner,template_id=x.Template}).ToArray();
        if(definedDescriptors.Length>0)result["defined_fist3_qualification_SHA256"]=Convert.ToHexStringLower(SHA256.HashData(File.ReadAllBytes("/hold-defined-fist3-qualification.json")));
        if(mixedAi)descriptors.AddRange([(149u,0,36554u,1598u),(149u,1,36555u,1599u)]);
        foreach(var expected in descriptors){
            var owner=backend.ForZone(expected.Owner);
            var descriptor=owner.Plan.InitialNpcSpawns[expected.Slot];
            check(descriptor.SpawnerId==expected.Spawner&&descriptor.TemplateId==expected.Template,"extra slot is its exact original authored source");
            var birth=await owner.RequestInitialNpcAsync(expected.Slot,token).ConfigureAwait(false);
            check(birth==await owner.RequestInitialNpcAsync(expected.Slot,token).ConfigureAwait(false)&&birth.ObjId!=primary.ObjId&&
                extras.All(b=>b.ObjId!=birth.ObjId&&b.Life!=birth.Life),"original hold birth is idempotent and independent of other lives");
            extras.Add(birth);if(expected.Owner==149)roamingLives.Add(birth);if(expected.Template is 3597 or 10584)absent.Add(birth);await Ready(birth).ConfigureAwait(false);
        }
        result["extra_lives"]=extras.Select(b=>b.Life).ToArray();Save();
        result["source_descriptors"]=descriptors.Select(x=>new{owner_zone_id=x.Owner,slot=x.Slot,spawner_id=x.Spawner,template_id=x.Template}).ToArray();
        var middle=definedFist.Length>0?totalCount.ToString(System.Globalization.CultureInfo.InvariantCulture):totalCount==14?"fourteen":holdCount==12?"twelve":holdCount==10?"ten":holdCount==9?"nine":holdCount==6?"six":holdCount==5?"five":holdCount==4?"four":holdCount==3?"three":"two";
        await Window(middle+"-original-idle","metrics-original-population-"+middle+"-idle",new[]{primary}.Concat(extras).ToArray()).ConfigureAwait(false);
        if(mixedAi){
            check(roamingLives.Count==2&&roamingPositions.Count==2&&roamingPositions.Values.All(p=>p.Count>=4),"both roaming originals change actual World poses inside the combined population");
            var actions=view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object).Select(e=>e.GetProperty("action_ack")).ToArray();
            foreach(var roaming in roamingLives)check(actions.Count(a=>MatchesObservedNpcActionLife(a,roaming)&&a.GetProperty("Kind").GetUInt16()==1&&a.GetProperty("Status").GetUInt16()==1)>=3,"each roaming life has actual applied World movement ACKs");
            var postures=actions.Where(a=>roamingLives.Any(b=>MatchesObservedNpcActionLife(a,b))&&a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.DefaultPosture).ToArray();
            check(postures.Length==0,"roaming originals manufacture no default-posture action");
            result["roaming_lives"]=roamingLives.Select(b=>b.Life).ToArray();result["roaming_posture_action_ACKs"]=postures;
            result["distinct_roaming_World_positions"]=roamingPositions.ToDictionary(p=>p.Key,p=>p.Value.Count);
        }
        var receipts=new List<JsonElement>();
        foreach(var extra in extras){var owner=Host(extra);Task? retirement=null;WorldMutationGate.Run(world,()=>{
            check(owner.Owner.TryGetNpc(extra.ObjId,out var npc,out var life)&&life==extra.Life&&Idle(extra),"retirement names only the current original idle hold life");
            retirement=owner.Owner.RetireNpcAsync(owner.Owner.Ticket,npc!,extra.Life);
        });await retirement!.WaitAsync(token).ConfigureAwait(false);await owner.Owner.DrainAsync().WaitAsync(token).ConfigureAwait(false);
            var receipt=await backend.Worker.WaitForEventAsync("actor",0,token,e=>e.GetProperty("owner_zone_id").GetInt32()==extra.Life.Assignment.Endpoint.ZoneId&&
                e.GetProperty("actor_epoch").GetUInt64()==extra.Life.Assignment.Epoch&&e.TryGetProperty("actor",out var a)&&a.TryGetProperty("HasReceipt",out var h)&&h.GetBoolean()&&
                a.GetProperty("Receipt").GetProperty("Operation").GetUInt16()==4&&a.GetProperty("Receipt").GetProperty("Status").GetUInt16()==1&&
                a.GetProperty("Receipt").GetProperty("ID").GetUInt32()==extra.ObjId&&a.GetProperty("Receipt").GetProperty("Token").GetUInt64()==extra.Life.Token&&
                GoActorDigest.Read(a.GetProperty("Receipt").GetProperty("SnapshotSHA256").EnumerateArray().Select(x=>x.GetByte()).ToArray())==extra.Life.SnapshotSha256).ConfigureAwait(false);
            receipts.Add(receipt.Clone());WorldMutationGate.Run(world,()=>check(!owner.Owner.TryGetNpc(extra.ObjId,out _,out _)&&world.GetBaseUnit(extra.ObjId)==null&&
                !owner.Directory.TryGetLive(extra.Life.Assignment.Endpoint,extra.ObjId,out _)&&Idle(primary)&&!backend.Worker.HasExited,"extra full-life withdrawal preserves the primary and worker"));
        }
        result["extra_RETIRE_ACKs"]=receipts;result["extra_retirement_joined"]=true;
        await Window("one-after-extra-retirement","metrics-original-population-one-after-extra",primary).ConfigureAwait(false);
        if(noPosture){
            check(absent.Count==descriptors.Count(x=>x.Template is 3597 or 10584),"exact original None population lives are observed");
            var postureAcks=view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("action_ack",out var action)&&action.ValueKind==JsonValueKind.Object&&
                absent.Any(b=>MatchesObservedNpcActionLife(action,b))&&action.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.DefaultPosture).ToArray();
            check(postureAcks.Length==0,"None original lives manufacture no posture action across birth/idle/retirement");
            result["absent_default_posture_lives"]=absent.Select(b=>b.Life).ToArray();
            result["extra_posture_action_ACKs"]=postureAcks;result["absent_default_posture_verified"]=true;
            result["Game_private_posture_marker_not_assigned_or_compared_to_Go"]=true;
        }
        mark?.Invoke("hold-position-after-population-idle");result["passed"]=true;Save();return result;
    }
}
