# Transformaciones brush → entidad física → marco de consulta, v1

Cierre de investigación estática iniciado el 2026-12-07 a las 01:53:10 UTC. El contrato permite separar la matriz archivada del marco efectivo usado por la consulta geométrica. No implementa transformaciones Go, raycast de mundo, colliders ni activación de gameplay.

## Identidad y evidencia

Todos los VA siguientes corresponden a los PE dedicate originales indicados; RVA = VA − base. No se ejecutaron DLL. Las consultas usaron índices existentes en modo de lectura, CPU 2/RAM 3 GiB, sin importar módulos ni modificar Java.

| Módulo | Base | SHA-256 |
|---|---|---|
| cry3dengine_dedicate.dll | `30000000` | `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf` |
| cryphysics_dedicate.dll | `35000000` | `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20` |

Evidencia conservada en `artifacts/zonego/native-navigation/brush-physical-transforms/`: exports, manifiestos de origen, logs nuevos, RTTI/vtables, rangos PE y `transform-contract-pe.v1.json`. `verify-transform-contract.py` contrasta instrucciones, datos y strings contra cada PE y calcula cobertura de fragmentos `.pdata` encadenados. Los ASM llamados `candidate` son exploraciones descartadas, no identificación de setters.

| Función | VA / RVA | Instrucciones / bytes verificados | Papel |
|---|---|---|---|
| lector brush tipo 1 | `3021e840` / `21e840` | 175 / 750 | publica matriz y bounds del registro |
| CBrush::Physicalize | `30111970` / `111970` | 526 / 2301 | extrae pose y escala y llama entidad |
| conversor matriz→quaternion | `300237e0` / `237e0` | 143 / 582 | quaternion XYZW |
| registro Engine | `3013ede0` / `13ede0` | 405 / 1821 | registro espacial, no sustituto de Physicalize |
| CPhysicalEntity::SetParams | `3506ef20` / `6ef20` | 2514 / 11774 | guarda pose y distribuye cambio de escala |
| CPhysicalEntity::AddGeometry | `35055ff0` / `55ff0` | 744 / 3499 | crea parte con escala incorporada |
| validador de pose | `350741c0` / `741c0` | 190 / 856 | validación, sin renormalización |
| adaptador de matrices opcionales | `35135ab0` / `135ab0` | 134 / 645 | rama distinta si se suministra matriz |
| quaternion→basis | `350247b0` / `247b0` | 99 / 439 | basis de nueve f32 con aritmética mixta |
| rotación quaternion/vector | `35022240` / `22240` | 70 / 310 | lleva posición de parte al marco entidad |
| validador de geometría | `35074bc0` / `74bc0` | 247 / 1032 | valida parámetros de AddGeometry |
| consumer de celda del rayo World | `351ac640` / `1ac640` | 869 / 4190 | compone y entrega el marco de parte |
| consulta geométrica genérica | `3514fd70` / `14fd70` | 1440 / 7322 | copia marcos a contextos |

Todos esos rangos `.pdata` están cubiertos salvo ocho bytes de AddGeometry: `35056d48..35056d50`, `0f1f840000000000`, un NOP de ocho bytes confirmado también con GNU objdump. No hay una instrucción de cálculo omitida en ese hueco. Se reutilizan además las2000 instrucciones de CTriMesh `351c9910`: el incremento103 verificó que cubren íntegramente sus9474B y corrigió la inferencia anterior de un recorte. La cobertura del cuerpo no demuestra por sí sola cierre de todos los caminos/callees de la consulta.

## Matriz archivada y origen de celda

El contrato [native-compiled-object-placement.v1.md](native-compiled-object-placement.v1.md) ya prueba el cuerpo tipo 1 de 128 bytes **después** del word de tipo de 4 bytes: 132 bytes en total. Aquí `raw` apunta al cuerpo inmediatamente **después** del word de tipo; `record` apunta al word de tipo. La matriz empieza en `raw+67` (`0x43`), equivalente a `record+71` (`0x47`), y sus doce words ocupan `raw+67..114` / `record+71..118`. Se copian en el brush como matriz 3×4 por filas, en `brush+70..9f`. Las traslaciones son `+7c`, `+8c`, `+9c`; el dispatcher suma `(float(cellX << 10), float(cellY << 10), 0)` a las traslaciones XY antes de la publicación.

La prueba estática de esta corrección de origen está en `artifacts/zonego/brush-pose-proof/raw-body-offset-correction.v1.json`: el caller lee el tipo y avanza cuatro bytes antes de entrar al dispatcher. El documento publicado y sus manifiestos anteriores se preservan en `brush-pose-proof/history`; no se reescriben esos manifiestos.

Los seis bounds archivados, trasladados por el mismo offset, llegan a `brush+a4..bb`. Son datos separados de la pose y de los bounds físicos calculados a partir de las geometrías. Copiar esos bounds no demuestra el collider ni su caja final.

El lector llama al registro Engine a través de su virtual `+1e8`, resuelto por PE a `3013ede0`, y luego al virtual brush `+190`, resuelto a `30111970`. La vtable primaria CBrush `3028aaa8` queda anclada por RTTI `.?AVCBrush@@`. No se inventó un SetMatrix en el camino inicial: el lector escribe directamente la matriz. El registro no contiene una escritura directa de esos doce campos; sus numerosos callees no se cierran aquí como prueba universal de inmutabilidad durante toda la vida del objeto.

## Extracción que efectúa CBrush::Physicalize

Sean `M` los nueve elementos lineales por filas y `T` las tres traslaciones ya desplazadas de celda.

El gate inicial compara longitudes de **columnas**: longitud columna 0 frente a columna 1 y frente a columna 2, con tolerancia absoluta f32 `0x3c23d70a` (`0.009999999776482582`). Este test no prueba ortogonalidad, determinante positivo ni ausencia de shear. La selección también depende de los getters del modelo; no convierte toda matriz recibida en un perfil soportado.

Al formar la petición de pose, la escala se obtiene de la **fila 0**: `s = sqrtf((M00² + M01²) + M02²)`, siguiendo el orden de instrucciones del export. Se calcula `1/s`, se multiplican los nueve elementos por ese recíproco y se entrega la matriz normalizada a `300237e0`. La diferencia columna/fila es real: no se debe reemplazar todo esto por una descomposición matricial genérica.

El conversor produce XYZW con ramas por trace y diagonal dominante. Para trace positivo usa `root = sqrtf(trace+1)`, `k = 0.5/root`, `w = 0.5*root`, y las diferencias de elementos antisimétricos por `k`; las otras tres ramas usan la diagonal elegida y sumas correspondientes. No hace una renormalización final del quaternion. Las comparaciones y el tratamiento de empates deben tomarse de las instrucciones, no de una librería elegida por parecido.

El thunk Engine `3026b88a`, bytes `ff25a87a0000`, resuelve IAT `30273338` a `MSVCR100.dll!sqrtf`. Lo llaman tanto las longitudes de Physicalize como el conversor. Este contrato no lo equipara al SQRTSS del productor de normales ni prueba paridad CRT/MXCSR mediante ejecutar código original.

La petición de posición de tag 0 contiene:

| Offset petición | Contenido |
|---|---|
| `+00` | tag 0 |
| `+04..0c` | T XYZ |
| `+10..1c` | quaternion XYZW |
| `+20` | s |
| `+28`, `+30` | punteros de matrices opcionales, ambos cero en este camino |

El diagnóstico Engine para `s <= 0` o `s > 30` registra un mensaje, y después sigue llamando a SetParams. No es un rechazo incondicional. El límite 30 es f32 `0x41f00000` en `30274a90`.

Physicalize crea una entidad de tipo 1 mediante World virtual `+b0` y la guarda en `brush+68`. La vtable primaria del receptor CPhysicalEntity es `351efe38`, RTTI `.?AVCPhysicalEntity@@`; los slots `+38` y `+58` apuntan a SetParams y AddGeometry. Se verificaron también las escrituras de vtable del constructor `35071d30`.

## Partes y escala: no multiplicarla dos veces

El constructor físico fija `entity+c4` a f32 1: `35071dfd`, bytes `c787c40000000000803f`, confirmado con disassembly acotado y contraste PE. Las geometrías simples de modelo se añaden con posición local cero, quaternion identidad y escala local 1. Los getters de geometría pueden devolver nulo. Hay además un camino compuesto que delega en un virtual de modelo `+250` con matriz identidad; sus subobjetos y transformaciones internas quedan fuera de este cierre. Un stream ausente no prueba por sí solo ausencia de toda física.

AddGeometry usa parámetros con posición `+0c`, quaternion `+18` y escala `+28`. Guarda en cada parte:

- `part.pos = entityScale * geomParams.pos`.
- `part.quat = geomParams.quat`, copia de cuatro f32.
- `part.scale = entityScale * geomParams.scale`.

La tabla está en `entity+118`, cantidad `+120`, stride `0x88`. Posición de parte `+00..08`, quaternion `+0c..18`, escala `+1c`, geometrías `+38/+40`. Los valores de posición y escala de la parte **ya contienen** la escala de entidad.

SetParams almacena escala en `entity+c4`. Si llega una escala nueva, calcula `newScale / oldScale` y multiplica por ese cociente las posiciones XYZ y la escala de todas las partes existentes. La pose de entidad se mantiene en su storage apuntado por `entity+c8` y se refleja en los campos cacheados posición `+198..1a0`, quaternion `+1a4..1b0`.

El camino inicial simple —parte origen cero, identidad, escala 1, seguido de SetParams— acaba con parte escala `s`, posición cero, y pose de entidad `(T,q)`. Aplicar de nuevo `entity+c4` al construir el marco de consulta duplicaría ese factor.

## Validación nativa y matrices opcionales

El marcador de campo no suministrado no es un NaN genérico: se prueba `(bits & 0xffa00000) == 0xffa00000`. Posición usa su primer componente; quaternion su componente W; escala su word propio. No se sustituye por `isNaN` ni por un default inventado.

`350741c0` valida posición, quaternion y escala con cuadrados y constantes PE; para el quaternion comprueba además `abs(normSquared-1) < 0x3c23d70a`. No escribe una normalización correctora en la petición. El límite de finitud cuadrática es bits `0x7149f2ca`, y el mínimo es +0. Que la escala se valide mediante su cuadrado no demuestra una restricción universal de signo positivo. SetParams rechaza tras una validación fallida sólo cuando `world+138` es distinto de cero; el validador también registra mensajes.

`35074bc0` valida los campos de AddGeometry: dos escalares iniciales, posición y quaternion. Los límites de los escalares son las palabras `0xccbebc20` y `0x4cbebc20` (±100000000). En el camino simple los valores de identidad/cero satisfacen esas comprobaciones. Esta validación no demuestra cierre de todos los demás flags o del lifecycle físico.

`35135ab0` adapta las matrices opcionales: si recibe una 3×4, deriva escala, quaternion y posición; con sólo la 3×3 deriva escala y quaternion. En ambos casos normaliza los nueve elementos por una longitud calculada. Es otra entrada del ABI, no una operación que deba volver a ejecutarse cuando ambos punteros son cero, como en el brush observado.

## Marco efectivo y paso local ↔ world

La función `351ac640`, llamada desde el recorrido del rayo World, toma pose cacheada de entidad y campos de la parte. La composición visible es:

`P = rotate(entityQ, part.pos) + entityP`

`Q = entityQ ⊗ part.quat`

`B = quaternionToBasis(Q)`

`S = part.scale`

`35022240` realiza la rotación vectorial: con `v = part.pos`, primero forma `u = q.xyz × v + q.w*v`; luego `c = q.xyz × u`; cada salida es `(c_i + v_i) + c_i`. No se cambia ese orden por una multiplicación matricial calculada con otra precisión.

La composición de quaternion usa `w_e*v_p + w_p*v_e + v_e×v_p` y `w_e*w_p - dot(v_e,v_p)`, con el orden de MULSS/ADDSS/SUBSS del export. La máscara `351f27b0` tiene XYZ cero y el signbit sólo en W: `00000000000000000000000000000080`.

`350247b0` transforma XYZW en nueve f32. Contiene multiplicaciones iniciales por f32 2, conversiones y productos/reducciones en f64, y proyección final a f32. No es correcto reemplazarlo por nueve expresiones enteramente f32 ni asumir la misma reducción que otro helper de matriz.

El frame de geometría que entrega `351ac640` tiene posición `+00..08`, basis por filas `+0c..2c`, escala `+30`. Se pasa a la geometría seleccionada mediante virtual `+50`. El camino genérico `3514fd70` copia esos campos a los contextos e incorpora el recíproco de la escala.

En el tramo comprobado CTriMesh `351c9910` para receptor Ray kind 3:

- Si el rayo trae su propio frame, primero lleva origen y displacement al marco exterior: `o = P_ray + S_ray*(B_ray*o_ray)`, `d = S_ray*(B_ray*d_ray)`.
- Resta la posición del mesh al origen, proyecta origen y displacement por **columnas** de la basis del mesh, y multiplica por `1/S_mesh`. En notación matricial: `o_local = B_meshᵀ*(o-P_mesh)/S_mesh`, `d_local = B_meshᵀ*d/S_mesh`.
- Tras un hit directo, lleva el punto a `P_mesh + S_mesh*(B_mesh*p_local)`.
- Lleva la normal a `B_mesh*n_local`, sin multiplicarla por la escala ni normalizarla en ese bloque.

Esta transpuesta está probada como operación del consumidor. No equivale a afirmar una inversión general de la matriz archivada cuando contiene shear, reflexión o un quaternion no unitario. La hoja Ray/Triangle acepta la normal suministrada; su producción y la primitiva IEEE por demanda tienen sus contratos separados. La hoja Ray/Box tampoco consume directamente entity pose: recibe una caja ya materializada, cuyo productor concreto debe probarse antes de construir cajas world a partir de su header.

## Diseño implementable y gates que permanecen

Un futuro helper por valor puede conservar provenance de Cell/Node/Model/Part y exponer por separado `RawBrushMatrix`, `NativeEntityPose`, `NativePartPose` y `GeometryFrame`. Primero debe limitar el perfil aceptado a la rama simple demostrada y mantener los bits fuente. El cálculo de escala/quaternion Engine y basis Physics necesita un port numérico específico con vectores derivados de instrucciones; no basta usar una biblioteca 3D genérica.

Faltan antes de afirmar un raycast de instancia completo: cierre del camino compuesto y sus subobjetos, getters/fallbacks de modelos sin stream, materialización box local→frame, comportamiento de diagnóstico/configuración en variantes inválidas, actualización/movimiento posterior al registro, y selección/filtros/orden de hits del World. La conversión CRT sqrtf y el entorno MXCSR no se ejecutaron ni se sustituyeron por una promesa de paridad universal.

No se infiere pose de colisión a partir de la metadata opaca de 64 bytes del blob físico. La escena portable conserva matriz/bounds como datos originales; este documento aporta el consumer y separa los pasos necesarios sin activar esa escena como mundo físico.
