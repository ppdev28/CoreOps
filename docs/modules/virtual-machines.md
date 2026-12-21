# Máquinas virtuales

**Virtual machines** lista los invitados de `qemu:///system` con su estado y
permite arrancarlos o apagarlos (operator/admin) cuando la capacidad `libvirt`
está activa. Desde 0.1.6 el rol admin dispone de **Create VM**, un diálogo
con pocas opciones pensado para crear un invitado en segundos.

## Creación sencilla — 2026-12-19

Campos: nombre, medio de instalación (ISO de un pool de libvirt o disco vacío),
sistema operativo (Linux, Windows u Other, deducido del nombre de la ISO) y un
tamaño predefinido. Small = 1 vCPU, 2 GiB de RAM y 20 GiB. Medium = 2 vCPU,
4 GiB y 40 GiB. Large = 4 vCPU, 8 GiB y 80 GiB. Custom permite fijar los tres
valores. Windows usa al menos 64 GiB. La red sólo se muestra si hay varias
redes activas y, por defecto, se arranca la máquina al crearla.

`GET /api/v1/virtual-machines/create-options` y `POST /api/v1/virtual-machines`
son sólo admin. Las opciones informan de las ISO de pools `dir` activos, las
redes activas, CPU y memoria del host, espacio libre del pool `default` y si
existe `swtpm`. Si falta acceso de gestión a libvirt, el pool `default` o una
red, devuelven `available: false` con el motivo y el diálogo no permite crear.

El backend valida el cuerpo JSON estricto (16 KiB), el nombre
(`[A-Za-z0-9][A-Za-z0-9_.-]{0,62}`), CPU hasta los del host, memoria entre
256 MiB y la total del host, disco de 1 a 4096 GiB, y que la ISO y la red
pertenezcan a las listas obtenidas de libvirt en la misma petición. No se
aceptan rutas arbitrarias. Una sola creación a la vez (409 si hay otra).
El audit registra nombre, sistema y recursos.

Pasos: `vol-create-as` de un qcow2 `<nombre>.qcow2` en el pool `default`,
`define` de un XML generado con `encoding/xml` y `start` opcional. Si el
nombre o el volumen ya existen responde 409. Si `define` falla, el volumen se
borra. Si falla el arranque, la máquina queda creada y la respuesta incluye
`startError`. El disco es thin-provisioned: se avisa si supera el espacio libre.

Plantilla del dominio: KVM, q35, UEFI con selección automática de firmware,
CPU `host-passthrough`, disco con `boot order` 1 y CD-ROM SATA de sólo lectura
con orden 2, para que el instalador arranque mientras el disco esté vacío.
VNC escucha sólo en `127.0.0.1`; la respuesta indica la dirección de
`domdisplay` para abrirla con virt-manager o un túnel SSH. Linux y Other usan
virtio (disco, red, vídeo, RNG y canal del agente QEMU). Windows usa disco
SATA y red e1000e para instalar sin drivers adicionales, Secure Boot, SMM,
enlightenments Hyper-V, reloj local y TPM 2.0 emulado si `swtpm` existe.

Sólo hosts x86_64. No se incluyen todavía: borrado de máquinas, consola web,
cloud-init ni plantillas.

## Importar un disco existente — 2026-12-19

Desde 0.1.7 el diálogo tiene dos orígenes: **Install from ISO** e **Import
existing disk**. Las opciones refrescan los pools `dir` activos
(`pool-refresh`) y ofrecen sus volúmenes `.qcow2`, `.img` y `.raw` con formato
qcow2 o raw según `vol-dumpxml`, excluyendo los que ya usa algún dominio
(`domblklist`). El cuerpo admite `sourceDisk`, incompatible con
`installImage`, y `firmware` (`uefi` por defecto o `bios`). Al importar, el
diálogo propone BIOS, porque las imágenes precompiladas como Kali QEMU usan
MBR. El disco se usa en su ubicación, sin copiarlo ni crear volúmenes, y
CoreOps nunca lo borra, ni siquiera si falla `define`. Con BIOS no se añaden
Secure Boot ni SMM.

QEMU (`libvirt-qemu`) necesita poder atravesar la carpeta del disco. En
`ppserver` se concedió sólo paso a `/home/pepe` con
`setfacl -m u:libvirt-qemu:--x /home/pepe` para usar `~/Downloads`. Si el
arranque falla por permisos, la VM queda definida y la respuesta incluye
`startError`.

## Editar una VM existente — 2026-12-21

Desde 0.1.8 cada máquina de la lista tiene un botón **Settings** (sólo admin)
que abre un diálogo para ajustar su configuración persistente. `GET
/api/v1/virtual-machines/{name}/config` (admin) lee la definición inactiva con
`virsh dumpxml --inactive` y `dominfo`: vCPUs actuales y máximas, memoria
actual y máxima (convertidas a MiB según la unidad del XML), autostart,
persistencia, estado, título y descripción, además de los límites del host
(`hostCpus`, `hostMemoryMiB`). `PUT /api/v1/virtual-machines/{name}/config`
(admin) aplica sólo los campos presentes en el cuerpo (punteros opcionales).

La validación exige `1 ≤ vCPUs ≤ máx ≤ CPUs del host` y `256 MiB ≤ memoria ≤
máx ≤ total del host`. Los cambios se aplican con `--config` (definición
persistente) respetando el orden para que el valor actual nunca supere el
máximo: al subir se fija primero el máximo y luego el actual; al bajar, al
revés. Con la VM encendida, los valores *actuales* de CPU y memoria se
intentan también en vivo (`--live`, best-effort) y los *máximos* se avisan
como pendientes de reinicio. `autostart` usa `virsh autostart [--disable]`;
`title` y `description` usan `virsh desc --config`. Sólo se editan dominios
persistentes; los transitorios se rechazan. La operación comparte el mutex de
creación (`vmCreateMu`) para serializar cambios en libvirt y registra auditoría
con el resumen de los valores objetivo.

No se editan todavía: discos, interfaces de red, firmware ni dispositivos; para
eso sigue siendo necesario `virsh edit` o virt-manager.

## Validación

`virtual_machine_config_test.go` cubre la conversión de unidades de memoria, el
parseo de `dumpxml`/`dominfo`, el rechazo de valores fuera de rango, las
actualizaciones parciales y el orden de las llamadas a `virsh` (máximo antes que
actual al subir). `virtual_machine_create_test.go` cubre opciones con un `virsh`
simulado,
validación, XML por sistema, conflictos, rutas arbitrarias, limpieza del
volumen y fallo de arranque. Los XML generados se validaron con
`virt-xml-validate`. El escenario web `admin creates a virtual machine`
comprueba la deducción de Windows por ISO, el tamaño y el cuerpo enviado.
`admin imports an existing qcow2 disk` cubre la importación con BIOS. La
imagen real de Kali 2026.3 se importó con el código del backend y arrancó
hasta la pantalla de inicio de sesión.
