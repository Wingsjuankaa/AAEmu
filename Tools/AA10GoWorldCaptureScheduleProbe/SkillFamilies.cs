#nullable enable
using System.Diagnostics;
using System.Reflection;
using AAEmu.Commons.Network;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.Id;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.SkillControllers;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    private static ulong _skillFamilyTargetSequence;
    private static ulong _skillFamilyAimReadSequence;
    // An execution/lifecycle control inside the existing real application probe.
    // Its runtime omits the already optional Scene FSM. Target input goes through
    // the existing typed owner contract; it is not an AI or movement proposal.
    internal static async Task<Dictionary<string, object?>> RunCanonicalSkillFamiliesAsync(string output,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth birth, Character player,
        GoWorldDirectLifeHandle playerLife, string controlCase,
        Func<Task> closeAndJoinEOF, CancellationToken ct, Action<bool, string> check)
    {
        var owner = backend.Owner; var ticket = owner.Ticket;
        var reports = new List<object>(); var inputs = new List<object>();
        var result = new Dictionary<string, object?> { ["passed"] = false, ["case"] = controlCase, ["reports"] = reports,
            ["Player_CS_input"] = inputs, ["NPC_life"] = birth.Life, ["Player_life"] = playerLife,
            ["Scene_FSM_configured"] = false, ["AI_selection_activated"] = false,
            ["NPC_pose_HP_stats_RNG_or_original_delays_overridden"] = false,
            ["player_movement_collision_acceptance"] = false, ["Leap_movement_accepted"] = false };
        void Save() => Probe.Save(Path.Combine(output, "skill-families-control.json"), result);
        T Read<T>(Func<Npc, T> action)
        {
            T value = default!;
            WorldMutationGate.Run(world, () => {
                check(owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life &&
                    ReferenceEquals(world.GetUnit(npc.ObjId), npc) && ReferenceEquals(world.GetUnit(player.ObjId), player) &&
                    backend.Directory.TryGetLive(playerLife.Assignment.Endpoint, player.ObjId, out var live) &&
                    GoWorldDirectLifeHandle.From(live) == playerLife, "family control retains the exact indexed NPC/Player lives");
                value = action(npc);
            });
            return value;
        }
        async Task Wait(Func<bool> ready, string label)
        {
            var timer = Stopwatch.StartNew();
            while (!ready())
            {
                ct.ThrowIfCancellationRequested();
                if (timer.Elapsed > TimeSpan.FromSeconds(45)) throw new TimeoutException(label);
                await Task.Delay(10, ct).ConfigureAwait(false);
            }
        }
        GoWorldThreatLife Life(GoWorldDirectLifeHandle life) => new(life.Token, life.ObjId, life.Kind, life.SnapshotSha256);
        GoActorObservationValue Observation(Unit unit)
        {
            var s = GameActorObservationLab.Capture(unit, new(ticket.Mapping.RuntimeWorldId,
                ticket.Mapping.TransformInstanceId, ticket.Mapping.SpatialZoneId));
            var flags = (s.Dead ? GoActorObservationFlags.Dead : 0) | (s.Visible ? GoActorObservationFlags.Visible : 0) |
                (s.Stealth ? GoActorObservationFlags.Stealth : 0) | (s.NoFight ? GoActorObservationFlags.NoFight : 0) |
                (s.Returning ? GoActorObservationFlags.Returning : 0);
            return new(s.Scope.RuntimeWorldId, 1, flags, s.Hp, s.Mp, s.Scale,
                new(s.WorldPosition.X, s.WorldPosition.Y, s.WorldPosition.Z),
                new(s.WorldRotationRadians.X, s.WorldRotationRadians.Y, s.WorldRotationRadians.Z));
        }
        await Wait(() => Read(npc => backend.Directory.TryGetActorObservationSync(birth.Life, out var a) &&
            a.State == GoWorldThreatSyncState.Confirmed && backend.Directory.TryGetActorObservationSync(playerLife, out var b) &&
            b.State == GoWorldThreatSyncState.Confirmed), "both real H4 observations confirmed").ConfigureAwait(false);
        GoZoneActionAck targetAck = default;
        var targetTimer = Stopwatch.StartNew();
        var targetAttempts = 0;
        while (targetAck.Status != GoZoneActionStatus.Applied)
        {
            // The old setup recomputed values beside an arbitrary H4 revision.
            // Propose only from the new exact confirmed pair; World still
            // revalidates and may reject a pair that changes before commit.
            var aim = await owner.CaptureActorAimPairAsync(ticket, birth.Life, playerLife).WaitAsync(ct).ConfigureAwait(false);
            if (aim.Available)
            {
                var request = new GoZoneActionRequest(GoZoneActionKind.SetTarget, GoZoneActionTicket.From(ticket), ++_skillFamilyTargetSequence,
                    Life(birth.Life), aim.CasterRevision, aim.PairBaselineDigest, default, 0)
                    { Target = new(playerLife.Token, playerLife.ObjId, playerLife.Kind, aim.TargetRevision, 0) };
                targetAck = await owner.ApplyActionAsync(request).WaitAsync(ct).ConfigureAwait(false);
                targetAttempts++;
            }
            if (targetAck.Status == GoZoneActionStatus.Applied) break;
            if (targetTimer.Elapsed > TimeSpan.FromSeconds(45))
            {
                reports.Add(Read(npc => {
                    backend.Directory.TryGetActorObservationSync(birth.Life, out var n);
                    backend.Directory.TryGetActorObservationSync(playerLife, out var p);
                    return new { stage = "typed-target-unavailable", targetAttempts, targetAck, aim,
                        npc = Observation(npc), player = Observation(player), npc_sync = n, player_sync = p,
                        npc_target = npc.CurrentTarget?.ObjId, npc_aggro_target = npc.CurrentAggroTarget?.ObjId,
                        npc_aggro_rows = npc.AggroTable.Count, source = npc.GameAggroFacts?.Summary,
                        can_attack = npc.CanAttack(player), can_see = npc.CanSeeTarget(player) };
                })); Save();
                throw new TimeoutException("existing typed World SetTarget exact confirmed pair");
            }
            await Task.Delay(10, ct).ConfigureAwait(false);
        }
        result["typed_target_attempts"] = targetAttempts;
        result["explicit_typed_SetTarget_ACK"] = targetAck; Save();
        await Wait(() => Read(_ => player.Buffs.GetEffectFromBuffId(2423) == null && player.Hp > 0),
            "unchanged original LoggedOn immunity expires").ConfigureAwait(false);

        async Task Ready(uint id)
        {
            await Wait(() => Read(npc => {
                var template = SkillManager.Instance.GetSkillTemplate(id);
                return npc.SkillTask == null && npc.SkillLastUsed.AddMilliseconds(150) < DateTime.UtcNow &&
                    (template.IgnoreGlobalCooldown || npc.GlobalCooldown < DateTime.UtcNow) &&
                    npc.Cooldowns.GetRemaining(id, template.CooldownTags) <= TimeSpan.Zero;
            }), "original World cooldown and cast gate for " + id).ConfigureAwait(false);
        }
        async Task<GoWorldSkillExecutionFamily> Start(uint id)
        {
            await Ready(id).ConfigureAwait(false);
            GoWorldActorAimPairLab aim = default;
            var aimTimer = Stopwatch.StartNew();
            var aimDiagnosed = false;
            while (!aim.Available)
            {
                aim = await owner.CaptureActorAimPairAsync(ticket, birth.Life, playerLife).WaitAsync(ct).ConfigureAwait(false);
                if (aim.Available)
                {
                    // Exercise the registered production read handler with the
                    // real pair, reusing this application/World dispatcher. TCP
                    // framing is covered by the existing frontend probe; this
                    // in-process call does not claim a connected Go read.
                    var query = new GoActorAimPairRequestLab(aim.Ticket, ++_skillFamilyAimReadSequence,
                        aim.Caster, aim.Target, aim.CasterRevision, aim.TargetRevision, aim.PairBaselineDigest);
                    var decoded = GoActorAimProtocolWireLab.DecodeRequest(GoActorAimProtocolWireLab.EncodeRequest(query));
                    var dispatch = typeof(GoPrivateActorDirectory).GetMethod("DispatchAimReadAsync", BindingFlags.Instance | BindingFlags.NonPublic)!;
                    var response = await ((Task<GoActorAimPairResponseLab>)dispatch.Invoke(backend.Directory,
                        new object[] { ticket.ActorAssignment, decoded })!).WaitAsync(ct).ConfigureAwait(false);
                    var wireResponse = GoActorAimProtocolWireLab.DecodeResponse(GoActorAimProtocolWireLab.EncodeResponse(response));
                    check(wireResponse.Request == query && wireResponse.RequestSha256 == GoActorDigest.Hash(GoActorAimProtocolWireLab.EncodeRequest(query)),
                        "registered World Aim read preserves the exact wire pair and request hash");
                    if (wireResponse.Available)
                    {
                        check(wireResponse.CasterSphere == aim.CasterSphere && wireResponse.TargetSphere == aim.TargetSphere,
                            "registered current World Aim read preserves canonical projected shape words");
                        var stale = query with { PairBaselineDigest = default };
                        var staleDigest = GoActorDigest.Hash(new byte[] { 112 });
                        stale = stale with { PairBaselineDigest = staleDigest };
                        var rejected = await ((Task<GoActorAimPairResponseLab>)dispatch.Invoke(backend.Directory,
                            new object[] { ticket.ActorAssignment, stale })!).WaitAsync(ct).ConfigureAwait(false);
                        check(!rejected.Available && rejected.CasterSphere == default && rejected.TargetSphere == default,
                            "registered World Aim read never returns shapes under a stale pair digest");
                        reports.Add(new { stage = "World-Aim-read-contract", id, wireResponse, stale_pair = rejected,
                            registered_handler = true, real_World_capture = true, Go_TCP_read = false }); Save();
                        break;
                    }
                    aim = default;
                }
                if (!aimDiagnosed || aimTimer.Elapsed > TimeSpan.FromSeconds(45))
                {
                    reports.Add(Read(npc => {
                        object Actor(Unit unit, GoWorldDirectLifeHandle life)
                        {
                            var s = GameActorObservationLab.Capture(unit, new(ticket.Mapping.RuntimeWorldId,
                                ticket.Mapping.TransformInstanceId, ticket.Mapping.SpatialZoneId));
                            var hasSync = backend.Directory.TryGetActorObservationSync(life, out var sync);
                            var matches = hasSync && sync.MatchesValue(Observation(unit));
                            var captured = GameActorAimSphereLab.TryCapture(unit, s, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw, out var sphere);
                            var model = ModelManager.Instance.GetModelType(unit.ModelId);
                            var actor = ModelManager.Instance.GetActorModel(unit.ModelId);
                            return new { unit.ObjId, unit.ModelId, unit.ModelPostureType, parent = unit.Transform.Parent?.GameObject?.ObjId,
                                value = Observation(unit), hasSync, sync, matches, captured,
                                model = new { Id = model?.Id, SubType = model?.SubType, SubId = model?.SubId, Big = model?.Big },
                                actor = new { Id = actor?.Id, Height = actor?.Height, Radius = actor?.Radius, AddBox = actor?.AddBox } };
                        }
                        return new { stage = "World-aim-sphere-unavailable", caster = Actor(npc, birth.Life),
                            target = Actor(player, playerLife), source = npc.GameAggroFacts?.Summary };
                    })); Save();
                    aimDiagnosed = true;
                    if (aimTimer.Elapsed > TimeSpan.FromSeconds(45)) throw new TimeoutException("current World aim geometry/H4 agreement");
                }
                await Task.Delay(10, ct).ConfigureAwait(false);
            }
            check(aim.Caster == Life(birth.Life) && aim.Target == Life(playerLife) && aim.CasterRevision > 0 && aim.TargetRevision > 0 &&
                aim.CasterSphere.PoseDomain == GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw &&
                aim.TargetSphere.PoseDomain == GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw,
                "World aim sphere snapshot uses exact lives and current acknowledged H4 values in its explicit no-skeleton pose domain");
            reports.Add(new { stage = "World-aim-sphere-capture", id, aim,
                pose_scope = "World no-character-instance yaw projection; no populated Native skeleton pose acceptance",
                permission_to_use_skill = false }); Save();
            var state = Read(npc => new { utc = DateTime.UtcNow, NPC_HP = npc.Hp, Player_HP = player.Hp,
                distance = npc.GetDistanceTo(player, true), player_pose = player.Transform.World.Position,
                range = new[] { SkillManager.Instance.GetSkillTemplate(id).MinRange, SkillManager.Instance.GetSkillTemplate(id).MaxRange } });
            var family = await owner.StartOriginalWorldSkillFamilyAsync(ticket, birth.Life, playerLife, id).WaitAsync(ct).ConfigureAwait(false);
            var use = await family.UseReceipt.WaitAsync(ct).ConfigureAwait(false);
            check(use.UseAccepted && !use.Cancelled && use.Error.Length == 0, "original Use accepted skill " + id);
            // Do not serialize/write after publishing a short original Plot and
            // before requesting its cancellation. Record the actual pending
            // boundary immediately in the case below, then write after joining.
            if (controlCase != "cancel-plot")
            {
                reports.Add(new { stage = "Use", id, state, receipt = use, summary = family.Summary }); Save();
            }
            return family;
        }
        async Task Finish(uint id, GoWorldSkillExecutionFamily family)
        {
            var application = await family.ApplicationReceipt.WaitAsync(ct).ConfigureAwait(false);
            await family.DrainAsync().WaitAsync(ct).ConfigureAwait(false);
            var summary = family.Summary;
            reports.Add(new { stage = "Drain", id, application, summary,
                observed_HP = Read(npc => new { NPC_HP = npc.Hp, Player_HP = player.Hp }) }); Save();
            check(application.BodyEntered && !application.Cancelled && application.Error.Length == 0 &&
                summary is { Terminal: true, CleanupSucceeded: true, Nodes: 0, Plots: 0, ActiveUses: 0,
                    ActiveCallbacks: 0, OpenSchedules: 0, WorldSections: 0, SkillIdsTruncated: false },
                "whole original family drained and detached for " + id);
            check(Read(npc => ((BaseUnit[])typeof(SkillTlIdManager).GetProperty("AssignedUnit",
                    BindingFlags.Static | BindingFlags.NonPublic)!.GetValue(null)!).All(unit => !ReferenceEquals(unit, npc))),
                "drained family leaves no original timeline retaining this exact NPC");
        }
        var id = controlCase switch
        {
            "20276" or "cancel-plot" => 20276u,
            "39547" or "cancel-apply" => 39547u,
            "39549" or "EOF-child" => 39549u,
            "39552" => 39552u,
            _ => throw new ArgumentException("Unknown original skill control", nameof(controlCase))
        };
        var family = await Start(id).ConfigureAwait(false);
        if (controlCase == "cancel-apply")
        {
            check(!family.ApplicationReceipt.IsCompleted, "39547 original delayed application is actually pending");
            await family.CancelAndDrainAsync().WaitAsync(ct).ConfigureAwait(false);
            var application = await family.ApplicationReceipt.ConfigureAwait(false);
            check(application.Cancelled && !application.BodyEntered && family.Summary.CleanupSucceeded,
                "closing detaches the exact original pending ApplySkillTask before its body");
            reports.Add(new { stage = "cancel-original-pending-application", application, summary = family.Summary });
        }
        else if (controlCase == "cancel-plot")
        {
            var pending = family.Summary;
            // Natural completion is not evidence of pending cancellation. If
            // scheduling won first, join it and retry an original Use after its
            // real cooldown. No Plot delay, RNG, HP or task body is overridden.
            for (var attempt = 1; pending.Plots == 0 && attempt < 4; attempt++)
            {
                await family.DrainAsync().WaitAsync(ct).ConfigureAwait(false);
                check(family.Summary.CleanupSucceeded, "naturally completed Plot was joined before cancellation retry");
                reports.Add(new { stage = "Plot-completed-before-cancel-retry", attempt, summary = family.Summary });
                family = await Start(id).ConfigureAwait(false);
                pending = family.Summary;
            }
            check(pending.Plots > 0, "20276 original Plot task is actually registered before cancellation");
            var closing = family.CancelAndDrainAsync();
            await closing.WaitAsync(ct).ConfigureAwait(false);
            check(family.Summary is { Cancelled: true, Terminal: true, CleanupSucceeded: true, Plots: 0 },
                "original Plot task joined its cancellation and detached before close returns");
            reports.Add(new { stage = "Use", id, receipt = await family.UseReceipt.ConfigureAwait(false), summary = pending });
            reports.Add(new { stage = "cancel-original-Plot", pending, summary = family.Summary }); Save();
        }
        else if (controlCase == "EOF-child")
        {
            var parentApplication = await family.ApplicationReceipt.WaitAsync(ct).ConfigureAwait(false);
            check(parentApplication.BodyEntered && family.Summary.Nodes > 0 && family.Summary.AdmittedNodes > 1,
                "original parent receipt precedes its registered delayed child family drain");
            var beforeEOF = family.Summary;
            await closeAndJoinEOF().ConfigureAwait(false);
            await family.DrainAsync().WaitAsync(ct).ConfigureAwait(false);
            check(family.Summary is { Cancelled: true, Terminal: true, CleanupSucceeded: true, Nodes: 0, Plots: 0 },
                "actual canonical EOF joins original pending descendants before Player removal");
            reports.Add(new { stage = "real-EOF-pending-child", parentApplication, beforeEOF, afterEOF = family.Summary });
        }
        else
        {
            await Finish(id, family).ConfigureAwait(false);
            if (id == 20276) check(family.Summary.PlotsEntered > 0, "20276 joins its actual original companion Plot");
            if (id == 39549)
                check(new uint[] { 39549, 39550, 39551 }.All(family.Summary.SkillIds.Contains) &&
                    family.Summary.UsesInvoked >= 3 && family.Summary.ApplicationsEntered >= 2,
                    "39549 registers its original chain; the final 100-percent hit may legitimately find a dead target");
            if (id == 39552)
                check(Read(npc => !SkillControllerRules.CanCreateController(npc, npc)),
                    "original ZoneMirror rule still refuses a competing Leap controller");
        }
        if (controlCase != "EOF-child") await closeAndJoinEOF().ConfigureAwait(false);
        check(!backend.Directory.TryGetLive(playerLife.Assignment.Endpoint, playerLife.ObjId, out _) &&
            backend.Registry.PlayerSessionCount == 0, "real canonical EOF removes only this exact Player life");
        result["real_EOF_joined"] = true; result["passed"] = true; Save();
        return result;
    }
}
