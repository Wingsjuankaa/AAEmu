using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using System.Numerics;
using System.Reflection;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.Game.Models.Game.World;

static partial class Probe
{
    static ToolSocketIngress? activeGameSocket;

    // The fixture provisions the existing canonical Character; it does not
    // authenticate a client or manufacture a login/RSA/character-select exchange.
    sealed class ToolSocketIngress : IAsyncDisposable
    {
        internal const uint Account = 0x7f000001;
        readonly string output;
        readonly TcpClient client = new(AddressFamily.InterNetwork) { NoDelay = true };
        readonly object framesGate = new();
        readonly List<byte[]> frames = [];
        readonly SemaphoreSlim sending = new(1, 1);
        readonly AAEmu.Game.Models.AppConfiguration.NetworkConfig? priorNetwork;
        Task reader = Task.CompletedTask;
        int frameBytes;
        volatile bool closing;
        bool disposed;
        volatile Exception? readerError;
        internal GameConnection Connection { get; private set; } = null!;
        internal int Port { get; private set; }
        ToolSocketIngress(string output)
        {
            this.output = output;
            var config = AAEmu.Game.Models.AppConfiguration.Instance;
            priorNetwork = config.Network;
            config.Network = new() { Host = IPAddress.Loopback.ToString() };
        }
        internal byte[][] Frames { get { lock (framesGate) return frames.Select(f => f.ToArray()).ToArray(); } }
        internal static async Task<ToolSocketIngress> OpenAsync(string output)
        {
            var ingress = new ToolSocketIngress(output);
            try
            {
                var temporary = new TcpListener(IPAddress.Loopback, 0);
                temporary.Start(); ingress.Port = ((IPEndPoint)temporary.LocalEndpoint).Port; temporary.Stop();
                var config = AAEmu.Game.Models.AppConfiguration.Instance.Network;
                config.Host = IPAddress.Loopback.ToString(); config.Port = checked((ushort)ingress.Port);
                GameNetwork.Instance.Start(); // Original full packet registration and Commons.Server.
                var server = (Server)typeof(GameNetwork).GetField("_server", BindingFlags.Instance | BindingFlags.NonPublic)!
                    .GetValue(GameNetwork.Instance)!;
                Check(server.IsStarted, "original GameNetwork listener starts on an isolated loopback port");
                await ingress.client.ConnectAsync(IPAddress.Loopback, ingress.Port);
                var local = ingress.client.Client.LocalEndPoint!;
                Session? accepted = null;
                await Until(() => (accepted = server.GetSession(s => Equals(s.RemoteEndPoint, local))) != null,
                    "original Commons session is matched by the actual TCP endpoint");
                var exact = GameConnectionTable.Instance.GetConnection(accepted!.SessionId);
                Check(exact != null && ReferenceEquals(typeof(GameConnection).GetField("_session", BindingFlags.Instance | BindingFlags.NonPublic)!
                    .GetValue(exact), accepted) && exact.ActiveChar == null && !exact.EncryptionActive,
                    "original OnConnect owns the exact unauthenticated GameConnection table entry");
                ingress.Connection = exact;
                Check(!exact.DisconnectCompletion.IsCompleted, "the actual live Game connection exposes a pending disconnect completion");
                exact.AccountId = Account; // Explicit preauthenticated DATA fixture, not AccountManager.Login/Add.
                StreamManager.Instance.AddToken(Account, exact.Id);
                Check(ingress.HasStreamToken(), "original stream-token registry contains the provisioned session token");
                try { await VerifyGameSessionLifecycleControls(exact); }
                finally { Save(Path.Combine(output, "game-session-lifecycle-controls.json"), GameSessionLifecycleControlsReport!); }
                ingress.reader = ingress.ReadServerFramesAsync();
                Check(Interlocked.CompareExchange(ref activeGameSocket, ingress, null) == null, "one actual Game socket fixture");
                return ingress;
            }
            catch (Exception primary)
            {
                try { await ingress.DisposeAsync(); }
                catch (Exception cleanup) { throw new AggregateException("Game socket setup and cleanup failed", primary, cleanup); }
                throw;
            }
        }
        bool HasStreamToken()
        {
            var tokens = (System.Collections.Concurrent.ConcurrentDictionary<uint, uint>)typeof(StreamManager)
                .GetField("_accounts", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(StreamManager.Instance)!;
            return tokens.ContainsKey(Connection.Id);
        }
        async Task ReadServerFramesAsync()
        {
            var buffer = new byte[8192]; PacketStream? pending = null;
            try
            {
                var stream = client.GetStream();
                while (true)
                {
                    var n = await stream.ReadAsync(buffer);
                    if (n == 0) break;
                    pending ??= new PacketStream(); pending.Insert(pending.Count, buffer, 0, n);
                    if (pending.Count > 65537 + buffer.Length) throw new IOException("Game TCP reader pending byte budget exceeded");
                    while (pending is { Count: > 0 })
                    {
                        var status = LengthPrefixedFrames.TryTake(ref pending, LengthPrefixedFrames.MinOpcodePayloadBytes, out var frame);
                        if (status == LengthPrefixedFrameResult.NeedMore) break;
                        if (status != LengthPrefixedFrameResult.GotFrame) throw new IOException("original Game SC socket frame has an invalid length");
                        var raw = frame!.GetBytes();
                        lock (framesGate)
                        {
                            if (frames.Count >= 8192 || raw.Length > 8 * 1024 * 1024 - frameBytes)
                                throw new InvalidOperationException("Game SC socket capture budget exceeded");
                            frames.Add(raw); frameBytes += raw.Length;
                        }
                    }
                }
                if (!closing && pending is { Count: > 0 }) throw new IOException("Game socket ended with an incomplete SC frame");
            }
            catch (Exception e) when (closing && (e is IOException or ObjectDisposedException or SocketException)) { }
            catch (Exception e) { readerError = e; throw; }
        }
        internal async Task<CsDecodeReport> SendInputAsync(byte[] body, Action fragmented)
        {
            await sending.WaitAsync();
            var fullHex = "";
            try
            {
                Check(!closing && readerError == null && !reader.IsFaulted, "actual Game TCP input remains open");
                var connection = Connection; var character = connection.ActiveChar!;
                Check(character != null && ReferenceEquals(character.Connection, connection) &&
                    ReferenceEquals(GameConnectionTable.Instance.GetConnection(connection.Id), connection) && connection.LastPacket == null,
                    "TCP input selects the original exact canonical Character connection");
                var raw = new PacketStream(body) { StrictReads = true };
                Check(raw.ReadBc() == character.ObjId && raw.ReadByte() == (byte)MoveTypeEnum.Unit,
                    "actual TCP body addresses the canonical self UnitMove");
                var move = new UnitMoveType(); move.Read(raw);
                Check(body.Length == 36 && raw.LeftBytes == 0, "actual TCP input retains the original complete UnitMove body");
                var expected = new Vector3(move.X, move.Y, move.Z);
                var before = character.Transform.World.Position; var hp = character.Hp;
                var activity = character.LastPacketActivityTime.Ticks;
                var packet = new PacketStream().Write((byte)0xdd).Write((byte)1).Write((byte)0).Write((byte)0)
                    .Write((ushort)CSOffsets.CSMoveUnitPacket).Write(body, false);
                var frame = new PacketStream().Write(packet).GetBytes(); fullHex = Convert.ToHexString(frame);
                var senderThread = Environment.CurrentManagedThreadId;
                var outside = !WorldMutationGate.IsAnyEnteredByCurrentThread;
                await client.GetStream().WriteAsync(frame.AsMemory(0, 3));
                await Until(() => connection.LastPacket?.Count == 3 || readerError != null,
                    "original socket OnReceive buffers the first three bytes");
                Check(readerError == null && character.Transform.World.Position == before && character.Hp == hp &&
                    character.LastPacketActivityTime.Ticks == activity,
                    "incomplete actual TCP frame changes neither pose nor HP/activity before Decode");
                fragmented();
                await client.GetStream().WriteAsync(frame.AsMemory(3));
                await Until(() => (character.Transform.World.Position == expected && character.LastPacketActivityTime.Ticks > activity) || readerError != null,
                    "original socket OnReceive/Decode executes at the exact quantized World pose");
                WorldMutationGate.Run(character.ParentWorld, () => Check(readerError == null && !reader.IsFaulted &&
                    connection.LastPacket == null && ReferenceEquals(connection.ActiveChar, character) &&
                    character.Transform.World.Position == expected && character.LastPacketActivityTime.Ticks > activity,
                    "actual TCP frame is drained and pose/activity revalidated after original Decode releases the World gate"));
                return new(senderThread, 0, outside, !WorldMutationGate.IsAnyEnteredByCurrentThread,
                    true, 3, frame.Length, fullHex, true, activity, character.LastPacketActivityTime.Ticks,
                    "real loopback GameNetwork/Commons.Session/OnConnect/OnReceive; preauthenticated fixture; plaintext level1; client sender thread only; server callback thread ID not observed; no login/RSA claim",
                    "TCP client sender; server execution confirmed only by pose/activity and source path", null);
            }
            catch (Exception e) { throw new InvalidOperationException("actual Game TCP input failed; full_frame_hex=" + fullHex, e); }
            finally { sending.Release(); }
        }
        internal async Task CloseAndDrainAsync(Scene? scene = null, Character? exactCharacter = null)
        {
            Character? character = exactCharacter ?? Connection?.ActiveChar;
            WorldInstance? world = character?.ParentWorld;
            Exception? failure = null;
            try
            {
                if (!closing) { closing = true; client.Close(); }
                if (Connection != null)
                {
                    await Until(() => Connection.IsClosing, "original TCP EOF publishes its disconnect task before joining cleanup");
                    await Connection.DisconnectCompletion.WaitAsync(TimeSpan.FromSeconds(10));
                    Check(!ReferenceEquals(GameConnectionTable.Instance.GetConnection(Connection.Id), Connection),
                        "original Game disconnect removes its exact connection table entry");
                    Check(!HasStreamToken(), "original Game disconnect removes the actual provisioned stream token");
                }
                await reader.WaitAsync(TimeSpan.FromSeconds(5));
                if (readerError != null) throw readerError;
            }
            catch (Exception error) { failure = error; throw; }
            finally
            {
                try
                {
                    object? characterState = null;
                    if (character != null && world != null)
                        WorldMutationGate.Run(world, () => characterState = new {
                            character.Id, character.ObjId, world_id = world.Id,
                            world_index_is_exact = ReferenceEquals(world.GetBaseUnit(character.ObjId), character),
                            world_index_absent = world.GetBaseUnit(character.ObjId) == null,
                            global_index_is_exact = ReferenceEquals(AAEmu.Game.Core.Managers.World.WorldManager.Instance.GetCharacterByObjId(character.ObjId), character),
                            global_index_absent = AAEmu.Game.Core.Managers.World.WorldManager.Instance.GetCharacterByObjId(character.ObjId) == null,
                            hp = character.Hp, mp = character.Mp, mutation_gate_present = world.MutationGate != null });
                    Save(Path.Combine(output, scene == null ? "game-socket-final-stop-state.json" : "game-socket-close-state.json"), new {
                        connection_id = Connection?.Id, closing,
                        connection_is_closing = Connection?.IsClosing,
                        table_is_exact = Connection != null && ReferenceEquals(GameConnectionTable.Instance.GetConnection(Connection.Id), Connection),
                        token_present = Connection != null && HasStreamToken(),
                        disconnect_completed = Connection?.DisconnectCompletion.IsCompleted,
                        disconnect_succeeded = Connection?.DisconnectCompletion.IsCompletedSuccessfully,
                        disconnect_faulted = Connection?.DisconnectCompletion.IsFaulted,
                        player_session_count = scene?.Registry.PlayerSessionCount,
                        owner = scene?.First.Summary,
                        scope_fenced = scene == null ? (bool?)null : scene.Registry.IsKeyFenced(scene.First.Ticket.Key),
                        character = characterState, primary_error = failure?.ToString(),
                        original_cleanup_success = failure == null,
                        automatic_repair_claimed = false, weak_reference_or_RAM_claimed = false });
                }
                catch (Exception diagnostic)
                {
                    if (failure != null) throw new AggregateException("socket cleanup failed and its detached diagnostic also failed", failure, diagnostic);
                    throw;
                }
                finally { character = null; world = null; exactCharacter = null; scene = null; }
            }
        }
        internal object ReadPersistence(uint characterId, int hp, int mp)
        {
            using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection();
            using var command = connection.CreateCommand();
            command.CommandText = "SELECT account_id,access_level,last_login FROM accounts WHERE account_id=@account";
            command.Parameters.AddWithValue("@account", Account);
            DateTime lastLogin;
            using (var r = command.ExecuteReader())
            {
                Check(r.Read() && r.GetUInt32(0) == Account && r.GetInt32(1) == 0, "isolated original account exists without GM/authentication grant");
                lastLogin = r.GetDateTime(2); Check(lastLogin > new DateTime(2000, 1, 1), "original logout updates the actual account timestamp");
            }
            command.CommandText = "SELECT account_id,hp,mp,zone_id,x,y,z,OCTET_LENGTH(slots),created_at FROM characters WHERE id=@character";
            command.Parameters.AddWithValue("@character", characterId);
            object stored;
            using (var r = command.ExecuteReader())
            {
                Check(r.Read() && r.GetUInt32(0) == Account && r.GetInt32(1) == hp && r.GetInt32(2) == mp && r.GetUInt32(3) == 179 &&
                    r.GetInt32(7) == Character.MaxActionSlots && r.GetDateTime(8).Year >= 2026,
                    "original Character.Save persists exact account/resources/scope and original empty action slots");
                stored = new { hp = r.GetInt32(1), mp = r.GetInt32(2), zone = r.GetUInt32(3),
                    x = r.GetDouble(4), y = r.GetDouble(5), z = r.GetDouble(6), slots_bytes = r.GetInt32(7) };
            }
            command.CommandText = "SELECT COUNT(*) FROM abilities WHERE owner=@character";
            var abilities = Convert.ToInt32(command.ExecuteScalar());
            Check(abilities == 29, "original CharacterAbilities persists its 29 actual entries");
            command.CommandText = "SELECT COUNT(*) FROM character_zone_scores WHERE owner=@character AND kind=3";
            Check(Convert.ToInt32(command.ExecuteScalar()) == 1, "original GardenScore persists its actual row");
            command.CommandText = "SELECT COUNT(*) FROM item_containers WHERE owner_id=@character";
            var containers = Convert.ToInt32(command.ExecuteScalar());
            Check(containers > 0, "original Inventory containers persist through the real ItemManager.Save");
            command.CommandText = "SELECT COUNT(*) FROM items";
            Check(Convert.ToInt32(command.ExecuteScalar()) == 0, "empty Player inventory and transient NPC gear create no persistent item rows");
            return new { Account, characterId, lastLogin, stored, abilities, containers, original_sql_Save_executed = true,
                login_or_account_authentication_claimed = false };
        }
        public async ValueTask DisposeAsync()
        {
            if (disposed) return; disposed = true;
            Exception? failure = null;
            try { await CloseAndDrainAsync(); } catch (Exception e) { failure = e; }
            try
            {
                using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(10));
                await GameNetwork.Instance.StopAsync(timeout.Token);
            }
            catch (Exception e) { failure = failure == null ? e : new AggregateException(failure, e); }
            finally
            {
                client.Dispose();
                AAEmu.Game.Models.AppConfiguration.Instance.Network = priorNetwork!;
                Interlocked.CompareExchange(ref activeGameSocket, null, this);
                sending.Dispose();
            }
            if (failure != null) throw failure;
        }
    }
}
