# Integración de formatos nativos de navegación

Fecha: 2026-12-06. Incremento 28 aceptado en el perfil de datos y laboratorio. Target `rama_10`;
padre `AAEmu/AAEmu:client_version/zone-10.0.2_r575`,
`78533663d9ca93dc4aa610c088359312f91f4293`. No cierra ZG-006.

## Cambios de comportamiento aceptables del lector

El original r575 lee el tipo de nodo NetMission como uint16 en offset 56.
Go conserva ahora ambos bytes. El perfil triangular rechaza tipos cuyo byte
bajo parece 2/4 pero cuyo valor completo no es 2/4. La regresión compila también
el lector anterior y demuestra fallos semánticos, sin depender de un error de
compilación. No se añade tránsito por waypoint ni se descartan nodos safe
arbitrarios. [Reglas y anclajes del binario](native-navigation-rules.v1.md).

La proyección C# NetMission conserva esos dos bytes por separado en Type/Unk1;
el cotejo reconstruye ambos bytes crudos. No acredita la semántica del campo
Type de un byte de C# ni lo convierte en autoridad sobre el layout original.

El encabezado original de Navigation Modifier ocupa 8 + 8 + 1 bytes: dos enums
archivados de 64 bits cuyos campos runtime usan el low32, después Altered.
El lector C# consumía 4 + 4 + 1 + 8: conservaba el tamaño total pero leía Connections
y Altered desde posiciones equivocadas. Ahora consume los campos originales;
Height y los siguientes mantienen sus offsets. No amplía el formato global
de Zone ni habilita los tipos de navegación asociados.

El probe enlaza los lectores y tipos C# reales; sustituye solamente logging y
la envoltura GameException. Pasan 30 casos, incluyendo ambos paths retail,
variaciones sintéticas de palabras altas, signos, flags, truncados y offsets.
Con el lector anterior fallan 26 de 30. El donor 406 usa explícitamente ZoneId 0
para probar sólo el prefijo 20/40 bytes; sus 20 bytes restantes siguen UNKNOWN.

El lector [AreaBlock de Go](portable-area-block.v1.md) usa un buffer privado
verificado y un índice de 16 bytes por registro. La API estricta exige EOF del perfil;
la API Prefix permite un resto con hash y tamaño explícitos. Ninguna implementa
consulta espacial, física, asignación de buildingID ni simulación.

## Prueba cruzada reproducible

`Scripts/RunAa10ZoneGoAreaProof.py` ejecuta en Linux Docker el inspector Python
del layout nativo, el probe C# enlazado y `zoneareas` en scratch, UID 65532.
Compara todos los registros, nombres crudos, puntos por hash, escalares,
palabras bajas/altas y prefijos por hash independiente. Exige dos salidas Go
idénticas por input y rechazos de SHA incorrecto y donor bajo perfil estricto.

Los inputs son las extracciones parciales ya verificadas: paths 061_060,
paths 061_058 y prefijo zone 406. Coinciden 349 registros, 9.404 puntos y 13 modifiers.
El input 061_058 se extrajo con lectura dispersa de 56.788 bytes del paquete;
el payload nuevo conservado ocupa 55.764 bytes. No se duplicó el paquete de 69 GB.
[Procedencia](navigation-area-assets.v1.md).

Los tests del comparador preservan el signo de `-0` que Go emite como entero
JSON y verifican la digestión independiente del prefijo incluso con resto.
Los bounds derivados consideran ±0 equivalentes numéricamente porque min/max
de Python y Go resuelven ese empate de manera distinta. Los hashes de puntos
y registros siguen exigiendo todos los bits archivados; los escalares se
comparan como float32 exacto. El modo Prefix también es válido si el resto
está vacío. Son reglas de verificación, no nuevas reglas del juego.

El inspector identifica su comparación histórica como `previous_csharp_*`,
anclada al lector de `ee8faaf49233832d71a951f06cfc997128d984ee`:
SHA `1b2eb7d15410a7d8f8fdf225c11ceccea170f37a09266bef2cc9f991ed6f7a36`.
Esa simulación histórica no representa el lector C# corregido ni ejecuta C#.
Los manifiestos anteriores del subtrabajo conservan sus hashes originales;
la prueba conjunta registra las revisiones posteriores del coordinador.

La opción `Scripts/Test-Aa10ZoneGo.ps1 -WithRetailAreas` integra este pase.
Evidencia local: `artifacts/zonego/native-navigation/area-proof`;
las validaciones aceptadas se archivan aparte de las salidas latest mutables.

El pase consolidado terminó a las 23:06:40 UTC: 36 etapas, 26 fuzzers, 85 tests
Python y el test de esquema inicial. Incluye el movimiento con terreno real,
la restauración de 243 NPC y recolección de dos copias de mundo, nacimiento,
reposición, señales ordinarias/inmediatas, ciclo de 150 segundos y captura TCP
independiente del reloj. Los 12 archivos de evidencia principales se conservaron
en `artifacts/zonego/accepted-increment-28`; el manifiesto completo tiene SHA
`093a3412efa7e17678354ac34b866d51bfea12b631dad2d619198e91bc76ae37`.
Esta aceptación preserva perfiles previos y valida el nuevo decoder; no acepta
navegación nativa completa ni un ahorro de memoria de una Zone funcional.

## Memoria del lector, sin extrapolar a Zones

Tres repeticiones de 100 cargas Go por input: 061_060 asigna 77.464 B/op con 8 allocs,
061_058 asigna 60.696 B/op con 8 allocs. El loader incluye archivo, verificación e
índices; los bytes lógicos del índice son 3.056 y 2.592 respectivamente. Point
devuelve un valor con 0 B/op; Record copia el nombre al devolverlo. Estas cifras
son asignaciones, no RSS ni compromiso privado.

El probe C# retiene dos lectores sobre arrays de input ya cargados. Una
ejecución observó 412.216 bytes asignados y 222.712 bytes de delta de heap después
de GC. Excluye los arrays preexistentes y memoria nativa del proceso. No es
un A/B comparable con B/op del loader Go; no se calcula un porcentaje de ahorro
ni RAM de una Zone a partir de esos números.

Después se añadió un [experimento de heap retenido con alcance alineado](area-reader-memory.v1.md),
en probes separados y con tres procesos nuevos por lenguaje. No sustituye los
resultados históricos anteriores ni mide el coste de una Zone funcional.

## Despliegue y fronteras

La corrección C# se construyó y desplegó sólo en World privado, imagen
`sha256:46ceadb83af5b753d1feb32e0f8d3b57f01d6eb8282cd35eca401c1905bcdb5d`.
Se conserva World `940d9610...` como rollback. El build tomó fuente comprometida
y 21 overlays propios; los 58 archivos ajenos no se incorporaron. No se cambiaron
Login, Game, DB normales, cliente ni lifecycle de sus Zones.

El cierre estático [de consultas físicas](native-navigation-physics.v1.md)
confirma las consultas de suelo y passability hasta el backend físico. Faltan
los consumidores del backend, geometría física del mundo, filtros y propiedades
del agente. La ruta triangular de laboratorio sigue siendo política propia;
no se presenta como pathfinder nativo equivalente. No hay ahorro de memoria
funcional de una Zone medido, ni gameplay completo ni ZG-006 terminado.
