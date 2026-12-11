#nullable enable
using System.Diagnostics;
using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Relay.GoActors;

static partial class ApplicationBootstrap
{
    static bool SoloPopulationEnabled => Environment.GetEnvironmentVariable("AAEMU_ZONEGO_SOLO_POPULATION") == "1";

    static bool OtherSoloRoamingEnabled => Environment.GetEnvironmentVariable("AAEMU_ZONEGO_OTHER_SOLO_ROAMING") == "1";

    static int SelfAreaSoloPopulationCount {
        get {
            if (!SoloPopulationEnabled || !GroundSoloRoamingEnabled) return 0;
            using var input=JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-inputs.json"));
            return input.RootElement.TryGetProperty("source_cohort",out var cohort) && input.RootElement.GetProperty("original_self_area_birth").GetBoolean()
                ? cohort.GetArrayLength() : 0;
        }
    }
    static bool SelfAreaSoloPopulationEnabled => SelfAreaSoloPopulationCount is 2 or 5;
    static int GroundSoloInitialSlots => 2+(SelfAreaSoloPopulationEnabled?SelfAreaSoloPopulationCount:SoloPopulationEnabled?2:1);

    // Exact new representative reuses179 instead of registering a duplicate owner.
    static bool GroundSoloRoamingEnabled {
        get {
            if (!OtherSoloRoamingEnabled || !File.Exists("/solo-roaming-inputs.json")) return false;
            using var d=JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-inputs.json"));var r=d.RootElement;var s=r.GetProperty("spawn");
            var area=r.TryGetProperty("original_self_area_birth",out var flag)&&flag.GetBoolean();
            return r.GetProperty("owner_zone_id").GetUInt32()==179 && s.GetProperty("template_id").GetUInt32()==7648 &&
                (area ? s.GetProperty("spawner_id").GetUInt32()==4905 && s.GetProperty("spawner_type").GetUInt32()==3712 &&
                    r.GetProperty("files").GetProperty("placements").GetProperty("sha256").GetString()=="e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf"
                    : s.GetProperty("spawner_id").GetUInt32()==26613 && s.GetProperty("spawner_type").GetUInt32()==8503) &&
                r.GetProperty("files").GetProperty("definition").GetProperty("sha256").GetString()=="eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904";
        }
    }

    // Another actual source NPC, through the same Program, Main0, owner and
    // canonical Character lifecycle. A protected faction is never rewritten to
    // manufacture combat; the two exact source cases keep their original rights.
    static async Task<Dictionary<string, object?>> RunOtherSoloRoamingCharacterAsync(string output, Server game,
        GoZoneBackendHost root, WorldInstance world, HostedWorkerView view, CancellationToken token, Action<bool, string> check, Action<string>? mark = null)
    {
        using var inputs = JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-inputs.json"));
        using var routes = JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-route.json"));
        var input = inputs.RootElement; var route = routes.RootElement;
        check(input.GetProperty("schema").GetString() == "source-qualified-solo-roaming-scene-v1" &&
            route.GetProperty("schema").GetString() == "shared-solo-original-roaming-ground-routes-v1" &&
            input.GetProperty("owner_zone_id").GetUInt32() == route.GetProperty("OwnerZoneID").GetUInt32() &&
            route.GetProperty("Reports").GetArrayLength() == 3 && !route.GetProperty("ObservedActorsOrWorldEncounter").GetBoolean(),
            "other roaming consumes its different original owner and source-only qualified Go route witness");
        var source = input.GetProperty("spawn"); var witnessed = route.GetProperty("Spawn");
        var ownerId = input.GetProperty("owner_zone_id").GetUInt32();
        var templateId = source.GetProperty("template_id").GetUInt32();
        var protectedSource = ownerId == 178 && templateId == 3626 && source.GetProperty("spawner_id").GetUInt32() == 4643 && source.GetProperty("spawner_type").GetUInt32() == 3523;
        var unarmedSource = ownerId == 133 && templateId == 551 && source.GetProperty("spawner_id").GetUInt32() == 15386 && source.GetProperty("spawner_type").GetUInt32() == 530;
        var armedSource = ownerId == 149 && templateId == 1599 && source.GetProperty("spawner_id").GetUInt32() == 36555 && source.GetProperty("spawner_type").GetUInt32() == 1575;
        var groundSource = GroundSoloRoamingEnabled;
        check((protectedSource || armedSource || unarmedSource || groundSource) && source.EnumerateObject().Count() == witnessed.EnumerateObject().Count(),
            "other roaming keeps its exact original qualified NPC/spawner/type descriptor");
        foreach (var field in source.EnumerateObject())
        {
            var floating = field.Name is "x" or "y" or "z" or "heading" or "scale";
            check(floating
                    ? BitConverter.SingleToUInt32Bits(field.Value.GetSingle()) == BitConverter.SingleToUInt32Bits(witnessed.GetProperty(field.Name).GetSingle())
                    : field.Value.GetUInt32() == witnessed.GetProperty(field.Name).GetUInt32(),
                "source route preserves descriptor numeric bits/fields: " + field.Name);
        }
        var staticSha = route.GetProperty("StaticSceneSHA").GetString()!;
        check(staticSha == input.GetProperty("files").GetProperty("static").GetProperty("sha256").GetString(),
            "other roaming route and installed source manifest share the exact new physical source");
        var backend = root.ForZone(ownerId);
        check(root.ZoneHosts.Count == (groundSource?2:3) && ReferenceEquals(backend, root)==groundSource && ReferenceEquals(root.ForZone(179), root) &&
            ReferenceEquals(backend.Worker, root.Worker) && ReferenceEquals(backend.Registry, root.Registry) &&
            ReferenceEquals(backend.Directory, root.Directory) && ReferenceEquals(backend.Owner, root.Owner)==groundSource &&
            backend.Plan.Mapping.SpatialZoneId == ownerId && backend.Plan.Mapping.RuntimeWorldId == 0 &&
            backend.Plan.InitialNpcSpawns.Count == (groundSource?GroundSoloInitialSlots:SoloPopulationEnabled?2:1) && backend.Plan.InitialNpcSlots == (groundSource?GroundSoloInitialSlots:SoloPopulationEnabled?2:1),
            "third original owner shares the existing worker/registry/directory and exact Main0 without another simulation");
        var slot = groundSource?2:0;
        var descriptor = backend.Plan.InitialNpcSpawns[slot];
        check(descriptor.SpawnerId == source.GetProperty("spawner_id").GetUInt32() && descriptor.SpawnerType == source.GetProperty("spawner_type").GetUInt32() && descriptor.TemplateId == templateId &&
            descriptor.Member == source.GetProperty("member_index").GetUInt32() && descriptor.Part == source.GetProperty("part_index").GetUInt32() &&
            descriptor.Table == source.GetProperty("table_index").GetUInt32() && descriptor.GroupType == 0 && descriptor.GroupId == 0 && descriptor.GroupMember == 0 &&
            descriptor.X == source.GetProperty("x").GetSingle() && descriptor.Y == source.GetProperty("y").GetSingle() &&
            descriptor.Z == source.GetProperty("z").GetSingle() && descriptor.Heading == source.GetProperty("heading").GetSingle() && descriptor.Scale == source.GetProperty("scale").GetSingle(),
            "productive host retains all original point/member/group/scale coordinates");
        var retained = Array.Empty<GoZoneBackendHostBirth>();
        if (groundSource) {
            WorldMutationGate.Run(world,()=>check(backend.Owner.Summary is { Births:2, Live:2, Pending:0 },
                "ground representative joins the two already-live original root NPCs"));
            retained=[await backend.RequestInitialNpcAsync(0,token).ConfigureAwait(false),await backend.RequestInitialNpcAsync(1,token).ConfigureAwait(false)];
            WorldMutationGate.Run(world,()=>{
                foreach(var b in retained)check(backend.Owner.TryGetNpc(b.ObjId,out var n,out var l)&&l==b.Life&&
                    ReferenceEquals(world.GetBaseUnit(b.ObjId),n)&&backend.Directory.TryGetLive(b.Life.Assignment.Endpoint,b.ObjId,out _),
                    "retained root NPC full lives exist before requesting the ground slot");
            });
        }
        var birth = await backend.RequestInitialNpcAsync(slot, token).ConfigureAwait(false);
        check(birth == await backend.RequestInitialNpcAsync(slot, token).ConfigureAwait(false), "third-owner original birth is idempotent");
        var idle = route.GetProperty("Idle"); var home = new Vector3(idle[0].GetSingle(), idle[1].GetSingle(), idle[2].GetSingle());
        Vector2 playerGoal = default;
        WorldMutationGate.Run(world, () => {
            check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life && npc.TemplateId == templateId && npc.ModelId == (groundSource?219u:10u) &&
                npc.Transform.ZoneId == ownerId && ReferenceEquals(world.GetBaseUnit(birth.ObjId), npc) && ReferenceEquals(npc.ParentWorld, world) &&
                GoSceneSoloRoamingTemplateGuard.Matches(npc), "actual factory original source NPC retains its World index, source metadata and full life");
            check(!armedSource || npc.Level == 29 && GoSceneSoloRoamingTemplateGuard.HasExplicitBasic4Weapon(npc),
                "original1599 keeps level29 and its actual original explicit0..4 mainhand weapon");
            check(!unarmedSource || npc.Level == 27 && GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc) &&
                GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc, out var fistBand) && fistBand.Min == 0 && fistBand.Max == 3,
                "original551 keeps level27, explicit empty source pack and original fist0..3 band");
            check(!groundSource || npc.Level==3 && GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc) &&
                GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc,out var groundBand) && groundBand.Min==0 && groundBand.Max==3,
                "original7648 retains ground model, level3 and positively empty source/fist0..3");
            var p = npc.Transform.World.Position;
            check(Vector2.Distance(new(p.X, p.Y), new(home.X, home.Y)) <= 6, "different NPC remains around its original anchor without relocation");
            // Only the unindexed Character seed is provisioned, as in the
            // existing canonical sessions; the NPC is observed, never placed.
            playerGoal = new(p.X + 2, p.Y);
        });
        Dictionary<string, object?>? population = null;
        if (SoloPopulationEnabled)
        {
            check(armedSource || groundSource, "population uses a qualified original representative");
            population = await ObserveOriginalSoloPopulationAsync(output, backend, world, birth, view, token, check, mark, retained:retained).ConfigureAwait(false);
            WorldMutationGate.Run(world, () => {
                check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life, "primary life survives extra population retirement");
                var current = npc.Transform.World.Position; playerGoal = new(current.X + 2, current.Y);
            });
        }
        var folder = Path.Combine(output, "other-solo-roaming"); Directory.CreateDirectory(folder);
        var eventStart = view.Events.Length;
        var cohort = new CanonicalCharacterSession.Cohort(0, 0, 0x7f000006, "Otherroamer", playerGoal,
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes("/solo-roaming-route.json"))).ToLowerInvariant(), staticSha, false,
            (_, _) => Task.CompletedTask, () => Task.CompletedTask, () => Task.CompletedTask, 0)
        {
            EventStart = eventStart,
            RequestedLevel = armedSource ? CanonicalCharacterSession.OtherArmedRoamingLevel : unarmedSource ? (byte)27 : groundSource ? (byte)3 : null,
            EntryControlScope = protectedSource
                ? "original source NPC owner178: idle movement, protected in-range CS rejection, exact EOF/SQL/retirement"
                : $"original{templateId} owner{ownerId}: original qualified source, canonical Create, idle then original Damage/Target/Basic/translated return and exact EOF/SQL/retirement; no forced NPC hostility/stats/pose or two-source retarget claim",
            EntryControlWithInput = (player, life, send, eof) => ObserveOtherSoloRoamingAsync(folder, backend, world, birth, view, player, life,
                home, eventStart, send, eof, token, check, protectedSource, retained)
        };
        var session = await CanonicalCharacterSession.RunAsync(folder, game, backend, world, birth, token, check, view,
            "/solo-roaming-route.json", cohort).ConfigureAwait(false);
        if (population != null) session["original_population"] = population;
        var control = (Dictionary<string, object?>)session["entry_control"]!;
        var playerLife = (GoWorldDirectLifeHandle)control["Player_life"]!;
        var inputEvidence = JsonSerializer.SerializeToElement(protectedSource ? control["original_CS_rejected_attack"]
            : ((Dictionary<string, object?>)control["reactive_combat"]!)["CS_input"], Json);
        var attackSequence = inputEvidence.GetProperty(protectedSource ? "attack" : "attackSequence").GetInt64();
        var fired = JsonSerializer.SerializeToElement(session["Game_frames"], Json).EnumerateArray().Where(frame => {
            if (frame.GetProperty("Direction").GetString() != "S2C" || frame.GetProperty("Level").GetByte() != 1 ||
                frame.GetProperty("Opcode").GetUInt16() != SCOffsets.SCSkillFiredPacket || frame.GetProperty("Sequence").GetInt64() <= attackSequence) return false;
            var body = new PacketStream(Convert.FromHexString(frame.GetProperty("Hex").GetString()!)[8..]);
            return body.ReadUInt16() > 0 && body.ReadByte() == 0 && body.ReadBc() == playerLife.ObjId &&
                body.ReadByte() == 0 && body.ReadBc() == birth.ObjId;
        }).Select(frame => frame.Clone()).ToArray();
        check(fired.Length > 0, "original in-range CS cast actually fired for the exact Player/NPC pair; outcome belongs to its source-qualified control");
        control["original_SC_Fired"] = fired;
        File.WriteAllText(Path.Combine(folder, "other-solo-roaming.json"), JsonSerializer.Serialize(control, Json));
        File.WriteAllText(Path.Combine(folder, "canonical-character-session.json"), JsonSerializer.Serialize(session, Json));
        check(session["passed"] is true, "other source canonical Character joined entry, protected rejection, EOF and original SQL save");
        return session;
    }

    static async Task<Dictionary<string, object?>> ObserveOtherSoloRoamingAsync(string output, GoZoneBackendHost backend,
        WorldInstance world, GoZoneBackendHostBirth birth, HostedWorkerView view, Character player, GoWorldDirectLifeHandle playerLife,
        Vector3 home, int eventStart, Func<ushort, PacketStream, Task<long>> send, Func<Task> eof, CancellationToken token, Action<bool, string> check, bool protectedSource, IReadOnlyList<GoZoneBackendHostBirth> retained)
    {
        var ownerId = backend.Plan.Mapping.SpatialZoneId;
        uint templateId = 0, modelId = 0;
        WorldMutationGate.Run(world, () => {
            check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var currentLife) && currentLife == birth.Life,
                "canonical control resolves the template from its exact current NPC life");
            templateId = npc.TemplateId; modelId = npc.ModelId;
        });
        var result = new Dictionary<string, object?> { ["passed"] = false, ["NPC_life"] = birth.Life, ["Player_life"] = playerLife,
            ["manual_NPC_pose_HP_target_or_skill"] = false, ["native_scheduler_parity"] = false, ["new_reactive_combat_accepted"] = false,
            ["retained_original_full_lives"]=retained.Select(b=>b.Life).ToArray() };
        void Save() => File.WriteAllText(Path.Combine(output, "other-solo-roaming.json"), JsonSerializer.Serialize(result, Json));
        var samples = new List<object>(); var positions = new HashSet<Vector3>(); var nearest = float.MaxValue; var maximumObservedSpeed = 0f;
        var initialNpcHP = 0; var initialPlayerHP = 0;
        WorldMutationGate.Run(world, () => { check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life,
            "other source initial sample retains the exact factory life"); initialNpcHP = npc.Hp; initialPlayerHP = player.Hp; });
        var clock = Stopwatch.StartNew();
        bool ImmunityExpired()
        {
            var expired = false; WorldMutationGate.Run(world, () => expired = player.Buffs.GetEffectFromBuffId(2423) == null); return expired;
        }
        void Observe(string phase)
        {
            WorldMutationGate.Run(world, () => {
                check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life && npc.TemplateId == templateId &&
                    npc.ModelId == modelId && npc.Transform.ZoneId == ownerId && ReferenceEquals(world.GetBaseUnit(birth.ObjId), npc) &&
                    ReferenceEquals(world.GetUnit(player.ObjId), player) && GoSceneSoloRoamingTemplateGuard.Matches(npc),
                    "other idle observations retain original exact current NPC/Player and source guard");
                check(npc.Hp == initialNpcHP && npc.Hp > 0 && player.Hp == initialPlayerHP && player.Hp > 0 &&
                    !npc.IsInBattle && !player.IsInBattle && npc.CurrentTarget == null && npc.CurrentAggroTarget == null && npc.AggroTable.IsEmpty,
                    "original protected pair has no unprovoked or rejected-attack damage, NPC target or credit");
                var zone = ZoneManager.Instance.GetZoneByKey(npc.Transform.ZoneId);
                check(npc.Faction != null && player.Faction != null && zone != null && (uint)zone.FactionId == 148 &&
                    (protectedSource ? (uint)npc.Faction.Id == 101 && (uint)npc.Faction.MotherId == 148 && !player.CanAttack(npc)
                        : (uint)npc.Faction.Id == 115 && npc.Faction.MotherId == 0 && player.CanAttack(npc) && npc.CanAttack(player) &&
                            GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc, out _)),
                    "actual original faction rules retain the protected or legally hostile source without modifying faction");
                var n = npc.Transform.World.Position; var p = player.Transform.World.Position; var point = new Vector3(n.X, n.Y, n.Z);
                var speed = npc.BaseMoveSpeed * npc.MoveSpeedMul;
                check(float.IsFinite(speed) && speed > 0 && samples.Count < 160, "bounded other-source samples retain current original positive idle speed");
                maximumObservedSpeed = Math.Max(maximumObservedSpeed, speed); positions.Add(point); nearest = Math.Min(nearest, Vector3.Distance(point, new(p.X, p.Y, p.Z)));
                samples.Add(new { phase, seconds = clock.Elapsed.TotalSeconds, xyz = new[] { point.X, point.Y, point.Z }, npc.Hp, npc.Level,
                    npc.BaseMoveSpeed, npc.MoveSpeedMul, player_hp = player.Hp, NPC_can_attack_Player = npc.CanAttack(player), Player_can_attack_NPC = player.CanAttack(npc),
                    NPC_faction = npc.Faction.Id, NPC_mother = npc.Faction.MotherId, Player_faction = player.Faction.Id, zone_faction = zone.FactionId, aggro_rows = npc.AggroTable.Count });
            });
        }
        try
        {
            while (clock.Elapsed < TimeSpan.FromSeconds(22)) { token.ThrowIfCancellationRequested(); Observe("unprovoked_idle"); await Task.Delay(200, token).ConfigureAwait(false); }
            var events = view.Events.Skip(eventStart).ToArray();
            var actions = events.Where(e => e.TryGetProperty("action_ack", out var a) && a.ValueKind == JsonValueKind.Object && MatchesObservedNpcActionLife(a, birth))
                .Select(e => e.GetProperty("action_ack").Clone()).ToArray();
            var phases = events.Where(e => e.TryGetProperty("scene", out var s) && s.ValueKind == JsonValueKind.Object &&
                Probe.SameCanonicalGoRef(s.GetProperty("NPC"), birth.ActorRef) && s.TryGetProperty("roaming", out _)).Select(e => e.GetProperty("scene").Clone()).ToArray();
            var cycles = phases.Select(s => s.GetProperty("roaming").GetProperty("cycle").GetUInt64()).Where(x => x > 0).Distinct().ToArray();
            var applied = actions.Where(a => a.GetProperty("Kind").GetUInt16() == 1 && a.GetProperty("Status").GetUInt16() == 1)
                .OrderBy(a => a.GetProperty("Sequence").GetUInt64()).Select(a => { var p = a.GetProperty("WorldPosition"); return new Vector3(p[0].GetSingle(), p[1].GetSingle(), p[2].GetSingle()); }).ToArray();
            var steps = applied.Skip(1).Zip(applied, (current, previous) => Vector3.Distance(current, previous)).ToArray();
            check(nearest <= 4 && positions.Count >= 4 && positions.Max(p => Vector2.Distance(new(p.X, p.Y), new(home.X, home.Y))) > .3f,
                "different original NPC changes World positions with a nearby canonical Player rather than a simulated route");
            check(cycles.Length >= 2 && applied.Length >= 3 && actions.All(a => a.GetProperty("Kind").GetUInt16() == 1) &&
                phases.All(s => s.GetProperty("roaming").GetProperty("idle_skill_goal_result").GetByte() == 3),
                "same other NPC life completes repeated original idle cycles and real Move ACKs without target or Basic actions");
            if (GroundSoloRoamingEnabled && backend.Plan.InitialNpcSpawns.Any(s => s.SpawnerId == 4905))
            {
                var decisions = phases.Select(s => s.GetProperty("roaming")).Where(r => r.TryGetProperty("self_area_destination_decision", out _)).ToArray();
                check(decisions.Length > 0 && decisions.All(r => r.GetProperty("self_area_name").GetString() == "4905" &&
                        r.GetProperty("self_area_destination_decision").GetByte() is 1 or 2) &&
                    decisions.Any(r => r.GetProperty("self_area_destination_decision").GetByte() == 2),
                    "current original4905 World life moves only after its worker queried the original shared self-area destination");
                result["self_area_destination_events"] = decisions;
                result["Native_area_registration_accepted"] = false;
            }
            check(steps.Length >= 3 && steps.All(d => d <= maximumObservedSpeed * .05f + .005f) && steps.Any(d => d > .01f),
                "other original World Move ACK positions obey the observed speed/cadence step budget");
            var h4 = await backend.Worker.WaitForEventAsync("actor", 0, token, e => e.GetProperty("owner_zone_id").GetUInt32() == ownerId &&
                e.TryGetProperty("actor", out var a) && a.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
                Probe.SameCanonicalGoRef(a.GetProperty("Actor").GetProperty("Ref"), birth.ActorRef) &&
                a.GetProperty("ObservationAck").GetProperty("WorldStateRevision").GetUInt64() > 0 &&
                a.GetProperty("ObservationAck").GetProperty("Actor").GetProperty("Token").GetUInt64() == birth.Life.Token).ConfigureAwait(false);
            result["NPC_H4_ACK_event"] = h4.Clone();
            result["World_samples"] = samples; result["action_receipts"] = actions; result["phases"] = phases; result["cycle_ids"] = cycles;
            result["nearest_Player_m"] = nearest; result["idle_applied_World_step_distances_m"] = steps;
            result["unprovoked_idle_World_movement"] = true; Save();
            if (protectedSource)
            {
                check(ImmunityExpired(), "original LoggedOn immunity expired before attributing protected pair rejection");
                var target = await send(CSOffsets.CSChangeTargetPacket, new PacketStream().WriteBc(birth.ObjId)).ConfigureAwait(false);
                // Observe the same band and shape distance as original Skill.Use.
                // Leave the NPC entirely under its existing roaming owner.
                var rangeWait = Stopwatch.StartNew();
                double distance = 0; SkillRangeRules.Band band = default;
                while (true)
                {
                    var ready = false;
                    WorldMutationGate.Run(world, () => {
                        check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life,
                            "protected cast range observes the exact original NPC life");
                        var template = SkillManager.Instance.GetSkillTemplate(2);
                        var skill = new Skill(template, player);
                        double min = player.ApplySkillModifiers(skill, SkillAttribute.MinRange, template.MinRange);
                        double max = player.ApplySkillModifiers(skill, SkillAttribute.Range, template.MaxRange);
                        if (template.WeaponSlotForRangeId > 0)
                        {
                            min = 0; max = 3;
                            if (player.Equipment.GetItemBySlot(template.WeaponSlotForRangeId)?.Template is WeaponTemplate weapon)
                            { min = weapon.HoldableTemplate.MinRange; max = weapon.HoldableTemplate.MaxRange; }
                        }
                        band = SkillRangeRules.Band.Of(min, max);
                        distance = player.GetDistanceTo(npc, true);
                        ready = SkillRangeRules.Check(distance, band) == null && distance <= (band.Min + band.Max) / 2;
                    });
                    if (ready) break;
                    check(rangeWait.Elapsed < TimeSpan.FromSeconds(30), "original roaming reaches protected Player cast range without NPC relocation");
                    await Task.Delay(50, token).ConfigureAwait(false);
                }
                result["protected_attack_range"] = new { distance_m = distance, band, waited_seconds = rangeWait.Elapsed.TotalSeconds };
                Save();
                var attack = await send(CSOffsets.CSStartSkillPacket, new PacketStream().Write((uint)2).Write((byte)0).WriteBc(player.ObjId)
                    .Write((byte)0).WriteBc(birth.ObjId).Write((byte)0).Write((byte)0)).ConfigureAwait(false);
                result["original_CS_rejected_attack"] = new { target, attack, skill_id = 2, target_opcode = CSOffsets.CSChangeTargetPacket,
                    attack_opcode = CSOffsets.CSStartSkillPacket, LoggedOn_immunity_expired = true, source_protection_is_current_World_CanAttack = true };
                for (var i = 0; i < 8; i++) { await Task.Delay(200, token).ConfigureAwait(false); Observe("protected_CS_rejected"); }
                result["CS_Player_selection_clear"] = await send(CSOffsets.CSChangeTargetPacket, new PacketStream().WriteBc(0u)).ConfigureAwait(false);
                var clear = Stopwatch.StartNew();
                while (true)
                {
                    var cleared = false; WorldMutationGate.Run(world, () => cleared = player.CurrentTarget == null && !player.IsAutoAttack);
                    if (cleared) break; check(clear.Elapsed < TimeSpan.FromSeconds(5), "original protected attack selection clear completes"); await Task.Delay(50, token).ConfigureAwait(false);
                }
                Observe("after_original_selection_clear");
                result["legal_attack_rejected"] = true;
            }
            else
            {
                var combat = await ObserveReactive3497Async(output, backend, world, birth, view, player, playerLife,
                    send, eof, token, check, null, templateId, "/solo-roaming-route.json").ConfigureAwait(false);
                check(combat["passed"] is true && combat["return_completed"] is true && combat["damage_seen"] is true &&
                    combat["original_NPC_Basic_damage_seen"] is true, "actual original source completed canonical Damage, World target/Basic and translated return");
                result["reactive_combat"] = combat; result["new_reactive_combat_accepted"] = true;
            }
            Save();
            await eof().ConfigureAwait(false);
            check(backend.Registry.PlayerSessionCount == 0 && !backend.Directory.TryGetLive(playerLife.Assignment.Endpoint, playerLife.ObjId, out _),
                "other canonical EOF removes exactly its Player life and lease");
            Task? retirement = null;
            WorldMutationGate.Run(world, () => {
                check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life && npc.AggroTable.IsEmpty &&
                    npc.CurrentTarget == null && npc.CurrentAggroTarget == null, "other-source retirement starts from the exact idle unlinked NPC");
                retirement = backend.Owner.RetireNpcAsync(backend.Owner.Ticket, npc, birth.Life);
            });
            await (retirement ?? throw new InvalidOperationException("other source retirement absent")).WaitAsync(token).ConfigureAwait(false);
            await backend.Owner.DrainAsync().WaitAsync(token).ConfigureAwait(false);
            var receipt = await backend.Worker.WaitForEventAsync("actor", 0, token, e => e.GetProperty("owner_zone_id").GetUInt32() == ownerId &&
                e.GetProperty("actor_epoch").GetUInt64() == birth.Life.Assignment.Epoch && e.TryGetProperty("actor", out var a) &&
                a.TryGetProperty("HasReceipt", out var h) && h.GetBoolean() && a.GetProperty("Receipt").GetProperty("Operation").GetUInt16() == 4 &&
                a.GetProperty("Receipt").GetProperty("Status").GetUInt16() == 1 && a.GetProperty("Receipt").GetProperty("ID").GetUInt32() == birth.ObjId &&
                a.GetProperty("Receipt").GetProperty("Token").GetUInt64() == birth.Life.Token &&
                GoActorDigest.Read(a.GetProperty("Receipt").GetProperty("SnapshotSHA256").EnumerateArray().Select(x => x.GetByte()).ToArray()) == birth.Life.SnapshotSha256).ConfigureAwait(false);
            WorldMutationGate.Run(world, () => {
                var summary=backend.Owner.Summary;
                check(!backend.Owner.TryGetNpc(birth.ObjId, out _, out _) && world.GetBaseUnit(birth.ObjId) == null &&
                    !backend.Directory.TryGetLive(birth.Life.Assignment.Endpoint, birth.ObjId, out _) &&
                    summary.Births==retained.Count && summary.Live==retained.Count && summary.Pending==0 && !backend.Worker.HasExited,
                    "exact original NPC withdrawal preserves only the already-live original root population");
                foreach(var b in retained)check(backend.Owner.TryGetNpc(b.ObjId,out var n,out var l)&&l==b.Life&&
                    ReferenceEquals(world.GetBaseUnit(b.ObjId),n)&&backend.Directory.TryGetLive(b.Life.Assignment.Endpoint,b.ObjId,out _),
                    "withdrawing the ground NPC preserves each other full life and original World/directory index");
            });
            result["retained_original_full_lives_verified"]=true;
            result["exact_NPC_RETIRE_ACK"] = receipt.Clone(); result["retirement_joined"] = true; result["Player_EOF_joined"] = true; result["passed"] = true; Save();
            return result;
        }
        catch { result["World_samples"] = samples; result["last_owner"] = backend.Owner.Summary; Save(); throw; }
    }

    static async Task<Dictionary<string,object?>> ObserveOriginalSelfAreaCohortAsync(string output,GoZoneBackendHost backend,
        WorldInstance world,GoZoneBackendHostBirth primary,HostedWorkerView view,CancellationToken token,
        Action<bool,string> check,Action<string>? mark,IReadOnlyList<GoZoneBackendHostBirth>? retained)
    {
        using var input=JsonDocument.Parse(File.ReadAllBytes("/solo-roaming-inputs.json"));
        var cohort=input.RootElement.GetProperty("source_cohort");
        check(cohort.GetArrayLength()==5&&retained is {Count:2}&&backend.Plan.InitialNpcSlots==7,
            "full original4905 cohort retains five source slots after the original root pair");
        for(var i=0;i<5;i++){
            var d=backend.Plan.InitialNpcSpawns[2+i];var s=cohort[i];
            check(d.SpawnerId==4905&&d.SpawnerType==3712&&d.TemplateId==7648&&d.Member==s.GetProperty("member_index").GetByte()&&
                d.Part==s.GetProperty("part_index").GetByte()&&d.Table==s.GetProperty("table_index").GetUInt16()&&d.GroupType==0&&d.GroupId==0&&d.GroupMember==0&&
                d.X==s.GetProperty("x").GetSingle()&&d.Y==s.GetProperty("y").GetSingle()&&d.Z==s.GetProperty("z").GetSingle()&&
                d.Heading==s.GetProperty("heading").GetSingle()&&d.Scale==s.GetProperty("scale").GetSingle(),
                "each cohort slot keeps its complete original descriptor; no source-name alias");
        }
        var result=new Dictionary<string,object?>{["schema"]="original-ground-roaming-population-v1",["passed"]=false,
            ["simultaneous_original_NPCs"]=5,["original_self_area_cohort"]=true,["primary_life"]=primary.Life,
            ["extra_combat_or_return_claimed"]=false,["manual_NPC_pose_HP_target_or_skill"]=false,
            ["source_cohort"]=cohort.Clone(),["source_definition_SHA256"]="eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904",
            ["source_placements_SHA256"]="e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf",
            ["source_descriptors"]=Enumerable.Range(0,5).Select(_=>new{owner_zone_id=179,spawner_id=4905,template_id=7648,model_id=219,level=3,scale=.6f}).ToArray(),
            ["retained_original_full_lives"]=retained!.Select(b=>b.Life).ToArray(),["owner_tickets"]=backend.ZoneHosts.Select(h=>h.Owner.Ticket).ToArray()};
        var births=new List<GoZoneBackendHostBirth>{primary};var samples=new List<object>();var hp=new Dictionary<uint,int>();
        var positions=new Dictionary<uint,HashSet<Vector3>>();var phasePositions=new Dictionary<(string,uint),HashSet<Vector3>>();var clock=Stopwatch.StartNew();
        void Save(){result["samples"]=samples;result["seconds"]=clock.Elapsed.TotalSeconds;File.WriteAllText(Path.Combine(output,"original-population.json"),JsonSerializer.Serialize(result,Json));}
        void Sample(string phase,IReadOnlyList<GoZoneBackendHostBirth> active){WorldMutationGate.Run(world,()=>{
            check(samples.Count<3000&&backend.Registry.PlayerSessionCount==0,"bounded original cohort sample has no Character workload");
            foreach(var birth in active){
                check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life&&npc.TemplateId==7648&&npc.ModelId==219&&npc.Level==3&&npc.Scale==.6f&&
                    ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc)&&ReferenceEquals(npc.ParentWorld,world)&&npc.Transform.ZoneId==179&&
                    GoSceneSoloRoamingTemplateGuard.Matches(npc)&&GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc)&&
                    GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc,out var band)&&band.Min==0&&band.Max==3&&
                    npc.Hp>0&&!npc.IsInBattle&&npc.CurrentTarget==null&&npc.CurrentAggroTarget==null&&npc.AggroTable.IsEmpty,
                    "every original same-spawner life remains independently indexed with original idle/combat metadata");
                if(!hp.TryGetValue(birth.ObjId,out var oldHP))hp[birth.ObjId]=oldHP=npc.Hp;check(oldHP==npc.Hp,"cohort has no unprovoked damage");
                var p=npc.Transform.World.Position;var point=new Vector3(p.X,p.Y,p.Z);
                if(!positions.TryGetValue(birth.ObjId,out var all))positions[birth.ObjId]=all=[];all.Add(point);
                if(!phasePositions.TryGetValue((phase,birth.ObjId),out var points))phasePositions[(phase,birth.ObjId)]=points=[];points.Add(point);
                samples.Add(new{phase,utc=DateTime.UtcNow,seconds=clock.Elapsed.TotalSeconds,birth.ObjId,birth.Life,position=new[]{p.X,p.Y,p.Z},npc.Hp,npc.Level,npc.TemplateId,npc.ModelId,npc.Scale});
            }
        });}
        async Task Window(string phase,string marker,IReadOnlyList<GoZoneBackendHostBirth> active){
            mark?.Invoke(marker);var timer=Stopwatch.StartNew();
            do{Sample(phase,active);Save();check(timer.Elapsed<TimeSpan.FromSeconds(60),"all active original lives move within bounded source-only observation window");await Task.Delay(200,token).ConfigureAwait(false);}
            while(timer.Elapsed<TimeSpan.FromSeconds(10)||active.Any(b=>phasePositions[(phase,b.ObjId)].Count<4));
        }
        try{
            await Window("one-original-idle","metrics-original-population-one-idle",births).ConfigureAwait(false);
            var start=view.Events.Length;
            for(var i=1;i<5;i++){
                var birth=await backend.RequestInitialNpcAsync(2+i,token).ConfigureAwait(false);
                check(birth==await backend.RequestInitialNpcAsync(2+i,token).ConfigureAwait(false)&&births.All(b=>b.ObjId!=birth.ObjId&&b.Life!=birth.Life),
                    "each original cohort slot creates one distinct idempotent full life");
                var s=cohort[i];
                WorldMutationGate.Run(world,()=>{
                    check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life)&&life==birth.Life,"cohort anchor resolves exact current life");
                    var p=npc.Transform.World.Position;var home=new Vector3(14336+s.GetProperty("x").GetSingle(),13312+s.GetProperty("y").GetSingle(),s.GetProperty("z").GetSingle());
                    check(Vector3.Distance(new(p.X,p.Y,p.Z),home)<=6,"each extra starts near its own original sampler anchor");
                    check(backend.Owner.TryGetNpc(primary.ObjId,out var first,out _)&&ReferenceEquals(first.Template,npc.Template),"all original lives share their immutable template");
                });births.Add(birth);
            }
            result["extra_lives"]=births.Skip(1).Select(b=>b.Life).ToArray();Save();
            WorldMutationGate.Run(world,()=>check(backend.Owner.Summary.Births==7&&backend.Owner.Summary.Live==7,"all five original area lives coexist with the retained root pair"));
            await Window("five-original-idle","metrics-original-population-five-idle",births).ConfigureAwait(false);
            var areaEvents=new List<object>();var moveACKs=new List<object>();
            foreach(var birth in births){
                var events=view.Events.Skip(start).Where(e=>e.TryGetProperty("scene",out var scene)&&Probe.SameCanonicalGoRef(scene.GetProperty("NPC"),birth.ActorRef)&&
                    scene.TryGetProperty("roaming",out var roaming)&&roaming.TryGetProperty("self_area_destination_decision",out _)).Select(e=>e.GetProperty("scene").Clone()).ToArray();
                check(events.Length>0&&events.All(e=>e.GetProperty("roaming").GetProperty("self_area_name").GetString()=="4905")&&
                    events.Any(e=>e.GetProperty("roaming").GetProperty("self_area_destination_decision").GetByte()==2),"every full life queries the shared original area");
                areaEvents.Add(new{birth.Life,events});
                var moves=view.Events.Skip(start).Where(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object&&MatchesObservedNpcActionLife(a,birth))
                    .Select(e=>e.GetProperty("action_ack").Clone()).Where(a=>a.GetProperty("Kind").GetUInt16()==1&&a.GetProperty("Status").GetUInt16()==1).ToArray();
                check(moves.Length>=3,"every source life has independently acknowledged World movement");moveACKs.Add(new{birth.Life,events=moves});
            }
            result["self_area_events_by_life"]=areaEvents;result["cohort_World_move_ACKs"]=moveACKs;
            var retirements=new List<object>();
            foreach(var extra in births.Skip(1).Reverse()){
                Task? pending=null;WorldMutationGate.Run(world,()=>{
                    check(backend.Owner.TryGetNpc(extra.ObjId,out var npc,out var life)&&life==extra.Life&&npc.AggroTable.IsEmpty&&npc.CurrentTarget==null,"individual cohort retirement names one idle current life");
                    pending=backend.Owner.RetireNpcAsync(backend.Owner.Ticket,npc,extra.Life);
                });
                await (pending??throw new InvalidOperationException("missing cohort retirement")).WaitAsync(token).ConfigureAwait(false);await backend.Owner.DrainAsync().WaitAsync(token).ConfigureAwait(false);
                var receipt=await backend.Worker.WaitForEventAsync("actor",0,token,e=>e.GetProperty("owner_zone_id").GetUInt32()==179&&e.GetProperty("actor_epoch").GetUInt64()==extra.Life.Assignment.Epoch&&
                    e.TryGetProperty("actor",out var a)&&a.TryGetProperty("HasReceipt",out var h)&&h.GetBoolean()&&a.GetProperty("Receipt").GetProperty("Operation").GetUInt16()==4&&
                    a.GetProperty("Receipt").GetProperty("Status").GetUInt16()==1&&a.GetProperty("Receipt").GetProperty("ID").GetUInt32()==extra.ObjId&&a.GetProperty("Receipt").GetProperty("Token").GetUInt64()==extra.Life.Token&&
                    GoActorDigest.Read(a.GetProperty("Receipt").GetProperty("SnapshotSHA256").EnumerateArray().Select(x=>x.GetByte()).ToArray())==extra.Life.SnapshotSha256).ConfigureAwait(false);
                WorldMutationGate.Run(world,()=>{
                    check(!backend.Owner.TryGetNpc(extra.ObjId,out _,out _)&&world.GetBaseUnit(extra.ObjId)==null&&!backend.Directory.TryGetLive(extra.Life.Assignment.Endpoint,extra.ObjId,out _),"only the retired cohort life leaves World and directory");
                    foreach(var survivor in births.TakeWhile(b=>b!=extra).Concat(retained!))check(backend.Owner.TryGetNpc(survivor.ObjId,out var npc,out var life)&&life==survivor.Life&&ReferenceEquals(world.GetBaseUnit(survivor.ObjId),npc),"individual retirement preserves all earlier and retained full lives");
                });retirements.Add(new{extra.Life,Receipt=receipt.Clone()});
            }
            result["extra_RETIRE_ACKs"]=retirements;result["extra_retirement_joined"]=true;
            WorldMutationGate.Run(world,()=>check(backend.Owner.Summary.Births==3&&backend.Owner.Summary.Live==3&&!backend.Worker.HasExited,"cohort withdrawal leaves primary and original root pair live"));
            await Window("one-after-extra-retirement","metrics-original-population-one-after-extra",new[]{primary}).ConfigureAwait(false);
            mark?.Invoke("other-roaming-after-population-idle");result["distinct_World_positions"]=positions.ToDictionary(x=>x.Key,x=>x.Value.Count);
            result["distinct_World_positions_by_phase"]=phasePositions.GroupBy(x=>x.Key.Item1).ToDictionary(g=>g.Key,g=>g.ToDictionary(x=>x.Key.Item2,x=>x.Value.Count));result["passed"]=true;Save();return result;
        }catch{result["last_owner"]=backend.Owner.Summary;Save();throw;}
    }

    static async Task<Dictionary<string, object?>> ObserveOriginalSoloPopulationAsync(string output, GoZoneBackendHost backend,
        WorldInstance world, GoZoneBackendHostBirth primary, HostedWorkerView view, CancellationToken token,
        Action<bool, string> check, Action<string>? mark, bool aggressiveMixed = false, IReadOnlyList<GoZoneBackendHostBirth>? retained = null)
    {
        if(SelfAreaSoloPopulationCount==5)
            return await ObserveOriginalSelfAreaCohortAsync(output,backend,world,primary,view,token,check,mark,retained).ConfigureAwait(false);
        using var input = JsonDocument.Parse(File.ReadAllBytes(aggressiveMixed?"/solo-roaming-route.json":"/solo-population-inputs.json"));
        using var route = JsonDocument.Parse(File.ReadAllBytes(aggressiveMixed?"/solo-roaming-route.json":"/solo-population-route.json"));
        var source = aggressiveMixed?input.RootElement.GetProperty("MixedNeighbor").GetProperty("Spawn"):input.RootElement.GetProperty("spawn");
        var witness = aggressiveMixed?route.RootElement.GetProperty("MixedNeighbor"):route.RootElement;
        check((aggressiveMixed || input.RootElement.GetProperty("population_idle_only").GetBoolean()) && witness.GetProperty("PopulationIdleOnly").GetBoolean() &&
            witness.GetProperty("OriginalPlacementVerified").GetBoolean() && witness.GetProperty("PlayerReturnPull").ValueKind == JsonValueKind.Null &&
            !witness.GetProperty("ObservedActorsOrWorldEncounter").GetBoolean(), "extra original source is idle/navigation qualification, not a combat/return claim");
        var ground = GroundSoloRoamingEnabled;
        var sharedArea = SelfAreaSoloPopulationEnabled;
        var extraSlot = ground?3:1;
        var ownerId = ground?179u:149u;
        var expectedExtraTemplate = sharedArea?7648u:ground?3475u:1599u;
        var expectedExtraSpawner = sharedArea?4905u:ground?134225u:(aggressiveMixed?36555u:36552u);
        var expectedExtraType = sharedArea?3712u:ground?3372u:1575u;
        var descriptor = backend.Plan.InitialNpcSpawns[extraSlot];
        check(backend.Plan.Mapping.SpatialZoneId == ownerId && descriptor.SpawnerId == expectedExtraSpawner && descriptor.SpawnerType == expectedExtraType && descriptor.TemplateId == expectedExtraTemplate &&
            descriptor.Member == source.GetProperty("member_index").GetUInt32() && descriptor.Part == source.GetProperty("part_index").GetUInt32() &&
            descriptor.Table == source.GetProperty("table_index").GetUInt32() && descriptor.GroupType == 0 && descriptor.GroupId == 0 && descriptor.GroupMember == 0 &&
            descriptor.X == source.GetProperty("x").GetSingle() && descriptor.Y == source.GetProperty("y").GetSingle() && descriptor.Z == source.GetProperty("z").GetSingle() &&
            descriptor.Heading == source.GetProperty("heading").GetSingle() && descriptor.Scale == source.GetProperty("scale").GetSingle(), "extra slot retains the actual original singleton descriptor");
        var result = new Dictionary<string, object?> { ["passed"] = false, ["simultaneous_original_NPCs"] = 2,
            ["primary_life"] = primary.Life, ["extra_combat_or_return_claimed"] = false, ["manual_NPC_pose_HP_target_or_skill"] = false };
        if(ground){result["schema"]="original-ground-roaming-population-v1";
            check(retained is {Count:2},"ground population retains exactly the prior root pair");
            result["retained_original_full_lives"]=retained!.Select(b=>b.Life).ToArray();
            result["source_descriptors"]=sharedArea
                ? new[]{new{owner_zone_id=179,spawner_id=4905,template_id=7648,model_id=219,level=3,scale=.6f},new{owner_zone_id=179,spawner_id=4905,template_id=7648,model_id=219,level=3,scale=.6f}}
                : new[]{new{owner_zone_id=179,spawner_id=26613,template_id=7648,model_id=219,level=3,scale=.6f},new{owner_zone_id=179,spawner_id=134225,template_id=3475,model_id=312,level=2,scale=1f}};
            if(sharedArea){result["original_self_area_cohort"]=true;result["source_placements_SHA256"]="e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf";result["source_cohort"]=input.RootElement.GetProperty("source_cohort").Clone();}
            result["source_definition_SHA256"]="eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904";
            result["owner_tickets"]=backend.ZoneHosts.Select(h=>h.Owner.Ticket).ToArray();}
        if(aggressiveMixed){result["schema"]="original-aggressive-mixed-population-v1";result["shared_immutable_static"]=witness.GetProperty("SharedImmutableStatic").GetBoolean();}
        var samples = new List<object>(); var positions = new Dictionary<uint, HashSet<Vector3>>();var initialHP = new Dictionary<uint,int>();
        var phasePositions = new Dictionary<(string Phase,uint Id),HashSet<Vector3>>();
        var clock = Stopwatch.StartNew();
        void Save() { result["samples"] = samples;result["seconds"] = clock.Elapsed.TotalSeconds;
            File.WriteAllText(Path.Combine(output,"original-population.json"),JsonSerializer.Serialize(result,Json)); }
        void Sample(string phase, params GoZoneBackendHostBirth[] births)
        {
            WorldMutationGate.Run(world, () => {
                check(samples.Count < 900 && backend.Registry.PlayerSessionCount == 0, "bounded population window has no Character workload");
                foreach (var birth in births)
                {
                    check(backend.Owner.TryGetNpc(birth.ObjId,out var npc,out var life) && life == birth.Life && npc.TemplateId == (sharedArea?7648u:ground?(birth==primary?7648u:3475u):aggressiveMixed&&birth==primary?1598u:1599u) && npc.Level == (sharedArea?3:ground?(birth==primary?3:2):aggressiveMixed&&birth==primary?28:29) &&
                        ReferenceEquals(world.GetBaseUnit(birth.ObjId),npc) && ReferenceEquals(npc.ParentWorld,world) && npc.Transform.ZoneId == ownerId &&
                        (aggressiveMixed&&birth==primary?GoSceneAggressiveRoamingTemplateGuard.Matches(npc):GoSceneSoloRoamingTemplateGuard.Matches(npc) &&
                            (ground?GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc)&&GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc,out var band)&&band.Min==0&&band.Max==3:GoSceneSoloRoamingTemplateGuard.HasExplicitBasic4Weapon(npc))) &&
                        npc.Hp > 0 && !npc.IsInBattle && npc.CurrentTarget == null && npc.CurrentAggroTarget == null && npc.AggroTable.IsEmpty,
                        "each original population life remains separately indexed and idle under current World guards");
                    if (!initialHP.TryGetValue(birth.ObjId,out var hp)) initialHP[birth.ObjId] = hp = npc.Hp;
                    check(npc.Hp == hp,"no unprovoked population Damage");
                    var p = npc.Transform.World.Position;var position = new Vector3(p.X,p.Y,p.Z);
                    if (!positions.TryGetValue(birth.ObjId,out var points)) positions[birth.ObjId] = points = [];
                    points.Add(position);
                    if(!phasePositions.TryGetValue((phase,birth.ObjId),out var phasePoints))phasePositions[(phase,birth.ObjId)]=phasePoints=[];
                    phasePoints.Add(position);
                    samples.Add(new { phase,utc=DateTime.UtcNow,seconds=clock.Elapsed.TotalSeconds,birth.ObjId,birth.Life,position=new[]{p.X,p.Y,p.Z},npc.Hp,npc.Level,npc.TemplateId,npc.ModelId,npc.Scale });
                }
            });
        }
        mark?.Invoke("metrics-original-population-one-idle");
        var single = Stopwatch.StartNew();
        while(single.Elapsed < TimeSpan.FromSeconds(10)) { Sample("one-original-idle",primary);await Task.Delay(200,token).ConfigureAwait(false); }
        var eventStart = view.Events.Length;
        var extra = await backend.RequestInitialNpcAsync(extraSlot,token).ConfigureAwait(false);
        check(extra == await backend.RequestInitialNpcAsync(extraSlot,token).ConfigureAwait(false) && extra.ObjId != primary.ObjId && extra.Life != primary.Life,
            "second original slot has an idempotent distinct full life");
        result["extra_life"] = extra.Life;Save();
        WorldMutationGate.Run(world, () => {
            check(backend.Owner.TryGetNpc(primary.ObjId,out var a,out _) && backend.Owner.TryGetNpc(extra.ObjId,out var b,out _) && (sharedArea?ReferenceEquals(a.Template,b.Template)&&a.ModelId==219&&b.ModelId==219:ground?!ReferenceEquals(a.Template,b.Template)&&a.ModelId==219&&b.ModelId==312:aggressiveMixed?!ReferenceEquals(a.Template,b.Template)&&a.Template.ModelId==b.Template.ModelId:ReferenceEquals(a.Template,b.Template)),
                "original actors retain their source templates and common model");
            check(backend.Owner.TryGetNpc(extra.ObjId,out var anchoredExtra,out var anchoredLife)&&anchoredLife==extra.Life,
                "extra source anchor check resolves its exact current life");
            var idle=witness.GetProperty("Idle");var p=anchoredExtra.Transform.World.Position;
            var sourceHome=new Vector3(idle[0].GetSingle(),idle[1].GetSingle(),idle[2].GetSingle());
            check(Vector3.Distance(new(p.X,p.Y,p.Z),sourceHome)<=6,
                "extra original life starts near its own source anchor, independently of the primary spawner name");
            result["owner_with_two_lives"] = backend.Owner.Summary;
            // Births counts retained birth records, not only pending creates.
            // Live capture may legitimately have queued observation work.
            check(backend.Owner.Summary.Births==(ground?4:2)&&backend.Owner.Summary.Live==(ground?4:2)&&!backend.Owner.Summary.Closed&&!backend.Owner.Summary.Revoking, "both original birth records remain live in the same owner");
        });
        mark?.Invoke("metrics-original-population-two-idle");var together = Stopwatch.StartNew();
        do {
            Sample("two-original-idle",primary,extra);Save();
            check(together.Elapsed < TimeSpan.FromSeconds(60),"both original lives produce multiple current World positions within the bounded observation window");
            await Task.Delay(200,token).ConfigureAwait(false);
        } while(together.Elapsed < TimeSpan.FromSeconds(10) || phasePositions[("two-original-idle",primary.ObjId)].Count < 4 || phasePositions[("two-original-idle",extra.ObjId)].Count < 4);
        var moves=view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("action_ack",out var a)&&a.ValueKind==JsonValueKind.Object&&MatchesObservedNpcActionLife(a,extra))
            .Select(e=>e.GetProperty("action_ack").Clone()).Where(a=>a.GetProperty("Kind").GetUInt16()==1&&a.GetProperty("Status").GetUInt16()==1).ToArray();
        check(moves.Length >= 3,"extra population movement is acknowledged for its exact life");result["extra_World_move_ACKs"] = moves;
        if(sharedArea) {
            var areaEvents=new List<object>();
            foreach(var birth in new[]{primary,extra}){
                var decisions=view.Events.Skip(eventStart).Where(e=>e.TryGetProperty("scene",out var scene)&&
                    Probe.SameCanonicalGoRef(scene.GetProperty("NPC"),birth.ActorRef)&&scene.TryGetProperty("roaming",out var roaming)&&
                    roaming.TryGetProperty("self_area_destination_decision",out _)).Select(e=>e.GetProperty("scene").Clone()).ToArray();
                check(decisions.Length>0&&decisions.All(s=>s.GetProperty("roaming").GetProperty("self_area_name").GetString()=="4905")&&
                    decisions.Any(s=>s.GetProperty("roaming").GetProperty("self_area_destination_decision").GetByte()==2),
                    "both distinct full lives query the one original4905 area before current World movement");
                areaEvents.Add(new{birth.Life,events=decisions});
            }
            result["self_area_events_by_life"]=areaEvents;
        }
        Task? retirement = null;
        WorldMutationGate.Run(world, () => {
            check(backend.Owner.TryGetNpc(extra.ObjId,out var npc,out var life) && life == extra.Life && npc.AggroTable.IsEmpty && npc.CurrentTarget == null,
                "extra retirement names only the idle original extra life");
            retirement = backend.Owner.RetireNpcAsync(backend.Owner.Ticket,npc,extra.Life);
        });
        await (retirement ?? throw new InvalidOperationException("extra retirement absent")).WaitAsync(token).ConfigureAwait(false);
        await backend.Owner.DrainAsync().WaitAsync(token).ConfigureAwait(false);
        var receipt=await backend.Worker.WaitForEventAsync("actor",0,token,e=>e.GetProperty("owner_zone_id").GetUInt32()==ownerId &&
            e.GetProperty("actor_epoch").GetUInt64()==extra.Life.Assignment.Epoch && e.TryGetProperty("actor",out var a)&&a.TryGetProperty("HasReceipt",out var h)&&h.GetBoolean()&&
            a.GetProperty("Receipt").GetProperty("Operation").GetUInt16()==4 && a.GetProperty("Receipt").GetProperty("Status").GetUInt16()==1 &&
            a.GetProperty("Receipt").GetProperty("ID").GetUInt32()==extra.ObjId && a.GetProperty("Receipt").GetProperty("Token").GetUInt64()==extra.Life.Token &&
            GoActorDigest.Read(a.GetProperty("Receipt").GetProperty("SnapshotSHA256").EnumerateArray().Select(x=>x.GetByte()).ToArray())==extra.Life.SnapshotSha256).ConfigureAwait(false);
        WorldMutationGate.Run(world, () => check(!backend.Owner.TryGetNpc(extra.ObjId,out _,out _) && world.GetBaseUnit(extra.ObjId)==null &&
            !backend.Directory.TryGetLive(extra.Life.Assignment.Endpoint,extra.ObjId,out _) && backend.Owner.TryGetNpc(primary.ObjId,out _,out var life)&&life==primary.Life&&
            backend.Owner.Summary.Births==(ground?3:1)&&backend.Owner.Summary.Live==(ground?3:1)&&!backend.Owner.Summary.Closed&&!backend.Owner.Summary.Revoking && !backend.Worker.HasExited,"exact extra retirement leaves the original primary alive and worker running"));
        result["extra_RETIRE_ACK"]=receipt.Clone();result["extra_retirement_joined"]=true;
        mark?.Invoke("metrics-original-population-one-after-extra");var after=Stopwatch.StartNew();
        while(after.Elapsed<TimeSpan.FromSeconds(10)){Sample("one-after-extra-retirement",primary);await Task.Delay(200,token).ConfigureAwait(false);}
        mark?.Invoke("other-roaming-after-population-idle");
        result["distinct_World_positions"]=positions.ToDictionary(x=>x.Key,x=>x.Value.Count);result["passed"]=true;Save();
        result["distinct_World_positions_by_phase"]=phasePositions.GroupBy(x=>x.Key.Phase).ToDictionary(g=>g.Key,g=>g.ToDictionary(x=>x.Key.Id,x=>x.Value.Count));Save();
        return result;
    }

}
