# Población viva con muestreo y slots reutilizables

Estado: laboratorio privado contrastado el 2026-12-06, rama `rama_10`.
Padre exacto `AAEmu/AAEmu:client_version/zone-10.0.2_r575` permanece en `78533663…`.
Perfil `world-source-lifecycle-lab-v1`; no anuncia `ZoneLoaded` ni admite jugadores.

## Integración y memoria

El planificador ya dirige anuncios reales hacia World. Un índice de próximos
despertares por placement y **un timer adaptable por Zone** sustituyen el sondeo
por NPC. El timer se desarma cuando no queda trabajo; se recalcula tras respuestas,
retiradas o nuevos deadlines. El heartbeat de laboratorio conserva su contrato.

`PlacementSampler` conserva PCG y ocupación de miembros/triángulos por placement.
Catálogo y geometría son referencias inmutables compartidas. La selección utiliza
la población reservada actual, incluyendo anuncios pendientes; al cerrar una unidad
se resta exactamente su contribución. Puede elegir otro miembro, punto, triángulo
o formación en el siguiente ciclo. No reconstruye la población completa al reponer.

El nacimiento previo usa el mismo muestreador, preservando seed/orden y cuerpos.
Las regresiones contrastan su plan completo con SQLite/escena independientes.
Un lease por unidad contiene una generación y datos de procedencia; doble liberación,
lease alterado, generación vieja y overflow se rechazan. Los errores de preparación
no consumen RNG ni ocupación confirmada.

El pool de actores reserva su peor caso completo antes del arranque:
`sum(maxPopulation * mayor roster posible del placement)`. La Zone 179 necesita
527 slots para 485 unidades de población. Los arrays de requests/actores/generaciones
y el índice libre permanecen fijos. Un grupo puede tener otro número de hijos al
reponerse: no se ata un slot de población a un tamaño de roster inicial.
El fixture sintético incluye grupos de tres/dos y un NPC individual; los tests
comprueban que cambiar de tamaño conserva el presupuesto y la ocupación.

Las generaciones de unidad y slot se distinguen de IDs World y de índices nativos
member/point/triangle. El wire no gana un nonce que no existe. Los buckets de
solicitudes indistinguibles conservan FIFO, con contexto de grupo para sus hijos.
World sigue asignando y reciclando IDs de actor; no se deduplican para toda la vida.

## Ownership y secuencia

Un anuncio reserva unidad, ocupación y slots antes de publicar sus frames. El
controlador limita población, throttle global, deadline y reposición con float32
de fuente. Un hijo rechazado no libera el slot de su grupo: todo el lease permanece
hasta que no queden actores vivos ni respuestas pendientes en esa unidad.

Las respuestas `WZNpcState`, rechazos echo y retiradas alimentan el registro y
después el controlador. Sólo el cierre completo libera ocupación/slots y reencola
una unidad. Los wakeups se actualizan sin nodos obsoletos. Cada Zone tiene un runtime
mutable propio; RunMany rechaza compartirlo entre sesiones, y no admite reutilizar
uno ya iniciado. Catálogo/escena sí pueden compartirse.

La retirada diagnóstica exige referencias con generación y valida todo el lote
antes de mutar. No representa una muerte por combate. El cierre final desactiva
trabajo, retira actores y mantiene pendientes sus solicitudes. Un NPC que llegue
después se elimina inmediatamente; facción/vuelo posteriores usan el marcador
retirado acotado del registro. Readiness de retirada sólo se emite tras cerrar
todas las unidades y recuperar todos los slots. Cancelación/errores conservan
el cleanup de mirrors de World aceptado previamente.

Los eventos por valor incluyen lease, slots, spawns, intento y uniforme/retraso de
liberación. El resumen agregado describe el final del lote; los snapshots del
controlador en cada aviso preservan el orden de cada operación. No se mantiene
historial de avisos en el runtime; el fichero de evidencia lo conserva el runner.

## Prueba real

Se cargó el manifiesto estático completo de la Zone 179: 312 placements, 485
unidades y capacidad de 527 actores. Los 16 placements temporales y uno inactivo
continúan clasificados y excluidos explícitamente; no se eliminan de la auditoría.
El arranque de este perfil pasa por la cola (máximo de fuente de 20 unidades por
placement), con separación de 1 s por spawner. No se atribuye esa secuencia al
camino nativo de arranque `SpawnAllOnce` todavía pendiente de promoción.

A los 25 s se retiraron una unidad ordinaria `100200/0` y el grupo `94251/0`.
Se respetaron sus retrasos reales: **10 s y 150 s**, sin acelerar datos para la prueba.
Los nuevos miembros/poses fueron solicitados a World por el planificador vivo.

Resultado observado en el primer pase estable:

- 819 solicitudes resueltas: 515 creaciones y 304 rechazos.
- 775 anuncios/cierres de unidades; cero reservas/wakeups/actores pendientes al drenar.
- Las cuatro vidas objetivo (dos generaciones por unidad) vistas por la API World,
  con template, ownership y XY de fuente contrastados con el origen XML.
- 507 NPCs no seleccionados conservaron sus IDs durante las reposiciones.
- Los 527 slots quedaron libres; cero sesiones o mirrors huérfanos.

Los rechazos incluyen reintentos reales del contenido que ya rechazaba World en
el nacimiento estático; no se ocultaron ni se les inventó un código de motivo.
Se contabilizan y vuelven a programar según fuente, conservando memoria acotada.

El verificador Python reconstruye la cola/controlador por placement, los leases,
ocupación de miembros/triángulos y generaciones de slot. Contrasta pesos con la
ocupación viva, muestras geométricas/formación, tiempos y cada respuesta. Un ID
World puede reutilizarse entre vidas; las observaciones se correlacionan con la
generación vigente, no sólo con el número. Se guardan cuatro observaciones de fase,
sin copiar el mundo completo cientos de veces.

Tests nuevos cubren pool y leases atómicos, generación vieja, ocupación residual,
rosters variables, grupos parcialmente resueltos, respuestas después de Stop,
cancelación TCP y aislamiento entre Zones. Un fuzzer recorre áreas/grupos,
anuncios, rechazos, creaciones, retiradas y apagado con invariantes de población,
geometría y slots. Cinco negativos/positivos Python impugnan respuestas perdidas,
liberación temprana, actor/slot/descriptor inventado y estado/deadline alterado.

```powershell
./Scripts/Test-Aa10ZoneGo.ps1 -WithSourceLifecycle -WithSpawnSchedule -WithNpcRearm -WithNpcBirth -WithWorldClock -WithWorldIntegration
# Sólo el nuevo perfil, con World privado ya disponible y sin peers:
python -B Scripts/RunAa10ZoneGoLifecycleProof.py
```

Artefactos reemplazables en `artifacts/zonego/lifecycle`, con hashes de fuentes,
tooling, imagen y ledger; el runner rechaza cambios durante la observación.
El worker corre en scratch Linux, UID 65532, read-only, sin capabilities/puertos,
CPU acotada y límite de 128 MiB. World privado conserva su imagen/proceso y el
stack normal permanece intacto. No se copian clientes, bases ni runtimes completos.

Pase final: 20 etapas y diecisiete fuzzers verdes, más 24 pruebas Python del
wrapper. Incluye bootstrap real 178/179, nacimiento 511/16, reposición anterior,
replay de 22.982 reglas, perfil nuevo y captura TCP independiente del reloj.
El nuevo perfil repitió 819/515/304 y el cierre completo con fuentes/tooling
estables. Imagen contrastada:
`sha256:8edc388463a0e4cc90c2b71db581c0458af7846f4a7437b3ef24b0b0b779ec45`.
World conserva `8f24dfdc…`; los contenedores temporales de prueba se retiraron.

## Frontera de aceptación

La capacidad demostrada es planificación/reposición de **unidades completas del
manifiesto estático**, con retirada explícita de laboratorio y rechazos/retiradas
World. No acepta muerte por skills, pausa de cadáver, supresión por señales,
recuperación parcial de grupos, horarios, AI, navegación/colisión ni gameplay.
El reloj World y los predicados horarios ya existen, pero falta conectarlos aquí,
incluyendo la frontera de hora literal 24 y los placements temporales/inactivos.

No se replica todavía snap/lift/ocupación física nativa ni se cambia el grounding
de World. La elección PCG y los IDs de grupo son decisiones de sesión Go sin
afirmar secuencia RNG/allocator nativos. El límite de 1.024 actores sigue siendo
un presupuesto explícito de laboratorio, no el manifiesto de mundo abierto final.

Los tests de asignación cero pertenecen al controlador del incremento anterior;
el envío de spawns y sus avisos/frames sí asignan memoria. Ni el pool fijo ni el
límite Docker prueban ahorro de una Zone funcional. Siguen pendientes mediciones
de carga equivalente, AI/combate, transferencias, recuperación y escala del mundo.

El perfil posterior de [población temporal](scheduled-population-lab.v1.md)
conecta reloj/horarios mediante un contrato separado; este perfil estático no
cambia su selección ni declara esa capacidad.

Siguiente: integrar señales/calendarios, cerrar muerte/cadáver y recuperación
parcial con identidad/formación existentes; completar espacio/AI y después medir
el coste equivalente. El objetivo completo continúa activo.
