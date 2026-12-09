#nullable enable
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;

namespace AAEmu.Game.Models.Game.Units;

// Detached Game inputs at the actual addition boundary. These are NOT native
// factor/priority/vector order or a group-average reference. No selection is enabled.
public readonly record struct GameAggroPoseLab(GameActorObservationScopeLab Scope, float X, float Y, float Z);
public readonly record struct GameAggroAdditionLab(ulong CaptureId, ulong Sequence, AggroKind Kind,
    int InputAmount, int AppliedAmount, uint SourceMultiplierBits, uint IncomingMultiplierBits,
    GameAggroPoseLab? OwnerPose, GameAggroPoseLab? SourcePose, bool UnmodifiedDamageInput = false);
public sealed record GameAggroRowEvidenceLab(GameAggroAdditionLab Creation,
    GameAggroAdditionLab Latest, GameAggroAdditionLab? LastNonzeroInput,
    bool UnmodifiedDamageHistory = false, bool NativeIdentityDamage = false);

public sealed partial class GameAggroFactsSource
{
    private ulong _additionSequence;
    private readonly ulong _additionCaptureId;
    private bool _nativeIdentityHistory;

    private void InitializeNativeIdentityHistory()
    {
        if (!_options.FreshUngroupedOwner || !_options.CaptureAdditionEvidence || !_owner.AggroTable.IsEmpty || _owner.Buffs == null) return;
        var good = new List<Buff>(); var bad = new List<Buff>(); var hidden = new List<Buff>();
        _owner.Buffs.GetAllBuffs(good, bad, hidden, true);
        _nativeIdentityHistory = !good.Concat(bad).Concat(hidden).Any(b => b.Template.Taunt || b.Template.TauntWithTopAggro)
            && NoAggroModifiers(_owner, UnitAttribute.IncomingAggroMul);
    }

    // Notification only. It never implements native taunt with a guessed clock,
    // changes credit/targets or restores eligibility after a temporary modifier.
    public void InvalidateNativeIdentityHistory()
    {
        lock (Gate)
        {
            if (!_nativeIdentityHistory) return;
            _nativeIdentityHistory = false;
            if (_depth.Count == 0) Publish(baseline: false);
        }
    }

    private static bool NoAggroModifiers(Unit unit, UnitAttribute attribute) =>
        unit.GetBonuses(attribute).Count == 0 && unit.GetDynamicBonuses(attribute).Count == 0;

    private GameAggroRowEvidenceLab QualifyNativeIdentity(GameAggroRowEvidenceLab evidence) => evidence with
    {
        NativeIdentityDamage = _nativeIdentityHistory && evidence.UnmodifiedDamageHistory &&
            NoAggroModifiers(_owner, UnitAttribute.IncomingAggroMul) && _owner.IncomingAggroMul == 100f
    };

    // Read-only admission witness on the caller's quiescent World dispatcher.
    // Unlike RequestCurrentSnapshot this neither publishes nor advances H3.
    // The two-row bound is deliberate: it grants no general table/suffix port.
    public bool TryCaptureNativeIdentityDamageRows(ulong expectedStream, ulong expectedRevision,
        out GameAggroFactsRow[] rows)
    {
        rows = [];
        lock (Gate)
        {
            if (!MatchesStreamLocked(expectedStream) || expectedRevision == 0 || _revision != expectedRevision ||
                !_capturing || _unsynced || _dead || _depth.Count != 0 || _owner.GameActorLifeUnavailable ||
                _owner.ObjId != _ownerId || _owner.Hp <= 0 || _owner.AggroTable.Count is < 1 or > 2) return false;
            var values = new List<GameAggroFactsRow>(2);
            foreach (var entry in _owner.AggroTable)
            {
                if (values.Count == 2 || entry.Value.Owner is not { } unit || unit.ObjId != entry.Key) return false;
                var (components, captured) = entry.Value.GetFacts();
                if (components is not { Damage: > 0, Heal: 0, Direct: 0 } || captured == null ||
                    captured.Creation.CaptureId != _additionCaptureId) return false;
                var evidence = QualifyNativeIdentity(captured);
                if (!evidence.NativeIdentityDamage) return false;
                values.Add(new(unit, unit.ObjId, components.Damage, components.Heal, components.Direct, evidence));
            }
            if (values.Count is < 1 or > 2 || values.Count != _owner.AggroTable.Count) return false;
            rows = values.ToArray();
            return true;
        }
    }

    // Called under Gate, on the owning World scheduler, immediately before the
    // existing row mutation. Resync changes transport stream, not this capture life.
    internal GameAggroAdditionLab? CaptureAddition(Unit source, AggroKind kind, int input, int applied,
        float sourceMultiplier, float incomingMultiplier)
    {
        if (!_options.CaptureAdditionEvidence || !_attached || !_capturing || _unsynced) return null;
        if (_additionSequence == long.MaxValue) { Unsync("addition-sequence-exhausted"); return null; }
        return new(_additionCaptureId, ++_additionSequence, kind, input, applied,
            BitConverter.SingleToUInt32Bits(sourceMultiplier), BitConverter.SingleToUInt32Bits(incomingMultiplier),
            CapturePose(_owner), CapturePose(source), kind == AggroKind.Damage && input >= 0 && input == applied &&
            BitConverter.SingleToUInt32Bits(sourceMultiplier) == 0x42c80000 && BitConverter.SingleToUInt32Bits(incomingMultiplier) == 0x42c80000 &&
            NoAggroModifiers(source, UnitAttribute.AggroMul) && NoAggroModifiers(_owner, UnitAttribute.IncomingAggroMul));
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
