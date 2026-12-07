using System.Diagnostics;
using System.Collections.Concurrent;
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
using AAEmu.World.Core.Relay;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Zone;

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

    readonly record struct RoutingFixture(OriginalGameFixtures.PacketCapture Sink, ZoneConnection Native,
        uint AliasZone, ulong AliasGeneration, string? PriorFallback);
    readonly record struct BirthRoutingObservation(uint ObjId, bool CreationIdQuery, bool Indexed,
        bool RuntimeFenceQuery, int? DestinationZone, uint? DestinationCopy, int BodyBytes, string BodySha256, long TimestampTicks);

    static RoutingFixture InstallRoutingFixture(Scene s, List<object> evidence)
    {
        var packets = new OriginalGameFixtures.PacketCapture();
        ZoneConnection? native = null;
        var prior = Environment.GetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK");
        try
        {
            Check(ZoneSession.Instance.Get(packets.SessionId) == null, "simulated native sink session id is free; no live peer is replaced");
            Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", "1");
            native = new(packets) { ZoneId = 179, InstanceId = 0, State = ZoneConnectionState.ZoneLoaded,
                JoinedAtUtc = DateTime.UtcNow, LoadedAtUtc = DateTime.UtcNow };
            ZoneSession.Instance.Add(native); ZoneSession.Instance.IndexByZoneId(native);
            Check(ReferenceEquals(ZoneSession.Instance.GetByZoneInstance(179, 0), native), "original normal registry contains the declared simulated Loaded0 sink");
            Check(s.Registry.IsLegacyKeyFenced(new(179, 0)) && !native.AllowsLegacyMutation,
                "Native Join0 aliases actual MainWorld7 and is fenced by the live Go7 reservation");
            Check(PlayerEnterService.ForZoneInstance(179, 0) == null && PlayerEnterService.ForZoneInstanceOrZone(179, 0) == null &&
                PlayerEnterService.ForZoneId(179) == null && PlayerEnterService.PrimaryZone() == null,
                "Loaded does not allow the fenced Native0 alias through legacy destination helpers");
            Check(!PlayerEnterService.JoinedZones().Any(), "Joined Go peers and Loaded alias0 are excluded from legacy joined fanout");
            evidence.Add(new { phase = "simulated-Native0-fenced", main_world_runtime = s.Data.Worlds.MainWorld.Id,
                session = native.Id, native.ZoneId, native.InstanceId, native.State, native.AllowsLegacyMutation,
                native_server_executed = false, explicit_Loaded_sink_only = true });
            Reject<InvalidOperationException>(() => s.Registry.Reserve(new(179, 0), s.Data.First,
                new(179, 0, 7, 7, 179, 7), s.World.Dispatch, new(Capacity: 2, MaxRows: 8)),
                "an active Go179/runtime7 cannot acquire a second owner via Join0");
            Check(!s.Registry.IsKeyFenced(new(179, 0)) && s.Registry.IsLegacyKeyFenced(new(179, 0)),
                "rejected alias reservation changes no logical key; inherited runtime fence remains");
            Check(ZoneSession.Instance.RemoveExact(native), "remove the exact Native0 sink before reusing its session id");
            var other = s.Data.First.Template.ZoneKeys.Where(z => z > 0 && z != 179 &&
                s.Data.First.Template.XmlWorldZones.ContainsKey(z)).OrderBy(z => z).First();
            Check(ReferenceEquals(WorldIntegration.ResolveWorldForZone(other, 0), s.Data.First),
                "second real XML ZoneKey Join0 resolves through the original resolver to actual MainWorld7");
            native = new(packets) { ZoneId = other, InstanceId = 7, State = ZoneConnectionState.ZoneLoaded,
                JoinedAtUtc = DateTime.UtcNow, LoadedAtUtc = DateTime.UtcNow };
            ZoneSession.Instance.Add(native); ZoneSession.Instance.IndexByZoneId(native);
            Check(native.AllowsLegacyMutation, "unreserved real-zone Native7 is initially permitted");
            const uint populationMetadataId = 0x00fffe;
            native.Units.RegisterWithId(populationMetadataId, []); // Count-only metadata: no allocator, Unit or gameplay packet.
            Check(native.Units.Count == 1, "count-only native population metadata is present");
            Reject<InvalidOperationException>(() => s.Registry.Reserve(new(other, 0), s.Data.First,
                new(other, 0, 7, 7, other, 7), s.World.Dispatch, new(Capacity: 2, MaxRows: 8)),
                "native positive-copy population prevents appropriating its actual World via Join0");
            Check(!s.Registry.IsKeyFenced(new(other, 0)) && native.Units.TryRemove(populationMetadataId) && native.Units.Count == 0,
                "population rejection creates no reservation and count-only metadata is removed without ID release");
            var alias = s.Registry.Reserve(new(other, 0), s.Data.First, new(other, 0, 7, 7, other, 7),
                s.World.Dispatch, new(Capacity: 2, MaxRows: 8));
            Check(s.Registry.IsRuntimeScopeFenced(other, 7) && !s.Registry.IsRuntimeScopeFenced(other, 8) &&
                s.Registry.IsLegacyKeyFenced(new(other, 0)), "unbound Join0 reservation fences only its declared real runtime and spatial zone");
            ZoneSession.Instance.IndexByZoneId(native); // Existing original notification sees the new alias fence.
            Check(!native.AllowsLegacyMutation && PlayerEnterService.ForZoneInstance(other, 7) == null &&
                !PlayerEnterService.JoinedZones().Contains(native), "fenced unselected positive-copy sink is excluded regardless of its simulated Loaded state");
            evidence.Add(new { phase = "real-zone-alias-population-guard", real_XML_zone = other, native_positive_copy = 7,
                count_only_metadata_id = populationMetadataId, no_Game_Unit_created = true, no_ID_allocated_or_released = true,
                alias_key = alias.Key, alias.Generation, actual_runtime = 7, fenced_Runtime8 = false,
                fake_Close_has_no_network_or_StateClosed_claim = true });
            Check(ZoneSession.Instance.RemoveExact(native), "remove exact other-zone sink before the positive Native9 control");
            var joinedZone = s.Data.First.Template.ZoneKeys.Where(z => z > 0 && z != 179 && z != other &&
                s.Data.First.Template.XmlWorldZones.ContainsKey(z)).OrderBy(z => z).First();
            native = new(packets) { ZoneId = joinedZone, InstanceId = 9, State = ZoneConnectionState.Joined,
                JoinedAtUtc = DateTime.UtcNow };
            ZoneSession.Instance.Add(native); ZoneSession.Instance.IndexByZoneId(native);
            Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", "0");
            Check(PlayerEnterService.ForZoneOrPrimary(joinedZone) == null &&
                PlayerEnterService.ForZoneOrPrimary(joinedZone, allowJoined: true) == null &&
                ReferenceEquals(PlayerEnterService.ForZoneOrPrimary(joinedZone, allowJoined: true, preferJoined: true), native),
                "env0 keeps default consumers Loaded-only while explicit preferJoined preserves the original Joined consumer");
            Check(PlayerEnterService.ForZoneOrPrimary(179, allowJoined: true, preferJoined: true) == null,
                "a default Go fence also wins when a consumer explicitly prefers Joined");
            Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", "1");
            Check(PlayerEnterService.ForZoneOrPrimary(joinedZone) == null &&
                ReferenceEquals(PlayerEnterService.ForZoneOrPrimary(joinedZone, allowJoined: true), native),
                "env1 alone does not make default consumers Joined-ready; allowJoined explicitly enables only their fallback");
            evidence.Add(new { phase = "simulated-Joined9-legacy-compatibility", real_XML_zone = joinedZone,
                native.InstanceId, native.State, no_Loaded_or_native_gameplay_claim = true,
                env0_default_null = true, env0_preferJoined_control_allowed = true,
                env1_allowJoined_fallback_control_allowed = true });
            Check(ZoneSession.Instance.RemoveExact(native), "remove exact Joined-only control before the Loaded9 sink");
            native = new(packets) { ZoneId = 179, InstanceId = 9, State = ZoneConnectionState.ZoneLoaded,
                JoinedAtUtc = DateTime.UtcNow, LoadedAtUtc = DateTime.UtcNow };
            ZoneSession.Instance.Add(native); ZoneSession.Instance.IndexByZoneId(native);
            Check(native.AllowsLegacyMutation && !s.Registry.IsLegacyKeyFenced(new(179, 9)),
                "unselected simulated Native9 is an allowed routing control, not a fabricated World instance");
            return new(packets, native, other, alias.Generation, prior);
        }
        catch
        {
            if (native != null) ZoneSession.Instance.RemoveExact(native);
            Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", prior);
            throw;
        }
    }

    static object CheckRouting(Scene s, RoutingFixture f, Character player, uint? npcId, string phase)
    {
        Check(Environment.GetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK") == "1", "routing regression explicitly tempts primary fallback");
        Check(ReferenceEquals(PlayerEnterService.PrimaryZone(), f.Native) && ReferenceEquals(PlayerEnterService.AnyJoinedZone(), f.Native) &&
            ReferenceEquals(PlayerEnterService.ForZoneInstance(179, 9), f.Native) &&
            ReferenceEquals(PlayerEnterService.ForZoneInstanceOrZone(179, 9), f.Native), "simulated Native9 remains a viable explicitly addressed destination");
        Check(PlayerEnterService.ForZoneId(179) == null && PlayerEnterService.ForJoinedZoneId(179) == null &&
            PlayerEnterService.ForZoneOrPrimary(179) == null &&
            PlayerEnterService.ForZoneOrPrimary(179, allowJoined: true, preferJoined: true) == null,
            "default MainWorld7 Go ownership forbids erasing scope through zone-only or primary helpers");
        Check(PlayerEnterService.IsUnitRuntimeScopeFenced(player.ObjId) && PlayerEnterService.ForCharacter(player.ObjId) == null &&
            PlayerEnterService.ForUnit(player.ObjId) == null && PlayerEnterService.ForUnitOrZone(player.ObjId, 179) == null,
            "actual indexed Go-scope Character never falls back to Loaded Native9");
        if (npcId is { } id)
            Check(PlayerEnterService.IsUnitRuntimeScopeFenced(id) && PlayerEnterService.ForUnit(id) == null &&
                PlayerEnterService.ForUnitOrZone(id, 179) == null, "actual Go-scope NPC never falls back to Loaded Native9");
        Check(PlayerEnterService.ForZoneInstanceOrZone(179, 7) == null && PlayerEnterService.ForZoneInstanceOrZone(179, 0) == null &&
            PlayerEnterService.ForZoneInstanceOrZone(f.AliasZone, 0) == null && PlayerEnterService.ForZoneInstanceOrZone(f.AliasZone, 7) == null,
            "legacy helper fallback cannot erase exact positive-runtime or Join0 fences");
        Check(s.Registry.IsRuntimeScopeFenced(f.AliasZone, 7) && !s.Registry.IsRuntimeScopeFenced(f.AliasZone, 8),
            "unbound real-zone alias remains scoped to runtime7");
        var joined = PlayerEnterService.JoinedZones().ToArray();
        Check(joined.Length == 1 && ReferenceEquals(joined[0], f.Native) &&
            joined.All(z => !z.IsGoBackendSelected && !s.Registry.IsLegacyKeyFenced(new(z.ZoneId, z.InstanceId))),
            "legacy JoinedZones returns only the allowed simulated Native9, never Go or fenced keys");
        Check(ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player), "routing samples preserve the actual canonical Character index");
        return new { phase, timestamp_ticks = Stopwatch.GetTimestamp(), primary_fallback_env = "1",
            Character = PlayerState(player), NPC_id_if_current = npcId, Go_routes_null = true,
            first = s.First.Summary, second = s.Second.Summary,
            native = new { session = f.Native.Id, f.Native.ZoneId, f.Native.InstanceId, f.Native.State,
                f.Native.AllowsLegacyMutation, simulated_sink_only = true, native_server_executed = false, packets = f.Sink.Packets.Count },
            alias = new { real_XML_zone = f.AliasZone, join_instance = 0, actual_runtime = 7, f.AliasGeneration,
                reserved_unbound_without_actors = true, runtime7_fenced = true, runtime8_fenced = false },
            joined = joined.Select(z => new { session = z.Id, z.ZoneId, z.InstanceId, z.State }).ToArray() };
    }

    static async Task RunGuardScene(string binary, string output, string contentRoot, string extractedRoot, bool routingChecks = false)
    {
        var provision = OriginalGuardData.Initialize(contentRoot, extractedRoot);
        Check(WorldIntegration.RelayUnitDamagedToZone == null, "private scene has no legacy UnitDamaged delegate");
        Check(WorldIntegration.RelayUnitPointsToZone == null, "private scene has no legacy UnitPoints delegate");
        Check(WorldIntegration.RelayCastingStoppedToZone == null, "private scene has no legacy CastingStopped delegate");
        await using var s = new Scene(output, provision, wholeJourney: true);
        await s.Open(binary, 90, expectedNpcSlots: 1);
        var routingEvidence = new List<object>();
        RoutingFixture? routing = null;
        var birthRouting = new ConcurrentQueue<BirthRoutingObservation>();
        async Task<Birth> SpawnWithRoutingObservation()
        {
            if (!routingChecks) return await s.Spawn(s.First, 0, 1);
            routing = await s.World.Read(() => InstallRoutingFixture(s, routingEvidence));
            var previous = WorldIntegration.RelayBuffCreatedToZone;
            var observedCount = 0;
            try
            {
                Check(previous == null, "private routing scene has no installed Program buff relay to replace");
                WorldIntegration.RelayBuffCreatedToZone = (id, body) => {
                    if (Interlocked.Increment(ref observedCount) > 128) throw new IOException("birth routing observation budget");
                    var creating = WorldIntegration.IsGoZoneBackendCreationId(id);
                    var indexed = WorldIntegration.FindUnitAcrossWorlds(id) != null;
                    var fenced = PlayerEnterService.IsUnitRuntimeScopeFenced(id);
                    var destination = PlayerEnterService.ForUnit(id);
                    birthRouting.Enqueue(new(id, creating, indexed, fenced, destination == null ? null : checked((int)destination.ZoneId),
                        destination?.InstanceId, body.Length, Convert.ToHexString(SHA256.HashData(body)), Stopwatch.GetTimestamp()));
                }; // Observe only: never forward a buff or execute a Program lambda.
                var created = await s.Spawn(s.First, 0, 1);
                var observed = birthRouting.ToArray();
                Check(observed.Any(x => x.ObjId == created.Id && x.CreationIdQuery && !x.Indexed && x.RuntimeFenceQuery &&
                    x.DestinationZone == null && x.BodyBytes > 0), "original SpawnBuff callback before AddObject is fenced by its synchronous factory id");
                Check(observed.All(x => x.ObjId == created.Id && x.RuntimeFenceQuery && x.DestinationZone == null),
                    "every observed original birth buff rejects native fallback with no invented actor binding");
                Check(await s.World.Read(() => !WorldIntegration.IsGoZoneBackendCreationId(created.Id)),
                    "factory-id query is false after the original synchronous creation scope ends");
                return created;
            }
            catch
            {
                if (routing is { } fixture)
                {
                    try { ZoneSession.Instance.RemoveExact(fixture.Native); }
                    finally { Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", fixture.PriorFallback); routing = null; }
                }
                throw;
            }
            finally
            {
                WorldIntegration.RelayBuffCreatedToZone = previous;
                Save(Path.Combine(output, "birth-routing-observations.json"), birthRouting.ToArray());
                Save(Path.Combine(output, "routing-setup.json"), routingEvidence);
            }
        }
        var birth = await SpawnWithRoutingObservation();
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
            if (routing is { } initializedRouting)
                routingEvidence.Add(await s.World.Read(() => CheckRouting(s, initializedRouting, player!, birth.Id, "admitted-both-lives")));
            else if (routingChecks) throw new InvalidOperationException("routing fixture must exist before original birth");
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
            if (routing is { } afterRetire)
                routingEvidence.Add(await s.World.Read(() => CheckRouting(s, afterRetire, player!, birth.Id, "after-Player-ReplicaOnly")));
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
            if (routing is { } afterClosed)
                routingEvidence.Add(await s.World.Read(() => CheckRouting(s, afterClosed, player!, null, "after-Closed-before-fixture-Character-release")));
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
            if (routingChecks)
                Save(Path.Combine(output, "routing-checks.json"), new { routingEvidence, routing_APIs_executed = true,
                    Program_executed = false, native_TCP_server_executed = false, primary_error = primary?.ToString() });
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
            finally
            {
                if (routing is { } fixture)
                {
                    try { Check(ZoneSession.Instance.RemoveExact(fixture.Native), "remove exact simulated Native9 sink from the original normal registry"); }
                    finally
                    {
                        Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", fixture.PriorFallback);
                        routing = null;
                    }
                }
            }
        }
    }
}
