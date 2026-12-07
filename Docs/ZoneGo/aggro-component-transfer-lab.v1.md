# Transferencia escalar de componentes de aggro — laboratorio RNE

Estado: primitiva pura de laboratorio. No recibe comandos, no conserva una tabla
de aggro y no ejecuta AI. La aplicación viva F3, World, combate y `ZoneLoaded`
siguen pendientes. No se presenta un journal como sustituto de esa aplicación.

## Fuente original y perfil numérico

Servidor AA10 `x2game-dev_dedicate.dll`, SHA256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`, base
`0x39000000`. Se implementa **únicamente** la secuencia escalar de
`NpcAggroTable::AddAggro`, VA `0x39321340`, en
`0x393213cf..0x393214ea`: conversión del stat, factor, tres deltas, sumas locales
y guard de input. No se implementa la función completa.

El contrato privado original está sellado en
`artifacts/zonego/aggro-contract-frontier/mutation-v4/validation.json`, SHA256
`4d5ed3a38aab3e5d79a325c01443bc0316dfccd34a9601e57602c2d5be6d6628`.
Los cuatro cuerpos suman894instrucciones/3.537B verificados contra PE. AddAggro
incluye sus tres rangos `.pdata` encadenados, no sólo su prefijo.

La constante de `0x3a0a7c28` es100f32, bits `0x42c80000`. El original usa
`ADDSS` y después **`DIVSS`**; no multiplica por una constante recíproca.
Esta API declara IEEE binary32 con redondeo al más cercano y empate a par
(RNE) en cada conversión/operación. **MXCSR nativo no está observado**: esto no
afirma equivalencia con su rounding/excepciones/FTZ/DAZ runtime. La función no
cambia el estado del FPU del caller.

## API y valores devueltos

```go
TransferComponentsRNELab(initial, input [3]uint32, stat int32) ComponentsRNELabResult
```

| Campo del resultado | Significado |
| --- | --- |
| `Words [3]uint32` | Initial más los deltas, módulo2^32 |
| `DeltaWords [3]uint32` |32bits bajos del delta truncado a int64 |
| `FactorBits uint32` | Bits f32 del factor tras ADD y DIV redondeados |
| `InputSumRaw uint32` | Suma módulo2^32 de los **inputs originales** |
| `PostprocessBranch bool` | Si InputSumRaw !=0; no ejecuta ese postproceso |

Todos los argumentos y resultados son valores. No hay slices, buffers,
punteros a tabla, mapas, caché o geometría retenida. No devuelve una admisión
`NativeEligibility` ni un estado de tabla: un resultado aritmético no certifica
un collider, NPC o capacidad AI. No importa los paquetes entity/worker/geometry.

## Operaciones y diferencias que se preservan

1. Convierte **stat signed32** a f32.
2. Suma100 en f32 y redondea; divide por100 en f32 y redondea otra vez.
3. Para cada input, en orden0/1/2, convierte su valor **unsigned32** a f32. El
   original zero-extiende a registro64 antes de CVTSI2SS;0x80000000 no es−2^31.
4. Multiplica por factor en f32 y redondea. Trunca hacia cero a **int64**, como
   CVTTSS2SI r64. Conserva sus32bits bajos y suma con wrap uint32 a Initial.
5. Evalúa el guard con la suma raw32 de **input**, no con Words o DeltaWords.

Las conversiones f32 explícitas impiden eliminar el redondeo entre operaciones.
No se sustituye por double, cálculo entero de porcentajes, conversión directa
a int32, saturación, clamp ni gate de stat/amount positivo.

Ejemplos comprobados bajo este perfil:

- stat0/input0xffffffff: el input redondea a4294967296f32; el delta int64 tiene
  esos bits de valor, pero sus32bits bajos son0. No equivale a copiar0xffffffff.
- Initial0xffffffff+delta1 da0, conservando wrap.
- stat−100 produce factor0. Input no cero puede seguir dando
  `PostprocessBranch=true` aunque los deltas sean0.
- Input `[0xffffffff,1,0]`, stat0, produce deltas `[0,1,0]`, pero su suma raw32
  es0 y `PostprocessBranch=false`. Los dos guards no son intercambiables.
- stat−200 da factor−1; stat−101 permite un factor fraccional negativo. La
  conversión posterior trunca hacia cero, no hace floor.

## Por qué no hay error numérico para estos dominios

Los tipos de entrada ya acotan los operandos: stat signed32, componentes u32.
La conversión de stat tiene magnitud ≤2^31; el numerador ADD100 es finito y
conservadoramente acotado por2^31+256. DIV100 redondeado tiene magnitud <2^25.
Un u32 convertido a f32 es finito y ≤2^32. Por monotonía del MUL redondeado,
el producto tiene magnitud **<2^57**, muy inferior a2^63. Por tanto siempre es
finito y su truncamiento a int64 está dentro de rango. Initial no participa en
operaciones flotantes. No hace falta un bool/error que oculte una conversión
fuera de rango; tampoco se fabrican resultados para NaN/Inf de otro contrato.

Este bound se distingue de validar el stat real de una unidad: el caller debe
obtenerlo con autoridad. No se inventa el significado/default de stat0x5a ni su
procedencia desde modelos o SQLite.

## Validación y reproducción

Dos Go propios congelados sobre HEAD52
`fac194c94b53b48c06d968aea6652b5c59ce792c`, con exactamente esos dos overlays
en un contexto RAM. No se incluyeron las fuentes WIP paralelas de Root.
Go1.27.4 Alpine pinneado, Docker Linux, CPU2/RAM1GiB, sin red, raíz RO,
CGO deshabilitado y cache compartida existente. No se compiló el módulo completo.

`artifacts/zonego/aggro-component-transfer-lab/run-focused.py` reproduce el pase
focal. El test de corpus requiere `ZONEGO_AGGRO_COMPONENT_VECTORS`; el wrapper
monta el archivo independiente original de mutation-v4, cuyo SHA esperado está
fijo en el test:
`bc8c0d8a6c3613474ed592881969ee5bacd4da011fd40a9ca5ba84a53f2d08b7`.
No se generan los esperados mediante la función Go. El productor Python usa
fracciones exactas y RNE por instrucción; son vectores **derivados**, no capturas
DLL ni medidas de una tabla runtime.

- Cuatro pruebas focales sin SKIP:7casos discriminadores,50vectores independientes
  bit a bit,70combinaciones de extremos para el bound, arrays separados,
  ocho lectores concurrentes y0asignaciones por llamada comprobada.
- `go vet ./internal/aggro`: PASS.
- `FuzzTransferComponentsRNELab`:197.840ejecuciones/5,030s, PASS; bounds,
  acumulación modular, permutación de componentes y guard raw-input.
- Benchmark ilustrativo:10,20ns/op,0B/op,0allocs/op en el contenedor registrado.
  No es benchmark de Zone, de cargas funcionales equivalentes ni ahorro de RAM.

Logs, tiempos UTC, fuentes antes/después y hashes están en
`artifacts/zonego/aggro-component-transfer-lab/validation.json`.

## Frontera del caller

No se ejecutan los gates originales state+0x75, unit no nulo o `0x3931dd40`,
la creación `0x3931f040`, score/threshold, actualización+0x3c, target/topFlags,
ZW, CastAction, propagación por source tags2/5/owner o fanout Hostile espacial.
`PostprocessBranch=true` tampoco llama a `0x3931d6f0/0x3931fce0/0x3931e240`.
Los efectos finales de retiro/clear, desbloqueo, sesión y generaciones siguen
siendo contratos distintos. No hay un llamador desde el worker o una tabla Go
de aggro en esta unidad; esas decisiones requieren cerrar y aceptar esos gates.
