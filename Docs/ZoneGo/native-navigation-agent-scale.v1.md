# Escalar del transform leído por el agente de navegación

Estado: cerrados el receiver, almacenamiento, semilla de construcción y reglas
de actualización del escalar. Es un valor cacheado del transform de la entidad,
con historial y composición; **no equivale por contrato a `npcs.scale`**.
No se declara resuelto el valor de una instancia real desde el catálogo estático.

## Autoridad y método

| Módulo original dedicado | Bytes | Base | SHA-256 |
| --- | ---: | --- | --- |
| x2game-dev_dedicate.dll | 24235008 | 39000000 | 8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a |
| cryentitysystem_dedicate.dll | 1051136 | 32000000 | eadc46ff915dca687700aa15d7f3aa4892954336da5d65cb523918288ea3e413 |
| cryaction_dedicate.dll | 3268096 | 30500000 | a676fb8c6355f8225cde0590501ad169fc275c62170b15e29b0dffce2b27c05b |

Se reutilizó únicamente el índice servidor `AA10ZoneServer` read-only, con
helper Java congelado SHA `16ba11f9caabce20946ed1c62021d97cae0db3e567b408eb9991f52a177d4664`.
EntitySystem y CryAction se leyeron como PE y con GNU objdump Linux; no se
crearon/importaron índices. No se ejecutó ninguna DLL ni se cambió runtime.

`agent-scale/instructions-verified.json` coteja cada instrucción de nueve
rangos: 889 instrucciones y 4015 bytes. Ocho tienen cierre de branches directos;
el rango de inicialización de CGameObject conserva explícitas sus continuaciones
externas y sólo se usa para su escritura inicial del puntero. Los demás windows
exploratorios no se presentan como cuerpos completos. `.pdata` se usa como
evidencia de unwind, no como garantía automática de función semántica completa.

Los documentos `native-navigation-agent-properties.v1.md` y
`native-navigation-agent-producer.v1.md` permanecen congelados como predecesores.
Este documento cierra la dependencia que ambos dejaban en virtual+0xc8.

## Receiver y cadena exacta

`ActorUnitModel` vtable `39fc4168`, slot+0x4e8, ejecuta `392656a0`:

```text
MOV RAX,[model+0x2e0]
MOV RCX,[RAX+0x18]
MOV RAX,[RCX]
CALL [RAX+0xc8]  ; RDX conserva el buffer de salida
```

La identidad del objeto intermedio y su binding se cerraron así:

| Arista | Evidencia original |
| --- | --- |
| modelo+0x2e0 inicialmente nulo | constructor ActorUnitModel `3928ccc0`, escritura `3928cd5d` |
| modelo+0x2e0 recibe actor obtenido por EntityId | `ActorUnitModel::Init`, función canónica `39277d00`, consultada también desde chunk `39277e13`; obtiene actor del sistema tras crear entidad y lo almacena en +0x2e0 |
| CActor instala su vtable y deja +0x18 nulo | constructor real `392e6bc0`; `392e6230` resultó destructor y no se usa como fuente de defaults |
| CActor+0x18 recibe la entidad de su game object | `392e16b0`: `392e16d0..392e16d4` copia argumentoIGameObject+0x18 a actor+0x18; también copia ID y guarda el game object |
| IGameObject es una vista +0x08 de CGameObject | RTTI CryAction: CGameObject : IEntityProxy@0, IGameObject@8; vtables `3074d218` y `3074d0a8` |
| su campo +0x18 es CGameObject completo+0x20 | constructor `305e1d80` instala ambas tablas y deja completo+0x20 nulo; inicializador `305e2900`, `305e2913`, guarda la entidad recibida en completo+0x20, y obtiene su ID por virtual+0 |
| el receiver de +0xc8 es la entidad | CEntity : ICryEntity@0, vtable `320cd998`, slot+0xc8=`3200dd10`; constructor `32013b30` instala esa tabla |

El primer slot de CActor que llama `392e16b0` es inicialización; no se le
atribuye destructor a partir de su posición. El thunk `392d4e80`, slot+0x08,
realiza otra delegación y no se usa para inventar el binding. La conexión anterior
proviene de escrituras concretas y de los offsets RTTI, no de nombres de SDK.

## Campo leído y semilla de construcción

`3200dd10..3200dd63` carga `data = [entity+0xd0]`, copia ocho dwords
`data+0x78..+0x94` a salida+0..+28 y retorna el buffer. Es copia de bits;
el escalar que llega a AI es exactamente:

```text
effectiveScalarBits = uint32_at(pointer_at(entity+0xd0) + 0x94)
```

No carga en ese getter el campo local entity+0x50 ni ninguna tabla de NPC.
El buffer corresponde a cuatro componentes de orientación, tres de posición
y un escalar; los writers y su composición matricial fijan esos roles.

El constructor `32013b30` reserva 0xac bytes para data. Su entrada de spawn
aporta orientación en +0x44..+0x50 y tres componentes de escala en
+0x54/+0x58/+0x5c, copiados a entity+0x50/+0x54/+0x58.
`32013d03..32013d3a` usa **la primera componente local entity+0x50** para
sembrar data+0x94. La copia inicial de orientación y posición está en el mismo
tramo. Esto no calcula la norma de los tres ejes ni su media.

`ActorUnitModel::Init` rellena esas tres componentes de spawn con el mismo
f32 de su argumento de transform+28. Es un argumento explícito del caller;
el método no lo sustituye por `npcs.scale`. Otro campo de spawn recibe un
valor limitado para cierto tipo numérico de unidad, pero no se confunde con
las tres componentes que lee este constructor.

La semilla se escribe **antes de callbacks de clase/proxy** en el constructor
de entidad. Sus llamadas posteriores no se omiten para afirmar que el valor
sembrado sea necesariamente el observado al registrar AI. Los constructores
de modelo, actor y game object dejan punteros sin binding; no definen un
escalar universal de NPC igual a 1, 0.25 u otro default.

## Mutación local y recomputación del cache

La entrada virtual CEntity+0x118 es `320101e0`. Compara cada componente
solicitada con entity+0x50/+0x54/+0x58 mediante resta f32, máscara absoluta
`7fffffff` y umbral f32 `38d1b717` (`0.00009999999747378752`). Para entradas
finitas, si ninguna diferencia supera el umbral, conserva los tres valores.
Si alguna lo supera, copia los tres componentes, incorpora flag 8 y llama
virtual+0x368, target `32013100`. La entrada +0x108 (`32012b40`) cambia
orientación y también llama +0x368, con su propio test y flag 4.

`32013100..32013745` recompone el transform y su cache. En lo pertinente al
escalar:

1. Obtiene una matriz local por `32012f50`, escribe la matriz cacheada y toma
   inicialmente `candidateScalar = entity+0x50` (`320131f8`).
2. Si entity+0x60 es nulo, usa ese candidato directo. Si la estructura de
   vínculos existe, inspecciona su parent+0x20 y el flag entity+0x10 `0x80000`;
   la rama habilitada compone la matriz con el parent. También notifica los
   elementos de su lista y llama `32016670` para derivar el transform de esa
   matriz. La mera existencia de la estructura, incluso sin parent efectivo,
   conduce a esa conversión; no basta preguntar si hay parent.
3. Lee el cache anterior mediante su propio virtual+0xc8. Para valores finitos
   calcula `abs(f32(oldScalar-candidateScalar))` usando ANDPS con `7fffffff`.
   `32013669..3201366c` hace COMISS/JBE frente al mismo umbral `38d1b717`.
4. Si la diferencia es menor o igual, conserva los **bits anteriores** del
   buffer; si es mayor, escribe el candidato y añade flag 8. Finalmente
   `320136dc..320136e2` escribe ese valor conservado/elegido en data+0x94.

Así, el campo leído por AI es **dependiente del historial**. Recalcularlo siempre
desde la escala local cambia el comportamiento para variaciones pequeñas y
puede cambiar signos de cero que el original conserva. La misma recomputación
se propaga a hijos mediante virtual+0x368; no es un campo derivado únicamente
del modelo estático.

Hay código de copia a data+0x94 en el leaf exploratorio `32010fc0`, pero el
escaneo acotado no encontró puntero virtual ni call directo a esa entrada.
No se presenta como writer runtime alcanzable ni como bypass probado del
umbral. Tampoco las 72 coincidencias crudas del desplazamiento 0x94 se llaman
72 writers: muchas corresponden a otros objetos, stack u operandos.

## Conversión matricial y dependencia del CRT

El helper `32016670..3201692c` escribe salida+28 en `3201675c`.
Sean los elementos 3×3 de la matriz a,b,c / d,e,f / g,h,i, en offsets
0,4,8 / 0x10,0x14,0x18 / 0x20,0x24,0x28. El orden de instrucciones f32 es:

```text
t0 = f32(f32(a*e)*i)
t1 = f32(f32(b*f)*g)
t2 = f32(f32(c*d)*h)
t3 = f32(f32(c*e)*g)
t4 = f32(f32(a*f)*h)
t5 = f32(f32(d*b)*i)
det = f32(f32(f32(f32(f32(t0+t1)+t2)-t3)-t4)-t5)
candidateScalar = MSVCR100.powf(det, float32_bits(0x3eaaaaab))
```

El exponente es `0.3333333432674408`, no 1/3 exacto. El thunk `320c97dc`
salta por IAT `320cc240`, cuyo descriptor original importa **MSVCR100.dll,
powf**. La función no vuelve a escribir el escalar tras esa llamada; continúa
calculando orientación en otros campos. No se sustituye por cbrt, producto de
escalas, norma de un eje ni `math.Pow` con una promesa de bits iguales.

La identidad y ABI de esa importación están cerradas, pero el valor concreto
que devolvería el CRT para cada entrada no se capturó ni se ejecutó. Sus
redondeos, casos negativos/singulares y excepciones no se inventan desde una
biblioteca distinta. MXCSR, FTZ/DAZ y modo de excepciones en runtime tampoco
se observaron. Las afirmaciones de comparación/umbral anteriores se limitan
a valores finitos bajo el perfil IEEE descrito; no se amplían a NaN o señales.

## Consecuencia para un NPC y el futuro compilador

El escalar necesario para la receta de siete floats es el **cache efectivo
leído en ese instante**, no una columna estática equivalente. El catálogo
`npcs.scale` puede ser insumo de capas anteriores, pero la arista hasta el
argumento transform+28 de esta instancia no se cerró en este dossier. No se
deduce una captura de NPC real a partir de una coincidencia numérica.

Para una reconstrucción futura hay que proporcionar ese cache archivado o
reproducir la semilla, actualizaciones locales, estructura/flags de vínculos,
matrices, callbacks y umbral con su historial. La ruta que invoca powf necesita
un perfil de compatibilidad adicional antes de reclamar paridad nativa.
Geometría de stance y campo de escala son fuentes distintas: cambiar la
stance seleccionada por la receta no demuestra que mutara este cache. No se
auditó exhaustivamente qué eventos de gameplay invocan todos los mutadores.

`tolerance-vectors.json` conserva diez proyecciones finitas propuestas por
análisis para menor/igual/mayor al umbral, un ULP a 1 y empates de ceros. No son
capturas de DLL, pruebas de una instancia retail ni aceptación de navegación.
No se activan waypoint, colliders ni asociación de áreas desde este cierre.
