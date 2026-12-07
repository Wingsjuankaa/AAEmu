# Ausencia condicionada en compiled simple Node, versión 1

El helper privado `validateCompiledSimpleNoGeometrySource(c noGeometrySource, sourceSHA [32]byte, key string) (noGeometryValidation, error)` valida una ausencia de geometría bajo el perfil acotado de carga inicial simple, fresca, compiled y exitosa. Conserva la matriz Node archivada por valor; no reconstruye un CGF ni la proyecta a identidad. El consumidor debe conservar `PhysicalNativeEligibilityUnknown` y un tag explícito de ausencia condicionada. Un resultado válido no certifica NoCollision, admisión, ausencia de collider ni un miss de PhysicalWorld.

El predicado sirve tanto al CGF transitorio como a una prueba compacta de metadatos validada. El propietario de esa fuente debe comprobar previamente schema, directorio original completo, IDs, rangos y coherencia de los payloads retenidos. El SHA de la fuente completa es provenance conservada; los bytes parciales no permiten recalcularlo. Este incremento no modifica el formato V2 ni incorpora visuales, blobs físicos o caches a la evidencia de ausencia.

## Node y kernel compartido

Primero aplica exactamente el inspector común publicado en `portable-cgf-compiled-simple-node.v1.md`: un Node ordinario raíz y un Mesh, referencias válidas, sin hijos, matriz raw finita como gate de laboratorio y propiedades vacías o la asignación LastPose demostrada. La elegibilidad queda Unknown. Transfiere los chunks, IDs, nombre y doce words de matriz a `CGFNodeBinding` por valor. No promete el resultado de los consumidores CMesh mutables que siguen abiertos en el contrato nativo Node, revisión 2.

Después reutiliza el kernel post-Node existente: directorio y tipos permitidos, intervalos originales consistentes, un Mesh/subsets/ExportFlags, cuatro slots exactamente cero, ausencia GLOBAL de chunks `0xCCCC0018` incluso no referenciados, límites de conteos y rangos de índices/vértices, flags de Mesh/subsets admitidos y árbol de materiales acotado, sin ciclos ni referencias ausentes. Los selectores resultantes de todos los subsets deben permanecer `FFFFFFFF`. Un ID negativo de slot no demuestra ausencia. Un prefix físico retenido tampoco permite ignorar su tipo original.

La extracción a `validateNoGeometryPostNodeSource` conserva el cuerpo anterior byte por byte salvo sustituir la constante de máscara por su parámetro. V2 continúa llamándolo con máscara 4 tras su predicado original de matriz identidad y propiedades vacías. El nuevo perfil lo llama con máscara 5 sólo después del inspector. Esto admite los valores raw 0, 1, 4 y 5; los demás bits siguen cerrados. No se asigna un enum NoCollision a esos bits.

## Por qué se admite bit0 en este perfil

Los tres exports ya existentes se cotejaron integralmente contra cry3dengine_dedicate.dll SHA256 `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`, base `30000000`. Instrucciones, rangos y strings verificados quedan en `shared-kernel-extraction.v1.json`.

- `301ce520` (RVA `1ce520`, export `engine-f0bce42e0d.json`) consume los bits 0/1/2 de ExportFlags hacia Content+240/+244/+241.
- `30030d90` (RVA `30d90`, `engine-d7e545185d.json`) selecciona la rama simple por conteo de Mesh, independientemente de Content+240.
- `301d4560` (RVA `1d4560`, `engine-ad6e0eefb8.json`) puede sustituir el material Node por CommonMaterial con bit0. Por ello el NUEVO perfil exige además exactamente un chunk material global cuando bit0 está presente: la sustitución queda idéntica. Varios materiales con bit0 se rechazan; no se inventa una selección común. Este gate adicional no cambia V2.

No se importó ni ejecutó otro módulo, no se ejecutó ninguna DLL y no se abrió una consulta Ghidra para este incremento.

## Validación conservada

El contexto aislado usa HEAD49 `9746c3060579bbac07c13103e4ff90b9e844a2e7` más los tres overlays propios: helper nuevo, tests nuevos y extracción mínima de `cgfprofiled.go`. Excluye cambios Root/Data. Linux Go1.27.4 fijado por digest, CPU2/RAM1GiB, sin red y fuentes en tmpfs; hashes antes/después iguales.

Pasaron diez pruebas focalizadas sin SKIP: cinco nuevas y cinco regresiones V2; vet de geometry; fuzz 16.028 ejecuciones, ventana solicitada 5s y duración del motor 6,025s. Los tiempos UTC por comando están en `command-timings.tsv`. No se midió ni se promete cero asignaciones: el kernel conserva sus estructuras temporales acotadas existentes.

Los cuatro CGF originales prueban aceptación de test_magma y rechazo de su_light_a, shield_31_1 e illuminator01 para ESTE perfil de ausencia. Magma conserva `MatrixRaw[7]=c04fab6f`, ExportFlags raw5, 121 vértices/600 índices, un subset y una visita de material; CGF completo y metadatos compactos producen evidencia idéntica. Los sintéticos cubren 744/745, matriz no identidad, propiedades permitidas, separación de máscaras, slot negativo/colgante, chunk físico global, materiales/selectores, rangos, flags, incoherencia de cabecera y lectura compartida sin mutación.

La compilación V2 de sus 19 fuentes originales produce exactamente el pack publicado: 407.996 bytes, 13 modelos geométricos y seis de ausencia, SHA256 `dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0`. El baseline se verificó al empaquetar y se transportó por stdin a RAM, sin cambiar sus permisos o bytes.

La primera pasada histórica falló en una cabecera DataStream sintética no válida para la prueba compacta y en el permiso de lectura Docker del baseline; Magma y las regresiones unitarias V2 ya pasaban. Se corrigieron sólo el fixture y el transporte del baseline. Producción permaneció intacta entre ambas pasadas. Los logs y la fuente de test anterior se preservan en `history/attempt-1-fixture-and-runner`.

## Uso y límites

El consumidor V3 puede invocar este wrapper y conservar evidencia Node/raw y ausencia condicionada. No cambia binders, catálogo V1/V2 ni transforma su semántica. Se mantienen fuera la selección World, materiales/surface runtime, callbacks renderer pendientes, CStatObj compuesto, Node múltiples, admisión y colliders. No aplicar la matriz raw otra vez ni atribuir un bake histórico al asset.
