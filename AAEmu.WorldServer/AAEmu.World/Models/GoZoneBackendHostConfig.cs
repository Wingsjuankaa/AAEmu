#nullable enable
using System.Net;
using System.Buffers.Binary;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Models;

/// <summary>Explicit experimental Go composition; disabled leaves Native startup unchanged.</summary>
public sealed class GoZoneBackendHostConfig
{
    public bool Enabled { get; set; }
    public string WorkerExecutable { get; set; } = "/app/zoneworker";
    public string WorkerSha256 { get; set; } = "";
    public string RuntimeConfigPath { get; set; } = "";
    public string RuntimeConfigSha256 { get; set; } = "";
    public int NormalListenPort { get; set; } = 38410;
    public int ActorListenPort { get; set; } = 38412;
    public ulong ActorEpoch { get; set; } = 68000;
    public int StartupTimeoutMilliseconds { get; set; } = 15000;
    public int StopTimeoutMilliseconds { get; set; } = 10000;
    public int CapturePeriodMilliseconds { get; set; } = 50;
    public int MaxActorsPerPump { get; set; } = 2;
    public int CaptureTimeoutMilliseconds { get; set; } = 5000;
    // World bodies outlive their operational Go actors after death. This is a
    // separate resource budget, not a native population or lifetime rule.
    public int CorpseCapacity { get; set; } = 128;
    public int AutomaticBirthTimeoutMilliseconds { get; set; } = 60000;

    // Single-plan callers retain an explicit scalar API. The resource host
    // consumes ReadPlans, validates the whole set before publishing listeners.
    public GoZoneBackendHostPlan ReadPlan()
    {
        var plans = ReadPlans();
        return plans.Count == 1 ? plans[0] : throw new InvalidOperationException("Multiple owners require ReadPlans");
    }

    public IReadOnlyList<GoZoneBackendHostPlan> ReadPlans()
    {
        if (!Enabled) throw new InvalidOperationException("Go backend host was not explicitly selected");
        if (!OperatingSystem.IsLinux()) throw new PlatformNotSupportedException("Go backend host requires a Linux container");
        if (NormalListenPort is < 1024 or > 65535 || ActorListenPort is < 1024 or > 65535 || NormalListenPort == ActorListenPort ||
            ActorEpoch is 0 or > long.MaxValue || StartupTimeoutMilliseconds is < 100 or > 60000 ||
            StopTimeoutMilliseconds is < 100 or > 60000 || CapturePeriodMilliseconds is < 50 or > 60000 ||
            MaxActorsPerPump is < 1 or > 128 || CaptureTimeoutMilliseconds is < 1 or > 3600000 ||
            CorpseCapacity is < 1 or > 65536 || AutomaticBirthTimeoutMilliseconds is < 100 or > 3600000)
            throw new InvalidOperationException("Invalid Go host limits or listener endpoints");
        RequireFile(WorkerExecutable, WorkerSha256, 32 * 1024 * 1024);
        var data = RequireFile(RuntimeConfigPath, RuntimeConfigSha256, 128 * 1024);
        using var document = JsonDocument.Parse(data, new JsonDocumentOptions { MaxDepth = 32 });
        var root = document.RootElement;
        if (root.GetProperty("profile").GetString() != "go-zone-scene-lab-v1")
            throw new InvalidOperationException("Only the accepted explicit SceneV6 backend can be hosted");
        if (root.GetProperty("read_timeout_ms").GetInt32() != 0)
            throw new InvalidOperationException("The persistent host requires explicit context-owned inactivity reads");
        var normal = RequireEndpoint(root.GetProperty("normal_endpoint").GetString());
        var actor = RequireEndpoint(root.GetProperty("actor_endpoint").GetString());
        if (normal.Equals(actor)) throw new InvalidOperationException("Go normal and actor transports must be distinct");
        var zones = root.GetProperty("zones");
        if (zones.ValueKind != JsonValueKind.Array || zones.GetArrayLength() is < 1 or > 32)
            throw new InvalidOperationException("The host requires one to32 distinct explicit Main0 owners");
        var plans = new List<GoZoneBackendHostPlan>(zones.GetArrayLength());
        var keys = new HashSet<GoZoneBackendKey>();
        var spatialScopes = new HashSet<uint>();
        foreach (var zone in zones.EnumerateArray())
        {
            // GetProperty requires every mapping member, including zero. Go remains
            // the authoritative strict config/asset parser before any TCP handshake.
            var owner = zone.GetProperty("owner_zone_id").GetUInt32();
            var join = zone.GetProperty("normal_instance_id").GetUInt32();
            var actorInstance = zone.GetProperty("actor_instance_id").GetUInt32();
            var runtime = zone.GetProperty("runtime_world_id").GetUInt32();
            var transform = zone.GetProperty("transform_instance_id").GetUInt32();
            var spatial = zone.GetProperty("spatial_zone_id").GetUInt32();
            var spawnRoute = zone.GetProperty("world_spawn_route_instance_id").GetUInt32();
            var capacity = zone.GetProperty("capacity").GetInt32();
            var spawns = zone.GetProperty("expected_npc_spawns");
            if (owner is 0 or > int.MaxValue || spatial != owner || join != 0 || actorInstance != 0 || runtime != 0 ||
                transform != 0 || spawnRoute != 0 || capacity is < 1 or > 128 || MaxActorsPerPump > capacity || CorpseCapacity < capacity ||
                spawns.ValueKind != JsonValueKind.Array || spawns.GetArrayLength() < 1 || spawns.GetArrayLength() > capacity)
                throw new InvalidOperationException("Go host requires coherent explicit Main0 mapping and bounded initial NPC slots");
            var descriptors = spawns.EnumerateArray().Select(GoZoneBackendHostSpawn.Read).ToArray();
            var sceneOwner = zone.TryGetProperty("scene", out var overrideScene) && overrideScene.ValueKind != JsonValueKind.Null ? zone : root;
            var deathRespawn = sceneOwner.TryGetProperty("scene", out var scene) &&
                scene.TryGetProperty("death_respawn", out var deathOption) && deathOption.GetBoolean();
            var respawnSlots = Enumerable.Repeat(deathRespawn, descriptors.Length).ToArray();
            if (zone.TryGetProperty("spawn_scenes", out var bindings) && bindings.ValueKind != JsonValueKind.Null)
            {
                var seen = new HashSet<uint>();
                foreach (var binding in bindings.EnumerateArray())
                {
                    var id = binding.GetProperty("spawner_id").GetUInt32();
                    var slot = Array.FindIndex(descriptors, d => d.SpawnerId == id);
                    if (slot < 0 || !seen.Add(id))
                        throw new InvalidOperationException("Bound population requires one exact original source slot");
                    var boundScene = binding.GetProperty("scene");
                    var boundDeath = boundScene.TryGetProperty("death_respawn", out var option) && option.GetBoolean();
                    if (descriptors.Count(d => d.SpawnerId == id) > 1 &&
                        (boundDeath || !HasOriginalSelfAreaBinding(owner, boundScene)))
                        throw new InvalidOperationException("Repeated bound source slots require the original self-area cohort profile");
                    // Source spawner identity is shared; each original slot still
                    // provisions a separate full World/Go life. The strict Go
                    // preflight authenticates the entire source multiset before
                    // any transport handshake; this reader grants no birth rights.
                    for (var i = 0; i < descriptors.Length; i++)
                        if (descriptors[i].SpawnerId == id) respawnSlots[i] = boundDeath;
                }
            }
            if (!keys.Add(new(owner, join)) || !spatialScopes.Add(spatial))
                throw new InvalidOperationException("Duplicate backend key or spatial scope");
            plans.Add(new(new(owner, join), new(owner, join, runtime, transform, spatial, spawnRoute), capacity,
                descriptors.Length, normal, actor) { InitialNpcSpawns = Array.AsReadOnly(descriptors), CorpseCapacity = CorpseCapacity,
                    DeathRespawn = respawnSlots.Any(enabled => enabled), DeathRespawnSlots = Array.AsReadOnly(respawnSlots) });
        }
        return plans.AsReadOnly();
    }

    private static bool HasOriginalSelfAreaBinding(uint owner, JsonElement scene)
    {
        if (owner != 179 || scene.GetProperty("policy").GetString() != "world-single-damage-roaming3497-lab-v1" ||
            !scene.TryGetProperty("roaming", out var roaming) || !roaming.TryGetProperty("self_area", out var area) ||
            area.ValueKind != JsonValueKind.Object || !roaming.TryGetProperty("idle_source", out var idle) ||
            !area.TryGetProperty("placements", out var placements) || !area.TryGetProperty("zone_origin", out var origin))
            return false;
        return idle.GetProperty("sha256").GetString() == "eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904" &&
            placements.GetProperty("sha256").GetString() == "e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf" &&
            origin.ValueKind == JsonValueKind.Array && origin.GetArrayLength() == 2 && origin[0].GetSingle() == 14336 && origin[1].GetSingle() == 13312;
    }

    private static byte[] RequireFile(string path, string expected, int maxBytes)
    {
        if (!Path.IsPathFullyQualified(path) || expected.Length != 64 || !expected.All(Uri.IsHexDigit))
            throw new InvalidOperationException("Go host files require absolute paths and exact SHA256 hashes");
        var info = new FileInfo(path);
        if (!info.Exists || info.Length is <= 0 || info.Length > maxBytes)
            throw new InvalidOperationException("Go host file is missing or exceeds its explicit budget");
        var data = File.ReadAllBytes(path);
        if (data.Length != info.Length || !Convert.ToHexString(SHA256.HashData(data)).Equals(expected, StringComparison.OrdinalIgnoreCase))
            throw new InvalidOperationException("Go host file SHA256 does not match its declared input");
        return data;
    }

    private static IPEndPoint RequireEndpoint(string? text)
    {
        if (text == null || !IPEndPoint.TryParse(text, out var endpoint) || !IPAddress.IsLoopback(endpoint.Address) ||
            endpoint.Port is < 1024 or > 65535)
            throw new InvalidOperationException("Go host requires explicit private loopback dial endpoints");
        return endpoint;
    }
}

public sealed record GoZoneBackendHostPlan(GoZoneBackendKey Key, GoZoneBackendMapping Mapping,
    int Capacity, int InitialNpcSlots, IPEndPoint NormalDialEndpoint, IPEndPoint ActorDialEndpoint)
{
    // Immutable provisioning values, not another NPC/actor registry.
    public IReadOnlyList<GoZoneBackendHostSpawn> InitialNpcSpawns { get; init; } = Array.Empty<GoZoneBackendHostSpawn>();
    public int CorpseCapacity { get; init; }
    public bool DeathRespawn { get; init; }
    public IReadOnlyList<bool>? DeathRespawnSlots { get; init; }
    public bool IsDeathRespawnSlot(int slot) => slot >= 0 && slot < InitialNpcSlots &&
        (DeathRespawnSlots == null ? DeathRespawn : slot < DeathRespawnSlots.Count && DeathRespawnSlots[slot]);
}

public readonly record struct GoZoneBackendHostSpawn(uint SpawnerId, uint SpawnerType, byte Member,
    byte Part, ushort Table, uint TemplateId, uint GroupType, uint GroupId, byte GroupMember,
    float X, float Y, float Z, float Heading, float Scale)
{
    internal static GoZoneBackendHostSpawn Read(JsonElement value)
    {
        var spawn = new GoZoneBackendHostSpawn(value.GetProperty("spawner_id").GetUInt32(), value.GetProperty("spawner_type").GetUInt32(),
            OptionalByte(value, "member_index"), OptionalByte(value, "part_index"), OptionalUInt16(value, "table_index"),
            value.GetProperty("template_id").GetUInt32(), OptionalUInt32(value, "group_type"), OptionalUInt32(value, "group_id"),
            OptionalByte(value, "group_member_index"), value.GetProperty("x").GetSingle(), value.GetProperty("y").GetSingle(),
            value.GetProperty("z").GetSingle(), value.GetProperty("heading").GetSingle(), value.GetProperty("scale").GetSingle());
        if (spawn.SpawnerId == 0 || spawn.SpawnerType == 0 || spawn.TemplateId == 0 || !float.IsFinite(spawn.X) ||
            !float.IsFinite(spawn.Y) || !float.IsFinite(spawn.Z) || !float.IsFinite(spawn.Heading) || !float.IsFinite(spawn.Scale) || spawn.Scale <= 0)
            throw new InvalidOperationException("Invalid explicit ambient NPC descriptor");
        return spawn;
    }

    internal bool Matches(GoZoneBackendHostSpawn other) => SpawnerId == other.SpawnerId && SpawnerType == other.SpawnerType &&
        Member == other.Member && Part == other.Part && Table == other.Table && TemplateId == other.TemplateId && GroupType == other.GroupType &&
        GroupId == other.GroupId && GroupMember == other.GroupMember && Bits(X) == Bits(other.X) && Bits(Y) == Bits(other.Y) &&
        Bits(Z) == Bits(other.Z) && Bits(Heading) == Bits(other.Heading) && Bits(Scale) == Bits(other.Scale);

    internal GoActorDigest RequestSha256()
    {
        // Existing Go entity.Spawn.FrameWithContext(default): the ambient
        // 78-byte descriptor has a canonical zero creator/reason/context tail.
        Span<byte> body = stackalloc byte[78]; body.Clear();
        BinaryPrimitives.WriteUInt32LittleEndian(body, SpawnerId); BinaryPrimitives.WriteUInt32LittleEndian(body[4..], SpawnerType);
        body[8] = Member; body[9] = Part; BinaryPrimitives.WriteUInt16LittleEndian(body[10..], Table);
        BinaryPrimitives.WriteUInt32LittleEndian(body[12..], TemplateId); BinaryPrimitives.WriteUInt32LittleEndian(body[16..], GroupType);
        BinaryPrimitives.WriteUInt32LittleEndian(body[20..], GroupId); body[24] = GroupMember;
        BinaryPrimitives.WriteSingleLittleEndian(body[25..], X); BinaryPrimitives.WriteSingleLittleEndian(body[29..], Y);
        BinaryPrimitives.WriteSingleLittleEndian(body[33..], Z); BinaryPrimitives.WriteSingleLittleEndian(body[37..], Heading);
        BinaryPrimitives.WriteSingleLittleEndian(body[41..], Scale);
        return GoActorDigest.Hash(body);
    }

    private static uint Bits(float value) => BitConverter.SingleToUInt32Bits(value);

    // Go's existing Spawn JSON accepts omitted ambient metadata as zero. Keep
    // that provisioning contract while comparing all fourteen canonical values.
    private static byte OptionalByte(JsonElement value, string name) => value.TryGetProperty(name, out var field) ? field.GetByte() : (byte)0;
    private static ushort OptionalUInt16(JsonElement value, string name) => value.TryGetProperty(name, out var field) ? field.GetUInt16() : (ushort)0;
    private static uint OptionalUInt32(JsonElement value, string name) => value.TryGetProperty(name, out var field) ? field.GetUInt32() : 0u;
}
