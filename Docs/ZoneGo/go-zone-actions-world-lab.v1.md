# Acciones H5 aplicadas por World sobre una vida exacta

Implementación candidata sobre HEAD66 `5fbdd8a7f7c8151db3fda286926c52bf67e1359d`. Este documento fija fuentes y alcance para la compilación conjunta: aún no acredita ejecución C#, SDK ni aceptación conectada. El layout normativo está en `go-zone-actions-contract.v1.md`; H1–H4 conservan sus formatos y rutas. No hay activación Program, modificación de ZoneProtocolHandler, AI, navegación, terreno, física ni readiness de cliente.

## API y protocolo

`GoActorProfile.WorldActionsV5=4` negocia Hello32 `AA10GOH5`, versión5 y features exactas `0xef`. Los helpers por conjuntos admiten H5 como extensión de observaciones H4 y Facts H3; Direct mecánico sigue exclusivamente H2. `GoPrivateActorOptions.ActionTimeout` es obligatorio de1ms a1h en H5, y cero en los perfiles anteriores.

`GoZoneActionProtocolWire` expone EncodeHello/ReadHello, EncodeRequest/DecodeRequest, EncodeAck/DecodeAck, ParseMoveBody/EncodeMoveBody y BaselineDigest. Request216/ACK224 usan los offsets del contrato, opcodes privados0x7f09/0x7f0a y magics AA10ZAR1/AA10ZAA1. Ticket tiene8u32+3u64, separado del ticket local con referencias de transporte. Life48 es NPC en esta cohorte. EOF, reserved, tipo, unión y contadores se validan antes de despachar.

DTOs readonly: `GoZoneActionTicket`, `GoZoneWorldMove`, `GoZoneActionRequest`, `GoZoneActionAck`. Move conserva también el body40 original en cinco palabras u64 por valor, sin array prestado: decode→encode no vuelve a cuantizar el request ni cambia su SHA. El codec admite los tres status estructurales para ambos kinds, incluido Remove NoChange sin effects; el producer World sólo emite Remove Applied o Rejected, y un delay positivo siempre exige Rejected. El DTO semántico debe coincidir bit a bit con esos valores si se proporciona WireBody. Un caller directo se normaliza por el mismo encode/decode del transporte antes de aplicar. El codec C# asigna buffers acotados por mensaje; no se afirma cero allocations.

`Task<GoZoneActionAck> GoZoneBackendOwner.ApplyActionAsync(GoZoneActionRequest request)` utiliza únicamente Birth/Npc ya propiedad del backend, no busca autoridad porID. Un pending y un último resultado por owner, secuencia exact-next, replay por SHA y cache sin otra tabla NPC. Los metadatos H5 son por owner/transporte, no se agregan32B a cada actor. La reserva de busy se elimina bajo el mismo gate antes de publicar Task terminal, para permitir el siguiente comando tras await.

## Recepción, commit y retirada

La recepción H5 es síncrona sólo para framing/decodificación y registra un trabajo fuera de monitores. Su worker es independiente de la FIFO frontend de productores: ésta sigue procesando Facts/observaciones y receipts RETIRE mientras la acción espera. No hay await bajo gate, ni callback World bajo un monitor de Directory. No se llama Task.Run para fingir scheduler World. La reserva proporciona el dispatcher serial explícito de World; todos los accesos/mutaciones Game de la acción ocurren ahí.

Se comprueba ticket completo, conexión normal exacta, assignment, generación y Life antes de encolar y dentro del dispatcher. Allí se verifica también `ReferenceEquals(exactWorld.GetBaseUnit(id),exactNpc)`: es comprobación local de registro, no resolución de Unit porID ni sustitución de la referencia titular. Un Unit viejo con ParentWorld todavía asignado no hereda el ID de otro.

Baseline usa SHA256 de los128B canónicos AA10ZAB1, epoch/scope/Life/revisión y estado48 original (Hp/Mp i32, scale/pose/rotación f32 con bits). World exige sync confirmado y misma revisión, y compara contra captura ACTUAL antes del primer write. No guarda otro estado o hash por actor. Revision0/digest arbitrario son ausencia estructuralmente válida y producen RejectedBeforeCommit. Baseline positivo stale o estado físico fuera del perfil también rechaza sin mutar. ACK repite EXACTAMENTE los40B baseline del request en todos los status; no es rebase ni una actualización de la observación Go. Un nuevo Move/Stop normal requiere pump y ACK de observación fresca.

Move aplicado conserva status1/effectPose; idle equivalente status2/effects0; rechazo status3/effects0. Los tres llevan pose WORLD actual finita y rotación empaquetada por el getter original de movimiento. Si ni siquiera existe pose válida para responder, se cierra, no se fabrica un ACK. Captura usa el contrato de scheduler quiescente; no pretende atomicidad contra escritores arbitrarios.

Remove delay i32<=0 reutiliza internamente RetireAsync sobre la misma Birth exacta; no encola otra operación detrás de sí misma. Cleanup Game/fence/relaciones, Delete e ID release original ocurren antes del await RETIRE. ACK Applied/effectRetireCompleted sale sólo tras receipt. Delay>0 devuelve RejectedBeforeCommit sin temporizador. Remove siempre lleva pose, rotación y baseline cero. ActionACK se correlaciona por pending exacto aunque el target ya esté retirado; sólo el receipt H4/H5 retira la presencia Go. No DoDie, loot ni crédito por ACK.

Timeout/EOF/error cierran el assignment y revocan ambos peers a través del observer backend existente; cleanup local no espera un receipt sano. Toda tarea/fallo queda observado. Excepción tras el primer write es commit incierto y fail-close, nunca rollback o rechazo 'sin cambio'. Replay no repite Transform, fanout, Delete ni releaseID.

## Extracción del movimiento original

Se comparte el mismo fanout existente mediante FanoutMovementEntries. La ruta legacy lo llama con exactUnit null y conserva exactamente su lookup y filtros anteriores. H5 usa el overload `WorldIntegration.IsStreamedUnitForClient(Character,Unit)` que exige World exacto y registro exacto, luego el criterio original de MirrorNpcStatesSentIds/UnitIsVisible. Ready, filtro de propio actor/conductor, writer SCUnitMovements, partición400 y diagnósticos se conservan. El stream de clientes sigue siendo el existente porID, no un nuevo protocolo de vidas ni una promesa de entrega atómica.

H5 admite NPC ambient vivo y mirror, sin Parent/StickyParent, hijos ordinarios/sticky, fly/swim ni DisabledSetPosition. `Transform.HasAttachedChildren` sólo expone un bool readonly sobre ambas listas; no cambia math ni Finalize. Respeta los killswitch AAEMU_DISABLE_ZONE_MOVE_RELAY y AAEMU_DISABLE_ZONE_SLAVE_POS antes de mutar.

La altura se comprueba también después del redondeo f32 del encoder: q debe caber en22bits, evitando el wrap del writer legacy junto al borde4096 sin cambiarlo. Se valida/simple-serializa SC antes del primer write y se preserva ShouldSuppressIdle→RememberRelayedMotion incluso cuando suprime. Si aplica, se mantiene literalmente Transform.Local.SetPosition con MathUtil.ConvertDirectionToRadian→FinalizeTransform→diagnóstico original. No se sustituye por Unit.SetPosition directo: su orden afectaría callbacks/underwater. Finalize tiene efectos originales de región/visibilidad y SetPosition; no se presenta como setter reversible. El resultado se cachea después de ese commit y antes del fanout/ACK; fallos de envío no ejecutan la acción otra vez.

Un stop después de mover se transmite aunque XYZ no cambie y Finalize retorne temprano. Otro idle equivalente usa el epsilon y facing circular128 originales. TipoUnit, flags2/4 y ActorFlags4; no se inventan límites de velocidad, delta, timestamp, stance o alertness. Coordenadas WORLD representables: sin ShiftLocalToWorld ni heurística de2km. Heading i8x3 original de128 pasos; no helper127 ni conversión Go asumida desde H4 radians.

## Mapping y evidencia pendiente

NormalJoin0→runtimeWorld7 se valida por ResolveWorldForZone y mapping original; su spawnRoute es7 por ParentWorld.Id, no0. El segundo owner usa otra clave normal8→runtime8. No se permiten dos reservas de la misma clave(zone,normal0), ni se deduce mapping de orden/IP.

Dossier `artifacts/zonego/zone-actions-world-lab/source-freeze.json` fija todos los fuentes propios y dependencias de contrato/golden. El SDK será único y conjunto con el Tool de Regression; no se repetirán campañas previas por observación. Debe cubrir Move/observación/Stop/NoChange, AOI/SC original, replay, stale baseline, badlife/scope/bytes/seq, retiro con receipt retenido, reuse y EOF. Readiness armado y dispatcher inyectado son seams declarados, no login/ZoneLoaded ni scheduler productivo. El objetivo de población/AI/movimiento completo sigue pendiente.