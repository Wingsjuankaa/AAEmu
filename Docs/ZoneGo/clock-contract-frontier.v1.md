# Frontera del reloj World/Zone r575

Checkpoint del 6 de diciembre de 2026, cerrado antes de la pausa solicitada por
el usuario. Hay codec probado y evidencia nativa nueva. No se ha integrado
todavía un reloj que avance la simulación Go ni los ciclos de respawn.

## Contrato observado

`internal/gametime/codec.go` decodifica sin mutación los tres cuerpos WZ:

| Opcode | Cuerpo |
| --- | --- |
| `0x54` | Hora de juego, float32 |
| `0x55` | Hora, velocidad, inicio y fin, cuatro float32 |
| `0x85` | UTC de World en segundos del día, uint32 menor que 86.400 |

Se comprueba longitud exacta y finitud. El codec conserva valores float32; la
política de rangos corresponde al consumidor futuro. Puede construir los cuerpos
ZW `0x1D/0x1E` en el orden observado, pero ningún worker los emite todavía.
Los fixtures proceden de los tres productores C# de bootstrap existentes.
El módulo no está conectado a `worker.Run` ni anuncia una capacidad de juego.

Tests/vet de todo el módulo Go pasaron en Linux Docker. Se probaron truncados,
bytes sobrantes, opcodes desconocidos, NaN/Inf y UTC fuera de rango. El nuevo
fuzzer `FuzzClockDecode` hizo 189.815 casos sin fallo y se incorporó al runner
como duodécimo fuzzer. No se repitieron los ensayos de población: este codec aún
no tiene consumidor en runtime y no cambia sus perfiles.

## Cadena nativa x2game

Binario r575 x64 `x2game-dev_dedicate.dll`, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `0x39000000`. Exportaciones e instrucciones contrastadas contra el PE.

| RVA | Evidencia |
| --- | --- |
| `0x36F740` | Registro: callbacks `0x363BF0`, `0x363C10`, `0x3643E0` para los tres mensajes |
| `0x363BF0` → `0x332600` | Aplica hora simple con inicialización/corrección |
| `0x363C10` → `0x331DC0` | Aplica los tres parámetros avanzados y fuerza la hora |
| `0x3643E0` | Correlaciona UTC con el timer; no llama al setter de hora del motor 3D |
| `0x332130`, `0x3322F0`, `0x332400` | Reportes ZW detallado y periódico; condiciones de emisión pendientes de integración |
| `0x34A2D0` | Constructor del spawner: inicializa a cero la muestra de hora `+0x208` |

Los setters/getters del reloj 3D se invocan mediante la interfaz que devuelve
`I3DEngine` en slot `+0x898`: setter `+0x28`, getter `+0x30`, getter de información
avanzada `+0x58` y setter de esa información `+0x60`.

La hora simple no es siempre un reset directo: el primer mensaje fuerza el valor;
los siguientes corrigen el salto alrededor de medianoche con umbrales 2/22 h,
ignoran un pequeño retroceso inferior a 0,1 h y, para diferencias menores de una
hora, conservan un 5 % del valor anterior. El cuerpo detallado aplica los valores
avanzados y fuerza la hora, dejando marcada la inicialización. Por tanto, no
copiar un supuesto «set directo» para todos los mensajes.

Constantes verificadas en datos de sólo lectura: VA `0x39F8F014` = 2,
`0x39FA5C90` = 22, `0x39FA5C50` = 24, `0x39FB9D54` = float32(0,1),
`0x39F8B1E0` = 1 y `0x3A0180C8` = float32(0,05). La cadencia periódica usa
también la constante 2; esto no cierra por sí solo el gate de tipo/instancia.

## Motor 3D: separar autoridad y presentación

El módulo `cry3dengine_dedicate.dll` existente mide 3.164.672 bytes, SHA-256
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`,
base `0x30000000`. Se importó únicamente ese módulo en Linux Docker; no se
ejecutó la DLL ni se copiaron cliente/runtime completos. El primer análisis
fue descartable; la segunda importación creó un único índice propio de
49.857.619 bytes para evitar reimportaciones futuras. Las consultas posteriores
abren ese índice como vista de sólo lectura. Presupuesto: 256 MiB.

RTTI/PE localiza `CTimeOfDay` en vtable VA `0x30285188`, y
`TimeOfDayManager` en `0x30285228`. No son interfaces intercambiables: en la
primera, los parámetros avanzados están en slots `+0x38/+0x40`; los slots
`+0x58/+0x60` que consume x2game corresponden al manager. La primera exploración
de siete funciones de `CTimeOfDay` no cerraba ese contrato; se siguió hasta el
manager y se exportaron nueve funciones adicionales.

| RVA del motor | Función observada del manager |
| --- | --- |
| `0x0ADD60` | Guarda hora en `+0x3C`, la propaga a los perfiles y actualiza presentación |
| `0x0B73A0` | Devuelve la hora de `+0x3C` |
| `0x1358A0` | Devuelve dirección `this + 8` de los parámetros avanzados |
| `0x0ADCF0` | Copia inicio/fin/velocidad en `+8/+0xC/+0x10` y actualiza la variable de velocidad |
| `0x0AD570`, `0x0B73B0`, `0x0B73C0`, `0x0B73D0` | Exportadas; semánticas de los controles auxiliares pendientes |

Las nueve funciones suman 82 instrucciones / 306 bytes, más un rango de sólo
lectura de 16 bytes y dos referencias a strings completas de 40 bytes,
contrastados con el PE. La frontera previa de `CTimeOfDay` muestra además
serialización de variables/curvas de presentación (sol, cielo, colores). Eso
permite separar el reloj de gameplay de esa presentación en el diseño Go;
no demuestra que tales curvas expliquen el compromiso de 1,5 GB de una Zone.

## Reproducción y reanudación

```powershell
# Consulta del índice propio de un único módulo; siguiente uso de sólo lectura:
python -B Scripts/InspectAa10ZoneGoEngineClock.py
# Otras funciones explícitas del mismo motor:
python -B Scripts/InspectAa10ZoneGoEngineClock.py --addresses 300b1380
# Búsqueda acotada de símbolos/strings en el proyecto x2game original:
python -B Scripts/InspectAa10ZoneGoSpawnerNative.py --symbols-match TimeOfDay WorldGameTime
```

Salidas nuevas reemplazables en `artifacts/zonego/native-clock/exports`;
las primeras exploraciones permanecen en su carpeta padre. El montaje de salidas
es independiente del índice, para que la vista de sólo lectura no tenga un alias
escribible dentro de ese contenedor. Proyecto propio en
`engine-project/ZoneGoEngineClock`. El proyecto original `AA10ZoneServer` siempre
se abre como vista de sólo lectura y no se ha copiado. El exportador ahora incluye
referencias entrantes con su función de origen para seguir callbacks y constructores.

Al reanudar: cerrar avance/tick y controles del manager (su slot `+0x20` apunta a
`0x300B1380`), las condiciones de emisión ZW y los timers/colas. Después integrar
el reloj y ciclos con respuestas pendientes, rechazo, retirada y recuperación;
probarlos contra World privado con captura independiente antes de habilitarlos.
El cambio de arquitectura puede usar tiempo monotónico y datos compartidos,
con decisiones de comportamiento y aceptación explícitas. No confundir el
avance pendiente con el getter/setter ya reconstruido ni con el codec probado.
