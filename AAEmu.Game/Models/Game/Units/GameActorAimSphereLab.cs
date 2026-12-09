#nullable enable
using System.Numerics;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.Models;
using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.Game.Models.Game.Units;

// An explicit World projection domain. This host owns no native character or
// skeleton instance. It follows392656d0's no-character-instance branch; populated
// skeleton/root corrections are not supplied by this value or inferred as zero.
public enum GameActorAimPoseDomainLab : byte { Unknown, WorldNoCharacterInstanceYaw }

public readonly record struct GameActorAimSphereLabValue(uint ModelId, uint ActorModelId,
    uint DefinitionHeightWord, uint DefinitionRadiusWord, Vector3 Center, float Radius,
    GameActorAimPoseDomainLab PoseDomain, ModelPostureType ModelPosture, uint AnimActionId);

public static class GameActorAimSphereLab
{
    // Read on the same quiescent World dispatcher as the supplied observation.
    // The original Actor builder39277d00/39267af0 places its sphere at(0,0,height)
    // with model radius. AddBox and models.big require different geometry paths.
    // This captures no ray/angle/height verdict, permission, task or actor reference.
    public static bool TryCapture(Unit unit, in GameActorObservationLabValue observation,
        GameActorAimPoseDomainLab domain, out GameActorAimSphereLabValue sphere)
    {
        sphere = default;
        var npc = unit as Npc;
        var posture = unit.ModelPostureType;
        var animation = npc?.AnimActionId ?? 0;
        // ActorModelState is Npc's original idle-animation discriminator, not
        // a transform override. In the explicit no-character-instance domain
        // the model sphere uses the World root regardless of that animation.
        // Preserve its identity; do not disable/change the original posture.
        var supportedPosture = posture == ModelPostureType.None ||
            (npc != null && posture == ModelPostureType.ActorModelState && animation != 0);
        if (domain != GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw ||
            unit.GameActorLifeUnavailable || unit.ObjId != observation.ObjId ||
            !supportedPosture || unit.Transform?.Parent != null ||
            observation.Dead || observation.Hp <= 0 || observation.WorldRotationRadians.X != 0 || observation.WorldRotationRadians.Y != 0)
            return false;
        var modelId = unit.ModelId;
        var actor = ModelManager.Instance.GetActorModel(modelId);
        if (actor == null) return false;
        var model = ModelManager.Instance.GetModelType(modelId);
        if (model is not { Big: false, SubType: nameof(ActorModel) } || model.SubId != actor.Id || actor.AddBox)
            return false;
        if (!TryResolve(observation.WorldPosition, observation.WorldRotationRadians, observation.Scale,
                actor.Height, actor.Radius, domain, out var center, out var radius)) return false;
        if (unit.ModelId != modelId || unit.Scale != observation.Scale || unit.ModelPostureType != posture || (npc?.AnimActionId ?? 0) != animation)
            return false;
        sphere = new(modelId, actor.Id, BitConverter.SingleToUInt32Bits(actor.Height), BitConverter.SingleToUInt32Bits(actor.Radius),
            center, radius, domain, posture, animation);
        return true;
    }

    // Native AimSphere updater39ce6650: scale local center in f64, quaternion
    // helper returns f32, add f64 origin then roundf32. For local(0,0,height)
    // and yaw-only rotation the axis is unchanged. Radius multiplication isf32.
    // World owns the input transform in this explicit no-character-instance
    // domain; other pose domains are unavailable, never a guessed offset.
    public static bool TryResolve(Vector3 position, Vector3 rotationRadians, float scale,
        float height, float modelRadius, GameActorAimPoseDomainLab domain, out Vector3 center, out float radius)
    {
        center = default; radius = default;
        if (domain != GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw ||
            !Finite(position) || !Finite(rotationRadians) || rotationRadians.X != 0 || rotationRadians.Y != 0 ||
            !float.IsFinite(scale) || scale <= 0 || !float.IsFinite(height) || height < 0 ||
            !float.IsFinite(modelRadius) || modelRadius <= 0) return false;
        var rotatedZ = (float)((double)height * scale);
        var z = (float)((double)rotatedZ + position.Z);
        var scaledRadius = modelRadius * scale;
        if (!float.IsFinite(z) || !float.IsFinite(scaledRadius) || scaledRadius <= 0) return false;
        center = new((float)(0.0 + position.X), (float)(0.0 + position.Y), z);
        radius = scaledRadius;
        return true;
    }

    private static bool Finite(Vector3 value) => float.IsFinite(value.X) && float.IsFinite(value.Y) && float.IsFinite(value.Z);
}
