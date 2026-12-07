# Coordinador y receptor de hechos de amenaza H3

Estado: perfil optativo de laboratorio, sin Program, AI o ZoneLoaded habilitados.
Implementa la [autoridad World](world-threat-authority.v1.md) mediante el
[contrato H3 y tabla absoluta](world-threat-facts-lab.v1.md). No usa el cálculo
Direct V2 para volver a aplicar valores que World ya confirmó.

## Sesión y vidas

Hello H3 exige versión 3 y features 0x2f exactos. V1/H1 y DirectV2/H2 conservan sus
representaciones. El actor core tiene un único stateOwner que reclama su estado
mutable; no admite el bypass de sus métodos públicos mientras un coordinador
lo posee. Close del core cierra primero el store del coordinador y libera vidas
y pool. La interfaz común no entrega punteros mutables a otro consumidor.

El coordinador H3 exige un core nuevo, sin pendientes ni actores. Resuelve cada
vida por ObjID, tipo, token y SHA del snapshot contra la sesión viva; la generación
y sesión local las aporta el core. Stats y ContextRevision no intervienen en los
componentes ya calculados. Un UPDATE de getters no vuelve a escalar ni invalida
esa tabla numérica. Actor RETIRE purga las relaciones antes de entregar su receipt;
un fallo posterior a retirar el actor cierra todo sin fabricar el ACK.

## Aplicación y ACK

Snapshot completo, scope y vidas se validan antes de aplicar la tabla. Se calcula
el SHA del cuerpo canónico y se entrega al store con las vidas locales resueltas.
El baseline de un propietario nuevo puede empezar con WorldRevision mayor que 1.
Los siguientes snapshots requieren PreviousRevision coincidente y una revisión
mayor; permiten coalescer estados intermedios cuyos efectos ya ocurrieron en World.

La tabla conserva Damage/Heal/Direct signed32 por valor, sin factores o eventos.
Su replay comprueba cuerpo y DTO resuelto; no avanza dos veces. Las retiradas
invalidan replay afectado, sin inventar una revisión World. Una marca OwnerDead
deja el estado operativo vacío y terminal para esa vida. Una revisión mayor no
la reactiva; una nueva encarnación requiere vida nueva.

El ACK se construye después del commit y se coteja con scope, secuencia,
revisiones, vida, flags, filas y SHA devueltos por la tabla. Un fallo de esta
correlación o de construcción cierra los stores y no entrega un ACK parcial.
Esto no revierte el gameplay que ya ocurrió en World.

## CLI y transporte

`--lab-actor-config` selecciona `go-private-world-threat-facts-lab-v3`. Requiere
`world_threat_facts_limits` con `max_owners` 1..10000,
`max_rows_per_owner` 1..128 y `max_relations` 1..4096. El endpoint sigue siendo
loopback explícito y las asignaciones, catálogo y plazos se validan antes de
conectar. Las cotas se copian por sesión. Mezclar límites DirectV2 con H3 o usar
sus opcodes fuera del perfil correcto se rechaza.

El receptor lee snapshot 0x7f05, aplica el coordinador y escribe ACK 0x7f06 después
del commit. El evento `world_threat_facts` ocurre después de escribirlo: contiene
el ACK y un snapshot desprendido de las filas realmente guardadas, no la entrada
sin aplicar. No prueba recepción remota ni concede readiness. `closed` muestra
los actores y la tabla ya purgados. Los campos H3 cero se omiten en JSON V1/V2.
Los observers son síncronos y deben retornar pronto; no son gameplay callbacks.

No se crea una goroutine por NPC ni por ACK. Cada sesión tiene un receive loop;
cancelar interrumpe su red y la salida revoca sus stores. ReadTimeout limita el
siguiente frame completo, no se reinicia por fragmento. Un fallo de un peer
cancela los siblings en este perfil acotado, sin fallback nativo automático.

## Evidencia y alcance

`world-threat-facts-core-lab/proof-latest.json` fija ocho overlays Root y cuatro
dependencias H3 sobre HEAD61. Pasan 18 pruebas focales y vet, incluidas las
regresiones V1/V2, baseline/revisiones con saltos, componentes absolutos, copias
desprendidas, rechazo de vidas/scope, terminales y retirada/reutilización de IDs.
El pase previo de Hello completó 104811 ejecuciones fuzz con semilla H3 nueva.
No se repiten campañas históricas para atribuirles trabajo nuevo.

`world-threat-facts-peer-lab/proof-latest.json` añade cuatro overlays de runtime.
Pasan 19 pruebas de peer/arranque y vet; incluyen componentes confirmados pese a
getters diferentes de 100, replay, terminales, cierre, cotas y exclusión de perfil.
El CLI Linux compilado se reutiliza por SHA en la integración C#; no se reemplaza
por un cliente efímero. La prueba Game→outbox→frontend→Go y su auditoría de
resultados tienen evidencia separada en el
[puente World](go-world-threat-facts-world-bridge-lab.v1.md), incluida la muerte
sin esperar al ACK y la recuperación tras cortar TCP. Esas pruebas no se cuentan
como casos del pase Go de 19 ni como repetición de sus campañas.

Estas pruebas no aceptan física, target, intents de AI, mundo completo,
autenticación remota, issuer durable ni ahorro de una Zone funcional. Tampoco
aceptan que la memoria acotada de la tabla equivalga a RSS de todo el servidor.
