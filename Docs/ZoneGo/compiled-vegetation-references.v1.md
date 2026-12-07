# Referencias compiladas tipo2 — laboratorio v1

El perfil explícito IndexCompiledPlacementsVegetationLab añade referencias archivadas tipo2 a los registros1/9, con cuerpo64B y registro68B. Conserva los campos raw y un índice GLOBAL signed16; no lo resuelve contra las tablas locales260B ni crea un modelo, pose, instancia o collider. El índice anterior IndexCompiledPlacements mantiene su perfil estricto1/9 y rechaza tipo2.

La denominación Vegetation está anclada al literal nativo_LoadVegetation y al RTTI originalCVegetation, no a una analogía de motor. El contrato original y las muestras están sellados en artifacts/zonego/native-navigation/compiled-placement-type2-frontier, validation SHA335b24dc8816a1f5f1c3e9e0c6c9183c373d1533bd9f48a3a306d8bc7f48d0cf. Este incremento no abrió consultas nativas ni releyó game_pak.

## Datos y avance

El dispatcher30225050 llama302221d0. El loader publica body+40h antes de comprobar índice/configuración/creación; con la palabra tipo son68B. No hay cola variable ni avance inferido de flags. El lector valida todos los payloads antes de publicar el índice exacto8B/record. Truncación o tipo desconocido rechaza el perfil completo: nunca publica un prefijo ni busca otro typeword para resincronizar. Payload vacío sigue siendo válido.

Vegetation(row) devuelve un CompiledVegetationPlacement por valor:

| Cuerpo, después del typeword | Dato conservado |
|---|---|
|00h..17h|seis BoundsBits uint32|
|27h/2bh/2fh|tres PositionBits uint32 packed|
|33h|ScaleBits uint32 raw|
|37h|GlobalGroupIndex int16|
|39h..3fh|TailRaw7 exacto, incluidos campos opacos|

No se aplica offset de celda, clamp nativo0.1..5, normalización, filtro finito ni interpretación de bytes de pose. Los NaN/Inf y ceros con signo se conservan como bits uint32. Los restantes bytes, incluidas palabras raw1ch/20h y huecos18h..1bh/26h/3bh, siguen en el buffer privado y se copian mediante ReadRawAt. ReadRecordAt incluye la palabra tipo; ReadRawAt empieza cuatro bytes después. Los offsets FileOffset/PayloadOffset de Record apuntan al typeword.

El índice nativo selecciona filas globales objmanager+58h/+60h de stride510h. El word signed16 no es StatObjIndex ni MaterialIndex local. Por diseño, este lector de referencias conserva también valores negativos o fuera de cualquier tabla local. No hay grupo runtime suministrado para validarlos/vincularlos. La interpretación nativa y sus gates se mantienen separadas del framing.

## CLI y compatibilidad

zoneplacements mantiene por defecto el perfil compiled-placement-records-types-1-9-v1. El flag --allow-vegetation-references selecciona compiled-placement-records-types-1-2-9-reference-lab-v1. El JSON opt-in informa vegetation_count, global_group_bindings_resolved=false y collision_queries_enabled=false. Una fila tipo2 expone bits de bounds/posición/scale, índice global y tailraw; no publica model_index, material_index o matrix12_words ficticios. El raw_sha256 cubre todo el cuerpo, incluidos bytes no mostrados como campos JSON. Ese JSON es una proyección diagnóstica selectiva, no una reconstrucción completa del cuerpo; la API ReadRawAt conserva sus64B.

Los registros1/9 siguen validando sus referencias locales anteriores. Mezclar tipos1/2/9 no debe desplazar los registros siguientes. Los planificadores físicos existentes continúan usando el índice estricto y no admiten referencias globales desconocidas como geometrías. Este perfil no habilita esos consumidores.

## Pruebas originales y sintéticas

compiledvegetation_test.go es el único Go de este autor. La producción revisada pertenece aRoot: compiledvegetation.go, compiledplacements.go y cmd/zoneplacements/main.go. Los cuatro archivos quedaron congelados por SHA antes de compilar; ninguno cambió durante las pruebas.

El corpus independiente reference-vectors.v1.json SHA2102752825c450f0fc2e88143631498f7650f8b59bcb897fe41554b4ca80ff50 deriva31casos del dossier nativo cerrado:7bordes originales de dos celdas,22bordes sintéticos y2mezclas/unknowns adicionales. PythonLE calcula campos esperados desde los offsets nativos. Los tests envuelven esos bytes de registros en contenedores sintéticosv2; no son capturas de ejecución DLL ni archivos World originales persistidos.23payloads son completos y8se rechazan. El caso vacío es un payload válido con0records; no equivale a un registro68B completo.

La fuente original del dossier anterior son dos object.dat retail,274977B comprobados porMD5/SHA/footer:004_008 y004_009. Se cerraron7673Nodes,225registros tipo2 y41brushes. Ambas tablas locales tienen[1,1], mientras los índices globales observados van908..3287. Esta entrega reutiliza únicamente sus vectores sellados; no hizo otra lectura del paquete ni extrapola esos225 a todoMain. Los77785del inventario son segmentos cuyo primerunknown era2, no un conteo de instancias.

Cinco tests propios comprueban tamaños68/64 y offsets packed; todos los bytes raw; NaN/Inf/−0 y scales fuera de clamp; signedgroups−32768/−1/0/908/3287/32767 con tablas locales vacías o de una fila; mezclas1/2/9 entre Nodes; truncaciones1..67 y unknownsinresync; fallo en hijo posterior sin índice parcial; compatibilidad1/9; ownership público por carga conSHA, valores detached y lectura compartida. GetterVegetation+ReadRawAt midieron0alloc/op en los casos comprobados. El constructor sí asigna el índice8B/record y no se anuncia0alloc.

El contexto de autor fija HEAD51 45fd9b663fb42ef8206fab1a173546925ace3d18 más EXACTAMENTE Root3+test propio:235archivos,1812480B enRAM. Go1.27.4 por digest, LinuxDocker, CPU2/RAM1GiB, CGO0, sinred. Pasaron ocho focales sinSKIP (cinco nuevas+treslegacy), vet geometry/CLI, fuzz119949 ejecuciones/5s (5,357s motor) y buildCLI. Fuentes/helper/corpus antes/después iguales. Logs y tiemposUTC por comando se conservan en compiled-vegetation-references.

34procesos del ELF resultante cotejaron conteos, campos/bits, offsets, hash de TODO el cuerpo, tags de referencia, negativas sinstdoutparcial y equivalencia de filas/tablas1/9 entre ambos flags. Sólo crearon celdas sintéticas pequeñas en tmpfs. ELF SHA21a651ac1877bf1bba70ddd2224a84b540c8a9f8f11e61160eeba3f84081f1a4; no se ejecutó retail.

## Revisión y riesgos

No se encontró un bloqueo en los tres archivos de producción dentro del perfil raw declarado. El opt-in impide ampliar silenciosamente el índice anterior; los errores se producen antes de publicar índice/JSON. Las copias por valor y el buffer verificado privado conservan ownership. Los campos que el accessor no interpreta siguen disponibles en RawAt; el SHA de CLI también los cubre.

Permanece pendiente el productor de grupos globales y group+10h→pathCGF/hash. Los bytes de pose requieren30102840 y la rama pertinente de Physicalize30103dc0 antes de construir un frame geométrico. Configuración, materiales, masks, admisión y selecciónWorld siguen separadas. Un signedgroup negativo conservado no es NoCollision; un grupo positivo no es un modelo resuelto. No reutilizar BrushPose ni una tabla260 por parecido. No hay claims de paridad física, collider readiness o ahorro de RAM de Zone.
