# Compartir archivos con Tailscale Funnel

En **Tools → File sharing**, un administrador puede seleccionar un archivo del
servidor, elegir una duración y confirmar la publicación. En web también puede
usar **Share with Funnel** desde el visor de Files. **Active links** muestra el
enlace, su caducidad y los botones para copiarlo y revocarlo. Cualquiera que
reciba el enlace HTTPS puede descargar el archivo sin cuenta CoreOps o Tailscale.
El DNS y el certificado públicos pueden tardar unos minutos en estar listos.

Cada enlace publica una copia del archivo en el momento de la confirmación.
Editar o borrar el original deja esa copia disponible hasta su caducidad o
revocación. Los enlaces duran de 5 minutos a 24 horas, con 1 hora por defecto
en la interfaz. CoreOps cierra el túnel al caducar o revocar el último enlace.
Un reinicio de CoreOps o la pérdida de la sesión de Funnel invalida los enlaces
activos. Los archivos temporales se liberan al cerrar sus descriptores.

## Activación en Ubuntu

1. Instalar el paquete que incluya esta función y añadir la capacidad `funnel`
   con `scripts/install-system.py --package <archivo.deb> --add funnel`.
   Con la versión ya instalada, ejecutar `sudo coreops-setup --add funnel`.
   Esta capacidad permite sólo `coreops-funnel check` y `coreops-funnel serve`.
2. Conectar Tailscale y habilitar MagicDNS, certificados HTTPS y el atributo
   `funnel` para ese nodo en la política del tailnet. Shields Up debe estar
   desactivado. La pantalla muestra el requisito que falta si la comprobación
   del daemon falla.
3. Elegir un archivo dentro de `COREOPS_FILES_ROOT`. Desde 0.1.3, con
   `files-system-read` activo, Funnel puede preparar copias de archivos en
   directorios privados del host. Las instalaciones con raíz acotada usan
   los permisos de la cuenta `coreops`.

El helper comprueba la política y busca un puerto HTTPS libre entre 10000,
8443 y 443, en ese orden. Si todos están ocupados o prohibidos muestra el
conflicto. Añade una sesión de primer plano con `If-Match` para conservar las
configuraciones Serve y Funnel existentes y detectar cambios concurrentes.
Mientras la sesión está activa, tailscaled reenvía a
`/run/coreops-funnel/download.sock`, creado por systemd en un directorio propiedad
de root. El servicio recibe el descriptor para atender descargas. El permiso
`tailscale` de Settings se configura por separado.

## Contrato y límites

- `GET /api/v1/shares` devuelve `{ready,reason?,shares}`.
- `POST /api/v1/shares` acepta `{path,version,expiresIn}`. Usa el path y la versión
  del listado Files y devuelve 201 con `{id,name,size,url,expiresAt}`. El archivo
  debe ser regular y permanecer estable durante la copia. El lector verifica
  la versión y los metadatos de cambio del inode. El API exige haber recibido
  la copia completa y verificada antes de abrir Funnel. Cambios del archivo
  devuelven 409 y requieren volver a elegirlo.
- `DELETE /api/v1/shares/{id}` revoca el enlace y devuelve 200 con `{ok:true}`.
  Las tres operaciones requieren admin. Crear y revocar revalidan su sesión bajo
  el bloqueo de identidad y registran una intención durable con el ID del enlace.
  El token, la URL pública y el contenido no se incluyen en el audit de CoreOps.
- El socket de descarga atiende GET/HEAD del enlace y admite rangos. Sirve contenido
  como adjunto y comprueba el token y su caducidad en cada petición. Un enlace
  revocado o desconocido no da acceso a archivos y la descarga en curso pierde
  acceso al descriptor. Los datos ya descargados quedan en poder del destinatario.
- Límites de 2 GiB por archivo, 8 GiB de almacenamiento temporal de enlaces, 16
  enlaces y ocho descargas simultáneas. Se excluyen enlaces finales simbólicos,
  hard links, archivos especiales, datos privados y configuración de CoreOps.

[Requisitos y comportamiento de Funnel](https://tailscale.com/docs/features/tailscale-funnel)
