# AA10 ZoneGo

Worker experimental para sustituir la simulación nativa de Zones. Dirección y
aceptación: [roadmap](../Docs/AA10ZoneGoRoadmap_es.md).

**Estado actual:** codec y sesiones de transporte en laboratorio. No hay AI,
navegación funcional, NPC, daño ni simulación de mundo. No se emite `ZoneLoaded`, no se admite
entrada de jugadores y no existe conexión del ejecutable con el World real.
Las sesiones del smoke test se conectan a un peer sintético dentro del propio
contenedor. Su memoria no sirve como comparación con una Zone nativa funcional.

También hay un [catálogo columnar parcial](../Docs/ZoneGo/catalog-format.v1.md):
cinco tablas reales compartidas por referencia, con hash obligatorio y sin
duplicar la SQLite. Es una prueba de datos; todavía no alimenta una simulación.
Se añadió un [lector experimental NetMission v55](../Docs/ZoneGo/geometry-format-spike.v1.md),
contrastado con C# en todos los registros de un input existente. Todavía no
resuelve rutas ni colisiones.

## Ejecución y pruebas

Todo el código Go y el exportador C# de fixtures se compilan y ejecutan en
contenedores Linux. No es necesario instalar SDK Go ni abrir consolas nativas.

Desde el repositorio, en PowerShell:

```powershell
./Scripts/Test-Aa10ZoneGo.ps1
# Añadir compilación determinista y verificación contra la SQLite original:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog
# Incluir el input de navegación ya extraído y la comparación C#↔Go:
./Scripts/Test-Aa10ZoneGo.ps1 -WithRetailCatalog -WithRetailGeometry
```

El script verifica el inventario, genera tres fixtures pequeños usando el encoder
y decoder C# de producción enlazados, ejecuta pruebas Go, vet y fuzzing, construye
la imagen y prueba ocho sesiones TCP en un worker. Los inputs de los fixtures
son sentinelas sintéticos, **no capturas nativas**. Se registra el hash de la
pequeña assembly Commons existente utilizada por `PacketStream`.

El wrapper está pensado para este checkout de desarrollo: requiere las assemblies
Release existentes de Commons/NLog y las imágenes indicadas por hash. El inventario
es un snapshot del árbol local, incluidos cambios C# pendientes. Si cambia, auditar
el diff y regenerarlo explícitamente con `Scripts/AuditAa10ZoneGoContracts.py`;
no aceptar un cambio de contrato por actualizar hashes sin revisión. El módulo Go
y su Dockerfile se pueden probar por separado con los fixtures ya versionados.

La imagen final usa `scratch`, binario estático y usuario 65532. El smoke test
corre sin red externa, sistema de archivos de sólo lectura, sin capabilities,
con límites de CPU, memoria y procesos. No se publican puertos.

La imagen Go está fijada por digest. Se reutilizó Go 1.25.10 local para el primer
bootstrap; la construcción vigente usa Go 1.27.4, comprobado en la
[lista oficial de versiones](https://go.dev/dl/?mode=json). No se confunde la
versión mínima del módulo con el toolchain efectivo registrado en cada ejecución.

## Almacenamiento y límites de alcance

- Contexto Docker: sólo este módulo; nunca el cliente, bases retail o runtime.
- Caché Go y resultados: `E:/AAEmu/rama_10/artifacts/zonego`, una ubicación reutilizada.
- Logs y manifiesto `latest` se reemplazan; no se acumulan snapshots completos.
- El exportador enlaza unos pocos fuentes y assemblies existentes. Sus salidas
  pequeñas quedan fuera del repo; los fixtures JSON son menores de 1 KiB.
- Los contenedores de prueba usan `--rm`. No se ejecuta limpieza global de Docker
  ni se borran imágenes o volúmenes de otros proyectos.
- La validación de transporte no completa F0/F1: quedan capturas nativas,
  followups reales de join, identidad semántica y World aislado real.

El perfil rechaza mensajes que todavía no soporta. El World actual envía facciones,
spawners y tiempo después del join: por tanto, este prototipo no puede utilizarse
como sustituto del motor, ni siquiera para anunciar una Zone vacía en producción.
