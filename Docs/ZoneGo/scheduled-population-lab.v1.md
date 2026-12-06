# Reloj y población temporal en Go

Estado: integración experimental en `rama_10`. Perfil
`world-scheduled-lifecycle-lab-v1`, sin jugadores ni `ZoneLoaded`.

## Funcionamiento

La población consume el reloj de juego recibido de World por WZ `0x54/0x55`;
UTC `0x85` conserva su ancla independiente. El arranque espera hora,
configuración y UTC completos. No hay reloj, goroutine ni ticker por NPC.
La muestra habitual visita únicamente los placements con ventanas o retirada
horaria. La primera semilla y las transiciones de hora literal 24 actualizan
también las puertas de los placements de día completo.

La escena 179 prepara sus 329 placements: 502 unidades y capacidad fija de
544 actores. Hay 16 placements temporales y uno inicialmente inactivo. Preparar
su geometría no los activa: el inactivo conserva su presupuesto y permanece
dormido hasta implementar el contrato de señales. El perfil estático anterior
mantiene su selección y comportamiento.

Los 16 placements temporales usan el spawner 17406 y NPC 15520: aparecen entre
22 y 7, se retiran al cruzar estrictamente 8 y tienen reposición de 10 segundos.
Cerrar la ventana de aparición no elimina los actores existentes. La retirada
libera la unidad sólo después de resolver todos sus hijos/peticiones. Una
respuesta tardía a una petición cancelada se retira, sin reutilizar antes su slot.
Al cerrar la última unidad se adelanta el primer trabajo pendiente, manteniendo
el throttle del controlador; no se retira y reaparece en el mismo despacho.

La cola Go permanece ordenada al adelantar su primer trabajo. No reproduce una
deque nativa que puede quedar desordenada al editar su primer deadline. Los
predicados de tiempo y su evidencia binaria están en
[los predicados horarios](spawner-time-predicates.v1.md) y
[el reloj World](world-game-clock-lab.v1.md).

## Prueba controlada y sus límites

El driver Python de prueba se ejecuta en un contenedor Linux separado. Reescribe
únicamente los mensajes de reloj de entrada al worker y registra sus cuerpos
originales y controlados. Retransmite Join, anuncios, retiradas y heartbeat hacia
el World privado real. No modifica la hora de `TimeManager`, las tablas ni la
escena; tampoco forma parte de la imagen normal del worker.

World aplica además `NpcScheduleGate` con su propia hora y calendarios. La primera
prueba con relojes diferentes fue rechazada correctamente por ese filtro:
los NPCs nocturnos no podían crearse de día en World. Ese resultado no demuestra
un fallo del planificador Go ni autoriza ignorar el filtro en producción.

Para aislar las transiciones de Go, el runner desactiva temporalmente el filtro
existente **sólo en el World privado, drenado y sin puertos publicados**. Conserva
sus bytes de configuración, verifica imagen/mount/perfil y reinicia únicamente
ese contenedor. En `finally` restaura los bytes exactos y vuelve a iniciar World
con su filtro normal. El manifiesto hace explícita esta condición: este ensayo
no acepta todavía la integración de calendarios con el reloj controlado.
El filtro también controla calendarios: al desactivarlo, el escenario controlado
espera 527 actores estáticos frente a los 511 aceptados normalmente, además de
los 16 nocturnos. Esos 16 estáticos adicionales no se promueven a contenido activo
del servidor normal. El ensayo directo conserva y cuenta sus rechazos.

Se prueban aparición nocturna, conservación tras el fin de aparición, retirada,
reapertura antes del retraso ordinario, hora literal 24, reapertura tras medianoche
y otra retirada. Un NPC estático se retira a los 45 segundos por entrada
diagnóstica: su deadline vence mientras 24 mantiene cerrada su puerta, y sólo
puede reponerse después de recibir 0,25. Los demás IDs estáticos deben conservarse.
Los datos de los 329 placements se contrastan con SQLite/escena independientes;
los mirrors, sus templates y sus posiciones se observan por API World.

Otra prueba, `RunAa10ZoneGoScheduledClockProof.py`, conecta directamente a World
con su reloj real avanzando y su filtro normal habilitado: no usa proxy, no
escribe configuración ni reinicia World. Comprueba las ventanas observadas,
respuestas, población y drain. Una ventana que permaneció cerrada no se exige
como nacida; sus descriptores y su presupuesto sí deben estar presentes.

```powershell
python -B Scripts/RunAa10ZoneGoTemporalProof.py
powershell.exe -NoProfile -ExecutionPolicy Bypass -File Scripts/Test-Aa10ZoneGo.ps1 -WithTemporalLifecycle -WithSourceLifecycle -WithSpawnSchedule -WithNpcBirth -WithWorldClock -WithWorldIntegration
```

Resultados reemplazables: `artifacts/zonego/temporal/temporal-proof-latest.json`,
`world-gate-override.json`, `temporal-world-latest.jsonl`, `clock-driver.jsonl`,
`world-observations.json`, `created-ledger.json` y `teardown-audit.json`.
`world-config-before.json` es un respaldo pequeño de la configuración privada.
No contiene credenciales ni copias de cliente/base/runtime completos.

## Resultado observado

El ensayo controlado del 2026-12-06 pasó sus seis fases con 560 solicitudes,
560 creaciones y 560 retiradas, sin rechazos al estar desactivado el filtro
privado. Se anunciaron/cerraron 518 unidades; quedaron libres los 544 slots,
sin reservas, wakeups ni respuestas pendientes. Se observaron por API 32 vidas
nocturnas y se conservaron los 526 IDs estáticos ajenos a la retirada diagnóstica.
La hora 24 bloqueó el trabajo pendiente y 0,25 permitió reponerlo.

La prueba directa, con el reloj real y filtro normal, pasó con 559 solicitudes,
511 creaciones/retiradas y 48 rechazos, sin huérfanos. La hora avanzó de
19,981451 a 20,03645 durante las muestras finales. Son condiciones de ese pase,
no horas fijadas por el runner. Las fuentes Go y tooling permanecieron estables.

Ambas pruebas usaron la imagen del worker
`sha256:a6c19aa8e7240476175fc6ace61b4562fac0a4b095425eb82169818c5e58ca78`;
World conserva `sha256:8f24dfdca741e20c6e5e381e35ea90f85cecf7cab461ab02da60488d99b4b7ed`.
La aceptación completa del runner controlado exige además `restored: true` y
`normal_gate_startup_observed: true` en su auditoría de restauración; el pase
de lifecycle por sí solo no sustituye esa comprobación.

## Frontera de aceptación

La retirada implementada corresponde al perfil de laboratorio sin AI/combate.
El nativo `RemoveSpawned` tiene una excepción para el valor 2 de una consulta
virtual de estado: aplica buff 10 y omite la retirada inmediata. El significado
completo de ese estado y su cierre por combate siguen pendientes. No se anuncia
paridad para esa excepción, muerte/cadáver ni recuperación parcial de grupos.
La rama está en `x2game-dev_dedicate.dll` x64 r575, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
RVA `0x346050`, siguiendo slots virtuales `0x1C8 → 0x40 → 0x80`.
Exportación existente `native-population/decompile-db0e47c979.json`, contrastada
con el PE; no se interpreta el valor 2 como un nombre de estado aún no cerrado.

Las señales WZ, calendarios, AI, navegación/colisión completas y el resto de
simulación siguen abiertos. El perfil no anuncia disponibilidad de juego.
El filtro C# reúne calendarios y ventanas diarias, y su retirada/reactivación
periódica exige `ZoneLoaded`. Antes de promover Go hay que cerrar su coordinación
con las puertas y la hora de retirada de la Zone, conservando los arreglos para
el backend nativo. El pase directo en estado `Joined` no acepta esa frontera.
El pool acotado y el límite Docker no demuestran ahorro de una Zone funcional;
faltan mediciones con contenido y carga equivalentes y escala de mundo abierto.
