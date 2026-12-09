#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Text.Json;
using AAEmu.Commons.Network;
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
    // Same canonical socket and original CS handlers. This control never
    // assigns NPC/player HP, aggro, target, pose or original skill state.
    static async Task<Dictionary<string,object?>> ObserveReactive3497Async(string output,GoZoneBackendHost backend,
        WorldInstance world,GoZoneBackendHostBirth birth,HostedWorkerView view,Character player,
        GoWorldDirectLifeHandle playerLife,Func<ushort,PacketStream,Task<long>> send,Func<Task> eof,
        CancellationToken token,Action<bool,string> check)
    {
        var eventStart=view.Events.Length;
        var result=new Dictionary<string,object?>{["passed"]=false,["NPC_life"]=birth.Life,["Player_life"]=playerLife,
            ["scope"]="original3497 single canonical positive Damage source; original CS attack/movement, qualified ground backoff candidate and World target/Basic/Stop/EOF/return; full strafe/run/AI scheduler and multi-target ranking remain open",
            ["manual_pose_HP_target_aggro_skill_or_level_assignment"]=false};
        var samples=new List<object>();result["World_samples"]=samples;
        void Save()=>File.WriteAllText(Path.Combine(output,"reactive3497.json"),JsonSerializer.Serialize(result,Json));
        T Read<T>(Func<Npc,T> action)
        {
            T value=default!;
            WorldMutationGate.Run(world,()=>{
                check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life&&
                    ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc)&&npc.TemplateId==3497&&npc.Hp>0,
                    "reactive3497 retains its original live World NPC");
                value=action(npc);
            });
            return value;
        }
        async Task Wait(Func<bool> ready,string label)
        {
            var clock=Stopwatch.StartNew();
            while(!ready())
            {
                token.ThrowIfCancellationRequested();
                if(clock.Elapsed>TimeSpan.FromSeconds(45)){
                    result["timeout"]=label;
                    result["timeout_NPC_World"]=Read(npc=>new{position=new[]{Position(npc).X,Position(npc).Y,Position(npc).Z},
                        npc.Hp,npc.IsInBattle,target=npc.CurrentTarget?.ObjId,aggro_target=npc.CurrentAggroTarget?.ObjId,
                        aggro_rows=npc.AggroTable.Count});
                    result["timeout_last_scenes"]=view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("scene",out var s)&&
                        s.ValueKind==JsonValueKind.Object&&Probe.SameCanonicalGoRef(s.GetProperty("NPC"),birth.ActorRef))
                        .Select(e=>e.GetProperty("scene").Clone()).TakeLast(12).ToArray();
                    Save();throw new TimeoutException(label);
                }
                await Task.Delay(100,token).ConfigureAwait(false);
            }
        }
        static Vector3 Position(Npc npc){var p=npc.Transform.World.Position;return new(p.X,p.Y,p.Z);}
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
        Vector3 returnAnchor=default;
        await Wait(()=>Read(npc=>{
            var hasRow=npc.AggroTable.TryGetValue(player.ObjId,out var row)&&ReferenceEquals(row.Owner,player);
            var components=hasRow?row!.GetComponents():default;
            if(hasRow)
            {
                check(npc.AggroTable.Count==1&&components.Damage>0&&components.Heal==0&&components.Direct==0,
                    "reactive target retains only authentic Game Damage without fabricated Direct");
                damageSeen=true;
            }
            if(ReferenceEquals(npc.CurrentTarget,player)&&ReferenceEquals(npc.CurrentAggroTarget,player)&&npc.IsInBattle)
            {
                if(!targetSeen){returnAnchor=Position(npc);targetSeen=true;}
            }
            npcHitPlayer=player.Hp<before.Player_HP;
            if(samples.Count<256)samples.Add(new{npc_hp=npc.Hp,player_hp=player.Hp,npc.Level,aggro=components,
                target=npc.CurrentTarget?.ObjId,aggro_target=npc.CurrentAggroTarget?.ObjId,position=new[]{Position(npc).X,Position(npc).Y,Position(npc).Z}});
            return damageSeen&&targetSeen&&npcHitPlayer;
        }),"canonical CS attack produces Game Damage, reactive World target and original NPC Basic damage").ConfigureAwait(false);
        result["damage_seen"]=damageSeen;result["World_target_seen"]=targetSeen;
        result["original_NPC_Basic_damage_seen"]=npcHitPlayer;
        JsonElement[] ReadActions()=>view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object&&MatchesObservedNpcActionLife(a,birth))
            .Select(e=>e.GetProperty("action_ack").Clone()).ToArray();
        await Wait(()=>{
            var actions=ReadActions();
            return actions.Any(a=>a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.SetTarget&&a.GetProperty("Status").GetUInt16()==(ushort)GoZoneActionStatus.Applied)&&
                actions.Any(a=>a.GetProperty("Kind").GetUInt16()==(ushort)GoZoneActionKind.UseBasicSkill&&a.GetProperty("Status").GetUInt16()==(ushort)GoZoneActionStatus.Applied);
        },"reactive target and original Basic both have applied Go action receipts").ConfigureAwait(false);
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
        for(var i=0;i<64&&!MovingBackoff();i++)
        {
            await Task.Delay(100,token).ConfigureAwait(false);
            var prepared=Read(npc=>{
                check(player.Hp>0&&!player.DisabledSetPosition&&player.Transform.Parent==null&&player.Transform.StickyParent==null,
                    "close-range input retains the original live unparented canonical Player");
                var p=player.Transform.World.Position;var n=Position(npc);
                var delta=new Vector2(n.X-p.X,n.Y-p.Y);var distance=delta.Length();
                var speed=player.BaseMoveSpeed*player.MoveSpeedMul;
                check(float.IsFinite(speed)&&speed>0,"close-range input uses original Player speed");
                var xy=new Vector2(p.X,p.Y);
                if(distance>.15f)xy+=delta/distance*MathF.Min(distance-.15f,MathF.Min(.07f,speed*.04f));
                var z=world.Template.GetHeight(xy.X,xy.Y);
                check(float.IsFinite(z)&&z!=0,"close-range input uses the original terrain surface");
                var move=new UnitMoveType{Type=MoveTypeEnum.Unit,Time=unchecked((uint)Environment.TickCount64),
                    Flags=MoveTypeFlags.Moving,X=xy.X,Y=xy.Y,Z=z,ActorFlags=4,DeltaMovement=[0,0,0]};
                var packet=new PacketStream();packet.WriteBc(player.ObjId);packet.Write((byte)MoveTypeEnum.Unit);packet.Write(move);
                var raw=packet.GetBytes();var reader=new PacketStream(raw){StrictReads=true};
                check(reader.ReadBc()==player.ObjId&&reader.ReadByte()==(byte)MoveTypeEnum.Unit,"close-range CS names the exact canonical Player");
                var quantized=new UnitMoveType();quantized.Read(reader);var expected=new Vector3(quantized.X,quantized.Y,quantized.Z);
                var now=Stopwatch.GetTimestamp();var elapsed=(double)(now-previousTick)/Stopwatch.Frequency;
                check(raw.Length==36&&reader.LeftBytes==0&&Vector3.Distance(p,expected)<=speed*elapsed,
                    "close-range quantized input stays within unchanged actual-elapsed XYZ budget");
                return(raw,expected,now,distance);
            });
            var seq=await send(CSOffsets.CSMoveUnitPacket,new PacketStream(prepared.raw)).ConfigureAwait(false);
            await Wait(()=>Read(_=>player.Transform.World.Position==prepared.expected),"original CS commits close-range Player movement").ConfigureAwait(false);
            closeInputs.Add(new{sequence=seq,body_hex=Convert.ToHexString(prepared.raw),root_distance_before=prepared.distance,
                expected_World=new[]{prepared.expected.X,prepared.expected.Y,prepared.expected.Z}});
            previousTick=prepared.now;
        }
        await Wait(MovingBackoff,"original attack_Base executes backoff below its qualified geometric threshold").ConfigureAwait(false);
        await Wait(()=>Backoffs().Any(s=>s.GetProperty("attack_backoff").GetProperty("goal_result").GetUInt32()==2&&s.GetProperty("phase").GetString()=="chasing"),
            "backoff completes through its applied Stop and fresh World capture").ConfigureAwait(false);
        var backoffScenes=Backoffs();
        var encounterEvents=view.Events.Skip(eventStart).ToArray();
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
                "the same World authority changes original3497 from idle Walk to combat Run");
            check(toward>.9f&&along<-.01f,"World confirms backward displacement while body remains toward the actual Player");
            return new{yaw_radians=yaw,forward=new[]{forward.X,forward.Y},Player_direction_dot=toward,displacement_along_body=along,
                source_turn_facts=facts,scope="World current-root/yaw projection; no native angular smoothing or animation parity"};
        });
        result["strafe_World_facing"]=facing;result["strafe_body_target_confirmed"]=true;
        result["backoff_World_positions"]=new{before=new[]{beforeBackoffPosition.X,beforeBackoffPosition.Y,beforeBackoffPosition.Z},
            after=new[]{afterBackoffPosition.X,afterBackoffPosition.Y,afterBackoffPosition.Z}};
        result["attack_backoff_scenes"]=backoffScenes;result["backoff_completed"]=true;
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
        result["action_receipts_after_return"]=ReadActions();
        result["distance_to_first_observed_attack_position_m"]=distance;
        result["observed_attention_position"]=new[]{returnAnchor.X,returnAnchor.Y,returnAnchor.Z};
        result["Player_EOF_joined"]=true;result["return_completed"]=true;
        result["passed"]=true;Save();return result;
    }
}
