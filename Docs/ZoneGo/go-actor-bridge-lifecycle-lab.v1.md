# Ciclo de vida por actor del bridge H3/H4

Este perfil separa retirar una réplica Go de finalizar una vida World. World conserva cálculo, relaciones, crédito y muerte síncronos. El retiro no ejecuta daño, heal, loot, quests ni continuaciones de gameplay desde un recibo. No instala hooks en Program, Npc.Delete ni el scheduler productivo; el caller debe declarar explícitamente el fin real y llamar desde su scheduler quiescente antes de borrar el objeto. La validación integrada y sus hashes se registran en `artifacts/zonego/actor-bridge-lifecycle-lab/validation-author.json` cuando termine el probe conjunto.

## API y propiedad

Namespace World: `AAEmu.World.Core.Relay.GoActors`.

```csharp
enum GoActorBridgeRetireMode { ReplicaOnly, WorldLifeEnded }
readonly record struct GoActorBridgeRetirementResult(
    GoWorldDirectLifeHandle Life, GoActorBridgeRetireMode Mode,
    ulong SourceStream, bool Retired);

Task<GoActorBridgeRetirementResult> RetireActorAsync(
    Unit exactUnit, GoWorldDirectLifeHandle expectedLife,
    GoActorBridgeRetireMode mode);
void RepairWorldLifeEnd(Unit exactUnit, GoWorldDirectLifeHandle expectedLife);
GoActorBridgeLifecycleSummary LifecycleSummary { get; }
```

`RetireActorAsync` **no es un método async**. Valida referencia Unit, ObjID, tipo, scope y vida completa; establece la barrera y realiza toda la limpieza Game sincrónicamente antes de retornar su Task. Los rechazos de preflight/dependencia/busy lanzan sin modificar Game ni Directory. Una preparación admitida que falla retorna Task faulted y cierra la réplica. El método privado async recibe sólo vida, modo, StreamId, Task de drain y TCS, sin Unit, Source, ActorBinding, snapshots ni closures de esos objetos. El resultado es por valor.

La vida incluye assignment exacto —Directory/serial/endpoint/epoch/profile—, token, kind, ObjID y snapshot SHA. No se sustituye por lookup de ObjID reciclado. WorldRevision, ContextRevision, secuencia wire, revisión de observación y StreamId son dominios distintos. Stream0 indica que esa Unit no tiene Source. Los contadores rechazan agotamiento, sin wrap.

El bridge admite un retiro pendiente por vez y mantiene una barrera común con ambos pumps. Mientras hay pump pendiente, RegisterActor/RegisterSource rechazan sin consumir membresía ni baseline; el caller reintenta en quiescencia. Mientras hay retiro, ambos pumps retornan Busy y los registros también rechazan. Ni registro ni retiro esperan ACK desde gameplay.

## ReplicaOnly

No elimina filas World ni suscripciones, no finaliza la Unit y no libera autoridad local. Si otra Source canónica registrada todavía tiene una fila cuya fuente sea esa referencia Unit, rechaza **antes de mutar**. El perfil de cohorte cerrada no filtra esa fila ni la une por ID a otra vida. Las dependencias fuera de la cohorte tampoco quedan resueltas por esta operación.

Si la Unit es un owner con Source, marca únicamente su lease de stream como Unsynced; Capturing y autoridad siguen activos. Después del RETIRE aceptado se puede volver a admitir la **misma Unit viva** con nuevo token/generación y `source.TryResyncBaseline(oldStream)`. Este método compara y cambia StreamId bajo el mismo gate, mantiene WorldRevision/OwnerDead y publica baseline fresco. Luego el caller registra esa vida y Source nuevas. No reutiliza un baseline dentro de la vieja vida Go ni revive un World life muerto. StopCapturing continúa siendo definitivo para esa Source; no se reactiva mediante resync.

## WorldLifeEnded

El caller debe indicar un fin de vida real después del recorrido original de muerte/crédito si lo hubo, o para un despawn vivo explícito. No se difieren ReduceCurrentHp, PostUpdateCurrentHp, DoDie ni el tail de DamageEffect. Un corpse ya pudo haber limpiado sus relaciones. Ningún ACK vuelve a acreditar o borrar crédito.

Antes de cualquier callback de limpieza se fija el escalar **Ending** en la Unit. Add, Copy, Reset, Effect, Attach y Rebind bloquean relaciones nuevas si owner, source o relación de heal observada pertenecen a una vida Ending/Ended. La limpieza por referencia sigue permitida durante Ending y para fuentes Ended; no se deja una fila antigua imposible de remover. La retirada antigua no elimina una fila ni un reverse de una Unit nueva que recicló el mismo ObjID, incluso si el owner no tenía Source.

Se invocan las API canónicas originales sobre filas exactas de los owners Source registrados y sobre las filas propias. ClearAll virtual se intenta una vez **por intento de limpieza**; si un callback lanza después de quitar una fila, se continúa con las que **aún existen**, sin repetir el callback de la fila retirada ni DoDie. Una reparación puede volver a invocar ClearAll para las filas pendientes; no garantiza repetir o reparar tails arbitrarios de callbacks. Se comprueban otra vez las referencias entrantes antes de finalizar. Esto cubre la cohorte registrada; no afirma barrer todos los NPCs o escritores públicos externos de Game.

Al finalizar correctamente: filas propias/handlers vacíos, gate quiescente y lease de Source exacto; se elimina su propio handler OnDeath, se vacía outbox, se para captura y se libera la reserva activa exactamente una vez. La Source deja de estar en Unit. **Ended** queda como fence escalar en esa Unit y no hay un registro global de referencias retiradas. `HasWorldAggroAuthority` distingue Source activa de fence Ending/Ended; por tanto SourceNULL no devuelve la referencia antigua a V2/native relay. Una Unit Ended no admite Attach/Rebind, aunque otra Unit nueva con su ObjID sí. No cambia HP ni equivale a `IsDead`.

## Fallos y reparación

La limpieza best effort agrega errores y falla la réplica aunque haya conseguido finalizar todas las relaciones y liberar la reserva. No vuelve a ejecutar efectos ni promete reparar tails arbitrarios de callbacks Game que lanzaron. Si quedan filas/handlers o no pudo finalizar una Source, conserva **Ending + binding/source en cuarentena acotada**, sin publicar Retired ni perder el control de su reserva. `LifecycleSummary.QuarantinedBindings` lo hace observable.

`RepairWorldLifeEnd` requiere bridge cerrado y drenado, binding/life por referencia exactos, stream vigente y scheduler World quiescente. Intenta solamente relaciones pendientes, finaliza y desvincula cuando se puede; no reabre la réplica ni convierte un retiro fallido en ACK. Detach legacy rechaza una vida Ending: no puede usarse para escapar de la cuarentena. Un fallo persistente necesita reparación del estado Game causante; no se oculta como liberación exitosa. La cuarentena cuenta dentro del límite de bindings; no crece como historial sin límite.

## Drain, ACK y referencias

La barrera interrumpe diagnósticos de un batch antiguo, permite consumir su request ya enviado y lo drena **antes** de Directory.RetireAsync. Esto evita la regla actual de frontend que cierra al retirar mientras hay facts in flight. No se valida después de await el scope de una Unit que el caller ya eliminó. Un fallo de core/transporte sigue cerrando; no se suprime por la barrera. Si el ACK había consumido el primer baseline de una Source superviviente, se conserva ese hecho de framing aunque se omitan sus diagnósticos del batch interrumpido.

La preparación solicita snapshots absolutos frescos de las Sources supervivientes en el mismo scheduler. `RequestCurrentSnapshot(expectedStream)` compara lease, exige quiescencia, coalesce/vacía snapshots pendientes antiguos y publica con revisión propiedad de Game. No calcula aggro ni inventa una revisión en el bridge. Así no quedan Units retiradas arraigadas por filas viejas del outbox y se pueden reconfirmar los FactsBooks invalidados conservadoramente por frontend.

Después del drain se envía el RETIRE exacto. El TCS se publica con la barrera ya retirada dentro del mismo gate, permitiendo re-admisión inmediatamente tras await exitoso. El vínculo y entradas físicas de las colas se eliminan; no se acumulan tombstones Unit. Facts y observaciones seleccionan sólo O(batch) referencias por pump. El retiro reconstruye/desvincula las colas con coste acotado por cohorte; no hay tabla adicional de componentes.

Dispose usa finally para parar sus Sources propias incluso si el drain falla. Libera sus referencias de actor/observación y descarta bindings de Source cuyo lease ya corresponde a un stream nuevo, sin detenerlo. Guarda sólo un booleano de transferencia: el Detach antiguo sigue rechazando esa atestación aunque ya no retenga la Unit/Source transferida, conservando el contrato de recuperación62. Conserva Sources **propias stopped** para el posterior Detach global explícito y bindings en cuarentena para reparación; disponer no devuelve automáticamente autoridad legacy. Un caller que conserve una Source/snapshot con Unit o un World graph aún vivo puede mantener esa Unit: sólo se promete eliminar los roots propios retirados del bridge y sus hooks, no toda referencia del proceso.

## Límites de aceptación

El pool NPC reutilizable privado de Root es una capacidad separada H4 opt-in. Debe probar retiros y nuevas snapshots de NPC autorizados en la misma sesión, sin fabricar pending Registry ni enviar spawn/remove legacy. Este documento no cambia su codec ni afirma que Go AI, percepción, target, Loaded/ZoneLoaded o hooks de población productiva estén habilitados.

El probe combinado debe distinguir ejecución nueva de regresiones históricas y conservar el source map exacto. Las pruebas de weak references retienen el Task de retiro completado y el bridge, pero retiran previamente los roots independientes del fixture. Los costes aquí son colas/referencias de cohorte y trabajo local; no hay afirmación de ahorro de RAM Zone, thread safety global del Dictionary, scheduler World desplegado ni NativeBVH/paridad gameplay.
