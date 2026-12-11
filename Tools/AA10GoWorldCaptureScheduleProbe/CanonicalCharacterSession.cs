#nullable enable
using System.Buffers.Binary;
using System.Diagnostics;
using System.Globalization;
using System.Net;
using System.Net.Sockets;
using System.Numerics;
using System.Reflection;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.UnitManagers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Core.Packets.Proxy;
using AAEmu.Game.Models;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.World.Transform;
using AAEmu.World.Core.Relay.GoActors;

// Same application probe, with an explicitly provisioned preauthenticated TCP peer.
// Production Create/LoadAccount/4C/4E/51/52/Leave own the Character lifecycle.
static class CanonicalCharacterSession
{
    internal const byte BaseProbeLevel=1, RoamingLifecycleLevel=4, OtherArmedRoamingLevel=29;
    const uint AccountId = 0x7f000001;
    const int MaxFrames = 16384, MaxBytes = 16 * 1024 * 1024;
    sealed record Frame(long Sequence, string Direction, byte Level, ushort Opcode, string Hex);
    internal sealed record Cohort(int Slot, int EntryOrder, uint AccountId, string CharacterName, Vector2 Goal,
        string RouteSha256, string StaticSha256, bool PlayerInput,
        Func<Character, GoWorldDirectLifeHandle, Task> AfterEntry, Func<Task> BeforeEOF,
        Func<Task> AfterReturn, int ExpectedRemainingSessionLeases)
    {
        // Positions in the existing bounded observer, not another event store.
        // Repeated encounters keep one NPC life but require fresh action phases.
        internal int EventStart { get; init; }
        internal Func<Character, GoWorldDirectLifeHandle, Func<Task>, Task<Dictionary<string, object?>>>? EntryControl { get; init; }
        internal ulong ExpectedEncounter { get; init; }
        internal Func<Character, GoWorldDirectLifeHandle, Task<GoZoneBackendHostBirth>>? AfterActiveTarget { get; init; }
        internal Func<Character, GoWorldDirectLifeHandle, Func<ushort, PacketStream, Task<long>>, Task<GoZoneBackendHostBirth>>? AfterActiveTargetWithInput { get; init; }
        internal int ExpectedAccessLevel { get; init; }
        internal byte? RequestedLevel { get; init; }
        internal bool ForcedRetireDeath { get; init; }
        internal bool LiveRetireAutomatic { get; init; }
        internal string? SkillFamilyCase { get; init; }
        internal string? EntryControlScope { get; init; }
        internal Func<Character, GoWorldDirectLifeHandle, Func<ushort, PacketStream, Task<long>>, Func<Task>, Task<Dictionary<string, object?>>>? EntryControlWithInput { get; init; }
        internal Func<Character, GoWorldDirectLifeHandle, Func<ushort, PacketStream, Task<long>>, Func<Task>, Task<Dictionary<string, object?>>>? ActiveTargetControlWithInput { get; init; }
    }

    internal static async Task<Dictionary<string, object?>> RunAsync(string output, Server server, GoZoneBackendHost backend,
        WorldInstance world, GoZoneBackendHostBirth birth, CancellationToken ct, Action<bool, string> check,
        HostedWorkerView? view = null, string? routePath = null, Cohort? cohort = null, bool continuousCombat = false)
    {
        Directory.CreateDirectory(output);
        var accountId = cohort?.AccountId ?? AccountId;
        var characterName = cohort?.CharacterName ?? "Probehero";
        var expectedAccess = cohort?.ExpectedAccessLevel ?? 0;
        var skillFamilies = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_SKILL_FAMILIES") == "1";
        var requestedLevel = ResolveRequestedLevel(cohort?.RequestedLevel ?? (continuousCombat || skillFamilies ? (byte)55 : BaseProbeLevel));
        if (requestedLevel == 0) throw new ArgumentException("Canonical original Create level must be positive", nameof(cohort));
        if (continuousCombat && (cohort != null || view == null)) throw new ArgumentException("Continuous combat requires the single normal hosted journey", nameof(continuousCombat));
        if (expectedAccess is not (0 or 50)) throw new ArgumentException("Canonical fixture access must be explicit ordinary0 or GM50", nameof(cohort));
        if (cohort != null && (view == null || cohort.Slot is < 0 or > 1 || cohort.EntryOrder is < 0 or > 1 || accountId == 0))
            throw new ArgumentException("Explicit two-guard canonical cohort requires its hosted view, slot and positive account", nameof(cohort));
        var facts = new Dictionary<string, object?> {
            ["passed"] = false, ["scope"] = "actual application canonical Character entry/CharacterSelect leave; provisioned preauthenticated TCP account, no login/RSA",
            ["account_id"] = accountId, ["login_accepted"] = false, ["continuous_combat_enabled"] = continuousCombat,
            ["original_Character_Create_requested_level"] = requestedLevel,
            ["expected_access_level"] = expectedAccess, ["explicit_GM_fixture"] = expectedAccess == 50,
            ["forced_retire_then_original_chat_body_Decode"] = cohort?.ForcedRetireDeath ?? false,
            ["live_NPC_retirement_and_automatic_birth"] = cohort?.LiveRetireAutomatic ?? false,
            ["manual_ObjId_World_Add_Spawn_Show_Prepare_Notify"] = false };
        if (view != null && string.IsNullOrEmpty(routePath)) throw new ArgumentException("Canonical combat requires its admitted route witness", nameof(routePath));
        facts["combat_journey_requested"] = view != null;
        var frames = new List<Frame>(); var frameGate = new object();
        long sequence = 0; var capturedBytes = 0;
        Exception? primary = null, readerFailure = null;
        var cleanup = new List<Exception>();
        GameConnection? connection = null; Session? session = null;
        Task? disconnect = null, reader = null;
        using var client = new TcpClient(AddressFamily.InterNetwork);
        using var readStop = new CancellationTokenSource();
        using var keepAliveStop = CancellationTokenSource.CreateLinkedTokenSource(ct);
        using var sendGate = new SemaphoreSlim(1, 1);
        Task? keepAlive = null; Exception? keepAliveFailure = null;
        var keepAliveEvidence = new List<object>();
        var intentionalEOF = false;

        long Record(string direction, byte[] raw)
        {
            if (raw.Length < 6 || BinaryPrimitives.ReadUInt16LittleEndian(raw) != raw.Length - 2 || raw[2] != 0xdd)
                throw new InvalidDataException("Canonical Game capture contains an invalid original frame");
            var level = raw[3]; var offset = level == 1 ? 6 : 4;
            if (level is not (1 or 2) || raw.Length < offset + 2)
                throw new InvalidDataException("Canonical preauthenticated capture is plaintext level1/2 only");
            lock (frameGate)
            {
                if (frames.Count == MaxFrames || capturedBytes + raw.Length > MaxBytes)
                    throw new InvalidOperationException("Canonical Game capture exceeded its bounded cohort");
                capturedBytes += raw.Length;
                var observed = ++sequence;
                frames.Add(new(observed, direction, level, BinaryPrimitives.ReadUInt16LittleEndian(raw.AsSpan(offset)), Convert.ToHexString(raw)));
                return observed;
            }
        }
        async Task ReadFrames()
        {
            PacketStream? pending = null;
            var buffer = new byte[8192];
            var stream = client.GetStream();
            try
            {
                while (true)
                {
                    var count = await stream.ReadAsync(buffer, readStop.Token).ConfigureAwait(false);
                    if (count == 0) break;
                    pending ??= new PacketStream(); pending.Insert(pending.Count, buffer, 0, count);
                    while (pending is { Count: > 0 })
                    {
                        var status = LengthPrefixedFrames.TryTake(ref pending, 4, out var frame);
                        if (status == LengthPrefixedFrameResult.NeedMore) break;
                        if (status != LengthPrefixedFrameResult.GotFrame) throw new InvalidDataException("Invalid S2C frame length");
                        Record("S2C", frame!.GetBytes());
                    }
                }
                if (!intentionalEOF) throw new EndOfStreamException("Game transport ended before orderly CharacterSelect leave");
                if (pending is { Count: > 0 }) throw new InvalidDataException("Game capture ended with a partial S2C frame");
            }
            catch (Exception error) when (intentionalEOF && (error is OperationCanceledException or ObjectDisposedException or IOException)) { }
            catch (Exception error) { readerFailure = error; }
        }
        async Task Wait(Func<bool> condition)
        {
            while (!condition())
            {
                if (readerFailure != null) throw new IOException("Canonical Game reader failed", readerFailure);
                if (keepAliveFailure != null) throw new IOException("Canonical original ping/pong failed", keepAliveFailure);
                if (backend.Worker.HasExited) throw new InvalidOperationException("Application backend exited during canonical Character entry");
                await Task.Delay(10, ct).ConfigureAwait(false);
            }
        }
        async Task<long> SendFrame(byte level, ushort opcode, PacketStream body, CancellationToken token)
        {
            // Ping and Player input share exactly one real TCP byte stream.
            // Serialize the entire frame write, never only its construction.
            await sendGate.WaitAsync(token).ConfigureAwait(false);
            try
            {
                var packet = new PacketStream().Write((byte)0xdd).Write(level);
                if (level == 1) packet.Write((byte)0).Write((byte)0);
                packet.Write(opcode).Write(body, false);
                var raw = new PacketStream().Write(packet).GetBytes();
                if (level == 2) check(opcode == PPOffsets.PingPacket && body.Count == 20 && raw.Length == 26 &&
                    BinaryPrimitives.ReadUInt16LittleEndian(raw) == 24,
                    "original proxy Ping has body20/header4 and total26 with payload-length24, without CRC/counter");
                var sent = Record("C2S", raw);
                await client.GetStream().WriteAsync(raw, token).ConfigureAwait(false);
                return sent;
            }
            finally { sendGate.Release(); }
        }
        Task<long> Send(ushort opcode, PacketStream body) => SendFrame(1, opcode, body, ct);
        async Task RunKeepAlive()
        {
            try
            {
                var pingConnection = connection ?? throw new InvalidOperationException("Canonical ping requires its original connection");
                // This is the original proxy Ping consumer. Its production Read
                // intentionally does not anchor the physics clock: it updates
                // LastPing/LastPacketActivity only. No clock/property mutation or
                // watchdog bypass substitutes for its actual Pong.
                for (uint index = 1; ; index++)
                {
                    await Task.Delay(TimeSpan.FromSeconds(10), keepAliveStop.Token).ConfigureAwait(false);
                    if (index > 24) throw new InvalidOperationException("Canonical ping observation budget exceeded");
                    var tm = Environment.TickCount64; var when = Stopwatch.GetTimestamp(); var local = index;
                    var utc = DateTime.UtcNow; var before = pingConnection.LastPing;
                    var sent = await SendFrame(2, PPOffsets.PingPacket, new PacketStream().Write(tm).Write(when).Write(local), keepAliveStop.Token).ConfigureAwait(false);
                    Frame? pong = null;
                    while (pong == null)
                    {
                        keepAliveStop.Token.ThrowIfCancellationRequested();
                        if (readerFailure != null) throw new IOException("Canonical Game reader failed during ping", readerFailure);
                        lock (frameGate)
                            pong = frames.FirstOrDefault(f => f.Direction == "S2C" && f.Level == 2 &&
                                f.Opcode == PPOffsets.PongPacket && f.Sequence > sent);
                        if (pong == null) await Task.Delay(10, keepAliveStop.Token).ConfigureAwait(false);
                    }
                    var reply = Convert.FromHexString(pong.Hex);
                    check(reply.Length == 46 && BinaryPrimitives.ReadUInt16LittleEndian(reply) == 44 &&
                        BinaryPrimitives.ReadInt64LittleEndian(reply.AsSpan(6)) == tm &&
                        BinaryPrimitives.ReadInt64LittleEndian(reply.AsSpan(14)) == when &&
                        BinaryPrimitives.ReadUInt32LittleEndian(reply.AsSpan(38)) == local,
                        "the first actual Pong after this Ping has body40/prefix44 and echoes its exact tm/when/local");
                    var remote = BinaryPrimitives.ReadInt64LittleEndian(reply.AsSpan(30));
                    var worldClock = BinaryPrimitives.ReadUInt32LittleEndian(reply.AsSpan(42));
                    check(BinaryPrimitives.ReadInt64LittleEndian(reply.AsSpan(22)) == 0 && remote == (long)worldClock * 1000 &&
                        pingConnection.LastPing >= before && pingConnection.LastPing >= utc.AddSeconds(-1),
                        "original level2 Ping/Pong echoes all three input scalars and refreshes LastPing without a Tool setter");
                    lock (frameGate) keepAliveEvidence.Add(new { index, sent, pong_sequence = pong.Sequence, tm, when, local, utc,
                        last_ping_before = before, last_ping_after = pingConnection.LastPing, elapsed = 0, remote, worldClock,
                        original_watchdog_seconds = 30, original_proxy_handler = true });
                }
            }
            catch (OperationCanceledException) when (keepAliveStop.IsCancellationRequested) { }
            catch (Exception error) { keepAliveFailure = error; throw; }
        }
        async Task StopKeepAlive()
        {
            keepAliveStop.Cancel();
            if (keepAlive != null) await keepAlive.ConfigureAwait(false);
        }
        async Task<Frame> Packet(ushort opcode, long after, byte level = 1)
        {
            Frame? found = null;
            await Wait(() => { lock (frameGate) found = frames.FirstOrDefault(f => f.Direction == "S2C" && f.Level == level && f.Opcode == opcode && f.Sequence > after); return found != null; }).ConfigureAwait(false);
            return found!;
        }
        object Snapshot(Character character) => new { character.Id, character.ObjId, character.AccountId, character.AccessLevel,
            character.Level, character.MaxHp, character.Hp, character.Mp, GodMode = AppConfiguration.Instance.World.GodMode, character.IsOnline, character.IsVisible, character.IsInBattle, character.WorldEntryCompleted,
            character.Transform.InstanceId, character.Transform.ZoneId,
            xyz = new[] { character.Transform.World.Position.X, character.Transform.World.Position.Y, character.Transform.World.Position.Z },
            World_index_exact = ReferenceEquals(world.GetUnit(character.ObjId), character),
            global_index_exact = ReferenceEquals(WorldManager.Instance.GetCharacterByObjId(character.ObjId), character) };

        try
        {
            check(!WorldMutationGate.IsAnyEnteredByCurrentThread, "canonical Game operations start outside every World gate");
            var endpoint = (IPEndPoint)server.Endpoint;
            await client.ConnectAsync(endpoint.Address, endpoint.Port, ct).ConfigureAwait(false);
            await Wait(() => (session = server.GetSession(s => Equals(s.RemoteEndPoint, client.Client.LocalEndPoint))) != null).ConfigureAwait(false);
            await Wait(() => (connection = GameConnectionTable.Instance.GetConnection(session!.SessionId)) != null).ConfigureAwait(false);
            var actualConnection = connection ?? throw new InvalidOperationException("Original Game connection was not published");
            var actualSession = session ?? throw new InvalidOperationException("Original TCP Session was not published");
            check(ReferenceEquals(typeof(GameConnection).GetField("_session", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(actualConnection), actualSession) &&
                actualConnection.AccountId == 0 && actualConnection.ActiveChar == null && actualConnection.BackendSession == null && !actualConnection.EncryptionActive,
                "canonical probe selects its exact original TCP GameConnection before fixture preauthentication");
            disconnect = actualConnection.DisconnectCompletion;
            check(!disconnect.IsCompleted, "canonical actual disconnect receipt remains pending while Game TCP is live");
            reader = ReadFrames();
            // Explicit test provisioning only; no LoginNetwork, RSA handshake or fabricated account cache.
            actualConnection.AccountId = accountId; actualConnection.State = GameState.Lobby;
            StreamManager.Instance.AddToken(accountId, actualConnection.Id);
            AccountManager.Instance.Add(actualConnection);
            if (cohort != null || continuousCombat || skillFamilies) keepAlive = RunKeepAlive();
            var account = AccountManager.Instance.GetAccountDetails(accountId);
            facts["preauthentication"] = new { AccountId = accountId, actual_SessionId = actualSession!.SessionId, encryption_active = actualConnection.EncryptionActive,
                original_AccountManager_Add = true, original_GetAccountDetails = true, account.AccessLevel, original_Stream_AddToken = true, login_or_RSA = false };
            var race = view == null ? Race.Nuian : Race.Hariharan;
            check(actualConnection.Characters.Count == 0 && CharacterManager.Instance.IsCreatable(race, Gender.Male),
                "actual full character templates admit the chosen original race/male fixture account");
            CharacterManager.Instance.Create(actualConnection, characterName, race, Gender.Male, new uint[7], new UnitCustomModelParams(),
                AbilityType.Fight, AbilityType.None, AbilityType.None, requestedLevel);
            check(actualConnection.Characters.Count == 1, "original CharacterManager.Create saved and published exactly one lobby Character");
            var seed = actualConnection.Characters.Values.Single();
            check(seed.Level == requestedLevel && seed.AccessLevel == expectedAccess && seed.ObjId == 0 && WorldManager.Instance.GetCharacterById(seed.Id) == null,
                "original seed has its declared config-derived access and remains unindexed with no Tool ObjectId assignment");
            var acquisition = ReadAcquisition(backend, birth, world, requestedLevel, check);
            WorldMutationGate.Run(world, () => {
                var x = cohort?.Goal.X ?? (skillFamilies ? acquisition.Home.X + 14f : view == null ? acquisition.Home.X + 64f : 15723.26171875f);
                var y = cohort?.Goal.Y ?? (skillFamilies || view == null ? acquisition.Home.Y : 15086.3916015625f);
                var z = world.Template.GetHeight(x, y);
                check(float.IsFinite(z) && z != 0 && WorldManager.Instance.GetZoneId(world.Template, x, y) == backend.Plan.Mapping.SpatialZoneId,
                    "canonical seed uses finite original World height and actual selected spatial zone at the declared test offset");
                var squared = Vector3.DistanceSquared(acquisition.Home, new(x, y, z));
                if (view == null)
                    check(squared > MathF.Max(acquisition.Base * acquisition.Base, acquisition.Effective * acquisition.Effective),
                        "canonical seed is outside both original and fresh effective NPC acquisition ranges");
                else if (!skillFamilies && acquisition.Aggressive)
                    check(squared <= MathF.Min(acquisition.Base * acquisition.Base, acquisition.Effective * acquisition.Effective),
                        "canonical combat seed uses the admitted Goal inside the actual original NPC acquisition ranges");
                seed.Transform.ApplyWorldSpawnPosition(new WorldSpawnPosition { WorldId = 0, ZoneId = backend.Plan.Mapping.SpatialZoneId, X = x, Y = y, Z = z, Yaw = 0 });
                facts[view == null ? "seed_precombat" : "seed_for_canonical_combat"] = new { x, y, z, race = (byte)race, distance_squared = squared,
                    acquisition.Base, acquisition.Effective, acquisition.Raw, acquisition.Source,
                    position_changed_only_before_original_Save_and_LoadAccount = true, no_post_Load_pose_correction = true,
                    no_World_Add_Spawn_Show = true, original_SQL_rounding_is_retained = true };
            });
            check(seed.SaveDirectlyToDatabase(), "original Character seed Save persists its grounded precombat position");
            var characterId = seed.Id;
            actualConnection.LoadAccount();
            check(actualConnection.Characters.ContainsKey(characterId), "original LoadAccount includes the saved Character id");
            var selected = actualConnection.Characters[characterId];
            check(!ReferenceEquals(selected, seed) && selected.ObjId == 0 && actualConnection.ActiveChar == null,
                "original LoadAccount reconstructs the lobby Character from SQL before original Select");
            seed = null!;
            var select = await Send(CSOffsets.CSSelectCharacterPacket, new PacketStream().Write((ulong)characterId).Write(false)).ConfigureAwait(false);
            await Packet(SCOffsets.SCShowCurrentWorldPacket, select).ConfigureAwait(false);
            await Packet(SCOffsets.SCUpdateAdditionalSkillPointPacket, select).ConfigureAwait(false);
            var spawn = await Send(CSOffsets.CSSpawnCharacterPacket, new PacketStream().Write((byte)0)).ConfigureAwait(false);
            await Packet(SCOffsets.SCUnitStatePacket, spawn).ConfigureAwait(false);
            await Wait(() => ReferenceEquals(actualConnection.ActiveChar, selected) && actualConnection.State == GameState.World).ConfigureAwait(false);
            WorldMutationGate.Run(world, () => {
                check(selected!.ObjId != 0 && selected.Transform.InstanceId == 0 && selected.Transform.ZoneId == backend.Plan.Mapping.SpatialZoneId && ReferenceEquals(selected.ParentWorld, world) &&
                    selected.Level == requestedLevel && selected.AccessLevel == expectedAccess && selected.Slots.Length == Character.MaxActionSlots && ReferenceEquals(WorldManager.Instance.GetCharacterByObjId(selected.ObjId), selected),
                    "original 4C assigns and globally indexes the exact full-loaded Main0 Character");
                check(actualConnection.BackendSession == null && backend.Registry.PlayerSessionCount == (cohort?.EntryOrder ?? 0) && !backend.Directory.TryGetLive(backend.Owner.Ticket.ActorAssignment.Endpoint, selected.ObjId, out _),
                    "before actual Notify there is no prepared backend actualSession, lease or Player BEGIN");
                facts["after_Select_and_SpawnPacket_before_Notify"] = Snapshot(selected);
            });
            var notify = await Send(CSOffsets.CSNotifyInGamePacket, new PacketStream()).ConfigureAwait(false);
            var notifyTail = await Packet(SCOffsets.SCReturnAccountStatusPacket, notify).ConfigureAwait(false);
            await Wait(() => actualConnection.BackendSession != null).ConfigureAwait(false);
            var exactBackend = actualConnection.BackendSession;
            await actualConnection.BackendAdmission.WaitAsync(ct).ConfigureAwait(false); // Never awaited under the World gate.
            check(backend.Directory.TryGetLive(backend.Owner.Ticket.ActorAssignment.Endpoint, selected!.ObjId, out var live),
                "actual Notify/Spawn hooks admit the exact Player in the existing production owner");
            var playerLife = GoWorldDirectLifeHandle.From(live);
            check(playerLife.Kind == GoActorKind.Player && playerLife.Assignment == birth.Life.Assignment && backend.Registry.PlayerSessionCount == (cohort?.EntryOrder ?? 0) + 1,
                "canonical Player and NPC share one assignment with one exact actualSession lease");
            var completed = await Send(CSOffsets.CSNotifyInGameCompletedPacket, new PacketStream()).ConfigureAwait(false);
            var completedTail = await Packet(SCOffsets.SCLoadCraftOrderEntryPacket, completed).ConfigureAwait(false);
            WorldMutationGate.Run(world, () => {
                check(ReferenceEquals(actualConnection.BackendSession, exactBackend) && ReferenceEquals(exactBackend.Character, selected) &&
                    selected.WorldEntryCompleted && selected.IsOnline && selected.IsVisible && ReferenceEquals(world.GetUnit(selected.ObjId), selected),
                    "original NotifyCompleted tail is followed by a released World gate and exact live completed Character");
                facts["canonical_entry"] = new { character = Snapshot(selected), playerLife, session_leases = backend.Registry.PlayerSessionCount,
                    Notify_tail_sequence = notifyTail.Sequence, Completed_CraftOrder_tail_sequence = completedTail.Sequence,
                    full_handler_log_validation_required = "Root runner checks original Notify/Completed log and no dispatch exception/truncation; Live or WorldEntryCompleted alone is insufficient" };
            });
            if (expectedAccess == 50)
                check(CharacterManager.Instance.GetEffectiveAccessLevel(selected) == 50 && AccessLevelManager.Instance.GetLevel("kill") == 50,
                    "explicit GM50 is original persisted/config-derived authority and satisfies the actual kill command permission");
            var observation = await backend.Worker.WaitForEventAsync("actor", 0, ct, e => {
                if (!MatchesTicket(e, backend.Owner.Ticket) || !e.TryGetProperty("actor", out var a) ||
                    !a.TryGetProperty("Kind", out var kind) || kind.GetString() != "actor_observation" ||
                    !a.TryGetProperty("HasObservation", out var hasObservation) || !hasObservation.GetBoolean()) return false;
                var ack = a.GetProperty("ObservationAck");
                return ack.GetProperty("Epoch").GetUInt64() == playerLife.Assignment.Epoch &&
                    ack.GetProperty("ZoneID").GetUInt32() == playerLife.Assignment.Endpoint.ZoneId &&
                    ack.GetProperty("InstanceID").GetUInt32() == playerLife.Assignment.Endpoint.InstanceId &&
                    ack.GetProperty("RuntimeWorldID").GetUInt32() == world.Id && ack.GetProperty("CoordinateFrame").GetInt32() == 1 &&
                    ack.GetProperty("WorldStateRevision").GetUInt64() > 0 && MatchesLife(ack.GetProperty("Actor"), playerLife);
            }).ConfigureAwait(false);
            facts["Player_H4_ACK_event"] = observation.Clone();
            facts["cohort_slot"] = cohort?.Slot;
            facts["expected_encounter"] = cohort?.ExpectedEncounter;
            facts["event_start"] = cohort?.EventStart;
            facts["character_name"] = characterName;
            if (cohort != null) await cohort.AfterEntry(selected, playerLife).ConfigureAwait(false);
            DateTime loginBeforeEOF = default, eofUtc = default;
            var eofJoined = false;
            async Task CloseAndJoinEOF()
            {
                check(!WorldMutationGate.IsAnyEnteredByCurrentThread, "actual canonical EOF and joins run outside every World gate");
                if (eofJoined) return;
                if (cohort?.ActiveTargetControlWithInput != null || cohort?.EntryControl != null || cohort?.EntryControlWithInput != null)
                {
                    // The short corpse-Stop control can finish before the first
                    // unchanged ten-second keepalive. Wait for the actual Pong;
                    // do not bypass the shared EOF evidence or retime the NPC.
                    await Wait(() => { lock (frameGate) return keepAliveEvidence.Count > 0; }).ConfigureAwait(false);
                }
                await StopKeepAlive().ConfigureAwait(false);
                check(cohort == null && !continuousCombat && !skillFamilies || keepAliveEvidence.Count > 0,
                    "each configured canonical connection has an observed original Ping/Pong before its intentional EOF");
                loginBeforeEOF = ReadAccountLoginUtc(accountId); eofUtc = DateTime.UtcNow;
                intentionalEOF = true; client.Close();
                await disconnect!.WaitAsync(ct).ConfigureAwait(false);
                await reader!.ConfigureAwait(false);
                eofJoined = true;
            }
            if (view != null)
            {
                if (skillFamilies)
                {
                    facts["scope"] = "actual canonical Game TCP and original World skill families; Scene FSM omitted by existing optional config, explicit typed target stimulus, no AI/chase/return or Leap movement acceptance";
                    facts["skill_families_control"] = await Probe.RunCanonicalSkillFamiliesAsync(output, backend, world,
                        birth, selected, playerLife, cohort?.SkillFamilyCase ?? throw new InvalidOperationException("Skill-family case missing"),
                        CloseAndJoinEOF, ct, check).ConfigureAwait(false);
                    check(eofJoined, "skill-family control joins actual canonical EOF before common persistence checks");
                }
                else if (cohort?.EntryControlWithInput != null)
                {
                    facts["scope"] = cohort.EntryControlScope;
                    var control = await cohort.EntryControlWithInput(selected, playerLife, Send, CloseAndJoinEOF).ConfigureAwait(false);
                    check(control.TryGetValue("passed", out var held) && held is true && eofJoined, "entry input control joins actual EOF before common SQL/session checks");
                    facts["entry_control"] = control;
                }
                else if (cohort?.EntryControl != null)
                {
                    facts["scope"] = cohort.EntryControlScope ?? "actual canonical entry/blocked original route/worker survival/EOF; no combat in this negative control";
                    var control = await cohort.EntryControl(selected, playerLife, CloseAndJoinEOF).ConfigureAwait(false);
                    check(control.TryGetValue("passed", out var held) && held is true && eofJoined, "entry route control joins actual EOF before common SQL/session checks");
                    facts["entry_control"] = control;
                }
                else
                {
                facts["scope"] = cohort?.ActiveTargetControlWithInput != null
                    ? "actual canonical entry, original GM death/ReplicaRETIRE and EOF Stop control; no B combat/return, no login/RSA"
                    : "actual application canonical Character entry and original CS/obstacle/Basic combat/EOF/return; provisioned preauthenticated TCP, no login/RSA";
                var combat = await Probe.RunCanonicalCombatJourneyAsync(output, backend, world, birth, selected, playerLife,
                    view, routePath!, Send, CloseAndJoinEOF, ct, check, cohort, continuousCombat).ConfigureAwait(false);
                check(combat.TryGetValue("passed", out var combatPassed) && combatPassed is true && eofJoined,
                    "configured canonical journey or explicit control joins real EOF before common SQL/session lifecycle checks");
                facts["combat_journey"] = combat;
                if (continuousCombat) facts["continuous_combat"] = combat["continuous_combat"];
                }
            }
            else
            {
                WorldMutationGate.Run(world, () => {
                    check(!selected.IsInBattle && world.SlaveManager.GetActiveSlaveByOwnerObjId(selected.ObjId) == null && selected.Hp > 0,
                        "fresh canonical leave preconditions are real nonbattle/noSlave/live, with no flag or HP rewrite");
                    facts["before_Leave"] = Snapshot(selected);
                });
                var leaveWatch = Stopwatch.StartNew();
                var leave = await Send(CSOffsets.CSLeaveWorldPacket, new PacketStream().Write((byte)1)).ConfigureAwait(false);
                var prepare = await Packet(SCOffsets.SCPrepareLeaveWorldPacket, leave).ConfigureAwait(false);
                var prepareRaw = Convert.FromHexString(prepare.Hex);
                check(prepareRaw.Length == 14 && BinaryPrimitives.ReadInt32LittleEndian(prepareRaw.AsSpan(8)) == 10000 && prepareRaw[12] == 1 && prepareRaw[13] == 0,
                    "original CharacterSelect Leave advertises its unchanged real ten-second delay");
                var granted = await Packet(SCOffsets.SCLeaveWorldGrantedPacket, leave).ConfigureAwait(false);
                var lobbyState = await Packet(PPOffsets.ChangeStatePacket, leave, 2).ConfigureAwait(false);
                check(Convert.FromHexString(granted.Hex).AsSpan(8).SequenceEqual(new byte[] { 1 }) &&
                    BinaryPrimitives.ReadInt32LittleEndian(Convert.FromHexString(lobbyState.Hex).AsSpan(6)) == 0,
                    "original leave publishes CharacterSelect grant and Lobby ChangeState over the still-open TCP socket");
                await Wait(() => actualConnection.ActiveChar == null && actualConnection.BackendSession == null && actualConnection.State == GameState.Lobby && backend.Registry.PlayerSessionCount == 0).ConfigureAwait(false);
                var actualLeaveTask = ExistingBackendLeaveTask(actualConnection);
                await actualLeaveTask.WaitAsync(ct).ConfigureAwait(false); // The retained production Task, not the original ten-second timer Task.
                check(actualLeaveTask.IsCompletedSuccessfully, "the actual backend Character leave task joins after retirement, original cleanup and lease release");
                WorldMutationGate.Run(world, () => {
                    check(world.GetUnit(selected.ObjId) == null && WorldManager.Instance.GetCharacterByObjId(selected.ObjId) == null &&
                        !backend.Directory.TryGetLive(backend.Owner.Ticket.ActorAssignment.Endpoint, selected.ObjId, out _) &&
                        backend.Owner.TryGetNpc(birth.ObjId, out _, out var remainingNpcLife) && remainingNpcLife == birth.Life,
                        "orderly canonical leave retires the exact Player and both indices while preserving NPC authority");
                });
                var retired = await backend.Worker.WaitForEventAsync("actor", 0, ct, e => {
                    if (!MatchesTicket(e, backend.Owner.Ticket) || !e.TryGetProperty("actor", out var a) ||
                        !a.TryGetProperty("Kind", out var kind) || kind.GetString() != "context" ||
                        !a.TryGetProperty("HasReceipt", out var hasReceipt) || !hasReceipt.GetBoolean()) return false;
                    var receipt = a.GetProperty("Receipt");
                    return receipt.GetProperty("Operation").GetInt32() == 4 && receipt.GetProperty("Epoch").GetUInt64() == playerLife.Assignment.Epoch &&
                        receipt.GetProperty("Revision").GetUInt64() == 2 && receipt.GetProperty("Status").GetInt32() == 1 && MatchesLife(receipt, playerLife);
                }).ConfigureAwait(false);
                check(!reader.IsCompleted && !disconnect.IsCompleted && actualSession.IsConnected && !actualConnection.IsClosing && HasStreamToken(actualConnection.Id),
                    "canonical CharacterSelect leave completes before transport EOF; no implicit disconnect substitutes for leave");
                facts["canonical_leave"] = new { playerLife, elapsed_seconds = leaveWatch.Elapsed.TotalSeconds, advertised_delay_ms = 10000,
                    Player_RETIRE_event = retired.Clone(), session_leases = backend.Registry.PlayerSessionCount, Lobby = actualConnection.State.ToString(), ActiveChar_null = actualConnection.ActiveChar == null,
                    exact_indices_and_Directory_absent = true, TCP_still_open = true, Stream_token_still_present = true, actual_backend_LeaveTask_joined = actualLeaveTask.IsCompletedSuccessfully, initial_timer_Task_not_assumed_join = true };
                facts["SQL_after_orderly_leave_before_EOF"] = ReadSaved(characterId, accountId);
                await CloseAndJoinEOF().ConfigureAwait(false);
            }
            check(disconnect.IsCompletedSuccessfully && GameConnectionTable.Instance.GetConnection(actualConnection.Id) == null && !HasStreamToken(actualConnection.Id),
                "canonical TCP EOF joins actual disconnect completion and removes the exact original table entry");
            var loginAfterEOF = ReadAccountLoginUtc(accountId);
            check(loginAfterEOF > loginBeforeEOF && loginAfterEOF >= eofUtc.AddSeconds(-1) && loginAfterEOF <= DateTime.UtcNow.AddSeconds(1),
                "original positive-account EOF updates its real UTC last_login after the canonical lifecycle");
            facts["SQL_after_EOF"] = ReadSaved(characterId, accountId);
            facts["canonical_EOF"] = new { loginBeforeEOF, loginAfterEOF, eofUtc, disconnect_completion_joined = true, table_absent = true, Stream_token_absent = true, account_positive = accountId,
                no_Guest_account_zero = CountGuestAccounts() == 0, no_login_authentication_claimed = true };
            check(CountGuestAccounts() == 0, "canonical positive-account EOF still never creates account zero");
            facts["passed"] = true;
        }
        catch (Exception error) { primary = error; }
        finally
        {
            intentionalEOF = true;
            try { await StopKeepAlive().ConfigureAwait(false); } catch (Exception error) { cleanup.Add(error); }
            client.Close();
            if (disconnect != null)
                try { await disconnect.ConfigureAwait(false); } catch (Exception error) { cleanup.Add(error); }
            if (reader != null)
                try { await reader.ConfigureAwait(false); } catch (Exception error) { cleanup.Add(error); }
            if (readerFailure != null) cleanup.Add(readerFailure);
            facts["passed"] = primary == null && cleanup.Count == 0 && facts["passed"] is true;
            facts["primary_error"] = primary?.ToString(); facts["cleanup_errors"] = cleanup.Select(x => x.ToString()).ToArray();
            facts["capture_limits"] = new { MaxFrames, MaxBytes, capturedBytes };
            facts["original_keepalive"] = new { requested = cohort != null || continuousCombat, interval_seconds = 10,
                joined_before_transport_close = keepAlive == null || keepAlive.IsCompleted,
                actual_Ping_Pong = keepAliveEvidence.ToArray(), failure = keepAliveFailure?.ToString(),
                direct_LastPing_or_watchdog_mutation = false };
            lock (frameGate) facts["Game_frames"] = frames.ToArray();
            File.WriteAllText(Path.Combine(output, "canonical-character-session.json"), JsonSerializer.Serialize(facts, new JsonSerializerOptions { WriteIndented = true }));
        }
        if (primary != null || cleanup.Count != 0)
            throw new AggregateException("Canonical Character session/cleanup failed", primary == null ? cleanup : cleanup.Prepend(primary));
        return facts;
    }

    static bool MatchesTicket(JsonElement element, GoZoneBackendTicket expected)
    {
        if (!element.TryGetProperty("ticket", out var actual)) return false;
        var fields = JsonSerializer.SerializeToElement(expected.Activation);
        foreach (var field in fields.EnumerateObject())
            if (field.Name != "command" && (!actual.TryGetProperty(field.Name, out var value) || value.GetUInt64() != field.Value.GetUInt64())) return false;
        return true;
    }
    static bool MatchesLife(JsonElement value, GoWorldDirectLifeHandle expected) =>
        value.GetProperty("Token").GetUInt64() == expected.Token && value.GetProperty("ID").GetUInt32() == expected.ObjId &&
        value.GetProperty("Kind").GetByte() == (byte)expected.Kind &&
        GoActorDigest.Read(value.GetProperty("SnapshotSHA256").EnumerateArray().Select(x => x.GetByte()).ToArray()) == expected.SnapshotSha256;
    static Task ExistingBackendLeaveTask(GameConnection connection)
    {
        var type = typeof(GameConnection);
        var gate = type.GetField("_backendGate", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(connection)!;
        lock (gate)
            return type.GetField("_backendLeave", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(connection) as Task
                ?? throw new InvalidOperationException("Original backend leave did not publish its retained completion Task");
    }

    internal static byte ResolveRequestedLevel(byte originalDefault)
    {
        var value=Environment.GetEnvironmentVariable("AAEMU_ZONEGO_CHARACTER_LEVEL");
        if(value==null)return originalDefault;
        if(Environment.GetEnvironmentVariable("AAEMU_ZONEGO_FOCUS_SCENARIO")==null ||
            !byte.TryParse(value,NumberStyles.None,CultureInfo.InvariantCulture,out var level)||level==0)
            throw new ArgumentException("Character level override requires a focused scenario and positive byte level");
        return level;
    }

    internal static (byte NpcLevel,float BaseRange,bool Aggressive,object Source) ReadAcquisitionSource(
        uint templateId, byte targetLevel, Action<bool,string> check, string directory="Data")
    {
        using var connection = AAEmu.Game.Utils.DB.SQLite.CreateConnection(directory);
        using var command = connection.CreateCommand();
        command.CommandText = "SELECT n.level,n.model_id,n.use_range_mod,n.aggression,n.attack_start_range_scale,n.sight_range_scale,n.sight_fov_scale,m.sub_type,m.sub_id,a.attack_start_range,a.sight_range,a.sight_fov FROM npcs n JOIN models m ON m.id=n.model_id JOIN actor_models a ON a.id=m.sub_id WHERE n.id=@npc";
        command.Parameters.AddWithValue("@npc", templateId);
        using var r = command.ExecuteReader();
        check(r.Read(), "original compact contains the NPC/model/ActorModel acquisition source rows");
        var npcLevel = (byte)Math.Clamp(Convert.ToInt32(r["level"], CultureInfo.InvariantCulture), 0, 255);
        var model = Convert.ToUInt32(r["model_id"]); var actor = Convert.ToUInt32(r["sub_id"]);
        var subtype = Convert.ToString(r["sub_type"]); var rangeMod = Convert.ToString(r["use_range_mod"]);
        var aggression = Convert.ToString(r["aggression"]);
        var scale = Convert.ToSingle(r["attack_start_range_scale"], CultureInfo.InvariantCulture);
        var attack = Convert.ToSingle(r["attack_start_range"], CultureInfo.InvariantCulture);
        var source = new { template_id = templateId, npc_level = npcLevel, target_level = targetLevel, model, actor, subtype, use_range_mod = rangeMod, aggression, attack_start_range_scale = scale,
            attack_start_range = attack, sight_range_scale = Convert.ToSingle(r["sight_range_scale"], CultureInfo.InvariantCulture),
            sight_fov_scale = Convert.ToSingle(r["sight_fov_scale"], CultureInfo.InvariantCulture),
            sight_range = Convert.ToSingle(r["sight_range"], CultureInfo.InvariantCulture), sight_fov = Convert.ToSingle(r["sight_fov"], CultureInfo.InvariantCulture) };
        // This Tool admits one source-qualified ground representative. It must
        // use its original bear model/actor, never the old humanoid seed.
        var knownModel = model == 10 && actor == 1 || templateId == 7648 && model == 219 && actor == 77 && npcLevel == 3;
        check(knownModel && subtype == "ActorModel" && (rangeMod is "t" or "f") && (aggression is "t" or "f") && !r.Read(),
            "canonical seed consumes its actual NPC/model source without borrowing another template");
        // Native formula5 clamps to1 when NPC level is at least Player level.
        // These ordinary idle/reactive cohorts use that exact closed branch;
        // no approximation for another level domain is introduced by this Tool.
        check(rangeMod == "f" || npcLevel >= targetLevel,
            "range-modified seed is in the original formula5 clamp1 level branch");
        var baseRange=attack*scale;
        check(float.IsFinite(baseRange)&&baseRange>0,"original acquisition source yields a finite positive range");
        return (npcLevel,baseRange,aggression=="t",source);
    }

    static (Vector3 Home, float Base, float Effective, double Raw, bool Aggressive, object Source) ReadAcquisition(
        GoZoneBackendHost backend, GoZoneBackendHostBirth birth, WorldInstance world, byte targetLevel, Action<bool, string> check)
    {
        Vector3 home = default; double raw = double.NaN; uint templateId = 0; byte npcLevel = 0;
        WorldMutationGate.Run(world, () => {
            check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life,
                "precombat seed samples the exact live original NPC under its productive World gate");
            home = npc.Transform.World.Position; raw = npc.CalculateWithBonuses(0, UnitAttribute.AggroRangeMul);
            templateId = npc.TemplateId; npcLevel = npc.Level;
        });
        var data=ReadAcquisitionSource(templateId,targetLevel,check);
        check(data.NpcLevel==npcLevel,"live original NPC level still matches its source, not a preflight override");
        var baseRange=data.BaseRange;
        check(double.IsFinite(raw) && raw >= int.MinValue && raw <= int.MaxValue && Math.Truncate(raw) == raw && (double)(float)raw == raw,
            "fresh World range getter is exact finite signed32/integral/f32 as required by the existing mobility contract");
        var factor = ((float)(int)raw + 100f) / 100f; var effective = baseRange * factor;
        check(float.IsFinite(baseRange) && baseRange > 0 && float.IsFinite(effective) && effective >= 0,
            "existing Go acquisition source arithmetic yields finite ranges without hardcoded25");
        return (home, baseRange, effective, raw, data.Aggressive, data.Source);
    }

    static object ReadSaved(uint characterId, uint accountId = AccountId)
    {
        using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection();
        using var command = connection.CreateCommand();
        command.CommandText = "SELECT DATABASE()";
        if (Convert.ToString(command.ExecuteScalar()) != "zonego_full") throw new InvalidOperationException("Canonical SQL diagnostics require isolated zonego_full");
        command.CommandText = "SELECT c.id,c.account_id,c.hp,c.mp,c.zone_id,c.x,c.y,c.z,OCTET_LENGTH(c.slots) AS slots_bytes,a.last_login FROM characters c JOIN accounts a ON a.account_id=c.account_id WHERE c.id=@id AND c.account_id=@account";
        command.Parameters.AddWithValue("@id", characterId); command.Parameters.AddWithValue("@account", accountId);
        using var reader = command.ExecuteReader();
        if (!reader.Read()) throw new InvalidOperationException("Original canonical Character Save row is missing");
        return new { characterId, AccountId = accountId, hp = reader.GetInt32("hp"), mp = reader.GetInt32("mp"), zone = reader.GetUInt32("zone_id"),
            x = reader.GetFloat("x"), y = reader.GetFloat("y"), z = reader.GetFloat("z"), slots_bytes = reader.GetInt32("slots_bytes"), last_login = reader.GetDateTime("last_login"),
            original_Save_after_Delete = true, raw_World_pose_bit_equality_claimed = false };
    }
    static DateTime ReadAccountLoginUtc(uint accountId = AccountId)
    {
        using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection(); using var command = connection.CreateCommand();
        command.CommandText = "SELECT last_login FROM accounts WHERE account_id=@account";
        command.Parameters.AddWithValue("@account", accountId);
        using var reader = command.ExecuteReader();
        if (!reader.Read() || reader.IsDBNull(reader.GetOrdinal("last_login")))
            throw new InvalidOperationException("Original positive account timestamp is missing");
        // The production connector allows MySqlDateTime values from untyped
        // ExecuteScalar. Use its original typed reader conversion, as ReadSaved
        // and AccountManager do, rather than requiring the scalar CLR type.
        return DateTime.SpecifyKind(reader.GetDateTime("last_login"), DateTimeKind.Utc);
    }
    static bool HasStreamToken(uint sessionId)
    {
        var tokens = (IReadOnlyDictionary<uint, uint>)typeof(StreamManager).GetField("_accounts", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(StreamManager.Instance)!;
        return tokens.ContainsKey(sessionId);
    }
    static long CountGuestAccounts()
    {
        using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection(); using var command = connection.CreateCommand();
        command.CommandText = "SELECT COUNT(*) FROM accounts WHERE account_id=0"; return Convert.ToInt64(command.ExecuteScalar());
    }
}
