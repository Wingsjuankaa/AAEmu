# Cola y controlador acotado de población

Estado: núcleo offline contrastado el 2026-12-06, rama `rama_10`. Padre exacto
`AAEmu/AAEmu:client_version/zone-10.0.2_r575` sigue en `78533663…`.
El núcleo aún no dirige la población del worker ni acepta respawn jugable.

## Contrato implementado

`internal/spawn` separa la cola, reglas y controlador de transporte, geometría,
IDs de actor y reloj de juego. `Content.SpawnerRules` lee `min_population`,
`maxPopulation`, `spawn_delay_min/max` como valores comprobados del paquete
inmutable compartido. Un campo ausente no se convierte en cero.

La cola es un heap indexado, con una entrada como máximo por clave acotada.
Reprogramar reemplaza la entrada y cancelar la elimina físicamente: no quedan
nodos obsoletos esperando vencimiento ni historial de generaciones. Los arrays
se reservan al construir; no hay goroutine/timer por NPC ni por trabajo.

Los empates se resuelven por inserción más reciente, como el lower-bound nativo:
`VA 0x39343810` pasa el par nuevo, `0x3934DA8D..94` prepara RCX nuevo / RDX
existente, y `0x3933B700` devuelve el signo despejado de `existente - nuevo`.
La búsqueda conserva la mitad inferior cuando devuelve true: inserta antes de
los iguales. Evidencia PE exacta en `native-population/queue-comparator-latest.json`;
SHA de dedicate `8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`.

El controlador conserva estas reglas de `NpcSpawner::Update`, `QueueSpawn` y
`Spawn` (RVA `0x349F80`, `0x3438D0`, `0x348AF0`):

- Cada anuncio exitoso reserva una **unidad de población antes de su respuesta
  World**. Pending también ocupa capacidad; un grupo cuenta una unidad.
- La separación global entre intentos se comprueba antes del deadline del trabajo.
  El déficit bajo mínimo adelanta ese deadline, conservando capacidad, separación,
  activación y ventana horaria. Se devuelve `ForceMinimum` al futuro preparador.
- Un intento que falla conserva el trabajo. Los resultados síncronos explícitos
  distinguen pausas de 1 s, 60 s y 600 s; un anuncio restaura el retry del trabajo.
- Liberar una unidad cerrada devuelve un único trabajo con retraso de fuente y
  retry de 1 s. No libera ni vuelve a contar por separado cada hijo de un grupo.
- Desactivar borra trabajo en cola y conserva reservas. Reactivar reconstruye
  exactamente lo que falta, con retry explícito de 1 s inicial / 0,1 s de evento,
  sin duplicar trabajo que llegó por una liberación durante la inactividad.
- Begin/Finish tienen token y estado transitorio acotados; los resultados viejos,
  operaciones duplicadas, tiempos inválidos y overflow se rechazan.

`Finish` expresa preparación/anuncio síncrono, **no** el snapshot ni rechazo World
posterior. World no proporciona un código de motivo: no se le inventa una causa
de descriptor/colisión. La integración futura deberá cerrar ownership y llamar
a Release cuando corresponda; mientras haya un hijo vivo o respuesta pendiente
la unidad sigue reservada.

## Decisiones Go y límites

Los timestamps son milisegundos monotónicos de 64 bits desde el origen de Zone,
con suma comprobada. No se replica el overflow nativo de 32 bits ni su permiso
de intento al obtener elapsed negativo. Retroceder el reloj es un error explícito.
El orden en intervalos normales conserva el contrato contrastado.

El retraso usa resta, producto, suma y escala `1000` separados como float32 antes
de truncar a entero. El uniforme lo aporta el llamador: no se afirma identidad
con `CryRandomFloat`. La validación exige rango no negativo y conversión nativa
representable. El catálogo actual ocupa 1..604.800 s de retraso y máximos de
1..100 unidades; ninguna fila se descartó. El presupuesto de construcción Go de
65.535 unidades es explícito, no se atribuye a una anchura retail.

El mínimo es un gate por cantidad reservada, sin contar actores de grupo como
unidades distintas. Este núcleo no conoce ni modifica actor IDs, máscaras de
grupo, `enable_respawn`, pausa de cadáver, posiciones o colisión.

El análisis adicional `decompile-e847d2dddf.json` y `decompile-64072020f8.json`
confirma los callers de `HandleGroupMemberRemoved` y la retirada normal
`VA 0x39344AA0`: sólo al devolver true se decrementa la unidad y se llama
QueueSpawn (hay además un flag de supresión/desactivación en el spawner).
Eso no cierra el respawn individual de grupos con `enable_respawn`. Sus restantes
consumidores se seguirán antes de conectarlos. Los 382 grupos del catálogo usan
rosters de 1..16 hijos; 125 habilitan ese flag y 257 no. Los exports se verifican
contra instrucciones PE, sin modificar Ghidra ni ejecutar la DLL Windows.

La consulta posterior localizó `RespawnLostGroupMembers` en `0x39341EF0` y su
tick en `0x39343460`. `0x393422D0` exige flag habilitado, máscara incompleta y
ausencia del estado virtual `2` en los miembros resueltos; la interfaz concreta
y el nombre semántico de ese estado aún requieren corroboración. Mientras el gate está cerrado, el tick
renueva el ancla temporal y sortea un retraso; al abrir y vencer, pide los miembros
faltantes usando contexto/identidad del grupo existente y una transformación de
referencia. No es una nueva unidad de población completa.

`0x39340BF0` consulta el bit de presencia y `0x39340AE0` vuelve a marcarlo tras
anunciar la reposición. El tick global `0x3934A170` actualiza grupos después del
bucle de spawners: no se puede asumir que herede el gate `active` del padre.
Quedan por cerrar elección/estado de referencia, contrato del packet de esa ruta,
AI, muerte/cadáver y callbacks de recuperación. Nuevos exports verificados:
`decompile-824b315c54.json`, `decompile-f01ba250cd.json`,
`decompile-896691082b.json`; índice de strings `symbols-05e0041ff4.json`.
Esta evidencia prepara la integración siguiente, sin habilitar todavía la ruta.

## Validación reproducible

`cmd/zonespawn` acepta NDJSON acotado y reproduce reglas/acciones offline.
`Scripts/RunAa10ZoneGoSpawnScheduleProof.py` monta SQLite de sólo lectura y la
identifica por SHA; ejecuta preparación, compilación, replay y verificación en
contenedores Linux. No copia la base ni conecta World. Un modelo Python con
diccionario y búsqueda exhaustiva contrasta el heap/controlador Go.

Cobertura observada:

- 22.982 descriptores completos, 984 combinaciones distintas de reglas.
- 160.874 retrasos: cero, subnormal mínimo, dos fracciones, medio, vecino float32
  anterior a uno y uno; campos/uniformes comparados también por bits.
- 20.664 pasos: activación, reserva antes de ACK, liberación, deadline, mínimo,
  ventana cerrada, tres backoffs, reactivación y tiempo posterior a signed32.
- Tests de errores sin mutación, token viejo, overflow, máximos, cancelación y
  10.000 cambios de orden; dos fuzzers nuevos con modelos/invariantes de estado.
- Cero asignaciones por ciclo estable verificadas mediante AllocsPerRun; el
  benchmark Linux reserva/libera/reencola con `0 B/op, 0 allocs/op`.

El verificador rechaza omisiones/duplicados, campos alterados, fases perdidas y
resultados extra. Sus cuatro pruebas Python cubren el modelo independiente.
Las fuentes permanecen estables durante el replay y se guardan hashes de binario,
imágenes y artefactos. Los errores iniciales de rutas del tooling no fueron
aceptados como resultados del núcleo.

La suite final pasó 19 etapas y dieciséis fuzzers, con los perfiles previos contra
World privado y cero huérfanos. Imagen de laboratorio reconstruida y contrastada:
`sha256:8cb8cd3d26fca648770edfc340961e74e54b45b2b9377584c571416dd115e902`.
Esto entrega el núcleo offline y verifica sus consumidores anteriores; el perfil
vivo de scheduling todavía no está conectado ni se presenta como desplegado.

```powershell
./Scripts/Test-Aa10ZoneGo.ps1 -WithSpawnSchedule -WithNpcRearm -WithNpcBirth -WithWorldClock -WithWorldIntegration
python -B Scripts/RunAa10ZoneGoSpawnScheduleProof.py
```

Salidas reemplazables: `artifacts/zonego/spawn-schedule`. La cifra de cero
asignaciones corresponde al ciclo de esta estructura ya inicializada; no mide
el heap del worker, la RAM de todas las Zones ni una simulación funcional.

## Trabajo siguiente

Conectar el controlador con ownership vivo/pendiente y el pool de slots, con
selección dinámica de miembro/triángulo según ocupación. Una elección distinta
puede tener otro número de hijos: no fijar el tamaño del grupo al nacimiento.
Un deadline y una posición reutilizados por un replay no bastan para respawn real.
La integración añadirá un índice de próximos despertares por Zone sobre estos
controladores; no necesita barrer cada NPC ni crear timers por entidad.

Integrar el reloj World, retirada temporal, señales, supresión de respawn y
política de grupos/cadáveres; después verificar ciclos reales y recuperación en
World privado. Siguen pendientes AI, navegación/colisión completa, combate,
operación y carga equivalente de mundo abierto. No se anuncia `ZoneLoaded` ni se
expone este núcleo offline a jugadores como una capacidad aceptada.
