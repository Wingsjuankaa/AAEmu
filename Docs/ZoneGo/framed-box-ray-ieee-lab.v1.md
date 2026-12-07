# Rayo contra Box64 con marco explícito — laboratorio IEEE v1

La API IntersectFramedBoxRayIEEELab(blob, frame, ray) materializa el Box64 físico en coordenadas de mundo y llama a la hoja directa Box/Ray. Usa el Box64 del stream verificado de un PhysicalBlob kind0, un PhysicalFrameIEEE explícito y un rayo de mundo con origen/desplazamiento. Su salida NativeLeaf ya está en mundo; no debe volver a aplicarse ContactToWorld. Es una composición numérica acotada para el recorrido offline, sin afirmar admisión de una entidad, selección World, broadphase o equivalencia con RayWorldIntersection.

Fuentes nuevas: dos Go de geometry, este documento y el dossier artifacts/zonego/native-navigation/framed-box-ray-ieee. Ninguna fuente previa fue modificada. El contexto de prueba es HEAD46, commit676babe4bcbb0ef5c9d5d66a2226565e4e4ca258, más exactamente los dos overlays propios en RAM. No se ejecutaron DLL ni se copió otro módulo o índice. Los dos batches RO reutilizaron el índice Physics existente, CPU2/RAM3GiB; quedaron liberados. Los cálculos y pruebas ocurrieron en Linux Docker.

## Contrato nativo cerrado

Autoridad: cryphysics_dedicate.dll x64,2192384 bytes, base35000000, SHA-256 b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20. Los VA son hexadecimales; el dossier guarda RVA y bytes exactos.

| Entrada | RVA | Función usada | Instrucciones/bytes |
|---|---|---|---|
|3513b580 |13b580 |CBoxGeom virtual+180h, materialización |147/635 |
|3519a020 |19a020 |CRayGeom virtual+180h, materialización |77/352 |
|35022380 |022380 |producto de matrices3×3 f32 |90/411 |

materialization-pe.v1.json verifica cada instrucción y rango referenciado contra el PE. Los314 registros/1398 bytes cubren sin huecos los fragmentos .pdata de esas tres funciones. También revalida los exports existentes de LoadBox3513b280, caller CBox35151f20, preparación3513a330 y consumer World351ac640. El primer batch cf6b50f458 contenía además35037740 y3513d020: se conservan sus exports, pero esas funciones no se portan ni se amplía aquí su contrato completo.

LoadBox3513b280 copia64 bytes a CBoxGeom+30h. La correspondencia es base9f32 en+30..50h, orientacióni32+54h, centro+58..60h y semiejes+64..6ch. Son datos del stream físico, no límites visuales ni la metadata64 del descriptor.

World351ac640 llama al virtual+50h del geometry físico con su marco y el rayo, cuyo marco es NULL. CBoxGeom vtable351ef8a8+50h apunta a35151f20. El segundo receptor CRayGeom tiene virtual+178h→35076030, que devuelve1; este caso toma la rama especializada de CBox, no el salto al genérico3514fd70. Esa rama obtiene las primitivas por virtual+180h de ambos receptores y selecciona la hoja por los números devueltos: Box0 y Ray3. Los slots y el retorno1 se contrastan con el PE; la selección [0][3]→3515f110 está cerrada en el contrato RayBox previo.

El frame NULL se sustituye por el registro en35209c40. Los52 bytes originales son posición+0 XYZ, matriz identidad3×3 y scale1. La implementación conserva la aritmética de3519a020 con esos valores; no sustituye ese cálculo por una copia del rayo.

## Orden de materialización

Sea B la base de filas del frame, P su posición y S su scale efectivo. El scale de entidad ya está incorporado en el frame; no se multiplica una segunda vez. La materialización de caja calcula, para cada fila i:

1. t0=f32(centerY×B[i,1]); t1=f32(centerX×B[i,0]).
2. t2=f32(t0+t1); t3=f32(centerZ×B[i,2]); t4=f32(t2+t3).
3. centerWorld[i]=f32(f32(t4×S)+P[i]).
4. halfWorld[i]=f32(halfLocal[i]×S).

Si el word de orientación es0, el caller copia transpose(B) como base de la caja. No lee la base local archivada en esa rama; incluso sus bits no finitos quedan sin consumir. Si el word es distinto de0,35022380 calcula BoxBasis×transpose(B): cada componente acumula los productos de columnas0 y1, redondea su suma y añade el producto de columna2 con otro redondeo f32. No usa f64/FMA, normalización ni una inversa general. El caller fuerza el word de orientación de salida a1.

El rayo se materializa por3519a020 con el frame identidad. Sus reducciones empiezan por X×B[i,0]+Y×B[i,1], luego Z×B[i,2]; origen multiplica por1 y suma+0, desplazamiento multiplica por1. Estas operaciones pueden cambiar signed zero. El rayo de entrada es desplazamiento, sin normalizar.

La hoja3515f110 recibe esas dos primitivas ya en el mismo espacio. Sus dos puntos repetidos y su normal se devuelven directamente. No se invoca el wrapper inverso3515f690 ni se invierten sus feature bytes. DerivedFraction conserva su condición de cantidad derivada por la API de la hoja, no campo de un buffer nativo observado.

Transformar primero el rayo al espacio local y proyectar después el contacto agregaría operaciones y redondeos distintos. Además el frame explícito no exige ortogonalidad. Esa receta no se presenta como equivalente al caller demostrado.

## API, propiedad y errores

FramedBoxRayIEEEResult contiene WorldBox64 por valor, WorldRay por valor y NativeLeaf. Los dos primeros son diagnósticos válidos con error nil incluso cuando hit es false. NativeLeaf sólo es válido en un hit sin error. Una salida no permite mutar el blob ni publica un frame físico de Zone.

El PhysicalBlob procede del reader con buffer privado/SHA; Box64 devuelve una copia fija. La consulta no crea un array por instancia ni retiene buffers de entrada. Las tres cajas reales consumidas por los vectores proceden del pack inmutable SHA30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0: proxy_box, arena_chain_a y sal_proxybox. Sus streams y spans están documentados en el corpus derivativo. No se usa el CSingleBoxTree para fingir broadphase.

ErrFramedBoxRayIEEEProfile rechaza nil, kind distinto de PhysicalBox o un span Box64 que no tenga tamaño64 y un extent dentro del buffer privado. Este gate precede al accessor y rechaza también &PhysicalBlob{}: su kind por defecto es0, pero no representa un stream verificado. Se comprueba asimismo el error del accessor. ErrFramedBoxRayIEEENonFiniteInput rechaza únicamente floats consumidos no finitos; la rama orientación0 no consume la base local. ErrFramedBoxRayIEEENonFiniteIntermediate rechaza un intermedio no finito ejecutado durante la materialización. La hoja puede devolver sus errores finitos propios. Estos rechazos son política adicional del laboratorio y no se identifican como misses o excepciones nativas.

Zero scale, signed zero, scale negativo, semiejes negativos y bases no ortogonales no reciben un rechazo geométrico añadido; se consumen con las operaciones demostradas. No se infiere que esos valores admitan una entidad física o un collider válido. No se normalizan quaternion, base ni normal, ni se aplican valores absolutos a los semiejes.

## Evidencia independiente y validación

derive-framed-box-vectors.py interpreta las instrucciones originales de los tres helpers y compone la hoja mediante el intérprete RayBox congelado. La parte de materialización usa Fraction y redondeo RNE exacto; el intérprete de hoja mantiene su modelo IEEE f32/f64 previo. No llama a Go para generar expectativas ni ejecuta código de la DLL. Son derivaciones de instrucciones, no capturas nativas.

El corpus final tiene922 casos:855 materializaciones válidas,64 errores adicionales de input y3 de intermedios; la hoja produce45 hits y810 misses. Incluye ambas ramas de orientación, words no booleanos,−0, subnormales, escalas0/negativas/grandes, cancelación, ties, no finitos consumidos/ignorados, cuatro fronteras de segmento y36 transformaciones de los tres Box64 reales. Se comparan los16 words materializados, seis del rayo, diez words de salida y DerivedFraction de cada hit.

Pruebas finales Go1.27.4 Linux/amd64: cuatro focalizadas sin SKIP, vet de geometry y fuzz5s con150269 ejecuciones; snapshots de los dos overlays, helper y corpus idénticos antes/después. AllocsPerRun fue0 en consulta válida; se verificaron consultas compartidas, determinismo y propiedad tras cambiar el archivo original y copias de salida. No se presenta esa prueba como race detector.

El primer intento se conserva en history/attempt-1: las918 derivaciones ya coincidían, pero una prueba manual exigía incorrectamente hit sobre una arista al endpoint. El intérprete demostró miss, se añadió esa frontera al corpus y se corrigió sólo la expectativa del test. La fuente de producción permaneció igual.

No se fijó ni observó MXCSR original: FTZ/DAZ, modos de excepción y redondeos distintos no están cubiertos. El perfil asume RNE y gradual underflow. Las pruebas no cierran los pretests/TLS, reducción de contactos del caller especializado, flags, materiales, selección de entidad/parte, prioridad de hits, World, terreno, passability o pathfinding. Para admisión y cobertura condicional véase native-brush-physical-admission.v1.md.

La revisión independiente encontró el zero-value públicamente construible de PhysicalBlob, que el primer gate nil/kind aceptaba. Se preservó revision-1-sealed y se corrigió sólo el acceso público: comprobación de span/extent y prueba negativa dedicada. El lector previo y la fórmula para streams válidos permanecen sin cambios; la revisión2 repite focalizadas, vet y fuzz en un contexto aislado nuevo.
