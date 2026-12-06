# Señales de spawner: cuerpo y plan de control

Estado de este dossier: contrato y replay **offline** de las nueve ramas.
El [ejecutor vivo posterior](spawner-signal-execution.v1.md) conecta control de
cola/handler y retirada ordinaria, con las capacidades restantes pendientes.
Rama `rama_10`, padre exacto `78533663…`.
El objetivo de sustitución funcional de Zones sigue abierto.

## Evidencia nativa

Dedicate r575 x64, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `0x39000000`. Consultas al proyecto Ghidra existente como vista de sólo
lectura en Linux Docker. No se ejecutaron las DLL ni se copiaron cliente,
runtime, base o proyecto completos.

| RVA | Contrato observado |
| --- | --- |
| `0x364140` | `OnNpcSpawnerEvent`: lookup por ID de placement y llamada a `OnEvent` |
| `0x33FC60` | Lookup en el mismo mapa que usa el comando nativo de spawner |
| `0x38DF30` | Serializador del evento: ID, código, razón, creador, tipo final y flags |
| `0x38DE50` | Unión `npcSpawnReasonType` |
| `0x387F80` | Razón 1: u32 + u16 |
| `0x38DAF0` | Unión CastAction de las razones 3/6 |
| `0x387CA0` | Identidad de creador discriminada |
| `0x349800`, `0x349B60` | Gates y tabla de nueve ramas de `OnEvent` |
| `0x349730` | `SpawnAllOnce`: vacía cola, intenta cubrir máximo menos reservas |
| `0x349B90` | Comando nativo; strings con los nombres/efectos de los nueve eventos |

Exports verificados contra bytes PE, datos de sólo lectura y strings completos:
`native-population/decompile-25a4391c4f.json`, `decompile-59e063edb8.json`,
`decompile-0ad6aa844e.json`, `decompile-3f3a77734f.json` y
`decompile-1645f81d6c.json`. Son 21 funciones distintas, además de la tabla de
saltos completa de nueve entradas. Los índices de símbolos son
`symbols-4601848b44.json`, `symbols-20e1bd99be.json` y `symbols-0389f1dc34.json`.

La vtable `XlNetInputSerialize<BufferProxy>` en RVA `0x10312F8` confirma los
primitivos: slots `0x78/0x98` leen 8 bytes; `0x80/0xF0`, 4;
`0x88`, 2; `0x90/0xF8`, 1. El grupo de `0x30` devuelve true sin consumir bytes
(`0x710D00`); su cierre `0x38` no hace nada (`0x2A49F0`). Por eso los grupos
de CastAction no llevan un byte de presencia en este transporte.
`Bc` usa `0x37F0F0` con tamaño 3 explícito.

## Cuerpo WZ 0x70

Orden: `spawnerId u32`, `event u8`, unión de razón, unión de creador,
`type i32`, dos flags de un byte y `lifeTime f32`. El código de evento es
**unsigned en el lector nativo**; el enum C# usa sbyte, pero transmite los mismos
bits. Go conserva 0..255 y clasifica los códigos desconocidos sin inventar eventos.

El cuerpo de razón Default con creador Character/Npc mide 33 bytes; la trama
completa mide 37. No intercambiar IDs: `spawnerId` nombra el placement, no su
template. Por ejemplo, el efecto 1958 referencia 113075 (placement de la Zone 179),
cuyo template es 14461 y cuyo NPC es 13012.

| Razón | Subcuerpo |
| --- | --- |
| 1 | u32 + u16; el primer valor se compara con el ID de torre para logging |
| 2, 4, 9 | u32 |
| 3, 6 | CastAction: discriminador u8 y su rama |
| Resto | Sin subcuerpo en la rama default del serializador nativo |

CastAction 0..4 ocupa respectivamente 7, 15, 14, 12 y 8 bytes, incluido su
discriminador. Se conservan sus bytes en un array fijo de 15; no se le atribuyen
reglas de skill/combate. Los discriminadores restantes se rechazan explícitamente.
El creador Character conserva dos campos de 64 bits; el NPC conserva Bc de 3,
template de 4, owner de **8** y flag de 1. Los dos bloques conocidos ocupan
16 bytes después del discriminador. Otras clases de creador siguen pendientes;
el productor C# actual tampoco permite publicarlas por esta ruta.

Se rechazan truncado, sobrante, creador no soportado, CastAction desconocido y
float no finito sin devolver un estado parcial. Lifetime negativo finito y los
bits de IDs/flags se conservan: la política de expiración no pertenece al codec.

## Gates y acciones

Los gates nativos miran la bandera de handler habilitado (`+0x160`) y las de
torre/calendario (`+0x161/+0x162`). **No son `activation_state` ni active `+0x163`.**
Una torre exige razón 1; un calendario, razón 2. El gate de torre se comprueba
primero. La razón está en `eventData +8`; el campo final `type` está en `+0x48`.
El último no puede usarse como sustituto del discriminador de razón.

El escritor C# actual siempre emite razón Default y escribe `request.Type` en
el campo final. Darle el valor C# `TowerDefense` no convierte la razón en 1.
Esto deja una frontera concreta en los helpers de torres: hay que cerrar esa
ruta completa antes de cambiar su packing. No se alteró el productor C# ni se
habilitó su opción de wave force para obtener un pase.

| Evento | Acciones ordenadas tras superar los gates |
| --- | --- |
| 1 | Active=true; vaciar cola; encolar unidades que faltan con retry 100 ms |
| 2 | Active=false; vaciar cola; conservar reservas/actores |
| 3 | Active=true; vaciar cola; intentar una unidad persistente sin contexto de evento; sólo el éxito desactiva y cierra el handler |
| 4 | Active=false; vaciar cola; cerrar handler. **No llama a retirar NPCs** |
| 5 | Active=true; retirar salvo razón 4; vaciar cola; SpawnAllOnce; Active=false |
| 6 | Active=false; retirar; vaciar cola. Sólo razón 2 usa la excepción nativa de estado 2/buff 10 |
| 7 | Active=true; vaciar cola; SpawnAllOnce; mantener active |
| 8 | Active=true; vaciar cola; SpawnAllOnce; Active=false |
| 9 | Reponer miembros de grupo perdidos; no cambia active ni vacía la cola del padre |

SpawnAllOnce calcula máximo menos reservas y puede intentar hasta diez veces
por unidad si falla la preparación/anuncio síncrono. La respuesta World no es
ese resultado síncrono. Vaciar la cola y desactivar no liberan NPCs pendientes;
cualquier ejecutor debe conservar la barrera de generaciones del registro Go.
El nombre C# histórico `DeactivateAndRetire` del valor 4 no sustituye este flujo.

`spawn.PlanSignal` produce hasta cinco instrucciones por valor, sin heap ni
estado creciente. Planificar no anuncia ni retira NPCs. La resolución de actores,
las flags de fuente, persistencia, creator/lifetime/aggro, la excepción de retirada
y la reposición parcial de grupos se conectarán en el ejecutor posterior.
El perfil offline de este dossier no despacha señales ni anuncia `ZoneLoaded`.
El perfil de ejecución posterior tiene su capacidad y prueba separadas.

## Reproducción y aceptación

```powershell
python -B Scripts/RunAa10ZoneGoSignalProof.py
powershell.exe -NoProfile -ExecutionPolicy Bypass -File Scripts/Test-Aa10ZoneGo.ps1 -WithSignalContracts -WithNpcBirth -WithWorldClock -WithWorldIntegration
```

El proyecto `AA10ZoneGoSpawnerFixtures` compila el escritor de paquete actual
enlazado y resuelve el record de Game desde la assembly existente, en su ruta
de sólo lectura. No copia ni inicia Game. Sus 88 fixtures usan ambos creadores,
eventos conocidos/desconocidos y varios tipos finales; no son capturas nativas.
El fixture versionado debe reproducirse exactamente.

El replay independiente contrasta 23.024 casos, incluidos 3.168 inválidos, los
256 códigos de evento y ocho combinaciones de gates. Cruza razones 1/2/4/9,
las cinco ramas de CastAction y los campos finales del productor C#.
Los negativos comprueban que un paquete inválido no exponga un plan parcial.
Dos fuzzers nuevos cubren envelopes y gates; decode y planificación estables
no asignan memoria en sus tests de ámbito acotado.

Salidas reemplazables en `artifacts/zonego/signals`; fixtures C# y su caché
pequeña se reutilizan en `artifacts/zonego/spawner-fixtures`. El manifest vincula
fuentes, binario Go, imágenes y archivos de replay por SHA. No conecta World,
no prueba ejecución viva de señales y no mide ahorro de una Zone funcional.

Pase final: 18 etapas, veinte fuzzers y 32 tests Python verdes, incluyendo
regresiones de nacimiento completo, bootstrap privado 178/179 y captura TCP
independiente del reloj. Imagen de laboratorio contrastada
`sha256:5913d2ed10ea91aaea1cdea022a453229d966e2471d7c9f13831a040f0f21fd6`.
World mantuvo imagen/proceso, sin reinicios ni cambios de configuración;
se verificaron cero sesiones/huérfanos al terminar. En ese pase las señales aún
no se ejecutaban en el worker: esos resultados no promueven waves o skills.
