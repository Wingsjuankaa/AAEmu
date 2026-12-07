# Registro físico nativo del terreno AA10 v1

Estado: contrato estático de registro y callbacks cerrado en el alcance descrito; sin ejecución de DLL, instancia de mundo observada ni sustitución de la superficie experimental Go. Inicio: 2026-12-07 00:12:32 UTC. Evidencia: `artifacts/zonego/native-navigation/terrain-registration` bajo la raíz canónica `E:/AAEmu/rama_10`.

## Autoridad y método

Módulos dedicados AA10, PE64, sin rebasing:

| Módulo | Bytes | Base | SHA-256 |
|---|---:|---|---|
| cry3dengine_dedicate.dll | 3164672 | 30000000 | 5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf |
| cryphysics_dedicate.dll | 2192384 | 35000000 | b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20 |

Direcciones en hexadecimal; RVA = VA menos la base de su fila. Por ejemplo, `300d4220` tiene RVA `000d4220` y `3508b860`, RVA `0008b860`. `registration-abi-pe.v1.json` conserva bytes de slots/RTTI; `final-pe-verification.v1.json` comprueba de nuevo todas las instrucciones/datos/strings de nueve exports y cada fila retenida de objdump contra estos PE: 25 funciones, 4529 instrucciones exportadas y 1017 filas objdump. Los exports compartidos contienen funciones de otros frentes; conservarlas no extiende las conclusiones de este documento a esas funciones.

Las consultas usaron los índices existentes sólo lectura, CPU2/RAM3GiB por Ghidra. No hubo importaciones nuevas, copias de índices ajenos o de módulos, ejecución retail, servicios, Git ni cambios Go/Java/Scripts. Las filas de búsqueda `*-candidates.asm` son candidatos para localizar consumidores: una coincidencia textual de offset no prueba identidad de objeto. Las conclusiones siguientes exigen el flujo o ABI indicado, no esa búsqueda por sí sola. La decompilación pierde el retorno XMM0 de algunos helpers; prevalecen sus instrucciones verificadas.

## Enlace Engine → PhysicalWorld → CHeightfield

`DAT302fa8a0` es el receptor físico empleado por Engine; `DAT302fa8b8` es otro receptor y no debe usarse como PhysicalWorld. La vtable física `351f0af8` enlaza los slots siguientes:

| Slot | Puntero LE guardado | Destino | Contrato demostrado |
|---|---|---|---|
| +88 | 60b8083500000000 | 3508b860 | Registrar/reemplazar heightfield y mapping |
| +98 | 208e073500000000 | 35078e20 | Actualizar mapping de superficies |
| +20 | a08c073500000000 | 35078ca0 | Actualizar origen en los campos mostrados por ese cuerpo |

`3508b860` obtiene el manager por `world+10` y llama a su slot `+38` con identificador primitivo 2 y el descriptor. `IGeomManager` vtable `351f09e8`, slot `+38`, contiene `f0b9143500000000` → `3514b9f0`. La tabla `3514bbb4`, caso 2 → `3514bb22`, construye mediante `35103e50` y configura mediante `35154f40`. No se deduce ese identificador de un archivo de geometría.

El constructor guarda en el objeto la vtable `351f2148`: `35103e65 4c8d1ddce20e00` carga su dirección y `35103e6c 4c891b` la almacena. El COL `351f5888` apunta al descriptor `35209878`, cuyo nombre es `.?AVCHeightfield@@`. Así se cierra la identidad CHeightfield del receptor y no sólo un nombre parecido de SDK.

Con descriptor no nulo, `3508b860` recorre cinco entradas `world+620` y crea/reutiliza entidades físicas con geometrías construidas por esa ruta. Configura la primera parte, copia el mapping opcional de enteros de 32 bits y devuelve la primera entrada. Hay cinco instancias/entradas, no una asignación directa de un buffer heightmap a `world+620`. Descriptor nulo libera/limpia esas cinco entradas. La ruta utiliza los locks `world+57c4` y `world+5804`; este documento no define concurrencia portable equivalente.

Esto enlaza el terreno con la familia de consultas físicas cuyo tratamiento del bit 8 y de `world+620` está documentado en `native-physics-query-contract.v1.md`. No convierte una consulta de altura en una implementación de ray/barrido de ese motor.

## Descriptor emitido por Engine

`300d9cc0` contiene el fragmento solicitado inicialmente como `300d9cfc`; debe usarse el inicio real de función del export. Construye un descriptor en stack y llama al slot físico `+88` con 2048 elementos de mapping. `300d9960` reconstruye ese mismo mapping y llama `+98`.

| Offset descriptor | Valor/entrada que escribe 300d9cc0 |
|---|---|
| +00..+20 | Matriz 3×3 identidad |
| +24 | Sin escritura contractual en este cuerpo |
| +28,+2c,+30 | Origen XYZ = 0 |
| +34,+38 | stepX y stepY = float de `DAT302d6d38` |
| +3c,+40 | El builder físico los reemplaza con `1/stepX`, `1/stepY` |
| +44,+48 | `DAT302d6d40 / DAT302d6d38` mediante división entera |
| +4c,+50 | N+1 y 1 |
| +54 | float 1 |
| +58 | u16 07ff |
| +5a | u16 ffe0 |
| +5c | 32 bits 000007ff, valor hueco |
| +60 | Valor derivado por el builder; no entrada independiente demostrada |
| +64 | Padding sin contrato |
| +68 | Callback de altura 300d5ef0 |
| +70 | Callback de tipo/material 300d5ff0 |

`35154f40` copia +34..+60 hacia geometría +294..+2c0 y los punteros +68/+70 a +2c8/+2d0. Establece basis interna identidad y origen interno cero. Deriva el desplazamiento del tipo desde el menor bit activo de la máscara u16 +58. Conserva los valores internos −1000/+1000 en +310/+314; su escritura por sí sola no prueba un clamp general de todas las consultas. El setter copia basis/origen a campos del world/partes y convierte la basis a quaternion con `35023eb0`. No aparece un factor de escala geométrica adicional libre en esta ruta.

`300daf10` y `300cfec0` producen `DAT302d6d38` desde el entero `TerrainInfo+4` y escriben **8192** en `DAT302d6d40`. El primero usa además `TerrainInfo+8` como tamaño de sector; calcula cantidad de sectores y desplazamientos del grid. La ruta de reset `300cfec0` establece sector 64 y cuenta 128. Para unidad 2, las fórmulas dan N=4096 y clamp de muestras 4095. `30137cc0` crea/reemplaza el CTerrain global y llama a `300daf10` con su parámetro de entrada.

**Límite:** el productor externo de ese `TerrainInfo` recibido por `30137cc0` no quedó enlazado byte a byte con la cabecera de archivo en este trabajo. Aunque el asset real contiene valores compatibles (unidad 2, sector 64), no se identifica su puntero como la cabecera ni se sustituye el tamaño runtime 8192 por el primer entero 4096 del archivo por semejanza.

## Dónde están las muestras y cómo llegan al callback

El registro no recibe el array completo de muestras: entrega callbacks que consultan el `CTerrain` global `DAT302fa8a8` y sus nodos. La ruta previamente exportada `30159470` abre `client/terrain/heightmap.dat` y llama `300d0d50`; ésta limpia las caches mediante `300d4060` y delega la carga a `300e8fb0`. Ese lector usa side u16 en nodo+8d, offset de archivo en nodo+19f y estado pendiente en nodo+90; carga side²×2 bytes hacia nodo+7d, conserva una copia en +85 y recorre cuatro hijos desde +149. El sample pointer que leen los callbacks es precisamente nodo+7d.

`300d5ef0(x,y)` devuelve **float en XMM0**: lo prueban el `MOVSS` de cache, la llamada a `300d4450` y el consumidor físico en `35155395/351553b8`. La firma entera aparente de Ghidra es insuficiente. Consulta una cache directa 32×32 en `302f5930`, con claves u16 y float en +4; en miss limita x/y con signo al intervalo [0,terrain+4f48], obtiene nodo desde el grid y llama `300d4450(nodo+75,x,y,1)`. Terreno ausente, nodo ausente o sample pointer ausente producen cero por los caminos mostrados. El consumidor físico multiplica XMM0 por geometría+2b4, que procede del factor descriptor+54.

`300d5ff0` usa otra cache 32×32 en `302f7930`, claves empaquetadas de 14 bits. Para un nodo con muestras extrae `rawU16 & 31`; el valor 31 produce 07ff (hueco). Nodo existente sin muestras también produce hueco; terreno/nodo ausente tiene otro camino de tipo cero. Para otros valores, calcula la entrada de mapping a partir del sector X/Y y los 32 tipos. La división por 1024 usa corrección de signo y SAR: no se debe reemplazar por floor para coordenadas negativas. El cálculo de sector usa los parámetros originales; el lookup de muestra utiliza los límites de la rama. El callback físico consume EAX en `35155aa3` y aplica sus máscaras/desplazamiento.

El mapping de 2048 enteros se inicializa a cero y se llena desde una tabla de 8×8×32 objetos de superficie. Cuando hay material, el flujo incluye virtuales +a0/+a8 y el valor de +50, con selección de submaterial 2 cuando el count supera 2. Su ABI demuestra el entero que llega al mapping; no demuestra por sí sola un enum universal ni una tabla completa de propiedades de material.

Las caches se limpian con dos `memset(0,0x2000)` en `300d4060`. Esto también pone a cero claves y resultados: la celda (0,0) puede coincidir con esa clave inicial. No se ejecutó el motor para observar cuándo un caller invalida o rellena esa entrada; un perfil nuevo debe explicitar si reproduce esta cache o consulta directamente.

## Altura cuantizada: ambas ramas usan FFE0

`300d4450` recibe datos de nodo+75: offset float +0, range float +4, samples pointer +8, side u16 +18, shift byte +1a e inverso de paso LOD float +1c. Para shift cero calcula `(x & (side−2))*side + (y & (side−2))`, lee u16 y ejecuta:

`300d4497 83e0e0` → AND EAX,ffffffe0; conversión a float32; multiplicación por range; suma de offset si el flag es distinto de cero. Las operaciones son SSE separadas.

Para shift mayor que cero, obtiene índices por SAR/AND, fracciones usando el inverso LOD y delega en `300d4220`. Las cuatro lecturas de este helper aplican FFE0 (300d4268, 300d4274, 300d4284, 300d42a8). Su retorno también es XMM0, aunque el pseudo-C lo muestre void. Con `h00,h10,h01,h11` como códigos ya enmascarados y `fx,fy` como sus fracciones, la secuencia de operaciones float32 es:

1. `v = h10 * fx * (1−fy)`.
2. `v += h00 * (1−fx) * (1−fy)`.
3. `v += h01 * (1−fx) * fy`.
4. `v += h11 * fx * fy`.
5. `v *= range`; si el flag está activo, `v += offset`.

Cada multiplicación/suma corresponde a una instrucción; no hay FMA en este cuerpo. Se interpolan códigos cuantizados antes de scale/offset: interpolar alturas ya decodificadas, usar float64 o cambiar el orden puede alterar bits. No es una malla triangular ni una prueba de normals/contactos. Tampoco se demuestra aquí que todo nodo del asset quede elegido en una escena concreta.

## Contraste con asset real y coste de compatibilidad

El asset ya extraído `sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/cells/000_000/client/terrain/heightmap.dat` tiene 336474 bytes, SHA-256 `230524b2111fda2bc45093cf834a6a6aa34d9bad1ae471e7c37614a4c3e98943`. No se extrajo ni copió otra vez. Las copias disponibles bajo rehearsal main_world tienen el mismo SHA: no son muestras independientes.

`compare-height-bit4.v2.py` y `height-bit4-asset-comparison.v2.json` conservan el método corregido: muestras desde **node+45**. El lector nativo `300e9600` consume cabecera45, grid u16, cinco dwords LOD en el perfil unit2/sector64, bytes extra y trailer36 antes de recursar; el total fijo101 no es un prefijo de muestras. Go `RawSample` y `CanonicalSHA256` ya usan +45.

El asset tiene 341 nodos y 150766 muestras; side 0/33/2/17/9/5 aparece 85/135/98/8/12/3 veces. Hay **210** muestras con bit4, **182** no huecas y **49** resultados distintos al comparar FFF0 con FFE0 mediante multiplicación/suma float32 secuencial. La mayor diferencia absoluta no hueca es **0.00617999816313386**. Ejemplo real en offset95949, nodo93728, índice1088: raw0015, tipo low5=21, range bits39ca8195 y offset0; FFF0 da0.00617999816313386, FFE0 da0.

**Corrección de análisis v2:** el comparador v1 usó equivocadamente +101. Sus cifras2142/1581/1087, máximo0.0625152587890625 y ejemplo2799 quedan invalidados. El framing de nodos/EOF coincidía porque la longitud total101 era correcta; la selección de muestras no. Fue un error de este análisis, no un defecto identificado en Go. Se preservan el documento/manifiesto/método/resultados anteriores en `terrain-registration/historical` y una advertencia en `INVALIDATED-v1-comparison.md`. Los exports PE FFE0/low5 permanecen válidos. La prueba nativa adicional es `terrain-inputs/engine-b92f40668f.json`, función300e9600.

Es una comparación de decodificación, no la ejecución de TerrainSurface ni una prueba de impacto. El asset también incluye 98 nodos side=2, fuera del perfil admitido por el lector experimental Go actual; no se afirma que ese perfil acepte el archivo completo.

`terrain-source-surface.v1.md` identifica explícitamente **TerrainSurface** como política experimental FFF0/low4, ajena a suelo/colisión nativos. Se conserva esa API. Reetiquetarla como Heightfield alteraría alturas, clasificación de superficies, casos de hueco, LOD y resultados cacheados sin aceptación de callers. La sustitución requiere un perfil separado, vectores y elección explícita del consumidor.

## Perfil Go separado propuesto, todavía sin implementación

Un perfil `NativeHeightfieldSourceV1` debería recibir datos ya verificados de nodo y parámetros runtime explícitos (unit/sector/grid/clamp/origen/basis), conservar u16 y bits float32 y exponer por separado altura cuantizada y tipo low5/mapping con presencia/hueco explícitos. Debe validar side, cantidad de muestras, accesos de vecinos y límites antes de asignar o consultar; el tipo u16 nativo no autoriza tamaños ilimitados ni la whitelist experimental de otro lector. Las variantes no demostradas deben rechazarse con motivo.

Sus vectores de aceptación deben cubrir shift=0 y >0, los cuatro vecinos/orden float32, bit4/tipo31, muestras ausentes, límites y signo de coordenadas, mapping, cache inicial y alias de datos. Debe decidir explícitamente entre el callback con cache y una primitiva sin cache; son contratos distintos. La escala del descriptor y su transformación no deben agregarse dos veces. Un SHA de archivo debe amarrar cada fuente de datos; no basta con coordenadas/nombre de zona.

Este perfil sólo implementaría la consulta de muestras demostrada. Aún no sería raycast, barrido, collider, pathfinding ni reemplazo de Physics. Para usarlo en gameplay faltan, al menos, el productor completo de TerrainInfo/binding al world correcto, parámetros/runtime de nodos (shift/inverso LOD), gestión de cambios/invalidation/materiales, validación de transformaciones y el contrato de la consulta física que lo consume. No se habilitó ninguna de esas rutas.

Cierre inicial: 2026-12-07 00:36:58 UTC. Revisión documental v2 por corrección del comparador: 2026-12-07 00:47:49 UTC. Sin cambios Go. Las consultas nuevas de inputs están registradas por separado.
