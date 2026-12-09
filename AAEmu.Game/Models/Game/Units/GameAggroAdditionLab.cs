#nullable enable
using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.Game.Models.Game.Units;

// Detached Game inputs at the actual addition boundary. These are NOT native
// factor/priority/vector order or a group-average reference. No selection is enabled.
public readonly record struct GameAggroPoseLab(GameActorObservationScopeLab Scope, float X, float Y, float Z);
public readonly record struct GameAggroAdditionLab(ulong CaptureId, ulong Sequence, AggroKind Kind,
    int InputAmount, int AppliedAmount, uint SourceMultiplierBits, uint IncomingMultiplierBits,
    GameAggroPoseLab? OwnerPose, GameAggroPoseLab? SourcePose);
public sealed record GameAggroRowEvidenceLab(GameAggroAdditionLab Creation,
    GameAggroAdditionLab Latest, GameAggroAdditionLab? LastNonzeroInput);

public sealed partial class GameAggroFactsSource
{
    private ulong _additionSequence;
    private readonly ulong _additionCaptureId;

    // Called under Gate, on the owning World scheduler, immediately before the
    // existing row mutation. Resync changes transport stream, not this capture life.
    internal GameAggroAdditionLab? CaptureAddition(Unit source, AggroKind kind, int input, int applied,
        float sourceMultiplier, float incomingMultiplier)
    {
        if (!_options.CaptureAdditionEvidence || !_attached || !_capturing || _unsynced) return null;
        if (_additionSequence == long.MaxValue) { Unsync("addition-sequence-exhausted"); return null; }
        return new(_additionCaptureId, ++_additionSequence, kind, input, applied,
            BitConverter.SingleToUInt32Bits(sourceMultiplier), BitConverter.SingleToUInt32Bits(incomingMultiplier),
            CapturePose(_owner), CapturePose(source));
    }

    private static GameAggroPoseLab? CapturePose(Unit unit)
    {
        // Missing/invalid geometry remains unknown. Never substitute zero or a
        // later H4 position, and never interrupt the existing numerical effect.
        if (unit.ParentWorld is not { } world || unit.Transform is not { } transform) return null;
        try
        {
            var value = GameActorObservationLab.Capture(unit, new(world.Id, transform.InstanceId, transform.ZoneId));
            return new(value.Scope, value.WorldPosition.X, value.WorldPosition.Y, value.WorldPosition.Z);
        }
        catch (InvalidOperationException) { return null; }
        catch (ArgumentException) { return null; }
    }
}
