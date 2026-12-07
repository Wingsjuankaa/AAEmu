# Puente de actores C# a Go: prueba TCP de laboratorio

El incremento 58 incorpora el protocolo privado, la biblioteca emisora C# y
el receptor `GoActorSession`. La prueba usa TCP real dentro de un contenedor
Linux aislado. No conecta servicios existentes ni modifica los productores
de World, el worker, `ZoneProtocolHandler` o la disponibilidad `ZoneLoaded`.

El receptor consume el cuerpo Character completo de WZ0007 y el cuerpo NPC
antes de publicar una presencia. BEGIN conserva un pendiente; sólo el receipt
coincidente permite al emisor considerar confirmada la misma vida. Epoch,
token, revisión, tipo y digest impiden que mensajes anteriores modifiquen un
reemplazo que reutilice ObjID. El namespace Player/NPC es común, pero Player
no ocupa slots ni produce eventos de población NPC.

## Evidencia aceptada

`Scripts/RunAa10ZoneGoActorSessionIntegrationProof.py` contrasta el módulo
congelado desde HEAD57 más los overlays explícitos: 87 pruebas focales sin
SKIP, `go vet ./...` y 75 targets fuzz registrados que coinciden con sus fuentes.
Se reutilizan las campañas de autor sobre código y harness sin cambios:
219742 ejecuciones del protocolo y 107326 del receptor. Registrar targets no
significa volver a ejecutar todas las campañas de fuzz en esta integración.

`Scripts/RunAa10ZoneGoActorBridgeProof.py` compila un CLI Go temporal contra
ese receptor real y un CLI C# enlazado a las tres clases nuevas. Su pase
`run-20261207T095629991273Z` completa cuatro sesiones y 227 comprobaciones:

- Once cuerpos Player sintéticos del writer C# actual y un NPC recién generado
  por `BuildWzNpcStateBody`, con metadata correspondiente al catálogo del probe.
- Reemplazos con ACK nuevo antes del retiro antiguo, actualización del getter
  World de 150 a factor 1,5 y comprobación de que HP/MP no cambian.
- Retiro y reutilización de ObjID, token antiguo, raw WZ8, namespace compartido
  y rechazo del NPC con grupo que no corresponde sin consumir el pool.
- Desconexión con pendientes, limpieza de las cuatro sesiones y referencias
  anteriores que no resuelven en una sesión con otro epoch.

La revisión suplementaria examina 50 frames procesados y seis rechazos con
vistas completas idénticas antes y después. Los batches del emisor pasan por
TCP al receptor Go; el probe contractual C# anterior sigue siendo una prueba
unitaria separada y no se presenta como ese pase de integración.

El primer intento falló en el helper JSON del probe al buscar una propiedad
con mayúscula. Se conserva su log. La corrección afecta al helper privado;
se reutiliza el ELF Go únicamente tras comprobar igualdad de fuentes y
contexto, y se recompila el CLI C#. No se modifica producción para acomodarlo.

## Reproducción y límites

Los manifiestos, fuentes de CLI temporal, logs y comprobaciones están bajo
`artifacts/zonego/go-actor-bridge-proof`; el archivo de aceptación conserva
evidencia acotada sin copiar assemblies, cliente, runtime ni ELF. Los assemblies
locales que intervienen en los writers anidados se identifican por hash:
no se afirma una compilación completa del checkout a partir de ese probe.
Las imágenes Go y .NET están fijadas por digest; no hay puertos publicados.

La prueba del emisor C# está en `Tools/AA10GoActorBridgeProbe`. Los scripts
requieren los inputs privados sellados que declaran sus manifiestos; no son
un arranque de servicios desde un clon vacío.

Quedan pendientes el frontend y routing World, hooks de productores, contexto
fresco por operación, movimiento/faction/flying ligado a la vida del actor,
tabla de aggro y autoridad de combate. La presencia y sus estadísticas no
aplican daño, inventario ni AI. El ahorro RAM/CPU se aceptará sobre Zones con
capacidades y carga equivalentes; estos pases no miden ese ahorro.
