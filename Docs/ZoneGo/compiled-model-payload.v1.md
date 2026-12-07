# Payload compacto de slots de modelo compilado — v1

`compiledmodelpayload.go` y `_test.go` añaden el payload geométrico privado para V3, separado de SourceMetadataProof, V2 y el catálogo/escena. El compilador recibe CGF y proof autenticados; el loader sólo recibe payload y proof. Ningún objeto cargado retiene un CGF ni requiere payloads visuales omitidos.

API: `compileCompiledModelPayload(c *CGF, p *compiledModelMetadataProof)` y `parseCompiledModelPayloadOwned(data []byte, p *compiledModelMetadataProof)`, ambos retornan `(*compiledModelPayload,error)`. No seleccionan Node ni prueban configuración/admisión nativa. `NativeEligibility()` permanece `Unknown`.

## Formato canónico

El magic propio es `AA10DTA\0`. Header16: magic8, versión1/u32 en8 y slots4/u32 en12. Siguen cuatro filas de64 bytes y cuerpos contiguos desde offset272.

| Offset de fila | Bytes | Campo |
|---:|---:|---|
|0 |4 |kind:0 ausente,1 blob nativo embebido,2 buffer externo compacto |
|4 |4 |SourceTableRow original |
|8 |4 |StorageOffset del cuerpo en este payload |
|12 |4 |longitud del cuerpo |
|16 |32 |SHA-256 del cuerpo completo almacenado |
|48 |16 |reservados cero |

Los IDs archivados0/negativos significan slot ausente y permanecen en el proof. Su fila es64 bytes cero. Una referencia positiva debe resolver un CCCC0018/800 con header40 original válido, dataSize positivo y Size exactamente40+dataSize. Un positivo ausente/dañado no se transforma en ausencia.

Si los cuatro IDs son<=0, no se serializa un envelope vacío: compile y parse(nil,proof) devuelven `(nil,nil)`. Un payload no vacío para ese caso se rechaza. Esta condición **no es el predicado NoGeometry**: el source podría contener chunks físicos no referenciados u otras razones para quedar fuera de ese perfil. El validador NoGeometry de V3 es una unidad distinta.

Los cuerpos únicos se escriben en orden de primer slot. Slots que referencian el mismo SourceTableRow deben compartir kind/offset/longitud/digest y objeto; cualquier contradicción se rechaza. Filas de SourceTableRow distintos no se fusionan sólo porque sus cuerpos coincidan por bytes. No hay huecos, saltos de orden ni trailing bytes. Todo el payload está limitado a64MiB con aritmética ampliada y rangos comprobados antes de acceder a los cuerpos.

## Clasificación explícita

El compilador intenta primero `parsePhysicalBlobOwned` sobre el blob de origen. Si se acepta, kind1 conserva exactamente esos bytes. Sólo si el error es el perfil no soportado `ErrPhysicalBlobProfile` intenta `ImportCGFExternalPhysicalMesh` con MeshID y slot explícitos; su éxito produce kind2. Una corrupción genérica del reader nativo no se considera un miss ni habilita cualquier fallback. Si ambos perfiles fallan, se devuelve error con contexto de slot.

Kind1 se carga exclusivamente con `parsePhysicalBlobOwned`; kind2 exclusivamente con el parser `AA10EXT` ya aceptado en49. No se falsifica un `PhysicalBlob` o header V1 para el externo. Tampoco se aplana un compuesto: la evidencia de Node procede del inspector single-root y illuminator queda fuera de ella.

Los nuevos tags/constantes privadas son `compiledModelSlotAbsent`, `compiledModelSlotEmbedded` y `compiledModelSlotExternal`. No son enums nativos ni una ampliación silenciosa de los readers V1/V2.

## Auth del source y carga sin CGF

Antes de compilar se exige SHA actual del CGF igual al verificado y al SourceSHA del proof, header/tamaño/directorio iguales y evidencia Node idéntica. Además se cotejan **todos** los bytes retenidos de metadata/prefijos del proof con el CGF original: no basta comparar Evidence, porque Subsets u otra metadata fuera de ese struct podrían haberse alterado.

El loader deriva cada `CGFPhysicsSlot` de los cuatro IDs raw del proof y su header40 por TableRow. Conserva Slot/RegistrationType/ArchivedChunkID/SourceChunk/SourceStream/Header40 originales. El checksum de fila cubre el cuerpo nativo o compacto. El prefix checksum del proof autentica sus40 bytes. Sus SourceChunk offsets/tamaños son distintos de StorageOffset/StorageSize del payload.

Para kind2, el loader reconstruye `ExternalPhysicalMeshProvenance` por valor desde el ledger y el cuerpo:

- Mesh y Subsets: SHA de los chunks completos retenidos.
- Physics: SHA de header40+NativeBlob original4204.
- Positions e Indices: SHA de header40+XYZ/índices originales; verifica ID/type/version, selector0/5, count, stride12/2 y SourceChunk.Size exacto.
- Materiales externos: vuelve a derivar LOW8 MatID desde los rangos de Subsets800. Exige flags0, count1..10000, rangos alineados y válidos, MatID0..127, cobertura sin huecos/solapamientos y bytes idénticos al cuerpo compacto.

Los hashes completos reconstruidos de kind2 permiten devolver la misma provenance que el importador original. No prueban el SHA del CGF completo omitido: la identidad de ese original sigue confiando en la compilación offline y el SHA esperado del pack V3. El loader privado no toma un CGF falso ni necesita montarlo. No se inventan materiales/surface IDs para kind1 desde subsets visuales; sus materiales son los del blob nativo aceptado.

## Coherencia de bytes fuente más allá de prefijos

La validación une todos los intervalos conocidos del source: header/directorio, metadata completa, prefijos físicos y DataStream **y los nuevos cuerpos** NativeBlob/XYZ/índices. Ordena los intervalos y comprueba solapamientos byte a byte con ancla de mayor fin, sin reservar SourceBytes ni reconstruir un espacio sparse.

Esto cubre un caso que un prefix-check no detecta: un header físico40 puede ocupar bytes compatibles de Material, mientras el guard1 del NativeBlob que le sigue contradice bytes del Material completo. El proof de metadata aislado sigue siendo válido, pero el payload con ese cuerpo se rechaza. Los hashes de cuerpos y prefijos, aun refrescados, no reemplazan esta consistencia entre SourceLayout y StorageLayout.

Los materiales externos derivados no se colocan arbitrariamente como un intervalo raw del CGF: no existía ese stream de74 bytes en el source. Se valida su derivación desde subsets en una región propia del formato compacto.

## Ownership, alias de slots y accesores

El payload mantiene un buffer privado más un puntero al SourceMetadataProof inmutable. Sus `PhysicalBlob` y `ExternalPhysicalMesh` usan subspans cap-clipped de ese buffer, sin segunda copia geométrica. No retiene c ni su array visual. El proof y el payload pueden ser vistas de un único pack V3 compartido; mantener cualquiera puede retener ese pack completo. No se promete liberar una región individual de un owner compartido.

Los cuerpos externos `AA10EXT` ya codifican un slot. Cuando varios slots comparten SourceTableRow, ese cuerpo y su objeto/provenance corresponden al **primer slot canónico**. `External(i).Provenance().Slot` seguirá siendo ese primer slot. En cambio, `payload.Slot(i)` conserva el slot/registro solicitado. Catálogo/query deben usar este último como contexto de referencia; no mutar el objeto externo para cada instancia ni cambiar su header interno.

Métodos:

- `Slot(int)` devuelve información original por valor; `Kind(int)` devuelve el tag de fila.
- `Physical(int)` y `External(int)` devuelven objetos/tipo-presencia separados; ninguno convierte al otro. En un payload nil las consultas válidas dan ausencia, no un objeto vacío.
- `compiledModelSourceSlot(proof,int)` permite consultar IDs negativos/cero y metadata original aun cuando el payload sea nil; `Slot` sobre receiver nil falla porque no tendría proof del que obtenerlos.
- `OwnBufferBytes()` mide longitud de buffer serializado, no heap. `ReadAt` copia. `WriteTo` usa una copia acotada4KiB; nunca presta backing privado a un Writer que pudiera modificarlo.

Los accesores fallan para índices fuera de0..3; el zero value no nil sin proof no se presenta como un payload válido. Los objetos que sí contienen geometría mantienen lecturas concurrentes y accesores probados sin asignaciones.

## Validación autor

Contexto RAM HEAD49 `9746c3060579bbac07c13103e4ff90b9e844a2e7` más exactamente estos dos overlays. Context SHA `e020d2964a6bfb1e28267871b764c97310b914460582ca1f695ec6735b7cc2f4`,216 archivos/1587200 bytes; no contiene WIP del catálogo V3 ni cambios pendientes de Rules. Fuentes y helper de contexto permanecieron iguales durante la ejecución.

Linux Docker CPU2/RAM1GiB, red none, originales RO: cinco focales PASS sin SKIP. Incluyen aliases embedded/external, copia de buffer/provenance, nil canónico e IDs negativos, autenticación de Subsets fuera de Evidence,22 corrupciones nombradas de payload/metadata, todos los prefijos truncados de la fixture, EOF extra, contradicción de source más allá del prefix40 y concurrencia de ocho lectores. El acceso External/Triangle/Slot medido asigna0 veces por llamada. Vet geometry PASS. `FuzzCompiledModelPayload` cinco segundos/3421 ejecuciones PASS: smoke limitado, no cobertura exhaustiva.

| Modelo original | Resultado | Cuerpo | Envelope+filas | Payload serializado |
|---|---|---:|---:|---:|
|test_magma |slots vacíos, nil; no tag NoGeometry emitido aquí |0 |0 |0 |
|su_light_a |kind1, CTriMesh embedded original |10585 |272 |10857 |
|shield_31_1 |kind2, externo compacto original |5630 |272 |5902 |

El reload privado de su mantiene SHA del NativeBlob y longitud10585. El de shield coincide por valor en provenance/layout/view/buffer con el importador original y en los74 triángulos, XYZ y materiales. El compilador/cargador de payload no aplica Node1.2 ni epsilon, ni afirma que los arrays CMesh hayan pasado consumidores runtime de render sin cambios. Los `.dta` y `original-payload-observations.json` están en `artifacts/zonego/native-navigation/compiled-model-payload` con logs y timings.

La aceptación es de datos archivados, sin SourceNoGeometry tag nuevo, superficies runtime, entidad/partframe, NativeParity, World/gameplay o readiness. El estado externo post-render permanece desconocido. V1/V2, SourceMetadataProof, el importador publicado, los kernels y Java no se modificaron. No hubo nuevas consultas nativas, extracciones ni ejecución de DLL/Git/CI por este autor.
