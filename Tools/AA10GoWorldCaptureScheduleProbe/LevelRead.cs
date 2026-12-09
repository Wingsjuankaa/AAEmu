#nullable enable
using System.Diagnostics;
using System.Text.Json;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    internal static async Task<Dictionary<string, object?>> RunCanonicalLevelReadControlAsync(string output,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth birth, Character player,
        GoWorldDirectLifeHandle playerLife, CancellationToken ct, Action<bool,string> check)
    {
        var owner=backend.Owner; var ticket=owner.Ticket; var reads=new List<object>(); var consumedEvents=new HashSet<string>();
        static int[] Words(GoActorDigest digest) { var b=new byte[32];digest.Write(b);return b.Select(x=>(int)x).ToArray(); }
        static object Life(GoWorldThreatLife l)=>new { l.Token,ID=l.ObjId,Kind=(byte)l.Kind,SnapshotSHA256=Words(l.SnapshotSha256) };
        async Task<GoWorldActorLevelPairLab> Capture()
        {
            var timer=Stopwatch.StartNew();
            while(true)
            {
                ct.ThrowIfCancellationRequested();
                var pair=await owner.CaptureActorLevelPairAsync(ticket,birth.Life,playerLife).WaitAsync(ct).ConfigureAwait(false);
                if(pair.Available)return pair;
                if(timer.Elapsed>TimeSpan.FromSeconds(15))throw new TimeoutException("current exact level pair confirmed");
                await Task.Delay(10,ct).ConfigureAwait(false);
            }
        }
        async Task<JsonElement> Read(GoWorldActorLevelPairLab pair)
        {
            var command=JsonSerializer.SerializeToElement(ticket.Activation).EnumerateObject().ToDictionary(p=>p.Name,p=>(object?)p.Value.Clone());
            command["command"]="request_level_pair";
            command["pair_witness"]=new { Available=true,Caster=Life(pair.Caster),Target=Life(pair.Target),pair.CasterRevision,pair.TargetRevision,PairBaselineDigest=Words(pair.PairBaselineDigest) };
            using var timeout=CancellationTokenSource.CreateLinkedTokenSource(ct);timeout.CancelAfter(TimeSpan.FromSeconds(10));
            await backend.Worker.SendControlAsync(command,timeout.Token).ConfigureAwait(false);
            var result=await backend.Worker.WaitForEventAsync("level_read_result",ticket.Key.JoinInstanceId,timeout.Token,e=>{
                if(consumedEvents.Contains(e.GetRawText()))return false;
                var w=e.GetProperty("level_read").GetProperty("Witness");
                return w.GetProperty("CasterRevision").GetUInt64()==pair.CasterRevision &&
                    w.GetProperty("TargetRevision").GetUInt64()==pair.TargetRevision &&
                    w.GetProperty("PairBaselineDigest").EnumerateArray().Select(x=>x.GetInt32()).SequenceEqual(Words(pair.PairBaselineDigest));
            }).ConfigureAwait(false);
            check(reads.Count<100,"bounded level read control event budget");
            consumedEvents.Add(result.GetRawText());reads.Add(result.Clone());return result;
        }
        async Task<(GoWorldActorLevelPairLab Pair,JsonElement Event)> CurrentRead()
        {
            var timer=Stopwatch.StartNew();
            while(true)
            {
                var pair=await Capture().ConfigureAwait(false);var e=await Read(pair).ConfigureAwait(false);
                if(e.GetProperty("level_read").GetProperty("Available").GetBoolean())
                {
                    var v=e.GetProperty("level_read").GetProperty("snapshot").GetProperty("Value");
                    check(v.GetProperty("Domain").GetByte()==pair.Value.Domain && v.GetProperty("Caster").GetByte()==pair.Value.Caster &&
                        v.GetProperty("Target").GetByte()==pair.Value.Target,"actual World primary level bytes cross the live C#->Go private stream");
                    return (pair,e);
                }
                if(timer.Elapsed>TimeSpan.FromSeconds(15))throw new TimeoutException("current Go level pair response");
            }
        }
        var before=await CurrentRead().ConfigureAwait(false);
        check(before.Pair.Value.Target==1 && await owner.IsActorLevelPairCurrentAsync(ticket,before.Pair).WaitAsync(ct).ConfigureAwait(false),
            "original level-one Character has a current exact pair witness");
        int expInput=0; byte currentLevel=0; int initialHp=0; int resultingHp=0;
        WorldMutationGate.Run(world,()=>{
            check(ReferenceEquals(world.GetUnit(player.ObjId),player) && player.Level==1 && player.Hp<=0,
                "level-up control follows the already captured original lethal Basic, on the same canonical Character");
            initialHp=player.Hp;
            expInput=checked(ExperienceManager.Instance.GetExpForLevel(2)-player.Experience+1);
            check(expInput>0,"experience input comes from original loaded level table");
            player.AddExp(expInput,false);
            currentLevel=player.Level;resultingHp=player.Hp;
            check(currentLevel>before.Pair.Value.Target && resultingHp>0,"original AddExp applies the level and its own vital refill");
        });
        check(!await owner.IsActorLevelPairCurrentAsync(ticket,before.Pair).WaitAsync(ct).ConfigureAwait(false),
            "old World witness cannot survive same-life level-up");
        var after=await CurrentRead().ConfigureAwait(false);
        check(after.Pair.Caster==before.Pair.Caster && after.Pair.Target==before.Pair.Target && after.Pair.Value.Target==currentLevel,
            "same full lives publish the current level rather than their immutable BEGIN snapshot");
        var stale=await Read(before.Pair).ConfigureAwait(false);
        check(!stale.GetProperty("level_read").GetProperty("Available").GetBoolean() &&
            !stale.GetProperty("level_read").TryGetProperty("snapshot",out _),
            "old H4 pair request is unavailable without leaked level operands");
        var result=new Dictionary<string,object?> { ["passed"]=true,["before"]=before.Pair,["after"]=after.Pair,
            ["original_AddExp_input"]=expInput,["HP_before_original_levelup"]=initialHp,["HP_after_original_levelup"]=resultingHp,
            ["reads"]=reads,["same_lives"]=true,["manual_Level_HP_or_H4_assignment"]=false,
            ["read_is_not_target_attack_or_freshness_authority"]=true,["AI13_enabled"]=false };
        Save(Path.Combine(output,"canonical-level-read-control.json"),result);return result;
    }
}
