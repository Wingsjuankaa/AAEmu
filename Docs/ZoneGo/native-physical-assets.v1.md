# Assets físicos AA10: CGF, materiales y colocación

Fecha: 2026-12-06. Target `rama_10`, HEAD de inicio
`feab3cfe735947a7a4b1476c53fbf4984164b54e`.

Se conservaron tres CGF retail representativos y se verificaron los 13 assets
de celda existentes de donor 406. El camino nativo de física compilada está
localizado: consume bloques binarios físicos y puede recibir también streams
de vértices/índices y materiales por triángulo. **No se promovió la malla visual
a colisión y aún no hay contrato completo para importar colisión portable.**

## Procedencia y extracción acotada

Fuentes: las extracciones donor-ga originales del dossier
`sandbox-zone-separate-20261029`, los índices efectivos ya existentes y
`physics-backend/donor-cell-geometry-assets.v1.json`. Se buscó si los tres CGF
ya estaban extraídos bajo `forensics/output` y `artifacts`; no se encontraron.
No se recorrió ni copió el cliente completo.

Paquete leído sólo para tres rangos seleccionados y su footer:
`zones/retail-zone-server-r575/game_pak`,68.963.258.880 bytes, footer SHA
`60f78ddb8e19ef7ff48c614cc851f26861dba1e3c0aed9e1c2666f13bc73bf17`.
No se recalculó su SHA completo. Los índices nativo/cliente conservan SHA
`4fd4c8daba2e03010db1e41838fd93a967397077c6aa0990615e3707018167ab` y
`fec07f1abd6d13498ccf1b6a909608ea3f3f87f198415f1e08255e95937e9b31`.
Ambos coinciden en nombre/tamaño/offset/MD5 de los tres payloads. Se comprobó
estabilidad de archivos de índice y paquete, y footer antes/después.

| CGF dentro de `game/objects` | Bytes | Offset de paquete | MD5 | SHA-256 |
| --- | ---: | ---: | --- | --- |
| `env/01_nuia/001_ncom/proxy_box.cgf` | 1.992 | 31.497.814.016 | `9d28b51a0ab957a23b625f11227dbc32` | `c803d023186aaac5de2f5f5c4a82419eb2c5dea258b4b9d9b8278be58fb7bcfb` |
| `env/08_dungeon/arena_1on1/arena_proxy.cgf` | 19.292 | 40.167.309.312 | `306eebb8a5408f8d3bf2f4c43504bca1` | `39de65fc173a7b3807ae3dd4af5922181208765c6ff55cc0f33111d2897a3e25` |
| `env/08_dungeon/arena_1on1/arena_wall_a.cgf` | 92.824 | 40.262.477.312 | `edd08d10cac1ae88f3947f69ccd0895e` | `64a68fdbbb11834ea3ae753427e3794ddb481e40208586b5b3592f57e7478b0c` |

Tres archivos, 114.108 bytes nuevos, dentro del límite autorizado de tres CGF
y 2 MiB. No se extrajo un cuarto modelo, material, paquete ni árbol de assets.
Los nombres proxy/wall sólo justifican una muestra variada; no prueban su
geometría física. La inspección binaria y el consumer deciden esa clasificación.

## Contenedor observado y regiones opacas

Los tres comienzan con `CryTek\0\0`, word+8=`0xffff0000` y word+16=20.
El reader original `301dc740` confirma que admite las versiones `0x744/0x745`
y tipos de archivo `0xffff0000/0xffff0001`. Las tres muestras son del primer tipo.
El campo+12 distingue744/745. El constructor301ec270 identifica el objeto como
CReadOnlyChunkFile y coloca la vtable30299788; el PE original confirma
Read+0x20→301ec760. Este Read carga el archivo en un buffer propio y delega al
parser301ec3f0, que cierra el framing de tabla descrito a continuación.

| Muestra | Versión | Filas | Bytes por fila observados | Final de tabla |
| --- | --- | ---: | ---: | ---: |
| proxy_box | `0x744` | 14 | 16 | 248 |
| arena_proxy | `0x745` | 14 | 20 | 304 |
| arena_wall_a | `0x745` | 22 | 20 | 464 |

Se conservan todos los words de cada fila, límites y SHA de cada región.
El header ocupa20 bytes: magic[8], FileType u32 en+8, versión u32 en+12 y
offset de directorio i32 en+16. En ese offset lee un count u32 menor que0x2711
(máximo10.000), seguido de filas little endian: tipo u32, versiónRaw u32,
offset i32 e ID u32;745 añade tamaño i32. El lector guarda versiónRaw&0x7fffffff
y conserva su bit31 por separado. No se atribuye todavía semántica a ese flag.

En745 usa el tamaño explícito. En744 ordena primero por offset y calcula
tamaño=siguienteOffset-offset o fileBytes-offset para el último registro.
Ambas ramas verifican offset y tamaño no negativos, suma sin overflow y final
dentro del buffer. Por tanto el span744, incluido cualquier padding, sí es la
longitud que expone el reader nativo. El inventario conserva los words de
archivo y no imita el orden runtime de descriptores ni descarta padding.

Los comparadores pequeños se verificaron directamente en el PE:301e9990
compara offset+8 como i32 ascendente;301ec000 ordena finalmente por ID+0xc
como i32 ascendente. Ambos son MOV/CMP/SETL/RET de10 bytes, conservados en
`chunk-comparators-pe.v1.json`. Ghidra no los tenía definidos como funciones;
el intento de export separado falló por esa razón, sin modificar el índice.
No se afirma estabilidad de orden entre claves iguales ni se aceptan aliases
o solapamientos basándose sólo en las tres fixtures.

El parser también limita el rango count×stride de tabla con aritmética i32
comprobada. No exige que el directorio sea20 ni prueba que todos los rangos de
chunks sean mutuamente disjuntos. El consumidor301dc740 valida tipos/versiones;
los métodos exportados no comparan magic. Un decoder portable debe comprobar
header completo y límites antes de leer/allocar y declarar sus restricciones
adicionales como perfil propio, sin presentar entradas malformadas como paridad.

Hay una diferencia que impide descartar16 bytes globalmente: en 744 las14
regiones comienzan con los cuatro words de su fila; en 745 ocurre en13/14 y
21/22. La región de tipo `0xCCCC0013`, versión0, de ambos745 comienza directamente
con texto ASCII del archivo fuente `.max`. Los dos745 tienen además tres bytes
cero de padding tras la región `0xCCCC0018`. El JSON preserva ambas superficies,
incluidas las discrepancias frente a esa hipótesis de prefijo universal.

Tipos crudos presentes en todas las muestras:
`0xCCCC0013`, `0xCCCC000E`, `0xCCCC0014`, `0xCCCC0015`, `0xCCCC0017`,
cinco `0xCCCC0016`, `0xCCCC0018`, `0xCCCC0000`, `0xCCCC000B` y `0xAAFC0005`.
El wall tiene nueve registros `0xCCCC0014`; los otros, uno cada uno. Sus nombres
incluyen `proxy`, `arena_wall_a02` y otros, pero no se convierten por ello en
nueve subobjetos: hay una sola fila de tipo `0xCCCC000B` en cada archivo.

La región `0xCCCC0018`, versión `0x800`, mide244/17.449/28.905 bytes.
En las tres, word+16=204/17.409/28.865 y tamaño total=40+ese word.
El byte stream candidato desde+40 comienza con word1. El consumer físico
3514b340 ya confirma que ese1 es un guard de envoltura, **no el enum de forma**.

## Camino nativo confirmado

Autoridad: `cry3dengine_dedicate.dll`,3.164.672 bytes, base `0x30000000`, SHA
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`.
Cada export nuevo se verificó contra sus instrucciones, rangos de datos y
strings del PE original. No se ejecutó la DLL.

| VA / RVA | Papel y frontera |
| --- | --- |
| `30120e40` / `0x120e40` | `CObjManager::LoadStatObj`: normalización de ruta, caché, creación, selección opcional de subobjeto |
| `30032de0` / `0x32de0` | `CStatObj::LoadCGF`: llama reader301dc740 y construcción30030d90 |
| `301dc740` / `0x1dc740` | Valida header744/745 y tipo; secuencia de lectura/posprocesado de contenido |
| `301dbf30` / `0x1dbf30` | Recorre descriptores y despacha tipos de chunks |
| `30030d90` / `0x30d90` | `CStatObj::LoadFromContentCGF`: nodos, materiales, subobjetos y selección compilada/no compilada |
| `30047f40` / `0x47f40` | Camino físico compilado hacia IGeomManager y asociación al StatObj |
| `300332f0` / `0x332f0` | Carga de LODs; no se siguió como decoder físico |
| `301ec270` / `0x1ec270` | Constructor CReadOnlyChunkFile, header y vtable |
| `301ec760` / `0x1ec760` | Read de archivo completo, delega el framing |
| `301ec3f0` / `0x1ec3f0` | Header, count, strides, rangos y tamaños744/745 |

En `301dbf30`, el tipo `0xCCCC000B` alcanza301db9a0; `0xCCCC000C/0xCCCC0014`
alcanzan301d4290 y `0xCCCC0015` alcanza301ce520. No hay una rama directa de
`0xCCCC0018` en este primer recorrido. Falta seguir su resolución desde el
reader de nodo/mesh para vincular cada campo de archivo al runtime; la simple
coincidencia de IDs/tamaños no cierra esa relación.

`30030d90` selecciona el helper no compilado30049200 o compilado30047f40 mediante
el flag de contenido en+0x242, y considera también+0x243 y un flag de nodo+0x165.
Materiales y nodos no se reducen a un bbox de render: se consultan/cargan por
sus propias ramas. Hay manejo separado de `shadowproxy`, `$occlusion`,
`$aimpoint`, LODs y nodos con otras propiedades; sus nombres no autorizan
incorporarlos todos a la misma geometría física.

## Datos que consume la física compilada

`30047f40` exige CMesh en nodo+0x100 y revisa cuatro vectores de bytes en
nodo+0x128/+0x130/+0x138/+0x140. Para cada vector no vacío construye un
CMemStream. Prepara además:

- Puntero de índices desde CMesh+0x10, stride2.
- Puntero de posiciones desde CMesh+0x18, stride12.
- Una tabla de un byte por triángulo a partir de subsets runtime de0x40 bytes:
  primer índice+0x10, número de índices+0x14 y byte de material+0x20.

Entrega stream y esas superficies al virtual IGeomManager+0x80 en300482d9.
El resultado se asocia por300400d0 con tipos0x1000+i para i=0..3. No se descarta
el cuarto tipo sólo porque CBrush consulta explícitamente0x1000/1001/1002.
No se asignaron nombres funcionales a esos tipos o a sus flags por analogía.

La tabla RTTI original de Physics, IGeomManager vtable351f09e8, sitúa+0x80
en3514b340, dentro de sus27 slots conservadores. Physics dedicado tiene SHA
`b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20` y
base `0x35000000`. El significado de cada stream y cuándo el blob usa datos
internos o los externos requiere ese consumidor, no sólo la firma de llamada.

La investigación Physics coordinada exportó3514b340 con verificación del PE.
Si su configuración runtime en+0x1f0 es distinta de cero, retorna nulo. En el
camino con configuración cero, lee un u32 y exige1; consume después64 bytes
de metadata, de los que copia y transforma campos antes de delegar al virtual
IGeomManager+0x70. Este slot apunta a3514b070. No se atribuye un nombre al flag
de configuración ni se observa su estado en una Zone viva.

`physical-geometry-reader/sample-prefixes.v1.json` revalida los tres SHA de CGF
y conserva cada stream:204/17.409/28.865 bytes. Tras el prefijo4+64, el siguiente
u32 es0 en proxy_box y1 en arena_proxy/wall_a. El consumidor3514b070 ya está
cerrado: lee esa palabra y construye CBoxGeom para0 o CTriMesh para1, confirmado
también por sus tablas RTTI y virtuales Load. Por tanto la muestra pequeña usa
una caja y las dos de arena una malla triangular serializada. El prefijo
inicial1 sigue siendo sólo el guard de envoltura.

El Load de CTriMesh351d83b0 contiene alternativas para streams externos e
internos. Las dos muestras de arena tienen externalData=0; sus vértices,
índices y materiales se leen del propio blob físico, aunque el caller prepare
también buffers externos. El contrato no autoriza usar automáticamente los
streams visuales como colisión. El cierre de serializers de caja y árboles,
conteos y EOF de cada blob queda en el dossier coordinado
`physical-geometry-reader`: caja204/204 bytes y ambas mallas a EOF con COBBTree.
El árbol de la caja contiene la misma caja y field50=1. No se duplican sus
decoders aquí. Contrato: `Docs/ZoneGo/native-physical-geometry-reader.v1.md`;
vectores: `physical-geometry-reader/observed-geometry-vectors.v1.json`.

Esto tampoco sustituye el camino no compilado ya descrito en el backend:
300483b0 filtra subsets por0x1000/1001/1002, acepta0x1100 como alternativa de
0x1000, reconstruye índices y materiales por cara, y puede seleccionar
box/sphere/cylinder/capsule/mesh mediante propiedades textuales. No se mezclan
esos enums/propiedades con los words del stream compilado.

## Colocación y transformaciones

El consumer previo `CBrush::Physicalize`30111970 crea una entidad mediante
IPhysicalWorld+0xb0 con argumento1, guarda su puntero en brush+0x68, añade
geometrías por entidad+0x58 y configura parámetros por+0x38. Son slots y bits
observados; no se asigna una taxonomía externa a ese argumento1.

La matriz del brush se lee en estos offsets de runtime:

```text
3×3:  +0x70 +0x74 +0x78     traducción X: +0x7c
      +0x80 +0x84 +0x88                 Y: +0x8c
      +0x90 +0x94 +0x98                 Z: +0x9c
```

El código calcula normas y comprueba diferencias de escala, normaliza componentes,
llama300237e0 para la conversión de rotación y entrega escala/traducción/rotación
al objeto físico. El helper compilado también comprueba la matriz del nodo en
+0x98 y emite diagnóstico de escala no uniforme. No se implementó una
descomposición alternativa, ni se afirmó que cualquier shear o escala negativa
sea aceptable. Faltan el decoder de colocación/octree y la composición completa
de matrices de nodo/subobjeto y brush; no se aplican sumas ad hoc o dos veces.

## Los 13 assets existentes de donor 406

Se revalidaron los 13 SHA/tamaños del manifest previo sin copiar payloads:
big_object.dat, brush.dat, entities.xml, leveldata.xml, material_list.dat,
materials.dat, object.dat, statobjs.dat, terrain/cover.ctc,
terrain/heightmap.dat, vegetation.dat, visareas.dat y shaderslist.txt.

Observaciones acotadas de sus tablas:

- statobjs.dat:23 nombres en campos de256 bytes, además del count.
- materials.dat:25 nombres en campos de256 bytes.
- material_list.dat:50 entradas observadas de260 bytes, con word crudo y nombre.
- object.dat comienza con23 entradas de260 bytes cuyos nombres coinciden,
  en orden, con statobjs.dat; la tabla siguiente tiene25 nombres que coinciden
  con materials.dat, **no** con material_list.dat. Ambas tablas ocupan12.488 bytes;
  quedan32.192 bytes opacos con SHA registrado. El consumer30161ce0 confirma
  que los buffers de modelos/materiales que recibe usan stride0x104 y nombre+4,
  pero falta30164f60 para confirmar todo el framing de archivo.
- entities.xml contiene34 entidades Light y27 ParticleEffect, sin atributos
  que referencien CGF. CGFCount="74" se conserva como atributo crudo del root;
  no se usa como número de brushes, mallas o colisiones.

Los nombres de materiales no resuelven por sí solos surfaces, flags o mappings
por triángulo. Los nombres de modelos no resuelven sus instancias ni matrices.
Los demás archivos conservan su rol observado/pending del backend; no se
declaró decodificado brush.dat, vegetation, agujeros o registro de terreno.

## Cierre y siguientes consumidores exactos

**El contenedor raw744/745 ya tiene respaldo suficiente para un decoder
portable acotado**, que preserve chunks íntegros sin interpretar física. Esto
separa una entrega posible del importador de colisión completo aún pendiente.
Los archivos exactos para esa unidad son:

- `physical-assets/engine-exports/engine-a57a99fc07.json`: constructor301ec270.
- `physical-assets/engine-exports/engine-0e3fa7bf5f.json`: Read301ec760.
- `physical-assets/engine-exports/engine-d1cd102643.json`: parser301ec3f0.
- Sus respectivos `*-manifest.json` verifican los bytes contra el PE pinneado.
- `physical-assets/chunk-reader-slot-pe.v1.json` y
  `chunk-comparators-pe.v1.json`: vtable/slot y orden de tamaños/descriptores.
- `physical-assets/raw-inventory.json`:50 chunks en tres CGF, con rango/SHA,
  filas crudas y discrepancias de prefijo preservadas.
- Las fixtures están bajo `physical-assets/extracted/game/objects`, en las
  rutas de la tabla de procedencia. El lector reproducible de observaciones
  es `physical-assets/inventory-method.txt`; no es un decoder de producción.

Un perfil Go estricto puede imponer magic, máximo de bytes, tabla después del
header, IDs únicos o rechazo de solapamientos; debe distinguir esas políticas
de las comprobaciones efectivamente observadas en el consumidor. Ningún decoder
raw debe omitir16 bytes por todos los tipos ni interpretar versionRaw sin su
bit alto conservado. Por ahora no hay fixture con flag alto1 ni FileTypeFFFF0001.

Antes de un importador portable quedan, como mínimo:

1. Vincular nodo/mesh/chunks físicos al layout744/745 mediante301db9a0 y sus
   delegados; cerrar prefijos por tipo, propiedades, IDs y streams.
2. Integrar el cierre coordinado de los serializers geométricos concretos,
   incluidos datos externos, materiales, índices, árboles y ownership; el
   despacho3514b070 y los tipos de las tres muestras ya están identificados.
3. Resolver el framing de tablas por30164f60 y registros/transformaciones de
   octree por30228e90; separar colocación de modelo compartido y estado de instancia.
4. Conservar los tipos físicos y mappings de materiales sin reemplazarlos por
   todos los triángulos de render o un proxy fabricado desde su bbox.

El reader de física portable permanece `not_ready`; no hay asociación con NPC,
worker, waypoints o consultas físicas equivalentes. Esta celda y estas tres
muestras no son cobertura mundial ni prueba de coste/RAM de una Zone funcional.

## Reproducción y límites

Artefactos en `artifacts/zonego/native-navigation/physical-assets`: tres payloads,
`extraction-manifest.json`, `raw-inventory.json`, métodos de extracción/inventario
como texto, logs, exports nativos verificados y manifest final. Los scripts
existentes y Java permanecieron intactos; no se añadió un decoder de producción
con semántica aún abierta. No se crearon ni copiaron índices.

La extracción/inspección se ejecuta en Python Linux Docker sin red,
1 CPU/256 MiB, input y paquete RO. El wrapper existente de Engine sólo orquesta
su análisis en Linux Docker y verifica bytes del PE, reutilizando su índice
de 49.857.619 bytes read-only. Primero se coordinó exclusividad global; después
el coordinador autorizó hasta dos consultas de lectura sobre índices distintos,
con CPU2/RAM3GiB por consulta. Engine y Physics compartieron ese segundo perfil.
No hubo dos consultas sobre un mismo índice ni modificaciones del helper Java.

Inicio: 23:23:05 UTC; fin y hashes de fuentes/evidencias finales en el manifest.
No se modificaron Go/World/Java/scripts existentes, Git, DB, cliente o runtime.
