#nullable enable
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.Models;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.SkillControllers;

namespace AAEmu.Game.Models.Game.Units;

public readonly record struct GameNpcMovementEligibilityLabValue(uint ObjId, uint TemplateId, uint TemplateModelId,
    uint ActorModelId, uint StanceId, GameStanceType Stance, bool KnownActorModel, bool KnownStance,
    bool GroundModel, bool InBattle, bool Dead, bool LifeUnavailable, bool Stun, bool Sleep, bool Root,
    bool Knockdown, bool Fastened, bool Shackle, bool Snare, bool ControllerRunning,
    float BaseMoveSpeed, float MoveSpeedMul, float EffectiveMoveSpeed)
{
    // Native39212f30/39258910: these are independent of the movement gate.
    // An ended but still present controller is not controller absence.
    public bool TurnFactsCaptured { get; init; }
    public bool Psychokinesis { get; init; }
    public bool ImpossibleRotate { get; init; }
    public bool ControllerPresent { get; init; }
    public bool CanTurn => TurnFactsCaptured && !Stun && !Sleep && !Psychokinesis && !ImpossibleRotate && !ControllerPresent;
}

// Caller owns a quiescent World scheduler, including buffs/models/template.
// No refs escape, no mutations or global subscriptions. These are current
// World predicates, not names or semantics for unknown native Zone flags.
public static class GameNpcMovementEligibilityLab
{
    public static GameNpcMovementEligibilityLabValue Capture(Npc npc, GameActorObservationScopeLab expectedScope)
    {
        ArgumentNullException.ThrowIfNull(npc);
        var before = GameActorObservationLab.Capture(npc, expectedScope);
        var template = npc.Template ?? throw new InvalidOperationException("Movement missing NPC template");
        var templateId = npc.TemplateId;
        var modelId = template.ModelId;
        var stanceKind = npc.CurrentGameStance;
        var inBattle = npc.IsInBattle;
        var buffs = npc.Buffs;
        var controller = npc.ActiveSkillController;
        var model = ModelManager.Instance.GetActorModel(modelId);
        GameStance? stance = null;
        var knownModel = model != null;
        var knownStance = model != null && model.Stances != null &&
            Enum.IsDefined(stanceKind) && model.Stances.TryGetValue(stanceKind, out stance) && stance != null;
        // Never call the fallback getter for absent model/stance. NaN states
        // unsupported here and is rejected by the World autonomous policy.
        var baseSpeed = knownStance ? npc.BaseMoveSpeed : float.NaN;
        var multiplier = npc.MoveSpeedMul;
        var stun = false; var sleep = false; var root = false; var knockdown = false; var fastened = false;
        var psychokinesis = false; var impossibleRotate = false;
        // One original owned effects snapshot; enumerate all relevant flags,
        // rather than allocating five snapshots or stopping at the first CC.
        foreach (var effect in buffs.GetEffectsMatchingCondition(static _ => true))
        {
            stun |= effect.Template.Stun; sleep |= effect.Template.Sleep; root |= effect.Template.Root;
            knockdown |= effect.Template.Knockdown; fastened |= effect.Template.Fastened;
            psychokinesis |= effect.Template.Psychokinesis; impossibleRotate |= effect.Template.ImpossibleRotate;
        }
        var shackle = buffs.CheckBuffs(SkillManager.Instance.GetBuffsByTagId((uint)SkillConstants.Shackle));
        var snare = buffs.CheckBuffs(SkillManager.Instance.GetBuffsByTagId((uint)SkillConstants.Snare));
        var running = (controller?.State ?? SkillController.SCState.Ended) == SkillController.SCState.Running;
        var lifeUnavailable = npc.GameActorLifeUnavailable;
        var after = GameActorObservationLab.Capture(npc, expectedScope);
        if (before != after || npc.TemplateId != templateId || !ReferenceEquals(npc.Template, template) || npc.Template.ModelId != modelId ||
            npc.CurrentGameStance != stanceKind || npc.IsInBattle != inBattle || !ReferenceEquals(npc.Buffs, buffs) ||
            !ReferenceEquals(npc.ActiveSkillController, controller) || !ReferenceEquals(ModelManager.Instance.GetActorModel(modelId), model) ||
            npc.GameActorLifeUnavailable != lifeUnavailable ||
            (knownStance && (!model!.Stances.TryGetValue(stanceKind, out var currentStance) || !ReferenceEquals(currentStance, stance))))
            throw new InvalidOperationException("Movement capture identity/state changed");
        return new(before.ObjId, templateId, modelId, model?.Id ?? 0, stance?.Id ?? 0, stanceKind,
            knownModel, knownStance, model is { MovementId: 0 or 1 or 3, FlyMode: false, UnderwaterCreature: false } && !npc.IsOffGround,
            inBattle, before.Dead, lifeUnavailable, stun, sleep, root, knockdown, fastened, shackle, snare, running,
            baseSpeed, multiplier, baseSpeed * multiplier)
        {
            TurnFactsCaptured = true, Psychokinesis = psychokinesis, ImpossibleRotate = impossibleRotate,
            ControllerPresent = controller != null
        };
    }
}
