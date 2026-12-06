# Reloj de juego Go con autoridad World

Perfil experimental `world-clock-lab-v1`. Consume los mensajes reales de World
y avanza un reloj por Zone lógica. No crea NPC, no envía reportes ZW de hora y
no anuncia `ZoneLoaded`. Los ciclos de spawners todavía no lo consumen.

## Decisión de arquitectura

La autoridad publicada por el C# actual es hora de juego y velocidad en horas
de juego por segundo real. `TimeManager.DefaultGameHourSpeed` es `0.0016666f`;
`ZoneProtocolHandler` y el relay de `Program` envían explícitamente inicio 0 y
fin 24 en `WZDetailedTimeOfDay`. Se conserva esa autoridad y sus arreglos de
reloj compartido/instancias. UTC continúa siendo otro reloj.

Go usa un ancla monotónica y calcula la proyección desde ella con float64,
convirtiendo la hora expuesta a float32. Tomar más muestras no acumula redondeo
ni altera la velocidad. No hay un ticker/goroutine por NPC ni dependencia de
las curvas visuales del motor 3D. Este avance es una decisión Go, no una
reproducción del integrador por frame del motor original.

La consulta nativa adicional de seis funciones confirmó que RVA motor
`0x0B1380`, el slot `+0x20` del manager, actualiza presentación con una hora
temporal y restaura la anterior. No demuestra el avance del reloj. Se mantiene
abierta esa frontera nativa; no se le atribuye el algoritmo monotónico Go.

El contrato aceptado por este perfil es el período 0..24 publicado actualmente
por World. Otros períodos y velocidades negativas se rechazan explícitamente;
el codec sigue conservando sus valores finitos, pero el consumidor no inventa
su interpretación. El objetivo de migración completo sigue abierto.

## Aplicación y muestreo

`gametime.Clock` es propiedad exclusiva del bucle de una Zone lógica. Sus
comandos y muestras reciben nanosegundos monotónicos explícitos para replay.
Una muestra anterior a la última aceptada se rechaza sin mutación.

- `0x54`: primera hora aplicada directamente; posteriores correcciones conservan
  los umbrales nativos 2/22 h, retroceso pequeño de 0,1 h y mezcla del 5 %.
- `0x55`: valida el cuerpo entero, aplica configuración y fuerza la hora exacta.
  Velocidad cero pausa el avance. Sin configuración detallada no se inventa una
  velocidad por defecto.
- `0x85`: ancla UTC de World en segundos del día. Sus actualizaciones nunca
  cambian el ancla de hora de juego. UTC avanza un segundo por segundo real.
- Los errores de cuerpo, período, hora, velocidad y tiempo monotónico dejan
  intacto el estado del reloj. Snapshot y configuración se devuelven por valor.

La corrección simple nativa puede exceder temporalmente 24 en un reseed grande
que cruza medianoche, por ejemplo 23→1 produce 25. El corrector escalar reproduce
ese resultado; el reloj Go lo canonicaliza a 1 antes de publicarlo. Es una
decisión explícita del modelo World de día completo, cubierta por una regresión.
La semilla literal 24 pausada se conserva. Las horas derivadas del avance se
mantienen en `[0,24)`. Se fijan redondeos intermedios para evitar una fusión de
operaciones que cambie la corrección float32 entre plataformas.

El worker sólo habilita este consumidor para el perfil explícito. Ese perfil
prohíbe capacidades NPC/movimiento y exige bootstrap World. Sus eventos incluyen
updates recibidos y snapshots en heartbeat. Para aceptar el cierre del laboratorio
se exige una muestra con hora, configuración y UTC sembrados en cada Zone.
Los perfiles anteriores conservan su comportamiento.

## Evidencia de protocolo y ejecución

Los tests cubren avance, reseed, pausa, medianoche, hora 24, UTC independiente,
frecuencia de muestreo, cero asignaciones por muestra, rechazo atómico y ausencia
de publicaciones adicionales al World. Un par TCP sintético verifica el consumo
desde el bucle real de `worker.Run` y su cancelación.

La prueba real usa el World privado existente, sin jugadores ni puertos publicados:

1. Dos sesiones Go para 178/179 comparten el mismo proceso de prueba.
   Se extrae sólo su ELF estático de la imagen final y se registra su hash, para
   probar el mismo binario mientras un shell mantiene la barrera de arranque.
2. Un capturador Linux pasivo comparte sólo su namespace de red. Registra los
   bytes TCP reales en ambos sentidos y correlaciona las identidades `ZWJoin`.
3. Un reensamblador independiente valida fragmentación, retransmisiones y wrap
   de secuencia. Rechaza huecos o bytes contradictorios, sin buscar cabeceras por
   tanteo dentro de datos incompletos.
4. Los tres cuerpos de reloj capturados se comparan con los updates Go y la
   velocidad de las muestras. Se exige progreso y diez muestras por sesión.
5. Se comprueba que sólo salieron Join/heartbeat, sin disponibilidad de juego,
   NPC ni reportes de hora; se verifica el cierre del registro World.

El worker conserva `--cap-drop ALL`. Sólo el capturador tiene `NET_RAW` y
`NET_ADMIN`: lee paquetes y amplía su propio búfer de socket a 8 MiB efectivos,
sin modificar sysctls globales. Ambas herramientas son efímeras, de sólo lectura,
sin puertos, limitadas a 128 MiB y con salida de captura limitada a 4 MiB de payload.
Las primeras verificaciones fallaron por dirección incompleta y por sobrepasar
el búfer de captura; se corrigió la herramienta, conservando esos rechazos como
evidencia de que no se aceptan streams incompletos. El worker había recibido la
ráfaga completa. No se modificaron datos ni paquetes para obtener un pase.

```powershell
python -B Scripts/RunAa10ZoneGoClockProof.py
powershell.exe -NoProfile -ExecutionPolicy Bypass -File Scripts/Test-Aa10ZoneGo.ps1 -WithWorldClock -WithNpcBirth -WithWorldIntegration
```

La prueba requiere el World privado ya iniciado y libre; no arranca servicios
de producción. El motor, cliente y SQLite permanecen sin copias completas.
Resultados reemplazables en `artifacts/zonego/clock-world/clock-proof-latest.json`,
`capture.json`, `capture-settings.json` y `worker.jsonl`. El manifiesto vincula
fuentes Go y script con sus hashes; un cambio durante la prueba la invalida.

El perfil posterior de [población temporal](scheduled-population-lab.v1.md)
conecta este reloj a las colas, ventanas y retirada del runtime. Su prueba
controlada declara el filtro World temporalmente desactivado; el perfil de reloj
aislado descrito aquí conserva la captura TCP independiente y sólo Join/heartbeat.

Quedan pendientes señales y recuperación/respawn de gameplay usando este reloj;
políticas de resincronización con actores vivos; condiciones de reportes ZW;
los períodos ajenos al contrato World vigente y el resto de simulación. Este
perfil no demuestra el coste de una Zone funcional ni una cifra final de RAM.
