# Aceptación integrada del catálogo físico V2

El [catálogo V2](portable-profiled-physical-catalog.v2.md) añade evidencia
compacta de ausencia geométrica bajo el perfil inicial simple demostrado.
Conserva el pack V1 físico como bloque idéntico y mantiene las ausencias
separadas de la geometría y de las referencias pendientes.

## Integración reproducible

`python Scripts/RunAa10ZoneGoProfiledCatalogProof.py` construye el módulo desde
HEAD45 con los quince fuentes V2 congelados y el registro de dos fuzzers en
`scripts/test.sh`. Quedan integrados también los componentes de pose/frame
ya publicados. Pasan el build del módulo, siete pruebas focalizadas de V2 sin
saltos y vet de geometría y tres CLI. Sus subtests negativos se incluyen en
esas siete pruebas, sin contarlos como siete funciones adicionales.

Cuatro invocaciones nuevas desde la imagen final, con UID65532 y sin CGF
montados, verifican:

- Carga V2: reporte idéntico en bytes al resultado validado por el autor.
- Carga V1: reporte semántico original intacto, cambiando sólo modo compile/load.
- Carga sólo de ausencias: reporte idéntico, sin fabricar un V1/PhysicalBlob vacío.
- Escena V2 con gate de geometría: reporte completo idéntico y exit1 por los
  modelos que todavía carecen de geometría física admitida.

Se reutilizan, con hashes congelados, las pruebas del autor: 23 pruebas
focalizadas/regresiones sin saltos, incluidas tres fuentes CGF retail;
27 invocaciones CLI; comparación de los 13 streams físicos con 378.536 bytes
originales, y de 48 payloads de ausencia con seis CGF. Los fuzzers completaron
248 y 9 ejecuciones en cinco segundos cada uno: son smokes limitados. No se
repiten ni se presentan como cobertura amplia del parser. Hay 45 targets
registrados; no se vuelve a ejecutar la batería general de fuzz.

La primera ejecución del coordinador contó también subtests al exigir siete
funciones principales y se detuvo después de que build, tests y vet pasaran.
Se corrigió ese contador para contar únicamente líneas PASS sin indentación.
Se reanudó desde el mismo contexto y log válidos, verificando HEAD, hashes de
todos los fuentes y overlays, sin recompilar ni repetir esas pruebas. El
script anterior y la incidencia se conservan en el historial del dossier.

## Tamaño y cobertura

El pack V2 mide 407.996 bytes: incluye intacto el V1 de 387.976 bytes y seis
pruebas compactas. Para esos seis modelos se retienen 19.304 bytes de evidencia
frente a 86.924 bytes de CGF completos. Ese dato compara representación
serializada; no mide heap, RSS, CPU ni el ahorro de una Zone funcional.

De 116 brushes, 84 tienen geometría catalogada, 22 pertenecen al perfil
`NoGeometryInInitialSimpleLoadProfile` y 10 siguen pendientes. Los 65 decals
conservan su clasificación. El tag no aumenta el número de colliders ni
certifica carga visual, caché, materiales o mutaciones runtime posteriores.

Los consumidores comparten el buffer y sólo retienen índices compactos. La
validación compara todos los intervalos conocidos de la fuente y rechaza
solapamientos contradictorios aunque sus digests internos se hayan refrescado.
El sourceSHA de bytes visuales omitidos mantiene la confianza explícita en el
compilador offline y en el SHA esperado del pack.

Evidencia del coordinador en `artifacts/zonego/profiled-catalog-proof`, del autor
en `native-navigation/profiled-physical-catalog` y cierre en
`artifacts/zonego/accepted-increment-46`. Este incremento no habilita consultas
World, colisión, AI ni ZoneLoaded, ni modifica servicios de juego.
