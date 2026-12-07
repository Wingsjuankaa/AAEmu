# Main_world: gramática archivada completa en Go

Incremento 54. Las 1.225 celdas primarias de `main_world` alcanzan EOF sin
segmentos opacos bajo el perfil **ArchivalVoxelSkipV5** y los tipos
1/2/6/9/11/13/14. Una comparación independiente Python→Go coincide en la
proyección completa de cada celda. Esto cierra la lectura de esas fuentes;
no cierra el manifiesto de Worlds soportados, la carga nativa activa, los
colliders ni la disponibilidad de una Zone.

## Alcance observado

| Medida | Resultado |
| --- | ---: |
| Celdas main completas en este perfil |1.225 de1.225 |
| Nodos fuente |8.967.912 |
| Registros |370.906 |
| Brush / vegetation / decal |244.297 /102.776 /13.930 |
| Water / road |8.390 /1.259 |
| Voxel / distance cloud |238 /16 |
| Claves CGF de brush distintas |5.300 |
| Bytes de payload aún opacos para framing |0 |

Los 238 voxels son versión5 y tienen el bit20h de cola: 57 contienen un bloque
y181 contienen dos, 419 bloques en total. Sus cabeceras fijas suman47.308.450B
y sus bloques opacos15.815.340B; los registros voxel completos suman63.127.370B.
Los 16 clouds añaden1.328B. Junto con56brushes adicionales recuperan exactamente
los63.136.090B que antes detenían el inventario. No se deduce una geometría o
una instancia admitida de esos conteos.

El censo Python conserva spans y SHA de cada cabecera/bloque sin guardar
payloads, grids o descompresiones. Se hicieron dos pases de415.807.123B, cada
uno por debajo del límite512MiB; el segundo completó metadata cloud. Todos los
MD5/SHA de celdas coinciden con el inventario anterior y el footer del paquete
permaneció estable. Los registros y fuentes originales no se reescribieron.

## Verificación Go sobre todas las celdas

`Scripts/RunAa10ZoneGoVoxelCloudProof.py` construye HEAD53 más cuatro overlays
explícitos. Usa Linux/Docker, UID65532, CPU2/RAM1GiB y un memfd sellado por
celda. Compara con un parser Python independiente:

- Header, tablas locales260, orden, offsets, límites de nodo y todos los campos
  expuestos de los siete tipos; puntos de water/road como words raw.
- SHA del cuerpo completo y cabecera densa, prefijo128 y todos los spans/SHA
  de bloques; header79 completo de cloud. No interpreta la densidad opaca.
- Las1.225 celdas pasan, sin diferencias ni gaps por índices de material.
  Sólo se conservan resúmenes/conteos y SHA de salida por celda; las
  proyecciones completas de main se descartan de RAM.

Dos muestras mínimas adicionales,016_019 y025_005, se ejecutan dos veces cada
una con salida byteexacta. Junto con main se leen416.770.892B, por debajo de
512MiB. El mayor JSON de una celda mide3.079.928B, por debajo del corte32MiB.
Se rechazan14 negativos CLI y27 falsificaciones del comparador; la mutación
de un byte opaco cambia los hashes sin fabricar otra interpretación.

El tiempo observado del pase Go de main fue19,853s. Cada celda se procesa y
descarta antes de la siguiente: **no es el arranque ni la RAM residente de un
worker con todo el mundo cargado**. Tampoco es una comparación con una Zone
nativa funcional. La lectura completa no se equipara a ahorro RAM medido.

## Representación y frontera de aceptación

El [lector Voxel/Cloud](compiled-voxel-cloud-references.v1.md) mantiene8B por
registro y un buffer privado compartido por celda. `RawBody` permite recorrer
bytes sin recalcular el extent variable por cada bloque; el iterador conserva
sólo cursor y propietario. No se copia la cabecera198.775B ni se expande un
array voxel. Las vistas temporales no son nuevas entradas del índice.

El perfil de archivo reproduce el avance de salto nativo v5 con longitudes
monotónicas no negativas. La equivalencia con todas las ramas activas sigue
**Unknown**: el parser nativo puede invocar postproceso antes de calcular el
tamaño runtime. Las rutas de versiones erróneas, alloc y mutaciones no se
convierten en una aprobación de carga por llegar a EOF en el archivo.

La física de voxel, materiales/surfaces, pose, bindings de los modelos, terreno,
filtros y AI permanecen fuera de esta entrega. No se anuncia `ZoneLoaded` ni
se sustituye el backend nativo. El índice global de vegetación sigue sin
resolver mediante el XML: no se introduce un join por ordinal.

Evidencia privada:

- `open-world-geometry-inventory/voxel-archive-v5/validation.json`, SHA
  `e0b9b9204357f887f10dd06b6eaf5153b93ce6a33b8094fbc551c3a4b01a5ca9`.
- `voxel-cloud-reference-proof/validation.json`, SHA
  `b3ff9e90e3fa386e6e73da70524e19095f4c4790db94626773256ed7eec236de`.
- `voxel-cloud-reference-proof/proof-latest.json`, SHA
  `3b58eb44fae3fefd960c9d2e43066f5409b842f9d1aa05991bd28dde6529d6ff`.

`Scripts/RunAa10ZoneGoVoxelCloudIntegrationProof.py` reproduce el build del
módulo y49 pruebas focalizadas sinSKIP, con los oráculos de geometría anteriores
y sin CGFs en el consumidor. Los fuzz de autor se reutilizan como evidencia;
registrar66targets no significa repetir66campañas ni aceptar el objetivo entero.
