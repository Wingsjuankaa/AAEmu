using System.Reflection;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.UnitTests.Game.Models.Game.Units;

public class UnitCooldownPeekTests
{
    private static object Store(UnitCooldowns value, string name) => typeof(UnitCooldowns)
        .GetField(name, BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(value)!;
    private static int Count(object store) => (int)store.GetType().GetProperty("Count")!.GetValue(store)!;
    private static DateTime EndTime(object store, uint key)
    {
        var state = store.GetType().GetProperty("Item")!.GetValue(store, [key])!;
        return (DateTime)state.GetType().GetProperty("EndTime")!.GetValue(state)!;
    }

    [Test]
    public async Task ExpiredPeekDoesNotPruneOrArmAnyEntry()
    {
        var value = new UnitCooldowns();
        value.AddCooldown(71, 0, [91]);
        var own = Store(value, "_cooldowns"); var tags = Store(value, "_tagCooldowns");
        var now = DateTime.UtcNow;
        var result = value.PeekActivity(71, [91], now);
        await Assert.That(result).IsEqualTo(new UnitCooldowns.CooldownActivity(false, false));
        await Assert.That(Count(own)).IsEqualTo(1);
        await Assert.That(Count(tags)).IsEqualTo(1);
        await Assert.That(value.PeekActivity(999, [0, -1, 999], now)).IsEqualTo(result);
        await Assert.That(Count(own)).IsEqualTo(1);
        await Assert.That(Count(tags)).IsEqualTo(1);
        await Assert.That(value.CheckCooldown(71)).IsFalse(); // Existing mutating API still prunes.
        await Assert.That(value.CheckTagCooldown([91])).IsFalse();
        await Assert.That(Count(own)).IsEqualTo(0);
        await Assert.That(Count(tags)).IsEqualTo(0);
    }

    [Test]
    public async Task ExactExpirySlackUsesOriginalStrictComparison()
    {
        var value = new UnitCooldowns(); value.AddCooldown(71, 60000, [91]);
        var end = EndTime(Store(value, "_cooldowns"), 71);
        await Assert.That(value.PeekActivity(71, [91], end.AddMilliseconds(-250).AddTicks(-1)))
            .IsEqualTo(new UnitCooldowns.CooldownActivity(true, true));
        await Assert.That(value.PeekActivity(71, [91], end.AddMilliseconds(-250)))
            .IsEqualTo(new UnitCooldowns.CooldownActivity(false, false));
        await Assert.That(value.PeekActivity(71, [91], end.AddTicks(1)))
            .IsEqualTo(new UnitCooldowns.CooldownActivity(false, false));
        await Assert.That(Count(Store(value, "_cooldowns"))).IsEqualTo(1);
        await Assert.That(Count(Store(value, "_tagCooldowns"))).IsEqualTo(1);
    }

    [Test]
    public async Task SharedTagAndOwnActivityRemainDistinct()
    {
        var value = new UnitCooldowns(); value.AddCooldown(71, 60000, [91]);
        var now = DateTime.UtcNow;
        await Assert.That(value.PeekActivity(72, [0, -1, 91, 91], now))
            .IsEqualTo(new UnitCooldowns.CooldownActivity(false, true));
        await Assert.That(value.PeekActivity(71, null, now))
            .IsEqualTo(new UnitCooldowns.CooldownActivity(true, false));
        await Assert.That(value.CheckCooldown(71)).IsTrue();
        await Assert.That(value.CheckTagCooldown([91])).IsTrue();
    }

    [Test]
    [Arguments(DateTimeKind.Local)]
    [Arguments(DateTimeKind.Unspecified)]
    public async Task NonUtcObservationIsRejectedWithoutMutation(DateTimeKind kind)
    {
        var value = new UnitCooldowns();
        Assert.Throws<ArgumentException>(() =>
            value.PeekActivity(71, [91], DateTime.SpecifyKind(DateTime.UtcNow, kind)));
        await Assert.That(Count(Store(value, "_cooldowns"))).IsEqualTo(0);
        await Assert.That(Count(Store(value, "_tagCooldowns"))).IsEqualTo(0);
    }
}
