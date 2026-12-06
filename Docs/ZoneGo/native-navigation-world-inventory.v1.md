# Inventario mundial de metadata de navegación

Fecha: 2026-12-06. Diagnóstico de sólo lectura sobre índices efectivos existentes.
Target `rama_10`, HEAD `ee8faaf49233832d71a951f06cfc997128d984ee`;
padre `AAEmu/AAEmu:client_version/zone-10.0.2_r575`,
`78533663d9ca93dc4aa610c088359312f91f4293`.

Los índices registran **49.169 candidatos de navegación**, 1.739.780.309 bytes
archivados, repartidos en 60 de los 70 worlds que aparecen bajo `game/worlds`.
Son tamaños y presencia de entradas, no cobertura transitable, memoria cargada
ni evidencia de que Go pueda interpretar todos esos payloads. No se leyó
game_pak, no se extrajo ningún payload y no se copiaron índices.

## Fuentes, alcance y método

Se reutilizaron exclusivamente los índices del dossier
`forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029`:

| Índice | Bytes | Filas | SHA-256 |
| --- | ---: | ---: | --- |
| `effective-native-index.tsv` | 90.106.621 | 523.291 | `4fd4c8daba2e03010db1e41838fd93a967397077c6aa0990615e3707018167ab` |
| `effective-client-index.tsv` | 90.107.039 | 523.294 | `fec07f1abd6d13498ccf1b6a909608ea3f3f87f198415f1e08255e95937e9b31` |

Los hashes coinciden con la procedencia ya usada por `area-assets/inventory.json`.
El dossier describe exportación de índices efectivos de los paquetes, no una
enumeración nueva del paquete durante esta tarea. Se comprobó que ambos archivos
de índice conservaron tamaño/mtime/identidad durante la lectura. No se revalidó
globalmente su actualidad frente al paquete operativo, ni se recalculó su hash
de aproximadamente 69GB. El análisis consume la instantánea con esos SHA exactos.

Filtro explícito: todas las entradas bajo `game/worlds/<world>/paths/<folder>/`,
más todos los `.bai` bajo `game/worlds`. Los `.bai` se separan por `zone/<folder>`
y otras ubicaciones. Se normalizan separadores y case sólo para agrupar metadata.
En esta instantánea no hay archivos paths que no sean `.bai`, ni `.bai` de
worlds fuera de paths/zone. Los ocho basenames encontrados terminan en `0.bai`.
Los nombres clasifican familias de candidatos; no se interpretó su formato.

Las 49.169 entradas seleccionadas coinciden entre cliente y nativo en nombre,
tamaño, offset y MD5; no hay entradas seleccionadas exclusivas ni metadata
distinta. Esto no es una comparación de bytes extraídos o SHA de payloads.
El TSV **no contiene versiones de los formatos**: su distribución es UNKNOWN.
No se propagaron versiones 55/2/21/22 desde las pocas muestras ya analizadas.

## Familias y ubicaciones

| Archivo | Archivos paths | Bytes paths | Archivos zone | Bytes zone | Total archivos | Total bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `netmission0.bai` | 13.683 | 1.161.816.664 | 71 | 228.933.048 | 13.754 | 1.390.749.712 |
| `vertsmission0.bai` | 13.683 | 76.726.680 | 71 | 10.712.856 | 13.754 | 87.439.536 |
| `areasmission0.bai` | 13.683 | 244.526.989 | 71 | 7.598.912 | 13.754 | 252.125.901 |
| `hidemission0.bai` | 7.600 | 6.325.568 | 25 | 1.959.020 | 7.625 | 8.284.588 |
| `fnavmission0.bai` | 0 | 0 | 71 | 11.644 | 71 | 11.644 |
| `roadnavmission0.bai` | 0 | 0 | 70 | 560 | 70 | 560 |
| `v3dmission0.bai` | 0 | 0 | 71 | 1.167.808 | 71 | 1.167.808 |
| `waypt3dsfcmission0.bai` | 0 | 0 | 70 | 560 | 70 | 560 |
| Total | 48.649 | 1.489.395.901 | 520 | 250.384.408 | 49.169 | 1.739.780.309 |

No se deduce que un archivo pequeño esté vacío, sea un stub o tenga una versión
particular. Hide/fnav/roadnav/v3d/waypt3dsfc quedan fuera de los lectores Go
portables implementados en este incremento.

Hay 13.683 carpetas paths repartidas en 50 worlds y 71 carpetas zone en 59 worlds;
49 worlds aparecen en ambos grupos. Cada carpeta seleccionada tiene el triple
de nombres `netmission0.bai`, `vertsmission0.bai`, `areasmission0.bai`: 13.754
triples en total. Esa presencia conjunta no cierra otros assets de colisión,
objeto estático, navegación o contexto, ni demuestra que sus versiones encajen.

`main_world` contiene 9.359 carpetas paths, 35.261 archivos seleccionados y
1.241.998.315 bytes. Su desglose es 9.359 net, 9.359 verts, 9.359 areas y 7.184 hide.
Las carpetas XY observadas van de `(1,0)` a `(134,150)` por componente; ese bbox
no demuestra un rectángulo completamente cubierto o transitable. No se encontró
`.bai` bajo `main_world/zone` en este índice; no equivale a ausencia de Zones,
de escenas `.g`, o de datos runtime en main_world.

## Distribución por world

Los 15 worlds con más bytes seleccionados:

| World | Archivos | Bytes | Carpetas paths | Carpetas zone |
| --- | ---: | ---: | ---: | ---: |
| `main_world` | 35.261 | 1.241.998.315 | 9.359 | 0 |
| `instance_library` | 872 | 90.903.390 | 272 | 8 |
| `instance_garuda_nest` | 199 | 61.276.402 | 64 | 1 |
| `interaction_world` | 264 | 40.071.781 | 64 | 1 |
| `instance_golden_plains` | 212 | 26.470.404 | 68 | 1 |
| `instance_carcass` | 296 | 21.750.468 | 96 | 1 |
| `arche_mall_world` | 199 | 19.897.404 | 64 | 1 |
| `instance_event_hanuimaru` | 7 | 15.803.129 | 0 | 1 |
| `instance_prologue_izuna` | 295 | 15.026.766 | 96 | 1 |
| `instance_mount_ipnir_story` | 631 | 13.271.063 | 208 | 1 |
| `instance_life_dungeon_daru` | 8 | 12.675.291 | 0 | 1 |
| `instance_dimensional_defence` | 439 | 11.073.549 | 144 | 1 |
| `instance_phantom_of_delphinad` | 103 | 11.048.292 | 32 | 1 |
| `racing_test_world` | 199 | 10.698.538 | 64 | 1 |
| `instance_prologue` | 734 | 10.111.155 | 240 | 2 |

El JSON contiene los 70 worlds, con número y bytes por familia/ubicación y
conteos/bounds de carpetas; no sólo esta selección. Los 10 worlds sin candidatos
bajo este filtro son `animation_world`, `instance_arena_2on2`,
`instance_golden_plains_war`, `instance_sea_survival`, `instance_sea_survival_4`,
`instance_the_judge_of_uthstin`, `instance_violent_maelstrom`, `intro`,
`level_world` y `login2`. No se concluye que sean utilizables o inutilizables.

## Coincidencias de metadata y compartir bloques

Los 13.754 triples tienen 13.284 fingerprints distintos de
`(size,MD5)` para los tres miembros. Hay 272 fingerprints repetidos que reúnen
742 carpetas. Ejemplos incluyen 16 carpetas de main_world y un grupo de 8 entre
`instance_immortal_isle` y `instance_immortal_isle_easy`. Son candidatos para
verificación selectiva futura, no igualdad de payload demostrada aquí.

Por archivo: net tiene 299 pares tamaño/MD5 repetidos que reúnen 815 entradas;
verts 655/3.242; areas 158/8.483. El JSON conserva también los resultados de las
otras familias. No se sumaron esos bytes como ahorro: pueden ser archivos
pequeños, perfiles incompatibles o contenido que no debe cargarse simultáneamente.
Un cache futuro debe usar SHA-256 de payloads verificados, no MD5 del índice.

## Qué comparte Go hoy

Se revisaron las fuentes congeladas, sin modificarlas:

- `internal/lab/world.go` carga un catálogo compartido antes del bucle de
  contextos. Reutiliza escenas y world definitions mediante mapas locales a
  esa ejecución, con clave `Path + NUL + SHA256`. El perfil admite entre 1 y 32
  sesiones de laboratorio, no una población mundial activada.
- `config.Motion.PrepareNavigation` se ejecuta una vez antes de construir
  las opciones por contexto. `internal/entity/lab_navigation.go` carga un
  NetMission, unos vértices, un terreno y el catálogo de movimiento; construye
  un único `navigationEnvironment`. Las sesiones reciben la misma
  `config.Motion`, por lo que comparten mesh/surface/modelos del input explícito.
  El entorno actual tiene un solo par de coordenadas block/cell y objetivos
  de laboratorio; no es un registro de todos los bloques de un world.
- `worker/session.go` crea bootstrap, reloj y Registry por sesión. Las rutas,
  acumulados, poses y estados pertenecen a los actores/contextos. Al planificar,
  `lab_navigation.go` usa un Query mutable por batch y conserva rutas propias;
  ese scratch no se comparte como parte del mesh inmutable.
- `asset.Read` verifica SHA y crea un buffer privado en cada llamada. NetMission,
  Vertices y AreaBlock pueden compartirse por sus APIs de lectura, pero llamar
  dos veces a un loader carga dos buffers. No hay un cache general por contenido.
  AreaBlock está conectado al inspector, no a la navegación del worker.

Por tanto, existe compartición dentro de una configuración explícita; no se
demostró deduplicación de bloques iguales cargados desde distintas rutas,
distintas configuraciones o distintos procesos/contenedores.

## Fronteras para compartir de forma acotada

Un siguiente diseño necesita separar identidad de contenido e identidad de
colocación. La primera debe incluir SHA verificado y perfil/parser/formato;
la segunda, world/Zone/instancia y origen del bloque. Los offsets, IDs runtime,
obstáculos dinámicos y estado de búsqueda deben quedar en el contexto, sin
mutar bytes compartidos o deducir buildingID desde Node.Index.

La carga debería ser por demanda mediante un manifiesto explícito, con límite
de bytes residentes que cuente buffer e índices derivados, límite de cargas
en vuelo y una sola carga concurrente por identidad. Referencias o leases
acotados deben impedir expulsar un bloque en uso; un presupuesto agotado debe
rechazar la carga sin mutaciones parciales. Un LRU sólo puede retirar recursos
sin owners. No basta con poner un mapa global sin lifecycle o presupuesto.

También faltan resolver la selección de bloques de cada partición/contexto,
la unión entre bloques, política de versiones/perfiles, strict frente a prefix
de áreas y tratamiento de archivos aún no interpretados. La world definition
actual no retiene el índice completo de celdas/sectores. Los nombres de carpetas
y los triples de este inventario no resuelven esas relaciones.

Esto es una frontera documentada, no una implementación ni autorización para
instanciar todos los assets. Compartir dentro de un proceso tampoco implica
compartir memoria entre procesos Docker. Hace falta medir capacidades,
población y carga equivalentes antes de comparar memoria con una Zone nativa.

## Reproducción, límites y entrega

Artefactos en
`E:/AAEmu/rama_10/artifacts/zonego/native-navigation/world-inventory`:
`analysis-method.txt` (código de análisis entregado por stdin, fuera de las
fuentes del repositorio), `inventory-latest.json`, repetición, logs y
`validation-latest.json`. No contienen una copia de las filas de los índices;
guardan agregados y unas pocas muestras de carpetas.

```powershell
Get-Content -Raw E:/AAEmu/rama_10/artifacts/zonego/native-navigation/world-inventory/analysis-method.txt | docker run -i --rm --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges --pids-limit 64 --cpus 1 --memory 512m -e PYTHONDONTWRITEBYTECODE=1 -v E:/AAEmu/rama_10:/project:ro -v E:/AAEmu/rama_10/artifacts/zonego/native-navigation/world-inventory:/out python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e python -
```

El análisis lee cada TSV en streaming y hashea las líneas al consumirlas.
Límites: 256MiB por índice, 2.000.000 filas por índice, 250.000 filas seleccionadas,
100.000 grupos de carpetas, 4.096 worlds y 64KiB por línea. Conserva metadata
seleccionada sólo para agregación y comparación entre índices; no payloads.
Docker Linux sin red, 1CPU/512MiB, mounts de entrada read-only. Las comprobaciones
rechazan duplicados seleccionados, tamaños inconsistentes, hashes o identidades
cambiados y totales que no cuadren. No se añadieron fuentes Go/Scripts/tests.

Inicio del trabajo: 22:48:09 UTC. Fin, fuentes Go revisadas y hashes finales en
`validation-latest.json`. No se operaron servicios, UI, DB, Git ni despliegue.
