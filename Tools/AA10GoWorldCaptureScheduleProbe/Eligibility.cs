// Private supplemental Tool source. CompileLink only after the preceding
// producer-only SDK is terminal and its source/evidence have been archived.
// No production getter override, alternate Unit, or navigation clearance.
using System.Numerics;
using System.Reflection;
using System.Runtime.ExceptionServices;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.Models;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Buffs;
using AAEmu.Game.Models.Game.Skills.SkillControllers;
using AAEmu.Game.Models.Game.Skills.Templates;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Utils;
using AAEmu.World.Core.Relay.GoActors;
using Microsoft.Data.Sqlite;

static partial class Probe
{
    const string EligibilitySliceSHA = "d5ddc9b7ef94b795b86c6b69af4cf3366c1d4ef259ab8c02e9603e296a287cb9";
    const uint EligibilityRootId = 0xeeef0068, EligibilityBonusIndex = 0xeeef1068;
    static T EligibilityDataField<T>(object target, string field) =>
        (T)(target.GetType().GetField(field, BindingFlags.Instance | BindingFlags.NonPublic)
            ?? throw new MissingFieldException(target.GetType().FullName, field)).GetValue(target)!;
    static Vector3 EligibilityVector(JsonElement row, string prefix) => new(
        row.GetProperty(prefix + "_x").GetSingle(), row.GetProperty(prefix + "_y").GetSingle(), row.GetProperty(prefix + "_z").GetSingle());
    static Dictionary<uint, Model> EligibilityModels(JsonElement rows)
    {
        var actors = new Dictionary<uint, Model>();
        foreach (var row in rows.GetProperty("actor_models").EnumerateArray())
        {
            var actor = new ActorModel { Id = row.GetProperty("id").GetUInt32(),
                Radius = row.GetProperty("radius").GetSingle(), Height = row.GetProperty("height").GetSingle(),
                MovementId = row.GetProperty("movement_id").GetInt32(),
                FlyMode = row.GetProperty("fly_mode").GetString() == "t",
                UnderwaterCreature = row.GetProperty("underwater_creature").GetString() == "t" };
            actors.Add(actor.Id, actor);
        }
        var count = 0;
        foreach (var row in rows.GetProperty("game_stances").EnumerateArray())
        {
            var stance = new GameStance { Id = row.GetProperty("id").GetUInt32(),
                StanceId = (GameStanceType)checked(row.GetProperty("stance_id").GetByte() - 1),
                ActorModelId = row.GetProperty("actor_model_id").GetUInt32(), Name = row.GetProperty("name").GetString()!,
                AiMoveSpeedWalk = row.GetProperty("ai_move_speed_walk").GetSingle(),
                AiMoveSpeedRun = row.GetProperty("ai_move_speed_run").GetSingle(),
                AiMoveSpeedSlow = row.GetProperty("ai_move_speed_slow").GetSingle(),
                AiMoveSpeedSprint = row.GetProperty("ai_move_speed_sprint").GetSingle(),
                MaxSpeed = row.GetProperty("max_speed").GetSingle(), NormalSpeed = row.GetProperty("normal_speed").GetSingle(),
                HeightCollider = row.GetProperty("height_collider").GetSingle(), HeightPivot = row.GetProperty("height_pivot").GetSingle(),
                Size = EligibilityVector(row, "size"), ModelOffset = EligibilityVector(row, "model_offset"),
                ViewOffset = EligibilityVector(row, "view_offset"), UseCapsule = row.GetProperty("use_capsule").GetString() == "t" };
            ((ActorModel)actors[stance.ActorModelId]).Stances.Add(stance.StanceId, stance); count++;
        }
        Check(actors.Count == 2 && count == 18, "pinned DATA slice has two actual actors and all eighteen stance rows");
        return actors;
    }
    static GoActorObservationValue EligibilityObservation(Npc npc, GoZoneBackendMapping mapping)
    {
        var s = GameActorObservationLab.Capture(npc, new(mapping.RuntimeWorldId, mapping.TransformInstanceId, mapping.SpatialZoneId));
        var flags = (s.Dead ? GoActorObservationFlags.Dead : 0) | (s.Visible ? GoActorObservationFlags.Visible : 0) |
            (s.Stealth ? GoActorObservationFlags.Stealth : 0) | (s.NoFight ? GoActorObservationFlags.NoFight : 0) |
            (s.Returning ? GoActorObservationFlags.Returning : 0);
        return new(s.Scope.RuntimeWorldId, GoActorObservationProtocolWire.WorldCoordinateFrame, flags, s.Hp, s.Mp, s.Scale,
            new(s.WorldPosition.X, s.WorldPosition.Y, s.WorldPosition.Z), new(s.WorldRotationRadians.X, s.WorldRotationRadians.Y, s.WorldRotationRadians.Z));
    }
    static int[] EligibilityPoseBits(Npc npc)
    {
        var p = npc.Transform.World;
        return [BitConverter.SingleToInt32Bits(p.Position.X), BitConverter.SingleToInt32Bits(p.Position.Y), BitConverter.SingleToInt32Bits(p.Position.Z),
            BitConverter.SingleToInt32Bits(p.Rotation.X), BitConverter.SingleToInt32Bits(p.Rotation.Y), BitConverter.SingleToInt32Bits(p.Rotation.Z)];
    }
    static GoZoneWorldMove EligibilityMove(Npc npc, bool stop, bool displace)
    {
        var p = npc.Transform.World;
        var (rx, ry, rz) = p.ToRollPitchYawSBytesMovement();
        return new(68000, stop ? (byte)4 : (byte)2, p.Position.X + (displace ? .125f : 0), p.Position.Y, p.Position.Z,
            stop ? (short)0 : (short)100, 0, 0, rx, ry, rz, 0, stop ? (sbyte)0 : (sbyte)127, 0,
            (sbyte)GameStanceType.Relaxed, 0);
    }

    // Scene.Open + its four real factory births must already have completed.
    // This method itself runs no service or build and installs no Program hook.
    static async Task Eligibility(Scene s, Birth first, string dataSlicePath)
    {
        var initialChecks = checks;
        Check(s.Schedules.Count == 0, "policy supplement has no concurrent periodic producer");
        var bytes = File.ReadAllBytes(dataSlicePath);
        Check(bytes.Length <= 128 * 1024 && Convert.ToHexString(SHA256.HashData(bytes)).Equals(EligibilitySliceSHA, StringComparison.OrdinalIgnoreCase),
            "original metadata-only SQLite slice is exact and bounded");
        using var data = JsonDocument.Parse(bytes);
        var models = EligibilityModels(data.RootElement.GetProperty("rows"));
        var reports = new List<object>();
        var owner = s.First;
        var npc = await s.World.Read(() => { Check(owner.TryGetNpc(first.Id, out var n, out var life) && life == first.Life, "exact original factory life for policy"); return n; });
        var scope = new GameActorObservationScopeLab(owner.Ticket.Mapping.RuntimeWorldId, owner.Ticket.Mapping.TransformInstanceId, owner.Ticket.Mapping.SpatialZoneId);
        var allModels = EligibilityDataField<Dictionary<string, Dictionary<uint, Model>>>(ModelManager.Instance, "_models");
        var previousModels = allModels["ActorModel"];
        var buffs = EligibilityDataField<Dictionary<uint, BuffTemplate>>(SkillManager.Instance, "_buffs");
        Check(!buffs.ContainsKey(EligibilityRootId), "synthetic Root template DATA does not overwrite an original template");
        var originalStance = await s.World.Read(() => npc.CurrentGameStance);
        var buffData = BuffGameData.Instance;
        var buffDataFields = new[] { "_buffModifiers", "_itemModifiers", "_gradeModifiers", "_buffTolerances", "_buffTolerancesById" }
            .Select(name => typeof(BuffGameData).GetField(name, BindingFlags.Instance | BindingFlags.NonPublic)!).ToArray();
        var priorBuffData = buffDataFields.Select(field => field.GetValue(buffData)).ToArray();
        Buff? root = null;
        SkillController? controller = null;
        ulong sequence = 0;
        Exception? primaryFailure = null, cleanupFailure = null;

        async Task<GoZoneActionAck> Apply(string name, bool stop, bool displace, GoZoneActionStatus expected)
        {
            var before = await s.World.Read(() => (Pose: EligibilityPoseBits(npc), Stationary: npc.LastRelayedZoneMoveWasStationary));
            var request = await s.World.Read(() => {
                Check(owner.TryGetNpc(first.Id, out var exact, out var life) && ReferenceEquals(exact, npc) && life == first.Life, "request uses exact current Unit/life");
                Check(s.Directory.TryGetActorObservationSync(life, out var sync) && sync.State == GoWorldThreatSyncState.Confirmed, "policy uses real H4-confirmed baseline");
                var wireLife = new GoWorldThreatLife(life.Token, first.Id, life.Kind, life.SnapshotSha256);
                var observation = EligibilityObservation(npc, owner.Ticket.Mapping);
                var digest = GoZoneActionProtocolWire.BaselineDigest(owner.Ticket.ActorAssignment.Epoch,
                    owner.Ticket.ActorAssignment.Endpoint, wireLife, sync.WorldStateRevision, observation);
                return new GoZoneActionRequest(GoZoneActionKind.Move, GoZoneActionTicket.From(owner.Ticket), ++sequence,
                    wireLife, sync.WorldStateRevision, digest, EligibilityMove(npc, stop, displace), 0);
            });
            var ack = await owner.ApplyActionAsync(request).WaitAsync(TimeSpan.FromSeconds(5));
            Check(ack.Status == expected, name + " expected policy status");
            var after = await s.World.Read(() => (Pose: EligibilityPoseBits(npc), Stationary: npc.LastRelayedZoneMoveWasStationary));
            if (expected == GoZoneActionStatus.RejectedBeforeCommit)
            {
                Check(ack.Effects == GoZoneActionEffects.None && before.Pose.SequenceEqual(after.Pose), name + " preserves raw pose and emits no committed effect");
                Check(before.Stationary == after.Stationary, name + " does not run movement/idle memo update");
            }
            else Check(before.Pose.SequenceEqual(after.Pose), "positive policy invocation has exactly zero World displacement/rotation");
            reports.Add(new { name, request.Sequence, ack.Status, ack.Effects, before_pose_bits = before.Pose, after_pose_bits = after.Pose,
                stationary_before = before.Stationary, stationary_after = after.Stationary });
            return ack;
        }

        try
        {
            await s.World.Dispatch(() => {
                // Controlled empty content DATA, through the ORIGINAL loader.
                // No external DB/service, getter replacement or list insertion.
                // The synthetic Root template owns no modifier/tolerance rows.
                using (var database = new SqliteConnection("Data Source=:memory:"))
                {
                    database.Open(); using var command = database.CreateCommand();
                    command.CommandText = """
                        CREATE TABLE buff_modifiers(id INTEGER, owner_id INTEGER, owner_type TEXT, tag_id INTEGER,
                            buff_attribute_id INTEGER, unit_modifier_type_id INTEGER, value INTEGER, buff_id INTEGER,
                            synergy TEXT, enable TEXT);
                        CREATE TABLE buff_tolerances(id INTEGER, buff_tag_id INTEGER, step_duration INTEGER,
                            final_step_buff_id INTEGER, character_time_reduction INTEGER);
                        CREATE TABLE buff_tolerance_steps(id INTEGER, buff_tolerance_id INTEGER, hit_chance INTEGER, time_reduction INTEGER);
                        """;
                    command.ExecuteNonQuery(); buffData.Load(database); buffData.PostLoad();
                }
                Check(buffData.GetModifiersForBuff(EligibilityRootId).Count == 0 && buffData.GetItemModifiers(0).Count == 0 &&
                    buffData.GetGradeModifiers(0).Count == 0 && buffData.GetBuffToleranceForBuffTag(0) == null,
                    "original BuffGameData.Load/PostLoad initialized explicit empty modifier/tolerance DATA");
                Check(npc.CurrentGameStance == GameStanceType.Combat && !npc.IsInBattle, "factory stance starts at original Combat0, not implicit Relaxed1");
                Check(ReferenceEquals(ModelManager.Instance.GetActorModel(npc.Template.ModelId), previousModels[1]), "synthetic model type explicitly maps Actor1");
                allModels["ActorModel"] = models; // DATA registration only; no ModelManager or NPC getter replacement.
                npc.CurrentGameStance = GameStanceType.Relaxed; // Original setter, explicit DATA stage.
                var v = GameNpcMovementEligibilityLab.Capture(npc, scope);
                Check(v.KnownActorModel && v.KnownStance && v.ActorModelId == 1 && v.StanceId == 74 && v.Stance == GameStanceType.Relaxed && v.GroundModel,
                    "actual Actor1/Relaxed74 rows close known ground model/stance");
                Check(v.BaseMoveSpeed == 1.8f && BitConverter.SingleToInt32Bits(v.MoveSpeedMul) == 0x3f800000 && v.EffectiveMoveSpeed == 1.8f,
                    "original BaseMoveSpeed and MoveSpeedMul getters agree with DATA walk1.8 and raw+1");
                Check(!v.Root && !v.ControllerRunning && !v.Dead && !v.InBattle, "clean helper positive is current World state");
                Check(v.TurnFactsCaptured && v.CanTurn && !v.ControllerPresent,
                    "clean actor captures independent original CanTurn inputs");
                // Canonicalize ONLY the explicit fixture placement before any
                // baseline/action: zero-displacement requests then preserve all
                // pose bits despite the original movement coordinate codec.
                var life = new GoWorldThreatLife(first.Life.Token, first.Id, first.Life.Kind, first.Life.SnapshotSha256);
                var setup = new GoZoneActionRequest(GoZoneActionKind.Move, GoZoneActionTicket.From(owner.Ticket), 1, life, 0, default,
                    EligibilityMove(npc, false, false), 0);
                var canonical = GoZoneActionProtocolWire.DecodeRequest(GoZoneActionProtocolWire.EncodeRequest(setup)).Move;
                npc.Transform.Local.SetPosition(canonical.X, canonical.Y, canonical.Z,
                    (float)MathUtil.ConvertDirectionToRadian(canonical.RotationX),
                    (float)MathUtil.ConvertDirectionToRadian(canonical.RotationY),
                    (float)MathUtil.ConvertDirectionToRadian(canonical.RotationZ));
                npc.Transform.FinalizeTransform();
                reports.Add(new { name = "helper-known-positive", v.ActorModelId, v.StanceId,
                    base_speed_bits = BitConverter.SingleToInt32Bits(v.BaseMoveSpeed), multiplier_bits = BitConverter.SingleToInt32Bits(v.MoveSpeedMul),
                    source_template = "synthetic RuntimeGameFixtures.TemplateId remains unchanged; only Actor1/2 and eighteen stance DATA rows replaced" });
            });
            owner.EnableAutonomousMovementPolicy(owner.Ticket, GameStanceType.Relaxed);
            await owner.PumpWorldAsync(2).WaitAsync(TimeSpan.FromSeconds(5));
            await Apply("known-policy-zero-displacement-positive", false, false, GoZoneActionStatus.Applied);
            Check(!await s.World.Read(() => npc.LastRelayedZoneMoveWasStationary), "positive zero-displacement moving state arms an observable non-idle memo");
            await owner.PumpWorldAsync(2).WaitAsync(TimeSpan.FromSeconds(5));

            var actor = (ActorModel)models[1]; var relaxed = actor.Stances[GameStanceType.Relaxed];
            await s.World.Dispatch(() => {
                actor.Stances.Remove(GameStanceType.Relaxed);
                var v = GameNpcMovementEligibilityLab.Capture(npc, scope);
                Check(v.KnownActorModel && !v.KnownStance && float.IsNaN(v.BaseMoveSpeed), "missing stance is unsupported, not fallback1");
                Check(npc.BaseMoveSpeed == 1f, "the original NPC getter still exposes its historical fallback1 separately");
            });
            await Apply("missing-stance-rejected-without-fallback", false, true, GoZoneActionStatus.RejectedBeforeCommit);
            await s.World.Dispatch(() => actor.Stances.Add(GameStanceType.Relaxed, relaxed));

            await s.World.Dispatch(() => {
                var template = new BuffTemplate { Id = EligibilityRootId, Root = true, Duration = 0, MaxStack = 1, StackRule = BuffStackRule.Refresh };
                buffs.Add(EligibilityRootId, template); // Explicit synthetic content DATA; no retail buff-ID claim.
                root = new Buff(npc, npc, new SkillCasterUnit(npc.ObjId), template, null!, DateTime.UtcNow) { Passive = true };
                npc.Buffs.AddBuff(root);
                Check(root.InUse && ReferenceEquals(npc.Buffs.GetEffectByIndex(root.Index), root), "Root entered via original Buff constructor and Buffs.AddBuff");
                var rooted = GameNpcMovementEligibilityLab.Capture(npc, scope);
                Check(rooted.Root, "current helper observes real attached Root effect");
                Check(rooted.CanTurn, "Root alone is not one of the original four CanTurn flags");
            });
            await Apply("root-move-rejected", false, true, GoZoneActionStatus.RejectedBeforeCommit);
            await Apply("root-stop-rejected-NOT-idle", true, false, GoZoneActionStatus.RejectedBeforeCommit);
            Check(!await s.World.Read(() => npc.LastRelayedZoneMoveWasStationary), "rejected Root Stop is not an idle update");
            await s.World.Dispatch(() => { npc.Buffs.RemoveEffect(root!); root = null; Check(!GameNpcMovementEligibilityLab.Capture(npc, scope).Root, "original removal clears Root for next operation"); });

            await s.World.Dispatch(() => {
                Check(!npc.Bonuses.ContainsKey(EligibilityBonusIndex), "bonus fixture owns a fresh bounded index");
                var template = new BonusTemplate { Attribute = UnitAttribute.MoveSpeedMul, ModifierType = UnitModifierType.Value, Value = 250 };
                npc.AddBonus(EligibilityBonusIndex, new Bonus { Template = template, Value = template.Value });
                var v = GameNpcMovementEligibilityLab.Capture(npc, scope);
                Check(v.MoveSpeedMul == 1.25f && npc.MoveSpeedMul == 1.25f && v.EffectiveMoveSpeed == 1.8f * 1.25f,
                    "original AddBonus and getter produce raw multiplier1.25 without override");
            });
            await Apply("original-bonus-Mul-not-one-rejected", false, true, GoZoneActionStatus.RejectedBeforeCommit);
            await s.World.Dispatch(() => { npc.RemoveBonus(EligibilityBonusIndex, UnitAttribute.MoveSpeedMul); Check(npc.MoveSpeedMul == 1f, "original bonus removal restores multiplier1"); });

            await s.World.Dispatch(() => {
                Check(typeof(TickManager).GetField("TickThread", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(TickManager.Instance) == null,
                    "controller fixture does not start a productive tick thread");
                foreach (var field in new[] { "_eventList", "_eventsToAdd", "_eventsToRemove" })
                    Check(((System.Collections.ICollection)EligibilityDataField<object>(TickManager.Instance.OnTick, field)).Count == 0,
                        "controller fixture starts with no other tick callbacks: " + field);
                var template = new SkillControllerTemplate { KindId = 2, Value = [0, 4000, 3000, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0] };
                controller = SkillController.CreateSkillController(template, npc, npc);
                Check(controller is LeapSkillController && controller.State == SkillController.SCState.Created, "original controller factory constructs actual Leap controller");
                npc.ActiveSkillController = controller;
                var created = GameNpcMovementEligibilityLab.Capture(npc, scope);
                Check(created.ControllerPresent && !created.ControllerRunning && !created.CanTurn,
                    "Created controller presence blocks turn before Running; false Running is not absence");
                controller!.Execute(); // Original Execute; no Tick invoked while active.
                Check(controller.State == SkillController.SCState.Running && GameNpcMovementEligibilityLab.Capture(npc, scope).ControllerRunning,
                    "current helper observes original controller Running state");
            });
            await Apply("original-controller-move-rejected", false, true, GoZoneActionStatus.RejectedBeforeCommit);
            await Apply("original-controller-stop-rejected-NOT-idle", true, false, GoZoneActionStatus.RejectedBeforeCommit);
            await s.World.Dispatch(() => { controller!.End(); controller = null; TickManager.Instance.OnTick.Invoke();
                Check(npc.ActiveSkillController == null && !GameNpcMovementEligibilityLab.Capture(npc, scope).ControllerRunning,
                    "original End clears controller; inactive handler drains queued subscribe/unsubscribe without moving the NPC");
                Check(GameNpcMovementEligibilityLab.Capture(npc, scope).CanTurn, "original controller removal restores turn eligibility");
                foreach (var field in new[] { "_eventList", "_eventsToAdd", "_eventsToRemove" })
                    Check(((System.Collections.ICollection)EligibilityDataField<object>(TickManager.Instance.OnTick, field)).Count == 0,
                        "controller cleanup leaves no callback owner retention: " + field); });
            await Apply("cleared-gates-zero-displacement-positive", false, false, GoZoneActionStatus.Applied);
            await s.World.Dispatch(() => Check(!npc.GameActorLifeUnavailable && npc.HasWorldAggroAuthority, "policy samples do not retire life or release World authority"));
        }
        catch (Exception error) { primaryFailure = error; }
        finally
        {
            try
            {
                await s.World.Dispatch(() => {
                    var failures = new List<Exception>();
                    void Attempt(Action cleanup) { try { cleanup(); } catch (Exception error) { failures.Add(error); } }
                    Attempt(() => { if (controller != null) { controller.End(); controller = null; TickManager.Instance.OnTick.Invoke(); } });
                    Attempt(() => { if (root != null) { npc.Buffs.RemoveEffect(root); root = null; } });
                    Attempt(() => npc.RemoveBonus(EligibilityBonusIndex, UnitAttribute.MoveSpeedMul));
                    Attempt(() => buffs.Remove(EligibilityRootId));
                    Attempt(() => npc.CurrentGameStance = originalStance);
                    Attempt(() => allModels["ActorModel"] = previousModels);
                    for (var i = 0; i < buffDataFields.Length; i++)
                    {
                        var index = i; Attempt(() => buffDataFields[index].SetValue(buffData, priorBuffData[index]));
                    }
                    if (failures.Count != 0) throw new AggregateException("Eligibility fixture DATA cleanup failures", failures);
                });
            }
            catch (Exception error) { cleanupFailure = error; }
            Save(Path.Combine(s.Output, "eligibility-report.json"), new { checks = checks - initialChecks, original_slice_sha256 = EligibilitySliceSHA,
                cases = reports, policy_execution = "direct World owner API with real H4 baselines; no H5 request TCP/Go planner claim",
                positive_displacement = 0, synthetic_template_scope = "DATA129/copy7, factory Unit; Actor1/2+18stance original DATA; controlled synthetic Root/Bonus/Leap parameter DATA",
                navigation_clearance = false, route179 = "BlockedGeometry", autonomous_movement = false, productive_scheduler = false,
                Game_client_SC_fanout_executed = false, Stop_reject_witness = "RejectedBeforeCommit+NoEffects+rawPoseEqual+LastRelayedZoneMoveWasStationary remains false; not a client delivery proof",
                buff_modifier_DATA = "original BuffGameData.Load/PostLoad; three empty in-memory tables, original getters, prior fields restored",
                primary_failure = primaryFailure?.ToString(), cleanup_failure = cleanupFailure?.ToString(),
                no_getter_overrides = true, no_Unit_mocks = true });
        }
        if (primaryFailure != null && cleanupFailure != null) throw new AggregateException(primaryFailure, cleanupFailure);
        if (primaryFailure != null) ExceptionDispatchInfo.Capture(primaryFailure).Throw();
        if (cleanupFailure != null) ExceptionDispatchInfo.Capture(cleanupFailure).Throw();
    }
}
