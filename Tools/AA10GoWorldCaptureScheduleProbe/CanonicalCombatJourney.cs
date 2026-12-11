#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Core.Packets.Proxy;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    readonly record struct CanonicalCombatObservation(int Order, JsonElement Event, GoActorObservationValue State,
        ulong Revision, ulong Sequence, GoWorldThreatLife Life);

    // Same application, host, Character and productive capture pump. The default
    // journey sends Player input and reads evidence. Its explicit active-handoff
    // callback uses Owner/Host lifecycle APIs or original permission-checked GM
    // Game TCP input. No Tool assignment of NPC movement, targets, skills or HP.
    internal static async Task<Dictionary<string, object?>> RunCanonicalCombatJourneyAsync(string output,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth birth, Character player,
        GoWorldDirectLifeHandle playerLife, HostedWorkerView view, string routePath,
        Func<ushort, PacketStream, Task<long>> send, Func<Task> closeAndJoinEOF, CancellationToken ct,
        Action<bool, string> check, CanonicalCharacterSession.Cohort? cohort = null, bool continuousCombat = false)
    {
        var witness = cohort is { PlayerInput: false } ? ReadBoundCombatWitness(routePath, cohort, check) : ReadPlayerInputWitness(routePath);
        var routeSha = cohort?.RouteSha256 ?? PlayerInputRouteSha;
        var staticSha = cohort?.StaticSha256 ?? SceneStaticSha;
        var eventStart = cohort?.EventStart ?? 0;
        check(eventStart >= 0 && eventStart <= view.Events.Length, "encounter event watermark belongs to the existing bounded observer");
        var startingBirth = birth;
        var npcWire = InputWireLife(birth.Life); var playerWire = InputWireLife(playerLife);
        var didActiveHandoff = false; Dictionary<string, object?>? activeHandoff = null;
        var samples = new List<object>(); var inputs = new List<object>(); var phases = new HashSet<string>();
        var loggedOnBuff = new List<object>();
        Dictionary<string,object?>? levelReadControl=null;
        var continuousReports = new Dictionary<ulong, GoZoneSceneSkillReport>();
        var reportValues = new List<object>(); var continuousHits = new List<object>();
        ulong lastHitSequence = 0, lastDamageRevision = 0;
        var exactConnection = player.Connection; var exactSession = exactConnection.BackendSession;
        var exactDisconnect = exactConnection.DisconnectCompletion;
        var continuous = new Dictionary<string, object?> { ["passed"] = false, ["hits"] = continuousHits,
            ["reports_by_sequence"] = reportValues, ["report_limit"] = 128,
            ["same_Player_life"] = playerLife, ["Player_alive_before_EOF"] = false, ["TCP_same_live_connection"] = false };
        var owner = backend.Owner; var ticket = owner.Ticket; var clock = Stopwatch.StartNew();
        Dictionary<string, object?> result = new() { ["passed"] = false, ["NPC_life"] = birth.Life,
            ["Player_life"] = playerLife, ["starting_NPC"] = startingBirth,
            ["event_start"] = eventStart, ["expected_encounter"] = cohort?.ExpectedEncounter,
            ["World_samples"] = samples, ["Player_CS_input"] = inputs, ["active_target_handoff"] = activeHandoff,
            ["LoggedOn_buff_observations"] = loggedOnBuff, ["static_source_sha256"] = staticSha,
            ["route_witness_sha256"] = routeSha, ["continuous_combat_enabled"] = continuousCombat, ["continuous_combat"] = continuous };
        T Read<T>(Func<T> action)
        {
            T value = default!; WorldMutationGate.Run(world, () => value = action()); return value;
        }
        object LoggedOnSnapshot() => Read<object>(() =>
        {
            var buff = player.Buffs.GetEffectFromBuffId(2423);
            return new { sampled_utc = DateTime.UtcNow, buff_id = 2423, present = buff != null,
                instance_index = buff?.Index, state = buff?.State, in_use = buff?.InUse,
                start_time = buff?.StartTime, end_time = buff?.EndTime, duration_ms = buff?.Duration,
                time_left_ms = buff?.GetTimeLeft(), current_melee_immune = player.Buffs.CheckDamageImmune(DamageType.Melee),
                melee_immune = buff?.Template.MeleeImmune, spell_immune = buff?.Template.SpellImmune,
                ranged_immune = buff?.Template.RangedImmune, observed_only_no_buff_or_timer_change = true };
        });
        void CaptureLoggedOn(string stage)
        {
            loggedOnBuff.Add(new { stage, value = LoggedOnSnapshot() });
            Save(Path.Combine(output, "canonical-combat-logged-on-buff.json"), loggedOnBuff);
        }
        void ExactPair()
        {
            check(owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life &&
                ReferenceEquals(npc.ParentWorld, world) && ReferenceEquals(world.GetBaseUnit(npc.ObjId), npc),
                "canonical combat retains the exact original NPC and World index");
            check(playerLife.Assignment == birth.Life.Assignment && ReferenceEquals(player.ParentWorld, world) &&
                ReferenceEquals(world.GetUnit(player.ObjId), player) && ReferenceEquals(player.Connection.ActiveChar, player) &&
                backend.Directory.TryGetLive(playerLife.Assignment.Endpoint, player.ObjId, out var live) &&
                GoWorldDirectLifeHandle.From(live) == playerLife,
                "canonical combat retains the admitted Character, connection, index and full Player life");
        }
        void Capture(string label, bool playerPresent = true)
        {
            check(samples.Count < 1000, "canonical combat World sample budget");
            samples.Add(Read<object>(() =>
            {
                check(owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life,
                    "World sample identifies the original NPC life");
                return new { label, timestamp_ticks = Stopwatch.GetTimestamp(), timestamp_frequency = Stopwatch.Frequency, utc = DateTime.UtcNow,
                    NPC_life = birth.Life, NPC_actor_ref = birth.ActorRef, NPC = OriginalGuardData.Describe(npc, ticket.Mapping.SpatialZoneId), Player = playerPresent ? PlayerState(player) : null,
                    target_id = npc.CurrentAggroTarget?.ObjId ?? 0,
                    aggro = npc.AggroTable.Select(x => new { id = x.Key, owner_id = x.Value.Owner.ObjId,
                        components = x.Value.GetComponents() }).ToArray(), source = npc.GameAggroFacts?.Summary,
                    original_target_facts = !playerPresent ? null : new {
                        current_faction = (uint?)player.Faction?.Id, optional_arena_origin_faction = (uint?)player.OriginFaction?.Id,
                        original_CanAttack = npc.CanAttack(player), original_CanSeeTarget = npc.CanSeeTarget(player),
                        Player_AggroMul = player.AggroMul, NPC_IncomingAggroMul = npc.IncomingAggroMul,
                        no_faction_or_getter_override = true },
                    last_scene_skill = owner.LastSceneSkill, owner = owner.Summary,
                    capture = backend.CaptureSchedule.Summary };
            }));
        }
        JsonElement[] Events()
        {
            ct.ThrowIfCancellationRequested();
            if (backend.Worker.HasExited) throw new IOException("Program-owned worker exited during canonical combat: " + backend.Worker.StderrTail);
            return view.Events;
        }
        IEnumerable<(int Order, JsonElement Event, JsonElement Ack)> Acks()
        {
            var events = Events();
            for (var i = eventStart; i < events.Length; i++)
                if (events[i].TryGetProperty("action_ack", out var ack) && ack.ValueKind == JsonValueKind.Object)
                {
                    if (cohort != null && CombatJsonLife(ack.GetProperty("Life")) != npcWire) continue;
                    var t = ack.GetProperty("Ticket");
                    check(t.GetProperty("ZoneID").GetInt32() == ticket.ActorAssignment.Endpoint.ZoneId &&
                        t.GetProperty("NormalInstanceID").GetUInt32() == ticket.Key.JoinInstanceId &&
                        t.GetProperty("ActorInstanceID").GetUInt32() == ticket.ActorAssignment.Endpoint.InstanceId &&
                        t.GetProperty("RuntimeWorldID").GetUInt32() == ticket.Mapping.RuntimeWorldId &&
                        t.GetProperty("TransformInstanceID").GetUInt32() == ticket.Mapping.TransformInstanceId &&
                        t.GetProperty("SpatialZoneID").GetUInt32() == ticket.Mapping.SpatialZoneId &&
                        t.GetProperty("WorldSpawnRouteInstanceID").GetUInt32() == ticket.Mapping.WorldSpawnRouteInstanceId &&
                        t.GetProperty("NormalSessionID").GetUInt32() == ticket.NormalSessionId &&
                        t.GetProperty("Generation").GetUInt64() == ticket.Generation &&
                        t.GetProperty("ControlSerial").GetUInt64() == ticket.ControlSerial &&
                        t.GetProperty("ActorEpoch").GetUInt64() == ticket.ActorAssignment.Epoch &&
                        CombatJsonLife(ack.GetProperty("Life")) == npcWire,
                        "typed action ACK preserves all eleven ticket scalars and the original NPC life/SHA");
                    yield return (i, events[i], ack);
                }
        }
        CanonicalCombatObservation[] Observations()
        {
            var rows = new List<CanonicalCombatObservation>(); var events = Events();
            for (var i = 0; i < events.Length; i++)
            {
                if (!events[i].TryGetProperty("actor", out var actor) || actor.ValueKind != JsonValueKind.Object ||
                    !actor.TryGetProperty("HasObservation", out var has) || !has.GetBoolean()) continue;
                var ack = actor.GetProperty("ObservationAck"); var observation = actor.GetProperty("Observation");
                var life = CombatJsonLife(ack.GetProperty("Actor"));
                if (life != npcWire && life != playerWire) continue;
                var revision = observation.GetProperty("WorldStateRevision").GetUInt64();
                var sequence = observation.GetProperty("Sequence").GetUInt64(); var s = observation.GetProperty("State");
                var position = CombatJsonVector(s.GetProperty("WorldPosition")); var rotation = CombatJsonVector(s.GetProperty("WorldRotationRadians"));
                var value = new GoActorObservationValue(s.GetProperty("RuntimeWorldID").GetUInt32(),
                    s.GetProperty("CoordinateFrame").GetUInt32(), (GoActorObservationFlags)s.GetProperty("Flags").GetUInt32(),
                    s.GetProperty("HP").GetInt32(), s.GetProperty("MP").GetInt32(), s.GetProperty("Scale").GetSingle(), position, rotation);
                check(ack.GetProperty("Epoch").GetUInt64() == ticket.ActorAssignment.Epoch &&
                    ack.GetProperty("ZoneID").GetInt32() == ticket.ActorAssignment.Endpoint.ZoneId &&
                    ack.GetProperty("InstanceID").GetUInt32() == world.Id &&
                    ack.GetProperty("RuntimeWorldID").GetUInt32() == world.Id &&
                    ack.GetProperty("CoordinateFrame").GetUInt32() == 1 &&
                    ack.GetProperty("WorldStateRevision").GetUInt64() == revision && ack.GetProperty("Sequence").GetUInt64() == sequence,
                    "typed H4 ACK identifies the exact World, life, state revision and observation sequence");
                GoActorObservationProtocolWire.ValidateValue(ticket.ActorAssignment.Endpoint, value);
                var canonical = new GoActorObservation(ticket.ActorAssignment.Epoch, sequence, ticket.ActorAssignment.Endpoint,
                    revision, ack.GetProperty("PreviousStateRevision").GetUInt64(), life, value);
                check(GoActorDigest.Hash(GoActorObservationProtocolWire.EncodeObservation(canonical)) ==
                    CombatJsonDigest(ack.GetProperty("ObservationSHA256")), "typed H4 ACK hash covers the reconstructed canonical state bytes");
                rows.Add(new(i, events[i], value, revision, sequence, life));
            }
            return rows.ToArray();
        }
        bool SceneForThisNpc(JsonElement e, out JsonElement scene)
        {
            scene = default;
            if (!e.TryGetProperty("scene", out scene) || scene.ValueKind != JsonValueKind.Object) return false;
            if (cohort == null) return true; // Historical single-guard event schema remains accepted.
            if (!scene.TryGetProperty("NPC", out var npcRef) || !SameCanonicalGoRef(npcRef, birth.ActorRef)) return false;
            if (cohort.ExpectedEncounter != 0 && scene.GetProperty("encounter").GetUInt64() != cohort.ExpectedEncounter) return false;
            var target = scene.GetProperty("Target");
            if (target.GetProperty("ID").GetUInt32() != 0)
            {
                var exactPlayer = Events().First(x => x.TryGetProperty("actor", out var actor) &&
                    actor.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
                    CombatJsonLife(actor.GetProperty("ObservationAck").GetProperty("Actor")) == playerWire)
                    .GetProperty("actor").GetProperty("Actor").GetProperty("Ref");
                check(SameCanonicalGoRef(target, exactPlayer), "scene target retains this cohort's exact epoch/token/generation/session/World Player ref");
            }
            return true;
        }
        bool NoBasic()
        {
            var events = Events();
            return !Acks().Any(x => x.Ack.GetProperty("Kind").GetUInt16() == (ushort)GoZoneActionKind.UseBasicSkill) &&
                !events.Skip(eventStart).Any(e => SceneForThisNpc(e, out var s) && s.GetProperty("skill_attempts").GetInt32() != 0);
        }
        async Task Wait(Func<bool> condition, string description, bool playerPresent = true, int milliseconds = 75000, int pollMilliseconds = 100)
        {
            var wait = Stopwatch.StartNew();
            while (!condition())
            {
                ct.ThrowIfCancellationRequested();
                if (wait.ElapsedMilliseconds >= milliseconds)
                {
                    if (playerPresent) CaptureLoggedOn("timeout-" + description);
                    throw new TimeoutException(description);
                }
                Capture("await-" + description, playerPresent);
                await Task.Delay(pollMilliseconds, ct).ConfigureAwait(false);
            }
        }
        JsonElement Phase(string phase)
        {
            foreach (var e in Events().Skip(eventStart))
                if (SceneForThisNpc(e, out var s) && e.GetProperty("normal_instance_id").GetUInt32() == ticket.Key.JoinInstanceId)
                {
                    var name = s.GetProperty("phase").GetString()!; phases.Add(name);
                    if (name == phase) return e;
                }
            return default;
        }

        try
        {
        CaptureLoggedOn("journey-entry");
        Read(() => { ExactPair(); owner.TryGetNpc(birth.ObjId, out var npc, out _);
            check((!continuousCombat || player.Level == 55 && !AAEmu.Game.Models.AppConfiguration.Instance.World.GodMode) &&
                npc.Hp > 0 && player.Hp > 0 && npc.CanAttack(player) && npc.CanSeeTarget(player),
                "original current CanAttack/CanSee and both positive HP permit the canonical cohort");
            if (continuousCombat) continuous["original_player_setup"] = new { player.Level, player.MaxHp, player.Hp,
                GodMode = AAEmu.Game.Models.AppConfiguration.Instance.World.GodMode, playerLife,
                original_Create_Load_equipment_buffs_and_loggedOn = true, Tool_HP_stats_buffs_exp_setters = false };
            check(Vector2.Distance(new(player.Transform.World.Position.X, player.Transform.World.Position.Y), witness.OriginalGoal) <= .1f,
                "persisted SQL-rounded Character starts within0.1m of the original route goal");
            return true; });
        if (cohort != null && (cohort.AfterActiveTarget != null || cohort.AfterActiveTargetWithInput != null || cohort.ActiveTargetControlWithInput != null))
        {
            await Wait(() => Acks().Any(a => a.Ack.GetProperty("Kind").GetUInt16() == 3 &&
                a.Ack.GetProperty("Status").GetUInt16() == 1 && a.Ack.GetProperty("Effects").GetUInt16() == 4) &&
                Read(() => {
                    ExactPair(); owner.TryGetNpc(birth.ObjId, out var npc, out _);
                    return player.Hp > 0 && ReferenceEquals(npc.CurrentTarget, player) && ReferenceEquals(npc.CurrentAggroTarget, player) &&
                        npc.IsInBattle && npc.AggroTable.TryGetValue(player.ObjId, out var row) && ReferenceEquals(row.Owner, player) &&
                        row.GetComponents().Direct > 0 && player.IsInAggroListOf.TryGetValue(npc.ObjId, out var reverse) && ReferenceEquals(reverse, npc);
                }), "real-active-A-target-before-lifecycle").ConfigureAwait(false);
            var targetAck = Acks().First(a => a.Ack.GetProperty("Kind").GetUInt16() == 3 &&
                a.Ack.GetProperty("Status").GetUInt16() == 1 && a.Ack.GetProperty("Effects").GetUInt16() == 4);
            var npcTargetBaseline = Observations().First(o => o.Life == npcWire && o.Revision == targetAck.Ack.GetProperty("BaselineRevision").GetUInt64());
            var npcTargetDigest = GoSceneActionProtocolWire.ActorBaselineDigest(ticket.ActorAssignment.Epoch, ticket.ActorAssignment.Endpoint,
                npcWire, npcTargetBaseline.Revision, npcTargetBaseline.State);
            var playerTargetBaseline = Observations().First(o => o.Life == playerWire && o.Order < targetAck.Order &&
                CombatJsonDigest(targetAck.Ack.GetProperty("BaselineDigest")) == GoSceneActionProtocolWire.PairBaselineDigest(npcTargetDigest,
                    GoSceneActionProtocolWire.ActorBaselineDigest(ticket.ActorAssignment.Epoch, ticket.ActorAssignment.Endpoint, playerWire, o.Revision, o.State)));
            Read(() => { ExactPair(); owner.TryGetNpc(birth.ObjId, out var npc, out _);
                check(NoBasic() && player.Hp > 0 && Vector3.Distance(npc.Transform.World.Position, player.Transform.World.Position) > 4,
                    "active retirement boundary precedes Basic and uses the actual live World range, without retaining a delayed skill body"); return true; });
            Capture("A-active-target-before-retirement"); CaptureLoggedOn("A-active-retirement-entry");
            if (cohort.ActiveTargetControlWithInput is { } control)
            {
                var controlled = await control(player, playerLife, send, closeAndJoinEOF).ConfigureAwait(false);
                check(controlled.TryGetValue("passed", out var passed) && passed is true,
                    "explicit corpse Stop control reaches real EOF without claiming replacement combat/return");
                result["passed"] = true; result["explicit_Stop_control"] = controlled;
                result["completed_B_combat_or_return"] = false;
                result["SetTarget_A_ACK"] = targetAck.Event;
                result["NPC_A_pair_baseline"] = npcTargetBaseline.Event;
                result["Player_pair_baseline"] = playerTargetBaseline.Event;
                return result;
            }
            var previous = birth; var previousEncounter = cohort.ExpectedEncounter;
            var replacementStart = Events().Length;
            var next = cohort.AfterActiveTargetWithInput is { } inputHook
                ? await inputHook(player, playerLife, send).ConfigureAwait(false)
                : await cohort.AfterActiveTarget!(player, playerLife).ConfigureAwait(false);
            check(next.Life != previous.Life && next.Life.Assignment == playerLife.Assignment,
                "active-target handoff preserves the Player assignment and produces a distinct NPC full life");
            activeHandoff = new() { ["NPC_A"] = previous, ["encounter_A"] = previousEncounter, ["SetTarget_A_ACK"] = targetAck.Event,
                ["NPC_A_pair_baseline"] = npcTargetBaseline.Event, ["Player_pair_baseline"] = playerTargetBaseline.Event,
                ["NPC_B"] = next, ["same_Player_life"] = playerLife, ["replacement_event_start"] = replacementStart,
                ["no_manual_NPC_target_HP_pose_or_delayed_Basic"] = true,
                ["explicit_GM_Game_TCP_death_and_automatic_birth"] = cohort.AfterActiveTargetWithInput != null && !cohort.ForcedRetireDeath,
                ["forced_retire_then_original_chat_Decode_under_same_World_gate"] = cohort.ForcedRetireDeath,
                ["live_retirement_and_automatic_birth_without_GM_death"] = cohort.LiveRetireAutomatic };
            result["active_target_handoff"] = activeHandoff;
            birth = next; npcWire = InputWireLife(next.Life); eventStart = replacementStart;
            result["NPC_life"] = next.Life; result["final_NPC"] = next;
            cohort = cohort with { EventStart = replacementStart, ExpectedEncounter = 1, AfterActiveTarget = null, AfterActiveTargetWithInput = null };
            didActiveHandoff = true;
            await Wait(() => Observations().Any(o => o.Life == npcWire), "fresh-B-H4-after-active-recreation").ConfigureAwait(false);
            await Wait(() => Acks().Any(a => a.Ack.GetProperty("Kind").GetUInt16() == 3 &&
                a.Ack.GetProperty("Status").GetUInt16() == 1 && a.Ack.GetProperty("Effects").GetUInt16() == 4) &&
                Read(() => {
                    ExactPair(); owner.TryGetNpc(birth.ObjId, out var npc, out _);
                    return player.Hp > 0 && ReferenceEquals(npc.CurrentTarget, player) && ReferenceEquals(npc.CurrentAggroTarget, player) &&
                        npc.IsInBattle && npc.AggroTable.TryGetValue(player.ObjId, out var row) && ReferenceEquals(row.Owner, player) &&
                        row.GetComponents().Direct > 0 && player.IsInAggroListOf.TryGetValue(npc.ObjId, out var reverse) && ReferenceEquals(reverse, npc);
                }), "fresh-B-targets-the-same-canonical-Player").ConfigureAwait(false);
            activeHandoff["SetTarget_B_ACK"] = Acks().First(a => a.Ack.GetProperty("Kind").GetUInt16() == 3 &&
                a.Ack.GetProperty("Status").GetUInt16() == 1 && a.Ack.GetProperty("Effects").GetUInt16() == 4).Event;
            activeHandoff["B_actual_target_and_Player_reverse_confirmed"] = true;
            activeHandoff["B_initial_encounter_zero_is_source_initialization_not_a_required_emitted_phase"] = true;
            Capture("B-active-target-same-canonical-Player");
        }
        var initialNpcObservation = Observations().First(o => o.Life == npcWire);
        if (activeHandoff != null) activeHandoff["NPC_B_home_first_H4"] = initialNpcObservation.Event;
        var home = new Vector3(initialNpcObservation.State.WorldPosition.X, initialNpcObservation.State.WorldPosition.Y,
            initialNpcObservation.State.WorldPosition.Z);
        Capture("canonical-combat-admitted");
        await Wait(() => Phase("chasing").ValueKind == JsonValueKind.Object, "chasing").ConfigureAwait(false);
        await Wait(() => Acks().Any(a => a.Ack.GetProperty("Kind").GetUInt16() == 1 && a.Ack.GetProperty("Status").GetUInt16() == 1 &&
            Observations().Any(o => o.Life == npcWire && o.Order > a.Order && o.Revision > a.Ack.GetProperty("BaselineRevision").GetUInt64() &&
                o.State.WorldPosition == CombatJsonVector(a.Ack.GetProperty("WorldPosition")))), "confirmed-initial-NPC-Move").ConfigureAwait(false);
        // With no CS input, the earliest exact Player H4 precedes any Go
        // acquisition/Basic. A later sample taken after the other entry barrier
        // is not a lower bound for a legitimately earlier accepted Basic.
        CanonicalCombatObservation changed = cohort?.PlayerInput == false
            ? Observations().First(o => o.Life == playerWire)
            : Observations().Last(o => o.Life == playerWire);
        (int Order, JsonElement Event, JsonElement Ack) freshMove = default;
        if (cohort?.PlayerInput != false)
        {
        check(NoBasic(), "canonical Player stimulus starts before any typed Basic request-phase or ACK");
        var prior = Read(() => { ExactPair(); owner.TryGetNpc(birth.ObjId, out var npc, out _);
            var npcXY = new Vector2(npc.Transform.World.Position.X, npc.Transform.World.Position.Y);
            check(Vector2.Distance(npcXY, witness.OriginalGoal) > 4 && Vector2.Distance(npcXY, witness.Destination) > 4,
                "canonical stimulus begins outside Basic range of both Player segment endpoints");
            return player.Transform.World.Position; });
        var start = new Vector2(prior.X, prior.Y); var segment = witness.Destination - start;
        check(segment.Length() > 0 && segment.Length() < 4, "Player traverses only the short endpoint stimulus segment");
        var beforePlayerRevision = Observations().Where(o => o.Life == playerWire).Select(o => o.Revision).DefaultIfEmpty().Max();
        var progress = 0f; var previousTick = Stopwatch.GetTimestamp();
        for (var index = 0; index < 128 && progress < 1; index++)
        {
            var remaining = .1 - (double)(Stopwatch.GetTimestamp() - previousTick) / Stopwatch.Frequency;
            if (remaining > 0) await Task.Delay(TimeSpan.FromMilliseconds(Math.Ceiling(remaining * 1000)), ct).ConfigureAwait(false);
            var prepared = Read(() =>
            {
                ExactPair(); var now = Stopwatch.GetTimestamp(); var elapsed = (double)(now - previousTick) / Stopwatch.Frequency;
                check(NoBasic() && player.Hp > 0 && player.IsVisible && !player.DisabledSetPosition &&
                    player.Transform.Parent == null && player.Transform.StickyParent == null && player.Bonding == null,
                    "original TCP Player input remains live/unparented and before Basic");
                var baseSpeed = player.BaseMoveSpeed; var multiplier = player.MoveSpeedMul; var speed = baseSpeed * multiplier;
                check(float.IsFinite(baseSpeed) && baseSpeed > 0 && float.IsFinite(multiplier) && multiplier > 0 && float.IsFinite(speed) && speed > 0,
                    "Player input uses the original finite positive speed getters without fallback");
                var next = MathF.Min(1, progress + MathF.Min(.075f, speed * .06f) / segment.Length());
                var xy = Vector2.Lerp(start, witness.Destination, next); var z = world.Template.GetHeight(xy.X, xy.Y);
                check(float.IsFinite(z) && z != 0, "original WorldTemplate bilinear surface supplies Player input height");
                var velocity = Vector2.Normalize(segment) * MathF.Min(.5f, speed * .5f);
                var movement = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
                    Flags = MoveTypeFlags.Moving, X = xy.X, Y = xy.Y, Z = z,
                    VelX = (short)MathF.Round(velocity.X * 1000), VelY = (short)MathF.Round(velocity.Y * 1000),
                    DeltaMovement = [0, 0, 0], ActorFlags = 4 };
                var body = new PacketStream(); body.WriteBc(player.ObjId); body.Write((byte)MoveTypeEnum.Unit); body.Write(movement);
                var bytes = body.GetBytes(); var reader = new PacketStream(bytes) { StrictReads = true };
                check(reader.ReadBc() == player.ObjId && reader.ReadByte() == (byte)MoveTypeEnum.Unit, "CS body names the canonical Player");
                var quantized = new UnitMoveType(); quantized.Read(reader); var expected = new Vector3(quantized.X, quantized.Y, quantized.Z);
                var attempt = new PlayerCsInputAttempt(Convert.ToHexString(bytes), new { index, timestamp_ticks = now,
                    elapsed_seconds = elapsed, base_speed = baseSpeed, multiplier, effective_speed = speed,
                    world_before = Bits(prior), expected_world = Bits(expected), original_bilinear_height = z,
                    placement_height_diagnostic = world.Template.GeoData.GetHeight(new Vector3(xy.X, xy.Y, 0)), fixture_speed_bound_only = true })
                    { QuantizedWorld = Bits(expected) };
                inputs.Add(attempt);
                check(bytes.Length == 36 && reader.LeftBytes == 0 && Vector3.Distance(prior, expected) <= speed * elapsed,
                    "original quantized CS36 satisfies unchanged strict actual-elapsed XYZ budget");
                return (bytes, expected, next, now, attempt);
            });
            try
            {
                var seq = await send(CSOffsets.CSMoveUnitPacket, new PacketStream(prepared.bytes)).ConfigureAwait(false);
                await Wait(() => Read(() => player.Transform.World.Position == prepared.expected), "CS-commit", milliseconds: 5000, pollMilliseconds: 5).ConfigureAwait(false);
                Read(() => { ExactPair(); check(NoBasic(), "no Basic intervenes during the Player input");
                    prepared.attempt.Completed = true; prepared.attempt.WorldAfter = Bits(player.Transform.World.Position);
                    prepared.attempt.Ingress = new { C2S_sequence = seq, actual_Game_TCP = true, manual_Decode = false }; return true; });
                prior = prepared.expected; progress = prepared.next; previousTick = prepared.now;
            }
            catch (Exception e) { prepared.attempt.Failure = e.ToString(); throw; }
        }
        check(progress == 1, "canonical original CS movement reaches the witness destination within128 steps");
        var stop = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
            Flags = MoveTypeFlags.Stopping, X = prior.X, Y = prior.Y, Z = prior.Z, DeltaMovement = [0, 0, 0], ActorFlags = 4 };
        var stopBody = new PacketStream(); stopBody.WriteBc(player.ObjId); stopBody.Write((byte)MoveTypeEnum.Unit); stopBody.Write(stop);
        var stopSeq = await send(CSOffsets.CSMoveUnitPacket, stopBody).ConfigureAwait(false);
        inputs.Add(new { stopping = true, C2S_sequence = stopSeq, BodyHex = Convert.ToHexString(stopBody.GetBytes()), World = Bits(prior) });
        changed = default;
        await Wait(() => { changed = Observations().FirstOrDefault(o => o.Life == playerWire && o.Revision > beforePlayerRevision &&
            o.State.WorldPosition == new GoActorObservationVector(prior.X, prior.Y, prior.Z)); return changed.Revision != 0; }, "changed-Player-H4-ACK").ConfigureAwait(false);
        check(NoBasic() && changed.State.Hp > 0, "changed Player H4 is confirmed before Basic");
        await Wait(() => { freshMove = Acks().FirstOrDefault(a => a.Order > changed.Order && a.Ack.GetProperty("Kind").GetUInt16() == 1 &&
            a.Ack.GetProperty("Status").GetUInt16() == 1 && Observations().Any(o => o.Life == npcWire && o.Order > changed.Order &&
                o.Order < a.Order && o.Revision == a.Ack.GetProperty("BaselineRevision").GetUInt64() &&
                CombatJsonDigest(a.Ack.GetProperty("BaselineDigest")) == GoSceneActionProtocolWire.ActorBaselineDigest(
                    ticket.ActorAssignment.Epoch, ticket.ActorAssignment.Endpoint, npcWire, o.Revision, o.State)));
            return freshMove.Event.ValueKind == JsonValueKind.Object; }, "fresh-NPC-Move-after-Player-H4").ConfigureAwait(false);
        check(!Acks().Any(a => a.Order <= freshMove.Order && a.Ack.GetProperty("Kind").GetUInt16() == 5),
            "no typed Basic ACK precedes the first fresh Move after Player input");
        check(!Events().Take(freshMove.Order + 1).Skip(eventStart).Any(e => SceneForThisNpc(e, out var scene) && scene.GetProperty("skill_attempts").GetInt32() != 0),
            "source-emitted scene attempts prove no Basic request-phase precedes the first fresh Move ACK");
        }
        CaptureLoggedOn("before-original-damage-wait");
        if (continuousCombat)
        {
            await Wait(() => {
                // Report, HP, state and the canonical session are sampled together
                // under the productive World gate. No Game/Go writer is replaced.
                var observed = Read(() => {
                    ExactPair();
                    check(player.Hp > 0 && ReferenceEquals(player.Connection, exactConnection) &&
                        ReferenceEquals(exactConnection.BackendSession, exactSession) && exactSession != null &&
                        !exactConnection.IsClosing && !exactDisconnect.IsCompleted && backend.Registry.PlayerSessionCount == 1,
                        "continuous combat preserves the same positive-HP full Player life and live TCP/backend session");
                    return (Report: owner.LastSceneSkill, Hp: player.Hp, State: PlayerState(player),
                        Utc: DateTime.UtcNow, Ticks: Stopwatch.GetTimestamp());
                });
                if (observed.Report.Available && observed.Report.Caster == npcWire && observed.Report.Target == playerWire &&
                    !continuousReports.ContainsKey(observed.Report.Sequence))
                {
                    check(continuousReports.Count < 128, "continuous original Basic report budget");
                    continuousReports.Add(observed.Report.Sequence, observed.Report);
                    reportValues.Add(new { report = observed.Report, observed.Hp, observed.State, observed.Utc, observed.Ticks,
                        same_World_gate_report_HP_and_full_life_snapshot = true });
                }
                var observations = Observations();
                var basics = Acks().Where(a => a.Ack.GetProperty("Kind").GetUInt16() == 5).ToArray();
                (CanonicalCombatObservation Npc, CanonicalCombatObservation Player) Pair(JsonElement ack, int order)
                {
                    var npc = observations.FirstOrDefault(o => o.Life == npcWire && o.Revision == ack.GetProperty("BaselineRevision").GetUInt64());
                    if (npc.Revision == 0) return default;
                    var digest = GoSceneActionProtocolWire.ActorBaselineDigest(ticket.ActorAssignment.Epoch, ticket.ActorAssignment.Endpoint,
                        npcWire, npc.Revision, npc.State);
                    var target = observations.FirstOrDefault(o => o.Life == playerWire && o.Order < order &&
                        o.Revision >= changed.Revision && CombatJsonDigest(ack.GetProperty("BaselineDigest")) ==
                        GoSceneActionProtocolWire.PairBaselineDigest(digest, GoSceneActionProtocolWire.ActorBaselineDigest(
                            ticket.ActorAssignment.Epoch, ticket.ActorAssignment.Endpoint, playerWire, o.Revision, o.State)));
                    return (npc, target);
                }
                foreach (var applied in basics.Where(a => a.Ack.GetProperty("Status").GetUInt16() == 1 && a.Ack.GetProperty("Effects").GetUInt16() == 16))
                {
                    var sequence = applied.Ack.GetProperty("Sequence").GetUInt64();
                    if (sequence <= lastHitSequence || !continuousReports.TryGetValue(sequence, out var report) ||
                        !report.Outcome.UseAccepted || !report.Outcome.BodyEntered || report.Outcome.Cancelled || report.Outcome.Error.Length != 0) continue;
                    var pair = Pair(applied.Ack, applied.Order);
                    if (pair.Player.Revision == 0 || pair.Player.Revision < lastDamageRevision) continue;
                    var following = basics.FirstOrDefault(a => a.Ack.GetProperty("Sequence").GetUInt64() > sequence);
                    var upper = following.Event.ValueKind == JsonValueKind.Object ? Pair(following.Ack, following.Order).Player.Revision : 0;
                    // A later Basic ACK (including NoChange) must publish the
                    // next target baseline. LastSceneSkill publication alone
                    // cannot exclude a subsequent body whose Finish is pending.
                    if (following.Event.ValueKind != JsonValueKind.Object || upper == 0) continue;
                    var after = observations.FirstOrDefault(o => o.Life == playerWire && o.Revision > pair.Player.Revision &&
                        o.Revision > lastDamageRevision && o.State.Hp > 0 && o.State.Hp < pair.Player.State.Hp &&
                        o.Revision <= upper);
                    if (after.Revision == 0) continue;
                    continuousHits.Add(new { sequence, report, ACK = applied.Event, NPC_H4 = pair.Npc.Event,
                        target_H4_before = pair.Player.Event, target_H4_after = after.Event,
                        HP_before = pair.Player.State.Hp, HP_after = after.State.Hp,
                        HP_delta = pair.Player.State.Hp - after.State.Hp, next_Basic_target_revision_bound = upper,
                        next_Basic_ACK_pair_bounds_HP_decrease = true,
                        same_Player_life = playerLife, sampled_live_state = observed.State,
                        attribution = "exact pair baseline plus original BodyEntered value and distinct positive-HP H4 decrease, not ACK order alone" });
                    lastHitSequence = sequence; lastDamageRevision = after.Revision;
                    if (continuousHits.Count >= 2) break;
                }
                return continuousHits.Count >= 2;
            }, "two-original-Basic-bodies-with-two-positive-HP-H4-deltas").ConfigureAwait(false);
            Read(() => { ExactPair(); check(player.Hp > 0 && !exactConnection.IsClosing && !exactDisconnect.IsCompleted &&
                    ReferenceEquals(exactConnection.BackendSession, exactSession), "same canonical Player remains alive and TCP-continuous after both original Basic impacts");
                continuous["Player_alive_before_EOF"] = true; continuous["TCP_same_live_connection"] = true;
                continuous["Player_after_two_impacts"] = PlayerState(player); continuous["observed_level"] = player.Level;
                continuous["observed_MaxHp"] = player.MaxHp; continuous["GodMode"] = AAEmu.Game.Models.AppConfiguration.Instance.World.GodMode;
                continuous["passed"] = true; return true; });
        }
        else await Wait(() => Read(() => player.Hp <= 0), "original-Basic-lethal-HP").ConfigureAwait(false);
        await Wait(() => Phase("damage_observed").ValueKind == JsonValueKind.Object, "damage_observed").ConfigureAwait(false);
        var diagnosticSkill = continuousCombat ? continuousReports[lastHitSequence] : Read(() => owner.LastSceneSkill);
        if (cohort == null || didActiveHandoff)
            Read(() => { ExactPair(); check(diagnosticSkill.Available && diagnosticSkill.Caster == npcWire && diagnosticSkill.Target == playerWire &&
                diagnosticSkill.Outcome.UseAccepted && diagnosticSkill.Outcome.BodyEntered && diagnosticSkill.Outcome.Error.Length == 0 &&
                (!didActiveHandoff || !diagnosticSkill.Outcome.Cancelled) && (continuousCombat ? player.Hp > 0 : player.Hp <= 0),
                continuousCombat ? "copied exact original Basic report correlates with live World HP after two impacts" : "LastSceneSkill records the exact original accepted/application-entered Basic and actual lethal World HP"); return true; });
        var skillAck = Acks().First(a => a.Ack.GetProperty("Kind").GetUInt16() == 5 && a.Ack.GetProperty("Status").GetUInt16() == 1 &&
            (cohort != null && !didActiveHandoff || a.Ack.GetProperty("Sequence").GetUInt64() == diagnosticSkill.Sequence));
        check(skillAck.Ack.GetProperty("Effects").GetUInt16() == 16, "the exact caster's accepted Basic ACK carries SkillAccepted, independently of the owner's last-skill diagnostic");
        var npcBaseline = Observations().First(o => o.Life == npcWire && o.Revision == skillAck.Ack.GetProperty("BaselineRevision").GetUInt64());
        var npcDigest = GoSceneActionProtocolWire.ActorBaselineDigest(ticket.ActorAssignment.Epoch, ticket.ActorAssignment.Endpoint,
            npcWire, npcBaseline.Revision, npcBaseline.State);
        var targetBaseline = Observations().First(o => o.Life == playerWire && o.Revision >= changed.Revision && o.Order < skillAck.Order &&
            o.State.WorldPosition == changed.State.WorldPosition && CombatJsonDigest(skillAck.Ack.GetProperty("BaselineDigest")) ==
            GoSceneActionProtocolWire.PairBaselineDigest(npcDigest, GoSceneActionProtocolWire.ActorBaselineDigest(
                ticket.ActorAssignment.Epoch, ticket.ActorAssignment.Endpoint, playerWire, o.Revision, o.State)));
        Capture("original-World-damage-before-EOF");
        if (Environment.GetEnvironmentVariable("AAEMU_ZONEGO_LEVEL_READ_CONTROL")=="1")
            levelReadControl=await RunCanonicalLevelReadControlAsync(output,backend,world,birth,player,playerLife,ct,check).ConfigureAwait(false);
        if (cohort != null) await cohort.BeforeEOF().ConfigureAwait(false);
        await closeAndJoinEOF().ConfigureAwait(false);
        check(backend.Registry.PlayerSessionCount == (cohort?.ExpectedRemainingSessionLeases ?? 0) && !backend.Directory.TryGetLive(playerLife.Assignment.Endpoint, playerLife.ObjId, out _),
            "actual canonical EOF joins the exact Player retirement and releases its only session lease");
        Read(() => { check(world.GetUnit(playerLife.ObjId) == null && AAEmu.Game.Core.Managers.World.WorldManager.Instance.GetCharacterByObjId(playerLife.ObjId) == null,
            "actual canonical cleanup removes both Player World indices"); return true; });
        JsonElement retired = default;
        await Wait(() => { retired = Events().FirstOrDefault(e => e.TryGetProperty("actor", out var a) && a.ValueKind == JsonValueKind.Object &&
                a.TryGetProperty("HasReceipt", out var h) && h.GetBoolean() && a.GetProperty("Receipt").GetProperty("Operation").GetUInt16() == 4 &&
                a.GetProperty("Receipt").GetProperty("Status").GetUInt16() == 1 &&
                a.GetProperty("Receipt").GetProperty("Epoch").GetUInt64() == playerLife.Assignment.Epoch &&
                CombatJsonLife(a.GetProperty("Receipt")) == playerWire);
            return retired.ValueKind == JsonValueKind.Object; }, "typed-exact-Player-RETIRE-ACK", playerPresent: false, milliseconds: 5000).ConfigureAwait(false);
        await Wait(() => Phase("returned").ValueKind == JsonValueKind.Object, "returned", playerPresent: false).ConfigureAwait(false);
        var returned = Read<object>(() => { check(owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life &&
                ReferenceEquals(world.GetBaseUnit(npc.ObjId), npc) && Vector3.Distance(npc.Transform.World.Position, home) <= 2 &&
                npc.CurrentTarget == null && npc.CurrentAggroTarget == null && !npc.IsInBattle && npc.AggroTable.IsEmpty &&
                npc.GameAggroFacts is { } source && !source.Summary.Unsynced,
                "same original NPC returns within2m and clears scene target/aggro/battle with synchronized canonical source");
            return new { NPC = OriginalGuardData.Describe(npc, ticket.Mapping.SpatialZoneId), life, home = Bits(home), distance = Vector3.Distance(npc.Transform.World.Position, home),
                source = npc.GameAggroFacts!.Summary, scene = Phase("returned") }; });
        Capture("returned-after-original-EOF", playerPresent: false);
        if (cohort != null) await cohort.AfterReturn().ConfigureAwait(false);
        result = new() { ["passed"] = true, ["seconds"] = clock.Elapsed.TotalSeconds, ["NPC_life"] = birth.Life,
            ["Player_life"] = playerLife, ["event_start"] = eventStart, ["expected_encounter"] = cohort?.ExpectedEncounter,
            ["static_source_sha256"] = staticSha, ["route_witness_sha256"] = routeSha,
            ["World_samples"] = samples, ["Player_CS_input"] = inputs,
            ["changed_Player_H4_ACK"] = cohort?.PlayerInput == false ? null : changed.Event,
            ["initial_Player_H4_ACK_without_input_stimulus"] = cohort?.PlayerInput == false ? changed.Event : null,
            ["first_fresh_NPC_Move_ACK"] = freshMove.Event.ValueKind == JsonValueKind.Object ? freshMove.Event : null,
            ["last_scene_skill"] = cohort == null || didActiveHandoff ? (object)diagnosticSkill : null, ["owner_last_scene_skill_diagnostic_only"] = diagnosticSkill,
            ["Player_input_stimulus"] = cohort?.PlayerInput ?? true, ["Basic_ACK"] = skillAck.Event,
            ["Basic_NPC_H4"] = npcBaseline.Event, ["Basic_target_H4"] = targetBaseline.Event,
            ["LoggedOn_buff_observations"] = loggedOnBuff, ["continuous_combat_enabled"] = continuousCombat, ["continuous_combat"] = continuous,
            ["level_read_control"] = levelReadControl, ["Player_RETIRE_ACK"] = retired, ["returned"] = returned, ["phases"] = phases.ToArray(),
            ["active_target_handoff"] = activeHandoff, ["starting_NPC"] = startingBirth, ["final_NPC"] = birth,
            ["starting_NPC_A"] = didActiveHandoff ? (object)startingBirth : null, ["final_NPC_B"] = didActiveHandoff ? (object)birth : null,
            ["actual_Program_callbacks_unchanged"] = true, ["manual_NPC_movement_skill_or_HP"] = false,
            ["typed_event_order_not_raw_TCP_global_order"] = true, ["replan_source_inferred_not_distinct_route"] = cohort?.PlayerInput != false,
            ["full_EOF_capture_claimed"] = false, ["login_accepted"] = false, ["native_AI_or_global_collision_parity"] = false };
        return result;
        }
        catch (Exception error)
        {
            result["primary_error"] = error.ToString();
            try { CaptureLoggedOn("failure"); }
            catch (Exception diagnosticError) { result["failure_buff_snapshot_error"] = diagnosticError.ToString(); }
            throw;
        }
        finally
        {
            result["seconds"] = clock.Elapsed.TotalSeconds;
            result["phases"] = phases.ToArray();
            try { Save(Path.Combine(output, "canonical-combat-journey.json"), result); }
            catch (Exception evidenceError) when (result.ContainsKey("primary_error"))
            {
                // Preserve the original gameplay/timeout stack if retaining its
                // detached diagnostic artifact also fails.
                Console.Error.WriteLine("Canonical combat evidence retention failed: " + evidenceError);
            }
        }
    }

    static GoActorDigest CombatJsonDigest(JsonElement value) => GoActorDigest.Read(value.EnumerateArray().Select(x => x.GetByte()).ToArray());
    // The second route is supplied by the same frozen Go query, not synthesized
    // from a straight line or nominal block bounds. It has no extra Player input.
    static PlayerInputWitness ReadBoundCombatWitness(string path, CanonicalCharacterSession.Cohort cohort, Action<bool, string> check)
    {
        var bytes = File.ReadAllBytes(path);
        check(Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(bytes)).Equals(cohort.RouteSha256, StringComparison.OrdinalIgnoreCase),
            "second guard consumes its exact frozen Go route witness");
        using var document = JsonDocument.Parse(bytes); var root = document.RootElement;
        check(root.GetProperty("ConfiguredStaticSetSeparated").GetBoolean() &&
            root.GetProperty("Input").GetProperty("StaticSceneSHA").GetString() == cohort.StaticSha256,
            "second guard route was admitted against its declared configured static source");
        var points = root.GetProperty("Evidence").GetProperty("Route").GetProperty("Points");
        var count = points.GetArrayLength();
        check(count >= 2 && count <= 10000, "second guard has a bounded nonempty source route");
        foreach (var direction in new[] { "Forward", "Reverse" })
            check(root.GetProperty(direction).GetArrayLength() == count - 1 &&
                root.GetProperty(direction).EnumerateArray().All(value => value.GetInt32() == 2),
                "every second-guard source route segment has archived separation in " + direction);
        var goal = new Vector2(points[count - 1].GetProperty("X").GetSingle(), points[count - 1].GetProperty("Y").GetSingle());
        check(goal == cohort.Goal, "the second canonical seed is the exact source query goal before original SQL rounding");
        return new(goal, goal);
    }
    internal static bool SameCanonicalGoRef(JsonElement actual, JsonElement expected)
    {
        if (actual.ValueKind != JsonValueKind.Object || expected.ValueKind != JsonValueKind.Object) return false;
        foreach (var field in new[] { "Epoch", "WorldToken", "Generation", "LocalSession", "ZoneID", "InstanceID", "ID", "Kind" })
            if (!actual.TryGetProperty(field, out var a) || !expected.TryGetProperty(field, out var e) || a.GetRawText() != e.GetRawText()) return false;
        return true;
    }
    internal static GoWorldThreatLife CombatJsonLife(JsonElement value) => new(value.GetProperty("Token").GetUInt64(),
        value.GetProperty("ID").GetUInt32(), (GoActorKind)value.GetProperty("Kind").GetByte(), CombatJsonDigest(value.GetProperty("SnapshotSHA256")));
    static GoActorObservationVector CombatJsonVector(JsonElement value) => new(value[0].GetSingle(), value[1].GetSingle(), value[2].GetSingle());
}
