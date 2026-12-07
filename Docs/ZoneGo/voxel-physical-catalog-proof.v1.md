# Prueba original → catálogo compartido → consumidor aislado

La ejecución del 7 de diciembre de 2026 cerró los 419 bloques originales del corpus observado en un catálogo portátil de **7.512.995 bytes**, con 419 registros de procedencia y **238 streams físicos únicos**. El consumidor cargó ese pack sin acceso al Pak, CGF, celdas ni índices forenses y reprodujo los campos, hashes de geometría y nueve consultas numéricas del oráculo independiente. Es una prueba de almacenamiento y consultas de laboratorio; no habilita World, registro físico nativo ni resolución de surfaces.

La prueba reproducible está en `Scripts/RunAa10ZoneGoVoxelCatalogProof.py`. Se ejecutó una sola vez, sin reintentos, el 07-12-2026 entre 08:51:52.246799 y 08:52:00.652755 UTC. La compilación privada tardó 4,309 s; el proceso contenedor productor, 3,270 s; el consumidor, 0,824 s. Son tiempos de esa ejecución, sin conclusión general sobre rendimiento.

## Autoridad y aislamiento

El contexto fuente fue HEAD55 `f785c3360fd7e28cd0e44a1d63e279dedbc2bf67` más los ocho overlays congelados de `RunAa10ZoneGoVoxelCatalogIntegrationProof.OVERLAYS`. El TAR de fuentes se construyó en RAM: 265 archivos, 2.078.720 bytes incluyendo el CLI privado. No se escribieron fuentes Go de producción ni se copiaron repositorios o índices. Sólo el CLI efímero fue formateado y compilado en Linux Docker, CPU 2 y RAM 1 GiB. Los procesos de datos corrieron como UID/GID 65532, sin red, sin privilegios y con raíz de sólo lectura.

El productor releyó 42 celdas originales del Pak retail, una a la vez: **107.403.315 bytes**, con MD5 y SHA-256 de cada celda contrastados con el censo V5 y footer verificado antes y después. La entrada al proceso Go persistente fue un memfd sellado enviado por SCM_RIGHTS. Cada bloque verificó sus SHA de entrada y CGF, se contrastó con el proyector Python de la unidad 55 y se importó al perfil físico observado. También se comprobaron los 7.616 nombres raw de 64 bytes de los 238 registros primarios contra el inventario selectivo 56. Los CGF y celdas originales no se persistieron.

Los esperados de campos, chunks, spans, vértices, índices archivados/remapeados, materiales, árbol y poses proceden del proyector Python de 55 y sus recetas Fraction/instrucciones PE. No proceden de la salida Go. Se agregó explícitamente el nuevo `SourceCGFChunkCount=11` a la procedencia de cada uno de los 419 modelos. El código del proyector anterior se reutilizó por SHA, sin modificar su script ni sus evidencias.

## Qué conserva y qué comprueba el pack

El formato propio `AA10VPH\0` v1 conserva las 419 filas en orden de entrada y deduplica streams por SHA-256 y comparación de bytes, en orden de primera aparición. No es un CGF reconstruido ni un formato nativo. El resultado medido fue:

| Parte | Bytes |
| --- | ---: |
| Payload físico único, 238 streams | 7.298.971 |
| Header, 419 filas de procedencia y directorio de streams | 214.024 |
| Pack completo | 7.512.995 |
| Índice retenido reportado, 238 descriptores de 200 bytes | 47.600 |

SHA-256 del pack: `d019e85107762c745683b0011d810dac937a5658311780e0f311d425b37702b6`.

El productor conserva temporalmente los 419 importadores compactos hasta compilar el catálogo. No representa un productor sin asignaciones o sin GC. El loader consumidor conserva el pack propietario y un descriptor físico por stream; no conserva los CGF fuente. `IndexBytes` contabiliza esos descriptores, no todo el heap, las tablas temporales de validación ni el runtime. No se midió heap/RSS ni se extrapola ahorro de Zone.

El consumidor recibió sólo el pack, el JSON de esperados y el código/ELF del harness; el directorio de salida contiene exclusivamente esos artefactos y metadata. No montó Pak, CGF, celdas, `/nav`, `/repo` ni `/v5`. Contrastó los 419 modelos completos con el esperado independiente: procedencia por valor, spans de almacenamiento canónicos, layout y hashes de todos los accessors físicos. Para cada stream repetido comprobó identidad del puntero `PhysicalBlob` y del span; dos vistas de modelo independientes también devolvieron el mismo puntero. Se observaron exactamente 238 punteros físicos distintos. Esto prueba compartir datos dentro del catálogo, no instanciar una escena del juego.

El negativo con SHA de pack incorrecto produjo exit 1, stdout vacío y `SHA-256 mismatch`. El resto de gates de formato, canonicalidad, truncamiento y propiedad pertenecen a las pruebas del autor y al pase integrado del coordinador; no se repitieron aquí.

## Consultas numéricas desde el pack

Se reutilizó sin modificar el corpus de nueve rayos de 55, SHA-256 `f8947bf57a9de48e0579e81e6ae2ee3be687a7e83fffd1896fe2d9b2eaf14545`: tres mallas primarias con 17, 1.608 y 7.852 triángulos; cada una con rayo frontal, reverso y miss distante. Los frames y rayos son valores raw del oráculo Fraction/VM PE. Se preservan orden de caras, índices, material byte, estado normal, diez palabras raw de la hoja, fracción y punto/normal proyectados.

El consumidor ejecutó **9 consultas, 28.431 evaluaciones de triángulos, 6 candidatos y 3 consultas sin candidatos**, todas bit a bit iguales al oráculo. No releyó las celdas usadas para preparar esos rayos: la fuente adicional Pak del consumidor fue cero. Son barridos exhaustivos del perfil IEEE finito; no prueban BVH, filtros nativos, selección final, estado MXCSR, equivalencia de todos los contactos ni ubicación World.

## Nombres y límite de fuente de la unidad 56

El inventario previo separado `native-navigation/voxel-local-material-names-frontier` leyó 487.424 bytes de tablas raw y 217.473 bytes de 42 `leveldata.xml`: 704.897 bytes de payload más 2.048 bytes de footers. Los nombres empiezan en **body+0x10047**, porque el helper nativo recibe body+0x27 y suma 0x10020. Se preservan 32 entradas de 64 bytes y sus huecos; no se compactan índices.

De 7.616 entradas, 789 son no vacías y 6.827 vacías; hay 92 CString no vacíos distintos. El cotejo nominal con los XML de la misma celda da 679 coincidencias únicas con DetailMaterial, 14 duplicadas `__default__` y 96 ausentes. Es una comparación literal de metadata, condicionada por productor/configuración y por el mapping de celda aún abierto. No reproduce `_stricmp` para todas las locales, no resuelve `.mtl`, no asigna SurfaceID ni convierte el fallback a Surface0.

Sumando ambas lecturas nuevas 56: **108.108.212 bytes de payload + 3.072 bytes de footers = 108.111.284 bytes**, por debajo de 128 MiB. El consumidor no añade lecturas del Pak. El límite nativo global 8×8×32 y su correspondencia con las celdas archivadas siguen separados de esta evidencia.

## Evidencia sellada

Artefactos en `artifacts/zonego/voxel-catalog-proof`:

- `proof-latest.json`: `9b597d3b77262a4eb7f49e69265226c5d043f0bcecd1a273e6e391dde7a68a46`.
- `producer-proof.json`, `consumer-proof.json`, `consumer-report.json`: resultados y comparación completa, sin payload fuente.
- `consumer-oracle.json`: metadata esperada de 419 modelos y los nueve rayos independientes.
- `models-vph.pack`: único payload persistido, el catálogo portátil compacto.
- `source-context-manifest.json`, logs, hashes del código privado y ELF: contexto y ejecución reproducibles.

Script congelado: `d627d3e69a57bfc8268d4161c7b87b6c48ea7ebff31696bd29f641b792e6c7fc`. ELF: `97dab6ed4cc8c1195724263782afd188a3233bc0046228b835d8198c48509b58`. El manifiesto `validation.json` enlaza por hash este documento, esos resultados, el inventario nombres/XML y el pase integrado Root74, reportado por el coordinador. No se repitieron las suites, vet o fuzz integrados ni se cambió Git/runtime.

La capacidad demostrada sigue siendo archivada y de laboratorio: `NativeEligibilityUnknown`, codec virtual nativo sin equiparar automáticamente a zlib, fuente SurfaceTypes/materiales sin binding global y contexto cellXY explícito. No prueba suelo, navegación, readiness o física del World.
