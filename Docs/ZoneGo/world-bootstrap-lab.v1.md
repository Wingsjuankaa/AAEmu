# World privado y bootstrap Go v1

Estado: integración de arranque, no simulación aceptada. Perfil
`world-bootstrap-lab-v1`. No emite `ZoneLoaded` ni admite jugadores.

## Contrato observado

El World C# envía después del Join: facciones (0x13), relaciones (0x14), lista
persistente de spawners (0x05), hora (0x54), parámetros horarios (0x55) y segundos
UTC del día (0x85). Los productores son las clases WZ del World actual. Los ocho
fixtures sintéticos se generan invocando sus encoders existentes en un proceso
.NET dentro de Docker; no son capturas de una Zone nativa.

Facciones: total u32, count u8 <=20 y registros con IDs u32, strings UTF-8 de
longitud i16, propietarios u64, tipo i8, política u8, timestamps Unix i64,
booleanos y permiso de renombrar u8. Relaciones: total u32, count u8 <=200 y
pareja u32 normalizada por el productor, estado/estado siguiente u8, dos fechas
i64 y dos identidades u64 con nombre. Se conserva el orden y las filas alias;
normalizar parejas no permite deduplicar relaciones sin investigar su consumidor.

Spawners persistentes: final u8 y count u8 <=100; registro ID/tipo u32 y estado
u8. No son todos los NPC del contenido. El reloj 0x85 es u32 <86400. Hora y
parámetros conservan bits float32 finitos. Los cuerpos deben consumirse enteros.

Se impone límite de frame, 65.536 facciones, 262.144 relaciones y spawners.
Una lista se parsea y valida completa antes de modificar el estado. Bootstrap
completo requiere todos los totales, chunk final de spawners y reloj; esto no
significa que existan entidades o capacidades de juego.

El World también transmite `WZGimmickMovement` (0x5c) a sesiones Joined antes
de Loaded. Se verificó su productor explícito `GetJoinedByZoneId`. Sus 72 bytes
se decodifican como ID/time u32, XY i64 raw, Z f32, quaternion 4xf32, velocidades
3xf32 y 3xf32, escala f32. Se retiene la última pose por ID en una colección
acotada. No se fabrica la definición del objeto ni su colisión. Cualquier opcode
no implementado cierra la sesión, conservando el fallo como evidencia.

Identidad Go de laboratorio: Zone/instancia explícitas; demás campos de Join a
cero porque el receptor actual sólo los registra. Latido vacío cada segundo,
aceptado por C#, sin atribuirlo al motor nativo. Deadline independiente para
Join y bootstrap; el fallo de una sesión cancela y recoge todas las del worker.

## Operación aislada

`Scripts/PrepareAa10ZoneGoLab.py` prepara sólo
`E:/AAEmu/rama_10/runtime/zonego-aa10`. El marcador fija propiedad del perfil y
sus credenciales nuevas se reutilizan sin mostrarlas. Genera configuración JSON
de Game/World, NLog de consola con rotación Docker, Compose y las identidades Go.
No crea copias de cliente o SQLite; todos los inputs grandes se montan read-only.

El proyecto `aaemu10-zonego-lab` contiene sólo MySQL y World/Game existentes.
World inicia mecánicas antes de la conexión opcional a Login, cuyo destino en
este perfil queda en loopback. No se inicia Login. No hay puertos publicados.
ZoneHost está deshabilitado para que no lance procesos nativos desde este lab.
No se deshabilitan funciones de mecánicas para aparentar compatibilidad Go.

En este host los pools Docker predeterminados estaban agotados. Se verificaron
redes Docker y rutas del host antes de reservar `10.217.179.0/24` como red interna.
El preparador rechaza solapamientos Docker. En otro host verificar también rutas
LAN/VPN antes de usar esa subred; no reiniciar Docker ni podar redes ajenas.

```powershell
python Scripts/PrepareAa10ZoneGoLab.py
docker compose -p aaemu10-zonego-lab -f E:/AAEmu/rama_10/runtime/zonego-aa10/compose.json up -d
# Esperar a que el World privado termine su carga de mecánicas y responda su API.
./Scripts/Test-Aa10ZoneGo.ps1 -WithWorldIntegration
# Detener sólo el laboratorio cuando ya no se necesite; conserva su DB privada.
docker compose -p aaemu10-zonego-lab -f E:/AAEmu/rama_10/runtime/zonego-aa10/compose.json stop
```

Límites iniciales: DB 1 GiB/2 CPU; World 6 GiB/4 CPU; prueba Go 128 MiB/2 CPU,
scratch, UID 65532, read-only, sin capabilities y máximo 64 procesos. Son límites
del laboratorio, no resultados de dimensionamiento. Las imágenes cacheadas se
reutilizan. El World preexistente debe mantenerse identificado por su ID en la
evidencia local; no se afirma que haya sido recompilado con cambios C# pendientes.

## Evidencia real, 2026-12-05

Un proceso Go conectó las identidades 178/0 y 179/0. Cada sesión recibió 124
facciones y 2.883 relaciones. Durante 30 segundos, la API del World confirmó
dos sesiones Joined, latidos recientes, cero jugadores y LoadedAtUtc null.
Al terminar, el World quedó sin sesiones indexadas. La prueba exige éxito de
ambos extremos y cierre limpio; un timeout incompleto nunca es éxito.

Artefactos latest fuera de Git: `artifacts/zonego/bootstrap`, con log JSONL,
instantáneas API antes/durante/después y resumen. El wrapper combina esta prueba
con fixtures C#, Go tests/vet/fuzz, catálogo y navegación si se activan sus flags.
La repetición preserva sólo una salida latest, sin snapshots completos del cliente.

El arranque fresco reveló seis tablas persistentes ausentes en el SQL inicial.
El updater marca las migraciones históricas como instaladas en una base nueva.
Se incorporaron al inicializador las definiciones existentes de esas migraciones;
el SQL completo se ejecutó contra un schema privado nuevo de MySQL 8.0.36:
156 tablas, incluidas las seis. No se modificó la base de producción.

La prueba no valida AI, pathfinding, daño, objetos dinámicos, transferencias ni
ahorro de RAM funcional. Es el punto de conexión para construir esas capacidades
y contrastarlas con contenido real antes de anunciar una Zone disponible.
