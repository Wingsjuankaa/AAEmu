using System.Buffers.Binary;

namespace AAEmu.World.Core.Relay.GoActors;

[Flags]
public enum GoActorObservationFlags : uint { None = 0, Dead = 1, Visible = 2, Stealth = 4, NoFight = 8, Returning = 16 }
// Properties, not Vector3 public fields: default System.Text.Json preserves XYZ.
public readonly record struct GoActorObservationVector(float X, float Y, float Z);
public readonly record struct GoActorObservationValue(uint RuntimeWorldId, uint CoordinateFrame, GoActorObservationFlags Flags,
    int Hp, int Mp, float Scale, GoActorObservationVector WorldPosition, GoActorObservationVector WorldRotation);
public readonly record struct GoActorObservation(ulong Epoch, ulong Sequence, GoActorEndpoint Endpoint,
    ulong WorldStateRevision, ulong PreviousStateRevision, GoWorldThreatLife Life, GoActorObservationValue Value);
public readonly record struct GoActorObservationAck(ulong Epoch, ulong Sequence, GoActorEndpoint Endpoint,
    ulong WorldStateRevision, ulong PreviousStateRevision, GoWorldThreatLife Life, GoActorDigest ObservationSha256,
    uint RuntimeWorldId, uint CoordinateFrame);

// Private H4 observations, not native WZ state, a fresh lease or AI eligibility.
public static class GoActorObservationProtocolWire
{
    public const uint Features = 0x6f, WorldCoordinateFrame = 1;
    public const ushort ObservationOpcode = 0x7f07, AckOpcode = 0x7f08;
    public const int ObservationBytes = 152, AckBytes = 144;
    public static byte[] EncodeHello(GoActorHello value)
    {
        ValidateHello(value); var b = new byte[32]; "AA10GOH4"u8.CopyTo(b); W16(b, 8, 4); W16(b, 10, value.Kind);
        W32(b, 12, unchecked((uint)value.Endpoint.ZoneId)); W32(b, 16, value.Endpoint.InstanceId); W32(b, 20, value.Features); W64(b, 24, value.Epoch); return b;
    }
    public static GoActorHello ReadHello(ReadOnlySpan<byte> b)
    {
        if (b.Length != 32 || !b[..8].SequenceEqual("AA10GOH4"u8) || R16(b, 8) != 4) Bad("H4 Hello magic/version/bytes");
        var value = new GoActorHello(R16(b, 10), new(unchecked((int)R32(b, 12)), R32(b, 16)), R32(b, 20), R64(b, 24)); ValidateHello(value); return value;
    }
    private static void ValidateHello(GoActorHello value)
    {
        if (value.Features != Features || value.Endpoint.ZoneId <= 0 || value.Endpoint.InstanceId == uint.MaxValue || value.Kind is not (1 or 2) ||
            (value.Kind == 1 ? value.Epoch != 0 : !Counter(value.Epoch))) Bad("H4 Hello domain");
    }
    public static byte[] EncodeObservation(GoActorObservation value)
    {
        ValidateObservation(value); var b = new byte[ObservationBytes]; Header(b, "AA10AOS1"u8); Common(b, value.Epoch, value.Sequence, value.Endpoint, value.WorldStateRevision, value.PreviousStateRevision, value.Life);
        var s = value.Value; W32(b, 104, s.RuntimeWorldId); W32(b, 108, s.CoordinateFrame); W32(b, 112, (uint)s.Flags);
        W32(b, 116, unchecked((uint)s.Hp)); W32(b, 120, unchecked((uint)s.Mp)); F32(b, 124, s.Scale); Vector(b.AsSpan(128, 12), s.WorldPosition); Vector(b.AsSpan(140, 12), s.WorldRotation); return b;
    }
    public static GoActorObservation DecodeObservation(ReadOnlySpan<byte> b)
    {
        CheckHeader(b, "AA10AOS1"u8, ObservationBytes);
        var value = new GoActorObservation(R64(b, 16), R64(b, 24), new(unchecked((int)R32(b, 32)), R32(b, 36)), R64(b, 40), R64(b, 48), ReadLife(b.Slice(56, 48)),
            new(R32(b, 104), R32(b, 108), (GoActorObservationFlags)R32(b, 112), unchecked((int)R32(b, 116)), unchecked((int)R32(b, 120)),
                RF32(b, 124), ReadVector(b.Slice(128, 12)), ReadVector(b.Slice(140, 12))));
        ValidateObservation(value); return value;
    }
    public static byte[] EncodeAck(GoActorObservationAck value)
    {
        ValidateAck(value); var b = new byte[AckBytes]; Header(b, "AA10AOA1"u8); Common(b, value.Epoch, value.Sequence, value.Endpoint, value.WorldStateRevision, value.PreviousStateRevision, value.Life);
        value.ObservationSha256.Write(b.AsSpan(104, 32)); W32(b, 136, value.RuntimeWorldId); W32(b, 140, value.CoordinateFrame); return b;
    }
    public static GoActorObservationAck DecodeAck(ReadOnlySpan<byte> b)
    {
        CheckHeader(b, "AA10AOA1"u8, AckBytes);
        var value = new GoActorObservationAck(R64(b, 16), R64(b, 24), new(unchecked((int)R32(b, 32)), R32(b, 36)), R64(b, 40), R64(b, 48),
            ReadLife(b.Slice(56, 48)), GoActorDigest.Read(b.Slice(104, 32)), R32(b, 136), R32(b, 140)); ValidateAck(value); return value;
    }
    public static void ValidateValue(GoActorEndpoint endpoint, GoActorObservationValue value)
    {
        if (endpoint.ZoneId <= 0 || endpoint.InstanceId == uint.MaxValue || value.RuntimeWorldId != endpoint.InstanceId || value.CoordinateFrame != WorldCoordinateFrame ||
            ((uint)value.Flags & ~0x1fu) != 0 || ((value.Flags & GoActorObservationFlags.Dead) != 0) != (value.Hp <= 0) ||
            !float.IsFinite(value.Scale) || value.Scale <= 0 || !Finite(value.WorldPosition) || !Finite(value.WorldRotation)) Bad("observation state/scope/finite/dead domain");
    }
    private static void ValidateObservation(GoActorObservation value)
    {
        ValidateCommon(value.Epoch, value.Sequence, value.Endpoint, value.WorldStateRevision, value.PreviousStateRevision, value.Life);
        ValidateValue(value.Endpoint, value.Value);
    }
    private static void ValidateAck(GoActorObservationAck value)
    {
        ValidateCommon(value.Epoch, value.Sequence, value.Endpoint, value.WorldStateRevision, value.PreviousStateRevision, value.Life);
        if (value.RuntimeWorldId != value.Endpoint.InstanceId || value.CoordinateFrame != WorldCoordinateFrame) Bad("observation ACK frame/world");
    }
    private static void ValidateCommon(ulong epoch, ulong sequence, GoActorEndpoint endpoint, ulong revision, ulong previous, GoWorldThreatLife life)
    {
        if (!Counter(epoch) || !Counter(sequence) || !Counter(revision) || previous >= revision || endpoint.ZoneId <= 0 || endpoint.InstanceId == uint.MaxValue ||
            !Counter(life.Token) || life.ObjId is 0 or > 0xffffff || life.Kind is not (GoActorKind.Player or GoActorKind.Npc)) Bad("observation counters/scope/life");
    }
    private static void Common(Span<byte> b, ulong epoch, ulong sequence, GoActorEndpoint endpoint, ulong revision, ulong previous, GoWorldThreatLife life)
    {
        W64(b, 16, epoch); W64(b, 24, sequence); W32(b, 32, unchecked((uint)endpoint.ZoneId)); W32(b, 36, endpoint.InstanceId); W64(b, 40, revision); W64(b, 48, previous);
        W64(b, 56, life.Token); W32(b, 64, life.ObjId); b[68] = (byte)life.Kind; life.SnapshotSha256.Write(b.Slice(72, 32));
    }
    private static GoWorldThreatLife ReadLife(ReadOnlySpan<byte> b)
    {
        if (b[13] != 0 || b[14] != 0 || b[15] != 0) Bad("observation life reserved"); return new(R64(b, 0), R32(b, 8), (GoActorKind)b[12], GoActorDigest.Read(b.Slice(16, 32)));
    }
    private static void Header(Span<byte> b, ReadOnlySpan<byte> magic) { magic.CopyTo(b); W16(b, 8, 1); W16(b, 10, 1); W32(b, 12, (uint)b.Length); }
    private static void CheckHeader(ReadOnlySpan<byte> b, ReadOnlySpan<byte> magic, int size)
    {
        if (b.Length != size || !b[..8].SequenceEqual(magic) || R16(b, 8) != 1 || R16(b, 10) != 1 || R32(b, 12) != size) Bad("observation magic/schema/status/size");
    }
    private static bool Counter(ulong n) => n is > 0 and <= GoActorProtocolWire.MaxSequence;
    private static bool Finite(GoActorObservationVector v) => float.IsFinite(v.X) && float.IsFinite(v.Y) && float.IsFinite(v.Z);
    private static void Vector(Span<byte> b, GoActorObservationVector v) { F32(b, 0, v.X); F32(b, 4, v.Y); F32(b, 8, v.Z); }
    private static GoActorObservationVector ReadVector(ReadOnlySpan<byte> b) => new(RF32(b, 0), RF32(b, 4), RF32(b, 8));
    private static ushort R16(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt16LittleEndian(b[at..]);
    private static uint R32(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt32LittleEndian(b[at..]);
    private static ulong R64(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadUInt64LittleEndian(b[at..]);
    private static float RF32(ReadOnlySpan<byte> b, int at) => BinaryPrimitives.ReadSingleLittleEndian(b[at..]);
    private static void W16(Span<byte> b, int at, ushort v) => BinaryPrimitives.WriteUInt16LittleEndian(b[at..], v);
    private static void W32(Span<byte> b, int at, uint v) => BinaryPrimitives.WriteUInt32LittleEndian(b[at..], v);
    private static void W64(Span<byte> b, int at, ulong v) => BinaryPrimitives.WriteUInt64LittleEndian(b[at..], v);
    private static void F32(Span<byte> b, int at, float v) => BinaryPrimitives.WriteSingleLittleEndian(b[at..], v);
    private static void Bad(string message) => throw new GoActorProtocolException(message);
}
