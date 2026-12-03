# Espacio ocupado por archivo y carpeta

**Storage → Disk usage tree** permite elegir un directorio y pulsar **Scan
directory**. El árbol muestra archivos y carpetas de mayor a menor espacio
asignado en cada nivel. Las carpetas se expanden con una consulta al mismo
snapshot. El resumen de discos y volúmenes conserva su acceso viewer. Los
nombres y tamaños del árbol requieren admin. El campo de ruta tiene un
indicador de foco en su contenedor, que incluye el icono del disco.

Las rutas son las de Files. `/` corresponde a `COREOPS_FILES_ROOT`. El selector
sugiere los puntos de montaje reportados por Storage. Para analizar un volumen
montado bajo otra ruta, se selecciona ese montaje como raíz del análisis.
Se usa la cuenta CoreOps o el lector Unix existente si se habilitó
`files-system-read`. Se consultan metadatos Linux, con exclusión de los datos
privados de CoreOps, symlinks, dispositivos y montajes descendientes. Las
carpetas se abren por descriptor y se comprueba su identidad antes de leerlas.

`GET /api/v1/storage/usage?path=/...` inicia una captura y deja constancia de la ruta en el audit. Para expandir o paginar,
`GET /api/v1/storage/usage/{snapshot}?node=...&offset=0` devuelve hasta 50 hijos
ordenados. Hay hasta tres capturas de diez minutos por instancia del lector,
con un análisis concurrente. Se limita la lectura a 8 segundos, 200000 entradas
y 64 niveles. Los resultados parciales mantienen la etiqueta correspondiente.
El total usa bloques asignados de 512 bytes, como `du`, e incluye los bloques de
los directorios. Los enlaces duros del mismo inode se cuentan una vez en la
primera ruta visitada. El total puede diferir del espacio ocupado del volumen
por datos ocultos a la cuenta, metadatos del filesystem, reflinks y archivos
borrados que siguen abiertos.

Las pruebas cubren rutas fuera de alcance, roles, sockets privados, capturas
caducadas, enlaces duros, archivos dispersos y la expansión en móvil y escritorio.
