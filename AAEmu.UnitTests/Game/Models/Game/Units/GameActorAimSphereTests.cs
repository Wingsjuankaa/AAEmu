using System.Numerics;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.UnitTests.Game.Models.Game.Units;

public class GameActorAimSphereTests
{
    [Test]
    public async Task OriginalYawOnlySphereUsesCatalogHeightAndScaledRadius()
    {
        var ok = GameActorAimSphereLab.TryResolve(new(10, 20, 30), new(0, 0, 1.7f), 2, 1.5f, .55f,
            GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw, out var center, out var radius);
        await Assert.That(ok).IsTrue();
        await Assert.That(center).IsEqualTo(new Vector3(10, 20, 33));
        await Assert.That(BitConverter.SingleToUInt32Bits(radius)).IsEqualTo(0x3f8ccccdu);
    }

    [Test]
    public async Task OriginalHelperRoundsScaledLocalCenterBeforeAddingWorldOrigin()
    {
        var onePlus = BitConverter.UInt32BitsToSingle(0x3f800001);
        var cancelRoundedProduct = BitConverter.UInt32BitsToSingle(0xbf800002);
        var ok = GameActorAimSphereLab.TryResolve(new(0, 0, cancelRoundedProduct), Vector3.Zero,
            onePlus, onePlus, onePlus, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw, out var center, out var radius);
        await Assert.That(ok).IsTrue();
        // Exact product has an extra2^-46. Native3929d760 returnsf32 before
        //39ce6650 adds the origin, so the original result cancels to zero.
        await Assert.That(BitConverter.SingleToUInt32Bits(center.Z)).IsEqualTo(0u);
        await Assert.That(BitConverter.SingleToUInt32Bits(radius)).IsEqualTo(0x3f800002u);
    }

    [Test]
    public async Task UnknownPoseDomainPitchRollAndInvalidWordsAreUnavailable()
    {
        var cases = new (Vector3 Position, Vector3 Rotation, float Scale, float Height, float Radius, GameActorAimPoseDomainLab Domain)[]
        {
            (default, default, 1, 1.5f, .55f, GameActorAimPoseDomainLab.Unknown),
            (default, new(float.Epsilon, 0, 0), 1, 1.5f, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, new(0, -float.Epsilon, 0), 1, 1.5f, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (new(float.NaN, 0, 0), default, 1, 1.5f, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, new(0, 0, float.PositiveInfinity), 1, 1.5f, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, 0, 1.5f, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, -1, 1.5f, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, float.NaN, 1.5f, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, 1, -1, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, 1, float.NaN, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, 1, 1.5f, 0, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, 1, 1.5f, float.NaN, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, float.MaxValue, float.MaxValue, .55f, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw),
            (default, default, float.MaxValue, 0, float.MaxValue, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw)
        };
        foreach (var c in cases)
        {
            var ok = GameActorAimSphereLab.TryResolve(c.Position, c.Rotation, c.Scale, c.Height, c.Radius, c.Domain,
                out var center, out var radius);
            await Assert.That(ok).IsFalse();
            await Assert.That(center).IsEqualTo(default(Vector3));
            await Assert.That(radius).IsEqualTo(0f);
        }
    }
}
