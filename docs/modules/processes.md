# Procesos de Linux

**Monitoring → Processes** muestra CPU del host, memoria usada y procesos visibles
con PID, usuario, estado, hilos y RSS. La tabla empieza por CPU descendente, se
puede ordenar por cualquier columna, filtrar por nombre, PID o usuario y agrupar
por proceso padre. El filtro del árbol incluye los antecesores del resultado.
**Pause** conserva la última muestra. La frecuencia inicial viene de Settings y
se puede pedir una muestra manual. La vista ocupa el ancho disponible junto
al menú. En móvil se mantienen visibles nombre, PID, CPU y RSS; el usuario,
el estado y los hilos aparecen bajo el nombre.

`GET /api/v1/monitoring/processes` requiere operator o admin. El backend lee
`/proc/stat`, `/proc/meminfo` y los ficheros `stat` y `status` de cada PID.
Calcula la CPU de un proceso con los ticks de usuario y sistema entre dos
muestras, como porcentaje de la capacidad total del host. Compara PID y tiempo
de arranque para detectar reutilización de PID. Los procesos nuevos muestran CPU
como no disponible hasta disponer de dos muestras. La RAM de cada proceso es
RSS en bytes y porcentaje de la memoria total, e incluye páginas compartidas.
El usuario efectivo se resuelve con `/etc/passwd` o su UID numérico.

Recogida bajo demanda, una muestra concurrente y caché de un segundo. Una
consulta inicial toma dos lecturas separadas por 400 ms. La muestra marca
cobertura parcial si se agota el máximo de 32768 PID o se detectan lecturas
incompletas. La visibilidad depende del namespace y del montaje de `/proc`.
La capacidad expone el nombre del proceso y mediciones. Los argumentos,
entorno y señales a procesos quedan fuera de la interfaz.

Las pruebas contrastan muestras reales de Linux, roles y cálculo de CPU con
reutilización de PID. Los escenarios web recorren filtro, orden, árbol y pausa.

[Referencia de interacción de btop](https://github.com/aristocratos/btop)
