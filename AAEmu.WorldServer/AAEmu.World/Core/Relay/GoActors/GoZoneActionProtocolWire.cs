using System.Buffers.Binary;
using AAEmu.Commons.Network;
using AAEmu.Game.Models.Game.Models;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.Game.Models.StaticValues;

namespace AAEmu.World.Core.Relay.GoActors;

public static class GoActorProfiles
{
    public static bool Actions(GoActorProfile p) => p is GoActorProfile.WorldActionsV5 or GoActorProfile.SceneV6;
    public static bool WorldState(GoActorProfile p) => p == GoActorProfile.WorldStateV4 || Actions(p);
    public static bool WorldFacts(GoActorProfile p) => p == GoActorProfile.WorldThreatFactsV3 || WorldState(p);
    public static bool Queued(GoActorProfile p) => p == GoActorProfile.WorldDirectV2 || WorldFacts(p);
    public static bool Known(GoActorProfile p) => p == GoActorProfile.ActorV1 || Queued(p);
}
public enum GoZoneActionKind : ushort { Move = 1, Remove = 2, SetTarget = 3, ClearTarget = 4, UseBasicSkill = 5, DefaultPosture = 6 }
public enum GoZoneActionStatus : ushort { Applied = 1, NoChange = 2, RejectedBeforeCommit = 3 }
[Flags] public enum GoZoneActionEffects : ushort { None = 0, WorldPoseCommitted = 1, RetireCompleted = 2, TargetCommitted = 4, TargetCleared = 8, SkillAccepted = 16, PostureCommitted = 32 }
public readonly record struct GoZoneActionTicket(uint OwnerZoneId, uint NormalInstanceId, uint ActorInstanceId,
    uint RuntimeWorldId, uint TransformInstanceId, uint SpatialZoneId, uint WorldSpawnRouteInstanceId,
    uint NormalSessionId, ulong Generation, ulong ControlSerial, ulong ActorEpoch)
{
    public static GoZoneActionTicket From(GoZoneBackendTicket t) => new(t.Key.OwnerZoneId, t.Key.JoinInstanceId,
        t.ActorAssignment.Endpoint.InstanceId, t.Mapping.RuntimeWorldId, t.Mapping.TransformInstanceId,
        t.Mapping.SpatialZoneId, t.Mapping.WorldSpawnRouteInstanceId, t.NormalSessionId, t.Generation, t.ControlSerial, t.ActorAssignment.Epoch);
}
public readonly record struct GoZoneWorldMove(uint Time, byte Flags, float X, float Y, float Z,
    short VelX, short VelY, short VelZ, sbyte RotationX, sbyte RotationY, sbyte RotationZ,
    sbyte DeltaX, sbyte DeltaY, sbyte DeltaZ, sbyte Stance, byte Alertness)
{
    // Preserve the complete quantized wire input by value. Re-encoding a decoded
    // float must not change a request digest because of a second rounding.
    public GoZoneMoveBody40 WireBody { get; init; }
    internal UnitMoveType ToOriginal() => new() { Type = MoveTypeEnum.Unit, Time = Time, Flags = (MoveTypeFlags)Flags,
        X = X, Y = Y, Z = Z, VelX = VelX, VelY = VelY, VelZ = VelZ,
        RotationX = RotationX, RotationY = RotationY, RotationZ = RotationZ,
        DeltaMovement = [DeltaX, DeltaY, DeltaZ], Stance = (GameStanceType)Stance,
        Alertness = (MoveTypeAlertness)Alertness, ActorFlags = 4 };
}
public readonly record struct GoZoneMoveBody40(ulong A, ulong B, ulong C, ulong D, ulong E)
{
    public static GoZoneMoveBody40 Read(ReadOnlySpan<byte> b) => b.Length != 40 ? throw new GoActorProtocolException("move40 size") : new(
        BinaryPrimitives.ReadUInt64LittleEndian(b), BinaryPrimitives.ReadUInt64LittleEndian(b[8..]), BinaryPrimitives.ReadUInt64LittleEndian(b[16..]),
        BinaryPrimitives.ReadUInt64LittleEndian(b[24..]), BinaryPrimitives.ReadUInt64LittleEndian(b[32..]));
    public void Write(Span<byte> b)
    {
        if (b.Length != 40) throw new GoActorProtocolException("move40 size");
        BinaryPrimitives.WriteUInt64LittleEndian(b, A); BinaryPrimitives.WriteUInt64LittleEndian(b[8..], B);
        BinaryPrimitives.WriteUInt64LittleEndian(b[16..], C); BinaryPrimitives.WriteUInt64LittleEndian(b[24..], D); BinaryPrimitives.WriteUInt64LittleEndian(b[32..], E);
    }
}
public readonly record struct GoZoneActionRequest(GoZoneActionKind Kind, GoZoneActionTicket Ticket, ulong Sequence,
    GoWorldThreatLife Life, ulong BaselineRevision, GoActorDigest BaselineDigest, GoZoneWorldMove Move, int RemoveDelayMs)
{
    public GoSceneActionTarget Target { get; init; }
    public bool DefaultPostureEnabled { get; init; }
}
public readonly record struct GoSceneActionTarget(ulong Token, uint ObjId, GoActorKind Kind, ulong ObservationRevision, uint SkillId, ulong ThreatRevision = 0);
public readonly record struct GoZoneActionAck(GoZoneActionKind Kind, GoZoneActionTicket Ticket, ulong Sequence,
    GoWorldThreatLife Life, GoActorDigest RequestSha256, ulong BaselineRevision, GoActorDigest BaselineDigest,
    GoZoneActionStatus Status, GoZoneActionEffects Effects, GoActorObservationVector WorldPosition,
    sbyte RotationX, sbyte RotationY, sbyte RotationZ);

// Private H5 only. No native protocol or gameplay/AI admission is implied.
public static class GoZoneActionProtocolWire
{
    public const uint Features = 0xef;
    public const ushort RequestOpcode = 0x7f09, AckOpcode = 0x7f0a;
    public const int RequestBytes = 216, AckBytes = 224, MoveBodyBytes = 40, BaselineBytes = 128;
    public static byte[] EncodeHello(GoActorHello h)
    {
        ValidateHello(h); var b = new byte[32]; "AA10GOH5"u8.CopyTo(b); W16(b, 8, 5); W16(b, 10, h.Kind);
        W32(b, 12, unchecked((uint)h.Endpoint.ZoneId)); W32(b, 16, h.Endpoint.InstanceId); W32(b, 20, h.Features); W64(b, 24, h.Epoch); return b;
    }
    public static GoActorHello ReadHello(ReadOnlySpan<byte> b)
    {
        if (b.Length != 32 || !b[..8].SequenceEqual("AA10GOH5"u8) || R16(b, 8) != 5) Bad("H5 Hello bytes/magic/version");
        var h = new GoActorHello(R16(b, 10), new(unchecked((int)R32(b, 12)), R32(b, 16)), R32(b, 20), R64(b, 24)); ValidateHello(h); return h;
    }
    private static void ValidateHello(GoActorHello h)
    {
        if (h.Features != Features || h.Endpoint.ZoneId <= 0 || h.Endpoint.InstanceId == uint.MaxValue || h.Kind is not (1 or 2) ||
            (h.Kind == 1 ? h.Epoch != 0 : !Counter(h.Epoch))) Bad("H5 Hello domain");
    }
    public static byte[] EncodeRequest(GoZoneActionRequest r)
    {
        ValidateRequest(r); var b = new byte[RequestBytes]; Common(b, "AA10ZAR1"u8, r.Kind, r.Ticket, r.Sequence, r.Life);
        W64(b, 128, r.BaselineRevision); r.BaselineDigest.Write(b.AsSpan(136, 32));
        if (r.Kind == GoZoneActionKind.Move) { W32(b, 168, 40); EncodeMoveBody(r.Move, r.Life.ObjId).CopyTo(b, 176); }
        else { W32(b, 168, 4); W32(b, 176, unchecked((uint)r.RemoveDelayMs)); } return b;
    }
    public static GoZoneActionRequest DecodeRequest(ReadOnlySpan<byte> b)
    {
        Header(b, "AA10ZAR1"u8, RequestBytes); var kind = (GoZoneActionKind)R16(b, 10); var life = ReadLife(b.Slice(80, 48));
        if (R32(b, 172) != 0) Bad("action request reserved");
        GoZoneWorldMove move = default; var delay = 0;
        if (kind == GoZoneActionKind.Move) { if (R32(b, 168) != 40) Bad("action move size"); move = ParseMoveBody(b.Slice(176, 40), life.ObjId); }
        else if (kind == GoZoneActionKind.Remove) { if (R32(b, 168) != 4 || b[180..].IndexOfAnyExcept((byte)0) >= 0) Bad("action remove union"); delay = unchecked((int)R32(b, 176)); }
        else Bad("action kind");
        var r = new GoZoneActionRequest(kind, ReadTicket(b.Slice(16, 56)), R64(b, 72), life, R64(b, 128), GoActorDigest.Read(b.Slice(136, 32)), move, delay);
        ValidateRequest(r); return r;
    }
    public static byte[] EncodeAck(GoZoneActionAck a)
    {
        ValidateAck(a); var b = new byte[AckBytes]; Common(b, "AA10ZAA1"u8, a.Kind, a.Ticket, a.Sequence, a.Life);
        a.RequestSha256.Write(b.AsSpan(128, 32)); W64(b, 160, a.BaselineRevision); a.BaselineDigest.Write(b.AsSpan(168, 32));
        W16(b, 200, (ushort)a.Status); W16(b, 202, (ushort)a.Effects); Vector(b.AsSpan(204, 12), a.WorldPosition);
        b[216] = unchecked((byte)a.RotationX); b[217] = unchecked((byte)a.RotationY); b[218] = unchecked((byte)a.RotationZ); return b;
    }
    public static GoZoneActionAck DecodeAck(ReadOnlySpan<byte> b)
    {
        Header(b, "AA10ZAA1"u8, AckBytes); if (b[219..].IndexOfAnyExcept((byte)0) >= 0) Bad("action ACK reserved");
        var a = new GoZoneActionAck((GoZoneActionKind)R16(b, 10), ReadTicket(b.Slice(16, 56)), R64(b, 72), ReadLife(b.Slice(80, 48)),
            GoActorDigest.Read(b.Slice(128, 32)), R64(b, 160), GoActorDigest.Read(b.Slice(168, 32)), (GoZoneActionStatus)R16(b, 200),
            (GoZoneActionEffects)R16(b, 202), new(RF(b, 204), RF(b, 208), RF(b, 212)), unchecked((sbyte)b[216]), unchecked((sbyte)b[217]), unchecked((sbyte)b[218]));
        ValidateAck(a); return a;
    }
    public static GoActorDigest BaselineDigest(ulong epoch, GoActorEndpoint endpoint, GoWorldThreatLife life, ulong revision, GoActorObservationValue value)
    {
        if (!Counter(epoch) || !Counter(revision)) Bad("baseline counters"); ValidateLife(life); GoActorObservationProtocolWire.ValidateValue(endpoint, value);
        Span<byte> b = stackalloc byte[BaselineBytes]; b.Clear(); "AA10ZAB1"u8.CopyTo(b); W64(b, 8, epoch); W32(b, 16, unchecked((uint)endpoint.ZoneId)); W32(b, 20, endpoint.InstanceId);
        WriteLife(b.Slice(24, 48), life); W64(b, 72, revision); W32(b, 80, value.RuntimeWorldId); W32(b, 84, value.CoordinateFrame); W32(b, 88, (uint)value.Flags);
        W32(b, 92, unchecked((uint)value.Hp)); W32(b, 96, unchecked((uint)value.Mp)); F(b, 100, value.Scale); Vector(b.Slice(104, 12), value.WorldPosition); Vector(b.Slice(116, 12), value.WorldRotation);
        return GoActorDigest.Hash(b);
    }
    public static GoZoneWorldMove ParseMoveBody(ReadOnlySpan<byte> b, uint expectedId)
    {
        if (b.Length != 40 || R32(b, 0) != 1 || (uint)(b[4] | b[5] << 8 | b[6] << 16) != expectedId || expectedId is 0 or > 0xffffff || b[7] != 1 ||
            b[12] is not (2 or 4) || R16(b, 38) != 4) Bad("action simple UnitMove profile");
        var s = new PacketStream(b.ToArray()) { StrictReads = true }; s.ReadInt32(); s.ReadBc(); s.ReadByte(); var m = new UnitMoveType(); m.Read(s);
        if (s.Overran || s.LeftBytes != 0) Bad("action move EOF");
        var v = new GoZoneWorldMove(m.Time, (byte)m.Flags, m.X, m.Y, m.Z, m.VelX, m.VelY, m.VelZ, m.RotationX, m.RotationY, m.RotationZ,
            m.DeltaMovement[0], m.DeltaMovement[1], m.DeltaMovement[2], unchecked((sbyte)m.Stance), (byte)m.Alertness) { WireBody = GoZoneMoveBody40.Read(b) }; ValidateMove(v); return v;
    }
    public static byte[] EncodeMoveBody(GoZoneWorldMove move, uint id)
    {
        ValidateMove(move); if (id is 0 or > 0xffffff) Bad("action move id");
        if (move.WireBody != default)
        {
            var raw = new byte[40]; move.WireBody.Write(raw); var parsed = ParseMoveBody(raw, id);
            if ((parsed with { WireBody = default, X = 0, Y = 0, Z = 0 }) != (move with { WireBody = default, X = 0, Y = 0, Z = 0 }) ||
                BitConverter.SingleToUInt32Bits(parsed.X) != BitConverter.SingleToUInt32Bits(move.X) ||
                BitConverter.SingleToUInt32Bits(parsed.Y) != BitConverter.SingleToUInt32Bits(move.Y) ||
                BitConverter.SingleToUInt32Bits(parsed.Z) != BitConverter.SingleToUInt32Bits(move.Z)) Bad("action raw movement/value disagreement");
            return raw;
        }
        var s = new PacketStream(); s.Write(1); s.WriteBc(id); s.Write((byte)1); move.ToOriginal().Write(s);
        if (s.Count != 40) Bad("action movement writer size"); return s.GetBytes();
    }
    public static void ValidateMove(GoZoneWorldMove m)
    {
        if (m.Flags is not (2 or 4) || !float.IsFinite(m.X) || !float.IsFinite(m.Y) || !float.IsFinite(m.Z) ||
            m.X <= -524288 || m.X >= 524288 || m.Y <= -524288 || m.Y >= 524288 || m.Z < -100 || m.Z >= 4096) Bad("action movement finite/representable/profile");
        var quantizedZ = Math.Floor((double)((m.Z + 100f) / 4196f * 4194304f) + 0.5);
        if (quantizedZ < 0 || quantizedZ >= 4194304) Bad("action movement quantized height outside 22 bits");
    }
    private static void ValidateRequest(GoZoneActionRequest r)
    {
        if (r.Target != default || r.DefaultPostureEnabled) Bad("H5 does not admit Scene intent fields");
        ValidateCommon(r.Kind, r.Ticket, r.Sequence, r.Life);
        if (r.Kind == GoZoneActionKind.Move) { ValidateMove(r.Move); if (r.RemoveDelayMs != 0 || r.BaselineRevision > GoActorProtocolWire.MaxSequence) Bad("move union/baseline"); }
        else if (r.Move != default || r.BaselineRevision != 0 || r.BaselineDigest != default) Bad("remove baseline/union");
    }
    private static void ValidateAck(GoZoneActionAck a)
    {
        ValidateCommon(a.Kind, a.Ticket, a.Sequence, a.Life);
        if (a.Status is not (GoZoneActionStatus.Applied or GoZoneActionStatus.NoChange or GoZoneActionStatus.RejectedBeforeCommit)) Bad("action ACK status");
        var effect = a.Status == GoZoneActionStatus.Applied ? (a.Kind == GoZoneActionKind.Move ? GoZoneActionEffects.WorldPoseCommitted : GoZoneActionEffects.RetireCompleted) : GoZoneActionEffects.None;
        if (a.Effects != effect || a.BaselineRevision > GoActorProtocolWire.MaxSequence) Bad("action ACK effects/revision");
        if (a.Kind == GoZoneActionKind.Move) { if (!Finite(a.WorldPosition)) Bad("action ACK current pose"); }
        else if (a.BaselineRevision != 0 || a.BaselineDigest != default ||
            BitConverter.SingleToUInt32Bits(a.WorldPosition.X) != 0 || BitConverter.SingleToUInt32Bits(a.WorldPosition.Y) != 0 || BitConverter.SingleToUInt32Bits(a.WorldPosition.Z) != 0 ||
            a.RotationX != 0 || a.RotationY != 0 || a.RotationZ != 0) Bad("remove ACK zero union");
    }
    private static void ValidateCommon(GoZoneActionKind kind, GoZoneActionTicket t, ulong sequence, GoWorldThreatLife life)
    {
        if (kind is not (GoZoneActionKind.Move or GoZoneActionKind.Remove) || !Counter(sequence) || t.OwnerZoneId is 0 or > int.MaxValue ||
            t.OwnerZoneId != t.SpatialZoneId || t.ActorInstanceId != t.RuntimeWorldId || t.TransformInstanceId != t.RuntimeWorldId || t.RuntimeWorldId == uint.MaxValue ||
            (t.NormalInstanceId != 0 && t.NormalInstanceId != t.RuntimeWorldId) || t.WorldSpawnRouteInstanceId != t.RuntimeWorldId ||
            !Counter(t.Generation) || !Counter(t.ControlSerial) || !Counter(t.ActorEpoch)) Bad("action ticket/counter"); ValidateLife(life);
    }
    private static void ValidateLife(GoWorldThreatLife l)
    { if (!Counter(l.Token) || l.ObjId is 0 or > 0xffffff || l.Kind != GoActorKind.Npc) Bad("action NPC life"); }
    private static void Common(Span<byte> b, ReadOnlySpan<byte> magic, GoZoneActionKind kind, GoZoneActionTicket t, ulong sequence, GoWorldThreatLife life)
    { magic.CopyTo(b); W16(b, 8, 1); W16(b, 10, (ushort)kind); W32(b, 12, (uint)b.Length); WriteTicket(b.Slice(16, 56), t); W64(b, 72, sequence); WriteLife(b.Slice(80, 48), life); }
    private static void Header(ReadOnlySpan<byte> b, ReadOnlySpan<byte> magic, int bytes)
    { if (b.Length != bytes || !b[..8].SequenceEqual(magic) || R16(b, 8) != 1 || R32(b, 12) != bytes) Bad("action header/EOF"); }
    private static void WriteTicket(Span<byte> b, GoZoneActionTicket t)
    { W32(b, 0, t.OwnerZoneId); W32(b, 4, t.NormalInstanceId); W32(b, 8, t.ActorInstanceId); W32(b, 12, t.RuntimeWorldId); W32(b, 16, t.TransformInstanceId); W32(b, 20, t.SpatialZoneId); W32(b, 24, t.WorldSpawnRouteInstanceId); W32(b, 28, t.NormalSessionId); W64(b, 32, t.Generation); W64(b, 40, t.ControlSerial); W64(b, 48, t.ActorEpoch); }
    private static GoZoneActionTicket ReadTicket(ReadOnlySpan<byte> b) => new(R32(b, 0), R32(b, 4), R32(b, 8), R32(b, 12), R32(b, 16), R32(b, 20), R32(b, 24), R32(b, 28), R64(b, 32), R64(b, 40), R64(b, 48));
    private static void WriteLife(Span<byte> b, GoWorldThreatLife l) { W64(b, 0, l.Token); W32(b, 8, l.ObjId); b[12] = (byte)l.Kind; l.SnapshotSha256.Write(b.Slice(16, 32)); }
    private static GoWorldThreatLife ReadLife(ReadOnlySpan<byte> b)
    { if (b.Slice(13, 3).IndexOfAnyExcept((byte)0) >= 0) Bad("action life reserved"); return new(R64(b, 0), R32(b, 8), (GoActorKind)b[12], GoActorDigest.Read(b.Slice(16, 32))); }
    private static bool Counter(ulong v) => v is > 0 and <= GoActorProtocolWire.MaxSequence;
    private static bool Finite(GoActorObservationVector v) => float.IsFinite(v.X) && float.IsFinite(v.Y) && float.IsFinite(v.Z);
    private static ushort R16(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt16LittleEndian(b[at..]);
    private static uint R32(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt32LittleEndian(b[at..]);
    private static ulong R64(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt64LittleEndian(b[at..]);
    private static float RF(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadSingleLittleEndian(b[at..]);
    private static void W16(Span<byte> b, int at, ushort v) => BinaryPrimitives.WriteUInt16LittleEndian(b[at..], v);
    private static void W32(Span<byte> b, int at, uint v) => BinaryPrimitives.WriteUInt32LittleEndian(b[at..], v);
    private static void W64(Span<byte> b, int at, ulong v) => BinaryPrimitives.WriteUInt64LittleEndian(b[at..], v);
    private static void F(Span<byte> b, int at, float v) => BinaryPrimitives.WriteSingleLittleEndian(b[at..], v);
    private static void Vector(Span<byte> b, GoActorObservationVector v) { F(b, 0, v.X); F(b, 4, v.Y); F(b, 8, v.Z); }
    private static void Bad(string why) => throw new GoActorProtocolException(why);
}
