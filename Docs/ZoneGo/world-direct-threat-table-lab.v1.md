# Tabla Direct World por vida de actor — laboratorio

Esta biblioteca aplica componentes Direct de verdad en una tabla Go acotada.
Todavía no recibe comandos, no está conectada al frontend ni al worker y no
actualiza el mirror World. No implementa AddAggro nativo, target, fanout,
Reset/Copy, daño, curación, crédito, loot ni quests. No habilita AI, ZoneLoaded
ni disponibilidad de una Zone funcional.

## Perfil numérico firmado

`Unit.AddUnitAggro(AggroKind.Etc, source, amount)` actual multiplica el importe
por `source.AggroMul / 100f`, convierte a int32, y después multiplica ese entero
por `owner.IncomingAggroMul / 100f` y vuelve a convertir. El baseline de ambos
getters World es100. La tabla recibe los bits de esos **factores ya divididos**;
no vuelve a dividir ni calcula `(nativeStat + 100) / 100`.

`ScaleWorldDirectRNELab(amount int32, sourceFactorBits, incomingFactorBits uint32)`
retorna `WorldDirectArithmeticLab` y error. Conserva por valor:

- `SourceProductBits`, producto de la conversión int32→f32 y factor source.
- `SourceTruncated`, truncamiento hacia cero del primer producto.
- `IncomingProductBits`, producto f32 de ese entero y factor incoming.
- `Delta`, truncamiento hacia cero del segundo producto.

Cada conversión/producto usa binary32 RNE separado, sin fusión ni reemplazar la
primera conversión a entero por un producto combinado. Los factores negativos
finitos y signedzero son válidos; se conservan los bits de ambos productos. Los
enteros truncados no tienen signedzero. El perfil no observa ni configura
MXCSR, FTZ/DAZ u otros modos de un motor nativo.

Se rechazan factores/productos NaN o infinitos y cada cast fuera del rango
int32 **antes de ejecutarlo**. El intervalo admitido de un producto binary32 es
`[-2147483648,2147483648)`. En ese extremo todos los valores f32 son enteros.
`float32(INT_MAX)` ya es2^31: amount INT_MAX con factor1 es rechazado, aunque el
importe de entrada sí sea int32. No se fabrican los resultados de un cast CLR
fuera de rango ni se presenta ese rechazo adicional como validación original.

El resultado se suma a Direct mediante `uint32(before) + uint32(delta)` y se
reinterpreta signed32: wrap explícito, sin clamp, saturación ni filtro positivo.
La fila existe incluso con delta o Direct cero; conserva valores negativos.
Damage y Heal no se almacenan ni se calculan en esta tabla.

## API y propiedad

```go
NewWorldDirectTableLab(scope WorldDirectScopeLab, limits WorldDirectLimitsLab) (*WorldDirectTableLab, error)
(*WorldDirectTableLab).ApplyDirect(owner, counterpart WorldDirectLifeKey, expectedRevision uint64,
    amount int32, sourceFactorBits, incomingFactorBits uint32) (WorldDirectMutationLab, error)
(*WorldDirectTableLab).Lookup(owner, counterpart WorldDirectLifeKey) (WorldDirectRowLab, bool, error)
(*WorldDirectTableLab).Snapshot(owner WorldDirectLifeKey) (WorldDirectSnapshotLab, error)
(*WorldDirectTableLab).RemoveLife(life WorldDirectLifeKey) (WorldDirectRemovalLab, error)
(*WorldDirectTableLab).Summary() WorldDirectSummaryLab
(*WorldDirectTableLab).Close()
```

`WorldDirectScopeLab` fija Epoch/LocalSession uint64, ZoneID int32 e InstanceID
uint32. `WorldDirectLifeKey` contiene además WorldToken/Generation uint64, ID
uint32 y Kind `WorldDirectPlayerLab=0` o `WorldDirectNPCLab=1`. Todos los contadores
de identidad deben estar entre1 y longMax; ID entre1 y0xffffff y ZoneID positivo.
InstanceID0 está permitido. El owner de una tabla debe ser NPC; la contraparte
puede ser Player o NPC, siempre con el mismo scope completo. No importa entity,
no conserva un puntero a GoActorSession y no introduce un ciclo de paquetes.

La tabla comprueba la forma de esas claves; **el caller debe resolver la vida
actual en GoActorSession y validar su stat-context revision antes de invocarla**.
Una clave sintácticamente válida no prueba liveness. Dos vidas del mismo ObjID
son claves distintas y nunca comparten filas por coincidencia del ID. El perfil
permite una relación NPC consigo mismo: no añade por analogía el gate self del
constructor nativo. El coordinador podrá declarar un perfil más restringido.

`WorldDirectLimitsLab` requiere valores explícitos: MaxOwners1..10000,
MaxRowsPerOwner1..128, MaxRelations1..4096. Son límites del perfil, no del binario
original. Se crean owners y filas sólo cuando se admite ApplyDirect. Todos los
gates de scope, revisión, capacidad y aritmética preceden las asignaciones o
modificaciones retenidas. Un error devuelve resultado cero y no cambia estado.
Una fila existente se puede actualizar estando alcanzado el límite de filas.

El owner no creado tiene revisión0. Toda operación admitida avanza su revisión
exactamente una vez, incluso un delta cero. `expectedRevision` debe coincidir;
longMax no avanza ni envuelve. El resultado por valor incluye Owner/Counterpart,
PreviousRevision/Revision, BeforeDirect/Direct, Created, Arithmetic,
OwnerRows/SessionRelations. No es un receipt de red ni aplica side effects.

Un único loop es dueño de la tabla mutable. No es segura para leer/escribir
concurrentemente mientras se modifica; varias tablas no comparten estado.
Lookup devuelve una fila por valor. Snapshot copia las filas a su propio array
y las ordena por ID, Kind, WorldToken, Generation, LocalSession, Epoch, Zone e
Instance; no presta mapas ni backing del owner. El snapshot puede mutarse o
compartirse separado de la tabla. La comprobación concurrente mide lecturas de
una tabla quieta y mutaciones sólo de esos snapshots, no escrituras compartidas.

## Retirada en ambos sentidos y revisión agotada

El índice inverso registra todos los owners que contienen una contraparte.
RemoveLife elimina la tabla de esa vida si era owner y sus filas en cualquier
otro owner. Incluye relaciones consigo mismo sin contabilizarlas dos veces.
El resultado detached enumera owners afectados, sus revisiones previa/nueva,
RowsRemoved y OwnerRemoved; no expone ningún mapa privado.

Cada owner afectado avanza revisión. Los owners supervivientes con cero filas
conservan su revisión hasta retirar esa vida de owner: volver a expected0 no
puede crear un ABA silencioso. Esos owners vacíos siguen contando para MaxOwners.
Las vidas retiradas no se mantienen en un tombstone global; el core/coordinador
debe rechazar referencias viejas. La tabla por sí sola no es un registro de vidas.

RemoveLife hace preflight de **todas** las revisiones antes de modificar una
relación. Si alguna está agotada, devuelve error sin mutar. En ese caso el
coordinador **debe cerrar/purgar inmediatamente core y tabla, no continuar ni
emitir RetireACK**: conservar relaciones de una vida ya retirada sería inválido.
Close es incondicional e idempotente, borra owners/índice inverso/contadores aunque
las revisiones estén agotadas, y hace rechazar usos posteriores. También admite
receiver nil. Una tabla cero sin constructor no es válida para operar.

No hay secuencia de comandos, deduplicación de operaciones, stat freshness,
receipts o callbacks en esta biblioteca: son responsabilidad de la próxima
integración. Repetir ApplyDirect con la revisión nueva vuelve a aplicar la
operación; el coordinador debe impedir replay antes de llamarla.

## Evidencia independiente y pruebas

El test contiene como literal el JSON independiente de Regression, SHA256
`56674aaf25f96eac550c3062584a3f7c923a450012e0737dfc8771e55ffbc4c4`:
`artifacts/zonego/world-direct-threat-oracle/run-20261207T105538668003Z/derived-vectors.v1.json`.
La prueba verifica esos bytes por SHA y es obligatoria, sin env/mount opcional
ni SKIP. No se generaron esperados llamando Go.

La procedencia C# completa queda en
`world-direct-threat-oracle/validation.json`, SHA256
`491cda96291624af45d0958c863b6aaf0c1d5c1d26c127c0b48bc274e63292f7`.
El camino Unit se ejecuta por reflexión en el Game existente fijado por SHA
`3e99ca588f3ad29c631d1ff43a84c680cf14b1ae777d2a04cdeb65f77b799f27`,
con SkillManager privado de tags vacíos. La auditoría CIL coteja el fragmento
numérico y getters con las fuentes actuales; no demuestra identidad global del
assembly antiguo ni ejecuta el World completo. Aggro.cs actual se enlaza aparte
con un stub Unit sólo para su tipo owner, y sus60resultados se comprueban también.

El productor Fraction modela RNE por operación y un probe C# independiente los
contrasta:75casos,60admitidos y15fuera del perfil. Cincuenta admitidos invocan el
`Unit.AddUnitAggro(Etc)` actual con getters de bonuses reales y una fila existente;
los otros10admitidos ejercitan factores raw/aristas con el helper source-linked.
Los56candidatos marcados actual_unit incluyen6rechazados antes del cast; no se
presentan como56ejecuciones Unit. El oráculo contiene Damage/Heal iniciales para
verificar que Etc no los cambia; esta tabla sólo compara/aplica Direct. El test
siembra privadamente la fila existente declarada por cada caso, sin añadir una
API de setter a producción. Ningún caso es una captura DLL o gameplay.

Pase autor Linux Docker sobre HEAD60 `7f08a504f427e31e2e394741f0a53028e543cbcb`
más sólo estos dos Go, contexto RAM280archivos/2314240B. Go1.27.4 Alpine por
digest, CPU2/RAM1GiB, red none, rootfs RO, UID/GID65532, caches/tmp en RAM.
No se compila el módulo completo ni se repiten campañas previas.

- Ocho focales sin SKIP, incluidos75vectores y7discriminadores manuales. Gates
  de identidad/capacidad/revisión/casts sin mutación, wrap, filas0/negativas,
  purga en ambos sentidos/self-edge, ID reutilizado, ABA vacío, agotamiento y
  Close incondicional, snapshots independientes y ocho lectores de tabla quieta.
- `go vet ./internal/aggro`: PASS.
- `FuzzWorldDirectTableLab`,5s solicitados,22128ejecuciones/6,004s: PASS. Secuencias
  de Add/Remove con presupuestos verifican índices directo/inverso y contadores.
- Lookup por valor,100mediciones de la prueba:0asignaciones. Snapshot, creación
  de mapas/filas y RemoveLife sí asignan; no se afirma0alloc global ni ahorro RAM.

Dossier: `artifacts/zonego/world-direct-threat-table-lab/validation.json` y
`proof-latest.json`. El pase se inició10:57:35,903UTC y terminó10:57:55,647UTC;
19,743s de orquestación, pruebas focales0,003s. Un primer intento de formateo no
llegó a Docker por comillas inválidas del helper Python privado; se corrigió
ese helper antes del pase. No fue un fallo de compilación ni se cambió producción
para acomodar un test. Las dos fuentes permanecieron iguales durante el pase.

Esta unidad aporta una biblioteca aplicada y comprobada. Integrarla con vidas,
stats frescos, comandos, frontend C#, mirror y efectos World sigue pendiente;
no se declara la capacidad end-to-end completa por pasar este componente.

