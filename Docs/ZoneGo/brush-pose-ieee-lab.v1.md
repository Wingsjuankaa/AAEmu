# Candidato numérico de pose brush IEEE, laboratorio v1

`ExtractBrushPoseIEEELab` recibe una `RawBrushMatrix34` por valor y retorna un
candidato de posición/quaternion XYZW, escala de fila0 y diagnósticos numéricos.
La matriz tiene doce f32 por filas y **ya incluye** la traslación de celda. El
helper copia los elementos3/7/11 bit a bit; no vuelve a sumar el offset de celda.
No carga una escena, resuelve modelos, crea partes o habilita un collider.

El contrato se apoya en
[native-brush-physical-transforms.v1.md](native-brush-physical-transforms.v1.md) y
[native-engine-matrix-pose-crt.v1.md](native-engine-matrix-pose-crt.v1.md).
Se porta un grafo de operaciones concreto, sin usar una descomposición afín
genérica, normalizar el quaternion final o elegir una diagonal con otro orden.

## API y separación de elegibilidad

`RawBrushMatrix34 [12]float32` contiene `m00,m01,m02,Tx`, después la fila1 y
la fila2. `BrushEntityPoseIEEE` contiene sólo posición y quaternion XYZW por
valor. Es un tipo de candidato distinto de la pose/frame físico: construir el
adaptador a otra API no constituye prueba de que un modelo se physicalice.

`BrushPoseIEEEResult` incluye:

| Campo | Significado |
|---|---|
| EntityPose | candidato numérico; posición fuente y quaternion sin normalización final |
| Scale | raíz de la suma de cuadrados de **fila0**, no columna0 |
| ColumnLengths | longitudes de las columnas realmente medidas |
| ColumnsComputed | 2 o 3; el elemento2 sólo está presente cuando vale3 |
| ColumnLengthsMatch | resultado del predicado de columnas y tolerancia nativa |
| ScaleAbove30 | diagnóstico de log nativo, no rechazo |
| QuaternionBranch | trace positivo, X, Y o Z según la rama numérica original |

Un `ColumnLengthsMatch=false` no produce un error numérico. Esta API calcula el
candidato mediante la receta separada incluso entonces. Es una elección
explícita de laboratorio: el camino compuesto original puede omitir ese gate,
y su elegibilidad de modelo/World no se decide aquí. Tampoco un predicado true
prueba ortogonalidad, determinante positivo, ausencia de shear, quaternion
unitario o geometría física presente.

El tercer elemento no medido se inicializa a cero sólo como almacenamiento;
`ColumnsComputed=2` indica su **ausencia**, no una medición de longitud cero.
No se rellena una observación nativa inexistente después del cortocircuito.

## Operaciones y orden preservados

Engine original SHA
`5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`,
base30000000. Physicalize30111970 usa campos de matriz en brush+70..9f.
La primera parte calcula cada longitud como raíz de cuadrados f32 separados:
primero fila1² + fila0² de esa columna, después fila2². Mide siempre columnas0 y1.

El predicado hace SUBSS entre sus longitudes, convierte ese f32 a f64, aplica la
máscara absoluta `7fffffffffffffff`, lo proyecta de nuevo a f32 y compara con
bits`3c23d70a` (`0.009999999776482582`). La igualdad pasa. Sólo si pasa la primera
comparación calcula columna2 y compara su diferencia con columna0. El port
conserva el cortocircuito y la presencia, no evalúa siempre las tres columnas.

La etapa posterior usa otra raíz: `Scale = sqrtf((m00² + m01²) + m02²)`.
Calcula el recíproco f32 `1/Scale` y multiplica los nueve elementos lineales por
ese mismo valor. No sustituye esta fila por una longitud de columna ni por una
media de tres escalas. No modifica la traslación.

`300237e0` procesa la matriz3×3 normalizada. Calcula trace con dos ADDSS separados;
trace>0 tiene prioridad. Si no, los empates favorecen X, después Y y después Z.
La rama Y conserva `((m11−m22)−m00)+1`, no intercambia las restas. Cada rama
calcula una raíz f32, `k=0.5/raíz` y la componente dominante `raíz*0.5`; las otras
sumas/restas/productos siguen el export original. No se renormaliza ni se impone
un signo/hemisferio final. Los inputs finitos y los gates de intermedios hacen
inalcanzable el bloque literal final de identidad del conversor; no se inventa
un fallback para errores de laboratorio.

`Scale>30` conserva un candidato exitoso y marca el diagnóstico. El original
registra el mensaje y sigue con SetParams. Un valor 30 exacto no marca ese
campo. La API tampoco aplica otra vez esta escala a una parte que ya la tenga
incorporada: su consumidor debe conservar la convención entity/part del contrato
PhysicalFrame.

## Modelo de sqrtf y errores adicionales

La CRT suministrada con el cliente, MSVCR100 x64 v10.0.40219.1 SHA
`1d1a1ae540ba132f998d60d3622f0297b6e86ae399332c3b47462d7c0f560a36`,
resuelve `sqrtf` RVA85cec a una rama no negativa con SQRTSS directo. Ese paquete
contiene un Engine idéntico en bytes al del Zone. La IAT30273338 identifica biblioteca
y símbolo; no fija la selección efectiva del loader ni su hash en otro runtime.

El helper modela esa operación bajo RNE y underflow gradual. Reutiliza el
sqrt f32 IEEE ya justificado en
[triangle-normal-ieee-lab.v1.md](triangle-normal-ieee-lab.v1.md): el input f32 es
exacto en f64; la raíz f64 correctamente redondeada seguida de proyección explícita
a f32 no cruza un midpoint de f32. No ejecuta CRT/SQRTSS ni modela RSQRT/refine.
Las operaciones f32 fuerzan su redondeo por conversión explícita y reutilizan
las operaciones puras ya aceptadas; no se cambiaron esos helpers.

Tres errores adicionales delimitan este laboratorio:

- `ErrBrushPoseIEEENonFiniteInput`: cualquier word de matriz no finito, incluida
  la traslación. No es una simulación del validador/configuración retail.
- `ErrBrushPoseIEEENonFiniteIntermediate`: un intermedio ejecutado no finito.
  Un cálculo de columna2 que el cortocircuito omite no se ejecuta ni se rechaza.
- `ErrBrushPoseIEEEZeroScale`: la raíz de fila0 da cero, incluido por underflow.
  Se rechaza antes del recíproco. Es un gate adicional; el original intenta la
  receta y diagnostica escala no positiva, sin ese rechazo universal.

Un error retorna el resultado cero completo. Sólo error=nil publica un candidato
numérico válido. No se aceptan parciales, se normalizan NaNs o se afirma que
fallar aquí pruebe ausencia de colisión. MXCSR, DAZ/FTZ, traps y loader runtime no
se observaron. Se conserva la calificación RNE/suministrado sin prometer paridad
universal con otro entorno FP.

## Expectativas independientes

Dossier `artifacts/zonego/native-navigation/brush-pose-ieee/`.
Los 1.069 vectores Matrix→Quaternion del cierre CRT se reutilizan completos:
1.042 exitosos y 27 rechazos adicionales de input. Cubren las cuatro ramas y
once casos que distinguen el orden de restas de la rama Y.

`derive-brush-pose-vectors.py` amplía la interpretación exacta de instrucciones
con los bloques numéricos de Physicalize: longitudes/comparaciones de columnas,
escala de fila0, recíproco/nueve productos y copias de posición/quaternion.
No ejecuta los getters, el World, CRT ni Go. Usa los bytes y constantes PE
originales; el store opaco de un flag de parámetros no se usa numéricamente y
queda identificado como tal. El gate adicional de escala cero se inserta y
etiqueta antes del DIVSS original, no se presenta como una rama nativa.

Los 734 casos nuevos contienen 658 éxitos, 12 escalas cero, 28 errores de
intermedio y 36 inputs no finitos. De los éxitos, 521 midieron dos columnas y
137 midieron tres; 123 pasan el predicado y 535 lo fallan conservando el candidato.
Treinta candidatos tienen escala mayor de30 y siguen siendo éxitos numéricos.

Incluye matrices uniformes positivas/negativas, rotaciones, una matriz con
columnas de igual longitud pero shear, traslaciones de celda ya aplicadas,
ceros con signo y escalas extremas/subnormales. Las fronteras usan la palabra
PE real de epsilon, sus words vecinos y los float32 adyacentes a1+epsilon;
también cubren ambos lados de30. Un caso omite correctamente la columna2 cuyo
cuadrado desbordaría, porque la primera comparación ya falla.

`instruction-blocks-pe.v1.json` contrasta de nuevo 251 puntos de instrucción,
1.153 bytes, y las referencias de los exports completos contra el Engine
original. Las nueve instrucciones de fallback del conversor quedan en su export
estático, no como ramas ejercitadas del perfil finito. Las expectativas son
derivaciones exactas, no capturas DLL ni poses/colliders observados en gameplay.

## Validación y límites de integración

Las dos fuentes se congelaron a las 03:00:02 UTC del 2026-12-07. Contexto RAM de
HEAD43 `2a957e3307873408cac74954ab67dbccd88a5297` más exactamente los dos overlays
propios: 1.239.040 bytes/183 archivos. No incorpora otras fuentes WIP ni depende
de la incorporación posterior de PhysicalFrame. El tipo de candidato queda
separado intencionalmente; un caller puede adaptarlo por valor tras sus gates.

Go1.27.4 Linux/amd64, CPU2/RAM1GiB, sin red, filesystem contenedor read-only y
fuentes RAM. Cinco tests focalizados PASS sin saltos: los 1.803 casos combinados
coinciden word por word/clase de error; vet PASS; fuzz5s PASS, 149.332 ejecuciones,
motor5.042s. La extracción válida de la fixture no asigna memoria, admite lecturas
concurrentes de los mismos valores y no muta inputs. No se repite la suite
completa del módulo ni se mide ahorro o rendimiento poblacional de Zone.

Siguen separados la carga/selección de modelos y materiales, el camino compuesto,
la configuración física, las partes ya escaladas, los marcos local/world y las
consultas de colisión. Obtener un candidato numérico no abre esas puertas ni
convierte los bounds archivados en un collider.
