# Revisión independiente de AreaBlock y herramientas

Fecha: 2026-12-06. Target `rama_10`. Revisión de sólo lectura de fuentes y
resultados existentes, más fixtures diagnósticos pequeños en
`artifacts/zonego/native-navigation/area-block-review`. No se compiló ni se
repitió la suite: se reutilizó el inspector Linux de `area-proof/proof-latest.json`,
imagen `sha256:dc9fde850517da6d92a2b26fb4549a5f1eee5f13d35f90b49b63122ec5c74b66`.
Los hallazgos siguientes describen el snapshot anterior a las correcciones
del coordinador; sus líneas pueden desplazarse al aplicar esas correcciones.

**Estado final de revisión estática:** los cuatro hallazgos están resueltos en
las fuentes revisadas después del aviso del coordinador. La suite consolidada
se ejecuta por separado; esta revisión no anticipa su resultado ni la duplica.

## Hallazgos concretos

| Severidad | Fuente / línea inicial | Hallazgo y consecuencia |
| --- | --- | --- |
| P2 | `Scripts/VerifyAa10ZoneGoAreaBlock.py:97`, `Scripts/RunAa10ZoneGoAreaProof.py:83` | `json.loads` convierte el token JSON `-0` emitido por Go a entero 0, perdiendo el signo IEEE754. Un input válido conserva todos sus hashes y supera el inspector, pero el cotejo rechaza sus bounds/escalares como bits distintos. El roundtrip de RunAreaProof también puede perder ese signo antes de guardar el JSON. |
| P2 | `Scripts/VerifyAa10ZoneGoAreaBlock.py:33` | Se deduce el modo solicitado de `bytes_remaining`. `zoneareas --prefix` conserva explícitamente ese modo incluso si no queda sufijo (`cmd/zoneareas/main.go:58`); el verificador lo rechaza aunque el archivo y sus registros sean correctos. Debe permitirse prefix con resto cero, conservando el rechazo de strict con resto. |
| P2 | `Scripts/VerifyAa10ZoneGoAreaBlock.py:30` | Para donor con resto, se comparan los dos hashes de prefijo declarados por Go entre sí, sin referencia independiente del digest del prefijo. Cambiar ambos a 64 ceros sigue aceptándose. Las comprobaciones de registros y conteos continúan detectando cambios de datos: el hueco afecta a la afirmación específica del hash del prefijo. |
| P2 | `Scripts/InspectAa10ZoneGoAreaRecords.py:95`, `AAEmu.ZoneGo/internal/geometry/areasmission.go:279` | Existe una segunda divergencia de diagnóstico con ceros de signos opuestos: Python min/max conserva el primer valor empatado; min/max Go elige -0 para mínimo y +0 para máximo. Con puntos +0/-0, conservar el signo al decodificar JSON no basta para exigir igualdad bit a bit de bounds calculados. Hace falta una política explícita común para esos empates. No cambia los puntos ni sus hashes. |

Reproducciones guardadas: `prepare_cases.py`, `check_cases.py`, fixture
`signed-zero.bai` de 89 bytes, referencia Python, JSON Go y `findings.json`.
El input de cero negativo tiene SHA-256
`6c14801e0364c3d210d03c9ccbf5a355bebc0197f413f59f77ad169a0cce923c`;
inspector exit 0, hash de input y prefijo reconstruido coincidentes. El cotejo
original devolvió `Bounds bits differ`; Height observado por json.loads fue 0
frente al -0.0 independiente. La reproducción del modo prefix usa los registros
retail existentes y cambia exclusivamente la etiqueta de modo a la que emite
la CLI para `--prefix`. El caso de dos hashes modificados usa donor406.

Los tres primeros hallazgos se reprodujeron mediante ejecución Linux de las
herramientas existentes; el empate de min/max se identifica por las operaciones
de ambas fuentes. Se comunicaron al coordinador para reparación y regresiones.
No se editó ninguna fuente para resolverlos en este subtrabajo.

Cambios posteriores revisados estáticamente:

- `VerifyAa10ZoneGoAreaBlock.py:24` compara el SHA de prefijo con la referencia
  Python independiente; el inspector lo captura antes de leer el sufijo.
- Sus líneas 33–34 admiten ambos modos con resto vacío y exigen prefix con resto.
- Sus líneas 79–87 preservan `-0` al leer JSON; RunAreaProof usa esa misma
  decodificación y compara también el stdout crudo de las ejecuciones repetidas.
- Su línea 56 tolera únicamente la igualdad numérica de ceros en bounds derivados;
  cabeceras, escalares, registros y puntos siguen cotejándose con bits/hashes.
- El test de proyección añade cuatro regresiones concretas para estos casos,
  totalizando ocho métodos. Su ejecución pertenece a la suite del coordinador.
- La comparación histórica del encabezado C# se renombró a `previous_*` y fija
  su baseline anterior por SHA; el hash del lector corregido se registra separado.
  Ya no se atribuye el layout antiguo a la implementación corregida actual.

## Integridad y propiedad comprobadas

No se encontró un bloqueo de integridad del decoder Go para los tres inputs
retail verificados. `asset.Read` reserva un buffer privado, comprueba tamaño,
extensión y SHA. `AreaBlock` no exporta slices ni un parser público que retenga
memoria mutable del llamador. Los puntos, bounds y modifiers salen por valor;
el nombre se copia a un string y preserva sus bytes. La API es sólo de lectura.

`scanAreaBlock` valida conteos y extensiones antes de reservar el índice exacto:
4.096 registros/sección, 8.192 totales, 10.000 puntos/registro, 200.000 totales,
1.023 bytes/nombre y 64 MiB de input incluido el resto. Los offsets uint32
caben en ese límite. Valida los floats antes de devolver un bloque y no crea
objetos por punto. La segunda pasada no expone una asignación influida por un
conteo todavía sin validar. `IndexBytes` declara correctamente que sólo mide
almacenamiento lógico del índice.

El inspector reconstruye todas las secciones desde accessors y compara ese
SHA con los bytes fuente del prefijo. Conserva ambos words de cada campo de
8 bytes, Altered crudo, Light, bits f32 y BuildingID archivado. El cotejo Python
incluye nombres, cabeceras, hashes de todos los registros/puntos, conteos y
escalares; no es un muestreo de unos pocos nodos.

Los resultados existentes cubren 349 registros, 9.404 puntos y 13 modifiers.
Las pruebas del agente autor registran tests/vet/build/fuzz exitosos, incluyendo
200.651 ejecuciones de fuzz en cinco segundos. Se consultó su manifest sin
duplicar esas compilaciones. Esos resultados no cubren los falsos rechazos
IEEE754 de las herramientas descritos arriba.

## Perfil y afirmaciones

El EOF estricto es una política explícita del perfil portable, separada del
lector nativo que termina tras cuatro secciones sin exigir EOF. El prefijo de
donor406 consume 20/40 bytes; los otros 20 permanecen UNKNOWN con hash.
`full_file_semantics_parsed`, `gameplay_ready` y `native_spatial_query_parity`
permanecen falsos. No se encontró una afirmación de paridad de consultas,
building IDs de runtime, colisión, NPC o Zone completa en estos informes.

El límite de 64 MiB del loader es un límite de archivo, no una promesa de que
la CLI que construye JSON quepa en un contenedor de 64 MiB para todo input
admisible. La ejecución de 64 MiB de RunAreaProof está acotada a sus tres
inputs pequeños fijados por SHA; no debe ampliarse a archivos máximos sin
revisar ese presupuesto.

## Alcance y sesgos de memoria

La medición C# retiene dos lectores con 13 modifiers y 9.404 puntos después de
GC; los arrays de los dos inputs ya estaban cargados antes del baseline. Sus
stubs excluyen el coste real de NLog/arranque de servidor y el filtrado de
duplicados está deshabilitado para comparar registros. `managed_delta_bytes`
es delta del heap administrado vivo observado; `allocated_bytes` es asignación
administrada durante esas dos lecturas. No incluyen memoria nativa/RSS.

El benchmark Go B/op incluye apertura y lectura de archivo, buffer privado,
validación, hashes e índice durante una carga. Sus 100 iteraciones repetidas
pueden usar caché de archivos del host; la tasa MB/s no es ancho de banda de
disco frío. El sink conserva el último bloque y B/op no mide un conjunto de
bloques retenidos equivalente al C#. Point/Record se miden sobre un fixture
sintético y `Record` incluye una copia del nombre de ocho bytes.

Por tanto, 222.712 bytes de delta C# y 77.464/60.696 B/op Go no forman un A/B
de memoria retenida, ni permiten un porcentaje de ahorro. Las etiquetas y el
documento portable reconocen esas diferencias. Ninguna cifra es RAM de una
Zone nativa o Go funcional con capacidades equivalentes.

No queda un bloqueo identificado en la revisión estática para el perfil de datos
declarado. Los hallazgos de herramientas fueron corregidos con regresiones;
la aceptación dinámica final depende del resultado de la suite consolidada del
coordinador. Esto no amplía la cobertura a consultas espaciales o una Zone completa.
