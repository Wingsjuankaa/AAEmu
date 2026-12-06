# Nacimiento estático: áreas, pesos y grupos

Fecha local: 2026-12-05. Perfil `world-npc-birth-lab-v1`, Linux/Docker privado.
Amplía la población ordinaria; no habilita entrada de jugadores ni `ZoneLoaded`.
ZG-006/007 continúan en progreso. No es una Zone funcional ni aceptación de ahorro.

## Cobertura real de la escena 179

Se reutilizan escena, SQLite y catálogo ambiental con los hashes de
[población ordinaria](npc-population-lab.v1.md). El pack de cinco tablas sigue
siendo un único buffer compartido. Se añade un índice global de ocho bytes por
`npc_group_members` (1.568 filas), no una copia de todos los descriptores por mapa.
Las vistas de grupo leen las columnas originales; devuelven valores sin alias
mutables. Conservan líderes, regla de aggro, respawn, offsets y tensión.

Los 329 placements siguen clasificados, con todos los puntos, triángulos, paths
y referencias de roaming conservados. El nuevo plan deriva:

| Concepto | Cantidad |
| --- | ---: |
| Placements estáticamente activos | 312 |
| Placements pendientes de ciclo temporal | 16 |
| Placement pendiente de señal de activación | 1 |
| Unidades de población inicial | 485 |
| Instancias de grupo | 19 |
| Solicitudes de actores, tras expandir los grupos | 527 |

Las 50 áreas y los cuatro placements con varios miembros entran en esta prueba.
Los grupos presentes son 120/125, de tres miembros, y 15, de cinco miembros.
Un grupo cuenta como una unidad de población, no como un único actor. Las reglas
`aggro_rule_id`, `enable_respawn` y `formation_tension` se conservan pero aún no
se ejecutan como AI/respawn.

La primera ejecución real resolvió 527 solicitudes: **511 NPC creados por World,
16 rechazos y cero pendientes**. Los 61 actores de los 19 grupos fueron aceptados.
No se fija 511 como resultado permanente: las ventanas y gates de World conservan
la autoridad para rechazar. La coincidencia con un conteo nativo histórico de
511 unidades no demuestra equivalencia de carga, posiciones, AI ni memoria.

## Frontera nativa, reproducible sin Windows

Se consulta el proyecto Ghidra existente como una **vista de sólo lectura** desde
un contenedor Linux sin red; nunca se ejecuta la DLL. No se duplica el proyecto,
cliente, runtime o SQLite. El pequeño proyecto activo de headless se crea vacío
en tmpfs: `-readOnly` por sí solo no abre una `.gpr` situada en un mount read-only.
El script usa `DefaultProjectData(..., false, false)` y `getReadOnlyDomainObject`.

Target PE x64: `x2game-dev_dedicate.dll`, 24.235.008 bytes,
SHA-256 `8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`.
Base analizada y preferida PE: `0x39000000`. No se transfieren RVAs de otra build.
Ghidra 12.1.3, JDK Linux fijado por digest:
`eclipse-temurin:21-jdk-jammy@sha256:d8f38a1b0dd10ea48bfdd161614157d29ef6154ca86371446dcd54cadcda8faf`.

Los exports contienen pseudocódigo, instrucciones con bytes, strings y callees.
El verificador contrasta **cada instrucción** contra las secciones del PE real;
el hash guardado en la base Ghidra no se acepta como prueba de memoria no parcheada.
Rechaza bytes alterados, instrucciones sin respaldo, duplicadas, RVA incorrecta,
rebases sin verificar y otra identidad de PE. Sus negativos usan bytes sintéticos,
sin ejecutar ningún programa.

Dos contenedores independientes exportaron los mismos 17 procedimientos:
399.149 bytes, SHA-256
`004054c088f240152eeede2bede4d21aef488e4f5b8bc1d8c3b73810e437b660`.
Coinciden las **2.511 instrucciones / 10.370 bytes de instrucciones** con la DLL.
Esto ancla la evidencia estática, no prueba ejecución o física nativa completa.

| RVA | Frontera observada |
| --- | --- |
| `0x344530` | Expandir grupo y formar anuncios con ordinal de miembro |
| `0x348AF0` | Elegir miembro, punto/triángulo y emitir nacimiento |
| `0x34A410` | Normalizar pesos e inicializar contadores |
| `0x347F90` | Recibir snapshots y asociarlos al bucket de población |
| `0x344900` | Recibir rechazos por miembro/punto/triángulo |
| `0x344350`, `0x33C470` | Pool/registro de IDs de grupo |
| `0x349730` | Nacimiento inicial hasta `maxPopulation` |
| `0x34CA40`, `0x34BFB0` | Ancla, orientación y offsets relativos al move leader |
| `0x348A40`, `0x347A00` | Envío y validación de posición nativa |
| `0x343310` | Retirada de miembros del grupo |
| `0x34FAD0` | Copia de estructura/parámetros y contenedores; no limpieza del estado temporal |
| `0xAFE6F0`, `0xAFE9E0` | Loaders SQL de miembros y grupos |
| `0x0ADC00` | Rotación de vector mediante quaternion |

El loader confirma `is_leader` en bit 0, `is_move_leader` en bit 1, offsets XYZ
y tensión float32; el de grupos conserva regla de aggro y `enable_respawn` bit 0.
Se conserva el orden de miembros por ID cargado. En los grupos de esta escena no
hay miembros referenciando NPC ausentes; la política nativa que filtra descriptores
faltantes/deshabilitados requiere clausura adicional antes del manifiesto general.

## Identidad, muestreo y decisiones Go

El binario confirma que `memberIdx` es el índice del descriptor miembro,
`pointIndex` el candidato de posición y `triIndex` el triángulo. Los nombres JSON
históricos `member_index/part_index/table_index` se conservan para compatibilidad.
**No son un ID de actor único**: pueden repetirse incluso anuncios idénticos.

El registro deja de rechazar/colapsar esos anuncios. Mantiene ocurrencias pendientes
por bucket y empareja también template y contexto de grupo. Las respuestas
indistinguibles consumen ocurrencias en orden de solicitud; los hijos de grupo
pueden llegar fuera de orden sin intercambiar su identidad. Sólo World asigna IDs
de actor. Los eventos registran el ordinal interno de solicitud por separado del
wire. Los rechazos comparan el echo completo y no inventan un código de motivo.
Duplicar el mismo ID World sigue siendo un error.

Los miembros usan pesos normalizados: primer sorteo, después máximo déficit
entre proporción deseada y población elegida. No se sustituyó por sorteos
independientes ni se generan todos los miembros de un spawner ponderado.
Las áreas usan sus `areaRate` y déficit de ocupación; se conserva la comparación
nativa con jitter `0.001`, cuyo float32 es `6f12833a` en VA `0x39F9EDE0`.
El muestreo triangular ordena dos uniformes y obtiene pesos
`(min, max-min, 1-max)`, sin convertir vértices en NPC. El heading de área usa
grados enteros 0..359 convertidos a radianes.

La formación resta el offset del **move leader**, gira alrededor de Z y suma el
ancla. Se restan los offsets antes de sumar coordenadas para no introducir pérdida
por cancelación. No se confunde el leader de aggro con el move leader. Los tests
usan ambos en filas distintas y una superficie analítica inclinada.

Decisiones internas explícitas del laboratorio Go:

- PCG por seed/placement para replay, sin afirmar secuencia RNG nativa.
- IDs de grupo positivos, consecutivos por sesión, sin reutilización en esta
  fase. Se separan de IDs de template y de actor. No es aún un allocator de
  producción con generaciones/reconexión.
- Coordenadas Z de la superficie fuente y offsets. No se reproduce aún el snap,
  lift `0.4`, tolerancia `0.1`, ocupación o reajuste por colisión de la Zone nativa.
  World mantiene sus reglas de grounding y sus arreglos existentes.
- Campo de triángulo completo de 16 bits; no se copia el truncado a byte observado
  en una rama nativa de grupos. Esta escena no alcanza ese borde.
- Presupuesto explícito de **1.024 actores por sesión**. El límite anterior de 512
  no cabía con 527 solicitudes. Excederlo falla antes de publicar una población
  parcial; no se omiten placements para fabricar un éxito.

Estas decisiones no habilitan una capacidad jugable ni una nueva regla de combate.
Colisión y generación de IDs a largo plazo siguen siendo gates de promoción.

## Validación, entrega y límites

El verificador Python vuelve a comprobar todos los campos de la escena contra
la lectura Go; después contrasta decisiones, máximos, pesos, templates, escalas,
índices geométricos, barycéntricas, formación, rangos de ocurrencias y grupos con
SQLite y `.g` independientes. Las escalas se comparan por bits float32: un JSON
`1.05` y el float32 `1.0499999523162842` son el mismo valor en ese contrato.

Cada uno de los 527 requests termina en un snapshot o rechazo con ordinal propio.
La API World confirma todos los IDs aceptados, template, XY y sector XML, incluso
para el placement en origen cero ya documentado. Todos se retiran explícitamente
antes de desconectar; contador global de mirrors y registro de sesiones quedan
vacíos. No se recrea World ni se alteran los servicios normales.

El worker usa `scratch`, UID 65532, mounts read-only, sin capabilities ni puertos,
CPU acotada y límite de 128 MiB. **El límite no es RSS medido ni ahorro de una Zone
funcional.** Se mantienen en pendiente AI, aggro, respawn, activación temporal,
física, navegación completa y comparación funcional de RAM/CPU.

```powershell
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcBirth -WithNpcPath -WithWorldIntegration
# Sólo esta prueba, con World privado ya disponible y sin otros peers:
python -B Scripts/RunAa10ZoneGoBirthProof.py
# Consulta nativa de sólo lectura; requiere el proyecto/distribución existentes:
python -B Scripts/InspectAa10ZoneGoSpawnerNative.py --addresses 39344530 39348af0 3934a410 39347f90 39344900 39344350 3933c470 39349730 3934ca40 3934bfb0 39348a40 39347a00 39343310 3934fad0 39afe6f0 39afe9e0 390adc00
```

Resultados reemplazables en `artifacts/zonego/birth`; corpus, constantes,
instrucciones verificadas y reproducibilidad en `artifacts/zonego/native-population`.
Se versiona sólo el fixture sintético de 2.353 bytes, código y documentación.
La suite incluye fixtures/probe C#, tests/vet Go, diez fuzzers, negativos del
verificador PE, smoke de ocho sesiones, bootstrap real y rutas como consumidor
no relacionado. Los fallos iniciales de tooling/verificación no se presentan
como fallos de la mecánica ni se solventan modificando datos retail.

Imagen final contrastada otra vez con ambos perfiles (511/16 y 244/16), con
hashes de todos los fuentes de producción Go iguales a los del checkout:
`sha256:9231f7abe5b39a8f4b5a8cd1518cfdc7a372c2b1b0848b3c428935946c1dfb7e`.
Sólo se ejecuta en el laboratorio. La imagen World continúa en
`sha256:8f24dfdca741e20c6e5e381e35ea90f85cecf7cab461ab02da60488d99b4b7ed`.
El cierre temporal continúa en [predicados temporales](spawner-time-predicates.v1.md).
Durante esa revisión se rectificó la etiqueta de RVA `0x34FAD0`: su cuerpo copia
estructura y contenedores desde otro argumento; no prueba un reset del estado
temporal ni la inicialización del campo de hora anterior `+0x208`. La copia y el
cuerpo de `InitFromSpawnerParam` estaban exportados, pero la etiqueta previa de
«limpieza» era incorrecta. Esa etiqueta no se usó como regla del planner Go.
