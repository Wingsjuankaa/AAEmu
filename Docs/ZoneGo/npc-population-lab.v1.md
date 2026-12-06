# Escena completa y población ordinaria de la Zone 179

Fecha local: 2026-12-05. Perfiles `ordinary-point-population-lab-v1` y
`world-npc-population-lab-v1`, exclusivamente en contenedores Linux privados.
ZG-006/007 siguen en progreso; no hay AI ni aceptación de población nativa completa.

## Fuente y cobertura

Se lee en su ubicación original, con hash obligatorio, el archivo retail
`game/worlds/main_world/level_design/zone/179/zone_server/npc_spawners.g`:
`e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf`.
La SQLite autoritativa se consulta read-only/immutable; no se copia ni convierte
en un segundo modelo de objetos por Zone. Se reutiliza el pack ambiental compartido.

El parser acotado conserva 329 placements (279 point, 50 area), 950 candidatos,
571 triángulos y 23 referencias de paths. Las 52 referencias de roaming incluyen
identificadores numéricos y dos nombres: no se fuerzan a enteros. Los vértices de
polígonos y candidatos alternativos nunca se cuentan como NPC adicionales.

Una proyección Python independiente contrasta **todos los campos** de los 329
registros contra Go, en orden original y con precisión float32. Identidad canónica:
`719185b8b5d91ab77728b2ec73d96495391630ec30f97f9bdf76a934adf0041f`.
Esto demuestra lectura de esta fuente; no demuestra semántica nativa de activación.
El tamaño lógico de columnas/índice es 59.648 bytes, excluidos texto, capacidad,
cabeceras de colecciones y temporales: no es RSS ni un presupuesto de memoria del worker.

El perfil sólo solicita un actor por placement point con `maxPopulation=1`,
activación `t`, tiempos propios cero, un miembro `Npc` con peso positivo y
template/escala válidos. Conserva los índices ordinarios cero ya contrastados con
C#. Una selección PCG por seed/placement permite replay de candidatos alternativos;
no se afirma equivalencia de RNG con C# o el motor nativo. Los 260 placements
elegibles de esta escena tienen exactamente un candidato cada uno.

Cada placement tiene una decisión. Los motivos siguientes son el **primer**
requisito pendiente encontrado, no conjuntos independientes de capacidades:

| Decisión | Placements |
| --- | ---: |
| Elegible | 260 |
| Bindings de grupos pendientes | 19 |
| Índices de población múltiple pendientes | 29 |
| Ciclo temporal pendiente | 16 |
| Varios miembros/pesos pendientes | 4 |
| Señal de activación pendiente | 1 |

Se conservan áreas, paths y roaming aunque su simulación siga pendiente. No se
rebaja el manifiesto final a los 260 casos elegibles. El laboratorio limita a
512 actores por sesión y rechaza excederlo antes de conectar; no es un límite
aceptado para las Zones definitivas.

## Prueba en World y equipo completo

La primera carga de 260 solicitudes descubrió un hueco real del codec: un NPC
portaba un item completo en slot 27. Tras 163 snapshots y 14 rechazos quedaron
83 respuestas pendientes y el worker falló explícitamente. Se conservó el log.

El serializador C# de producción confirma items completos en slots 27/31/32/33,
distintos del equipo compacto. Se añadieron 12 fixtures sintéticos de producción:
los cuatro slots con item vacío, base y equipo. Go conserva IDs de 64 bits,
conteos firmados, fechas, flags y el bloque PISC de 18 valores. Se validan anchos
1/2/3/4, truncados y campos siguientes, sin compartir estado mutable entre actores.
Detalles de item distintos de 0/1 siguen rechazándose explícitamente; este codec
no asume autoridad de inventario ni calcula estadísticas.

La carga corregida resolvió las 260 solicitudes: **244 NPC observados por World
y 16 rechazos** en la primera ejecución. La prueba final conserva la identidad de
cada solicitud rechazada y une cada pose World aceptada con su template y XY
retail, sumando una sola vez el origen `(14336,13312)`. World conserva la autoridad
de IDs, suelo, recursos y gates vivos. El número aceptado puede cambiar con sus
ventanas; no se codifica 244 como población esperada permanentemente.
`WZNpcSpawnFailed` devuelve el request sin razón: el harness no inventa un motivo.

La validación ampliada detectó una suposición incorrecta del harness: exigía
igualdad entre dueño de sesión y Zone espacial. El placement 27083 (template 7675)
está literalmente en `(0,0,0)` local. Su posición world `(14336,13312,0)` corresponde
al sector 224/208, perteneciente a **221** en el `world.xml` original; su dueño
continúa siendo 179. `Region.AddObject` calcula esa Zone espacial mediante
`WorldManager.GetZoneId`, separada del registro de la conexión. La prueba corregida
contrasta los sectores XML de **todas** las poses y registra el único outlier,
sin modificar el placement ni aceptar su intención de autoría como demostrada.
La identidad XML es la misma documentada para el perfil de rutas.

El worker retira explícitamente todos sus actores antes de desconectar. La API
verifica cero unidades del dueño y cero mirrors globales; después, cero sesiones.
Se ejecuta con UID 65532, `scratch`, read-only, sin capabilities ni puertos,
CPU acotada y límite de 128 MiB. Ese límite **no es una medición de ahorro** con
simulación equivalente: este perfil no tiene AI, combate, colisión ni población completa.

## Desconexión durante la ráfaga

El primer fallo dejó 78 mirrors huérfanos en el World privado: su cleanup tomó
un snapshot mientras callbacks de spawn ya recibidos seguían creando unidades.
La corrección C# añade una vida útil por conexión que serializa creación y cierre.
El cierre es permanente y, si es reentrante desde un send, difiere la limpieza
hasta acabar la operación exterior. No cambia opcodes, layouts ni reglas de juego.

El probe enlaza directamente `ZoneNpcLifetime.cs`, sin iniciar Game/World, y cubre
cierre concurrente, reentrancia, excepciones, cierre duplicado y conexiones hermanas.
La imagen World privada se construyó desde el commit `9d43e2203` más ocho overlays
propios explícitos, excluyendo las ediciones C# ajenas. Contexto fuente: 58.798.080
bytes; mismas dependencias de paquetes que la base, sin copia de cliente o SQLite.
Imagen desplegada únicamente en el laboratorio:
`sha256:8f24dfdca741e20c6e5e381e35ea90f85cecf7cab461ab02da60488d99b4b7ed`.

La imagen Go defectuosa se conservó como inyector de regresión. Contra el World
corregido volvió a fallar tras 163 snapshots y con 83 pendientes, pero quedaron
**cero mirrors y cero sesiones**. El fallo original se reproduce sin ocultarlo y
la limpieza deja de depender de que el worker complete la retirada.

El inventario fuente se regeneró tras revisar sólo los tres archivos C# propios;
los 133 opcodes WZ y 53 ZW y sus referencias permanecen iguales. No se incorporó
la modificación pendiente de sandbox en `ZoneProtocolHandler.cs` al build privado.
La cola anterior a MainWorld ready y la propiedad de otros publicadores/remirrors
requieren clausura separada; esta prueba se ejecuta con MainWorld listo.

## Reproducción y artefactos

```powershell
# World privado ya preparado, sin jugadores ni otros workers conectados:
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcPopulation -WithNpcPath -WithWorldIntegration
# Reproducir únicamente el fallo conservado y auditar su desconexión:
python -B Scripts/RunAa10ZoneGoPopulationProof.py --fault-image sha256:bbcc3cc45328a4c2faa479ccefe845bdd9c0703f0e7afb20b86c736389b3ed0c
```

Los resultados reemplazables quedan en `artifacts/zonego/population`: plan completo,
referencia independiente, poses World, ledger de rechazos, log de sesión, auditoría
de teardown y prueba del fallo. El fixture pequeño de activación y los golden
fixtures C# se versionan; las fuentes retail, bases y runtime no se duplican.
El wrapper incluye tests/vet, diez fuzzers, fixtures y probe C#, smoke de ocho
sesiones y las regresiones opcionales de bootstrap/rutas. Ningún perfil emite
`ZoneLoaded`, inicia Login o toca el cliente/ZoneHost de Windows.

En esta entrega pasaron tests/vet, los diez fuzzers de 5 s, fixtures/probe C#,
smoke, bootstrap World y rutas retail. La última fase de la ejecución conjunta
falló por la suposición de identidad espacial descrita; se conserva el manifest
fallido en `population/validation-failed-owner-assumption.json`. Tras cambiar
únicamente esa comprobación Python, la prueba de población específica pasó con
244/16, todos los sectores contrastados y teardown vacío. El manifest original
no se reescribe como exitoso. Worker probado:
`sha256:00a54b365b90390b2c88eaa317768273231b61be8b6561af6411d2628e86c723`.
