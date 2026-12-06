# Frontera de reposición parcial de grupos

Punto de continuación para evento 9 y la recuperación automática. Investigación
del dedicate AA10 r575, SHA-256
`8936ce897d7610d2d4e0a27be9cc97708930c33e4cb910c03d17f23088a4891a`,
base `0x39000000`, sin ejecutar DLL ni copiar proyecto/cliente.
El ejecutor Go todavía rechaza esta rama antes de mutar.

## Enlaces observados

| RVA | Export local verificado | Función |
| --- | --- | --- |
| `0x342920` | `native-population/decompile-db0e47c979.json` | Recorre IDs vivos propios, resuelve su identidad de grupo mediante la cadena de objeto/AI y llama al supporter. |
| `0x341EF0` | `native-population/decompile-824b315c54.json` | `NpcGroupSupporter::RespawnLostGroupMembers`; consulta presencia, recupera pose, anuncia sólo miembros ausentes y marca cada anuncio. |
| `0x340BF0` | `native-population/decompile-6e66d6c21e.json` | Consulta un bit del mask de presencia por índice de miembro. |
| `0x340AE0` | mismo export | Marca ese bit inmediatamente tras anunciar, antes de la respuesta World. |
| `0x3410B0` | mismo export | Lookup de NPC por ID; devuelve 0 si ya no existe. |
| `0x34B230` | mismo export | Copia la identidad/parametrización de creación cacheada. |
| `0x34BFB0` | mismo export | Calcula pose de miembro con offset relativo y posible ajuste del motor. |

Los manifiestos incluyen verificación de instrucciones, datos referidos y strings
contra el PE. El export del supporter tiene 222 instrucciones/979 bytes y cinco
strings. Los cuerpos con retorno/argumentos incompletos en el pseudocódigo deben
contrastarse con instrucciones y callers; no se deducen registros por su nombre.

El supporter obtiene una identidad activa mediante una interfaz del motor,
comprueba un ID cacheado para su índice de miembro, busca el NPC y toma su pose.
No usa incondicionalmente el ancla original de nacimiento. Después recorre los
slots descritos, consulta el mask y sólo anuncia los ausentes. La razón escrita
en el anuncio es **5**, sin copiar la razón/contexto del evento 9. El serializer
de razón ya cerrado toma su rama default sin subcuerpo para ese discriminador.
El registro Go actual sólo acepta razones de actor 0/1/2/3/4/6/9: habilitar la 5
requiere sus fixtures cruzados y resolución de creación, no sólo aceptar un enum.

La marca de presencia después del anuncio impide repetir el mismo hijo cuando
se invoca de nuevo antes de recibir la respuesta. El snapshot tardío, rechazo,
retirada del grupo y desaparición de su referencia necesitan conservar esa
propiedad al sustituir el mask por slots/generaciones de Go.

El export previo `decompile-f01ba250cd.json` también contiene `0x343460`, update
automático del supporter con sus tiempos y llamada al mismo camino. No conectar
un timer fijo por grupo: falta cerrar qué significa su predicado `0x3422D0`,
cuándo se limpia el mask y el contrato de rechazo/retirada.

## Decisión de arquitectura y pruebas pendientes

El layout nativo copia registros de 0x508 bytes por miembro, incluidos buffers
de 0x401 y 0x81 bytes. El nodo sitúa otros campos alrededor de +0x64C8; no hace
falta replicar esos buffers y su máximo implícito en cada grupo Go. Conservar
referencias a los datos inmutables y sólo identidad de ocurrencia, pose necesaria
y slots pendientes/vivos. El ahorro de esa representación deberá medirse con
el mismo contenido una vez aceptada la capacidad, sin extrapolarlo a toda Zone.

Antes de conectar evento 9: cerrar el origen de la referencia activa y de su
índice de miembro, los campos de la identidad cacheada y el ajuste del motor;
probar pérdida/rechazo de un hijo sin liberar la unidad del grupo ni cambiar
los IDs de sus hermanos, repetición antes de respuesta, retirada durante espera
y reemplazo con razón 5. También conservar los gates de handler/torre/calendario
sin cambiar active ni la cola del spawner padre.
