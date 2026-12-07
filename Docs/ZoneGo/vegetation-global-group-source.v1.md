# Fuente declarativa de grupos de vegetación

Incremento 53. Se localizó y leyó `game/worlds/main_world/vegetation.xml` en el
paquete Zone r575, sin guardar otra copia del XML. Su tamaño es 3.557.497 bytes,
MD5 `fcdf174cdd44f04bfb234eccc63af9d9`, SHA256
`578216bc480f26e450fcbcaca7a4c6540bcd54976fdb03020bb8cef221012606`.
El paquete y su footer permanecieron estables. La investigación conserva una
proyección JSON y la identidad del archivo completo, no un hash del paquete
entero ni un supuesto modelo físico resuelto.

El XML `vegetationMgr/groupList` declara 4.145 IDs únicos, 0..4144. Cada ordinal
XML coincide con su ID declarado en esta fuente. Hay 1.236 rutas no vacías de
modelo distintas y 28 grupos con ruta vacía. Los atributos de material,
configuración y densidad permanecen separados: compartir una ruta no hace
equivalentes dos grupos.

Estos IDs XML todavía **no resuelven** el `GlobalGroupIndex` signed16 del
[registro type2](compiled-vegetation-references.v1.md). El censo observa 990
valores globales distintos; la coincidencia numérica directa deja fuera el
4146, presente en seis referencias. Los IDs declarativos son densos: tener
989 coincidencias de número no prueba un join. No se aplica una suma/resta,
renumeración, elección por ordinal ni prefijo de ruta para ocultar el caso.

Por ejemplo, el **ID XML** 107 declara una ruta a `cliff_bush_green_mini.cgf`,
mientras 108 y 2004 declaran `cliff_bush_green_big.cgf` con atributos distintos.
Esto no identifica el modelo de un **índice global archivado** 107, 108 o 2004.
La tabla local StatObj de una celda tampoco pertenece a ese namespace.

El helper Engine `30121740` ya inspeccionado consume una fila global de stride
`0x510`, usa su path `+0x10` y guarda/carga el modelo `+8`. Es un consumidor
diferido. No demuestra quién escribió esa fila ni cómo convirtió IDs XML en
índices del vector global `+0x58/+0x60`. La búsqueda acotada en 46 exports Engine
existentes no encontró ese productor; no prueba su ausencia en el binario.

Pendiente para el binding Go: identificar el escritor del vector y de los
paths, posibles filas reservadas, errores/duplicados y conversión de índices.
Después habrá que cerrar pose, escala, materiales y physicalization. No se
publica un diccionario de modelos resueltos por heurística.

Dossier privado: `artifacts/zonego/native-navigation/vegetation-global-groups-frontier`.
Su manifiesto SHA256 es
`a9c7287ccd42fe7cdc5d68f2c0ab66a2e90db36f4c98bfdead0146f014efe651`.
El presupuesto leído fue 3.588.591 bytes; los archivos pequeños de dos celdas
se conservaron como proyecciones, sin persistir XML/World/CGFs completos. No
hubo nuevas consultas Ghidra, ejecución de DLL ni cambios en Go o runtime.
