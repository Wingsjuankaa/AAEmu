# Regresión de sesiones concurrentes encontrada en el laboratorio

El pase de reloj del 2026-12-06 falló después de completar las pruebas de
contexto y población. World cerró las conexiones TCP; el worker Go informó
`connection reset by peer`. El log de World a las 16:34:46 UTC identifica
`HashSet<T>.AddIfNotPresent` en `AAEmu.Commons.Network.Core.Server.OnConnected`,
línea 32, con corrupción por modificación concurrente. Aceptaba las Zones
178/179 simultáneamente. El proceso privado terminó; no se trató el fallo
como un problema del decoder ni se aceptó la captura incompleta.

## Corrección

La colección `_sessions` del servidor TCP era un HashSet sin sincronización.
Ahora conexión, desconexión y captura del conjunto usan el mismo lock.
`GetSessions()` devuelve una copia estable; las variantes con predicado
evalúan sobre esa copia fuera del lock, permitiendo que el callback cierre
una conexión o espere a otro hilo. No se modifica la firma pública ni se
ejecutan predicados externos dentro de la sección crítica.

El repositorio no contiene consumidores de esos getters aparte del nuevo
probe. No son operaciones por NPC/tick: el coste de copiar el conjunto de
sesiones afecta a esas consultas explícitas y evita exponer la colección viva.

## Validación y despliegue acotado

`Tools/AA10ZoneGoSessionProbe` enlaza el **Server.cs de producción** y prueba
32.768 conexiones/desconexiones concurrentes con lectura simultánea, conjunto
devuelto independiente, enumeración estable y predicado que cierra desde otro
hilo. Sólo transporte y logging están simulados en ese probe; no demuestra
por sí solo la integración TCP. Se compila y ejecuta en Linux Docker.

`Scripts/RunAa10ZoneGoSessionProof.py` comprueba el transporte real del World
privado con 128 conexiones TCP en ocho tandas de dieciséis. No manda Join,
ZoneLoaded, jugadores ni mensajes de Login. Contrasta los 128 callbacks de
aceptación/cierre y exige el mismo proceso/imagen, sin sesiones Zone ni mirrors.
Su resultado está en `artifacts/zonego/session-probe/tcp-callbacks-latest.json`.
La suite con `-WithWorldIntegration` incluye este ensayo antes del bootstrap.

La reconstrucción privada usa un contexto de **fuentes** de 58.798.080 bytes;
no es una copia de checkout, runtime, cliente ni base. De sus 4.303 fuentes,
sólo cambia `AAEmu.Commons/Network/Core/Server.cs` respecto a la imagen anterior.
Los paquetes de dependencia se contrastan con la base y no cambian. El builder
incluye este archivo como overlay propio; no incorpora los 58 archivos ajenos
pendientes del árbol local.

Imagen World anterior:
`sha256:8f24dfdca741e20c6e5e381e35ea90f85cecf7cab461ab02da60488d99b4b7ed`.
Imagen World con la corrección:
`sha256:bed59b1a816ad170d556b99ee2dadc60a0e4fa8e657bbf0633fe489c6a31910b`.
Sólo se recreó el World de `aaemu10-zonego-lab`; sus 24 JSON de perfil/config
conservaron hashes exactos. El deploy admite ahora recuperar el World propio
en estado **exited** sin consultar una API muerta. Para un World en ejecución
mantiene la comprobación de jugadores/sesiones y no interpreta un error HTTP
como un drenaje válido. Conserva las comprobaciones de identidad y aislamiento.

La captura fallida y sus manifiestos pequeños se conservan en
`artifacts/zonego/contexts/before-network-fix`. El pase ampliado completo pasó
23 etapas sobre la imagen corregida, incluida la captura TCP final del reloj
178/179; no se sustituye su resultado por el del intento anterior.
El CI remoto permanece suspendido por petición del usuario.
