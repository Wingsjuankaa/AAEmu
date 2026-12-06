using System.Buffers.Binary;
using System.Reflection;
using System.Reflection.Emit;
using System.Reflection.Metadata;
using System.Reflection.PortableExecutable;
using System.Security.Cryptography;
using System.Text.Json;

internal static class CapPatch
{
    internal static void Run(string source, string output)
    {
        var bytes = File.ReadAllBytes(source);
        var before = Convert.ToHexString(SHA256.HashData(bytes)).ToLowerInvariant();
        if (before is not ("a9cf8a8005e3f24a2e1972426eff54e0adcced41872df3f5b17774215bad8324" or
            "5898eebc1978dfc82daf78c81ae5bd8c625af008ec16a79db8bb1ca3fe609ac9"))
            throw new InvalidDataException("Require pinned dotnet-gcdump 9.0.661903 or 10.0.750501 original assembly");
        using var pe = new PEReader(new MemoryStream(bytes, writable: false));
        var metadata = pe.GetMetadataReader();
        var type = metadata.TypeDefinitions.Select(metadata.GetTypeDefinition)
            .Single(t => metadata.GetString(t.Name) == "DotNetHeapDumpGraphReader");
        var method = type.GetMethods().Select(metadata.GetMethodDefinition)
            .Single(m => metadata.GetString(m.Name) == "ConvertHeapDataToGraph");
        var rva = method.RelativeVirtualAddress;
        var section = pe.PEHeaders.SectionHeaders.Single(s => rva >= s.VirtualAddress && rva < s.VirtualAddress+s.VirtualSize);
        var bodyOffset = section.PointerToRawData+rva-section.VirtualAddress;
        var header = bytes[bodyOffset]&3;
        var headerSize = header == 2 ? 1 : header == 3 ? (BinaryPrimitives.ReadUInt16LittleEndian(bytes.AsSpan(bodyOffset))>>12)*4 : throw new InvalidDataException("Unexpected method header");
        var il = pe.GetMethodBody(rva).GetILBytes()!;
        var codes = typeof(OpCodes).GetFields(BindingFlags.Public|BindingFlags.Static)
            .Where(f => f.FieldType == typeof(OpCode)).Select(f => (OpCode)f.GetValue(null)!).ToDictionary(c => c.Value);
        var patches = new List<int>();
        for (var at = 0; at < il.Length;)
        {
            var raw = (short)il[at++];
            if (raw == 0xfe) raw = unchecked((short)(0xfe00|il[at++]));
            var code = codes[raw];
            var size = code.OperandType switch
            {
                OperandType.InlineNone => 0,
                OperandType.ShortInlineBrTarget or OperandType.ShortInlineI or OperandType.ShortInlineVar => 1,
                OperandType.InlineVar => 2,
                OperandType.InlineI8 or OperandType.InlineR => 8,
                OperandType.InlineSwitch => 4+4*BinaryPrimitives.ReadInt32LittleEndian(il.AsSpan(at)),
                _ => 4
            };
            if (code == OpCodes.Ldc_I4 && BinaryPrimitives.ReadInt32LittleEndian(il.AsSpan(at)) == 10000000)
                patches.Add(bodyOffset+headerSize+at);
            at += size;
        }
        if (patches.Count != 2) throw new InvalidDataException("Unexpected cap constant occurrences");
        foreach (var at in patches)
            BinaryPrimitives.WriteInt32LittleEndian(bytes.AsSpan(at), 20000000);
        var buffers = new List<int>();
        if (before == "5898eebc1978dfc82daf78c81ae5bd8c625af008ec16a79db8bb1ca3fe609ac9")
        {
            var controller = metadata.TypeDefinitions.Select(metadata.GetTypeDefinition)
                .Single(t => metadata.GetString(t.Name) == "EventPipeSessionController");
            var ctor = controller.GetMethods().Select(metadata.GetMethodDefinition)
                .Single(m => metadata.GetString(m.Name) == ".ctor");
            var ctorSection = pe.PEHeaders.SectionHeaders.Single(s => ctor.RelativeVirtualAddress >= s.VirtualAddress && ctor.RelativeVirtualAddress < s.VirtualAddress+s.VirtualSize);
            var ctorOffset = ctorSection.PointerToRawData+ctor.RelativeVirtualAddress-ctorSection.VirtualAddress;
            var ctorHeaderSize = (bytes[ctorOffset]&3) == 2 ? 1 : (BinaryPrimitives.ReadUInt16LittleEndian(bytes.AsSpan(ctorOffset))>>12)*4;
            var ctorIl = pe.GetMethodBody(ctor.RelativeVirtualAddress).GetILBytes()!;
            for (var at = 0; at < ctorIl.Length;)
            {
                var raw = (short)ctorIl[at++];
                if (raw == 0xfe) raw = unchecked((short)(0xfe00|ctorIl[at++]));
                var code = codes[raw];
                var size = code.OperandType switch
                {
                    OperandType.InlineNone => 0,
                    OperandType.ShortInlineBrTarget or OperandType.ShortInlineI or OperandType.ShortInlineVar => 1,
                    OperandType.InlineVar => 2,
                    OperandType.InlineI8 or OperandType.InlineR => 8,
                    OperandType.InlineSwitch => 4+4*BinaryPrimitives.ReadInt32LittleEndian(ctorIl.AsSpan(at)),
                    _ => 4
                };
                if (code == OpCodes.Ldc_I4 && BinaryPrimitives.ReadInt32LittleEndian(ctorIl.AsSpan(at)) == 1024)
                    buffers.Add(ctorOffset+ctorHeaderSize+at);
                at += size;
            }
            if (buffers.Count != 2) throw new InvalidDataException("Unexpected EventPipe buffer constants");
            foreach (var at in buffers)
                BinaryPrimitives.WriteInt32LittleEndian(bytes.AsSpan(at), 2048);
        }
        Directory.CreateDirectory(Path.GetDirectoryName(Path.GetFullPath(output))!);
        File.WriteAllBytes(output, bytes);
        Console.WriteLine(JsonSerializer.Serialize(new { source_sha256 = before,
            patched_sha256 = Convert.ToHexString(SHA256.HashData(bytes)).ToLowerInvariant(), method = "DotNetHeapDumpGraphReader.ConvertHeapDataToGraph",
            old_cap = 10000000, new_cap = 20000000, integer_operand_file_offsets = patches,
            eventpipe_buffer_mib = buffers.Count == 0 ? 1024 : 2048, buffer_operand_file_offsets = buffers,
            game_assemblies_modified = false, only_diagnostic_tool_copy_modified = true }));
    }
}
