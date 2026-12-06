# Generaciones de spawns en almacenamiento acotado

Estado: laboratorio privado, 2026-12-06. Rama `rama_10`; padre exacto
`AAEmu/AAEmu:client_version/zone-10.0.2_r575`, todavía en `78533663…`.
No es aceptación de respawn de gameplay ni de ahorro funcional de RAM.

## Problema y diseño

El registro inicial conservaba una única población hasta retirarla completa.
Ahora un slot puede retirarse y reutilizarse mientras otros siguen vivos. Los
arrays de requests, actores y generaciones tienen tamaño fijo por sesión; las
ocurrencias resueltas salen de los buckets pendientes. No se guarda un historial
creciente por ciclo ni se crea un timer/goroutine por NPC.

`Rearm` valida y serializa todo el lote antes de mutar; exige que cada slot esté
sin actor y sin respuesta pendiente. `RetireSlots` valida todo el lote antes de
retirarlo y admite solicitudes aún pendientes. Si su snapshot llega después,
se emite inmediatamente `ZWRemoveNpc` y nunca se registra como actor vivo.

La generación es interna: **el protocolo no lleva nonce de generación**. No se
pueden atribuir respuestas idénticas arbitrariamente retrasadas a una generación
por magia. Los buckets indistinguibles siguen consumiendo ocurrencias en orden;
se conserva el contexto de grupo para separar sus hijos. Un slot no se reutiliza
con una respuesta previa pendiente. Las respuestas desconocidas fallan cerradas.

World envía snapshot seguido de facción y, cuando procede, estado de vuelo.
Después de una retirada esas actualizaciones pueden seguir en el TCP recibido.
Se conserva como máximo un ID retirado por slot para ignorar exclusivamente
esos mensajes válidos y completos; otros IDs/truncados siguen rechazándose.
El marcador se elimina si World reutiliza ese ID. No hay deduplicación de IDs
para toda la vida ni se cambia el allocator/hold de ObjectId de World.

## Prueba real y entrega

`world-npc-rearm-lab-v1` reproduce sólo solicitudes seleccionadas del plan de
nacimiento. El diagnóstico conserva geometría/template/índices y renueva el ID
runtime del grupo; no decide muerte, respawn, señales ni horario. Se exigen todos
los hijos de un grupo seleccionado y un margen antes de la retirada final.
Los demás perfiles requieren ausencia de estos parámetros y conservan su alcance.

Sobre la población fuente completa de la Zone 179 se seleccionaron los slots
`0, 9, 10, 11`: un NPC y un grupo de tres. Tres ciclos dieron:

- 539 solicitudes: 527 iniciales y 12 reposiciones; 523 creaciones y 16 rechazos.
- Cuatro generaciones por slot seleccionado, las 16 observadas por la API World.
- 507 NPCs no seleccionados conservaron sus IDs mientras cambiaban los cuatro.
- IDs runtime de grupo nuevos en cada ciclo; no se alteró la formación fuente.
- 523 retiradas explícitas; cero pendientes, actores, sesiones o mirrors al cerrar.

La prueba registra hashes de imagen, fuentes Go y tooling; rechaza cambios durante
la observación. Recomprueba todo el plan contra SQLite/escena independientes y
usa la API World para corroborar las generaciones vivas. No confunde el resumen
interno del worker con esa observación independiente.

Hay tests de rechazo sin mutación parcial, reutilización independiente, respuestas
tardías con controles consecutivos, reciclaje de ID World, grupos fuera de orden,
límites, configuración y ciclos acotados. Un nuevo fuzzer recorre secuencias de
crear/rechazar/retirar/rearmar y comprueba contabilidad y tamaño del estado.
Los negativos del verificador rechazan generaciones perdidas/duplicadas,
templates/grupos alterados e IDs World concurrentes repetidos.

```powershell
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcRearm -WithNpcBirth -WithWorldClock -WithWorldIntegration
# Prueba aislada, con World privado disponible y sin peers:
python -B Scripts/RunAa10ZoneGoRearmProof.py
```

Resultados reemplazables en `artifacts/zonego/rearm`, incluido manifiesto de
imagen/fuentes y observaciones World. El worker final sigue siendo Linux estático,
scratch, UID 65532, sin capabilities/puertos y con mounts de sólo lectura. Sólo
se prueba en el laboratorio autorizado; el stack normal y World privado conservan
sus imágenes/procesos. No se copian bases, clientes ni runtimes completos.

La suite final pasó 18 etapas y catorce fuzzers, incluyendo perfiles previos,
bootstrap 178/179 y captura TCP del reloj. Imagen contrastada:
`sha256:d494caa2f116fac8e96a7b88daae19d234e3c66e3e8d7973552b833f65e9f052`.
La observación de cada generación se vincula a una fase con todos los snapshots
seleccionados ya recibidos; no se atribuyen cuatro vidas al mismo ID por observarlo
una sola vez. Los cinco tests del verificador corrieron en Linux tras ese ajuste.

## Continuación

La primitiva permite construir un controlador de población sin vaciar la Zone.
Faltan cola de deadlines acotada, delays de fuente y backoff, conteo por unidad
de grupo, `enable_respawn`, muestreo con ocupación mutable, señales/horarios,
recuperación y límites de ID a largo plazo. El diagnóstico reutiliza deliberadamente
la posición del nacimiento; no es un muestreador de respawn aceptado.

La consulta nativa adicional `decompile-bae9073c85.json` conserva inserción/front/pop
y reset del primer deadline. El callback de comparación `VA 0x3933B700` no está
definido como función en el índice Ghidra: se leyeron sus bytes con objdump Linux
sobre el PE exacto SHA `8936ce89…891a`, sin mutar el proyecto. `setns` comprueba el
signo de la resta de 32 bits, sin corrección de overflow. La lectura del caller
en `0x3934DA8D..94` confirma RCX = par nuevo, RDX = par existente del midpoint;
la búsqueda conserva la mitad inferior al devolver true. Se inserta antes de
los deadlines iguales. Bytes/caller y conclusión se registraron en
`native-population/queue-comparator-latest.json`. Esto no acepta aún el scheduler
completo. No se aceptó el primer export fallido.

AI, colisión, navegación completa y coste de una Zone con carga equivalente
siguen pendientes. Ni el límite de 128 MiB ni un registro con slots acotados
demuestran por sí mismos el ahorro total del proyecto.
