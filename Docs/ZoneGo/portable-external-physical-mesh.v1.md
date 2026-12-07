# Vista portable compacta de CTriMesh externo — v1

`ImportCGFExternalPhysicalMesh(c *CGF, meshID int32, slot uint32)` importa streams externos de un Mesh800 y slot explícitos desde un CGF verificado. El resultado es una vista inmutable de datos archivados con estado de compactación nativa derivado. No selecciona Node, no aplica su matriz y no amplía `BindCGFPhysics`, el catálogo o la escena.

El contrato fuente está en `native-cmesh-external-streams.v1.md`; la compacción sigue `native-physical-mesh-compaction.v1.md`. Los dos archivos nuevos son `internal/geometry/externalphysicalmesh.go` y `_test.go`. El dossier autor es `artifacts/zonego/native-navigation/portable-external-physical-mesh`.

## Ownership y representación propia

La entrada `*CGF` conserva sus reglas actuales: archivo máximo64MiB, SHA esperado verificado por su loader, índice por ID y getters sin alias mutable. El importador usa vistas privadas de esa entrada sólo durante la llamada. El resultado **no retiene `*CGF` ni su buffer completo**, tampoco nombres dinámicos, normales visuales, UV, tangentes ni un grafo por triángulo.

El resultado conserva un buffer propio: header tipado de32 bytes seguido de blob nativo original, XYZ externos, índices externos y bytes de material externos. El header lleva magic `AA10EXT\0`, versión1, Nv archivado, Ntri físico, Ntri externo, longitud del blob y slot, todos los words little endian. Es un formato privado propio: no es CGF, no es un nuevo blob nativo embebido y no se entrega como `*PhysicalBlob`.

También conserva metadata fija por valor: SHA del CGF original, tamaño/header CGF, cinco descriptores de chunk con SHA de cada chunk completo (Mesh, Physics, Positions, Indices, Subsets), slot/registro y su header físico40. Ningún accessor devuelve el backing slice. `Provenance`, `Layout`, `Counts` y `VertexView` devuelven valores; `ReadCompactAt` y `ReadNativeBlobAt` copian a memoria del llamador. No hay cursor ni caché mutable compartida.

En shield el payload es5598 bytes: blob4204 +XYZ876 +índices444 +material74; con header propio, `InputBytes()` informa5630. Esto mide longitud del buffer, **no heap retenido**: el objeto/descriptores fijos y redondeos del allocator son adicionales. `IndexBytes()==0` significa que no hay arrays de índices auxiliares; los descriptores viven en el objeto. No hay estimación de RAM de Zone ni comparación con renderer/runtime.

`CompactSHA256` cubre el buffer propio; no pretende cubrir por sí solo la procedencia fija del objeto ni reconstruir el SHA del CGF con visuales omitidos. Un futuro pack debe autenticar ambos según su schema. El CGF original se comprueba durante la compilación/importación offline.

## Perfil y límites explícitos

Se requiere FileType`0xffff0000`, Mesh800 LE sin bit31, tamaño276 y flags Mesh0. meshID y todos los IDs seleccionados deben ser positivos; slot debe estar en0..3 y su referencia Mesh debe existir. La correspondencia directorio/header embebido se valida con las reglas existentes; no se elige el primer chunk físico.

Posiciones se buscan por Mesh`+0x2c` (selector0), índices por Mesh`+0x40` (selector5). Ambos DataStream800 necesitan header40 completo, selector correcto, count exacto y tamaño exacto `40+count*stride`; strides son12/2. XYZ deben ser finitos y todos los índices u16 menores que Nv. Nv es1..1000000, Nidx positivo/múltiplo3 y Nidx/3 como máximo1000000. Las lecturas y multiplicaciones de tamaños se comprueban antes de reservar el buffer final.

Subsets800 requiere flags0, count1..10000 y tamaño `32+36*count`. firstIndex/indexCount deben estar alineados por3, sus rangos de índices/vértices deben caber en CMesh y MatID debe estar en0..127. Cada triángulo externo necesita exactamente una asignación de material; huecos y solapamientos se rechazan, incluso cuando los bytes de un solapamiento fueran iguales. Son restricciones adicionales del perfil portable para evitar memoria no inicializada, truncados o índices signed peligrosos; no se atribuyen como validadores universales al motor original.

Cada material es LOW8 de MatID, no el selector CGF del subset ni un surface ID. El buffer temporal del constructor usa128 como sentinel y pasa a ser la región final de materiales tras validarse; no se retiene una segunda copia. Los casos negativos prueban huecos, solapamientos y MatID alto, además de las seis clases mínimas de count/stride/selector y dominios de mapas.

El CCCC0018 seleccionado debe ser800 LE, header40 coherente y dataSize exacto, sin padding posterior. La envoltura nativa requiere guard1/kind CTriMesh1, Nv igual al CMesh, Ntri1..1000000, flags exactamente`0x20`, hasVertexMap1 y selector externo1. Este primer perfil acepta mode0, COBBTree0, nodos1..500000 y EOF exacto; valida los rangos de triángulos de nodos con count positivo. Los restantes bytes de árbol/metadata se preservan opacos. Flags40, CAABB, otros modos, mapa ausente o streams prestados no se incluyen por analogía.

La suma header+blob+XYZ+índices+material no puede superar64MiB. Los counts, spans y perfiles se validan antes de asignar esa suma. Las comprobaciones finales de cobertura pueden rechazar tras reservar ese buffer acotado. No hay una asignación del tamaño del CGF original ni copias de sus streams visuales innecesarios.

## Orden y vista efectiva

Para el triángulo físico i se selecciona primero `t=triangleMap[i]`, después el triple `externalIndices[3*t+k]` y el material externo t. Se aplica `vertexMap` a esos índices una vez. Los counts y dominios se validan por separado; los mapas pueden repetir valores.

`ArchivedTriangle(i)` devuelve el triple externo seleccionado **anterior al vertexMap**; `ExternalTriangle(i)` devuelve t. `ArchivedVertexBits` y `ArchivedVertexMap` preservan los datos originales. El blob nativo raw queda intacto, incluso si el estado final requiere compactar.

Sean I los índices ya remapeados y M el mapa. El candidato de base se calcula como `B=min(Nv, todos I, todos M[I])`, incluido el segundo lookup del contrato. Con el perfil no prestado flags20 se toma la compacción si `Nv < 4*B`, estrictamente. Los límites garantizan que la expresión matemática no desborda el dominio signed32 usado por el consumidor original.

`VertexView()` conserva ArchivedCount, CandidateBase, Base, Count y Compacted. Si compacta, Base=B y Count=Nv−B; si no, Base=0 y Count=Nv. `Counts().Vertices` es el count efectivo. `Triangle(i)` devuelve `M[externalIndices[3*t+k]]−Base`; `VertexBits(row)` lee los XYZ originales en row+Base. Esa pareja conserva exactamente los12 bytes XYZ de cada vértice del triángulo. `Vertex` sólo transforma esos words en un `Vec3`, sin aritmética geométrica.

`NativeVertexMap(row)` presenta el tail original M[row+Base]−Base como i32. Entradas no usadas pueden ser negativas. Ese mapa es una observación del estado compactado; **no se vuelve a aplicar a Triangle**, que ya es efectivo. Las pruebas separan el caso compactado, el guard de igualdad y el caso donde el segundo lookup reduce B e impide compactar. Una entrada no usada−15 está preservada como tal.

`Material(i)` devuelve su byte con presencia true para todo objeto aceptado; nunca inventa una ausencia ni un material por defecto para un hueco. Los accesores fallan ante nil/zero value, índices negativos o fuera de rango y no asignan memoria en el camino probado.

## Validación autor y límites de aceptación

El contexto RAM es HEAD47 `f18200be6f1d45e096e6d916b5cc94e4abd283d8` más exactamente estos dos Go; no contiene WIP de otros agentes. Hash del contexto: `8594d7106c5b807ce68e63c6aa899920c4ea81507d29776c06fffc593ad53af0`,206 archivos/1464320 bytes. El helper de contexto quedó intacto y ambos sources mantuvieron sus hashes durante el pase.

En Linux Docker CPU2/RAM1GiB pasaron cinco tests focalizados sin SKIP: ownership/límites/remapeo/materiales; compacción;24 subcasos negativos y todos los prefijos truncados de la fixture; concurrencia/0alloc; y shield retail. `go vet ./internal/geometry` pasó. `FuzzExternalPhysicalMesh` pasó cinco segundos/4867 ejecuciones: es un smoke acotado, no cobertura exhaustiva. Los tiempos start/end y logs están en el dossier.

La fixture retail está montada RO y conserva SHA `394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47`. Sus74 resultados coinciden en todos los vértices/índices/materiales y hashes con `cmesh-external-streams/shield-external-projection.v1.json`, derivado sin Go de los consumers nativos. El binder V1 sigue rechazando ese CGF por su perfil previo; la prueba exige conservar ese rechazo.

Quedan fuera la elección/aplicación de Node no identidad, propiedades, la eventual transformación de CMesh entre `LoadMesh` y el registro físico, registros de entidad/compound, superficies runtime y consultas World. En particular, la llamada `30030500`/SetFromMesh anterior a `30047f40` necesita el gate faceCount CMesh+88 y cvar apropiados para enlazar estos arrays archivados con los arrays que realmente recibe LoadGeometry; esa investigación es separada. Esta vista no afirma que ese intermedio sea inocuo. No cambia84/22/10, no crea un collider vacío ni resuelve readiness. El árbol y los kernels IEEE posteriores siguen contratos separados con su límite MXCSR explícito.
