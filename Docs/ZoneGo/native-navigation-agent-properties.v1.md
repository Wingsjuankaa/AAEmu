# Propiedades reales del agente para navegación nativa

Estado: ABI, defaults iniciales y copia de reemplazo cerrados; continúa la
procedencia de la fuente de configuración. No se añaden
consumers Go ni se equiparan las propiedades con una cápsula del catálogo.
Target `rama_10`, familia Returns `10.0.2.13 r575`.

## Identidades y evidencia disponible

| Fuente | SHA-256 | Rol |
| --- | --- | --- |
| `cryaisystem_dedicate.dll`, base `0x31000000`, 2.160.640 bytes | `a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921` | consumer AI de servidor |
| `x2game.dll` cliente principal, base `0x39000000`, 21.808.640 bytes | `405242e05fff98bd337296355941c657445a65720902db1d2c905a0cff549734` | contexto y candidatos de configuración de actor |
| `game_decrypted.sqlite3`, 552.178.688 bytes | `87531f4bf066904b4b82d0324c6a9c741de38df4fbf9fc95d0ba211287e3702f` | datos estáticos completos |

Artefactos bajo `artifacts/zonego/native-navigation/agent-properties`:
`audit_static.py`, `pe-rtti-strings.json` y `sqlite-selected-models-stances.json`.
El script se ejecuta en Python Linux Docker sin red; monta las dos DLL y SQLite
como archivos read-only, comprueba sus hashes y no ejecuta código del juego.
Retiene sólo schemas, filas seleccionadas, RTTI acotado y cadenas/candidatos
RIP concretos. No copia el cliente, el paquete o una base SQLite.

## Cadena exacta consumida por WaypointHuman

El export ya verificado `physics/decompile-c89eab38d1.json`, función
`311b9a88`, muestra en instrucciones:

```text
311b9c18  LEA RCX,[R12+0xe8]
311b9c20  MOV RAX,[RCX]
311b9c23  CALL [RAX+0x40]
311b9c26  ADD RAX,0x1d8
```

Es una llamada virtual sobre el **subobjeto en actor+0xe8**, no una carga del
puntero almacenado en actor+0xe8 seguida de otra llamada. El retorno de ese
método define el origen del bloque; su tipo nominal no se asigna desde otro SDK.
Con actor nulo, `311b9c2e` usa la dirección `311ff070`.

El rastreo PE acotado encontró cinco vtables instaladas en +0xe8 que comparten
el getter del slot+0x40: `311ceed0`, `311d28c0`, `311e6430`, `311e9ce0` y
`311eabe0`. En todas, el qword de ese slot es `3100996c`. Sus ocho bytes exactos
son `48 8d 81 58 05 00 00 c3`: **LEA RAX,[RCX+0x558]; RET**. Por tanto, con
ese subobjeto, el retorno es actor+0x640 y las propiedades consumidas quedan
en **actor+0x818**. `getter-original-bytes.json` conserva code/data y sus offsets.

El índice Ghidra read-only no tenía definida una Function para ese leaf; un
batch que lo pidió falló explícitamente sin modificar el índice. No se presenta
un pseudocódigo Ghidra inexistente como evidencia. La decodificación de las dos
instrucciones es inequívoca y se cotejó con el PE exacto.

El constructor `31007eac`, export `decompile-b83a4ac436.json`, confirma
MOV [actor+0xe8],311ceed0 en `31007ed2`; en `31007eea..31007ef1` llama
`31008150(actor+0x640)`. Este último, `decompile-ed10ecdf8b.json`, inicializa
las propiedades en offsets+0x1d8..+0x1f0 del objeto retornado. Se registran como
defaults de construcción, no como una captura de un NPC ya configurado.

La propia búsqueda carga propiedad+0x04 para FindFloor en `311b9c35`, y luego
pasa el mismo bloque a `3100c174` en `311ba2e0`. Los exports y fórmulas de
`native-navigation-physics.v1.md` permiten fijar estos usos sin asignarles
nombres provenientes de otro CryEngine:

| Offset relativo al bloque | Uso numérico confirmado | Inicial PE sin actor, bits f32 |
| --- | --- | --- |
| +0x00 | semiancho transversal de primitiva, luego resta 0.0001 | 0.25, `3e800000` |
| +0x04 | radio del sondeo de suelo | ≈0.06, `3d75c28f` |
| +0x08 | cota superior de primitiva de paso | ≈1.8, `3fe66666` |
| +0x0c | no usado por los consumers inspeccionados | 0, `00000000` |
| +0x10 | no usado por los consumers inspeccionados | 0, `00000000` |
| +0x14 | cota inferior de primitiva de paso | ≈0.6, `3f19999a` |
| +0x18 | inicializado por constructor; no usado por estos consumers | ≈0.6, `3f19999a` |

Son **28 bytes inicializados consecutivos**, cuya identidad con el fallback
quedó corroborada por el constructor. Seis floats son el mínimo leído por los
consumers inspeccionados; no se atribuye uso al séptimo ni se infiere desde
ellos el tamaño total del objeto retornado.
La región pertenece a `.data` escribible. Los bytes iniciales del PE no son una
captura de propiedades del actor ni prueba de invariabilidad de globals durante
la sesión. Los campos no usados aquí se preservan sin nombres inventados.

Witnesses del constructor: `31008219` escribe +0x1d8=`3e800000`,
`31008223` escribe +0x1dc=`3d75c28f`, `3100822d` escribe los ocho bytes
de +0x1e0/+0x1e4=`3fe66666/00000000`, `31008238` escribe +0x1ec=`3f19999a`,
`3100823e` escribe +0x1e8=0 y el último campo+0x1f0 recibe también `3f19999a`.
No hay entrada de modelo, stance o escala en este constructor: sus valores son
constantes. Esto no descarta un reemplazo o cambio posterior.

No es correcto nombrar automáticamente +0x08 como altura total o +0x14 como
step-height. El consumer usa `(upper-lower)/2` y `midZ+(upper+lower)/2`; la
interpretación de procedencia requiere los writers del bloque.

## Reemplazo confirmado, productor todavía pendiente

El slot+0x48 de la vtable `311ceed0` contiene `31009990`. Los bytes
`48 81 c1 58 05 00 00 e9 0c eb ff ff` ajustan RCX en +0x558 y saltan a
`310084a8`; conserva la fuente RDX. Para el receiver actor+0xe8, el destino
del método es el mismo objeto actor+0x640 que retorna el getter+0x40.

El export `decompile-e23a16f29f.json`, 82 instrucciones y 306 bytes cotejados
contra el PE, cierra la copia: en `31008578..310085cb`, cada dword fuente de
+0x1d8, +0x1dc, +0x1e0, +0x1e4, +0x1e8, +0x1ec y +0x1f0 se carga con MOV
EAX y se guarda en el mismo offset del destino. No hay operación f32,
conversión, multiplicación por escala, validación ni selección por stance en
este tramo. Los siete patrones de bits se conservan; no se normalizan ceros,
NaN u otros valores por una operación aritmética. Esto describe copia de
memoria, sin afirmar que esos patrones sean entradas válidas para Physics.

El método copia también otros campos del objeto, incluidos dos rangos
+0x58/0x150 y +0x1a8/0x30. No se reduce su contrato completo a estas siete
propiedades ni se asignan nombres a los demás campos. Retorna el destino.

Por tanto, los defaults de construcción **son reemplazables** desde una fuente
externa al método. El índice registra un caller directo `310068bc`, en
`310068f7`, además del tailstub probado con bytes. El origen y ciclo de vida
de esa fuente siguen pendientes; conocer la copia no demuestra todavía que
una stance, un modelo o una actualización de física la produzcan, ni que sea
el único writer posible de memoria.

El export `decompile-61889738c7.json` añade dos métodos de la interfaz:

| Método | Flujo verificado |
| --- | --- |
| `310068bc`, slot+0x50 | llama virtual actor+0x1f0 con dword descriptor+0x78; luego `310084a8(actor+0x640,descriptor+0xb8)` |
| `3100690c`, slot+0x38 | hace la misma llamada previa; luego `31008730(actor+0x588,descriptor)` |

Así, para el primer método, la fuente de estos siete campos es
**descriptor+0x290..+0x2a8**: +0xb8 del argumento de configuración más
+0x1d8..+0x1f0 de la copia. El bloque configurado por el segundo método ocupa
otra dirección actor+0x588; el nombre `m_fPassRadius` del serializer
`AgentParameters` no se transfiere a propiedades actor+0x818 por proximidad.
No se asigna todavía nombre al dword descriptor+0x78 ni a la llamada virtual
+0x1f0.

`decompile-41aa4a9f78.json` verifica esos dos callers directos, que son los
overrides slot+0x50 de `311d28c0` y `311eabe0`. Ambos vuelven a llamar
`310068bc` con el descriptor original y configuran después el bloque distinto
actor+0x588 mediante `31008730`. Uno copia descriptor+0x2b0 a otro campo; el
otro consulta virtualmente ese puntero y realiza más actualizaciones del actor.
No hay recálculo local de los siete campos en esos wrappers. No se deduce el
tipo de ese puntero ni se equipara una actualización general con un cambio de
stance concreto. Los tres targets slot+0x50 presentes en las cinco vtables
seleccionadas quedan así cubiertos; esto no es un inventario exhaustivo de
todos los writers de la DLL ni de las vtables posibles en runtime.

La frontera siguiente es el **producer del descriptor que cruza la llamada
virtual slot+0x50** (o una llamada al reemplazo slot+0x48), no otro algoritmo
geométrico en estos wrappers. Los exports AI conservan la fuente, pero no
determinan quién preparó sus campos. Hará falta anclar esa llamada al módulo
original productor y su ABI antes de relacionarla con columnas SQLite o
transiciones de estado. Una coincidencia de interface o nombre en x2game
cliente no prueba por sí sola el producer del servidor dedicado.

## Datos de modelo y stance: confirmados, asociación AI pendiente

El catálogo tiene las relaciones seleccionadas `npcs.model_id → models.sub_id`
para `models.sub_type == ActorModel`. Para los ejemplos existentes:

| NPC | model_id / actor_model_id | npcs.scale | actor.radius | actor.height | actor.actor_height |
| --- | --- | ---: | ---: | ---: | ---: |
| 8172 | 10 / 1 | 1.05 | 0.55 | 1.5 | 1.9 |
| 11974 | 11 / 2 | 1 | 0.55 | 1.5 | 1.72 |

También existen `actor_models` physics mass/gravity/air control/ángulos de
deslizamiento y escalada, `swim_height`, `center_*`, `box_*`, `add_box` y
`fx_scale`. No se reducen estas columnas al par radius/height.

Las 18 stances de los dos modelos seleccionados contienen, entre otras,
`height_collider`, `height_pivot`, `size_xyz`, `model_offset_xyz`,
`view_offset_xyz`, `use_capsule` e `ignore_collision`. Ejemplos en actor1:

| stance_id archivado | height_collider | height_pivot | size_x/y/z | model_offset_z |
| --- | ---: | ---: | --- | ---: |
| 1/2 | 1.2 | 0 | 0.4 / 0.4 / 0.32 | 0 |
| 3/4 | 1.2 | 0 | 0.65 / 0.65 / 0.1 | 0 |
| 5 | 1.2 | 1 | 0.4 / 0.4 / 0.6 | -1 |
| 8 | 1.2 | 0 | 0.4 / 0.4 / 0.01 | 0 |

Esto demuestra variación de parámetros geométricos estáticos por stance; no
demuestra todavía qué componentes alimentan +0x1d8, cuándo cambian allí o cómo
interactúan con escala/animación/física. No convertir stance_id a un nombre
funcional desde intuición ni sustituir el bloque de navegación por estos datos.

`internal/entity/motion_models.go` ya multiplica radius/height por escala y usa
velocidad por stance; su comentario lo identifica como **política Go explícita**.
Esa implementación de laboratorio no es evidencia de las propiedades AI nativas.

## Candidatos concretos para writers y nombres

La búsqueda ASCII y las instrucciones LEA RIP conservadas en el PE identifican:

| Texto | Dirección del texto AI | Referencia | Función contenedora según .pdata |
| --- | --- | --- | --- |
| `m_fPassRadius` | `311d2228` | `3103e379` | `3103e2e8` |
| `passRadius` | `311d8aa0` | `31052c18` | `310529b8` |
| `fPassRadius` | `311dad00` | `310699c7` | `310696b8` |
| `pathRadius` | `311e8708` | `3114b4ce` | `3114b498` |

Las cuatro funciones se exportaron con bytes verificados en
`decompile-bd22f45aa9.json`, sin abrir sesiones simultáneas. El resultado impide
unir esos nombres al bloque por semejanza:

- `3103e2e8` serializa `AgentParameters`, y `m_fPassRadius` referencia su +0x4c.
- `310529b8` serializa `PathFindRequest`; `passRadius` referencia su +0x64.
- `310696b8` lee `/Libs/SmartObjects.xml`; `fPassRadius` altera la clasificación
  de una regla SmartObject cuando es positivo.
- `3114b498` serializa configuración de seguimiento/ruta; `pathRadius` está
  en +0x04 junto a normalSpeed/pathLookAheadDist y otros valores.

No son writers directos de las propiedades +0x1d8. Podrían participar en
contratos de radio distintos o fuentes indirectas; estos exports no prueban
una equivalencia ni autorizan reutilizar sus nombres para el bloque físico.

En x2game, `passRadius` y `pathRadius` tienen referencias en `39258d40` y
`39289880`; `fPassRadius` en `39ac2980`. Esos RVAs son exclusivos del SHA de
cliente anterior y no se transfieren a AI o Zone. Las coincidencias textuales
no prueban que sean los writers de las propiedades de GetEnclosing.

El escaneo acotado de nombres RTTI en AI sólo encontró tres nombres estándar;
no resolvió la clase del actor. En x2game sí se verifica `X2::AIUnitProxy`
derivado de `IPuppetProxy`/`IUnknownProxy`; su vtable/slot no se identifica con
el subobjeto AI actor+0xe8 sin una arista demostrada. La evidencia se conserva
para evitar unir esos tipos por similitud de nombre.

## Gates para el compilador de datos Go

ABI de retorno, defaults de construcción y reemplazo por copia cerrados;
pendiente la procedencia de configuraciones posteriores:

1. Preservar por separado dimensiones de modelo, geometría de stance, escala de
   NPC, offsets y parámetros de física. No colapsarlos en una cápsula genérica.
2. Preservar los siete defaults +0x1d8 ya confirmados y registrar por separado
   cualquier reemplazo; conservar offsets y bits antes de asignar nombres nuevos.
3. Clasificar cambios por stance, escala/modelo, animación y estado runtime;
   una tabla estática no sustituye mutaciones condicionadas.
4. Distinguir propiedades de un actor existente del fallback sin actor y del
   estado inicial escribible del PE.
5. No activar WaypointHuman hasta cerrar además suelo/passability/backend físico,
   ownership de áreas/IDs y el resto de contratos ya registrados.

No se emite un pack nuevo ni una fórmula de radio/altura nativa en este estado.
