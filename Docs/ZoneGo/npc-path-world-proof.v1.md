# NPC reales: navegación, terreno y observación World

Fecha local: 2026-12-05. Perfil `world-npc-path-lab-v1`, Linux/Docker privado.
ZG-006/007 siguen en progreso: no es un sustituto funcional de la Zone nativa.

## Escena y clausura de datos

Dos placements point existentes de la Zone 179: spawners 100200/90653, templates
8172/11974. No se usan vértices del navmesh como placements inventados.
El archivo `.g` conserva SHA-256
`e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf`.
El `world.xml` retail confirma origen `(14,13)` celdas, es decir `(14336,13312)` m;
hash `83b94752055ff1750a3af8cb49fd5c57a5ac0afca8a82c419655904e6665005b`.

El bloque que cubre estos placements es `paths/061_058`, distinto del primer
spike `061_060`. Se reutiliza extracción selectiva read-only del paquete original:

| Input | Bytes | SHA-256 |
| --- | ---: | --- |
| 061_058/netmission0.bai | 301.856 | `a7c645b249fc4ed637923cbe2c79cc21d0026e257ef6590c301bb9e7aff44fca` |
| 061_058/vertsmission0.bai | 23.528 | `85fed777559c5481bfb02ac6119dfe3f4cd5f23246325d807305862a73f8e2a6` |
| cells/015_014/client/terrain/heightmap.dat | 496.486 | `a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5` |

Se conservan los 1.547 nodos y 4.750 enlaces originales para comparar todos los
campos con C#. El perfil de rutas valida 1.442 caras triangulares, 735 vértices
y 4.300 enlaces dirigidos entre caras. Informa 105 nodos tipo 4 y 450 enlaces
que los tocan, cuyo tránsito queda sin implementar. No se les inventa una cara
degenerada ni se afirma que el mapa completo sea transitable.
El constructor estricto del primer perfil sigue rechazando grafos mixtos;
la proyección triangular es una elección nueva y explícita de laboratorio.

El heightmap tiene 341 registros y 230.384 muestras originales. Incluye diez
rejillas de 5×5, además de 0/9/17/33; se amplía el lector únicamente después de
observar ese layout. El probe C# captura las muestras antes del upscale y las
compara completas con las que realmente cargó el worker Go.

La proyección `movement-v1` añade **otro buffer compartido**, sin duplicar el
catálogo ambiental: `models` (3.080 filas), `actor_models` (1.707) y `game_stances`
(15.363). Conserva todas sus columnas y nulls. Son 5.039.255 bytes, hash
`ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61`.
El pack ambiental de cinco tablas mantiene su hash anterior.

Se resuelve `npcs.model_id → models.sub_id → actor_models`, exigiendo tipo
`ActorModel`, locomoción terrestre y la stance solicitada. Faltas, nulls,
booleanos desconocidos, Prefab, modelos voladores/nadadores y stances duplicadas
fallan sin asignar una velocidad por defecto. Para estos dos NPC se obtiene:

| Template | Modelo/actor | Radio efectivo | Altura efectiva | Velocidad de marcha |
| --- | --- | ---: | ---: | ---: |
| 8172 | 10 / 1 | 0,5775 m | 1,575 m | 1,8 m/s |
| 11974 | 11 / 2 | 0,55 m | 1,5 m | 1,8 m/s |

Radio/altura multiplicados por la escala World son política explícita Go; la
altura libre aún no se resuelve. La velocidad usa `min(walk,max_speed)` de la
stance relajada, sin escalarla. No se confunden estos datos con prueba de física
o animación nativa.

## Movimiento y propiedad

World crea los IDs y devuelve la posición inicial. Sólo entonces Go planifica
la ruta; el harness observa la pose inicial antes de liberar una barrera de nonce.
Las metas, 4 m al este de cada placement, son input de laboratorio, no AI nativa.
Las rutas conservadoras por centros/portales recorren aproximadamente 16,001 y
12,388 m. No se presentan como rutas mínimas ni como un comportamiento aceptado.

El contexto resta el origen del bloque para navegar y el de la celda para
consultar terreno. No suma otra vez el origen de la Zone a snapshots world-on-wire.
La política de altura conserva el desfase inicial entre World y la superficie
fuente, y sigue sus variaciones posteriores. No permite un salto inicial para
ocultar diferencias de suelo; rechaza un desfase inicial mayor de 2 m.
No reproduce el snap de C#, colisión de modelos ni suelo nativo.

Un ticker de sesión avanza todos los actores con tiempo lógico fijo. Cada actor
recorre como máximo `walkSpeed * dt`, llega, emite una única parada con la última
orientación y deja de producir stands. Cambiarlo a vuelo desde World rechaza el
siguiente paso terrestre. Los recursos y el snapshot original permanecen bajo
autoridad World; sólo se actualiza la pose local. Se validan todos los movimientos
y frames antes de publicar el avance del tick. Al retirar el actor se libera
también su ruta.

La magnitud wire 4000, flags de marcha y delta 63 proceden del productor C#
`Units/Route/Simulation.cs`; siguen siendo parámetros de laboratorio. No se
infiere de ahí una escala física o semántica nativa completa. El heading usa la
conversión de 128 pasos con redondeo; tests cubren los cuatro ejes. La posición
wire conserva su cuantización de 8/4096 m en XY.

## Evidencia, ejecución y límites

```powershell
# Recompila el pack de movimiento y los probes C#, y ejecuta el World privado:
python -B Scripts/RunAa10ZoneGoPathProof.py
# Fixtures, tests/vet, nueve fuzzers, smoke y regresión del movimiento anterior:
./Scripts/Test-Aa10ZoneGo.ps1 -WithNpcPath -WithNpcMotion -WithRetailNavigation
```

Requiere el World privado preparado con su API de observación y los inputs
selectivos indicados, como los demás perfiles de este checkout. No inicia Login,
clientes Windows ni ZoneHost. No toca el lifecycle de los servicios normales.
El worker es estático, no root, read-only, sin capabilities ni puertos publicados,
con límite de 128 MiB. Los inputs se montan read-only.

La API confirma posiciones finales y Z previstas, parada, HP/MP conservados,
retirada anterior a la desconexión y contador global de mirrors igual al inicial.
La primera ejecución real emitió 158 muestras de movimiento y dos paradas.
Los manifests registran imágenes y hashes completos de las lecturas C#/Go.
Los artefactos reemplazables quedan en `artifacts/zonego/path-movement`.

Las regresiones sintéticas cubren rechazo de modelos inválidos, límites de
velocidad con cuantización wire separada, replay determinista, seguimiento de
una superficie analítica, orientación al parar, consultas publicadas sin alias
mutable, retirada y error de un actor sin mover parcialmente a otro.

Comparación selectiva AA8: commit `96a21119e1926e69648f000f2e9f1436788ede51`;
`AI/v2/Behaviors/Common/FollowPathBehavior.cs` está vacío y `Tasks/UnitMove/UnitMove.cs`
tiene el cuerpo desactivado. Se clasifican como `structural_candidate`, sin
implementación reutilizable. El padre AA10 exacto sigue en
`78533663d9ca93dc4aa610c088359312f91f4293`, sin actualización nueva.

Quedan pendientes nodos no triangulares, unión entre bloques, optimizar rutas y
memoria temporal, colisión estática/dinámica, pendientes y altura libre, capturas
nativas, selección autónoma de objetivos y población/activación completas.
Los límites de 64/128 MiB de probes/workers no son memoria equivalente de una Zone.
**No hay todavía medición de ahorro con capacidades y población equivalentes**;
no se emite `ZoneLoaded` ni se habilitan jugadores.
