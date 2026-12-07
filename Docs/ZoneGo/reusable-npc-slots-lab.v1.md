# Slots reutilizables de NPC en el perfil H4

Estado: implementación candidata posterior al incremento 64. La aceptación del
ciclo de vida conectado con World requiere además el puente C#/Game y su prueba
TCP con entidades originales; el pase focal Go no los sustituye.

## Autoridad y selección explícita

El Registry del perfil anterior consume una solicitud de spawn pendiente por
NPC. Sus mensajes de solicitud son del protocolo nativo y nunca se envían por
el frontend privado. Tras RETIRE, ese Registry no vuelve a armar la solicitud;
por tanto no demostraba readmisión continua de NPC en la misma conexión.

`GoNPCSlotPool` ofrece una política separada y explícita para H4. El constructor
valida las expectativas Spawn contra el catálogo original compartido, copia sus
valores y valida un SpawnContext por valor. No modifica el Registry anterior ni
inyecta solicitudes pendientes. La configuración del CLI selecciona la política
con `reuse_npc_slots: true` en una asignación con `expected_npc_spawns` y catálogo.
El valor predeterminado sigue usando el Registry anterior. Se rechazan H1/H2/H3,
cohorte vacía y selección simultánea de ambos pools.

World sigue creando entidades y asignando ObjID, token y snapshot. El pool no
ejecuta respawn, temporizadores, creación de objetos ni efectos; tampoco emite
ZWSpawnNpc/ZWRemoveNpc o reutiliza una vida retirada. BEGIN debe traer un token
nuevo y el cuerpo WZ2 completo debe coincidir con su SHA antes de reclamar slot.
No cambia Hello, opcodes ni formato de los mensajes H4.

## Admisión, retirada y propiedad

La cohorte tiene entre 1 y 1024 expectativas, con capacidad de sesión suficiente.
Cada slot admite una vida a la vez. Se comparan el identificador del spawner,
member/part/table, template, grupo y SpawnContext con las mismas reglas de
correspondencia del lector anterior. Slots indistinguibles se eligen en orden
de declaración. Una nueva vida puede usar una expectativa libre después de un
RETIRE correcto, incluso si World reutiliza el ObjID.

Se decodifica y valida el cuerpo entero antes de cambiar el pool. Fallos de
hash, cuerpo, namespace, capacidad, generación agotada o expectativa ocupada no
consumen slots. Un BEGIN pendiente retirado no libera la vida que ya ocupa otro
slot. La retirada viva exige el handle interno del slot, ID y generación únicos
de la sesión propietaria. El owner H3/H4 purga además facts, observación y replay
de esa vida; los getters y las vidas supervivientes conservan su estado.

Un receive loop posee sesión y pool. No se expone una API pública de rearm ni
se entrega el pool a callbacks. Close vacía sus estados, libera la referencia al
owner y lo deja definitivamente inutilizable, incluso si se repite el epoch en
otra conexión. Un pool aún sin reclamar no cambia cuando falla el handshake.
No se ofrece seguridad para accesos concurrentes arbitrarios a Summary.

## Almacenamiento y límites

El pool conserva expectativas, un índice inmutable por clave de spawn y un array
mutable fijo. Cada entrada mutable ocupa 16 B en Linux amd64. No retiene otro
NPC decodificado, equipment, buffs ni cuerpo de transporte; GoActorView es el
único store del valor NPC admitido en esta política. El catálogo valida las
dependencias en el constructor; este cambio no cierra el catálogo de AI/física.

El índice privado del slot se guarda como uint16 en GoActorView y no se serializa
ni forma parte de GoActorRef. Por alineación, el tamaño medido del view actual
es 472 B en amd64; el campo también afecta al layout de los perfiles anteriores.
Los 16 B por slot no incluyen expectativas, índice, mapas de sesión, strings ni
overhead del runtime. No se presenta esta cuenta como ahorro medido de una Zone.

La whitelist es una cohorte declarada; no implica cobertura de todos los tipos
de aparición, cambios dinámicos de template o contexto, ni del manifiesto mundial.
Esas capacidades deberán ampliar su contrato y datos explícitos. La readmisión
de un snapshot no demuestra por sí sola que la Unit de World terminó o que sus
suscripciones, crédito y reserva de autoridad se liberaron correctamente.

## Validación focal inicial

El primer pase Linux Docker sobre HEAD64 más siete overlays Go pasa 44 tests
focales, incluidos cinco nuevos, y vet de entity/actorpeer/lab, sin SKIP. No repite
campañas de fuzz ni benchmarks anteriores, y todavía no construye el ELF final.
Los tests incluyen 64 vidas NPC sucesivas sobre un slot, manteniendo un Player,
observaciones y facts por vida, retirada y purga, fallo de slots ocupados,
rechazos sin consumo, generación agotada, ownership de conexión, datos de entrada
copiados y ausencia del índice interno en JSON. El CLI prueba la selección
explícita, aislamiento de asignaciones y conservación del modo anterior.

Evidencia focal: `artifacts/zonego/npc-slot-lifecycle-lab`. Integración completa,
revisión independiente y tráfico desde Game original son gates separados. No se
habilita routing productivo, AI, ZoneLoaded ni disponibilidad para jugadores.
