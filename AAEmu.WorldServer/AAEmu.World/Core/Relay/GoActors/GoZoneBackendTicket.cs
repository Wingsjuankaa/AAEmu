#nullable enable
using System.Text.Json.Serialization;
using AAEmu.Game.Models.Game.World;

namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoZoneBackendKey(uint OwnerZoneId, uint JoinInstanceId);
public readonly record struct GoZoneBackendMapping(uint OwnerZoneId, uint JoinInstanceId,
    uint RuntimeWorldId, uint TransformInstanceId, uint SpatialZoneId, uint WorldSpawnRouteInstanceId);
public readonly record struct GoZoneBackendTicket(GoZoneBackendKey Key, ulong Generation,
    ulong ControlSerial, uint NormalSessionId, GoPrivateAssignment ActorAssignment, GoZoneBackendMapping Mapping)
{
    public GoZoneBackendActivation Activation => new(Key.OwnerZoneId, Key.JoinInstanceId,
        ActorAssignment.Endpoint.InstanceId, Mapping.RuntimeWorldId, Mapping.TransformInstanceId,
        Mapping.SpatialZoneId, Mapping.WorldSpawnRouteInstanceId, NormalSessionId, Generation,
        ControlSerial, ActorAssignment.Epoch);
}

public readonly record struct GoZoneBackendActivation(
    [property: JsonPropertyName("owner_zone_id")] uint OwnerZoneId,
    [property: JsonPropertyName("normal_instance_id")] uint NormalInstanceId,
    [property: JsonPropertyName("actor_instance_id")] uint ActorInstanceId,
    [property: JsonPropertyName("runtime_world_id")] uint RuntimeWorldId,
    [property: JsonPropertyName("transform_instance_id")] uint TransformInstanceId,
    [property: JsonPropertyName("spatial_zone_id")] uint SpatialZoneId,
    [property: JsonPropertyName("world_spawn_route_instance_id")] uint WorldSpawnRouteInstanceId,
    [property: JsonPropertyName("normal_session_id")] uint NormalSessionId,
    [property: JsonPropertyName("generation")] ulong Generation,
    [property: JsonPropertyName("control_serial")] ulong ControlSerial,
    [property: JsonPropertyName("actor_epoch")] ulong ActorEpoch)
{
    [JsonPropertyName("command")] public string Command => "activate";
}

public sealed record GoZoneBackendOptions(int Capacity = 128, int QueueCapacity = 16,
    int OutboxCapacity = 16, int MaxRows = 128, int CorpseCapacity = 0);
public readonly record struct GoZoneBackendSummary(int Births, int Live, int Pending,
    bool Revoking, bool Closed, string Error);

// Created only by the registry. World and dispatcher are held only for this
// active reservation; a ticket exported to the controller contains values.
public sealed class GoZoneBackendReservation
{
    internal GoZoneBackendReservation(GoZoneBackendRegistry registry, GoZoneBackendKey key,
        WorldInstance world, GoZoneBackendMapping mapping, ulong generation, ulong controlSerial,
        Func<Action, Task> dispatchWorld, GoZoneBackendOptions options)
    {
        Registry = registry; Key = key; World = world; Mapping = mapping;
        Generation = generation; ControlSerial = controlSerial; Options = options;
        // The injected dispatcher may choose a thread, but it is not itself
        // exclusion against Game/network writers. Enter inside its Action;
        // transport and lifecycle waits remain outside the synchronous gate.
        DispatchWorld = action => dispatchWorld(() => WorldMutationGate.Run(world, action));
    }
    internal GoZoneBackendRegistry Registry { get; }
    internal WorldInstance World { get; }
    internal Func<Action, Task> DispatchWorld { get; }
    internal GoZoneBackendOptions Options { get; }
    internal GoZoneBackendOwner? Owner;
    internal AAEmu.World.Core.Network.ZoneConnection? Normal;
    internal bool Revoked;
    internal bool Closed;
    public GoZoneBackendKey Key { get; }
    public GoZoneBackendMapping Mapping { get; }
    public ulong Generation { get; }
    public ulong ControlSerial { get; }
}
