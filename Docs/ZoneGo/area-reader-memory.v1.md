# Heap retenido de los lectores de áreas sobre dos paths

Fecha: 2026-12-06. Target `rama_10`, HEAD
`ee8faaf49233832d71a951f06cfc997128d984ee`.

Se midieron dos lectores correctos sobre los mismos archivos: 124.215 bytes,
349 registros, 9.404 puntos y 13 NavigationModifiers. En tres procesos nuevos
por lenguaje, el incremento de heap retenido después de GC fue **344.624 bytes
en C#** y **137.248–142.568 bytes en Go** (mediana137.264). Son mediciones de estos lectores y
este dataset; no son memoria de una Zone nativa ni RSS. No se calculó porcentaje.

## Inputs y decodificadores

| Path | Bytes | SHA-256 |
| --- | ---: | --- |
| `main_world/paths/061_060/areasmission0.bai` | 68.451 | `d06b26caa8824c433d4c5beaaec99c95a22d43c87b1f7a2cc243f8e8e4fc7961` |
| `main_world/paths/061_058/areasmission0.bai` | 55.764 | `822eb4e5daa16a277acfd1d031588a9c2d1420858f931a1bf3faf4ddcd64b8d5` |

No se incluye donor406 ni su resto UNKNOWN. Ambos paths terminan tras las
cuatro secciones. Cada proceso comprueba ambos SHA de entrada y exige los
349 registros, 9.404 puntos y 13 modifiers antes de aceptar su medición.

C# referencia directamente la assembly ya compilada
`area-proof/build/bin/AA10ZoneGoAreaProbe/release/AA10ZoneGoAreaProbe.dll`,
SHA `d5f7b1ae905b0965415924e551a52f4b040729036cb6a2d821e1c681cb7d1f45`.
Es la misma assembly del cotejo real de `area-proof/csharp-areas.json`, con
los lectores y tipos reales de producción enlazados. Sus únicos stubs son
NLog para logging y GameException para el wrapper de mensaje. No se copiaron
ni modificaron lectores para este experimento.

Go usa un módulo separado bajo
`github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/areamemory`, con `replace` al módulo
real del checkout, e importa su `internal/geometry`. Invoca `LoadAreaBlock`
estricto, sin copiar las fuentes del loader. Conserva buffers e índices reales.
El índice lógico de ambos bloques suma 5.648 bytes, que no sustituye la medida
de heap completa.

## Método y propiedad

Fuentes nuevas aisladas en `Tools/AA10ZoneGoAreaMemoryProbe`; no se alteró
ninguna fuente Go/C# principal ni script/test bajo validación.

Cada proceso hace un warmup completo de ambos archivos en una función que
no se puede inlinear y retorna antes del baseline. Así sus lectores y arrays
temporales ya no quedan en el stack de la medida. Tras limpiar el estado
estático indicado abajo, se fuerza GC, se obtiene baseline y contador de bytes
asignados, se cargan ambos archivos **desde disco dentro de la función medida**,
se mantienen los lectores vivos, se obtiene el delta de asignaciones, se fuerza
GC y se lee heap retenido. `GC.KeepAlive` / `runtime.KeepAlive` se ejecuta después
de la lectura final. No hay arrays de payload precargados vivos en el baseline.

C# usa `GC.GetTotalMemory(false)` tras dos colecciones forzadas bloqueantes y
compactantes con espera de finalizadores; asignaciones por
`GC.GetTotalAllocatedBytes(precise:true)`. Go usa `runtime.MemStats.HeapAlloc`
tras dos `runtime.GC`; asignaciones por delta de `TotalAlloc`. Ambos contadores
describen sus respectivos heaps gestionados, no métricas de RSS equivalentes.

En C# se desactiva `IgnoreDuplicateAreaNames` para conservar todos los registros
archivados, incluidas secciones con nombres repetidos, como hace el lector Go.
La bolsa estática `UsedAreaNames` se reinicia durante la carga y se limpia antes
del baseline y antes del GC final. Se excluye su retención global, pero las
asignaciones transitorias durante carga sí cuentan. Este perfil de comparación
no representa el filtro por defecto del consumidor de juego.

C# retiene explícitamente cada `byte[]` original junto con su lector mediante
`Held[]` y dos objetos `Held`. No duplica los arrays que ya alcanza RawStream;
agrega raíces a los mismos arrays. Go conserva un array de dos punteros a los
AreaBlock. El pequeño overhead de esos wrappers C# frente al array Go queda
incluido, sin intentar corregirlo por una resta estimada. Además de los inputs,
los dos lenguajes conservan representaciones y objetos de lector diferentes;
el contraste es entre esas representaciones sobre este dataset.

## Resultados de tres procesos independientes

| Lenguaje / proceso | Baseline heap | Heap tras carga+GC | Delta retenido | Bytes asignados durante carga |
| --- | ---: | ---: | ---: | ---: |
| C# 1 | 50.960 | 395.584 | 344.624 | 536.336 |
| C# 2 | 50.960 | 395.584 | 344.624 | 536.336 |
| C# 3 | 50.960 | 395.584 | 344.624 | 536.336 |
| Go 1 | 65.056 | 202.320 | 137.264 | 138.432 |
| Go 2 | 64.896 | 207.464 | 142.568 | 143.736 |
| Go 3 | 64.736 | 201.984 | 137.248 | 138.416 |

El rango del delta Go es5.320 bytes entre procesos. Estos contadores observan
el heap global del proceso y no aíslan perfectamente las asignaciones del
loader frente a otra actividad del runtime. Se conserva la repetición con
delta mayor; no se seleccionaron sólo las muestras más bajas. La comparación
publica los valores y su dispersión, sin presentar una diferencia exacta
atribuible exclusivamente a la representación o un porcentaje de ahorro.

Los seis JSON crudos y `validation-latest.json` quedan en
`E:/AAEmu/rama_10/artifacts/zonego/native-navigation/area-memory`.
El manifest contiene valores finales, SHA de fuentes nuevas, binarios, assembly
de referencia e inputs. La compilación final Go se hizo después de gofmt y las
tres ejecuciones Go se repitieron sobre ese binario final.

## Entorno y reproducción

Compilación y ejecución sólo en Linux Docker, sin red ni puertos,
2CPU/512MiB por proceso; ejecución read-only y sin capabilities, inputs montados
read-only. C# .NET10.0.14, workstation GC y tiered compilation desactivada para
fijar el perfil del experimento; Go1.27.4, GOMAXPROCS=2. Se reutiliza el cache Go.

Imagen SDK .NET local:
`sha256:7dc8b4e3c693398da8c3a63b1258ada26a6b2dd0f8e388ebe3720ed719491458`.
Imagen Go:
`golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280`.

La build C# recibe `-p:ProbeAssembly=/reference/AA10ZoneGoAreaProbe.dll` y
referencia la assembly existente mediante un `Reference/HintPath`, sin enlazar
fuentes de lectores. La build Go usa el módulo nuevo y su replace relativo.
Los dos ejecutables reciben exactamente `path0 SHA0 path1 SHA1`; cada ejecución
de Docker inicia un proceso nuevo. Logs de build y JSON completos permiten
revisar el scope sin volver a medir toda la aplicación.

Se excluyen runtime nativo/JIT, stacks, memoria reservada libre, page cache,
RSS, catálogos, escenas, colisión, AI, NPCs, red y otros servicios. Las
asignaciones durante carga incluyen lectura y validación de hashes, no sólo
el parser. No se extrapola a instancias, al inventario mundial o a una Zone
con capacidades y población equivalentes.

Inicio: 23:04:05 UTC; fin y hashes finales en `validation-latest.json`.
