using System.Diagnostics;
using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    // All coordinates are WORLD. These are the two ends of the fixed original
    // gate route; height is sampled afresh by the original Game terrain loader.
    const float SceneGoalX = 15723.26171875f, SceneGoalY = 15086.3916015625f;
    const string SceneStaticSha = "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b";
    static object WholeJourneyConfiguration() => new {
        policy = "world-basic2-front-guard8172-lab-v1", basic_skill_id = 2, basic_max_range = 4, max_route_distance = 100,
        navigation = new {
            netmission = new { path = "/guard-assets/game/worlds/main_world/paths/061_058/netmission0.bai", sha256 = "a7c645b249fc4ed637923cbe2c79cc21d0026e257ef6590c301bb9e7aff44fca" },
            vertices = new { path = "/guard-assets/game/worlds/main_world/paths/061_058/vertsmission0.bai", sha256 = "85fed777559c5481bfb02ac6119dfe3f4cd5f23246325d807305862a73f8e2a6" },
            terrain = new { path = "/guard-assets/game/worlds/main_world/cells/015_014/client/terrain/heightmap.dat", sha256 = "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5" },
            models = new { path = "/movement.zgpack", sha256 = "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61" },
            path_block = new[] { 61, 58 }, terrain_cell = new[] { 15, 14 },
            goals = new[] { new { spawner_id = 100200, X = SceneGoalX, Y = SceneGoalY } }
        },
        static_source = new { path = "/guard-static.json", sha256 = SceneStaticSha },
        static_spec = new { SHA256 = SceneStaticSha, Records = 580, Parts = 1024,
            WorldMin = new { X = 15360, Y = 14336 }, WorldMax = new { X = 16384, Y = 15360 } }
    };

    // The same original Character constructor and initializers used by the
    // accepted fixture, without its historical hardcoded Scope129 preparation.
    // No Unit override, fake handoff relay, StateWorld or private zone write.
    static void InitialVisibleScenePlayer(WorldInstance world, OriginalGameFixtures.PacketCapture packets, out Character player)
    {
        player = new Character(new UnitCustomModelParams()) {
            ObjId = 1698, Id = 0x87654321, Name = "Jugador scene179", Level = 55, Hp = 1000, Mp = 500
        };
        player.Skills = new CharacterSkills(player); player.Abilities = new CharacterAbilities(player);
        player.VisualOptions = new CharacterVisualOptions(); player.Appellations = new CharacterAppellations(player);
        player.Buffs = new Buffs(player); player.Connection = new GameConnection(packets) { ActiveChar = player };
        player.Faction = FactionManager.Instance.GetFaction(FactionsEnum.HaranyaAlliance)
            ?? throw new InvalidOperationException("original faction149 required");
        player.OriginFaction = player.Faction;
        Check(player.Transform.ZoneId == 0, "new original Character starts without a prior zone handoff");
        player.ParentWorld = world;
        var z = world.Template.GeoData.GetHeight(new Vector3(SceneGoalX, SceneGoalY, 0));
        Check(float.IsFinite(z) && z != 0, "Player gate goal height comes from original terrain");
        player.Transform.Local.SetPosition(SceneGoalX, SceneGoalY, z);
        player.Transform.ZoneId = 179;
        world.AddObject(player); player.Show();
        Check(ReferenceEquals(world.GetUnit(player.ObjId), player) && player.IsVisible &&
            player.ParentWorld.Id == 7 && player.Transform.InstanceId == 7 && player.Transform.ZoneId == 179,
            "original AddObject/Show index visible Character in World179/copy7");
    }

    static async Task RunGuardScene(string binary, string output, string contentRoot, string extractedRoot)
    {
        var provision = OriginalGuardData.Initialize(contentRoot, extractedRoot);
        Check(WorldIntegration.RelayUnitDamagedToZone == null, "private scene has no legacy UnitDamaged delegate");
        Check(WorldIntegration.RelayUnitPointsToZone == null, "private scene has no legacy UnitPoints delegate");
        Check(WorldIntegration.RelayCastingStoppedToZone == null, "private scene has no legacy CastingStopped delegate");
        await using var s = new Scene(output, provision, wholeJourney: true);
        await s.Open(binary, 90, expectedNpcSlots: 1);
        var birth = await s.Spawn(s.First, 0, 1);
        var observedHome = await s.World.Read(() => {
            if (!s.First.TryGetNpc(birth.Id, out var npc, out var life) || life != birth.Life)
                throw new InvalidOperationException("original home life absent");
            return npc.Transform.World.Position;
        });
        var packets = new OriginalGameFixtures.PacketCapture();
        Character? player = null;
        GoZoneWorldCaptureSchedule? schedule = null;
        var worldFrames = new List<object>();
        var seenPhases = new List<string>();
        Exception? primary = null;
        try
        {
            var initial = await s.World.Read(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life, "scene starts from the committed original factory NPC");
                InitialVisibleScenePlayer(s.Data.First, packets, out player);
                Check(npc.Faction != null && player.Faction != null && (uint)npc.Faction.Id == 167 &&
                    (uint)npc.Faction.MotherId == 148 && (uint)player.Faction.Id == 149 &&
                    (uint)player.OriginFaction.Id == 149 && npc.CanAttack(player) && npc.CanSeeTarget(player),
                    "original faction and visibility guards admit the actual Character");
                return new { NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player),
                    original_CanAttack = npc.CanAttack(player), original_CanSeeTarget = npc.CanSeeTarget(player),
                    private_lab_only = true, legacy_damage_points_casting_delegates_null = true };
            });
            Save(Path.Combine(output, "scene-initial.json"), initial);
            var originalBody = await s.World.Read(() => CurrentPlayerBody(player!));
            var playerLife = await s.First.AdmitPlayerAsync(s.First.Ticket, player!).WaitAsync(TimeSpan.FromSeconds(5));
            Check(playerLife.Kind == GoActorKind.Player && playerLife.Assignment == birth.Life.Assignment,
                "scene Player and factory NPC share one H6 owner");
            Check(s.Actor.Frames.Any(f => f.Opcode == 7 && f.Direction == "world_to_go" && f.ObservedZoneId == 179 &&
                SHA256.HashData(Convert.FromHexString(f.Hex).AsSpan(4)).SequenceEqual(SHA256.HashData(originalBody))),
                "scene body7 is the original serializer of the current Character pose");
            schedule = s.Start(s.First, new(TimeSpan.FromMilliseconds(50), 2, TimeSpan.FromSeconds(5)));

            async Task Capture(string label)
            {
                if (worldFrames.Count >= 1000) throw new IOException("scene World observation budget");
                var value = await s.World.Read(() => {
                    Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life,
                        "scene periodic observation keeps the original NPC life");
                    return new { label, timestamp_ticks = Stopwatch.GetTimestamp(), timestamp_frequency = Stopwatch.Frequency,
                        NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player!),
                        target_id = npc.CurrentAggroTarget?.ObjId ?? 0,
                        aggro = npc.AggroTable.Select(x => new { id = x.Key, owner_id = x.Value.Owner.ObjId,
                            components = x.Value.GetComponents() }).ToArray(), source = npc.GameAggroFacts?.Summary,
                        schedule = schedule.Summary, owner = s.First.Summary, last_scene_skill = s.First.LastSceneSkill };
                });
                worldFrames.Add(value);
            }
            async Task<JsonElement> WaitScenePhase(string desired)
            {
                var clock = Stopwatch.StartNew();
                while (clock.Elapsed < TimeSpan.FromSeconds(75))
                {
                    if (s.Worker.HasExited) throw new Exception("production Go exited before scene phase " + desired);
                    var events = s.Worker.Events;
                    foreach (var e in events)
                    {
                        if (!e.TryGetProperty("kind", out var k) || k.GetString() != "scene" ||
                            e.GetProperty("normal_instance_id").GetUInt32() != 7 || !e.TryGetProperty("scene", out var state)) continue;
                        var phase = state.GetProperty("phase").GetString()!;
                        if (!seenPhases.Contains(phase)) seenPhases.Add(phase);
                        if (phase == desired)
                        {
                            await Capture(desired); Save(Path.Combine(output, "scene-world-samples.json"), worldFrames);
                            return e;
                        }
                    }
                    await Capture("await-" + desired); await Task.Delay(100);
                }
                throw new TimeoutException("scene phase " + desired);
            }

            var damage = await WaitScenePhase("damage_observed");
            var beforeRetire = await s.World.Read(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out _), "current NPC after actual World damage");
                Check(player!.Hp < 1000, "original World skill lowers the actual Character HP");
                return new { NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player!),
                    target_is_exact = ReferenceEquals(npc.CurrentAggroTarget, player), damage };
            });
            Save(Path.Combine(output, "scene-damage-before-retire.json"), beforeRetire);
            // This is the only post-birth test stimulus: remove the counterpart
            // replica. No Tool request_move, target, skill or HP mutation occurs.
            var retired = await s.First.RetirePlayerAsync(s.First.Ticket, player!, playerLife).WaitAsync(TimeSpan.FromSeconds(10));
            Check(retired.Retired && retired.Mode == GoActorBridgeRetireMode.ReplicaOnly, "counterpart replica retirement is exact-life ReplicaOnly");
            var returned = await WaitScenePhase("returned");
            await s.World.Dispatch(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life,
                    "return preserves the original NPC life and authority");
                Check(Vector3.Distance(npc.Transform.World.Position, observedHome) <= 2,
                    "actual returned World pose is within2m of observed original home");
                Check(npc.CurrentTarget == null && npc.CurrentAggroTarget == null && !npc.IsInBattle &&
                    npc.AggroTable.IsEmpty && npc.GameAggroFacts is { } source && !source.Summary.Unsynced,
                    "return clears canonical scene target and aggro while retaining the source");
                Check(ReferenceEquals(s.Data.First.GetUnit(player!.ObjId), player), "ReplicaOnly retains canonical Character");
            });
            foreach (var phase in new[] { "idle", "acquiring", "chasing", "attacking", "waiting_damage", "damage_observed", "clearing", "returning", "returned" })
                Check(seenPhases.Contains(phase), "connected scene phase observed: " + phase);
            schedule.Stop(); await schedule.DrainAsync(); await schedule.DisposeAsync();
            Save(Path.Combine(output, "scene-journey.json"), new { passed = true, birth.Life, playerLife, retired, returned, seenPhases,
                world_sample_count = worldFrames.Count, observed_home_bits = Bits(observedHome), static_source_sha256 = SceneStaticSha,
                no_Tool_movement_or_skill_commands = true, periodic_capture = true, last_scene_skill = s.First.LastSceneSkill,
                native_flag_parity = false, global_physics_parity = false, login_accepted = false, functional_RAM_saving = false });
            await s.Worker.WaitForExit(0, 100);
            await Until(() => (s.First.Summary.Revoking || s.First.Summary.Closed) &&
                (s.Second.Summary.Revoking || s.Second.Summary.Closed), "scene EOF callbacks publish cleanup before Drain");
            await s.First.DrainAsync(); await s.Second.DrainAsync();
            await s.World.Dispatch(() => {
                player!.Hide(); ChatManager.Instance.GetZoneChat(179).LeaveChannel(player);
                RemoveFixturePlayer(player); player = null;
                Check(!s.Data.First.GetAllUnits().Any() && !s.Data.Second.GetAllUnits().Any(), "scene cleanup releases indexed NPC and fixture Character");
            });
            Check(s.Controls.All(c => JsonSerializer.SerializeToElement(c).GetProperty("command").GetString() is "activate" or "request_birth"),
                "controller sends no per-step NPC action");
        }
        catch (Exception e) { primary = e; throw; }
        finally
        {
            Save(Path.Combine(output, "scene-world-samples.json"), worldFrames);
            Save(Path.Combine(output, "scene-client-packets.json"), packets.Packets.Select(b => Convert.ToHexString(b)).ToArray());
            Save(Path.Combine(output, "scene-progress.json"), new { seenPhases, primary_error = primary?.ToString(), checks });
            try
            {
                if (primary != null)
                {
                    s.First.Revoke("failed scene fixture cleanup"); s.Second.Revoke("failed scene fixture cleanup");
                    await s.First.DrainAsync(); await s.Second.DrainAsync();
                }
                if (player != null) await s.World.Dispatch(() => {
                    try { player.Hide(); ChatManager.Instance.GetZoneChat(179).LeaveChannel(player); }
                    finally { ReleaseRemainingPlayerRoots(player); player = null; }
                });
            }
            catch (Exception cleanup)
            {
                Save(Path.Combine(output, "scene-cleanup-failure.json"), new { primary_error = primary?.ToString(), cleanup_error = cleanup.ToString() });
                if (primary != null) throw new AggregateException("scene primary and cleanup failures", primary, cleanup);
                throw;
            }
        }
    }
}
