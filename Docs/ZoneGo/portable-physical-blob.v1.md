# Decoder portable del stream físico observado, v1

Implementación en `AAEmu.ZoneGo/internal/geometry/physicalblob.go`; CLI `cmd/zonephysical`. Consume un stream físico ya delimitado y verificado por SHA-256. No es un importador CGF completo, no vincula Node/Mesh/blob, no instancia piezas de mundo y no activa consultas de colisión.

La autoridad de formato es el documento congelado `native-physical-geometry-reader.v1.md` y sus exports PE-verificados en `artifacts/zonego/native-navigation/physical-geometry-reader`. No se modifica esa evidencia.

## Perfil admitido

Exige marcador externo 1, conserva los 64 bytes siguientes de metadata opaca y lee el tipo geométrico posterior. Acepta:

- Kind 0: box64, CSingleBoxTree box64 y word final32bits;204 bytes exactos. Conserva el word y ambos bloques por separado; no exige que coincidan.
- Kind 1: conteos positivos acotados, flags exactamente 0x20 o 0x40, vertex map opcional u16, selector externo 0, XYZ float32 embebidos, índices u16 y materiales byte opcionales. Aplica vertexMap[archivedIndex] al acceder a cada triángulo. Conserva 16 bytes omitidos por el nativo, cuatro pares de words y mode 0. treeKind 0 admite COBBTree con nodos raw de 72 bytes y trailer16; treeKind 1 admite exclusivamente CAABBTree con tag−1, count, nodos raw de 12 bytes, frame60 y trailer16.

Los bytes de presencia se guardan sin normalizarlos: cualquier no-cero mantiene la decisión de presencia demostrada. La ausencia de mapa conserva los índices archivados; la ausencia de materiales se indica explícitamente, sin fabricar material 0. El perfil rechaza flags distintos de esos dos valores exactos, streams externos, modo generado, otros árboles, tags CAABB distintos de−1 y tipos4/5/6 explícitamente. No admite0x60, aliases externos ni flags runtime8000 agregados al word serializado. Es un límite del decoder portable, no una afirmación de que el original carezca de esas ramas.

El cierre adicional de flags0x40/CAABB se documenta en `physical-stream-flags40.v1.md`, sin cambiar la evidencia nativa anterior. Las pruebas originales0x20 y box se conservan. El árbol se elige por su word archivado, no por inferir que flags0x40 implique CAABB.

Valida antes de usar los spans: conteos, productos/rangos, referencias de vértices/mapa y rangos positivos de triángulos de los nodos. Los nodos con count<=0 conservan sus words sin asignarles otra semántica. No exige cobertura, partición, distribución de hojas, igualdad entre cajas ni ratio nodos/triángulos. No genera normales/contactos, no elimina caras y no reemplaza flags o metadata por valores estimados.

Los límites de laboratorio son 64 MiB por stream,1.000.000 vértices,1.000.000 triángulos y500.000 nodos. No son límites atribuidos al motor. Las lecturas y multiplicaciones se comprueban antes de asignar offsets o acceder al input; EOF debe ser exacto. Float32 se expone desde sus bits originales sin aritmética ni normalización de NaN/−0; no se deduce validez geométrica a partir de que el stream sea válido.

## Memoria y lectura compartida

LoadPhysicalBlob(path, expectedSHA) utiliza asset.Read, que verifica tamaño y SHA antes de publicar un buffer privado. Sólo se retienen ese buffer y metadata/offsets de tamaño fijo: no hay arrays u32 duplicados para índices, mapas expandidos, grafo de objetos por nodo ni caches mutables.

HasVertexMap/HasMaterials y los resultados de presencia de VertexMap/Material distinguen ausencia de un valor 0. Metadata64, Box64, SingleBoxTree, VertexBits, ArchivedTriangle, Triangle, Material, Skipped16, ParameterPairs, TreeNode y TreeTrailer devuelven valores. ReadAt copia en memoria del caller. Layout devuelve offsets por valor y SpanSHA256 opera sobre rangos validados sin exponer el slice. Un PhysicalBlob puede compartirse entre lectores; los offsets de mundo no pertenecen a este objeto.

Triangle conserva el orden de las caras y aplica el mapa u16 por acceso. MappedIndicesSHA256 calcula el digest canónico little-endian u32 recorriendo esos accesos, con un bloque temporal fijo 12 bytes. Ese digest describe los índices archivados/remapeados, no todos los estados derivados del objeto nativo ni consultas físicas equivalentes. En los cuatro assets0x40 el Load nativo compacta el tail de vértices y renumera índices después de construir normales, topología y árbol. Este objeto conserva Nv y arrays archivados; no los llama arrays nativos finales. Los tríos XYZ alcanzados por los triángulos se comprobaron iguales bit por bit antes/después de esa compactación estática. Véase `native-physical-mesh-compaction.v1.md`.

AABBLayout devuelve por valor Header8/Nodes12N/Frame60/Trailer16, derivados desde el count y el trailer previamente validados. Layout.TreeNodes sigue siendo exclusivo de COBB72 y es cero en CAABB; TreeNode/TreeNodeRange rechazan el árbol equivocado. AABBEncodingTag, AABBNodeRaw, AABBNodeRange y AABBFrame60 exponen datos crudos separados. El primer word y count-byte10 se validan como rango de triángulos sólo cuando count es no cero; no se inventa semántica de hoja para los otros bytes. No se retienen más campos, nodos expandidos ni índices: el descriptor sigue midiendo200B en linux/amd64.

## CLI e integración

```text
go run ./cmd/zonephysical --blob /evidence/stream.blob --sha256 SHA256_COMPLETO
```

El comando sólo lee el stream; emite JSON con identidad, tipo, spans/digests y campos opacos. Exige ambos argumentos y EOF; no extrae chunks, busca escenas o vincula entidades. La bandera collision_queries_enabled se informa como false.

Los tests de evidencia requieren:

```text
ZONEGO_PHYSICAL_ASSETS=/nav/physical-assets/extracted
ZONEGO_PHYSICAL_VECTORS=/nav/physical-geometry-reader/observed-geometry-vectors.v1.json
```

El test verifica el SHA de cada CGF fixture y usa los offsets ya documentados sólo para preparar tres archivos temporales de stream. Esto es procedencia de fixtures, no una API de asociación entre mesh/Node/blob. Cada span de lectura del oráculo Python y todos los vértices, índices remapeados, materiales, nodos y campos opacos se cotejan integralmente; tamaños204/17409/28865 y EOF exactos.

Tests adicionales cubren todos los truncamientos de fixtures sintéticas, sufijos, tipos/flags/rutas no soportadas, presupuestos/rangos, ausencia de mapa/materiales mediante fixtures de orden nativo, SHA incorrecto, preservación de bits y campos opacos, getters sin alias, mutación del archivo después de cargar y uso concurrente compartido. FuzzPhysicalBlob comprueba que inputs aceptados admiten accesos de extremos sin panic ni pérdida de identidad; su corte 1 MiB es sólo presupuesto de fuzz. Ahora incluye semilla CAABB y verifica sus accesores propios. Los cuatro golden adicionales requieren `ZONEGO_PHYSICAL_FLAGS40_CGFS` y `ZONEGO_PHYSICAL_FLAGS40_VECTORS`; recorren íntegramente arrays, todos los spans, EOF y fingerprints geométricos sin ejecutar la DLL.

## Extensión CAABB validada

Evidencia en `artifacts/zonego/native-navigation/physical-stream-flags40/run-20261207T013835Z`. Focalizadas físicas con golden3+4 sin skips, vet Geometry/tres CLI y build físicos/binding/pack terminaron0; FuzzPhysicalBlob ejecutó138.761casos en presupuesto5s (6,078s del motor). Los tres JSON CLI previos son byte-idénticos; los cuatro CAABB comparan todos los campos y spans contra el orden nativo. Las focalizadas rechazan flags0x60 y tag0; no se repitió una pasada CLI negativa después del proof final de Root. No hubo cambios Go durante el pase ni una suite completa duplicada.

El proof final del coordinador en `artifacts/zonego/physical-aabb-proof/proof-latest.json` usó HEAD40 más los tres overlays Go de esta extensión. El pack13 conserva378.536B físicos iguales al CGF original en387.976B serializados, SHA `30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0`. Sus trece descriptores suman2600B lógicos (200B cada uno). Las vistas cargadas sin CGF conservan el perfil común; la celda conserva181registros y65decals, con84brushes catalogados y32faltantes de10modelos. El gate estricto sigue fallando y entrega el reporte completo. No es una escena funcional ni medición de RAM de Zone.

## Historial del primer perfil COBB/box

La compilación se liberó tras confirmar ambos escritores CONGELADOS. No hubo ediciones Go durante validación. Resultados efectivos:

| Comprobación | Resultado | Tiempo |
| --- | --- | --- |
| Build zonephysical (Go 1.25.10 fijado) | PASS |4.95s del comando Docker |
| TestPhysicalBlobFrozenPythonVectors,3fixtures | PASS |0.020s Go;5.02s Docker |
| FuzzPhysicalBlob, presupuesto5s | PASS,173.341 ejecuciones |6.011s Go |
| Suite compartida go test ./... | PASS, pasada única de Data |18.51s |
| Vet compartido go vet ./... | PASS, pasada única de Data |4.90s |
| CLI físico, tres streams y dos negativos | PASS |tiempos por proceso en cli-proof.v1.json |

La pasada general usó el Go 1.27.4 fijado por su runner; build/integración/fuzz físicos usaron Go 1.25.10 local fijado. Se compartió el GOCACHE normal concurrente. No son comparaciones de rendimiento entre toolchains. Los intervalos clock__curr_time antes/después y los tiempos reportados por comando se distinguen en validation.json; la observación posterior incluye latencia de orquestación.

Evidencia final en artifacts/zonego/native-navigation/portable-physical-blob: logs, validation.json, CLI JSON de cada fixture, dos rechazos y verificador reproducible verify-cli.py. Los resultados generales se referencian por hash desde portable-cgf/validation.json/tests.log/vet.log, sin repetir la suite. El binario zonephysical SHA-256 es721940add8dbc55c79d782c9f4cc7ca693cff6e520597f6b6d42a8db565bc40f. Las únicas copias de datos de esta prueba son los tres streams selectivos ya documentados,46.478 bytes; no se copió el cliente ni un índice nativo. Ninguna consulta de colisión queda activada.
