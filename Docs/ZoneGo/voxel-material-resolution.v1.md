# Materiales voxel: fuente archivada y resolución pendiente

El catálogo físico comparte geometría sin expandir la densidad. Los nombres
de material tienen una fuente verificable, pero no equivalen a SurfaceID.
Esta unidad conserva la información necesaria para resolverlos después y
evita asignar un material físico por defecto cuando falta el contexto.

## Nombres raw32×64

`VoxelMaterialNameRawLab(row,index)` devuelve64bytes por valor, sin retener una
copia de la cabecera densa. Admite índices0..31 de un registro type6 válido y
no interpreta terminación, case, rutas o superficies. También conserva64bytes
sin NUL o con padding no cero; los consumidores deben declarar su perfil.

El offset archivado correcto es **body+0x10047**. El helper301b4620 usa
param+0x10020, pero su caller le pasa body+0x27 mediante `[RBP-0x49]`, con el
destino del memcpy del cuerpo en `[RBP-0x70]`. Usar body+0x10020 directamente
leería otra región. Las instrucciones y bytes PE de ambos extremos están
cotejados en los dossiers privados.

El inventario original lee238tablas,487424B, sin cargar celdas completas.
Sus7616entradas tienen789nombres no vacíos y6827vacíos; todas terminan enNUL
y tienen padding0. Hay92nombres no vacíos distintos y127tablas distintas por
SHA. Es una observación del conjunto, no una restricción añadida al accesor.

## Tabla nativa y coordenadas

El consumidor300cd090 consulta una tabla global8×8×32. Sus índices X/Y se
validan unsigned contra8 y el índice local contra32; no aplica módulo8 ni
compensa un origen. El helper previo toma la posición del voxel, ejecuta
CVTTSS2SI y división signed por1024 con truncado hacia cero. No usa floor ni
divide por4096. Los valores fuera del dominio CVTT requieren su propio gate.

La posición procede del constructor y del traslado del loader verificado.
Eso no demuestra que los parámetros cellX/cellY de dicho loader sean los
índices del filename main35×35. Si la posición convertida da un índice>=8,
ese lookup retornaNULL. No se arregla la diferencia inventando módulo,
restando un origen o utilizando directamente los bounds del archivo.

El vínculo entre parámetros de carga, región y coordenadas runtime sigue
pendiente. Las poses obtenidas con cellXY de filenames en el laboratorio
mantienen ese contexto explícito y no prueban la tabla activa de World.

## Productor XML y material runtime

CTerrain::LoadCellSurfaceTypesFromXML tiene dos ramas dependientes de config:

* Con config+0x150 distinto de0, lee `DetailMaterial`, escalas, `ProjAxis`,
  `Id` y `Name`. El setter conserva Name en descriptor+4, Id en+0,
  ProjAxis(X=1,Y=2,Z=3,otro=0) en+0x230 y material runtime en+0x48.
* Con config+0x150 igual a0, usa Id para copiar un descriptor del vector World
  en CTerrain+0xf08. Esa copia y la población del vector son dependencias
  separadas, no datos inferidos del CGF.

La comparación de nombre importa MSVCR100 `_stricmp`. Un join textual exacto
offline no demuestra su resultado con el locale y la tabla runtime reales.
Si falta la coincidencia, existe una búsqueda del primer descriptor con
material noNULL; tampoco permite asumir que ese candidato sea el activo.

300d4d20 selecciona un material usando descriptor+0x48 y el ID solicitado,
que en este caller es descriptor+0x230. Con menos de3children exige esa
igualdad y devuelve el root; con3o más busca un child cuyo campo+8 coincida.
El caller obtiene después el word por virtual+0x50, asociado al campo+0x28.
El manager de materiales, defaults y productores de esos campos siguen
pendientes de cierre. ProjAxis e Id del XML no se presentan como SurfaceID.

La ausencia de descriptor impide agregar el byte local en la ruta observada;
la devolución NULL del material con descriptor presente tiene otra rama que
escribe explícitamente word0. Se conservan ambas situaciones. No se comprime
una lista por triángulo y se la usa como si mantuviese todos los índices.

## Cotejo nominal con XML original

Se leen una vez los42`leveldata.xml` de las mismas celdas:217473B. El total de
nombres/XML/footer es706945B, bajo1MiB. Cada XML tiene21SurfaceTypes,882filas
en total, sin DTD/entidades. El cotejo exacto local da679matches únicos con
DetailMaterial,14duplicados y96ausencias. Los6827slots vacíos permanecen aparte.

`__default__` aparece como nombre literal; no se convierte en SurfaceID0.
Se encuentran nombres presentes en otro XML pero ausentes en el de su celda.
Además,45374triángulos raw usan posiciones de nombre nominalmente ausente y
1745posiciones duplicadas. Es sólo alineación numérica de inputs archivados;
no demuestra collider perdido ni selección física de ese XML en World.

Hay228DetailMaterial raw distintos y61candidatos léxicos a entradas MTL en el
índice del Pak. No se leyeron esos MTL ni se afirmó resolución de sus paths.

## Evidencia y siguiente contrato

Los dossiers `native-navigation/voxel-material-resolution-frontier`,
`voxel-material-cell-context-frontier` y `voxel-local-material-names-frontier`
conservan fuentes, bytes PE, fronteras y los inventarios. Engine está anclado
al SHA256 `5e22f8338d6e146939f4f22fc0531d78c7c2313547a1863cadb2cb5e3b8d3caf`.
No se ejecutaron DLL ni se modificaron servicios o el Pak.

Para habilitar materiales de World faltan el contexto de región/configuración,
la tabla activa, los productores de material/SurfaceID y sus pruebas de uso.
Mientras tanto, las consultas geométricas offline conservan materialbyte raw
y `NativeEligibilityUnknown`. No se habilita ZoneLoaded ni AI por este inventario.
