# Streams físicos simples raw — perfil portátil v1

El nuevo lector separado admite los streams raw AA10 de kind4/CSphereGeom y kind5/CCylinderGeom. Conserva bytes archivados, metadata y árbol; no ejecuta finalizadores del descriptor runtime, transforma formas ni implementa consultas. El lector previo LoadPhysicalBlob/parsePhysicalBlobOwned conserva exclusivamente sus perfiles0/1 y continúa rechazando4/5.

## API y ownership

`LoadPhysicalSimpleBlob(path, expectedSHA string) (*PhysicalBlob, error)` usa asset.Read privado con SHA completo obligatorio y límite portable64MiB. El parser privado `parsePhysicalSimpleBlobOwned([]byte)` toma ownership de la región inmutable y recorta su capacity al largo. No copia el payload ni agrega campos a PhysicalBlob/PhysicalBlobLayout. Un caller privado puede compartir un buffer padre inmutable; la vista conserva ese almacenamiento completo y no debe sobrevivir ningún alias mutable.

Los nuevos constants son `PhysicalSphere PhysicalKind=4` y `PhysicalCylinder PhysicalKind=5`. Getters por valor:

- `ShapeSpan() (PhysicalSpan,error)` deriva72/16 o72/36 según kind.
- `Sphere16Raw() ([16]byte,error)` y `Cylinder36Raw() ([36]byte,error)` copian bytes y rechazan el otro kind.
- `SimpleSingleBoxTree() ([64]byte,int32,error)` copia la caja raw del árbol y su word signed opaco.

Los cuatro getters rechazan nil, zero-value, kind incorrecto o región inválida. No devuelven slices. Los getters heredados Metadata64, Layout, InputBytes, InputSHA256, SpanSHA256 y ReadAt sirven para datos ya validados; ReadAt copia al buffer del caller. Box64/SingleBoxTree siguen siendo sólo kind0, MeshHeader/Vertex/Triangle/Material sólo sus perfiles previos. No se fabrica una caja, mesh ni PhysicalBlob vacío para representar una ausencia.

## Layout y reglas

La fuente nativa exacta y el cierre PE/RTTI están en `artifacts/zonego/native-navigation/physical-kind4-5-frontier/README_es.md`, manifest55833ebf7475915db666d507ff305e0257c03c04cb63e6e1551214d109c5fdc8. Physics SHAb558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20, ImageBase35000000. Fábrica3514b070→constructores35038c20/35038960→vtables351ee968/351ee588→stub+d0=35037710→Load+d8=351afc60/35144d40. Ambos árboles embebidos usan CSingleBoxTree351ae380.

| Región desde inicio del blob, decimal | Kind4 | Kind5 |
| --- | --- | --- |
| Marker u32LE=1 |0/4|0/4|
| Metadata raw64 |4/64|4/64|
| KindWord i32LE |68/4|68/4|
| Forma raw |72/16|72/36|
| SingleTreeBox raw64 |88/64|108/64|
| SingleTreeWord i32LE opaco |152/4|172/4|
| EOF exigido por perfil portable |156|176|

Layout conserva sólo Metadata, KindWord, SingleTreeBox y SingleTreeWord. Box, ParameterPairs y todos los spans de mesh permanecen cero. ShapeSpan se calcula por kind, sin almacenar otro índice por blob.

Se exigen marker1, kind4/5 y largo156/176 exacto antes de publicar el objeto. El Load nativo copia16B o32B+4B y luego64B+4B, sin comprobar EOF por sí mismo: la exactitud EOF es una restricción portable del perfil observado. No se añade un perfil prefix que ignore remainder.

**Todos los bits se preservan**, incluyendo NaN/Inf,−0, metadata64, orientedRaw, word final de cilindro y field50 del árbol. No se impone finitud, radio positivo, oriented0/1, último word18 ni field50=1. El corpus forense anterior tenía negativos de un perfil adicional finito; esos negativos NO se presentan como rechazos de este lector raw. El parser tampoco deriva geometry+10 ni interpreta metadata como punteros.

## Validación del autor

Fuente RAM HEAD51 `45fd9b663fb42ef8206fab1a173546925ace3d18` +exactamente2Go propios, sin WIP Root.235 archivos/1.812.480B. Compilación Go1.27.4 Alpine pinneada en Docker Linux, CPU2/RAM1GiB, sin red, cache existente y fixtures RO.

Cuatro focales sin SKIP: dos blobs retail156/176 por SHA y cuatro vectores positivos independientes, spans/bits, aceptación NaN/Inf y words signed opacos, las332 truncaciones, EOF/marker/kind, rechazo V1, nil/zero/wrong-kind, ownership sin copia/capacity recortada, SHA de archivo, detached arrays/ReadAt, lectura compartida concurrente y getters0alloc/op en casos comprobados. VetGeometry PASS. FuzzPhysicalSimpleBlob5s:124.731 ejecuciones/5,043s PASS. No se repitió suite amplia.

El primer intento falló al compilar porque un test llamó WriteTo, inexistente en PhysicalBlob. Se corrigió sólo ese test a ReadAt; history/attempt-1 conserva el error/contexto/log. La implementación del lector quedó igual. Los dos Go finales permanecieron inmutables durante el pase exitoso y el helper de contexto no cambió. Resultados, tiempos UTC y hashes están en `native-navigation/portable-physical-simple-streams/validation.json`.

## Frontera

Este resultado es **raw archived shape**, no NativeEligibility ni collider readiness. El wrapper nativo kind4 llama además virtual+38 a351aeac0, cuyo finalizador completo no está cerrado por esta unidad; el descriptor runtime difiere del metadata raw. Cylinder tampoco se certifica como entidad registrada por parsear el stream.

Materialización con poses, kernels ray/contact, Node/props/material/surfaces, fresh-load/cvars/renderer y MXCSR nativo siguen fuera de esta API. Root integra aparte el tipo de datos de catálogo/slot y el estado RawPrimitiveRuntimeUnknown. Los scanners deben reportar el slot simple como no soportado para consulta; nunca convertirlo en ausencia ni Complete mediante este lector. No se modifica V1, World ni runtime.
