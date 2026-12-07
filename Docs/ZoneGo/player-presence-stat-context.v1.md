# Presencia Player y contexto de stats: frontera de integración

`DecodeUnitStatePlayer` decodifica un cuerpo completo WZ `0x0007` del perfil
Character actual de World. Publica una proyección por valor después de EOF y
no conserva el buffer, equipos, apariencia o buffs. Esta unidad no agrega el
opcode a Registry, no admite actores ni aplica aggro. El contexto de stats y
su transporte descritos abajo son una propuesta; no existen aún en el worker.

La base de la prueba es HEAD55
`f785c3360fd7e28cd0e44a1d63e279dedbc2bf67` más dos archivos nuevos de `wire`.
La implementación paralela del catálogo56 queda fuera del contexto compilado.

## Fuente y autoridad

`AAEmu.Game/WorldIntegration.cs:BuildWzUnitStateBody` usa
`SCUnitStatePacket.WriteWzBody`. `PlayerEnterService` construye el cuerpo y
`AAEmu.World/Core/Packets/Wz/WZUnitStatePacket.cs` lo transmite sin añadir
campos. La cadena de `UnitStateWireSerializer` escribe Identity, Placement,
Appearance/Equipment, Relation, Gameplay y Character; después siguen Buff y
Action. El opcode `0x0007` comparte el nombre UnitState con otros tipos de
Unit: este decoder exige el discriminador Character0, no reconoce otros tipos
por compartir un prefijo.

El NPC actual usa WZ `0x0002`, un prefijo de nacimiento, identidad Npc1 y otro
final. `entity/npc.go`, `entity/full_item.go` y
`entity/testdata/entity-fixtures.json` son referencias del perfil ya aceptado,
no un cuerpo Player intercambiable. Se reutilizan `wire.Decoder`, Position y
su política de cursor acotado; el codec nuevo no importa `entity` ni modifica
el parser NPC. El corpus NPC declara el mismo Game assembly SHA que la
prueba Player; esa coincidencia no elimina las diferencias de los cuerpos.

Los fixtures Player se produjeron en Linux Docker con SDK fijado, sin iniciar
Game/World. El proyecto privado enlaza los serializers actuales UnitState,
SCUnitStatePacket, Equipment y Posture. Los writers de instancias anidadas y
getters se ejecutan desde los assemblies existentes, fijados separadamente:

| Assembly administrado | SHA256 |
|---|---|
| AAEmu.Game.dll | `3e99ca588f3ad29c631d1ff43a84c680cf14b1ae777d2a04cdeb65f77b799f27` |
| AAEmu.Commons.dll | `9e79ab7e00ab1dd85145685f3dcdf2c62c9958fcec3e542f56a5ac3f53deafda` |

No se presenta ese assembly como una recompilación completa del checkout.
`csharp-reproduction-*/provenance.json` registra los hashes antes/después de
fuentes enlazadas, assemblies y probe; la reproducción independiente generó
exactamente el mismo JSON. Son sentinels sintéticos escritos por C#, no
capturas de un cliente, tráfico vivo ni ejecución de una DLL nativa.

## Contrato de bytes admitido

Todos los enteros son little endian. Bc ocupa3 bytes; Text usa longitud u16 y
UTF8. Se impone el presupuesto existente `MaxBodyBytes=65533`. El perfil
rechaza Text mayor32767 o UTF8 inválido; conserva NUL dentro de Name en vez de
convertirlo en una clave de identidad. Bool conserva la regla del Decoder
existente: byte distinto de0 significa true.

| Orden | Campos/anchos |
|---|---|
| Identidad | ObjID Bc, Name Text, WorldID i8, RegionID i8, Global bool, Type u8=0, CharacterID u64, IdentityValue i64, MasterName Text |
| Placement | Position11, Scale f32, Level/Heir i8, override pair2 y selectors4 raw, ModelID u32 |
| Equipment | máscara u64 de34 slots; slot19..25 template u32, resto FullItem; activation mask u64 |
| Appearance | tag0..3 acumulativo; hair36B, body16B, face con dos grupos PISC, weights/colors y modifiers u16≤128 |
| Relation | target Bc, HP/MP u64 en centésimas, attach i8 y parent Bc si!=−1, bonding i8=−1, postura y looted |
| Gameplay | weapon i8, skill/passive counts u8, state/appellation/dye/temp13B, dos PISC, heading3/race1, PISC4/3/4, flags u16, attack faction u8, opcionales |
| Character | expertise29×(u32,u8), active abilities u8+n, duel Bc/team/camp, visual8, premium u32, Bless y Reinforce |
| Buffs | tres listas count u8, máximos32/20/28, cada registro con SkillCaster y dos PISC4 |
| Action | StateType i32; si!=0, Time/Duration i32 y dos f32 (16B); EOF exacto |

FullItem conserva el framing de la fuente: template u32; si es0 termina;
si no, id64/grade8/flags8/count32/detail8. Detail0 no tiene payload; detail1
tiene25 bytes y PISC18. Después siguen45 bytes de fechas/lifespan/autor/world.
Otras variantes fallan con `ErrUnitStatePlayerUnsupported` y `ErrBody`.
No se calculan atributos desde equipos ni desde activation mask.

Posturas admitidas:0 sin payload,1 con1B,4 con5B,7 con13B y8 con8B. Bonding
distinto de−1 y otras posturas fallan; no se admite una presencia parcial.
Flags Character admitidos: `0x21e0`. FirstHitter `0x0100` agrega Bc+i32=7B;
HighAbility `0x0080` agrega cuatro u16=8B; GM `0x0040` agrega nueve i8=9B.
Invisible `0x0020` e Idle `0x2000` no agregan bloques. No se adjudica al Player
el flag Slave `0x0800`.

Bless usa count i32 de1..3, páginas28B y trailer12B. Reinforce usa dos count
u32 con filas9B y6B, acotadas por bytes restantes mediante multiplicación
uint64. No se asignan listas del tamaño declarado. SkillCaster admite tags
0/1/4 sin cola,2 con21B y3 con4B; cualquier otro tag falla. Los floats visuales,
de posturas y Action consumidos sin uso se conservan como bytes no
interpretados. Scale utiliza el gate finito existente de `Decoder.F32`; es un
límite del perfil del codec, no un clamp de World o prueba de elegibilidad.

La proyección devuelve ObjID, CharacterID/IdentityValue, nombres, contexto
World/Region, Position/Scale/Level/Heir/Model, target/parent, HP/MP, máscaras,
flags/ActionState y SHA256/tamaño del cuerpo. `CharacterID` es persistente;
ObjID es la identidad Bc de la sesión. Ni nombres, plantilla, spawner ni
CharacterID sustituyen ObjID. Un ID0 preservado por el codec no es un actor
admitido: la validación del lease pertenece a una capa posterior.

## Stats de World: representación confirmada y propuesta compacta

`Unit.AggroMul` corresponde al enum90 (`0x5a`) e
`Unit.IncomingAggroMul` al62 (`0x3e`). Ambos getters ejecutan
`(float)CalculateWithBonuses(100d, attribute)`. La fuente agrega flat estático,
flat dinámico, percent estático y percent dinámico, en ese orden, y termina
en UnitAttributeLimitRules. Los modificadores dinámicos pueden depender del
tiempo; escuchar sólo AddBonus/RemoveBonus no prueba frescura.

La auditoría55 del SQLite autoritativo confirma esos IDs, modificadores reales
y ausencia de rows de límites62/90 en ese conjunto. Esto no prueba que el
stat int32 que consulta el servidor nativo tenga la misma representación.

El probe agrega y retira un Bonus Value de atributo90 y lee getters reales del
assembly. Los cinco casos ejecutados son:

| Bonus flat90 | AggroMul porcentual | Factor f32= getter/100f | Incoming factor |
|---:|---:|---:|---:|
| 0 | 100 | 1 | 1 |
| 50 | 150 | 1.5 | 1 |
| −100 | 0 | 0 | 1 |
| −150 | −50 | −0.5 | 1 |
| 33554434 | bits1275068442 | bits1218697004 | 1 |

El contexto propuesto se llama **WorldComputedFactors**, no NativeStat.
Conservaría los bits f32 de ambos getters y ambos factores calculados en
World. El consumidor comprobaría finitud y coherencia de la división RNE
declarada. No tomaría baseline100 como delta100, que produciría factor2 en el
kernel nativo firmado. Tampoco haría `int(getter−100)` para llamar al kernel:
el getter compone en double antes de convertir, mientras ese kernel convierte
el stat signed32 a f32 antes de sumar100. El caso grande discrimina esas
representaciones. No se infiere el cálculo desde nombres de campos ni desde
un bonus individual. Los valores negativos no se reparan a0 silenciosamente.
`getter-representation-vectors.v1.json` contrasta los cinco resultados C# con
Fraction/RNE: en33554434 el factor World es bits1218697004 y el perfil que
supusiera stat=bonus produce1218697002. Pasar getter100 como stat produce
bits1073741824 (factor2). Son comparaciones de perfiles declarados, no una
identificación del stat efectivo de NPC o Player nativos.

El protocolo actual no transmite estos cuatro words en WZ7 o WZ2. Una futura
extensión negociada sólo Go, aún sin opcode asignado ni implementación, puede
usar esta propuesta96B; no se agrega al cuerpo nativo existente:

| Offset | Propuesta WorldComputedFactors v1 |
|---:|---|
| 0 | magic8 `AA10AGC1` |
| 8 | version u16=1, flags u16 BEGIN1/UPDATE2 mutuamente excluyentes |
| 12 | total u32=96 |
| 16 | sessionEpoch u64 |
| 24 | worldLeaseToken u64 |
| 32 | revision u64 |
| 40 | ObjID u32 con byte alto0 |
| 44 | actorType u8 Character0/Npc1, reserved3=0 |
| 48 | SHA256 del último snapshot WZ7/WZ2 que estableció el lease |
| 80 | AggroGetterBits, IncomingGetterBits, AggroFactorBits, IncomingFactorBits:4×u32 |

La versión/rangos/números y el opcode necesitan aprobación de integración;
no son bytes observados de un servidor nativo. Un perfil de aplicación de
factores debe decidir separadamente truncamientos, wrapping y componentes de
tabla. El `AddUnitAggro` C# actual aplica dos multiplicaciones con cast int
entre ellas; el kernel nativo de transferencia usa u32→f32 y low32 de CVTTi64.
La nueva representación no declara equivalencia automática entre esas reglas.

## Lease, orden y actualización necesarios antes de aplicar tabla

El mínimo propuesto usa BEGIN(token nuevo) antes del snapshot, enviados como
un lote atómico en la misma cola de la conexión. El token es no0 y monótono por
sesión; sessionEpoch distingue reconexiones. Go mantiene un BEGIN pendiente y
admite sólo después de validar snapshot completo, tipo, ObjID y digest. El
lease local puede tener además su generación, sin fingir que ésta autentica
bytes World que no la incluyen. La presencia legacy sin contexto puede
decodificarse, pero queda `StatsUnavailable` y no autoriza aplicar WZ44/45/47.

UPDATE exige mismo epoch/token/tipo/ObjID/digest de lease y revision creciente.
Un UPDATE no reemplaza por sí solo el snapshot. Remove/transferencia de
instancia retiran lease, contextos, filas entrantes/salientes, target y trabajo
encolado; desconexión purga todo. Un BEGIN nuevo sobre ObjID reutilizado no
puede heredar stats o tabla. La atomicidad del lote y las reglas de sesión son
trabajo pendiente en World y Go; un hash igual no distingue dos vidas con
snapshot idéntico.

WZ44 contiene tres Bc independientes: target, source y unitInCharge. No se
convierte unitInCharge en source ni se atribuyen stats por CharacterID o por
el nombre del owner. Los productores no normalizan todos los actores de la
misma manera; Slave/Mate/otros tipos necesitan una regla de atribución
demostrada o un rechazo explícito, no una presencia Character fabricada.
La frescura no puede depender sólo del emisor y destino inmediatos: Copy puede
operar sobre actores presentes en filas anteriores, y heal/fanout sobre más actores.
World debe actualizar los factores pertinentes antes de cada operación o
responder a una solicitud acotada con todos los IDs requeridos, incluyendo
modificadores dinámicos evaluados en ese punto. Una revisión de contrato debe
fijar ese punto de muestreo y el lote de comando. Si faltan contexto o actor,
el resultado es Unsupported/PendingStats explícito, nunca factor1 inventado.

World conserva daño, recursos, inventario, buffs, tagging, quests y créditos.
Go no vuelve a aplicar daño al recibir reports de aggro. Los consumers ZW34,
2e,41,0d y3d/3e/3f tienen contratos separados en la auditoría55; ZW34 no
reescribe Npc.AggroTable. El mirror de World necesita una decisión explícita
de sincronización al habilitar tabla Go; no se llama AddUnitAggro como ACK.

## Pruebas ejecutadas y siguiente vertical mínimo

El JSON C# fijado por SHA
`806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2`
contiene11 cuerpos: default, appearance1/2/3, gear0/19/27/31/33, invisible+idle y
Action no0. Las longitudes son366,402,418,628,757,632,757,757,757,628,644B.
Cuatro pruebas Go focalizadas pasan sin SKIP al montar el corpus: valores
esperados, EOF de todos los prefijos, masks/tags/UTF8/counts/trailer negativos,
branches opcionales/postura/attach/SkillCaster y ownership/concurrencia.
`go vet ./internal/wire` pasa. `FuzzUnitStatePlayer` ejecutó192378 casos en
5.090s con producción idéntica; sólo se agregaron después tests de branches,
que se probaron sin repetir fuzz. No se mide0alloc: se copian los nombres.

El primer intento tenía una copia manual errónea del literal default en el
test (386B frente366B); el corpus11 C# ya pasaba. Se sustituyó directamente
desde el JSON fijado, sin cambiar producción; los logs y el test anterior
están en history. Tres intentos previos de inicialización del probe fallaron
por constructores opcionales/Skills/Appellations ausentes; se corrigió sólo
la preparación del Character sintético, sin tocar Game o World.

| Frente | Estado / próximo gate |
|---|---|
| Cuerpo Player actual | Codec completo del perfil acotado probado; bonding/items fuera0/1 siguen unsupported |
| Registry Player+Npc | Pendiente unir leases sin inventar births Player ni modificar el NPC pool por prefijo |
| Factores compactos | Getter100→factor1 probado; extensión/batch/frescura sólo propuestos |
| Aplicación numérica | Kernel escalar previo no es tabla; falta elegir y probar el perfil WorldComputedFactors |
| Target/report/remove | Consumers C# auditados; faltan emisiones e integración de tabla con mirror |
| F3/ZoneLoaded | No aceptados por esta unidad; no combate ni lifecycle activados |

Los casos de integración aún **propuestos, no ejecutados** son: BEGIN→WZ7
correcto; WZ7 sin BEGIN; tipo/ObjID/digest incorrectos; UPDATE con token viejo;
revisión repetida o decreciente; remove→ObjID reutilizado con snapshot idéntico;
reconexión/epoch nuevo; actualización de bonus90 y62; modificador dinámico entre
comandos; Copy con un actor de fila sin contexto fresco; factor no finito;
factor100 enviado erróneamente como delta; daño WZ30+WZ44 sin duplicación;
ZW34 sin doble crédito; retirada con target/fila/trabajo pendiente.

La siguiente unidad implementable es un registro de presencia y contexto
compacto con estados Pending/Live/Retired, separado de la tabla, después de
aprobar y producir el lote World anterior. Su aceptación exige una prueba
World→Go→reports sobre Player real y NPC real, con stats actualizados y retiro,
sin segundo daño. Registrar cuerpos en un journal no cumple ese resultado.

Evidencia privada: `artifacts/zonego/player-presence-stat-context/validation.json`,
probe/reproducción C#, source contexts y logs Linux Docker CPU2/RAM1GiB. No
hubo queries nativas, cambios C#/Registry/handlers, Git o runtime en esta unidad.

## Integración57: corpus obligatorio en el repositorio

El corpus sintético completo de20425B queda versionado en
`AAEmu.ZoneGo/internal/wire/testdata/player-fixtures.json`, sin cambiar su SHA
`806281d181a90312d779379ea471aacce124d0709894ad6b5876ab0353fba4f2`.
No contiene cuentas reales ni datos retail: son sentinels C# y sus referencias
de procedencia. El test usa ese archivo si no hay override de entorno y ya no
omite las once muestras por faltar un montaje opcional. La restricción del
hash permanece tanto para el archivo local como para un override explícito.

La integración completa usa HEAD56 más los overlays declarados del codec,
test, corpus y registro de fuzz. Esta mejora del harness no altera la
producción ni el fuzz de autor. Los fuentes/test/Doc previos y su manifest
de autor se conservan inmutables como evidencia histórica, separados del
test con corpus obligatorio y de su nueva revisión de integración.
