# Observación actual de actores Game, perfil Lab

`GameActorObservationLab.Capture(Unit, expectedScope)` proyecta los valores actuales de un `Character` o `Npc`, incluidos derivados, a un DTO readonly compuesto sólo de valores. No instala hooks, captura periódica ni un bridge, y no decide elegibilidad, facción, target, distancia o FOV. Es la entrada Game para un futuro protocolo privado con vidas/revisiones; este helper no crea esas identidades.

Namespace `AAEmu.Game.Models.Game.Units`:

```csharp
readonly record struct GameActorObservationScopeLab(
    uint RuntimeWorldId, uint InstanceId, uint ZoneId);
enum GameActorObservationKindLab : byte { Player = 1, Npc = 2 }
readonly record struct GameActorObservationLabValue(
    uint ObjId, GameActorObservationKindLab Kind,
    GameActorObservationScopeLab Scope,
    Vector3 WorldPosition, Vector3 WorldRotationRadians, float Scale,
    int Hp, int Mp, bool Dead, bool Visible,
    bool Stealth, bool NoFight, bool Returning);
static GameActorObservationLabValue GameActorObservationLab.Capture(
    Unit unit, GameActorObservationScopeLab expectedScope);
```

Los números Kind son propios de Game, no los valores de GoActorKind ni un opcode. `Vector3` es un struct por valor. El resultado no contiene Unit, Transform, Buffs, arrays, strings, delegates o referencias de managers; conservarlo no retiene el actor ni su grafo World.

## Fuente y unidades

| Campo | Getter original y representación |
|---|---|
| RuntimeWorldId | `unit.ParentWorld.Id`: instancia runtime, nunca `Transform.WorldId` (template). |
| InstanceId / ZoneId | `unit.Transform.InstanceId / ZoneId`; ZoneId es la key actual. |
| WorldPosition / WorldRotationRadians | Una lectura de `Transform.World`, seguida de copias de sus Vector3 Position/Rotation. Rotation es XYZ en radianes; no hay cuantización a bytes, grados ni transformación de coordenadas WZ. |
| Scale | `unit.Scale` original. Character retorna 1f; Npc retorna `ZoneSpawnScale ?? Template.Scale`. No se multiplica por padres en este campo. |
| Hp / Mp / Dead | Propiedades int32 actuales, crudas, incluidos negativos/extremos. Sin clamp ni ×100. Dead se calcula exclusivamente como `Hp <= 0` en esa captura; no queda latcheado para llamadas posteriores. |
| Visible | `unit.IsVisible`. No se utiliza el bit de presentación `unit.Invisible`. |
| Stealth / NoFight / Returning | Tres llamadas al `IBuffs.CheckBuffTag` original con TagsEnum 100/345/148. No se reconstruyen ni serializan buffs. |

La composición de pose pertenece a `Transform.GetWorldPosition`: usa sus Quaternion/parentScale y orden original. El helper no reproduce esa matemática, no normaliza la rotación adicionalmente y no vuelve a aplicar la escala al resultado. StickyParent no participa en ese getter. No declara igualdad con un frame nativo físico, con WZ zone-local ni con un shader visual.

La coherencia `ParentWorld.Id == Transform.InstanceId` tiene fuente concreta: `WorldInstance.cs:37` inicializa Id con instanceId; `WorldManager.cs:562-564` indexa `_worlds` por `world.Id` y `GetWorld` (`:741-749`) busca esa clave; `Transform.cs:77-85` resuelve ParentWorld con `GetWorld(value)` al asignar InstanceId. El perfil exige esa igualdad y compara **ambos** campos con el expectedScope. El cero runtime se admite con un World real; `uint.MaxValue` es el sentinel `Transform.NoInstanceId` y se rechaza. ZoneId cero se rechaza. WorldTemplate.Id no entra en la comparación.

## Precondición de captura y límites

El caller debe ejecutar Capture sobre el scheduler dueño, en un punto quiescente para el actor, sus ancestors y buffs. El helper no toma un lock global Game, no pausa escritores y no garantiza una transacción de posición, puntos y flags frente a mutaciones arbitrarias. Que coincidan identidad y ámbito antes/después no demuestra que no haya ocurrido una secuencia ABA intermedia. La vida, la revisión de observación y la antigüedad admitida son responsabilidad del bridge futuro.

Se rechazan Unit null, tipos fuera de Character/Npc, ObjId cero o mayor que 24 bits, ParentWorld/Transform/Buffs ausentes, referencias de ownership inconsistentes, scope inesperado, pose no finita y Scale no finito/no positivo. Los valores signed cero de posición/rotación no se normalizan. Scale positivo subnormal finito no se rechaza por tamaño. Un error de los getters originales se propaga; no se sustituye por una observación vacía ni flags false.

Antes del getter World recursivo se recorre la cadena Parent con un límite explícito de **64 transforms incluido el actor** y detección de ciclos. Cada transform debe pertenecer a su GameObject actual y al mismo objeto ParentWorld/InstanceId de la captura; se validan Position/Rotation locales finitos y los Scale de BaseUnit utilizados por la composición. Los ancestors pueden tener otro ZoneId, como un carrier próximo a una frontera. Se vuelve a verificar ownership, ámbito y topología observada después de leer los datos. La cadena se guarda sólo como scratch local acotado; no escapa en el DTO.

64 es una restricción portable de este perfil, no un límite nativo demostrado. El resultado compuesto también debe ser finito: entradas finitas pueden desbordar durante la composición original. Estas comprobaciones no afirman thread safety global de Transform/Buffs ni reparan estados malformados. La validez temporal de HP/MP es la de la captura quiescente, no la de un ACK remoto futuro.

## Validación aislada

El dossier privado `artifacts/zonego/actor-observation-game-lab` fija HEAD62 `68e78782ffff58269c92e7f5f1bffb89bf9e7099`, un único overlay de producción Game y un probe privado nuevo. Full Game y Commons se compilan desde fuente en Linux Docker con SDK fijado por digest, caché NuGet RO, red deshabilitada y fuente/obj/assemblies en tmpfs. No se inicia Game Main/World Program, DB, login ni servicios; WorldServer no forma parte del contexto.

El probe usa Character/Npc originales, sus getters de Transform/Scale y Buffs.CheckBuffTag. Los datos de World/Template y el mapa tag→buff se construyen sintéticamente sin cargar DB; los Buff originales se insertan como datos controlados, sin Start/Exit/timers. Casos de jerarquía malformada usan reflection únicamente en el probe. Los casos de cambio de identidad entre lecturas emplean un IBuffs proxy hostil etiquetado como seam negativo, con Unit original; no prueban un scheduler productivo ni una carrera libre aleatoria.

Se comprueban capturas antes/después de movimiento, puntos, visibilidad, escala y tags; DTO separado; composición parent/nested original; derivados admitidos; cero runtime válido; muerto→vivo sin latch; finitud/extremos/ID/scope/ownership; ciclos y profundidad; y cambios observados de identidad/ámbito/topología. El informe final del probe, hashes de fuentes y logs pertenecen a su `proof-latest.json` y `validation-author.json`. No se repiten las campañas históricas Game122/82 ni la entrega62.

No hay aún vida/revisión wire, target, CanAttack/CanSeeTarget, relación efectiva, percepción espacial, fanout AI, ACK de gameplay, readiness/ZoneLoaded ni activación en Program. World conserva cálculo, relaciones, daño, crédito y muerte síncronos; esta lectura no los modifica.

## Delta de scratch y allocations

El helper inicial `61e24dc0…` y su author `9575a239…`/79 checks se conservan byteexact como historia en `actor-observation-game-lab/history/pre-inline-array`. El único delta posterior de producción sustituye `new Transform[64]` por un struct local `[InlineArray(64)]` con referencias managed, más su using y el bound constante. No utiliza unsafe, ArrayPool, caché ni estado compartido. Mantiene el mismo recorrido, profundidad máxima, detección de ciclos y comparaciones antes/después. No cambia DTO, getters, flags o scope.

Un nuevo pase focal FullGame+Commons, HEAD62+ese único overlay, pasó **20 checks**, cero errores y 88 warnings ajenos al archivo nuevo. Compara igualdad de resultados sin parent, con parent y profundidad64; conserva rechazos depth65/cycle. No repite los79 históricos. El informe es `inline-array-proof-latest.json`, run `inline-array-20261207T135542581954Z` (52,309s).

La medición A/B usa el método fuente anterior real recompilado en el Tool privado, no una fórmula estimada ni un DLL histórico. La transformación documentada elimina sólo sus declaraciones DTO duplicadas y renombra la clase; comparte los tipos actuales. Se ejecutan los dos métodos sobre las mismas referencias Npc, getters y thread, calentados 500 veces antes de medir. Son tres pares por forma, orden old/new, new/old, old/new, 2.000 capturas por método/forma/par. `GC.GetAllocatedBytesForCurrentThread` rodea sólo el loop; delegates, fixtures y resultado de medición quedan fuera.

| Fixture | Fuente anterior B/captura | InlineArray B/captura | Delta en 3/3 pares |
|---|---:|---:|---:|
| Npc sin parent, tags vacíos | 536 | 0 | 536 |
| Npc con un parent, tags vacíos | 584 | 48 | 536 |

Los 48B residuales del segundo fixture corresponden a la composición original `Transform.World`, que crea su `PositionAndRotation`; no se reemplazó ese getter. Buffs y otros getters originales conservan sus propios costes: no se promete captura ceroalloc para cualquier Unit, jerarquía o conjunto de buffs. El resultado elimina el array de scratch por llamada en este runtime/build, sin medir RSS, heap retenido global ni ahorro de una Zone funcional. No es reproducción de un binario nativo ni comparación de instancias completas.

Como evidencia independiente adicional se deriva un corpus sintético Python de cuatro observaciones152B y ACK144B desde el contrato wire `actor-observation-lab.v1.md`: Player/Npc (Kind Go0/1 explícitos), vidas token1/2, runtime0/7, signed32 extremos, flags vivos/muertos y float bits con -0. Se conserva en `internal/wire/testdata/actor-observation-vectors.json`; la derivación usa struct LE y hashlib, sin outputs Go/C# como expected. Su aceptación en Go/frontend se verifica por la integración Root separada; este pase Game no la afirma.
