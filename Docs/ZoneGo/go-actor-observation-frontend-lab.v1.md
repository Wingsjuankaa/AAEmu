# Frontend privado de observaciones H4

Estado: pase combinado de laboratorio aceptado por el autor del incremento 63,
pendiente de revisión/publicación coordinada. Evidencia en
`artifacts/zonego/actor-observation-frontend-lab/validation-author.json`. Una
muestra confirmada no concede AI, una lease fresca ni ZoneLoaded aceptado.

## Contrato y API

H4 usa `AA10GOH4`, versión 4 y features exactas `0x6f`. Conserva actor lifecycle y
facts absolutos H3, con secuencias de facts y de observación independientes. Los
perfiles H1/H2/H3 conservan sus valores y cuerpos. H4 no admite Direct numérico V2.
Las observaciones usan `0x7f07`/152 bytes y el ACK `0x7f08`/144 bytes; el framer de
recepción H4 ocupa 148 bytes. Los offsets y el significado se fijan en
[actor-observation-lab.v1.md](actor-observation-lab.v1.md).

`GoActorObservationVector` es un `readonly record struct` con propiedades X/Y/Z;
el JSON predeterminado conserva las coordenadas. `GoActorObservationValue`
contiene RuntimeWorldId, CoordinateFrame, Flags, Hp/Mp signed sin multiplicarlos,
Scale, WorldPosition y WorldRotation en radianes. El tipo neutral Game Player=1,
Npc=2 se convierte explícitamente a wire Player=0, Npc=1.

```csharp
Task<GoActorObservationAck> GoPrivateActorDirectory.ApplyActorObservationAsync(
    GoWorldDirectLifeHandle life, ulong worldStateRevision,
    GoActorObservationValue value);
bool GoPrivateActorDirectory.TryGetActorObservationSync(
    GoWorldDirectLifeHandle life, out GoActorObservationSync sync);
```

El llamador aporta una revisión positiva creciente por vida; el frontend obtiene
PreviousStateRevision de su última confirmación. La secuencia es única para la
asignación. RuntimeWorldId coincide con InstanceId, instancia 0 es válida y
`uint.MaxValue` sigue siendo sentinel rechazado. Pose y rotación son finitas;
Scale es finita y positiva. Dead equivale exactamente a Hp<=0 y no se derivan
reglas AI de los otros flags.

## Ownership, colas y confirmación

El DTO se copia por valor al encolarse. Comparte la cola ya acotada de una
operación activa y 16 pendientes con lifecycle/facts; no existen waiters de
admisión ilimitados. No se invocan getters Game dentro de gates de transporte.
El propietario retiene sólo metadatos por vida después del ACK: revisión,
secuencia, hash y estado. No mantiene una segunda tabla World de poses/HP.

La petición pendiente se reserva antes del envío. El ACK debe concordar en
asignación, epoch, vida completa, secuencia, revisiones, hash del cuerpo,
RuntimeWorldId y CoordinateFrame. Un ACK repetido exacto del último cuerpo se
ignora sin completar la petición siguiente. Error de correlación, límite,
timeout o incertidumbre de transporte cierra y revoca la réplica; no modifica
World, no vuelve a native y no ejecuta callbacks gameplay.

UPDATE de stats conserva observaciones y facts. RETIRE/replace de esa vida
invalida su observación, su replay y cualquier petición propia pendiente; una
vida nueva con el mismo ObjID comienza sin muestra. Close elimina todo.
Dead→Hp>0 está permitido para una muestra posterior de la misma vida; no elimina
OwnerDead terminal de facts H3. Una ausencia de observación nunca usa BEGIN como
fallback.

## Captura e investigación reproducible

El helper Game requiere el scheduler propietario y un punto quiescente. Captura
Transform.World mediante el código original, incluyendo parent, escala y
rotación; sus comprobaciones before/after no son atomicidad global ni defensa
frente a ABA arbitrario. El puente World comparte bindings y pump con facts y
no conserva otro mapa de Units.

El probe nuevo `Tools/AA10GoActorObservationProbe` separa vectores Python, peer C#
controlado por TCP Commons real y recorrido Game→puente/frontend→CLI Go real.
El fixture Python de cuatro casos está fijado por SHA
`928aa04eadef6d9d4e35ec86228be0f22b984fed7092c9993535638429d7f52b`;
incluye instancia 0, signed extremos y ceros con signo. No se genera desde Go/C#.

El modo original usa Character/Npc concretos y writers actuales, con fórmulas,
buffs y catálogo de prueba declarados, sin DB/Main. Guarda DTOs pequeños de las
capturas, bytes canónicos del proxy, ACKs y JSONL del store Go. Un replay de bytes
no significa repetir un efecto World. La frecuencia, edad máxima de muestra,
integración del scheduler productivo, percepción/LOS, AI y memoria de Zones
funcionalmente equivalentes permanecen pendientes.

## Pase del autor

`run-20261207T141333221322Z` terminó exit 0 en 80,658 s. Compiló Commons, Game,
World y el Tool en RAM desde HEAD62
`68e78782ffff58269c92e7f5f1bffb89bf9e7099` más 19 overlays explícitos: 16 propios,
el helper Game y los dos archivos del puente. Hubo 0 errores y 152 warnings de
base. Las fuentes antes/después coinciden. Reutilizó el ELF H4 de producción SHA
`7f07707920619508b16d975b1d8050e233ade90b9b95610722f4b7530ac35488`;
no reconstruyó Go ni repitió campañas históricas.

Los vectores y TCP controlado pasaron 155 comprobaciones: offsets y bits f32
contra Python, EOF/shape, validaciones, aislamiento de H1/H2/H3/H4, correlación
SHA/revisión/token/secuencia, timeout, retirada y cola llena sin waiters huérfanos.
Las comprobaciones de otros perfiles son acotadas a esa nueva frontera, no una
repetición de las campañas anteriores.

El recorrido original pasó 24 comprobaciones con dos vidas y cuatro batches:
ocho muestras nuevas, un replay exacto de transporte, HP NPC 1000→0→33, MP signed,
pose y rotación world parentadas, escala y tags originales de Buffs. El proxy
retuvo un ACK Go del NPC; World cambió después y el batch conservó sus valores
desprendidos. Los ACK no aplicaron valores de vuelta a World. UPDATE conservó
metadatos y facts; RETIRE retiró las muestras. La terminalidad de facts H3 quedó
intacta después de una muestra viva. En este modo se asigna HP directamente para
observar estado; no se afirma un nuevo pase de DamageEffect/DoDie/recompensas.

El primer intento `run-20261207T141125289696Z` se conserva con tres CS1061 del
puente: referencias a InstanceId donde el tipo existente expone
TransformInstanceId. No ejecutó probes. El segundo build se justifica por esa
corrección de compilación; no se reescribió el intento ni se reinterpretó como
prueba pasada.
