#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Models;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Relay.GoActors;

static partial class ApplicationBootstrap
{
    // Same canonical socket and original CS handlers. This control never
    // assigns NPC/player HP, aggro, target, pose or original skill state.
    static async Task<Dictionary<string,object?>> ObserveReactive3497Async(string output,GoZoneBackendHost backend,
        WorldInstance world,GoZoneBackendHostBirth birth,HostedWorkerView view,Character player,
        GoWorldDirectLifeHandle playerLife,Func<ushort,PacketStream,Task<long>> send,Func<Task> eof,
        CancellationToken token,Action<bool,string> check,Func<Task<Dictionary<string,object?>>>? retargetControl,
        uint expectedTemplateId=3497,string routeWitnessPath="/roaming-route3497.json")
    {
        var eventStart=view.Events.Length;
        var returnOnly=Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REACTIVE_ROAMING3497_RETURN_ONLY")=="1";
        var result=new Dictionary<string,object?>{["passed"]=false,["NPC_life"]=birth.Life,["Player_life"]=playerLife,
            ["scope"]="original source NPC qualified one/two-source canonical Damage; original CS attack/movement, World retarget/Basic, individual EOF, preserved encounter and return; general modifiers/groups/suffix and full AI13 parity remain open",
            ["manual_pose_HP_target_aggro_skill_or_level_assignment"]=false};
        result["NPC_template_id"]=expectedTemplateId;
        result["return_only_control"]=returnOnly;
        result["backoff_control_exercised"]=!returnOnly;
        if(returnOnly)result["scope"]="original source NPC qualified Damage/World retarget/Basic with two canonical Players and individual EOF; source-qualified Player destination and translated return/Stop/EOF; no fullAI13 parity";
        if(expectedTemplateId!=3497)result["scope"]=$"original{expectedTemplateId} single canonical Damage/World target/Basic, qualified Player movement, individual EOF and translated return; no two-source retarget or full AI13 parity claim";
        if(expectedTemplateId is 3484 or 10584 or 7669)result["scope"]=$"original{expectedTemplateId}/AI15 canonical Damage, qualified Player input, World target/Basic and original home/direction return; no groups/parameters/death or fullAI15 parity";
        var samples=new List<object>();result["World_samples"]=samples;
        void Save()=>File.WriteAllText(Path.Combine(output,"reactive"+expectedTemplateId+".json"),JsonSerializer.Serialize(result,Json));
        T Read<T>(Func<Npc,T> action)
        {
            T value=default!;
            WorldMutationGate.Run(world,()=>{
                check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life&&
                    ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc)&&npc.TemplateId==expectedTemplateId&&npc.Hp>0,
                    "reactive3497 retains its original live World NPC");
                if((expectedTemplateId is 3484 or 7669)&&npc.CurrentTarget!=null)
                {
                    if(npc.GameDefaultPostureActiveLab){result["invalid_attack_posture"]=new{npc.IsInBattle,target=npc.CurrentTarget.ObjId,
                        aggro_target=npc.CurrentAggroTarget?.ObjId,npc.AnimActionId,npc.GameDefaultPostureActiveLab};Save();}
                    check(!npc.GameDefaultPostureActiveLab,"original3484 posture is disabled before World AI acquisition/attack");
                }
                if(expectedTemplateId==10584)check(npc.AnimActionId==0&&npc.ModelPostureType==ModelPostureType.None,
                    "sourceNone remains absent throughout combat without changing/comparing Game private marker");
                value=action(npc);
            });
            return value;
        }
        async Task Wait(Func<bool> ready,string label,int pollMilliseconds=100)
        {
            var clock=Stopwatch.StartNew();
            while(!ready())
            {
                token.ThrowIfCancellationRequested();
                if(clock.Elapsed>TimeSpan.FromSeconds(45)){
                    result["timeout"]=label;
                    result["timeout_NPC_World"]=Read(npc=>new{position=new[]{Position(npc).X,Position(npc).Y,Position(npc).Z},
                        npc.Hp,npc.IsInBattle,target=npc.CurrentTarget?.ObjId,aggro_target=npc.CurrentAggroTarget?.ObjId,
                        aggro_rows=npc.AggroTable.Count,npc.IsVisible,npc.DisabledSetPosition,
                        observation=GameActorObservationLab.Capture(npc,new(world.Id,npc.Transform.InstanceId,npc.Transform.ZoneId)),
                        mobility=GameNpcMovementEligibilityLab.Capture(npc,new(world.Id,npc.Transform.InstanceId,npc.Transform.ZoneId))});
                    result["timeout_last_action_receipts"]=ReadActions().TakeLast(32).ToArray();
                    result["timeout_owner"]=backend.Owner.Summary;
                    result["timeout_last_move_decision"]=backend.Owner.LastSceneMoveDecision;
                    result["timeout_capture"]=backend.CaptureSchedule.Summary;
                    result["timeout_NPC_H4_sync"]=backend.Directory.TryGetActorObservationSync(birth.Life,out var h4Sync)?(GoActorObservationSync?)h4Sync:null;
                    result["timeout_last_scenes"]=view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("scene",out var s)&&
                        s.ValueKind==JsonValueKind.Object&&Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef))
                        .Select(e=>e.GetProperty("scene").Clone()).TakeLast(12).ToArray();
                    Save();throw new TimeoutException(label);
                }
                await Task.Delay(pollMilliseconds,token).ConfigureAwait(false);
            }
        }
        static Vector3 Position(Npc npc){var p=npc.Transform.World.Position;return new(p.X,p.Y,p.Z);}
        // Qualify this lab's long-pull input ceiling from the actual Player
        // model. Unit.BaseMoveSpeed is the inherited constant1, not this
        // model's ground-stance maximum. No Player stat or NPC policy changes.
        float? qualifiedPlayerMaximum=null;
        if(returnOnly&&expectedTemplateId is 3497 or 3484 or 10584 or 7669)
        {
            qualifiedPlayerMaximum=Read(npc=>{
                var model=ModelManager.Instance.GetActorModel(player.ModelId)
                    ??throw new InvalidOperationException("original Player actor model is required for the long-pull input ceiling");
                check(player.ModelId==18&&model.Stances.ContainsKey(GameStanceType.Combat)&&model.Stances.ContainsKey(GameStanceType.Relaxed),
                    "3497 pull uses original Hariharan male ground definitions, without a default speed");
                var stances=new[]{model.Stances[GameStanceType.Combat],model.Stances[GameStanceType.Relaxed]};
                check(stances.All(s=>s.ActorModelId==9&&s.Id is 137 or 138&&
                    BitConverter.SingleToUInt32Bits(s.MaxSpeed)==0x40accccd),
                    "original Player model18/actor9 ground definitions have their source5.4m/s ceiling");
                var ceiling=stances.Min(s=>s.MaxSpeed);
                result["source_qualified_Player_pull_budget"]=new{player.ModelId,ground_stances=stances.Select(s=>new{
                    s.ActorModelId,s.Id,s.StanceId,s.NormalSpeed,s.MaxSpeed}).ToArray(),ceiling,
                    inherited_Unit_BaseMoveSpeed=player.BaseMoveSpeed,
                    source="original ModelManager models/actor_models/game_stances",manual_Player_stat_change=false,
                    client_input_replay_claimed=false,scope="ceiling for synthetic canonical CS points on the already-qualified route; no client locomotion parity claim"};
                return ceiling;
            });
        }
        var before=Read(npc=>new { NPC_HP=npc.Hp,Player_HP=player.Hp,NPC_Level=npc.Level,Player_Level=player.Level,
            NPC_faction=npc.Faction?.Id,Player_faction=player.Faction?.Id,npc.Template.BaseSkillId,
            npc.Template.AiFileId,npc.Template.Aggression,can_attack=npc.CanAttack(player),player_can_attack=player.CanAttack(npc)});
        result["before"]=before;Save();
        await Wait(()=>Read(npc=>npc.GetDistanceTo(player,true)<=3 && npc.CanAttack(player)&&player.CanAttack(npc)&&
            player.Hp>0 && player.Buffs.GetEffectFromBuffId(2423)==null),"original wandering reaches canonical Player attack range and unchanged LoggedOn immunity expires").ConfigureAwait(false);
        var targetSequence=await send(CSOffsets.CSChangeTargetPacket,new PacketStream().WriteBc(birth.ObjId)).ConfigureAwait(false);
        // Standard r575 unit caster/target; None skill object, direction0. The
        // actual CS handler owns facing, validation, original Use and AA pacing.
        var body=new PacketStream().Write((uint)2).Write((byte)0).WriteBc(player.ObjId)
            .Write((byte)0).WriteBc(birth.ObjId).Write((byte)0).Write((byte)0);
        var attackSequence=await send(CSOffsets.CSStartSkillPacket,body).ConfigureAwait(false);
        result["CS_input"]=new{targetSequence,attackSequence,skill_id=2,
            target_opcode=CSOffsets.CSChangeTargetPacket,attack_opcode=CSOffsets.CSStartSkillPacket};
        var damageSeen=false;var targetSeen=false;var npcHitPlayer=false;
        Vector3 returnAnchor=expectedTemplateId is 3484 or 10584 or 7669?Read(Position):default;
        bool ObserveInitialCombat()=>Read(npc=>{
            var hasRow=npc.AggroTable.TryGetValue(player.ObjId,out var row)&&ReferenceEquals(row.Owner,player);
            var components=hasRow?row!.GetComponents():default;
            if(hasRow)
            {
                check(npc.AggroTable.Count==1&&components.Damage>0&&components.Heal==0&&components.Direct==0,
                    "reactive target retains only authentic Game Damage without fabricated Direct");
                var captured=row!.GetFacts();
                check(captured.Components==components && captured.Evidence is { } evidence &&
                    evidence.Creation.Kind==AggroKind.Damage && evidence.Creation.InputAmount>0 &&
                    evidence.Creation.OwnerPose!=null && evidence.Creation.SourcePose!=null,
                    "actual original CS damage retains its mutation-time Game inputs and validated poses");
                result["Game_addition_evidence"]=captured.Evidence;
                damageSeen=true;
            }
            if(ReferenceEquals(npc.CurrentTarget,player)&&ReferenceEquals(npc.CurrentAggroTarget,player)&&npc.IsInBattle)
            {
                if(!targetSeen){if(expectedTemplateId is not (3484 or 10584 or 7669))returnAnchor=Position(npc);targetSeen=true;}
            }
            npcHitPlayer=player.Hp<before.Player_HP;
            if(samples.Count<256)samples.Add(new{npc_hp=npc.Hp,player_hp=player.Hp,npc.Level,npc.AnimActionId,npc.ModelPostureType,npc.GameDefaultPostureActiveLab,aggro=components,
                target=npc.CurrentTarget?.ObjId,aggro_target=npc.CurrentAggroTarget?.ObjId,position=new[]{Position(npc).X,Position(npc).Y,Position(npc).Z}});
            return damageSeen&&targetSeen&&npcHitPlayer;
        });
        await Wait(()=>{ObserveInitialCombat();return damageSeen;},
            "first original CS Damage is observed before waiting for NPC Basic").ConfigureAwait(false);
        // Stop the original repeating Player attack as soon as its first Damage
        // is observed. Waiting for NPC receipts first can accumulate a large
        // incumbent credit, forcing B to out-damage it while the NPC kills A.
        // Only the normal CS selection changes; HP, credit and NPC remain original.
        result["CS_Player_selection_clear"]=await send(CSOffsets.CSChangeTargetPacket,new PacketStream().WriteBc(0u)).ConfigureAwait(false);
        await Wait(()=>Read(_=>player.CurrentTarget==null&&!player.IsAutoAttack),
            "original Player auto-attack stops after canonical selection clear",10).ConfigureAwait(false);
        await Wait(ObserveInitialCombat,
            "canonical CS attack produces Game Damage, reactive World target and original NPC Basic damage").ConfigureAwait(false);
        result["damage_seen"]=damageSeen;result["World_target_seen"]=targetSeen;
        result["original_NPC_Basic_damage_seen"]=npcHitPlayer;
        var expectedCreation=Read(npc=>npc.AggroTable[player.ObjId].GetFacts().Evidence!.Creation);
        await Wait(()=>{
            foreach(var entry in view.Events.Skip(eventStart))
            {
                if(!entry.TryGetProperty("actor",out var actor)||actor.ValueKind!=JsonValueKind.Object||
                    !actor.TryGetProperty("HasWorldFacts",out var hasFacts)||!hasFacts.GetBoolean()||
                    !actor.TryGetProperty("Actor",out var actorValue)||
                    !Probe.SameCanonicalGoRef(actorValue.GetProperty("Ref"),birth.ActorRef)||
                    !actor.TryGetProperty("WorldThreatOwner",out var stored)||
                    !stored.GetProperty("HasGameEvidence").GetBoolean()||stored.GetProperty("Rows").ValueKind!=JsonValueKind.Array)continue;
                var rows=stored.GetProperty("Rows").EnumerateArray().ToArray();
                var bytes=stored.GetProperty("GameEvidence").GetBytesFromBase64();
                check(bytes.Length==rows.Length*GoWorldThreatFactsProtocolWire.GameEvidenceBytes,"Go retained metadata aligned to exact-life rows");
                for(var i=0;i<rows.Length;i++)
                {
                    var source=rows[i].GetProperty("Source");
                    if(source.GetProperty("ID").GetUInt32()!=player.ObjId||source.GetProperty("Token").GetUInt64()!=playerLife.Token)continue;
                    var received=GoWorldThreatFactsProtocolWire.DecodeGameEvidenceSlot(bytes.AsSpan(i*GoWorldThreatFactsProtocolWire.GameEvidenceBytes,GoWorldThreatFactsProtocolWire.GameEvidenceBytes),
                        stored.GetProperty("HasNativeQualification").GetBoolean());
                    if(received?.Creation!=expectedCreation)continue;
                    check(stored.GetProperty("WorldRevision").GetUInt64()==actor.GetProperty("WorldFactsAck").GetProperty("WorldRevision").GetUInt64(),
                        "Go evidence and ACK belong to the same committed revision");
                    result["Go_received_Game_evidence"]=new{world_revision=stored.GetProperty("WorldRevision").GetUInt64(),
                        source=source.Clone(),creation=received.Creation,received.UnmodifiedDamageHistory,received.NativeIdentityDamage,
                        native_multisource_runtime_activated=true};
                    check(received.UnmodifiedDamageHistory&&received.NativeIdentityDamage&&received.Creation.UnmodifiedDamageInput,
                        "actual fresh ungrouped original NPC proves cumulative unmodified Damage and no unsupported owner history");
                    return true;
                }
            }
            return false;
        },"actual Game mutation evidence reaches the exact Go owner table and revision").ConfigureAwait(false);
        JsonElement[] ReadActions()=>view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object&&MatchesObservedNpcActionLife(a,birth))
            .Select(e=>e.GetProperty("action_ack").Clone()).ToArray();
        await Wait(()=>{
            var actions=ReadActions();
            return actions.Any(a=>a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.SetTarget&&a.GetProperty("Status").GetUInt16()==(ushort)GoZoneActionStatus.Applied)&&
                actions.Any(a=>a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.UseBasicSkill&&a.GetProperty("Status").GetUInt16()==(ushort)GoZoneActionStatus.Applied);
        },"reactive target and original Basic both have applied Go action receipts").ConfigureAwait(false);
        if(retargetControl!=null)result["two_source_retarget"]=await retargetControl().ConfigureAwait(false);
        else result["two_source_retarget_executed"]=false;
        Save();
        JsonElement[] Backoffs()=>view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
            Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)&&s.TryGetProperty("attack_backoff",out var b)&&b.ValueKind==JsonValueKind.Object)
            .Select(e=>e.GetProperty("scene").Clone()).ToArray();
        bool MovingBackoff()=>Backoffs().Any(s=>s.GetProperty("attack_backoff").GetProperty("stage").GetString()=="moving");
        var beforeBackoffPosition=Read(Position);
        // Approach through the SAME canonical TCP socket, in small original CS
        // steps. Never place the NPC, rewrite a shape or grant a skill. A hit
        // at ordinary melee range alone need not execute attack_Base backoff.
        var closeInputs=new List<object>();result["Player_close_range_CS"]=closeInputs;
        var previousTick=Stopwatch.GetTimestamp();
        async Task WalkPlayerStep(Func<Npc,Vector2> destination,float margin,float maximumStep,List<object> inputs,string label)
        {
            await Task.Delay(100,token).ConfigureAwait(false);
            var prepared=Read(npc=>{
                var free=player.Hp>0&&!player.DisabledSetPosition&&player.Transform.Parent==null&&player.Transform.StickyParent==null;
                if(!free){
                    result["blocked_Player_input"]=new{label,player.Hp,player.DisabledSetPosition,
                        parent=player.Transform.Parent!=null,sticky_parent=player.Transform.StickyParent!=null,
                        NPC_HP=npc.Hp,Player_World=new[]{player.Transform.World.Position.X,player.Transform.World.Position.Y,player.Transform.World.Position.Z}};
                    Save();
                }
                check(free,"canonical movement input retains the original live unparented Player");
                var p=player.Transform.World.Position;var goal=destination(npc);
                var delta=goal-new Vector2(p.X,p.Y);var distance=delta.Length();
                if(qualifiedPlayerMaximum.HasValue)
                    check(player.ModelId==18,"qualified Player model remains unchanged during the ground pull");
                var speed=(qualifiedPlayerMaximum??player.BaseMoveSpeed)*player.MoveSpeedMul;
                check(float.IsFinite(speed)&&speed>0,"close-range input uses original Player speed");
                var now=Stopwatch.GetTimestamp();var elapsed=(double)(now-previousTick)/Stopwatch.Frequency;
                var xy=new Vector2(p.X,p.Y);
                // Use the actual client interval, including receipt latency.
                // The old fixed80ms distance slowed this ordinary level1 Player
                // further whenever the canonical round trip took longer.
                // Keep headroom for height/quantization and the exact XYZ check.
                if(distance>margin)xy+=delta/distance*MathF.Min(distance-margin,MathF.Min(maximumStep,(float)(speed*elapsed*.9)));
                var z=world.Template.GetHeight(xy.X,xy.Y);
                check(float.IsFinite(z)&&z!=0,"close-range input uses the original terrain surface");
                var move=new UnitMoveType{Type=MoveTypeEnum.Unit,Time=unchecked((uint)Environment.TickCount64),
                    Flags=MoveTypeFlags.Moving,X=xy.X,Y=xy.Y,Z=z,ActorFlags=4,DeltaMovement=[0,0,0]};
                var packet=new PacketStream();packet.WriteBc(player.ObjId);packet.Write((byte)MoveTypeEnum.Unit);packet.Write(move);
                var raw=packet.GetBytes();var reader=new PacketStream(raw){StrictReads=true};
                check(reader.ReadBc()==player.ObjId&&reader.ReadByte()==(byte)MoveTypeEnum.Unit,"close-range CS names the exact canonical Player");
                var quantized=new UnitMoveType();quantized.Read(reader);var expected=new Vector3(quantized.X,quantized.Y,quantized.Z);
                check(raw.Length==36&&reader.LeftBytes==0&&Vector3.Distance(p,expected)<=speed*elapsed,
                    "close-range quantized input stays within unchanged actual-elapsed XYZ budget");
                return(raw,expected,now,distance,speed,elapsed,HP:player.Hp);
            });
            var seq=await send(CSOffsets.CSMoveUnitPacket,new PacketStream(prepared.raw)).ConfigureAwait(false);
            await Wait(()=>Read(_=>player.Transform.World.Position==prepared.expected),label,10).ConfigureAwait(false);
            inputs.Add(new{sequence=seq,body_hex=Convert.ToHexString(prepared.raw),destination_distance_before=prepared.distance,
                expected_World=new[]{prepared.expected.X,prepared.expected.Y,prepared.expected.Z},World_speed_mps=prepared.speed,
                elapsed_seconds=prepared.elapsed,XYZ_budget_m=prepared.speed*prepared.elapsed,Player_HP=prepared.HP});
            previousTick=prepared.now;
        }
        if(!returnOnly){
            for(var i=0;i<64&&!MovingBackoff();i++)
                await WalkPlayerStep(npc=>{var p=Position(npc);return new(p.X,p.Y);},.15f,.07f,closeInputs,
                    "original CS commits close-range Player movement").ConfigureAwait(false);
            await Wait(MovingBackoff,"original attack_Base executes backoff below its qualified geometric threshold").ConfigureAwait(false);
            result["backoff_start_World"]=Read(npc=>new{npc.IsOffGround,npc.Hp,
                movement=GameNpcMovementEligibilityLab.Capture(npc,new(world.Id,npc.Transform.InstanceId,npc.Transform.ZoneId))});Save();
            await Wait(()=>Backoffs().Any(s=>s.GetProperty("attack_backoff").GetProperty("goal_result").GetUInt32()==2&&s.GetProperty("phase").GetString()=="chasing"),
                "backoff completes through its applied Stop and fresh World capture").ConfigureAwait(false);
            var backoffScenes=Backoffs();
            var encounterEvents=view.Events.Skip(eventStart).ToArray();
            result["backoff_finish_World"]=Read(npc=>new{npc.IsOffGround,npc.Hp,
                movement=GameNpcMovementEligibilityLab.Capture(npc,new(world.Id,npc.Transform.InstanceId,npc.Transform.ZoneId))});
            result["attack_backoff_scenes"]=backoffScenes;Save();
            var firstMoving=Array.FindIndex(encounterEvents,e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
                Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)&&s.TryGetProperty("attack_backoff",out var b)&&b.ValueKind==JsonValueKind.Object&&
                b.GetProperty("stage").GetString()=="moving");
            check(firstMoving>=0&&encounterEvents.Skip(firstMoving+1).Any(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object&&
                MatchesObservedNpcActionLife(a,birth)&&a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.Move&&
                a.GetProperty("Status").GetUInt16()==(ushort)GoZoneActionStatus.Applied),"World applies movement after the native backoff branch");
            var afterBackoffPosition=Read(Position);
            check(Vector3.Distance(beforeBackoffPosition,afterBackoffPosition)>.001f,"backoff produces a confirmed nonzero World position change");
            var motionScenes=backoffScenes.Where(s=>s.TryGetProperty("last_attack_move",out var m)&&m.ValueKind==JsonValueKind.Object&&
                m.GetProperty("can_turn").GetBoolean()&&m.GetProperty("strafe").GetBoolean()).ToArray();
            check(motionScenes.Length>0&&motionScenes.Any(s=>{
                var m=s.GetProperty("last_attack_move");var t=m.GetProperty("target");
                return m.GetProperty("speed_column").GetUInt32()==3&&
                    BitConverter.SingleToUInt32Bits(m.GetProperty("run_urgency").GetSingle())==0x3fb33333&&
                    t.GetProperty("ID").GetUInt32()==playerLife.ObjId&&t.GetProperty("WorldToken").GetUInt64()==playerLife.Token&&
                    t.GetProperty("Generation").GetUInt64()>0&&t.GetProperty("LocalSession").GetUInt64()>0;
            }),"same-life source run2/category3 and current CanTurn permit separate strafe body target");
            var facing=Read(npc=>{
                var n=Position(npc);var p=player.Transform.World.Position;var yaw=npc.Transform.World.Rotation.Z;
                var forward=new Vector2(-MathF.Sin(yaw),MathF.Cos(yaw));var toPlayer=new Vector2(p.X-n.X,p.Y-n.Y);
                check(toPlayer.Length()>.01f,"backoff leaves a nonzero Player-facing direction");
                var toward=Vector2.Dot(forward,Vector2.Normalize(toPlayer));
                var displacement=new Vector2(n.X-beforeBackoffPosition.X,n.Y-beforeBackoffPosition.Y);
                var along=Vector2.Dot(forward,displacement);
                var facts=GameNpcMovementEligibilityLab.Capture(npc,new(world.Id,npc.Transform.InstanceId,npc.Transform.ZoneId));
                check(facts.TurnFactsCaptured&&facts.CanTurn&&!facts.ControllerPresent,"World independently confirms current original turn facts");
                check(facts.BaseMoveSpeed==5.4f&&facts.MoveSpeedMul==1f&&facts.EffectiveMoveSpeed==5.4f,
                    "the same World authority changes original source NPC from idle Walk to combat Run");
                check(toward>.9f&&along<-.01f,"World confirms backward displacement while body remains toward the actual Player");
                return new{yaw_radians=yaw,forward=new[]{forward.X,forward.Y},Player_direction_dot=toward,displacement_along_body=along,
                    source_turn_facts=facts,scope="World current-root/yaw projection; no native angular smoothing or animation parity"};
            });
            result["strafe_World_facing"]=facing;result["strafe_body_target_confirmed"]=true;
            result["backoff_World_positions"]=new{before=new[]{beforeBackoffPosition.X,beforeBackoffPosition.Y,beforeBackoffPosition.Z},
                after=new[]{afterBackoffPosition.X,afterBackoffPosition.Y,afterBackoffPosition.Z}};
            result["attack_backoff_scenes"]=backoffScenes;result["backoff_completed"]=true;
        }
        if(returnOnly){
            // This destination was qualified by the existing Go source planner and
            // static-scene test. It is an explicit Player input, not a native roam
            // draw, an NPC teleport or a clearance grant for the actual NPC route.
            using var pullWitness=JsonDocument.Parse(File.ReadAllBytes(routeWitnessPath));
            var pull=pullWitness.RootElement.GetProperty("PlayerReturnPull");
            var points=pull.GetProperty("Points");var endpoint=points[points.GetArrayLength()-1];
            var pullGoal=new Vector2(endpoint[0].GetSingle(),endpoint[1].GetSingle());
            var expectedPullModel=Read(npc=>npc.ModelId);
            check(pull.GetProperty("BidirectionalStaticSeparation").GetBoolean()&&points.GetArrayLength()>=2&&
                pull.GetProperty("Evidence").GetProperty("Agent").GetProperty("ModelID").GetUInt32()==expectedPullModel,
                "long-return Player destination has the same source navigation and physical geometry");
            var pullInputs=new List<object>();result["Player_long_return_CS"]=pullInputs;
            result["source_qualified_Player_pull"]=pull.Clone();
            Save();
            var pullPointIndex=1;
            Vector2 NextPullPoint(Npc _)
            {
                var p=player.Transform.World.Position;
                while(pullPointIndex<points.GetArrayLength()-1)
                {
                    var point=points[pullPointIndex];
                    if(Vector2.Distance(new(p.X,p.Y),new(point[0].GetSingle(),point[1].GetSingle()))>.12f)break;
                    pullPointIndex++;
                }
                var next=points[pullPointIndex];return new(next[0].GetSingle(),next[1].GetSingle());
            }
            for(var i=0;i<128&&Read(npc=>{var p=player.Transform.World.Position;
                return Vector2.Distance(new(p.X,p.Y),pullGoal)>.12f&&(!returnOnly||Vector3.Distance(Position(npc),returnAnchor)<=4);});i++)
                await WalkPlayerStep(NextPullPoint,.08f,.4f,pullInputs,"original CS follows source-qualified long-return route points").ConfigureAwait(false);
            result["Player_pull_route_point_index"]=pullPointIndex;
            result["Player_pull_destination_World"]=new[]{pullGoal.X,pullGoal.Y};
            result["Player_pull_gap_m"]=Read(_=>{var p=player.Transform.World.Position;return Vector2.Distance(new(p.X,p.Y),pullGoal);});
            Save();
            if(!returnOnly)check(Read(_=>{var p=player.Transform.World.Position;return Vector2.Distance(new(p.X,p.Y),pullGoal);})<=.12f,
                "canonical Player reached the source-qualified long-return destination");
            // For the return-focused control, stop input as soon as the NPC has
            // travelled enough. No extra close-range backoff preparation consumes
            // the original Character's finite life. Backoff is a separate
            // previously demonstrated component, never reported as exercised here.
            await Wait(()=>Read(npc=>{
                check(player.Hp>0&&ReferenceEquals(npc.CurrentTarget,player)&&ReferenceEquals(npc.CurrentAggroTarget,player),
                    "long-return stimulus retains the same live canonical attention");
                return Vector3.Distance(Position(npc),returnAnchor)>(returnOnly?4:3);
            }),"actual original source NPC chases beyond its return Stop radius").ConfigureAwait(false);
        }
        var beforeEofPosition=Read(Position);
        result["before_EOF_World_position"]=new[]{beforeEofPosition.X,beforeEofPosition.Y,beforeEofPosition.Z};
        result["before_EOF_distance_to_observed_attack_position_m"]=Vector3.Distance(beforeEofPosition,returnAnchor);
        result["action_receipts_before_EOF"]=ReadActions();Save();
        await eof().ConfigureAwait(false);
        var afterEofPosition=Read(Position);
        result["after_EOF_World_position"]=new[]{afterEofPosition.X,afterEofPosition.Y,afterEofPosition.Z};
        result["after_EOF_distance_to_observed_attack_position_m"]=Vector3.Distance(afterEofPosition,returnAnchor);
        Save();
        await Wait(()=>Read(npc=>{
            var returned=view.Events.Skip(eventStart).Any(e=>e.TryGetProperty("scene",out var s)&&s.ValueKind==JsonValueKind.Object&&
                Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef)&&
                s.GetProperty("phase").GetString()=="returned"&&s.GetProperty("completed_encounters").GetUInt64()==1);
            return returned&&npc.AggroTable.IsEmpty&&npc.CurrentTarget==null&&npc.CurrentAggroTarget==null&&!npc.IsInBattle;
        }),"real canonical EOF purges last Damage relationship, exact target clear and route return").ConfigureAwait(false);
        var returnedPosition=Read(Position);
        var distance=Vector3.Distance(returnedPosition,returnAnchor);
        // The first observed target may follow its commit by one capture/scan;
        // this World check is deliberately a3m observed-pose bound, not a
        // claim that the sampled anchor equals the request-time refpoint.
        check(distance<=3,"World position returned near the observed original attack location");
        result["returned_World_position"]=new[]{returnedPosition.X,returnedPosition.Y,returnedPosition.Z};
        var returnActions=ReadActions();result["action_receipts_after_return"]=returnActions;
        var clearIndex=Array.FindLastIndex(returnActions,a=>a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.ClearTarget&&
            a.GetProperty("Status").GetUInt16() is (ushort)GoZoneActionStatus.Applied or (ushort)GoZoneActionStatus.NoChange);
        static Vector3 AckPosition(JsonElement a){var p=a.GetProperty("WorldPosition");return new(p[0].GetSingle(),p[1].GetSingle(),p[2].GetSingle());}
        var beforeClear=returnActions.Take(Math.Max(clearIndex,0)).LastOrDefault(a=>
            a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.Move&&
            a.GetProperty("Status").GetUInt16() is (ushort)GoZoneActionStatus.Applied or (ushort)GoZoneActionStatus.NoChange);
        check(clearIndex>=0&&beforeClear.ValueKind==JsonValueKind.Object,"long return has an exact clear ACK and preceding confirmed World pose");
        var previousReturn=AckPosition(beforeClear);var translatedSteps=0;var translatedDistance=0f;
        foreach(var ack in returnActions.Skip(clearIndex+1).Where(a=>
            a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.Move&&
            a.GetProperty("Status").GetUInt16()==(ushort)GoZoneActionStatus.Applied))
        {
            var current=AckPosition(ack);var step=Vector3.Distance(current,previousReturn);
            if(step>.01f){translatedSteps++;translatedDistance+=step;}
            previousReturn=current;
        }
        var translatedReturn=translatedSteps>=3&&translatedDistance>.5f;
        if(returnOnly)check(translatedReturn&&Vector3.Distance(beforeEofPosition,returnedPosition)>.5f,
            "World applies translated same-life return after exact target clear, before final Stop");
        result["translated_return_after_ClearTarget"]=translatedReturn;
        result["translated_return_steps_after_ClearTarget"]=translatedSteps;
        result["translated_return_distance_after_ClearTarget_m"]=translatedDistance;
        result["observed_return_displacement_m"]=Vector3.Distance(beforeEofPosition,returnedPosition);
        result["distance_to_first_observed_attack_position_m"]=distance;
        result["observed_attention_position"]=new[]{returnAnchor.X,returnAnchor.Y,returnAnchor.Z};
        result["Player_EOF_joined"]=true;result["return_completed"]=true;
        result["passed"]=true;Save();return result;
    }
}
