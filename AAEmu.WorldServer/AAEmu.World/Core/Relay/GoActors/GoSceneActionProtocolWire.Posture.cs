namespace AAEmu.World.Core.Relay.GoActors;

public static partial class GoSceneActionProtocolWire
{
    // Private intent only. The original default animation is resolved in World,
    // never selected by this peer or appended to the native ZW/SC packet.
    private static void ValidatePosture(GoZoneActionRequest r)
    {
        if (r.Kind != GoZoneActionKind.DefaultPosture || r.Target != default || r.Move != default || r.RemoveDelayMs != 0 ||
            !Counter(r.BaselineRevision) || r.BaselineDigest == default || r.Life.SnapshotSha256 == default)
            Bad("Scene posture full-life/baseline/union");
    }
    private static byte[] EncodePostureRequest(GoZoneActionRequest r)
    {
        ValidatePosture(r);
        var seed = r with { Kind = GoZoneActionKind.Remove, BaselineRevision = 0, BaselineDigest = default, DefaultPostureEnabled = false };
        var b = GoZoneActionProtocolWire.EncodeRequest(seed);
        "AA10ZSR3"u8.CopyTo(b); Put16(b, 10, (ushort)r.Kind); Put64(b, 128, r.BaselineRevision);
        r.BaselineDigest.Write(b.AsSpan(136, 32)); Put32(b, 168, 1); b[176] = r.DefaultPostureEnabled ? (byte)1 : (byte)0;
        return b;
    }
    private static GoZoneActionRequest DecodePostureRequest(ReadOnlySpan<byte> b)
    {
        if (b.Length != RequestBytes || !b[..8].SequenceEqual("AA10ZSR3"u8) || Get16(b, 10) != (ushort)GoZoneActionKind.DefaultPosture ||
            Get32(b, 168) != 1 || Get32(b, 172) != 0 || b[176] > 1 || b[177..].IndexOfAnyExcept((byte)0) >= 0)
            Bad("Scene posture envelope/body/reserved");
        Span<byte> local = stackalloc byte[RequestBytes]; b.CopyTo(local); "AA10ZAR1"u8.CopyTo(local);
        Put16(local, 10, (ushort)GoZoneActionKind.Remove); local.Slice(128, 40).Clear(); Put32(local, 168, 4); local[176..].Clear();
        var r = GoZoneActionProtocolWire.DecodeRequest(local) with { Kind = GoZoneActionKind.DefaultPosture,
            BaselineRevision = Get64(b, 128), BaselineDigest = GoActorDigest.Read(b.Slice(136, 32)), DefaultPostureEnabled = b[176] == 1 };
        ValidatePosture(r); return r;
    }
    private static byte[] EncodePostureAck(GoZoneActionAck a)
    {
        var effect = a.Status == GoZoneActionStatus.Applied ? GoZoneActionEffects.PostureCommitted : GoZoneActionEffects.None;
        if (a.Kind != GoZoneActionKind.DefaultPosture || a.Life.SnapshotSha256 == default || a.BaselineDigest == default || a.Effects != effect)
            Bad("Scene posture ACK life/baseline/effect");
        var b = EncodeTargetAck(a with { Kind = GoZoneActionKind.ClearTarget,
            Effects = a.Status == GoZoneActionStatus.Applied ? GoZoneActionEffects.TargetCleared : GoZoneActionEffects.None });
        Put16(b, 10, (ushort)a.Kind); Put16(b, 202, (ushort)effect); return b;
    }
    private static GoZoneActionAck DecodePostureAck(ReadOnlySpan<byte> b)
    {
        if (b.Length != AckBytes || !b[..8].SequenceEqual("AA10ZSA1"u8) || Get16(b, 10) != (ushort)GoZoneActionKind.DefaultPosture)
            Bad("Scene posture ACK envelope");
        var effect = (GoZoneActionEffects)Get16(b, 202);
        if (effect != (Get16(b, 200) == (ushort)GoZoneActionStatus.Applied ? GoZoneActionEffects.PostureCommitted : GoZoneActionEffects.None))
            Bad("Scene posture ACK effect");
        Span<byte> local = stackalloc byte[AckBytes]; b.CopyTo(local); Put16(local, 10, (ushort)GoZoneActionKind.ClearTarget);
        Put16(local, 202, effect == GoZoneActionEffects.PostureCommitted ? (ushort)GoZoneActionEffects.TargetCleared : (ushort)0);
        var a = DecodeTargetAck(local) with { Kind = GoZoneActionKind.DefaultPosture, Effects = effect };
        _ = EncodePostureAck(a); return a;
    }
}
