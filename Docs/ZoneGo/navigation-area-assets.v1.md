# Insumos retail de áreas para navegación AA10

Fecha: 2026-12-06. Target `E:/AAEmu/rama_10/server/AAEmu`, rama `rama_10`.
Contexto de la tarea: HEAD `ee8faaf49233832d71a951f06cfc997128d984ee`, padre
exacto `AAEmu/AAEmu:client_version/zone-10.0.2_r575`,
`78533663d9ca93dc4aa610c088359312f91f4293`.

Hay tres inputs retail disponibles para desarrollar un lector portable de áreas.
Se reutilizaron dos archivos ya extraídos y se extrajo solamente el área faltante
de `061_058`, bloque cuyo NetMission contiene 105 nodos tipo 4 según
`native-navigation-data-inventory.v1.md`. La presencia conjunta de archivos por
bloque no demuestra todavía cómo el consumidor nativo asocia áreas y waypoints.

## Archivos y versiones observadas

Las rutas de esta sección son relativas a `E:/AAEmu/rama_10`. La versión es
exclusivamente el primer u32 little endian de cada payload, leído en Docker Linux.
No se decodificaron aquí las secciones ni se asignó semántica a campos nuevos.

| Rol / cobertura | Ruta disponible | Bytes | Versión |
| --- | --- | ---: | ---: |
| paths, `main_world/061_060` | `artifacts/zonego/assets-179/extracted/game/worlds/main_world/paths/061_060/areasmission0.bai` | 68.451 | 22 |
| paths, `main_world/061_058` | `artifacts/zonego/native-navigation/area-assets/game/worlds/main_world/paths/061_058/areasmission0.bai` | 55.764 | 22 |
| zone, donor406 original | `forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/zone/406/areasmission0.bai` | 40 | 21 |

| Input | SHA-256 |
| --- | --- |
| `061_060` | `d06b26caa8824c433d4c5beaaec99c95a22d43c87b1f7a2cc243f8e8e4fc7961` |
| `061_058` | `822eb4e5daa16a277acfd1d031588a9c2d1420858f931a1bf3faf4ddcd64b8d5` |
| donor406 | `6931fe87dca64a0a780505f8dc86e31ea4826ac81dda94cd65a9b7423a18b3d4` |

El lector C# existente, `AAEmu.Game/Models/CryEngine/Readers/AreasMissionReader.cs`,
admite versiones 21–22. Lee cuatro secciones para `ZoneId == 0`, que identifica
el rol paths; para Zone añade `ExtraLinkCost`, un i64 sin interpretar y
`DesignerPaths`. Ésta es una referencia de implementación, no una afirmación de
que los tres inputs hayan pasado un lector portable ni el consumidor nativo.
El cierre nativo de `ReadAreas` en `3107ab58` pertenece a la investigación paralela.

## Procedencia PAK y comprobaciones

Entrada PAK exacta para cada fila: anteponer `game/worlds/` al sufijo de la tabla.

| Sufijo exacto de entrada | Offset PAK | MD5 del índice y payload | CRC32 calculado |
| --- | ---: | --- | --- |
| `main_world/paths/061_060/areasmission0.bai` | 67.208.844.800 | `a75ccd51d964eba06ec8988d3bb17617` | `9c51410c` |
| `main_world/paths/061_058/areasmission0.bai` | 67.207.784.960 | `c97c1b6bed6c8889d280e668c8748cd9` | `8d937237` |
| `instance_training_camp_1on1_ga/zone/406/areasmission0.bai` | 62.482.498.048 | `fec00f7f91e3d60cdfa03498eab019e0` | `62ceefd7` |

El CRC32 se calculó sobre cada payload como dato auxiliar. Los índices exportados
exponen MD5, no un campo CRC: no se presenta ese CRC32 como valor almacenado en PAK.

Las tres entradas coinciden en nombre, offset, tamaño y MD5 entre los índices
efectivos existentes `effective-native-index.tsv` y `effective-client-index.tsv`
del dossier `sandbox-zone-separate-20261029`. Se recorrieron esos archivos
existentes reteniendo sólo las tres filas; no se copió ni generó un índice nuevo.
Sus SHA-256 y las filas completas quedan en `area-assets/inventory.json`.

Para `061_060`, tamaño y SHA coinciden además con
`artifacts/zonego/assets-179/extracted-manifest.json`; su listado previo está en
`path-061-060-list.json`. El manifiesto de rutas
`assets-179/route-extracted-manifest.json` documenta el NetMission/vertices de
`061_058`, pero no contenía su área. Ambos manifiestos registran un paquete de
68.963.258.880 bytes, mtime `2026-09-04T17:08:15.5356651Z` y footer SHA-256
`60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17`.
No incluyen la ruta del paquete fuente; no se inventa esa información histórica.

La extracción nueva sí leyó expresamente
`E:/AAEmu/rama_10/zones/retail-zone-server-r575/game_pak`, montado sólo lectura.
Se verificaron tamaño del paquete y el footer anterior, se leyeron exactamente
55.764 bytes en el offset indexado y se cotejó su MD5. Se comprobó nuevamente el
footer y que tamaño, mtime e identidad del archivo no cambiaran. El total leído
del PAK fue 56.788 bytes: payload más dos lecturas del footer de 512 bytes.
No se recalculó el SHA-256 del paquete completo ni se descifró/copió su FAT.

`Tools/AA10ZoneGoAssetReader/Program.cs` documenta la extracción selectiva previa:
apertura read-only, exportación, comprobación MD5 y SHA. Su fuente común
`AAEmu.Commons/Utils/AAPak/AAPak.cs`, `ExportFileAsStream(AAPakFileInfo)`, exporta
`SubStream(offset,size)`. La lectura Python conserva precisamente esos bytes;
no ejecuta C#, Go ni herramientas Windows compiladas.

El donor406 ya existía y coincide en SHA/tamaño con `assets/donor-analysis.json`
y en SHA con `donor-ga-extraction.log`. `assets/REPORT_es.md` atribuye esa
extracción al paquete español principal y documenta igualdad tamaño/MD5 con el
índice nativo. Aquí se verificó el payload existente y esa concordancia entre
índices; no se reextrajo donor406 ni se atribuye a ello un SHA nuevo del PAK nativo.
Se excluyeron las copias custom411 y `rehearsal`.

## Evidencia reproducible y límites

En `artifacts/zonego/native-navigation/area-assets/` quedan:

- `inspect_area_assets.py`: comprobación acotada y extracción de una entrada;
  ante un destino existente exige igualdad y nunca lo reemplaza.
- `inventory.json`: tres registros, versiones, hashes, filas de índices,
  identidad del PAK, hashes de fuentes/manifiestos y alcance de lectura.
- `inspection.log` y `execution.json`: resultado, imagen Linux y hashes del script
  y del inventario.
- El único payload nuevo: `game/worlds/main_world/paths/061_058/areasmission0.bai`.

Ejecución exitosa, aproximadamente 5,98 segundos de trabajo Python, con imagen
`python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e`,
red deshabilitada, raíz del contenedor read-only, `/tmp` temporal de 128 MiB,
2 CPU y 1 GiB RAM. Proyecto y PAK se montaron read-only; sólo el directorio de
evidencia se montó escribible. Comando dentro del contenedor:
`python /out/inspect_area_assets.py`, con `/project` apuntando a la raíz canónica,
`/pak` al paquete nativo citado y `/out` al directorio `area-assets`.

La salida nueva total fue 69.446 bytes antes de este documento: dentro de 2 MiB.
La cobertura se limita a estos dos bloques paths y una Zone donante. No constituye
un inventario mundial de áreas, validación EOF, prueba de conexiones waypoint,
paridad de pathfinding ni autorización de runtime. Los inputs quedan listos para
el lector portable cuando el consumidor nativo cierre el contrato de sus campos.
