# Productor periódico World — prueba conectada68

Base HEAD67 `bbcca4ab119443f2e0f71bdac72376a694a750b0`. La herramienta nueva
`Tools/AA10GoWorldCaptureScheduleProbe` prueba CaptureSchedule, PumpWorld y
lifecycle contra Commons/TCP y el CLI Go reales. Es DATA sintético129 con dos
WorldInstance reales7/8 y claves normal7/runtime7 y8/8; no usa el alias0→7.
No ejecuta la navegación179 ni habilita Program, login, servicios o ZoneLoaded.

## Pase del productor

`world-capture-schedule-probe/run-20261207T190351040728Z` terminó exit0 en109.62s,
un build FullWorld Linux con cinco overlays de producción C# y seis archivos
del Tool. Pasaron158 comprobaciones: healthy64, clock-phase28, slow-dispatch22,
timeout22 y peer-loss22. El caso healthy incluye un segundo worker con ticket y
epoch nuevos: seis procesos Go en total,23 nacimientos,451frames y280eventos
JSONL observados. Los conteos de heartbeats/frames describen este pase, no una
frecuencia ni un contrato fijo.

El CLI se reutilizó sin rebuild: SHA
`fa7277ca423ef16e838a77ae5c6073b51a4073d0856e3703143cbfebb5168096`,
proof Go207/84 registrados de Root. Ese207 no se suma a158 como pruebas nuevas
del SDK. No se repiten los316 checks H5 anteriores ni las campañas de fuzz.
Las fuentes Tool/C#/Go y los58 archivos ajenos permanecieron iguales antes y
después. El contenedor usa SDK fijado, CPU2/RAM3GiB, rednone, capdropALL,
fuentes/assemblies temporales enRAM y sólo logs/hashes/JSON persistentes.

Compilación:0errores/154warnings, ninguno del Tool. Son153 compartidos previos
y CS8602 nuevo en GameNpcMovementEligibilityLab.cs58 (nullable model/stance).
Ese helper se compiló, pero su política de elegibilidad NO se ejercitó en este
pase. No se silencia el warning ni se le atribuye una aceptación funcional.

El log de runtime contiene cinco líneas ERROR de ZoneGameDataRootResolver:
una por proceso C# de escenario, por no configurar el catálogo de spawners
externo de DATA129. El bootstrap emite SpawnerList vacío; los nacimientos de
este fixture vienen de los descriptores explícitos del controlador. No se
afirma runtime ERROR0 ni restauración real del catálogo de población. Es un
baseline conocido del entorno de prueba, distinto de los cero errores del compilador.

## Qué se observó

- Fábrica original, Join/Hello y matching normal/H5 crean dos NPC por owner.
  Un owner7 con receipt retenido no impide los pumps/ACK de owner8.
- Pump manual concurrente retorna el mismo Task; un registro de techo1 rechaza
  un pump2 antes de coalescer. También rechaza inscribir techo1 sobre un pump2
  ya admitido. Límites de opciones, ticket obsoleto y doble registro se comprueban
  sin crear otro productor.
- El receipt H4 real retenido mantiene un solo pump. Se modifica HP/pose del NPC
  mediante el dispatcher de fixture mientras el await de red está fuera de él;
  una captura posterior replica esos valores al store real Go.
- Stop y Dispose durante el receipt retenido no abandonan el trabajo. Después
  de completarlo, el registro puede reemplazarse; Dispose del registro viejo no
  borra el nuevo. Stop/Dispose no retiran NPC ni devuelven autoridad a legacy.
- TimeProvider controlado, con PeriodicTimer/World/TCP reales, contrasta fase
  rápida y lenta: ticks80/160ms, retención hasta360ms, una expiración coalescida,
  captura siguiente400ms y otro tick sano480ms. Se deja asentar la continuación
  real antes de avanzar el reloj: tiempo virtual pasado no significa que el
  otro hilo ya lo observó. No es una cadencia nativa ni productiva demostrada.
- Un dispatcher provisionado lento deja Drain pendiente hasta liberar su tarea
  real. Timeout del pump y pérdida real del peer revocan/limpian ambos owners;
  las tareas/fallos de los productores se reúnen y observan.
- Retiro exacto, nueva Unit/token con mismoID y callbacks Stop/Dispose viejos
  preservan la vida nueva. Se retiene un Task de retiro terminado y se comprueba
  la recolección de una pareja WeakReference Unit/Source con supervivientes vivos;
  es un gate acotado del fixture, no prueba de todo el heap World.
- Rejoin real sobre los mismos endpoints crea nuevo ticket/generación/epoch;
  el productor del owner anterior no puede inscribirse en la asignación nueva.

Los controles sólo activan owners y solicitan nacimientos. Hay cero requests
H5 de acción en los frames. Los cambios de pose/HP mencionados son DATA de
prueba directos, no DamageEffect, movimiento autónomo ni navegación admitida.
El dispatcher serial es explícitamente provisionado: no se afirma que excluya
por sí solo todos los escritores del World productivo.

## Procedencia y fallos conservados

Se enlazan cinco helpers existentes por CompileLink. Se compila el blob HEAD67
inmutable. ActionsTcpProxy.cs está enLF en Git (SHA67da13…) yCRLF en la copia de
trabajo (SHAbd7cd1…): el manifest registra ambas identidades, verifica que sólo
difieren en EOL y comprueba los bytes compilados del TAR. No se modifica el helper
histórico. Los otros cuatro enlaces son byteexact también en la copia de trabajo.

El preflight inicial se detuvo por ese EOL antes de arrancar SDK; su diagnóstico
es `preflight-link-eol-failure.json`. El SDK de `run-20261207T190158448985Z`
falló sólo al compilar el Tool por un using de Server omitido: ningún caso de
runtime se ejecutó. Ambos fallos quedan separados del pase158 actual.

`AAEMU_ZONE_OBJID_HOLD_MS=0` se fija sólo en el contenedor antes de usar el tipo;
no se acepta el hold predeterminado de60000ms. Nada de este pase cierra loot,
combate, AI/target, geometría, rendimiento con población equivalente o ahorro
funcional de RAM de una Zone.

## Siguiente frontera

El inventario privado `npc-autonomous-probe-frontier` conserva los dos placements,
rutas, terrain y modelos originales179 y su mapping propuesto7/8. Su positivo
permanece **BlockedGeometry**: no se sustituye por una recta, Zconstante, nav2D
sin colisión ni un miss sobre cobertura parcial.

En el pase158 la política EnableAutonomousMovementPolicy y el helper Game de
CC/modelo/stance/MoveSpeedMul sólo se compilaron; no se ejecutaron sus gates.
Los suplementos25/87 descritos abajo prueban por separado Stop+Drain sin
Dispose y ocho acciones de elegibilidad World. No aceptan navegación ni se
reetiquetan como ejecuciones adicionales del pase158.


## Suplementos separados: registro y gates World

El build de `run-20261207T191748622036Z` compiló sin errores y ejecutó primero
Stop/Drain:25 comprobaciones pasaron. Tras Stop+Drain, SIN Dispose, Start y un
Pump superior al techo siguen rechazados; Pump1 es válido y el otro owner
progresa. Dispose libera el registro y un Dispose viejo no borra el nuevo.
Este resultado queda ligado a sus siete fuentes Tool y método exactos. El
mismo proceso de orquestación falló después en Eligibility: la fixture no había
inicializado BuffGameData y su cleanup RemoveEffect ocultó la excepción previa.
No se presenta ese SDK completo como PASS ni se aceptan casos Eligibility de él.
El cuerpo StopDrain se conserva en la fuente actual; no se volvió a ejecutarlo.

Se corrigió sólo DATA del helper de prueba: tres tablas SQLite en memoria
vacías alimentan BuffGameData.Load/PostLoad originales, antes de AddBuff.
Se restauran los cinco campos DATA previos; no se sustituyen getters. El helper
captura la excepción primaria y cualquier error de cleanup por separado.
`Eligibility.cs` está ahora versionado en el Tool y compila normalmente: no
requiere una variante de build ni código privado. Sólo el slice original de
modelos/stances permanece externo, fijado por SHA y montado en lectura sola.
El comentario inicial de procedencia del helper conserva su etapa privada;
la inclusión efectiva actual es la normal del proyecto SDK.

`run-20261207T192317357026Z` ejecutó únicamente Eligibility y terminó exit0 en
71.86s:87 comprobaciones totales, de las que70 pertenecen al helper y17 a
preparación/cierre del escenario. No son87+70. Se invocó ocho veces la API World
Owner.ApplyActionAsync directamente: dos positivos con modelo/stance conocidos
y exactamente cero desplazamiento/rotación; seis rechazos por stance ausente,
Root Move/Stop, MoveSpeedMul1.25 y controller Running Move/Stop. Los rechazos
preservaron bits de pose y memo idle. No son solicitudes H5 TCP ni decisiones Go.

Se usó la misma Unit de la fábrica original y su vida real. Los dos ActorModel
y18 game_stances provienen del slice original fijado; la plantilla sintética del escenario129
sigue siendo sintético. Root entra por Buff constructor/AddBuff y sale por
RemoveEffect; el bonus entra/sale por AddBonus/RemoveBonus. El controller Leap
real usa factory/Execute/End: no se inicia TickThread ni se ejecuta Tick mientras
está activo. Se toma CurrentGameStance por su setter original y se prepara una
orientación DATA canónica mediante la conversión original antes del baseline.
No se acredita fanout SC, desplazamiento ni clearance por esos positivos.

El pase87 conserva cuatro observaciones/ACK H4 reales (los otros tres NPC se
incluyen en el pump inicial),70frames y44eventos Go. Hay cero requests H5 y
primary_failure/cleanup_failure son null. Compiló0errores/154warnings, ninguno
del Tool. Su runtime contiene una línea ERROR del mismo resolver de DATA129 ya
descrito, no runtime ERROR0. El SDK anterior contiene dos de esas líneas por
sus dos modos, además de la excepción de fixture conservada. El producer158,
StopDrain25 y Eligibility87 son evidencias separadas: no se repiten las suites
Go ni los casos históricos para sumar aceptación. Todos usan el mismo ELF Go
fa727… y cinco fuentes de producción; los cambios posteriores sólo afectan el
Tool y su orquestación. Los manifests preservan fuentes compiladas y guardas.

Para reproducir el suplemento se usa
`Scripts/RunAa10ZoneGoWorldCaptureProof.py --supplement --mode eligibility`
con el proof Go, freeze C# y slice DATA fijados. `--mode stop-drain` permite
seleccionar ese caso por separado; no se volvió a correr aquí. Los positivos
sin geometría siguen sin aceptar navegación autónoma179, AI, combate, un
scheduler World productivo ni ahorro funcional de RAM.
