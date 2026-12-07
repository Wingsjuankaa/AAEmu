# Prueba conectada de lifecycle del bridge, laboratorio v1

La ejecución `run-20261207T153342237690Z`, sobre HEAD64
`8a093922f232486e74bbaffad4494bf2117b6779` y overlays explícitos, pasó con un
único build Commons/Game/World completo en RAM: 0 errores y 152 warnings.
Ejecutó 55 comprobaciones de autoridad adaptada, 14 de recuperación y 230 del
bloque lifecycle/fallos. Las 201 comprobaciones del informe saludable están
incluidas en esas 230; no se suman otra vez. No se reconstruyó Go ni se
repitieron sus campañas de tests, fuzz o benchmarks.

El Tool nuevo es `Tools/AA10GoActorLifecycleProbe`; su runner privado y todos
los resultados están en `artifacts/zonego/actor-bridge-lifecycle-probe`.
`proof-latest.json` apunta al run final y `validation-author.json` fija fuentes,
dependencias, método y artefactos. El CLI de producción usado tiene SHA-256
`9c3cf8c0997239d8140efdc1e8180cb006b301562054380b817f34b0201aa604`.

## Qué se ejecutó

Una sesión H4 mantuvo dos Player y dos NPC admitidos mediante writers C#
actuales. La opción privada `reuse_npc_slots:true` se fijó dentro del assignment
`zones[]`; no se inyectó pending en Registry ni se enviaron spawns/removals
legacy. Ocho ciclos retiraron y admitieron NPC originales nuevos con ObjID
repetido o distinto, conservando las demás vidas y sus componentes.

El primer NPC también atravesó ReplicaOnly y readmisión de la misma Unit viva
con stream y token nuevos. Los leases antiguos no pudieron consumir, parar,
desincronizar, rebasar ni desprender la nueva Source. ReplicaOnly con una fila
canónica entrante rechazó antes de mutar. Las llamadas de RegisterActor y
RegisterSource durante un ACK pendiente rechazaron con capacidad libre y vida
válida, sin consumir el baseline de la Source; después del drain ambas pudieron
registrarse.

En ciclos distintos se retuvieron ACK reales de facts y observación. El fence,
la limpieza canónica y la liberación de la reserva exacta ocurrieron antes de
esperar RETIRE. El bridge drenó el ACK anterior y conservó la conexión sana.
Los NPC se registraron mediante World.AddObject y se retiraron mediante
Npc.Delete original antes de esperar el ACK: GetUnit confirmó su salida de los
mapas World y la permanencia del superviviente.

Se retuvieron 17 Tasks terminales mientras el bridge, las dos Units Player y el
NPC superviviente seguían vivos. Las weakrefs de las 16 Units NPC antiguas y sus
16 Sources quedaron vacías después de la limpieza y GC acotado. Esto verifica
raíces concretas del fixture; no mide ahorro de una Zone funcional.

Un NPC adicional fuera de la cohorte del bridge conservó su relación antigua
hasta una llamada explícita ClearAggroOfUnit. Esa API pudo limpiar una Source
ya finalizada y una llamada con la referencia antigua no borró la fila de una
Unit nueva con el mismo ObjID, incluso en un owner legacy sin Source. No se
atribuyó al bridge una limpieza global del World.

## Fallos y reparación

Una conexión aislada ejecutó el callback original de combat-cleared durante
ClearAllAggro. El callback observó ENDING, intentó Add, Copy, Reset, AggroEffect
y Attach y lanzó deliberadamente. No se recrearon filas. El cleanup finalizó
la Source exacta y liberó sólo su reserva; el Task falló y la réplica cerró. La
reserva de la Source superviviente permaneció hasta su limpieza explícita.

Otra conexión recibió primero un baseline válido. Después el Tool inyectó una
entry malformada `Aggro(null!)` por la tabla pública, sin modificar mapas
privados del bridge ni sustituir métodos Game. WorldLifeEnded quedó en
ENDING/cuarentena, con reserva y Source retenidas, Task fallido y réplica
cerrada. No hubo RETIRE aceptado. ResyncBaseline rechazó y RequestCurrentSnapshot
devolvió false sin cambiar el lease. Tras quitar únicamente la entry malformada
en quiescencia, RepairWorldLifeEnd con referencia y vida exactas finalizó y
liberó una reserva, sin reabrir la réplica ni cambiar el resultado fallido. La
Source superviviente conservó su fila Player de Direct=11. Referencia, vida y
reparación duplicada incorrectas rechazaron; la limpieza final devolvió el
contador de autoridades a cero.

## Autoridad y recuperación actuales

Los helpers OriginalGameFixtures, MirrorRecovery y MirrorTcpProxy de Tool62 se
incluyen por CompileLink sin cambiar bytes. CurrentAuthorityRegression deriva
de MirrorOriginal con sólo dos cambios: nombre de clase y retiro Player por
bridge.RetireActorAsync(..., ReplicaOnly), que libera el binding antes del
reemplazo. El diff y los hashes están guardados. El primer intento compiló
correctamente y falló al ejecutar el helper histórico sin adaptar precisamente
porque su retiro directo en Directory dejaba el binding antiguo; ese intento
y sus cuatro fuentes Tool exactas se preservan, separadamente del pase final.

Las 55 y 14 comprobaciones se ejecutaron de nuevo sobre Game y bridge actuales
porque cambiaron Unit, AggroEffect y Source. Incluyen métodos originales de
Damage/Heal/Direct, ReduceCurrentHp, DoDie, crédito observado, muerte antes del
ACK retenido, fallo de conexión y baseline de stream/epoch nuevo sin repetir
efectos World. No constituyen ejecución completa de DamageEffect.Apply, loot,
XP ni aceptación global del combate.

## Evidencia y límites

La sesión dinámica produjo 356 frames registrados (188 World→Go y 168 Go→World),
con cuatro ACK retenidos. Sus 189 eventos Go contienen 40 contextos, 20
snapshots de admisión, 55 facts y 72 observaciones, además de ready y closed.
Son datos del CLI actual, con filas almacenadas en Go; no un journal sustituto.
Las seis conexiones Go de todos los escenarios conservan JSONL separado y
terminan con purga. Los procesos positivos usan su duración propia y exit0;
los escenarios de conexión fallida esperan exit1.

El contexto RAM fijó 4.339 fuentes y los overlays exactos. El manifiesto de Go
contiene 312 inputs: 302 de AAEmu.ZoneGo y 10 scripts; no son 312 archivos Go.
Fuentes C#, inputs Go y ELF permanecieron idénticos antes y después. Se
conservan hashes de DLL ejecutadas, MVID/CIL, frames íntegros, componentes y
vidas desprendidos; no DLL, ELF ni grafos Unit serializados.

Las fórmulas/datos sintéticos y el transporte de paquetes cliente son seams
explícitos. Region null limita la prueba de Delete a membership/despawn; no
acepta visibilidad, regiones o un spawner completo. No se inició Program, DB,
login ni servicios existentes. No se habilitaron Native AI, ZoneLoaded ni
readiness, y no se midieron productividad de agentes ni ahorro funcional RAM.
