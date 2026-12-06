# Ejecución de control de spawners en población viva

Conecta parte del [contrato nativo de nueve ramas](spawner-signal-contract.v1.md)
con el runtime que comparte [asociaciones de torres/calendarios](source-control-shared.v1.md).
El objetivo completo sigue abierto; este incremento no acepta waves, skills,
calendarios vivos, AI, estado protegido ni recuperación parcial de grupos.

## Estado mutable y acciones

El catálogo y el plan frío permanecen compartidos e inmutables. Cada placement
con población propia conserva el flag de handler habilitado; su estado activo
se obtiene del controlador existente. `ControlPolicy` expone los valores vivos
tras arrancar. No se añade un mapa de IDs duplicado por Zone: la ruta infrecuente
de comandos recorre los placements propios y reutiliza el índice del plan frío.

`ApplySpawnerSignal` decodifica WZ 0x70 antes de cualquier cambio. Aplica los gates
de torre y calendario usando **Reason.Type**, de forma independiente, y conserva
la distinción entre handler habilitado y spawner activo. Los eventos desconocidos,
IDs ausentes y gates cerrados devuelven una disposición explícita sin mutación.

| Evento ejecutado | Resultado |
| --- | --- |
| 1 | Activa, limpia trabajo y reencola unidades faltantes con retry de 100 ms; conserva unidades reservadas. |
| 2 | Desactiva y limpia trabajo; conserva actores y respuestas pendientes. |
| 4 | Desactiva, limpia trabajo y cierra el handler; conserva actores y respuestas pendientes. |
| 5/7/8 | Cubren el déficit inmediatamente con contexto de evento; 5 reemplaza salvo razón 4; sólo 7 conserva active. Véase [capacidad y prueba inmediata](immediate-spawner-lab.v1.md). |
| 6, razón distinta de 2 | Desactiva, retira actores/cancela solicitudes y limpia la cola después de las liberaciones síncronas. |
| 6, razón 2 sin unidades propias | Mismo cambio de control, sin actores a los que aplicar la excepción protegida. |

El código 6/razón 2 con unidades reservadas se rechaza antes de tocar estado.
Falta cerrar la cadena de estado virtual 2 y buff 10; no se sustituye por una
suposición de NPC inactivo. Los códigos 3/9 también requieren capacidades
pendientes y se rechazan antes de mutar. El plan puro sigue conservando sus
nueve ramas para continuar esa implementación.

La desactivación no libera slots. Una retirada con creaciones pendientes marca
sus generaciones para retirar cada respuesta tardía. Sólo el cierre completo
de una unidad libera su muestreador, slots y reserva; un grupo parcialmente
resuelto no se libera dos veces. Una respuesta posterior puede añadir trabajo
a una cola inactiva, pero no ejecutarlo sin una activación válida.

La activación reevalúa la ventana con la hora World ya conocida. No espera una
nueva muestra para abrir un descriptor antes dormido. El contexto de evento
**no** se copia a nacimientos encolados: el camino nativo `QueueSpawnAll` no lo
recibe. Esto se comprueba también con los sentinelas de creador, lifetime y flags
del escritor C# actual.

## Transporte y prueba contra World

Sólo el perfil `world-spawner-signal-lab-v1` despacha WZ 0x70 al ejecutor.
Exige bootstrap completo y un runtime controlado propio. Los perfiles anteriores
conservan sus capacidades y rechazan ese mensaje. La ejecución rearma el único
timer adaptativo de población y emite un notice con política/estado antes y después.
No hay goroutine/timer por NPC ni historial creciente de comandos.

`RunAa10ZoneGoSignalWorldProof.py` usa el World privado sin jugadores, sin puertos
publicados y sin reiniciarlo o cambiar sus gates. Un puente TCP Linux reenvía
tramas completas de World e inyecta diez fixtures del escritor C# actual:
`1,2,1,6,1,6,1,4,6,1`, exactamente con sus bytes originales. Son **entradas de
laboratorio**; no se presentan como mensajes emitidos por World ni captura nativa.
El puente retiene tramas parciales para no intercalar una señal dentro de ellas,
limita tráfico/comandos y conserva un audit de los bytes inyectados.

El placement real 113075, template de spawner 14461/NPC 13012, parte inactivo.
La prueba observa tres nacimientos con IDs World distintos, dos retiradas,
conservación del ID al desactivar y al cerrar el handler, y rechazo de las dos
señales posteriores. Contrasta esos IDs con el endpoint independiente de World.
La población completa se drena al final. El primer pase creó/retiró 514 NPCs,
sin rechazos ni huérfanos; no ejecutó las ramas todavía pendientes.

Los tests cubren respuestas tardías de grupos, contextos no heredados, gates
solapados, códigos desconocidos, rechazo sin mutación y separación entre Zones.
La sesión con `net.Pipe` prueba la recepción y el rearme real del timer. Un
fuzzer nuevo interleva señales, pasos y respuestas World bajo los invariantes
de propiedad del runtime. Los negativos Python impugnan tramas intercaladas,
retirada por evento 4, handler abierto y drenaje incompleto.

## Reproducción y alcance

```powershell
python -B Scripts/RunAa10ZoneGoSignalWorldProof.py
./Scripts/Test-Aa10ZoneGo.ps1 -WithSpawnerSignals -WithControlledSource -WithSignalContracts -WithNpcContext -WithNpcBirth -WithNpcRearm -WithSourceLifecycle -WithWorldClock -WithWorldIntegration
```

Sólo orquestación/comparación en host; puente, ejecutables y validadores en Linux
Docker. Los artefactos se reemplazan en `artifacts/zonego/signal-world` e incluyen
fuentes, imagen worker/World, audit de inyección, observaciones y teardown.
El pase consolidado pasó 27 etapas, 21 fuzzers y 39 tests Python, incluyendo
regresión prolongada, treinta contextos, controles fríos, nacimiento/reposición,
concurrencia TCP y captura independiente del reloj. Worker aceptado:
`sha256:e0c21dccbe7041c7ed9173cac98df79c40e9e446b945fc9e7343ca0adce86e90`.
World conserva imagen y proceso. El CI remoto permanece suspendido.

No se anuncia `ZoneLoaded`, no se habilitan mensajes de calendario y no se mide
todavía ahorro de memoria de una Zone funcional. Faltan el resto del ejecutor,
persistencia, contexto inmediato, lifetime/creator-death/aggro, grupos parciales,
AI, colisión y la comparación con contenido/carga equivalentes.
