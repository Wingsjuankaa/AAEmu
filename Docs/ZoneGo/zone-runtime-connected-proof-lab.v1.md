# Prueba conectada del owner único de Zone

Entrega 66, 2026-12-07. Laboratorio Linux/Docker sobre HEAD65
`588611394e804e9129caec41e650f3dbdb62117a` más fuentes propias congeladas.
El alcance aceptado es una cohorte ambient con dos copias de runtime7/8,
bootstrap normal original y H4 unidos a un estado operativo Go por asignación.

## Recorrido y resultado actual

El Tool `AA10GoZoneRuntimeProbe` usa Commons/Game/World completos compilados,
sus handlers y `MirrorZoneNpcSpawn → NpcManager.Create → Npc.Spawn/AddObject`.
Los diccionarios de contenido y managers son DATA sintética explícita. No crea
un Npc de reemplazo mediante un fixture ni sustituye los métodos de gameplay.
El dispatcher privado ejecuta Game en un hilo serial; no acredita todavía un
scheduler productivo instalado. El handler ajeno del checkout queda fuera:
se compila su blob publicado HEAD65 y los 58 archivos ajenos conservan sus SHA.

Pasan **223 comprobaciones distintas**, repartidas en 159 del recorrido sano,
21 de pérdida normal, 24 de pérdida H4 y 19 del remove inyectado. Se ejecutan
cuatro procesos Go secuenciales, con siete conexiones normales y siete H4:

| Evidencia actual | Resultado |
|---|---|
| Compilación Game/World/Commons y Tool | 0 errores, 153 avisos |
| Batería Go completa del perfil | 177 pruebas focales, vet y CLI Linux |
| Fuzz registrados | 82; no se repiten las campañas durante esta integración |
| Nacimientos observados por referencia World y H4 | 15 identidades de objeto nuevas |
| Solicitudes/WZ2 normal/snapshot H4 | 15 pares, cuerpo completo y SHA idénticos |
| Retiros H4 y ciclos de reutilización | 8, manteniendo otras vidas y ocho Tasks completados |
| Referencias retiradas recolectadas | 8 Npc y 8 Sources |
| Capturas de los proxies | 243 frames; el replay de Join se registra por separado |
| Eventos reales de la CLI | 173 |

Los 153 avisos incluyen los 152 anteriores y un CS8604 en RegisterActor:
el hook y la fábrica ya aseguran el Npc capturado, aunque su campo sea nullable.
Se conserva la fuente compilada; no se mezcla una corrección cosmética con los
fallos de protocolo. El contador de identidades observa objetos World concretos;
no se presenta como instrumentación de todas las llamadas globales a Create.

El controlador espera Joined y el índice exacto antes de Bind; el Join ACK
temprano no equivale a terminar todo el bootstrap. Ambos órdenes WZ2/H4 se
fuerzan reteniendo frames reales, sin fabricar ACK. Sólo después de la segunda
prueba existe el actor Go y el recibo sale por H4, incluso si lo liberó el canal
normal. El Source World ya tiene autoridad mientras se espera el ACK.

Durante churn se retiene el ACK de RETIRE. La limpieza Game, Delete original
y devolución del ID ocurren antes de liberarlo; la siguiente creación usa otro
objeto y token con el mismo ID. La prueba fija únicamente en el contenedor
`AAEMU_ZONE_OBJID_HOLD_MS=0`, mediante la configuración original. No acepta el
hold de producción de 60 segundos ni cambia su valor por defecto.

## Fallos y cercas comprobados

Un segundo TCP real reproduce los bytes originales del Join de una clave viva.
Se rechaza sin respuesta de bootstrap y conserva el índice, la referencia Npc
y la asignación H4 originales. No se confunde con una colisión artificial de
SessionId ni con el rechazo separado de un ticket viejo tras rejoin.

Se rompe por separado cada canal. Directory y el normal exacto se revocan y
World termina su cleanup aun cuando H4 dejó de ser Current. El proceso Go es
fail-fast: también cierra sus otras asignaciones. Los registros documentan los
dos caminos concurrentes de desconexión, sin atribuir causalidad exclusiva a
un callback cuando Go también cerró el otro socket.

El negativo de remove es un frame **inyectado**, no una salida de Go. Usa el
writer y parser originales, con cuerpo válido U24+i32 de siete bytes y delay250.
La whitelist lo rechaza antes de aplicar autoridad por ID. El movimiento y el
remove normales continúan fuera del perfil combinado hasta negociar acciones
con vida/generación. El Source y el ID se liberan una sola vez al cerrar.

El proceso sano termina por su propio límite manteniendo abierto stdin del
controlador. Los tests Go adicionales ejercitan un fd0 heredado real, una
salida por duración con ambos sockets abiertos, errores de observer y plazos
de escritura. Cerrar los estados de Zone por sí solo no se cuenta como salida
correcta del proceso.

## Historial y verificación independiente

Los tres SDK se conservan. El primero compiló y alcanzó la creación real, pero
un aviso normal de facción llegó después de RETIRE H4 y fue rechazado por una
restricción KnownID indebida. Ahora ese aviso valida sólo formato y se entrega
como diagnóstico sin mutar ninguna vida, incluso si el ID ya se reutilizó.
El segundo superó ocho ciclos y las weak references, pero el fd0 bloqueante
impedía terminar. El adaptador Linux pollable corrige ese cierre; el tercer SDK
pasa sin cerrar artificialmente el writer del controlador.

La evidencia actual está en `artifacts/zonego/zone-runtime-owner-probe`, run
`run-20261207T170136438850Z`; el Go actual, en
`zone-runtime-integration-proof-final`. ELF SHA256:
`9e23d4b153b3480d9ebfd953a991130ed93ce57e2af31f9513807ce2c26c7b88`.
Los checkers independientes reconstruyen receipts desde los frames, correlacionan
vidas/bytes/estados Go y contrastan el ledger World, el replay de Join, los
contadores de ID y las referencias recolectadas. Los informes de autor y las
revisiones fijan las fuentes, assemblies/IL, métodos y entradas por SHA.

## Lo que sigue abierto

Esta entrega no unifica aún todos los calendarios/perfiles de población ni
admite todos los contextos de spawn. El caso Join0/runtime7 tiene validación de
contrato, pero no se presenta como un recorrido conectado de este SDK, que usó
Join7/8. No hay PlayerEnter, ZoneLoaded, AI, percepción, navegación activa,
física completa ni scheduler productivo instalados. Tampoco existe una medida
de ahorro RAM/CPU de una Zone funcional equivalente. El próximo paso mantiene
este owner y añade el contrato negociado de acciones con vida; no abre las rutas
legacy por ID ni crea un segundo store para simularlas.
