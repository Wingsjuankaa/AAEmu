using System.Diagnostics;
using System.Collections.Concurrent;
using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.Units.Movements;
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
    const string PlayerInputRouteSha = "e82f208668867db2dd5f491943f8d003b93c3c8501c884bd687848923a9c1bca";
    readonly record struct PlayerInputWitness(Vector2 Destination, Vector2 OriginalGoal);
    sealed class PlayerCsInputAttempt(string bodyHex, object input)
    {
        public string BodyHex { get; set; } = bodyHex;
        public object Input { get; set; } = input;
        public int[]? QuantizedWorld { get; set; }
        public bool Completed { get; set; }
        public string? Failure { get; set; }
        public int[]? WorldAfter { get; set; }
    }
    static PlayerInputWitness ReadPlayerInputWitness(string path)
    {
        var bytes = File.ReadAllBytes(path);
        Check(Convert.ToHexString(SHA256.HashData(bytes)).Equals(PlayerInputRouteSha, StringComparison.OrdinalIgnoreCase),
            "Player input consumes the current separated route witness, not the historical unadmitted query");
        using var document = JsonDocument.Parse(bytes);
        var root = document.RootElement;
        Check(root.GetProperty("ConfiguredStaticSetSeparated").GetBoolean() &&
            root.GetProperty("Input").GetProperty("StaticSceneSHA").GetString() == SceneStaticSha,
            "Player input witness uses the same configured static source");
        foreach (var direction in new[] { "Forward", "Reverse" })
            Check(root.GetProperty(direction).GetArrayLength() == 22 &&
                root.GetProperty(direction).EnumerateArray().All(x => x.GetInt32() == 2),
                "all 22 corridor segments have archived separation in " + direction);
        var points = root.GetProperty("Evidence").GetProperty("Route").GetProperty("Points");
        Check(points.GetArrayLength() == 23, "current route has the expected 23 original points");
        var destination = new Vector2(points[21].GetProperty("X").GetSingle(), points[21].GetProperty("Y").GetSingle());
        var goal = new Vector2(points[22].GetProperty("X").GetSingle(), points[22].GetProperty("Y").GetSingle());
        Check(goal == new Vector2(SceneGoalX, SceneGoalY) && destination != goal,
            "input reverses only the last admitted segment from the actual scene goal");
        return new(destination, goal);
    }
    static GoWorldThreatLife InputWireLife(GoWorldDirectLifeHandle life) =>
        new(life.Token, life.ObjId, life.Kind, life.SnapshotSha256);
    static IEnumerable<(ActionsTcpProxy.CapturedFrame Frame, GoActorObservation Value)> InputObservations(Scene s) =>
        s.Actor.Frames.Where(f => f.Opcode == GoActorObservationProtocolWire.ObservationOpcode &&
            f.Direction == "world_to_go" && f.ObservedZoneId == 179 && f.ObservedInstanceId == 7)
        .Select(f => (f, GoActorObservationProtocolWire.DecodeObservation(Convert.FromHexString(f.Hex).AsSpan(4))));
    static IEnumerable<(ActionsTcpProxy.CapturedFrame Frame, GoZoneActionRequest Value)> InputActions(Scene s) =>
        s.Actor.Frames.Where(f => f.Opcode == GoSceneActionProtocolWire.RequestOpcode &&
            f.Direction == "go_to_world" && f.ObservedZoneId == 179 && f.ObservedInstanceId == 7)
        .Select(f => (f, GoSceneActionProtocolWire.DecodeRequest(Convert.FromHexString(f.Hex).AsSpan(4))));
    static ActionsTcpProxy.CapturedFrame? InputObservationAck(Scene s, ActionsTcpProxy.CapturedFrame frame, GoActorObservation value)
    {
        foreach (var candidate in s.Actor.Frames.Where(f => f.Opcode == GoActorObservationProtocolWire.AckOpcode &&
            f.Direction == "go_to_world" && f.GlobalObservationSequence > frame.GlobalObservationSequence))
        {
            var ack = GoActorObservationProtocolWire.DecodeAck(Convert.FromHexString(candidate.Hex).AsSpan(4));
            if (ack.Epoch == value.Epoch && ack.Endpoint == value.Endpoint && ack.Life == value.Life &&
                ack.Sequence == value.Sequence && ack.WorldStateRevision == value.WorldStateRevision &&
                ack.ObservationSha256 == GoActorDigest.Hash(Convert.FromHexString(frame.Hex).AsSpan(4))) return candidate;
        }
        return null;
    }
    static bool InputHasBasic(Scene s) => InputActions(s).Any(x => x.Value.Kind == GoZoneActionKind.UseBasicSkill);
    static bool InputMoveConfirmedBeforeStimulus(Scene s, Birth birth)
    {
        foreach (var frame in s.Actor.Frames.Where(f => f.Opcode == GoSceneActionProtocolWire.AckOpcode && f.Direction == "world_to_go"))
        {
            var ack = GoSceneActionProtocolWire.DecodeAck(Convert.FromHexString(frame.Hex).AsSpan(4));
            if (ack.Kind != GoZoneActionKind.Move || ack.Status != GoZoneActionStatus.Applied || ack.Life != InputWireLife(birth.Life)) continue;
            foreach (var sample in InputObservations(s).Where(x => x.Value.Life == ack.Life &&
                x.Value.WorldStateRevision > ack.BaselineRevision && x.Frame.GlobalObservationSequence > frame.GlobalObservationSequence))
                if (InputObservationAck(s, sample.Frame, sample.Value) != null) return true;
        }
        return false;
    }

    // A bounded sequence of real CS packet bodies, not a second movement handler.
    // The fixture budget uses actual getters; the published handler itself has no speed bound.
    static async Task<Vector3> MoveScenePlayerInput(Scene s, Character player, Birth birth,
        PlayerInputWitness witness, List<object> steps)
    {
        var prior = await s.World.Read(() => player.Transform.World.Position);
        Check(new Vector2(prior.X, prior.Y) == witness.OriginalGoal, "Player still starts at the witness endpoint before CS input");
        var segment = witness.Destination - witness.OriginalGoal;
        var progress = 0f;
        var previousTick = Stopwatch.GetTimestamp();
        for (var index = 0; index < 128 && progress < 1; index++)
        {
            await Task.Delay(100);
            var next = await s.World.Read(() => {
                var now = Stopwatch.GetTimestamp();
                var elapsed = (double)(now - previousTick) / Stopwatch.Frequency;
                var attempt = new PlayerCsInputAttempt("", new { index, world_before = Bits(prior), elapsed_seconds = elapsed, timestamp_ticks = now });
                steps.Add(attempt); // Admission failures and partially applied Decode attempts both remain observable.
                try
                {
                    Check(!InputHasBasic(s), "bounded Player input finishes during chasing, before any Basic request");
                    Check(player.Hp == 1000 && player.IsVisible && !player.DisabledSetPosition &&
                        player.Transform.Parent == null && player.Transform.StickyParent == null && player.Bonding == null &&
                        ReferenceEquals(player.Connection.ActiveChar, player) && ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player),
                        "CS input uses the exact live unparented Character and its actual GameConnection");
                    Check(s.First.TryGetNpc(birth.Id, out var npc, out var npcLife) && npcLife == birth.Life,
                        "Player input never replaces the original NPC life");
                    var npcBefore = npc.Transform.World.Position;
                    var baseSpeed = player.BaseMoveSpeed; var mul = player.MoveSpeedMul; var speed = baseSpeed * mul;
                    attempt.Input = new { index, world_before = Bits(prior), base_speed = baseSpeed, multiplier = mul,
                        effective_speed = speed, elapsed_seconds = elapsed, timestamp_ticks = now };
                    Check(float.IsFinite(baseSpeed) && baseSpeed > 0 && float.IsFinite(mul) && mul > 0 &&
                        float.IsFinite(speed) && speed > 0, "actual Player movement getters must be finite and positive; no fallback speed");
                    var advance = MathF.Min(.075f, speed * .06f) / segment.Length();
                    var nextProgress = MathF.Min(1, progress + advance);
                    var xy = Vector2.Lerp(witness.OriginalGoal, witness.Destination, nextProgress);
                    var placementZ = s.Data.First.Template.GeoData.GetHeight(new Vector3(xy, 0));
                    var z = s.Data.First.Template.GetHeight(xy.X, xy.Y);
                    var branch = WorldIntegration.ZoneAuthority && WorldIntegration.RelayMoveToZone != null;
                    attempt.Input = new { index, world_before = Bits(prior), npc_before = Bits(npcBefore),
                        candidate_XY = new[] { xy.X, xy.Y }, placement_height = placementZ, original_bilinear_height = z,
                        height_policy = "original WorldTemplate.GetHeight bilinear for Player input only; no Go/Native height equivalence",
                        base_speed = baseSpeed, multiplier = mul, effective_speed = speed, elapsed_seconds = elapsed,
                        xyz_budget = speed * elapsed, fixture_speed_bound_only = true, ZoneAuthority = WorldIntegration.ZoneAuthority,
                        relay_delegate_installed = WorldIntegration.RelayMoveToZone != null,
                        actual_handler_branch = branch ? "ZoneAuthority relay branch with local Transform update" : "original local branch; no relay delegate installed",
                        packet_type = CSOffsets.CSMoveUnitPacket, level = 1, timestamp_ticks = now };
                    Check(float.IsFinite(z) && z != 0, "every CS input step samples the original bilinear World surface");
                    var velocity = Vector2.Normalize(segment) * MathF.Min(.5f, speed * .5f);
                    var movement = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
                        Flags = MoveTypeFlags.Moving, X = xy.X, Y = xy.Y, Z = z,
                        VelX = (short)MathF.Round(velocity.X * 1000), VelY = (short)MathF.Round(velocity.Y * 1000), VelZ = 0,
                        DeltaMovement = [0, 0, 0], Stance = (AAEmu.Game.Models.Game.Models.GameStanceType)0,
                        Alertness = (MoveTypeAlertness)0, ActorFlags = 4 };
                    var body = new PacketStream(); body.WriteBc(player.ObjId); body.Write((byte)MoveTypeEnum.Unit); body.Write(movement);
                    var raw = body.GetBytes(); attempt.BodyHex = Convert.ToHexString(raw);
                    var decoded = new PacketStream(raw) { StrictReads = true };
                    Check(decoded.ReadBc() == player.ObjId && decoded.ReadByte() == (byte)MoveTypeEnum.Unit, "real CS header addresses only the Player");
                    var canonical = new UnitMoveType(); canonical.Read(decoded);
                    Check(decoded.LeftBytes == 0, "original UnitMoveType reader consumes the complete CS movement body");
                    var expected = new Vector3(canonical.X, canonical.Y, canonical.Z);
                    attempt.QuantizedWorld = Bits(expected);
                    Check(Vector3.Distance(prior, expected) <= speed * elapsed,
                        "quantized XYZ step fits actual Player speed times observed interval; this is only a fixture bound");
                    var input = new PacketStream(raw) { StrictReads = true };
                    new CSMoveUnitPacket { Connection = player.Connection }.Decode(input);
                    Check(input.LeftBytes == 0 && player.Transform.World.Position == expected,
                        "published CSMoveUnitPacket.Decode executes once and writes the original quantized World pose");
                    Check(npc.Transform.World.Position == npcBefore, "executing Player CS input does not write NPC Transform");
                    attempt.Completed = true;
                    previousTick = now; progress = nextProgress; return expected;
                }
                catch (Exception error) { attempt.Failure = error.ToString(); throw; }
                finally { attempt.WorldAfter = Bits(player.Transform.World.Position); }
            });
            prior = next;
        }
        Check(progress == 1 && steps.Count <= 128, "Player input reaches point21 within its bounded packet sequence");
        await s.World.Dispatch(() => {
            var stop = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
                Flags = MoveTypeFlags.Stopping, X = prior.X, Y = prior.Y, Z = prior.Z,
                DeltaMovement = [0, 0, 0], ActorFlags = 4 };
            var body = new PacketStream(); body.WriteBc(player.ObjId); body.Write((byte)MoveTypeEnum.Unit); body.Write(stop);
            var raw = body.GetBytes(); var input = new PacketStream(raw) { StrictReads = true };
            var attempt = new PlayerCsInputAttempt(Convert.ToHexString(raw), new { stopping = true, world_before = Bits(prior), timestamp_ticks = Stopwatch.GetTimestamp() });
            steps.Add(attempt);
            try
            {
                new CSMoveUnitPacket { Connection = player.Connection }.Decode(input);
                Check(input.LeftBytes == 0 && player.Transform.World.Position == prior && player.Hp == 1000,
                    "real stopping packet preserves the live Player's final canonical pose");
                attempt.Completed = true;
            }
            catch (Exception error) { attempt.Failure = error.ToString(); throw; }
            finally { attempt.WorldAfter = Bits(player.Transform.World.Position); }
        });
        return prior;
    }
    static object VerifyPlayerInputCausality(Scene s, Birth birth, GoWorldDirectLifeHandle playerLife,
        GoActorObservation changedPlayer, ActionsTcpProxy.CapturedFrame changedAck)
    {
        var npcLife = InputWireLife(birth.Life); var observations = InputObservations(s).ToArray();
        var requests = InputActions(s).ToArray();
        var move = requests.FirstOrDefault(x => x.Value.Kind == GoZoneActionKind.Move && (x.Value.Move.Flags & 2) != 0 && x.Value.Life == npcLife &&
            x.Frame.GlobalObservationSequence > changedAck.GlobalObservationSequence && observations.Any(n => n.Value.Life == npcLife &&
                n.Value.WorldStateRevision == x.Value.BaselineRevision && n.Frame.GlobalObservationSequence > changedAck.GlobalObservationSequence &&
                InputObservationAck(s, n.Frame, n.Value) is { } ack && ack.GlobalObservationSequence < x.Frame.GlobalObservationSequence));
        Check(move.Value.Sequence != 0, "NPC emits a Move using a fresh confirmed NPC H4 after the changed Player H4 ACK");
        Check(!requests.Any(x => x.Value.Kind == GoZoneActionKind.UseBasicSkill &&
            x.Frame.GlobalObservationSequence <= move.Frame.GlobalObservationSequence),
            "no Basic request precedes or intervenes before the first fresh NPC Move after the Player change");
        var npcSample = observations.First(n => n.Value.Life == npcLife && n.Value.WorldStateRevision == move.Value.BaselineRevision);
        Check(move.Value.BaselineDigest == GoSceneActionProtocolWire.ActorBaselineDigest(npcSample.Value.Epoch,
            npcSample.Value.Endpoint, npcLife, npcSample.Value.WorldStateRevision, npcSample.Value.Value),
            "Move digest covers only its actual NPC baseline; no Player digest is attributed to Move");
        var applied = s.Actor.Frames.Where(f => f.Opcode == GoSceneActionProtocolWire.AckOpcode && f.Direction == "world_to_go")
            .Select(f => (Frame: f, Value: GoSceneActionProtocolWire.DecodeAck(Convert.FromHexString(f.Hex).AsSpan(4))))
            .Where(x => x.Value.Kind == GoZoneActionKind.UseBasicSkill && x.Value.Status == GoZoneActionStatus.Applied).ToArray();
        var skill = requests.FirstOrDefault(x => x.Value.Kind == GoZoneActionKind.UseBasicSkill && x.Value.Life == npcLife &&
            x.Frame.GlobalObservationSequence > changedAck.GlobalObservationSequence && x.Value.Target.Token == playerLife.Token &&
            x.Value.Target.ObjId == playerLife.ObjId && x.Value.Target.ObservationRevision >= changedPlayer.WorldStateRevision &&
            applied.Any(a => a.Value.Sequence == x.Value.Sequence && a.Value.Life == x.Value.Life &&
                a.Value.RequestSha256 == GoActorDigest.Hash(Convert.FromHexString(x.Frame.Hex).AsSpan(4))));
        Check(skill.Value.Sequence != 0, "Basic uses the same exact Player life with an observation at or after its changed destination");
        var targetSample = observations.First(n => n.Value.Life == InputWireLife(playerLife) && n.Value.WorldStateRevision == skill.Value.Target.ObservationRevision);
        var casterSample = observations.First(n => n.Value.Life == npcLife && n.Value.WorldStateRevision == skill.Value.BaselineRevision);
        Check(targetSample.Value.Value.WorldPosition == changedPlayer.Value.WorldPosition,
            "Basic's confirmed target baseline contains the new Player destination");
        var npcDigest = GoSceneActionProtocolWire.ActorBaselineDigest(casterSample.Value.Epoch, casterSample.Value.Endpoint,
            npcLife, casterSample.Value.WorldStateRevision, casterSample.Value.Value);
        var targetDigest = GoSceneActionProtocolWire.ActorBaselineDigest(targetSample.Value.Epoch, targetSample.Value.Endpoint,
            targetSample.Value.Life, targetSample.Value.WorldStateRevision, targetSample.Value.Value);
        Check(skill.Value.BaselineDigest == GoSceneActionProtocolWire.PairBaselineDigest(npcDigest, targetDigest),
            "Basic pair digest is reconstructed from the actual changed Player and NPC H4 bytes");
        return new { changed_Player_observation = changedPlayer, Player_ACK_global_sequence = changedAck.GlobalObservationSequence,
            fresh_NPC_observation = npcSample.Value, first_fresh_Move = move.Value, Move_global_sequence = move.Frame.GlobalObservationSequence,
            Basic = skill.Value, Basic_global_sequence = skill.Frame.GlobalObservationSequence, target_H4 = targetSample.Value,
            inference = "runtime_scene.go:364 compares the existing route goal XY with the current Player H4; changed XY requires plan before the next chase Move",
            replan_event_instrumented = false, distinct_route_direction_claimed = false, Move_includes_Player_baseline = false };
    }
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
    static void InitialVisibleScenePlayer(WorldInstance world, OriginalGameFixtures.PacketCapture packets, out Character player,
        bool playerInputSurface = false)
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
        var z = playerInputSurface ? world.Template.GetHeight(SceneGoalX, SceneGoalY) :
            world.Template.GeoData.GetHeight(new Vector3(SceneGoalX, SceneGoalY, 0));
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

    static async Task RunGuardScene(string binary, string output, string contentRoot, string extractedRoot,
        bool routingChecks = false, bool playerInput = false, string? routePath = null)
    {
        var inputWitness = playerInput ? ReadPlayerInputWitness(routePath ?? throw new ArgumentNullException(nameof(routePath))) : default;
        var provision = OriginalGuardData.Initialize(contentRoot, extractedRoot);
        if (playerInput) OriginalGuardData.InitializePlayerMovementAnalysis(provision.WorldData.Worlds);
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
        var inputSteps = new List<object>();
        GoActorObservation changedPlayerObservation = default;
        ActionsTcpProxy.CapturedFrame? changedPlayerAck = null;
        Exception? primary = null;
        try
        {
            var initial = await s.World.Read(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life, "scene starts from the committed original factory NPC");
                InitialVisibleScenePlayer(s.Data.First, packets, out player, playerInputSurface: playerInput);
                Check(npc.Faction != null && player.Faction != null && (uint)npc.Faction.Id == 167 &&
                    (uint)npc.Faction.MotherId == 148 && (uint)player.Faction.Id == 149 &&
                    (uint)player.OriginFaction.Id == 149 && npc.CanAttack(player) && npc.CanSeeTarget(player),
                    "original faction and visibility guards admit the actual Character");
                return new { NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player),
                    original_CanAttack = npc.CanAttack(player), original_CanSeeTarget = npc.CanSeeTarget(player),
                    player_input_bilinear_surface = playerInput,
                    player_height_samples = playerInput ? new {
                        placement = s.Data.First.Template.GeoData.GetHeight(new Vector3(SceneGoalX, SceneGoalY, 0)),
                        original_bilinear = s.Data.First.Template.GetHeight(SceneGoalX, SceneGoalY),
                        policy_scope = "Player input fixture only; no equivalence to Go terrain or Native feet"
                    } : null,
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

            if (playerInput)
            {
                await WaitScenePhase("chasing");
                await Until(() => InputMoveConfirmedBeforeStimulus(s, birth), "at least one NPC Move is applied and confirmed in H4 before Player input");
                Check(!InputHasBasic(s), "input starts before any Basic request");
                var start = await s.World.Read(() => {
                    Check(player!.Hp == 1000, "chasing input starts with Player HP1000");
                    Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life,
                        "chasing input starts with both original lives and Player HP1000");
                    var npcPosition = npc.Transform.World.Position;
                    Check(Vector2.Distance(new(npcPosition.X, npcPosition.Y), inputWitness.OriginalGoal) > 4 &&
                        Vector2.Distance(new(npcPosition.X, npcPosition.Y), inputWitness.Destination) > 4,
                        "NPC remains outside Basic range of both endpoints when the Player stimulus starts");
                    return PlayerState(player);
                });
                Save(Path.Combine(output, "player-input-before.json"), start);
                var beforeRevision = InputObservations(s).Where(x => x.Value.Life == InputWireLife(playerLife))
                    .Select(x => x.Value.WorldStateRevision).DefaultIfEmpty().Max();
                var finalPose = await MoveScenePlayerInput(s, player!, birth, inputWitness, inputSteps);
                await Until(() => {
                    foreach (var sample in InputObservations(s).Where(x => x.Value.Life == InputWireLife(playerLife) &&
                        x.Value.WorldStateRevision > beforeRevision && x.Value.Value.WorldPosition == new GoActorObservationVector(finalPose.X, finalPose.Y, finalPose.Z)))
                        if (InputObservationAck(s, sample.Frame, sample.Value) is { } ack)
                        { changedPlayerObservation = sample.Value; changedPlayerAck = ack; return true; }
                    return false;
                }, "actual final Player pose reaches H4 and its matching exact-life ACK");
                Check(!InputHasBasic(s) && changedPlayerObservation.Value.Hp == 1000,
                    "changed Player H4 is confirmed while chasing and before any Basic request");
                if (routing is { } inputRouting)
                    routingEvidence.Add(await s.World.Read(() => CheckRouting(s, inputRouting, player!, birth.Id, "after-real-CS-Player-input")));
                Save(Path.Combine(output, "player-input-confirmed.json"), new { changedPlayerObservation, changedPlayerAck,
                    route_witness_sha256 = PlayerInputRouteSha, destination = new[] { inputWitness.Destination.X, inputWitness.Destination.Y },
                    World_pose = Bits(finalPose), steps = inputSteps, login_accepted = false, production_player_speed_validation_claimed = false });
            }

            var damage = await WaitScenePhase("damage_observed");
            if (playerInput)
                Save(Path.Combine(output, "player-input-causality.json"), VerifyPlayerInputCausality(s, birth, playerLife,
                    changedPlayerObservation, changedPlayerAck ?? throw new InvalidOperationException("missing Player input ACK")));
            var beforeRetire = await s.World.Read(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out _), "current NPC after actual World damage");
                Check(player!.Hp < 1000, "original World skill lowers the actual Character HP");
                return new { NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player!),
                    target_is_exact = ReferenceEquals(npc.CurrentAggroTarget, player), damage };
            });
            Save(Path.Combine(output, "scene-damage-before-retire.json"), beforeRetire);
            // After optional real Player CS input, retire only the counterpart
            // replica. The Tool never moves the NPC or invokes its skill/HP mechanics.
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
                no_Tool_movement_or_skill_commands = !playerInput, no_Tool_NPC_movement_or_skill_commands = true,
                real_Player_CS_input = playerInput, periodic_capture = true, last_scene_skill = s.First.LastSceneSkill,
                native_flag_parity = false, global_physics_parity = false, login_accepted = false, functional_RAM_saving = false });
            await s.Worker.WaitForExit(0, 100);
            await Until(() => (s.First.Summary.Revoking || s.First.Summary.Closed) &&
                (s.Second.Summary.Revoking || s.Second.Summary.Closed), "scene EOF callbacks publish cleanup before Drain");
            await s.First.DrainAsync(); await s.Second.DrainAsync();
            if (routing is { } afterClosed)
                routingEvidence.Add(await s.World.Read(() => CheckRouting(s, afterClosed, player!, null, "after-Closed-before-fixture-Character-release")));
            await s.World.Dispatch(() => {
                player!.Hide(); ChatManager.Instance.GetZoneChat(179).LeaveChannel(player);
                if (playerInput) SusManager.Instance.ResetAnalyzePlayerDeltaMovement(player.Id);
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
            if (playerInput) Save(Path.Combine(output, "player-input-steps.json"), new { steps = inputSteps, primary_error = primary?.ToString() });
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
                    finally
                    {
                        if (playerInput) SusManager.Instance.ResetAnalyzePlayerDeltaMovement(player.Id);
                        ReleaseRemainingPlayerRoots(player); player = null;
                    }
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
