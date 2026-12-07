# Engine Matrix→Quaternion y CRT suministrada, v1

El `sqrtf` de la CRT x64 suministrada con el cliente AA10 llega directamente a
SQRTSS en su rama no negativa, sin refinamiento ni otro cálculo de raíz. Esto
cierra una dependencia numérica concreta de `300237e0`; no demuestra qué DLL
seleccionaría el loader de un Zone ejecutado en otra carpeta/configuración.
No se ejecutó DLL, Wine, servidor ni código original.

## Módulos y provenance

Se inspeccionó `client/ArcheAge-Returns-10.0.2.13-r575/Bin64/msvcr100.dll`,
829.264 bytes, PE x64 machine8664, base preferida `79730000`, SHA-256
`1d1a1ae540ba132f998d60d3622f0297b6e86ae399332c3b47462d7c0f560a36`.
El recurso de versión fija del propio archivo declara 10.0.40219.1. La copia del
preview es_ES es idéntica en tamaño y SHA. No se usó una CRT del Windows host ni
se descargó un redistribuible alternativo.

En ese mismo directorio original está `cry3dengine_dedicate.dll`, 3.164.672
bytes, SHA `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`:
coincide exactamente con el Engine del Zone y los exports ya aceptados.
Ese Engine resuelve el thunk `3026b88a` (RVA26b88a), bytes `ff25a87a0000`, a
la IAT `30273338` (RVA273338): `MSVCR100.dll!sqrtf`.

La exportación correspondiente de esta CRT es ordinal1490, RVA85cec,
VA preferida `797b5cec`, sin forwarder. Import por nombre y export por nombre
coinciden. La carpeta `zones/retail-zone-server-r575/Bin64` no suministra esta
CRT; el import no fija hash, versión ni ruta absoluta. La correspondencia del
paquete original queda probada; la selección efectiva del loader del Zone es
una dependencia runtime no observada. ASLR puede cambiar los VA, no estos RVA.

## Cuerpo exacto de sqrtf

Su `.pdata` define `[RVA85cec,RVA85dcc)`, 224 bytes. GNU objdump Linux recupera
48 instrucciones contiguas, todas cotejadas contra el PE montado sólo lectura.
No se importó otro índice ni se abrió Ghidra para este cierre.

La función guarda dos copias exactas del f32 recibido por XMM0 y clasifica sus
bits mediante máscaras enteras. La raíz de la rama numérica es:

| VA preferida | Bytes | Efecto |
|---|---|---|
| `797b5db1` | `f30f10442460` | carga el argumento f32 original |
| `797b5db7` | `f30f51c0` | SQRTSS XMM0,XMM0 |
| `797b5dbb` | `f30f11442470` | guarda el resultado f32 |
| `797b5dc1` | `f30f10442470` | recarga ese mismo f32 |
| `797b5dc7..5dcb` | `4883c458 c3` | restaura stack y retorna |

En esa rama no hay SQRTSD, x87, RSQRT, Newton/refine, dispatch CPU, llamada a
otro helper ni escritura de MXCSR. No se generaliza esta observación a otras
versiones de MSVCR100, a `sqrt` double o a todos los imports CRT.

La clasificación de las 48 instrucciones produce estas particiones:

| Clase del argumento | Destino demostrado |
|---|---|
| +0, positivo normal o subnormal finito | SQRTSS directo |
| −0 exacto | SQRTSS directo, sin pasar por soporte de error |
| +Inf | SQRTSS directo; queda fuera del perfil finito propuesto |
| negativo finito no cero o −Inf | llamada `797b7060` por rama de soporte de error |
| NaN de cualquier signo/payload | rama de soporte de error; prepara el bit quiet |

Los tests de máscara son exponente `0x7f800000`, fracción `0x007fffff`, signo
`0x80000000` y magnitud `0x7fffffff`. No son comparaciones flotantes que
confundan −0 con un número negativo no cero. Se conservan recorridos de quince
representantes, incluidos los dos ceros, ambos tipos de NaN y extremos.
El cuerpo del helper de error no se cierra aquí: no se afirma errno, callbacks,
FP exceptions ni un contrato universal para inputs fuera de la rama numérica.

Que el cuerpo no cambie MXCSR no prueba su valor de entrada. SQRTSS conserva el
entorno heredado. Un futuro perfil RNE/underflow gradual puede modelar esa
instrucción y reutilizar la justificación exacta de sqrt f32 ya aceptada; no
puede extenderla a DAZ, otros modos de redondeo o traps sin otra evidencia.
En particular, un subnormal positivo puede ser afectado por DAZ. No se ejecutó
la CRT para observar su estado FP.

## Matriz 3×3 → XYZW: orden y ramas completos

Engine `300237e0`, RVA237e0, 143 instrucciones/582 bytes, ya estaba exportado.
Se verifica otra vez contra el PE original y se conserva una proyección de esa
única función. Entrada RCX=puntero salida, RDX=matriz de nueve f32 por filas:

`m00 m01 m02 / m10 m11 m12 / m20 m21 m22`.

La salida en offsets0/4/8/12 es quaternion XYZW. No se renormaliza ni se impone
un signo/hemisferio final. Todas las operaciones numéricas de este helper son
ADDSS/SUBSS/MULSS/DIVSS y sus llamadas a `sqrtf`. Los valores y órdenes siguientes
son pasos f32 separados, no expresiones reales que permitan reasociación.

Constantes verificadas: `30273b40` bits3f000000=0.5,
`30273b4c` bits3f800000=1, `30273b50` bits00000000=+0.
Primero calcula `trace = (m00 + m11) + m22`. COMISS/JBE en `30023809/30023810`
elige la rama de trace **estrictamente positivo**. Trace ±0 entra a la selección
de diagonal. El resto de comparaciones favorece X, después Y, después Z.

En cada rama se calculan primero el radicando `r` y `h = sqrtf(r)`; luego
`k = 0.5 / h`, y la componente dominante como `h * 0.5`. Las demás componentes
usan las sumas/restas f32 indicadas por `k`:

| Rama y condición ordenada | Radicando exacto | XYZW |
|---|---|---|
| trace>0 | `trace + 1` | `((m21−m12)*k, (m02−m20)*k, (m10−m01)*k, h*0.5)` |
| X: m00≥m11 y m00≥m22 | `((m00−m11)−m22)+1` | `(h*0.5, (m10+m01)*k, (m20+m02)*k, (m21−m12)*k)` |
| Y, tras fallar X: m11≥m00 y m11≥m22 | `((m11−m22)−m00)+1` | `((m10+m01)*k, h*0.5, (m21+m12)*k, (m02−m20)*k)` |
| Z, tras fallar X/Y: m22≥m00 y m22≥m11 | `((m22−m00)−m11)+1` | `((m20+m02)*k, (m21+m12)*k, h*0.5, (m10−m01)*k)` |

Los cuatro call sites a `3026b88a` son `3002381d`, `300238a0`, `30023920` y
`300239a3`. La rama Y resta **m22 antes de m00**. Intercambiar esas restas puede
cambiar el resultado incluso con valores finitos. Un empate como m11=m22>m00
elige Y; un empate que incluya m00 como máximo elige X. La rama trace positiva
tiene prioridad sobre todos esos empates.

El cuerpo final `30023a09..30023a25` escribe literalmente XYZ=+0,W=1. No es una
renormalización ni un fallback general para toda matriz inválida: con diagonales
finitas ordenadas, alguno de los máximos anteriores necesariamente se selecciona.
NaNs y el comportamiento de COMISS dependen además del estado FP; las nueve
instrucciones de ese bloque se conservan estáticamente y no se presentan como
una captura o un resultado para NaNs bajo cualquier MXCSR.

## Derivaciones para el siguiente consumidor

`derive-matrix-quaternion-vectors.py` interpreta las instrucciones originales
de la función con aritmética racional exacta RNE32. Extiende el intérprete
PhysicalFrame congelado con comparaciones/saltos, stack y CALL a la rama
no negativa de la CRT suministrada. La semántica de SQRTSS se deriva por búsqueda
racional y comparación exacta de cuadrados de midpoints, sin ejecutar la DLL
ni usar Go para generar expectativas.

Conserva 1.069 casos: 1.042 derivados exitosos y 27 rechazos adicionales del
perfil por inputs no finitos. Las ramas exitosas son trace539, X188, Y168 y Z147.
Cubre 134 de las 143 instrucciones; las nueve restantes son precisamente el
bloque literal final no alcanzable con las diagonales finitas derivadas.
Once casos distinguen el radicando Y original del orden alternativo
`((m11−m00)−m22)+1`. Los casos son inputs sintéticos y resultados derivados de
instrucciones, no capturas DLL ni afirmaciones de poses físicas válidas.

Este cuerpo recibe una 3×3. No contiene la extracción completa desde los doce
words archivados de brush. El caller Physicalize calcula su escala a partir de
la fila0, normaliza nueve elementos por un recíproco y separa la traslación,
según [native-brush-physical-transforms.v1.md](native-brush-physical-transforms.v1.md).
Su gate de longitudes de columnas, diagnóstico de escala, getters de modelo y
validación CPhysicalEntity son pasos aparte. Una matriz arbitraria admitida por
este modelo numérico no prueba que una instancia llegue a ser collider.

El próximo port puede fijar explícitamente el perfil suministrado
`Engine5e22 + MSVCR1001d1a + RNE gradual`, conservar bits fuente y modelar las
cuatro ramas exactas. Debe marcar como adicionales sus gates finitos/escala cero,
y preservar la dependencia separada de loader/MXCSR. No debe reemplazar la
extracción completa por una descomposición genérica ni reutilizar las fórmulas
f64 de la basis Physics como si fueran las de este helper.

## Evidencia y límites

Dossier `artifacts/zonego/native-navigation/engine-matrix-pose-crt/`:
`crt-matrix-pe-proof.v1.json`, ASM exacto de sqrtf, identidad/exports/rangos PE,
export derivado Matrix→Quaternion, métodos y corpus independiente. Todos los
módulos se montaron individualmente en modo sólo lectura; no se copiaron DLL,
índices ni instalaciones completas. Python y GNU objdump se ejecutaron sólo en
Linux Docker, CPU2/RAM1GiB. Cero consultas Ghidra, importaciones, Wine, cambios
Go/Java/Scripts/runtime/Git y ejecución de DLL originales.

No se reescriben los contratos previos: su reserva sobre CRT ahora tiene este
cierre positivo para una identidad concreta del paquete suministrado. La reserva
sobre selección runtime y entorno FP permanece explícita.
