using System.Collections.Concurrent;
using System.Net;
using System.Net.Sockets;
using System.Reflection;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;

static partial class Probe
{
    // Detached scalars only. The socket fixture persists this in its output
    // directory in a finally around VerifyGameSessionLifecycleControls.
    static object? GameSessionLifecycleControlsReport;

    sealed class LifecycleFixedSession(uint id) : ISession
    {
        int closeCalls;
        readonly ConcurrentQueue<byte[]> packets = new();
        public uint SessionId => id;
        public IPAddress Ip => IPAddress.Loopback;
        public Socket Socket => null!; // No socket is opened by these controls.
        internal int CloseCalls => Volatile.Read(ref closeCalls);
        internal int PacketCount => packets.Count;
        public void SendPacket(byte[] packet)
        {
            if (packets.Count >= 32 || packet.Length > 65537) throw new IOException("Lifecycle ISession output budget exceeded");
            packets.Enqueue(packet.ToArray());
        }
        public void AddAttribute(string name, object attribute) { }
        public object GetAttribute(string name) => null!;
        public void ClearAttribute(string name) { }
        public void Close() => Interlocked.Increment(ref closeCalls);
    }

    static async Task VerifyGameSessionLifecycleControls(GameConnection actualConnection)
    {
        ArgumentNullException.ThrowIfNull(actualConnection);
        var table = GameConnectionTable.Instance;
        var stream = StreamManager.Instance;
        var tokens = (ConcurrentDictionary<uint, uint>)typeof(StreamManager)
            .GetField("_accounts", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(stream)!;
        var transport = (ISession)typeof(GameConnection)
            .GetField("_session", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(actualConnection)!;
        var actualCompletion = actualConnection.DisconnectCompletion;
        const uint partialSessionId = 0x7f00ff01;
        const uint partialCharacterId = 0x7f00f002;
        const uint partialObjectId = 0x00fe0011;
        var snapshots = new List<object>();
        var handler = new GameProtocolHandler(); // Original callbacks; no packet registration or decoder.
        var stale = new LifecycleFixedSession(actualConnection.Id);
        var duplicate = new LifecycleFixedSession(actualConnection.Id);
        var partialSession = new LifecycleFixedSession(partialSessionId);
        GameConnection? partialConnection = null;
        Character? partialCharacter = null;
        string? observedLogoutError = null;
        Exception? primary = null;
        var cleanupErrors = new List<string>();
        var nativeFaultObserved = false;
        var passed = false;
        GameSessionLifecycleControlsReport = null;

        object ActualSnapshot(string phase)
        {
            var mapped = table.GetConnection(actualConnection.Id);
            var hasToken = tokens.TryGetValue(actualConnection.Id, out var tokenAccount);
            var completion = actualConnection.DisconnectCompletion;
            Check(ReferenceEquals(mapped, actualConnection) && hasToken && tokenAccount == actualConnection.AccountId &&
                actualConnection.AccountId == 0x7f000001 && !actualConnection.IsClosing && actualConnection.ActiveChar == null &&
                actualConnection.BackendSession == null && !completion.IsCompleted &&
                ReferenceEquals(completion, actualCompletion),
                "lifecycle controls preserve the exact live Game connection, preseeded token and unstarted disconnect");
            return new { phase, session_id = actualConnection.Id, account_id = actualConnection.AccountId,
                exact_table_connection = ReferenceEquals(mapped, actualConnection), token_present = hasToken,
                token_account_id = tokenAccount, actualConnection.IsClosing,
                active_character_is_null = actualConnection.ActiveChar == null,
                backend_session_is_null = actualConnection.BackendSession == null,
                disconnect_completion_status = completion.Status.ToString(),
                disconnect_completion_pending = !completion.IsCompleted,
                disconnect_completion_same_reference = ReferenceEquals(completion, actualCompletion),
                actual_transport_has_socket = transport.Socket != null };
        }

        try
        {
            Check(!WorldMutationGate.IsAnyEnteredByCurrentThread,
                "lifecycle controls run outside every World gate and before Character preparation");
            Check(actualConnection.Id != partialSessionId && table.GetConnection(partialSessionId) == null &&
                !tokens.ContainsKey(partialSessionId), "fixed partial-session key is free in the original connection and token tables");
            snapshots.Add(ActualSnapshot("before-controls"));

            // A different ISession object is not the owner of the same numeric key.
            handler.OnDisconnect(stale);
            Check(stale.CloseCalls == 0, "stale disconnect is ignored rather than closing a session");
            snapshots.Add(ActualSnapshot("after-stale-disconnect-same-id"));

            handler.OnConnect(partialSession);
            partialConnection = table.GetConnection(partialSessionId);
            Check(partialConnection != null && !ReferenceEquals(partialConnection, actualConnection) &&
                ReferenceEquals(typeof(GameConnection).GetField("_session", BindingFlags.Instance | BindingFlags.NonPublic)!
                    .GetValue(partialConnection), partialSession) && partialSession.CloseCalls == 0,
                "original OnConnect publishes exactly the separate fixed ISession connection");
            partialConnection!.AccountId = 0;
            partialCharacter = new Character(new UnitCustomModelParams()) {
                Id = partialCharacterId, ObjId = partialObjectId, Name = "Partial logout control", Connection = partialConnection
            };
            partialConnection.ActiveChar = partialCharacter;
            Check(partialCharacter.Craft == null && partialCharacter.ParentWorld == null && partialCharacter.Region == null &&
                partialConnection.BackendSession == null && partialCharacter.ObjId != 1698,
                "partial Character is deliberately missing Craft, never World-indexed or backend-admitted");
            stream.AddToken(0, partialConnection.Id); // Original API; no token-map writes through reflection.
            Check(tokens.TryGetValue(partialConnection.Id, out var partialAccount) && partialAccount == 0,
                "original AddToken provisioned the separate partial connection");
            snapshots.Add(new { phase = "before-controlled-partial-logout", session_id = partialSessionId,
                account_id = partialConnection.AccountId, character_id = partialCharacter.Id,
                object_id = partialCharacter.ObjId, craft_is_null = partialCharacter.Craft == null,
                parent_World_is_null = partialCharacter.ParentWorld == null, region_is_null = partialCharacter.Region == null,
                exact_table_connection = ReferenceEquals(table.GetConnection(partialSessionId), partialConnection),
                token_present = tokens.ContainsKey(partialSessionId), no_World_AddObject_or_actor_admission = true });

            handler.OnDisconnect(partialSession);
            var completion = partialConnection.DisconnectCompletion;
            try { await completion.WaitAsync(TimeSpan.FromSeconds(5)); }
            catch (NullReferenceException error) when (error.TargetSite is { } target && target.DeclaringType == typeof(GameConnection) &&
                target.Name == nameof(GameConnection.OnDisconnect) &&
                error.StackTrace?.Contains("GameConnection.OnDisconnect", StringComparison.Ordinal) == true)
            {
                observedLogoutError = error.ToString();
                nativeFaultObserved = true;
            }
            Check(nativeFaultObserved && completion.IsCompleted && completion.IsFaulted,
                "actual native partial logout faults at the expected pre-Save Craft-null path and is awaited");
            Check(table.GetConnection(partialSessionId) == null && !tokens.ContainsKey(partialSessionId),
                "original disconnect finally removes the exact partial connection and its stream token despite logout fault");
            Check(partialCharacter.ParentWorld == null && partialConnection.AccountId == 0,
                "controlled failure does not promote the partial Character into a World or the actual fixture account");
            snapshots.Add(new { phase = "after-controlled-partial-logout", session_id = partialSessionId,
                completion_status = completion.Status.ToString(), completion_faulted = completion.IsFaulted,
                fault_observed_by_await = nativeFaultObserved, concrete_exception = observedLogoutError,
                table_entry_absent = table.GetConnection(partialSessionId) == null,
                token_absent = !tokens.ContainsKey(partialSessionId), partial_character_still_unindexed = partialCharacter.ParentWorld == null,
                no_Save_or_UpdateLoginTime_accepted_for_partial_control = true });
            snapshots.Add(ActualSnapshot("after-controlled-partial-logout-actual-preserved"));

            handler.OnConnect(duplicate);
            Check(duplicate.CloseCalls == 1, "duplicate OnConnect closes only its new ISession object");
            snapshots.Add(ActualSnapshot("after-duplicate-connect-same-id"));
            passed = true;
        }
        catch (Exception error) { primary = error; throw; }
        finally
        {
            // A failure of this control must not leak its OWN partial session.
            // Never disconnect, remove a token or clear the actual connection.
            try
            {
                if (partialConnection != null && ReferenceEquals(table.GetConnection(partialSessionId), partialConnection))
                {
                    handler.OnDisconnect(partialSession);
                    try { await partialConnection.DisconnectCompletion.WaitAsync(TimeSpan.FromSeconds(5)); }
                    catch (Exception error) { cleanupErrors.Add(error.ToString()); }
                }
                Check(table.GetConnection(partialSessionId) == null && !tokens.ContainsKey(partialSessionId),
                    "partial control resources are absent at the end; no fake removal substitutes for handler finally");
            }
            catch (Exception error) { cleanupErrors.Add(error.ToString()); }
            try { snapshots.Add(ActualSnapshot("final-actual-map-token-intact")); }
            catch (Exception error) { cleanupErrors.Add(error.ToString()); }
            GameSessionLifecycleControlsReport = new { passed = passed && cleanupErrors.Count == 0,
                snapshots, native_fault_observed = nativeFaultObserved, expected_logout_exception = observedLogoutError,
                primary_error = primary?.ToString(), cleanup_errors = cleanupErrors,
                fixed_session_packet_counts = new { stale = stale.PacketCount, partial = partialSession.PacketCount, duplicate = duplicate.PacketCount },
                scope = "Original OnConnect/OnDisconnect over ISession controls; actual TCP connection preserved before Character provisioning",
                extra_socket_opened = false, controlled_partial_character_was_never_World_or_Go_admitted = true,
                actual_account_removed_or_saved_by_controls = false, full_login_authentication_logout_or_native_parity_accepted = false,
                expected_log_diagnostics = "stale disconnect WARN; duplicate OnConnect ERROR; partial Craft-null logout ERROR" };
            partialCharacter = null; partialConnection = null;
            if (cleanupErrors.Count > 0 && primary == null)
                throw new AggregateException("Game session lifecycle control cleanup failed", cleanupErrors.Select(x => new InvalidOperationException(x)));
        }
    }
}
