# Productor World Direct desde AggroEffect — laboratorio

Este recorrido ejecuta `AggroEffect.Apply` de Game recién compilado, atraviesa
un callback opt-in, la cola V2 del frontend C#, el `zoneworker` Go de producción
y su tabla Direct, y observa el resultado en la vista C# quieta. No arranca
Game.Main ni World.Program, no integra el scheduler del juego en producción y
no habilita AI, daño, curación, crédito, loot, quests o ZoneLoaded. El registro
por defecto es null; no hay aprovisionamiento automático desde Program.

## Hook mínimo y muestra numérica

WorldIntegration pasa a ser partial; el resto de ese archivo no cambia.
`AggroEffect` conserva sus cálculos de fixed/level/charged y toma **una sola**
muestra de `Random.Shared.Next(min,max)`. Antes del cast original llama a
`TryPublishWorldDirectLabSample(npc, casterUnit, sample)`. Si queda manejada,
retorna. Si no hay registro o el callback devuelve NotHandled, el camino
anterior castea **esa misma muestra** y ejecuta las ramas existentes, incluida
la publicación nativa que clampa a no negativo. No se recalcula el valor.

El callback sólo convierte una muestra scoped después de exigir que sea finita
y esté en `[-2147483648,2147483648)`. Los extremos binary32 de ese rango son
enteros: el truncamiento int32 es definido. FixedMin=FixedMax=INT_MAX produce
muestra2^31 y se rechaza antes del cast, sin captura de getters ni comando.
NaN/Inf y un valor inferior a INT_MIN se prueban como entradas explícitas al
seam de muestra; no se anuncian como resultados de una distribución original.

El punto de entrada `TryPublishWorldDirectLab(owner,source,amount int)` sigue
disponible para un importe ya válido. El request lleva Amount int? o Sample
float?, exactamente uno presente. Un rechazo no se disfraza de importe/delta0.
Los75vectores aritméticos previos empiezan con amount int32 válido; este gate
de muestra upstream es una comprobación adicional, distinta de aquel corpus.

El perfil entrega el signed amount sin clamp. No interpreta CastAction,
hostile, charge distinto del source, fanout ni WZUpdateAggro nativo. Una prueba
usa CastAction null y amount negativo para demostrar que no depende del guard
no-null del PublishAggro legacy. Eso no asigna semántica nativa a esa ausencia.
La lógica previa de cálculo/charged del efecto sigue siendo World y puede tener
sus propios efectos antes del hook; este adaptador no los revierte al rechazar.

## Registro, scope y vida

`WorldIntegration.RegisterWorldDirectLabProducer(callback)` devuelve un token
IDisposable exclusivo por CAS. Una segunda instalación no pisa a la primera;
un token viejo no puede quitar un registro posterior. Submitted y Rejected
son manejados; NotHandled permite el camino anterior. Un fallo del proveedor
no se convierte en un segundo envío legacy. Esta primitiva Game no conoce
Directory; el adaptador es quien impone su quiescencia antes de retirar el token.

`GoWorldDirectWorldProducer` recibe Directory V2, una selección explícita de
`GoWorldDirectWorldScope(ParentWorldId,TransformInstanceId,ZoneId)`, dispatcher,
predicate de afinidad y un revocador de assignment. Endpoint se deriva de ZoneId
y TransformInstanceId. ParentWorldId es `Unit.ParentWorld.Id`, la instancia
runtime: **no** `Transform.WorldId`, que es el template. Se exige igualdad de
los tres campos, y no se permiten dos scopes diferentes para un mismo Endpoint.
No hay búsqueda global, resolución por template ni PrimaryFallback.

Register(Unit,GoWorldDirectLifeHandle) debe ejecutarse en el dispatcher World.
Valida clase, ObjID, scope y vida V2 actual, y enlaza por igualdad de referencia
de Unit, no por ObjID. Owner debe ser Npc ordinario; source Character o Npc
ordinario. La creación de Begin/snapshot desde esa Unit es responsabilidad del
caller confiable. Register no recompone un hash del cuerpo mutable por cada
operación: HP/equipo/buffs pueden cambiar después del snapshot. El probe sí
serializa BeginPlayer y BeginNPC desde las mismas instancias que luego usa el
efecto y muestrea sus getters; no sustituye una Character por otra con igual ID.

Con registro activo, sólo un scope válido, ajeno a la selección y no reclamado
por referencia, puede devolver NotHandled. Scope no resoluble se rechaza:
ParentWorld/Transform ausentes no acreditan autoridad del backend nativo. Una
Unit no registrada dentro de un scope Go también se rechaza. La referencia de
cada Unit que fue registrada permanece fenced después de Unregister/Close,
incluso si pierde su scope o cambia a otro; no se recicla por coincidencia de ID.

Se rechazan NoFight, Returning, muerte y despawn pendiente; no se infiere una
acción AI ni se manda un delta cero para ocultar esos estados. Las vidas se
comprueban por ticket/epoch/token/kind/ID/SHA actual, antes y después de capturar
los stats. Los handles no fijan una vieja revisión estadística: Directory V2
realiza los UPDATEACK frescos y el Direct serializado para cada operación.

## Dispatcher y aplicación

El constructor requiere `Func<Action,bool> postOnWorldThread`, `Func<bool>
isWorldThread` y `Action<GoPrivateAssignment> revokeAssignment`. No proporciona
Task.Run como supuesto World thread. El proveedor llamado por la cola V2
retorna un Task pronto y postea la captura al dispatcher inyectado. Allí valida
referencias/scopes/estado, lee AggroMul e IncomingAggroMul reales una vez por
actor distinto, vuelve a validar y devuelve los cuatro words getter/factor.
La relación consigo mismo usa una sola muestra idéntica para ambos descriptores.

No se mantiene un gate del adaptador durante getters, post, revocación, awaits
ni callbacks externos. La evidencia usa un thread dedicado con cola acotada
inyectado por el probe; **no** demuestra el scheduler productivo ni un hook de
World game loop. El revocador del pase real llama Network.Stop. Un caller que
inyecta otro revocador debe terminar de verdad el owner/transporte; cancelar
sólo la captura local no hace rollback de un comando que pudo enviarse.

Después de ApplyDirectAsync se observa Directory.TryGetDirect. El commit local
de diagnóstico vuelve a validar closed/bindings/vida/vista bajo su gate final:
Close/Unregister no pueden ganar entre el preflight y encolar Applied. La tarea
privada usa RunContinuationsAsynchronously; queda terminal antes de quitar su
entrada pending, de modo que Drain/Uninstall no la pierden. No se ejecuta una
continuación de usuario inline bajo el gate. Un completion es un valor histórico,
no una nueva autorización: una vida puede retirarse inmediatamente después.

No se llama a AddUnitAggro, OnDamageReceived, OnHealed, Skill.Use, DoDie,
SetTarget, SC o crédito al recibir el resultado. Tampoco se escribe Npc.AggroTable.
La única salida de este adaptador es diagnóstico por valor y observación de la
vista quieta ya validada por Directory; su firma no expone Unit/session/pool en
el completion. Los efectos de daño/curación y sus espejos siguen siendo World,
y conectar esos otros productores a una autoridad única continúa pendiente.

## Límites y cierre

Los límites son del laboratorio:1..1024 scopes únicos,1..10000 registros de
vida **acumulados** por instancia de adaptador,1..16 operaciones simultáneas y
1..1024 completions de diagnóstico. El timeout explícito está entre1ms y1min.
La cola de completions descarta el más antiguo cuando alcanza su presupuesto;
no es un journal ilimitado. El contador de submissions no envuelve longMax.

El presupuesto acumulado de Register no se repone al retirar una vida. Los
fences conservan referencias fuertes a Units completas y pueden retener sus
grafos hasta Uninstall. Están acotados por ese presupuesto; no son memoria
compacta de Zone ni una medida de ahorro. Bindings activos y completions se
acotan aparte; estos últimos contienen sólo handles/resultados/strings por valor.

Unregister elimina el binding y conserva su fence. Se recomienda RetireAsync y
su confirmación antes de llamarlo. Si todavía hay una vida o trabajo incierto,
revoca su assignment fuera del gate. Un fallo de operación o revocación cierra
localmente el productor y conserva el fence; no puede volver a aceptar efectos
porque el callback de cierre falló. Las excepciones de revocación quedan en el
diagnóstico; no se afirma que un callback fallido haya detenido la red.

Close marca el fence, cancela capturas, limpia bindings y revoca assignments.
Conserva el registro: también rechaza Units nuevas en scopes Go, referencias
obsoletas y scopes desconocidos. CloseFinished sólo se publica después de terminar
Cancel y todos los intentos de revocación. UninstallAfterQuiescence exige Close
terminado, Directory.Stopped, pending0 y bindings0. Sólo entonces retira su token
CAS, libera las referencias fenced y dispone el CTS. Dispose usa esos mismos
gates; si no hay quiescencia, falla conservando el registro y su rechazo.

DrainAsync espera el conjunto pending observado; para detener futuras entradas
se llama Close antes. El cierre no fabrica un NoChange de red ni reintenta una
operación incierta en otra vida/epoch. El dispatcher del caller debe aceptar o
rechazar con rapidez y drenar sus callbacks cancelados; un Action retenido no
puede resucitar la captura ni volver a leer getters después de su terminación.

## Prueba real y procedencia

El Tool nuevo `Tools/AA10GoWorldDirectProducerProbe` referencia los proyectos
World y Game completos; ambos referencian Commons. No vuelve a enlazar GoActors
en un assembly Tool distinto ni carga el Game antiguo del oráculo. Se compila
y ejecuta en un mismo contenedor SDK pinneado, Linux, CPU2/RAM3GiB, red none,
rootfs RO y NuGet cache RO. Contexto HEAD60 más4fuentes propias,7C# V2 congeladas
y3del Tool. Fuentes/obj/assemblies quedan en RAM; sólo persisten logs, metadatos,
CIL/hash de métodos, snapshots sintéticos y resultados. Ni Game.Main ni
World.Program se inician, no hay DB/login ni puertos publicados al host.

El CLI Go se monta por SHA `8a00af265b2644cde119b4c85f2b8c08d9de7ce6cdb575ceccef720feaf90d6f`,
sin reconstruirlo. El otro input es el catálogo sintético292B fijado por SHA.
BeginPlayer procede de SCUnitStatePacket.WriteWzBody sobre la misma Character;
BeginNPC del writer de WorldIntegration sobre el mismo Npc. El scope runtime
sintético se instala explícitamente para evitar cargar WorldManager/DB. Un
SkillManager privado con diccionarios de tags vacíos permite consultar IBuffs;
NoFight/Returning se prueban con un seam IBuffs separado, no con datos retail.

Cinco operaciones admitidas del efecto original:

| Amount y contexto | Resultado Direct observado |
| --- | --- |
|7, source150/incoming125|10.5→10,12.5→12; filaPlayer12/rev1|
|5, source150/incoming150|7.5→7,10.5→10; filaPlayer22/rev2|
|−5 con acción null, mismo contexto|delta−10; filaPlayer12/rev3|
|−1, sourceNpc=owner, getters100|filaSelf−1/rev4, una captura distinta|
|5, source getter−100/incoming100|delta−5; filaPlayer7/rev5|

Los rechazos verifican identidad por referencia, mismo ID en otra Unit, scope,
NoFight/Returning/muerte/despawn, hilo incorrecto, contador agotado, muestra
INT_MAX fuera de rango, cuatro seams raw y vidas retiradas. No producen otra
captura ni fallback legacy. El camino sin registro y un scope válido externo
conservan dos llamadas legacy controladas, separadas de los Direct admitidos.
Las filas de Npc.AggroTable y HP/MP observados permanecen sin cambios; además el
hook retorna antes de sus rutas SC/Add. No se reclama una campaña de gameplay.

Dos procesos Go negativos adicionales retienen una captura en un dispatcher
seam: timeout, límite in-flight, callback tardío y revocador que arroja excepción.
Los dos completions terminan como fallo y no hay Direct. En el segundo se verifica
el fence local y la denegación de Uninstall antes del Stop externo explícito;
no se presenta ese Stop como éxito del callback fallido. Otra prueba pausa Close
con Directory ya detenido y confirma que Uninstall no dispone el CTS a mitad del
cierre. Los Task.Run del Tool sólo coordinan esa carrera de lifecycle, no getters.

El pase final `run-20261207T115923090074Z` pasó63comprobaciones y ejecutó28
llamadas al AggroEffect original. El principal produjo5commits,20rechazos
previos (cuatro por API de muestra raw, no llamadas adicionales al efecto) y
dos callbacks legacy controlados. Los dos negativos añadieron2submissions
fallidas y3rechazos previos, sin Direct. Son3procesos Go y36eventos observados.
Se cotejaron cinco completions/resultados/vistas completos contra Go y seis
identidades CIL. FullGame/World/Commons:0errores,152advertencias existentes y
ninguna en los14overlays. Inicio11:59:23,142UTC, fin12:00:42,691UTC;79,549s.
La reconstrucción independiente comprobó4320SHA de fuente y contexto byte-exact.

El pase final y cifras exactas se fijan en
`artifacts/zonego/world-direct-world-producer-lab/validation-author.json`.
Los pases anteriores se conservan como historia: el primero usaba otro Player
fixture y precedía los fences/publicación reforzados; los siguientes añadieron
same-Unit writers, guard de muestra y CloseFinished. Ningún pase anterior se
relabela como aceptación de bytes posteriores. Los cambios propios fueron
recompilados; no se repitieron campañas Go/C# previas ni pruebas de Pak/PE.

La comparación Root de completions y vistas contra todos los words de eventos
Go, más auditoría de fuente de full build y revisión independiente, tienen
reportes separados. Esta unidad demuestra Direct firmado aplicado desde un
productor original bajo el perfil opt-in. Program/provisioning/scheduler real,
AI/target/fanout, credit mirror, daño/heal y una Zone funcional siguen pendientes.

