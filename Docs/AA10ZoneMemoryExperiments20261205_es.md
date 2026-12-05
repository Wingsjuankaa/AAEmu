# Ensayos de memoria: Solzreed 3, Zone 179

Fecha: 5 de diciembre de 2026, America/Santiago. Target `rama_10`, HEAD `59fa0ea75eeadf93057b1e919f553841af3d444c`; padre `upstream/client_version/zone-10.0.2_r575`.

## Resultado

No se encontró en estos ensayos un cambio que reduzca de forma convincente la RAM física de la Zone conservando las condiciones probadas. Se restauró el runtime canónico y se retiraron los parches instrumentales del pipeline de compilación predeterminado.

Sí se confirmó la distinción observada por el usuario: el proceso puede comprometer unos 1,3 GiB privados y mantener un working set mucho menor. En las muestras aparecieron aproximadamente 47–160 MiB residentes, según fase/tiempo. Su pico de carga superó 1 GiB residente. Un working set pequeño en reposo no permite dimensionar por sí solo el coste con jugadores ni prueba que el resto sean páginas libres que podamos eliminar.

El frente siguiente más concreto es atribuir y reducir las estructuras del catálogo cargadas en cada proceso. El log retail registra **2.212.734 descriptores, 1.241.754 enlaces y 27,47 MB de páginas de strings**. El catálogo carga antes que la partición; no se ha demostrado todavía qué fracción de esas estructuras puede diferirse o compartirse sin afectar a las mecánicas.

Contexto: [investigación de arquitectura](AA10ZoneArchitectureResearch20261205_es.md).

## Alcance y selección

Se comenzó por inspeccionar el sandbox, pero World estaba detenido dentro de `dotnet watch` por un rechazo previo de un ratio persistido del mercado. El usuario cambió expresamente el objetivo a una Zone retail conocida. No se reparó ni modificó ese estado del sandbox.

La posición persistida de Dannia es World0/Zone179, `w_solzreed_3`. El Control Center habilita esa Zone en `aa10-local-solzreed`. Antes de iniciar se comprobaron perfil, spawns y ausencia de hosts/jugadores/reservas. Todos los procesos nativos iniciados y detenidos en la prueba fueron propios, con verificación de PID, ruta y fecha de creación. Se operó sólo la Zone179; no se controló el cliente ni el escritorio.

El primer arranque usó el worker del perfil normal. Los ensayos posteriores usaron el mismo helper ConPTY que el panel, con copias físicas de los binarios en un directorio de ensayo. El `game_pak` se enlazó para lectura, el directorio de datos se referenció mediante junction y logs/save fueron privados del ensayo. No se modificaron paquetes, catálogos ni spawns.

Raíz de resultados: [zone-memory-20261205](E:/AAEmu/rama_10/artifacts/zone-memory-20261205).

## Instrumentación

[MeasureAa10ZoneMemory.py](../Scripts/MeasureAa10ZoneMemory.py) consulta `GetProcessMemoryInfo`, `VirtualQueryEx` y `QueryWorkingSetEx`. Separa compromiso privado, working set, reserva virtual y páginas residentes por tipo de mapeo. No lee contenido de páginas ni recorta/modifica memoria del proceso. Rechaza targets que no sean `AAEmu.ZoneHost.exe` y descarta una captura si el proceso termina durante la observación.

Las capturas no son atómicas: la simulación sigue ejecutándose mientras se recorren los rangos. Los bytes privados por contador no equivalen a la suma de `MEM_PRIVATE`: imágenes y mappings pueden contener páginas privadas por copy-on-write. Las imágenes mapeadas tampoco deben contabilizarse automáticamente como RAM privada.

Ejemplo de medición, sustituyendo el PID por el actual:

```powershell
python -B Scripts/MeasureAa10ZoneMemory.py --pid 12345 `
  --output E:\AAEmu\rama_10\artifacts\zone-memory-20261205\observacion.json
```

Contratos de Windows: [QueryWorkingSetEx](https://learn.microsoft.com/en-us/windows/win32/api/psapi/nf-psapi-queryworkingsetex), [MEMORY_BASIC_INFORMATION](https://learn.microsoft.com/en-us/windows/win32/api/winnt/ns-winnt-memory_basic_information), [flags de residencia](https://learn.microsoft.com/en-us/windows/win32/api/psapi/ns-psapi-psapi_working_set_ex_block).

## Comparaciones repetidas

Se repitió el mismo arranque, con los mismos assets y catálogos, cero jugadores y la misma antigüedad después de `ZoneLoaded` con heartbeat. Las ocho muestras de la tabla registraron **511 unidades nativas**. Esto valida equivalencia básica de población; no sustituye pruebas de combate, carga de jugadores o sesiones largas.

| Variante | Privada a +10 s, MiB | Residente a +10 s, MiB | Privada a +25 s, MiB | Residente a +25 s, MiB |
| --- | ---: | ---: | ---: | ---: |
| Original | 1318,78 | 136,02 | 1319,88 | 147,32 |
| Segment Heap, repetición A | 1274,47 | 148,57 | 1275,66 | 159,61 |
| Segment Heap, repetición B | 1274,11 | 148,84 | 1275,17 | 159,71 |
| `prefab_cache_xml=0` | 1316,64 | 134,36 | 1317,67 | 145,57 |

Resultados: [comparison-results.json](E:/AAEmu/rama_10/artifacts/zone-memory-20261205/comparison-results.json). Reproductor acotado de las comparaciones: [compare_heap_profiles.py](E:/AAEmu/rama_10/artifacts/zone-memory-20261205/compare_heap_profiles.py). El reproductor opera procesos y está ligado a ese directorio de ensayo y a sus registros de propiedad; no es un lanzador general del mundo.

**Segment Heap:** redujo el compromiso unos 44 MiB, aproximadamente 3,4 %, pero elevó la residencia unos 12 MiB en ambos puntos de muestreo. Es un intercambio entre métricas, no una optimización validada de RAM física. No se promovió como configuración normal. Se incorporó sólo un manifest al EXE copiado, con soporte documentado por [Microsoft](https://learn.microsoft.com/en-us/windows/win32/sbscs/application-manifests#heaptype); los binarios del motor y el TBB de 2009 se conservaron en este caso.

**Caché de prefabs:** el ahorro fue sólo unos 2 MiB. La opción cambia reutilización de XML y puede añadir lecturas/trabajo al crear objetos; no se considera una solución relevante al coste base. Se restauró su valor original.

Los resultados describen muestras cortas sin jugadores. No atribuirles conclusiones sobre p95 de combate, fallos de página bajo ocupación o crecimiento durante horas.

## Pruebas de asignadores y limpieza

### TBB moderno sin activación explícita

El runtime lleva `tbbmalloc.dll` 2.2 de 2009. Se probó el par oficial oneTBB2023.2.0 x64/vc14 en la copia aislada. La memoria comprometida quedó prácticamente igual.

La lectura posterior del fuente aclaró una limitación del ensayo: el proxy moderno activa sustitución automática sólo con `DLL_PROCESS_ATTACH` y `reserved != nullptr`; nuestro host carga el motor mediante `LoadLibrary`. Por tanto, el simple intercambio de DLLs no constituía una comparación válida de los asignadores activos. Las imágenes nuevas estaban cargadas, pero eso no probaba sustitución de `malloc`.

### Activación explícita verificada

Se compiló el mismo commit de oneTBB con un export adicional que llama a su rutina existente de sustitución. Un host experimental precargó el CRT legado y activó ese export antes de cargar el motor. Se exigió éxito del log de reemplazo de funciones; no se asumió activación por la mera presencia de la DLL.

Este caso **empeoró** el compromiso: aproximadamente 1.403 MiB frente a unos 1.317 MiB originales al alcanzar disponibilidad. Una limpieza posterior con soft limit y `scalable_allocation_command` recuperó unos 13 MiB, insuficientes para compensarlo. No se promovió el asignador ni el export experimental.

El soft limit es una política de retención, no un techo que garantice esa cantidad de RAM. La [documentación de oneTBB](https://uxlfoundation.github.io/oneTBB/main/reference/source/memory_allocation/c_interface_to_scalable_allocator.html) distingue ese modo y la limpieza de buffers; la limpieza no está diseñada para ejecutarse continuamente.

Procedencia congelada:

* Release oficial: [oneTBB v2023.2.0](https://github.com/uxlfoundation/oneTBB/releases/tag/v2023.2.0).
* Commit de fuente: `41158a44ab3fb7ac5df7f99ef82626c87607447f`.
* ZIP binario oficial: SHA-256 `6611fe048354ad4001d640212c00fdb4dc0f485853398aebf0a7a577e5f74d5c`.
* ZIP del commit: SHA-256 `372c000e82d59aedc12dc483f83cc88437a0216c9e5f0224aa55d48c815bf575`.
* Fuente de la condición y sustituciones: [proxy.cpp](https://github.com/uxlfoundation/oneTBB/blob/41158a44ab3fb7ac5df7f99ef82626c87607447f/src/tbbmalloc_proxy/proxy.cpp).

Los builds y el diff del proxy quedaron en el directorio de evidencia. La compilación del asignador pasó; su suite propia no se ejecutó. Los probes de Zone llegaron a `ZoneLoaded`; esto no certifica compatibilidad completa de todas las mecánicas.

### HeapOptimizeResources

Se añadió un worker opt-in al host de ensayo para pedir la operación documentada [HeapOptimizeResources](https://learn.microsoft.com/en-us/windows/win32/api/heapapi/nf-heapapi-heapsetinformation), con Version1/Flags0. Es una operación sobre cachés libres del heap, distinta de vaciar el working set.

En el mismo PID, antes/después, el compromiso pasó de 1312,71 a 1313,18 MiB; no hubo ahorro apreciable. La API devolvió éxito. Un resultado exitoso no garantiza que existan páginas libres decommittables.

El worker quedó únicamente como evidencia experimental, fuera del pipeline predeterminado. No hay un temporizador de limpieza instalado en las Zones normales.

## Evidencia nativa del heap

Se analizó `xlcommon.dll` x64, SHA-256 `d81ba53e5df0dc6b5031d3d423a6a2720288d6ca40be0768aae85e2f30ea4113`, mediante REA/Ghidra. Direcciones expresadas como RVA:

| Consumer | RVA | Observación estática |
| --- | --- | --- |
| Inicialización del heap | `0x169660` | `HeapCreate(0,0,0)` y solicitud de modo LFH. |
| `CryMalloc` | `0x195C0` | Despacha asignaciones pequeñas al pool propio; grandes hacia el heap privado. |
| `CrySystemCrtMalloc` | `0x19060` | Llama a `HeapAlloc` con el handle guardado en RVA `0x239C78`. |
| `CrySystemCrtFree` | `0x19320` | Consulta tamaño y llama a `HeapFree`. |
| `CryFlushAll` | `0x19010` | Pone a cero dos contadores; no libera bloques en esta implementación. |

No usar el nombre `CryFlushAll` como prueba de que libere memoria: llamar a esa implementación sólo para bajar contadores daría una lectura engañosa.

El censo temporal del heap propio del motor encontró unos 176 MiB ocupados y ~1 MiB libre. Otro heap registró **al menos 2.539.900 bloques ocupados y 426 MiB de payload** antes de alcanzar el límite de exploración. Ese segundo censo era parcial, limitado a 250 ms por heap; no se presentó como un inventario completo ni como una atribución definitiva de cada objeto.

El acceso al heap privado estuvo ligado a dos exports de la DLL y al layout auditado. Se bloquearon los heaps brevemente durante `HeapWalk`, sin crear objetos ni escribir logs dentro del bloqueo. Esta instrumentación no se conserva en el host predeterminado.

Evidencia: [bundle REA](E:/AAEmu/rama_10/artifacts/zone-memory-20261205/xlcommon-evidence.json), [snapshot de análisis](E:/AAEmu/rama_10/artifacts/zone-memory-20261205/xlcommon-analysis.json), [censo](E:/AAEmu/rama_10/artifacts/zone-memory-20261205/heap-census-all.log), [parches experimentales retirados](E:/AAEmu/rama_10/artifacts/zone-memory-20261205/experimental-patches/manifest.json).

## Valores efectivos comprobados

Se solicitó al host de ensayo su catálogo de consola real, después de cargar. Coincide con estos valores relevantes:

* `r_Driver=NULL`, `sys_preload=0`.
* `e_render=1`; hay renderer NULL, no una evidencia de renderizado gráfico normal.
* `prefab_cache_xml=2`, `prefab_cache_xml_gc=1800000`.

No hay fundamento aquí para prometer un ahorro grande simplemente configurando renderer NULL o desactivando una precarga que ya está en cero.

## Estado final y siguiente experimento

Se retiraron los hosts experimentales, se verificaron los hashes originales y se volvió a iniciar únicamente Solzreed3/179 desde la ruta canónica, con sus argumentos habituales. Los registros `restored-canonical-*` guardan PID/creación, disponibilidad y configuración efectiva del cierre de la prueba. No reutilizar esos PID en una sesión posterior.

Hashes originales verificados antes de restaurar:

| Archivo | SHA-256 |
| --- | --- |
| ZoneHost | `525b02c3894b868d8cba40b3382fa666a0c02c0f2a6b359c861b87e1f58850b9` |
| `x2game-dev_dedicate.dll` | `8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a` |
| `tbbmalloc.dll` | `dabf31e107ce884063087b2ed47616baa2af915554284ecfa73109162ffa1b82` |
| `tbbmalloc_proxy.dll` | `f003d7db853a92b8a1f254676a414d9199cfb0ae72e8560b9552a476156ae80e` |

Quedan una herramienta de medición reproducible, los resultados positivos/negativos y un objetivo más preciso: **perfilar stacks y retención de las asignaciones de los catálogos durante la carga y con actividad representativa**. Antes de modificar datos hay que separar descriptores esenciales, duplicación de representaciones, índices, strings y estructuras temporales retenidas. Recortar tablas por intuición o liberar objetos que el motor conserva vivos no es un camino validado.

Después de localizar los consumidores dominantes, el primer cambio debería actuar sobre una categoría concreta y demostrar ahorro con el mismo catálogo necesario, población y mecánicas. El objetivo de mantener todo el mundo abierto sigue vigente; estos ensayos no acreditan todavía un host más ligero para ese despliegue.
