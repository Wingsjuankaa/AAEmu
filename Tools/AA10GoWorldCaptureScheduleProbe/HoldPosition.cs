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
                    ready=npc.GameDefaultPostureActiveLab&&!npc.IsInBattle&&npc.CurrentTarget==null&&npc.CurrentAggroTarget==null&&npc.AggroTable.IsEmpty;
                });
                var latest=view.Events.LastOrDefault(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
                    Probe.SameCanonicalGoRef(s.GetProperty("NPC"),original.ActorRef));
                if(ready&&latest.ValueKind==JsonValueKind.Object&&latest.GetProperty("scene").GetProperty("phase").GetString()=="hold_wait")break;
                if(backend.Worker.HasExited)throw new IOException("AI15 worker ended before the next ordinary Player");
                if(clock.Elapsed>TimeSpan.FromSeconds(40))throw new TimeoutException("AI15 clears defeated Player and restores its own idle state");
                await Task.Delay(50,token).ConfigureAwait(false);
            }
            check(backend.Registry.PlayerSessionCount==0,"prior ordinary Player EOF leaves no session before the next cohort");
            var session=await RunOriginalSingletonDeathRespawnCharacterAsync(output,game,backend,world,original,view,token,check,3484,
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
            check(control["original45s_deadline_verified"] is true&&control["fresh_hold_state"] is true&&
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
        GoZoneBackendHost backend,WorldInstance world,HostedWorkerView view,CancellationToken token,Action<bool,string> check)
    {
        using var inputDocument=JsonDocument.Parse(File.ReadAllBytes("/hold-position-inputs.json"));
        using var routeDocument=JsonDocument.Parse(File.ReadAllBytes("/hold-position-route.json"));
        var input=inputDocument.RootElement;var route=routeDocument.RootElement;
        check(input.GetProperty("schema").GetString()=="source-qualified-hold-position-scene-v1"&&
            route.GetProperty("schema").GetString()=="source3484-original-hold-ground-routes-v1"&&
            route.GetProperty("OriginalPlacementVerified").GetBoolean()&&!route.GetProperty("ObservedActorsOrWorldEncounter").GetBoolean(),
            "AI15 uses its own original source/geometry witness without an AI13 alias");
        var slots=backend.Plan.InitialNpcSpawns.Select((s,i)=>(Spawn:s,Slot:i)).Where(x=>x.Spawn.SpawnerId==4795&&x.Spawn.TemplateId==3484).ToArray();
        check(slots.Length==1&&backend.Plan.Mapping.SpatialZoneId==179,"original3484 has one distinct slot in the existing179 owner");
        var birth=await backend.RequestInitialNpcAsync(slots[0].Slot,token).ConfigureAwait(false);
        check(birth==await backend.RequestInitialNpcAsync(slots[0].Slot,token).ConfigureAwait(false),"original3484 initial birth is idempotent");
        var folder=Path.Combine(output,"hold-position");Directory.CreateDirectory(folder);
        var facts=new Dictionary<string,object?>{["passed"]=false,["NPC_life"]=birth.Life,
            ["scope"]="original3484/AI15 nongroup posture, canonical Damage/chase/World Basic/EOF, original home/direction reentry and exact retirement; no NPC death/groups/parameters or fullAI15 parity",
            ["manual_NPC_pose_HP_target_aggro_skill_or_level_assignment"]=false};
        void Save()=>File.WriteAllText(Path.Combine(folder,"hold-position.json"),JsonSerializer.Serialize(facts,Json));
        T Read<T>(Func<Npc,T> action){T value=default!;WorldMutationGate.Run(world,()=>{
            check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life&&
                ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc)&&GoSceneHoldPositionTemplateGuard.Matches(npc),
                "actual3484 retains its original source fields/equipment/posture and exact World life");value=action(npc);});return value;}
        bool Idle()=>Read(npc=>npc.GameDefaultPostureActiveLab&&!npc.IsInBattle&&npc.CurrentTarget==null&&npc.CurrentAggroTarget==null&&npc.AggroTable.IsEmpty)&&
            view.Events.Any(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)&&s.GetProperty("phase").GetString()=="hold_wait");
        async Task Wait(Func<bool> ready,string label){var clock=Stopwatch.StartNew();while(!ready()){
            token.ThrowIfCancellationRequested();check(!backend.Worker.HasExited,"AI15 worker remains live: "+backend.Worker.StderrTail);
            if(clock.Elapsed>TimeSpan.FromSeconds(40)){facts["timeout"]=label;facts["last_events"]=view.Events.TakeLast(24).ToArray();Save();throw new TimeoutException(label);}
            await Task.Delay(50,token).ConfigureAwait(false);}}
        object Capture(Npc npc){var p=npc.Transform.World.Position;var r=npc.Transform.World.Rotation;var nested=new PacketStream();
            Unit.ModelPosture(nested,npc,npc.AnimActionId,npc.GameDefaultPostureActiveLab);
            var full=new PacketStream();new SCUnitStatePacket(npc).Write(full);
            return new{position=new[]{p.X,p.Y,p.Z},rotation=new[]{r.X,r.Y,r.Z},npc.Level,npc.AnimActionId,npc.GameDefaultPostureActiveLab,
                posture_body_hex=Convert.ToHexString(nested.GetBytes()).ToLowerInvariant(),full_state_hex=Convert.ToHexString(full.GetBytes()).ToLowerInvariant()};}
        await Wait(Idle,"original3484 idle posture reaches World after its correlated intent").ConfigureAwait(false);
        var initial=Read(npc=>{var p=npc.Transform.World.Position;var r=npc.Transform.World.Rotation;
            check(npc.Level==5&&npc.AnimActionId==75&&npc.GameDefaultPostureActiveLab,"original3484 keeps level5 and active source animation75");
            return(Position:new Vector3(p.X,p.Y,p.Z),Rotation:new Vector3(r.X,r.Y,r.Z));});
        facts["idle_before_Character"]=Read(Capture);Save();
        var start=route.GetProperty("PlayerStart");var goal=new Vector2(start[0].GetSingle(),start[1].GetSingle());
        var staticSha=route.GetProperty("StaticSceneSHA").GetString()!;
        var cohort=new CanonicalCharacterSession.Cohort(0,0,0x7f000008,"Holdtester",goal,
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes("/hold-position-route.json"))).ToLowerInvariant(),staticSha,false,
            (_,_)=>Task.CompletedTask,()=>Task.CompletedTask,()=>Task.CompletedTask,0){RequestedLevel=5,
            EntryControlScope="original3484/AI15 with unchanged sitting posture/default direction and current full-life World authority",
            EntryControlWithInput=async(player,life,send,eof)=>{
                var combat=await ObserveReactive3497Async(folder,backend,world,birth,view,player,life,send,eof,token,check,null,3484,"/hold-position-route.json").ConfigureAwait(false);
                check(combat["passed"] is true&&combat["return_completed"] is true&&combat["original_NPC_Basic_damage_seen"] is true&&
                    combat["translated_return_after_ClearTarget"] is true,"original3484 canonical Damage/World Basic and translated return complete");
                await Wait(Idle,"original3484 re-enables its default posture only after World return").ConfigureAwait(false);
                Read(npc=>{var p=npc.Transform.World.Position;var r=npc.Transform.World.Rotation;
                    check(Vector3.Distance(new(p.X,p.Y,p.Z),initial.Position)<=2.1f,"AI15 returns to its saved original position");
                    check(Math.Abs(Math.IEEERemainder(r.Z-initial.Rotation.Z,2*Math.PI))<Math.PI/64+.001,"AI15 restores original idle direction at wire precision");return true;});
                facts["reactive_combat"]=combat;facts["idle_after_return"]=Read(Capture);facts["Player_life"]=life;Save();
                return new Dictionary<string,object?>{["passed"]=true,["Player_life"]=life,["reactive_combat"]=combat};
            }};
        var session=await CanonicalCharacterSession.RunAsync(folder,game,backend,world,birth,token,check,view,"/hold-position-route.json",cohort).ConfigureAwait(false);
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
        facts["canonical_character"]=session;facts["NPC_retired"]=true;facts["passed"]=true;Save();
        return session;
    }
}
