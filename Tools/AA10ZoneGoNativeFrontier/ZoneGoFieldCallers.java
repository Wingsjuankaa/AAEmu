// Bounded candidate discovery, not a field alias or def/use proof.
// @category AA10.ZoneGo
import ghidra.app.script.GhidraScript;
import ghidra.framework.data.DefaultProjectData;
import ghidra.framework.model.*;
import ghidra.program.model.listing.*;
import ghidra.program.model.symbol.*;
import ghidra.program.model.scalar.Scalar;
import ghidra.program.model.address.Address;
import com.google.gson.GsonBuilder;
import java.nio.file.*;
import java.nio.charset.StandardCharsets;
import java.util.*;

public class ZoneGoFieldCallers extends GhidraScript {
    private void files(DomainFolder folder, List<DomainFile> result) throws Exception {
        result.addAll(Arrays.asList(folder.getFiles()));
        for (DomainFolder child : folder.getFolders()) files(child, result);
    }
    @Override public void run() throws Exception {
        String[] args = getScriptArgs();
        if (args.length != 5 && args.length != 7 && args.length != 8) throw new IllegalArgumentException("output getter fieldOffset singleton fieldAddress [rangeStart rangeEnd [global-stores]]");
        boolean globalStores=args.length==8 && args[7].equals("global-stores");
        if (args.length==8 && !globalStores) throw new IllegalArgumentException("Unknown discovery mode");
        DefaultProjectData view = new DefaultProjectData(new ProjectLocator("/project", "AA10ZoneServer"), false, false);
        Program program = null;
        try {
            List<DomainFile> all = new ArrayList<>();
            files(view.getRootFolder(), all);
            DomainFile target = all.stream().filter(f -> f.getName().equals("x2game-dev_dedicate.dll")).findFirst().orElseThrow();
            program = (Program)target.getReadOnlyDomainObject(this, DomainFile.DEFAULT_VERSION, monitor);
            String expected = "8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a";
            if (!expected.equalsIgnoreCase(program.getExecutableSHA256())) throw new IllegalStateException("Binary identity differs");
            long offset = Long.parseUnsignedLong(args[2],16);
            if (offset > 0x10000) throw new IllegalArgumentException("Offset budget");
            Map<String,Function> candidates = new TreeMap<>();
            List<Object> incoming = new ArrayList<>();
            for (String query : new String[]{args[1],args[3],args[4]}) {
                Address address = program.getAddressFactory().getDefaultAddressSpace().getAddress(query);
                ReferenceIterator refs = program.getReferenceManager().getReferencesTo(address);
                while (refs.hasNext()) {
                    Reference ref = refs.next();
                    Function f = program.getFunctionManager().getFunctionContaining(ref.getFromAddress());
                    if (f == null) continue;
                    candidates.put(f.getEntryPoint().toString(), f);
                    incoming.add(Map.of("target",query,"from",ref.getFromAddress().toString(),"function",f.getEntryPoint().toString(),"type",ref.getReferenceType().toString()));
                    if (incoming.size()>2048 || candidates.size()>512) throw new IllegalStateException("Reference budget exceeded");
                }
            }
            if (args.length>=7) {
                Address start=program.getAddressFactory().getDefaultAddressSpace().getAddress(args[5]);
                Address end=program.getAddressFactory().getDefaultAddressSpace().getAddress(args[6]);
                long span=end.subtract(start);
                if (span<=0 || span>(globalStores ? 0x1000000 : 0x40000)) throw new IllegalArgumentException("Explicit function range budget");
                FunctionIterator functions=program.getFunctionManager().getFunctions(start,true);
                while (functions.hasNext()) {
                    Function f=functions.next();
                    if (f.getEntryPoint().compareTo(end)>=0) break;
                    candidates.put(f.getEntryPoint().toString(),f);
                    if (candidates.size()>(globalStores ? 100000 : 2048)) throw new IllegalStateException("Function range budget exceeded");
                }
            }
            List<Object> functions = new ArrayList<>();
            int scanned=0;
            for (Function f : candidates.values()) {
                List<Object> matches = new ArrayList<>();
                InstructionIterator it = program.getListing().getInstructions(f.getBody(),true);
                while (it.hasNext()) {
                    monitor.checkCancelled();
                    Instruction instruction=it.next();
                    if (++scanned>(globalStores ? 8000000 : 500000)) throw new IllegalStateException("Instruction budget exceeded");
                    boolean hit=false;
                    for (int operand=0;operand<(globalStores ? Math.min(1,instruction.getNumOperands()) : instruction.getNumOperands());operand++)
                        for (Object object : instruction.getOpObjects(operand))
                            if (object instanceof Scalar scalar && scalar.getSignedValue()==offset
                                    && (!globalStores || instruction.getOperandRefType(operand).isWrite())) hit=true;
                    if (hit) matches.add(Map.of("address",instruction.getAddress().toString(),"text",instruction.toString(),"bytes",HexFormat.of().formatHex(instruction.getBytes())));
                }
                if (!matches.isEmpty()) functions.add(Map.of("entry",f.getEntryPoint().toString(),"rva",Long.toHexString(f.getEntryPoint().subtract(program.getImageBase())),"name",f.getName(true),"instructions",matches));
                if (functions.size()>4096) throw new IllegalStateException("Candidate output budget exceeded");
            }
            Map<String,Object> result=new LinkedHashMap<>();
            result.put("binary_sha256",expected); result.put("base",program.getImageBase().toString());
            result.put("project_read_only",true); result.put("candidate_only",true);
            result.put("does_not_prove_receiver_alias",true);
            result.put("getter",args[1]); result.put("field_offset",args[2]);
            result.put("singleton",args[3]); result.put("field_address",args[4]);
            result.put("explicit_function_range",args.length>=7 ? List.of(args[5],args[6]) : List.of());
            result.put("global_store_scan",globalStores);
            result.put("incoming_references",incoming); result.put("candidate_functions_scanned",candidates.size());
            result.put("instructions_scanned",scanned); result.put("functions",functions);
            Files.writeString(Path.of(args[0]),new GsonBuilder().setPrettyPrinting().create().toJson(result)+"\n",StandardCharsets.UTF_8);
            println("ZONEGO_NATIVE_IDENTITY sha256="+expected);
        } finally {
            if (program!=null) program.release(this);
            view.close();
        }
    }
}
