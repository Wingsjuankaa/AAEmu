namespace AAEmu.Game;

/// <summary>Observed World state, not a report supplied by the Zone worker.</summary>
public sealed record WorldZoneUnitSnapshot(
    uint SessionId, uint OwnerZoneId, uint OwnerInstanceId,
    uint UnitId, uint TemplateId, uint TransformZoneId, uint TransformInstanceId,
    float X, float Y, float Z, int Hp, int Mp,
    bool IsZoneMirror, bool LastRelayedMoveWasStationary);
