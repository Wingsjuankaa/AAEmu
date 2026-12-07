# Productor del descriptor de navegación del servidor

Estado: cálculo de los siete campos y asociación con `game_stances` cerrados
por bytes originales; continúa la procedencia del escalar y la arista de
registro entre módulos. No se activa navegación ni se asigna este resultado
a un NPC real desde un default supuesto.

## Autoridad y alcance

La fuente principal es `x2game-dev_dedicate.dll` del servidor r575,
24.235.008 bytes, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `39000000`. Se leyó el proyecto existente `AA10ZoneServer` read-only,
sin análisis nuevo, import, copia o modificación del índice.

El cálculo final vive en `cryaisystem_dedicate.dll`, SHA-256
`a740d58c6a3c851d84967e9513125c48b9326cbb70462ad1f57e6e60aadfe921`.
El dossier `agent-producer` conserva exports y verificación de instrucciones,
triage PE, scripts acotados y resultados. `native-navigation-agent-properties.v1.md`
queda congelado como predecesor: getter, defaults y copia final al actor.
No se usa el cliente release para transferir direcciones ni interfaces al servidor.

## Descriptor antes del registro

`3927f610` construye en stack un descriptor: `392a10f0` inicializa su inicio
y `3929d410` inicializa el bloque ubicado en descriptor+0xb8. Este segundo
constructor escribe los mismos siete defaults conocidos en bloque+0x1d8..+0x1f0,
es decir descriptor+0x290..+0x2a8. Eso demuestra el estado inicial, no que
permanezca hasta el registro.

Para el tipo de AI numérico `5`, `3927f610` llama primero `39265e50`, que
prepara tablas de script usando datos de catálogo. Después llama al slot+0x370
del receptor en global `3d8b0ee0 → +0x08`, pasando modelo, tabla de script,
descriptor y un byte de salida. El target `392adc00` está en slot+0x370 de
`CGame` vtable `39fc6e48`, confirmado por RTTI `CGame : IGame` y qword original.
Se conserva como arista estática de esa implementación; no es una captura de
la asignación efectiva del global durante una sesión.

Al terminar, `3927f610` envía el descriptor al slot+0x1d8 del objeto obtenido
por su slot+0x3e0 (`3927ff1f`). El enlace de esa llamada con los setters AI
+0x50/+0x48 requiere el cuerpo original del módulo intermedio; los exports
actuales no justifican saltárselo. El predecesor sí prueba que esos setters
copian los siete dwords sin aritmética hasta propiedades actor+0x818.

El tipo numérico `100` tiene otra rama de preparación en `3927f610`, y
`39280460` limita `PrefabUnitModel::CreateAI` a ese tipo. No se aplica
automáticamente la rama `5` a todos los modelos u objetos AI.

## Escritura exacta de descriptor+0x290

En `392adc00`, `392af074..392af0f2` realiza esta selección:

1. Obtiene un objeto mediante virtual+0x430 del modelo. Si existe y su dword
   +0x3c vale `1`, invoca global `3d8b0ee0 → +0x80`, virtual+0x5f8, con ese
   objeto, un escalar f32 y `descriptor+0x290` como salida.
2. Si devuelve AL distinto de cero, conserva la salida.
3. Si no aplica o devuelve cero, virtual+0x600 del mismo receptor devuelve
   un puntero del que copia exactamente siete dwords al descriptor.

La vtable AI `311dda00` tiene +0x5f8=`31050598` y +0x600=`31097744`.
El constructor AI `3107fd08` instala esa vtable en `3107fd3f`.
El getter de ocho bytes `48 8d 05 25 79 16 00 c3` retorna `311ff070`,
el fallback de 28 bytes ya verificado. No se asigna nombre SDK al global+0x80
ni se afirma haber observado la elección de instancia durante runtime.

`31050598` no está registrada como Function en el índice AI reutilizado y
tampoco tiene entrada .pdata. La consulta Ghidra falló explícitamente; el índice
no se modificó. El cuerpo se cerró mediante GNU objdump **Linux**, del PE exacto:
42 instrucciones contiguas, 173 bytes, `31050598..31050644`, con ambas ramas
de retorno y todos los destinos internos verificados. No se ejecutó la DLL.
`ai-properties-builder.verified.json` incluye cada instrucción y la constante
original; no se presenta pseudocódigo de Ghidra inexistente para este leaf.

## Modelo, filas de stance y orden

`39c04220`, `LoadGameStanceDescs`, lee la sentencia SQL original de
`game_stances` y materializa registros de 0x60 bytes. Los campos consumidos son:

| Offset del registro | Fuente SQL demostrada |
| --- | --- |
| +0x00 | actor_model_id |
| +0x14 | height_collider, convertido de SQLite double a f32 |
| +0x18 | height_pivot; este cálculo no lo lee |
| +0x3c / +0x40 / +0x44 | size_x / size_y / size_z, conversiones a f32 |
| +0x48 | stance_id, entero conservado como dword |
| +0x58 bit 1 | use_capsule; primer carácter `T`, `t` o `1` activa el bit |

Los movimientos SIMD del loader no convierten `stance_id` a float: el resultado
entero se almacena desde EAX y después se copia como bits. Su comparación AI
es `CMP dword [record+0x48],2`.

`39ad8ad0`, `LoadActorModelDescs`, recorre los registros materializados,
resuelve el actor_model_id y agrega el puntero de cada registro al vector
actor_model+0x140, end+0x148, capacity+0x150. Avanza en stride 0x60 y agrega
en ese orden. La sentencia de stances no tiene ORDER BY: no se inventa una
ordenación por stance_id, nombre o prioridad para un futuro pack.

`31050598` exige objeto+0x3c==1 y vector no vacío. Recorre el vector hasta
la **primera** entrada cuyo stance_id sea `2`. Si no encuentra ninguna,
**conserva la última entrada recorrida**: al llegar al final cae igualmente
al test de `record+0x58 & 2`. Si el bit no está activo, retorna AL=0 sin
escribir salida. Una entrada tipo2 sin cápsula no hace buscar otra posterior.
No hay lectura de una stance activa o animación en este cuerpo.

## Operaciones f32 del cálculo

Sean `s` el escalar recibido, `x/y/z` los tres tamaños de la fila seleccionada
y `h` su `height_collider`. `f32` indica redondeo de cada instrucción SSE,
con estado MXCSR runtime todavía no observado:

```text
major = y si COMISS(y,x) toma JA; de otro modo x
r = f32(s * major)
p = f32(s * h)
q = f32(s * z)
upper = f32(f32(q + p) + r)
tmp = f32(p - q)
k = f32(r * float32_bits(0x3f2a7efa))
lower = f32(tmp - k)
```

La constante vale `0.6660000085830688` en f32; no se sustituye por 2/3, por
0.666 en double con otro orden de operaciones ni por 0.5. La rama usa COMISS,
no MINSS/MAXSS: para valores finitos y empate selecciona `x`. No se amplía
esa garantía a NaN/excepciones ni FTZ/DAZ sin conocer MXCSR.

| Offset relativo a salida / descriptor | Valor escrito |
| --- | --- |
| +0x00 / +0x290 | r |
| +0x04 / +0x294 | bits `3d4ccccd`, aproximadamente 0.05; no se escala |
| +0x08 / +0x298 | upper |
| +0x0c / +0x29c | bits 0 |
| +0x10 / +0x2a0 | bits 0 |
| +0x14 / +0x2a4 | lower |
| +0x18 / +0x2a8 | el mismo lower, sin recálculo |

Esto permite hablar de cotas superior/inferior de la primitiva por su consumer;
no convierte upper en altura total ni lower en step-height. `actor_models.radius`,
`actor_models.height`, `height_pivot` y los offsets de modelo no se leen en este
cuerpo. `passRadius` y `pathRadius` de las tablas de script alimentan **otros**
campos del descriptor, aunque compartan el contexto de preparación.

## Escalar, actualizaciones y límites pendientes

El escalar viene del f32 offset+28 del buffer que llena virtual+0x4e8
del modelo. Para `ActorUnitModel` vtable `39fc4168`, el target es `392656a0`:
obtiene modelo+0x2e0, carga de ese objeto+0x18 y delega virtual+0xc8 con el
buffer de salida. El tipo nominal y writer de ese valor se mantienen pendientes
hasta cerrar la delegación. No se reemplaza por `npcs.scale` sólo porque ese
catálogo contenga una columna llamada scale.

La búsqueda por nombre `Unit` no se usa para asignar ese receiver: las tablas
base `Unit` y `GameServer::Npc` no tienen un target ejecutable en slot+0x4e8.
El target válido anterior procede de la tabla `ActorUnitModel`, con COL y
displacement cero comprobados. `39261e30`/`39163560` construyen otra base de
Unit y no cerraron un writer del puntero delegado; son evidencia negativa,
no una autorización para atribuirle su escala inicial. La dependencia siguiente
es el writer de **ActorUnitModel+0x2e0 → objeto+0x18**, su vtable+0xc8 y la
escritura que produce output+28.

El getter modelo+0x430 compartido por UnitModel y ActorUnitModel tiene thunk
`392a49e0`: carga ECX desde modelo+0x178 y salta a `39abf360`. Se conserva
como siguiente arista de resolución de la descripción; no se inventa un
model_id ni el vínculo de una instancia concreta a partir del nombre RTTI.

La fórmula depende de dimensiones estáticas de una fila de stance seleccionada
por regla fija y de ese escalar del modelo en el momento de configurar. No hay
prueba de que cada cambio de stance activa vuelva a invocarla, ni una auditoría
exhaustiva de todos los writers/overrides o del reemplazo slot+0x48. Las tablas
seleccionadas del dossier anterior siguen siendo ejemplos de catálogo completo,
no capturas de propiedades de NPC reales.

El futuro compilador Go debe preservar registros, bits f32 tras conversión,
actor_model_id, orden del vector, stance_id y use_capsule, y diferenciar resultado
calculado del fallback. La escala concreta y el lifecycle de actualización deben
ser entradas explícitas del contrato que se cierre después. No habilitar
WaypointHuman, elegir áreas, resolver IDs o asumir paridad runtime desde este
cálculo aislado.

`calculation-vectors.json` contiene doce proyecciones finitas IEEE propuestas
por análisis, incluidas selección de primera fila2, caída a última fila sin2,
ausencia de cápsula y empate de ceros. Los escalares 1 y 1.05 son entradas
hipotéticas explícitas, no valores observados de NPC reales. Esos vectores no
son capturas de ejecución de la DLL ni cierran MXCSR, lifecycle o el módulo
intermedio de registro.
