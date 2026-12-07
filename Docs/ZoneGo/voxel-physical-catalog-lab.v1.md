# Catálogo voxel compartido: perfil portátil de laboratorio

El catálogo separa los streams físicos de sus CGF visuales y de las celdas
fuente. Un worker puede cargarlo una vez y entregar vistas a varias Zones
lógicas. Otros procesos o contenedores siguen necesitando su propia carga;
este formato no comparte por sí solo heaps entre contenedores.

`CompileVoxelPhysicalCatalogLab` recibe modelos ya validados por el importador
voxel y preserva su orden, incluidas fuentes repetidas. Deduplica cada stream
por SHA256 y confirma igualdad de bytes. El resultado no retiene los punteros
de modelos, las celdas ni los CGF. Los mapas, listas y modelos de entrada son
estado temporal del compilador offline, no una carga sin asignaciones.

## Formato AA10VPH, versión1

Todos los enteros son little endian. Los límites son del laboratorio:
10000 modelos, hasta un stream por modelo y128MiB por archivo.

| Sección | Contenido |
|---|---|
| Cabecera32B | Magic `AA10VPH\0`, versión1, cantidades, offsets exactos |
| Filas488B/modelo | Provenance completa por valor, índice de stream |
| Directorio40B/stream | SHA256, offset y longitud |
| Payload | Streams físicos únicos contiguos, sin padding ni bytes finales |

El directorio sigue el orden de primera referencia. Las fuentes repetidas no
se eliminan: dos CGF de distinta procedencia pueden apuntar al mismo stream.
No se convierten estos índices en IDs de partes nativas o entidades de World.
Un catálogo vacío tiene32B y cero streams/modelos.

Cada fila conserva SHA/tamaño/header/cantidad de chunks del CGF, fila Node en
orden signed-ID, metadatos/SHA de Node/Mesh/Physics, nombre raw64, matriz raw16,
referencias/slots, conteos visuales, header físico40, span/SHA del stream y
longitud del suffix opaco. `NativeEligibility` sólo admite Unknown. La nueva
cantidad de chunks se obtiene del CGF validado durante la importación; permite
comprobar el rango completo de la tabla y los índices archivados al recargar.

El lector verifica SHA del pack mediante `LoadVoxelPhysicalCatalogLab` y SHA
de cada stream; exige el perfil físico100040 exacto anterior. Comprueba
rangos, EOF, referencias, identidades seleccionadas, ausencia de solapamientos,
orden de primera referencia y provenance consistente para un mismo CGF.
Rechaza directorios duplicados, streams sin referencias y truncación de los
bits de eligibility. Los errores devuelven nil, sin publicar un catálogo parcial.

La provenance conserva evidencia del compilador y comprueba su consistencia.
No reconstruye ni revalida criptográficamente un CGF que ya no está presente,
ni el suffix descartado. La autenticidad se ancla al SHA esperado del pack y
a la prueba original del compilador. No se presenta metadata aislada como
evidencia de que se cargó la fuente completa en el consumidor.

## Propiedad y consultas

El consumidor conserva un buffer privado del pack y un descriptor fijo por
stream único. `Model(row)` es una vista inmutable. Sus métodos `Provenance`,
`Physical` y `StorageSpan` no copian streams, no asignan arrays por triángulo
y no crean índices por instancia. Dos vistas del mismo stream devuelven el
mismo descriptor dentro de un catálogo. Los arrays de provenance se copian
por valor; `WriteTo` utiliza scratch32KiB para impedir que un writer conserve
o modifique un alias del pack.

`InputBytes` cuenta bytes del archivo e `IndexBytes` sólo los descriptores
PhysicalBlob. Ninguno es una medida de RSS, heap completo, GC o coste de una
Zone funcional. La cabecera densa, los materiales y las poses no se expanden
en este catálogo. Los frames son inputs explícitos de los kernels ya probados.
Su integración en placements de World permanece independiente.

## Verificación

Las pruebas de autor cubren compilación/carga determinista, deduplicación,
provenance, propietario independiente, vistas compartidas, cuatro lectores,
getters0alloc, gates/rangos, todas las truncaciones del fixture y errores de
writer. El fuzz estructurado muta cabecera, filas, directorio y geometría; en
esa última rama repara los SHA para alcanzar el decoder físico más allá del
rechazo por checksum. Esa reparación existe sólo en el harness privado.

La prueba original y la integración se mantienen separadas. El consumidor
original debe usar sólo pack y oráculos de metadata/rayos, sin montar Pak,
celdas o CGF. No se repite una campaña de fuzz completa para integrar fuentes
ya congeladas. Los resultados aceptados se registran en `PROGRESS.md`.

No se admiten con este catálogo los materiales nativos, la relación entre
coordenadas de archivo y runtime, el collider de World, la AI o ZoneLoaded.
Continúa pendiente la medición RAM/CPU con capacidades equivalentes al nativo.
