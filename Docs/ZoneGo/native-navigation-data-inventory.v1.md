# Inventario de datos NetMission AA10 existentes

Fecha: 2026-12-06. Target `E:/AAEmu/rama_10/server/AAEmu`, rama `rama_10`,
HEAD `ee8faaf49233832d71a951f06cfc997128d984ee`. Padre comunitario exacto:
`AAEmu/AAEmu:client_version/zone-10.0.2_r575`,
`78533663d9ca93dc4aa610c088359312f91f4293`.

Este inventario lee **tres payloads retail ya extraídos**: 496.224 bytes,
2.564 nodos y 7.779 enlaces dirigidos. No representa el mapa completo,
paridad de navegación ni memoria de una Zone funcional. No se extrajeron
paquetes ni se copiaron inputs. El informe máquina y los logs están en
`E:/AAEmu/rama_10/artifacts/zonego/native-navigation/data-inventory`.

## Fuentes y procedencia

Se buscaron nombres `*netmission*.bai` únicamente bajo
`artifacts/zonego` y el dossier
`forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029`.
Se encontraron tres payloads fuente y dos copias de rehearsal411, excluidas.
No se recorrió todo el cliente o todos los dossiers; tampoco se inspeccionó
el índice completo de game_pak. La cobertura disponible está acotada a esa búsqueda.

Las rutas siguientes son relativas a `E:/AAEmu/rama_10`:

| Input | Bytes | SHA-256 |
| --- | ---: | --- |
| `artifacts/zonego/assets-179/extracted/game/worlds/main_world/paths/061_060/netmission0.bai` | 14.308 | `5368fe01d67ca96639ccc4ab3e3e5615a36c0238baea7655d54a307afbf1a5cf` |
| `artifacts/zonego/assets-179/extracted/game/worlds/main_world/paths/061_058/netmission0.bai` | 301.856 | `a7c645b249fc4ed637923cbe2c79cc21d0026e257ef6590c301bb9e7aff44fca` |
| `forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/zone/406/netmission0.bai` | 180.060 | `d3f4b7870fe1d8ae8b6fd5fe3fcd3a029d1d768f278e94a51b476c589e0d181d` |

Los dos primeros cotejan entrada, tamaño y SHA contra
`assets-179/extracted-manifest.json` y `route-extracted-manifest.json`.
Esos manifiestos identifican un paquete de 68.963.258.880 bytes mediante
mtime y hash del footer; declaran expresamente que no se recalculó el hash
del paquete completo para la extracción selectiva.

El tercero coteja `assets/donor-analysis.json`, entrada
`zone/406/netmission0.bai`. `assets/REPORT_es.md` documenta extracción del
paquete español principal y coincidencia de tamaño/MD5 con el índice nativo
para sus413 entradas. Este inventario verifica el payload y su manifiesto
existentes; no reextrae el paquete original inmutable ni vuelve a probar esa
coincidencia entre índices. La igualdad del SHA con las copias custom411 no
convierte esas copias en fuentes retail. Sólo se contó el donor406.

El JSON guarda SHA del manifiesto y registro de procedencia completo por input,
SHA del lector y horas de ejecución. Rechaza procedencia ausente/ambigua,
tamaño distinto, SHA distinto o cambio de identidad/tamaño/mtime durante lectura.

## Layout conservado

Sólo se acepta versión55 little endian. Cabecera de32 bytes: versión u32,
seis f32 de bbox y número de nodos u32. Tras los nodos viene número de enlaces
u32. La extensión `32 + nodos*60 + 4 + enlaces*44` debe coincidir exactamente
con el tamaño del archivo.

| Offset de nodo | Ancho | Campo estructural |
| ---: | ---: | --- |
| 0 | 4 | ID, bits u32 para resolver extremos de enlaces |
| 4 / 16 / 28 | 12 cada uno | Dir / Up / Pos, tres f32 por vector |
| 40 | 4 | Index, i32 archivado |
| 44 / 48 / 52 | 4 cada uno | Tres i32 etiquetados Obstacle en el lector actual |
| 56 | 2 | Tipo u16; el byte57 pertenece al tipo |
| 58 / 59 | 1 cada uno | Bytes crudos independientes, sin semántica inferida |

El ancho u16 sigue el contrato nativo confirmado en la investigación de este
incremento (lectura `MOVZX word` en el registro de0x3c bytes). El inventario
no constituye una nueva decompilación ni atribuye semántica a los valores.

| Offset de enlace | Ancho | Campo estructural |
| ---: | ---: | --- |
| 0 / 4 | 4 cada uno | Source / Target, u32 |
| 8 | 12 | Center, tres f32 |
| 20 / 24 / 28 / 32 / 36 | 4 cada uno | MaxPassRadius / Exposure / Length / MaxWaterDepth / MinWaterDepth |
| 40 / 41 / 42 / 43 | 1 cada uno | Cuatro bytes conservados sin conversión a booleano |

Estas etiquetas siguen el layout existente; no prueban reglas de tránsito.
Se comprueban floats finitos, unicidad de IDs y existencia de ambos extremos.
No se exige que el bbox contenga nodos, que un tipo sea conocido o que los
bytes de flags estén en0/1. Un ID con bit31 se compara por sus bits u32.

## Observaciones retail

| Input | Nodos por tipo u16 | Enlaces por par dirigido de tipos |
| --- | --- | --- |
| `061_060` | 2:78 | 2→2:218 |
| `061_058` | 2:1.442; 4:105 | 2→2:4.300; 2→4:49; 4→2:49; 4→4:352 |
| `donor406` | 1:1; 2:938 | 1→2:1; 2→2:2.810 |

Totales: tipo1=1, tipo2=2.458, tipo4=105. Los2.564 tipos tienen byte alto0.
No hay observación retail de tipo8 ni de un tipo mayor de255 en estos inputs.
Esto no demuestra su ausencia en otros mapas o extracciones.

Los105 nodos tipo4 sólo aparecen en `061_058`:

| Campo crudo | Distribución exacta |
| --- | --- |
| Index i32 | 7:73; 13:32 |
| Byte58 | 1:54; 3:51 |
| Byte59 | 0:105 |
| Par bytes58/59 | (1,0):54; (3,0):51 |

Los450 enlaces que tocan tipo4 incluyen los352 enlaces4→4 una sola vez.
Estos conteos no identifican entradas/salidas de edificios ni prueban que
Index7/13 sean building IDs. El loader nativo para tipos4/8 resuelve
área/buildingID por posición; no se equipara automáticamente Node.Index a ese ID.

Para tipo2 de `061_060`, byte58=0 en39 nodos y48 en39; byte59=0 en78.
Para tipo2 de `061_058`, byte58=0 en799 y48 en643; byte59=0 en1.442.
Todos los939 nodos donor406 tienen bytes58/59=(0,49), incluido el único tipo1.
No se deduce el significado de esos patrones. El JSON conserva además las
distribuciones completas de Index y los cuatro bytes finales de enlaces.

## Reproducción y límites de recursos

Lector: `Scripts/InventoryAa10ZoneGoNavigationKinds.py`.
Pruebas: `Scripts/tests/test_aa10_zonego_navigation_kinds.py`.
Ambos se ejecutaron únicamente en Linux Docker, imagen fijada
`python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e`,
imagen local `sha256:67fd5f7b4b120eaa3308775fe87aff98a2492287576bd6656ef785d54a1b5605`
(`linux/amd64`). Sin red, puertos, capabilities ni escrituras en los inputs;
filesystem read-only salvo output y tmpfs de tests,1 CPU,256MiB,64 procesos.

```powershell
$image = 'python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e'
docker run --rm --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges --pids-limit 64 --cpus 1 --memory 256m --tmpfs /tmp:rw,noexec,nosuid,size=8m -e PYTHONDONTWRITEBYTECODE=1 -v E:/AAEmu/rama_10/server/AAEmu/Scripts:/scripts:ro -w /scripts $image python -B -m unittest discover -s tests -p test_aa10_zonego_navigation_kinds.py -v
docker run --rm --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges --pids-limit 64 --cpus 1 --memory 256m -e PYTHONDONTWRITEBYTECODE=1 -v E:/AAEmu/rama_10/server/AAEmu/Scripts:/scripts:ro -v E:/AAEmu/rama_10:/project:ro -v E:/AAEmu/rama_10/artifacts/zonego/native-navigation/data-inventory:/out $image python -B /scripts/InventoryAa10ZoneGoNavigationKinds.py --project-root /project --output /out/inventory-latest.json
```

La lectura del payload usa bloques de hasta60 bytes; mantiene sólo un índice
ID→tipo y contadores. Límite por input:64MiB,200.000 nodos,1.000.000 enlaces,
4.096 claves por histograma y2MiB por manifiesto. Exceder cualquier límite
rechaza el input, sin truncar la distribución ni publicar un informe parcial.
La memoria es acotada por esos límites y por Docker; no se midió RAM equivalente
de una Zone ni ahorro frente al runtime nativo.

Las nueve pruebas son sintéticas y se excluyen de los conteos retail. Cubren
tipo0x104 y enlace4→260 sin perder el byte alto, flags fuera de0/1, Index
negativo, extremos u32 con bit31, archivo vacío de registros, cada truncado de
un fixture completo, bytes sobrantes, versiones distintas, conteos desbordados,
tamaño excedido, IDs duplicados, extremos ausentes, NaN/inf, SHA erróneo,
cardinalidad agotada y procedencia ausente/ambigua/con tamaño o SHA distinto.
Una prueba comprueba que ninguna lectura de payload supera60 bytes.

Inicio del trabajo:22:24:55 UTC; fin e identidades finales en
`validation-latest.json`. No se modificaron consumidores C#/Go en esta tarea,
no hubo Git mutations/commit/push, ni operación de servicios, UI o despliegue.
