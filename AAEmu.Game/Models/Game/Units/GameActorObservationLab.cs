#nullable enable
using System.Numerics;
using System.Runtime.CompilerServices;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.World.Transform;
using AAEmu.Game.Models.StaticValues;

namespace AAEmu.Game.Models.Game.Units;

// Runtime instance identity, deliberately distinct from Transform.WorldId (template).
public readonly record struct GameActorObservationScopeLab(uint RuntimeWorldId, uint InstanceId, uint ZoneId);

// Neutral Game values, not a wire opcode or GoActorKind numeric mapping.
public enum GameActorObservationKindLab : byte { Player = 1, Npc = 2 }

public readonly record struct GameActorObservationLabValue(uint ObjId, GameActorObservationKindLab Kind,
    GameActorObservationScopeLab Scope, Vector3 WorldPosition, Vector3 WorldRotationRadians,
    float Scale, int Hp, int Mp, bool Dead, bool Visible, bool Stealth, bool NoFight, bool Returning);

/// <summary>
/// Current values only. Caller must run on its owning scheduler at a quiescent point for the
/// unit, its transform ancestors and buffs. Identity checks detect observed changes; they are
/// not a lock or an atomic snapshot against arbitrary concurrent writers or ABA changes.
/// No subscription, target/faction decision, gameplay action, transport or life revision is created.
/// </summary>
public static class GameActorObservationLab
{
    // Includes the actor transform. A portable profile bound, not a native hierarchy limit.
    public const int MaxTransformDepth = 64;

    [InlineArray(MaxTransformDepth)]
    private struct TransformScratch
    {
        private Transform _element0;
    }

    public static GameActorObservationLabValue Capture(Unit unit, GameActorObservationScopeLab expectedScope)
    {
        ArgumentNullException.ThrowIfNull(unit);
        var kind = unit is Character ? GameActorObservationKindLab.Player
            : unit is Npc ? GameActorObservationKindLab.Npc
            : throw new ArgumentException("observation supports Character or Npc only", nameof(unit));
        if (expectedScope.RuntimeWorldId != expectedScope.InstanceId ||
            expectedScope.InstanceId == Transform.NoInstanceId || expectedScope.ZoneId == 0)
            throw new ArgumentException("observation expected runtime scope", nameof(expectedScope));
        var id = unit.ObjId;
        if (id is 0 or > 0xffffff) throw new InvalidOperationException("observation ObjId domain");
        var world = unit.ParentWorld ?? throw new InvalidOperationException("observation missing ParentWorld");
        var transform = unit.Transform ?? throw new InvalidOperationException("observation missing Transform");
        var buffs = unit.Buffs ?? throw new InvalidOperationException("observation missing Buffs");
        CheckIdentity(unit, id, world, transform, buffs, expectedScope);

        // Validate before the original recursive World getter: no unbounded recursion on cycles.
        // These references are local validation scratch only and never escape into the DTO.
        TransformScratch chain = default;
        var depth = 0;
        for (Transform? current = transform; current != null; current = current.Parent)
        {
            if (depth == MaxTransformDepth) throw new InvalidOperationException("observation transform depth bound");
            for (var i = 0; i < depth; i++)
                if (ReferenceEquals(chain[i], current)) throw new InvalidOperationException("observation transform cycle");
            CheckTransform(current, world, expectedScope.InstanceId);
            chain[depth++] = current;
        }

        // Use the original hierarchy composition, including its parent scale and rotation order.
        var pose = transform.World ?? throw new InvalidOperationException("observation missing World pose");
        var position = pose.Position;
        var rotation = pose.Rotation;
        var scale = unit.Scale;
        if (!Finite(position) || !Finite(rotation) || !float.IsFinite(scale) || scale <= 0f)
            throw new InvalidOperationException("observation nonfinite pose or nonpositive scale");
        var hp = unit.Hp;
        var mp = unit.Mp;
        var visible = unit.IsVisible;
        var stealth = buffs.CheckBuffTag((uint)TagsEnum.Stealth);
        var noFight = buffs.CheckBuffTag((uint)TagsEnum.NoFight);
        var returning = buffs.CheckBuffTag((uint)TagsEnum.Returning);

        CheckIdentity(unit, id, world, transform, buffs, expectedScope);
        for (var i = 0; i < depth; i++)
        {
            CheckTransform(chain[i], world, expectedScope.InstanceId);
            if (!ReferenceEquals(chain[i].Parent, i + 1 < depth ? chain[i + 1] : null))
                throw new InvalidOperationException("observation transform parent changed");
        }
        return new(id, kind, expectedScope, position, rotation, scale, hp, mp, hp <= 0,
            visible, stealth, noFight, returning);
    }

    private static void CheckIdentity(Unit unit, uint id, WorldInstance world, Transform transform,
        IBuffs buffs, GameActorObservationScopeLab expected)
    {
        if (unit.ObjId != id || !ReferenceEquals(unit.ParentWorld, world) ||
            !ReferenceEquals(unit.Transform, transform) || !ReferenceEquals(transform.GameObject, unit) ||
            !ReferenceEquals(unit.Buffs, buffs) || world.Id != expected.RuntimeWorldId ||
            transform.InstanceId != expected.InstanceId || transform.ZoneId != expected.ZoneId)
            throw new InvalidOperationException("observation identity/runtime scope changed or mismatched");
    }

    private static void CheckTransform(Transform transform, WorldInstance world, uint instanceId)
    {
        var owner = transform.GameObject;
        if (owner == null || !ReferenceEquals(owner.Transform, transform) ||
            !ReferenceEquals(owner.ParentWorld, world) || transform.InstanceId != instanceId)
            throw new InvalidOperationException("observation parent ownership/runtime instance");
        var local = transform.Local;
        if (local == null || !Finite(local.Position) || !Finite(local.Rotation))
            throw new InvalidOperationException("observation nonfinite local pose");
        // Ancestor ZoneId need not equal a carried actor's ZoneId. StickyParent is not part
        // of Transform.World. Validate the scale used by the original composition only.
        if (owner is BaseUnit unit && (!float.IsFinite(unit.Scale) || unit.Scale <= 0f))
            throw new InvalidOperationException("observation nonpositive/nonfinite parent scale");
    }

    private static bool Finite(Vector3 value) => float.IsFinite(value.X) && float.IsFinite(value.Y) && float.IsFinite(value.Z);
}
