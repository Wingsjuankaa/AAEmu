# Prueba conectada de acciones por vida H5

Incremento67, base `5fbdd8a7f7c8151db3fda286926c52bf67e1359d`. El Tool
`Tools/AA10GoZoneActionsProbe` ejecuta los productores, fábrica, Transform,
relay SC y frontend reales de las fuentes Game/World actuales contra el CLI Go
de producción. No inicia Program, servicios, DB ni login.

## Ejecución y procedencia

El pase `zone-actions-probe/run-20261207T180117553312Z` terminó con exit0:
un build FullWorld Linux, cero errores y157 warnings (cuatro nullability del
Tool, sin suprimirlos). Usa22 overlays C# congelados y los ocho archivos nuevos
del Tool; cuatro helpers66/62 se enlazan por CompileLink contra HEAD66 exacto.
El handler ajeno se compila desde el blob HEAD66 y sus bytes de trabajo se
preservan. Los58 archivos ajenos y todas las fuentes verificadas quedaron iguales.

Se reutiliza, sin reconstruir, el ELF Go
`05762d185c3ef05fd0b787190bad18c42ccf9a494a79169e0d24a4f237bdd78f`
del pase203/84 registrado por Root. Esas pruebas Go no se cuentan como nuevas
pruebas del Tool. El primer SDK falló antes de ejecutar por dos referencias
privadas Region.X/Y del Tool; su contexto/log/proof se conservan en
`run-20261207T175504378966Z`, sin atribuirle aceptación.

El positivo suma223 comprobaciones, INCLUYENDO159 de vectores y las regresiones
H1–H4. Los diez modos negativos suman93 adicionales:316 en total. Son once
procesos Go,494 frames registrados y322 eventos JSONL observados; los heartbeats
hacen que esos dos últimos conteos describan este pase, no un contrato fijo.

## Casos observados

| Frente | Evidencia ejecutada |
|---|---|
| M0 | Bootstrap original y fábrica NpcManager/MirrorZoneNpcSpawn en dos copias: normal0→runtime/transform/route7 y normal8→8; bindings por clave y referencia, origen1024 explícito. |
| M1 | Move WORLD959.875→960.125; Region.Id cambia14343→15367, cambia la referencia y coincide con World.GetRegionByPos original dentro del dispatcher. |
| M2 | Replay del último Move capturado: ACK cacheado igual y ningún SC adicional. |
| M3 | Pump de observación entre comandos; Stop en mismoXYZ aplicado una vez y nuevo Stop idle NoChange sin otro SC. |
| M4 | Cliente real Ready/pintado recibe SC; lejano, noReady y otroWorld no. Bytes completos del cuerpo SC cotejados contra UnitMoveType.Read/Write originales. |
| M5 | Proxy retiene un request, deja pasar H4 nuevo y luego lo entrega: RejectedBeforeCommit y ningún efecto SC. |
| M6 | RETIRE receipt retenido: World cleanup/Delete ya ocurrió, la otra copia sigue viva y ActionACK no aparece hasta liberar RETIRE. |
| M7 | Factory nueva Unit con mismoObjID/token nuevo; replay cacheado del Remove viejo no elimina la nueva. Nuevos controles Move/Remove con GoActorRef viejo generan dos control_rejected y cero requests H5; Unit, Source y life nueva permanecen exactas. |
| M8 | Mutante etiquetado de generación del ticket: cierre sin SC; no se presenta como una segunda conexión ni como colisión SessionId. |
| M9 | EOF actor, EOF normal y deadline con ACK de commit retenido; cierre de ambos assignments. Fallo inyectado del transporte de un cliente no revierte pose ni cambia Applied a rechazo. |
| M10 | Cada killswitch de movimiento se fija antes del typeinit en un proceso separado del mismo build y devuelve rechazo precommit sin mover ni emitir SC. |
| M11 | H1–H4 exactos contra Commons TCP controlado rechazan H5; normal legacy opcode8 cerrado; baseline ausente y replay de secuencia con hash distinto probados por inyecciones explícitas. Los40 cuerpos malformados se prueban en codec, no todos por TCP. |

Los negativos son `wrong-ticket`, `conflicting-replay`, `legacy-id-move`,
`actor-eof`, `normal-eof`, `timeout`, `missing-baseline`, `client-failure`,
`disabled-relay` y `disabled-position`. Los tres últimos casos de salida normal
son client-failure y los dos disabled; el resto exige exit1 del worker por el
fallo provocado. No se confunde ese resultado esperado con un SDK fallido.

## Vectores independientes

El corpus versionado `AAEmu.ZoneGo/internal/wire/testdata/zone-actions-vectors.json`
tiene SHA `381f86c29874b67ef11106a3fbb0e531535ab2b69b3089a06764476559681ee7`:
12 casos válidos (8Move/4Remove) y40 malformados. Python genera sus bytes y SHA
desde el contrato, sin usar encoders Go/C# como expected. Los ocho cuerpos Move
también se leen/escriben con UnitMoveType original: en este corpus los ocho
reescritos son byteexact. El informe conserva ambas versiones y los bits float;
no generaliza esa igualdad a todas las cuantizaciones posibles.

Se prueba además Remove NoChange estructural válido (el productor no lo emite)
y rechazo del borde Z cuyo redondeo float32 alcanza2^22. BaselineRevision0 es
wire válido y rechazo World; NormalSessionID0 es válido. Los refinamientos y
corpus anteriores quedan conservados en history.

## Límites

Los clientes Character/GameConnection son concretos; Ready y el registro AOI
se preparan como DATA de prueba, sin login/Show de Player ni ZoneLoaded. El
transporte ISession del cliente es un seam observable y el proxy registra las
inyecciones/retenciones como tales. No se mockean métodos de Unit/Npc.
`AAEMU_ZONE_OBJID_HOLD_MS=0` sólo rige en el contenedor: no se acepta el hold
productivo predeterminado de60000ms. No se prueba entrega retail, colisión,
pathfinding, combate completo, reglas AI ni ahorro funcional/RAM de Zone.

No se ejecutan todos los interleavings ni todas las corrupciones por TCP. Las
acciones H5 usan la vida/ticket y observación confirmada existentes; no crean
freshness lease, no re-admiten BEGIN al mover y no convierten ActionACK en una
nueva observación ni en confirmación de entrega a clientes.
