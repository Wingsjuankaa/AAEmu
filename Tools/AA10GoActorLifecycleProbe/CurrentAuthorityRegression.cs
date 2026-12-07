using System.Diagnostics;
using System.Reflection;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Effects;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static class CurrentAuthorityRegression
{
    static int checks;
    static void Check(bool value, string why) { if (!value) throw new Exception(why); checks++; }
    static async Task<T> Wait<T>(Task<T> task) => await task.WaitAsync(TimeSpan.FromSeconds(5));
    static GoWorldDirectLifeHandle Life(GoPrivateActorCompletion value) => GoWorldDirectLifeHandle.From(value.Live!.Value);
    static GoActorStatContext Stats(Unit unit) => GoActorStatContext.FromWorldGetters(unit.AggroMul, unit.IncomingAggroMul);
    static object Method(MethodInfo method) => new { name = method.DeclaringType!.FullName + "." + method.Name, method.MetadataToken,
        MVID = method.Module.ModuleVersionId, IL_SHA256 = Convert.ToHexString(SHA256.HashData(method.GetMethodBody()!.GetILAsByteArray()!)).ToLowerInvariant() };
    public static async Task Run(string binary, string output)
    {
        Directory.CreateDirectory(output);
        var records = new List<object>(); var events = new List<string>(); var gameOutbox = new List<object>();
        var world = OriginalGameFixtures.Initialize();
        var packets = new OriginalGameFixtures.PacketCapture();
        var npc = OriginalGameFixtures.Npc(world); var player = OriginalGameFixtures.Player(world, packets);
        var killer = OriginalGameFixtures.Npc(world, 0x223344);
        var bodyNpc = OriginalGameFixtures.NpcBody(npc); var bodyPlayer = OriginalGameFixtures.PlayerBody(player);
        Check(npc.GetType() == typeof(Npc) && killer.GetType() == typeof(Npc), "ordinary original Npc; no death/packet/stat overrides");
        var endpoint = new GoActorEndpoint(129, 7);
        var directory = new GoPrivateActorDirectory([endpoint], 16000, GoActorProfile.WorldThreatFactsV3);
        using var network = new GoPrivateActorNetwork(System.Net.IPAddress.Loopback, 38070, directory, new() { ActorCapacity = 8, HelloTimeout = TimeSpan.FromSeconds(3), ReceiptTimeout = TimeSpan.FromSeconds(3) });
        network.Start(); await using var proxy = new MirrorTcpProxy(38071, 38070); proxy.Start();
        var config = Path.Combine(output, "actors-v3.json");
        File.WriteAllText(config, JsonSerializer.Serialize(new { profile = "go-private-world-threat-facts-lab-v3", world_endpoint = "127.0.0.1:38071", handshake_timeout_ms = 2000, write_timeout_ms = 2000, read_timeout_ms = 20000,
            world_threat_facts_limits = new { max_owners = 4, max_rows_per_owner = 8, max_relations = 16 }, catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new[] { new { zone_id = 129, instance_id = 7, capacity = 8, expected_npc_spawns = new[] { new { spawner_id = 100200u, spawner_type = 9075u, template_id = 0xf0e1d2c3u, scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f } } } } }));
        using var process = new Process { StartInfo = new(binary) { UseShellExecute = false, RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-actor-config"); process.StartInfo.ArgumentList.Add(config); process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add("15");
        if (!process.Start()) throw new Exception("Go H3 worker did not start");
        var stdout = process.StandardOutput.ReadToEndAsync(); var stderr = process.StandardError.ReadToEndAsync();
        GoWorldThreatFactsWorldBridge? bridge = null; GameAggroFactsSource? source = null;
        try
        {
            var assignment = await Wait(directory.WaitForAssignmentAsync(endpoint));
            var ownerLife = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, npc.ObjId, bodyNpc, Stats(npc))));
            var playerLife = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Player, player.ObjId, bodyPlayer, Stats(player))));
            bridge = new(directory, assignment, new(7, 7, 129), maxBindings: 8, maxSources: 4);
            bridge.RegisterActor(npc, ownerLife); bridge.RegisterActor(player, playerLife);
            source = npc.AttachGameAggroFacts(new(16, 8)); bridge.RegisterSource(npc, source);
            var lifeMap = new Dictionary<Unit, GoWorldDirectLifeHandle>(ReferenceEqualityComparer.Instance) { [npc] = ownerLife, [player] = playerLife };
            var activePlayer = player;
            int aggroEvents = 0, contribution = 0, death = 0, kills = 0, worldKills = 0;
            void ObservePlayer(AAEmu.Game.Models.Game.Char.Character character)
            {
                character.Events.OnAggro += (_, _) => { aggroEvents++; events.Add("OnAggro"); };
                character.Events.OnMonsterContrHunt += (_, _) => { contribution++; events.Add("OnMonsterContrHunt"); };
            }
            ObservePlayer(player);
            npc.Events.OnDeath += (_, _) => { death++; events.Add("OnDeath"); };
            world.Events.OnUnitKilled += (_, _) => { worldKills++; events.Add("World.OnUnitKilled"); };
            int? directAtOnKill = null; float? rankAtOnKill = null;
            killer.Events.OnKill += (_, _) =>
            {
                kills++; events.Add("OnKill");
                directAtOnKill = npc.AggroTable[activePlayer.ObjId].DirectAggro;
                rankAtOnKill = npc.GetAggroRatingInPercent(activePlayer.ObjId);
            };
            async Task Pump(string label)
            {
                CaptureOutbox(label);
                var result = await Wait(bridge.PumpAsync());
                Check(!result.Closed && result.AcknowledgedOwners == 1 && !result.Busy, "facts pump " + label + ": " + result.Error);
                Check(directory.TryGetWorldThreatSync(ownerLife, out var sync) && sync.State == GoWorldThreatSyncState.Confirmed, "facts exact ACK metadata " + label);
                records.Add(new { label, sync, game = npc.AggroTable.Values.Select(a => new { source = a.Owner.ObjId, components = a.GetComponents() }).ToArray(), facts = source.Summary });
            }
            void CaptureOutbox(string label)
            {
                var gate = typeof(GameAggroFactsSource).GetProperty("Gate", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(source)!;
                lock (gate)
                {
                    var queue = (Queue<GameAggroFactsSnapshot>)typeof(GameAggroFactsSource).GetField("_outbox", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(source)!;
                    foreach (var snapshot in queue)
                        gameOutbox.Add(new { label, snapshot.OwnerObjId, ownerLife, snapshot.StreamId, snapshot.WorldRevision, snapshot.Baseline, snapshot.OwnerDead,
                            rows = snapshot.Rows.Select(r => new { r.SourceObjId, life = lifeMap.GetValueOrDefault(r.Source), r.Damage, r.Heal, r.Direct }).ToArray() });
                }
            }
            await Pump("baseline");
            OriginalGameFixtures.Bonus(player, 90, 50); OriginalGameFixtures.Bonus(npc, 62, 25);
            Check(player.AggroMul == 150 && npc.IncomingAggroMul == 125, "actual original signed World getters");
            var initialHealed = player.Events.OnHealed.GetInvocationList().Length;
            var initialDied = player.Events.OnDeath.GetInvocationList().Length;
            proxy.DuplicateNextSnapshot();
            OriginalGameFixtures.Direct(npc, player, 7);
            Check(npc.AggroTable[player.ObjId].DirectAggro == 12 && aggroEvents == 1 && OriginalGameFixtures.FirstHitPackets(packets) == 1, "original effect completed before snapshot: double trunc/quest/first hit");
            Check(player.Events.OnHealed.GetInvocationList().Length == initialHealed + 1 && player.Events.OnDeath.GetInvocationList().Length == initialDied + 1 && ReferenceEquals(player.IsInAggroListOf[npc.ObjId], npc), "relationship handlers/reverse once");
            await Pump("direct12-replayed");
            await Wait(directory.UpdateAsync(playerLife, () => Task.FromResult(Stats(player))));
            await Wait(directory.UpdateAsync(ownerLife, () => Task.FromResult(Stats(npc))));
            Check(directory.TryGetWorldThreatSync(ownerLife, out var updatedSync) && updatedSync.State == GoWorldThreatSyncState.Confirmed &&
                npc.AggroTable[player.ObjId].DirectAggro == 12, "H3 actor UPDATE preserves absolute facts; factors never apply twice");
            var priorRevision = source.Summary.WorldRevision;
            player.Events.OnHealed(player, new OnHealedArgs { Healer = player, HealAmount = 100, IgnoreHealAggro = true });
            Check(source.Summary.WorldRevision == priorRevision && npc.AggroTable[player.ObjId].HealAggro == 0, "IgnoreHealAggro handler suppresses once");
            player.Events.OnHealed(player, new OnHealedArgs { Healer = player, HealAmount = 10 });
            Check(npc.AggroTable[player.ObjId].HealAggro == 10, "original double trunc then Heal .6 once"); await Pump("heal10");
            npc.AddUnitAggro(AggroKind.Damage, player, 2);
            Check(npc.AggroTable[player.ObjId].DamageAggro == 3 && ReferenceEquals(npc.CharacterTagging.Tagger, player), "original damage tagging and component"); await Pump("damage3");
            var copy = OriginalGameFixtures.Npc(world, 0x334455);
            copy.AggroTable.TryAdd(player.ObjId, new Aggro(player, new AggroComponents(9, 4, 6))); // Explicit World-state fixture to exercise Copy.
            var firstHits = OriginalGameFixtures.FirstHitPackets(packets); var questBefore = aggroEvents;
            npc.CopyAggroFrom(copy);
            Check(npc.AggroTable[player.ObjId].GetComponents() == new AggroComponents(9, 4, 6) && OriginalGameFixtures.FirstHitPackets(packets) == firstHits && aggroEvents == questBefore, "Copy absolute components without factors/firsthit/quest"); await Pump("copy");
            npc.ApplyAggroReset(0, 1, 0, -2);
            Check(npc.AggroTable[player.ObjId].GetComponents() == new AggroComponents(9, -2, 6), "reset selectors preserve signed other components"); await Pump("reset");
            foreach (var tag in new[] { TagsEnum.NoFight, TagsEnum.Returning })
            {
                using (OriginalGameFixtures.StateTag(player, (uint)tag)) npc.AddUnitAggro(AggroKind.Etc, player, 9);
                Check(npc.AggroTable.IsEmpty && !player.IsInAggroListOf.ContainsKey(npc.ObjId), "actual Buffs tag clear " + tag); await Pump("tag-clear-" + tag);
                if (tag == TagsEnum.NoFight) { OriginalGameFixtures.Direct(npc, player, 2); await Pump("between-tags"); }
            }
            OriginalGameFixtures.Direct(npc, player, 3); await Pump("new-relation");
            EventHandler<OnAggroArgs> fail = (_, _) => throw new InvalidOperationException("original quest delegate failure"); player.Events.OnAggro += fail;
            var directBeforeFailure = npc.AggroTable[player.ObjId].DirectAggro;
            try { OriginalGameFixtures.Direct(npc, player, 3); throw new Exception("missing original callback error"); }
            catch (InvalidOperationException e) when (e.Message == "original quest delegate failure") { checks++; }
            finally { player.Events.OnAggro -= fail; }
            Check(npc.AggroTable[player.ObjId].DirectAggro == directBeforeFailure + 5, "callback failure keeps original committed state"); await Pump("callback-failure-no-retry");
            var staleDeath = player.Events.OnDeath;
            npc.ClearAllAggro(); await Pump("clear-before-reuse");
            await Wait(bridge.RetireActorAsync(player, playerLife, GoActorBridgeRetireMode.ReplicaOnly));
            var replacementPackets = new OriginalGameFixtures.PacketCapture(); var replacement = OriginalGameFixtures.Player(world, replacementPackets, player.ObjId);
            var replacementBody = OriginalGameFixtures.PlayerBody(replacement);
            var replacementLife = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Player, replacement.ObjId, replacementBody, Stats(replacement))));
            lifeMap.Add(replacement, replacementLife);
            bridge.RegisterActor(replacement, replacementLife); ObservePlayer(replacement); activePlayer = replacement;
            OriginalGameFixtures.Bonus(replacement, 90, 50); OriginalGameFixtures.Direct(npc, replacement, 7);
            staleDeath(player, new OnDeathArgs { Victim = player, Killer = killer });
            Check(replacementLife.Token != playerLife.Token && ReferenceEquals(npc.AggroTable[replacement.ObjId].Owner, replacement) && npc.AggroTable[replacement.ObjId].DirectAggro == 12, "saved old callback cannot remove same-ID replacement"); await Pump("player-life-reuse");
            npc.ClearAllAggro(); await Pump("prepare-death");
            var held = proxy.ArmHold(); OriginalGameFixtures.Direct(npc, replacement, 7);
            var preDeathRows = npc.AggroTable[replacement.ObjId].GetComponents(); CaptureOutbox("predeath-live"); var pending = bridge.PumpAsync();
            await Wait(held.ContinueWith(_ => true, TaskScheduler.Default));
            Check(!pending.IsCompleted, "real Go ACK held before frontend and bridge confirmation");
            var eventsBeforeDeath = events.Count;
            npc.ReduceCurrentHp(killer, 2000);
            Check(npc.Hp == 0 && death == 1 && kills == 1 && worldKills == 1 && contribution == 1, "original Npc full death/contribution completed without ACK");
            Check(directAtOnKill == 12 && rankAtOnKill == 0 && npc.AggroTable.IsEmpty && !replacement.IsInAggroListOf.ContainsKey(npc.ObjId), "credit reads preclear table/rank0 then reverse cleanup");
            Check(source.Summary.OwnerDead && source.Summary.Pending > 0 && !pending.IsCompleted, "terminal facts await replication while World is already dead");
            CaptureOutbox("dead-before-held-ACK-forwarded");
            records.Add(new { label = "dead-before-held-ACK-forwarded", WorldHp = npc.Hp, WorldRows = npc.AggroTable.Count, contribution, death, kills, worldKills, facts = source.Summary, bridgePending = !pending.IsCompleted });
            var deathOrder = events.Skip(eventsBeforeDeath).ToArray();
            Check(Array.IndexOf(deathOrder, "OnMonsterContrHunt") < Array.IndexOf(deathOrder, "OnDeath") && Array.IndexOf(deathOrder, "OnDeath") < Array.IndexOf(deathOrder, "World.OnUnitKilled") && Array.IndexOf(deathOrder, "World.OnUnitKilled") < Array.IndexOf(deathOrder, "OnKill"), "original contribution/death/kill order");
            proxy.Release(); var oldAck = await Wait(pending); Check(!oldAck.Closed && oldAck.AcknowledgedOwners == 1, "predeath facts ACK resolves only replica");
            await Pump("terminal");
            npc.ReduceCurrentHp(killer, 2000); Check(death == 1 && kills == 1 && contribution == 1, "duplicate lethal HP call does not replay original death");
            Check(directory.TryGetWorldThreatSync(ownerLife, out var terminal) && terminal.OwnerDead, "terminal operational metadata");
            records.Add(new { label = "lethal-before-ACK", preDeathRows, deathOrder, directAtOnKill, rankAtOnKill, WorldHp = npc.Hp, WorldRows = npc.AggroTable.Count,
                lootGenerated = npc.LootingContainer.GetType().GetProperty("AlreadyGenerated", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(npc.LootingContainer),
                lootKillerSame = ReferenceEquals(npc.LootingContainer.GetType().GetProperty("Killer", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(npc.LootingContainer), killer) });
            await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(25)); Check(process.ExitCode == 0, "production Go own duration exits cleanly");
            var goOutput = await stdout; var goError = await stderr;
            File.WriteAllText(Path.Combine(output, "go-original.jsonl"), goOutput); File.WriteAllText(Path.Combine(output, "go-original.stderr.log"), goError);
            Check(goOutput.Split('\n').Any(l => l.Contains("world_threat_facts")), "Go real facts events present");
            File.WriteAllText(Path.Combine(output, "proxy-frames.json"), JsonSerializer.Serialize(proxy.Frames, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "proxy-snapshots.json"), JsonSerializer.Serialize(proxy.Snapshots, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "csharp-decoded-transport-acks.json"), JsonSerializer.Serialize(proxy.Acks, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "game-outbox-observed.json"), JsonSerializer.Serialize(gameOutbox, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "original-game-methods.json"), JsonSerializer.Serialize(new[] {
                Method(typeof(Unit).GetMethod(nameof(Unit.AddUnitAggro))!), Method(typeof(AggroEffect).GetMethod(nameof(AggroEffect.Apply))!),
                Method(typeof(Unit).GetMethod(nameof(Unit.ReduceCurrentHp))!), Method(typeof(Unit).GetMethod(nameof(Unit.PostUpdateCurrentHp))!),
                Method(typeof(Npc).GetMethod(nameof(Npc.DoDie))!), Method(typeof(Unit).GetMethod(nameof(Unit.DoDie))!),
                Method(typeof(QuestManager).GetMethod(nameof(QuestManager.DoOnAggroEvents))!), Method(typeof(QuestManager).GetMethod(nameof(QuestManager.DoOnMonsterContrHuntEvents))!) }, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "original-mirror.json"), JsonSerializer.Serialize(new { passed = true, checks, aggroEvents, contribution, death, kills, worldKills, records, events,
                bodyNpcSHA256 = Convert.ToHexString(SHA256.HashData(bodyNpc)).ToLowerInvariant(), bodyPlayerSHA256 = Convert.ToHexString(SHA256.HashData(bodyPlayer)).ToLowerInvariant(),
                GameAssemblySHA256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(typeof(Unit).Assembly.Location))).ToLowerInvariant(),
                scope = "Original ordinary Unit/Npc/Game methods, synthetic catalog/formula/buff DATA, packet transport capture, real Commons frontend and production H3 Go worker through ACK-holding proxy; no DB/Main/Program, no quest payout/AI/readiness claim" }, new JsonSerializerOptions { WriteIndented = true }));
            Console.WriteLine(JsonSerializer.Serialize(new { passed = true, originalChecks = checks, aggroEvents, contribution, death, kills }));
        }
        finally
        {
            proxy.Release();
            if (!process.HasExited) { try { process.Kill(); await process.WaitForExitAsync(); } catch { } }
            File.WriteAllText(Path.Combine(output, "go-original.jsonl"), await stdout);
            File.WriteAllText(Path.Combine(output, "go-original.stderr.log"), await stderr);
            File.WriteAllText(Path.Combine(output, "game-outbox-observed.json"), JsonSerializer.Serialize(gameOutbox, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "partial-world-observations.json"), JsonSerializer.Serialize(records, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "proxy-snapshots.json"), JsonSerializer.Serialize(proxy.Snapshots, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "csharp-decoded-transport-acks.json"), JsonSerializer.Serialize(proxy.Acks, new JsonSerializerOptions { WriteIndented = true }));
            if (bridge != null) await bridge.DisposeAsync();
            network.Stop();
            if (bridge != null) bridge.DetachGameAuthorityAfterQuiescence();
            else if (source != null) { source.StopCapturing(); source.DetachAuthority(true); }
        }
    }
}
