# Replay TCP de las observaciones H4 archivadas

Estado: único pase positivo del autor en el incremento 64; pendiente de revisión
y publicación coordinada. No es una nueva ejecución de Game/C#, no repite los
179 checks C#63 y no sustituye la aceptación original archivada.

## Entrada y procedencia

`Scripts/RunAa10ZoneGoActorObservationReplayProof.py` usa exclusivamente el run
aceptado `actor-observation-frontend-lab/run-20261207T141333221322Z`, dentro de
`artifacts/zonego/accepted-increment-63`. El checkpoint se fija por SHA256
`fa60de7d0453e2687f6a5478a78bf31c35755fa3ce01ce3cf95e8e5d72231235` y commit
publicado `bec4770ef9ff5953aad48b94fb6f8491d83ef267`. Los SHA de frames, JSONL,
capturas Game, configuración, manifiesto y proof original se cotejan con ese
checkpoint antes de reproducirlos y al terminar. No se reemplazan por archivos
`latest` mutables de otros directorios.

La captura original compiló HEAD62 más sus 19 overlays y se publicó como 63. El
replay exige que esos 19 inputs C#/Game/Tools y su fixture CompileLink continúen
con los mismos bytes. Esto permite reutilizar aquel build para el tramo que no
cambió; no convierte sus fuentes base históricas en un nuevo build de World.
El nuevo Go se valida por su proof/ELF y manifiesto completo de fuentes actual,
fijados antes/después de la ejecución. El catálogo del consumidor es el sintético
`content.zgpack`, SHA `62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485`.

## Método de transporte y comparación

El servidor Python stdlib corre en Docker Linux sobre loopback privado, con
`--network none`, rootfs sólo lectura, UID 65532, CPU2/RAM1GiB y tmpfs pequeño.
Usa la imagen Python3.13 fijada por digest; no instala paquetes, ejecuta DLL,
compila fuentes ni copia cliente/repositorio/índices. Sólo monta el método,
grabación, checkpoint, ELF estático y catálogo como entradas de lectura.

Procesa el orden dúplex registrado. Para cada frame World→Go envía los bytes
originales, sin cambiar epoch, vida, revisión, stats o estado. Una marca
`exact_replay_follows` inyecta otra copia idéntica del mismo frame; no equivale a
un segundo efecto World. Cada frame Go→World se lee del CLI actual y debe ser
byte a byte igual al correspondiente frame archivado: no se emulan ACKs.

Tras el último frame espera que el CLI alcance su propia duración de tres
segundos y cierre TCP con exit0. El servidor no provoca ese cierre. EOF temprano,
bytes adicionales, timeout o diferencias fallan el pase. El kill existe sólo
para limpiar procesos después de un fallo.

Los 19 eventos JSONL actuales se comparan completos, incluyendo kinds,
admisiones, cuerpos Player/Npc, LocalSession/generaciones/counters, vidas, ACKs,
ocho muestras nuevas, replay, facts terminales, stats, dos retiradas y cierre.
La comparación ignora únicamente el orden de claves de objetos JSON; conserva
enteros Python exactos, tipos numéricos y bits de cero con signo. No utiliza
JavaScript ni convierte int64 a double. Los valores float del JSON se contrastan
con la misma representación registrada; el wire se compara como bytes aparte.

## Evidencia y alcance

El run guarda `received-go-frames.json`, `sent-world-frames.json` con la inyección
duplicada explícita, `go-replay.jsonl`, stderr, configuración, manifiesto de
inputs, método exacto y `report.json`. El proof sólo se marca exitoso si el CLI
termina bien y todos los inputs siguen con sus SHA anteriores. Un checker
independiente puede reconstruir de nuevo la correlación desde esos artefactos.

El modo usa el observer real del CLI; no mide la ruta sin observer ni demuestra
por sí solo su coste. Las pruebas del delta Go y sus mediciones son evidencia
separada. Aquí se valida el Go nuevo con tráfico C# original archivado; no se
ejecutan de nuevo getters, efectos, muerte, frontend C# ni managers Game. No
concede frescura de observaciones, percepción/AI, routing productivo, ZoneLoaded
o ahorro de una Zone funcionalmente equivalente.

```text
python -B Scripts/RunAa10ZoneGoActorObservationReplayProof.py --go-proof <proof-CLI-actual.json>
```

## Resultado del pase

`actor-observation-replay-proof/run-20261207T144807886943Z` pasó con el ELF
`195de20fd94c3d93b149d9c44335d59581c2e14b272fbee40a0f7d16a98ca870`.
El contenedor terminó exit0 en 3,756 s; la duración del worker/replay fue 3,180 s.
Se cotejaron 298 inputs del módulo Go con los del compilador y 20 inputs
C#/Game/Tools, incluidos el fixture enlazado y los tres archivos de dependencias.
Los hashes antes/después coincidieron.

Los 18 frames World enviados incluyen una copia de replay adicional; los 16
frames recibidos del Go actual coinciden byte a byte. Los 19 eventos JSON completos
coinciden semánticamente con la grabación: ready1, context5, snapshot2,
actor_observation9, world_threat_facts1 y closed1. Son ocho commits de muestras y
un replay, un terminal H3 y dos retiradas. LocalSession, generaciones, cuerpos,
vidas, revisions, SHA y estado almacenado quedan cubiertos por esa comparación.
El CLI cerró primero por su duración y salió con código0; no se usó un cierre
anticipado del servidor para provocar el resultado.

El proof está en `artifacts/zonego/actor-observation-replay-proof/proof-latest.json`
y su SHA es `7f45ecd7da30b7dc9e428ca3b388938c295573f9032bb2851029a058868d177c`.
El pase de 159 focales/vet del módulo y las mediciones del autor de la optimización
pertenecen a sus respectivos dossiers, no se volvieron a ejecutar aquí.
