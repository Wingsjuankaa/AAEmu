using System.Reflection;
using System.Runtime.CompilerServices;
using System.Security.Cryptography;
using AAEmu.Commons.Network;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    // Existing real Character constructor/initializers, never its historical
    // PlayerBody helper: the original writer reads this Unit's current pose.
    static Character ScenePlayer(WorldInstance world, uint id, float x, float y, float z)
    {
        var player = OriginalGameFixtures.Player(world, new OriginalGameFixtures.PacketCapture(), id);
        player.Transform.InstanceId = world.Id;
        player.Transform.Local.SetPosition(x, y, z); // Controlled initial fixture DATA, not a movement action.
        world.AddObject(player);
        Check(ReferenceEquals(world.GetUnit(id), player) && ReferenceEquals(player.ParentWorld, world),
            "original World.AddObject indexes the exact Character in its runtime World");
        return player;
    }
    static byte[] CurrentPlayerBody(Character player)
    {
        var stream = new PacketStream();
        new SCUnitStatePacket(player).WriteWzBody(stream, player.Transform.World.Position, null);
        return stream.GetBytes();
    }
    static async Task RejectPlayer(Func<Task> action, string why)
    {
        try { await action(); }
        catch (GoActorProtocolException) { checks++; return; }
        throw new Exception(why);
    }
    static void RemoveFixturePlayer(Character player)
    {
        Check(ReferenceEquals(player.ParentWorld.GetUnit(player.ObjId), player), "fixture cleanup still owns the exact indexed Character");
        Check(player.ParentWorld.RemoveObject(player), "original World.RemoveObject removes Character instance indices");
        // AddObject registers both indices; RemoveObject intentionally retains
        // the WorldManager index. Release that fixture-owned root explicitly.
        Check(WorldManager.Instance.TryRemoveCharacter(player.ObjId), "original WorldManager removal releases its Character root");
    }
    static void ReleaseRemainingPlayerRoots(Character player)
    {
        // Failure cleanup has no acceptance assertions: preserve the original
        // test failure if production already changed an index unexpectedly.
        var world = player.ParentWorld;
        if (world != null && ReferenceEquals(world.GetUnit(player.ObjId), player)) world.RemoveObject(player);
        if (ReferenceEquals(WorldManager.Instance.GetCharacterByObjId(player.ObjId), player))
            WorldManager.Instance.TryRemoveCharacter(player.ObjId);
    }
    static object PlayerState(Character player) => new {
        player.ObjId, player.Hp, player.Mp, runtime = player.ParentWorld.Id,
        transform_instance = player.Transform.InstanceId, zone = player.Transform.ZoneId,
        xyz = new[] { player.Transform.World.Position.X, player.Transform.World.Position.Y, player.Transform.World.Position.Z },
        identity_observation_only = RuntimeHelpers.GetHashCode(player), player.GameActorLifeEnded,
        indexed_exact = ReferenceEquals(player.ParentWorld.GetUnit(player.ObjId), player)
    };
    static bool HasObservation(System.Text.Json.JsonElement value, uint id, ulong token, GoActorKind kind)
    {
        if (!value.TryGetProperty("normal_instance_id", out var instance) || instance.GetUInt32() != 7 ||
            !value.TryGetProperty("actor", out var actor) || actor.GetProperty("Kind").GetString() != "actor_observation") return false;
        var reference = actor.GetProperty("Actor").GetProperty("Ref");
        return reference.GetProperty("ID").GetUInt32() == id && reference.GetProperty("WorldToken").GetUInt64() == token &&
            reference.GetProperty("Kind").GetByte() == (byte)kind;
    }
    readonly record struct PlayerRoots(WeakReference Character, Task<GoWorldDirectLifeHandle> Admission,
        Task<GoActorBridgeRetirementResult> Retirement, Task<GoWorldDirectLifeHandle> Readmission);

    [MethodImpl(MethodImplOptions.NoInlining)]
    static async Task<PlayerRoots> ExercisePlayer(Scene s, Birth npc, List<object> evidence)
    {
        Character? player = null, foreign = null;
        try
        {
            player = await s.World.Read(() => {
                Check(s.First.TryGetNpc(npc.Id, out var actual, out _), "current factory NPC before nearby Player creation");
                var p = actual.Transform.World.Position;
                return ScenePlayer(s.Data.First, 1698, p.X + 2f, p.Y, p.Z);
            });
            foreign = await s.World.Read(() => ScenePlayer(s.Data.Second, 1699, 960f, 456.5f, 78.125f));
            var before = s.Directory.Summary;
            await RejectPlayer(() => s.First.AdmitPlayerAsync(s.First.Ticket, foreign), "other-World Character must not enter this owner");
            Check(!s.First.Summary.Closed && s.Directory.Summary.LiveActors == before.LiveActors,
                "other-World rejection preserves current assignment and actor membership");
            var expected = await s.World.Read(() => CurrentPlayerBody(player));
            var admission = s.First.AdmitPlayerAsync(s.First.Ticket, player);
            var life = await admission.WaitAsync(TimeSpan.FromSeconds(5));
            Check(life.Kind == GoActorKind.Player && life.Token != npc.Life.Token && life.Assignment == npc.Life.Assignment,
                "NPC and Player use distinct lives within the exact same owner assignment");
            var expectedSha = Convert.ToHexString(SHA256.HashData(expected));
            Check(s.Actor.Frames.Any(f => f.Direction == "world_to_go" && f.Opcode == 7 && f.ObservedInstanceId == 7 &&
                Convert.ToHexString(SHA256.HashData(Convert.FromHexString(f.Hex).AsSpan(4))) == expectedSha),
                "actual Player body7 bytes equal the original writer on current Unit and pose");
            await s.First.PumpWorldAsync(2);
            var npcObservation = await s.Worker.WaitWhere(e => HasObservation(e, npc.Id, npc.Life.Token, GoActorKind.Npc), "same-owner NPC H4 observation");
            var playerObservation = await s.Worker.WaitWhere(e => HasObservation(e, player.ObjId, life.Token, GoActorKind.Player), "same-owner Player H4 observation");
            Check(playerObservation.GetProperty("summary").GetProperty("Actors").GetProperty("Players").GetInt32() == 1 &&
                playerObservation.GetProperty("summary").GetProperty("Actors").GetProperty("NPCs").GetInt32() == 1,
                "one actual Go owner contains both operational actor kinds");
            evidence.Add(new { phase = "same-owner-observed", life, NPC = npc.Life, player = await s.World.Read(() => PlayerState(player)),
                original_body_sha256 = expectedSha, original_body_hex = Convert.ToHexString(expected), npcObservation, playerObservation });

            var retirement = s.First.RetirePlayerAsync(s.First.Ticket, player, life);
            var retired = await retirement.WaitAsync(TimeSpan.FromSeconds(5));
            Check(retired.Retired && retired.Mode == GoActorBridgeRetireMode.ReplicaOnly && retired.Life == life,
                "Player retirement is the exact ReplicaOnly transition");
            await s.World.Dispatch(() => {
                Check(ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player) && player.Hp == 1000 && !player.GameActorLifeUnavailable,
                    "retiring replica preserves canonical Character, ID, HP and World life");
                Check(s.First.TryGetNpc(npc.Id, out var actual, out var current) && current == npc.Life && actual.HasWorldAggroAuthority &&
                    actual.GameAggroFacts is { } source && source.Summary.Capturing && source.Summary.AuthorityAttached,
                    "NPC life and its canonical facts authority survive Player retirement");
            });
            Check(!s.Directory.TryGetLive(Endpoint(7), player.ObjId, out _), "retired Player is absent from current directory");
            var readmission = s.First.AdmitPlayerAsync(s.First.Ticket, player);
            var fresh = await readmission.WaitAsync(TimeSpan.FromSeconds(5));
            Check(fresh.Token != life.Token && fresh.Kind == life.Kind, "same canonical Character readmits with a fresh Go life");
            await RejectPlayer(() => s.First.RetirePlayerAsync(s.First.Ticket, player, life), "old life cannot retire readmitted Player");
            Check(!s.First.Summary.Closed && s.Directory.TryGetLive(Endpoint(7), player.ObjId, out var live) && live.Token == fresh.Token,
                "old-life rejection preserves the new live lease");
            await s.First.PumpWorldAsync(2);
            await s.Worker.WaitWhere(e => HasObservation(e, player.ObjId, fresh.Token, GoActorKind.Player), "fresh-life Player observation");
            evidence.Add(new { phase = "same-Character-new-replica-life", old_life = life, new_life = fresh,
                player = await s.World.Read(() => PlayerState(player)), NPC = npc.Life });
            Save(Path.Combine(s.Output, "player-scene-progress.json"), evidence);

            var weak = new WeakReference(player);
            await s.Worker.WaitForExit(0, 20);
            evidence.Add(new { phase = "process-exited-before-World-disconnect-barrier", first = s.First.Summary, second = s.Second.Summary,
                player = await s.World.Read(() => PlayerState(player)) });
            Save(Path.Combine(s.Output, "player-scene-progress.json"), evidence);
            // Process exit is not the Commons EOF callback. Revoke publishes
            // its cleanup/drain boundary before this observable signal.
            await Until(() => (s.First.Summary.Revoking || s.First.Summary.Closed) &&
                (s.Second.Summary.Revoking || s.Second.Summary.Closed), "both real transport-loss callbacks reached their owners");
            await s.First.DrainAsync(); await s.Second.DrainAsync();
            evidence.Add(new { phase = "World-owner-drained-after-disconnect", first = s.First.Summary, second = s.Second.Summary,
                player = await s.World.Read(() => PlayerState(player)) });
            Save(Path.Combine(s.Output, "player-scene-progress.json"), evidence);
            await s.World.Dispatch(() => {
                Check(s.First.Summary.Closed && s.Second.Summary.Closed, "observed owner revocation has completed its actual cleanup");
                Check(ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player), "owner close preserves canonical World Character index");
                Check(player.Hp == 1000, "owner close preserves canonical Character HP");
                Check(!s.Data.First.GetAllUnits().OfType<AAEmu.Game.Models.Game.NPChar.Npc>().Any(), "owner close cleans its owned factory NPC");
                RemoveFixturePlayer(player); player = null;
                RemoveFixturePlayer(foreign); foreign = null;
            });
            return new(weak, admission, retirement, readmission);
        }
        finally
        {
            await s.World.Dispatch(() => {
                if (player != null) { ReleaseRemainingPlayerRoots(player); player = null; }
                if (foreign != null) { ReleaseRemainingPlayerRoots(foreign); foreign = null; }
            });
        }
    }
    static async Task RunPlayerScene(string binary, string output)
    {
        await using var s = new Scene(output); await s.Open(binary, 10, expectedNpcSlots: 1);
        var npc = await s.Spawn(s.First, 0, 1); var evidence = new List<object>();
        var roots = await ExercisePlayer(s, npc, evidence);
        for (var i = 0; i < 6 && roots.Character.IsAlive; i++) { GC.Collect(); GC.WaitForPendingFinalizers(); GC.Collect(); await Task.Delay(15); }
        Check(!roots.Character.IsAlive && roots.Admission.IsCompletedSuccessfully && roots.Retirement.IsCompletedSuccessfully && roots.Readmission.IsCompletedSuccessfully,
            "completed public Tasks and closed owner retain no fixture Character after explicit World roots are removed");
        Check(!s.Actor.Frames.Any(f => f.Opcode == GoZoneActionProtocolWire.RequestOpcode), "Player prerequisite emits no movement/attack action");
        await s.Record("finished");
        var writer = typeof(SCUnitStatePacket).GetMethod(nameof(SCUnitStatePacket.WriteWzBody))!;
        Save(Path.Combine(output, "player-scene.json"), new { evidence, retained_completed_tasks = 3, weak_character_collected = true,
            writer_mvid = writer.Module.ModuleVersionId, writer_il_sha256 = Convert.ToHexString(SHA256.HashData(writer.GetMethodBody()!.GetILAsByteArray()!)),
            no_PlayerBody_historical_helper = true, synthetic_DATA129 = true, detection_or_chase_accepted = false,
            no_Game_logout_or_login = true, productive_World_scheduler = false });
    }
}
