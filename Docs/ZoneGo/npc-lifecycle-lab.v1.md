# NPC reales con World privado

Perfil `world-npc-lab-v1`, experimental y sin `ZoneLoaded`. Es el primer ciclo de
entidades sobre el transporte real; no sustituye la simulación nativa.

## Autoridad y contrato

Go propone un spawn ambiental mediante ZWSpawnNpc (0x02). El cuerpo de 78 bytes
conserva placement/spawner, índices de miembro/parte/tabla, template, grupo y
posición/heading/scale. El perfil usa explícitamente creator vacío, nombres vacíos,
facción inicial cero, razón Default y sin lifetime. Son reglas del request ambiental;
no se usan para inventar los atributos del NPC.

World valida gates de conflicto, schedule y evento, asigna el ID de 24 bits,
crea el mirror con las mecánicas C# y devuelve WZUnitRemoved seguido de WZNpcState.
Go acepta la identidad y atributos sólo desde esa respuesta y los vincula a un
request pendiente de su propia sesión. World sigue siendo autoridad de recursos,
skills, buffs, economía y persistencia.

Se decodifica el snapshot NPC completo del perfil: contexto de creator, vida útil,
identidad/nombres/owner, posición cuantizada de 11 bytes, escala/niveles/slots,
modelRef, equipo compacto/body-image, apariencia None/Hair/Skin/Face, target,
HP/MP u64 en centésimas, attachment, posture, skills/passives, grupos PISC,
flags, tres listas de buffs con sus caster unions y metadata final de spawn/grupo.
Se conservan valores, signos e identidades anchas; no se sustituyen HP o MP
por valores ficticios. Las posiciones del ACK se mantienen como las envía World;
no se suma otra vez el origen a coordenadas continentales.

Límites: frame máximo, strings i16 válidos UTF-8, floats finitos, 34 slots, counts
de buffs 32/20/28, morph blob <=128, cuerpos consumidos por completo y copia mutable
independiente por sesión. Fallan explícitamente los brazos aún no implementados:
razones distintas de Default, items completos en slots NPC 27/31/32/33, bonding
NPC no vacío, flags opcionales NPC no cero y snapshots sin request correspondiente.
No se ignoran esos casos ni se deshabilitan funciones en World para ocultarlos.

Se aplican también WZUnitFactionChanged, WZUnitFlyingStateChanged y WZUnitRemoved.
WZNpcStartDespawn de un NPC propio responde con el cuerpo ZWRemoveNpc real de
siete bytes: ID Bc y delay i32. El perfil tiene una retirada explícita a los diez
segundos para probar limpieza; no es todavía la regla de respawn de gameplay.
El hold de IDs y la limpieza C# existentes se conservan.

## Datos compartidos e aislamiento

Se carga una sola vez el catálogo parcial de 22.575.432 bytes antes de abrir
sesiones. `entity.Content` conserva referencias a sus tablas e indexa miembros con
registros compactos de ocho bytes, sin copiar todos los NPC a un segundo modelo.
Se validan template, spawner, miembro de tipo Npc y escala contra ese catálogo.
Cada sesión tiene su propio registro de requests/actores y estados de facción/vuelo.

Los tests usan un catálogo **sintético** de 292 bytes para demostrar que dos
registros comparten contenido, pero no HP, morphs, entidades o su retirada.
También verifican duplicados, dependencias inexistentes, rechazo World,
despawn ajeno, truncados, aparición inesperada y fuzzing de snapshots.

Cinco fixtures C# sintéticos: cuatro variantes de apariencia producidas por el
serializador UnitState existente y un request ambiental aceptado por el parser ZW
de producción. Se registran hashes de las assemblies, leídas in-place; no se
inicia Game desde ese probe ni se copia su runtime completo. No son capturas nativas.

## Prueba real, 2026-12-05

`RunAa10ZoneGoNpcProof.py` lee los npc_spawners.g existentes de 178 y 179 y la SQLite
read-only/immutable. Selecciona dos placements point de un único miembro Npc por
zona, maxPopulation 1, activación normal y sin ventana horaria. No interpreta los
vértices de polígonos como NPC ni afirma cubrir toda la población nativa.

Un único contenedor Go, UID 65532, 128 MiB/2 CPU, read-only y sin capabilities:

- Abrió las dos sesiones y recibió el bootstrap real.
- Propuso cuatro NPC reales; recibió y decodificó sus cuatro snapshots completos.
- Los cuatro IDs asignados por World fueron distintos entre zonas.
- La API observó dos unidades por sesión, estado Joined y LoadedAtUtc null.
- Go emitió las retiradas; la API confirmó cero unidades **antes** de desconectar.
- Al finalizar no quedaron sesiones; cero jugadores antes/durante/después.

Todo ocurre en la red interna del proyecto `aaemu10-zonego-lab`, sin Login ni
puertos publicados. No cambian servicios ni bases de producción. El contenido
se monta read-only, sin copias completas de clientes o SQLite.

```powershell
python -B Scripts/RunAa10ZoneGoNpcProof.py
# Fixtures, tests, vet, siete fuzzers y ambos perfiles World:
./Scripts/Test-Aa10ZoneGo.ps1 -WithWorldIntegration -WithNpcIntegration
```

Artefactos latest: `artifacts/zonego/entities`, con escena/hash de sus fuentes,
snapshots API antes/poblado/vaciado/después, log JSONL y resumen. Se reutilizan
los mismos paths; no hay snapshots completos repetidos.

## Fronteras pendientes

ZG-007 sigue en progreso: faltan movimiento, scheduler, navegación, AI, respawn,
activación de áreas/grupos y equivalencia de población. También quedan NPC
World-authored y las variantes de protocolo indicadas arriba. Los buffs del
snapshot se conservan; su simulación y los updates posteriores no están aceptados.
No hay aún comparación de memoria con capacidad/carga equivalentes al nativo.
La próxima integración debe cerrar coordenadas y movimiento, sin presentar un
recorrido de laboratorio como AI o colisión de producción.
