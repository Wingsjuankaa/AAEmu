# Arranque del peer de actores desde zoneworker

`zoneworker --lab-actor-config /data/actors.json --run-seconds 15` selecciona
un perfil distinto del bootstrap legacy y del self-test. Las tres opciones
son excluyentes. El ejecutable y su imagen Linux existentes incluyen este
arranque; no se necesita otro worker ni ejecutar login, Game o DB.

Ejemplo mínimo de presencia Player, con asignaciones previamente permitidas
por el frontend C# de laboratorio:

```json
{
  "profile": "go-private-actors-lab-v1",
  "world_endpoint": "127.0.0.1:38060",
  "handshake_timeout_ms": 2000,
  "write_timeout_ms": 2000,
  "read_timeout_ms": 10000,
  "zones": [
    { "zone_id": 129, "instance_id": 7, "capacity": 64 },
    { "zone_id": 129, "instance_id": 8, "capacity": 64 }
  ]
}
```

El JSON se limita a 128 KiB, rechaza propiedades desconocidas y contenido
posterior al objeto. Admite entre una y 32 asignaciones, sin repetir la pareja
Zone/instancia; son límites de este laboratorio. Cada capacidad debe estar
entre 1 y 10000. Los tres timeouts se declaran en milisegundos, entre 1 y
3600000; son límites operativos explícitos, no cadencias nativas. La duración
del proceso está acotada a 1..3600 segundos.

El endpoint debe contener una IP loopback explícita y un puerto entre 1 y
65535. No se resuelve un hostname ni se conecta por este perfil a un backend
remoto sin el provisioning/autenticación que aún faltan. Para el pase conjunto,
C# y Go comparten el namespace de red del contenedor aislado; no se publican
puertos al host. El perfil no arranca el listener C# por sí mismo.

El catálogo NPC opcional se declara una sola vez mediante `catalog.path` y
`catalog.sha256`. Lo verifica el loader existente, con su límite de 128 MiB,
y todas las asignaciones comparten el mismo `entity.Content` inmutable. Una
Zone puede añadir `expected_npc_spawns` con el formato `entity.Spawn`; requiere
catálogo y como máximo 1024 solicitudes y su capacidad de actores.

Cada conexión recibe su propio Registry y sus pendientes. Sus frames legacy
de spawn no se envían en este protocolo: las solicitudes configuradas son
expectativas locales para validar los snapshots NPC que suministre World.
Esto no sustituye el bootstrap, la selección de spawners ni su calendario.
Una asignación sin expectativas usa el almacenamiento Player y rechaza la
admisión NPC que no disponga del pool requerido.

Antes de abrir conexiones se valida la configuración completa y se construyen
todos los pools. Las conexiones arrancan concurrentemente, cada una con Hello
para su pareja exacta. Un fallo cancela las demás; no hay reintento automático
ni fallback nativo. El vencimiento de la duración o SIGTERM cancela los waits
y cierra las conexiones; la limpieza del owner corresponde a `actorpeer.Run`.

Los eventos JSONL incluyen Zone/instancia, summary y vistas por valor del
receptor. `gameplay_ready` permanece falso. Las escrituras de stdout están
serializadas y un fallo de salida cancela el grupo. Emitir un evento o enviar
un receipt no demuestra por sí solo que World lo haya procesado.

## Pruebas y alcance

Las pruebas del adaptador `actorpeer` cubren el transporte y su ciclo de vida.
Las del arranque verifican configuración estricta, catálogo fijado por SHA,
pools independientes, dos instancias reales sobre TCP loopback, cancelación
de un sibling ante ACK inválido y cierre sin esperar al timeout de lectura.
El CLI se compila y comprueba con su opción de ayuda dentro de Linux.

El primer helper de esta comprobación buscaba doble guion en la ayuda de Go
y usaba un nombre incorrecto de campo del manifiesto. Sus logs se conservan;
ese intento no se acepta como pase del helper. La corrección es del método de
verificación, separada del cambio que cancela sesiones al fallar stdout.

El enlace C# de producción se valida con su propia evidencia al incorporarlo.
Este arranque no habilita ZoneLoaded, routing de jugadores actuales, combate,
aggro, geometría autoritativa ni ahorro de una Zone funcional equivalente.
