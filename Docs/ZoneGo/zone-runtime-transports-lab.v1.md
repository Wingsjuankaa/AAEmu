# Dos transportes, un estado por Zone

Perfil privado `go-zone-runtime-lab-v1`, entrega 66 en validación.
Se selecciona con `zoneworker --lab-runtime-config config.json --run-seconds N`.
Es mutuamente excluyente con los perfiles anteriores. No activa `ZoneLoaded`.

## Propiedad y arranque

Cada asignación abre una conexión normal WZ/ZW y otra privada H4. Los lectores
sólo entregan frames a una cola de ocho entradas. Un único bucle usa
`runtimeowner.Owner`, su bootstrap y su único `actorpeer.Engine`/pool de slots.
No ejecuta simultáneamente los workers de los dos perfiles anteriores.

El catálogo se carga una vez y se comparte como contenido inmutable. Cada Zone
conserva su propio estado mutable. Un error actual cancela todo este proceso de
laboratorio y cierra ambas conexiones de cada asignación; todavía no se acredita
aislamiento de fallos entre Zones dentro de un proceso.

El bootstrap normal y el Hello H4 no prueban que World haya unido los peers.
Después de `runtime_transports_ready`, el controlador debe enlazar las referencias
reales en World y enviar por stdin el ticket que obtuvo. Hasta entonces Go no
crea el owner ni solicita NPCs. Las entradas normales ya recibidas permanecen en
la cola acotada, sin construir un segundo bootstrap ni un registro de actores.

Stdin es un canal local de control de confianza, explícito para esta prueba.
No constituye un servicio autenticado de producción ni amplía los opcodes H4.
Debe mantenerse abierto; EOF antes del límite revoca la ejecución. El cierre
normal por duración o cancelación cierra y reúne los lectores antes de devolver.

La CLI Linux usa un duplicado nonblocking del descriptor heredado de stdin,
registrado por `os.NewFile` en el poller de Go. El segundo ensayo SDK mostró que
cerrar el `os.Stdin` bloqueante original no despertaba una lectura pendiente:
los dos owners ya estaban cerrados, pero el proceso esperaba al lector de control.
El adaptador permite reunirlo sin pedir al controlador que cierre su writer.
Se exige un pipe pollable y la variante de CLI combinada se rechaza en otros
sistemas; los perfiles anteriores no cambian. El test usa un proceso hijo real
con descriptor0 heredado y mantiene el writer abierto hasta que el hijo termina.

## Configuración y control

La configuración exige `normal_endpoint` y `actor_endpoint` diferentes, con IP
loopback explícita; catálogo con path/SHA; límites de handshake, lectura,
escritura, nacimiento, bytes retenidos y tabla de amenaza. Admite 1–32 entradas
en `zones`, cada una con capacidad y una cohorte acotada de
`expected_npc_spawns`. Este perfil todavía no sustituye el calendario completo
de población del manifiesto mundial.

Todas las dimensiones del mapping se declaran, incluso sus valores cero:
`owner_zone_id`, `normal_instance_id`, `actor_instance_id`, `runtime_world_id`,
`transform_instance_id`, `spatial_zone_id`, `world_spawn_route_instance_id`.
El primer perfil exige owner igual a spatial y runtime igual a actor instance.
Estas restricciones de cohorte no convierten los mapas de owner/spatial
diferentes en datos erróneos ni resuelven su integración pendiente.

El controlador transmite JSONL plano:

```json
{"command":"activate","owner_zone_id":129,"normal_instance_id":0,"actor_instance_id":7,"runtime_world_id":7,"transform_instance_id":7,"spatial_zone_id":129,"world_spawn_route_instance_id":0,"normal_session_id":19,"generation":10,"control_serial":31,"actor_epoch":77}
```

Los números son un ejemplo de formato. Los valores usados se obtienen del ticket
real de World; Go comprueba el mapping configurado y el epoch de su Hello ACK.
No se deducen de IP, orden de conexión ni equivalencia entre Join 0 y World 7.
Un segundo comando `request_birth` repite el ticket completo y añade `slot`, con
índice desde cero. No existe un slot implícito. Los comandos tienen un máximo de
4 KiB y cada asignación un buzón de cuatro entradas. Un ticket antiguo se rechaza
sin mutar el owner actual. Un JSON inválido o un buzón agotado cancela el ensayo.

## Nacimientos y respuestas

Sólo `RequestBirth` emite el ZWSpawnNpc del descriptor validado. World conserva
la fábrica y el asignador de IDs. El matcher une el WZ2 normal con el snapshot
H4 usando ID, descriptor y SHA; admite ambos órdenes con plazo y presupuesto.
El cuerpo normal no se conserva; sólo el H4 adelantado puede retenerse hasta
la coincidencia. Después existe un solo actor operativo, sin otra copia NPC.

La salida semántica incluye su canal de destino. Si el WZ2 normal completa un
H4 adelantado, el receipt sale por H4. Los eventos se publican después de escribir
la respuesta, y no prueban por sí solos que World haya consumido el ACK. El aviso
normal de retirada no sustituye el RETIRE con vida etiquetada. Los avisos de
facción sin etiqueta tampoco conceden autoridad para mutar otra vida por ID.

El movimiento normal sin vida etiquetada permanece bloqueado en el perfil World
optativo: puede confundir IDs reutilizados. El siguiente contrato de movimiento
debe operar sobre este mismo owner y negociar su identidad; no se habilita por
haber conectado los transportes.

## Evidencia y límites

El focal del adaptador en `zone-runtime-glue-lab/proof-latest.json` ejecutó tres tests
principales, cuatro recorridos TCP, dos escrituras bloqueadas, vet y compilación
de la CLI en Linux/Docker.
Comprobó cero spawns antes de activación, ticket antiguo sin envío, ambos órdenes,
receipt por H4 y cierre de ambos canales por EOF normal o del controlador,
panic del observador después del ACK o durante el cierre cancelado. El error del
observador se conserva incluso cuando el contexto ya terminó; no se promete
interrumpir callbacks arbitrarios que no retornan. Los plazos de escritura se
limitan por el menor plazo de handshake, contexto y escritura ordinaria.
Su manifiesto fija HEAD65 más diez overlays; no incluye cambios ajenos.

Esos primeros manifiestos y las dos primeras compilaciones quedan como historial
de sus revisiones. La entrega incorpora después la corrección del aviso de facción
tardío y del stdin heredado; el dossier integrado actual debe fijar esos cambios
y el test de pipe real antes de aceptar la CLI. No se reutilizan los fallos SDK
como aceptación actual ni se esconden cerrando el pipe desde el fixture.

La prueba integrada con la fábrica C# original y el despacho World se registra
por separado. Este documento no presenta los peers sintéticos Go como prueba de
esa fábrica. Tampoco acredita AI, navegación activa, todas las reglas de spawn,
economía, readiness, ahorro funcional de RAM, Control Center ni despliegue a
jugadores. La evidencia final debe contrastar sus fuentes exactas antes de aceptar
la entrega.
