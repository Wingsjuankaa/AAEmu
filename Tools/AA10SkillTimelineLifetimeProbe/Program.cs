using System.Runtime.CompilerServices;
using System.Text.Json;
using AAEmu.Game.Core.Managers.Id;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

var checks = 0;
void Check(bool condition, string message)
{
    if (!condition) throw new InvalidOperationException(message);
    checks++;
}
var owners = new[] { Allocate(0), Allocate(1), Allocate(2) };
Collect();
foreach (var row in owners)
    Check(IsAlive(row.Owner), "Active timeline lost its actor");
SkillTlIdManager.ReleaseId(owners[0].Id);
Collect();
Check(!IsAlive(owners[0].Owner), "Released timeline retained its actor");
Check(IsAlive(owners[1].Owner) && IsAlive(owners[2].Owner), "Release affected another timeline");
SkillTlIdManager.ReleaseId(owners[0].Id); // Diagnostic duplicate release remains safe.
SkillTlIdManager.ReleaseId(0);
SkillTlIdManager.ReleaseId(owners[1].Id);
SkillTlIdManager.ReleaseId(owners[2].Id);
Collect();
Check(owners.All(row => !IsAlive(row.Owner)), "Released actor graph remained alive");
var retired = new List<WeakReference<BaseUnit>>();
for (var i = 0; i < 66000; i++)
{
    var row = Allocate(i%3);
    Check(row.Id is >= 10 and <= 65534, "Allocation left the native timeline range");
    SkillTlIdManager.ReleaseId(row.Id);
    if (i%256 == 0) retired.Add(row.Owner);
}
Collect();
Check(retired.All(owner => !IsAlive(owner)), "Released owners survived timeline-id wraparound");
Console.WriteLine(JsonSerializer.Serialize(new { passed = true, checks, allocations = 66003,
    linked_production_allocator = true, actor_types_stubbed = true, real_weak_reference_collection = true }));

[MethodImpl(MethodImplOptions.NoInlining)]
static (ushort Id, WeakReference<BaseUnit> Owner) Allocate(int kind)
{
    BaseUnit actor = kind switch { 0 => new BaseUnit(), 1 => new Npc(), _ => new Character() };
    return (SkillTlIdManager.GetNextId(actor), new(actor));
}
[MethodImpl(MethodImplOptions.NoInlining)]
static bool IsAlive(WeakReference<BaseUnit> owner) => owner.TryGetTarget(out _);
static void Collect() { GC.Collect(); GC.WaitForPendingFinalizers(); GC.Collect(); }

namespace AAEmu.Game.Models.Game.Units
{
    public class BaseUnit { public uint ObjId; public string Name; public object Transform; }
}
namespace AAEmu.Game.Models.Game.NPChar
{
    public class Npc : BaseUnit { public uint TemplateId; }
}
namespace AAEmu.Game.Models.Game.Char
{
    public class Character : BaseUnit { }
}
namespace NLog
{
    public sealed class Logger
    {
        public void Debug(string value) { }
        public void Warn(string value) { }
        public void Fatal(string value) { }
    }
    public static class LogManager { public static Logger GetCurrentClassLogger() => new(); }
}
