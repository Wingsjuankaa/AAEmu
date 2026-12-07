# Enlace nativo CGF Node → Mesh → stream físico

Este cierre demuestra referencias reales de tres CGF ya extraídos. Un stream
físico se selecciona mediante los IDs archivados del Mesh que referencia Node;
no por ser el primer chunk físico, llamarse proxy o contener triángulos visuales.
No demuestra registro de collider, colocación de mundo ni consultas físicas.

## Autoridad y exports

`cry3dengine_dedicate.dll`, 3.164.672 bytes, base 30000000, SHA-256
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`.
Se reutilizó su índice existente RO de 49.857.619 bytes en Linux Docker,
CPU 2/RAM 3GiB por consulta, sin ejecutar la DLL/importar/copiar índices.
Java quedó SHA `16ba11f9caabce20946ed1c62021d97cae0db3e567b408eb9991f52a177d4664`.

Exports propios copiados a `artifacts/zonego/native-navigation/cgf-physics-binding`:

| Clave | VA verificados | Función en la cadena |
| --- | --- | --- |
| engine-f0bce42e0d | 301db9a0,301d4290,301ce520 | Node, material por ID y export flags |
| engine-86a4a75c12 | 301d4f20,301d4340 | Mesh dispatch/cache y material-name800 |
| engine-ad6e0eefb8 | 301d3a30,301d4560 | Mesh 800 y material raíz/default |
| engine-48e4af37f8 | 301d1fd0,301d1b70,301cf8b0,301dd1e0 | copia de física, padres/matriz, subsets y nombres proxy |

Cada export tiene manifest con instrucciones/datos/strings cotejados contra el
PE original. El dispatcher301dbf30 y consumidores30030d90/30047f40 ya estaban
cerrados en `physical-assets/engine-exports` (7be99e3b25/d7e545185d).
No se interpreta aquí el batch auxiliar e8d62daf75:30225050 pertenece al frente
placements del coordinador,300d9960/300d9cfc al frente terreno del otro autor.
Se entregó completo con manifest verificado y se cedió Engine explícitamente.

## Referencia de Node al Mesh

301dbf30 despacha tipo CCCC000B a 301db9a0. El lector usa los datos del chunk;
en las tres muestras el Node es versión 823 y mide 220 bytes. Campos relevantes
desde el comienzo del chunk, incluido su header embebido:

| Offset | Campo usado | Destino/decisión |
| --- | --- | --- |
| 0x0c | ID archivado de Node | CNode+14c |
| 0x10..0x4f | nombre de 64 bytes | CNode+1c |
| 0x50 | Mesh chunkID i32 | CNode+154; si>0 busca ID por virtual reader+60 |
| 0x54 | ParentID i32 | CNode+150; enlace de padres posterior |
| 0x5c | material chunkID i32 | si>0 resuelve301d4290 y referencia CNode+118 |
| 0x64..0xa3 | matriz archivada4×4 | conversión a matriz local 3×4, abajo |
| 0xd8 | longitud i32 de propiedades | si>0 lee bytes desde0xdc |

Si el Mesh referenciado tiene tipo CCCC0000, llama 301d4f20. Ese helper reconoce
versión 800, marca Content+242=1 y delega 301d3a30. La versión 744 del Mesh tiene
otra ruta; no se mezcla con el Mesh 800 presente dentro de archivos CGF 744/745.
La versión del contenedor y la versión del chunk son campos diferentes.

Antes de cargar,301d4f20 busca otro Node con el mismo Mesh chunkID. Si existe,
pone su referencia en CNode+f8 y comparte CMesh+100, sin volver a copiar los
cuatro arrays físicos.30030d90 maneja después esos aliases mediante el StatObj
del Node propietario. Las tres muestras tienen un único Node: no hay fixture
de alias ni se declara cubierta su construcción runtime completa.

## Cuatro IDs físicos del Mesh 800

301d3a30 lee cuatro i32 consecutivos desde Mesh+6c. Para cada valor>0 llama
301d1fd0(loader,Node,slot,chunkID). Los valores<=0 no se consultan.

| Slot | Campo Mesh | Vector CNode | Registro posterior30047f40 |
| --- | --- | --- | --- |
| 0 | +0x6c | +0x128 | tipo 0x1000 |
| 1 | +0x70 | +0x130 | tipo 0x1001 |
| 2 | +0x74 | +0x138 | tipo 0x1002 |
| 3 | +0x78 | +0x140 | tipo 0x1003 |

301d1fd0 resuelve **ese ID** mediante reader+60. Exige datos no nulos y header
embebido tipo CCCC0018, versión 800. Lee dataSize i32 en+10 hexadecimal y exige
dataSize>0. Comprueba chunkSize>=40+dataSize, y copia exactamente dataSize bytes
desde chunk+28 hexadecimal (=40 decimal) al vector del slot correspondiente.
Los 20 bytes entre el tamaño y el comienzo del stream quedan opacos. Puede
quedar un sufijo del chunk tras ese stream: la comprobación nativa no exige
igualdad, aunque las tres muestras sí tienen chunkSize=40+dataSize.

Detalle de error relevante para un port: el helper redimensiona el vector antes
de verificar ese último rango y el loop Mesh ignora su retorno. Un consumidor
portable debe validar rangos antes de publicar y rechazar referencias inválidas
explícitamente; reproducir ese camino de datos incompletos no es un requisito.
La existencia de un chunk físico no referenciado tampoco lo convierte en slot.

30047f40 recorre esos vectores y los entrega a IGeomManager+80; se conserva la
identidad del slot. El tipo 0x1000+i no es el kind 0/1 de CBoxGeom/CTriMesh leído
dentro del stream ni un material. El perfil Physics 20/selector 0 de estas
muestras consume sus vértices/índices/materiales embebidos, como cierra el
dossier `native-physical-geometry-reader.v1.md`.

## Proxy y selección de consumidor

301dd1e0 busca substrings mediante `_strnicmp`.301db9a0 reconoce, sin importar
mayúsculas ASCII de estas muestras, PhysicsProxy, $collision o $physics_proxy.
Con coincidencia marca Node+18=2, Node+165=1 y Content+243=1. Un nombre que sólo
empieza por `$` también produce Node+18=2, pero no esas dos últimas marcas.
La palabra genérica `proxy` en un material o nombre no basta.

30030d90 considera Content+243 para seleccionar una rama específica de proxy;
en ella busca el primer Node con+165!=0 y Mesh no nulo. La rama sin esa marca
y las ramas de subobjetos tienen sus propias selecciones. Además el global
runtime DAT_302fa8d0+66c puede poner Content+242=0 y elegir física no compilada.
No se observó ese valor en una Zone viva. Este cierre identifica datos y gates;
no prueba qué opción estaba activa en ejecución ni autoriza recolectar todos
los chunks como colliders.

## Materiales y subsets: datos cerrados y frontera

301d4290 resuelve material por ID/cache. Para tipo CCCC0014 llama 301d4340,
que admite header800 y chunkSize<=424, con copia temporal rellenada a cero.
Lee flags en+10, nombre 128 en+18, word crudo en+98, submaterialCount en+9c y
sus IDs desde+a0. Recurre por cada ID admitido por su condición original.
El analizador de estas fixtures exige tamaño 424 y comprueba sus propios
límites/recursión: no se convierte el bucle nativo en un lector sin bounds.
Los flags/nombres no se promueven a materiales físicos/surfaces por analogía.

301ce520 interpreta ExportFlags tipo CCCC0015/version1: bit0→Content+240,
bit1→+244, bit2→+241.301d4560 configura material raíz/default y considera+240
para sobrescribir referencias del Node. Esto se conserva separado del flag de
Mesh compilado en+242 y del flag de proxy en+243.

Mesh 800 consulta subsets sólo si count(+20)>0 e ID(+24)>0.301cf8b0 exige
CCCC0017/800 y lee base records 36B desde+20, con count en+14. Copia a subsets
runtime stride0x40: firstIndex/raw+0→runtime+10; numIndices/+4→+14;
firstVertex/+8→+18; numVertices/+c→+1c; materialID/+10→+20. Los otros words
se conservan. Hay tails opcionales controlados por flags, ausentes en la
muestra wall. No se implementa aquí su transformación a geometría visual.

301d1b70 llama después301cf6c0 con CMesh y material. Este consumidor no se
siguió en esta unidad: flags finales de subsets y mapeo a surfaces/partFlags,
incluida la relación del material byte físico con material runtime, continúan
pendientes. **No se sustituye el material del blob por el MatID de un subset
visual ni por un nombre como proxy.** Tampoco se extrajeron nuevos .mtl.

## Matrices de Node y contexto de instancia

301db9a0 copia la matriz local a CNode+68. Su disposición3×4 se obtiene de
estos offsets de archivo, con multiplicación f32 por factor bits 3c23d70a
(aproximación f32 de 0.01) sólo en la traducción:

```text
[ +64  +74  +84  (+94 * factor) ]
[ +68  +78  +88  (+98 * factor) ]
[ +6c  +7c  +8c  (+9c * factor) ]
```

301d1b70 busca ParentID>0 entre los IDs de Node y guarda CNode+f0. Parte de la
matriz local y, al recorrer ancestros, compone sus matrices locales por la
izquierda; guarda el resultado en CNode+98. Los stores/instrucciones completos
están en el export. Un port que admita jerarquías deberá reproducir el orden
f32 y validar ciclos/padres/rangos; no basta resolver por posición de tabla.

En las tres fixtures ParentID=-1 y las matrices local/global son identidad,
con traducción+0. No se ejercita aritmética de ancestros ni una política FTZ/DAZ
mediante estas fixtures. La transformación de instancia CBrush es otra capa:
su colocación, registro y composición con subobjetos no se aplican aquí ni se
presuponen identidad porque el Node de estos modelos lo sea.

## Tres cadenas reales y límites del resultado

`analyze-bindings.py` corre en Python Linux Docker, CPU 1/RAM 256MiB, inputs RO,
sin extraer payloads. Verifica cada SHA/rango contra el inventario independiente,
resuelve los IDs y compara los streams elegidos con los vectores Physics ya
cerrados. Resultado `bindings.v1.json`:

| CGF | Node/name | Mesh ID | Physics IDs slots0..3 | Bytes stream | MaterialID/name |
| --- | --- | --- | --- | ---: | --- |
| proxy_box |15/Merged |14 |13,0,0,0 |204 |4/01 - Default |
| arena_proxy |15/arena_proxy |14 |13,0,0,0 |17.409 |4/arena_proxy |
| arena_wall_a |23/arena_wall_a |22 |21,0,0,0 |28.865 |4/arena_wall_a |

Tres CGF, tres Node y tres streams referenciados; ningún chunk físico
no referenciado en estas muestras. Los tres hashes de stream coinciden con
los vectores previos; no hubo extracción adicional ni copias de payloads.
Los primeros dos Mesh declaran 0 vértices/índices visuales, pero tienen física
no vacía. Wall declara 1121 vértices/2232 índices visuales, frente a 1309
vértices/124 triángulos en su stream físico. Son representaciones distintas.

Wall tiene ocho submateriales (IDs5..12), incluyendo un nombre proxy, y siete
subsets visuales con MatIDs 1,4,3,7,2,5,6. Los tres Node no coinciden con los
marcadores especiales de proxy. Los bytes de material de los dos streams
CTriMesh valen 0; esos hechos no cierran por sí solos su surface física.

Los ejemplos sintéticos del analizador comprueban referencias faltantes,
header físico incorrecto y dataSize fuera de rango. Se informan separados de
los conteos reales y no equivalen a validar geometría física sintética.

El contrato basta para un binder portable de un perfil explícito de estas
referencias, reutilizando el CGF inmutable y su stream delimitado. Quedan fuera
selección completa de StatObj multiNode/aliases/proxies, variantes Mesh antiguas,
endianness no observada, jerarquías no triviales, surfaces/partFlags y registro
de escena. No se modificaron Go/Java/índices/Git/runtime durante esta investigación.
Inicio 00:12:21 UTC del 2026-12-07; fin/hashes en `validation.json` de este dossier.
