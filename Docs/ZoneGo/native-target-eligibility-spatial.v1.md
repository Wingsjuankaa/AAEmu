# Elegibilidad nativa: helper espacial y caminos de muerte

Este cierre continúa el [predicado de selección](native-aggro-target-selection.v1.md).
Describe cuerpos locales del original y deja explícitas sus dependencias;
todavía no implementa percepción o selección de target en Go.

Fuente: `x2game-dev_dedicate.dll` AA10 r575, SHA256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `0x39000000`. Direcciones VA; RVA = VA menos base. El análisis comenzó
sobre HEAD63 y conserva ese contexto; la publicación posterior64 no se atribuye
como una ejecución nueva. Evidencia:
`artifacts/zonego/ai-target-eligibility-next-frontier/validation.json`, SHA256
`f8bfca597b6e1566fa5afb44b0c4a187af8718dcd62bdf9378503cd5c96c4b50`.

## Alcance comprobado

Son diez cuerpos seleccionados, 599 instrucciones y 2535 bytes, con cuatro
pares de exports idénticos y bytes contrastados contra el PE. Los fragmentos
`.pdata` enlazados e intersectados están cubiertos, incluidos los cinco del
helper principal. La hoja `39262580` no tiene entrada `.pdata`: se conserva
expresamente esa ausencia y su cuerpo seleccionado contiguo de 110 bytes.
No es un cierre transitivo de llamadas virtuales, evaluadores o callbacks.

| VA | Papel local | Bytes |
|---|---|---:|
| `392612b0` | Helper llamado por `39261710` | 771 |
| `39b19fe0` / `39b1a050` | Adaptadores de fórmula | 109 cada uno |
| `39ce6aa0` | Iteración de mínimo con salida por umbral | 134 |
| `39262580` | Búsqueda en estructura de enlaces | 110 |
| `3925b2c0` | Setter del byte `8592` | 130 |
| `3935c800` | Setter del byte `8006` | 41 |
| `3935d260` / `3935d490` / `3935d970` | Callers de estado | 544 / 265 / 322 |

## Helper y comparación espacial

El caller pasa A = miembro y B = unidad de la fila. A o B nulos devuelven falso;
IDs `A+8` y `B+8` iguales permiten el caso; un byte no cero en metadata+`96`,
obtenida por la virtual `B+78`, también lo permite. Estos atajos no demuestran
igualdad de vida, instancia o epoch. El resto sigue el camino espacial.

Dos proveedores virtuales entregan ternas f32 usadas en las restas espaciales,
y otra lectura entrega una tupla de cuatro componentes. Se calculan restas y productos f32
separados para una proyección. Según su signo se elige uno de los adaptadores;
un COMISS unordered toma la rama negativa si la ejecución continúa enmascarada.
No se demuestra un ABI quaternion ni que las lecturas formen un snapshot atómico.

Los adaptadores guardan tres parámetros signed32 convertidos a f32. Dos nacen
de bytes y el tercero de la búsqueda `39262580`. Según configuración, llaman al
evaluador `39d3b840` con índice 4 o 10, o despachan por un tipo signed32 del
objeto; fuera del rango 0..23 devuelven cero. Por tanto no son tablas estáticas
de rango: sus fórmulas y configuración aún necesitan cierre.

El getter `39258cc0(A, key=5e, R8D=0)` aporta un ajuste. Su EAX suma 100 como
entero de 32 bits con wrap **antes** de la conversión signed32 a f32; después
multiplica por la constante f32 raw `3c23d70a` y por la fórmula. No equivale al
factor key `3e` del cierre anterior, que convierte primero y usa ADDSS/DIVSS.
El significado y las unidades de key `5e` siguen abiertos.

`39ce6aa0` recorre entradas de stride 8, llama a `39d46490`, conserva el mínimo
desde FLT_MAX. En el caso ordenado, termina cuando ese mínimo es estrictamente
menor que el límite; la rama JC de salida también toma unordered si las
excepciones están enmascaradas. El JA final del caller rechaza unordered.
La lista vacía devuelve FLT_MAX; igualdad final rechaza. La métrica y el ABI del
callback no están cerrados: este flujo no prueba distancia euclídea, LOS o FOV.

## Flags: evidencia positiva y límites

`3925b2c0` escribe el byte `8592`, limpia `8593` cuando escribe cero y propaga
el cambio a dos subobjetos. `3935d490` contiene el literal original `unit dead`
y llama al setter con uno. `3935d970` invoca `OnUnitResurrect` y llama al setter
con cero. Ambos limpian también un bloque que incluye `7d57` y `7d58`, mediante
stores superpuestos de mayor tamaño.

Esto prueba participación en esos caminos de muerte y resurrección. No prueba
`8592` si y sólo si HP≤0: otro caller lo pone a uno bajo una condición distinta
cuyo significado no está resuelto. Tampoco demuestra equivalencia con H4 Dead
o con el cálculo de IsDead de World.

El setter `3935c800` escribe el byte `8006` y propaga por una virtual. No se ha
probado que sea Visible, NoFight o invulnerabilidad. El inventario sintáctico
conserva 172 candidatos para cuatro desplazamientos; no es un inventario completo
de productores. Que un filtro no encuentre un store byte exacto no demuestra
ausencia: los resets superpuestos anteriores muestran ese límite.

## Derivaciones y siguiente frontera

Hay 25 casos estáticos con Fraction/RNE: cinco de proyección, nueve del ajuste
entero key5e, cinco de atajos y seis del mínimo/umbral. No son capturas DLL ni
emulan las fórmulas o el callback desconocidos. Las DLL no se ejecutaron; los
índices originales se usaron de sólo lectura, sin copias completas.

Siguen abiertos el ABI de los proveedores, el evaluador de fórmulas y su
configuración, getter key5e, callback/métrica, nombres/productores de los flags
restantes y su correspondencia con World/H4. También permanecen los gaps de
colector, pivote y heap del cierre anterior. No se concede AI, percepción,
frescura de muestras, ZoneLoaded ni aceptación de coste de una Zone funcional.
