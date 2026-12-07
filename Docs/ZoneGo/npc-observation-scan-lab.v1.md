# Visita acotada a las observaciones de NPC

Prerrequisito del ciclo de simulación sobre HEAD67
`bbcca4ab119443f2e0f71bdac72376a694a750b0`. No instala un tick autónomo ni
admite navegación, colisión, selección de objetivos o una Zone funcional.

`GoNPCSlotPool.NPCSlotRef(slot)` resuelve la vida actual desde el pool y el
almacén de actores existentes. Comprueba la generación completa de la sesión;
un índice de slot nunca sirve como identidad de vida. Un slot vacío, pendiente,
retirado o de otra generación no devuelve una referencia reutilizable.

`runtimeowner.Owner.ScanNPCObservations(ticket, now, budget, scratch)` recorre
los slots existentes en round-robin con un cursor escalar por owner. Cada slot
visitado consume presupuesto, incluidos huecos y actores sin observación. Sólo
produce referencias y observaciones confirmadas del mismo Engine; no usa la
posición local del snapshot WZ2 como fallback de una observación WORLD ausente.
El scratch es transitorio y lo aporta el caller. Se limpia su cola utilizada
para no devolver datos de otra visita. El método se ejecuta en el mismo bucle
semántico que Handle/Expire; no admite escritores concurrentes.

No hay un segundo Registry, mapa de NPCs, ordenación de actores ni temporizador
por NPC. La visita no cambia la pose, la revisión observada ni el progreso de
una ruta. Tampoco concede autoridad para emitir una acción H5. Un planificador
posterior necesitará sus propios gates y esperar recaptura World tras el ACK.

## Coste del guard de vencimientos

El guard común del owner mantiene una cota escalar `nextExpiry`. Cada nueva
solicitud de nacimiento o contexto reduce esa cota si corresponde. La retirada
de una operación puede dejar una cota antigua anterior al próximo vencimiento;
esa cota conservadora es válida. Cuando se alcanza, se recorre el conjunto
pendiente, se comprueban sus vencimientos y se recalcula la cota real.

Así, una visita habitual cuesta O(budget), sin recorrer antes todos los slots
y contextos. La recomputación al alcanzar una cota cuesta O(slots + contextos);
no se presenta como un límite constante en todos los casos. El deadline de una
acción pendiente sigue comprobándose por separado en cada llamada. Se conserva
el tratamiento original: un ticket obsoleto se rechaza sin cerrar el owner;
un reloj inverso o un deadline vencido sí lo cierran.
`Summary()` mantiene su coste anterior y no está optimizado por este cambio.

No se añaden campos por NPC a `GoActorView` ni al slot. El test de la visita
estable mide cero asignaciones; no mide los costes de captura Game, red,
serialización de diagnósticos ni memoria de una Zone completa.

## Evidencia de laboratorio

La regresión focalizada pasó 111 tests de entity/runtimeowner, vet y build del
CLI Linux. El pase ampliado de `Scripts/RunAa10ZoneGoAutonomyProof.py` pasó
207 tests de los siete paquetes seleccionados, vet y build estático. Ambos
compilaron las mismas cinco fuentes nuevas o modificadas y produjeron el ELF
`fa7277ca423ef16e838a77ae5c6073b51a4073d0856e3703143cbfebb5168096`.
Los manifests privados conservan contexto exacto, hashes y límites Docker.

Se comprobaron slots dispersos, ausencia de observación, revisión WORLD frente
a WZ2 local, reutilización del mismo ID con otra vida, corrupción de generación,
ticket y presupuesto inválidos, retiro/cierre, cota antigua que debe recalcularse
y vencimiento de acción no ocultado por la caché. No se repiten aquí las suites
históricas completas ni se convierten los contadores de tests en etapas cerradas.

El siguiente paso funcional sigue descrito en
[el contrato del ciclo autónomo](npc-autonomous-owner-contract.v1.md). ZG-006/007
y el objetivo de migración completos permanecen en progreso.
