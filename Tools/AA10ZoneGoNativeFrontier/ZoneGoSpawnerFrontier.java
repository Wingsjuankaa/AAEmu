// Inspect the existing server project as a read-only view, never as the active
// writable headless project. Output is bounded to symbols or explicit functions.
// @category AA10.ZoneGo
import ghidra.app.script.GhidraScript;
import ghidra.app.decompiler.DecompInterface;
import ghidra.app.decompiler.DecompileResults;
import ghidra.framework.data.DefaultProjectData;
import ghidra.framework.model.*;
import ghidra.program.model.listing.*;
import ghidra.program.model.symbol.*;
import com.google.gson.GsonBuilder;
import java.nio.file.*;
import java.nio.charset.StandardCharsets;
import java.util.*;

public class ZoneGoSpawnerFrontier extends GhidraScript {
    private void files(DomainFolder folder, List<DomainFile> result) throws Exception {
        result.addAll(Arrays.asList(folder.getFiles()));
        for (DomainFolder child : folder.getFolders()) files(child, result);
    }
    @Override public void run() throws Exception {
        String[] args = getScriptArgs();
        if (args.length < 2) throw new IllegalArgumentException("output.json phase [addresses]");
        boolean engineImport = args[1].equals("engine");
        boolean engine = engineImport || args[1].equals("engine-view");
        boolean ai = args[1].startsWith("ai-");
        boolean aiImport = args[1].equals("ai-import") || args[1].equals("ai-import-symbols");
        boolean physicsImport = args[1].equals("physics") || args[1].equals("physics-import");
        boolean physics = physicsImport || args[1].equals("physics-view");
        String moduleName = physics ? "cryphysics_dedicate.dll" : ai ? "cryaisystem_dedicate.dll" : engine ? "cry3dengine_dedicate.dll" : "x2game-dev_dedicate.dll";
        DefaultProjectData view = engineImport || aiImport || physicsImport ? null : new DefaultProjectData(new ProjectLocator("/project", physics ? "ZoneGoPhysics" : ai ? "ZoneGoNavigationAI" : engine ? "ZoneGoEngineClock" : "AA10ZoneServer"), false, false);
        Program program = null;
        try {
            if (engineImport || aiImport || physicsImport) {
                program = currentProgram;
                if (program == null || !program.getName().equals(moduleName)) throw new IllegalStateException("Expected bounded module import");
            } else {
                List<DomainFile> all = new ArrayList<>();
                files(view.getRootFolder(), all);
                for (DomainFile file : all) println("ZONEGO_PROJECT_FILE " + file.getPathname());
                DomainFile target = all.stream().filter(f -> f.getName().equals(moduleName)).findFirst()
                    .orElseThrow(() -> new IllegalStateException("Expected dedicate program missing"));
                program = (Program) target.getReadOnlyDomainObject(this, DomainFile.DEFAULT_VERSION, monitor);
            }
            String expected = physics ? "b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20" : ai ? "a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921" : engine ? "5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf" : "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a";
            if (!expected.equalsIgnoreCase(program.getExecutableSHA256()))
                throw new IllegalStateException("Unexpected analyzed binary SHA256: " + program.getExecutableSHA256());
            Map<String,Object> result = new LinkedHashMap<>();
            result.put("binary_sha256", expected);
            result.put("program", program.getName());
            result.put("language", program.getLanguageID().toString());
            result.put("base", program.getImageBase().toString());
            result.put("function_count", program.getFunctionManager().getFunctionCount());
            result.put("project_read_only", !engineImport && !aiImport && !physicsImport);
            result.put("engine_import", engineImport);
            result.put("owned_engine_project", engine);
            if (ai) { result.put("owned_ai_project", true); result.put("ai_import", aiImport); }
            if (physics) { result.put("owned_physics_project", true); result.put("physics_import", physicsImport); }
            if (args[1].equals("symbols") || ai && args[1].endsWith("-symbols")) {
                List<Object> matches = new ArrayList<>();
                SymbolIterator symbols = program.getSymbolTable().getAllSymbols(true);
                while (symbols.hasNext()) {
                    Symbol s = symbols.next();
                    String name = s.getName(true);
                    String lower = name.toLowerCase(Locale.ROOT);
                    Data data = program.getListing().getDataAt(s.getAddress());
                    String literal = data != null && data.getValue() instanceof String ? (String) data.getValue() : "";
                    boolean selected = lower.contains("npcspawner") || lower.contains("npcgroup") || lower.contains("zwspawnnpc") || lower.contains("wznpcstate") || lower.contains("npc_group") || lower.contains("formation_offset") || lower.contains("is_move_leader") || lower.contains("is_leader") || literal.contains("FROM npc_spawners");
                    if (args.length > 2) {
                        selected = false;
                        for (int i=2; i<args.length; i++) if (lower.contains(args[i].toLowerCase(Locale.ROOT)) || literal.toLowerCase(Locale.ROOT).contains(args[i].toLowerCase(Locale.ROOT))) selected = true;
                    }
                    if (selected) {
                        Map<String,Object> match = new TreeMap<>();
                        match.put("address", s.getAddress().toString());
                        match.put("name", name);
                        match.put("type", s.getSymbolType().toString());
                        match.put("string", data != null && data.getValue() instanceof String ? data.getValue() : null);
                        List<Object> refs = new ArrayList<>();
                        ReferenceIterator references = program.getReferenceManager().getReferencesTo(s.getAddress());
                        while (references.hasNext()) {
                            Reference reference = references.next();
                            Function f = program.getFunctionManager().getFunctionContaining(reference.getFromAddress());
                            Map<String,Object> edge = new TreeMap<>();
                            edge.put("from", reference.getFromAddress().toString());
                            edge.put("type", reference.getReferenceType().toString());
                            edge.put("function_entry", f == null ? null : f.getEntryPoint().toString());
                            refs.add(edge);
                            if (ai && refs.size() > 4096) throw new IllegalStateException("AI symbol reference budget exceeded");
                        }
                        match.put("references", refs);
                        matches.add(match);
                        if (ai && matches.size() > 4096) throw new IllegalStateException("AI symbol match budget exceeded");
                    }
                }
                result.put("symbols", matches);
            } else if (args[1].equals("decompile") || engine || ai || physics) {
                List<Object> functions = new ArrayList<>();
                DecompInterface decompiler = new DecompInterface();
                try {
                    if (!decompiler.openProgram(program)) throw new IllegalStateException(decompiler.getLastMessage());
                    for (int i = 2; i < args.length; i++) {
                        var address = program.getAddressFactory().getDefaultAddressSpace().getAddress(args[i]);
                        Function f = program.getFunctionManager().getFunctionContaining(address);
                        if (f == null) throw new IllegalStateException("No function at " + address);
                        DecompileResults d = decompiler.decompileFunction(f, physics ? 120 : 45, monitor);
                        if (!d.decompileCompleted()) throw new IllegalStateException(d.getErrorMessage());
                        List<Object> assembly = new ArrayList<>();
                        List<Object> strings = new ArrayList<>();
                        Map<String,Object> referencedBytes = new TreeMap<>();
                        InstructionIterator instructions = program.getListing().getInstructions(f.getBody(), true);
                        while (instructions.hasNext()) {
                            Instruction instruction = instructions.next();
                            assembly.add(new TreeMap<>(Map.of("address",instruction.getAddress().toString(),"text",instruction.toString(),
                                "bytes",HexFormat.of().formatHex(instruction.getBytes()))));
                            for (Reference ref : instruction.getReferencesFrom()) {
                                Data data = program.getListing().getDataAt(ref.getToAddress());
                                if (data != null && data.getValue() instanceof String)
                                    strings.add(new TreeMap<>(Map.of("at",instruction.getAddress().toString(),"to",ref.getToAddress().toString(),"value",data.getValue())));
                                if (ref.getReferenceType().isData() && program.getMemory().contains(ref.getToAddress()) && program.getMemory().getBlock(ref.getToAddress()).isInitialized() && !program.getMemory().getBlock(ref.getToAddress()).isWrite()) {
                                    byte[] raw = new byte[16];
                                    int count = program.getMemory().getBytes(ref.getToAddress(), raw);
                                    if (count > 0) referencedBytes.put(ref.getToAddress().toString(), HexFormat.of().formatHex(Arrays.copyOf(raw,count)));
                                }
                            }
                        }
                        List<String> callees = f.getCalledFunctions(monitor).stream().map(c -> c.getEntryPoint().toString()).sorted().toList();
                        List<Object> callers = new ArrayList<>();
                        ReferenceIterator incoming = program.getReferenceManager().getReferencesTo(f.getEntryPoint());
                        while (incoming.hasNext()) {
                            Reference ref = incoming.next();
                            Function caller = program.getFunctionManager().getFunctionContaining(ref.getFromAddress());
                            if (caller != null) callers.add(new TreeMap<>(Map.of("from",ref.getFromAddress().toString(),"function",caller.getEntryPoint().toString(),"type",ref.getReferenceType().toString())));
                        }
                        functions.add(new TreeMap<>(Map.of("entry",f.getEntryPoint().toString(),
                            "rva",Long.toHexString(f.getEntryPoint().subtract(program.getImageBase())),
                            "name",f.getName(true),"pseudo",d.getDecompiledFunction().getC(),"instructions",assembly,"strings",strings,"callees",callees,"referenced_bytes",referencedBytes,"callers",callers)));
                    }
                } finally { decompiler.dispose(); }
                result.put("functions", functions);
            } else throw new IllegalArgumentException("Unknown phase " + args[1]);
            Files.writeString(Path.of(args[0]), new GsonBuilder().serializeNulls().setPrettyPrinting().create().toJson(result)+"\n", StandardCharsets.UTF_8);
            println("ZONEGO_NATIVE_IDENTITY sha256=" + expected);
        } finally {
            if (view != null) {
                if (program != null) program.release(this);
                view.close();
            }
        }
    }
}
