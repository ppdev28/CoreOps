# Explorador de archivos

Desde 2026-11-22, Files protege además `terminal-passwords.json` y
`.terminal-passwords.key` del directorio de datos: no permite preview,
download-ticket o borrado por ruta directa/hard link, ni upload a esos nombres
en el directorio privado. No cambia el acceso a archivos ordinarios del mismo
nombre fuera de él ni la autoridad de la shell admin. Ver [Terminal](terminal.md).

Admin exclusivo, configuración `COREOPS_FILES_ROOT` y permisos de la cuenta del
servicio. Backend en `files*.go`, cliente `lib/files.ts`, vista persistente
`FileExplorerView.tsx`; [contrato original](../../backend/README.md#file-explorer).
Las transferencias/directorio siguen montados al navegar y no suspenden Terminal.

Los administradores pueden usar **Share with Funnel** desde el visor web o
elegir un archivo en **Tools → File sharing**. La publicación crea una copia
temporal revocable tras confirmación. [File sharing](file-sharing.md).

## Lectura de todo el host — 2026-12-02

En la instalación Ubuntu, ejecutar una vez `sudo coreops-setup --add files-system-read`
desde SSH. Requiere la raíz Files `/`. Los administradores pueden listar,
previsualizar y descargar archivos normales aunque un directorio sea privado
para el usuario del API. Se aplica a rutas y volúmenes visibles para Linux.

La unidad `coreops-files-read.service` usa `CAP_DAC_READ_SEARCH`, un montaje
de sólo lectura y un socket Unix propiedad de root, accesible al grupo CoreOps.
Recibe consultas de lectura del API, que exige admin. No recibe sesiones ni
credenciales HTTP del navegador. La descarga mantiene un ticket de un uso
ligado a una sesión válida y verifica la versión antes de abrir el flujo.

Quedan protegidos los directorios privados de identidad y configuración de
CoreOps, los alias de archivos protegidos conocidos y los enlaces mágicos de
procfs. Se abren archivos regulares; el modo conserva restricciones del
kernel y del montaje. Desde 0.1.3, **File sharing** también puede preparar
copias de esos archivos. [Detalles de la publicación](file-sharing.md).
La capacidad amplía el acceso privado al contenido del host para todos los
administradores CoreOps. [Instalación](../installation.md#lectura-de-todo-el-host).

## Subida y borrado en directorios privados

Con CoreOps 0.1.3, `sudo coreops-setup --add files-system-write` habilita también
`files-system-read`. Los administradores pueden subir archivos nuevos y borrar
archivos regulares en directorios privados del host. El explorador consulta los
permisos del proceso que ejecutará la operación. Las rutas privadas de CoreOps
siguen protegidas y los volúmenes de sólo lectura conservan sus restricciones.

Un segundo socket Unix da acceso a un proceso dedicado con
`CAP_DAC_OVERRIDE` y `CAP_FOWNER`. El API revalida el rol y registra la
autorización en el audit antes de enviar cada subida o borrado. Las subidas
crean un archivo nuevo con modo 0600 y propietario root. El filesystem debe
admitir `O_TMPFILE` y enlaces duros para publicar de forma atómica sin
sobrescribir archivos. El borrado conserva la precondición de versión y el
límite a archivos regulares.

## Permisos por carpeta — 2026-12-02

El rol admin autoriza las operaciones de Files. La cuenta Linux del servicio
necesita además derechos sobre los directorios. La API distingue una denegación
Linux de un symlink rechazado. `coreops-setup --files-read-dir RUTA` y
`--files-write-dir RUTA` aplican ACL POSIX puntuales para la cuenta del servicio,
con recorrido de antecesores cuando sea necesario. Se abren los directorios sin
seguir symlinks y se comprueba que la máscara no amplíe permisos de terceros.
Las ACL se aplican al directorio indicado, sin recorrer su contenido ni añadir
ACL por defecto. Files y File sharing consumen los mismos permisos Linux.
[Configuración de Ubuntu](../installation.md#permisos-de-la-instalación-011).

## Visor de archivos — 2026-11-17

Pulsar el nombre de un archivo abre un diálogo de sólo lectura, con cierre Escape,
foco acotado, descarga y texto copiable/con ajuste de líneas. Texto UTF-8 hasta
256 KiB con aviso si queda contenido; imágenes PNG/JPEG/GIF/WebP hasta 8 MiB.
Otros binarios/codificaciones ofrecen descarga. HTML/SVG/scripts se representan
como texto: no iframe, HTML ejecutable ni URLs remotas de contenido.

`GET /api/v1/files/preview?path=…&version=…` exige admin y la versión del listado.
Respuesta JSON `{path,kind,mediaType?,content?,size,truncated,reason?}`; imágenes
en base64, texto literal. No-store, cuatro lecturas simultáneas, `os.Root`, nofollow
final, sólo archivos regulares, comprobación de versión antes/después (409 si
cambia), exclusión por inode de identidad/lock/audit activos. Lecturas auditadas
sin contenido. La UI cancela al cerrar y libera URLs Blob. El visor no edita.

## Eliminación de archivos

`DELETE /api/v1/files` recibe JSON `{path,version}`. Cada fichero regular en el
listado incluye un identificador opaco de inode/tamaño/mtime/modo. Se comprueba de
nuevo antes de borrar: si cambió devuelve 409 y exige refrescar/revisar. Se abre
el directorio padre por descriptor dentro de `os.Root` y se desvincula sólo esa
entrada con `unlinkat(flags=0)`, que nunca hace rmdir aunque la entrada se
sustituya concurrentemente por un directorio vacío. No se siguen symlinks finales,
no hay borrado recursivo ni comandos shell.
Directorios, dispositivos, symlinks y raíz se rechazan. La operación usa el escritor configurado y respeta los montajes de sólo lectura. Los archivos activos de identidad, lock y auditoría CoreOps se protegen
también al acceder por hard links.

La UI muestra botón Delete por archivo regular, exige confirmación siempre con
raíz/ruta/consecuencia permanente, bloquea duplicados y sólo elimina la fila tras
un resultado correcto. No hay papelera ni deshacer. Los fallos se mantienen visibles
sin depender de notificaciones. Preserva uploads/downloads y filtros/directorio.

401 anónimo; 403 rol/permiso/archivo CoreOps protegido; 400 input o tipo no admitido;
404 ausente; 409 versión cambiada; 200 `{ok:true,path}` tras unlink. Auditoría de la
ruta lógica y resultado. No se guarda contenido de archivos en audit. Como cualquier
unlink por nombre, un escritor externo puede sustituir una entrada entre la última
inspección y unlink: la comparación de versión no es una transacción con procesos
ajenos. Los descriptores mantienen la resolución confinada; no prometer atomicidad
frente a todos los cambios externos o borrado seguro de datos del dispositivo.

Validar con archivos desechables: autenticación, rutas, symlinks/traversal,
precondiciones, permisos, protección de identidad y resultado real. UI: confirmación
incluso con confirmaciones opcionales desactivadas, fallo/pending/éxito y móvil.
Nunca borrar archivos reales del sistema para probar la capacidad.
