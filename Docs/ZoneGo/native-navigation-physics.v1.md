# Suelo y passability nativos de WaypointHuman - AA10 r575 v1

Estado: consumer AI cerrado hasta las llamadas al backend fisico. No se implementa ni habilita gameplay, movimiento WaypointHuman o pathfinding completo.

## Identidad, alcance y evidencia

Target: `E:/AAEmu/rama_10/server/AAEmu`, rama `rama_10`; linaje y baseline del documento `native-navigation-rules.v1.md`, conservado sin cambios.
Inicio confirmado: 2026-12-06 22:41:58 UTC / 19:41:58 Chile.

Modulo: `cryaisystem_dedicate.dll` r575, PE x86-64, 2,160,640 bytes, SHA-256 `a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921`, base `0x31000000`. Cada VA y RVA de este documento es valida exclusivamente para ese SHA.

Evidencia nueva: `E:/AAEmu/rama_10/artifacts/zonego/native-navigation/physics`:

- `decompile-adb4bf9ff5.json`: suelo, passability y tres helpers; su manifest verifica los bytes de instrucciones, datos y strings.
- `decompile-c89eab38d1.json`: adaptador de ray query y caller WaypointHuman, con manifest.
- `original-data-ranges.v1.json`: bytes PE y float32 de defaults/constantes; distingue contenido inicial del archivo de valores observados en runtime.
- `physics-evidence.v1.json`: hashes de exports/herramientas y gates de procedencia.

Ghidra se ejecuto en Linux Docker, CPU 2, RAM 3 GiB, red deshabilitada, indice AI existente de 37,143,760 bytes read-only. No se ejecuto la DLL ni se copiaron clientes/runtimes completos. El wrapper se conservo intacto; sus exports nuevos se trasladaron al subdirectorio physics despues de completar y validar cada sesion. No hubo analisis simultaneos del indice.

Advertencia de lectura: Ghidra infiere varios prototipos incompletos. Las instrucciones Win64 muestran parametros float en XMM2/XMM3 que no aparecen correctamente en algunas llamadas decompiladas. Las formulas siguientes se contrastaron con instrucciones y constantes PE; no se infieren solamente del nombre de una variable.

## Contrato del caller WaypointHuman

`CWaypointHumanNavRegion::GetEnclosing`, VA `311b9a88`, RVA `1b9a88`, obtiene el bloque de propiedades:

- Con actor: actor+0xe8 -> vcall +0x40 -> resultado+0x1d8.
- Sin actor: bloque inicial en VA `311ff070`, RVA `1ff070`.

Consulta primero el suelo del punto solicitado mediante `3100e424`. En `311b9c35..311b9c64` queda fijado:

| Parametro de suelo | Valor/fuente |
|---|---|
| salida Vec3 | workspace del caller |
| entrada Vec3 | posicion solicitada |
| subida | 0.3, VA 311ed9a8, bytes 9a99993e |
| bajada | valor de VA 31200a5c; inicial PE 15.0, bytes 00007041 |
| radio del sondeo | propiedad +0x04 |
| mascara opaca | 0x10107 |

`311b9c64: e8bb47e5ff` llama al helper; AL==0 impide continuar GetEnclosing.

Al probar un nodo, arma dos registros de 16 bytes: XYZ mas byte de estado en offset12. El primero contiene el punto ya ajustado al suelo y estado1; el segundo contiene la posicion del nodo y estado0. En `311ba2e0: e88f1ee5ff` llama a `3100c174` con propiedades, esos dos registros y mascara0x10107. Por tanto la posicion inicial ya ajustada no se sondea otra vez en esta llamada; la del nodo si.

El caller carga un cuarto argumento float cero; el consumer passability inspeccionado no utiliza ese valor entrante. No se asigna un significado inventado a ese parametro.

## Propiedades y valores iniciales

Los nombres siguientes describen el uso aritmetico demostrado, no un schema de modelos aun no trazado:

| Offset del bloque | Uso confirmado | Float32 inicial sin actor |
|---:|---|---:|
| +0x00 | semiancho transversal, antes de restar epsilon | 0.25 |
| +0x04 | radio del sondeo de suelo | 0.06 |
| +0x08 | cota superior usada para la primitiva de paso | 1.8 |
| +0x0c | no leido por estos dos consumers | 0 |
| +0x10 | no leido por estos dos consumers | 0 |
| +0x14 | cota inferior usada para la primitiva de paso | 0.6 |

Son bytes iniciales de la seccion writable .data, no una captura de memoria de una Zone activa. No se hizo una auditoria exhaustiva de escrituras indirectas a esos globals. En particular, bajada15.0 en31200a5c y paso2.0 en311ff08c son iniciales PE; sus lecturas runtime estan confirmadas pero no se acredita su invariabilidad durante toda la sesion.

No se ha cerrado como datos de NPC/modelo/escala rellenan el bloque del actor en+0x1d8. No sustituirlo automaticamente por ModelRadius, CharacterRadius, escala o una capsula generica.

## Suelo: algoritmo confirmado

Helper VA `3100e424`, RVA `00e424`. Firma operacional comprobada:

`FindFloor(outXYZ, inXYZ, up, down, probeRadius, mask)`.

### Primera etapa: rayo vertical corto

Construye dos puntos con X/Y de entrada y Z=`z+probeRadius`, `z-probeRadius`. Llama a `3100dc78`, RVA `00dc78`, con outXYZ, esos extremos, mask y flags0x2000f.

El helper `3100dc78`:

1. Limpia un registro de hit de0x50 bytes.
2. Forma direction=end-start.
3. Llama al adaptador `3100d988`, RVA `00d988`, con receiver desde `global DAT_31209c98 +0x70`, origen, direccion, mask, flags, buffer hit, capacidad1 y argumentos restantes numericos/punteros nulos salvo etiqueta `RayWorldIntersection(AI)` y ultimo argumento4.
4. Acepta solamente resultado entero no-cero y distancia del hit>=0.
5. Copia XYZ del hit, offsets0x24/0x28/0x2c del registro, a outXYZ.

El adaptador empaqueta los argumentos y llama al metodo virtual del receiver en+0x150. No implementa el raycast dentro de este modulo. El prototipo decompilado lo muestra void, pero el caller consume EAX y el wrapper conserva el resultado de la llamada virtual.

Esta etapa usa un segmento vertical, no un area horizontal ni una muestra de heightmap. Si tiene exito, FindFloor retorna directamente el punto de impacto.

### Segunda etapa: barrido vertical por tramos

Si el rayo corto falla, conserva X/Y y construye la busqueda desde z+up hasta z-down.
Para down positivo observado:

`N = trunc(down / step) + 1`, con step leido de311ff08c, inicial2.0.

Con los valores observados: down15 -> N8; down5 -> N3. La longitud de cada tramo es `(up+down)/N`; no es necesariamente2.

Por cada tramo llama a `3100a9b4`, RVA `00a9b4`, con:

- salida de punto opcional nula;
- salida de distancia;
- extremos del tramo;
- probeRadius en XMM3;
- mask original;
- argumentos de exclusion nulos/0;
- flags0x2000f.

El helper arma un registro con centroXYZ+radio y delta=end-start, y llama al metodo virtual fisico+0x200 con ID primitivo4 y etiqueta `PrimitiveWorldIntersection(AI)`.
El ID4 y el contenido del registro son confirmados. Su identificador nominal y semantica exacta en el backend fisico requieren el consumer del receiver; por forma es candidato de esfera barrida, no una prueba de toda la politica de colision.

Solo acepta resultado float estrictamente>0; resultado0 no sirve como suelo en este camino. La constante comparada en311cedb0 es0.0, bytes00000000. En exito:

`out = (in.x, in.y, segmentStartZ - (returnedDistance + probeRadius))`.

Se detiene en el primer tramo aceptado. Si ningun tramo tiene exito, devuelve falso. No se anade un fallback a terrain/nearest-node.
La ruta de salida outXYZ no debe consumirse cuando el helper devuelve falso.

## Passability: ajuste de extremos y primitiva

Consumer VA `3100c174`, RVA `00c174`.

Cada extremo tiene XYZ+byte de estado. Si el byte es0, intenta FindFloor con up0.3, down5.0, probeRadius=propiedad+0x04 y mascara0x10107. Si falla cualquier ajuste, devuelve falso. Si el byte es distinto de0, usa la posicion recibida.

Sean A/B las posiciones finales. Calcula D2=dot(B-A,B-A).
Si D2<=0.001, devuelve verdadero sin ejecutar la interseccion final. Este umbral es de distancia al cuadrado, no una longitud0.001. Constante311cf558=0.001, bytes6f12833a.

Para D2>0.001:

`L=sqrt(D2)`, `dir=(B-A)/L`.

Forma side=normalize(dir x Up). Up inicial=(0,0,1), en311ff090. El normalizador3100d5e8 compara longitud al cuadrado con FLT_EPSILON, 1.1920928955078125e-7, bytes00000034 en311cf498; si es demasiado pequena, usa fallback(0,1,0) en311ff030. El tercer vector es side x dir.

Arma un registro geometrico de0x40 bytes:

| Offset | Contenido aritmetico confirmado |
|---:|---|
| +0x00..+0x20 | tres triples side, dir, side x dir |
| +0x24 | int1, marca de orientacion |
| +0x28/+0x2c | (A.x+B.x)/2, (A.y+B.y)/2 |
| +0x30 | (A.z+B.z)/2 + (upper+lower)/2 |
| +0x34 | props[0] - 0.0001 |
| +0x38 | L/2 |
| +0x3c | (upper-lower)/2 |

Upper=props+0x08; lower=props+0x14. Con bloque inicial sin actor: semiancho0.2499, semilargoL/2, semialtura0.6, centroZ=midZ+1.2. El registro corresponde geometricamente a una caja orientada a lo largo del segmento3D; la interpretacion precisa de layout/ID por el motor permanece vinculada al consumer fisico, no a un header externo.

Mantiene un objeto geometrico cacheado en CAISystem+0x98: si no existe, obtiene un gestor por virtual+0x48 y crea mediante virtual+0x38 con ID0 y el registro; luego actualiza el objeto por virtual+0xf0. Estos objetos no se identifican con una entidad de juego.

La consulta final a receiver+0x200 usa ID primitivo0, el registro, delta=(0,0,0), la mascara del llamador y flags3, mas un bloque de parametros inicializado localmente.
El resultado float<=0 significa passability verdadera; resultado>0 significa rechazo. No es un test de linea XY.

Witnesses: `3100c40e: f30f5c053e311c00` resta epsilon1e-4; `3100c670: 41ff9200020000` llama al motor; `3100c677: 0f2ff0` compara el resultado con cero.

## Filtros y parametros que se preservan sin inventar nombres

| Campo en el call path | Valor comprobado | Clausura pendiente |
|---|---:|---|
| mascara de entidades / grupos, nombre provisional | 0x10107 | nombres de bits y inclusion exacta en backend |
| flags del rayo y barrido de suelo | 0x2000f | significado de bits0,1,2,3,17 |
| ID primitivo de suelo fallback | 4 | enum/layout exactos en receiver |
| ID primitivo de paso final | 0 | enum/layout exactos en receiver |
| flags de interseccion de paso | 3 | significado de bits0/1 |
| desplazamiento de la primitiva de paso | Vec3(0,0,0) | semantica de overlap/sweep en receiver |
| capacidad de hits del rayo | 1 | orden/piercing/prioridad de contactos |

0x10107 contiene bits0,1,2,8,16. No se etiquetan automaticamente como static, rigid, terrain, water u otras clases por similitud con CryEngine de otra version. Tampoco se atribuyen reglas de agua, pendientes, actores vivos, triggers o modelos a esos bits sin recorrer el consumer exacto.

El bloque de parametros de la interseccion final incluye ceros, valores1, 1e-6,0.01745329238474369,100,1e10 y1e11, junto con flags byte/int y un puntero a almacenamiento local. Se conservan las instrucciones completas para recuperar sus offsets. La asignacion de nombres funcionales a esos campos esta pendiente del schema del backend; copiar sus bytes como una estructura portable no cierra ese contrato.

## Datos faltantes para Go y limites de la conclusion

Confirmado: el caller y sus dos etapas de suelo, la preparacion geometrica de paso, los valores iniciales, parametros numericos, retornos y vtable offsets de salida hacia fisica.

Pendiente:

1. Identidad SHA/vtables concretas del receiver fisico y consumers+0x150/+0x200: enum de primitivas, filtros, piercing, contacto inicial, margen y semantica del float retornado.
2. Formato/importacion del mundo fisico: terrain, modelos estaticos, subobjetos/materiales, transformaciones y geometria dinamica.
3. Procedencia y mutacion de propiedades reales de agente+0x1d8, incluida escala y cambios de estado.
4. Schema del registro de ray query y parametros de interseccion, incluidos campos de exclusion, prioridades y callbacks.
5. Estado de globals writable y del cache geometrico durante lifecycle real, sin atribuir a los bytes iniciales una observacion runtime.
6. Consumidores de ruta, coste, smoothing y transiciones: esta tarea no reconstruye el pathfinder.

No hay evidencia para reemplazar estas consultas con altura de terrain mas offset fijo, simple raycast2D o una aprobacion por distancia. Un port Go puede decodificar y validar datos; debe mantener WaypointHuman fuera de la cobertura transitable hasta cerrar esas dependencias o declarar una politica de laboratorio distinta.

## Validacion y cierre de esta frontera

Fin confirmado: 2026-12-06 22:47:41 UTC / 19:47:41 Chile.
Dos exports nuevos verificaron 7 funciones, 1,332 instrucciones / 5,736 bytes, 34 rangos de datos / 544 bytes y 12 strings / 902 bytes contra el PE fijado. Los rangos adicionales de defaults tambien se volvieron a comparar byte a byte con ese mismo SHA. Los hashes de las herramientas coinciden y el documento rules congelado conserva SHA `521b5d5f59bfb592d59c4dbaec8d4f92ef8d7976c60caff6131134366a5740af`.

Esta validacion acredita el analisis estatico y la procedencia; no prueba comportamiento en vivo del backend fisico. No hubo cambios de codigo, scripts, Git, runtime ni servicios.
