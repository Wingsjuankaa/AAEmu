# Terreno compacto: muestras fuente y consultas locales

Perfil experimental v24/node5, probado con un asset real pequeño de la Zone 179.
No anuncia capacidades de colisión ni equivalencia de alturas con el motor nativo.

El [perfil posterior de rutas](npc-path-world-proof.v1.md) añade la celda 015_014:
230.384 muestras originales contrastadas con C#, incluidas diez rejillas 5×5,
y seguimiento experimental del relieve observado en World.

## Input y referencia

Extracción sparse existente del paquete del Zone server r575:
`game/worlds/main_world/cells/015_015/client/terrain/heightmap.dat`.
Tamaño 579.533 bytes; SHA-256
`daf456703b00c0f774de5cf4cd28291358b2429dafa2b4991cedf2eae19ea803`.
El original permanece montado read-only, sin volver a copiar el cliente.

El header observado tiene versión 24, chunkSize igual al archivo, mapUnits 4096,
unitMeters 2, sectorMeters 64, tableSectors 128, Z ratio 0,0625 y océano 100.
Después de 128 bytes no interpretados hay 341 registros NodeCell v5:
85 nodos internos sin muestras, 248 rejillas 33x33, seis 17x17 y dos 9x9.
Son 271.968 muestras UInt16 originales. No se trata de una matriz plana 4096x4096.

Layout de cada nodo: cuatro bytes de versión/flags, AABB con seis float32,
byte HasHoles, float32 offset/range, int32 size y extraCount, size² UInt16,
56 bytes de cola y extraCount bytes adicionales. Se preservan todos los bytes
en el buffer; los campos desconocidos no se interpretan como física.

Go exige hash, límite 64 MiB, versión/endianness observadas, dimensiones conocidas,
conteos y tamaños acotados, floats finitos y escalas válidas antes de exponer datos.
Offsets de nodos compactos sustituyen arrays de alturas por nodo. Los accesores
devuelven valores y no publican el buffer mutable.

El probe C# enlaza los tres fuentes reales Hmap/NodeCell/AABB. Una subclase de
BinaryReader intercepta ReadUInt16 y conserva las muestras **antes** de que el
lector existente las recalcule o amplíe. Se compara la proyección de todos los
campos conocidos y todas las muestras originales, no sólo puntos seleccionados.
Hash canónico coincidente C# y Go:
`4e3dd867875a331e49cdffbbe826b703bfa87d4d4f9590f9a633e0dbebd15d2b`.
El hash original protege además header y colas no incluidos en esa proyección.

## Política experimental de consulta

TerrainSurface valida 256 hojas de 64x64 m sin huecos ni solapamientos y crea un
índice fijo de 1.024 bytes. Las consultas reciben coordenadas **locales a la celda**
en [0,1024). El bbox interno del archivo empieza en (1024,3072); ese origen de
bloque no se confunde con el origen mundial de la celda 015_015.

Se consulta la rejilla original: posición de muestra según size-1, valor escalar
`offset + (raw & 0xfff0) * range` e interpolación bilineal. El nibble bajo se
devuelve como metadata de los cuatro puntos, sin inventar material o semántica
de agujeros. Un nodo HasHoles distinto de cero devuelve consulta no soportada,
sin fabricar suelo. Fuera de cobertura o coordenadas no finitas también falla.
No incluye edificios, puentes, agua, objetos dinámicos ni malla de colisión.

El C# actual aplica una cuantización adicional de 5 cm y amplía rejillas pequeñas.
Su UpScale calcula vecinos con división por nSize, que repite los primeros cuatro
puntos, y mantiene nSize pese a reemplazar el array por 33x33. Go no adopta esa
transformación defectuosa: mantiene la resolución fuente y consulta directamente.
Esto es una política de laboratorio explícita, **no un cambio desplegado de
gameplay**. Las alturas finales de movimiento deben contrastarse con el nativo
y decidir tolerancia/aceptación antes de habilitar entidades.

## Verificación y coste observado

Tests sintéticos analíticos verifican interpolación en 9/17/33, puntos lejanos,
metadata, límites, agujeros desconocidos, cobertura y duplicados; las consultas
no asignan memoria. Negativos y fuzzing rechazan truncados, versiones, tamaños,
overflows y floats inválidos. Go tests/vet y el fuzzer pasan en Docker Linux.

Un inspector scratch/UID 65532 con 64 MiB, sin red y read-only completó 100.000
consultas usando 16 contextos que comparten una superficie. El buffer más el
índice de registros ocupa 581.581 bytes; la tabla espacial suma 1.024 bytes una
sola vez. Es una medición de estas estructuras pequeñas, no del consumo de una
Zone completa. No demuestra aún ahorro funcional frente a los 1,5 GB nativos.

```powershell
python -B Scripts/RunAa10ZoneGoTerrainProof.py
# O incluirlo en la validación conjunta:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailTerrain -WithWorldIntegration
```

Los artefactos latest están en `artifacts/zonego/terrain`: ambos probes, log y
resumen. Compiladores y ejecutables corren en contenedores; sólo se enlazan tres
fuentes C#, sin copiar assemblies o runtimes completos. El siguiente paso es
cerrar coordenadas mundiales y tránsito, e integrar spawns/movimiento con las
fronteras de autoridad World/Game antes de realizar el A/B de memoria funcional.
