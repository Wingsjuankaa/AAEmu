using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Items;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World.Transform;
using AAEmu.Game.Models.StaticValues;
using AAEmu.Game.Utils;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static int[] Bits(Vector3 p) => [BitConverter.SingleToInt32Bits(p.X), BitConverter.SingleToInt32Bits(p.Y), BitConverter.SingleToInt32Bits(p.Z)];
    static object HeadingOracle(string routePath)
    {
        var raw = File.ReadAllBytes(routePath);
        Check(Convert.ToHexString(SHA256.HashData(raw)).Equals("7264f91dcd49ae71cb9bb76170a656ff3c057c904a7950c25daf5d22c2bf0c1c", StringComparison.OrdinalIgnoreCase),
            "oracle uses the fixed original route witness, not invented route vertices");
        using var route = JsonDocument.Parse(raw);
        var points = route.RootElement.GetProperty("Route").GetProperty("Points");
        Vector3 ReadPoint(int i) => new(points[i].GetProperty("X").GetSingle(), points[i].GetProperty("Y").GetSingle(), 0f);
        var pairs = new List<(string Name, Vector3 Start, Vector3 Goal)>();
        foreach (var (x, y) in new (int, int)[] { (1, 0), (0, 1), (-1, 0), (0, -1), (1, 1), (-1, 1), (-1, -1), (1, -1) })
            pairs.Add(($"direction-{x}-{y}", Vector3.Zero, new(x, y, 0)));
        pairs.Add(("original-route-0-to-1", ReadPoint(0), ReadPoint(1)));
        pairs.Add(("original-route-1-to-0", ReadPoint(1), ReadPoint(0)));
        var rows = new List<object>();
        foreach (var pair in pairs)
        {
            var angle = MathUtil.CalculateAngleFrom(pair.Start, pair.Goal);
            var radians = (float)angle.DegToRad();
            var (vx, vy) = MathUtil.AddDistanceToFront(4000, 0, 0, radians);
            var pose = new PositionAndRotation(); pose.SetRotationDegree(0, 0, (float)angle - 90);
            var (rx, ry, rz) = pose.ToRollPitchYawSBytesMovement();
            rows.Add(new { pair.Name, start_bits = Bits(pair.Start), goal_bits = Bits(pair.Goal),
                angle_f64_bits = BitConverter.DoubleToInt64Bits(angle).ToString("x16"),
                angle_cast_f32_bits = BitConverter.SingleToInt32Bits((float)angle), radians_f32_bits = BitConverter.SingleToInt32Bits(radians),
                velocity_f32_bits = new[] { BitConverter.SingleToInt32Bits(vx), BitConverter.SingleToInt32Bits(vy) },
                velocity_shorts = new short[] { (short)vx, (short)vy }, rotation_radian_bits = Bits(pose.Rotation),
                movement_sbytes = new sbyte[] { rx, ry, rz } });
        }
        return new { rows, route_sha256 = Convert.ToHexString(SHA256.HashData(raw)),
            primitive_assembly_mvid = typeof(MathUtil).Module.ModuleVersionId,
            source = "original CalculateAngleFrom(Vector3), double DegToRad then float cast, AddDistanceToFront and PositionAndRotation.SetRotationDegree/ToRollPitchYawSBytesMovement",
            no_helper127 = true, no_Unit_mutation = true, no_World_movement_accepted = true };
    }
    static async Task RunOriginalGuardSetup(string binary, string output, string contentRoot, string extractedRoot, string routePath)
    {
        // Pure primitives do not initialize Game managers or mutate a Unit.
        // Preserve this independent oracle even if original DATA loading fails.
        Save(Path.Combine(output, "heading-oracle.json"), HeadingOracle(routePath));
        // This original initializer executes before Scene exists. In particular
        // no synthetic FormulaManager or DATA129 constructor has run.
        var provision = OriginalGuardData.Initialize(contentRoot, extractedRoot);
        await using var s = new Scene(output, provision); await s.Open(binary, 12, expectedNpcSlots: 1);
        var birth = await s.Spawn(s.First, 0, 1);
        var initialNpc = await s.World.Read(() => {
            Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life,
                "early original NPC capture belongs to the committed current factory life");
            return new { provision.SourceDiagnostics, life, NPC = OriginalGuardData.Describe(npc),
                setup_only = true, captured_before_Character_creation = true, no_AI_accepted = true };
        });
        Save(Path.Combine(output, "original-guard-npc-before-player.json"), initialNpc);
        Character? player = null;
        try
        {
            var setup = await s.World.Read(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life, "original guard is the real current factory NPC");
                Check(npc.TemplateId == 8172 && npc.ParentWorld.Template.Name == "main_world" && npc.ParentWorld.Template.CellX == 35 &&
                    npc.ParentWorld.Template.CellY == 38 && npc.Transform.ZoneId == 179 && npc.ParentWorld.Id == 7,
                    "original world/template/zone and runtime7 mapping, not DATA129 renamed");
                var npcPose = npc.Transform.World.Position;
                var px = npcPose.X + 2f; var py = npcPose.Y;
                var pz = npc.ParentWorld.Template.GeoData.GetHeight(new Vector3(px, py, npcPose.Z));
                Check(float.IsFinite(pz) && pz != 0f, "nearby Player preparation uses actual original terrain height");
                player = OriginalGameFixtures.Player(s.Data.First, new OriginalGameFixtures.PacketCapture(), 1698);
                var faction = FactionManager.Instance.GetFaction(FactionsEnum.HaranyaAlliance)
                    ?? throw new InvalidOperationException("original Player faction149 absent from DATA");
                player.Faction = faction; player.OriginFaction = faction;
                player.Transform.InstanceId = 7;
                player.Transform.Local.SetPosition(px, py, pz);
                player.Transform.ZoneId = 179; s.Data.First.AddObject(player);
                Check(ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player) && player.Transform.ZoneId == s.SpatialZoneId,
                    "actual Character index and current transform share original World179/copy7");
                Check(player.Faction != null && player.OriginFaction != null && (uint)player.Faction.Id == 149 &&
                    (uint)player.OriginFaction.Id == 149 && npc.Faction != null && (uint)npc.Faction.Id == 167 &&
                    (uint)npc.Faction.MotherId == 148, "NPC and Player have their original real faction identities");
                var canAttack = npc.CanAttack(player);
                Check(canAttack, "original CanAttack permits the hostile faction pair without a null-faction fallback");
                return new { provision.SourceDiagnostics, local_spawn = Bits(provision.LocalSpawn), requested_world_spawn = Bits(provision.WorldSpawn),
                    actual_NPC = OriginalGuardData.Describe(npc), player = PlayerState(player),
                    npc_faction = (uint)npc.Faction!.Id, npc_mother_faction = (uint)npc.Faction.MotherId,
                    player_faction = (uint)player.Faction!.Id, player_origin_faction = (uint)player.OriginFaction!.Id,
                    original_CanAttack = canAttack, relation_is_not_AI = true };
            });
            Save(Path.Combine(output, "original-guard-setup.json"), setup);
            var expectedBody = await s.World.Read(() => CurrentPlayerBody(player!));
            var playerLife = await s.First.AdmitPlayerAsync(s.First.Ticket, player!).WaitAsync(TimeSpan.FromSeconds(5));
            Check(playerLife.Kind == GoActorKind.Player && playerLife.Assignment == birth.Life.Assignment,
                "original guard and Player are admitted in the same H5 owner");
            Check(s.Actor.Frames.Any(f => f.Opcode == 7 && f.Direction == "world_to_go" && f.ObservedZoneId == 179 &&
                SHA256.HashData(Convert.FromHexString(f.Hex).AsSpan(4)).SequenceEqual(SHA256.HashData(expectedBody))),
                "original Player current-WORLD serializer matches transmitted body7");
            await s.First.PumpWorldAsync(2);
            var npcEvent = await s.Worker.WaitWhere(e => HasObservation(e, birth.Id, birth.Life.Token, GoActorKind.Npc), "guard current H4 observation");
            var playerEvent = await s.Worker.WaitWhere(e => HasObservation(e, 1698, playerLife.Token, GoActorKind.Player), "Player current H4 observation");
            var actual = await s.World.Read(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out _), "guard remains current after H4 ACKs");
                Check(npc.Template.EquipWeaponsId == 225 && npc.Template.EquipClothsId == 533 && npc.Buffs.GetEffectsMatchingCondition(_ => true).Any(b => b.Template.Id == 3590),
                    "original equipment kit and passive3590 remain installed without evading the movement gate");
                var model = ModelManager.Instance.GetModelType(npc.ModelId);
                Check(npc.ModelId == 10 && model is { SubId: 1, SubType: "ActorModel" } &&
                    BitConverter.SingleToInt32Bits(npc.Scale) == BitConverter.SingleToInt32Bits(provision.Scale),
                    "actual model10 resolves to ActorModel1 and original spawn scale1.05");
                Check(npc.Equipment.GetItemBySlot((int)EquipmentItemSlot.Mainhand)?.TemplateId == 23644,
                    "actual original factory equipped mainhand23644, not just a pack identifier");
                var eligibility = GameNpcMovementEligibilityLab.Capture(npc, new(7, 7, 179));
                Check(eligibility.KnownActorModel && eligibility.ActorModelId == 1 && eligibility.KnownStance &&
                    float.IsFinite(eligibility.BaseMoveSpeed) && eligibility.BaseMoveSpeed > 0,
                    "effective getters have original model/stance closure; no missing-stance speed fallback");
                return new { NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player!) };
            });
            Save(Path.Combine(output, "original-guard-observed.json"), new { actual, NPC_life = birth.Life, Player_life = playerLife,
                player_original_body_sha256 = Convert.ToHexString(SHA256.HashData(expectedBody)), npcEvent, playerEvent,
                setup_only = true, stance_or_multiplier_overridden = false, autonomous_policy_enabled = false,
                detection_chase_attack_return_accepted = false, geometry_admitted = false });
            await s.Worker.WaitForExit(0, 20);
            await Until(() => (s.First.Summary.Revoking || s.First.Summary.Closed) && (s.Second.Summary.Revoking || s.Second.Summary.Closed),
                "original scene transport-loss callbacks publish cleanup boundary");
            await s.First.DrainAsync(); await s.Second.DrainAsync();
            await s.World.Dispatch(() => {
                Check(s.First.Summary.Closed && ReferenceEquals(s.Data.First.GetUnit(player!.ObjId), player), "owner cleanup preserves canonical Character");
                ChatManager.Instance.GetZoneChat(179).LeaveChannel(player!);
                RemoveFixturePlayer(player!); player = null;
                Check(!s.Data.First.GetAllUnits().Any(), "original scene cleanup removes owned NPC and explicit fixture Player roots");
            });
            Check(!s.Actor.Frames.Any(f => f.Opcode == GoZoneActionProtocolWire.RequestOpcode), "setup and pure primitive oracle emit no H5 action");
            await s.Record("finished");
        }
        finally { if (player != null) await s.World.Dispatch(() => {
            try { ChatManager.Instance.GetZoneChat(179).LeaveChannel(player); }
            finally { ReleaseRemainingPlayerRoots(player); player = null; }
        }); }
    }
}
