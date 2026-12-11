using System.Diagnostics;
using System.Collections.Concurrent;
using System.Numerics;
using System.Reflection;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.World.Core.Relay;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Zone;

static partial class Probe
{
    // All coordinates are WORLD. These are the two ends of the fixed original
    // gate route; height is sampled afresh by the original Game terrain loader.
    const float SceneGoalX = 15723.26171875f, SceneGoalY = 15086.3916015625f;
    const string SceneStaticSha = "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b";
    const string PlayerInputRouteSha = "e82f208668867db2dd5f491943f8d003b93c3c8501c884bd687848923a9c1bca";
    readonly record struct PlayerInputWitness(Vector2 Destination, Vector2 OriginalGoal);
    readonly record struct MutationHeldSnapshot(uint PlayerId, uint NpcId, int[] PlayerPose, int[] NpcPose,
        int PlayerHp, int PlayerMp, uint Breath, bool IsUnderWater, DateTime LastPacketActivityTime,
        int ThreadId, long TimestampTicks, bool OwnsExactGate);
    readonly record struct MutationThreadProbe(bool AnyGate, bool FirstGate, bool SecondGate, int ThreadId);
    sealed class InjectedCleanupDispatchFailure() : Exception("fixture rejects exactly one original CleanupAsync dispatch before execution") { }
    readonly record struct TeardownHeldSnapshot(MutationHeldSnapshot State, int FreeIds, bool PlayerIndexed,
        bool NpcIndexed, bool NpcEnding, bool NpcEnded, bool SourceAttached, bool SourceUnsynced, ulong SourceStream);
    sealed class MutationTeardownHold(Func<TeardownHeldSnapshot> captureSnapshot) : IDisposable
    {
        Func<TeardownHeldSnapshot>? capture = captureSnapshot;
        readonly ManualResetEventSlim inspect = new(false), release = new(false);
        internal readonly TaskCompletionSource<TeardownHeldSnapshot> Entered = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal readonly TaskCompletionSource<TeardownHeldSnapshot> Inspected = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal readonly TaskCompletionSource<object> Completed = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal void Inspect() => inspect.Set();
        internal void Release() { inspect.Set(); release.Set(); }
        internal void Run(WorldInstance world, Action wholeProductiveWrapper, string originalGoMethod)
        {
            try
            {
                Check(world.MutationGate!.IsEnteredByCurrentThread, "negative Go hold owns its exact productive World gate");
                var before = capture!(); Entered.TrySetResult(before);
                if (!inspect.Wait(TimeSpan.FromSeconds(3))) throw new TimeoutException("teardown hold inspection");
                var during = capture!();
                Check(during.State.OwnsExactGate && before.State.ThreadId == during.State.ThreadId &&
                    before.State.PlayerPose.SequenceEqual(during.State.PlayerPose) && before.State.NpcPose.SequenceEqual(during.State.NpcPose) &&
                    before.State.PlayerHp == during.State.PlayerHp && before.FreeIds == during.FreeIds &&
                    during.PlayerIndexed && during.NpcIndexed && !during.NpcEnding && !during.NpcEnded && during.SourceAttached,
                    "revocation cannot mutate, delete, finalize or release either indexed Unit while the real writer waits behind this gate");
                Inspected.TrySetResult(during);
                if (!release.Wait(TimeSpan.FromSeconds(3))) throw new TimeoutException("teardown hold release");
                try
                {
                    wholeProductiveWrapper();
                    throw new InvalidOperationException("revoked original Go action unexpectedly completed validation/commit");
                }
                catch (OperationCanceledException error) when (error.CancellationToken.IsCancellationRequested)
                {
                    var after = capture!();
                    Check(after.State.OwnsExactGate && before.State.PlayerPose.SequenceEqual(after.State.PlayerPose) &&
                        before.State.NpcPose.SequenceEqual(after.State.NpcPose), "RequireCurrent rejects the original action before World mutation");
                    Completed.TrySetResult(new { before, during, after, original_Go_method = originalGoMethod,
                        invoked_whole_productive_wrapper = true, error_type = error.GetType().FullName, error.Message,
                        cancellation_requested = error.CancellationToken.IsCancellationRequested,
                        error_stack = error.StackTrace, RequireCurrent_named_in_stack = error.StackTrace?.Contains("RequireCurrent", StringComparison.Ordinal) == true,
                        post_digest_hook = false, commit_Applied_claimed = false });
                    throw; // Preserve the original failure for the owner FIFO and cleanup.
                }
            }
            catch (Exception error)
            {
                Entered.TrySetException(error); Inspected.TrySetException(error); Completed.TrySetException(error);
                _ = Entered.Task.Exception; _ = Inspected.Task.Exception; _ = Completed.Task.Exception;
                throw;
            }
            finally { capture = null; }
        }
        public void Dispose() { Release(); inspect.Dispose(); release.Dispose(); capture = null; }
    }
    sealed class MutationActionHold(Func<MutationHeldSnapshot> captureSnapshot, WorldInstance? otherWorld) : IDisposable
    {
        Func<MutationHeldSnapshot>? capture = captureSnapshot;
        readonly ManualResetEventSlim inspect = new(false), release = new(false);
        internal readonly TaskCompletionSource<MutationHeldSnapshot> Entered = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal readonly TaskCompletionSource<MutationHeldSnapshot> Inspected = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal readonly TaskCompletionSource<object> Completed = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal Task<MutationThreadProbe>? ChildProbe;
        internal void RequestInspection() => inspect.Set();
        internal void Release() { inspect.Set(); release.Set(); }
        internal void Run(WorldInstance world, Action originalGoAction, string originalGoMethod)
        {
            try
            {
                var gate = world.MutationGate ?? throw new InvalidOperationException("missing constructed World gate");
                Check(gate.IsEnteredByCurrentThread, "real Go action wrapper owns the exact productive World gate");
                var nested = false;
                WorldMutationGate.Run(world, () => nested = gate.IsEnteredByCurrentThread);
                Check(nested, "same-thread same-World reentrancy remains inside the gate");
                ChildProbe = Task.Run(() => new MutationThreadProbe(WorldMutationGate.IsAnyEnteredByCurrentThread,
                    gate.IsEnteredByCurrentThread, otherWorld?.MutationGate?.IsEnteredByCurrentThread ?? false, Environment.CurrentManagedThreadId));
                if (otherWorld != null)
                    Reject<InvalidOperationException>(() => WorldMutationGate.Run(otherWorld, () => { }),
                        "same-thread nesting another World must be rejected");
                var before = capture!();
                Entered.TrySetResult(before);
                if (!inspect.Wait(TimeSpan.FromSeconds(3))) throw new TimeoutException("mutation hold inspection admission");
                var during = capture!();
                Check(before.OwnsExactGate && during.OwnsExactGate && before.PlayerPose.SequenceEqual(during.PlayerPose) &&
                    before.NpcPose.SequenceEqual(during.NpcPose) && before.PlayerHp == during.PlayerHp,
                    "both Transforms and HP stay bit-exact while the real CS contender waits at the productive gate");
                Inspected.TrySetResult(during);
                if (!release.Wait(TimeSpan.FromSeconds(3))) throw new TimeoutException("mutation hold release");
                // This is the original Go closure, not a replacement handler.
                // The Tool snapshot precedes the closure; it is not a hook after its digest read.
                originalGoAction();
                var after = capture!();
                Check(after.OwnsExactGate && before.PlayerPose.SequenceEqual(after.PlayerPose),
                    "the original Go validation/commit completes under one critical section before CS changes Player pose");
                Completed.TrySetResult(new { before, during, after, action_method = originalGoAction.Method.Name,
                    action_declaring_type = originalGoAction.Method.DeclaringType?.FullName,
                    original_Go_method = originalGoMethod,
                    hold_before_entire_Go_closure = true, hold_after_actual_Go_digest_claimed = false });
            }
            catch (Exception error)
            {
                Entered.TrySetException(error); Inspected.TrySetException(error); Completed.TrySetException(error);
                _ = Entered.Task.Exception; _ = Inspected.Task.Exception; _ = Completed.Task.Exception;
                throw;
            }
            finally { capture = null; }
        }
        public void Dispose() { Release(); inspect.Dispose(); release.Dispose(); capture = null; }
    }
    // LeftBytes is a compatibility field for the drained protocol buffer, not
    // the private body reader owned by GameProtocolHandler.
    readonly record struct CsDecodeReport(int ThreadId, int LeftBytes, bool OutsideGateBeforeDecode,
        bool OutsideGateAfterDecode, bool ProtocolBufferDrained, int FirstFragmentBytes,
        int FullFrameBytes, string FullFrameHex, bool FirstFragmentStateUnchanged,
        long ActivityBeforeTicks, long ActivityAfterTicks, string IngressScope,
        string ThreadRole = "dedicated original parser caller", int? ServerThreadId = null);
    sealed class DedicatedCsInput : IDisposable
    {
        GameConnection? connection;
        byte[]? body;
        internal readonly Thread Thread;
        internal readonly ManualResetEventSlim Started = new(false);
        internal readonly TaskCompletionSource<CsDecodeReport> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal DedicatedCsInput(GameConnection connection, byte[] body, int index)
        {
            this.connection = connection; this.body = body;
            Thread = new Thread(Run) { IsBackground = true, Name = "actual-CS-input-" + index };
            Thread.Start();
        }
        void Run()
        {
            CsDecodeReport report = default; Exception? failure = null;
            var outsideBefore = !WorldMutationGate.IsAnyEnteredByCurrentThread;
            var exact = connection!;
            var table = GameConnectionTable.Instance;
            var registered = false;
            var fullFrameHex = "";
            try
            {
                if (activeGameSocket is { } socket && ReferenceEquals(socket.Connection, exact))
                {
                    report = socket.SendInputAsync(body!, Started.Set).GetAwaiter().GetResult();
                }
                else
                {
                var session = (ISession)typeof(GameConnection).GetField("_session", BindingFlags.Instance | BindingFlags.NonPublic)!
                    .GetValue(exact)!;
                var character = exact.ActiveChar ?? throw new InvalidOperationException("CS ingress requires the canonical fixture Character");
                var world = character.ParentWorld;
                Check(ReferenceEquals(character.Connection, exact) && session.SessionId == exact.Id && exact.LastPacket == null,
                    "CS parser ingress uses the actual session/connection with an empty protocol buffer");
                var input = new PacketStream(body!) { StrictReads = true };
                var id = input.ReadBc();
                var move = MoveType.GetType((MoveTypeEnum)input.ReadByte());
                input.Read(move);
                Check(body!.Length == 36 && input.LeftBytes == 0 && id == character.ObjId && move is UnitMoveType,
                    "CS parser ingress retains the complete original self UnitMove body");
                var expected = new Vector3(move.X, move.Y, move.Z);
                var packet = new PacketStream().Write((byte)0xdd).Write((byte)1)
                    .Write((byte)0).Write((byte)0).Write((ushort)CSOffsets.CSMoveUnitPacket).Write(body!, false);
                var frame = new PacketStream().Write(packet).GetBytes();
                fullFrameHex = Convert.ToHexString(frame);
                var handler = new GameProtocolHandler();
                handler.RegisterPacket(CSOffsets.CSMoveUnitPacket, 1, typeof(CSMoveUnitPacket));
                Check(table.GetConnection(exact.Id) == null, "temporary CS ingress table key must be absent before registration");
                table.AddConnection(exact);
                registered = ReferenceEquals(table.GetConnection(exact.Id), exact);
                Check(registered, "original connection table admitted the exact CS ingress connection");

                // Do not enter the World gate for this framing probe: the real
                // Go closure can already hold it while the incomplete frame arrives.
                var before = character.Transform.World.Position;
                var hp = character.Hp;
                var activityBefore = character.LastPacketActivityTime.Ticks;
                const int firstBytes = 3;
                handler.OnReceive(session, frame, 0, firstBytes);
                var incompleteUnchanged = exact.LastPacket?.Count == firstBytes &&
                    character.Transform.World.Position == before && character.Hp == hp &&
                    character.LastPacketActivityTime.Ticks == activityBefore &&
                    !WorldMutationGate.IsAnyEnteredByCurrentThread;
                Check(incompleteUnchanged, "incomplete original CS frame buffers without Decode or World mutation");
                Started.Set();
                handler.OnReceive(session, frame, firstBytes, frame.Length - firstBytes);
                var drained = exact.LastPacket == null || exact.LastPacket.Count == 0;
                var activityAfter = character.LastPacketActivityTime.Ticks;
                Check(drained && ReferenceEquals(exact.ActiveChar, character) && ReferenceEquals(character.ParentWorld, world) &&
                    character.Transform.World.Position == expected && activityAfter > activityBefore,
                    "original parser drained the frame and Move Execute refreshed activity at the exact expected World pose");
                report = new(Environment.CurrentManagedThreadId, 0, outsideBefore,
                    !WorldMutationGate.IsAnyEnteredByCurrentThread, drained, firstBytes, frame.Length, fullFrameHex,
                    incompleteUnchanged, activityBefore, activityAfter,
                    "original GameProtocolHandler.OnReceive(ISession); fixture provisioned Character; plaintext level1; no socket/authentication/logout claim");
                }
            }
            catch (Exception error) { failure = new InvalidOperationException("CS parser ingress failed; full_frame_hex=" + fullFrameHex, error); }
            finally
            {
                try
                {
                    Check(!WorldMutationGate.IsAnyEnteredByCurrentThread, "temporary CS ingress registration cleanup runs outside the World gate");
                    if (registered)
                    {
                        Check(ReferenceEquals(table.GetConnection(exact.Id), exact), "CS ingress table identity must remain exact before cleanup");
                        Check(ReferenceEquals(table.RemoveConnection(exact.Id), exact), "CS ingress removes only its temporary connection");
                    }
                }
                catch (Exception cleanup) { failure = failure == null ? cleanup : new AggregateException(failure, cleanup); }
                Started.Set(); connection = null; body = null;
            }
            if (failure == null) Completion.TrySetResult(report); else Completion.TrySetException(failure);
        }
        public void Dispose()
        {
            if (!Thread.Join(TimeSpan.FromSeconds(5))) throw new TimeoutException("dedicated CS thread did not join");
            Started.Dispose(); connection = null; body = null;
        }
    }
    sealed class DedicatedWorldTick : IDisposable
    {
        Action<TimeSpan>? callback;
        internal readonly Thread Thread;
        internal readonly ManualResetEventSlim Started = new(false);
        internal readonly TaskCompletionSource<int> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal DedicatedWorldTick(Action<TimeSpan> callback)
        {
            this.callback = callback;
            Thread = new Thread(Run) { IsBackground = true, Name = "original-ActiveRegionTick-contender" };
            Thread.Start();
        }
        void Run()
        {
            Exception? failure = null; var threadId = Environment.CurrentManagedThreadId;
            Started.Set();
            try { callback!(TimeSpan.FromSeconds(1)); }
            catch (Exception error) { failure = error; }
            finally { callback = null; }
            if (failure == null) Completion.TrySetResult(threadId); else Completion.TrySetException(failure);
        }
        public void Dispose()
        {
            if (!Thread.Join(TimeSpan.FromSeconds(5))) throw new TimeoutException("original ActiveRegionTick contender did not join");
            Started.Dispose(); callback = null;
        }
    }
    static object MutationMethodEvidence(MethodInfo method) => new { type = method.DeclaringType!.FullName,
        method = method.ToString(), token = method.MetadataToken, mvid = method.Module.ModuleVersionId,
        il_sha256 = Convert.ToHexString(SHA256.HashData(method.GetMethodBody()!.GetILAsByteArray()!)) };
    static IEnumerable<Exception> TeardownFailureRoots(Exception error) => error is AggregateException aggregate
        ? aggregate.Flatten().InnerExceptions.SelectMany(TeardownFailureRoots) : new[] { error };
    static object TeardownError(Exception error) => new { type = error.GetType().FullName, error.Message,
        roots = TeardownFailureRoots(error).Select(e => new { type = e.GetType().FullName, e.Message }).ToArray() };
    static bool ControlledOwnerCloseError(Exception error) => TeardownFailureRoots(error).All(e =>
        e is OperationCanceledException or GoPrivateActorClosedException ||
        (e is InvalidOperationException && e.Message == "Backend owner revoked"));
    static async Task<object> RequireCleanupDispatchFailure(Task task)
    {
        Exception? failure = null;
        try { await task.WaitAsync(TimeSpan.FromSeconds(6)); } catch (Exception error) { failure = error; }
        Check(failure != null && TeardownFailureRoots(failure).All(e => e is InjectedCleanupDispatchFailure),
            "quarantine joins fault only for the one exact injected CleanupAsync dispatch rejection");
        return TeardownError(failure!);
    }
    static object VerifyControlledTeardownGoExit(Scene s)
    {
        var closed = s.Worker.Events.Where(e => e.GetProperty("kind").GetString() == "runtime_closed").ToArray();
        Check(closed.Length == 2 && closed.Select(e => e.GetProperty("normal_instance_id").GetUInt32()).Order().SequenceEqual(new uint[] { 7, 8 }),
            "controlled close produces exactly one terminal event per original assignment");
        var errors = new List<string>();
        foreach (var e in closed)
        {
            var actors = e.GetProperty("summary").GetProperty("Actors");
            Check(actors.GetProperty("Closed").GetBoolean() && actors.GetProperty("Pending").GetInt32() == 0 &&
                actors.GetProperty("Players").GetInt32() == 0 && actors.GetProperty("NPCs").GetInt32() == 0,
                "Go terminal stores contain no actors or pending births");
            if (e.TryGetProperty("error", out var value) && value.GetString() is { Length: > 0 } error)
            {
                Check((error.StartsWith("Zone runtime side 1 read: ", StringComparison.Ordinal) ||
                    error.StartsWith("Zone runtime side 2 read: ", StringComparison.Ordinal)) &&
                    !error.Contains("timeout", StringComparison.OrdinalIgnoreCase) &&
                    new[] { "EOF", "connection reset by peer", "use of closed network connection", "closed pipe", "net: closed network connection" }
                        .Any(tail => error.EndsWith(tail, StringComparison.Ordinal)),
                    "Go failure is only an EOF/reset/closed read of an explicitly closed original channel, never an arbitrary error");
                errors.Add(error);
            }
        }
        Check(errors.Count != 0 && s.Worker.ExitCode == 1, "controlled predeadline close exits Go1 with a specific transport failure");
        return new { expected_exit_code = 1, errors, closed, no_timeout_or_protocol_error_accepted = true };
    }
    static async Task RunWorldTeardownCase(Scene s, Character player, Birth birth, GoWorldDirectLifeHandle playerLife,
        PlayerInputWitness witness, GoZoneWorldCaptureSchedule schedule, bool quarantine)
    {
        var evidence = new List<object>();
        var npc = await s.World.Read(() => {
            Check(s.First.TryGetNpc(birth.Id, out var exact, out var life) && life == birth.Life, "teardown starts from the original factory life");
            return exact;
        });
        TeardownHeldSnapshot CaptureHeld()
        {
            var source = npc.GameAggroFacts?.Summary;
            return new(new(player.ObjId, npc.ObjId, Bits(player.Transform.World.Position), Bits(npc.Transform.World.Position),
                player.Hp, player.Mp, player.Breath, player.IsUnderWater, player.LastPacketActivityTime,
                Environment.CurrentManagedThreadId, Stopwatch.GetTimestamp(), s.Data.First.MutationGate!.IsEnteredByCurrentThread),
                RuntimeGameFixtures.FreeIds(s.Data.ObjectIds), ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player),
                ReferenceEquals(s.Data.First.GetUnit(npc.ObjId), npc), npc.GameActorLifeEnding, npc.GameActorLifeEnded,
                source?.AuthorityAttached == true, source?.Unsynced == true, source?.StreamId ?? 0);
        }
        var initial = await s.World.Read(CaptureHeld);
        var gate = s.Data.First.MutationGate!;
        var hold = new MutationTeardownHold(CaptureHeld);
        DedicatedCsInput? contender = null; Exception? primary = null; var armed = false;
        var revokeReturned = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        var disposeApiReturned = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        Task? revokeDrain = null, registryDispose = null;
        try
        {
            await Task.Delay(100); // Existing input interval; no skill/Go clock or RNG is changed.
            var packet = await s.World.Read(() => {
                Check(!InputHasBasic(s) && player.Hp > 0 && player.IsVisible && WorldIntegration.RelayMoveToZone == null,
                    "teardown admission precedes Basic and keeps the original local CS branch");
                var before = player.Transform.World.Position;
                var length = Vector2.Distance(witness.OriginalGoal, witness.Destination);
                var xy = Vector2.Lerp(witness.OriginalGoal, witness.Destination, .04f / length);
                var z = s.Data.First.Template.GetHeight(xy.X, xy.Y);
                var movement = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
                    Flags = MoveTypeFlags.Moving, X = xy.X, Y = xy.Y, Z = z, VelX = -300, VelY = 100,
                    DeltaMovement = [0, 0, 0], ActorFlags = 4 };
                var body = new PacketStream(); body.WriteBc(player.ObjId); body.Write((byte)MoveTypeEnum.Unit); body.Write(movement);
                var raw = body.GetBytes(); var read = new PacketStream(raw) { StrictReads = true };
                Check(read.ReadBc() == player.ObjId && read.ReadByte() == (byte)MoveTypeEnum.Unit, "teardown writer addresses the exact Player");
                var canonical = new UnitMoveType(); canonical.Read(read);
                var expected = new Vector3(canonical.X, canonical.Y, canonical.Z);
                var elapsed = (DateTime.UtcNow - player.LastPacketActivityTime).TotalSeconds;
                Check(raw.Length == 36 && read.LeftBytes == 0 && expected != before && float.IsFinite(z) && z != 0 &&
                    Vector3.Distance(before, expected) <= player.BaseMoveSpeed * player.MoveSpeedMul * elapsed,
                    "blocked real CS writer carries a distinct quantized pose within the actual fixture speed interval");
                return (raw, expected);
            });
            Check(Interlocked.CompareExchange(ref s.PendingTeardownHold, hold, null) == null, "one negative Go closure hold");
            armed = true;
            var entered = await hold.Entered.Task.WaitAsync(TimeSpan.FromSeconds(3));
            Check(!InputHasBasic(s), "gated teardown retains a Go Move before any Basic lease is admitted");
            contender = new(player.Connection, packet.raw, 0);
            Check(contender.Started.Wait(TimeSpan.FromSeconds(1)), "teardown CS competitor started outside all World gates");
            await Until(() => gate.WaitingWriters > 0 &&
                (contender.Thread.ThreadState & System.Threading.ThreadState.WaitSleepJoin) != 0 && !contender.Completion.Task.IsCompleted,
                "real CS writer waits at the held productive gate before revocation");
            var waiting = new { writers = gate.WaitingWriters, thread = contender.Thread.ManagedThreadId,
                thread_state = contender.Thread.ThreadState.ToString(), started = contender.Started.IsSet,
                done = contender.Completion.Task.IsCompleted, timestamp_ticks = Stopwatch.GetTimestamp() };
            if (quarantine) Interlocked.Exchange(ref s.CleanupRejectionsRemaining, 1);
            revokeDrain = Task.Run(async () => {
                s.First.Revoke("controlled gated teardown"); revokeReturned.TrySetResult(true);
                await s.First.DrainAsync();
            });
            await revokeReturned.Task.WaitAsync(TimeSpan.FromSeconds(3));
            registryDispose = Task.Run(async () => {
                var pending = s.Registry.DisposeAsync();
                disposeApiReturned.TrySetResult(true); // The real API's synchronous prefix and Revoke calls have returned.
                await pending;
            });
            await disposeApiReturned.Task.WaitAsync(TimeSpan.FromSeconds(3));
            var drain = s.First.DrainAsync();
            Check(s.First.Summary.Revoking && !s.First.Summary.Closed && s.Registry.IsKeyFenced(s.First.Ticket.Key) &&
                s.Registry.IsRuntimeScopeFenced(179, 7) && !drain.IsCompleted && !revokeDrain.IsCompleted && !registryDispose.IsCompleted &&
                !contender.Completion.Task.IsCompleted, "real revocation/disposal prefixes preserve fence and pending joins while World work is held");
            hold.Inspect();
            var during = await hold.Inspected.Task.WaitAsync(TimeSpan.FromSeconds(2));
            Check(during.SourceUnsynced && ReferenceEquals(gate, s.Data.First.MutationGate),
                "closed replica is Unsynced without dropping canonical authority or replacing the constructed gate");
            evidence.Add(new { phase = "revoking-held", entered, waiting, during, owner = s.First.Summary,
                CS_body_hex = Convert.ToHexString(packet.raw), CS_expected_world = Bits(packet.expected),
                revoke_call_returned = revokeReturned.Task.IsCompletedSuccessfully, dispose_API_prefix_returned = disposeApiReturned.Task.IsCompletedSuccessfully,
                drain_pending = !drain.IsCompleted, dispose_pending = !registryDispose.IsCompleted, before_release = true });
            hold.Release();
            var rejectedGoAction = await hold.Completed.Task.WaitAsync(TimeSpan.FromSeconds(3));
            var decoded = await contender.Completion.Task.WaitAsync(TimeSpan.FromSeconds(3));
            Check(decoded.LeftBytes == 0 && decoded.OutsideGateBeforeDecode && decoded.OutsideGateAfterDecode,
                "canonical Player CS Decode finishes only after release, independently of backend revocation");
            await s.World.Dispatch(() => Check(player.Transform.World.Position == packet.expected &&
                ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player), "revocation preserves canonical Player and the real CS commit"));
            if (quarantine)
            {
                var rejectedCleanup = await s.CleanupRejected.Task.WaitAsync(TimeSpan.FromSeconds(4));
                var drainFault = await RequireCleanupDispatchFailure(revokeDrain);
                var disposeFault = await RequireCleanupDispatchFailure(registryDispose);
                var quarantined = await s.World.Read(CaptureHeld);
                Check(s.CleanupRejectionCount == 1 && !s.First.Summary.Closed && s.First.Summary.Births == 1 &&
                    quarantined.NpcIndexed && quarantined.SourceAttached && quarantined.SourceUnsynced &&
                    !quarantined.NpcEnding && !quarantined.NpcEnded && quarantined.FreeIds == initial.FreeIds &&
                    s.Registry.IsKeyFenced(s.First.Ticket.Key), "pre-dispatch cleanup failure retains only owner-level quarantine, source and IDs");
                var repeatedFault = await RequireCleanupDispatchFailure(Task.Run(async () => await s.Registry.DisposeAsync()));
                Check(s.Registry.IsKeyFenced(s.First.Ticket.Key), "repeated failed Dispose cannot clear quarantine fence");
                evidence.Add(new { phase = "owner-quarantined", rejectedCleanup, drainFault, disposeFault, repeatedFault, quarantined,
                    ActorBinding_quarantine_claimed = false, Ending_claimed = false });
                Interlocked.Exchange(ref s.CleanupRejectionsRemaining, 0);
                await Task.Run(() => s.First.RepairCleanupAsync()).WaitAsync(TimeSpan.FromSeconds(6));
                await s.First.DrainAsync().WaitAsync(TimeSpan.FromSeconds(6));
                await Task.Run(async () => await s.Registry.DisposeAsync()).WaitAsync(TimeSpan.FromSeconds(6));
            }
            else
            {
                await Task.WhenAll(revokeDrain, registryDispose).WaitAsync(TimeSpan.FromSeconds(6));
                Check(s.CleanupRejectionCount == 0, "ordinary revoke did not use fault injection");
            }
            try { await schedule.DrainAsync().WaitAsync(TimeSpan.FromSeconds(6)); }
            catch (Exception error) when (s.First.Summary.Revoking && ControlledOwnerCloseError(error))
            { s.ExpectedFaults.Add(schedule); evidence.Add(new { phase = "producer-close-observed", error = TeardownError(error) }); }
            await s.Worker.WaitForExit(1, 8);
            var go = VerifyControlledTeardownGoExit(s);
            var final = await s.World.Read(CaptureHeld);
            Check(s.First.Summary.Closed && s.Second.Summary.Closed && s.First.Summary.Births == 0 &&
                !final.NpcIndexed && final.NpcEnded && !final.SourceAttached && final.PlayerIndexed &&
                !player.GameActorLifeEnded && final.FreeIds == initial.FreeIds + 1 &&
                !s.Registry.IsKeyFenced(s.First.Ticket.Key) && !s.Registry.IsRuntimeScopeFenced(179, 7) &&
                ReferenceEquals(gate, s.Data.First.MutationGate), "successful joined cleanup frees only NPC once, preserves Character and detaches the registry fence");
            await s.Registry.DisposeAsync();
            Check(await s.World.Read(() => RuntimeGameFixtures.FreeIds(s.Data.ObjectIds)) == final.FreeIds,
                "idempotent completed Dispose cannot release the same NPC ID twice");
            evidence.Add(new { phase = "joined-cleanup", final, first = s.First.Summary, second = s.Second.Summary,
                rejectedGoAction, CS = decoded, go, quarantine_repaired = quarantine });
        }
        catch (Exception error) { primary = error; throw; }
        finally
        {
            Interlocked.Exchange(ref s.CleanupRejectionsRemaining, 0);
            var withdrew = !armed || ReferenceEquals(Interlocked.CompareExchange(ref s.PendingTeardownHold, null, hold), hold);
            hold.Release(); var cleanup = new List<Exception>();
            if (!withdrew)
                try { await hold.Completed.Task.WaitAsync(TimeSpan.FromSeconds(4)); }
                catch (Exception error) { _ = hold.Completed.Task.Exception; cleanup.Add(error); }
            try { contender?.Dispose(); } catch (Exception error) { cleanup.Add(error); }
            if (withdrew || hold.Completed.Task.IsCompleted) hold.Dispose();
            Save(Path.Combine(s.Output, "world-teardown.json"), new { case_name = quarantine ? "guard-world-quarantine" : "guard-world-revoke",
                NPC_life = birth.Life, Player_life = playerLife, ticket = s.First.Ticket,
                initial, evidence, primary_error = primary?.ToString(), cleanup_errors = cleanup.Select(TeardownError).ToArray(),
                no_positive_90s_journey_repeated = true, no_manual_NPC_actions = true,
                teardown_while_gate_held_tested = true, productive_cadence_or_global_ready = false });
            if (cleanup.Count != 0)
            {
                if (primary != null) cleanup.Insert(0, primary);
                throw new AggregateException("teardown primary/hold cleanup failures", cleanup);
            }
        }
    }
    sealed class PlayerCsInputAttempt(string bodyHex, object input)
    {
        public string BodyHex { get; set; } = bodyHex;
        public object Input { get; set; } = input;
        public int[]? QuantizedWorld { get; set; }
        public bool Completed { get; set; }
        public string? Failure { get; set; }
        public int[]? WorldAfter { get; set; }
        public object? Ingress { get; set; }
    }
    static PlayerInputWitness ReadPlayerInputWitness(string path)
    {
        var bytes = File.ReadAllBytes(path);
        Check(Convert.ToHexString(SHA256.HashData(bytes)).Equals(PlayerInputRouteSha, StringComparison.OrdinalIgnoreCase),
            "Player input consumes the current separated route witness, not the historical unadmitted query");
        using var document = JsonDocument.Parse(bytes);
        var root = document.RootElement;
        Check(root.GetProperty("ConfiguredStaticSetSeparated").GetBoolean() &&
            root.GetProperty("Input").GetProperty("StaticSceneSHA").GetString() == SceneStaticSha,
            "Player input witness uses the same configured static source");
        foreach (var direction in new[] { "Forward", "Reverse" })
            Check(root.GetProperty(direction).GetArrayLength() == 22 &&
                root.GetProperty(direction).EnumerateArray().All(x => x.GetInt32() == 2),
                "all 22 corridor segments have archived separation in " + direction);
        var points = root.GetProperty("Evidence").GetProperty("Route").GetProperty("Points");
        Check(points.GetArrayLength() == 23, "current route has the expected 23 original points");
        var destination = new Vector2(points[21].GetProperty("X").GetSingle(), points[21].GetProperty("Y").GetSingle());
        var goal = new Vector2(points[22].GetProperty("X").GetSingle(), points[22].GetProperty("Y").GetSingle());
        Check(goal == new Vector2(SceneGoalX, SceneGoalY) && destination != goal,
            "input reverses only the last admitted segment from the actual scene goal");
        return new(destination, goal);
    }
    internal static GoWorldThreatLife InputWireLife(GoWorldDirectLifeHandle life) =>
        new(life.Token, life.ObjId, life.Kind, life.SnapshotSha256);
    static IEnumerable<(ActionsTcpProxy.CapturedFrame Frame, GoActorObservation Value)> InputObservations(Scene s) =>
        s.Actor.Frames.Where(f => f.Opcode == GoActorObservationProtocolWire.ObservationOpcode &&
            f.Direction == "world_to_go" && f.ObservedZoneId == s.SpatialZoneId && f.ObservedInstanceId == s.PrimaryRuntime)
        .Select(f => (f, GoActorObservationProtocolWire.DecodeObservation(Convert.FromHexString(f.Hex).AsSpan(4))));
    static IEnumerable<(ActionsTcpProxy.CapturedFrame Frame, GoZoneActionRequest Value)> InputActions(Scene s) =>
        s.Actor.Frames.Where(f => f.Opcode == GoSceneActionProtocolWire.RequestOpcode &&
            f.Direction == "go_to_world" && f.ObservedZoneId == s.SpatialZoneId && f.ObservedInstanceId == s.PrimaryRuntime)
        .Select(f => (f, GoSceneActionProtocolWire.DecodeRequest(Convert.FromHexString(f.Hex).AsSpan(4))));
    static ActionsTcpProxy.CapturedFrame? InputObservationAck(Scene s, ActionsTcpProxy.CapturedFrame frame, GoActorObservation value)
    {
        foreach (var candidate in s.Actor.Frames.Where(f => f.Opcode == GoActorObservationProtocolWire.AckOpcode &&
            f.Direction == "go_to_world" && f.GlobalObservationSequence > frame.GlobalObservationSequence))
        {
            var ack = GoActorObservationProtocolWire.DecodeAck(Convert.FromHexString(candidate.Hex).AsSpan(4));
            if (ack.Epoch == value.Epoch && ack.Endpoint == value.Endpoint && ack.Life == value.Life &&
                ack.Sequence == value.Sequence && ack.WorldStateRevision == value.WorldStateRevision &&
                ack.ObservationSha256 == GoActorDigest.Hash(Convert.FromHexString(frame.Hex).AsSpan(4))) return candidate;
        }
        return null;
    }
    static bool InputHasBasic(Scene s) => InputActions(s).Any(x => x.Value.Kind == GoZoneActionKind.UseBasicSkill);
    static bool InputMoveConfirmedBeforeStimulus(Scene s, Birth birth)
    {
        foreach (var frame in s.Actor.Frames.Where(f => f.Opcode == GoSceneActionProtocolWire.AckOpcode && f.Direction == "world_to_go"))
        {
            var ack = GoSceneActionProtocolWire.DecodeAck(Convert.FromHexString(frame.Hex).AsSpan(4));
            if (ack.Kind != GoZoneActionKind.Move || ack.Status != GoZoneActionStatus.Applied || ack.Life != InputWireLife(birth.Life)) continue;
            foreach (var sample in InputObservations(s).Where(x => x.Value.Life == ack.Life &&
                x.Value.WorldStateRevision > ack.BaselineRevision && x.Frame.GlobalObservationSequence > frame.GlobalObservationSequence))
                if (InputObservationAck(s, sample.Frame, sample.Value) != null) return true;
        }
        return false;
    }

    static async Task<CsDecodeReport> DecodeConcurrentCs(Scene s, Character player, Birth birth, byte[] body, int index)
    {
        if (index != 0)
        {
            using var input = new DedicatedCsInput(player.Connection, body, index);
            var report = await input.Completion.Task.WaitAsync(TimeSpan.FromSeconds(5));
            Check(report.OutsideGateBeforeDecode && report.OutsideGateAfterDecode && report.LeftBytes == 0,
                s.FactoryMainWorld ? "TCP sender completes after original server pose/activity confirmation; sender has no World permit" :
                "dedicated CS input enters the productive Decode without a fixture or inherited gate");
            return report;
        }

        var hold = new MutationActionHold(() => {
            Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life &&
                ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player), "held Go closure keeps the exact original lives");
            Check(!player.IsUnderWater && player.Breath > 0 && player.Hp > 0 &&
                DateTime.UtcNow - player.LastPacketActivityTime < TimeSpan.FromMinutes(2),
                "original tick contender uses a live dry Character with actual recent activity; no inactivity bypass");
            return new(player.ObjId, npc.ObjId, Bits(player.Transform.World.Position), Bits(npc.Transform.World.Position),
                player.Hp, player.Mp, player.Breath, player.IsUnderWater, player.LastPacketActivityTime,
                Environment.CurrentManagedThreadId, Stopwatch.GetTimestamp(), s.Data.First.MutationGate!.IsEnteredByCurrentThread);
        }, s.OtherWorld);
        Check(Interlocked.CompareExchange(ref s.PendingMutationHold, hold, null) == null, "one real Go closure hold at a time");
        DedicatedCsInput? contender = null; DedicatedWorldTick? tick = null; Task? queuedCapture = null;
        Exception? primaryFailure = null;
        try
        {
            var before = await hold.Entered.Task.WaitAsync(TimeSpan.FromSeconds(3));
            var inherited = await hold.ChildProbe!.WaitAsync(TimeSpan.FromSeconds(2));
            Check(!inherited.AnyGate && !inherited.FirstGate && !inherited.SecondGate && inherited.ThreadId != before.ThreadId,
                "Task.Run created inside the held gate does not inherit its physical permit");
            int? otherWorldThread = null;
            if (s.OtherWorld is { } otherWorld)
                otherWorldThread = await Task.Run(() => {
                    var threadId = Environment.CurrentManagedThreadId;
                    WorldMutationGate.Run(otherWorld, () => Check(otherWorld.MutationGate!.IsEnteredByCurrentThread &&
                        !s.Data.First.MutationGate!.IsEnteredByCurrentThread, "other constructed World remains independent while Go holds the first World"));
                    return threadId;
                }).WaitAsync(TimeSpan.FromSeconds(2));
            contender = new(player.Connection, body, index);
            Check(contender.Started.Wait(TimeSpan.FromSeconds(1)), "dedicated CS thread started before contention observation");
            var tickMethod = typeof(WorldManager).GetMethod("ActiveRegionTick", BindingFlags.NonPublic | BindingFlags.Instance)!;
            var callback = tickMethod.CreateDelegate<Action<TimeSpan>>(WorldManager.Instance);
            tick = new(callback); callback = null!;
            Check(tick.Started.Wait(TimeSpan.FromSeconds(1)), "original ActiveRegionTick contender started");
            await Until(() => s.Data.First.MutationGate!.WaitingWriters >= 2 &&
                (contender.Thread.ThreadState & System.Threading.ThreadState.WaitSleepJoin) != 0 && !contender.Completion.Task.IsCompleted &&
                (tick.Thread.ThreadState & System.Threading.ThreadState.WaitSleepJoin) != 0 && !tick.Completion.Task.IsCompleted,
                s.FactoryMainWorld ? "TCP sender and original tick remain pending while the World gate reports at least two waiting writers" :
                "started dedicated CS and original tick threads wait physically at the exact World gate");
            var contention = new { waiting_writers = s.Data.First.MutationGate!.WaitingWriters,
                contender_thread_id = contender.Thread.ManagedThreadId, contender_thread_state = contender.Thread.ThreadState.ToString(),
                contender_thread_role = s.FactoryMainWorld ? "TCP client sender waiting for observed server commit" : "original parser caller",
                server_callback_thread_id = (int?)null, scalar_waiter_count_is_identity_proof = false,
                contender_started = contender.Started.IsSet, contender_completed = contender.Completion.Task.IsCompleted,
                tick_thread_id = tick.Thread.ManagedThreadId, tick_thread_state = tick.Thread.ThreadState.ToString(),
                tick_started = tick.Started.IsSet, tick_completed = tick.Completion.Task.IsCompleted,
                owner_thread_id = before.ThreadId, other_World_thread_id = otherWorldThread, timestamp_ticks = Stopwatch.GetTimestamp() };
            queuedCapture = Task.Run(() => s.First.PumpWorldAsync(2));
            var capturePendingAtProbe = !queuedCapture.IsCompleted; // Diagnostic only; coalescing may return an older completed pump.
            hold.RequestInspection();
            var during = await hold.Inspected.Task.WaitAsync(TimeSpan.FromSeconds(2));
            Check(!contender.Completion.Task.IsCompleted, "CS cannot commit after the owner-thread intact-pose inspection and before release");
            hold.Release();
            var goCommit = await hold.Completed.Task.WaitAsync(TimeSpan.FromSeconds(3));
            var result = await contender.Completion.Task.WaitAsync(TimeSpan.FromSeconds(3));
            var tickThread = await tick.Completion.Task.WaitAsync(TimeSpan.FromSeconds(3));
            Check(result.LeftBytes == 0 && result.OutsideGateBeforeDecode && result.OutsideGateAfterDecode &&
                (s.FactoryMainWorld || result.ThreadId != before.ThreadId),
                s.FactoryMainWorld ? "actual TCP frame confirms original World commit after gate release; server callback thread ID is not measured" :
                "actual original Decode completes from a distinct thread only after productive exclusion releases");
            await queuedCapture.WaitAsync(TimeSpan.FromSeconds(5));
            var resourcesAfterTick = await s.World.Read(() => new { player.Hp, player.Mp, player.MaxHp, player.MaxMp,
                player.HpRegen, player.MpRegen, player.PersistentHpRegen, player.PersistentMpRegen, player.Breath, player.IsUnderWater,
                player.LastPacketActivityTime, world_indexed_exact = ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player) });
            Save(Path.Combine(s.Output, "world-mutation-exclusion.json"), new { before, during, contention, goCommit,
                CS = result, TaskRun_created_under_held_gate = inherited, capture_pending_at_probe = capturePendingAtProbe,
                actual_world_ids = s.AllWorlds.Select(w => w.Id).ToArray(),
                cross_World_assertions_executed = s.OtherWorld != null, historical72_cross_World_evidence_reused = s.FactoryMainWorld,
                capture_pending_is_mutex_evidence = false, concurrent_capture_joined = queuedCapture.IsCompletedSuccessfully,
                original_ActiveRegionTick = new { thread = tickThread, delta_seconds = 1,
                    explicit_controlled_invocation = true, productive_cadence_claimed = false,
                    resourcesAfterTick, methods = new[] { MutationMethodEvidence(tickMethod),
                        MutationMethodEvidence(typeof(Character).GetMethod("OnActiveRegionTick")!),
                        MutationMethodEvidence(typeof(Unit).GetMethod("OnActiveRegionTick")!),
                        MutationMethodEvidence(typeof(Character).GetMethod("RegenTick", BindingFlags.NonPublic | BindingFlags.Instance)!),
                        MutationMethodEvidence(typeof(Unit).GetMethod("RegenTick", BindingFlags.NonPublic | BindingFlags.Instance)!),
                        MutationMethodEvidence(typeof(Character).GetMethod("BreathTick", BindingFlags.NonPublic | BindingFlags.Instance)!) } },
                ingress_methods = new[] { MutationMethodEvidence(typeof(GamePacket).GetMethod("Decode")!),
                    MutationMethodEvidence(typeof(CSMoveUnitPacket).GetMethod("Read")!),
                    MutationMethodEvidence(typeof(CSMoveUnitPacket).GetMethod("Execute")!),
                    MutationMethodEvidence(typeof(WorldMutationGate).GetMethod("Run", new[] { typeof(WorldInstance), typeof(Action) })!) },
                fixture_thread_or_queue_created = false, productive_gate = true,
                actual_Go_digest_read_intercepted = false, no_manual_NPC_actions = true });
            return result;
        }
        catch (Exception error) { primaryFailure = error; throw; }
        finally
        {
            var withdrewBeforeSelection = ReferenceEquals(Interlocked.CompareExchange(ref s.PendingMutationHold, null, hold), hold);
            hold.Release();
            // Never join a competitor or an owner continuation while holding a World gate.
            var cleanup = new List<Exception>();
            if (!withdrewBeforeSelection)
                try { await hold.Completed.Task.WaitAsync(TimeSpan.FromSeconds(4)); }
                catch (Exception error) { _ = hold.Completed.Task.Exception; cleanup.Add(error); }
            try { contender?.Dispose(); } catch (Exception error) { cleanup.Add(error); }
            try { tick?.Dispose(); } catch (Exception error) { cleanup.Add(error); }
            // If a selected callback did not terminate, do not dispose the events
            // or its capture underneath it. This is a bounded failed run, never continuation/acceptance.
            if (withdrewBeforeSelection || hold.Completed.Task.IsCompleted) hold.Dispose();
            if (cleanup.Count != 0)
            {
                if (primaryFailure != null) cleanup.Insert(0, primaryFailure);
                throw new AggregateException("mutation exclusion primary/cleanup failures", cleanup);
            }
        }
    }

    static async Task<Vector3> MoveScenePlayerInputWithMutationGate(Scene s, Character player, Birth birth,
        PlayerInputWitness witness, List<object> steps)
    {
        var prior = await s.World.Read(() => player.Transform.World.Position);
        Check(new Vector2(prior.X, prior.Y) == witness.OriginalGoal, "concurrent CS input starts at the real witness endpoint");
        var segment = witness.Destination - witness.OriginalGoal;
        var progress = 0f; var previousTick = Stopwatch.GetTimestamp();
        for (var index = 0; index < 128 && progress < 1; index++)
        {
            // TCP work consumes this start-to-start interval; never accumulate missed deadlines.
            var remainingSeconds = .1 - (double)(Stopwatch.GetTimestamp() - previousTick) / Stopwatch.Frequency;
            if (remainingSeconds > 0)
                await Task.Delay(TimeSpan.FromMilliseconds(Math.Ceiling(remainingSeconds * 1000)));
            PlayerCsInputAttempt? attempt = null;
            var prepared = await s.World.Read(() => {
                Check(s.Data.First.MutationGate!.IsEnteredByCurrentThread, "CS preparation uses the productive World gate, no fixture thread");
                var now = Stopwatch.GetTimestamp(); var elapsed = (double)(now - previousTick) / Stopwatch.Frequency;
                var precheck = new {
                    NoBasicRequest = !InputHasBasic(s), Hp = player.Hp, player.IsVisible, player.DisabledSetPosition,
                    ParentIsNull = player.Transform.Parent == null, StickyParentIsNull = player.Transform.StickyParent == null,
                    BondingIsNull = player.Bonding == null, ActiveCharExact = ReferenceEquals(player.Connection.ActiveChar, player),
                    WorldIndexExact = ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player)
                };
                attempt = new("", new { index, world_before = Bits(prior), elapsed_seconds = elapsed, timestamp_ticks = now, Precheck = precheck });
                steps.Add(attempt);
                try
                {
                Check(precheck.NoBasicRequest && precheck.Hp > 0 && precheck.IsVisible && !precheck.DisabledSetPosition &&
                    precheck.ParentIsNull && precheck.StickyParentIsNull && precheck.BondingIsNull &&
                    precheck.ActiveCharExact && precheck.WorldIndexExact,
                    "concurrent CS input keeps the exact live unparented Player before any Basic");
                Check(s.First.TryGetNpc(birth.Id, out var npc, out var npcLife) && npcLife == birth.Life, "concurrent input preserves NPC life");
                Check(WorldIntegration.RelayMoveToZone == null, "this private CS cohort uses the original local branch, never a fake relay");
                var baseSpeed = player.BaseMoveSpeed; var multiplier = player.MoveSpeedMul; var speed = baseSpeed * multiplier;
                Check(float.IsFinite(baseSpeed) && baseSpeed > 0 && float.IsFinite(multiplier) && multiplier > 0 &&
                    float.IsFinite(speed) && speed > 0, "actual Player speed getters are finite and positive without fallback");
                var nextProgress = MathF.Min(1, progress + MathF.Min(.075f, speed * .06f) / segment.Length());
                var xy = Vector2.Lerp(witness.OriginalGoal, witness.Destination, nextProgress);
                var z = s.Data.First.Template.GetHeight(xy.X, xy.Y);
                Check(float.IsFinite(z) && z != 0, "concurrent input uses the original bilinear World surface");
                var velocity = Vector2.Normalize(segment) * MathF.Min(.5f, speed * .5f);
                var movement = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
                    Flags = MoveTypeFlags.Moving, X = xy.X, Y = xy.Y, Z = z,
                    VelX = (short)MathF.Round(velocity.X * 1000), VelY = (short)MathF.Round(velocity.Y * 1000), VelZ = 0,
                    DeltaMovement = [0, 0, 0], Stance = (AAEmu.Game.Models.Game.Models.GameStanceType)0, Alertness = 0, ActorFlags = 4 };
                var stream = new PacketStream(); stream.WriteBc(player.ObjId); stream.Write((byte)MoveTypeEnum.Unit); stream.Write(movement);
                var raw = stream.GetBytes(); attempt.BodyHex = Convert.ToHexString(raw);
                var reader = new PacketStream(raw) { StrictReads = true };
                Check(reader.ReadBc() == player.ObjId && reader.ReadByte() == (byte)MoveTypeEnum.Unit, "concurrent CS body addresses the exact Player");
                var canonical = new UnitMoveType(); canonical.Read(reader);
                var expected = new Vector3(canonical.X, canonical.Y, canonical.Z); attempt.QuantizedWorld = Bits(expected);
                Check(reader.LeftBytes == 0 && Vector3.Distance(prior, expected) <= speed * elapsed, "unchanged strict XYZ speed bound holds before the concurrent CS decode");
                attempt.Input = new { index, timestamp_ticks = now, elapsed_seconds = elapsed, base_speed = baseSpeed,
                    multiplier, effective_speed = speed,
                    world_before = Bits(prior), npc_before = Bits(npc.Transform.World.Position), expected_world = Bits(expected),
                    Precheck = precheck, productive_gate_preparation = true, actual_handler_branch = s.FactoryMainWorld ?
                        "original GameNetwork socket OnReceive/Decode; server callback thread not measured; no relay delegate installed" :
                        "original CS Decode on a dedicated thread; no relay delegate installed",
                    fixture_speed_bound_only = true, original_bilinear_height = z };
                    return (raw, expected, nextProgress, now);
                }
                catch (Exception error) { attempt.Failure = error.ToString(); throw; }
                finally { attempt.WorldAfter = Bits(player.Transform.World.Position); }
            });
            try
            {
                var decoded = await DecodeConcurrentCs(s, player, birth, prepared.raw, index);
                attempt!.Ingress = decoded;
                await s.World.Dispatch(() => {
                    Check(decoded.LeftBytes == 0 && player.Transform.World.Position == prepared.expected,
                        "productive-gated CS Decode commits the exact original quantized Player pose");
                    attempt!.Completed = true; attempt.WorldAfter = Bits(player.Transform.World.Position);
                });
                prior = prepared.expected; progress = prepared.nextProgress; previousTick = prepared.now;
            }
            catch (Exception error) { attempt!.Failure = error.ToString(); throw; }
        }
        Check(progress == 1 && steps.Count <= 128, "concurrent Player input reaches the same admitted segment endpoint");
        var stopRaw = await s.World.Read(() => {
            var stop = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
                Flags = MoveTypeFlags.Stopping, X = prior.X, Y = prior.Y, Z = prior.Z, DeltaMovement = [0, 0, 0], ActorFlags = 4 };
            var stream = new PacketStream(); stream.WriteBc(player.ObjId); stream.Write((byte)MoveTypeEnum.Unit); stream.Write(stop);
            return stream.GetBytes();
        });
        var stopped = await DecodeConcurrentCs(s, player, birth, stopRaw, 128);
        await s.World.Dispatch(() => {
            Check(stopped.LeftBytes == 0 && player.Transform.World.Position == prior && player.Hp > 0, "dedicated CS Stop preserves final live Player pose before Basic");
            steps.Add(new PlayerCsInputAttempt(Convert.ToHexString(stopRaw), new { stopping = true, dedicated_thread = stopped.ThreadId }) {
                Completed = true, WorldAfter = Bits(prior), Ingress = stopped });
        });
        return prior;
    }

    // A bounded sequence of real CS packet bodies, not a second movement handler.
    // The fixture budget uses actual getters; the published handler itself has no speed bound.
    static async Task<Vector3> MoveScenePlayerInput(Scene s, Character player, Birth birth,
        PlayerInputWitness witness, List<object> steps)
    {
        if (s.WorldMutations) return await MoveScenePlayerInputWithMutationGate(s, player, birth, witness, steps);
        var prior = await s.World.Read(() => player.Transform.World.Position);
        Check(new Vector2(prior.X, prior.Y) == witness.OriginalGoal, "Player still starts at the witness endpoint before CS input");
        var segment = witness.Destination - witness.OriginalGoal;
        var progress = 0f;
        var previousTick = Stopwatch.GetTimestamp();
        for (var index = 0; index < 128 && progress < 1; index++)
        {
            await Task.Delay(100);
            var next = await s.World.Read(() => {
                var now = Stopwatch.GetTimestamp();
                var elapsed = (double)(now - previousTick) / Stopwatch.Frequency;
                var attempt = new PlayerCsInputAttempt("", new { index, world_before = Bits(prior), elapsed_seconds = elapsed, timestamp_ticks = now });
                steps.Add(attempt); // Admission failures and partially applied Decode attempts both remain observable.
                try
                {
                    Check(!InputHasBasic(s), "bounded Player input finishes during chasing, before any Basic request");
                    Check(player.Hp == 1000 && player.IsVisible && !player.DisabledSetPosition &&
                        player.Transform.Parent == null && player.Transform.StickyParent == null && player.Bonding == null &&
                        ReferenceEquals(player.Connection.ActiveChar, player) && ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player),
                        "CS input uses the exact live unparented Character and its actual GameConnection");
                    Check(s.First.TryGetNpc(birth.Id, out var npc, out var npcLife) && npcLife == birth.Life,
                        "Player input never replaces the original NPC life");
                    var npcBefore = npc.Transform.World.Position;
                    var baseSpeed = player.BaseMoveSpeed; var mul = player.MoveSpeedMul; var speed = baseSpeed * mul;
                    attempt.Input = new { index, world_before = Bits(prior), base_speed = baseSpeed, multiplier = mul,
                        effective_speed = speed, elapsed_seconds = elapsed, timestamp_ticks = now };
                    Check(float.IsFinite(baseSpeed) && baseSpeed > 0 && float.IsFinite(mul) && mul > 0 &&
                        float.IsFinite(speed) && speed > 0, "actual Player movement getters must be finite and positive; no fallback speed");
                    var advance = MathF.Min(.075f, speed * .06f) / segment.Length();
                    var nextProgress = MathF.Min(1, progress + advance);
                    var xy = Vector2.Lerp(witness.OriginalGoal, witness.Destination, nextProgress);
                    var placementZ = s.Data.First.Template.GeoData.GetHeight(new Vector3(xy, 0));
                    var z = s.Data.First.Template.GetHeight(xy.X, xy.Y);
                    var branch = WorldIntegration.ZoneAuthority && WorldIntegration.RelayMoveToZone != null;
                    attempt.Input = new { index, world_before = Bits(prior), npc_before = Bits(npcBefore),
                        candidate_XY = new[] { xy.X, xy.Y }, placement_height = placementZ, original_bilinear_height = z,
                        height_policy = "original WorldTemplate.GetHeight bilinear for Player input only; no Go/Native height equivalence",
                        base_speed = baseSpeed, multiplier = mul, effective_speed = speed, elapsed_seconds = elapsed,
                        xyz_budget = speed * elapsed, fixture_speed_bound_only = true, ZoneAuthority = WorldIntegration.ZoneAuthority,
                        relay_delegate_installed = WorldIntegration.RelayMoveToZone != null,
                        actual_handler_branch = branch ? "ZoneAuthority relay branch with local Transform update" : "original local branch; no relay delegate installed",
                        packet_type = CSOffsets.CSMoveUnitPacket, level = 1, timestamp_ticks = now };
                    Check(float.IsFinite(z) && z != 0, "every CS input step samples the original bilinear World surface");
                    var velocity = Vector2.Normalize(segment) * MathF.Min(.5f, speed * .5f);
                    var movement = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
                        Flags = MoveTypeFlags.Moving, X = xy.X, Y = xy.Y, Z = z,
                        VelX = (short)MathF.Round(velocity.X * 1000), VelY = (short)MathF.Round(velocity.Y * 1000), VelZ = 0,
                        DeltaMovement = [0, 0, 0], Stance = (AAEmu.Game.Models.Game.Models.GameStanceType)0,
                        Alertness = (MoveTypeAlertness)0, ActorFlags = 4 };
                    var body = new PacketStream(); body.WriteBc(player.ObjId); body.Write((byte)MoveTypeEnum.Unit); body.Write(movement);
                    var raw = body.GetBytes(); attempt.BodyHex = Convert.ToHexString(raw);
                    var decoded = new PacketStream(raw) { StrictReads = true };
                    Check(decoded.ReadBc() == player.ObjId && decoded.ReadByte() == (byte)MoveTypeEnum.Unit, "real CS header addresses only the Player");
                    var canonical = new UnitMoveType(); canonical.Read(decoded);
                    Check(decoded.LeftBytes == 0, "original UnitMoveType reader consumes the complete CS movement body");
                    var expected = new Vector3(canonical.X, canonical.Y, canonical.Z);
                    attempt.QuantizedWorld = Bits(expected);
                    Check(Vector3.Distance(prior, expected) <= speed * elapsed,
                        "quantized XYZ step fits actual Player speed times observed interval; this is only a fixture bound");
                    var input = new PacketStream(raw) { StrictReads = true };
                    new CSMoveUnitPacket { Connection = player.Connection }.Decode(input);
                    Check(input.LeftBytes == 0 && player.Transform.World.Position == expected,
                        "published CSMoveUnitPacket.Decode executes once and writes the original quantized World pose");
                    Check(npc.Transform.World.Position == npcBefore, "executing Player CS input does not write NPC Transform");
                    attempt.Completed = true;
                    previousTick = now; progress = nextProgress; return expected;
                }
                catch (Exception error) { attempt.Failure = error.ToString(); throw; }
                finally { attempt.WorldAfter = Bits(player.Transform.World.Position); }
            });
            prior = next;
        }
        Check(progress == 1 && steps.Count <= 128, "Player input reaches point21 within its bounded packet sequence");
        await s.World.Dispatch(() => {
            var stop = new UnitMoveType { Type = MoveTypeEnum.Unit, Time = unchecked((uint)Environment.TickCount64),
                Flags = MoveTypeFlags.Stopping, X = prior.X, Y = prior.Y, Z = prior.Z,
                DeltaMovement = [0, 0, 0], ActorFlags = 4 };
            var body = new PacketStream(); body.WriteBc(player.ObjId); body.Write((byte)MoveTypeEnum.Unit); body.Write(stop);
            var raw = body.GetBytes(); var input = new PacketStream(raw) { StrictReads = true };
            var attempt = new PlayerCsInputAttempt(Convert.ToHexString(raw), new { stopping = true, world_before = Bits(prior), timestamp_ticks = Stopwatch.GetTimestamp() });
            steps.Add(attempt);
            try
            {
                new CSMoveUnitPacket { Connection = player.Connection }.Decode(input);
                Check(input.LeftBytes == 0 && player.Transform.World.Position == prior && player.Hp == 1000,
                    "real stopping packet preserves the live Player's final canonical pose");
                attempt.Completed = true;
            }
            catch (Exception error) { attempt.Failure = error.ToString(); throw; }
            finally { attempt.WorldAfter = Bits(player.Transform.World.Position); }
        });
        return prior;
    }
    static object VerifyPlayerInputCausality(Scene s, Birth birth, GoWorldDirectLifeHandle playerLife,
        GoActorObservation changedPlayer, ActionsTcpProxy.CapturedFrame changedAck)
    {
        var npcLife = InputWireLife(birth.Life); var observations = InputObservations(s).ToArray();
        var requests = InputActions(s).ToArray();
        var move = requests.FirstOrDefault(x => x.Value.Kind == GoZoneActionKind.Move && (x.Value.Move.Flags & 2) != 0 && x.Value.Life == npcLife &&
            x.Frame.GlobalObservationSequence > changedAck.GlobalObservationSequence && observations.Any(n => n.Value.Life == npcLife &&
                n.Value.WorldStateRevision == x.Value.BaselineRevision && n.Frame.GlobalObservationSequence > changedAck.GlobalObservationSequence &&
                InputObservationAck(s, n.Frame, n.Value) is { } ack && ack.GlobalObservationSequence < x.Frame.GlobalObservationSequence));
        Check(move.Value.Sequence != 0, "NPC emits a Move using a fresh confirmed NPC H4 after the changed Player H4 ACK");
        Check(!requests.Any(x => x.Value.Kind == GoZoneActionKind.UseBasicSkill &&
            x.Frame.GlobalObservationSequence <= move.Frame.GlobalObservationSequence),
            "no Basic request precedes or intervenes before the first fresh NPC Move after the Player change");
        var npcSample = observations.First(n => n.Value.Life == npcLife && n.Value.WorldStateRevision == move.Value.BaselineRevision);
        Check(move.Value.BaselineDigest == GoSceneActionProtocolWire.ActorBaselineDigest(npcSample.Value.Epoch,
            npcSample.Value.Endpoint, npcLife, npcSample.Value.WorldStateRevision, npcSample.Value.Value),
            "Move digest covers only its actual NPC baseline; no Player digest is attributed to Move");
        var applied = s.Actor.Frames.Where(f => f.Opcode == GoSceneActionProtocolWire.AckOpcode && f.Direction == "world_to_go")
            .Select(f => (Frame: f, Value: GoSceneActionProtocolWire.DecodeAck(Convert.FromHexString(f.Hex).AsSpan(4))))
            .Where(x => x.Value.Kind == GoZoneActionKind.UseBasicSkill && x.Value.Status == GoZoneActionStatus.Applied).ToArray();
        var skill = requests.FirstOrDefault(x => x.Value.Kind == GoZoneActionKind.UseBasicSkill && x.Value.Life == npcLife &&
            x.Frame.GlobalObservationSequence > changedAck.GlobalObservationSequence && x.Value.Target.Token == playerLife.Token &&
            x.Value.Target.ObjId == playerLife.ObjId && x.Value.Target.ObservationRevision >= changedPlayer.WorldStateRevision &&
            applied.Any(a => a.Value.Sequence == x.Value.Sequence && a.Value.Life == x.Value.Life &&
                a.Value.RequestSha256 == GoActorDigest.Hash(Convert.FromHexString(x.Frame.Hex).AsSpan(4))));
        Check(skill.Value.Sequence != 0, "Basic uses the same exact Player life with an observation at or after its changed destination");
        var targetSample = observations.First(n => n.Value.Life == InputWireLife(playerLife) && n.Value.WorldStateRevision == skill.Value.Target.ObservationRevision);
        var casterSample = observations.First(n => n.Value.Life == npcLife && n.Value.WorldStateRevision == skill.Value.BaselineRevision);
        Check(targetSample.Value.Value.WorldPosition == changedPlayer.Value.WorldPosition,
            "Basic's confirmed target baseline contains the new Player destination");
        var npcDigest = GoSceneActionProtocolWire.ActorBaselineDigest(casterSample.Value.Epoch, casterSample.Value.Endpoint,
            npcLife, casterSample.Value.WorldStateRevision, casterSample.Value.Value);
        var targetDigest = GoSceneActionProtocolWire.ActorBaselineDigest(targetSample.Value.Epoch, targetSample.Value.Endpoint,
            targetSample.Value.Life, targetSample.Value.WorldStateRevision, targetSample.Value.Value);
        Check(skill.Value.BaselineDigest == GoSceneActionProtocolWire.PairBaselineDigest(npcDigest, targetDigest),
            "Basic pair digest is reconstructed from the actual changed Player and NPC H4 bytes");
        return new { changed_Player_observation = changedPlayer, Player_ACK_global_sequence = changedAck.GlobalObservationSequence,
            fresh_NPC_observation = npcSample.Value, first_fresh_Move = move.Value, Move_global_sequence = move.Frame.GlobalObservationSequence,
            Basic = skill.Value, Basic_global_sequence = skill.Frame.GlobalObservationSequence, target_H4 = targetSample.Value,
            inference = "runtime_scene.go:364 compares the existing route goal XY with the current Player H4; changed XY requires plan before the next chase Move",
            replan_event_instrumented = false, distinct_route_direction_claimed = false, Move_includes_Player_baseline = false };
    }
    static object WholeJourneyConfiguration() => new {
        policy = "world-basic2-front-guard8172-lab-v1", basic_skill_id = 2, basic_max_range = 4, max_route_distance = 100,
        navigation = new {
            netmission = new { path = "/guard-assets/game/worlds/main_world/paths/061_058/netmission0.bai", sha256 = "a7c645b249fc4ed637923cbe2c79cc21d0026e257ef6590c301bb9e7aff44fca" },
            vertices = new { path = "/guard-assets/game/worlds/main_world/paths/061_058/vertsmission0.bai", sha256 = "85fed777559c5481bfb02ac6119dfe3f4cd5f23246325d807305862a73f8e2a6" },
            terrain = new { path = "/guard-assets/game/worlds/main_world/cells/015_014/client/terrain/heightmap.dat", sha256 = "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5" },
            models = new { path = "/movement.zgpack", sha256 = "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61" },
            path_block = new[] { 61, 58 }, terrain_cell = new[] { 15, 14 },
            goals = new[] { new { spawner_id = 100200, X = SceneGoalX, Y = SceneGoalY } }
        },
        static_source = new { path = "/guard-static.json", sha256 = SceneStaticSha },
        static_spec = new { SHA256 = SceneStaticSha, Records = 580, Parts = 1024,
            WorldMin = new { X = 15360, Y = 14336 }, WorldMax = new { X = 16384, Y = 15360 } }
    };

    // The same original Character constructor and initializers used by the
    // accepted fixture, without its historical hardcoded Scope129 preparation.
    // No Unit override, fake handoff relay, StateWorld or private zone write.
    static void InitialVisibleScenePlayer(WorldInstance world, OriginalGameFixtures.PacketCapture packets, out Character player,
        bool playerInputSurface = false, GameConnection? socketConnection = null,
        Action<GameConnection, Character>? inspectPrepared = null)
    {
        player = new Character(new UnitCustomModelParams()) {
            ObjId = 1698, Id = 0x87654321, Name = "Jugador scene179", Level = 55, Hp = 1000, Mp = 500
        };
        player.Skills = new CharacterSkills(player); player.Abilities = new CharacterAbilities(player);
        player.VisualOptions = new CharacterVisualOptions(); player.Appellations = new CharacterAppellations(player);
        player.Buffs = new Buffs(player); player.Connection = socketConnection ?? new GameConnection(packets) { ActiveChar = player };
        if (socketConnection != null)
        {
            socketConnection.ActiveChar = player;
            player.AccountId = ToolSocketIngress.Account; player.Created = DateTime.UtcNow;
            player.FactionName = ""; // Original CharacterManager creation uses the empty custom-faction name.
            player.Craft = new CharacterCraft(player);
            player.Slots = Enumerable.Range(0, Character.MaxActionSlots).Select(_ => new ActionSlot()).ToArray();
            // The original persistent item timer visits these containers. Use
            // the real creation constructor, with the original SQL defaults
            // for this explicit empty preauthenticated inventory fixture.
            player.NumInventorySlots = 50; player.NumBankSlots = 50;
            player.Inventory = new Inventory(player);
        }
        player.Faction = FactionManager.Instance.GetFaction(FactionsEnum.HaranyaAlliance)
            ?? throw new InvalidOperationException("original faction149 required");
        player.OriginFaction = player.Faction;
        Check(player.Transform.ZoneId == 0, "new original Character starts without a prior zone handoff");
        player.ParentWorld = world;
        var z = playerInputSurface ? world.Template.GetHeight(SceneGoalX, SceneGoalY) :
            world.Template.GeoData.GetHeight(new Vector3(SceneGoalX, SceneGoalY, 0));
        Check(float.IsFinite(z) && z != 0, "Player gate goal height comes from original terrain");
        player.Transform.Local.SetPosition(SceneGoalX, SceneGoalY, z);
        player.Transform.ZoneId = 179;
        if (socketConnection != null) Check(socketConnection.PrepareBackendCharacterSession(player),
            "original backend preparation selects the exact owner before Character publication");
        if (socketConnection != null) inspectPrepared?.Invoke(socketConnection, player);
        world.AddObject(player); player.Show();
        if (socketConnection != null) socketConnection.NotifyBackendCharacterSpawned();
        Check(ReferenceEquals(world.GetUnit(player.ObjId), player) && player.IsVisible &&
            player.ParentWorld.Id == world.Id && player.Transform.InstanceId == world.Id && player.Transform.ZoneId == 179,
            "original AddObject/Show index visible Character in the actual World179 instance");
    }

    readonly record struct RoutingFixture(OriginalGameFixtures.PacketCapture Sink, ZoneConnection Native,
        uint AliasZone, ulong AliasGeneration, string? PriorFallback);
    readonly record struct BirthRoutingObservation(uint ObjId, bool CreationIdQuery, bool Indexed,
        bool RuntimeFenceQuery, int? DestinationZone, uint? DestinationCopy, int BodyBytes, string BodySha256, long TimestampTicks);

    static RoutingFixture InstallRoutingFixture(Scene s, List<object> evidence)
    {
        var packets = new OriginalGameFixtures.PacketCapture();
        ZoneConnection? native = null;
        var prior = Environment.GetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK");
        try
        {
            Check(ZoneSession.Instance.Get(packets.SessionId) == null, "simulated native sink session id is free; no live peer is replaced");
            Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", "1");
            native = new(packets) { ZoneId = 179, InstanceId = 0, State = ZoneConnectionState.ZoneLoaded,
                JoinedAtUtc = DateTime.UtcNow, LoadedAtUtc = DateTime.UtcNow };
            ZoneSession.Instance.Add(native); ZoneSession.Instance.IndexByZoneId(native);
            Check(ReferenceEquals(ZoneSession.Instance.GetByZoneInstance(179, 0), native), "original normal registry contains the declared simulated Loaded0 sink");
            Check(s.Registry.IsLegacyKeyFenced(new(179, 0)) && !native.AllowsLegacyMutation,
                "Native Join0 aliases actual MainWorld7 and is fenced by the live Go7 reservation");
            Check(PlayerEnterService.ForZoneInstance(179, 0) == null && PlayerEnterService.ForZoneInstanceOrZone(179, 0) == null &&
                PlayerEnterService.ForZoneId(179) == null && PlayerEnterService.PrimaryZone() == null,
                "Loaded does not allow the fenced Native0 alias through legacy destination helpers");
            Check(!PlayerEnterService.JoinedZones().Any(), "Joined Go peers and Loaded alias0 are excluded from legacy joined fanout");
            evidence.Add(new { phase = "simulated-Native0-fenced", main_world_runtime = s.Data.Worlds.MainWorld.Id,
                session = native.Id, native.ZoneId, native.InstanceId, native.State, native.AllowsLegacyMutation,
                native_server_executed = false, explicit_Loaded_sink_only = true });
            Reject<InvalidOperationException>(() => s.Registry.Reserve(new(179, 0), s.Data.First,
                new(179, 0, 7, 7, 179, 7), s.World.Dispatch, new(Capacity: 2, MaxRows: 8)),
                "an active Go179/runtime7 cannot acquire a second owner via Join0");
            Check(!s.Registry.IsKeyFenced(new(179, 0)) && s.Registry.IsLegacyKeyFenced(new(179, 0)),
                "rejected alias reservation changes no logical key; inherited runtime fence remains");
            Check(ZoneSession.Instance.RemoveExact(native), "remove the exact Native0 sink before reusing its session id");
            var other = s.Data.First.Template.ZoneKeys.Where(z => z > 0 && z != 179 &&
                s.Data.First.Template.XmlWorldZones.ContainsKey(z)).OrderBy(z => z).First();
            Check(ReferenceEquals(WorldIntegration.ResolveWorldForZone(other, 0), s.Data.First),
                "second real XML ZoneKey Join0 resolves through the original resolver to actual MainWorld7");
            native = new(packets) { ZoneId = other, InstanceId = 7, State = ZoneConnectionState.ZoneLoaded,
                JoinedAtUtc = DateTime.UtcNow, LoadedAtUtc = DateTime.UtcNow };
            ZoneSession.Instance.Add(native); ZoneSession.Instance.IndexByZoneId(native);
            Check(native.AllowsLegacyMutation, "unreserved real-zone Native7 is initially permitted");
            const uint populationMetadataId = 0x00fffe;
            native.Units.RegisterWithId(populationMetadataId, []); // Count-only metadata: no allocator, Unit or gameplay packet.
            Check(native.Units.Count == 1, "count-only native population metadata is present");
            Reject<InvalidOperationException>(() => s.Registry.Reserve(new(other, 0), s.Data.First,
                new(other, 0, 7, 7, other, 7), s.World.Dispatch, new(Capacity: 2, MaxRows: 8)),
                "native positive-copy population prevents appropriating its actual World via Join0");
            Check(!s.Registry.IsKeyFenced(new(other, 0)) && native.Units.TryRemove(populationMetadataId) && native.Units.Count == 0,
                "population rejection creates no reservation and count-only metadata is removed without ID release");
            var alias = s.Registry.Reserve(new(other, 0), s.Data.First, new(other, 0, 7, 7, other, 7),
                s.World.Dispatch, new(Capacity: 2, MaxRows: 8));
            Check(s.Registry.IsRuntimeScopeFenced(other, 7) && !s.Registry.IsRuntimeScopeFenced(other, 8) &&
                s.Registry.IsLegacyKeyFenced(new(other, 0)), "unbound Join0 reservation fences only its declared real runtime and spatial zone");
            ZoneSession.Instance.IndexByZoneId(native); // Existing original notification sees the new alias fence.
            Check(!native.AllowsLegacyMutation && PlayerEnterService.ForZoneInstance(other, 7) == null &&
                !PlayerEnterService.JoinedZones().Contains(native), "fenced unselected positive-copy sink is excluded regardless of its simulated Loaded state");
            evidence.Add(new { phase = "real-zone-alias-population-guard", real_XML_zone = other, native_positive_copy = 7,
                count_only_metadata_id = populationMetadataId, no_Game_Unit_created = true, no_ID_allocated_or_released = true,
                alias_key = alias.Key, alias.Generation, actual_runtime = 7, fenced_Runtime8 = false,
                fake_Close_has_no_network_or_StateClosed_claim = true });
            Check(ZoneSession.Instance.RemoveExact(native), "remove exact other-zone sink before the positive Native9 control");
            var joinedZone = s.Data.First.Template.ZoneKeys.Where(z => z > 0 && z != 179 && z != other &&
                s.Data.First.Template.XmlWorldZones.ContainsKey(z)).OrderBy(z => z).First();
            native = new(packets) { ZoneId = joinedZone, InstanceId = 9, State = ZoneConnectionState.Joined,
                JoinedAtUtc = DateTime.UtcNow };
            ZoneSession.Instance.Add(native); ZoneSession.Instance.IndexByZoneId(native);
            Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", "0");
            Check(PlayerEnterService.ForZoneOrPrimary(joinedZone) == null &&
                PlayerEnterService.ForZoneOrPrimary(joinedZone, allowJoined: true) == null &&
                ReferenceEquals(PlayerEnterService.ForZoneOrPrimary(joinedZone, allowJoined: true, preferJoined: true), native),
                "env0 keeps default consumers Loaded-only while explicit preferJoined preserves the original Joined consumer");
            Check(PlayerEnterService.ForZoneOrPrimary(179, allowJoined: true, preferJoined: true) == null,
                "a default Go fence also wins when a consumer explicitly prefers Joined");
            Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", "1");
            Check(PlayerEnterService.ForZoneOrPrimary(joinedZone) == null &&
                ReferenceEquals(PlayerEnterService.ForZoneOrPrimary(joinedZone, allowJoined: true), native),
                "env1 alone does not make default consumers Joined-ready; allowJoined explicitly enables only their fallback");
            evidence.Add(new { phase = "simulated-Joined9-legacy-compatibility", real_XML_zone = joinedZone,
                native.InstanceId, native.State, no_Loaded_or_native_gameplay_claim = true,
                env0_default_null = true, env0_preferJoined_control_allowed = true,
                env1_allowJoined_fallback_control_allowed = true });
            Check(ZoneSession.Instance.RemoveExact(native), "remove exact Joined-only control before the Loaded9 sink");
            native = new(packets) { ZoneId = 179, InstanceId = 9, State = ZoneConnectionState.ZoneLoaded,
                JoinedAtUtc = DateTime.UtcNow, LoadedAtUtc = DateTime.UtcNow };
            ZoneSession.Instance.Add(native); ZoneSession.Instance.IndexByZoneId(native);
            Check(native.AllowsLegacyMutation && !s.Registry.IsLegacyKeyFenced(new(179, 9)),
                "unselected simulated Native9 is an allowed routing control, not a fabricated World instance");
            return new(packets, native, other, alias.Generation, prior);
        }
        catch
        {
            if (native != null) ZoneSession.Instance.RemoveExact(native);
            Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", prior);
            throw;
        }
    }

    static object CheckRouting(Scene s, RoutingFixture f, Character player, uint? npcId, string phase)
    {
        Check(Environment.GetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK") == "1", "routing regression explicitly tempts primary fallback");
        Check(ReferenceEquals(PlayerEnterService.PrimaryZone(), f.Native) && ReferenceEquals(PlayerEnterService.AnyJoinedZone(), f.Native) &&
            ReferenceEquals(PlayerEnterService.ForZoneInstance(179, 9), f.Native) &&
            ReferenceEquals(PlayerEnterService.ForZoneInstanceOrZone(179, 9), f.Native), "simulated Native9 remains a viable explicitly addressed destination");
        Check(PlayerEnterService.ForZoneId(179) == null && PlayerEnterService.ForJoinedZoneId(179) == null &&
            PlayerEnterService.ForZoneOrPrimary(179) == null &&
            PlayerEnterService.ForZoneOrPrimary(179, allowJoined: true, preferJoined: true) == null,
            "default MainWorld7 Go ownership forbids erasing scope through zone-only or primary helpers");
        Check(PlayerEnterService.IsUnitRuntimeScopeFenced(player.ObjId) && PlayerEnterService.ForCharacter(player.ObjId) == null &&
            PlayerEnterService.ForUnit(player.ObjId) == null && PlayerEnterService.ForUnitOrZone(player.ObjId, 179) == null,
            "actual indexed Go-scope Character never falls back to Loaded Native9");
        if (npcId is { } id)
            Check(PlayerEnterService.IsUnitRuntimeScopeFenced(id) && PlayerEnterService.ForUnit(id) == null &&
                PlayerEnterService.ForUnitOrZone(id, 179) == null, "actual Go-scope NPC never falls back to Loaded Native9");
        Check(PlayerEnterService.ForZoneInstanceOrZone(179, 7) == null && PlayerEnterService.ForZoneInstanceOrZone(179, 0) == null &&
            PlayerEnterService.ForZoneInstanceOrZone(f.AliasZone, 0) == null && PlayerEnterService.ForZoneInstanceOrZone(f.AliasZone, 7) == null,
            "legacy helper fallback cannot erase exact positive-runtime or Join0 fences");
        Check(s.Registry.IsRuntimeScopeFenced(f.AliasZone, 7) && !s.Registry.IsRuntimeScopeFenced(f.AliasZone, 8),
            "unbound real-zone alias remains scoped to runtime7");
        var joined = PlayerEnterService.JoinedZones().ToArray();
        Check(joined.Length == 1 && ReferenceEquals(joined[0], f.Native) &&
            joined.All(z => !z.IsGoBackendSelected && !s.Registry.IsLegacyKeyFenced(new(z.ZoneId, z.InstanceId))),
            "legacy JoinedZones returns only the allowed simulated Native9, never Go or fenced keys");
        Check(ReferenceEquals(s.Data.First.GetUnit(player.ObjId), player), "routing samples preserve the actual canonical Character index");
        return new { phase, timestamp_ticks = Stopwatch.GetTimestamp(), primary_fallback_env = "1",
            Character = PlayerState(player), NPC_id_if_current = npcId, Go_routes_null = true,
            first = s.First.Summary, second = s.Second.Summary,
            native = new { session = f.Native.Id, f.Native.ZoneId, f.Native.InstanceId, f.Native.State,
                f.Native.AllowsLegacyMutation, simulated_sink_only = true, native_server_executed = false, packets = f.Sink.Packets.Count },
            alias = new { real_XML_zone = f.AliasZone, join_instance = 0, actual_runtime = 7, f.AliasGeneration,
                reserved_unbound_without_actors = true, runtime7_fenced = true, runtime8_fenced = false },
            joined = joined.Select(z => new { session = z.Id, z.ZoneId, z.InstanceId, z.State }).ToArray() };
    }

    static async Task RunGuardScene(string binary, string output, string contentRoot, string extractedRoot,
        bool routingChecks = false, bool playerInput = false, string? routePath = null, bool worldMutations = false,
        string? teardownCase = null, bool mainWorldFactory = false)
    {
        var inputWitness = playerInput ? ReadPlayerInputWitness(routePath ?? throw new ArgumentNullException(nameof(routePath))) : default;
        var provision = OriginalGuardData.Initialize(contentRoot, extractedRoot, serializeMutations: worldMutations,
            mainWorldFactory: mainWorldFactory);
        if (playerInput) OriginalGuardData.InitializePlayerMovementAnalysis(provision.WorldData.Worlds);
        Check(WorldIntegration.RelayUnitDamagedToZone == null, "private scene has no legacy UnitDamaged delegate");
        Check(WorldIntegration.RelayUnitPointsToZone == null, "private scene has no legacy UnitPoints delegate");
        Check(WorldIntegration.RelayCastingStoppedToZone == null, "private scene has no legacy CastingStopped delegate");
        var s = new Scene(output, provision, wholeJourney: true, worldMutations: worldMutations,
            actualWorlds: mainWorldFactory ? [provision.WorldData.First] : null, factoryMainWorld: mainWorldFactory);
        // Bootstrap and initial birth can fail before the journey's own catch.
        // Explicit disposal must retain that original failure, not replace it.
        Exception? scenePrimary = null;
        var sceneStage = "Open";
        try
        {
        await s.Open(binary, 90, expectedNpcSlots: 1);
        sceneStage = "InitialNpcBirth";
        var routingEvidence = new List<object>();
        RoutingFixture? routing = null;
        var birthRouting = new ConcurrentQueue<BirthRoutingObservation>();
        async Task<Birth> SpawnWithRoutingObservation()
        {
            if (!routingChecks) return await s.Spawn(s.First, 0, 1);
            routing = await s.World.Read(() => InstallRoutingFixture(s, routingEvidence));
            var previous = WorldIntegration.RelayBuffCreatedToZone;
            var observedCount = 0;
            try
            {
                Check(previous == null, "private routing scene has no installed Program buff relay to replace");
                WorldIntegration.RelayBuffCreatedToZone = (id, body) => {
                    if (Interlocked.Increment(ref observedCount) > 128) throw new IOException("birth routing observation budget");
                    var creating = WorldIntegration.IsGoZoneBackendCreationId(id);
                    var indexed = WorldIntegration.FindUnitAcrossWorlds(id) != null;
                    var fenced = PlayerEnterService.IsUnitRuntimeScopeFenced(id);
                    var destination = PlayerEnterService.ForUnit(id);
                    birthRouting.Enqueue(new(id, creating, indexed, fenced, destination == null ? null : checked((int)destination.ZoneId),
                        destination?.InstanceId, body.Length, Convert.ToHexString(SHA256.HashData(body)), Stopwatch.GetTimestamp()));
                }; // Observe only: never forward a buff or execute a Program lambda.
                var created = await s.Spawn(s.First, 0, 1);
                var observed = birthRouting.ToArray();
                Check(observed.Any(x => x.ObjId == created.Id && x.CreationIdQuery && !x.Indexed && x.RuntimeFenceQuery &&
                    x.DestinationZone == null && x.BodyBytes > 0), "original SpawnBuff callback before AddObject is fenced by its synchronous factory id");
                Check(observed.All(x => x.ObjId == created.Id && x.RuntimeFenceQuery && x.DestinationZone == null),
                    "every observed original birth buff rejects native fallback with no invented actor binding");
                Check(await s.World.Read(() => !WorldIntegration.IsGoZoneBackendCreationId(created.Id)),
                    "factory-id query is false after the original synchronous creation scope ends");
                return created;
            }
            catch
            {
                if (routing is { } fixture)
                {
                    try { ZoneSession.Instance.RemoveExact(fixture.Native); }
                    finally { Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", fixture.PriorFallback); routing = null; }
                }
                throw;
            }
            finally
            {
                WorldIntegration.RelayBuffCreatedToZone = previous;
                Save(Path.Combine(output, "birth-routing-observations.json"), birthRouting.ToArray());
                Save(Path.Combine(output, "routing-setup.json"), routingEvidence);
            }
        }
        var birth = await SpawnWithRoutingObservation();
        sceneStage = "InitialNpcHome";
        var observedHome = await s.World.Read(() => {
            if (!s.First.TryGetNpc(birth.Id, out var npc, out var life) || life != birth.Life)
                throw new InvalidOperationException("original home life absent");
            return npc.Transform.World.Position;
        });
        var packets = new OriginalGameFixtures.PacketCapture();
        Character? player = null;
        ToolSocketIngress? gameSocket = null;
        object? preparedSessionSnapshot = null;
        var admittedSessionCount = 0;
        GoZoneWorldCaptureSchedule? schedule = null;
        var worldFrames = new List<object>();
        var seenPhases = new List<string>();
        var inputSteps = new List<object>();
        GoActorObservation changedPlayerObservation = default;
        ActionsTcpProxy.CapturedFrame? changedPlayerAck = null;
        var beforeDamageHp = 1000;
        Exception? primary = null;
        sceneStage = "Journey";
        try
        {
            if (mainWorldFactory)
            {
                Save(Path.Combine(output, "game-socket-services.json"), OriginalGuardData.InitializeGameSocketServices(s.Data));
                Check(s.Host is { IsStarted: true } && ReferenceEquals(WorldIntegration.PreparePlayerBackendSession?.Target, s.Host),
                    "production host installs the original Player backend preparation factory before GameTCP opens");
                gameSocket = await ToolSocketIngress.OpenAsync(output);
            }
            var initial = await s.World.Read(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life, "scene starts from the committed original factory NPC");
                InitialVisibleScenePlayer(s.Data.First, packets, out player, playerInputSurface: playerInput,
                    socketConnection: gameSocket?.Connection, inspectPrepared: gameSocket == null ? null : (connection, character) => {
                        Check(ReferenceEquals(connection.BackendSession?.Character, character) && !connection.BackendAdmission.IsCompleted &&
                            !s.Directory.TryGetLive(s.First.Ticket.ActorAssignment.Endpoint, character.ObjId, out _) &&
                            s.Registry.PlayerSessionCount == 1,
                            "prepared exact Character session is counted before Notify without BEGIN admission");
                        preparedSessionSnapshot = new { character.Id, character.ObjId, player_session_count = s.Registry.PlayerSessionCount,
                            backend_present = true, admission_completed = connection.BackendAdmission.IsCompleted,
                            directory_Player_live = false, before_Add_and_Notify = true,
                            world_gate_entered = s.Data.First.MutationGate!.IsEnteredByCurrentThread };
                    });
                Check(npc.Faction != null && player.Faction != null && (uint)npc.Faction.Id == 167 &&
                    (uint)npc.Faction.MotherId == 148 && (uint)player.Faction.Id == 149 &&
                    (uint)player.OriginFaction.Id == 149 && npc.CanAttack(player) && npc.CanSeeTarget(player),
                    "original faction and visibility guards admit the actual Character");
                return new { NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player),
                    original_CanAttack = npc.CanAttack(player), original_CanSeeTarget = npc.CanSeeTarget(player),
                    player_input_bilinear_surface = playerInput,
                    player_height_samples = playerInput ? new {
                        placement = s.Data.First.Template.GeoData.GetHeight(new Vector3(SceneGoalX, SceneGoalY, 0)),
                        original_bilinear = s.Data.First.Template.GetHeight(SceneGoalX, SceneGoalY),
                        policy_scope = "Player input fixture only; no equivalence to Go terrain or Native feet"
                    } : null,
                    private_lab_only = true, legacy_damage_points_casting_delegates_null = true };
            });
            Save(Path.Combine(output, "scene-initial.json"), initial);
            var originalBody = await s.World.Read(() => CurrentPlayerBody(player!));
            GoWorldDirectLifeHandle playerLife;
            if (gameSocket != null)
            {
                await gameSocket.Connection.BackendAdmission.WaitAsync(TimeSpan.FromSeconds(5));
                Check(s.Directory.TryGetLive(s.First.Ticket.ActorAssignment.Endpoint, player!.ObjId, out var admitted),
                    "original Character spawn hook completes its exact backend admission");
                playerLife = GoWorldDirectLifeHandle.From(admitted);
                Check(gameSocket.Connection.BackendSession != null, "canonical socket connection owns the prepared backend session");
                admittedSessionCount = s.Registry.PlayerSessionCount;
                Check(admittedSessionCount == 1, "admitted exact Game Character retains one registry session lease");
                Check(!WorldMutationGate.IsAnyEnteredByCurrentThread, "registry live-session Dispose control runs outside every World gate");
                var rejected = false;
                try { await s.Registry.DisposeAsync(); }
                catch (InvalidOperationException error) when (error.Message == "Backend registry retains active Player session leases")
                { rejected = true; }
                Check(rejected && s.Registry.PlayerSessionCount == 1 && !s.First.Summary.Revoking && !s.First.Summary.Closed &&
                    s.Registry.IsKeyFenced(s.First.Ticket.Key) && s.Registry.IsRuntimeScopeFenced(179, s.PrimaryRuntime),
                    "live-session Dispose rejects before revocation and preserves the counted owner and runtime fence");
                var afterRejectedDispose = await s.World.Read(() => {
                    Check(ReferenceEquals(s.Data.First.GetUnit(player!.ObjId), player) &&
                        ReferenceEquals(s.Data.Worlds.GetCharacterByObjId(player.ObjId), player) &&
                        ReferenceEquals(gameSocket.Connection.BackendSession?.Character, player) &&
                        s.Directory.TryGetLive(s.First.Ticket.ActorAssignment.Endpoint, player.ObjId, out var current) &&
                        GoWorldDirectLifeHandle.From(current) == playerLife,
                        "rejected registry Dispose preserves both Character indices and the exact admitted life");
                    return new { player_session_count = s.Registry.PlayerSessionCount, owner = s.First.Summary,
                        exact_life = playerLife, indexed_exact = true, runtime_fenced = true };
                });
                Save(Path.Combine(output, "game-session-registry-fence.json"), new { preparedSessionSnapshot,
                    after_admission_and_rejected_Dispose = afterRejectedDispose,
                    rejected_message = "Backend registry retains active Player session leases",
                    unsafe_repair_or_cleanup_failure_case_executed = false });
                if (s.Host != null)
                {
                    var hostRejected = false; var stopReturnedTask = false;
                    try { var stopping = s.Host.StopAsync(); stopReturnedTask = true; await stopping; }
                    catch (InvalidOperationException error) when (error.Message == "Backend host retains active Player session leases")
                    { hostRejected = true; }
                    Check(hostRejected && !stopReturnedTask && s.Host.IsStarted && !s.Host.IsStopped &&
                        !s.Host.Worker.HasExited && !s.Host.CaptureSchedule.Summary.Stopping &&
                        ReferenceEquals(s.Host.Owner, s.First) && s.Registry.PlayerSessionCount == 1 &&
                        !s.First.Summary.Revoking && !s.First.Summary.Closed &&
                        s.Registry.IsRuntimeScopeFenced(179, s.PrimaryRuntime),
                        "live Player lease rejects host Stop before consuming its stop task or changing any active resource");
                    Save(Path.Combine(output, "host-live-session-stop-fence.json"), new { hostRejected, stopReturnedTask,
                        player_session_count = s.Registry.PlayerSessionCount, s.Host.IsStarted, s.Host.IsStopped,
                        worker_process_id = s.Host.Worker.ProcessId, worker_exited = s.Host.Worker.HasExited,
                        capture = s.Host.CaptureSchedule.Summary, owner = s.First.Summary, exact_life = playerLife,
                        later_Stop_after_original_Game_EOF_required = true });
                }
            }
            else playerLife = await s.First.AdmitPlayerAsync(s.First.Ticket, player!).WaitAsync(TimeSpan.FromSeconds(5));
            Check(playerLife.Kind == GoActorKind.Player && playerLife.Assignment == birth.Life.Assignment,
                "scene Player and factory NPC share one H6 owner");
            Check(s.Actor.Frames.Any(f => f.Opcode == 7 && f.Direction == "world_to_go" && f.ObservedZoneId == s.SpatialZoneId &&
                f.ObservedInstanceId == s.PrimaryRuntime &&
                SHA256.HashData(Convert.FromHexString(f.Hex).AsSpan(4)).SequenceEqual(SHA256.HashData(originalBody))),
                "scene body7 is the original serializer of the current Character pose");
            if (routing is { } initializedRouting)
                routingEvidence.Add(await s.World.Read(() => CheckRouting(s, initializedRouting, player!, birth.Id, "admitted-both-lives")));
            else if (routingChecks) throw new InvalidOperationException("routing fixture must exist before original birth");
            schedule = s.Start(s.First, new(TimeSpan.FromMilliseconds(50), 2, TimeSpan.FromSeconds(5)));

            async Task Capture(string label)
            {
                if (worldFrames.Count >= 1000) throw new IOException("scene World observation budget");
                var value = await s.World.Read(() => {
                    Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life,
                        "scene periodic observation keeps the original NPC life");
                    return new { label, timestamp_ticks = Stopwatch.GetTimestamp(), timestamp_frequency = Stopwatch.Frequency,
                        NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player!),
                        target_id = npc.CurrentAggroTarget?.ObjId ?? 0,
                        aggro = npc.AggroTable.Select(x => new { id = x.Key, owner_id = x.Value.Owner.ObjId,
                            components = x.Value.GetComponents() }).ToArray(), source = npc.GameAggroFacts?.Summary,
                        schedule = schedule.Summary, owner = s.First.Summary, last_scene_skill = s.First.LastSceneSkill };
                });
                worldFrames.Add(value);
            }
            async Task<JsonElement> WaitScenePhase(string desired)
            {
                var clock = Stopwatch.StartNew();
                while (clock.Elapsed < TimeSpan.FromSeconds(75))
                {
                    if (s.Worker.HasExited) throw new Exception("production Go exited before scene phase " + desired);
                    var events = s.Worker.Events;
                    foreach (var e in events)
                    {
                        if (!e.TryGetProperty("kind", out var k) || k.GetString() != "scene" ||
                            e.GetProperty("normal_instance_id").GetUInt32() != s.PrimaryRuntime || !e.TryGetProperty("scene", out var state)) continue;
                        var phase = state.GetProperty("phase").GetString()!;
                        if (!seenPhases.Contains(phase)) seenPhases.Add(phase);
                        if (phase == desired)
                        {
                            await Capture(desired); Save(Path.Combine(output, "scene-world-samples.json"), worldFrames);
                            return e;
                        }
                    }
                    await Capture("await-" + desired); await Task.Delay(100);
                }
                throw new TimeoutException("scene phase " + desired);
            }

            if (teardownCase != null)
            {
                await WaitScenePhase("chasing");
                await Until(() => InputMoveConfirmedBeforeStimulus(s, birth), "teardown has one real NPC Move and confirmed H4, not the full positive journey");
                await RunWorldTeardownCase(s, player!, birth, playerLife, inputWitness, schedule,
                    quarantine: teardownCase == "guard-world-quarantine");
                return;
            }
            if (playerInput)
            {
                await WaitScenePhase("chasing");
                await Until(() => InputMoveConfirmedBeforeStimulus(s, birth), "at least one NPC Move is applied and confirmed in H4 before Player input");
                Check(!InputHasBasic(s), "input starts before any Basic request");
                var start = await s.World.Read(() => {
                    Check(worldMutations ? player!.Hp > 0 : player!.Hp == 1000, "chasing input starts with a live Player and no fixture HP rewrite");
                    Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life,
                        "chasing input starts with both original lives and Player HP1000");
                    var npcPosition = npc.Transform.World.Position;
                    Check(Vector2.Distance(new(npcPosition.X, npcPosition.Y), inputWitness.OriginalGoal) > 4 &&
                        Vector2.Distance(new(npcPosition.X, npcPosition.Y), inputWitness.Destination) > 4,
                        "NPC remains outside Basic range of both endpoints when the Player stimulus starts");
                    return PlayerState(player);
                });
                Save(Path.Combine(output, "player-input-before.json"), start);
                var beforeRevision = InputObservations(s).Where(x => x.Value.Life == InputWireLife(playerLife))
                    .Select(x => x.Value.WorldStateRevision).DefaultIfEmpty().Max();
                var finalPose = await MoveScenePlayerInput(s, player!, birth, inputWitness, inputSteps);
                await Until(() => {
                    foreach (var sample in InputObservations(s).Where(x => x.Value.Life == InputWireLife(playerLife) &&
                        x.Value.WorldStateRevision > beforeRevision && x.Value.Value.WorldPosition == new GoActorObservationVector(finalPose.X, finalPose.Y, finalPose.Z)))
                        if (InputObservationAck(s, sample.Frame, sample.Value) is { } ack)
                        { changedPlayerObservation = sample.Value; changedPlayerAck = ack; return true; }
                    return false;
                }, "actual final Player pose reaches H4 and its matching exact-life ACK");
                Check(!InputHasBasic(s) && (worldMutations ? changedPlayerObservation.Value.Hp > 0 : changedPlayerObservation.Value.Hp == 1000),
                    "changed Player H4 is confirmed while chasing and before any Basic request");
                beforeDamageHp = changedPlayerObservation.Value.Hp;
                if (routing is { } inputRouting)
                    routingEvidence.Add(await s.World.Read(() => CheckRouting(s, inputRouting, player!, birth.Id, "after-real-CS-Player-input")));
                Save(Path.Combine(output, "player-input-confirmed.json"), new { changedPlayerObservation, changedPlayerAck,
                    route_witness_sha256 = PlayerInputRouteSha, destination = new[] { inputWitness.Destination.X, inputWitness.Destination.Y },
                    World_pose = Bits(finalPose), steps = inputSteps, login_accepted = false, production_player_speed_validation_claimed = false });
            }

            var damage = await WaitScenePhase("damage_observed");
            if (playerInput)
                Save(Path.Combine(output, "player-input-causality.json"), VerifyPlayerInputCausality(s, birth, playerLife,
                    changedPlayerObservation, changedPlayerAck ?? throw new InvalidOperationException("missing Player input ACK")));
            var beforeRetire = await s.World.Read(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out _), "current NPC after actual World damage");
                Check(player!.Hp < beforeDamageHp, "original World skill lowers HP below its actual pre-damage observation");
                return new { NPC = OriginalGuardData.Describe(npc), Player = PlayerState(player!),
                    target_is_exact = ReferenceEquals(npc.CurrentAggroTarget, player), damage };
            });
            Save(Path.Combine(output, "scene-damage-before-retire.json"), beforeRetire);
            // After optional real Player CS input, retire only the counterpart
            // replica. The Tool never moves the NPC or invokes its skill/HP mechanics.
            Task? concurrentCapture = worldMutations ? Task.Run(() => s.First.PumpWorldAsync(2)) : null;
            object retired;
            var concurrentBefore = worldMutations ? new { capture_pending = !concurrentCapture!.IsCompleted,
                exact_life = playerLife, actual_TCP_close = gameSocket != null, timestamp_ticks = Stopwatch.GetTimestamp() } : null;
            if (gameSocket != null)
            {
                var closingResources = await s.World.Read(() => {
                    Check(player!.Hp <= 0, "actual original World damage reaches Player death before the TCP close stimulus");
                    return (player.Hp, player.Mp, player.Id, player.ObjId);
                });
                await gameSocket.CloseAndDrainAsync(s, player); // Original OnDisconnect owns backend RETIRE, Delete and Save.
                Check(s.Registry.PlayerSessionCount == 0, "original EOF cleanup and Release decrement the counted Player session exactly once");
                Check(!s.Directory.TryGetLive(s.First.Ticket.ActorAssignment.Endpoint, closingResources.ObjId, out _),
                    "original socket disconnect retires the exact admitted Player from the same owner");
                await s.World.Dispatch(() => Check(s.Data.First.GetUnit(closingResources.ObjId) == null &&
                    s.Data.Worlds.GetCharacterByObjId(closingResources.ObjId) == null,
                    "original logout removes the Character from both actual World indices"));
                var persisted = gameSocket.ReadPersistence(closingResources.Id, closingResources.Hp, closingResources.Mp);
                retired = new { original_socket_EOF = true, exact_life = playerLife,
                    actual_Game_session_id = gameSocket.Connection.Id, container_loopback_port = gameSocket.Port,
                    prepared_player_session_count = 1, admitted_player_session_count = admittedSessionCount,
                    after_EOF_player_session_count = s.Registry.PlayerSessionCount,
                    disconnect_completion_joined = gameSocket.Connection.DisconnectCompletion.IsCompletedSuccessfully,
                    directory_Player_absent = true, no_Tool_retirement_or_Delete_call = true, persisted };
                Save(Path.Combine(output, "game-socket-disconnect.json"), retired);
            }
            else
            {
                var retirement = worldMutations ? Task.Run(() => s.First.RetirePlayerAsync(s.First.Ticket, player!, playerLife)) :
                    s.First.RetirePlayerAsync(s.First.Ticket, player!, playerLife);
                var result = await retirement.WaitAsync(TimeSpan.FromSeconds(10));
                Check(result.Retired && result.Mode == GoActorBridgeRetireMode.ReplicaOnly, "counterpart replica retirement is exact-life ReplicaOnly");
                retired = result;
            }
            if (concurrentCapture != null)
            {
                await concurrentCapture.WaitAsync(TimeSpan.FromSeconds(10));
                var current = await s.World.Read(() => {
                    Check(gameSocket != null ? s.Data.First.GetUnit(player!.ObjId) == null :
                        ReferenceEquals(s.Data.First.GetUnit(player!.ObjId), player),
                        "concurrent capture respects the original socket logout or historical ReplicaOnly Character lifecycle");
                    Check(s.First.TryGetNpc(birth.Id, out var npc, out var exactLife) && exactLife == birth.Life &&
                        npc.GameAggroFacts is { } facts && facts.Summary.AuthorityAttached, "concurrent retirement preserves NPC life and canonical authority");
                    return new { Player = PlayerState(player), NPC = birth.Life, source = npc.GameAggroFacts!.Summary };
                });
                Save(Path.Combine(output, "world-mutation-capture-retire.json"), new { before = concurrentBefore,
                    capture_joined = concurrentCapture.IsCompletedSuccessfully, retired, current,
                    network_waits_inside_World_gate = false, single_atomic_async_retirement_claimed = false });
            }
            if (routing is { } afterRetire)
                routingEvidence.Add(await s.World.Read(() => CheckRouting(s, afterRetire, player!, birth.Id, "after-Player-ReplicaOnly")));
            var returned = await WaitScenePhase("returned");
            await s.World.Dispatch(() => {
                Check(s.First.TryGetNpc(birth.Id, out var npc, out var life) && life == birth.Life,
                    "return preserves the original NPC life and authority");
                Check(Vector3.Distance(npc.Transform.World.Position, observedHome) <= 2,
                    "actual returned World pose is within2m of observed original home");
                Check(npc.CurrentTarget == null && npc.CurrentAggroTarget == null && !npc.IsInBattle &&
                    npc.AggroTable.IsEmpty && npc.GameAggroFacts is { } source && !source.Summary.Unsynced,
                    "return clears canonical scene target and aggro while retaining the source");
                Check(gameSocket != null ? s.Data.First.GetUnit(player!.ObjId) == null :
                    ReferenceEquals(s.Data.First.GetUnit(player!.ObjId), player),
                    "Player canonical lifecycle matches actual socket logout or historical ReplicaOnly");
            });
            foreach (var phase in new[] { "idle", "acquiring", "chasing", "attacking", "waiting_damage", "damage_observed", "clearing", "returning", "returned" })
                Check(seenPhases.Contains(phase), "connected scene phase observed: " + phase);
            if (s.Host == null) { schedule.Stop(); await schedule.DrainAsync(); await schedule.DisposeAsync(); }
            Save(Path.Combine(output, "scene-journey.json"), new { passed = true, birth.Life, playerLife, retired, returned, seenPhases,
                world_sample_count = worldFrames.Count, observed_home_bits = Bits(observedHome), static_source_sha256 = SceneStaticSha,
                no_Tool_movement_or_skill_commands = !playerInput, no_Tool_NPC_movement_or_skill_commands = true,
                real_Player_CS_input = playerInput, productive_World_gate = worldMutations,
                actual_Main0_factory = mainWorldFactory, actual_world_ids = s.AllWorlds.Select(w => w.Id).ToArray(),
                actual_Game_TCP_ingress_and_logout = mainWorldFactory, preauthenticated_fixture_not_login = mainWorldFactory,
                actual_owner_tickets = s.Owners.Select(o => o.Ticket).ToArray(),
                periodic_capture = true, last_scene_skill = s.First.LastSceneSkill,
                native_flag_parity = false, global_physics_parity = false, login_accepted = false, functional_RAM_saving = false });
            if (s.Host != null)
            {
                Check(s.Registry.PlayerSessionCount == 0, "original Game EOF has joined every Player lease before host stop");
                await s.Host.StopAsync();
                Check(s.Host.IsStopped && !s.Host.IsStarted && s.Host.Worker.HasExited &&
                    s.Host.Worker.ExitCode == 0 && s.Host.Worker.Completion.IsCompletedSuccessfully &&
                    s.First.Summary.Closed && !s.Registry.IsRuntimeScopeFenced(179, 0) &&
                    s.Host.CaptureSchedule.Summary.Disposed &&
                    !ReferenceEquals(WorldIntegration.PreparePlayerBackendSession?.Target, s.Host),
                    "normal host Stop joins capture/process/readers/owner, removes fences and restores its factory after Game EOF");
                Save(Path.Combine(output, "host-stop.json"), new { s.Host.IsStarted, s.Host.IsStopped,
                    worker_process_id = s.Host.Worker.ProcessId, s.Host.Worker.ExitCode,
                    worker_completion_joined = s.Host.Worker.Completion.IsCompletedSuccessfully,
                    capture = s.Host.CaptureSchedule.Summary, owner = s.First.Summary,
                    player_session_count = s.Registry.PlayerSessionCount,
                    player_factory_restored = !ReferenceEquals(WorldIntegration.PreparePlayerBackendSession?.Target, s.Host),
                    stop_transport = "production GoZoneWorkerProcess SIGTERM/context; no control EOF or test-duration deadline",
                    Tool_owns_only_raw_proxies_and_bounded_transcript = true });
            }
            await s.Worker.WaitForExit(0, s.Host == null ? 100 : 20);
            await Until(() => s.Owners.All(o => o.Summary.Revoking || o.Summary.Closed),
                "scene EOF callbacks publish cleanup for every actual owner before Drain");
            foreach (var owner in s.Owners) await owner.DrainAsync();
            if (routing is { } afterClosed)
                routingEvidence.Add(await s.World.Read(() => CheckRouting(s, afterClosed, player!, null, "after-Closed-before-fixture-Character-release")));
            if (gameSocket != null)
            {
                await gameSocket.CloseAndDrainAsync(s, player);
                if (playerInput) SusManager.Instance.ResetAnalyzePlayerDeltaMovement(player!.Id);
                player = null; // Original logout already performed Delete/Save and both index removals.
            }
            else await s.World.Dispatch(() => {
                player!.Hide(); ChatManager.Instance.GetZoneChat(179).LeaveChannel(player);
                if (playerInput) SusManager.Instance.ResetAnalyzePlayerDeltaMovement(player.Id);
                RemoveFixturePlayer(player); player = null;
            });
            await s.AssertWorldsEmpty();
            Check(s.Controls.All(c => JsonSerializer.SerializeToElement(c).GetProperty("command").GetString() is "activate" or "request_birth"),
                "controller sends no per-step NPC action");
        }
        catch (Exception e) { primary = e; throw; }
        finally
        {
            Save(Path.Combine(output, "scene-world-samples.json"), worldFrames);
            Save(Path.Combine(output, "scene-client-packets.json"), (gameSocket?.Frames ?? packets.Packets.ToArray())
                .Select(b => Convert.ToHexString(b)).ToArray());
            Save(Path.Combine(output, "scene-progress.json"), new { seenPhases, primary_error = primary?.ToString(), checks });
            if (playerInput) Save(Path.Combine(output, "player-input-steps.json"), new { steps = inputSteps, primary_error = primary?.ToString() });
            if (routingChecks)
                Save(Path.Combine(output, "routing-checks.json"), new { routingEvidence, routing_APIs_executed = true,
                    Program_executed = false, native_TCP_server_executed = false, primary_error = primary?.ToString() });
            try
            {
                if (primary != null && s.Host == null)
                {
                    foreach (var owner in s.Owners) owner.Revoke("failed scene fixture cleanup");
                    foreach (var owner in s.Owners) await owner.DrainAsync();
                }
                if (gameSocket != null)
                {
                    await gameSocket.CloseAndDrainAsync(s, player);
                    if (playerInput && player != null) SusManager.Instance.ResetAnalyzePlayerDeltaMovement(player.Id);
                    player = null;
                    await gameSocket.DisposeAsync();
                    gameSocket = null;
                }
                else if (player != null) await s.World.Dispatch(() => {
                    try { player.Hide(); ChatManager.Instance.GetZoneChat(179).LeaveChannel(player); }
                    finally
                    {
                        if (playerInput) SusManager.Instance.ResetAnalyzePlayerDeltaMovement(player.Id);
                        ReleaseRemainingPlayerRoots(player); player = null;
                    }
                });
                if (teardownCase != null && primary == null)
                {
                    await s.AssertWorldsEmpty();
                    Save(Path.Combine(output, "world-teardown-fixture-cleanup.json"), new { World7_empty = true, World8_empty = true,
                        canonical_Character_preserved_until_explicit_fixture_cleanup = true, no_player_ID_released_by_backend = true });
                }
            }
            catch (Exception cleanup)
            {
                Save(Path.Combine(output, "scene-cleanup-failure.json"), new { primary_error = primary?.ToString(), cleanup_error = cleanup.ToString() });
                if (primary != null) throw new AggregateException("scene primary and cleanup failures", primary, cleanup);
                throw;
            }
            finally
            {
                // Stop the original listener even after an observed logout or
                // persistence fault. Never replace its cleanup with fixture Delete.
                try { if (gameSocket != null) await gameSocket.DisposeAsync(); }
                catch (Exception stopFailure)
                {
                    if (primary != null) throw new AggregateException("scene primary failure and original GameNetwork stop failure", primary, stopFailure);
                    throw;
                }
                if (routing is { } fixture)
                {
                    try { Check(ZoneSession.Instance.RemoveExact(fixture.Native), "remove exact simulated Native9 sink from the original normal registry"); }
                    finally
                    {
                        Environment.SetEnvironmentVariable("AAEMU_ZONE_PRIMARY_FALLBACK", fixture.PriorFallback);
                        routing = null;
                    }
                }
            }
        }
        }
        catch (Exception error)
        {
            scenePrimary = error;
            if (sceneStage != "Journey")
            {
                try { Save(Path.Combine(output, "scene-progress.json"), new { stage = sceneStage,
                    primary_error = error.ToString(), checks, seenPhases = Array.Empty<string>() }); }
                catch (Exception diagnostic)
                {
                    scenePrimary = new AggregateException("scene primary and progress diagnostic failures", error, diagnostic);
                    throw scenePrimary;
                }
            }
            throw;
        }
        finally
        {
            try { await s.DisposeAsync(); }
            catch (Exception cleanup)
            {
                try { Save(Path.Combine(output, "scene-cleanup-failure.json"), new { stage = sceneStage,
                    primary_error = scenePrimary?.ToString(), cleanup_error = cleanup.ToString() }); }
                catch (Exception diagnostic)
                {
                    throw new AggregateException("scene failure, disposal and diagnostic failures",
                        scenePrimary == null ? new Exception[] { cleanup, diagnostic } : new Exception[] { scenePrimary, cleanup, diagnostic });
                }
                if (scenePrimary != null) throw new AggregateException("scene primary and disposal failures", scenePrimary, cleanup);
                throw;
            }
        }
    }
}
