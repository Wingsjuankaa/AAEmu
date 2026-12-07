# Ciclo autónomo sobre el owner de Zone

Contrato de implementación en curso sobre HEAD67
`bbcca4ab119443f2e0f71bdac72376a694a750b0`. No acredita ejecución, AI completa,
navegación admitida ni ahorro funcional de RAM. Conserva H1–H5 y la autoridad
numérica/lifecycle de World. No activa Program ni ZoneLoaded.

## Captura periódica de World

API acordada de `GoZoneBackendOwner`:

```csharp
GoZoneWorldCaptureSchedule StartCaptureSchedule(
    GoZoneBackendTicket expected, GoZoneWorldCaptureOptions options,
    TimeProvider? timeProvider = null);
```

Options: Period de50ms a1min, MaxActorsPerPump de1 a128 sin exceder Capacity,
PumpTimeout de1ms a1h. Valores explícitos, sin defaults de cadencia nativa.
Sólo el ticket actual exacto puede inscribir un productor. Uno por owner:
una PeriodicTimer y un loop por Zone asignada, nunca por NPC. Las reservas del
Registry ya acotan el número de owners. No añade mapa de Units ni otra captura
de estado mutable por actor. TimeProvider es reloj del perfil; no es dispatcher.

`PumpWorldAsync` coalesce llamadas concurrentes al mismo Task por owner, también
manuales. La reserva de busy se limpia bajo gate antes de publicar el Task
terminal. Una llamada secuencial posterior sí captura otra revisión. Timer y
cadencia no ejecutan Game getters: usan el Pump y DispatchWorld provisionados.
Se conserva el round-robin de bindings. No await ni callbacks externos bajo
gates, ni espera de receipts dentro del dispatcher World.

Mientras existe una inscripción activa, MaxActorsPerPump es techo también para
llamadas manuales: un budget mayor se rechaza antes de coalescer. Start rechaza
un pump previo con budget superior, sin modificar el owner. Sin inscripción se
conserva el rango manual anterior1..10000. Una inscripción nueva con el mismo
ticket requiere Stop+Drain+Dispose completos de la anterior; el clear es por
referencia exacta, para que un callback antiguo no retire la inscripción nueva.

No hay cola de vencimientos: máximo un pump y un vencimiento coalescido. No se
recuperan ticks atrasados en ráfaga ni se crea una Task por vencimiento mientras
otra captura está pendiente. Los resúmenes son escalares (completados, busy,
timeout, cerrado/error); no clonan bindings ni filas de amenaza para métricas.

`Stop()` cancela futuras expiraciones. `DrainAsync()` reúne loop y trabajo real
en curso; `DisposeAsync` hace Stop+Drain. Stop no concede autoridad legacy ni
retira NPCs. PumpTimeout revoca el owner, despierta receipts por su cierre y
observa también el trabajo subyacente: nunca abandona una operación viva porque
terminó un WaitAsync. Revoke detiene la inscripción sin await; cleanup reúne el
productor fuera de gates y sin esperarse a sí mismo a través de la FIFO.
Una inscripción vieja nunca actúa sobre otro ticket/generación.

Este perfil sigue usando un dispatcher serial explícitamente provisionado.
TaskManager, TickManager o Task.Run no se declaran una autoridad World quiescente:
sus callbacks no excluyen todos los escritores de red/Game. La aceptación de
producción necesitará cerrar también esa frontera.

## Decisión Go y admisión de movimiento

El tick y Handle/Expire pertenecen al mismo bucle y al mismo GoActorSession.
La visita usa los slots ya existentes con cursor estable y presupuesto explícito;
no ordena el map completo ni crea otro Registry. Backpressure pending1 impide
otra acción mientras una espera ACK. No se mantienen XYZ/HP predichos por actor.
Los metadatos de ruta son acotados y pertenecen a una generación de slot, que se
limpian al retirarla o cerrar el owner.

La decisión se basa en observación WORLD confirmada de la vida actual. ActionACK
no mueve ni actualiza esa observación. El flujo autónomo espera recaptura después
de cada propuesta y verifica el progreso real antes de avanzar ruta/segmento.
No acumula distancia atrasada durante espera de ACK, CC o captura lenta.

La reutilización del planner comparte NavMesh, TerrainSurface y MotionModels,
con un workspace mutable por owner. El modelo se verifica contra el WZ2 completo
en admisión, antes de descartarlo; no se añade otro snapshot ni ModelID a todos
los GoActorView. Plantilla/stance/modelo desconocidos bloquean la política.

La ruta179 histórica en runtime0 no se reetiqueta como runtime7: necesita mapping
real de World/template/copia/origen. La celda015_014 contiene326 brushes y254
vegetaciones, además de3 decals. Un catálogo de voxel de otra selección no
demuestra que esa celda esté libre. Deben cerrarse binding, geometría, consulta
y cobertura necesarias para admitir el segmento del agente; UNKNOWN bloquea
movimiento mientras se trabaja esa dependencia. No sustituir el positivo por
una recta, altura constante o un miss sobre geometría parcial.

H5 admite ActorFlags4 en su primer subperfil. Flags5 del stepNavigation anterior
no se convierten silenciosamente a4. Un nuevo adaptador GroundSimpleSolid4Lab
puede basarse en la forma admitida y sus efectos World explícitos; no afirma
que walk/run de los comentarios C# cierre la semántica nativa. Heading dinámico
requiere contraste con la conversión original de128 pasos, no el helper127 ni
redondeo supuesto. No se cambian bytes/features de un perfil previo por inferencia.

## Gates World pendientes de la política autónoma

La locomoción necesita volver a validar dentro del dispatcher los CC, dead,
controller, stance/modelo y modificador de velocidad relevantes del original.
H4 State48 no los transporta. NoFight no significa ausencia de Root/Stun.
Una primera cohorte puede exigir MoveSpeedMul1 y rechazar otros valores hasta
su contrato ampliado; no usar fallback móvil1 por falta de datos. Estas reglas
C# World se identifican como tales, sin atribuirles paridad nativa no demostrada.

Target/CurrentTarget afecta eventos, crédito y referencias a Units; requiere
otro commit causal por vidas con cleanup y pruebas. No se implementa como un
maxTotal supuesto ni como espejo pasivo para completar una demostración.

## Validación

Primero se prueba el productor con ticket exacto, coalescencia, dos owners,
captura lenta/timeout, revocación, dispose durante receipt retenido, cleanup y
callbacks tardíos. Después se conecta el tick a la ruta/colisión admitidas y
fábrica original sin request_move manual por paso. Las pruebas sintéticas de
control no se presentan como aceptación del tránsito del mapa ni como el fin
de la migración. El roadmap y backlog completos continúan en progreso.
