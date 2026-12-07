# Inventario de fuentes de geometría del mundo abierto

2026-12-07, incremento51. Censo reproducible de fuentes AA10 r575, sin registrar
mundos ni habilitar gameplay. Dossier `artifacts/zonego/open-world-geometry-inventory`;
manifiesto de fuentes `world-source-classification-manifest.v1.json`, SHA
`73130789cd088d9292b69b7200422e00f518c80f42acecbfc7befe6178120628`.

Se verificaron70world.xml,1225object.dat primarios main_world y otras49celdas
de mundos con flag XML isInstance0. El índice contiene1831object.dat en total;
no se confunde el inventario por metadata con lectura completa de todos ellos.
El método usó441447658B únicos, bajo el presupuesto512MiB; CGF se muestrearon
por slices, sin extraer modelos completos, copiar el paquete o expandir assets.
Los métodos y resultados tienen SHA, y XML/celdas leídos también MD5 contra índice.
El game_pak conservó metadata/footer, no se rehasheó completo.

Main tiene164zonas XML y grid35×38, resolución1024/unit2. Sólo913 de sus1225
celdas tienen records completamente interpretados. Se contaron como mínimo
242687brushes,12625decals y5292claves CGF referenciadas distintas. Hay73110448B
de segmentos opacos: el parser se detiene ante el primer tipo desconocido, sin
resincronizar. Tipo2 aparece como primera barrera en77785segmentos; esa cifra
no es un conteo de objetos tipo2. También se conservan barreras11/13/6/14.

La muestra determinística128CGF cubre101120referencias conocidas y lee460815B
de metadata/prefijos, sin comprobar el hash completo de cada CGF. Categorías
solapadas:93modelos/80410referencias multi-Node/Mesh,57/56866 con proxy/helper,
75/70415 con Node no identidad,24/20441 con propiedades no cerradas,
13/8029 externos y6/7615 con kinds físicos fuera de0/1. No se asignan nombres
geométricos a kinds4/5 por analogía. Ocho modelos sin slot positivo no se
convierten en NoGeometry. La muestra no equivale a aceptación del loader.

El siguiente contrato de placements prioritario es tipo2, por su frecuencia como
barrera. Para geometría conviene ampliar compound/proxy y cerrar kinds4/5 antes
que recorrer decoraciones aisladas. Hay1104claves compartidas entre main y los
otros ámbitos leídos: compartir catálogos y plantillas puede reducir repetición,
pero los conteos de nombres no permiten estimar RAM ni ahorro porcentual.

## Namespaces y selección de mundo

Zone key XML179 es main_world/w_solzreed_3, origen14/13, DB zones.id125/group5.
DB id179 corresponde a otro key258. Hadir normal usa instance_hadir_farm,
key241/DBid169/group46; hard317/229/83. Sus grupos constan como IndunZone en DB
aunque ambos XML dicen isInstance0. Ese flag, un nombre de carpeta o los164keys
de main no bastan para declarar cerrado el manifiesto runtime del mundo abierto.

`ZoneManager.GetZoneById` convierte DBid→key; GetZoneByKey consulta por key.
`ZoneProtocolHandler` usa connection.ZoneId como key para buscar world tras Join.
El proof persistente Hadir usa explícitamente world instance_hadir_farm/key241 y
172filas. La etiqueta histórica Hadir para179 no prueba un error de ese runtime;
se conserva la historia y se precisa la identidad actual, sin relabelar artefactos.

WorldManager fija main_world=0; otros IDs dependen de discovery order. El
manifiesto conserva raw XML, joins DB y conflictos. Sus70gates de registro
runtime permanecen falsos: no inventa NativeWorldId/NativeInstanceId ni los
intercambia con key/id. Las consultas DB fueron read-only/immutable sin copia.

Sólo se inspeccionó el prefijo205B de cinco heightmaps. Main015_014 tiene bbox
root1024/2048..2048/3072; no satisface el perfil NativeTerrain de root local y
celda lógica0..7. No se deduce módulo8, rebase ni parámetros físicos a partir
del nombre o del grid XML. Hadir000_000 tiene prefijo local compatible, sin que
eso valide su árbol completo. TerrainSurface experimental sigue siendo un perfil
separado; no se liga terreno nativo main/Hadir a partir de estos datos.

Validación SHA `efbfb54ab51618bfc285719783424db53c08cf2a2c72140f08840984e0779a9e`.
Python Linux CPU2/RAM1GiB, fuentes RO y salidas pequeñas; no DLL, clones,
compilaciones de Go ni cambios en servicios durante el inventario.
