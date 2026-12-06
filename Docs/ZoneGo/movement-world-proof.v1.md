# Movimiento de NPC observado por World

Perfil `world-npc-motion-lab-v1`. Movimiento **programado de laboratorio**, no AI,
patrulla ni ruta aceptada contra colisión. No emite `ZoneLoaded` ni admite jugadores.

## Codec y referencia C#

Go escribe y lee ZWUnitMovements (0x08): count i32, ID Bc de 24 bits, discriminator
Unit=1, tiempo u32, flags u8, controlador/fase cuando bit 0x10, posición cuantizada
de 11 bytes, velocidades i16, rotación y delta i8, stance/alertness y actorFlags u16.
Conserva los brazos conocidos de caída, suelo/objeto, posición secundaria, gcId,
climbData y pushed ID. Los batches se limitan a 400 registros; se rechazan los
flags no cerrados, incluido el push blob 0x8000 que tampoco consume el relay C#.

`Tools/AA10ZoneGoMovementFixtures` invoca los writer/reader UnitMoveType de la
assembly Game existente, leída in-place. Seis sentinelas cubren todos esos brazos
y valores firmados/anchos. Las salidas Go coinciden byte a byte con C#, y las
posiciones decodificadas coinciden también. Son fixtures sintéticos, no tráfico nativo.

EncodePosition reproduce Helpers.ConvertPosition dentro del intervalo explícito
de la prueba: XY en (-524288,524288), Z en [-100,4096). No depende de overflow
fuera del fixed point firmado ni envuelve alturas fuera de sus 22 bits.

## Observación independiente

Se añadió `GET /api/world/zone-units?zone_id=179&instance_id=0&limit=1024`.
La consulta sólo lee NPCs registrados por la conexión exacta Zone/instancia:
identidad de dueño/sesión, ID/template, instancia/zone del Transform, posición
real World, HP/MP y estado de parada recibido por el relay. No toma esos valores
del log Go. El contador TotalMirroredNpcs observa todos los mirrors del Game y
permite detectar NPC huérfanos que ya no figuren en el registro de la conexión.

La API rechaza identidades inválidas o límites fuera de 1..1024. Se verificaron
cuatro negativos HTTP 400, filtrado de instancia ajena y limit=1. No altera
entidades ni cuenta de jugadores. El endpoint usa el proveedor World existente
mediante WorldIntegration, sin añadir una dependencia de Game hacia World.

El World privado se construye con `BuildAa10ZoneGoWorldLab.py`: exportación en
memoria de fuentes **confirmadas** de tres proyectos y sólo cinco overlays propios
de observación. El contexto medido fue 58.798.080 bytes; no contiene las ediciones
C# pendientes de otros trabajos, clientes ni SQLite. Se verifica el conjunto de
paquetes contra la imagen base y se incorporan sólo las tres assemblies nuevas
al runtime existente. NuGet usa caché propia, sin copias completas repetidas.

`DeployAa10ZoneGoWorldLab.py` comprueba propiedad, cero jugadores y cero peers antes
de recrear únicamente el servicio World del proyecto `aaemu10-zonego-lab`.
La DB y los servicios normales conservan su lifecycle. La imagen observada queda
identificada por SHA, manifiesto de fuentes y dependencias. No publica puertos.

## Prueba real

Un worker compartió el catálogo y creó dos NPC ambientales de 178 y dos de 179.
Cada registro mutable conserva el snapshot World y una pose separada. El orden
de pasos sigue el orden estable de requests; no ordena mapas por tick ni crea
un timer/goroutine por NPC.

La primera prueba detectó que los curl de observación llegaban tarde a una zona:
su primera lectura ya contenía la posición final. No se aceptó ese resultado.
Se añadió una barrera con nonce por ejecución: World se fotografía primero y el
controlador escribe una señal pequeña montada read-only por Go. Una señal vieja
no inicia una ejecución nueva. No se borran/duplican runtimes para repetir pruebas.

Tras la señal se enviaron ocho pasos de 0,25 m por NPC y una única parada:

- Cuatro NPC y cuatro IDs World distintos, dos conexiones Joined.
- World observó desplazamientos X de 2,000 / 2,000 / 2,000 / 1,999 m, compatibles
  con la cuantización de posición; Y/Z permanecieron dentro de 1 cm.
- World confirmó LastRelayedMoveWasStationary=true tras el último mensaje.
- Go no emitió más stands después de completar el recorrido.
- Retirada explícita, registros vacíos antes de desconectar y contador global
  de mirrors devuelto al valor inicial: sin NPC huérfanos observados.
- Cero jugadores, cero ZoneLoaded y ningún lifecycle de producción cambiado.

El timestamp es un reloj lógico de la prueba (paso x 100 ms). WireVelocity=4000
proviene de la simulación C# existente como entrada explícita de este ensayo;
no se afirma haber cerrado su escala física nativa. Tampoco se prueba suelo,
pendientes, LOS, obstáculos, steering, vuelo, aggro o casting con este recorrido.

Tests analíticos verifican replay determinista, separación pose/recursos,
parada única, liberación de referencias y rechazo de parámetros/barreras inválidos.
Go tests/vet y ocho fuzzers pasan. El fuzzer nuevo ejecutó 219.881 casos en la
primera campaña de cinco segundos sin fallos; esa cifra no es cobertura de gameplay.

## Reproducción

```powershell
python -B Scripts/BuildAa10ZoneGoWorldLab.py
python -B Scripts/DeployAa10ZoneGoWorldLab.py
python -B Scripts/RunAa10ZoneGoNpcProof.py --with-motion
./Scripts/Test-Aa10ZoneGo.ps1 -WithWorldIntegration -WithNpcIntegration -WithNpcMotion
```

Artefactos latest en `artifacts/zonego/world-build` y `artifacts/zonego/movement`:
hashes, código de entrada, imágenes, posiciones World iniciales/finales, estado
vacío, logs y resultado. No se incluyen en Git assets retail o copias de bases.

ZG-007 sigue en progreso: el siguiente paso es integrar navegación real y ampliar
spawns/activación hasta población equivalente. El A/B de memoria sigue pendiente;
el límite Docker de este ensayo no es una medida de ahorro funcional de Zones.
