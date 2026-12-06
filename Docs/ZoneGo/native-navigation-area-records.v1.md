# Prefijo de registros AreasMission AA10

Fecha: 2026-12-06. Target `rama_10`, HEAD
`ee8faaf49233832d71a951f06cfc997128d984ee`; padre exacto
`AAEmu/AAEmu:client_version/zone-10.0.2_r575`,
`78533663d9ca93dc4aa610c088359312f91f4293`.

El inspector lee únicamente el prefijo de cuatro secciones confirmado en tres
inputs existentes: ForbiddenArea, NavigationModifiers, DesignerForbiddenArea y
ForbiddenBoundary. Conserva el resto como **UNKNOWN**, con tamaño y SHA-256.
Encuentra 349 registros, 9.404 puntos archivados y 13 NavigationModifiers.
En los 13, la interpretación actual C# de los 17 bytes iniciales difiere del
layout nativo para Connections y Altered. No implementa consultas de áreas,
física, asociación con NPC ni resolución de building IDs de runtime.

## Evidencia original

Binario `cryaisystem_dedicate.dll`, x86-64, base VA `0x31000000`, SHA-256
`a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921`.
Se leyeron exportaciones ya existentes; este trabajo no abrió ni creó Ghidra.

| Función | RVA | Exportación en `artifacts/zonego/native-navigation` |
| --- | --- | --- |
| Helper NavigationModifier `31060ab8` | `0x60ab8` | `decompile-94ee09e747.json` |
| Shape original `3105b558` | `0x5b558` | `decompile-7895a978e9.json` |
| Loader completo `3107ab58` | `0x7ab58` | `decompile-12b97fa468.json` |

El JSON de resultados guarda SHA de cada exportación, binario y direcciones.
El loader completo sigue con Npc Roaming Area y otras secciones: esa continuidad
no autoriza interpretar el sufijo de estos inputs ni afirmar el contrato completo
del consumer de paths. El loader asigna al área un ID de runtime mediante
`31048f18` (RVA `0x48f18`) después de leer el modifier; por ello se preserva
`ArchiveBuildingID` como dato archivado y no se usa como ID resuelto.

## Contrato del prefijo

Se aceptan exclusivamente las versiones observadas 21 y 22, u32 little endian.
Después de la versión hay cuatro secciones en el orden indicado, cada una con
count u32 y sus registros. No se deduplican nombres ni se aplica un origen
World/Zone/bloque a los puntos.

Shape: `u32 nameByteCount + bytes[nameByteCount] + u32 pointCount + xyz[pointCount]`.
Cada xyz ocupa 12 bytes, tres f32. El helper original exige nombre menor de
1.024 bytes y hasta 10.000 puntos inclusive. Se conservan bytes del nombre,
incluidos NUL o bytes que no sean UTF-8; su texto decodificado es sólo una
presentación con reemplazo. Se informa además el prefijo hasta el primer NUL,
coherente con el recorrido C-string visible en los helpers nativos.

NavigationModifier: nombre con la misma codificación de longitud, seguido de:

| Offset después del nombre | Ancho | Interpretación conservada |
| ---: | ---: | --- |
| 0 | 4 | LOW32 MissionType |
| 4 | 4 | HIGH32 opaco de la primera lectura de 8 bytes |
| 8 | 4 | LOW32 WaypointConnections |
| 12 | 4 | HIGH32 opaco de la segunda lectura de 8 bytes |
| 16 | 1 | Altered crudo; también se informa `!=0` |
| 17 | 4 | Height f32 |
| 21 | 4 | NodeAutoConnectDistance f32 |
| 25 | 4 | MaxZ f32 |
| 29 | 4 | MinZ f32 |
| 33 | 4 | ArchiveBuildingID i32 |
| 37 | 1 | Light crudo |
| 38 | 4 | PointCount u32, luego xyz de 12 bytes |

La rama extra de 4 bytes para versiones menores de 17 no aplica a estos inputs
y no se implementa. Light está presente desde versión 18; aquí siempre se lee.
Para modifiers, el límite de nombre de 1.023 bytes y de 10.000 puntos es una
política del inspector; el helper de modifier no presenta los mismos checks
explícitos que el helper de Shape. No se atribuye semántica a los HIGH32.

## Inputs y cobertura exacta

Procedencia: `artifacts/zonego/native-navigation/area-assets/inventory.json`.
El inspector resuelve sólo sus tres entradas autorizadas, coteja tamaño, versión,
SHA y estabilidad del archivo durante lectura. El inventario fuente conserva
índices nativo/cliente, MD5, offset de paquete y metadata de extracción selectiva.
Su hash completo y los registros fuente están separados de los resultados y
de los timestamps en el JSON final. No se recalculó el SHA del paquete completo.

| Input | Versión | Bytes | SHA-256 |
| --- | ---: | ---: | --- |
| `main_world/paths/061_060/areasmission0.bai` | 22 | 68.451 | `d06b26caa8824c433d4c5beaaec99c95a22d43c87b1f7a2cc243f8e8e4fc7961` |
| `main_world/paths/061_058/areasmission0.bai` | 22 | 55.764 | `822eb4e5daa16a277acfd1d031588a9c2d1420858f931a1bf3faf4ddcd64b8d5` |
| `instance_training_camp_1on1_ga/zone/406/areasmission0.bai` | 21 | 40 | `6931fe87dca64a0a780505f8dc86e31ea4826ac81dda94cd65a9b7423a18b3d4` |

| Input | ForbiddenArea | NavigationModifiers | DesignerForbiddenArea | ForbiddenBoundary | Puntos del prefijo | Bytes consumidos | Restantes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `061_060` | 90 | 9 | 90 | 0 | 5.184 | 68.451 | 0 |
| `061_058` | 78 | 4 | 78 | 0 | 4.220 | 55.764 | 0 |
| `donor406` | 0 | 0 | 0 | 0 | 0 | 20 | 20 |

SHA del resto vacío de ambos paths:
`e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`.
SHA de los 20 bytes opacos restantes de donor406:
`de47c9b27eb8d300dbb5f2c353e632c393262cf06340c4fa7f1b40c4cbd36f90`.
Llegar a EOF tras estas cuatro secciones en dos inputs es una observación de
extensión; no demuestra semántica completa o paridad con el loader nativo.

## Modificadores observados y diferencia de layout

Todos los 13 modifiers tienen el mismo bloque crudo de 17 bytes:
`0000000000000000020000000000000000`.

| Campo | Layout nativo 8+8+1 | Interpretación C# actual 4+4+1+8 |
| --- | --- | --- |
| MissionType | LOW32=0, HIGH32=0 opaco | 0 |
| WaypointConnections | LOW32=2, HIGH32=0 opaco | 0, lee el HIGH32 anterior |
| Altered | byte16=0, falso | byte8=2, verdadero |
| Ocho bytes que C# descarta | últimos 3 bytes del LOW32 Connections, HIGH32 Connections y Altered | bytes9..16, todos cero en estos ejemplos |

La comparación calcula la lectura de ese bloque que expresa el código actual
`AreasMissionReader.cs`, cuyo SHA queda registrado. No es una ejecución C#,
ni una comparación del loader entero o de sus filtros de duplicados. El tamaño
total idéntico permite alcanzar el mismo final de registro aunque esos campos
se interpreten desplazados. Height y campos posteriores comienzan tras los
17 bytes en ambos layouts.

Nombres archivados de los modifiers, sin convertirlos a IDs numéricos:

| Input | Nombre | Puntos | ArchiveBuildingID |
| --- | --- | ---: | ---: |
| `061_060` | `5028455328113029616` | 20 | 1 |
| `061_060` | `4926748174736025571` | 23 | 5 |
| `061_060` | `4891403852247546586` | 25 | 13 |
| `061_060` | `4870784442385038454` | 41 | 14 |
| `061_060` | `5040252802581081257` | 15 | 15 |
| `061_060` | `4693696949152841777` | 8 | 34 |
| `061_060` | `5333192872115752454` | 29 | 76 |
| `061_060` | `5660248063964387521` | 17 | 80 |
| `061_060` | `5249004085837068684` | 6 | 90 |
| `061_058` | `4684926446310309615` | 21 | 6 |
| `061_058` | `5727565370018846518` | 15 | 7 |
| `061_058` | `4891403852247546586` | 25 | 13 |
| `061_058` | `4623760295405420912` | 11 | 35 |

Light crudo es cero en los 13. No se encontraron nombres con NUL en los
349 registros reales; los nombres con NUL y no-UTF8 se prueban sintéticamente.
El JSON guarda todos los nombres de todas las secciones, sus offsets, hash del
registro y de puntos, y bounds XYZ archivados de cada registro.

Ejemplo real `061_058`, nombre `4684926446310309615`: bounds mínimos
`(-59.628662109375, -79.5166015625, 135.36895751953125)` y máximos
`(-45.73095703125, -69.0865478515625, 135.53280639648438)`, 21 puntos.
Height=2, NodeAutoConnectDistance=4, MinZ=135.36895751953125 y
MaxZ=137.36895751953125. Son coordenadas y escalares archivados, sin asociación
con nodos NetMission, NPC, edificio de runtime o superficie física.

## Reproducción y validación

Archivos del inspector:
`Scripts/InspectAa10ZoneGoAreaRecords.py` y
`Scripts/tests/test_aa10_zonego_area_records.py`.
Artefactos reemplazables en
`E:/AAEmu/rama_10/artifacts/zonego/native-navigation/area-records`:
`inspection-latest.json`, repetición, logs y `validation-latest.json`.

```powershell
$image = 'python:3.13-alpine@sha256:9ef1a599f863231c3d91e941389bfdc4a2d6070557243d54df1a4e57015b960e'
docker run --rm --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges --pids-limit 64 --cpus 1 --memory 256m -e PYTHONDONTWRITEBYTECODE=1 -v E:/AAEmu/rama_10/server/AAEmu/Scripts:/scripts:ro -w /scripts $image python -B -m unittest discover -s tests -p test_aa10_zonego_area_records.py -v
docker run --rm --pull never --network none --read-only --cap-drop ALL --security-opt no-new-privileges --pids-limit 64 --cpus 1 --memory 256m -e PYTHONDONTWRITEBYTECODE=1 -v E:/AAEmu/rama_10/server/AAEmu/Scripts:/scripts:ro -v E:/AAEmu/rama_10:/project:ro -v E:/AAEmu/rama_10/artifacts/zonego/native-navigation/area-assets:/assets:ro -v E:/AAEmu/rama_10/artifacts/zonego/native-navigation/area-records:/out $image python -B /scripts/InspectAa10ZoneGoAreaRecords.py --project-root /project --area-assets /assets --output /out/inspection-latest.json
```

Diez pruebas sintéticas cubren la diferencia 8+8+1 frente a 4+4+1+8, HIGH32
no cero preservados, Altered=255 crudo, nombres con NUL/no-UTF8, bounds,
las cuatro secciones, resto vacío/arbitrario y su hash, todos los truncados
de un fixture de cuatro secciones, versiones, límites y sus extremos exactos,
NaN/inf en todos los escalares y puntos, SHA erróneo y rutas fuera del mount.
Ningún fixture se mezcla con los resultados retail.

Límites por input: 16MiB; 1.023 bytes por nombre; 4.096 registros por sección;
8.192 registros y 200.000 puntos totales; 10.000 puntos por registro. Se rechaza
el exceso, sin recortar datos ni publicar un informe parcial. Los puntos se
leen de 12 en 12 bytes y se conservan bounds/hash, sin copiar su array completo;
el resto se hashea en bloques de hasta 64KiB. El proceso tiene 256MiB de límite
Docker, sin red, puertos ni capabilities, con fuentes read-only. Ese límite no
es una medición de RAM nativa ni prueba de ahorro de una Zone funcional.

Inicio del trabajo: 22:33:19 UTC. Fin y hashes finales: `validation-latest.json`.
No se modificaron los archivos del inventario NetMission anterior, Go, C#,
servicios, datos fuente ni Git; tampoco se desplegó o inició ningún runtime.
