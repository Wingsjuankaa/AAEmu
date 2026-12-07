# Captura periódica y admisión World por owner

Implementación opt-in sobre HEAD67 `bbcca4ab119443f2e0f71bdac72376a694a750b0`.
La aceptación de ejecución se registra por separado al terminar el pase conjunto.
No instala Program, no habilita ZoneLoaded, navegación, colisión ni AI completa.

## Captura acotada

`GoZoneBackendOwner.StartCaptureSchedule(expectedTicket, options, timeProvider)`
exige el ticket actual completo. `GoZoneWorldCaptureOptions(Period,
MaxActorsPerPump, PumpTimeout)` valida periodo de50ms a1min, batch de1 a128 sin
exceder la capacidad del owner y timeout de1ms a1h. No hay defaults de cadencia.
Se admite una inscripción activa por owner. Stop y Drain no liberan por sí solos
la inscripción: tras completar Dispose puede iniciarse otra con el mismo ticket
actual. La liberación CAS usa la referencia exacta; un Dispose o callback viejo
nunca retira una inscripción nueva. Otra generación requiere su propio owner.

Cada owner tiene una sola `PeriodicTimer` y un loop. No crea timers, tasks ni
mapas adicionales por NPC. El Registry existente acota owners a su presupuesto
de claves (128 por defecto, máximo1024). El reloj sólo señala vencimientos:
los getters corren por `PumpWorldAsync` y el dispatcher World provisionado.

Las llamadas concurrentes a `PumpWorldAsync` devuelven el mismo Task. El primer
caller fija el batch de esa captura. Sin schedule las llamadas manuales conservan
su rango anterior de1 a10000. Start rechaza sin mutar si una captura manual en
curso supera su MaxActorsPerPump. Mientras existe la inscripción, toda llamada
manual o periódica exige un presupuesto que no exceda ese techo, incluso antes
de coalescer; las comprobaciones y la inscripción comparten el gate. Una llamada posterior al Task
terminal sí comienza otra captura. Busy se libera bajo el gate antes de publicar
el Task terminal. No se ocultan errores del core o del transporte.

No se encolan vencimientos mientras hay una captura pendiente. PeriodicTimer
coalesce hasta un vencimiento. Después de una captura, una espera de tick que ya
está completada satisfactoriamente al solicitarla se consume como señal retenida,
sin capturar. La siguiente espera solicita un tick nuevo; no se infiere el número
de vencimientos por duración ni fase. Las capturas rápidas conservan la cadencia
regular. No hay ráfagas para recuperar distancia o tiempo. El batch recorre los bindings
con el round-robin existente: un periodo no promete recapturar toda la cohorte.

`Summary` sólo contiene contadores escalares `Started`, `Completed`,
`CoalescedExpirations`, `Timeouts`, y `Busy/Stopping/Closed/Disposed/Error`; los contadores
no hacen wrap. CoalescedExpirations cuenta señales omitidas observadas, no estima
cuántos ticks perdió internamente el timer durante un ACK retenido.

`Stop()` cancela futuras capturas, sin revocar autoridad ni retirar NPCs.
`DrainAsync()` observa el loop y la captura real en curso; `DisposeAsync()` hace
Stop+Drain. No cancela una captura sana a mitad de receipt. El timeout revoca
el owner y cierra su assignment exacto para despertar receipts, y después reúne
también el Task subyacente antes de terminar. Si el dispatcher nunca completa,
Drain sigue pendiente: no se afirma cierre de un trabajo abandonado.

Revoke detiene el schedule sin await. La limpieza FIFO reúne el productor fuera
de gates; cada pump admitido termina su Task público antes de que esa limpieza
pueda comenzar. Un error del productor no impide intentar la limpieza local
original de Game. No se espera un receipt bajo el gate ni dentro del dispatcher.

El dispatcher serial del laboratorio es explícito e inyectado. TaskManager usa
ejecuciones asíncronas; TickManager tampoco excluye todos los escritores de red
y Game. Ninguno se declara aquí scheduler World productivo quiescente.

## Policy autónoma y datos originales

`EnableAutonomousMovementPolicy(expectedTicket, expectedStance)` sólo se admite
una vez sobre un owner H5 fresco, sin acción pendiente ni acción ya consumida.
ExpectedStance es Combat0 o Relaxed1 explícito. No se cambia la stance del NPC.
Npc inicializa Combat0; una fixture Relaxed debe usar su setter original y
declararlo como DATA. El owner manual que no instala esta policy conserva H5.

`GameNpcMovementEligibilityLab.Capture(npc, expectedScope)` exige el scheduler
quiescente del caller. Devuelve únicamente valores: identidad/template/modelo,
stance, CC y velocidades actuales. Valida el scope runtime con el capturador
original antes y después. No devuelve referencias a Unit/Buffs/Model ni instala
suscripciones. La comprobación before/after detecta cambios observados, no
garantiza atomicidad contra escritores arbitrarios o ABA.

El helper usa `ModelManager.GetActorModel` y la fila de la stance actual antes
de llamar a `Npc.BaseMoveSpeed`. Si no existen, devuelve Known=false y velocidad
NaN, sin aceptar el fallback móvil1 de Npc. Sólo el perfil de modelos ground
MovementId0/1/3, FlyMode=false y UnderwaterCreature=false es admisible. La policy
exige stance conocida igual a la esperada y al Move, no combate, BaseMoveSpeed
y producto finitos positivos y MoveSpeedMul con los bits exactos de+1.

Los CC reproducen los predicados World de `Npc.MoveTowards`: Stun, Sleep, Root,
Knockdown, Fastened, buffs del tag Shackle160/Snare27 y controller Running.
Hp<=0 y vida Ending/Ended bloquean. NoFight345 y Returning148 no se renombran
como CC nativos ni reemplazan estos predicados. Los getters originales de buffs
y stats pueden asignar memoria; no se afirma captura sin allocations.

La policy se recaptura dentro del dispatcher antes del commit. CC o controller
rechazan tanto Move como Stop: un rechazo no emite Idle y no toma control sobre
la locomoción de un skill. H5 ya fija ActorFlags4. No se llama a MoveTowards
para aplicar un segundo paso, ni se repite GetReferenceHeight, Finalize o SC.
Se conserva el apply/fanout exactUnit existente y el baseline confirmado contra
el State48 actual. Reusar una observación con State48 idéntico sigue siendo
válido; la captura entre acciones cambiadas es el workflow del controlador.

Esto es admisión World, no paridad ZoneNative. BaseMoveSpeed depende de la
stance y combate originales; el 4000 del packet de MoveTowards no se interpreta
como metros por segundo. Esta policy no convierte por sí sola un destino H5
arbitrario en un paso de velocidad o colisión demostrado. H4 no transporta los
CC/model/speed nuevos: un estado dinámico no soportado se rechaza en World;
ampliar assets del wire requerirá otro contrato. La ruta179 y su geometría
mantienen sus gates propios; la prueba producer-only no acredita tránsito.

## Validación pendiente

El freeze de fuentes y el pase Linux conjunto deben comprobar coalescencia,
dos owners, ACK retenido, timeout, Stop/Drain/Dispose y captura fresca de gates,
sin repetir las suites Game anteriores ni afirmar navegación por una fixture
sintética. Los resultados y hashes se añadirán al dossier privado de aceptación;
este documento no sustituye esos resultados.
