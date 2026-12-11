# Primitiva de muestras nativas por celda v1

`NativeTerrainCellSamplesV1` carga un heightmap v24 verificado por SHA y consulta sus muestras cuantizadas con el read-order y las operaciones float32 demostradas. Mantiene un buffer privado y un índice compacto; no expande un array de alturas. `Heightmap` y `TerrainSurface` permanecen intactos.

Alcance: fuente archivada, anterior al factor de PhysicalWorld, caches, costuras con vecinos y mapping de materiales. No registra un Heightfield, collider, raycast, terreno de mundo ni rutas de navegación. El nombre identifica el perfil y su procedencia estática; no declara ejecución de una DLL.

## Evidencia y procedencia

Contratos: `native-terrain-inputs.v1.md` y `native-terrain-physical-registration.v1.md` (revisión documental v2). Engine original dedicado SHA-256 `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`, base30000000. Los consumers relevantes son300d0890,300e9600,300d7910,300e6fd0,300e1ec0 y los helpers de altura300d4450/300d4220. Sus VA, RVA, bytes e instrucciones verificadas están en los dossiers `terrain-inputs` y `terrain-registration`.

Fixture existente: `heightmap.dat` de donor GA000_000,336474 bytes, SHA `230524b2111fda2bc45093cf834a6a6aa34d9bad1ae471e7c37614a4c3e98943`. Se consumió montado sólo lectura, sin extracción nueva. Los6400 vectores son **derivaciones Python** del read-order y las instrucciones SSE verificadas, no capturas de DLL. El comparador histórico +101 fue invalidado; las muestras de esta primitiva y del RawSample Go previo parten de+45.

## API y presencia

Fuentes exclusivas: `AAEmu.ZoneGo/internal/geometry/nativeterrain.go`, su test y `cmd/zonenativeterrain/main.go`.

- `LoadNativeTerrainCellSamplesV1(path, expectedSHA, cellX, cellY)` exige archivo completo con SHA y coordenadas lógicas explícitas0..7.
- `Sample(qx,qy)` exige enteros locales0..511 y devuelve `SourceHeight`, `HasSamples`, `Hole`, `NodeIndex` y qglobal reconstruido. No convierte metros/rayos flotantes.
- `TypeLow5()` devuelve `(byte,present)`. Sin u16, present=false: no se afirma un tipo archivado0/31. La rama nativa sin sample buffer produce Hole=true separado y altura cero.
- `Node(row)` devuelve metadata por valor: bounds archivados, origen lógico, flags raw, padding, side, shift, inverso LOD y offsets de bloques.
- `Header160` devuelve una copia; `CopyBytes` copia incluso bloques opacos. Ningún método expone slices mutables ni guarda caches de lectura.
- `InputSHA256`, hashes de grids/proyección, cantidad de nodos e índices mantienen la procedencia verificable.

Para calcular las fracciones se reconstruye `qglobal=cellLogical*512+qlocal`, siempre0..4095; se conserva ese entero en las operaciones originales. La selección de hoja es local por q>>5. No se suma el ZRatio archivado ni un factor físico adicional.

## Gates del perfil

Estos gates son del perfil portable acotado, aunque el consumer runtime ignore los seis campos archivados para inicializarse:

| Dato | Perfil aceptado |
|---|---|
| Cabecera | dword24, chunkSize=archivo completo,160 bytes |
| Contexto archivado |4096/2/64/128 en los cuatro enteros |
| Runtime demostrado |8192 metros, unidad2, sector64, grid128, celdas8×8 de1024 |
| Árbol |341 nodos v5, preorder00/10/01/11,256 hojas64 |
| XY archivado | árbol coherente de1024m; raíz alineada a1024 dentro de0..8192, sin inferir de ella el origen lógico explícito |
| Grids observados | side0,2,5,9,17,33; shift/inverse derivados por la fórmula nativa |
| Numéricos usados | bounds ordenados y finitos; offset/range finitos, range no negativo y proyección máxima finita |
| Stream | node45+grid u16+LOD20+extras+trailer36, EOF exacto |

Version23, side1, otros tamaños y contextos no aceptados devuelven `ErrNativeTerrainProfile`, que también envuelve `ErrNativeTerrain`. Ser una rama conocida del lector nativo no la incluye automáticamente en este perfil implementado. Truncados, cuentas/rangos imposibles y trailing bytes se rechazan antes de publicar el objeto. Dominios de celda/consulta/índice se comprueban antes de acceder al buffer.

Los flags raw, dos bytes junto a side, cinco dwords LOD, bytes adicionales, trailer36 y128 bytes adicionales de header se conservan. No se exige que los flags sean booleanos ni que el padding sea cero. Los floats de header no se convierten en parámetros ocultos de altura; sus bits se conservan mediante Header160.

## Operaciones y almacenamiento

Side y los tamaños de bloques se validan antes de avanzar el cursor. La profundidad fija del árbol evita recursión no acotada y el presupuesto de archivo es16MiB, una política de laboratorio. Los341 offsets u32 y256 referencias u16 ocupan **1876 bytes** de índices. No se generan grids float32, mallas, normales ni duplicados u32 de muestras.

Para shift0, u16&FFE0 se convierte a float32, multiplica range y suma offset. Para shift>0, los cuatro códigos ya enmascarados se combinan en el orden nativo h10,h00,h01,h11; las multiplicaciones y sumas tienen conversiones float32 explícitas antes de scale/offset. Low5 se toma de la muestra de tipo; Hole corresponde a31. La altura sigue siendo un valor separado incluso en un hueco.

En el fixture, el buffer tiene336474 bytes y los datos retenidos declarados338384: buffer+índices+SHA+coordenadas. `RetainedBytes` excluye headers/padding de objetos Go y **no es una medición de memoria residente**. `Sample` no asigna memoria ni cambia el objeto; la prueba de AllocsPerRun registra0 en la rama bilinear. Esto no promete equivalencia de coste con el motor original.

## CLI

Ejemplo con los paths montados por el laboratorio:

```sh
zonenativeterrain --heightmap /asset/heightmap.dat \
  --sha256 230524b2111fda2bc45093cf834a6a6aa34d9bad1ae471e7c37614a4c3e98943 \
  --cell-x 0 --cell-y 0 --q-x 16 --q-y 16
```

Ambos flags cell son obligatorios incluso para0. Los dos flags q son opcionales como par. El JSON declara perfil, SHA, dimensiones, hashes de contenido y, si se pidió, la consulta con bits float32 y presencia de tipo. Cuando no hubo u16, el campo type_low5 se omite.

## Validación congelada

Inicio01:00:12 UTC es el freeze de las tres fuentes Go; el trabajo comenzó2026-12-07 00:54:46 UTC. Evidencia de esta implementación: `artifacts/zonego/native-navigation/portable-native-terrain`.

- Focalizadas PASS, incluida comparación integral341 nodos,150766 muestras y6400 consultas contra las derivaciones Python; package0.033s, comando9s.
- Pruebas sintéticas de los grids admitidos, side2, huecos/bit4, ausencia con presencia falsa, coordenadas globales hasta4095, flags/padding opacos, ownership, concurrencia de lectura,0alloc, truncados, overflow y variantes rechazadas PASS.
- Fuzz5s PASS:40457 ejecuciones; motor6.016s, comando13s incluyendo preparación. No se encontraron fallos.
- Vet del CLI nuevo PASS2s. Se reusa vet geometry de la ventana PhysicalCatalog revision-2, cuyo snapshot incluye las tres fuentes actuales, sin repetirlo. No se ejecutó fullmodule.
- Build del CLI PASS5s; ELF SHA `aebdecc09b992833cb6666c6d48dfa6710b720274f7c1202b605306d8165f5f1`.
- Doce casos CLI con procesos UID/GID65532 PASS: metadata/consultas, ausencia sintética y rechazos por SHA, celda, versión y parámetros. Son procesos Go sin fuentes montadas, no retail. Un primer intento del recolector UID65532 no pudo escribir logs en el bind; quedó registrado como fallo de orquestación, sin cambios Go. El recolector corregido lanza cada CLI como UID/GID65532 y conserva logs como root.

Comandos/start/end/exit están en command-timings.tsv; `source-before.json` y `source-after.json` son idénticos para144 archivos Go/mod/sum. Build/focalizadas/fuzz usan Go1.25.10 Alpine fijado por imagen local SHA24bdcf2c12faffc2b7f85d9bfdc1af222940ef064567350b7ce890db9359cf2d, CPU2/RAM1GiB, sin red y módulo sólo lectura. Vet compartido usa Go1.27.4 fijado en su manifiesto; `shared-vet-reference.json` verifica hashes de sus logs/snapshots y de las tres fuentes propias.

El estado MXCSR original (incluidos FTZ/DAZ) no se observó ni se fijó. Los parámetros subnormales admitidos se evalúan con float32 Go; el cotejo de las6400 derivaciones no se extiende a una promesa de paridad runtime nativa universal.

Quedan fuera: constructor global completo, productores externos de ocean/Z floats, caches del callback, modificaciones de costuras y otros postprocesos, mapping/materiales, transformación física y consultas de colisión. Los consumidores deben elegir explícitamente esta fuente acotada; ningún caller de mundo o navegación fue sustituido.


## Extensión189: altura continua fuente, sin registrar física

`SourceHeightAt(x,y)` consulta en el marco lógico explícito de la celda. Sigue
el consumer300d4e00 y el quad300d4670 contrastados con el PE r575: cuantización
unit2, máscaraffe0, cuatro muestras del mismo nodo base, reconstrucción LOD con
sus órdenes SSE y dos triángulos, no interpolación bilineal de la superficie
experimental. Conserva la rama de cualquier esquina cero, el cero del buffer
fuente ausente y el clamp inferior. No consulta objetos ni aplica ajustes de
nacimiento, collider, cachés o costuras runtime. Entradas fuera de dominio o no
finitas se rechazan; los ceros documentados proceden de las ramas originales.

El frame AABB archivado se conserva por valor. Se valida la traslación coherente
de los341nodos sin convertirla en el frame lógico del caller. Esto permite leer
014014 (raízXY3072/2048) además del fixture000000 anterior. Una raíz desalineada,
un hijo incoherente o un marco de consulta incorrecto siguen rechazados.

El inspector admite `--height-x/--height-y` juntos y conserva `--q-x/--q-y`.
`RunAa10ZoneGoNativeTerrainProof.py --scene-inputs <source-input.json>` añade
consultas fuente del lote; sin esa opción conserva el recorrido base. Sus
registros separan el contexto lógico proporcionado, el archivo SHA, la altura
fuente y la ausencia de ajuste de posiciones/registro Native. Pasaron build del
módulo, cuatro tests de altura,6400vectores anteriores y6400orígenes del nuevo
quad, fuzzing ampliado, CLI y negativos. El perfil real014014 devuelve alturas
para los cinco puntos4904. Esto no acepta el nacimiento completo: ValidateSpawn
puede cambiarZ mediante una consulta física posterior cuyo volumen/máscara
siguen pendientes. Evidencia: detection-consumer-frontier/area-height-contract-189.
