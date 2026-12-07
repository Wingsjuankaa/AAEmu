# Selección nativa de aggro y target: contrato parcial

Este documento cierra condiciones locales del servidor AA10 original; no habilita AI, target, percepción ni gameplay. Las [observaciones H4](actor-observation-lab.v1.md) aportan estado por vida: aceptar una muestra no elige target, no demuestra vigencia actual y no concede CanAttack/LOS. Los consumidores World actuales y sus desempates no se usan como autoridad del módulo nativo.

## Procedencia y cobertura

Fuente x64: `x2game-dev_dedicate.dll`, 24.235.008 bytes, SHA256 `8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`, base `0x39000000`. Todas las direcciones siguientes son VA; RVA = VA − base. Las unidades privadas U1/U2 se congelaron sobre HEAD62 `68e78782ffff58269c92e7f5f1bffb89bf9e7099`:

- **U1**, `artifacts/zonego/ai-target-native-frontier/validation.json`, SHA256 `b3328f30487f95e9f5a920f28f5bab78e692e9381eaef175a0ffbd7dfa48c1b8`: refresh/cancel, 534 instrucciones y 2.192 bytes.
- **U2**, `artifacts/zonego/ai-target-native-frontier/unit-next/validation.json`, SHA256 `43936516f7f966c26860cb2284bbd5ed77408b1d81c22e259b88085cf107b591`: caller/selección/escritura/orden parcial, 1.231 instrucciones y 4.858 bytes.
- **U3**, `artifacts/zonego/ai-target-native-frontier/unit-eligibility/validation.json`, SHA256 `01afc9b46bf01bf1022aed88025a04e2497dfe6d9521007fadd8e30b1b0a1a20`: predicado/factor/taunt, 87 instrucciones y 319 bytes, sobre HEAD63 `bec4770ef9ff5953aad48b94fb6f8491d83ef267`.

Las tres conservan contratos detallados, exports completos repetidos byteidénticos, verificación de instrucciones/rangos/strings contra el PE y auditoría de **todos** los fragmentos `.pdata` encadenados. El índice existente se montó sólo lectura en Linux Docker; CPU2/RAM3 GiB/MAXMEM2G. No hubo ejecución de DLL, Wine, importación/copia de índices ni cambio de runtime. Los vectores son derivaciones estáticas, no capturas DLL.

| Regla / VA (RVA) | Cuerpo completo, bytes | Unidad |
| --- | ---: | --- |
| Refresh `3931fd30` (`31fd30`) | 192 | U1 |
| Cancelación `393204b0` (`3204b0`) | 2.000 | U1 |
| Caller `3933b490` (`33b490`) | 116 | U2 |
| Escritor `3931f790` (`31f790`) | 634 | U2 |
| Selector `3931eb70` (`31eb70`) | 931 | U2 |
| Intercambio `393229b0` (`3229b0`) | 253 | U2 |
| Dispatcher del sufijo `39325100` (`325100`) | 322 | U2 |
| Inserción `39323f40` (`323f40`) | 880 | U2 |
| Partición `393234c0` (`3234c0`) | 1.722 | U2 |
| Predicado `39261710` (`261710`) | 78 | U3 |
| Factor `3931cf00` (`31cf00`) | 52 | U3 |
| TauntedBy `39320fe0` (`320fe0`) | 189 | U3 |

Ejemplos de instrucciones exactas de U2; sus archivos `verified-rule-anchors.v1.json` y `pe-function-extents.json` conservan el contexto completo:

| VA | Bytes PE | Instrucción |
| --- | --- | --- |
| `3933b4b5` | `48c1ef08` | `SHR RDI,0x8` |
| `3931ec60` | `443b4618` | `CMP R8D,dword ptr [RSI + 0x18]` |
| `3931ec7f` | `770c` | `JA 0x3931ec8d` |
| `3931f91f` | `41895c2460` | `MOV dword ptr [R12 + 0x60],EBX` |
| `3931f9e3` | `41c644247500` | `MOV byte ptr [R12 + 0x75],0x0` |

## Refresh, retirada y cadencia

`3931fd30` (U1) retorna si `state+0x75 != 0`; exige unidad y que `3931dd40` devuelva AL0. Busca fila por ID o llama al constructor `3931f040`. Compara el factor f32 devuelto por `3931cf00` con fila+0x10 mediante UCOMISS/JP/JZ: igualdad ordenada —incluidos +0/−0— suprime escritura y callbacks. Unordered sigue la ruta de cambio si las excepciones permiten continuar. Al cambiar, almacena el factor y llama `3931fce0` y `3931e240`. No selecciona ni escribe target+0x60.

`393204b0` (U1) recorre filas existentes. Resolver ID nulo o no hallar ningún miembro compartido que satisfaga `39261710` lleva a retirada mediante `3931ff80`. El colector `3931e2f0` sigue abierto; U3 cierra la forma booleana local de `39261710`, no los nombres/productores de sus flags ni el helper `392612b0`. No se renombran CanAttack/facción/percepción. Una rama llamada sleep por el log guarda componentes, los sustituye por raw0,0,1 y luego los restaura mediante sumas módulo32 cuando corresponde; también marca dirty y llama meter/post. No es una regla portable de buffs cerrada.

En su comprobación APS (`39320911..3932094d`), primero suma componentes como u32 con wrap, convierte a f32 y multiplica por factor+0x10. `age=u32(now-row+0x38)`; sólo si age>1000 divide por `f32(age)/1000f`, con DIVSS separados. Comparación finita estricta `threshold(state+0x70)>score` retira; igualdad retiene. El COMISS/JBE también retiene unordered si la ejecución continúa masked. No demuestra que la selección maximice APS.

Dos ramas opcionales añaden posición/edad. Una exige gates de template/config y edad>2000; compara Z con resultado de un proveedor virtual menos1f, cuyo significado no está cerrado. Otra exige gates/config y `state+0x10>0.1f`; retira por `distanceSquared>state+0x10` **y** edad>duration. Cvar selecciona anchors de grupo o unidad; duration es raw3000 sólo si su global es NULL. La fuente de cvars, unidades, proveedor y campo de distancia permanece abierta; no se declara suelo, LOS ni un radio nativo. Véase U1 para las ramas y defaults exactos.

El caller `3933b490` (U2) usa un wrapper distinto de state: sólo si byte `owner+0x70 != 0`, obtiene state de `owner+0x68`. Define `phase=low8(uintptr(owner)>>8)`. Con byte b del receptor global+0x11c llama cancel si `((b XOR phase)&7)==0`; relee receptor/b y llama `393211e0` seguido de `3931e570` si `((b XOR phase)&0x3f)==0`. Finalmente llama siempre al escritor dentro del gate activo. La fase deriva del **puntero**, no de ObjID. No están demostrados Hz, milisegundos, monotonía del contador ni «cada8/64 ticks» como unidad física.

## Primera fila, prioridad e histéresis

`3931eb70` sólo trabaja con al menos dos filas de64B (U2). Para cada componente u32 c0/c1/c2 y factor f32 en fila+0x10 ejecuta conversión a f32, MULSS y CVTTSS2SI i64 **por separado**. Suma los low32 truncados con wrap:

```
K = u32(low32(trunc_i64(f32(f32(c2)*factor)))
      + low32(trunc_i64(f32(f32(c1)*factor)))
      + low32(trunc_i64(f32(f32(c0)*factor))))
S = f32(K)
```

No equivale a multiplicar la suma primero ni al total signed de World. Las conversiones inválidas/MXCSR no forman un perfil portable universal aceptado.

La primera fila es incumbente. Desde la segunda, acepta al **primer** candidato que cumpla prioridad u32 candidata+0x18 mayor, o bien prioridad incumbente==0 y `f32(S(candidato)*candidate.field14_f32)>S(incumbente)`. La segunda condición no exige igualdad de prioridades. Prioridad positiva igual no cambia por score mayor; igualdad de score tampoco cambia. El predicado usa COMISS/JA, sin comparación de ObjID. El valor/procedencia de field14 sigue abierto. U3 cierra una escritura concreta de priority por TauntedBy; no todos sus productores ni una política global de prioridad.

Al aceptar, modifica el byte de flags con globals runtime, llama meter, intercambia los64B completos con `393229b0`, limpia el flag en la posición anterior y termina esta búsqueda. No busca el máximo global ni vuelve a comparar la nueva primera fila en esa fase. No se asumen callbacks puros o referencias estables frente a sus posibles efectos.

Después llama `39325100` **sólo sobre el sufijo** `[begin+64,end)`. Inserción (2..32 filas de sufijo) y predicados de partición comparan K como entero u32 descendente, sin priority, field14 ni desempate por ID en esos cuerpos. La inserción desplaza sólo con desigualdad estricta. K distintos pueden empatar al convertirse a S f32 para elección; el sufijo sí puede distinguirlos. No se afirma estabilidad universal: movimientos/pivote y fallback heap siguen abiertos.

## Trackers, dirty y escritura de target

Después del orden parcial se buscan T0/T1/T2: primera fila con bit literal1/2/4 en LOW BYTE+0x0c, o begin si no hay ninguna. Se recogen las tres referencias antes de modificar flags; no se reconstruyen desde los IDs guardados.

| Fase de scan, primer éxito | Desigualdad estricta f32 | ID escrito |
| --- | --- | --- |
| c1 (+4) | candidate.c1 > f32(T1.c1 × constante) | state+0x68 |
| c2 (+8) | candidate.c2 > f32(T2.c2 × constante) | state+0x6c |
| c0 (+0) | f32(candidate.c0 × candidate.field14) > T0.c0 | state+0x64 |

Cada u32 se convierte a f32 antes de operar. Constante raw `0x3f8ccccd` = f32 1.100000023841858; no decimal real1.1. Sin éxito no se escribe el ID. Set/clear usan globals `3a5177f1/f2/f3`, no sus valores asumidos; los bits literales del buscador son un hecho separado. Hay callbacks meter para candidato y tracker.

El escritor `3931f790` (U2) usa el sentinel mutable `DAT_3a6062a8`, sin fijarlo a0. Si el vector no está vacío y dirty+0x74 está activo, llama selector y limpia dirty; toma el ID de **la primera fila**, incluso si no seleccionó. Con vector vacío esa rama no limpia dirty. Sólo si cambia frente a state+0x60, almacena el nuevo ID y notifica miembros mediante `3933ba80`, después del store. Hay una rama adicional de sentinel/template para log y packet; no se declara formato/entrega cliente desde su nombre. Finalmente limpia `state+0x75=0` en todos los retornos normales, incluso target sin cambios/vector vacío. Con0/1 filas no se recalculan los trackers del selector.

## Elegibilidad inmediata y origen del factor/prioridad

U3 cierra tres cuerpos pequeños completos; TauntedBy requiere incluir sus tres fragmentos `.pdata`. Sus exports repetidos son byteidénticos, SHA256 `fee81cc76cca88bb7a3695080981e1f100c9286a536a3a5c22f0ed05e1d5f856`, con las87 instrucciones/319 bytes cotejados contra el PE. No añade ejecución nativa ni una aceptación de AI.

**Predicado39261710.** Para la unidad de fila resuelta por Cancel, exige en este orden: byte+0x8592==0; si byte+0x7d58!=0, que `392612b0(other,unit)` devuelva AL distinto de0; byte+0x7d57==0; y byte+0x8006==0. Invierte los argumentos al llamar al helper. Con B=0 ni lo llama. La forma booleana local es `!A && (!B || helper(other,unit)) && !C && !D`, preservando cortocircuitos. El caller requiere algún miembro que pase: lista vacía o todos falsos llevan a retirada, además del caso resolver NULL ya cerrado en U1.

Estos son offsets raw, **sin** nombres probados NoFight/Stealth/IsVisible/dead. El cuerpo no lee directamente los campos H4, pero eso tampoco demuestra independencia de sus productores. Siguen abiertos392612b0, los writers de los cuatro bytes y el colector de miembros. Bytes: `39261716:80b99285000000` (A), `3926173c:e86ffbffff` (helper), `39261755:0f94c0` (SETZ del último gate).

**Factor3931cf00.** Llama `39258cc0` con receiver `*(*(state+8)+8)`, key0x3e y R8D=0. No es el argumento unit de la fila recibido por UpdateAggro. Interpreta EAX como signed32 mediante MOVD/CVTDQ2PS, luego ADDSS100f y DIVSS100f separados:

```
q = f32(s32(getter_EAX))
factor = f32(f32(q + 100f) / 100f)
```

El100f es raw0x42c80000 en VA3a0a7c28. Anclas `3931cf1c:0f5bc0` (conversión signed), `3931cf1f` (ADDSS), `3931cf27` (DIVSS). No hay clamp ni gate de positividad: entradas explícitas−200/−100/0/100 producen−1/0/1/2 en el perfil RNE derivado. Esto cierra el origen numérico inmediato del factor+10, no el significado/unidades de key0x3e ni su equivalencia con AggroMul World. Getter39258cc0 y argumento0 necesitan su propio cierre.

**TauntedBy39320fe0.** El nombre está respaldado por el string original completo de NpcAggroTable. Si state+0x75 está activo retorna; unitNULL toma log de error. Busca fila por ID o usa3931f040 con sus gates y efectos previos. Si obtiene fila, llama al proveedor global+0x28 virtual+0x20 con EDX0, la misma expresión de contador raw observada en U1. Almacena EAX en fila+0x18 (`39321071:894318`) y dirty+0x74=1 (`39321074:c6477401`). Si el byte del tercer argumento era no cero, después llama `3931fe00` (CopyTopAggro, abierto).

La prioridad comparada como u32 puede por tanto nacer de ese contador, no de un nivel/enum taunt fijo. Aquí no se exige que el nuevo valor supere al anterior. Sin unidades/monotonía/wrap demostrados, rawFFFFFFFF→0 no significa «más nuevo gana» en una comparación unsigned. Prioridad positiva igual conserva incumbente frente al camino de score; raw0 mantiene la otra ruta ya descrita. El CopyTop opcional y el lead CancelTauntedBy3931f710 siguen sin demostrar sus cambios de componentes/prioridad.

## Fronteras e integración

U1 conserva12 y U2 veinte vectores de control derivados de instrucciones; U3 añade45 casos estáticos:32 de cortocircuitos,10 de factor signed con Fraction/RNE por operación y3 de prioridad mayor/igual/wrap. U2 limita su aritmética de ejemplo a finitos, conversiones i64 válidas y redondeos f32 RNE explícitos. No prueban MXCSR runtime ni son capturas DLL o aceptación de un selector Go.

Quedan endpoints concretos: movimiento `39322e10`, pivote `39322f70`, heap `39323c50/39324520→39323130`; helper de elegibilidad `392612b0` y colector `3931e2f0`; getter `39258cc0` (key3e/R8=0), factor `3931d6f0`, otros writers de priority, `3931fe00/3931f710`, globals/flags/cvars; return `393211e0/3931e570`, callback `3933ba80` y packet helpers. Tampoco se ha cerrado el mapeo entre estos componentes u32/orden histórico/flags y los facts signed canónicos World, ni las unidades/cadencia de sus contadores.

Por ello no se publica «maxTotal global», desempate ObjID, política de percepción o equivalente World. Una futura política Lab debe declarar su propio orden, vigencia y commit condicional. H4 conserva muestras por vida sin sustituir esas decisiones; este documento sólo registra evidencia nativa parcial.
