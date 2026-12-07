# Frontera de recepción de aggro

Incremento51, 2026-12-07. Dossier `artifacts/zonego/aggro-contract-frontier`;
validation SHA `6147399c1494d27c4cc109a04faa26a13d10218d0247291dfa78ebb44a3b20ec`.
Se inspeccionaron fuentes C# y13funciones originales mediante dos batches RO,
596instrucciones/2276B verificados contra PE. Sin ejecución de DLL ni cambios
en worker, World o combate. No se presenta recepción como AI aplicada.

| Comando WZ | Cuerpo cerrado |
| --- | --- |
|0x0044 UpdateAggro |3IDs Bc24, word32 de aggro, bytehostile y CastAction0..4 |
|0x0045 AggroReset |ID Bc24 y4campos i32 |
|0x0047 AggroCopy |2IDs Bc24 |

Se preservan los32bits y la unión completa de CastAction; comments/fallback C#
no prueban signedness del cálculo original, componentes, saturación, rankings o
efectos de reset/copy. Los serializers originales y productores actuales se
identifican por separado. Los tres functors delegan en un callback registrado;
sus cuerpos de mutación siguen pendientes:39363890/3936e200/39364ef0. El helper
de fila ZWAiAggro3938e790 es otra dependencia concreta; no se abrió una búsqueda
general ni se afirma un algoritmo por nombres o por vtables.

Los consumidores C# actuales esperan6B en ZWAggroTargetChanged0x002E,
count+filas19B en ZWAiAggro0x0034 y7B en AggroRemove0x0041. El original del
vector AiAggro cierra count/Bc, pero delega su fila en3938e790: sus19B no se
presentan todavía como cierre nativo de esa fila.
El máximo128 del relay actual es un gate C#, no un límite nativo demostrado.
No se confunde ZW0x0034 con la estructura SC AiAggro distinta. Los actuales helpers
World usan lookups globales; su ownership por conexión debe revisarse antes de
habilitar salidas Go con efectos. Esta entrega no modifica esos helpers.

Un siguiente vertical puede recibir los tres WZ en un journal por sesión,
acotado y validado antes del commit, con fixtures C#/nativos y rechazo atómico.
No debe aplicar una tabla numérica hasta cerrar callbacks y lifecycle. El wire
no incluye generación/nonce: la generación interna invalida trabajo local, pero
no distingue un paquete viejo tras reutilizar el mismo Bc. El perfil inicial
debe evitar esa reutilización o cerrar la sesión. Retiro/desconexión debe purgar
ambos extremos de relaciones y trabajo pendiente; una contraparte desconocida
no crea un actor ficticio. No se emiten ZW de combate ni ZoneLoaded por recibir
correctamente estos cuerpos. El objetivo funcional de AI continúa abierto.

## Incremento 52: callbacks localizados y routing comprobado

La unidad privada `callbacks-v2` conserva la evidencia aceptada 51 y añade
cuatro funciones, 149 instrucciones y 522 bytes comprobados contra el PE.
Manifiesto: `callbacks-v2/validation.json`, SHA
`672a5f1995627afd3b5aa0520070ed014f38e12d4009df60d7d912cb569a975e`.
Los callbacks anteriores ya tienen cuerpo inspeccionado; sus algoritmos
numéricos continúan en los helpers que invocan.

- Update `39363890` exige target y unitInCharge resueltos. Source no se comprueba
  contra nulo en este nivel. Hostile cero selecciona Friendly `39321830`;
  cualquier no cero selecciona Hostile `39322500`. Antes entrega CastAction a
  `3931d0b0`; no se ha demostrado que ese helper sea sólo logging.
- Reset `3936e200` busca el objeto y pasa su puntero `+68`, tres selectores y
  applyValue a `39320e60`. El callback no demuestra que cuatro ceros borren la
  tabla, ni define los componentes o las notificaciones.
- Copy `39364ef0` no hace nada para IDs iguales. Con ambos objetos resueltos
  llama `39321a10(destination+68, source+68)`: destino recibe desde origen.
  El clear previo, snapshot, filas conservadas y eventos siguen pendientes.
- La fila ZW `3938e790` serializa el Bc hostile y entrega aggro `+4` a
  `3937e820`. Los valores/TopFlags y los 19 bytes esperados por C# no quedan
  cerrados por esa delegación.

Los tres callbacks devuelven true incluso en los no-op. Ese retorno no prueba
que se haya aplicado aggro y no autoriza un contador `Applied` ni un nuevo ack.
El parámetro ZoneClient no se usa en estos cuerpos; los resolvers compartidos y
el gate del adaptador siguen pendientes para cerrar autoridad/liveness.
No se añade un journal vacío como sustituto de la aplicación numérica.
La siguiente unidad debe cerrar los helpers de mutación y la fila ZW antes de
implementar esos efectos. El worker continúa rechazando estos WZ como capacidad
no admitida, sin emitir salidas AI ni declarar disponibilidad de combate.

## Incremento 53: stores, transferencia escalar y fila ZW

Dos unidades privadas `mutation-v3` y `mutation-v4` añaden nueve cuerpos,
1.340 instrucciones/5.163 bytes PE. Se incluyen las entradas `.pdata`
encadenadas de Reset, Add y Clear; sus callees siguen teniendo gates propios.

Reset sustituye los componentes seleccionados cuando el selector es **no
cero**, incluidos negativos. Los cuatro ceros delegan en una retirada con
reason `0x11`, cuyos efectos finales siguen pendientes. Copy con origen vacío
no limpia el destino; en otra rama conserva el suffix de sólo el primer match
del snapshot, no de todos. Friendly y Hostile preparan `[0,0,amountRaw32]` y
delegan; el tail Hostile hace además fan-out y no puede omitirse.

Queda cerrado el layout de la fila nativa ZW: dos Bc24, tres words raw32 y un
byte TopFlags, 19 bytes wire. No queda cerrado qué bits de flags se generan,
cuándo se publica una fila o cómo se elige target en empates. El límite 128
continúa siendo del perfil C#, no un clamp demostrado por ese serializer.

La [primitiva escalar Go](aggro-component-transfer-lab.v1.md) implementa la
aritmética local comprobada en `39321340`: stat signed32 convertido a f32,
suma y división por 100 con redondeo separado, componentes **unsigned32** a
f32, multiplicación, truncado i64 y suma de low32 con wrap. El guard posterior
usa la suma raw de los inputs módulo32, no la suma de deltas calculados.
El perfil RNE está declarado; no se afirma haber observado MXCSR nativo.

La función es pura, por valor y sin asignaciones en los casos medidos. Sus
50 vectores provienen de un intérprete racional independiente de instrucciones;
no son una captura DLL. No recibe comandos ni posee tabla de aggro. Siguen
pendientes validación del actor/stat, constructor de filas, thresholds,
targets, flags, eventos, retirada, propagación y ownership por sesión.
El worker conserva su rechazo de estos WZ hasta aceptar la operación completa.

Manifiestos privados: mutation-v3 SHA
`99acc18d7c2ec5792fb5c046d123b634c2a09aeaa6ad3bd8b4045a4b0607fd26`,
mutation-v4 SHA
`4d5ed3a38aab3e5d79a325c01443bc0316dfccd34a9601e57602c2d5be6d6628`.
El objetivo de AI y combate funcional permanece abierto.

## Incremento 54: gates de fila y efectos todavía pendientes

`mutation-v5` añade cinco cuerpos originales,402instrucciones/1487BPE. El
predicate `3931dd40` busca el key unsigned `unit+8` en cualquiera de tres árboles;
retorna bool en AL. No se interpreta el resto de RAX como ese booleano.

El constructor copia cero a tres componentes, pero ejecuta postproceso antes
de devolver: no se demuestra que sigan en cero justo antes del ADD del caller.
Rechaza el propio owner y delega dos gates adicionales. Cuando el tamaño es
exactamente100retira la última fila; no contiene una comparación `>=100`.
El flag de primera fila procede de un byte global mutable aún no observado.
La notificación `ZWMakeAggroTargetHostile` se construye antes de aplicar el
importe; el nombre RTTI no cierra su body/opcode.

El postproceso temporal usa resta unsigned32 y entra sólo si el elapsed es
mayor de1000. Actualiza el timestamp antes del predicate y puede ejecutar
actions0y2en orden, sin `else`. Una retirada con unit ausente todavía compacta
y modifica estado; no es un no-op general. Sus helpers de compactación,
targets, flags, eventos y gates de autoridad siguen pendientes.

Por ello no se integra una tabla parcialmente interpretada en el worker. La
primitiva aritmética sigue siendo pura y no se confunde con recibir/aplicar WZ.
Manifiesto privado `aggro-contract-frontier/mutation-v5/validation.json`, SHA
`1b997f4ad28627a9b7a06aae326f8a5868326f138890268787f8fb4624591ad7`.

## Incremento 55: integración necesaria con World

La revisión de47fuentes actuales y del catálogo de modificadores separa las
reglas numéricas originales de los datos que World entrega realmente. Una
tabla limitada a NPC o un journal de comandos no satisface la operación de AI:
faltan presencia y vida de jugadores, contexto estadístico y salidas aplicadas.
`WZUnitState` es0x0007; `WZNpcState` es0x0002. El worker todavía no admite la
primera entrada ni aplica44/45/47.

Los comandos de aggro no transportan los valores calculados AggroMul e
IncomingAggroMul. Sus IDs C# son90/62 y sus getters parten de100 más bonos;
el helper nativo toma un stat y calcula `(stat+100)/100`. Coincidir en IDs no
demuestra que se pueda pasar el total C# como bono nativo. La siguiente unidad
debe cerrar esa representación y su actualización por lease. Una extensión
compacta específica del backend Go podría transportar el contexto calculado
por World y evitar reconstruir todos los items/buffs en cada Zone; sigue
siendo una propuesta de contrato, sin implementación o aceptación implícita.

World mantiene además un mirror `Npc.AggroTable`, con consumidores de loot,
quests y suscripciones de curación. `ZWAiAggro`0x0034 valida y retransmite la
lista a SC; no reemplaza ese mirror. Reset/Copy en ZoneAuthority sólo envían
el comando y retornan. Reaplicar daño o llamar AddUnitAggro al recibir las
filas ZW produciría una segunda vía de mutación. El diseño debe fijar cómo se
sincroniza el mirror conservando esos consumidores, sin repetir daño, skills,
curación o amenaza ya calculados por World.

La auditoría propone22casos para presencia/retirada, stats, tabla/target,
doble aplicación y ownership. No los presenta como pruebas ejecutadas. El
consumidor C# de MakeHostile0x000D sí existe y retransmite CombatEngaged; esa
observación de C# no cierra por sí sola el opcode del serializer nativo.

`mutation-v6` añade cuatro cuerpos originales,340instrucciones/1263BPE:
copia de una fila completa64B, incluidos flags/padding/factor/sufijo, sin
rescaling en ese helper; un retorno con provider nulo deja el guard global
en1, y la retirada de tres conjuntos conserva efectos aún
pendientes de target/flags. No se traslada ese estado global a Go por analogía.
Manifiestos privados `aggro-contract-frontier/mutation-v6/validation.json`
SHA `9c311f5c35a512a147072f1af727d87e4cb392ec0d31494d521a92bc6c90383b`
y `aggro-world-authority-frontier/validation.json`
SHA `0394630a44f25ac0ecde093a9609b164535dc7e1885bdf8755bd1cc57cd4583f`.
La autoridad funcional de aggro continúa abierta.
