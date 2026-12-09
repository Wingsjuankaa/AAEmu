using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public static partial class GoWorldThreatFactsProtocolWire
{
    public const int GameEvidenceBytes = 248, EvidenceRowBytes = RowBytes + GameEvidenceBytes;
    public const int MaxEvidenceSnapshotBytes = SnapshotHeaderBytes + EvidenceRowBytes * MaxRows;

    public static GameAggroRowEvidenceLab? DecodeGameEvidenceSlot(ReadOnlySpan<byte> bytes, bool qualification = false)
    {
        if (bytes.Length != GameEvidenceBytes) Bad("Game evidence slot length");
        return ReadGameEvidence(bytes, qualification);
    }

    private static void WriteGameEvidence(Span<byte> bytes, GameAggroRowEvidenceLab? value, bool qualification)
    {
        if (value == null) return; // Canonical zero slot means UNKNOWN, never native defaults.
        if (!Counter(value.Creation.CaptureId)) Bad("known Game evidence requires a capture ID");
        if (value.Latest.CaptureId != value.Creation.CaptureId ||
            (value.LastNonzeroInput is { } nonzero && nonzero.CaptureId != value.Creation.CaptureId)) Bad("Game witness capture disagreement");
        W64(bytes, 0, value.Creation.CaptureId);
        WriteGameWitness(bytes.Slice(8, 80), value.Creation, qualification);
        WriteGameWitness(bytes.Slice(88, 80), value.Latest, qualification);
        if (value.LastNonzeroInput is { } last) WriteGameWitness(bytes.Slice(168, 80), last, qualification);
        if (qualification) W32(bytes, 36, R32(bytes, 36) | (value.UnmodifiedDamageHistory ? 2u : 0u) | (value.NativeIdentityDamage ? 4u : 0u));
        else if (value.UnmodifiedDamageHistory || value.NativeIdentityDamage) Bad("qualification outside versioned envelope");
        _ = ReadGameEvidence(bytes, qualification);
    }
    private static void WriteGameWitness(Span<byte> bytes, GameAggroAdditionLab value, bool qualification)
    {
        if (value.Kind is not (AggroKind.Damage or AggroKind.Heal or AggroKind.Etc)) Bad("Game kind cannot narrow to a byte");
        if (value.UnmodifiedDamageInput && !qualification) Bad("input qualification outside versioned envelope");
        W32(bytes, 28, value.UnmodifiedDamageInput ? 1u : 0u);
        W64(bytes, 0, value.Sequence); bytes[8] = (byte)value.Kind;
        bytes[9] = (byte)((value.OwnerPose.HasValue ? 1 : 0) | (value.SourcePose.HasValue ? 2 : 0));
        W32(bytes, 12, unchecked((uint)value.InputAmount)); W32(bytes, 16, unchecked((uint)value.AppliedAmount));
        W32(bytes, 20, value.SourceMultiplierBits); W32(bytes, 24, value.IncomingMultiplierBits);
        if (value.OwnerPose is { } owner) WriteGamePose(bytes.Slice(32, 24), owner);
        if (value.SourcePose is { } source) WriteGamePose(bytes.Slice(56, 24), source);
    }
    private static void WriteGamePose(Span<byte> bytes, GameAggroPoseLab pose)
    {
        W32(bytes, 0, pose.Scope.RuntimeWorldId); W32(bytes, 4, pose.Scope.InstanceId); W32(bytes, 8, pose.Scope.ZoneId);
        W32(bytes, 12, BitConverter.SingleToUInt32Bits(pose.X)); W32(bytes, 16, BitConverter.SingleToUInt32Bits(pose.Y));
        W32(bytes, 20, BitConverter.SingleToUInt32Bits(pose.Z));
    }
    private static GameAggroRowEvidenceLab? ReadGameEvidence(ReadOnlySpan<byte> bytes, bool qualification)
    {
        var capture = R64(bytes, 0);
        if (capture == 0) { if (bytes.IndexOfAnyExcept((byte)0) >= 0) Bad("unknown Game evidence must be zero"); return null; }
        if (!Counter(capture)) Bad("Game capture ID");
        var creation = ReadGameWitness(bytes.Slice(8, 80), capture, false, qualification, true)!.Value;
        var latest = ReadGameWitness(bytes.Slice(88, 80), capture, false, qualification, false)!.Value;
        var last = ReadGameWitness(bytes.Slice(168, 80), capture, true, qualification, false);
        var flags = R32(bytes, 36);
        if ((flags & 4) != 0 && (flags & 2) == 0) Bad("native identity requires cumulative history");
        if ((flags & 2) != 0 && (!creation.UnmodifiedDamageInput || !latest.UnmodifiedDamageInput || (last is { } lastInput && !lastInput.UnmodifiedDamageInput))) Bad("cumulative history contradicts witnesses");
        Span<byte> normalizedCreation = stackalloc byte[80]; bytes.Slice(8, 80).CopyTo(normalizedCreation); W32(normalizedCreation, 28, flags & 1);
        if (latest.Sequence < creation.Sequence ||
            (last is { } nonzero && (nonzero.Sequence < creation.Sequence || nonzero.Sequence > latest.Sequence || nonzero.InputAmount == 0)) ||
            (creation.Sequence == latest.Sequence && !normalizedCreation.SequenceEqual(bytes.Slice(88, 80))) ||
            (last?.Sequence == creation.Sequence && !bytes.Slice(168, 80).SequenceEqual(normalizedCreation)) ||
            (last?.Sequence == latest.Sequence && !bytes.Slice(168, 80).SequenceEqual(bytes.Slice(88, 80))) ||
            (latest.InputAmount != 0 && !bytes.Slice(168, 80).SequenceEqual(bytes.Slice(88, 80))) ||
            (creation.InputAmount != 0 && last == null)) Bad("Game evidence history correlation");
        return new(creation, latest, last, (flags & 2) != 0, (flags & 4) != 0);
    }
    private static GameAggroAdditionLab? ReadGameWitness(ReadOnlySpan<byte> bytes, ulong capture, bool optional, bool qualification, bool creation)
    {
        var sequence = R64(bytes, 0);
        if (sequence == 0 && optional) { if (bytes.IndexOfAnyExcept((byte)0) >= 0) Bad("absent Game witness must be zero"); return null; }
        if (!Counter(sequence) || bytes[8] > 2 || (bytes[9] & ~3) != 0 || bytes[10] != 0 || bytes[11] != 0 || (R32(bytes, 28) & ~(qualification ? (creation ? 7u : 1u) : 0u)) != 0)
            Bad("Game witness domain/reserved");
        var unmodified = (R32(bytes, 28) & 1) != 0;
        if (unmodified && (bytes[8] != 0 || unchecked((int)R32(bytes, 12)) < 0 || R32(bytes, 12) != R32(bytes, 16) || R32(bytes, 20) != 0x42c80000 || R32(bytes, 24) != 0x42c80000)) Bad("identity input contradicts amounts/multipliers");
        return new(capture, sequence, (AggroKind)bytes[8], unchecked((int)R32(bytes, 12)), unchecked((int)R32(bytes, 16)),
            R32(bytes, 20), R32(bytes, 24), ReadGamePose(bytes.Slice(32, 24), (bytes[9] & 1) != 0), ReadGamePose(bytes.Slice(56, 24), (bytes[9] & 2) != 0), unmodified);
    }
    private static GameAggroPoseLab? ReadGamePose(ReadOnlySpan<byte> bytes, bool known)
    {
        if (!known) { if (bytes.IndexOfAnyExcept((byte)0) >= 0) Bad("unknown Game pose must be zero"); return null; }
        var scope = new GameActorObservationScopeLab(R32(bytes, 0), R32(bytes, 4), R32(bytes, 8));
        var x = BitConverter.UInt32BitsToSingle(R32(bytes, 12)); var y = BitConverter.UInt32BitsToSingle(R32(bytes, 16));
        var z = BitConverter.UInt32BitsToSingle(R32(bytes, 20));
        if (scope.RuntimeWorldId != scope.InstanceId || scope.InstanceId == uint.MaxValue || scope.ZoneId == 0 ||
            !float.IsFinite(x) || !float.IsFinite(y) || !float.IsFinite(z)) Bad("Game pose scope/finite");
        return new(scope, x, y, z);
    }
}
