# Contrato nativo de consultas físicas AA10, v1

Estado: reconstrucción estática acotada. No habilita suelo, tránsito WaypointHuman ni pathfinding en Go. Este cierre distingue el contrato de los consumidores de la matemática geométrica que todavía no se ha reproducido.

## Identidad y evidencia

Módulo leído: `cryphysics_dedicate.dll`, 2.192.384 bytes, SHA-256 `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`, ImageBase `0x35000000`. Las VA siguientes pertenecen exclusivamente a esa identidad; RVA = VA − ImageBase.

Evidencia en `E:/AAEmu/rama_10/artifacts/zonego/native-navigation/physics-query`:

| Export JSON | Funciones (VA) | Dependencia concreta |
| --- | --- | --- |
| `import-5577d84859.json` | 351aa730, 350964f0 | Dos entradas solicitadas inicialmente |
| `view-d792158843.json` | 35093100, 351ac640 | Virtual +208 del wrapper; callback de la enumeración del rayo |
| `view-c0e30fadcb.json` | 35151f20, 351abc10 | Virtual +50 de caja/esfera; reducción de contactos de rayo |
| `view-63ab9f40cf.json` | 3514fd70, 350961e0 | Delegación de Intersect; copia de parámetros de intersección |
| `view-6cdb308ba8.json` | 351a9ba0, 35084680 | Camino especial bit8 del rayo; enumeración de entidades para primitivas |

Cada export conserva instrucciones, bytes, pseudocódigo, llamadas y rangos referenciados, acompañado por `*-manifest.json` y logs. El verificador contrasta cada instrucción y cada rango de datos exportado con el PE montado de sólo lectura. `shape-dispatch-pe.v1.json` conserva punteros y RTTI adicionales leídos directamente del mismo PE. `query-contract-evidence.v1.json` resume identidades, métricas, contratos y anclas de instrucciones; no reemplaza los exports.

Se importó ese módulo una sola vez a un proyecto propio, `physics-project/ZoneGoPhysics`; tamaño total observado 31.573.238 bytes, por debajo de 256 MiB. Las cuatro consultas posteriores abrieron ese índice de sólo lectura, sin reimportar ni copiar otros índices. Docker Linux: CPU2, RAM3GiB, sin red; ninguna DLL del juego ejecutada y ninguna copia completa de cliente/runtime.

El primer import terminó antes de la revisión del wrapper: su manifiesto conserva honestamente el Python inicialmente usado y el hash CRLF del Java de ese momento. `wrapper-revision-2.json` registra la revisión posterior, sin import activo; `import-5577d84859-pinned-python-verification.json` vuelve a verificar sus bytes con la imagen fijada. El wrapper actual fija el ID inmutable local `sha256:67fd5f7b4b120eaa3308775fe87aff98a2492287576bd6656ef785d54a1b5605` (Python3.13 Alpine), y permite importar el validador de selectores sin asumir las rutas del entorno.

El helper compartido conserva las interfaces anteriores. `shared-helper-legacy-regression.v1.json` demuestra instrucciones, datos referenciados y pseudocódigo idénticos frente a las aceptaciones previas de AI (310430d0/31091200), 3dEngine (300add60/300b73a0) y x2game (3933ed40/393654b0), mediante exports nuevos y sin sobrescribir los de aceptación. Hash actual Java: `16ba11f9caabce20946ed1c62021d97cae0db3e567b408eb9991f52a177d4664`. Pruebas de sintaxis, seis selecciones inválidas e import shallow del validador constan en `wrapper-contract-checks.v1.json`.

## Receiver e interfaz ya demostrados

El documento congelado `navigation-physics-backend.v1.md` conserva la cadena AI Env+70 → CSystem+C0 → factory dedicada → CPhysicalWorld. Su vtable primaria `351f0af8`, con IPhysicalWorld en offset0, contiene:

| Slot de IPhysicalWorld | Función | RVA |
| --- | --- | --- |
| +150 | 351aa730, RayWorldIntersection | 001aa730 |
| +160 | 351a9ba0, camino especial del rayo | 001a9ba0 |
| +200 | 350964f0, empaquetador PrimitiveWorldIntersection | 000964f0 |
| +208 | 35093100, cuerpo de la consulta de primitivas | 00093100 |

Los nombres RayWorldIntersection/PrimitiveWorldIntersection tienen soporte en los consumidores y literales nativos; no se asignaron los números mediante headers de otra versión de CryEngine. La variante local modificada de crysystem.dll y su contraste por rango con backup quedan delimitados en el documento anterior; esta investigación no cambia esa DLL ni eleva la procedencia del backup.

## Rayo: estructura, filtros y resultado

En `351aa730` la petición usa originXYZ+18/+1c/+20, deltaXYZ+24/+28/+2c, entityMask+30, rayFlags+34, hitsPtr+38, capacidad+40, puntero opcional de cache+48, nSkip+50 y skipList+58. El cuarto argumento externo distingue caminos de bloqueo/buffers; AI pasa4. No se deduce de ese número el hilo real de ejecución.

Delta de longitud cuadrada <=0, o world+318 nulo, retorna0 antes de la consulta. RayFlags bit0x800 toma la rama de encolado, copia una petición con ese bit borrado y retorna1 como estado de cola. El rayo de suelo AI usa flags0x2000f, de modo que sigue el camino síncrono. No interpretar el retorno de la rama de cola como un impacto.

Los registros de hit tienen stride0x50; antes de buscar se siembra distancia float1e10 y se limpia el puntero collider. `351ac640` selecciona clases de entidad usando el índice de tres bits de la celda y entityMask, evita marcas de entidades omitidas y consulta piezas transformadas de la entidad. Para cada pieza en `entity+118 + partIndex*0x88`, flags de pieza están en +50. Se exige:

```text
(partFlags & requireAll) == requireAll
(partFlags & requireAny) != 0
```

El estado del rayo se ubica desde local_2b8 del caller: +110=local_1a8=requireAll, +114=local_1a4=requireAny. Su construcción nativa es:

- requireAll = rayFlags >>16; si es0 se sustituye por0x8000.
- Si rayFlags&0x40, requireAll |=1.
- Si rayFlags&0x400 está ausente, requireAny=0xfdff.
- Si está presente, requireAny=requireAll y requireAll=0.
- El callback de reducción recibe rayFlags^0x200; esta operación no cambia el nibble bajo ni los bits0x80/0x100/0x1000 aquí discutidos.

Para flags AI0x2000f: requireAll=2 y requireAny=0xfdff. Por tanto, en este camino de piezas basta/exige el bit0x2; 0xfdff también contiene ese bit. Es una operación sobre flags de pieza nativos, sin nombre de enum extrapolado.

`351abc10` recorre contactos stride0x88 y sólo admite una distancia double estrictamente menor que la distancia float retenida. Calcula dot(normal, dirección transformada); flags0x80 y0x100 activan dos descartes por signo distintos. Ambos están ausentes en AI0x2000f.

El mismo reducer transforma el ID de material mediante35037930 y lee `world+4968 + (mappedMaterial&0x1ff)*4`, cuyo nibble bajo compara con rayFlags&0xf. El bit0x1000 puede alterar ese umbral según flags de pieza. Para AI0x2000f el umbral es15 y bit0x1000 está ausente: el nibble de material siempre queda <=15 y no entra en la rama pierceable de este reducer. No hace falta inventar una regla de permeabilidad por material para este caso concreto; la tabla todavía participa en IDs/resultados y no queda decodificada completa.

Al final de `351aa730`, distancia del primer hit <=float1e9 cuenta como hit. Si no lo es, escribe distancia−1 y punto origin+delta, y el primer hit no cuenta. Capacidad AI=1 elimina la utilidad de las ramas de ordenación/copia de impactos extra; el resultado entero expresa cuántos hits se conservaron en el camino síncrono. El consumidor AI sólo utiliza el punto cuando obtiene un hit. Los campos puntoXYZ son +24/+28/+2c, normalXYZ+30/+34/+38 y colliderPtr+8.

## Camino especial bit8 y broadphase de primitivas

AI entityMask0x10107 incluye bit8. En el rayo, si world+620[slot] existe, se llama351a9ba0 antes de enumerar entidades normales; éste consulta la geometría referida por la primera pieza de esa entidad y puede acortar delta al punto alcanzado. Un contacto con ID signed en +34 negativo se descarta salvo flags&0x20; AI0x2000f carece de0x20.

Su callee35156e20 aparece exactamente como slot+50 de vtable351f2148. RTTI COL351f5888 (offset0) apunta al descriptor35209878 `.?AVCHeightfield@@`; bytes/punteros están conservados en `shape-dispatch-pe.v1.json`. Esto reconoce la clase de la rutina compilada. No observa una instancia runtime ni demuestra por sí solo qué archivo del mundo construyó la instancia particular world+620.

La consulta de primitivas llama35084680 con bbox barrido y entityMask cuando no recibe una lista explícita negativa. Este enumerador exige los índices de mundo +3d0/+318 disponibles, usa clases de celda por bits0..7, evita entidades marcadas/omitidas y realiza el filtrado geométrico de cajas. Además, para entityMask&0x10000, en la rama ordinaria exige que alguna pieza de la entidad tenga `partFlags &0xffb !=0`; no basta sólo el filtro final de Intersect. También añade la entidad especial world+620 si bit8 está activo. Se conservan sus ramas de cache, sustitución de entidad y bookkeeping; no se afirma que entityMask tenga idéntico significado en todos los consumidores.

Para AI no hay una lista arbitraria de piezas archivadas que reemplace estos índices: hacen falta entidades físicas, piezas y geometrías asociadas, flags, transformaciones y la instancia especial además del terreno visual. Los nombres de clase e índices de los chunks del cliente no satisfacen solos este contrato.

## Primitivas: empaquetado y filtros distintos de rayFlags

`350964f0` inicializa a cero una petición de0x60 bytes y llama IPhysicalWorld+208 con el literal PrimitiveWorldIntersection. Layout demostrado por stores y sus lecturas en35093100:

| Offset | Dato |
| --- | --- |
| +00/+08 | argumento opcional y entero asociado |
| +18 | primitiveID |
| +20 | puntero a los datos de la primitiva |
| +28/+2c/+30 | deltaXYZ |
| +34 | entityMask |
| +38 | puntero opcional de salida de contactos |
| +40 | requireAll de flags de pieza |
| +44 | requireAny de flags de pieza |
| +48 | parámetros de intersección opcionales |
| +50/+58 | cantidad/lista de entidades a omitir o lista explícita según signo |

**No son rayFlags** los valores en +40/+44. El bit0x800 que selecciona cola en35093100 se consulta en entityMask+34; AI0x10107 no lo tiene.

35093100 reconoce primitiveID0 (CBoxGeom),4 (CSphereGeom),5 (CCylinderGeom),6 (CCapsuleGeom). Para0 extrae el centro en primitive+28; para4/5/6 toma centroXYZ al principio. Lo pone temporalmente a cero al preparar la geometría local y restaura los datos del caller. Calcula bbox y envolvente con delta antes de obtener candidatos. No se cambia la identidad de los IDs mediante analogía con otro motor.

El bucle de piezas de35093100 aplica literalmente las dos operaciones requireAll/requireAny anteriores a partFlags+50. Para los consumidores AI ya exportados:

| Consumidor AI | primitiveID | delta | entityMask | requireAll | requireAny | params |
| --- | --- | --- | --- | --- | --- | --- |
| Fallback de suelo por esfera,3100a9b4 | 4 | tramo de descenso | 10107 | 0 | 2000f | null |
| Caja final passability,3100c174 | 0 | 0,0,0 | 10107 | 0 | 3 | bloque local |

Por ello el0x2000f de la esfera es una máscara OR de flags de pieza, mientras el0x2000f del rayo participa en umbral de materiales, flags de raycast y construcción de las dos máscaras. Tratarlos como un enum compartido alteraría el contrato.

Las dos vtables de consulta tienen el mismo slot+50=35151f20: caja351ef8a8 → puntero en351ef8f8, esfera351ee968 → puntero en351ee9b8, bytes little endian `201f153500000000`. Esa función selecciona3514fd70 si la geometría del otro lado devuelve0 por virtual+178; en el otro camino consulta primitivas/árboles y tablas de dispatch nativas. Se conservaron ambos cuerpos, pero no se eleva a equivalencia un kernel genérico externo.

## Resultado, contacto inicial y límites de lo demostrado

Aunque el decompilador asigna void a35093100/350964f0, la ABI está demostrada por instrucciones y consumidor:35094c43 hace CVTSD2SS XMM6,XMM0 y35094d49 MOVAPS XMM0,XMM6 antes de RET; el wrapper conserva XMM0 y AI lo compara como float. No es un booleano universal.

Sin params explícitos y con delta no nulo,35093100 configura un barrido, siembra el acumulador double en1e10 y conserva el contacto de menor double `t` estrictamente menor. Al retornar, si el acumulador >=double1e10 lo sustituye por0, luego convierte a float. Sin params y delta cero selecciona la modalidad de primera intersección.

Para la caja AI,350961e0 copia el bloque del caller (no es una selección de defaults del motor). El caller3100c174 pone params+62=1, además de otros bytes/campos conservados en el export AI.35093100 usa ese byte para la salida temprana: después de un Intersect que devuelve contactos aceptados, escribe acumulador=double1 y finaliza. Si no encuentra contactos mantiene0. Por tanto esa consulta concreta responde presencia de contacto; el caller3100c174 permite el tramo sólo cuando resultado<=0. La distancia de penetración no tiene que ser positiva para activar la presencia si Intersect ya informó un contacto.

El fallback de esfera del suelo acepta solamente retorno float>0. Un contacto cuyo `t` final devuelto sea0 no valida suelo; no-hit también retorna0. Esto cierra la decisión del consumidor, **no** la clasificación geométrica de contacto inicial. No está demostrado aquí que toda penetración, tangencia, cara trasera, origen dentro de malla o figura degenerada produzca un valor concreto. Tampoco se ejecutó código del juego para medirlo.

35151f20/3514fd70 contienen dispatch por tipos, árboles y generación/reducción de contactos. Faltan los kernels específicos y los datos concretos de las geometrías del mundo para fijar las fronteras de tangencia y penetración, tolerancias, caras/materiales negativos, geometrías compiladas y posibles fallos/capacidades de buffers. Convertir sólo la comparación final en un test geométrico inventado no completa ese contrato.

## Consumidores siguientes necesarios

1. Vincular los registros de mundo/CGF/compiled physics a las entidades y piezas: geometría, transformaciones, partFlags, material IDs, clasificación de entidad e instancia CHeightfield. El inventario de assets es evidencia de entrada, todavía no este enlace.
2. Elegir tipos realmente presentes en esas geometrías y seguir sólo sus kernels/árboles concretos para rayos y caja/esfera; conservar las tablas de dispatch que deciden qué implementación se llama.
3. Extraer vectores estáticos de contrato para fronteras IEEE/tangencia/contacto inicial y contrastarlos con los kernels reconstruidos; no usar un motor genérico como oráculo sin demostrar equivalencia.
4. Mantener el perfil Go sin consultas WaypointHuman habilitadas hasta satisfacer esas dependencias y las propiedades del agente ya identificadas como frontera independiente.

No hay cambio en Go, World, AI scripts, servicios o runtime por esta investigación. No se prometen equivalencia ni ahorro. El registro horario usa clock__curr_time; último control de consulta conservado:2026-12-06 23:27:53 UTC. La hora de cierre documental y sus hashes quedan en el manifiesto final.

## Incremento101: gates del ray de skills, flags0x2048f

El componente `skill_ray_gates_ieee_lab.go` porta dos gates de los exports
anteriores, revalidados contra el mismo PE Physics:351aa730 (1168 instrucciones,
5340B) y351abc10 (459 instrucciones,1930B). No se abrió otra consulta Ghidra ni
se ejecutó una DLL. Evidencia privada en
`npc-minimal-integrated-scene/detection-consumer-frontier/ai-skill-lists-101/ray-part-and-facing-pe.v1.json`.

`DecodeRayPartMasksLab` conserva la construcción entera y `Matches` recibe
flags actuales explícitos. Para0x2048f, bit400 está presente: requireAll=0,
requireAny=2. El rayo de suelo0x2000f conserva requireAll=2/requireAny=fdff;
ambos exigen bit2 para estas consultas concretas. El decoder conserva también
las otras ramas originales; no asigna clases, máscaras de entidad o estados de
registro a una pieza por su slot archivado.

`EvaluateSkillRayGatesIEEELab` exige exactamente0x2048f y flags actuales conocidos.
Comprueba contacto double estrictamente menor que distancia retenida float.
Sólo después calcula f32(dY*nY+dX*nX), suma f32(dZ*nZ) y multiplica f32 por128.
El resultado<=0 supera orientación; igualdad de distancias rechaza. El perfil
finito RNE rechaza inputs/intermedios no finitos ejecutados y conserva rechazos
tempranos sin inspeccionar datos que el original no consume en esa rama.

Las distancias/normal/dirección son inputs del reductor nativo, no la fracción o
normal World del scanner archivado. `PassesPartAndFacing` no es un hit, un miss
ni permiso de skill. Siguen pendientes registro/clase/skip de entidad, productor
de flags finales, construcción del contacto, materiales y vínculo a las vidas
actuales. No se conecta un resultado condicionado como ray World conocido.

Pasaron cinco tests nuevos: todas las low words de flags con ruido alto,
ALL frente a ANY, distancia double adyacente a igualdad float, caras/ceros,
orden f32 y barreras frente a FMA, errores y rechazos tempranos. El runner
habitual pasó301 tests más vet; no incluye estos cinco focales, ejecutados
aparte sobre los mismos370 inputs. No se repitieron campañas fuzz ni App/H5
sin cambios en sus fuentes. El ELF nuevo se registra por separado, sin afirmar
identidad con el anterior. La aceptación física de la escena sigue abierta.

## Incremento192: barrido vertical de la cápsula de spawn

La rama móvil de3514fd70 entra por el byte+60 y llama3514e580;3514dfd0
corresponde al recorrido sin barrido. Se reutilizaron los índices existentes
en Docker, sin ejecutar DLL ni crear otro harness. Todos los exports nuevos
y reutilizados se volvieron a verificar contra el mismo PE Physics r575.
Contrato y referencias exactas: detection-consumer-frontier/area-capsule-sweep-192/
native-sweep-contract.v1.json.

Se portó35175490, esfera/triángulo: caras, tres vértices y tres aristas,
discriminantes double, selecciones por bits f32 y códigos de feature originales.
El campo mode+24 es un mínimo retenido; se elige la mayor despenetración.
La normal del leaf queda sin normalizar. El perfil finito/RNE y sus errores
son restricciones de laboratorio; no acreditan MXCSR retail.

351767c0 llama primero351716d0 con feature0x43 y después a las esferas de ambos
extremos. Para el eje exacto(0,0,1) y dirección paralela, los denominadores de
los dos grupos iniciales del cilindro son+0; sus primeros tests de signo no
pueden seleccionar contacto.0x43 evita el bloque restante en35171f7b..351744fe.
Se conservaron las instrucciones ADD/LEA/XOR/SAR/NEG/XOR/TEST/JZ, incluido NEG,
y una prueba evalúa los gates fuente con ambos signos de cero y varias escalas.
La especialización ejecuta las dos esferas en orden, con el blend f64→f32 del
mínimo y features0x41/0x42. No autoriza ejes inclinados ni traslación oblicua.
351769e0 aporta la inversión de dirección, punto, normal y orden de features.

La preparación ya sigue3514efb0: origen común en la posición de la pieza mesh,
resta double→f32 antes del desplazamiento de la cápsula.35141cc0 distingue el
puntero de geometría del de árbol. CSingleBoxTree+ b8 llama351adf00 y luego
geometry+1c0; no es Geometry+ b8.351423d0/351420d0 preparan la cápsula con su
frame propio;351c3c60/351c27a0 preparan finalmente triángulos y normales en el
marco común. Los valores relativos temporales del filtro no son su salida final.
El código reutiliza PhysicalFrameContactToWorldIEEELab y no duplica vertices.

3514e580 exige dot(normal cruda,dirección de barrido)>0, despenetración<=longitud
y viaje=longitud−despenetración estrictamente menor que el double retenido.
35093100 convierte el viaje final a f32 antes de3933f340. No comparar directamente
la despenetración double con1m: un viaje redondeado a499 hace que el consumidor
rechace, incluso si la despenetración era ligeramente inferior a1.

El test entre entity y geometry enlaza la cápsula leída del catálogo de fixture,
la petición existente, preparación, leaf, reducción y consumidor original:
con un conjunto sintético completo de un triángulo, rechaza obstáculo alto,
ajusta una subida inferior a1m, conservaZ sin contacto y respeta el umbral
redondeado. Pasaron build/pruebas del módulo y vet de entity/geometría en Linux.
No se conecta una consulta desconocida como Clear ni se cambia una vida World.

La consulta sobre las rocas originales1497/1498 sigue pendiente: faltan su
vínculo de frame/CGF, selección de entidades y flags de pieza para máscara5,
materiales, condiciones de ocupación/CVar y cierre completo de la consulta.
Los ejes fuera del perfil se rechazan. La imagen192 es sólo fuente de laboratorio;
última integración/medición World válida187, actores nuevos0 y ZG-008 pendiente.

## Incremento193: contacto de spawn con las dos rocas originales

El focal `TestOriginalSpawnCapsuleRetailRockPairSourceLab` enlaza la celda014014
completa, sus registros1497/1498, tabla de modelo64/material49, CGF y único stream
físico Node34/Mesh33/chunk32/slot0:686vértices y1182triángulos compartidos.
Las cuatro familias de pose consideradas coinciden exactamente, bit a bit, con
el frameGo de cada roca. No se seleccionó un promedio ni una variante arbitraria.
La cápsula de7648 procede del catálogo Actor77/stance1626; la altura conserva el
perfil explícito189 y las sumas f32 separadas. La instalación global del terreno
Native permanece pendiente.

El MTL original b22a6a122d88d47217f438a989ccfb69f0b9cefe9dc270671c16c903f73ff503
contiene tres entradas `mat_rock`; su XML de surfaces es el ya aceptado.
Los lectores existentes verifican TypeFlags0/PhysicsFlags3, efectos de mesh0 y
BreakableIndex−1. La proyección fresca de flags, en ambas ramas de breakage y
con Model400 despejado/puesto, conserva requireAny3. Es una proyección fuente
condicional; no una observación de los flags actuales de una entidad Native.

| Registro | Ajuste previo condicional | Viaje final f32 | Consumidor de altura si el contacto es elegible |
|---|---:|---:|---|
|1497|0m|499.20328|Ajusta menos de1m|
|1497|1m|Sin contacto en esta roca|No demuestra Clear de World|
|1498|0m|497.09985|Rechaza; subida aproximada2.90m|
|1498|1m|498.09985|Rechaza; subida aproximada1.90m|

La regresión exige estos resultados, identidad de fuente y unión real de frames;
no acepta sólo imprimir contactos. Se reutilizan preparación, leaf, reducción y
consumidor192 sin cambiar producción. Pasaron el focal con fuentes reales, las
pruebas de entity/geometría y vet de entity en Docker. Los533inputs previos de
build coinciden; no se reconstruyó una imagen de producción sin cambios.
Evidencia: detection-consumer-frontier/area-rock-spawn-contact-193/
{real-rock-pair-report.v4.json,source-reuse-validation.v1.json,component-acceptance.v1.json}.

Faltan selección/admisión de entidades para máscara5, ocupación/CVar, la
condición que invoca el barrido y reintento original antes de World4904.
Las máscaras8/13 de ocupación conservan su valor literal: no se atribuye todavía
una clase por analogía. No se elimina el primer punto ni se sustituye el hit3D
por un AABB. Última integración World187; actores nuevos0, ZG-008 pendiente.

## Incremento194: clase de brush, ocupación y reintento físico

La cadena original ya está cerrada para una instalación fresca exitosa:
30111970 llama World+b0 con kind1; el slot351f0ba8 lleva a350966c0, que delega
+a8→35082f00. La primera entrada de su tabla35083800 apunta a35082f47 y llama
CPhysicalEntity35071d30. Éste escribe class0 en+47.35080a00 copia sus tres bits
bajos al registro espacial;35084680 prueba `mask & (1 << (classByte &7))`.
El nuevo helper numérico conserva sólo ese predicado, con los demás gates visibles.
Así, el brush fresco entra en5/13/10107 y queda fuera de8. Kind1 no es class1;
el bit8 especial de World+620 vale100h, distinto de la máscara literal8.
No se observa ni certifica el estado final de una entidad Native viva.

OriginalSpawnOccupancyQueryLab prepara39347670 con el offset del collider,
delta cero, máscara8 cuando la lectura de CVar es no cero,13 cuando es cero y
requireAny3. Su consumidor físico exige resultado conocido y suma exactamente
f32+1 sólo cuando el resultado es positivo. No usa esa distancia como altura,
ni reutiliza+500 del barrido de área. No decide los prechecks de actores ni la
admisión final. Las dos lecturas de CVar —ocupación y posterior condición de
área— siguen siendo puntos distintos; no se inventa su valor actual.

39347a00 sólo consulta ocupación si byte158 del spawner y field4e0 del parámetro
recibido son cero. Tras aceptación, una nueva lectura CVar no cero y kind1
activan3933f340.39348a40 valida antes de emitir. Si falla,39348af0 fija1000ms y
no incrementa los contadores de población/miembro/triángulo; el siguiente intento
vuelve a elegir. El bucle previo de varios puntos comprueba separación y no
sustituye ese reintento de física.

La regresión real193 ahora enlaza el consumidor de ocupación con sus dos
resultados físicos explícitamente condicionales, el contacto original1498,
el rechazo de altura y Controller.RetryShort existente: nada reservado, trabajo
retenido, no listo a999ms y nuevo token al mismo trabajo a1000ms. No ejecuta
World ni elige un punto alternativo. Pasaron los tres focales, vet y build/tests
del módulo en Docker con fuentes congeladas. La imagen194 es de fuente;
última integración World187, actores nuevos0, Native comparable/ZG-008 pendientes.

Evidencia: detection-consumer-frontier/spawn-selection-retry-194/
{native-selection-retry-contract.v1.json,source-spawn-selection-report.v1.json,image/image-manifest.json}.
Siguiente trabajo: conectar la validación de candidatos al sampler antes de
Rearm, cerrar los prechecks de actores/condiciones con sus fuentes y conservar
consumo RNG y contadores al rechazar, antes de ampliar4904 en World.

## Incremento195: del contacto fuente al rechazo en PopulationRuntime

La validación solo se instala antes de Start y antes de reservar slots o emitir
Rearm. Un rechazo conocido conserva el RNG consumido y libera las cuentas
provisionales del sampler; el planificador existente espera1000ms. Un resultado
incompleto aborta el flujo con error, sin dejar el controlador InFlight. Sólo se
aceptan ajustes finitos de posición; el tipo de callback no permite cambiar la
identidad del Spawn. Grupos quedan fuera hasta su consumer propio.

El focal original193/194 ya usa el npc_spawners.g completo autenticado y el
runtime de población real, activando únicamente4904 dentro de su alcance de
prueba. Comprueba el primer punto contra el witness1498, mantiene cero requests
y generaciones de actor consumidas, respeta999/1000ms y compara el remuestreo
con un sampler independiente de la misma fuente. Como el segundo punto aún no
tiene respuesta calificada, devuelve error y Stop limpia sin emitir a World.
Las dos ramas de ocupación siguen siendo explícitamente condicionales.

No se sustituyen los prechecks de actores cercanos por una lista vacía ni se
acredita admisión completa. El próximo contrato necesario es39347670/39325250
y su consulta de pares, delegado mediante el protocolo REA vigente. Las pruebas
focales, módulo y vet pasaron en Docker. Última integración World187.

## Incremento198: primer contrato REA consumido en Go

REA-001/revisión2 se contrastó contra las instrucciones de39347670/39325250 y
las cuatro constantes del PE exacto. Se portaron el radio literal, los límites
inclusivos XY y el predicado estrictoXYZ sobre posiciones cacheadas. No se abrió
otra consulta nativa ni se implementó un índice paralelo.

El radio parte de h+offset+r con operaciones f32 separadas y abs mediante
conversión f64/máscara de signo/retorno f32. Para7648 da2m; la consulta usa el
candidato original, no el centro elevado de la cápsula. No simplificar a min/max:
casos finitos de cancelación dan radios0.1/4/1 donde esa sustitución daría2.
La distancia conserva resta/cuadrado/suma f32; igualdad con r² queda fuera.
Un vector cuya distancia double es menor que r² pero redondea a igualdad f32
comprueba que un cálculo double tampoco sirve de reemplazo.

CellRange recibe invCellSize/nx/ny explícitos; conserva truncación signed32,
clamp y límites inclusivos, sin añadir un origen. Desborde/no finitos quedan
fuera del perfil soportado, con error. No se fija64 como configuración nativa:
la aclaración REA/revisión3 señala que el init de64/bancos2 es condicional a
un byte runtime, frente al constructor provisional512/bancos10.

Este componente no recoge actores ni certifica un dominio completo de banco1.
El caller original cuenta antes de filtrar8592/modelo/cuerpo y rechaza>50;
esa regla no permite declarar vacío desde un roster visible/parcial. La física
por pareja y sus flags son otra consulta: el seguimiento REA identifica
World1e0/maskAny1, distinto del requireAny3 final, y aún investiga su dispatch.
No se interpreta8592 como iff HP/H4 ni el predicado de un punto como Clear.

Pasaron5focales, incluido radio2 con catálogo real, build/tests del módulo y vet
en Docker. Evidencia: detection-consumer-frontier/spawn-occupancy-spatial-198/.
Última integración World187; población nueva0 y Native comparable/ZG-008 pendientes.


## Incremento199: caché espacial ordenada por vida

Se consumió REA-001/revisión3: insert39d2dbc0, move39d2dd60 y erase39d2d8c0,
con sus898bytes contrastados contra el PE exacto. SpawnActorCacheLab conserva
append, actualización explícita de XYZ cacheado, cruce de celda por remove/append
y swap-last con reparación del índice de la entrada movida. Una retirada antigua
no afecta la vida sustituta. No crea actores ni otro Registry; permanece confinado
al bucle propietario existente y recibe configuración/membresía explícitas.

Candidates recorre X/Y/vector y cuenta antes de filtros de actor/modelo/cuerpo.
Retiene hasta50referencias en scratch del caller; con51 devuelve el conteo y
ninguna pareja utilizable, conforme al rechazo previo del caller39347670.
La consulta no asigna memoria en el focal; sólo las celdas ocupadas tienen vectores.
Los límites de entradas/celdas son presupuestos portables explícitos, no límites
nativos inferidos. Un error de alcance, dato o presupuesto no representa vacío.
Close libera referencias y mapas; una consulta posterior falla.

El productor debe calificar banco, configuración, eventos de actualización y
cierre del dominio. Ni recorrer esta caché completa ni tener cero entradas prueba
que el banco1 nativo esté completo. No se conecta todavía al owner de escena ni
se aplica8592=HP/H4, visibilidad como membresía o ausencia de collider como null.
World1e0/maskAny1 y el PWI final siguen siendo fronteras separadas.

Pasaron8focales sin skips, incluidos catálogo/roca reales y regresiones198,
build/tests del módulo y vet en Docker. Evidencia:
detection-consumer-frontier/spawn-actor-cache-199/.
Última integración World187; nuevos actores0. Falta el productor completo y la
física de pares antes de ampliar4904; Native comparable/ZG-008 siguen pendientes.

## Incremento200: razón original y sampler en el propietario existente

REA-002 resolvió el tipo del segundo argumento de39347a00: es el payload de
ZWSpawnNpcPacket+10. Su+4e0 es packet+4f0, npcSpawnReasonType, u32 en memoria
y u8 en wire. No es una columna de NpcSpawnerParam/SQLite. Update39349f80 pasa
contextoNULL; Spawn39348af0 escribe0 explícitamente y no copia evento. Con el
modo dedicado main_world3 y+158false ya cerrados, el nacimiento ambiental de
4904/3712/7648 exige ocupación. Force/minimum no cambia esa razón.
SpawnAllOnce con contexto copia24B desdecontext+8; Reason.Type!=0 evita ocupación
y el gate de área en ValidateSpawn, sin acreditar creación/anuncio posterior.
Evento1 sólo agenda Update y no le transmite su razón. Se verificaron6055bytes
de1443instrucciones reutilizadas, sin queries nuevos ni otra importación.

La API optativa BirthSamplingLab de runtimeowner.Owner consume directamente
PlacementSampler.SampleSoloAdmittedLab antes de reservar RequestBirth. El pool
existente actualiza su expectativa vacante y el índice por clave, conservando
placement/template/member/part/scale y la capacidad sin grupos. El caller no
entrega un recibo fabricado: el owner ejecuta el sampler/admisión, construye el
WZ2 exacto y correlaciona ambos cuerpos de nacimiento/H4 con ese descriptor.
La reserva de fuente persiste tras commit hasta RETIRE de esa vida, rechazo
World o Close/timeout; errores posteriores al muestreo revierten expectativa y
cuentas, conservando RNG consumido. No hay otro Registry ni bucle de actores.

Los focales de transporte son sintéticos y separan origen de posición ajustada;
no acreditan física retail. La opción permanece ausente en la composición de
escena actual hasta disponer de productor calificado. La preparación de área
seed1 y su procedencia para reintentos aún requieren conexión explícita; no se
relajó a una comprobación de ID/polígono. El runner de autonomía declara omitida
la prueba de roca que no monta, sin atribuirle cobertura; su focal de fuente
separado193–199 permanece vigente con las mismas fuentes.

REA-001/rev4 también se contrastó:5554bytes del cuerpo350874b0 coinciden con PE.
Hay contacto y dos pruebas de contención: additionalFlag0 sólo evita una rama
de envolvente, no elimina contención. Siguen abiertos productor/cuerpo inicial
de7648, dominio completo del banco y kernels dinámicos necesarios. REA-003
investiga sólo ese productor mientras migración valida el cambio de owner.
Evidencia: detection-consumer-frontier/owner-sampled-birth-200/.

Regresión privada200 completada: run-20261211T170235329254Z pasó en282.655s.
La cohorte previa conserva persecución, daño World/Game, retorno, EOF/SQL y
retirada independiente. Cierre con Births/Live/Pending0, capture Closed/Disposed,
worker exit0, sin errores y contenedores propios eliminados. El perfil nuevo de
muestreo no se activó en esa escena; no se acredita otra cohorte por este pase.
El analizador existente observó Go PSS mediana51.395MiB y CPU1.495%de un núcleo
en la ventana de cinco NPCs originales, con los otros actores de control activos.
Es medición Linux de este caso; no equivale al baseline Native ni ahorro ZG-008.

## Incremento201 — selección original de la validación de spawn

El hook optativo195/200 era incondicional: podía rechazar una aparición de evento
con razón no nula o una restauración persistente aunque39347a00 omite sus consultas
en esas ramas. REA-002 y el cierre previo de CanSave permiten corregir ambos
consumidores sin inventar valores. Se reprodujeron tres fallos contra producción
HEAD200 en un contexto fuente RAM que sólo sustituyó los tests, sin otro checkout.

PopulationRuntime y el sampler de runtimeowner distinguen la razón canónica de
SpawnContext, conservada por los codecs originales. Reason.Type0 y contextoNULL
siguen requiriendo admisión; una razón no nula omite el callback de ocupación/área,
conservando descriptor, RNG, reserva y contexto de transporte. TrailingType/facción,
event.Code y fuerza no conceden ese bypass. El perfil Owner no exige un productor
físico que esa razón no consultará. Un contexto mal formado se rechaza antes de
consumir el sampler. La activación encolada no hereda razón: su Update posterior
vuelve a contextoNULL y necesita la comprobación.

La ruta persistente sólo liga modo2 desde la definición World aceptada por
RestorePersistent. La omisión adicional exige CanSave del catálogo original:
save_indun, máximo1 y sin grupos. Se aplica también a placements compatibles sin
fila guardada, como el Init original. Un modo por sí solo, un override de NPC o
save_indun=false no omiten consultas. No se deduce el modo a partir del Join Go.

El callback corresponde al gate ValidateSpawn; no debe contener preparación de
altura incondicional anterior a ese gate. La preparación completa de posición y
el productor físico del perfil4904 continúan pendientes; estas omisiones no son
un Clear global ni aceptación World. Se conserva la autenticación de seed1 y no
se activa el nuevo muestreo en la escena integrada.

Pasaron32focales sin skips (incluidos Source/persistencia/Owner/transporte), la
regresión de roca original193–200, build/tests del módulo, vet y smoke Docker no
root con548inputs congelados. La escena World200 se reutiliza sólo como evidencia
de la ruta sin este hook: no se reejecutó ni se atribuye su aceptación al nuevo
ELF o a las ramas recién probadas. CI permanece deshabilitado;59cambios ajenos,
Zones de jugadores, Native comparable/ZG-008 y las20tareas se conservan.
Evidencia: detection-consumer-frontier/spawn-validation-gates-201/.

## Incremento202 — preparación anterior al gate de admisión

Se conecta una fase optativa de preparación del área solo antes de39347a00,
independiente de las omisiones por razón o modo persistente. El sampler conserva
Source/lease crudos; la validación recibe el candidato preparado y sólo el
resultado final llega al pool/Registry existentes. Un error/no finito libera la
reserva, conserva el RNG consumido y no genera WZ2, incluso con Reason.Type!=0.
Instalar sólo preparación no permite admitir una rama que requiera un productor
ValidateSpawn ausente: falla antes del muestreo. La instalación es única y previa
a Start, y no extiende grupos ni la preparación de puntos.

OriginalAreaSpawnGroundZLab conserva DOS sumas f32: terrain+.1 en39349110 y
solo packet+.4 en393495e3, antes de3934965d→39348a40.722instrucciones/3123bytes
del corpus y ambas constantes se contrastaron con PE sin nuevas consultas.
El vector hbits3f000e6d da resultado3f800737; sumar+.5 daría3f800736.
El helper exige una altura fuente calificada; no acredita registro de terreno,
spacing ni admisión completa. La separación de ambas sumas no inserta un spacing
ficticio entre ellas: ese consumidor y sus reintentos siguen pendientes.

La prueba original4904 ahora instala preparación con SourceHeightAt de014014 y
el helper numérico, antes del callback de ocupación/área. Comprueba el primer
rechazo original,999/1000ms y la nueva muestra contra un sampler independiente;
el segundo punto conserva Unknown físico y limpieza completa. Ya no depende
sólo de una altura calculada fuera del runtime para alimentar el callback.
Owner.RequestBirth consume la misma fase, conserva la expectativa ajustada y la
reserva original. Los focales de Owner prueban el orden y rechazo World por el
transporte H4 existente; no atribuyen física retail a sus fixtures sintéticos.

Pasaron25focales sin skips, incluida la roca original, build/tests del módulo,
vet y smoke Docker no root con550inputs congelados. La integración World200 se
reutiliza únicamente para la ruta no afectada sin hooks; no se reejecutó ni se
atribuye al nuevo ELF. El perfil muestreado permanece ausente en la escena real:
no se activa4904, no hay nuevos actores World ni ahorro Native/ZG-008 aceptado.
REA-004 investiga sólo el caller/orden del perfil físico inicial con límite total
estricto de probes.20tareas,59cambios ajenos, CI deshabilitado y control de Zones
de jugadores se mantienen. Evidencia:
detection-consumer-frontier/spawn-source-preparation-202/.
