# Proof compacto de metadata de modelo compilado — v1

`compiledmodelproof.go` y `_test.go` añaden un ledger privado de metadata para V3. Compila un CGF verificado y conserva su header/directorio originales, los chunks de metadata requeridos completos y sólo40 bytes de cada chunk físico/DataStream. El mismo validador Node de Inspector49 produce evidencia por valor idéntica desde CGF y proof. No reconstruye un CGF, no contiene geometría duplicada y no decide DataKind, presencia de slot, NoGeometry ni admisión nativa.

API privada: `compileCompiledModelMetadataProof(*CGF)` y `parseCompiledModelMetadataProofOwned([]byte)`. El tipo implementa `noGeometrySource` para `inspectCGFCompiledSimpleNodeMetadata(source, sourceSHA)`. `Evidence()` deriva la evidencia por valor cuando se solicita; no guarda una segunda serialización ni una copia residente del struct Inspector49.

## Formato y offsets

El formato es propio, magic `AA10CMP\0`, versión1. Tiene header80, directorio original completo, filas de almacenamiento44 y raw metadata/prefijos contiguos en orden original TableRow. Comparte la forma de ledger usada por V2, pero su magic y semántica de prefijos son distintos. No amplía el reader `AA10NGE` ni la validación NoGeometry de V2.

| Offset decimal | Bytes | Contenido |
|---:|---:|---|
|0 |8 |magic propio |
|8 |4 |versión1 |
|12 |4 |tamaño del CGF original |
|16 |32 |SHA-256 del CGF original, como provenance |
|48 |20 |header completo original CGF |
|68 |4 |longitud del directorio retenido |
|72 |4 |cantidad de filas de payload/prefijo |
|76 |4 |tamaño exacto del proof |
|80 |dirBytes |directorio original: count y descriptores744/745 |
|80+dirBytes |44×payloadCount |filas TableRow/u32, StorageOffset/u32, StoredBytes/u32, SHA-256/32 |
|después de filas |variable |raw metadata y prefijos, sin gaps ni trailing bytes |

Se admite CGF `0x744`/`0x745`, FileType `0xffff0000`, count1..10000. El SourceSHA debe ser no cero. `0x744` resuelve tamaños por siguiente offset, rechaza offsets duplicados y usa sourceBytes para el último chunk; ambos perfiles ordenan el índice por ID firmado y rechazan IDs repetidos. El ledger no asume que TableRow sea ese índice por ID.

Los tamaños/spans se calculan con aritmética ampliada y se comprueban antes de crear el índice de8 bytes por chunk. Proof y tamaño original están limitados a64MiB. Las filas canónicas deben enumerar exactamente todos los tipos requeridos, sin omitir ni duplicar filas, con digest de cada tramo almacenado y EOF exacto.

## Qué se retiene y qué se puede leer

Se conserva completo cada Node `0xcccc000b`, Mesh `0xcccc0000`, Material `0xcccc0014`, Subsets `0xcccc0017` y ExportFlags `0xcccc0015`. Los Node se guardan por su tamaño completo original: el Node de su_light_a mide242 bytes e incluye sus22 bytes de propiedades; no se trunca a220 ni se guarda otra copia de esas propiedades/matriz.

Se conserva **sólo el header40** de cada Physics `0xcccc0018` y DataStream `0xcccc0016`, aunque no esté referenciado por el Mesh. De posiciones/índices/normales/UV/tangentes se guardan sus headers originales, no sus payloads. El tipo/version/header embebido debe coincidir con el directorio; prefijos cortos se rechazan. DataStream800 comprueba que count×elementBytes cabe en el SourceChunk después del header40. Esta es una comprobación de rango de metadata, no una interpretación geométrica de cada selector visual desconocido. Physics800 comprueba que dataSize cabe en SourceChunk después de40.

`Header40(originalTableRow, expectedType)` devuelve `[40]byte` por valor; sólo acepta los tipos16/18 y exige el tipo esperado. `PhysicalHeader40(tableRow)` es la envoltura específica18. Los offsets y Size de `Chunk()` siguen siendo los del CGF original; StorageOffset/StoredBytes de las filas son otro espacio de direcciones.

`noGeometryBytes(ch)` sólo devuelve metadata completa y verifica el descriptor entero contra la tabla original. **Siempre rechaza leer un Physics/DataStream como chunk completo**, incluso si su Size original es40. Un prefijo no se hace pasar por un slice de longitud SourceChunk.Size. Los slices internos válidos están cap-clipped; ninguna API pública presta el buffer.

El ledger valida además los headers/versiones observados de metadata: Node823, Mesh800, Material800, Subsets800 y ExportFlags1. Material conserva nombre terminado y child count0..64; el árbol alcanzable por el MaterialID del Node se valida con límites de profundidad32/trabajo10000 y rechazo de ciclos. Subsets necesita count1..10000 y al menos su bloque base de36 bytes por fila; otros bytes/flags se conservan, sin convertir aquí sus selecciones en un resultado físico. ExportFlags completo debe incluir su word de flags. Las políticas de geometría/ausencia pertenecen a un validador V3 posterior.

## Coherencia de intervalos originales

El ledger comprueba un único archivo fuente posible en todos los bytes conocidos: header original en0, directorio en SourceTableOffset, metadata completa en SourceChunk.Offset y prefijos40 en sus SourceOffsets. Ordena esos intervalos y compara cada solapamiento byte por byte con el ancla de mayor fin. Incluye **todos los prefijos**, no sólo metadata completa.

Se rechaza un prefijo que contradiga header/directorio, otro prefijo o metadata completa aunque el atacante haya actualizado su digest y header embebido. Solapamientos parcialmente compatibles siguen aceptados: no se impone una prohibición general distinta del contrato. No se asigna un buffer de SourceBytes ni se rellenan huecos para reconstruir un CGF falso.

## Ownership y confianza

El compilador verifica nuevamente SHA del buffer CGF original antes de leerlo. El resultado conserva sólo su buffer compacto y el índice de8 bytes/chunk; no retiene `*CGF`, paths, strings dinámicos o buffers visuales/físicos originales. `SourceSHA256`, Header y Evidence se devuelven por valor.

El parser privado recibe ownership exclusivo o un subspan compartido **inmutable y cap-clipped** de un pack verificado. No modifica ese buffer. Mantener la vista puede retener el pack completo si éste es su owner; no se promete liberar fragmentos individuales de un pack compartido.

`InputBytes()` significa tamaño de fuente original, para satisfacer `noGeometrySource`. `OwnBufferBytes()`/`ProofBytes()` mide longitud del proof; `IndexBytes()` cuenta el backing del índice. Son contadores de bytes declarados, no una medición de heap o RSS. `ReadAt` copia al destino. `WriteTo` usa una copia acotada de4KiB y nunca entrega el buffer privado al Writer; un Writer que conserve o modifique su argumento no puede mutar el proof. Escrituras parciales producen `io.ErrShortWrite`.

El loader **no puede recalcular SHA del CGF original** desde metadata que omite visuales/blobs. Ese SHA y SourceLayout son provenance del compilador offline, autenticados por el SHA esperado del pack contenedor. Los hashes de filas sí se recalculan desde todos los bytes retenidos. Una prueba cambia deliberadamente SourceSHA por otro valor no cero y confirma ese límite: la estructura puede seguir válida; el outer pack debe aportar la identidad confiable. No se llama a ese cambio un CGF original verificado ni se atribuye a los digests una garantía que no ofrecen.

## Evidencia autor

Contexto RAM: HEAD48 `321bf7585a216176ec95ba9b0abb563139715dd6` más exactamente cuatro overlays: dos Inspector49 congelados (`e8fcc072...`/`5fb3d198...`) y estos dos Go. Context SHA `825ed960042d27aabc1c3d80ebadb04ad3255e2bf55a64071b944d8f43e2a52c`,212 archivos/1536000 bytes. No incluye los WIP de Root V3. Las cuatro fuentes y el helper de contexto mantuvieron sus hashes durante el pase.

Linux Docker CPU2/RAM1GiB, red none, corpus original RO: cinco tests focalizados PASS sin SKIP;22 negativos de formato/perfil, cinco solapamientos contradictorios con digest refrescado, un solapamiento parcial compatible, todos los prefijos truncados de la fixture y EOF extra, equivalencia CGF/proof para744/745 y Node220/242, lectores compartidos y copia de Writer. Vet geometry PASS. `FuzzCompiledModelMetadataProof` pasó cinco segundos/5340 ejecuciones: smoke acotado, no cobertura exhaustiva. No hubo fallos de Go en esta pasada.

| Original retail | CGF bytes | Proof bytes | Índice adicional | Headers40 retenidos | Metadata completa |
|---|---:|---:|---:|---:|---:|
|test_magma |8840 |2152 |104 |200 |1168 |
|shield_31_1 |10508 |2744 |120 |240 |1592 |
|su_light_a |53296 |3798 |144 |240 |2498 |
|Total de los tres |72644 |8694 |368 |680 |5258 |

La evidencia Inspector49 de los tres coincide por valor con la del CGF original, incluidas matrices, nombres, propiedades, IDs/slots y hashes de chunks completos Node/Mesh/Material. `illuminator01` se rechaza por sus dos Nodes; no se aplana su caja hija. Los tres `.cmp` y `original-proof-observations.json` están en `artifacts/zonego/native-navigation/compiled-model-metadata-proof`, con logs y timings por comando.

Este proof no clasifica test_magma como NoGeometry por sí solo, no fabrica `PhysicalBlob`, no resuelve materiales→surfaces ni cambia V1/V2. Mantiene `NativeEligibilityUnknown` del inspector. Las condiciones compiled/fresh/cvar, consumidores de render3002fc40/virtual+60, SourceNode transform y estados físicos runtime siguen separados. Ningún nuevo archivo permite anunciar NativeParity, World/gameplay o readiness. No hubo consultas nativas, nuevas extracciones, ejecución de DLL, modificaciones Java/runtime/Git ni cambios en los readers publicados.
