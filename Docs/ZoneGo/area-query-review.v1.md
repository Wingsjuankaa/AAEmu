# Revisión independiente de pertenencia a un modifier archivado

Fecha: 2026-12-06. Target `rama_10`, HEAD
`ee8faaf49233832d71a951f06cfc997128d984ee`.

**Sin bloqueos encontrados en la revisión estática de la versión congelada.**
`ContainsArchivedModifierIEEE` conserva ownership, offsets y secuencia f32 del
contrato dentro de su perfil explícito de coordenadas archivadas. Esto permite
continuar su integración de laboratorio; no demuestra paridad de la Zone retail,
de una instancia trasladada o de consultas físicas/waypoints.

## Versión revisada y evidencia

El autor confirmó freeze antes de esta revisión. SHA-256:

| Archivo | SHA-256 |
| --- | --- |
| `internal/geometry/areasquery.go` | `9542a1a6776606dd96e53f8be84d8e38a1dd56ddde03815bd11d00a9673d783d` |
| `internal/geometry/areasquery_test.go` | `d6c221a239ea92b293808493fa383d727eadfecc4c4bcf91592f41167aabc079` |
| `internal/geometry/testdata/area_query_vectors.json` | `a6c8660ec6956acc9b53ee74a853c8d0fa4af1e7402ea143622efad9cfd3c6a9` |

Rutas relativas a `AAEmu.ZoneGo`. Contrato de autoridad:
`Docs/ZoneGo/native-area-query-contract.v1.md`, sobre el binario original
`cryaisystem_dedicate.dll` x86-64, SHA
`a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921`.
La revisión consume sus exports/manifests existentes; no abrió Ghidra ni ejecutó
la DLL. No se modificaron fuentes ni se repitió una suite general.

## Ownership y acceso al archivo

El método consulta exclusivamente el `AreaBlock` que ya posee un buffer privado
verificado y sus índices inmutables. Obtiene un índice válido mediante
`recordIndex(AreaNavigationModifiers,row)` antes de calcular offsets. Nil,
valor cero de AreaBlock e índices inválidos retornan error sin acceder a bytes
fuera del bloque. Los máximos de puntos proceden del decoder acotado existente.

No usa `Record` para copiar nombres, no crea slices de puntos, no modifica
`data`, no cachea estado y no tiene almacenamiento mutable entre consultas.
Bounds, puntos temporales y paridad son valores locales. Las búsquedas
concurrentes pueden compartir el bloque; una consulta no devuelve buffers o
una paridad parcial cuando encuentra un error. La revisión de call sites sólo
encontró la definición y sus helpers: ningún worker la invoca en esta versión.

## Offsets, bbox y orden aritmético

El inicio de cabecera se calcula como
`record.start + 4 + nameByteCount`. Se leen Height en +17, MaxZ en +25 y MinZ
en +29; corresponden al layout nativo de dos lecturas de 8 bytes, Altered u8
y los escalares posteriores. El gate usa los bits exactos `0x3727c5ac` y activa
Z sólo con Height estrictamente mayor. Para finitos, los extremos Z son
inclusivos. No reconstruye Height desde MinZ/MaxZ.

La construcción de bbox está separada de `RecordBounds`: comienza en
±9.999.999 y copia el componente nuevo con `<=` para mínimos y `>=` para máximos.
Así conserva el último signo de cero en igualdad y las semillas cuando todos
los puntos superan sus extremos. La lista vacía mantiene bbox invertido. El
filtro XY es mínimo incluido/máximo excluido por componente.

Cada arista visita el punto archivado actual A y su siguiente B, con cierre
último→primero, sin ordenar, deduplicar o invertir. La condición Y incluye el
extremo inferior y excluye el superior; las horizontales no dividen. Conserva
la secuencia de seis operaciones con conversión f32 explícita:
`A.y-B.y`, `A.x-B.x`, `query.y-B.y`, producto, división y suma de B.x.
Sólo `crossX > query.X` alterna paridad. No introduce float64, FMA, epsilon XY,
winding ni una regla genérica de punto sobre borde.

## Perfil IEEE y fronteras de equivalencia

El perfil declara f32, redondeo nearest/ties-to-even y preservación de
subnormales. MXCSR, FTZ/DAZ y excepciones del proceso retail continúan sin
observarse. Los tests de subnormales comprueban el perfil portable declarado;
no resuelven ese estado nativo pendiente.

El método requiere query XYZ finito, incluso Z cuando Height desactivaría su
uso en el kernel nativo. También rechaza intermedios no finitos, posibles con
inputs finitos extremos. Son restricciones adicionales explícitas del
laboratorio: no son ramas nativas reconstruidas ni un resultado booleano
equivalente para overflow/NaN. Los vectores pequeños exactamente representables
no constituyen un oracle de toda división f32 o estado de excepciones.

La primitiva trabaja con **vértices y query en el mismo espacio archivado**.
El loader nativo suma el offset XY en f32 a cada vértice antes de construir
bbox y consultar. Restar el offset sólo al query no prueba equivalencia:
las sumas/restas redondeadas pueden diferir, y aun sumar cero puede cambiar
el signo de un cero. Esta API no autoriza ese atajo ni demuestra equivalencia
con una instancia trasladada. Un adaptador futuro debe reproducir las
operaciones originales de coordenadas o declarar otra política y validarla.

La consulta es de un modifier individual. No reconstruye el filtro MissionType
o el orden del contenedor runtime entre áreas superpuestas, ni asigna IDs.
No usa ArchiveBuildingID o Node.Index para resolver un edificio. No activa
GetEnclosing, colisión, passability, NPC, worker o rutas de waypoints.

## Vectores y negativos revisados

Se cotejaron independientemente en Docker los campos que consume el fixture
contra `area-query-contract/vectors.json`, SHA
`b9b0c7bd57363fd68d4b15d62a86fa2728f01c3c03cc570b5e77babdcfc7f005`.
Coinciden los 30 casos XY, 11 de Height/Z y seis de bbox, comparando escalares
y coordenadas como bits f32, incluidos ceros de signo distinto. La fuente
actual contiene además cinco casos de copia que no forman parte de esos 47.

Tres casos XY con bbox artificial se prueban sólo sobre el helper privado;
la API pública siempre deriva su bbox del modifier. La separación está
explicada en el test y no se presentó como tres escenarios públicos reales.
Los vectores son derivados de instrucciones, no capturas de ejecución nativa.

Los negativos cubren row fuera de rango, nil/bloque sin inicializar, NaN/inf
en los tres ejes, overflow de resta y producto, errores sin booleano parcial,
subnormales bajo el perfil declarado, mutación del buffer, repetición y acceso
concurrente. Se inspeccionaron las guardas adicionales de división y suma;
no se afirma que todos los patrones posibles de overflow o redondeo tengan
una captura nativa o un vector independiente.

El autor ejecutó geometry, vet, `FuzzArchivedModifierIEEE` (5s, dos workers,
209.383 ejecuciones) y benchmark sintético de cinco puntos. Los logs revisados
en `native-navigation/archived-area-query` muestran PASS; el benchmark reporta
0B/op y0allocs/op en tres repeticiones de100.000 consultas. No se duplicaron
esas ejecuciones. Esa cifra sintética no mide consultas de todo el world o
memoria de una Zone funcional.

## Artefactos de la revisión

`E:/AAEmu/rama_10/artifacts/zonego/native-navigation/area-query-review` contiene
`fixture-comparison.json`, log y `validation-latest.json` con hashes de la versión
revisada, contrato, vectores y logs del autor. La revisión identifica cero
blockers dentro del scope anterior; la paridad espacial nativa permanece falsa.

Inicio:23:12:54 UTC. Fin y comprobación final de freeze en el manifest.
