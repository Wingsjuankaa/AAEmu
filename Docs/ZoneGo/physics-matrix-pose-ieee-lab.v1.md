# Pose desde matriz Physics — laboratorio IEEE v1

PhysicalMatrix34PoseIEEELab convierte una matriz3×4 por valor en un candidato numérico de pose de entidad y escala. Porta Physics35135ab0 y su helper35023eb0 bajo un perfil finito RNE; no ejecuta SQRTSS retail, no llama al algoritmo Engine/CRT de BrushPose y no construye un collider. No interpreta CGF, flags, materiales ni admisión World.

La matriz es row-major y ya debe contener cualquier traslación de celda. El helper copia T de elementos3/7/11; no vuelve a sumar CellXY. La pose reutiliza PhysicalPoseIEEE, con quaternion XYZW. Scale es el valor obtenido por el adaptador de entidad: no se presenta como una PhysicalPartPoseIEEE ya compuesta.

## API y campos escritos

PhysicalMatrix34PoseIEEELab(m [12]float32) devuelve PhysicalMatrixPoseIEEEResult y error. El resultado contiene Pose, Scale, QuaternionBranch, PositionWritten y RotationScaleWritten. Con err=nil, esta entrada siempre escribe pose y escala completas.

AdaptPhysicalMatrixPoseIEEELab(m34 *[12]float32, m33 *[9]float32, initialPose PhysicalPoseIEEE, initialScale float32) reproduce además la prioridad de las entradas opcionales:

| Entradas | Campos calculados | Campos conservados |
|---|---|---|
| M34 presente, con o sin M33 | posición, quaternion, escala | ninguno |
| Sólo M33 | quaternion y escala | posición inicial |
| Ambas nil | ninguno; ambos flags Written=false | toda la pose y escala iniciales |

Sólo se inspecciona y copia la matriz seleccionada. Un M33 no seleccionado puede contener NaN/Inf sin afectar una entrada M34 válida. Los valores iniciales sobrescritos tampoco se validan. Los campos iniciales conservados mantienen sus bits, incluso NaN o cero negativo: errornil NO los convierte en una pose calculada finita. El caller debe comprobar los flags y su propio contexto antes de usar una pose completa.

Los pointers son de lectura; se copian antes de la aritmética y no se retienen. El caller no debe mutarlos concurrentemente. Outputs y arrays son valores separados; no se devuelve un alias mutable del input.

Con error se devuelve un resultado cero inválido. Sus flags no describen los stores parciales que podría haber hecho el nativo antes de fallar o propagar valores no finitos.

## Orden numérico y diferencia con BrushPose

La escala usa la primera fila, con operaciones separadasf32:
s = sqrt32(f32(f32(m01*m01 + m00*m00) + m02*m02))
inv = f32(1/s)

Se guardan los productos individualmente, después la suma m01²+m00² y luego m02². Cada uno de los nueve valores de rotación se multiplica por inv y se proyecta af32. M34 empaqueta índices0/1/2,4/5/6,8/9/10; M33 usa sus nueve valores contiguos. No hay transposición, inversión general, eliminación de shear, test de columnas ni signo de determinante.

El quaternion usa trace=f32(f32(m00+m11)+m22), comparado con +0. En tracepositivo calcula la raíz de trace+1. En otra rama elige primero X si su diagonal domina ambas, después Y, después Z. Empates priorizan X→Y→Z. Los radicandos son:

- X: ((m00−m11)−m22)+1.
- Y: ((m11−m22)−m00)+1.
- Z: ((m22−m00)−m11)+1.

Cada resta/suma se redondea por separado. El factor es f32(0.5/root), no un reciprocal aproximado. Se conservan las sumas/diferencias de elementos simétricos del helper original. No se normaliza el quaternion final.

Una reflexión uniforme negativa obtiene escala positiva y puede producir quaternion no unitario. Shear y escala no uniforme tampoco se rechazan como si fuesen un gate de admisión nativo. Esta API conserva el candidato finito resultante y deja su validación física a otro consumidor. No añade un límite30 ni una política de columna de Engine.

La entrada de Physics usa SQRTSS y DIVSS de hardware en el original. La implementación reutiliza exclusivamente las operaciones f32 y la proyección de raíz del helper numérico ya aceptado de normales. No llama a BrushPose ni comparte sus errores/estados de elegibilidad.

## Raíz y gates adicionales

triangleNormalIEEESqrt utiliza float32(math.Sqrt(float64(value))) con proyección explícita antes de las divisiones. Para input f32 positivo, la conversión af64 es exacta. Los cuadrados de midpoints entre raíces f32 adyacentes tienen49/50bits significativos: la separación de una entrada f32 respecto de ellos impide que el redondeo de sqrt64 cruce un límite f32 bajo RNE. El argumento y los1144vectores de proyección ya están sellados en triangle-normal-ieee-lab.v1.md y su dossier; se reutilizan sin repetir esa suite. Es un modelo de proyección IEEE, no ejecutar SQRTSS retail, CRT o RSQRT.

Se añaden tres clases de error de laboratorio:
- ErrPhysicalMatrixPoseIEEENonFiniteInput: algún valor de la matriz seleccionada no es finito, incluida la traslación de M34.
- ErrPhysicalMatrixPoseIEEENonFiniteIntermediate: algún intermedio ejecutado no es finito, por ejemplo un cuadrado o un valor normalizado que desborda.
- ErrPhysicalMatrixPoseIEEEZeroScale: la longitud de la primera fila resulta cero, también por underflow de cuadrados, antes del reciprocal.

El adaptador nativo no contiene esos guards. Publica escala antes del quaternion y podría propagar Inf/NaN; el helper quaternion posee una salida finalidentidad para comparaciones no ordenadas si la ejecución continúa. Esta API finita se detiene y no utiliza esa salida como reparación silenciosa. No promete los efectos de NaN/excepciones ni de alias de outputs ajenos.

El perfil asume RNE y gradual underflow. No lee ni fija MXCSR, FTZ o DAZ del motor. El chequeo posterior de SetParams, la configuración de validación y el estado de una entidad viva permanecen fuera.

## Autoridad, corpus y pruebas

Fuente: cryphysics_dedicate.dll originalr575,2.192.384B, SHA256b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20, base35000000. La investigación voxel-matrix-and-flags-frontier/validation.json SHA1597a497cd8c53b17110db9091e31f7b2954ccf49bc4157176d5935a5eb1c05c conserva:

- 35135ab0, RVA135ab0:134instrucciones/645B, cobertura exacta de sus3fragmentos.pdata chained.
- 35023eb0, RVA023eb0:116instrucciones/491B de un spanleaf contiguo terminado enRET, sin afirmar.pdata inexistente.
- Constantes PE1=3f800000,0.5=3f000000,umbraltrace=00000000 y los órdenes de operación.
- derive-matrix-vectors.py: Fraction exacta/RNE y raíz por cuadrados de midpoints racionales.

El corpus matrix-adapter-vectors.v1.json SHA3dccb60765dfecd2f5238874264325b4fe2dff61eedf5a93ea305d6e2910b0d1 contiene19derivaciones estáticas, no capturasDLL ni expectativas generadas porGo:16resultados finitos y3stops adicionales. Incluye identidad, traslación−0, escalas/reflexión, ejes180, empates, trace0/subnormalpositivo, shear/no uniforme y las tres combinaciones de entradas opcionales.

Cinco TestPhysicalMatrixPoseIEEE pasaron sin SKIP en Linux/amd64 Go1.27.4, imagen pinned, CPU2/RAM1GiB, sin red, CGO0/GOTOOLCHAINlocal. Contexto RAM HEAD54 16fa0ab7c7d176bd831351810f05b76fd718d975 con sólo los dos overlays propios,251archivos/1.966.080B; no se incluyeron otros WIP. go vet ./internal/geometry pasó. FuzzPhysicalMatrixPoseIEEE completó103.406ejecuciones,5s solicitados/5,093s del motor. Los hashes de fuentes, helper y corpus antes/después coinciden.

La prueba de corpus exige ZONEGO_PHYSICAL_MATRIX_POSE_VECTORS con ese SHA fijado en el test; el runner lo monta explícitamente y no hubo SKIP. Sin ese recurso se omite únicamente esa prueba opcional. Las otras pruebas cubren todas las ramas/ties, reflexión no renormalizada, prioridad e inputs ignorados, NoWrite con bits iniciales no finitos, errores de finitud/overflow/escala0, translación exacta, determinismo e inmutabilidad. Dos llamadas API por iteración midieron0asignaciones. Cuatro lectores compartieron el mismo input inmutable, con resultados separados.

El dossier artifacts/zonego/physics-matrix-pose-ieee conserva runner, contexto, logs, tiempos y manifiesto de autor. No hubo CLI nuevo, full-module suite, queries nativas nuevas, extracción ni ejecuciónDLL durante la implementación.

## Integración y límites

El caller puede usar Pose/Scale como inputs explícitos de un laboratorio físico. Para componer una parte, debe seguir el contrato de AddGeometry/SetParams sobre cuándo se incorpora la escala de entidad; esta función no convierte automáticamente Scale en un estado de parte ni permite multiplicarla dos veces.

La API no modifica PhysicalBlob, flags0x100000, parserCGF, materiales o SourceEligibility. El éxito numérico no demuestra collider, World query ni TreeRuntimeNative. Los flags de escritura separan salida calculada de simple passthrough; ninguna de ambas equivale a admisión nativa.
