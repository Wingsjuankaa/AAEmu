using System.Net;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.World.Core.Zone;

static partial class Probe
{
    static async Task RunNegative(string mode, string binary, string output)
    {
        if (mode == "admitted-retire") { await RunAdmittedRetire(binary, output); return; }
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

    // Same original factories, Owner/TCP protocol and fixture dispatcher as the
    // existing action cases. Retain exactly one real dispatcher callback before
    // it executes; no Unit writer, receipt or successful cleanup is fabricated.
    static async Task RunAdmittedRetire(string binary, string output)
    {
        Directory.CreateDirectory(output);
        var data = RuntimeGameFixtures.Initialize(); using var dispatch = new FixtureWorldDispatcher();
        var records = new List<object>();
        TaskCompletionSource? entered = null, release = null;
        var retireEntered = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var retireRelease = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var armed = 0; var retireArmed = 0; string? retainedRetireMethod = null;
        string? ExactRetireMethod(Action provisioned)
        {
            // Inspect identity only; invoke the complete original wrapper later.
            if (provisioned.Method.DeclaringType?.DeclaringType != typeof(GoZoneBackendReservation) || provisioned.Target == null) return null;
            var field = provisioned.Target.GetType().GetField("action", System.Reflection.BindingFlags.Instance |
                System.Reflection.BindingFlags.Public | System.Reflection.BindingFlags.NonPublic);
            if (field?.GetValue(provisioned.Target) is not Action inner ||
                inner.Method.DeclaringType?.DeclaringType != typeof(GoZoneBackendOwner) ||
                !inner.Method.Name.StartsWith("<RetireAsync>", StringComparison.Ordinal)) return null;
            return inner.Method.DeclaringType.FullName + "." + inner.Method.Name;
        }
        async Task Dispatch(Action action)
        {
            if (Volatile.Read(ref retireArmed) == 1 && ExactRetireMethod(action) is { } method &&
                Interlocked.CompareExchange(ref retireArmed, 0, 1) == 1)
            {
                retainedRetireMethod = method;
                retireEntered.TrySetResult();
                await retireRelease.Task.ConfigureAwait(false);
            }
            if (Interlocked.Exchange(ref armed, 0) == 1)
            {
                var held = release!;
                entered!.TrySetResult();
                await held.Task.ConfigureAwait(false);
            }
            await dispatch.Dispatch(action).ConfigureAwait(false);
        }
        Task Arm()
        {
            Check(release == null || release.Task.IsCompleted, "previous retained dispatcher callback was released");
            entered = new(TaskCreationOptions.RunContinuationsAsynchronously);
            release = new(TaskCreationOptions.RunContinuationsAsynchronously);
            Volatile.Write(ref armed, 1);
            return entered.Task;
        }
        var directory = new GoPrivateActorDirectory([Actor(7), Actor(8)], 55000, GoActorProfile.WorldActionsV5);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38212, directory, new() {
            ActorCapacity = 2, ReceiptTimeout = TimeSpan.FromSeconds(6), HelloTimeout = TimeSpan.FromSeconds(5),
            ActionTimeout = TimeSpan.FromSeconds(6) });
        network.Start();
        await using var registry = new GoZoneBackendRegistry(ZoneSession.Instance);
        var reservations = new Dictionary<GoZoneBackendKey, GoZoneBackendReservation>();
        foreach (var world in new[] { data.First, data.Second })
        {
            var mapping = Mapping(world.Id);
            reservations[new(129, mapping.JoinInstanceId)] = registry.Reserve(new(129, mapping.JoinInstanceId), world,
                mapping, Dispatch, new(Capacity: 2, MaxRows: 8));
        }
        var handler = new GoZoneBackendProtocolHandler(registry, (_, key) => reservations[key]);
        using var server = handler.CreateServer(IPAddress.Loopback, 38210); server.Start();
        await using var normal = new ActionsTcpProxy(38211, 38210, "normal"); normal.Start();
        await using var actor = new ActionsTcpProxy(38213, 38212, "actor"); actor.Start();
        var config = Path.Combine(output, "runtime-actions.json"); Config(config, 30);
        await using var worker = new RuntimeWorkerProcess(binary, config, output, 30);
        GoZoneBackendOwner? owner = null, other = null;
        Exception? primary = null;
        var cleanup = new List<Exception>();
        var retirements = new List<Task>();
        try
        {
            owner = await Bind(0, reservations[new(129, 0)], worker, registry, directory, server, handler);
            other = await Bind(8, reservations[new(129, 8)], worker, registry, directory, server, handler);
            var first = await Spawn(owner, data.First, worker, dispatch, 0, 1);
            var sibling = await Spawn(owner, data.First, worker, dispatch, 1, 2);
            await owner.PumpWorldAsync();
            var source = await dispatch.Read(() => first.Unit.GameAggroFacts);
            var siblingBefore = await dispatch.Read(() => new { position = sibling.Unit.Transform.World.Position,
                rotation = sibling.Unit.Transform.World.Rotation, sibling.Unit.Hp, sibling.Unit.Mp, source = sibling.Unit.GameAggroFacts });
            bool SiblingIntact() => owner.TryGetNpc(sibling.Unit.ObjId, out var current, out var life) &&
                ReferenceEquals(current, sibling.Unit) && life == sibling.Life && ReferenceEquals(data.First.GetUnit(current.ObjId), current) &&
                current.Transform.World.Position == siblingBefore.position && current.Transform.World.Rotation == siblingBefore.rotation &&
                current.Hp == siblingBefore.Hp && current.Mp == siblingBefore.Mp && ReferenceEquals(current.GameAggroFacts, siblingBefore.source) &&
                !current.GameActorLifeUnavailable;
            var held = Arm();
            await Move(worker, owner.Ticket, first.Ref, Movement(first.Unit.ObjId, 960.125f, 456.5f, 78.125f, false));
            await held.WaitAsync(TimeSpan.FromSeconds(5));
            // Retire is requested outside the dispatcher while the older,
            // admitted Move still owns the head of the Owner FIFO.
            Volatile.Write(ref retireArmed, 1);
            var retirement = owner.RetireNpcAsync(owner.Ticket, first.Unit, first.Life);
            retirements.Add(retirement);
            Check(!retirement.IsCompleted, "retirement cannot overtake a retained pre-admitted Move");
            await dispatch.Dispatch(() => {
                Check(ReferenceEquals(data.First.GetUnit(first.Unit.ObjId), first.Unit) &&
                    ReferenceEquals(first.Unit.GameAggroFacts, source) && !first.Unit.GameActorLifeUnavailable &&
                    first.Unit.Transform.World.Position.X == 959.875f,
                    "retirement intent preserves exact World life/source/pose until older action executes");
                Check(!owner.TryGetNpc(first.Unit.ObjId, out _, out _) &&
                    owner.TryGetNpc(sibling.Unit.ObjId, out var current, out var life) &&
                    ReferenceEquals(current, sibling.Unit) && life == sibling.Life,
                    "retirement closes new admission for its life while the other configured slot stays live");
                records.Add(new { phase = "Move-admitted-retirement-queued", old_life = first.Life,
                    old_unit = UnitState(first.Unit), sibling_life = sibling.Life, retirement_pending = !retirement.IsCompleted });
            });
            release!.TrySetResult();
            await Ack(worker, 0, 1);
            await retireEntered.Task.WaitAsync(TimeSpan.FromSeconds(5));
            var moveAck = LastAck(actor, 7, 1);
            Check(moveAck.Status == GoZoneActionStatus.Applied && !owner.Summary.Revoking && !owner.Summary.Closed,
                "older Move completes Applied while the original queued RETIRE World callback remains retained");
            await dispatch.Dispatch(() => {
                Check(!retirement.IsCompleted && first.Unit.Transform.World.Position.X == 960.125f &&
                    ReferenceEquals(data.First.GetUnit(first.Unit.ObjId), first.Unit) && !first.Unit.GameActorLifeUnavailable &&
                    directory.TryGetLive(first.Life.Assignment.Endpoint, first.Unit.ObjId, out var live) && GoWorldDirectLifeHandle.From(live) == first.Life &&
                    ReferenceEquals(first.Unit.GameAggroFacts, source) && SiblingIntact(),
                    "ACK1 precedes retained World RETIRE with exact old Directory life and sibling still intact");
                records.Add(new { phase = "ACK1-before-held-World-RETIRE", moveAck, old_life = first.Life,
                    world_unit = UnitState(first.Unit), sibling_life = sibling.Life, retainedRetireMethod, retirement_pending = !retirement.IsCompleted });
            });
            // The SAME real Go worker emits Move2 while it still owns the actor.
            // Its baseline is the last real H4, not an invented capture during retirement.
            var secondHeld = actor.Arm("go_to_world", GoZoneActionProtocolWire.RequestOpcode, Actor(7));
            await Move(worker, owner.Ticket, first.Ref, Movement(first.Unit.ObjId, 960.375f, 456.5f, 78.125f, false));
            await secondHeld.WaitAsync(TimeSpan.FromSeconds(5));
            var secondFrame = actor.Frames.Last(f => f.Direction == "go_to_world" && f.ObservedInstanceId == 7 &&
                f.Opcode == GoZoneActionProtocolWire.RequestOpcode);
            var secondRequest = GoZoneActionProtocolWire.DecodeRequest(Convert.FromHexString(secondFrame.Hex).AsSpan(4));
            Check(secondFrame.Held && !secondFrame.Deferred && !secondFrame.Injected && secondRequest.Sequence == 2,
                "normal proxy hold retains the unchanged actual Go Move2 without reordering its actor TCP stream");
            var malformed = new[] {
                secondRequest with { Life = secondRequest.Life with { Token = secondRequest.Life.Token + 1 } },
                secondRequest with { Life = secondRequest.Life with { SnapshotSha256 = secondRequest.Life.SnapshotSha256 with { A = secondRequest.Life.SnapshotSha256.A ^ 1UL } } }
            };
            var directGuardErrors = new List<object>();
            for (var i = 0; i < malformed.Length; i++)
            {
                GoActorProtocolException? rejected = null;
                try { await owner.ApplyActionAsync(malformed[i]); }
                catch (GoActorProtocolException error) { rejected = error; }
                Check(rejected != null, "unknown token/SHA remains a protocol exception before the retiring-life canonical branch");
                directGuardErrors.Add(new { changed = i == 0 ? "token" : "snapshot_SHA", request = malformed[i],
                    exception = rejected!.GetType().FullName, rejected.Message,
                    scope = "constructed direct-API negative; not attributed to Go, frontend processing or transport closure" });
            }
            await dispatch.Dispatch(() => Check(!retirement.IsCompleted && !owner.Summary.Revoking && !owner.Summary.Closed &&
                SiblingIntact() && first.Unit.Transform.World.Position.X == 960.125f && !first.Unit.GameActorLifeUnavailable &&
                directory.TryGetLive(first.Life.Assignment.Endpoint, first.Unit.ObjId, out var live) && GoWorldDirectLifeHandle.From(live) == first.Life,
                "direct malformed-life guards leave the held original request/retirement, World Unit and sibling intact"));
            records.Add(new { phase = "direct-malformed-life-guards-before-original-Move2", directGuardErrors,
                actual_Go_request_frame = secondFrame, unchanged_actual_request_still_held = true });
            actor.Release(); // The same original frame resumes normal TCP order.
            await Ack(worker, 0, 2);
            var retirePendingAck = LastAck(actor, 7, 2);
            Check(!secondFrame.Injected && secondRequest.Sequence == 2 && secondRequest.Ticket == GoZoneActionTicket.From(owner.Ticket) &&
                secondRequest.Life == new GoWorldThreatLife(first.Life.Token, first.Life.ObjId, first.Life.Kind, first.Life.SnapshotSha256) &&
                retirePendingAck.Kind == GoZoneActionKind.Move && retirePendingAck.Sequence == 2 && retirePendingAck.Ticket == secondRequest.Ticket &&
                retirePendingAck.Life == secondRequest.Life && retirePendingAck.RequestSha256 == GoActorDigest.Hash(Convert.FromHexString(secondFrame.Hex).AsSpan(4)) &&
                retirePendingAck.BaselineRevision == secondRequest.BaselineRevision && retirePendingAck.BaselineDigest == secondRequest.BaselineDigest &&
                retirePendingAck.Status == GoZoneActionStatus.RejectedBeforeCommit && retirePendingAck.Effects == GoZoneActionEffects.None,
                "same-worker next Move has canonical full-life/SHA/baseline rejection rather than a retirement protocol disconnect");
            var cachedReject = await owner.ApplyActionAsync(secondRequest);
            Check(cachedReject == retirePendingAck, "direct replay of the unchanged canonical request returns the exact cached rejection without another World action");
            await dispatch.Dispatch(() => {
                Check(!retirement.IsCompleted && !owner.Summary.Revoking && !owner.Summary.Closed && SiblingIntact() &&
                    first.Unit.Transform.World.Position.X == 960.125f && first.Unit.Transform.World.Position.Y == 456.5f && first.Unit.Transform.World.Position.Z == 78.125f &&
                    retirePendingAck.WorldPosition == default && retirePendingAck.RotationX == 0 &&
                    retirePendingAck.RotationY == 0 && retirePendingAck.RotationZ == 0 &&
                    !first.Unit.GameActorLifeUnavailable && ReferenceEquals(first.Unit.GameAggroFacts, source) &&
                    directory.TryGetLive(first.Life.Assignment.Endpoint, first.Unit.ObjId, out var live) && GoWorldDirectLifeHandle.From(live) == first.Life,
                    "Move2 has no World effect and cannot close the owner or overtake the retained exact retirement");
                records.Add(new { phase = "Move2-rejected-before-held-World-RETIRE", secondRequest, retirePendingAck,
                    actual_Go_request_frame = secondFrame, world_unit = UnitState(first.Unit), sibling_life = sibling.Life,
                    cachedReject, direct_guards_did_not_consume_sequence_proven_by_actual_ACK2 = true,
                    replay_scope = "direct exact API replay; not another Go request or TCP ACK",
                    rejection_pose_semantics = "all-zero pose/rotation sentinel means absent; never current World pose or an observation" });
            });
            retireRelease.TrySetResult();
            await retirement.WaitAsync(TimeSpan.FromSeconds(5));
            await dispatch.Dispatch(() => Check(first.Unit.Transform.World.Position.X == 960.125f && first.Unit.GameActorLifeEnded &&
                data.First.GetUnit(first.Unit.ObjId) == null &&
                owner.TryGetNpc(sibling.Unit.ObjId, out var current, out var life) && ReferenceEquals(current, sibling.Unit) && life == sibling.Life,
                "Move precedes exact life end/delete and leaves the other NPC unchanged"));
            var oldReceipt = actor.Frames.Last(f => f.Direction == "go_to_world" && f.ObservedInstanceId == 7 &&
                f.Opcode == GoActorProtocolWire.ReceiptOpcode &&
                GoActorProtocolWire.ReadReceipt(Convert.FromHexString(f.Hex).AsSpan(4)).Operation == GoActorOperation.Retire &&
                GoActorProtocolWire.ReadReceipt(Convert.FromHexString(f.Hex).AsSpan(4)).Token == first.Life.Token);
            var fresh = await Spawn(owner, data.First, worker, dispatch, 0, 3);
            Check(fresh.Unit.ObjId == first.Unit.ObjId && !ReferenceEquals(fresh.Unit, first.Unit) && fresh.Life.Token != first.Life.Token &&
                fresh.Ref.GetProperty("Generation").GetUInt64() != first.Ref.GetProperty("Generation").GetUInt64(),
                "original allocator/factory reuse numeric ID with a distinct Unit, World token and Go generation");
            await actor.InjectToWorld(Actor(7), Convert.FromHexString(oldReceipt.Hex), "replay actual old RETIRE receipt after ID reuse");
            // A later request on this same actor TCP stream is also the
            // ordering barrier proving the old receipt was actually consumed.
            held = Arm();
            await Remove(worker, owner.Ticket, fresh.Ref, -1);
            await held.WaitAsync(TimeSpan.FromSeconds(5));
            var doubleRetireRejected = false;
            try { retirements.Add(owner.RetireNpcAsync(owner.Ticket, fresh.Unit, fresh.Life)); }
            catch (InvalidOperationException error) when (error.Message == "NPC retirement requires exact owner ticket/Unit/life")
            { doubleRetireRejected = true; }
            Check(doubleRetireRejected, "admitted Remove(-1) already closes external retirement admission before its World callback");
            await dispatch.Dispatch(() => {
                Check(ReferenceEquals(data.First.GetUnit(fresh.Unit.ObjId), fresh.Unit) && !fresh.Unit.GameActorLifeUnavailable &&
                    directory.TryGetLive(fresh.Life.Assignment.Endpoint, fresh.Unit.ObjId, out var live) &&
                    GoWorldDirectLifeHandle.From(live) == fresh.Life && !owner.Summary.Revoking,
                    "old RETIRE ACK cannot remove/promote the fresh life and Remove intent has not ended it prematurely");
                records.Add(new { phase = "fresh-life-Remove-admitted-double-retire-rejected", fresh.Life, old_life = first.Life,
                    world_unit = UnitState(fresh.Unit), old_receipt_hex = oldReceipt.Hex, doubleRetireRejected });
            });
            release!.TrySetResult();
            await Ack(worker, 0, 3);
            var removeAck = LastAck(actor, 7, 3);
            Check(removeAck.Status == GoZoneActionStatus.Applied && removeAck.Effects == GoZoneActionEffects.RetireCompleted &&
                !owner.Summary.Revoking && !owner.Summary.Closed,
                "one admitted Remove completes exact retirement without a queued duplicate retirement or owner failure");
            await dispatch.Dispatch(() => Check(data.First.GetUnit(fresh.Unit.ObjId) == null && fresh.Unit.GameActorLifeEnded &&
                owner.TryGetNpc(sibling.Unit.ObjId, out var current, out var life) && ReferenceEquals(current, sibling.Unit) && life == sibling.Life,
                "second exact retirement releases its own NPC while the other slot remains unchanged"));
            records.Add(new { phase = "both-retirements-joined", moveAck, removeAck, owner = owner.Summary, sibling_life = sibling.Life });
            await worker.WaitForExit(0, 40);
            await Until(() => owner.Summary.Closed && other.Summary.Closed, "own runtime deadline joins action-test owners");
            await owner.DrainAsync(); await other.DrainAsync();
        }
        catch (Exception error) { primary = error; }
        finally
        {
            release?.TrySetResult(); retireRelease.TrySetResult(); normal.Release(); actor.Release();
            foreach (var current in new[] { owner, other })
                if (current != null)
                    try { current.Revoke("admitted retirement fixture cleanup"); await current.DrainAsync(); }
                    catch (Exception error) { cleanup.Add(error); }
            foreach (var retirement in retirements)
                try { await retirement; } catch (Exception error) { cleanup.Add(error); }
            Save(Path.Combine(output, "admitted-retire.json"), new { passed = primary == null && cleanup.Count == 0,
                checks, records, primary_error = primary?.ToString(), cleanup_errors = cleanup.Select(x => x.ToString()).ToArray(),
                scope = "existing H5 original NPC/TCP/dispatcher fixture; no Scene target or delayed Basic execution claimed" });
            Save(Path.Combine(output, "normal-frames.json"), normal.Frames);
            Save(Path.Combine(output, "actor-frames.json"), actor.Frames);
            server.Stop(); network.Stop();
        }
        if (primary != null || cleanup.Count != 0)
            throw new AggregateException("Admitted retirement control failed", primary == null ? cleanup : cleanup.Prepend(primary));
    }
}
