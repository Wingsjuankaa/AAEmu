# Catálogo de modelos físicos v1: perfil offline de laboratorio

Este pack interno Go permite consumir los datos físicos ya admitidos por `CGFBinding` sin retener el CGF visual. No construye StatObj, collider, pose de mundo ni superficies físicas; tampoco activa consultas de colisión. Es un formato nuevo de almacenamiento portable, no un formato original de CryEngine.

La autoridad y el alcance siguen en [portable-cgf-binding.v1.md](portable-cgf-binding.v1.md), [portable-physical-blob.v1.md](portable-physical-blob.v1.md) y sus evidencias nativas. El compilador llama al lector existente `LoadCGFBinding`: exactamente un Node823 ordinario, Mesh800, material800 directo, matriz identidad con ceros positivos exactos, sin jerarquía padre seleccionada y con al menos un stream físico referenciado y admitido. El catálogo no amplía ese perfil. Los slots ausentes conservan sus IDs archivados no positivos; no se fabrica modelo, material, geometría ni superficie para representar ausencia.

## Contrato de consumo y propiedad

`ArchivedPhysicalModel` contiene `Node() CGFNodeBinding`, `Slot(int) (CGFPhysicsSlot,error)` y `Physical(int) (*PhysicalBlob,bool,error)`. Lo cumplen tanto `*CGFBinding` como la vista por valor `PhysicalCatalogModel`. Node y Slot devuelven valores independientes. Siguen disponibles todos los accesores de `PhysicalBlob`: metadata cruda, caja/árbol, vértices e índices, bytes de material, layout, hashes y `ReadAt` hacia un buffer del consumidor. Los bytes completos del stream seleccionado se conservan; no se reconstruyen desde triángulos decodificados.

`Slot.Stream` siempre es el **span original relativo al archivo CGF**. `StorageSpan` devuelve por separado el span relativo al pack. Se conservan las filas de directorio, tipos, versiones crudas, IDs, offsets y tamaños originales de los chunks, Header40 físico, NodeName64, referencias directas y los 12 words de la matriz local. `Source()` entrega la clave del consumidor, SHA y tamaño del CGF completo original y sus 20 bytes de encabezado. Las cadenas/hashes del reporte pueden asignar memoria; Node/Slot/Physical/ReadAt no asignan por consulta ni mantienen cachés mutables.

El cargador usa `asset.Read` con SHA obligatorio del pack completo y valida un buffer privado. No necesita manifiesto fuente ni CGF. Las vistas de modelos comparten ese buffer; el único índice retenido adicional es un `[]PhysicalBlob` contiguo, con un descriptor por stream único. La capacidad de cada subspan se limita a su longitud exacta. Ninguna API expone slices mutables del buffer privado. Incluso `WriteTo` copia mediante un buffer temporal ante writers que retengan o modifiquen los bytes recibidos. Los lectores concurrentes no comparten estado mutable.

Una vista o blob sobreviviente puede retener **toda la asignación del pack**. Es un coste explícito de la cohorte, no una promesa de ahorro universal para cualquier modelo aislado. `InputBytes` cuenta bytes serializados; `IndexBytes` cuenta `len(blobs)*unsafe.Sizeof(PhysicalBlob{})` según la arquitectura actual. Ninguno representa heap total ni RSS. La capacidad del buffer creciente del compilador y sus temporales tampoco están descritos por esos contadores.

El compilador procesa cada fuente con `LoadCGFBinding` dentro de un helper, copia sólo clave/metadata independiente y streams nuevos, y después deja de retener ese binding. Los mapas conservan claves del consumidor y SHA→índice de stream; no guardan `*CGF`, `*CGFBinding`, `*PhysicalBlob` ni subspans de fuentes anteriores. La deduplicación compara SHA-256 **y bytes** antes de reutilizar almacenamiento. El orden de fuentes y la primera aparición por slot determinan el orden canónico. El pico de compilación incluye salida creciente, índices temporales y CGF actual; no es la comparación de memoria retenida siguiente ni garantiza un GC entre fuentes.

## Contrato binario

Todos los words son little-endian y no hay padding implícito. Los offsets son absolutos salvo los identificados como campos del CGF original. La versión 1 rechaza bytes adicionales, versiones desconocidas y reserved distinto de cero. Las claves son cadenas UTF-8 únicas y no vacías, de hasta 1024 bytes; no se normalizan rutas ni mayúsculas. La clave identifica procedencia; sólo el campo path separado del manifiesto sirve para abrir el CGF al compilar.

| Estructura | Bytes | Contenido |
|---|---:|---|
| Encabezado | 32 | Magic `AA10PHY\0` en 0; versión 1 en 8; cantidad de modelos en 12; streams únicos en 16; offset del directorio de streams en 20; tamaño total exacto en 24; reserved cero en 28 |
| Filas de modelos | 628 cada una | Filas fijas inmediatamente después del encabezado |
| Bytes variables ordenados | variable | Clave de cada modelo y después streams introducidos por sus cuatro slots, en orden de slot |
| Directorio de streams | 40 cada uno | SHA32, offset absoluto del pack u32 y tamaño exacto u32; termina exactamente en EOF |

La fila de modelo de 628 bytes contiene:

| Offset de fila | Bytes | Contenido |
|---:|---:|---|
| 0 | 8 | Offset y longitud de clave, dos u32 |
| 8 | 32 | SHA-256 del CGF completo original |
| 40 | 4 | Cantidad de bytes del CGF original |
| 44 | 20 | Bytes del encabezado CGF original |
| 64 | 196 | Binding Node: tres CGFChunk de 24 bytes, Name64, tres referencias con signo y matriz12 u32 |
| 260 | 368 | Cuatro filas de slot de 92 bytes |

CGFChunk serializa seis u32: fila de tabla, tipo, versión cruda, bits del ID firmado, offset original y tamaño. El ID propio del chunk Node conserva todo int32, incluidos cero y negativos admitidos por `CGFBinding`; las referencias Mesh/material/physics seleccionadas deben ser positivas. Las tres referencias Node son Mesh, padre y material directo.

Cada slot contiene slot u32, registration u32, bits del ID de chunk archivado, presencia u32 (0/1), SourceChunk24, span Stream original8, Header40 crudo e índice de stream único u32. La ausencia conserva su ID no positivo, SourceChunk/span/header cero e índice `0xffffffff`. La presencia exige ID positivo igual al de su chunk, registration `0x1000+slot`, Header40/dataSize coherentes y rangos dentro de la fuente. Slots que seleccionan el mismo chunk deben conservar procedencia e índice de stream idénticos.

Entre todos los chunks seleccionados de un modelo, repetir ID firmado, fila de directorio u offset original del encabezado embebido exige un descriptor idéntico. Cada fila seleccionada debe caber en el envelope original de encabezado/versión/tamaño. El gate FileType permanece en `0xffff0000`, como el binding sin cambios. La aceptación separada de `0xffff0001` por el lector CGF crudo no se hereda en este perfil.

Los presupuestos son 128 MiB por pack, 10.000 modelos, como máximo cuatro streams únicos por modelo y 1024 bytes por clave. CGF y stream mantienen sus límites existentes de 64 MiB. Los conteos y rangos se comprueban con aritmética ampliada antes de indexar o reservar. Cada clave comienza en el cursor siguiente. Un índice de stream nuevo debe ser el siguiente índice y apuntar al cursor; los ya vistos no avanzan el cursor. Se rechazan SHA duplicados en el directorio, bytes/streams sin uso, solapamientos, colas y truncamientos.

Modelos que declaran el mismo SHA del CGF original deben tener idénticos los bytes 8..627 de fila: envelope fuente, Node, procedencia de slots e índices de stream. Sólo pueden diferir offset/longitud de clave. Los mapas temporales de validación se descartan; no quedan como índices por modelo. Se verifican hashes de streams y todos los gates de perfil/EOF de `PhysicalBlob` antes de entregar el catálogo.

El SHA fuente es procedencia; no permite reconstruir ni recalcular el hash de los bytes visuales omitidos. El loader verifica SHA del pack y coherencia interna de metadata/streams. Afirmar que esa metadata proviene de cierto CGF también depende del compilador verificado y del manifiesto conservado. No se afirma autenticidad mediante firma criptográfica de un autor arbitrario.

## CLI y reproducción

`cmd/zonephysicalpack` ofrece:

```text
zonephysicalpack --manifest inputs.json --out new.pack
zonephysicalpack --pack new.pack --sha256 PACK_SHA
zonephysicalpack --manifest inputs.json --measure-cgf --repeat 1
zonephysicalpack --pack new.pack --sha256 PACK_SHA --measure --repeat 1
```

Manifiesto v1: `{ "schema_version":1, "sources":[{"key":"archive/path.cgf","path":"/assets/input.cgf","sha256":"SHA completo fuente"}] }`. Se rechazan campos desconocidos, valores JSON posteriores y manifiestos mayores de 4 MiB. El destino debe estar ausente (`O_EXCL`); la validación completa termina antes de abrirlo. Errores de escritura/cierre eliminan el archivo parcial. Es una operación offline, no un protocolo de despliegue atómico. Los errores usan stderr y exit 1, sin JSON de éxito.

La medición admite 1..16 **cohortes**, nunca Zones, y hasta 256 MiB de entradas crudas retenidas. El presupuesto se comprueba por stat previo y por tamaños reales verificados antes de añadir cada objeto al holder; la carga temporal puede incluir además el candidato actual.

La evidencia focalizada Linux Docker está en `artifacts/zonego/physical-catalog/run-20261207T004833Z/validation.json`. La integración de módulo completo corresponde al coordinador; aquí no se repitió. Los snapshots Go/mod/sum antes y después de compilar coinciden.

Imagen Go fijada: `golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280`, linux/amd64, `CGO_ENABLED=0`, `GOTOOLCHAIN=local`. Se usó red desactivada, raíz/fuentes read-only, capabilities eliminadas, CPU2, RAM1GiB y caché Go existente. Tests finales, vet Geometry/CLI, build CLI y seis procesos de medición terminaron con exit 0. El fuzzer final `FuzzPhysicalCatalog`, solicitado por 5s, ejecutó 12.217 casos y cerró el motor en 6,031s.

El benchmark inicial del consumidor (Node+Slot+Physical+ReadAt204B) observó 61,70 ns/op, 0 B/op y 0 allocs/op. Es anterior a las correcciones de validación y se conserva como medición histórica, no como timing del binario final. Los accesores comunes no cambiaron y la aserción final de cero asignaciones pasó. No es rendimiento de consultas geométricas ni de física.

Los tests sintéticos cubren deduplicación entre dos modelos y slots repetidos, streams distintos, igualdad del perfil común y de todos los bytes físicos, ausencia negativa, codificación determinista, lifetime independiente del archivo fuente, capacidad limitada de vistas, valores independientes, writer externo que modifica bytes, escrituras cortas, concurrencia y cero asignaciones en consumo. Se prueban Node IDs 0, -1 e INT_MIN después de confirmar que el binding original los acepta. El caso FileType demuestra aceptación por el lector crudo y rechazo por binding/compilador.

La suite final contiene 35 mutaciones de corrupción, prefijos/cola, entradas inválidas, límites y SHA incorrecto. Seis mutaciones adicionales cierran identidades contradictorias/rangos de chunks y tres cierran metadata incompatible bajo SHA fuente repetido. Un test separado con dos streams rechaza índices físicos distintos atribuidos falsamente al mismo SHA fuente. Cuatro negativos CLI rechazan SHA pack incorrecto, versión desconocida con SHA recalculado correcto, SHA fuente incorrecto sin salida y destino existente sin sobrescritura. Los perfiles nativos no implementados siguen rechazados por los lectores existentes.

Los logs iniciales y `revision-1` se conservan como historia. `revision-2` contiene la validación corregida final, binario, seis mediciones nuevas y hashes actuales. No se reutilizan las cifras del binario anterior como prueba del nuevo.

## Resultado observado para tres modelos

Las entradas son las tres retail ya extraídas en `native-navigation/physical-assets/extraction-manifest.json`. No se extrajo ni copió nuevamente el cliente. SHA de fuentes, Node/chunks/referencias/Name64/matriz y cuatro slots coinciden con los reportes CGFBinding previamente aceptados. `verify_catalog.py` coteja seis proyecciones nuevas del contrato común (tres por modo) y cada stream completo contra su slice CGF original, independientemente de la proyección Go.

| CGF retail | Fuente completa | Stream físico |
|---|---:|---:|
| `game/objects/env/01_nuia/001_ncom/proxy_box.cgf` | 1.992 B | 204 B |
| `game/objects/env/08_dungeon/arena_1on1/arena_proxy.cgf` | 19.292 B | 17.409 B |
| `game/objects/env/08_dungeon/arena_1on1/arena_wall_a.cgf` | 92.824 B | 28.865 B |
| Total | 114.108 B | 46.478 B |

El pack ocupa 48.670 B, SHA `f99971d38918535f0b1b67ee0549673bbfed89a5f6b63c4ff45bfe72522f85e5`: encabezado32, tres filas628, claves156, tres entradas de directorio40 y 46.478 B físicos. Los tres streams retail son distintos: esta muestra no obtiene beneficio de deduplicar streams. Los tres descriptores `PhysicalBlob` representan 600 B lógicos de índice en linux/amd64.

Se midieron tres procesos nuevos por modo, N=1 cohorte, con el binario final `revision-2`. El manifiesto y stat ocurrieron antes del GC baseline y se excluyen. GC y `runtime.ReadMemStats` se ejecutaron inmediatamente antes y después de cargar; los holders permanecieron vivos hasta la muestra posterior mediante `runtime.KeepAlive`. Proyección, cadenas/hashes de reporte y serialización JSON ocurrieron después. No hubo fase de warmup separada. Los procesos pack-load **no montaron los CGF fuente**.

| Consumidor físico retenido | Delta HeapAlloc firmado, proceso 1 | Proceso 2 | Proceso 3 |
|---|---:|---:|---:|
| Tres bindings CGF completos | 118.616 B | 118.616 B | 118.616 B |
| Catálogo físico, mismos tres modelos | 49.896 B | 49.896 B | 49.896 B |

La diferencia observada es 68.720 B para esta cohorte archivada y este allocator/runtime, incluidos holders e índices retenidos de cada modo. Los deltas firmados no se recortan a cero. Se excluyen pico del compilador, manifiesto/stat, reportes, RSS, caché del SO, topología/normales nativas derivadas, construcción de collider/mundo y lifetime de entidades reales. **No mide ni promete ahorro de RAM de una Zone funcional.** No se modificó World, worker, lector existente ni activación física.