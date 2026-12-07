using System.Diagnostics;
using System.Net;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.World.Core.Zone;

static partial class Probe
{
    static int checks;
    static readonly JsonSerializerOptions Json = new() { WriteIndented = true };
    static readonly List<object> observations = [];
    static void Check(bool condition, string why) { if (!condition) throw new Exception(why); checks++; }
    static void Save(string path, object value) => File.WriteAllText(path, JsonSerializer.Serialize(value, Json));
    static async Task Until(Func<bool> condition, string why)
    {
        var timer = Stopwatch.StartNew();
        while (!condition()) { if (timer.Elapsed > TimeSpan.FromSeconds(6)) throw new TimeoutException(why); await Task.Delay(5); }
        checks++;
    }
    static Dictionary<string, object?> Control(GoZoneBackendTicket ticket, string command)
    {
        var raw = JsonSerializer.SerializeToElement(ticket.Activation);
        var result = raw.EnumerateObject().ToDictionary(p => p.Name, p => (object?)p.Value.Clone());
        result["command"] = command; return result;
    }
    static Task Birth(RuntimeWorkerProcess worker, GoZoneBackendTicket ticket, int slot)
    { var c = Control(ticket, "request_birth"); c["slot"] = slot; return worker.Control(c); }
    static Task Move(RuntimeWorkerProcess worker, GoZoneBackendTicket ticket, JsonElement reference, byte[] body)
    { var c = Control(ticket, "request_move"); c["actor_ref"] = reference; c["move_body_hex"] = Convert.ToHexString(body).ToLowerInvariant(); return worker.Control(c); }
    static Task Remove(RuntimeWorkerProcess worker, GoZoneBackendTicket ticket, JsonElement reference, int delay)
    { var c = Control(ticket, "request_remove"); c["actor_ref"] = reference; c["remove_delay_ms"] = delay; return worker.Control(c); }
    static byte[] Movement(uint id, float x, float y, float z, bool stop)
    {
        var move = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = 100,
            Flags = stop ? AAEmu.Game.Models.StaticValues.MoveTypeFlags.Stopping : AAEmu.Game.Models.StaticValues.MoveTypeFlags.Moving,
            X = x, Y = y, Z = z, VelX = stop ? (short)0 : (short)1, DeltaMovement = [0, 0, 0], ActorFlags = 4 };
        var stream = new PacketStream(); stream.Write(1); stream.WriteBc(id); stream.Write((byte)1); move.Write(stream);
        Check(stream.Count == 40, "original UnitMoveType simple body is exactly40 bytes"); return stream.GetBytes();
    }
    static void CheckClientMovement(byte[] packet, byte[] requestMoveBody)
    {
        var reader = new PacketStream { StrictReads = true }; reader.Replace(requestMoveBody);
        Check(reader.ReadUInt32() == 1, "original request count1 before SC crosscheck");
        var id = reader.ReadBc(); Check(reader.ReadByte() == 1, "original Unit discriminator before SC crosscheck");
        var move = new UnitMoveType { Type = MoveTypeEnum.Unit }; move.Read(reader);
        Check(!reader.Overran && reader.LeftBytes == 0, "complete original move before SC crosscheck");
        var expected = new PacketStream(); expected.Write((ushort)1); expected.WriteBc(id); expected.Write((byte)1); move.Write(expected);
        Check(packet.AsSpan(8).SequenceEqual(expected.GetBytes()), "actual SC count/id/type/fields equal original writer output, including quantization");
    }
    static GoActorEndpoint Actor(uint runtime) => new(129, runtime);
    static GoZoneBackendMapping Mapping(uint runtime) => new(129, runtime == 7 ? 0u : runtime, runtime, runtime, 129, runtime);
    static void Config(string path, int seconds)
    {
        var spawn = new { spawner_id = 100200u, spawner_type = 9075u, template_id = RuntimeGameFixtures.TemplateId,
            scale = 1.25f, x = -64.125f, y = 456.5f, z = 78.125f };
        Save(path, new { profile = "go-zone-actions-lab-v1", normal_endpoint = "127.0.0.1:38211", actor_endpoint = "127.0.0.1:38213",
            handshake_timeout_ms = 5000, write_timeout_ms = 2000, read_timeout_ms = 60000, birth_timeout_ms = 5000, action_timeout_ms = 6000,
            max_held_bytes = 16384, world_threat_facts_limits = new { max_owners = 4, max_rows_per_owner = 8, max_relations = 16 },
            catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new uint[] { 7, 8 }.Select(i => new { owner_zone_id = 129, normal_instance_id = i == 7 ? 0u : i,
                actor_instance_id = i, runtime_world_id = i, transform_instance_id = i, spatial_zone_id = 129,
                world_spawn_route_instance_id = i, capacity = 2, expected_npc_spawns = new[] { spawn, spawn } }).ToArray() });
    }
    static async Task<GoZoneBackendOwner> Bind(uint normal, GoZoneBackendReservation reservation, RuntimeWorkerProcess worker,
        GoZoneBackendRegistry registry, GoPrivateActorDirectory directory, Server server, GoZoneBackendProtocolHandler handler)
    {
        await worker.WaitFor("runtime_transports_ready", normal);
        ZoneConnection? connection = null;
        await Until(() => {
            var values = server.GetSessions().Select(s => handler.TryGetConnection(s, out var c) ? c : null)
                .Where(c => c != null && c.ZoneId == 129 && c.InstanceId == normal && c.State == ZoneConnectionState.Joined).ToArray();
            if (values.Length != 1) return false;
            connection = values[0]; return ReferenceEquals(ZoneSession.Instance.GetJoinedByZoneInstance(129, normal), connection);
        }, "exact original Join finishes before H5 Bind");
        var assignment = await directory.WaitForAssignmentAsync(Actor(reservation.Mapping.RuntimeWorldId)).WaitAsync(TimeSpan.FromSeconds(5));
        var owner = registry.Bind(reservation, connection!, directory, assignment);
        await worker.Control(owner.Ticket.Activation); await worker.WaitFor("owner_activated", normal);
        await worker.WaitWhere(e => e.GetProperty("kind").GetString() == "bootstrap" && e.GetProperty("normal_instance_id").GetUInt32() == normal &&
            e.GetProperty("summary").GetProperty("Bootstrap").GetProperty("complete").GetBoolean(), "complete original bootstrap before actions");
        return owner;
    }
    static async Task<(Npc Unit, GoWorldDirectLifeHandle Life, JsonElement Ref)> Spawn(GoZoneBackendOwner owner, WorldInstance world,
        RuntimeWorkerProcess worker, FixtureWorldDispatcher dispatch, int slot, int occurrence)
    {
        await Birth(worker, owner.Ticket, slot);
        var birth = await worker.WaitFor("birth_committed", owner.Ticket.Key.JoinInstanceId, occurrence);
        var reference = birth.GetProperty("actor").GetProperty("Actor").GetProperty("Ref").Clone();
        var id = reference.GetProperty("ID").GetUInt32();
        await Until(() => owner.TryGetNpc(id, out _, out _), "matching H5 receipt publishes actual original NPC");
        return await dispatch.Read(() => {
            Check(owner.TryGetNpc(id, out var npc, out var life) && ReferenceEquals(world.GetUnit(id), npc), "factory/owner/World exact same Unit");
            Check(npc.ParentWorld.Id == owner.Ticket.Mapping.RuntimeWorldId && npc.Transform.InstanceId == npc.ParentWorld.Id,
                "normalJoin0 is not used as runtimeWorld or Transform iid");
            return (npc, life, reference);
        });
    }
    static Task<JsonElement> Ack(RuntimeWorkerProcess worker, uint normal, ulong sequence, int occurrence = 1) => worker.WaitWhere(e =>
        e.TryGetProperty("action_ack", out var a) && e.GetProperty("normal_instance_id").GetUInt32() == normal && a.GetProperty("Sequence").GetUInt64() == sequence,
        "actual Go action ACK sequence" + sequence);
    static GoZoneActionAck LastAck(ActionsTcpProxy actor, uint instance, ulong sequence)
    {
        var matches = actor.Frames.Where(f => f.Direction == "world_to_go" && f.ObservedInstanceId == instance && f.Opcode == GoZoneActionProtocolWire.AckOpcode)
            .Select(f => GoZoneActionProtocolWire.DecodeAck(Convert.FromHexString(f.Hex).AsSpan(4))).Where(a => a.Sequence == sequence).ToArray();
        if (matches.Length == 0) throw new Exception("missing actual C# wire ACK"); return matches[^1];
    }
    static object UnitState(Npc npc) => new { npc.ObjId, npc.Hp, npc.Mp, runtime = npc.ParentWorld.Id, transform = npc.Transform.InstanceId,
        world = new { npc.Transform.World.Position.X, npc.Transform.World.Position.Y, npc.Transform.World.Position.Z },
        region = npc.Region == null ? null : new { npc.Region.Id, npc.Region.ZoneKey }, npc.GameActorLifeEnded };

    static async Task Run(string binary, string output)
    {
        Directory.CreateDirectory(output); var data = RuntimeGameFixtures.Initialize(); using var dispatch = new FixtureWorldDispatcher();
        var directory = new GoPrivateActorDirectory([Actor(7), Actor(8)], 51000, GoActorProfile.WorldActionsV5);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38212, directory, new() { ActorCapacity = 2,
            ReceiptTimeout = TimeSpan.FromSeconds(6), HelloTimeout = TimeSpan.FromSeconds(5), ActionTimeout = TimeSpan.FromSeconds(6) }); network.Start();
        await using var registry = new GoZoneBackendRegistry(ZoneSession.Instance);
        var reservations = new Dictionary<GoZoneBackendKey, GoZoneBackendReservation>();
        foreach (var world in new[] { data.First, data.Second }) {
            var mapping = Mapping(world.Id); reservations[new(129, mapping.JoinInstanceId)] = registry.Reserve(new(129, mapping.JoinInstanceId), world,
                mapping, dispatch.Dispatch, new(Capacity: 2, MaxRows: 8)); }
        var handler = new GoZoneBackendProtocolHandler(registry, (_, key) => reservations[key]);
        using var server = handler.CreateServer(IPAddress.Loopback, 38210); server.Start();
        await using var normal = new ActionsTcpProxy(38211, 38210, "normal"); normal.Start();
        await using var actor = new ActionsTcpProxy(38213, 38212, "actor"); actor.Start();
        var config = Path.Combine(output, "runtime-actions.json"); Config(config, 35);
        await using var worker = new RuntimeWorkerProcess(binary, config, output, 35);
        GoZoneBackendOwner? first = null, copy = null; ActionObservers? clients = null;
        try
        {
            first = await Bind(0, reservations[new(129, 0)], worker, registry, directory, server, handler);
            copy = await Bind(8, reservations[new(129, 8)], worker, registry, directory, server, handler);
            var main = await Spawn(first, data.First, worker, dispatch, 0, 1);
            var other = await Spawn(copy, data.Second, worker, dispatch, 0, 1);
            Region? beforeRegion = null;
            await dispatch.Dispatch(() => {
                Check(main.Unit.Transform.World.Position.X == 959.875f && main.Unit.Transform.Parent == null, "local birth transformed exactly once by nonzero origin");
                beforeRegion = main.Unit.Region;
                Check(beforeRegion != null && ReferenceEquals(beforeRegion, data.First.GetRegionByPos(main.Unit.Transform.World.Position)), "original region lookup identifies birth region before movement");
                observations.Add(new { phase = "before-move", unit = UnitState(main.Unit) });
                clients = new(data.First, data.Second, main.Unit);
                Check(clients.Near.Character.MirrorNpcStatesSentIds.ContainsKey(main.Unit.ObjId) &&
                    !clients.Far.Character.MirrorNpcStatesSentIds.ContainsKey(main.Unit.ObjId) &&
                    !clients.NotReady.Character.MirrorNpcStreamReady, "original paint/distance/readiness establishes AOI data");
            });
            await first.PumpWorldAsync(); await copy.PumpWorldAsync();
            var move = Movement(main.Unit.ObjId, 960.125f, 456.5f, 78.125f, false);
            await Move(worker, first.Ticket, main.Ref, move); await Ack(worker, 0, 1); var moved = LastAck(actor, 7, 1);
            await dispatch.Dispatch(() => {
                Check(moved.Status == GoZoneActionStatus.Applied && main.Unit.Transform.World.Position.X == 960.125f, "H5 actual move crosses64m region in World space");
                Check(main.Unit.Region != null && !ReferenceEquals(beforeRegion, main.Unit.Region) && beforeRegion!.Id != main.Unit.Region.Id &&
                    ReferenceEquals(main.Unit.Region, data.First.GetRegionByPos(main.Unit.Transform.World.Position)), "FinalizeTransform changed region reference and public Id to original World lookup");
                Check(clients!.Near.Sink.Movements.Length == 1 && clients.Far.Sink.Movements.Length == 0 &&
                    clients.NotReady.Sink.Movements.Length == 0 && clients.OtherWorld.Sink.Movements.Length == 0, "original SC fanout only eligible painted client");
                CheckClientMovement(clients.Near.Sink.Movements[0], move);
                observations.Add(new { phase = "move", unit = UnitState(main.Unit), ack = moved, clients = clients.Summary() });
            });
            var requestFrame = actor.Frames.Last(f => f.Direction == "go_to_world" && f.ObservedInstanceId == 7 && f.Opcode == GoZoneActionProtocolWire.RequestOpcode);
            var ackCount = actor.Frames.Count(f => f.Direction == "world_to_go" && f.ObservedInstanceId == 7 && f.Opcode == GoZoneActionProtocolWire.AckOpcode);
            await actor.InjectToWorld(Actor(7), Convert.FromHexString(requestFrame.Hex), "exact last request replay, no new Go planning/effect");
            await Until(() => actor.Frames.Count(f => f.Direction == "world_to_go" && f.ObservedInstanceId == 7 && f.Opcode == GoZoneActionProtocolWire.AckOpcode) == ackCount + 1,
                "exact cached ACK returned for replay");
            Check(LastAck(actor, 7, 1) == moved && clients!.Near.Sink.Movements.Length == 1, "replay preserves ACK and produces no second SC");
            await first.PumpWorldAsync();
            var stop = Movement(main.Unit.ObjId, 960.125f, 456.5f, 78.125f, true);
            await Move(worker, first.Ticket, main.Ref, stop); await Ack(worker, 0, 2);
            Check(LastAck(actor, 7, 2).Status == GoZoneActionStatus.Applied && clients.Near.Sink.Movements.Length == 2, "one stop follows moving record even at sameXYZ");
            CheckClientMovement(clients.Near.Sink.Movements[1], stop);
            await first.PumpWorldAsync(); await Move(worker, first.Ticket, main.Ref, stop); await Ack(worker, 0, 3);
            Check(LastAck(actor, 7, 3).Status == GoZoneActionStatus.NoChange && clients.Near.Sink.Movements.Length == 2, "repeat idle suppressed without fanout");
            await dispatch.Dispatch(() => observations.Add(new { phase = "stop-and-idle", unit = UnitState(main.Unit),
                ack_stop = LastAck(actor, 7, 2), ack_idle = LastAck(actor, 7, 3), clients = clients.Summary() }));

            var held = actor.ArmDeferred("go_to_world", GoZoneActionProtocolWire.RequestOpcode, Actor(7));
            await Move(worker, first.Ticket, main.Ref, move); await held.WaitAsync(TimeSpan.FromSeconds(5));
            await first.PumpWorldAsync(); // Later H4 ACK passes the deliberately deferred request.
            await actor.ReleaseDeferredAsync(); await Ack(worker, 0, 4);
            Check(LastAck(actor, 7, 4).Status == GoZoneActionStatus.RejectedBeforeCommit && clients.Near.Sink.Movements.Length == 2,
                "newer confirmed observation rejects deferred old baseline before side effects");

            held = actor.Arm("go_to_world", GoActorProtocolWire.ReceiptOpcode, Actor(7));
            await Remove(worker, first.Ticket, main.Ref, 0); await held.WaitAsync(TimeSpan.FromSeconds(5));
            await dispatch.Dispatch(() => {
                Check(data.First.GetUnit(main.Unit.ObjId) == null && main.Unit.GameActorLifeEnded, "World cleanup/Delete before held RETIRE ACK and actionACK");
                Check(ReferenceEquals(data.Second.GetUnit(other.Unit.ObjId), other.Unit), "other copy survives removal");
                observations.Add(new { phase = "remove-before-retire-ACK", oldLife = main.Life, unit = UnitState(main.Unit), other = UnitState(other.Unit) });
            });
            Check(!actor.Frames.Any(f => f.Opcode == GoZoneActionProtocolWire.AckOpcode && f.Direction == "world_to_go" &&
                GoZoneActionProtocolWire.DecodeAck(Convert.FromHexString(f.Hex).AsSpan(4)).Sequence == 5), "ActionACK is not published before RETIRE completes");
            actor.Release(); await Ack(worker, 0, 5);
            Check(LastAck(actor, 7, 5).Effects == GoZoneActionEffects.RetireCompleted, "Go processes RETIRE while remove action is pending");
            var oldRemove = actor.Frames.Last(f => f.Direction == "go_to_world" && f.ObservedInstanceId == 7 && f.Opcode == GoZoneActionProtocolWire.RequestOpcode);
            var fresh = await Spawn(first, data.First, worker, dispatch, 0, 2);
            Check(fresh.Unit.ObjId == main.Unit.ObjId && !ReferenceEquals(fresh.Unit, main.Unit) && fresh.Life.Token != main.Life.Token, "actual factory new Unit/life on reused ID");
            ackCount = actor.Frames.Count(f => f.Direction == "world_to_go" && f.ObservedInstanceId == 7 && f.Opcode == GoZoneActionProtocolWire.AckOpcode);
            await actor.InjectToWorld(Actor(7), Convert.FromHexString(oldRemove.Hex), "cached old full-life remove replay after actual ID reuse");
            await Until(() => actor.Frames.Count(f => f.Direction == "world_to_go" && f.ObservedInstanceId == 7 && f.Opcode == GoZoneActionProtocolWire.AckOpcode) == ackCount + 1, "old remove cache acknowledged without current-life lookup");
            await dispatch.Dispatch(() => Check(ReferenceEquals(data.First.GetUnit(fresh.Unit.ObjId), fresh.Unit) && !fresh.Unit.GameActorLifeEnded,
                "cached old remove cannot delete new same-ID Unit"));
            await first.PumpWorldAsync(); await copy.PumpWorldAsync();
            var requestCount = actor.Frames.Count(f => f.Direction == "go_to_world" && f.Opcode == GoZoneActionProtocolWire.RequestOpcode);
            var rejectedCount = worker.Events.Count(e => e.GetProperty("kind").GetString() == "control_rejected");
            var freshSource = await dispatch.Read(() => fresh.Unit.GameAggroFacts);
            await Remove(worker, first.Ticket, main.Ref, 0);
            await Until(() => worker.Events.Count(e => e.GetProperty("kind").GetString() == "control_rejected") == rejectedCount + 1, "new remove planning rejects stale full GoActorRef after ID reuse");
            await Move(worker, first.Ticket, main.Ref, move);
            await Until(() => worker.Events.Count(e => e.GetProperty("kind").GetString() == "control_rejected") == rejectedCount + 2, "new move planning rejects stale full GoActorRef after ID reuse");
            Check(actor.Frames.Count(f => f.Direction == "go_to_world" && f.Opcode == GoZoneActionProtocolWire.RequestOpcode) == requestCount,
                "stale new commands emit no H5 request, separate from old cached request replay");
            await dispatch.Dispatch(() => Check(ReferenceEquals(data.First.GetUnit(fresh.Unit.ObjId), fresh.Unit) &&
                ReferenceEquals(fresh.Unit.GameAggroFacts, freshSource) && !fresh.Unit.GameActorLifeEnded &&
                first.TryGetNpc(fresh.Unit.ObjId, out var current, out var currentLife) && ReferenceEquals(current, fresh.Unit) && currentLife == fresh.Life,
                "new life and source remain exact after stale-ref move and remove planning"));
            await dispatch.Dispatch(() => observations.Add(new { phase = "fresh-life", life = fresh.Life, unit = UnitState(fresh.Unit), clients = clients.Summary() }));
            await worker.WaitForExit(0, 45);
            await Until(() => first.Summary.Closed && copy.Summary.Closed, "own runtime deadline closes both backend owners");
            await first.DrainAsync(); await copy.DrainAsync();
            Save(Path.Combine(output, "positive.json"), new { passed = true, checks, observations, owners = new[] { first.Summary, copy.Summary },
                scope = "actual original factory/transform/SC relay with explicit observer and proxy seams; not full client login/gameplay" });
        }
        finally
        {
            normal.Release(); actor.Release();
            first?.Revoke("action fixture cleanup"); copy?.Revoke("action fixture cleanup");
            if (first != null) await first.DrainAsync(); if (copy != null) await copy.DrainAsync();
            await dispatch.Dispatch(() => clients?.Dispose());
            Save(Path.Combine(output, "normal-frames.json"), normal.Frames); Save(Path.Combine(output, "actor-frames.json"), actor.Frames);
            Save(Path.Combine(output, "world-observations.json"), observations);
            server.Stop(); network.Stop();
        }
    }
    static async Task<int> Main(string[] args)
    {
        if (args.Length is not (3 or 4)) throw new ArgumentException("Go ELF, output directory, independent corpus, optional mode required");
        if (Environment.GetEnvironmentVariable("AAEMU_ZONE_OBJID_HOLD_MS") != "0") throw new Exception("explicit lab hold0 required; default60s not covered");
        var mode = args.Length == 4 ? args[3] : "positive";
        if (mode == "positive")
        {
            checks += WireVectors.Verify(args[2], Path.Combine(args[1], "wire-vectors.json"));
            await LegacyProfiles(Path.Combine(args[1], "legacy-profiles"), args[2]);
            await Run(args[0], args[1]);
        }
        else await RunNegative(mode, args[0], args[1]);
        Save(Path.Combine(args[1], "mode-result.json"), new { passed = true, mode, checks });
        Console.WriteLine("PASS H5 original World actions " + mode + ": " + checks); return 0;
    }
}
