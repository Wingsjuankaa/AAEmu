# Control local de acciones H5

Implementación en curso, sin aceptación conectada todavía. El contrato de bytes
está en [acciones por vida](go-zone-actions-contract.v1.md). Se mantiene
`--lab-runtime-config config.json --run-seconds N`: la configuración selecciona
`profile: "go-zone-actions-lab-v1"` y declara `action_timeout_ms` positivo.
`go-zone-runtime-lab-v1` sigue usando H4 y rechaza los comandos de acción.

El perfil H5 inicial exige runtime World positivo, transform y spawn route
iguales al runtime, y normal Join cero o igual a ese World. Cada clave
ownerZone/normalJoin y ownerZone/actorInstance es única dentro del worker.
Son restricciones de esta cohorte, no una equivalencia universal de namespaces.
Los valores proceden del mapping validado por el resolver original de World.

Después de activar el ticket y confirmar un nacimiento, el controlador local
puede emitir `request_move` o `request_remove`. Repite todos los campos planos
del ticket usados por `activate`/`request_birth`, e incluye `actor_ref` con los
ocho campos del `GoActorRef` que publicó el evento del nacimiento: `Epoch`,
`WorldToken`, `Generation`, `LocalSession`, `ZoneID`, `InstanceID`, `ID`, `Kind`.
No se reconstruye esa referencia buscando sólo un ID reciclable.

`request_move` añade exclusivamente `move_body_hex`: 80 caracteres hex de los
40 bytes originales UnitMoves count1 + registro simple. Go valida el cuerpo
entero, usa la observación confirmada del mismo actor para el baseline y emite
el request privado por el peer H5. No interpreta la posición local WZ2 como
WORLD ni convierte automáticamente heading en radianes a bytes de movimiento.
`request_remove` añade exclusivamente `remove_delay_ms` i32 explícito, incluido
cero. Un delay positivo cruza el codec pero World lo rechaza antes del commit;
la programación diferida todavía no está implementada.

Campos ajenos al comando, referencia incompleta, otro mapping, body variable o
unión no admitida se rechazan. Un comando semántico que usa un ticket o referencia
viejos produce `control_rejected` sin enviar otra acción. JSON mal formado o
agotamiento del buzón conserva el cierre del laboratorio. El control continúa
siendo un pipe local de confianza, sin autenticación de producción.

`action_requested` acredita escritura del frame, no commit remoto. `action_ack`
incluye `action_ack` como valor separado del evento de actores. Su pose no cambia
la observación Go: el flujo normal del controlador usa otro Pump/ACK de World
antes del siguiente Move/Stop. El gate implementado comprueba revisión confirmada
y coincidencia del estado ACTUAL; no consume la muestra por acción. Si los48 bytes
observados permanecen idénticos (por ejemplo, una orden que sólo cambia velocidad
o un idle), esa muestra puede seguir siendo válida. No hay un flag ni contador
adicional por NPC para obligar el Pump. El deadline lo supervisa el mismo bucle que
atiende ambos transportes; una acción pendiente no bloquea los receipts RETIRE.

El runner [RunAa10ZoneGoActionsProof.py](../../Scripts/RunAa10ZoneGoActionsProof.py)
usa HEAD66 más overlays explícitos fijados por SHA, contexto en RAM y Linux/Docker.
Ejecuta los paquetes Go afectados y vet; no prueba por sí solo los efectos de la
fábrica, Transform ni AOI de World. Esa aceptación corresponde a la herramienta
conectada `AA10GoZoneActionsProbe`, con seams de fixtures declarados y sin login,
cliente retail ni `ZoneLoaded`.
