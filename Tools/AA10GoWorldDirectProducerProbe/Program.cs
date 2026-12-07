using System.Collections.Concurrent;
using System.Diagnostics;
using System.Net;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Commons.Network;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Effects;
using AAEmu.Game.Models.Game.Skills.Templates;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

sealed class ProbeWorldDispatcher : IDisposable
{
    readonly BlockingCollection<Action> queue = new(64);
    readonly Thread thread;
    public int ThreadId { get; private set; }
    public bool IsWorldThread => Environment.CurrentManagedThreadId == ThreadId;
    public ProbeWorldDispatcher()
    {
        var started = new ManualResetEventSlim();
        thread = new Thread(() => { ThreadId = Environment.CurrentManagedThreadId; started.Set(); foreach (var a in queue.GetConsumingEnumerable()) a(); }) { IsBackground = true };
        thread.Start(); if (!started.Wait(TimeSpan.FromSeconds(3))) throw new Exception("dispatcher start"); started.Dispose();
    }
    public bool Post(Action action) { try { return queue.TryAdd(action); } catch (InvalidOperationException) { return false; } }
    public Task<T> Invoke<T>(Func<T> f)
    {
        if (IsWorldThread) return Task.FromResult(f());
        var t = new TaskCompletionSource<T>(TaskCreationOptions.RunContinuationsAsynchronously);
        if (!Post(() => { try { t.SetResult(f()); } catch (Exception e) { t.SetException(e); } })) t.SetException(new Exception("dispatcher queue closed/full"));
        return t.Task.WaitAsync(TimeSpan.FromSeconds(3));
    }
    public void Dispose() { queue.CompleteAdding(); if (!thread.Join(TimeSpan.FromSeconds(3))) throw new Exception("dispatcher did not terminate"); queue.Dispose(); }
}

// This is an explicit unsupported-state seam, not a database/buff-catalog load.
public class NoFightBuffs : DispatchProxy
{
    public uint Tag { get; set; }
    protected override object? Invoke(MethodInfo? method, object?[]? args) => method!.Name == "CheckBuffTag" ? (uint)args![0]! == Tag : throw new NotSupportedException("state tag seam only");
}

static class Probe
{
    static int checks, effects;
    static void Check(bool v, string why) { if (!v) throw new Exception(why); checks++; }
    static async Task<T> Wait<T>(Task<T> t) => await t.WaitAsync(TimeSpan.FromSeconds(5));
    static void Field(Type type, object target, string name, object value) => type.GetField(name, BindingFlags.Instance | BindingFlags.NonPublic)!.SetValue(target, value);
    static void InitTags()
    {
        var type = typeof(SkillManager);
        var constructor = type.GetConstructors().OrderBy(c => c.GetParameters().Length).First();
        var manager = constructor.Invoke(constructor.GetParameters().Select(_ => (object?)null).ToArray());
        var field = type.BaseType!.GetField("s_instance", BindingFlags.Static | BindingFlags.NonPublic) ?? type.BaseType.GetField("_instance", BindingFlags.Static | BindingFlags.NonPublic);
        field!.SetValue(null, manager);
        foreach (var f in type.GetFields(BindingFlags.Instance | BindingFlags.NonPublic | BindingFlags.Public))
            if (f.FieldType == typeof(Dictionary<uint, List<uint>>) && f.GetValue(manager) == null) f.SetValue(manager, new Dictionary<uint, List<uint>>());
    }
    static void Scope(Unit unit, uint parent = 7, uint transform = 7, uint zone = 129)
    {
        // Explicit synthetic runtime scope. Avoid WorldManager/DB/bootstrap setters.
        var world = (WorldInstance)RuntimeHelpers.GetUninitializedObject(typeof(WorldInstance));
        typeof(WorldInstance).GetProperty("Id")!.SetValue(world, parent);
        Field(typeof(GameObject), unit, "_parentWorld", world);
        Field(unit.Transform.GetType(), unit.Transform, "_instanceId", transform);
        Field(unit.Transform.GetType(), unit.Transform, "_zoneId", zone);
    }
    static Bonus AddBonus(Unit u, uint attribute, long amount)
    {
        var bonus = new Bonus { Template = new BonusTemplate { Attribute = (UnitAttribute)attribute, ModifierType = 0 }, Value = amount };
        u.AddBonus(attribute, bonus); return bonus;
    }
    static Npc Owner(uint id = 0x112233)
    {
        var n = new Npc { ObjId = id, TemplateId = 0xf0e1d2c3, Template = new NpcTemplate { Id = 0xf0e1d2c3, Scale = 1.25f, Level = 55 }, Name = "NPC puente", Level = 55, Hp = 12345, Mp = 6789,
            IsZoneMirror = true, ModelId = 0x88776655, ModelParams = new UnitCustomModelParams() };
        n.Buffs = new Buffs(n); Scope(n); return n;
    }
    static Character Source(uint id = 1698)
    {
        var c = new Character(new UnitCustomModelParams()) { ObjId = id, Id = 0x87654321, Name = "Jugador productor", Level = 55, Hp = 1000, Mp = 500 };
        c.Skills = new CharacterSkills(c); c.Abilities = new CharacterAbilities(c);
        c.VisualOptions = new CharacterVisualOptions(); c.Appellations = new CharacterAppellations(c);
        c.Buffs = new Buffs(c); Scope(c); return c;
    }
    static byte[] PlayerBody(Character source)
    {
        var stream = new PacketStream();
        new SCUnitStatePacket(source).WriteWzBody(stream, new System.Numerics.Vector3(-123.25f, 456.5f, 78.125f), null);
        return stream.GetBytes();
    }
    static byte[] NpcBody(Npc npc)
    {
        var world = typeof(WorldIntegration);
        var metadataType = world.GetNestedType("WzNpcSpawnMetadata", BindingFlags.NonPublic)!;
        var metadata = metadataType.GetConstructors(BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic)
            .Single(c => c.GetParameters().Length == 10).Invoke([100200u, (byte)0, (byte)0, (ushort)0, NpcSpawnReasonType.Default, null, 0f, 0u, 0u, (byte)0]);
        var method = world.GetMethods(BindingFlags.NonPublic | BindingFlags.Static).Single(m => m.Name == "BuildWzNpcStateBody" && m.GetParameters().Length == 10 && m.GetParameters()[1].ParameterType == metadataType);
        return (byte[])method.Invoke(null, [npc, metadata, null, 0f, false, false, new System.Numerics.Vector3(-123.25f, 456.5f, 78.125f), null, null, true])!;
    }
    static void Effect(Npc owner, Unit source, int amount, bool nullCast = false)
    {
        effects++;
        new AggroEffect { UseFixedAggro = true, FixedMin = amount, FixedMax = amount }.Apply(source, new SkillCasterUnit(source.ObjId), owner,
            new SkillCastUnitTarget(owner.ObjId), nullCast ? null! : new CastSkill(1, 1), null!, null!, DateTime.UtcNow);
    }
    static object MethodEvidence(MethodInfo method)
    {
        var il = method.GetMethodBody()!.GetILAsByteArray()!;
        return new { method = method.DeclaringType!.FullName + "." + method.Name, method.MetadataToken,
            MVID = method.Module.ModuleVersionId, IL_SHA256 = Convert.ToHexString(SHA256.HashData(il)).ToLowerInvariant(), IL_hex = Convert.ToHexString(il).ToLowerInvariant() };
    }

    public static async Task Main(string[] args)
    {
        var output = args[1]; Directory.CreateDirectory(output); InitTags();
        File.WriteAllText(Path.Combine(output, "executed-methods.json"), JsonSerializer.Serialize(new[] {
            MethodEvidence(typeof(AggroEffect).GetMethod(nameof(AggroEffect.Apply))!),
            MethodEvidence(typeof(WorldIntegration).GetMethod(nameof(WorldIntegration.TryPublishWorldDirectLabSample))!),
            MethodEvidence(typeof(WorldIntegration).GetMethod("TryPublishWorldDirectLabCore", BindingFlags.NonPublic | BindingFlags.Static)!),
            MethodEvidence(typeof(GoWorldDirectWorldProducer).GetMethod("Submit", BindingFlags.NonPublic | BindingFlags.Instance)!),
            MethodEvidence(typeof(SCUnitStatePacket).GetMethod(nameof(SCUnitStatePacket.WriteWzBody))!),
            MethodEvidence(typeof(GoWorldDirectWorldProducer).GetMethod("Stats", BindingFlags.NonPublic | BindingFlags.Static)!) }, new JsonSerializerOptions { WriteIndented = true }));
        using var dispatcher = new ProbeWorldDispatcher();
        var endpoint = new GoActorEndpoint(129, 7);
        var directory = new GoPrivateActorDirectory([endpoint], 7000, GoActorProfile.WorldDirectV2);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38065, directory, new() { ActorCapacity = 8, HelloTimeout = TimeSpan.FromSeconds(3), ReceiptTimeout = TimeSpan.FromSeconds(3) });
        network.Start();
        var config = "/tmp/world-producer-actors.json";
        File.WriteAllText(config, JsonSerializer.Serialize(new { profile = "go-private-world-direct-lab-v2", world_endpoint = "127.0.0.1:38065", handshake_timeout_ms = 2000, write_timeout_ms = 2000, read_timeout_ms = 15000,
            world_direct_limits = new { max_owners = 4, max_rows_per_owner = 8, max_relations = 16 }, catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new[] { new { zone_id = 129, instance_id = 7, capacity = 8, expected_npc_spawns = new[] { new { spawner_id = 100200u, spawner_type = 9075u, template_id = 0xf0e1d2c3u, scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f } } } } }));
        using var process = new Process { StartInfo = new(args[0]) { UseShellExecute = false, RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-actor-config"); process.StartInfo.ArgumentList.Add(config); process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add("8");
        Check(process.Start(), "actual production Go V2 starts");
        var stdout = process.StandardOutput.ReadToEndAsync(); var stderr = process.StandardError.ReadToEndAsync();
        GoWorldDirectWorldProducer? producer = null;
        GoWorldDirectWorldProducer? closingProbe = null;
        Task? closingWork = null;
        using var closeEntered = new ManualResetEventSlim();
        using var releaseClose = new ManualResetEventSlim();
        var oldZone = WorldIntegration.ZoneAuthority; var oldRelay = WorldIntegration.RelayNpcAggroToZone;
        int legacy = 0, captures = 0;
        WorldIntegration.ZoneAuthority = true; WorldIntegration.RelayNpcAggroToZone = _ => legacy++;
        try
        {
            var owner = await dispatcher.Invoke(() => Owner());
            var source = await dispatcher.Invoke(() => Source());
            var sourceBonus = await dispatcher.Invoke(() => AddBonus(source, 90, 50));
            var incomingBonus = await dispatcher.Invoke(() => AddBonus(owner, 62, 25));
            var npc = await dispatcher.Invoke(() => NpcBody(owner));
            var player = await dispatcher.Invoke(() => PlayerBody(source));
            File.WriteAllText(Path.Combine(output, "source-snapshots.json"), JsonSerializer.Serialize(new {
                original_source_Unit_used_for_Player_writer_and_getters = true,
                original_owner_Unit_used_for_NPC_writer_and_getters = true,
                explicit_LAB_placement = new[] { -123.25f, 456.5f, 78.125f },
                Player_body_hex = Convert.ToHexString(player).ToLowerInvariant(), Player_SHA256 = Convert.ToHexString(SHA256.HashData(player)).ToLowerInvariant(),
                NPC_body_hex = Convert.ToHexString(npc).ToLowerInvariant(), NPC_SHA256 = Convert.ToHexString(SHA256.HashData(npc)).ToLowerInvariant(),
                Player = new { source.ObjId, source.Id, source.Name, source.Hp, source.Mp }, NPC = new { owner.ObjId, owner.Hp, owner.Mp }
            }, new JsonSerializerOptions { WriteIndented = true }));
            Check(source.ObjId == 1698 && owner.Transform.WorldId != owner.ParentWorld.Id, "template WorldId differs from runtime scope");
            // No registration: original ZoneAuthority branch still calls legacy once.
            await dispatcher.Invoke(() => { Effect(owner, source, 1); return true; });
            Check(legacy == 1 && !WorldIntegration.TryPublishWorldDirectLab(owner, source, 1), "default route unchanged without registration");
            var ticket = await Wait(directory.WaitForAssignmentAsync(endpoint));
            var ownerLife = GoWorldDirectLifeHandle.From((await Wait(directory.BeginAsync(ticket, GoActorKind.Npc, owner.ObjId, npc, GoActorStatContext.FromWorldGetters(100, 125)))).Live!.Value);
            var sourceLife = GoWorldDirectLifeHandle.From((await Wait(directory.BeginAsync(ticket, GoActorKind.Player, source.ObjId, player, GoActorStatContext.FromWorldGetters(150, 100)))).Live!.Value);
            producer = new(directory, [new(7, 7, 129)], action => { Interlocked.Increment(ref captures); return dispatcher.Post(action); }, () => dispatcher.IsWorldThread, _ => network.Stop(), maxRegistrations: 2, timeout: TimeSpan.FromSeconds(4));
            await dispatcher.Invoke(() => { producer.Register(owner, ownerLife); producer.Register(source, sourceLife); producer.Install(); return true; });
            try { using var duplicate = WorldIntegration.RegisterWorldDirectLabProducer(_ => WorldDirectLabOutcome.NotHandled); throw new Exception("second callback registration admitted"); } catch (InvalidOperationException) { checks++; }
            try { producer.UninstallAfterQuiescence(); throw new Exception("active directory lost scope fence"); } catch (InvalidOperationException) { checks++; }
            await dispatcher.Invoke(() =>
            {
                try { producer.Register(Source(), sourceLife); throw new Exception("second Unit reference aliased life"); } catch (GoActorProtocolException) { checks++; }
                return true;
            });
            var beforeHP = owner.Hp; var beforeMP = owner.Mp;
            var completions = new List<GoWorldDirectWorldCompletion>();
            async Task Applied(int amount, int direct, ulong revision, bool nullCast = false)
            {
                await dispatcher.Invoke(() => { Effect(owner, source, amount, nullCast); return true; });
                await producer.DrainAsync(); Check(producer.TryDequeueCompletion(out var completion), "original effect has terminal completion");
                Check(completion.Applied && completion.Amount == amount && completion.Result!.Value.After.Direct == direct && completion.Result.Value.NewRevision == revision, "original effect applies Direct exactly once");
                Check(directory.TryGetDirect(ownerLife, sourceLife, out var view) && view.Components.Direct == direct && view.TableRevision == revision, "actual Go result published quiet view");
                completions.Add(completion);
            }
            await Applied(7, 12, 1);
            await dispatcher.Invoke(() => { incomingBonus.Value = 50; return true; });
            await Applied(5, 22, 2);
            await Applied(-5, 12, 3, nullCast: true);
            await dispatcher.Invoke(() => { incomingBonus.Value = 0; return true; });
            await dispatcher.Invoke(() => { Effect(owner, owner, -1); return true; });
            await producer.DrainAsync(); Check(producer.TryDequeueCompletion(out var self) && self.Applied && self.Result!.Value.After.Direct == -1 && self.Result.Value.NewRevision == 4,
                "actual NPC source self-row baseline100 and negative amount");
            completions.Add(self);
            Check(self.Result!.Value.Owner.Stats.AggroGetter == BitConverter.SingleToUInt32Bits(100f) && self.Result.Value.Source == self.Result.Value.Owner, "self captures one exact life and baseline getter");
            await dispatcher.Invoke(() => { sourceBonus.Value = -200; return true; });
            await Applied(5, 7, 5);
            Check(captures == 5, "one real dispatcher capture per admitted operation");
            Check(completions[0].Result!.Value.Owner.Stats.IncomingGetter == BitConverter.SingleToUInt32Bits(125f) && completions[1].Result!.Value.Owner.Stats.IncomingGetter == BitConverter.SingleToUInt32Bits(150f), "fresh actual getters changed between effects");
            Check(owner.Hp == beforeHP && owner.Mp == beforeMP && owner.AggroTable.IsEmpty && source.AggroTable.IsEmpty && legacy == 1, "no HP/MP credit mirror or second legacy mutation");
            closingProbe = new(directory, [new(7, 7, 129)], dispatcher.Post, () => dispatcher.IsWorldThread,
                _ => { closeEntered.Set(); if (!releaseClose.Wait(TimeSpan.FromSeconds(3))) throw new TimeoutException("close race seam not released"); });
            await dispatcher.Invoke(() => { closingProbe.Register(owner, ownerLife); return true; });

            var submitted = producer.Summary.Submitted;
            await dispatcher.Invoke(() => { var unregistered = Source(1698); Effect(owner, unregistered, 5); return true; });
            await dispatcher.Invoke(() => { var unknown = Owner(1003); Field(typeof(GameObject), unknown, "_parentWorld", null!); Effect(unknown, source, 5); return true; });
            await dispatcher.Invoke(() => { var saved = source.Hp; source.Hp = 0; Effect(owner, source, 5); source.Hp = saved; return true; });
            foreach (var tag in new[] { TagsEnum.NoFight, TagsEnum.Returning })
                await dispatcher.Invoke(() => { var saved = source.Buffs; var proxy = DispatchProxy.Create<IBuffs, NoFightBuffs>(); ((NoFightBuffs)(object)proxy).Tag = (uint)tag; source.Buffs = proxy; Effect(owner, source, 5); source.Buffs = saved; return true; });
            await dispatcher.Invoke(() => { Scope(source, 8, 8); Effect(owner, source, 5); Scope(source); return true; });
            await dispatcher.Invoke(() => { Scope(source, 8, 7); Effect(owner, source, 5); Scope(source); return true; });
            await dispatcher.Invoke(() => { owner.ZoneDespawnSignaled = true; Effect(owner, source, 5); owner.ZoneDespawnSignaled = false; return true; });
            await dispatcher.Invoke(() => { var oldId = source.ObjId; source.ObjId = 1700; Effect(owner, source, 5); source.ObjId = oldId; return true; });
            Effect(owner, source, 5); // wrong dispatcher thread: rejected before queuing
            await dispatcher.Invoke(() =>
            {
                Effect(owner, source, int.MaxValue); // FixedMin/Max round to excluded +2^31 before legacy cast.
                foreach (var sample in new[] { float.NaN, float.PositiveInfinity, float.NegativeInfinity, MathF.BitDecrement((float)int.MinValue) })
                    Check(WorldIntegration.TryPublishWorldDirectLabSample(owner, source, sample), "raw sample seam rejects without legacy fallback");
                return true;
            });
            await dispatcher.Invoke(() =>
            {
                Field(typeof(GoWorldDirectWorldProducer), producer, "_submitted", long.MaxValue); Effect(owner, source, 5);
                Check(producer.Summary.Submitted == long.MaxValue, "submission counter never wraps");
                Field(typeof(GoWorldDirectWorldProducer), producer, "_submitted", submitted); return true;
            });
            Check(producer.Summary.Submitted == submitted && producer.Summary.Rejected == 16 && legacy == 1 && captures == 5, "unsupported/unknown-scoped/sample failures rejected before fresh capture or fallback");
            await dispatcher.Invoke(() => { var outside = Owner(100); Scope(outside, 9, 9, 130); Effect(outside, source, 1); return true; });
            Check(legacy == 2, "outside configured scope preserves legacy route");
            await Wait(directory.RetireAsync(sourceLife));
            Check(producer.Unregister(source), "explicit retired binding unregisters");
            await dispatcher.Invoke(() => { Effect(owner, source, 5); return true; });
            Check(producer.Summary.Rejected == 17 && legacy == 2, "retired source cannot be inferred from ObjID");
            Check(!directory.TryGetDirect(ownerLife, sourceLife, out _), "retire purged quiet view");
            var replacementBody = await dispatcher.Invoke(() => PlayerBody(source));
            var replacement = GoWorldDirectLifeHandle.From((await Wait(directory.BeginAsync(ticket, GoActorKind.Player, source.ObjId, replacementBody, GoActorStatContext.FromWorldGetters(-100, 100)))).Live!.Value);
            await dispatcher.Invoke(() =>
            {
                try { producer.Register(source, replacement); throw new Exception("unbounded registration lifetime budget"); }
                catch (GoActorProtocolException) { Check(producer.Summary.LifetimeRegistrations == 2, "Unregister does not replenish retained reference/life budget"); }
                return true;
            });
            await Wait(directory.RetireAsync(replacement));
            await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(12)); Check(process.ExitCode == 0, "Go bounded duration clean exit");
            Check(producer.Unregister(owner), "obsolete owner unregisters after remote close");
            await dispatcher.Invoke(() => { Field(typeof(GameObject), owner, "_parentWorld", null!); Effect(owner, source, 5); Scope(owner); return true; });
            Check(producer.Summary.Rejected == 18 && legacy == 2 && producer.Summary.RetainedFences == 2, "Unregister retains bounded reference fence after lost scope");
            network.Stop();
            closingWork = Task.Run(closingProbe.Close); // lifecycle race only; never a World getter dispatcher
            Check(closeEntered.Wait(TimeSpan.FromSeconds(3)), "Close paused after logical fence and before revocation completion");
            try { closingProbe.UninstallAfterQuiescence(); throw new Exception("Uninstall disposed CTS during unfinished Close"); }
            catch (InvalidOperationException) { Check(!closingProbe.Summary.CloseFinished, "Close-in-progress keeps deprovisioning fenced"); }
            releaseClose.Set(); await closingWork.WaitAsync(TimeSpan.FromSeconds(3)); closingProbe.Dispose();
            Check(closingProbe.Summary.CloseFinished && closingProbe.Summary.RetainedFences == 0, "completed Close permits quiescent release of retained references");
            producer.Close(); await producer.DrainAsync();
            await dispatcher.Invoke(() => { Field(typeof(GameObject), owner, "_parentWorld", null!); Effect(owner, source, 5); Scope(owner); Effect(Owner(1001), Source(1002), 5); return true; });
            Check(producer.Summary.Rejected == 20 && legacy == 2, "Close fences lost-scope old owner and never registered scoped Units");
            producer.UninstallAfterQuiescence();
            Check(!WorldIntegration.TryPublishWorldDirectLab(owner, source, 1), "explicit quiescent deprovisioning restores null registration");
            File.WriteAllText(Path.Combine(output, "producer-completions.json"), JsonSerializer.Serialize(completions, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "report.json"), JsonSerializer.Serialize(new { succeeded = true, checks, original_AggroEffect_calls = effects, admitted = 5, rejected = 20, raw_sample_seam_rejections = 4, captures, legacy_callbacks = legacy,
                actual_Go_ELF_SHA256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(args[0]))).ToLowerInvariant(), actual_Game_SHA256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(typeof(AggroEffect).Assembly.Location))).ToLowerInvariant(),
                actual_World_SHA256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(typeof(GoWorldDirectWorldProducer).Assembly.Location))).ToLowerInvariant(),
                dispatcher_thread = dispatcher.ThreadId, main_thread = Environment.CurrentManagedThreadId, scope = "original AggroEffect full fresh Game/World -> opt-in producer -> actual Go V2 -> quiet view; injected dedicated lab dispatcher, no Program/gameplay authority" }, new JsonSerializerOptions { WriteIndented = true }));
            Console.WriteLine(JsonSerializer.Serialize(new { succeeded = true, checks, admitted = 5, rejected = 20, raw_sample_seam_rejections = 4, captures, effects }));
        }
        finally
        {
            releaseClose.Set(); network.Stop();
            if (closingWork != null) { try { await closingWork.WaitAsync(TimeSpan.FromSeconds(3)); } catch { /* original probe failure remains primary */ } }
            closingProbe?.Dispose(); if (producer != null) { producer.Close(); await producer.DrainAsync(); producer.Dispose(); }
            WorldIntegration.ZoneAuthority = oldZone; WorldIntegration.RelayNpcAggroToZone = oldRelay;
            if (!process.HasExited) { process.Kill(true); await process.WaitForExitAsync(); }
            File.WriteAllText(Path.Combine(output, "go-events.jsonl"), await stdout); File.WriteAllText(Path.Combine(output, "go-stderr.log"), await stderr);
        }
        await PendingCaptureFault(args[0], output, dispatcher, false);
        await PendingCaptureFault(args[0], output, dispatcher, true);
        Check(effects == 28, "original effect called once for each explicitly enumerated producer case");
        File.WriteAllText(Path.Combine(output, "overall-report.json"), JsonSerializer.Serialize(new { succeeded = true, checks, original_AggroEffect_calls = effects,
            processes = 3, primary_Direct_commits = 5, primary_early_rejections = 20, raw_sample_seam_rejections = 4, faulted_submissions = 2, fault_early_rejections = 3, legacy_callbacks = 2,
            original_full_Game_and_World = true, scheduler = "dedicated injected lab dispatcher, not production World game-loop bootstrap" }, new JsonSerializerOptions { WriteIndented = true }));
        Console.WriteLine(JsonSerializer.Serialize(new { succeeded = true, checks, effects, primary_Direct_commits = 5, negative_processes = 2 }));
    }

    static async Task PendingCaptureFault(string binary, string output, ProbeWorldDispatcher dispatcher, bool revokeThrows)
    {
        var endpoint = new GoActorEndpoint(129, 7);
        var directory = new GoPrivateActorDirectory([endpoint], 8000, GoActorProfile.WorldDirectV2);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38066, directory,
            new() { ActorCapacity = 8, HelloTimeout = TimeSpan.FromSeconds(3), ReceiptTimeout = TimeSpan.FromSeconds(3) });
        network.Start();
        var config = "/tmp/world-producer-fault.json";
        File.WriteAllText(config, File.ReadAllText("/tmp/world-producer-actors.json").Replace("38065", "38066"));
        using var process = new Process { StartInfo = new(binary) { UseShellExecute = false, RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-actor-config"); process.StartInfo.ArgumentList.Add(config);
        process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add("4");
        Check(process.Start(), "negative actual Go client starts");
        var stdout = process.StandardOutput.ReadToEndAsync(); var stderr = process.StandardError.ReadToEndAsync();
        GoWorldDirectWorldProducer? producer = null;
        Action? held = null;
        var captureEntered = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        try
        {
            var owner = await dispatcher.Invoke(() => Owner()); var source = await dispatcher.Invoke(() => Source());
            var npc = await dispatcher.Invoke(() => NpcBody(owner));
            var player = await dispatcher.Invoke(() => PlayerBody(source));
            var ticket = await Wait(directory.WaitForAssignmentAsync(endpoint));
            var ownerLife = GoWorldDirectLifeHandle.From((await Wait(directory.BeginAsync(ticket, GoActorKind.Npc, owner.ObjId, npc, GoActorStatContext.FromWorldGetters(100, 100)))).Live!.Value);
            var sourceLife = GoWorldDirectLifeHandle.From((await Wait(directory.BeginAsync(ticket, GoActorKind.Player, source.ObjId, player, GoActorStatContext.FromWorldGetters(100, 100)))).Live!.Value);
            producer = new(directory, [new(7, 7, 129)], a => { held = a; captureEntered.TrySetResult(true); return true; }, () => dispatcher.IsWorldThread,
                _ => { if (revokeThrows) throw new IOException("injected assignment revocation failure"); network.Stop(); },
                maxRegistrations: 2, maxInFlight: 1, maxCompletions: 1, timeout: TimeSpan.FromMilliseconds(500));
            await dispatcher.Invoke(() => { producer.Register(owner, ownerLife); producer.Register(source, sourceLife); producer.Install(); Effect(owner, source, 1); return true; });
            await Wait(captureEntered.Task);
            await dispatcher.Invoke(() => { Effect(owner, source, 2); return true; });
            Check(producer.Summary.Submitted == 1 && producer.Summary.Rejected == 1, "inflight capacity rejects before second submission");
            await producer.DrainAsync();
            Check(producer.TryDequeueCompletion(out var fault) && !fault.Applied && fault.Error.Length > 0 && producer.Summary.InFlight == 0,
                "undelivered dispatcher capture times out with observed terminal task");
            if (revokeThrows)
            {
                Check(producer.Summary.Closed && fault.Error.Contains("revocation failed") && !directory.Summary.Stopped, "bad revoker still leaves local producer fenced with explicit error");
                await dispatcher.Invoke(() => { Effect(owner, source, 3); return true; });
                Check(producer.Summary.Submitted == 1 && producer.Summary.Rejected == 2, "revoker failure cannot reopen submissions");
                try { producer.UninstallAfterQuiescence(); throw new Exception("failed revoker removed scope fence"); } catch (InvalidOperationException) { checks++; }
                network.Stop(); // Explicit external owner cleanup, not a claim the failing callback worked.
            }
            else Check(directory.Summary.Stopped, "uncertain operation revokes real frontend assignment");
            Check(!directory.TryGetDirect(ownerLife, sourceLife, out _), "faulted capture never mutated Direct");
            Check(held != null, "capture callback held by explicit negative dispatcher seam");
            producer.Close(); await dispatcher.Invoke(() => { held!(); return true; });
            Check(!directory.TryGetDirect(ownerLife, sourceLife, out _) && producer.Summary.InFlight == 0, "late callback cannot sample or resurrect closed operation");
            Check(owner.AggroTable.IsEmpty && source.AggroTable.IsEmpty, "negative original effects did not fall back to World AddUnitAggro");
            await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(6));
            Check(process.ExitCode == 1, "negative transport fail-close is not clean duration completion");
            File.WriteAllText(Path.Combine(output, revokeThrows ? "capture-revoker-fault.json" : "capture-fault.json"), JsonSerializer.Serialize(new { succeeded = true, checks, fault, GoExit = process.ExitCode,
                original_AggroEffect_executed = true, real_network_revoked_by_callback = !revokeThrows, explicit_external_Stop_after_bad_revoker = revokeThrows, no_Direct_mutation = true,
                callback_scope = "explicit undelivered scheduler seam, not actual production scheduler failure capture" }, new JsonSerializerOptions { WriteIndented = true }));
        }
        finally
        {
            network.Stop(); if (producer != null) { producer.Close(); await producer.DrainAsync(); producer.Dispose(); }
            if (!process.HasExited) { process.Kill(true); await process.WaitForExitAsync(); }
            File.WriteAllText(Path.Combine(output, revokeThrows ? "go-events-revoker-fault.jsonl" : "go-events-fault.jsonl"), await stdout);
            File.WriteAllText(Path.Combine(output, revokeThrows ? "go-stderr-revoker-fault.log" : "go-stderr-fault.log"), await stderr);
        }
    }
}
