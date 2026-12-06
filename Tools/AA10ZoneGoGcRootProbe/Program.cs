using System.Reflection;
using System.Runtime.CompilerServices;
using System.Runtime.Loader;
using System.Text.Json;
using Graphs;

if (args.Length == 3 && args[0] == "--patch-cap")
{
    CapPatch.Run(args[1], args[2]);
    return;
}
if (args.Length is < 2 or > 3) throw new ArgumentException("Pass tool library directory, --inspect or GC graph path, and optional capture node cap");
var captureNodeCap = args.Length == 3 ? int.Parse(args[2]) : 10000000;
if (captureNodeCap is < 1 or > 50000000) throw new ArgumentException("Invalid capture node cap");
var directory = Path.GetFullPath(args[0]);
AssemblyLoadContext.Default.Resolving += (_, name) =>
{
    var path = Path.Combine(directory, name.Name+".dll");
    return File.Exists(path) ? AssemblyLoadContext.Default.LoadFromAssemblyPath(path) : null;
};
Run(args[1]);

[MethodImpl(MethodImplOptions.NoInlining)]
void Run(string path)
{
    var type = typeof(GCHeapDump).GetProperty("MemoryGraph")!.PropertyType;
    if (path != "--inspect")
    {
        if (new FileInfo(path).Length > 512L*1024*1024) throw new InvalidDataException("Graph exceeds 512 MiB");
        var dump = new GCHeapDump(path);
        var graph = dump.MemoryGraph;
        var count = checked((int)graph.NodeIndexLimit);
        if (count is < 1 or > 50000000) throw new InvalidDataException("Graph node budget exceeded");
        var names = new string[(int)graph.NodeTypeIndexLimit];
        var typeStorage = graph.AllocTypeNodeStorage();
        for (var i = 0; i < names.Length; i++)
            names[i] = graph.GetType((NodeTypeIndex)i, typeStorage).Name ?? "";
        var nodeStorage = graph.AllocNodeStorage();
        var targets = new List<int>();
        const string world = "AAEmu.Game.Models.Game.World.WorldInstance";
        for (var i = 0; i < count; i++)
        {
            var node = graph.GetNode((NodeIndex)i, nodeStorage);
            if (names[(int)node.TypeIndex] == world)
                targets.Add(i);
        }
        var parents = new int[count];
        Array.Fill(parents, -2);
        var queue = new int[count];
        var read = 0;
        var written = 1;
        queue[0] = (int)graph.RootIndex;
        parents[queue[0]] = -1;
        var remaining = targets.ToHashSet();
        while (read < written && remaining.Count != 0)
        {
            var index = queue[read++];
            remaining.Remove(index);
            var node = graph.GetNode((NodeIndex)index, nodeStorage);
            for (var child = node.GetFirstChildIndex(); child != NodeIndex.Invalid; child = node.GetNextChildIndex())
            {
                var at = (int)child;
                if (at < 0 || at >= count || parents[at] != -2) continue;
                parents[at] = index;
                queue[written++] = at;
            }
        }
        var paths = targets.Select(target =>
        {
            var trace = new List<object>();
            var seen = new HashSet<int>();
            for (var at = target; at >= 0 && seen.Add(at); at = parents[at])
            {
                var node = graph.GetNode((NodeIndex)at, nodeStorage);
                trace.Add(new { index = at, type = names[(int)node.TypeIndex], address = $"0x{graph.GetAddress((NodeIndex)at):x}", bytes = node.Size });
            }
            trace.Reverse();
            return new { target, reachable = parents[target] != -2, path = trace };
        }).ToArray();
        Console.WriteLine(JsonSerializer.Serialize(new
        {
            node_count = graph.NodeCount, node_index_limit = count,
            capture_node_cap = captureNodeCap, capture_node_cap_reached = count >= captureNodeCap,
            heap_bytes = graph.TotalSize, root_index = (int)graph.RootIndex, world_instances = targets.Count,
            nodes_visited = read, paths,
            sampled = dump.CountMultipliersByType != null,
            count_multiplier = dump.AverageCountMultiplier,
            world_type_info = names.Select((name, index) => new { name, index, multiplier = dump.CountMultipliersByType == null ? 1 : dump.CountMultipliersByType[index] }).Where(t => t.name.Contains("WorldInstance", StringComparison.Ordinal)).Take(20),
            collection_log = dump.CollectionLog,
            limitation = "Positive raw reference paths only: inspect root kind before classifying strength. Absence is not proof of collection, even below the node cap; transport loss may omit objects. No object payload values read"
        }));
        return;
    }
    Console.WriteLine(JsonSerializer.Serialize(new
    {
        graph_type = type.FullName,
        fields = type.GetFields().Select(f => f.ToString()),
        node = type.GetMethod("AllocNodeStorage")!.ReturnType.GetMembers().Where(m => m.MemberType is MemberTypes.Method or MemberTypes.Property or MemberTypes.Field).Select(m => m.ToString()),
        node_type = type.GetMethod("AllocTypeNodeStorage")!.ReturnType.GetMembers().Where(m => m.MemberType is MemberTypes.Method or MemberTypes.Property or MemberTypes.Field).Select(m => m.ToString()),
        graph_methods = type.GetMethods().Select(m => m.ToString()),
        properties = type.GetProperties().Select(p => new { p.Name, type = p.PropertyType.FullName }),
        methods = type.GetMethods().Where(m => m.Name.Contains("Node", StringComparison.Ordinal) || m.Name.Contains("Type", StringComparison.Ordinal))
            .Select(m => m.ToString())
    }));
}
