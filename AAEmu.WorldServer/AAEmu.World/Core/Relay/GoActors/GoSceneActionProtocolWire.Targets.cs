using System.Buffers.Binary;

namespace AAEmu.World.Core.Relay.GoActors;

public static partial class GoSceneActionProtocolWire
{
    private static bool TargetKind(GoZoneActionKind k) => k is GoZoneActionKind.SetTarget or GoZoneActionKind.ClearTarget or GoZoneActionKind.UseBasicSkill;
    private static bool Counter(ulong n) => n is > 0 and <= GoActorProtocolWire.MaxSequence;
    private static void ValidateTarget(GoZoneActionRequest r)
    {
        var t = r.Target;
        if (!TargetKind(r.Kind) || !Counter(r.BaselineRevision) || r.Move != default || r.RemoveDelayMs != 0 || r.DefaultPostureEnabled || !Counter(t.Token) ||
            t.ObjId is 0 or > 0xffffff || t.ObjId == r.Life.ObjId || t.Kind != GoActorKind.Player) Bad("Scene target identity/baseline/union");
        if (r.Kind == GoZoneActionKind.ClearTarget)
        { if (t.ObservationRevision != 0 || t.SkillId != 0 || t.ThreatRevision != 0) Bad("Clear names only the prior target key"); }
        else if (!Counter(t.ObservationRevision) || (r.Kind == GoZoneActionKind.SetTarget ? t.SkillId != 0 : t.SkillId == 0)) Bad("Scene target revision/skill");
        if (t.ThreatRevision != 0 && !Counter(t.ThreatRevision)) Bad("Scene threat revision");
    }
    private static GoZoneActionRequest TargetSeed(GoZoneActionRequest r) => r with
    { Kind = GoZoneActionKind.Remove, BaselineRevision = 0, BaselineDigest = default, Move = default, RemoveDelayMs = 0, Target = default };
    private static byte[] EncodeTargetRequest(GoZoneActionRequest r)
    {
        ValidateTarget(r); var b = GoZoneActionProtocolWire.EncodeRequest(TargetSeed(r));
        "AA10ZSR1"u8.CopyTo(b); Put16(b, 10, (ushort)r.Kind); Put64(b, 128, r.BaselineRevision); r.BaselineDigest.Write(b.AsSpan(136, 32));
        if (r.Target.ThreatRevision != 0) "AA10ZSR2"u8.CopyTo(b);
        Put32(b, 168, 40); Put64(b, 176, r.Target.Token); Put32(b, 184, r.Target.ObjId); b[188] = (byte)r.Target.Kind;
        Put64(b, 192, r.Target.ObservationRevision); Put32(b, 200, r.Target.SkillId); Put64(b, 208, r.Target.ThreatRevision); return b;
    }
    private static GoZoneActionRequest DecodeTargetRequest(ReadOnlySpan<byte> b)
    {
        var fenced = b[..8].SequenceEqual("AA10ZSR2"u8);
        var threatRevision = fenced ? Get64(b, 208) : 0;
        if ((fenced && !Counter(threatRevision)) || Get32(b, 168) != 40 || Get32(b, 172) != 0 || b.Slice(189, 3).IndexOfAnyExcept((byte)0) >= 0 ||
            b.Slice(204, fenced ? 4 : 12).IndexOfAnyExcept((byte)0) >= 0)
            Bad("Scene target size/reserved");
        Span<byte> local = stackalloc byte[RequestBytes]; b.CopyTo(local); "AA10ZAR1"u8.CopyTo(local);
        Put16(local, 10, (ushort)GoZoneActionKind.Remove); local.Slice(128, 40).Clear(); Put32(local, 168, 4); local[176..].Clear();
        var r = GoZoneActionProtocolWire.DecodeRequest(local) with
        {
            Kind = (GoZoneActionKind)Get16(b, 10), BaselineRevision = Get64(b, 128), BaselineDigest = GoActorDigest.Read(b.Slice(136, 32)),
            Target = new(Get64(b, 176), Get32(b, 184), (GoActorKind)b[188], Get64(b, 192), Get32(b, 200), threatRevision)
        };
        ValidateTarget(r); return r;
    }
    private static void ValidateTargetAck(GoZoneActionAck a)
    {
        if (!TargetKind(a.Kind) || !Counter(a.BaselineRevision) || a.Status is not (GoZoneActionStatus.Applied or GoZoneActionStatus.NoChange or GoZoneActionStatus.RejectedBeforeCommit) ||
            BitConverter.SingleToUInt32Bits(a.WorldPosition.X) != 0 || BitConverter.SingleToUInt32Bits(a.WorldPosition.Y) != 0 || BitConverter.SingleToUInt32Bits(a.WorldPosition.Z) != 0 ||
            a.RotationX != 0 || a.RotationY != 0 || a.RotationZ != 0) Bad("Scene target ACK zero pose/status");
        var effect = a.Status == GoZoneActionStatus.Applied ? a.Kind switch
        { GoZoneActionKind.SetTarget => GoZoneActionEffects.TargetCommitted, GoZoneActionKind.ClearTarget => GoZoneActionEffects.TargetCleared, _ => GoZoneActionEffects.SkillAccepted } : GoZoneActionEffects.None;
        if (a.Effects != effect) Bad("Scene target ACK effects");
    }
    private static GoZoneActionAck TargetAckSeed(GoZoneActionAck a) => a with
    { Kind = GoZoneActionKind.Remove, BaselineRevision = 0, BaselineDigest = default, Effects = a.Status == GoZoneActionStatus.Applied ? GoZoneActionEffects.RetireCompleted : GoZoneActionEffects.None };
    private static byte[] EncodeTargetAck(GoZoneActionAck a)
    {
        ValidateTargetAck(a); var b = GoZoneActionProtocolWire.EncodeAck(TargetAckSeed(a)); "AA10ZSA1"u8.CopyTo(b);
        Put16(b, 10, (ushort)a.Kind); Put64(b, 160, a.BaselineRevision); a.BaselineDigest.Write(b.AsSpan(168, 32)); Put16(b, 202, (ushort)a.Effects); return b;
    }
    private static GoZoneActionAck DecodeTargetAck(ReadOnlySpan<byte> b)
    {
        if (b[204..].IndexOfAnyExcept((byte)0) >= 0) Bad("Scene target ACK reserved pose/tail");
        Span<byte> local = stackalloc byte[AckBytes]; b.CopyTo(local); "AA10ZAA1"u8.CopyTo(local);
        Put16(local, 10, (ushort)GoZoneActionKind.Remove); local.Slice(160, 40).Clear();
        Put16(local, 202, Get16(b, 200) == (ushort)GoZoneActionStatus.Applied ? (ushort)GoZoneActionEffects.RetireCompleted : (ushort)0);
        var a = GoZoneActionProtocolWire.DecodeAck(local) with
        { Kind = (GoZoneActionKind)Get16(b, 10), BaselineRevision = Get64(b, 160), BaselineDigest = GoActorDigest.Read(b.Slice(168, 32)), Effects = (GoZoneActionEffects)Get16(b, 202) };
        ValidateTargetAck(a); return a;
    }
    public static GoActorDigest ActorBaselineDigest(ulong epoch, GoActorEndpoint endpoint, GoWorldThreatLife life, ulong revision, GoActorObservationValue value)
    {
        if (!Counter(epoch) || !Counter(revision) || !Counter(life.Token) || life.ObjId is 0 or > 0xffffff || life.Kind is not (GoActorKind.Player or GoActorKind.Npc)) Bad("Scene baseline life/counters");
        GoActorObservationProtocolWire.ValidateValue(endpoint, value);
        Span<byte> b = stackalloc byte[128]; b.Clear(); "AA10ZAB1"u8.CopyTo(b); Put64(b, 8, epoch); Put32(b, 16, unchecked((uint)endpoint.ZoneId)); Put32(b, 20, endpoint.InstanceId);
        Put64(b, 24, life.Token); Put32(b, 32, life.ObjId); b[36] = (byte)life.Kind; life.SnapshotSha256.Write(b.Slice(40, 32)); Put64(b, 72, revision);
        Put32(b, 80, value.RuntimeWorldId); Put32(b, 84, value.CoordinateFrame); Put32(b, 88, (uint)value.Flags); Put32(b, 92, unchecked((uint)value.Hp)); Put32(b, 96, unchecked((uint)value.Mp));
        PutFloat(b, 100, value.Scale); PutFloat(b, 104, value.WorldPosition.X); PutFloat(b, 108, value.WorldPosition.Y); PutFloat(b, 112, value.WorldPosition.Z);
        PutFloat(b, 116, value.WorldRotation.X); PutFloat(b, 120, value.WorldRotation.Y); PutFloat(b, 124, value.WorldRotation.Z); return GoActorDigest.Hash(b);
    }
    public static GoActorDigest PairBaselineDigest(GoActorDigest npc, GoActorDigest target)
    { Span<byte> b = stackalloc byte[72]; "AA10ZSB1"u8.CopyTo(b); npc.Write(b.Slice(8, 32)); target.Write(b.Slice(40, 32)); return GoActorDigest.Hash(b); }
    private static ushort Get16(ReadOnlySpan<byte> b, int p) => BinaryPrimitives.ReadUInt16LittleEndian(b[p..]);
    private static uint Get32(ReadOnlySpan<byte> b, int p) => BinaryPrimitives.ReadUInt32LittleEndian(b[p..]);
    private static ulong Get64(ReadOnlySpan<byte> b, int p) => BinaryPrimitives.ReadUInt64LittleEndian(b[p..]);
    private static void Put16(Span<byte> b, int p, ushort v) => BinaryPrimitives.WriteUInt16LittleEndian(b[p..], v);
    private static void Put32(Span<byte> b, int p, uint v) => BinaryPrimitives.WriteUInt32LittleEndian(b[p..], v);
    private static void Put64(Span<byte> b, int p, ulong v) => BinaryPrimitives.WriteUInt64LittleEndian(b[p..], v);
    private static void PutFloat(Span<byte> b, int p, float v) => BinaryPrimitives.WriteSingleLittleEndian(b[p..], v);
}
