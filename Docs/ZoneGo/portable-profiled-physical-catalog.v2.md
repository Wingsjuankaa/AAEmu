# Catálogo y escena con ausencia inicial explícita, V2

V2 añade el tag `NoGeometryInInitialSimpleLoadProfile` para modelos cuyo CGF y materiales cumplen el [contrato nativo de carga primaria simple](native-statobj-physical-getters.v1.md). El tag significa ausencia bajo ese perfil archivado, no un enum nativo `NoCollision`, ausencia global de colisión ni readiness. Los modelos físicos conservan el perfil `EmbeddedPhysicalStreamsV1`.

En donor406, el resultado distingue **84 brushes con geometría archivada,22 sin geometría bajo el perfil inicial y10 pendientes**. Conserva los181 registros y65 decals. No suma22 a colliders ni construye una escena física, World, worker, BVH o transformaciones por instancia.

## Compatibilidad y opción explícita

Las APIs `BindCGFPhysics`, `LoadCGFBinding`, `CompilePhysicalCatalog`, `LoadPhysicalCatalog` y `PlanPhysicalSceneReferences` conservan su perfil V1. El binding V1 sigue rechazando cero streams, y el loader V1 rechaza el formato V2. El reader/writer binario de PhysicalCatalog V1 no se modificó.

Las nuevas APIs son `BindCGFPhysicsProfiled`/`LoadCGFProfiledBinding`, `CompileProfiledPhysicalCatalog`/`LoadProfiledPhysicalCatalog` y `PlanProfiledPhysicalSceneReferences`. Los CLI requieren `--allow-no-geometry-initial-simple` para usarlas. El inspector CGF requiere además `--primary-key` exacto; no infiere una ruta archivada desde el nombre local del archivo.

Ejemplos offline:

```text
zonecgfbinding --cgf model.cgf --sha256 SHA --primary-key game/objects/model.cgf --allow-no-geometry-initial-simple
zonephysicalpack --manifest sources19.json --out models.v2 --allow-no-geometry-initial-simple
zonephysicalpack --pack models.v2 --sha256 SHA --allow-no-geometry-initial-simple
zonephysicalscene --cell object.dat --sha256 SHA --catalog models.v2 --catalog-sha256 SHA --allow-no-geometry-initial-simple
```

El manifest de fuentes sigue siendo JSON schema1 `{schema_version,sources:[{key,path,sha256}]}`; el formato de pack y los reportes opt-in son versión2. Sin el flag, JSON y gate V1 permanecen iguales para sus entradas previas. Los modos de medición de heap del CLI V1 no se reutilizan para V2: no se atribuye una medición anterior a un alcance nuevo.

## Predicado genérico de ausencia

No hay allowlist de seis nombres ni de SHA de modelos. El mismo predicado opera sobre el CGF original al compilar y sobre la evidencia compacta al cargar:

- CGF744/745, FileTypeffff0000h, IDs únicos y rangos acotados. Un Node823, un Mesh800 de276B y un chunk de subsets. Node de220B, propiedades y childCount0, referencias Mesh/material positivas, parent<=0 y matriz local identidad en bits. Nombre NUL terminado, sin prefijo `$` ni marcadores proxy reconocidos por el binding.
- Clave primaria UTF-8 no vacía, sin NUL y sin `_lod` por comparación ASCII insensible a mayúsculas. Es una restricción portátil conservadora; la clave sigue siendo byte exacta para lookup y no se normaliza.
- Cuatro IDs físicos **exactamente0**, sin ningún chunk CCCC0018, incluso no referenciado. No se acepta una ausencia negativa o un blob vacío para satisfacer el tag.
- Un ExportFlags versión1 y flags raw0/4: no override archivado de material ni otros bits fuera de este perfil. Mesh flags0; counts visuales positivos/acotados e índices múltiplos de3.
- Subsets800 de tamaño exacto32+36*count, count coincidente con Mesh, flags0 y rangos de índices/vértices válidos. Hasta10000 subsets. Se conservan sus36B raw.
- Material-name800 de424B y árbol alcanzable con hasta64 hijos por registro, profundidad32 y10000 visitas como presupuesto total. Rechaza referencias ausentes, ciclos, nombres sin NUL y MatID fuera del array. Si no hay hijos se usa el selector del material directo; si los hay se usa el hijo elegido por MatID. **Cada selector proyectado debe serffffffffh**. No se confunde el selector raíz con el hijo, ni MatID visual con surface ID físico.
- Sólo se admiten los otros tipos de chunk observados en esos CGF: CCCC0016/0013/000E y AAFC0005. Sus payloads visuales/auxiliares quedan opacos y no se convierten en geometría. Un tipo desconocido se rechaza para este perfil.

Los límites y algunos gates son deliberadamente más estrechos que el formato nativo general. Fuera del perfil se devuelve error; no se transforma cualquier archivo sin stream en ausencia física aceptada. La interpretación sigue condicionada a carga primaria fresca, material archivado conservado y ausencia de mutaciones externas/LOD/streaming posteriores. Ningún acceso a datos verifica esas precondiciones de un World vivo.

## Evidencia compacta y frontera de confianza

El pack final no retiene CGF visual completo ni arrays de vértices/índices visuales. Por cada modelo de ausencia conserva:

1. SHA/tamaño/header20 de procedencia del CGF original.
2. El directorio original completo, con su count y todos los descriptores744/745. Así el predicado vuelve a comprobar que no se omitió de la metadata un chunk físico.
3. Los payloads raw de Node, Mesh, ExportFlags, subsets y materiales. Cada uno conserva TableRow/ID/offset/tamaño del **archivo fuente**, y un hash y span de almacenamiento separados dentro del pack.

Esto es un formato propio de evidencia; **no es un CGF reconstruido con holes** y no puede usarse como archivo visual original. El SHA de origen es procedencia verificada por el compilador offline contra el CGF completo. El loader no puede recalcular ese SHA desde bytes visuales omitidos: confía en el compilador/manifiesto y en el SHA esperado del pack, igual que V1 para su metadata de origen. Los hashes internos prueban integridad de los payloads retenidos, no autenticidad independiente de la totalidad del CGF omitido.

El predicado no valida la semántica de streams visuales ni garantiza que el loader nativo complete la carga. “Carga primaria exitosa y fresca” sigue siendo una precondición del contrato offline, no un éxito runtime observado por estas APIs. Un CGF visual inválido o un callback externo no se convierte en un collider/ausencia runtime certificados por superar la prueba de metadata.

El loader sí rechaza contradicciones entre los intervalos de bytes conocidos del mismo archivo: header@0, directorio@TableOffset y cada payload@sourceOffset. Los ordena por inicio y compara cada solapamiento con el intervalo anterior cuyo final es máximo. Acepta solapamientos compatibles y rechaza tanto dos payloads incompatibles como un payload incompatible con header/directorio. No asigna64MiB para reconstruir un espacio de direcciones fuente. Los negativos refrescan también los hashes de payload para alcanzar este gate de coherencia.

Un mismo sourceSHA no puede pertenecer simultáneamente a un registro físico V1 y a una ausencia, ni describir evidencia diferente en dos claves. Las claves del catálogo son únicas. Los bloques de evidencia están en orden canónico, sin bytes sobrantes, y todos los chunks requeridos del directorio tienen exactamente un payload retenido.

## Formatos propios, little endian

V2 conserva los bytes del pack físico V1 como un bloque sin reescribirlos. Los modelos físicos aparecen primero, conservando su orden; después los de ausencia en su orden relativo de entrada. Cada clave sigue resolviendo la identidad explícita del caller.

Header V2 de48B:

| Offset decimal | Campo |
|---:|---|
|0 |magic8 `AA10PHY2` |
|8 |u32 versión2 |
|12 |u32 total modelos |
|16 |u32 offset V1=48 |
|20 |u32 bytes del bloque V1 |
|24 |u32 modelos físicos V1 |
|28 |u32 modelos de ausencia |
|32 |u32 offset de filas de ausencia=48+bytesV1 |
|36 |u32 tamaño total exacto |
|40 |u32 perfil de ausencia=2 |
|44 |u32 reservado0 |

Cada fila de ausencia ocupa56B: keyOffset/keyBytes/evidenceOffset/evidenceBytes (cuatro u32), sourceSHA32, tagu32=2 y reservadou32=0. Después de las filas se almacenan, por fila, key y bloque de evidencia contiguos. Una colección sólo de ausencia es canónica con physicalCount=0, bytesV1=0 y filas en48; no contiene un V1 vacío ni un PhysicalBlob ficticio. V2 requiere al menos una ausencia; una colección sólo física usa V1.

Header de evidencia de80B: magic8 `AA10NGE\0`, versiónu32=1, sourceBytesu32, sourceSHA32, sourceHeader20, directoryBytesu32, payloadCountu32 y evidenceTotalBytesu32. Sigue el directorio original (count+descriptores), después payloadCount filas de44B y sus payloads contiguos. Cada fila contiene originalTableRowu32, storageOffsetu32, storageBytesu32 y payloadSHA32. La cabecera embebida del chunk sigue teniendo su **offset fuente original**, nunca el offset del pack.

Para744 los tamaños fuente se derivan con el siguiente offset ordenado/EOF fuente y se rechazan offsets duplicados, como el CGF raw existente. Para745 se conservan los tamaños explícitos. Los IDs son int32 firmados; el Node ID puede ser0/negativo. El material y Mesh referenciados por Node siguen requiriendo IDs positivos en este perfil.

Presupuestos: fuente/evidencia64MiB, pack128MiB,10000 modelos/chunks, claves1024B. Se validan counts y spans antes de asignar los índices cuando es posible. El índice de metadata original ocupa8B/chunk; no hay grafo de objetos por material ni por punto. Durante la compilación se procesa cada CGF para clasificarlo; los físicos se verifican de nuevo mediante el compilador V1 existente. Sólo las pruebas compactas sobreviven de los CGF de ausencia.

## Ownership y APIs de consumo

El catálogo V2 conserva un buffer privado. El V1 embebido y cada evidencia son subspans con capacidad recortada, compartidos inmutables. Los modelos/slots/Node/subsets se devuelven por valor; WriteTo copia mediante scratch y no presta el buffer privado a un writer. Los índices y descriptores pueden compartirse entre instancias sin cambiar datos archivados.

Para ausencia, `Physical(slot)` devuelve `(nil,false,nil)` y `Slot` conserva Slot/RegistrationType/ID0/Present=false. `NoGeometryEvidence`, `NoGeometrySubset` y `EvidencePayload` exponen la prueba raw y su procedencia por valor. No se construye un objeto físico vacío.

El plan V2 mantiene un único índice de8B por nombre de modelo y conserva los owners de placements/catálogo; no crea un índice por brush. La unión usa el CString desde+4 de la fila260B, exacto y sin casefold, normalización de slash/extensión ni default. `ModelForBrush` devuelve un boolean de **referencia resuelta**, incluido un tag de ausencia: el caller debe inspeccionar Profile/Physical y no convertir ese boolean en “hay collider”.

El reporte V2 separa `BrushWithGeometry`, `BrushNoGeometryInitial` y pendientes. `AllBrushReferencesResolved` puede ser true con ausencia; `AllBrushGeometryPresent` sigue siendo false en ese caso. El flag previo `--require-all-brush-models` conserva el gate de geometría presente. El nuevo `--require-all-brush-references-resolved` permite el tag como procedencia resuelta y exige cero pendientes. Ambos emiten/flush el reporte completo antes de devolver exit1 al fallar; ninguno certifica readiness.

## Validación y datos reales

Dossier `artifacts/zonego/native-navigation/profiled-physical-catalog`. Fuente congelada03:04:33 UTC, contexto RAM desde HEAD44 `d4b900a48321ddfe0d6c97c6432e3ca30e77544e` con exactamente15 overlays propios. Compilación, tests, vet, fuzz y CLI sólo Linux Docker. Fuentes/helper permanecieron intactos durante la ejecución. No se extrajeron modelos nuevos ni se copiaron cliente, paquete o índices.

- Pruebas nuevas de predicados genéricos, ciclos/rangos/IDs/materiales, aliasing/concurrencia, evidencia modificada con digest refrescado, truncados/EOF y ausencia-only. Regresión focalizada CGFBinding/PhysicalCatalog/PhysicalScene V1 pasó, incluidos los tres CGF retail del corpus anterior, sin SKIP. Vet y build de tres CLI pasaron.
- Dos fuzzers,5s/2workers, terminaron sin fallo:248 ejecuciones para CGFProfiled y9 para ProfiledPhysicalCatalog. Son **smokes limitados**, no evidencia de cobertura amplia; se conservan esos conteos sin extrapolar seguridad o rendimiento.
-27 invocaciones CLI con UID/GID65532:65532. Dos procesos de carga V2 y dos de escena produjeron salidas idénticas. Los consumidores frescos sólo montaron pack/celda; no necesitaron los CGF originales.
- Los bytes V1 regenerados y el bloque V1 embebido son idénticos al pack13 congelado de387976B, SHA `30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0`. Los13 streams/378536B se cotejaron contra sus spans CGF originales.
- Se cotejaron seis CGF, once subsets y48 payloads de evidencia contra los originales por SHA/MD5/bytes/metadata. V2 ocupa407996B, SHA `dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0`.
- Ambos gates estrictos conservaron el reporte181 registros antes de exit1. Los defaults V1 siguieron rechazando los seis CGF vacíos de streams y el formato V2; SHA incorrecto y combinación de loader/formato incorrecta fallaron con stdout vacío. La colección sólo de ausencia se cargó sin streams y su escena mostró0 con geometría,22 bajo perfil y94 pendientes.

| Modelo de ausencia | CGF original B | Evidencia retenida B |
|---|---:|---:|
|arena_wall_out |17588 |5220 |
|arena_flag_c |12984 |3252 |
|sword_1h_06_1 |23576 |2164 |
|arena_flag_b |11272 |3252 |
|arena_flag_a |11272 |3252 |
|shield_31_2 |10232 |2164 |
|Total |86924 |19304 |

La comparación mide bytes serializados de estos seis CGF frente a su evidencia; incluye directorios/hashes y excluye vértices/índices visuales. `IndexBytes` cuenta descriptores, índices y backing de punteros a pruebas, no heap total/RSS. No se midió RAM equivalente de una Zone ni se trasladan a V2 las mediciones de heap V1 anteriores. Los22 brushes de ausencia permanecen separados de los84 con geometría y de los10 pendientes; no se activa una consulta física de gameplay.
