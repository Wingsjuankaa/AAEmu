# Movilidad, target y Basic2 World del perfil privado SceneV6

H6 utiliza el mismo backend ticket, Directory, actor bridge, FIFO y sockets
normal/H4 del owner. `GoActorProfile.SceneV6` tiene valor5 y negocia exactamente
`AA10GOH6`/versión6/features0x1ef. H1–H5 conservan sus envelopes y dominios;
la política autónoma H5 de Mul1/no-battle permanece separada e inalterada.

En el freeze1 histórico, `GoSceneActionProtocolWire` admitía únicamente
Move1/Remove2 en request216 `AA10ZSR1` y ACK224 `AA10ZSA1`. Move conserva su raw40
y permite flags2/4/10/12;
sólo ese brazo puede normalizar internamente el bit8 para reutilizar el codec
H5. Remove conserva todos sus ceros reservados. El SHA de correlación cubre
los216 bytes originales, no una reconstrucción de floats. Target/skill aún no
estaban implementados en ese freeze1; la versión vigente incorpora Set3/Clear4
y Basic5, descritos abajo. Remove continúa esperando el RETIRE original desde
el worker de acciones, mientras Receive sigue disponible para procesar su ACK.

`GoNpcMobilityProtocolWire` codifica144 bytes `AA10ZMF1`, opcode0x7f0b, con el
layout del contrato autónomo: epoch, Life48, revisión H4, digest baseline H5,
modelo/stance/alertness/flags y bits de velocidad. El getter61 ocupa132 como
proyección float32 y136 como signed32;140..143 son cero. El productor exige
double original finito/integral/en rango y roundtrip double→float→double exacto
antes del cast. Esto califica una entrada del perfil; no demuestra equivalencia
general de composición de bonuses con Zone nativo. No existe un ACK adicional.

`PumpWorldAsync` conserva el batch acotado seleccionado por el bridge. Sólo
después del ACK H4, un callback interno vuelve al dispatcher World inyectado,
valida la misma vida y recaptura estado original. Emite movilidad sólo si la
revisión continúa Confirmed y el digest State48 ACTUAL coincide con la captura
confirmada. Getter/modelo/stance no soportados omiten el fact; no se sustituyen
por velocidad1. El envío ocurre después de salir del dispatcher. El holder
temporal de NPC se limpia antes de esperar transporte y en finally; los arrays
del batch también se limpian al terminar. No hay otro diccionario de actores ni
una copia persistente de State48/mobility en World.

Antes del commit de Move, World recaptura `GameNpcMovementEligibilityLab` y
CalculateWithBonuses original: modelo/stance conocidos, ground admitido, vida
no finalizada, vivo y sin Stun/Sleep/Root/Knockdown/Fastened/Shackle/Snare ni
controller Running. Stance, alertness y bit InBattle deben concordar con los
valores ACTUALES; combate no se oculta para pasar el gate. Base y multiplicador
finitos, multiplicador positivo y producto efectivo positivo; Mul1.3 no se
normaliza a1. La captura no concede ataque ni navegación.

La política Scene limita cada traslación XYZ a EffectiveSpeed ACTUAL×50ms,
comparando distancias cuadradas en float64 sobre operandos float32. Dos
traslaciones aplicadas requieren al menos50ms monotónicos; el tiempo ocioso no
acumula presupuesto. Un cambio de velocidad que todavía permite la propuesta
es válido; se rechaza si excede el cap actual. Sólo se retiene un timestamp y un
bool por Birth; no se añade un hash32 por actor ni timer por NPC. El padding y
coste de heap no se han medido y no se afirma ahorro de RAM del runtime.

Stop exige velocidad/delta cero y posición igual por bits a la cuantización del
pose World ACTUAL mediante el writer/reader original; una posición actual no
representable se rechaza. También recaptura CC/controller y no roba su movimiento.
El commit utiliza el mismo ApplyExactWorldUnitMove/Finalize/idle memo/fanout AOI
exactUnit de H5. Rechazos conservan pose/HP/vida; replay no repite la mecánica.
El ACK refleja el resultado y no actualiza H4 ni demuestra daño.

El freeze1 histórico se preparó para validación conjunta Linux FullWorld con
el Tool existente y todavía no tenía ejecución SDK H6. El SDK previo del
guardia sólo acreditaba provisioning y observación; el estado vigente del
recorrido H6 es el SDK3 PASS392 detallado al final. Ninguno acredita AI
productiva, ZoneLoaded ni instalación en Program.
El dispatcher sigue siendo una dependencia explícita del caller; la fixture
no demuestra un scheduler World productivo ni despeje de geometría dinámica.

## Target y aplicación Basic2 por la misma vida

El payload Target40 conserva token/ObjId/kind Player0/revisión/skill con todos
los reservados del contrato. Cada baseline128 usa AA10ZAB1; sólo
`GoSceneActionProtocolWire.ActorBaselineDigest` permite Player0. El H5 público
sigue siendo NPC-only y rechaza Target no default, incluso en Move/Remove.
Set/Basic exigen ambas revisiones Confirmed y el digest AA10ZSB1 de los dos
baselines ACTUALES. Clear usa baselineNPC y la clave anterior exacta.

World resuelve la referencia desde el mismo almacén de bindings del bridge,
acotado por cohorte, y comprueba Directory fullLife/SHA, referencia registrada
en el World exacto, scope, vida, facciones no nulas, CanAttack y CanSeeTarget
originales. No se introducen aliases globales de actores ni otro diccionario.
CanSeeTarget World sólo acredita visible/no-Stealth; no prueba percepción,
cono, LOS ni equivalencia de flags nativos.

Para el primer cohorte, AddUnitAggro(Etc,target,1) original se ejecuta una vez
sólo con Source.AggroMul y NPC.IncomingAggroMul frescos exactamente100f.
Así añade raw Direct+1, preservando Damage/Heal; no calcula maxTotal ni crea una
fila de aggro0. Otros factores se rechazan sin normalizarlos. Las suscripciones,
reverse index, quests y paquetes son los de esa operación Game. Después se
publican CurrentAggroTarget, SetTarget y IsInBattle originales. NoChange no
repite Add. Se controla un target a la vez; otro target activo exige Clear
previo y no se borra crédito ajeno para aceptar la selección.

Cada Birth conserva una identidad Target48 y un bool Active. Clear elimina
sólo la relación de la referencia exacta y ambos refs que la nombran; battle
se limpia al quedar la tabla vacía. La captura H3 sigue viniendo del outbox
Game original, incluida la última fila eliminada. RetirePlayer preflight
rechaza dependencias canónicas no controladas antes de cancelar/mutar; después
cancela y drena la lease, limpia las relaciones Scene y usa ReplicaOnly. El
Character permanece canónico. La clave escalar inactiva permite que Clear
posterior al RETIRE responda NoChange sin resolver un ObjID reusado. Una clave
antigua nunca borra una selección nueva. El fin de vida NPC limpia sus refs
sólo después del ending/finalize Game original; un fallo conserva cuarentena.

Basic sólo admite el BaseSkill2 original de la plantilla y su perfil sin plot,
canal ni cast-time, con UseAnimTime. Se usa new Skill(template) original,
SuppressZoneSkillRelay=true y una sola llamada a Use con GCD normal; no se
invoca DamageEffect desde World ni desde un receipt. El gate de rango usa la
rama de holdable real y GetDistanceTo(includeZ=true)/SkillRangeRules originales,
sin heredar el bypass ZoneAuthority ni fabricar el fallback fist. FrontOnly
se comprueba en el orden original MathUtil.IsFront(caster,target). No se usa
MovementAllowed como permiso de ataque.

`GoSceneBasicSkillLease` (fuente Native separada) posee las refs durante Use,
scheduling y aplicación, despacha directamente al mismo World y se drena
antes de Clear/Retire/teardown. Su callback comprueba ambas vidas/refs/scope,
target actual, vivos, facciones/visibilidad/rango frescos; no exige la revisión
H4 antigua durante la animación. No se cambia RNG, animación ni efectos Game.
La FIFO termina tras Use; capture y retiro continúan mientras Completion está
pendiente. El ACK Basic se emite DESPUÉS de Completion, con aplicación/End,
Stop y referencias de lease ya cerrados. Success da SkillAccepted; no-Use da
RejectedBeforeCommit. CooldownTime sin Body/Error es NoChange por los retornos
pre-Cast originales Skill.Use494..557. Otros fallos tras invocar Use o Error
no vacío fallan cerrado/cuarentena; no se inventa un rechazo previo.

`LastSceneSkill` es un único reporte por valor por owner con UseResult,
BodyEntered, Cancelled y Error para el probe. BodyEntered/SkillAccepted no
acreditan daño: sólo HP Game/H4 y paquetes originales pueden observarlo.
Un H4 recibido después del ACK aún puede haberse capturado antes del impacto;
la espera del controlador debe conservar el HP inicial y un timeout explícito.
Drain espera la acción terminal y la cola ACTUAL de cleanup reservada antes de
publicar un fallo; no oculta errores de cleanup por una cancelación de ACK.

La fixture conjunta inicia TaskManager/TickManager originales sólo en su modo
Scene y los para después de drenar owners/leases. No ejecuta ticks de skills
manualmente. Program y delegates legacy de UnitDamaged/Points/CastingStopped
permanecen UNSET: SuppressZoneSkillRelay no elimina todos esos caminos del
Game original. Es un límite de producción pendiente, no una aceptación de
deploy, autoridad productiva, economía, login ni compatibilidad completa de AI.

## Estado vigente: SDK3 del recorrido integrado

El run `world-capture-schedule-probe/run-20261207T221535834018Z` terminó
PASS392, salida0, con compilación FullWorld sin errores y154 warnings. Usó el
freeze3 C# y sus dependencias explícitas, sin cambios ejecutables durante el
pase. Los dos intentos anteriores quedan preservados: primero faltaba un
overlay declarado de BridgeMain; después el proxy de observación sólo admitía
Hello H5. El reintento corrigió el mapa y los helpers Tool, respectivamente.

En el mismo owner, el NPC8172 original y el Character visible de World179/copy7
completaron detección, persecución por la fuente estática configurada, target,
Basic2 original y observación de HP1000→0. Se registraron once fases y355
muestras World. El Tool no envió movimiento ni ejecutó Skill.Use o DamageEffect:
tras `damage_observed`, su único estímulo fue retirar la réplica Player por
ReplicaOnly. El NPC retornó a menos de2m del home observado después del ajuste
original de altura, con ambos targets nulos, battlefalse, aggro vacío y fuente
sincronizada. El Character canónico se conservó hasta la limpieza explícita de
la fixture. Las aserciones ejecutadas tras drenar ambos owners y retirar esa
fixture comprobaron los Worlds vacíos; no se presenta un DTO post-close como
evidencia adicional. Owners/leases se drenaron antes de parar TaskManager/Tick
y el proceso terminó con salida0.

El log conserva4 ERROR y34 WARN. Temper/Lunagem incompletos y unit_reqs0 limitan
las reglas ajenas a esta escena, incluidos los gates quest/sphere. La muerte
original intentó el backpack death-drop y capturó la ausencia de DoodadManager
en DI; también quedó UnsupportedLootOwner None. Por tanto HP0 no acredita un
ciclo completo de death-drop, loot, crédito ni economía. Los relays productivos
legacy siguen pendientes: esta prueba exige los delegates indicados arriba
sin instalar. La geometría se limita a la fuente estática configurada, sin
paridad de física global/dinámica, FOV/LOS nativo ni aceptación de otros modelos
o skills. No se afirma despliegue, readiness de cliente ni ahorro funcional
de RAM. El disclaimer constante `movement_or_attack_executed=false` del helper
histórico Describe pertenece al setup; no sustituye los resultados, frames,
HP/H4 y outcomes Skill observados en este recorrido.
