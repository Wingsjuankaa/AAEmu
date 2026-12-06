# Ejecución autónoma en paralelo

Autorización del usuario: 2026-12-06, durante la ejecución activa. Se conserva
íntegro el objetivo de reconstruir y validar las Zones en Go para Linux/Docker,
con todas las fases, compatibilidad, mecánicas, arreglos propios, mediciones y
criterios del roadmap y backlog. El paralelismo amplía la forma de trabajar.

Un coordinador integra el resultado de hasta tres agentes auxiliares. Separar
las tareas de investigación del binario, inventario de datos y pruebas, asignando
archivos concretos a cada participante. El dueño de una herramienta con estado
coordina su uso; no abrir escritores concurrentes sobre los índices Ghidra.
Los índices originales son de sólo lectura y los propios se reutilizan después
de su importación inicial. No ejecutar DLL retail ni copiar clientes/runtimes.

Los agentes no hacen commits, pushes ni despliegues por separado. El coordinador
revisa los cambios y evidencia, resuelve dependencias, valida el conjunto y
publica sólo los archivos propios. Se preservan los 58 archivos ajenos y el
CI remoto permanece deshabilitado conforme a la preferencia del usuario.

Cada trabajo usa contenedores Linux acotados. Ajustar concurrencia si las tareas
presionan CPU, RAM o discos; compartir datos de sólo lectura y evitar copias
completas. Las dependencias reales mantienen su orden: confirmar un contrato,
implementar lo confirmado y validar la integración antes de desplegar.

La revisión solicitada tras una hora compara el estado con
`artifacts/zonego/parallel-hour/baseline.json`: cambios terminados, pruebas,
hallazgos nativos, trabajo pendiente y recursos medidos. No inventar porcentajes
de aceleración ni confundir asignaciones/recolección con ahorro de una Zone
funcional equivalente. La revisión es única; el objetivo autónomo sigue activo
si no está logrado o el usuario no lo ha pausado.

Primera ronda: el coordinador corrige e integra el tipo de navegación de 16 bits
confirmado en el original. `native_navigation_rules` tiene el uso exclusivo del
lector Ghidra y su documento de reglas; `navigation_data_inventory` implementa
el inventario streaming y su evidencia; `navigation_regression` añade negativos
de los bits altos y adapta el comparador de geometría C#/Go. Los informes se
conservan bajo `artifacts/zonego/native-navigation` sin duplicar sus inputs.

Segunda ronda: el inventario confirmó el layout de áreas y su contraste completo.
El mismo auxiliar implementó AreaBlock y su CLI en archivos nuevos; regresión
corrigió el encabezado C# y añadió un probe enlazado; reglas cerró las consultas
físicas originales en un documento separado. Después de congelar fuentes, el
coordinador añadió el cotejo triple, resolvió los hallazgos de revisión y ejecutó
la suite conjunta. Mientras corre, los auxiliares sólo investigan metadata mundial,
backend físico o revisan código sin modificar las fuentes bajo validación.
