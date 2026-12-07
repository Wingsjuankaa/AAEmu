# Inputs nativos de terreno AA10 v1

El flujo por celda **no convierte los seis campos archivados de heightmap.dat en STerrainInfo**. La creación runtime construye STerrainInfo con cuatro constantes y dos floats delegados; después el loader por celda entrega cabecera y payload al árbol ya construido. Quedan cerrados los inputs necesarios para una primitiva portable de muestras cuantizadas del perfil descrito, no el bootstrap completo del mundo ni una consulta de colisión.

Inicio: 2026-12-07 00:37:47 UTC. Evidencia nueva: `artifacts/zonego/native-navigation/terrain-inputs` bajo `E:/AAEmu/rama_10`. El contrato de registro anterior se conserva en `native-terrain-physical-registration.v1.md`, revisión documental v2; su comparación original fue corregida como se explica abajo.

## Autoridad, direcciones y verificación

`cry3dengine_dedicate.dll`, 3164672 bytes, SHA-256 `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`, base `30000000`. Todas las VA de este documento son de ese PE; RVA = VA−30000000. Ejemplo: 300e9600 → RVA000e9600.

Se reutilizó el índice Engine de 49857619 bytes sólo lectura, sin nuevas importaciones. Cada consulta Ghidra tuvo CPU2/RAM3GiB, con máximo dos lectores sobre índices distintos coordinados con los otros agentes. Java y Scripts permanecieron congelados. `verify-evidence.py` vuelve a usar el verificador PE existente y comprueba también las filas objdump: seis exports retenidos, nueve funciones, 1831 instrucciones exportadas y 1202 filas objdump coinciden con el PE. Un export compartido incluye un getter material ajeno a este frente; conservarlo y verificarlo no extiende el análisis a ese getter. No se ejecutó ninguna DLL ni se modificó Go/runtime/Git.

## STerrainInfo tiene nombres y offsets originales

Los descriptores construidos por `30077c80` nombran el tipo STerrainInfo, tamaño24, y seis campos. `terrain-type-fields.v1.json` conserva nombres, direcciones y bytes de strings; `terrain-type-metadata.asm` conserva las escrituras de offsets, tipos y tamaño. Los nombres no proceden de C# ni de un SDK genérico.

| Offset STerrainInfo | Nombre original | Forma observada |
|---|---|---|
| +00 | nHeightMapSize_InUnits | entero32 |
| +04 | nUnitSize_InMeters | entero32 |
| +08 | nSectorSize_InMeters | entero32 |
| +0c | nSectorsTableSize_InSectors | entero32 |
| +10 | fHeightmapZRatio | float32 |
| +14 | fOceanWaterLevel | float32 |

En el archivo v24 esos seis valores aparecen desde offset8; eso demuestra el layout compatible y los valores del asset, **no** que el constructor runtime reciba un puntero a ese bloque.

## El productor runtime y su consumidor

RTTI identifica `C3DEngine` en la vtable `3028d408`. Su slot+818, puntero LE `c07c133000000000` en `3028dc20`, resuelve a `30137cc0`. Éste reemplaza el CTerrain global `302fa8a8`, asigna0x5088 bytes y llama a `300daf10` con STerrainInfo. La identidad RTTI/COL y bytes quedan en `terrain-adapter-abi.v1.json`.

El caller `30157300` prepara un STerrainInfo en stack:

| Campo | Origen demostrado |
|---|---|
| +00 | literal4096 |
| +04 | literal2 |
| +08 | literal64 |
| +0c | literal128 |
| +10 | retorno XMM0 del receptor de entrada virtual+B8, multiplicado por1/65536 (float32 exacto, bits37800000), constante en30287be8 |
| +14 | retorno XMM0 del mismo receptor virtual+B0 |

Llama `C3DEngine+818` con ese bloque y después `CTerrain+8`, que resuelve a `300cfec0`. El call directo a `30157300` existe en `3015cc1e`, dentro del caller que inicia en `3015c910`; lo prueban las instrucciones aunque el índice devuelva una lista callers incompleta. Por ello una lista vacía de Ghidra no es prueba de ausencia.

El constructor `300daf10` y reset `300cfec0`, cerrados en el dossier anterior, usan unit2, establecen tamaño runtime **8192**, inverseUnit1/2 y clamp4095, sector64 y grid de128 sectores. La cantidad archivada4096 no se usa como longitud runtime en metros. `terrain+8` contiene log2(unit)=1; `terrain+c` contiene log2(sector/unit)=5. El origen inicial del registro físico es cero y su basis identidad, como prueba300d9cc0.

Los productores concretos de los dos floats delegados +B0/+B8 todavía no se identificaron por clase/asset en este frente. La primitiva de muestras propuesta no depende de esos floats: altura viene de offset/range de nodo y grid u16; el ZRatio de header tampoco se multiplica otra vez. OceanLevel sí participa en la normalización de bbox Zmax del loader, ajena a la selección por grid de la primitiva. No se presenta un bootstrap de mundo equivalente mientras esas dependencias sigan abiertas.

## Loader real por celda: cabecera y payload separados

`3015d4a0` referencia el literal `C3DEngine::Seamless_LoadCellTerrain()` y construye la ruta de heightmap desde el componente de ruta del objeto celda y `client/terrain/heightmap.dat`. Separa coordenadas de celda informativas del objeto y coordenadas lógicas recibidas como argumentos; no debe inferirse que son intercambiables.

Lee el primer dword, vuelve a offset0 y acepta exactamente23 o24 en esa comparación. Para23 lee32 bytes y pone a cero los128 restantes de la cabecera normalizada; para24 lee160. Usa chunkSize en offset4 para leer el payload de longitud chunkSize−headerSize. Antes exige leer `client/leveldata.xml`; si tiene SurfaceTypes, lo entrega al virtual de Engine+508. Después llama a `CTerrain+10` con payload, longitud, cellX/cellY lógicos, cabecera normalizada y flag1. El receptor +10 es `300d0140`, wrapper de cursor que delega a `300d0890`.

`300d0890` selecciona root de celda como `terrain+4e0[(cellX*terrain+4e8)+cellY]`, limpia caches, llama al thunk de `300e9600` y postprocesa nodos. Para versión24 pasa los32 dwords de header+20 a `300d16f0`, uno por índice. **No lee los seis valores header+8..+1c para reconstruir unit/sector/tamaño runtime**. Los32 dwords quedan conservados como datos opacos para el diseño de muestras; no se les inventa semántica.

El consumer también une bordes con celdas vecinas presentes y actualiza materiales. Sus helpers de copia de bordes y efectos completos de postproceso no están cerrados aquí. Por tanto una primitiva que consulta las muestras archivadas no debe afirmar equivalencia con el estado multicelda posterior a esas mutaciones.

## Árbol y origen originales

`300d7910` asigna tablas por LOD desde `terrain+18`, con dimensión `128 >> lod`; construye un root global en(0,0), ancho8192, mediante `300e6fd0`. El helper `300d95b0` contiene `MOV EAX,400h; CDQ; IDIV [302d6d44]`: 1024/sector64=16. El LOD cuyo16>>lod=1 es4; sus nodos de1024 metros forman el grid8×8 copiado a terrain+4e0.

`300e6fd0` termina cuando ancho=sector64; en otro caso divide entre2 y construye hijos en orden `(x,y),(x+h,y),(x,y+h),(x+h,y+h)`. Guarda orígenes enteros en nodo+2d/+2f y enlaza cada nodo en su grid LOD por `(originX/nodeWidth)*dimension + originY/nodeWidth`. Así cada celda1024 tiene341 nodos en preorder y256 hojas64, sin deducir hijos de un flag archivado.

`300e9600` carga en ese árbol previamente construido. Copia bounds archivados; si los mínimos XY no coinciden con los orígenes construidos, reemplaza mínimos y traslada máximos mediante las operaciones float32 del cuerpo. El archivo de una celda no define por sí solo su ubicación lógica. El asset000_000 usado en los vectores tiene bounds0..1024 y coincide con una proyección en celda lógica(0,0); no se ejecutó el mundo para observar esa asociación.

## Read-order exacto del nodo v5

El lector nativo consume **45 bytes antes de las muestras**, no101. La constante101 del framing completo está distribuida a ambos lados del grid en este perfil.

| Offset relativo al nodo | Consumo |
|---|---|
| +00 | versión dword, debe5 |
| +04..+1b | seis float32 de bounds |
| +1c | byte de flags; el lector utiliza sus dos bits bajos en flags runtime |
| +1d | offset float32 |
| +21 | range float32 |
| +25 | side u16; los dos bytes siguientes se conservan sin atribuirles significado |
| +29 | cantidad u32 que produce ese número de bytes de índices adicionales |
| +2d (45) | side² muestras u16 inmediatas |
| después del grid | terrain+c dwords; en este perfil5→20 bytes |
| después | cantidad anterior de bytes, conservados opacos para el perfil de muestras |
| después |36 bytes omitidos por el lector antes de recursar |

Se leen side como u16 y los bloques desde el cursor, con actualizaciones de bytes restantes; el lector retail no constituye una política de validación segura para un archivo arbitrario. El lector portable debe comprobar cada suma/multiplicación/rango antes de acceder o asignar, rechazar truncados y exigir EOF exacto de la estructura aceptada.

`300e1ec0` deriva shift/inverseLOD a partir de side y terrain+c. Parte de S=1<<5=32, side−1 y shift0; dobla side−1 hasta alcanzar S. Para side<2 escribe inverseLOD1; para side>=2 escribe `1/float32(S/(side−1))`, con división entera primero. En los tamaños observados:

| side | shift | inverseLOD |
|---:|---:|---:|
| 0 | 0 |1; sin muestras |
| 33 |0 |1 |
| 17 |1 |1/2 |
| 9 |2 |1/4 |
| 5 |3 |1/8 |
| 2 |5 |1/32 |

La consulta usa los AND con side−2 y el orden SSE FFE0 descrito en el contrato anterior. Side2 es una rama real observada y legible; no debe descartarse por copiar la whitelist de TerrainSurface. Side1 o tamaños que no satisfagan precondiciones seguras de acceso/división necesitan tratamiento explícito, no una asignación ilimitada por el ancho u16.

## Asset y vectores derivados

Fuente existente, sin extracción nueva: `sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/cells/000_000/client/terrain/heightmap.dat`, 336474 bytes, SHA-256 `230524b2111fda2bc45093cf834a6a6aa34d9bad1ae471e7c37614a4c3e98943`.

`heightmap-header-and-bounds.v1.json` conserva los160 bytes de header y los primeros bounds. `derive-terrain-inputs.py` recorre el árbol nativo esperado, coteja todos los bounds XY con los nodos construidos y alcanza EOF exacto:341 nodos,256 hojas y150766 muestras. Conserva offset/range en bits, sample offsets/hashes, bloques LOD, extras y trailers por nodo. Genera6400 consultas de hojas por un modelo escalar de las instrucciones SSE, sin ejecutar retail.

| Proyección | SHA-256 |
|---|---|
| Concatenación de todos los grids u16 originales |2a863734de2b1e15d86723df11160aad17a0dc4ccdcdee260ec2edb1753f17d2 |
| Altura float32 FFE0 seguida de low5 por muestra |3fa1966e73b369676c774a3fe7f3a3b38da50c2a8b4efc0f8a32426cdfd78cf6 |
| Stream de6400 vectores de consulta |0f5a9e3d880a8ca6fed3af34aa98aeb0060cc7c46e4bfb408e1cf0d567b94bfc |

Esto comprueba lectura y proyección estática para un SHA único. Las copias rehearsal con el mismo SHA no amplían la diversidad de assets. No es una observación de caché, costura multicelda, mapping de material, ray/barrido ni collider.

## Corrección del contraste anterior

Mi primer comparador tomó muestras desde+101 y produjo cifras inválidas. Go RawSample y CanonicalSHA ya usaban correctamente+45. El error fue de análisis; no se cambió Go. `terrain-registration/historical` conserva documento/manifiesto/método/resultado anteriores y `INVALIDATED-v1-comparison.md` los señala. La revisión documental v2 del contrato anterior reemplaza esas cifras.

El método corregido encuentra210 muestras con bit4,182 no huecas y49 diferencias entre FFF0 y FFE0; máxima diferencia0.00617999816313386. El ejemplo real es raw0015 en offset95949, range bits39ca8195, offset0: FFF0 da0.00617999816313386 y FFE0 da0. Las instrucciones FFE0/low5 y la interpolación cuantizada no dependían de aquel comparador y permanecen verificadas.

## Diseño implementable propuesto, sin cambios Go

Una primitiva separada `NativeTerrainCellSamplesV1` puede aceptar **un archivo verificado por SHA más coordenadas lógicas de celda explícitas**, con perfil runtime8192/unit2/sector64, grid128 y root de celda1024. Debe validar que la cabecera/perfil admitidos sean los declarados, conservar sus valores raw y no derivar el runtime de campos que el consumer original ignora. No reutilizar el nombre ni los contratos FFF0/low4 de TerrainSurface.

Puede retener un solo buffer, offsets de341 nodos y un índice pequeño de256 hojas. El parser debe seguir preorder/45+samples+LOD20+extras+trailer36, guardar flags/side padding/32 dwords de header sin inventar semántica y admitir side2. Debe validar antes de alloc límites de bytes, cuenta de nodos, profundidad, tamaños de grid, divisiones y vecinos; ninguna entrada debe exponer slices mutables del buffer.

La API inicial propuesta consulta **coordenadas enteras en unidades de muestra dentro de una celda**, 0<=qx,qy<512. Obtiene la hoja local por q>>5; reconstruye el q global como cellLogical*512+q y usa ese entero para shift/AND y las fracciones float32 originales. Devuelve altura float32 FFE0, low5 y presencia/hueco explícitos. Los puntos de los vectores usan ese dominio; no se promete conversión arbitraria desde un rayo mundial ni comportamiento del callback cacheado. El mapping de superficie a materiales y la mutación de costuras se mantienen fuera de esta API, con rechazo explícito de modos que requieran esos efectos.

La aceptación puede cotejar los341 nodos, todos los grids por hash/canonical, las150766 proyecciones y los6400 vectores; añadir negativos para truncado/overflow/side1/precondiciones, fuzz acotado e inmutabilidad/compartición. No requiere expandir los grids ni generar una malla. Este alcance está delimitado para una implementación de fuente separada; no equivale a colisión completa. Productores de los floats delegados, bootstrap externo, materiales y post-load de vecinos siguen siendo fronteras para un consumidor de mundo más amplio, no inputs ocultos de esta primitiva de fuente.

Cierre de investigación/documentación: 2026-12-07 00:53:43 UTC. Sin consultas Ghidra propias activas. No se implementó ni compiló Go en este frente.
