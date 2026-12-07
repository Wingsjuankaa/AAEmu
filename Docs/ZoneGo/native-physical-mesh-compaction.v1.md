# Compactación final de CTriMesh — v1

La compactación de351d83b0 recorta un prefijo de vértices y resta esa base a los índices. En el perfil acotado con rangos válidos conserva, bit por bit, los XYZ de cada triángulo y su orden. **El array archivado/remapeado anterior a ese tramo no es el estado final runtime cuando el guard de compactación se cumple.** Esta unidad documenta la diferencia; no cambia Go, lectores ni oráculos congelados.

Evidencia nueva: `artifacts/zonego/native-navigation/physics-mesh-compaction`. Se reutiliza `physical-geometry-reader/view-d3e253adcc.json`, SHA `ee03704e5fd4f4dbec21ed941eba165c88f620f19481724d4ac11e983c214bb9`, función351d83b0. Módulo dedicado cryphysics_dedicate.dll,2192384B, base35000000, SHA `b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20`. Direcciones y offsets siguientes son hex salvo cantidades/tamaños explícitos.

## Orden original

El export contiene733 instrucciones/2779B. `physics-derived-mesh/normal-producer-pe.v1.json` ya cerró cobertura2779/2779B de su fragmento `.pdata`; esta investigación vuelve a comparar todas sus instrucciones contra el mismo PE y retiene176 filas del tramo final. No hizo falta Ghidra ni una nueva importación.

1. Leer/copiar índices archivados y aplicar vertexMap a todos ellos si existe.
2. Asignar mesh+60 y generar normales por triángulo:call351d8885→350fdbe0.
3. Asignar mesh+70 y generar topología:call351d88b7→351bfa60.
4. En la ruta mode0, construir/cargar el árbol:call351d8af5→virtual+b0.
5. Terminar los cálculos previos y el scalar mesh+10 desde bbox.
6. Calcular base y compactar si corresponde; finalmente copiar scratch restante a buffers propios cuando todavía se usa scratch.

La ruta de modo generado distinto de0 retorna antes del tramo final y no se incluye por analogía. El cierre numérico de normales es independiente; la compactación no las recalcula. La semántica completa del árbol y sus efectos fuera de este tramo pertenece al lector correspondiente, no a esta prueba de copia/renumeración.

## Base y guard exactos

El tramo está condicionado por flagsRuntime(mesh+98)&1==0. En los caminos no prestados del Load, mesh+50 usa el scratch global DAT3537b248 y el mapa usa DAT3537b258. Con flags&1!=0 se omite este cálculo/compactación; la vida útil del stream prestado es otra unidad.

Sean N el vertexCount(mesh+7c), T el triangleCount(mesh+78), I los3*T índices u32 **ya remapeados**, M el mapa runtime u32 si existe. Se guarda inicialmente B=N en mesh+258. En el dominio acotado no negativo sin overflow, las instrucciones implementan:

```text
sin mapa: B = min(N, todos los I[j])
con mapa: B = min(N, todos los I[j], todos los M[I[j]])
```

El segundo lookup M[I[j]] no es la operación inicial M[archivedIndex]: I ya sufrió esa primera aplicación. No se puede reemplazar B por el mínimo de índices archivados, por el mínimo de I solamente, por el mínimo de todo el mapa ni por una regla de permutación/idempotencia.

351d8cc6 carga B;351d8ccc hace LEA EAX,[RCX*4];351d8cd3 compara ese producto con N mediante CMP y351d8cd6 JLE omite la compactación. Por tanto el guard es **N < 4*B**, comparación signed32, no <=. La aritmética nativa opera en32bits; la forma matemática min y el producto anterior se usan aquí sólo con conteos/índices acotados que no desbordan. No se inventa un validador nativo universal de rangos u overflow.

## Estado posterior cuando compacta

El tramo pide/copía buffers, modifica arrays runtime y disminuye el conteo:

| Campo | Operación observada |
|---|---|
|mesh+50 vértices |Nuevo buffer de(N−B)*12B; copia desde DAT3537b248+B*12. |
|mesh+38 índices |En el mismo array u32, Inew[j]=Iold[j]−B para todos3*T. |
|mesh+68 mapa, si presente |Nuevo buffer de(N−B)*4B; copia desde DAT3537b258+B*4 y resta B a cada entrada copiada. |
|mesh+7c |Nnew=N−B. |
|mesh+258 |Conserva la base calculada B; no se le asigna un nombre oficial por semejanza. |

No se reordena ni elimina una fila de triángulo en ese tramo. No cambia T ni se recortan/recalculan mesh+60 normales, mesh+70 topología o mesh+40 materiales por triángulo. Los chunkID/NodeID del contenedor no se seleccionan ni renumeran aquí; estos stores son índices internos de vértices. No se confunde una reducción de vertexCount con una reducción de triangleCount.

Si no compacta, los índices siguen con su remapeo previo. Las comprobaciones finales351d8de8..351d8e6b comparan los punteros con los globals scratch y, cuando coinciden, copian a buffers propios deN*12 yN*4 sin esa resta. La copia de scratch no equivale por sí misma a compactar.

## Conservación de geometría y mapa parcial

Para el perfil de rangos válidos y source scratch correspondiente, Vnew[k] es la copia exacta de Vold[k+B]. Como B<=Iold[j], queda:

```text
Vnew[Iold[j]−B] == Vold[Iold[j]]     // mismos12bytes XYZ
```

Es una igualdad de copia/índices, sin operaciones float32 y sin cambio de transformación. Preserva los triples y la orientación/orden de vértices por triángulo. Esto no demuestra equivalencia de un raycast completo, de un BVH o de toda mutación posterior del motor.

Para los índices que efectivamente se usan, el segundo lookup del cálculo de B protege también la entrada del mapa:

```text
Mnew[Iold[j]−B] == Mold[Iold[j]]−B
```

**No protege todas las filas no usadas de Mnew.** Un valor del tail del mapa que no sea alcanzado por I puede quedar negativo al restar B. No se debe reutilizar sin más el gate de un mapa archivado completo (todas las entradas en0..Nnew−1) para clasificar ese estado runtime. Tampoco se vuelve a aplicar Mnew al índice final por intuición: el Load ya remapeó I antes de generar normales/topología.

Cuatro ejemplos sintéticos separados de retail prueban la igualdad bit a bit y sus límites. Uno usa N=20,I=[15,16,17],mapa identidad salvo M[18]=0. Compacta con B=15: Inew=[0,1,2],Mnew=[0,1,2,−15,4]. La entrada−15 no usada demuestra la restricción anterior. Otro caso muestra que el lookup adicional M[I] baja B y puede impedir una compactación que un mínimo de I solamente habría activado; otro cubre igualdad N==4*B sin compactar y otro ausencia de mapa. No son capturas de DLL ni assets originales.

## Relación con nuevos assets y límites

El proyector histórico de las tres fixtures originales contenía un assert de no-compactación, válido para ese conjunto. Su fallo al ampliar a otros assets señala que su perfil no cubría el estado final; no demuestra bytes corruptos ni autoriza silenciar el assert para seguir llamándolo oráculo nativo completo. Las proyecciones archivadas y las proyecciones de estado final deben nombrarse y comprobarse por separado.

El frente de flags0x40 encontró además treeKind1/CAABB. Su lectura y EOF se cierran por navigation_regression como una dependencia independiente. Esta unidad no importa fixtures nuevas, no afirma que todos esos árboles estén aceptados y no amplía flags por recuerdo de CryEngine.

No hubo nuevas consultas Physics/Engine, índices, assets, Go/Java, Git o runtime. El método stdlib Python se ejecutó sólo en Linux Docker, CPU1/RAM256MiB, red desactivada, PE y exports existentes RO. La equivalencia probada es local a copia/renumeración bajo rangos válidos, no paridad de física, memoria de Zone o readiness de escena.
