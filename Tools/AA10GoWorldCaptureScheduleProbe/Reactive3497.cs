#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;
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
            ["scope"]="original3497 single canonical positive Damage source; original CS attack, World target/Basic/EOF/return; no multi-target ranking or native attack pipe/backoff parity",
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
                if(clock.Elapsed>TimeSpan.FromSeconds(45)){result["timeout"]=label;Save();throw new TimeoutException(label);}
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
        result["action_receipts_before_EOF"]=ReadActions();Save();
        await eof().ConfigureAwait(false);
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
        result["distance_to_first_observed_attack_position_m"]=distance;
        result["observed_attention_position"]=new[]{returnAnchor.X,returnAnchor.Y,returnAnchor.Z};
        result["Player_EOF_joined"]=true;result["return_completed"]=true;
        result["passed"]=true;Save();return result;
    }
}
