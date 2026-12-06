# Consultas de navegación triangular en Linux

Fecha local: 2026-12-05. ZG-006 y ZG-007 continúan en progreso.
Perfil experimental `triangle-navigation-lab-v1`, sin conexión a World.

## Evidencia y formato

Se reutilizan dos archivos de la extracción selectiva existente, sin copiar el
cliente ni volver a extraer el paquete de 69 GB:

| Archivo de `main_world/paths/061_060` | Bytes | SHA-256 |
| --- | ---: | --- |
| netmission0.bai | 14.308 | `5368fe01d67ca96639ccc4ab3e3e5615a36c0238baea7655d54a307afbf1a5cf` |
| vertsmission0.bai | 1.544 | `b17991a5be61e9b4f04f09358363477746a5bccb8bfae8ccb8f5fe04763799bc` |

El lector v2 de vértices conserva posición, dirección, radio aproximado y los
cuatro bytes finales de cada registro de 32 bytes. Se cotejan todos los registros
con `VertexMissionReader` de C# compilado por enlace en Linux. Su proyección
canónica coincide con Go y con el hash de este archivo. La proyección completa
de NetMission coincide también: `3b1e5b43c945ba964b5ff930f3bd08a111a8bfbbb64ee4d28fb0bf276f5aa758`.
Se conservan los bytes de flags originales; la conversión `==1` de los booleanos
de C# sólo se aplica a su proyección de comparación.

Los 78 nodos de este bloque tienen tipo numérico 2 y tres índices válidos en los
48 vértices. Sus triángulos no degeneran y contienen la posición XY de su nodo.
Cada uno de los 218 enlaces dirigidos une dos caras que comparten exactamente
dos índices, coincidentes con sus índices de portal. Se rechazan caras repetidas,
caras vecinas en el mismo lado del borde y bordes con más de dos caras.
Esto demuestra una topología concreta; no atribuye al tipo 2 una semántica nativa
sin verificar.

## Política de consulta elegida

Go comparte los buffers inmutables y construye adyacencia compacta. La búsqueda
Dijkstra recorre enlaces dirigidos, con desempate por fila estable y presupuesto
de nodos visitados. Agotar ese presupuesto devuelve `ErrSearchLimit`, distinto
de no encontrar una ruta dentro del perfil (`ErrNoRoute`).

Para un radio positivo explícito se exige radio archivado suficiente, ancho de
portal suficiente y margen respecto del contorno de esta cobertura. La ruta
pasa por puntos medios de portales y centros de caras. El coste es la distancia
XY de ese recorrido: no se utiliza la longitud archivada, que vale cero en este
input. La política puede rechazar rutas que otro algoritmo encontraría y no
pretende reproducir el algoritmo nativo ni resolver caminos mínimos continuos.

No se interpreta la altura de los vértices como suelo. La posición Z del nodo
puede diferir de la interpolación del triángulo. El bbox de cabecera tampoco se
usa para recortar posiciones válidas. El contexto futuro añadirá el origen del
bloque `(61*256, 60*256)` a XY; ese origen no es el origen de la Zone ni el de
la celda de terreno. Las pruebas actuales usan coordenadas locales del bloque.

Los límites de la cobertura se tratan como bordes cerrados. Quedan pendientes
unión entre bloques, flags de tránsito desconocidos, agua, altura libre, modelos
estáticos, objetos dinámicos y reglas de pendiente. Los enlaces bloqueados se
excluyen del grafo, sin afirmar una resolución física del disco contra toda
geometría interna. El radio de prueba de 0,25 m es explícito: no representa
todavía las dimensiones reales de un NPC.

## Validación reproducible

```powershell
python -B Scripts/RunAa10ZoneGoNavigationProof.py
# Incluye fixtures, tests, vet, fuzzing y smoke del worker:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailNavigation
```

El inspector usa `scratch`, usuario 65532, sin red, sin puertos, sin capabilities,
filesystem read-only y límite de 64 MiB. Tres ejecuciones producen las mismas
6.084 consultas entre centros de nodos: 2.867 aceptadas y 3.217 rechazadas por
esta política. No son porcentajes de cobertura funcional ni resultados
contrastados con el buscador nativo. Hash de resultados:
`2ad0b99d3e60306bbd3b5720971fd6c57d91cc860c064fbe509767e607c34641`.

Las pruebas sintéticas cubren dirección de enlaces, pasos estrechos, rodeo de
huecos, puntos fuera de cobertura, búsqueda acotada, topologías inválidas,
truncados, floats no finitos y consultas independientes concurrentes compartiendo
un único mesh. El fuzzer combina ambos formatos y la construcción/consulta.

Los inputs suman 15.852 bytes y los índices lógicos 2.812 bytes. Esta última
cifra excluye capacidad sobrante de slices, cabeceras, temporales de construcción,
memoria de consultas y runtime. **No es la RAM de una Zone funcional ni ahorro
frente al nativo.** Faltan índice espacial para búsquedas grandes, reutilización
de memoria temporal y medir consultas a escala con carga equivalente.

Artefactos reemplazables en `artifacts/zonego/navigation`: logs, hashes de fuentes
e imagen, assembly C#, tres informes y manifiesto. No se reinicia ningún servicio.
Siguiente integración: seleccionar placements reales y dimensiones reales del
modelo, cerrar la transformación a terreno y alimentar movimiento observado
en el World privado. Este incremento no anuncia `ZoneLoaded` ni acepta jugadores.
