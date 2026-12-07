# Autoridad de amenaza World y réplica operativa Go

Decisión de diseño: 2026-12-07. Implementación de laboratorio; no es aceptación de AI
ni disponibilidad de una Zone. Mantiene el objetivo completo del roadmap y la
libertad de rediseño autorizada por el usuario.

## Motivo observado

El incremento61 valida Direct calculado en Go y una vista C# de diagnóstico.
Esa vista no alimenta Npc.AggroTable ni constituye crédito de juego.

En el código original, Unit.AddUnitAggro calcula los factores y componentes,
mantiene relaciones, suscripciones y pertenencia inversa del jugador, e invoca
los efectos correspondientes. Npc.DoDie lee las contribuciones antes de
base.DoDie. Unit.PostUpdateCurrentHp ya ejecuta HP triggers y eventos Dungeon
antes de DoDie. DamageEffect continúa con procs, paquetes y OnDamageReceived
después de ReduceCurrentHp. Diferir sólo DoDie o sólo la escritura de Direct
no conserva ese orden.

World ya necesita la tabla para crédito, quests, taunt/rank y otros consumidores.
Conservarla y añadir una tabla Go más una segunda tabla quieta C# no elimina
ese coste. No existe una necesidad mecánica observada de que Go vuelva a
calcular los componentes que World ya utiliza.

## Reparto elegido

World es la autoridad de Damage/Heal/Direct, HP, relaciones y crédito. Conserva
sus cálculos y efectos síncronos una vez. Go posee una réplica compacta para su
simulación y AI; aplica componentes absolutos confirmados y nunca repite
factores, AddUnitAggro, skills, paquetes, quests o loot al recibir un ACK.

Una operación de amenaza originada por AI será un intent validado y ejecutado
por World. El estado confirmado retorna por la misma vía de facts. No se
interpreta esto como aceptación de percepción, target, fanout o AI nativa.

La muerte no espera red. Sus consumidores ven el estado World en su orden
actual, incluido el corte causal del golpe letal. La réplica no resucita una
vida terminal por recibir un snapshot tardío con revisión numérica mayor.
El estado operativo de una vida muerta/retirada queda vacío o inaccesible.
El estado histórico que World pudiera conservar tras el tail no autoriza AI.

## Captura y transporte

Un gate común cubre las mutaciones de los NPC seleccionados y la captura de
sus componentes/revisión. Add, ClearOne, ClearAll, Reset, Copy, NoFight/Returning
y limpieza por muerte deben quedar cubiertos. Las operaciones anidadas emiten
una versión exterior coherente; no se publican estados transitorios del loop
de Reset/Copy. Los efectos originales siguen síncronos fuera de locks de estado.

El outbox es acotado y ordenado, con snapshots desprendidos del diccionario.
Sus referencias fuertes a Units sirven para resolver la vida exacta en el
bridge World y no viajan a Go. Los IDs solos no identifican una vida. No se
espera una tarea de red bajo el gate ni se crea un journal ilimitado.

Cada snapshot de red lleva scope/epoch, secuencia de asignación, vida estable
del propietario, revisión World, baseline/terminal y las filas completas con
vidas de source y componentes signed32. No lleva factores para recalcular.
Un snapshot completo puede saltar revisiones intermedias coalescidas: sus
efectos ya ocurrieron en World. PreviousRevision debe coincidir con la última
confirmada en la réplica y NewRevision debe ser mayor.

El baseline de una nueva réplica puede comenzar en una revisión World mayor
que uno. Una resincronización no revive una vida terminal: requiere cerrar la
réplica, admitir las vidas del nuevo epoch y publicar un baseline completo.
Replay exacto no repite mutaciones ni consume otra secuencia. Retirada y
reutilización de ObjID mantienen tokens y generaciones diferentes.

El perfil implementado es H3/versión3/features0x2f, separado de ActorV1 y DirectV2.
No reinterpreta Command200/Result288 ni sus fórmulas como snapshots absolutos.
La forma binaria y los límites están en el
[contrato H3](world-threat-facts-lab.v1.md), con pruebas compartidas C#/Go.

## Fallos y aceptación pendiente

Una fila sin vida admitida, exceso de capacidad, outbox lleno o fallo de
transporte no trunca silenciosamente el estado World ni deshace gameplay.
La réplica pasa a Unsynced y deja de ser utilizable por AI. La recuperación
publica un baseline completo con propiedad nueva; no reenvía efectos relativos.
El cierre de captura tampoco devuelve implícitamente un NPC Go al relay nativo.

El [puente World](go-world-threat-facts-world-bridge-lab.v1.md) tiene evidencia
Game→outbox→frontend→Go con los tres componentes, Add/Heal/Reset/Copy/Clear,
muerte antes del ACK, replay y vidas reutilizadas. Una ejecución separada
prueba corte TCP y baseline con otro epoch; las API de cierre/lectura del outbox
protegen su stream dentro del gate de Game. Los negativos de contrato, cola y
capacidad se mantienen separados de estas ejecuciones originales. Los eventos
de contribución observados no se presentan como quests pagadas o botín real.

Esto no acepta todavía scheduler productivo, reglas de target, recuperación
completa de AI/casts, ZoneLoaded, mundo completo ni ahorro de RAM/CPU. El ahorro
se medirá con capacidades equivalentes y el coste total de World y workers.
