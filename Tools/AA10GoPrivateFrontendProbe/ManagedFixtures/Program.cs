using System.Reflection;
using System.Runtime.Loader;
using System.Text.Json;

string[] dirs = ["/repo/AAEmu.Game/bin/Release/net10.0", "/repo/AAEmu.Commons/bin/Release/net10.0"];
AssemblyLoadContext.Default.Resolving += (_, name) =>
{
    var file = dirs.Select(d => d + "/" + name.Name + ".dll").FirstOrDefault(File.Exists);
    return file is null ? null : AssemblyLoadContext.Default.LoadFromAssemblyPath(file);
};
var npc = ManagedSource.Npc(); var getter = ManagedSource.GetterContext(50);
if (npc.Out != 100 || npc.In != 100 || getter.Out != 150 || getter.In != 100) throw new Exception("managed getter baselines");
File.WriteAllText(args[0], JsonSerializer.Serialize(new
{
    classification = "fresh current pinned managed writer; no byte patch; helper identical to accepted58",
    npc = new { body_hex = Convert.ToHexString(npc.Body).ToLowerInvariant(), npc.Out, npc.In, npc.Provenance },
    getter150 = new { getter.Out, getter.In }
}, new JsonSerializerOptions { WriteIndented = true }));
Console.WriteLine("managed NPC writer and actual Character.Getters baseline100/bonus50=>150 PASS");
