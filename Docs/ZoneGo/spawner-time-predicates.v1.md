# Predicados temporales de spawners AA10

Estado: incremento experimental del 6 de diciembre de 2026. Se implementan
predicados puros, lectura por valor del catálogo y replay offline en Go/Linux.
No se conectan todavía a las colas, señales ni reloj del worker. Los perfiles
anteriores mantienen sus exclusiones de 16 placements temporales y uno inactivo.

## Autoridad y trazabilidad

Se analizó el `x2game-dev_dedicate.dll` r575 x64 existente, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `0x39000000`. Proyecto Ghidra original abierto como vista de sólo lectura
en Linux Docker, sin ejecutar la DLL ni copiar el proyecto.

| RVA | Consumidor | Alcance cerrado en este incremento |
| --- | --- | --- |
| `0x33C590` | `NpcSpawner::IsSpawningTime` | Comparaciones de franja float32 |
| `0x349F80` | `NpcSpawner::Update` | Predicado de cruce de destroyTime, orden y constantes |
| `0xAFEFF0` | Loader SQL `npc_spawners` | Join de columna a offset de descriptor |
| `0x349800` | `NpcSpawner::OnEvent` | Exportado; señales no implementadas |
| `0x3438D0`, `0x343990`, `0x343810` | Colas de spawn | Exportadas; colas y temporizadores no aceptados |
| `0x344CE0`, `0x340000`, `0x346050`, `0x342920` | Limpieza, retirada y auxiliares | Exportados; efectos completos pendientes |

El loader enlaza `destroyTime` con `+0x04`, `endTime` con `+0x08`,
`startTime` con `+0x2C`, `spawn_delay_max/min` con `+0x24/+0x28` y
`activation_state` con bit 0 de `+0x60`. No se intercambian mínimo/máximo ni
se infieren offsets del modelo C#. El getter virtual del reloj en `+0x30`
aún requiere cerrar su implementación y la relación con los mensajes WZ.

Las constantes de sólo lectura se contrastan con los bytes PE originales:

| VA | Float32 | Bytes iniciales |
| --- | --- | --- |
| `0x39FA5C50` | `24.0` | `0000c041` |
| `0x39FBC0B8` | `-0.10000000149011612` | `cdccccbd` |
| `0x39F9EDE0` | `0.0010000000474974513` | `6f12833a` |
| `0x39F8E6B0` | `1000.0` | `00007a44` |

Dos exportaciones independientes de las once funciones son idénticas:
212.805 bytes, SHA-256
`b64917e5a95b776730c01c4d13fc35a58c583dc73f2f24d883e8f4cd37aef962`.
Se verificaron 1.340 instrucciones / 5.391 bytes y 46 rangos de datos de sólo
lectura / 736 bytes, incluidas referencias a cabeceras PE. Una verificación
independiente adicional contrasta las 25 referencias a strings completas y sus
terminadores (1.594 bytes), incluida la consulta SQL y su orden de columnas.
No se aceptan rangos
sin respaldo en el archivo ni se normalizan patches/rebases. Los 16 bytes por
referencia pueden incluir padding u otros campos: no son todos constantes
consumidas por la función. Un fragmento de tabla de salto tampoco cierra la
semántica completa de los nueve eventos.

## Reglas conservadas

`SpawnerTime.Evaluate(previousHour, hour)` recibe horas explícitas. Valida el
dominio finito `[0,24]` de los cinco valores y rechaza sin decisión los inválidos.
El `24` literal se conserva; no se reduce automáticamente a cero.

Para aparición, si `end <= start`, el nativo suma 24 al fin. Si la hora actual
es menor que el inicio, suma 24 a esa hora. La franja está abierta cuando la
hora transformada es estrictamente menor que el fin transformado. El inicio
está incluido y el final excluido en las franjas ordinarias. Igualar inicio y
fin suele abarcar el día completo; los límites exactos se conservan mediante
aritmética float32, incluidos sus redondeos. Por ejemplo, `[0,0]` permite hora
0 y rechaza hora literal 24.

La retirada es otro predicado. `Update` resta 24 a la muestra anterior cuando
`current - previous < -0.1`, y comprueba el cruce `previous <= destroy < current`
o la variante desplazada 24 horas. Requiere además `destroy > 0.001`. El umbral
de retroceso no es media jornada. A la hora exacta de retirada aún no cruza;
cruza al avanzar desde esa hora. Se preserva incluso la clasificación nativa de
un pequeño retroceso mayor de 0,1 h. Decidir una política distinta de resincronización
corresponde al futuro contrato de reloj, con su aceptación explícita.

En el consumidor nativo sólo se evalúa ese bloque con el spawner activo. Para
retirar exige su contador de población no nulo; la rama de retirada retorna
antes de intentar otro nacimiento. El resultado Go **no ejecuta esos efectos**.
Cerrar la ventana de nacimiento no equivale a retirar; activación, cantidad,
colas, delays, calendarios World, grupos, colisión y propiedad de IDs siguen
siendo controles adicionales. `InitiallyActive` informa el valor de fuente,
no decide por sí mismo el resultado temporal.

El evaluador no asigna memoria por muestra en la prueba `AllocsPerRun`. Esto
describe sólo el predicado: no es una medición de RAM de Zone funcional.

## Verificación y reproducción

Se comprobaron las columnas/flags de los 22.982 spawners de SQLite contra su
vista Go en el catálogo compartido. Las 73 combinaciones distintas de horario
y activación produjeron 27.561 muestras: límites, float32 adyacentes, medianoche,
muestras repetidas y retrocesos. El verificador Python aplica las operaciones
IEEE754 de forma independiente; cada respuesta retiene los bits de los inputs
y los campos de fuente. Fuente y catálogo se validan por SHA, ambos de sólo lectura.

Los tests sintéticos comprueban inicio/fin, retirada separada, reloj estacionario,
hora 24, umbrales, valores inválidos, vista sin alias ni activación y entrada
diagnóstica truncada/desconocida/excesiva. El fuzz conserva una regresión de
cancelación float32 encontrada al usar inicialmente un oráculo de números reales:
el nativo puede redondear dos extremos distintos al mismo valor al sumar 24.
Se corrigió el oráculo, preservando la aritmética nativa y un fixture mínimo.

```powershell
# Replay sólo de predicados, ninguna conexión a World:
python -B Scripts/RunAa10ZoneGoTimeProof.py
# Suite de contenedores con esta validación retail opcional:
powershell.exe -NoProfile -ExecutionPolicy Bypass -File Scripts/Test-Aa10ZoneGo.ps1 -WithSpawnerTime
# Reexportación nativa acotada:
python -B Scripts/InspectAa10ZoneGoSpawnerNative.py --addresses 3933c590 39349f80 39349800 393438d0 39343990 39afeff0 39343810 39344ce0 39340000 39346050 39342920
```

Resultados reemplazables en `artifacts/zonego/time/time-proof-latest.json`;
reproducibilidad nativa en `native-population/time-reproducibility-proof.json`.
El compilador, replay, verificadores y tests se ejecutan en contenedores Linux.
El host orquesta, hace lecturas/verificaciones de bytes y gestiona Git. No hay copias completas
de SQLite, cliente o runtime ni nuevos servicios expuestos.

## Siguiente clausura

Identificar el reloj virtual nativo y sus handlers WZ; cerrar inicialización de
la muestra anterior, semántica/ticks del timer, orden de la cola y asignación
de eventos/contextos. Después, integrar ciclos con pending/rechazos/retirada,
incluidos grupos y reinicios, antes de aceptar activación temporal o respawn.
El reloj UTC `WZWorldGameTime` y la hora de juego no son intercambiables.
El prepaso `0x344CE0` de `Update` se invoca antes del gate activo: tampoco se
debe omitir al desactivar un spawner. No confundir la copia `0x34FAD0` con una
limpieza o semilla temporal; la etiqueta del dossier anterior fue rectificada.
