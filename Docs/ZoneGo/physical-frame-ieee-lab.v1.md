# Marcos físicos explícitos IEEE, laboratorio v1

`ComposePhysicalFrameIEEELab` compone las poses explícitas de entidad y parte,
y genera el marco que consume la geometría: posición, basis 3×3 por filas y
escala. Las otras tres funciones proyectan un rayo o un par punto/normal.
Todos los inputs y resultados son valores separados; no hay arrays por parte,
cache, geometría retenida ni estado mutable compartido.

Este helper usa el contrato
[native-brush-physical-transforms.v1.md](native-brush-physical-transforms.v1.md).
No interpreta una matriz brush, no resuelve modelos/escenas, no selecciona
colliders y no habilita consultas World/worker. La extracción Engine
Matrix→Pose sigue separada: llama `MSVCR100!sqrtf`, y este port no la sustituye
por SQRTSS ni promete equivalencia CRT/MXCSR.

## Entradas y API

| Tipo/función | Contrato |
|---|---|
| `PhysicalPoseIEEE` | posición y quaternion XYZW explícitos de entidad; no incluye escala de entidad |
| `PhysicalPartPoseIEEE` | posición/quaternion/escala de parte runtime; posición y escala **ya incorporan** el factor de entidad |
| `PhysicalFrameIEEE` | posición, nueve f32 de basis por filas y escala de parte |
| `ComposePhysicalFrameIEEELab` | retorna quaternion compuesto y frame efectivo por valor |
| `PhysicalFrameRayToWorldIEEELab` | origen `P + S*(B*o)`, displacement `S*(B*d)` |
| `PhysicalFrameRayToLocalIEEELab` | origen `Bᵀ*(o-P)/S`, displacement `Bᵀ*d/S` |
| `PhysicalFrameContactToWorldIEEELab` | punto `P + S*(B*p)`, normal `B*n` |

Delta es desplazamiento; no se normaliza ni se convierte a longitud/dirección.
La normal de salida no recibe escala, corrección de signo por escala negativa,
inverse transpose ni renormalización. El par punto/normal no pretende ser un
contacto físico retail completo: no contiene distancia, feature, superficie,
identidad de parte o política de selección.

La proyección inversa reproduce la **transpuesta** del consumer, no calcula una
inversa general. Una basis explícita no ortogonal se acepta como input numérico;
ello no demuestra que el World original admitiría esa pose. Tampoco se exige
quaternion unitario, se corrige su longitud o se inventa una identidad para un
quaternion cero. Un quaternion cero puede producir basis identidad por la
fórmula observada, mientras su salida quaternion sigue siendo cero.

La escala de entidad no aparece como factor adicional en la API. Multiplicarla
otra vez duplicaría un factor que ya se incorporó a las partes por
AddGeometry/SetParams en el contrato nativo. El helper tampoco adapta parámetros
AddGeometry sin escalar: el caller debe suministrar la convención runtime
explícita y preservar su provenance.

## Grafo de operaciones que se porta

Módulo `cryphysics_dedicate.dll`, SHA-256
`b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`,
base `35000000`. Los VA se anclan a sus bytes PE; RVA = VA − base.

- `35022240` (RVA22240), 70 instrucciones/310 bytes: rota la posición de parte.
  Forma `u = q.xyz × v + q.w*v`, luego `c = q.xyz × u`, y cada componente
  retorna `(c_i + v_i) + c_i`. No se reemplaza por una matriz calculada aparte.
- `351ad3f3..351ad42a` suma la posición de entidad. El bloque
  `351ad437..351ad492`, dentro de `351ac640`, compone XYZW en SIMD f32 con
  las permutaciones, reducciones y signbit de W de la máscara original.
- `350247b0` (RVA247b0), 99 instrucciones/439 bytes: primero duplica XYZ en
  f32, convierte a f64, calcula productos/reducciones separados en f64 y
  proyecta nueve resultados a f32. No es una fórmula enteramente f32.
- `351c9ac7..351c9bf7` porta la proyección forward del frame opcional del rayo.
  `351c9c00..351c9d8e` porta la proyección transpuesta local. El recíproco
  conserva el bypass cuando escala es exactamente f32 1.
- `351cb427..351cb4dc` y `351cb642..351cb6c9` portan únicamente los bloques
  punto/normal del hit directo CTriMesh demostrado. No se porta el resto del
  caller, sus ramas, métricas, hints, grids o BVH.

El código fuerza redondeos separados f32/f64 mediante conversiones explícitas.
No usa FMA, una biblioteca de quaternion, una descomposición afín o una nueva
normalización. Un orden algebraicamente equivalente puede tener otros bits.

## Perfil finito y errores adicionales

Las cuatro funciones rechazan inputs NaN/Inf y cualquier intermedio no finito.
Son restricciones **adicionales de laboratorio**, no una simulación de los
validadores/configuración de CPhysicalEntity. Un error devuelve valor cero;
no se publica un resultado parcial como si fuera válido.

Escalas positivas, negativas y ±0 se conservan bit a bit al componer. Las
operaciones hacia world admiten escala cero; el punto se colapsa conforme al
grafo, pero sus operaciones anteriores todavía deben ser finitas. La proyección
local con cualquiera de los ceros retorna `ErrPhysicalFrameIEEEZeroScale` antes
de dividir. Un recíproco que desborda para una escala subnormal no cero retorna
el error de intermedio, no el de escala cero.

Las dos otras clases son `ErrPhysicalFrameIEEENonFiniteInput` y
`ErrPhysicalFrameIEEENonFiniteIntermediate`. Un valor finito no se transforma en
NaN por un gate inventado de determinante/ortogonalidad. Las comprobaciones no
sustituyen el validador nativo ni prueban su política de logs/rechazo.

Se modela RNE con subnormales graduales, como en el resto del laboratorio. No se
observó MXCSR del motor: no se afirma paridad universal con FTZ/DAZ, otros modos
de redondeo, traps o configuración runtime desconocida.

## Expectativas independientes y verificación

Dossier `artifacts/zonego/native-navigation/physical-frame-ieee/`.
`derive-physical-frame-vectors.py` interpreta instrucciones exportadas, con
aritmética racional exacta y RNE32/RNE64. No lee Go para producir expectativas,
no ejecuta DLL y no usa la fórmula Go como oráculo. Emula registros, memoria,
SHUFPS/UNPCKLPS, aritmética scalar/packed y conversiones de los bloques citados.

`instruction-blocks-pe.v1.json` verifica de nuevo los 415 puntos de instrucción,
1.948 bytes, y datos/strings exportados contra el PE original montado de sólo
lectura. Ambos helpers completos no tienen callees. Los tramos extraídos de
World/CTriMesh son sólo los bloques numéricos enumerados, no un cierre nuevo del
recorrido físico completo. No hubo nueva consulta Ghidra ni importación.

El corpus contiene 1.728 casos: 345 composiciones y 461 casos de cada una de las
tres proyecciones. Hay 1.430 éxitos, 122 errores de inversa con escala cero,
116 errores de intermedio y 60 errores de input. Incluye poses identidad,
quaternions cero/no unitarios, rotaciones, basis no ortogonales explícitas,
escalas negativas/cero/subnormales, cancelación, extremos y ceros con signo.

De las composiciones exitosas, 241 distinguen la basis mixta frente a una
versión enteramente f32. `audit-rounding-coverage.py` rederiva y coteja el corpus
sin modificarlo: encuentra 1.996 empates RNE32 (1.063 significandos inferiores
pares y 933 impares), y 15 empates RNE64 (11 pares y cuatro impares). Las salidas
contienen 578 words de −0 y 1.804 de +0. Son derivaciones de las instrucciones,
no capturas de ejecución de DLL.

## Pruebas y alcance

Las fuentes se congelaron a las 02:25:53 UTC del 2026-12-07. El runner usa el
contexto RAM de HEAD42 `d38fc023c59461c78dbcf3632cb97b8a7ecdb6b4` más exactamente
los dos overlays propios, 1.218.560 bytes/180 archivos. Conserva el commit real
observado al empaquetar, hashes de contexto y fuentes, y excluye cambios WIP de
otros frentes. No modifica Git ni el helper de empaquetado.

Go1.27.4 Linux/amd64, CPU2/RAM1GiB, sin red, filesystem de contenedor read-only,
fuentes RAM y GOCACHE existente compartido. Tests y vet sólo focalizados en esta
primitiva/paquete; no se repite la suite completa del módulo.

- Cuatro pruebas focalizadas PASS sin saltos; los 1.728 vectores coinciden en
  cada word de salida o clase de error.
- Casos explícitos de composición, escala ya incorporada, transpuesta distinta
  de inversa general, normal sin renormalizar, escala −0, recíproco desbordado y
  errores de intermedio incluso antes de multiplicar por cero PASS.
- Cero asignaciones por composición más las tres proyecciones en la fixture
  válida; lectura concurrente de los mismos valores e inputs sin mutación PASS.
- Vet PASS; fuzz5s PASS, 164.595 ejecuciones, motor5.099s. No es una prueba de
  paridad nativa universal ni una medición de ahorro de memoria/CPU de Zone.

Las próximas integraciones deben conservar la separación entre pose explícita,
extracción Engine CRT, selección de partes/materiales y recorrido World. Esta
primitiva no establece un vínculo automático Scene/Node/blob ni acepta un
collider sólo por tener una matriz y bounds archivados.
