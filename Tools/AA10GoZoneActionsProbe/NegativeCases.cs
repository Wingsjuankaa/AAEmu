using System.Net;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.World.Core.Zone;

static partial class Probe
{
    static async Task RunNegative(string mode, string binary, string output)
    {
        if (mode is not ("wrong-ticket" or "conflicting-replay" or "legacy-id-move" or "actor-eof" or "normal-eof" or "timeout" or
            "missing-baseline" or "disabled-relay" or "disabled-position" or "client-failure")) throw new ArgumentException("unknown bounded case");
        var cleanExit = mode is "disabled-relay" or "disabled-position" or "client-failure";
        Directory.CreateDirectory(output); var data = RuntimeGameFixtures.Initialize(); using var dispatch = new FixtureWorldDispatcher();
        var directory = new GoPrivateActorDirectory([Actor(7), Actor(8)], 53000, GoActorProfile.WorldActionsV5);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38212, directory, new() { ActorCapacity = 2,
            ReceiptTimeout = TimeSpan.FromSeconds(6), HelloTimeout = TimeSpan.FromSeconds(5), ActionTimeout = TimeSpan.FromSeconds(6) }); network.Start();
        await using var registry = new GoZoneBackendRegistry(ZoneSession.Instance);
        var reservations = new Dictionary<GoZoneBackendKey, GoZoneBackendReservation>();
        foreach (var world in new[] { data.First, data.Second }) {
            var m = Mapping(world.Id); reservations[new(129, m.JoinInstanceId)] = registry.Reserve(new(129, m.JoinInstanceId), world, m, dispatch.Dispatch, new(Capacity: 2, MaxRows: 8)); }
        var handler = new GoZoneBackendProtocolHandler(registry, (_, key) => reservations[key]);
        using var server = handler.CreateServer(IPAddress.Loopback, 38210); server.Start();
        await using var normal = new ActionsTcpProxy(38211, 38210, "normal"); normal.Start();
        await using var actor = new ActionsTcpProxy(38213, 38212, "actor"); actor.Start();
        var config = Path.Combine(output, "runtime-actions.json"); Config(config, 12);
        await using var worker = new RuntimeWorkerProcess(binary, config, output, cleanExit ? 4 : 15);
        GoZoneBackendOwner? first = null, other = null; ActionObservers? clients = null;
        try
        {
            first = await Bind(0, reservations[new(129, 0)], worker, registry, directory, server, handler);
            other = await Bind(8, reservations[new(129, 8)], worker, registry, directory, server, handler);
            var actorState = await Spawn(first, data.First, worker, dispatch, 0, 1);
            await dispatch.Dispatch(() => clients = new(data.First, data.Second, actorState.Unit));
            await first.PumpWorldAsync();
            var body = Movement(actorState.Unit.ObjId, 960.125f, 456.5f, 78.125f, false);
            object? beforeClose = null;
            if (mode == "legacy-id-move")
            {
                await normal.InjectToWorld(new(129, 0), GoActorProtocolWire.Frame(8, body), "valid original ID-only movement forbidden in H5 normal channel");
            }
            else if (mode is "wrong-ticket" or "missing-baseline")
            {
                var held = actor.ArmDeferred("go_to_world", GoZoneActionProtocolWire.RequestOpcode, Actor(7));
                await Move(worker, first.Ticket, actorState.Ref, body); await held.WaitAsync(TimeSpan.FromSeconds(5));
                var frame = actor.Frames.Last(f => f.Deferred && f.ObservedInstanceId == 7);
                var request = GoZoneActionProtocolWire.DecodeRequest(Convert.FromHexString(frame.Hex).AsSpan(4));
                actor.Release(); // Explicitly drop captured original; only the tagged mutant is delivered.
                request = mode == "wrong-ticket" ? request with { Ticket = request.Ticket with { Generation = request.Ticket.Generation + 1 } } :
                    request with { BaselineRevision = 0, BaselineDigest = default };
                Task? ackHeld = mode == "missing-baseline" ? actor.Arm("world_to_go", GoZoneActionProtocolWire.AckOpcode, Actor(7)) : null;
                await actor.InjectToWorld(Actor(7), GoActorProtocolWire.Frame(GoZoneActionProtocolWire.RequestOpcode,
                    GoZoneActionProtocolWire.EncodeRequest(request)), "constructed " + mode + " mutation; never attributed to Go producer");
                if (ackHeld != null)
                {
                    await ackHeld.WaitAsync(TimeSpan.FromSeconds(5));
                    var ack = LastAck(actor, 7, 1);
                    await dispatch.Dispatch(() => {
                        Check(ack.Status == GoZoneActionStatus.RejectedBeforeCommit && actorState.Unit.Transform.World.Position.X == 959.875f && clients!.Near.Sink.Movements.Length == 0,
                            "missing baseline wire-valid rejection with current pose before any World effect");
                        beforeClose = new { ack, unit = UnitState(actorState.Unit), clients = clients.Summary() };
                    });
                    actor.Release(); // Go sees an ACK for a different request SHA and fail-closes.
                }
            }
            else
            {
                Task? held = mode is "actor-eof" or "normal-eof" or "timeout" ? actor.Arm("world_to_go", GoZoneActionProtocolWire.AckOpcode, Actor(7)) : null;
                if (mode == "client-failure") clients!.Near.Sink.FailNextMovement = true;
                await Move(worker, first.Ticket, actorState.Ref, body);
                if (held != null)
                {
                    await held.WaitAsync(TimeSpan.FromSeconds(5));
                    await dispatch.Dispatch(() => {
                        Check(actorState.Unit.Transform.World.Position.X == 960.125f && clients!.Near.Sink.Movements.Length == 1, "World commit exists while ACK is retained");
                        beforeClose = new { unit = UnitState(actorState.Unit), clients = clients.Summary(), pending_ack = LastAck(actor, 7, 1) };
                    });
                    if (mode == "actor-eof") actor.BreakLink(Actor(7));
                    else if (mode == "normal-eof") normal.BreakLink(new(129, 0));
                    // timeout deliberately keeps the ACK held until the actual peer deadline.
                }
                else
                {
                    await Ack(worker, 0, 1); var ack = LastAck(actor, 7, 1);
                    if (mode is "disabled-relay" or "disabled-position")
                        await dispatch.Dispatch(() => Check(ack.Status == GoZoneActionStatus.RejectedBeforeCommit && actorState.Unit.Transform.World.Position.X == 959.875f && clients!.Near.Sink.Movements.Length == 0,
                            "movement killswitch rejects before commit rather than false Applied"));
                    else
                    {
                        Check(ack.Status == GoZoneActionStatus.Applied, "committed World action stays Applied across best-effort client failure");
                        await dispatch.Dispatch(() => Check(actorState.Unit.Transform.World.Position.X == 960.125f && clients!.Near.Sink.Movements.Length == (mode == "client-failure" ? 0 : 1),
                            "client transport failure never rolls back World pose"));
                        if (mode == "conflicting-replay")
                        {
                            var requestFrame = actor.Frames.Last(f => f.Direction == "go_to_world" && f.Opcode == GoZoneActionProtocolWire.RequestOpcode && f.ObservedInstanceId == 7);
                            var request = GoZoneActionProtocolWire.DecodeRequest(Convert.FromHexString(requestFrame.Hex).AsSpan(4));
                            request = request with { Move = request.Move with { X = 960.375f, WireBody = default } };
                            await actor.InjectToWorld(Actor(7), GoActorProtocolWire.Frame(GoZoneActionProtocolWire.RequestOpcode,
                                GoZoneActionProtocolWire.EncodeRequest(request)), "same sequence with different canonical request SHA");
                        }
                    }
                    await dispatch.Dispatch(() => beforeClose = new { ack, unit = UnitState(actorState.Unit), clients = clients!.Summary() });
                }
            }
            await worker.WaitForExit(cleanExit ? 0 : 1, cleanExit ? 12 : 15);
            await Until(() => first.Summary.Closed && other.Summary.Closed, "negative or own duration closes both runtime assignments");
            await first.DrainAsync(); await other.DrainAsync();
            if (mode is "wrong-ticket" or "legacy-id-move") Check(clients!.Near.Sink.Movements.Length == 0, "rejected scope/legacy opcode produced no SC move");
            if (mode == "conflicting-replay") Check(clients!.Near.Sink.Movements.Length == 1, "conflicting replay cannot produce second SC move");
            await dispatch.Dispatch(() => Check(!data.First.GetAllUnits().Any() && !data.Second.GetAllUnits().Any(), "negative teardown leaves no original NPC indexed"));
            Save(Path.Combine(output, "negative.json"), new { passed = true, mode, checks, before_close = beforeClose,
                expected_go_exit = cleanExit ? 0 : 1, owners = new[] { first.Summary, other.Summary },
                injection_scope = "mutants/reordering are explicitly tagged; World effects and Go/CSharp transports are actual production methods" });
        }
        finally
        {
            normal.Release(); actor.Release(); first?.Revoke("negative fixture cleanup"); other?.Revoke("negative fixture cleanup");
            if (first != null) await first.DrainAsync(); if (other != null) await other.DrainAsync();
            await dispatch.Dispatch(() => clients?.Dispose());
            Save(Path.Combine(output, "normal-frames.json"), normal.Frames); Save(Path.Combine(output, "actor-frames.json"), actor.Frames);
            server.Stop(); network.Stop();
        }
    }
}
