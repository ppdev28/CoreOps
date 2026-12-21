# Codex Handoff

## Edición de VMs y release 0.1.8 — 2026-12-21

Release `v0.1.8` (`6e072b6`) publicada en GitHub y APT (`gh-pages`
`491e015`, Valid-Until **2027-01-04 13:36 UTC**). Renovar con `--previous
dist/releases/v0.1.8/repository` y conservar los archivos de portada de
`apt/` (`index.html`, `fingerprint.txt`, `install-from-apt.py`). La firma usa
la subclave del almacén `~/.local/share/coreops-signing/apt-sign`. `ppserver`
ejecuta 0.1.8 (`/api/v1/health/live` → `6e072b6`). Nuevos endpoints admin
`GET`/`PUT /api/v1/virtual-machines/{name}/config` para editar recursos y
ajustes de una VM. Pendientes: borrado de VMs, consola web y cloud-init.


## Importación de discos de VM — 2026-12-19

Release `v0.1.7` (`0409b30`) publicada en GitHub y APT (`gh-pages`
`2ff3379`, Valid-Until **2027-01-02 19:11 UTC**). Renovar con `--previous
dist/releases/v0.1.7/repository` y conservar los archivos de portada de
`apt/`. `ppserver` ejecuta 0.1.7. El disco de Kali sigue en
`~/Downloads` sin VM definida: el usuario puede importarlo desde la UI.
Pendientes: borrado de VMs, consola web y cloud-init.

## Máquinas virtuales — 2026-12-19

`e7457c3` en `develop` añade la creación sencilla de VMs (admin). La
release `v0.1.6` referencia `4d466a3`; paquetes y repositorio firmado en
`dist/releases/v0.1.6/`, publicado en `gh-pages`. Valid-Until
**2027-01-02 18:00 UTC**: renovar antes con `--previous
dist/releases/v0.1.6/repository`. Al copiar a `gh-pages`, conservar
`apt/{index.html,fingerprint.txt,install-from-apt.py}`, que no genera el
script. `ppserver` ejecuta 0.1.6 desde APT. Pendientes del módulo: borrado
de VMs, consola web y cloud-init. [Guía](modules/virtual-machines.md).

## Procesos y uso de disco — 2026-12-03

`feature/processes-storage-tree` parte de `develop` en `0502a7a`.
Los procesos se muestrean bajo demanda y sin datos de argumentos o entorno.
`linuxusage.Store` mantiene las capturas del árbol tanto en la API como en el
lector Unix si está configurado. Preservar el rol admin para el árbol, la raíz
de Files y el aislamiento de cada montaje. La navegación móvil reutiliza
Monitoring y Storage del shell existente.
[Procesos](modules/processes.md) · [Storage](modules/storage.md).

Los cambios fueron integrados en `develop`. La release recomendada
`v0.1.5` referencia `0454617` e incluye las correcciones de dependencias
detectadas tras preparar 0.1.4. Las dos comprobaciones de GitHub y las
pruebas locales pasaron para el código publicado.

La generación firmada `dist/releases/v0.1.5/repository` está en
`gh-pages` (`70926a5`). Valid-Until **2026-12-17 12:00 UTC**. APT comprobó
ambas arquitecturas con el keyring original e instaló 0.1.5 en
`ppserver`. El API y los sockets de lectura y escritura están activos.


## Archivos y permisos del host en CoreOps 0.1.3 — 2026-12-02

El lector de Files prepara la fuente para Funnel, comprobando la versión y
estabilidad del inode antes de verificar la copia que conserva el API. El
escritor opt-in tiene su propia unidad y socket. Mantener el API bajo la
cuenta dedicada y filtrar las operaciones privilegiadas por rol.
[Guía de archivos](modules/files.md#subida-y-borrado-en-directorios-privados).

El administrador actualiza por APT desde SSH y puede habilitar la escritura
una vez con `sudo coreops-setup --add files-system-write`. La auditoría real
de permisos del resto de módulos está registrada en [estado](current-state.md#permisos-efectivos-del-host-y-file-sharing--2026-12-02).

La release `v0.1.3` referencia `dc69461`. La generación firmada
`dist/releases/v0.1.3/repository` se publicó en `gh-pages` (`e99a5f2`),
con Valid-Until **2026-12-16 13:21 UTC**. APT verificó la firma con la
clave de producción instalada y el contenido de ambos paquetes.


## File Explorer en CoreOps 0.1.2 — 2026-12-02

La capacidad opt-in `files-system-read` requiere la raíz `/` y abre un
socket privado a un lector con `CAP_DAC_READ_SEARCH`. No otorgar esa
capacidad al API principal. El gateway conserva los controles admin y la
validación de sesión al consumir tickets de un uso. Reusar las unidades y
[la guía de Files](modules/files.md#lectura-de-todo-el-host--2026-12-02).
La actualización y la activación del servicio quedan a cargo del administrador
del servidor, desde SSH independiente.
La release `v0.1.2` referencia `d4be3e3`. El índice firmado está en
`dist/releases/v0.1.2/repository`, publicado por `gh-pages` (`7fa4bd0`).
Valid-Until: **2026-12-16 13:02 UTC**. APT confirmó 0.1.2 como candidato
y los bytes de ambas arquitecturas contra el repositorio HTTPS.

## CoreOps 0.1.1 — acceso al host — 2026-12-02

Se mantiene la rama `feature/tailscale-funnel-sharing`. La actualización
por APT y el ajuste de permisos del host corresponden al administrador.
[Guía de configuración](installation.md#permisos-de-la-instalación-011).
El paquete conserva el usuario dedicado y la política persistida. Los flags
nuevos de `coreops-setup` son opt-in y se ejecutan una vez desde SSH.
El repositorio firmado mantiene los paquetes 0.1.0 como generación anterior.
El recuento de Docker que motivó la revisión coincidía con el daemon local.
La primera generación de 0.1.1 se publicó en `gh-pages` (`31ce2c2`),
firmada con la misma clave. El tag `v0.1.1` referencia `18c9b31`.
Dir de la generación firmada: `dist/releases/v0.1.1/repository`.
Valid-Until: **2026-12-16 11:17 UTC**. APT HTTPS confirmó candidato 0.1.1,
sin actualizar el paquete instalado en el servidor.

## Publicación APT 0.1.0 — 2026-12-02

APT ya está publicado, registrado en Ubuntu y probado sobre HTTPS. El tag
`v0.1.0` referencia `1e3dd31`. La rama `gh-pages` publica el directorio
`apt/` con `.nojekyll`. Reutilizar ese origen y la huella
`426A89F4BA7E0F74C81ADA593A7E13181B6D65F8`. No regenerar la clave para
renovar los índices.

En el servidor, la clave de certificación y la subclave de firma están
protegidas por frase de paso en almacenes GPG separados bajo
`~/.local/share/coreops-signing/`. El almacén `apt-sign` contiene la subclave
de publicación. No copiar material privado a GitHub ni a los artefactos.
La generación local firmada está en `dist/releases/v0.1.0/repository`.
Conservarla con `--previous` para mantener los paquetes e índices por hash.
Actualizar sólo el contenido APT del branch `gh-pages` al publicar.
Valid-Until inicial: **2026-12-16 10:00 UTC**. Renovación manual.
[Guía](installation.md#repositorio-apt-de-producción--2026-12-02).

## File sharing con Tailscale Funnel — 2026-12-02

La rama de trabajo es `feature/tailscale-funnel-sharing`, creada desde el checkout
actual de `main`. Revisar [la guía de File sharing](modules/file-sharing.md) para
contrato, activación y límites de enlaces. La autorización del paquete es
`--add funnel` y mantiene los permisos previamente configurados. El backend usa
una copia temporal, y el helper limita el proxy a un socket privado y una sesión
foreground con revisión de Serve. Todos los enlaces caducan al reiniciar CoreOps.

El host de integración tiene Tailscale 1.104.7, Funnel habilitado y el 10000 libre
en la comprobación de sólo lectura. La activación del paquete en el servicio
instalado y una descarga desde Internet siguen pendientes. Evitar migrar otra vez
la identidad y preservar las rutas Tailscale ya configuradas.
Artefacto comprobado: `dist/packages/coreops_0.1.0~dev20261202.1_amd64.deb`.
Desde SSH independiente, ejecutar `python3 scripts/install-system.py --package
dist/packages/coreops_0.1.0~dev20261202.1_amd64.deb --add funnel`.
El dry-run reconoce la capacidad y conserva los permisos previos.

## Entregas registradas en Git — 2026-11-23

El trabajo pendiente desde `5f2d7f4` se ha consolidado en 12 commits por
funcionalidad en develop, incluida documentación compartida. No quedan entregas
anteriores por comitear; las menciones «sin commit» de las entradas históricas
reflejan el momento de su validación. Consultar `git log --oneline 5f2d7f4..HEAD`.
No se ha hecho push ni cambiado el runtime durante esta consolidación.

Los contenidos funcionales/pruebas son los ya validados; se verificó además la
compilación Go de los cinco índices intermedios con cambios de composición.
Mantener las instrucciones operativas de Services que siguen: los commits no
sustituyen la activación local del paquete/capacidad con sudo. Los artefactos
.deb, binarios y datos de identidad siguen fuera de Git.

## Services y permiso del servicio dedicado — 2026-11-23

Continuar develop y preservar cambios previos. Leer [Services](modules/services.md)
y [validación](services-permissions-validation-2026-11-23.md). Start/stop/restart
ya no invocan systemctl directamente: helper root fijo check/apply por stdin,
capacidad services explícita, archivos/alias canónicos confiables, protecciones
CoreOps/energía, rol operator/admin fresco bajo flock e intención durable previa.
La UI deshabilita si falta permiso y muestra errores incluso sin notificaciones.
`--add services` une con la política previa; `--enable` sigue reemplazándola.

Paquete amd64 final `dist/packages/coreops_0.1.0~dev20261123.1_amd64.deb`. Instalar
como pepe por SSH independiente: `python3 scripts/install-system.py --package dist/packages/coreops_0.1.0~dev20261123.1_amd64.deb --add services`.
No migrar identidad de nuevo, no instalar helpers /usr/local para el paquete y
no actualizar desde su propia Terminal. Sudo local es interactivo, activación
pendiente. Instalado actual **0.1.0~dev20261123**, usuario coreops, servicio activo;
las notas antiguas de no instalado/versión22 son históricas. No tocar ALSA u otras
unidades del usuario para validar; sólo se leyó metadata ALSA active/exited.

Go race/vet/build y 36 Python, web formato/fronteras/build y 22 UI correctos;
paquete inspeccionado y test root en contenedor con sudo/API reales y systemctl
simulado: unión permisos, identidad intacta, éxito/despachos/rechazos correctos.
No es validación de acciones de systemd PID 1 host. Sin commit/push/APK.

## Jerarquía de UI — 2026-11-23

Continuar develop, preservar todo lo anterior. Leer [visual](ui-style.md) e
[informe](ui-hierarchy-validation-2026-11-23.md). Tipografía existente Inter Variable
con escala/peso claros, mono técnico, CardHeader h2 compartido, tonos/divisores y
sombra discreta. Dashboard y ContainerDetail mejorados; hierarchy.css es la capa
compartida/inspect y dashboard.css mantiene su composición. No reponer reglas
que igualen títulos/captions ni recolorear fuentes/estados con paletas fijas.

Formato/fronteras/build correctos; 25 UI (todas las vistas/ocho tamaños/roles/
temas/terminal) y revisión visual de 15 vistas por fase, más 30 casos largos de
cinco pestañas/320–1920px. Capturas privadas en /tmp/coreops-hierarchy-review.
No nuevos tests que reflejen CSS ni cambios backend/API/infraestructura.

El usuario ya instaló coreops.service: 0.1.0~dev20261122, usuario/grupo coreops,
8082 activo. Las notas previas de instalación pendiente son históricas. Vite 5173
también sigue activo y recibe los cambios fuente. Actualizar assets empaquetados
con APT desde SSH independiente; no repetir migración ni usar Terminal de CoreOps
para actualizar su propia unit. Sudo interactivo necesario en esta sesión.
Sin commit/push/publicación ni APK.
Nuevo artefacto UI: dist/packages/coreops_0.1.0~dev20261123_amd64.deb. verify-deb y
Chromium/API empaquetada con datos reales de sólo lectura correctos 320/1440px,
identidad temporal retirada. Falta apt install de ese archivo por sudo local;
no pedir otra migración ni alterar usuarios/sesiones para probar apariencia.

## Servicio y APT — 2026-11-22

Continuar develop, conservar cambios previos. Leer [instalación](installation.md)
y [validación](system-install-validation-2026-11-22.md). Paquete amd64/arm64 listo en
dist/packages (ignorado), instalador un comando como usuario normal, setup root
con migración por PID/secretos/policy/rollback. El servicio usa coreops dedicado,
/usr/bin/coreops-api, /usr/share/coreops/web y /var/lib/coreops; no Vite/tmux/Node.
Helpers empaquetados seleccionados al compilar, desarrollo sigue /usr/local.

**Host todavía en runtime anterior**: instalación/migración necesita sudo local.
No reutilizar password CoreOps ni usar Docker para instalar en el host. Ejecutar
primero --dry-run; migración cierra terminales/trabajos. Una copia ya importada no
se sobrescribe con otro import. Respaldos/env de recuperación son root privados.
APT propio firmado elegido; generador/cliente preparados pero sin dominio, clave
de producción, licencia declarada ni publicación. No inventar una URL APT funcional.

CI ahora valida main/develop; packages.yml artifacts PR/manual. Se retiró deploy
SSH/reset-hard legacy. Go race/vet/build, 26 Python, paquetes, APT firmado y ciclo
dpkg/identidad correctos; root setup real en contenedor con systemctl simulado y
web/API real Chromium 320/1440. No systemd PID 1 real en host, TLS, arm64 físico,
APK, downgrade histórico, workflow remoto, commit o push.

## Restart del centro de control — 2026-11-22

Mantener develop y cambios anteriores. `deploy/coreops-power` sustituye systemctl
check-inhibitors=yes (también bloqueaba sesiones SSH del usuario al ejecutar como
root) por métodos logind WithFlags/flag 1, manteniendo inhibidores sin force/skip
ni fallback. Pruebas Python privadas no ejecutan infraestructura real. La versión
instalada sigue siendo la anterior: falta que un administrador ejecute
`sudo sh deploy/install-power-helper.sh pepe`. No requiere reiniciar API ni build
web/APK. Ver [energía](modules/host-power.md); no validar reiniciando el host.
Pruebas: 5 Python, Go race core/adaptador y handlers focalizados, 6 UI, shell y
diff check correctos. Sin commit/push. La causa se dedujo del comando instalado,
sesiones/capacidades reales, rechazos auditados y código oficial de systemd; no se
repitió el reboot real para capturar stderr.

## Security aplicado — 2026-11-22

Runtime actual `%0`: `/tmp/coreops-security-runtime-1ayzi8m_/coreops-api`, Go 1.26.11,
SHA probado; entorno/identidad/frontend conservados, scanner habilitado y health
proxy 200. Nuevas rutas sin sesión 401.

Continuar en develop, preservar toda la entrega anterior aceptada sin commit.
Leer [guía actual](modules/host-security.md), [validación](security-hardening-validation-2026-11-22.md)
y [registro](security.md). Las notas anteriores de revisión describen fallos que
esta entrega corrige: guard bajo identidad, audit durable/rotación/hash local,
no-store, evidencia/contexto, journal continuo paginado y jobs CVE reales.

Go mínimo 1.26.11/x/sys 0.44.0 y lock npm parcheados; scans locales limpios y nuevo
workflow. Go race/vet/build y regresiones, 13 Python, web formato/fronteras/build;
UI 160/163 + 3/3 retry con ERR_NETWORK_CHANGED confirmado. No interpretar retry
como una ejecución inicial perfecta. Scans reales host (1.594 paquetes) e imagen
local (71); no se mutó Docker/paquetes/servicios/SSH/Tailscale.

Root sigue pendiente: actualizar helper Security, activar sensores y perfil SSH
pepe con los comandos concretos del módulo. No usar Docker para eludir sudo ni
password CoreOps para sudo. Perfil SSH rechaza Match no revisados, valida clave
pública/config y programa rollback 5 min; verificar login cliente antes de keep.
Hay reinicio pendiente; no se ejecutó power ni se borraron kernels antiguos.
Trivy listo en /home/pepe/.coreops-tools/trivy y cache ~/.cache/coreops-trivy.

El monitor guarda security-monitor.json privado: no borrarlo para ocultar huecos.
Correlación/resultados de jobs son del proceso; journal es la historia retenida.
Audit ahora usa .audit.lock + hash/secuencia y cuatro archivos acotados: nunca
mezclar escritores antiguos ni afirmar protección frente a root/API comprometido.
Ver ruta del runtime final en informe. Sin cap sync/APK/commit/push.

## Filtros desktop y auditoría del slice Security — 2026-11-22

Continuar en develop y preservar cambios previos aceptados sin commit. Sólo CSS
Network desde 1024 px; móvil/tablet hasta 768 px verificados con PNG idénticos.
16/16 escenarios focalizados Network/Security, build/formato/fronteras web y
regresiones Go con race correctos. Ensayo SSH propio de loopback correcto; no se
señalizó una sesión del usuario. API/Vite de validación y credenciales temporales
retirados; frontend habitual sirve el CSS y el API activo no se reinició.

Leer [revisión](network-desktop-security-review-2026-11-22.md), [Security](modules/host-security.md)
y [registro](security.md). Hallazgos no corregidos: actor revocado durante consulta
Security aún puede despachar (SEC-13), fallo de audit no bloquea (SEC-06), journal
sin tailscaled/kernel y postura APT/fail2ban/UFW parcial. Reproducciones falsas por
overlay Go están fuera del checkout; no añadirlas como tests que normalicen esos
comportamientos inseguros. Al corregirlos escribir regresiones que exijan denegar.

API actual sigue compilada con Go 1.26.8; govulncheck v1.10.0 source/symbol reportó
16 IDs, 13 con traza, con HTTP/2/TLS/Windows a triar. JSON exit 0 no significa
limpio. pnpm audit: cuatro transitivos dev, uno high/tres moderate. SEC-14 requiere
slice propio de parches/CI/rebuild; esta tarea pidió revisión, no modificar SSH,
firewall, APT o dependencias. No confundir los dos avisos de política global SSH
observados con una intrusión confirmada ni emitir certificado de seguridad.

## Tailscale y Settings móvil — 2026-11-22

API activa en tmux `%0`: `/tmp/coreops-tailscale-runtime-_2hh1cds/coreops-api`,
binario probado verificado por SHA-256. Entorno, usuarios/sesiones y frontend
conservados; health proxy 200 y Tailscale sin sesión 401.

Reanudar en `develop`; conservar la entrega anterior aceptada sin commit. Leer
[estado](current-state.md), [Tailscale](modules/tailscale.md) e
[informe](tailscale-settings-validation-2026-11-22.md). Se añaden núcleo
`internal/tailscale`, adaptador Unix `adapters/tailscalelocal`, handlers admin,
componente Settings, helper Python opcional e instalador con sudoers exacto.
No tratar el helper como instalado: lectura real funciona, escritura da 403.
Una persona con sudo local puede ejecutar
`sudo sh deploy/install-tailscale-helper.sh pepe` y refrescar. No es una solicitud
para alterar la VPN; nunca validar desconectando el host real, cuya SSH usa
Tailscale. Login/preferencias/mutaciones se probaron con fakes; estado y UI con
socket real de sólo lectura y cuenta CoreOps temporal, ya retirada.

Responsive de las ocho secciones cubierto a 320–1440 px y Android simulado.
Go race/vet/build y web formato/fronteras/build correctos; helper 5/5. UI 153/154
iniciales + 1/1 repetido tras ERR_NETWORK_CHANGED confirmado en traza; 14/14
nuevos correctos. Sin cambios nativos ni APK. Incidencias del servidor de tests y
runtime final están en el informe. No usar la contraseña real suministrada anteriormente,
no regenerar usuarios/sesiones/claves, no instalar permisos mediante Docker ni
hacer commit/push sin nueva petición.

## Mejoras de operación — 2026-11-22

Reanudar en la rama real `develop` (comprobada, originalmente limpia); no cambiar
a main por las notas antiguas. Nueva entrega pendiente de commit/push: filtros e
iconos locales Applications, tabla Network agrupable con atribución por protocolo/
IP, contraseña cifrada de Terminal con pegado sin Enter y A−/A+ persistente Updates.
Leer [estado](current-state.md) y [validación](usability-validation-2026-11-22.md).

API nueva activa en tmux `%0`, binario
`/tmp/coreops-nov22-runtime-d9jkt3ft/coreops-api`. Se conservaron entorno, identidad
y frontend `%1`; health 5173 y rutas nuevas verificadas. No se usó ni se cambió la
contraseña real suministrada en conversaciones previas. El almacén de contraseñas
se crea sólo al guardar, no al arrancar/consultar metadata. No borrar ni regenerar
su clave si ya hay registros: falla cerrado y requiere recuperación deliberada.
Ver [Terminal](modules/terminal.md), [Files](modules/files.md) y security.md.

Los tests de UI nuevos son `usability.spec.ts` y `terminal-passwords.spec.ts`;
fixtures generales sólo devuelven saved:false para el estado de contraseña. Go
añade `network_ports_test.go` y `terminal_passwords_test.go`. Suite Go con race y
vet/build correctos; web formato/fronteras/build; 135/139 UI iniciales más 4/4
repeticiones por ERR_NETWORK_CHANGED de Chromium confirmado en trazas; 8/8 de
filtros/fuente tras el último ajuste, con una regresión adicional (140 casos
cubiertos). No ocultar
este límite como una ejecución completa sin incidencias. Integración real de sólo
lectura y PTY temporal correcta; recursos de validación ya cerrados/eliminados.

No se recompiló/sincronizó Android ni se aplicaron paquetes, reglas de firewall,
contenedores o permisos del host. El cifrado es del almacén del servidor, no un
Keystore ni una bóveda de extremo a extremo. Para el móvil se requiere reconstruir
el frontend, cap sync Android y APK en su toolchain. No introducir secretos o los
assets generados en Git; los 40 SVG/PNG fuente y sus LICENSE/NOTICE sí son parte
de esta entrega.

## Commits por funcionalidad — 2026-11-18

- `2cf3edd` — fix(mobile): bind login sessions to the selected server
- `b0aaf86` — feat(users): create persistent accounts from settings
- `13d57c1` — feat(host): add audited power controls for web and Android

Commits en `main`, sin push. Se exportó el índice de cada funcionalidad a un
checkout temporal para comprobar que cada commit construye el frontend por
sí solo; usuarios y energía también pasan sus pruebas Go focalizadas con race.
El informe de validación y los límites de sudo/APK permanecen documentados.

## Usuarios, móvil y energía — 2026-11-18

Trabajado sobre `main`, inicialmente limpio, sin cambiar de rama. Reanudar desde
la entrada nueva de [current-state](current-state.md) y las guías
[identidad](modules/identity-audit.md), [móvil](modules/mobile.md),
[energía](modules/host-power.md); no seguir las referencias históricas a develop.

Implementados usuarios HTTP/UI sólo admin y centro de control admin con
capacidades, hostname/boot ID, confirmación, revalidación y audit previo con fsync;
el núcleo y adaptador están en `internal/hostpower` / `adapters/linuxpower`.
Sin comandos de energía reales durante pruebas. API nueva activa en tmux `%0`,
binario `/tmp/coreops-admin-runtime-rkf2or4_/coreops-api`, configuración/identidad y
frontend `%1` conservados. Nuevas rutas sin auth dan 401 y health LAN da 200.

Móvil: usar `http://192.168.1.128:5173`; el puerto 8082 sólo escucha en loopback.
Servidor elegido prevalece sobre VITE default y token ligado al API. Android
toolbar emite evento local para abrir el centro, sin lógica privilegiada nativa.
Build web y cap sync Android completados; APK y dispositivo **pendientes** por
falta de Java/SDK/adb conectado. No afirmar que la contraseña real suministrada se
ha validado: se verificó conectividad y login con identidad temporal, sin copiar,
guardar o modificar esa contraseña.

Energía sigue deshabilitada por permisos del host. Helper/instalador revisables en
deploy; activación pendiente por sudo interactivo local:
`sudo sh ./deploy/install-power-helper.sh pepe`. Instalar no apaga ni reinicia.
Después refrescar capacidades; no habilitar suspensión si el host no la soporta.
126 escenarios UI correctos, Go race/vet/build correctos; últimos cambios Go
comprobados con regresiones focalizadas. [Informe](administration-mobile-validation-2026-11-18.md).

## Commits por funcionalidad y alcance de Logs — 2026-11-17

A petición del usuario, se registran todos los cambios pendientes en commits
separados, sin cambiar de develop ni hacer push:

- `c85a7de` — feat(dev): add persistent tmux development launcher
- `c97e959` — feat(files): add bounded read-only text and image previews
- `1a4d19c` — feat(terminal): open authenticated container TTY sessions
- `0beb034` — fix(observability): recover private stack configuration safely
- `cfd3824` — style(observability): distinguish navigation and improve spacing
- `82276a3` — fix(logs): freeze pending reads and source updates when paused
- `b0820ac` — feat(applications): inspect member containers with application context

La regla persistente de actualizar docs con cambios muy relevantes y los informes
de validación quedan en el commit de documentación de esta entrega. Consultar
Git para el hash actual. No se versionan secretos, generated/ ni binarios.
La separación de visor y Terminal se comprobó exportando ambos commits por
separado: typecheck TypeScript y pruebas Go focalizadas con race detector correctos.

Logs no es captura exhaustiva en tiempo real: snapshots, ventanas y permisos
limitan la cobertura. La comprobación actual encontró 175 archivos de catálogo,
164 legibles y 11 inaccesibles, más cuatro directorios que no se pueden listar.
Journal sin aviso de permisos en la consulta realizada; no implica cobertura total.
La prueba fue de lectura con una API/identidad aislada, ya retirada, sin ampliar
permisos. [Alcance y evidencia](modules/logs.md#cobertura-comprobada-el-2026-11-17).


## Logs, recuperación de Observability y Applications — 2026-11-17

Sobre el worktree existente de develop, sin descartar el visor/terminal ni el
launcher previo. Pause en Logs cancela una primera lectura pendiente sin crear un
snapshot nuevo ni refrescar fuentes al pausar; Resume/Refresh siguen operativos.
Observability tiene margen/separación/padding consistente y métricas en filas más
legibles. Applications muestra miembros reales por ID, casos ausentes/errores,
refresh y el mismo inspector de Containers con vuelta contextual. Acciones por
rol, confirmación y reconciliación del estado real, con errores persistentes.

Prometheus/Grafana no arrancaban por secretos desaparecidos que Docker convirtió
en directorios. Configuración privada recuperada, token de scraping nuevo coordinado
con CoreOps, ambos servicios recreados con sus volúmenes intactos; exporter sin
recrear. Los dos targets están up. Montajes rechazan rutas ausentes y configure.py
rechaza entradas malformadas sin reemplazar secretos. Launcher carga valores
opcionales sólo en backend respetando exports explícitos. Identidad intacta.

Grafana sigue en loopback: esta cuenta no puede configurar Serve y sudo necesita
autenticación interactiva. La configuración Tailscale existente se conserva.
No se amplió exposición de red ni se cambió la contraseña persistida en Grafana.
Guías: [Logs](modules/logs.md), [Applications](modules/applications.md),
[Observability](observability.md). Validado: formato/fronteras/build web; 115 escenarios UI contando dos repeticiones
previas, y 24/24 específicos tras el último ajuste; cinco pruebas Python,
promtool/Compose y loader Bash. Chromium/API aislada/Docker/Prometheus reales:
3 miembros, inspect/vuelta, pausa/resume, móvil y 2/2 targets, sin mutaciones de apps.
Identidad/API/Vite de prueba retirados. [Evidencia y límites](applications-logs-observability-validation-2026-11-17.md).

API actual en el panel Backend de tmux `coreops`, binario
`/tmp/coreops-dev.2dZfh1D5/coreops-api` y nuevas variables de observabilidad;
identidad y frontend 5173 conservados. Sin cambios Go adicionales ni commit/push.


## Visor, iconos y terminal Docker — 2026-11-17

Implementado en `develop`: Observability usa Radar y Monitoring conserva Activity
(web/Android); Files abre texto UTF-8 e imágenes raster en un visor de sólo lectura
con descarga para formatos no compatibles; Terminal de inspect/menú abre una shell
real del contenedor en el workspace persistente. Sólo admin y contenedor running,
sin elevar el usuario de la imagen ni enviar comandos/tokens en URL.

La terminal reutiliza auth/Origin/revocación/límites/audit existentes mediante un
puerto TTY independiente del SDK. Cerrar el attach Docker puede dejar procesos
vivos: usar `exit`, y conservar el aviso explícito. La PTY host conserva su cierre.
El visor limita bytes/concurrencia, exige versión del listado y no ejecuta HTML.
Guías actualizadas: [Files](modules/files.md), [Terminal](modules/terminal.md),
[Observability](modules/observability.md), [Security](security.md).

Validado: Go full race/vet/build; web formato/fronteras/build; 110 escenarios UI
superados contando dos repeticiones aisladas de fallos previos, más 7/7 pruebas
nuevas tras el último ajuste. Chromium/API aislada/Docker real comprobó visor,
UID/TTY/resize/persistencia y exit code. [Evidencia y límites](terminal-files-validation-2026-11-17.md).

API de desarrollo reconstruida en `/tmp/coreops-dev.2dZfh1D5/coreops-api`, panel
Backend de tmux `coreops`; entorno y hashes de users/sessions intactos, health y
rutas nuevas verificadas en 8082 y proxy 5173. Frontend previo conservado. API,
identidad y contenedor de prueba retirados; sin producción ni build nativo.
No se solicitó commit ni push.

Preferencia persistente del usuario registrada en `AGENTS.md`: cada cambio muy
relevante debe actualizar los docs aplicables y el estado/handoff. Se preservan
los cambios previos del launcher en `docs/development.md` y `scripts/`.


## Correcciones operativas — 2026-11-16

Cambios en develop tras `af69725`: ppserver/IP local, flecha de sidebar con anchura
real en tablet/escritorio, Create container/Compose desde Dashboard, borrado admin
de archivos regulares con confirmación/versión/audit y Updates mediante trabajos
202 con seguimiento. [Validación](operations-validation-2026-11-16.md).

Go race/vet/build y frontend formato/fronteras/build correctos; 95 escenarios web
superados (uno previo necesitó retry y pasó también aislado). Docker/archivos reales
verificados sólo con recursos desechables. API de desarrollo reconstruida con
identidad existente intacta: `/tmp/coreops-operations-api-verified`, log/PID en
`/tmp/coreops-operations-run/`; Vite sigue en 5173.

Updates aún requiere que una persona con sudo instale el helper acotado para la
cuenta `pepe`: `sudo sh deploy/install-updates-helper.sh pepe`. El proceso actual
no dispone de sudo sin contraseña; no se eludió ese límite ni se actualizó el host.
[Instalación y contrato](modules/updates.md), [Files](modules/files.md).


## Observabilidad Prometheus / Grafana — 2026-11-16

Slice implementado en `feature/observability-prometheus-grafana`, creado después
de `b38f993` (históricos sysstat) sobre develop. Instrumentación HTTP/Go real,
catálogo y adapter Prometheus con permisos viewer, pantalla Observability con
contexto URL, alertas activas y Grafana provisionado. Compose opcional Linux
privado con node_exporter del host, retención y credenciales fuera de Git.
No cambia los históricos/vistas existentes ni añade un evaluador de alertas.

[Instalación y contrato](observability.md), [guía del módulo](modules/observability.md),
[evidencia de validación](observability-validation-2026-11-16.md). Validado con
race/vet/build Go, controles frontend y 88 pruebas UI, promtool y scraping/alerta
con fallo y recuperación de un target desechable. Se comprobó el host Ubuntu real,
consulta autenticada y dashboard Grafana; la identidad del usuario se conservó.
No se hizo merge/push ni despliegue de producción. Grafana sigue en loopback: usar
un túnel o configurar una URL pública HTTPS alcanzable desde los dispositivos.


Baseline reviewed 2026-11-12 on `develop`, commit `ece1b7a`. The current modularization work is on `refactor/modular-foundation`, created from clean develop at b4d64db; check the branch before continuing. Do not switch to historical `capacitor-native` or `feature/project-foundation` branches based on older instructions.

## Read and resume

Read the five documents in `AGENTS.md` order, then [module instructions](modules/README.md), [security findings](security.md) and [modularization plan](modularization-plan.md). The user requested documentation first, followed by gradual code implementation and preservation of the Figma UI.

## First modularization slice

The explicit request to separate backend/frontend/API is implemented as a first compatible containers slice, not a third runtime service or wholesale move. `api/` has OpenAPI 3.0.3 health/auth/containers + manual TypeScript wire DTOs. Backend: internal/containers owns Service/Runtime/models; adapters/docker owns Moby and snapshots complex inspect JSON without vendor objects; transport/httpapi owns handlers/DTOs/JSON helpers. Main composes and routes preserves auth/roles/audit. Frontend: features/containers owns API/mapping/model/screens; shared/api and shared/platform own HTTP and the single existing session store; lib facades preserve legacy imports. Screens stay lazy. Restart counts are now unavailable, and valid null inspect collections no longer crash UI.

This advances structural steps 2–4 without adding permissions or operations. SEC-01 is still unresolved and remains the next security priority before new privileged capability work. Other capabilities, fine-grained inspect models, identity/audit persistence and broader feature migration remain pending. See module-local READMEs and the module map. No native changes or generated client.

Validation covers OpenAPI + real middleware/roles/audit/error handling with fake runtimes, real Moby HTTP against a local fake engine, capability invariants, AST import checks and browser actions/null data/session behavior. `pnpm check:boundaries` is added to CI; Go checks run with normal tests. No production Docker mutation is needed for these tests. The OpenAPI dependency is pinned to the most recent release compatible with Go 1.24 and is test-only in production dependency analysis.

## Modularization validation completed

- `go test -race ./...`, `go vet ./...`, `go build ./...`: passed across the executable and extracted packages, including contract/roles/audit/cancellation and import-boundary tests.
- `pnpm check:boundaries`, `pnpm format:check`, `pnpm build`: passed. No new frontend runtime dependencies or state library.
- Playwright: 23 tests passed, including all screens and inspect in eight formats, terminal, shared-session 401/403, restart reconciliation and null inspect collections.
- Read-only real Docker smoke: a temporary API process with a separate identity store matched the live inventory and inspect identity/state/ports/networks/mounts. No Docker lifecycle mutation, host modification or existing identity-file change. The temporary process/data were cleaned up; the running development API was not replaced for this structural refactor.

## Authorized Android cleanup

The user explicitly authorized cleanup of the 36 previously untracked Android files after the terminal commit. All 36 were copied and SHA-256 verified outside the repo under `/tmp/coreops-android-cleanup-05romax3/` (temporary storage). Removed 34 unused/conflicting Capacitor template files; retained and versioned two reviewed `.gitignore` files, including exclusions for local signing keys. No previously tracked native code/resources changed, no `cap sync` and no app/security redesign. Do not restore the template resources merely because older handoffs said to preserve them.

Validation: frontend build passed; XML/Kotlin resource references resolve, no duplicate resource IDs, backup hashes verified and ignore rules cover generated/local files without hiding tracked source. Android assemble could not start: Java/JAVA_HOME missing and no Android SDK configured. See [mobile guide](modules/mobile.md). Native build/device validation remains pending.

## Latest terminal slice (2026-11-13)

The explicit terminal request replaces the isolated-command UI with xterm.js and a real Linux PTY. Branch `feature/terminal-redesign` was already checked out; it was preserved. Backend transport is `terminal_session.go`; frontend remains `views/TerminalView.tsx` with shared API transport and new terminal CSS. No wholesale module extraction. See [terminal module](modules/terminal.md) for protocol, environment, limits, lifecycle, shortcuts and proxy configuration.

Validated: Go race tests/vet/build; frontend format/build; 18 fixture browser tests; real Chromium → isolated API → PTY including `top`, state, signals, independent tabs, resize, >45 s and logout. Credentials/data/shell wrapper for live validation were temporary, with no personal history files or Docker mutations. No deployment or native build. A pre-existing typo in testify’s go.mod checksum was corrected after authenticating the canonical value through Go’s official proxy/sum database; integrity checking was retained.

The frontend keeps shells mounted when navigating. Page reload/disconnect ends them; there is no resumable server session or replay. Lifecycle audit redacts content; legacy exec also redacts commands, but its old environment/output limits still need hardening. CLI/server identity coherence SEC-01 remains unresolved. This upgrades the existing admin shell capability, without adding host privileges or implementing a Linux-user identity mapping.

## Terminal disconnect repair

The active development API on 8082 was an older `go run` binary without `/terminal/session`; it returned 404 and the UI rendered a generic disconnect. Rebuilt/restarted that development process with its existing environment, working directory and identity files. The running corrected binary/log/PID are under `/tmp/coreops-terminal-fix/`; the prior binary was retained there for rollback. Future Go edits require a new build/restart; no systemd service was installed.

Vite now preserves Host (`changeOrigin: false`). Verified 101 upgrades through localhost, LAN and Tailscale; an untrusted Origin still receives 403. Authenticated GET without upgrade returns admin-only capability JSON and starts no PTY. The frontend checks that before mounting xterm, explains outdated backend/404, permits retry and distinguishes failed upgrade from later disconnection. Real Chromium → Vite → isolated API → default login bash verified hostname prompt and commands. Go terminal race tests/vet/build and frontend format/build passed; the browser suite now has 20 passing tests including the two regressions. No existing user/password/session data changed.

## Latest UI slice (2026-11-13)

The user expanded the rounded monochrome styling to all application screens and requested configurable accents and responsive mobile/tablet/laptop/desktop layouts. `.app-workspace` now covers the whole app and login. `lib/appearance.ts` owns palette/contrast policy; `webSettings.ts` persists `accentColor`; `tokens.ts` applies live CSS variables. Settings has eight presets plus custom color and preserves the active view on Save/Reset. Semantic status colors remain independent. See [UI style](ui-style.md).

Existing route and operation behavior remains. Keep the current working tree, including unrelated prior documentation/native assets, intact. Default native chrome is aligned with neutral colors but does not mirror web accent/light preferences; no native build was performed.

Validation commands: `pnpm --dir frontend build`, `pnpm --dir frontend format:check`, `pnpm --dir frontend test:ui` (Chromium required). The suite has 15 tests, including every navigation screen and inspect at eight viewports, plus appearance persistence, System, invalid stored color, gaps, stale data, roles and actions. API calls, including terminal identity lookup, are intercepted in these tests. Live API/device integration remains to be verified separately.

## Actual implementation

React/Vite web UI and Capacitor shells call `/api/v1`; Go API binds `127.0.0.1:8082` by default and owns Docker/Linux/libvirt access. Containers now has separate internal capability, Docker adapter and HTTP transport packages; remaining capabilities/identity are still in package main. Frontend containers is a feature; shared HTTP/session are extracted; lib files remain compatibility facades for legacy consumers. See architecture/current state for the actual partial layout.

Container list/inspect/start/stop/restart already exist; the prior milestone records manual validation on Ubuntu Docker. Host, applications, services, VMs, storage, network, monitoring, logs, terminal, security and updates have implementations with uneven real integration validation. Aggregate logs and metrics already use Docker. Never repeat production mutations merely to re-prove historical milestones.

Sessions, PBKDF2 passwords, viewer/operator/admin roles, login pair lockout and file audit exist. They need hardening, not initial implementation. Updated CLI/server binaries reload locked identity files per operation; use the same service user/data directory and stop older binaries before upgrading. See SEC-01 and the 2026-11-15 follow-up below. Terminal now has an admin-only persistent PTY/WebSocket with session revalidation and bounded flow control, alongside the legacy isolated exec/complete endpoints. It uses the service account’s host privileges; see [terminal guide](modules/terminal.md). Token storage is localStorage; Android allows cleartext/backup. See the complete security register before extending privileged flows.

## Recommended next slice

SEC-01 is corrected for updated binaries through file locking, reload and revocation ordering; see the identity follow-up below. The initial auth/health/container contract and list/inspect/lifecycle backend/frontend extraction are integrated. Next extend that partial contract to create/delete and extract those handlers incrementally; preserve current URLs, JSON behavior and minimum roles. Other capabilities remain legacy and share the extracted transport/session. Remaining P0 risks must precede broader exposure.

Do not do a repository-wide move. Do not introduce microservices or multiple Go modules. Do not generate clients until a contract/tooling decision has been reviewed. New guide per extracted capability should live beside its code and be indexed from the module map.

## Validation completed in this review

- `cd backend && go test ./... && go vet ./... && go build ./...`: passed.
- `cd frontend && pnpm build`: passed, no chunk-size warning.
- No live API, Docker mutation, privileged host command, browser test, native build, dependency audit or deployment was performed.

The earlier untracked Android resources/tests were subsequently cleaned with explicit authorization; see the cleanup section above. CI builds `backend/scp-api`, but the unit starts `/opt/coreops/coreops-api`; installation/frontend delivery remains unresolved. The containers mapper now represents absent restart counts as null/—; other unavailable values and inspect redaction still need review.

## Commands for the next session

```bash
git status --short
git branch --show-current
git log --oneline -5
cd backend
go test ./...
go vet ./...
go build ./...
cd ../frontend
pnpm build
```

Before finishing a slice, inspect scope/diff, run relevant checks, update current state and module guide, and report what changed, what was tested, what remains and how to continue. The user has now requested committing the documentation and UI work after completing the favicon. No deployment or push was requested.

## File explorer handoff

`feature/file-explorer` was based on `main` and is now merged into `develop`, preserving the current UI and interactive terminal. See `backend/README.md#file-explorer` for configuration, API behavior, permissions and native build steps. The feature is isolated in `files.go` / `files_test.go`, `lib/files.ts`, `views/FileExplorerView.tsx`, scoped `styles/files.css` and the Android `CoreOpsFilesPlugin.kt`.

To try the integrated version on the server, check out `develop`, run the existing Go and pnpm validation commands, then start the API and frontend as usual. Default filesystem root is `/`, limited by the service user's permissions. For a smaller shared area set `COREOPS_FILES_ROOT` to an existing directory. Test mobile upload/download using disposable files before rebuilding/installing the Android app.

Merge validation (2026-11-15): Go race tests/vet/build and web format/build; browser fixtures cover Files at eight screen sizes, updated sidebar order and persistent file directory alongside terminal tabs. Native build/device validation remains pending.

Files has its own Suspense boundary inside the screen: loading its lazy chunk must not suspend the mounted terminal and restart its WebSocket sessions. The navigation regression test opens Files after two terminals, enters a folder and verifies both terminal connections and the file path survive repeated screen changes.


## Identity persistence — 2026-11-15

SEC-01 prerequisite: `auth_persistence.go` adds permanent flock + fresh JSON reads to every CLI/server auth operation. Login revalidates hash/role after PBKDF2; user changes revoke first; logout reports storage errors. Existing JSON/hash formats are unchanged. Run only updated binaries with the same service account/local data directory; stop older binaries before upgrade, never unlink `.identity.lock` while running. See [identity guide](modules/identity-audit.md). Historical handoff sections above describe the earlier state.

## Container creation — 2026-11-15

Implemented on `develop` after the Files merge. `container_create.go` and `components/CreateContainerDialog.tsx` connect the existing Containers button to admin-only POST creation with local images, validated configuration and explicit partial start success. Contract/limits: [backend README](../backend/README.md#container-creation). The dialog refreshes real inventory and opens inspection; default is create without start. No image pulling, registry auth, mounts or arbitrary Docker configuration.

Go race/vet/build and web format/build passed; all 26 browser fixture tests passed. Real Chromium tested create→inspect through an isolated API and live Docker; a second disposable container tested optional start. Both containers were removed. The current development API must be rebuilt/restarted when changing Go; production/native deployment is separate.

The development API on 8082 was rebuilt/restarted with the integrated branch, preserving its environment, working directory and unchanged users/session files. Binary: `/tmp/coreops-container-create-api`; log/PID: `/tmp/coreops-container-create-run/`. The Vite frontend remains on 5173 and the create/terminal/files routes are available through LAN/Tailscale. Temporary validation identity data and the isolated API were cleaned up. Creation and identity are recorded in separate commits on `develop`.


## Delete container repair — 2026-11-15

The existing Delete menu was a placeholder that only displayed “Deleted”. It now calls admin-only `DELETE /api/v1/containers/{id}` through `lib/api.ts`. `container_delete.go` validates ID/no query/no body and calls Moby with force/volume/link removal disabled; active-state conflicts return 409. Deletion always requires explicit confirmation. The list tracks pending mutations per ID, removes confirmed rows/selection, refreshes inventory and persists errors even with notifications disabled. Mobile context-menu placement is bounded. [Contract](../backend/README.md#container-deletion).

Validation: full Go tests/vet/build, targeted deletion race tests and web format/build; fixture tests cover delete success/pending/cancel, required confirmation, running state, failures and roles/mobile. Real mobile Chromium deleted a disposable container through an isolated API. Running deletion was refused without stopping it; named and anonymous volumes survived, including marker data. The test resources/temporary identity were cleaned up. Creation/identity changes are preserved in their own commits; production/native deployment is separate.

Development API rebuilt/restarted on 8082 with the same environment/data and unchanged user/session files. Binary `/tmp/coreops-container-delete-api`, log/PID `/tmp/coreops-container-delete-run/`. DELETE is reachable through Vite 5173 and Tailscale and rejects anonymous requests before Docker. The repair is recorded in its own commit on `develop`.

Final browser run: 34/34 passed. Earlier runs saw transient Chromium `ERR_NETWORK_CHANGED` module-load failures on creation/terminal screens; the full rerun passed without needing a test retry (`--retries=1` was available for infrastructure flakes). Go full tests/vet/build and targeted DELETE race tests passed.


## Dozzle-inspired logs — 2026-11-15

Implemented on the same `develop` worktree after the identity/create/delete changes. Logs recreates the installed Dozzle reading layout using CoreOps themes: source sidebar, up to eight tabs, comparison, dense rows, search/case/exclusion/levels, JSON expansion, copy/download, wrap/time/font options and focus mode. Containers menu/inspect now open the actual source. `LogsView.tsx`, `components/LogPane.tsx`, `lib/logs.ts`, scoped CSS and backend `logs.go` own the slice. Read [Logs](modules/logs.md) before continuing.

New targeted container and system-only snapshot routes retain operator permissions. Bounded, cancellable polling replaces full-host collection when selecting a container. Timestamp/whitespace/stream parsing was corrected; no fabricated event timestamps. Pause actually suspends reads; failed refresh keeps explicitly stale data and errors. Lazy Logs has its own Suspense boundary to preserve terminals.

Go race/vet/build, frontend format/build and all 42 fixture tests passed, with scoped reruns after visual/escape-parser refinements. Real Chromium used an isolated operator identity/API to read actual Dozzle container logs, matching Docker CLI timestamps/messages/streams and checking polling/pause, themes and mobile. No infrastructure mutation or native build. Temporary credentials/API are cleaned up; screenshots remain temporary artifacts under `/tmp`.

Development API rebuilt/restarted on 8082 with the existing environment/data, unchanged users/session files and all existing capabilities. Binary `/tmp/coreops-logs-api`; log/PID `/tmp/coreops-logs-run/`. Vite 5173 and Tailscale expose the new authenticated routes. Changes are recorded as separate local feature commits on `develop`.

## Host-wide logs and retained history — 2026-11-15

Requested after the Dozzle-style logs commits: expand host coverage beyond the recent journal snapshot. `logs_journal.go`, `logs_files.go`, `logs_events.go` and the existing UI now provide journal categories/time/unit/cursors, text/rotated/gzip file catalog and pages, and finite Docker event snapshots. Read [Logs](modules/logs.md) for contracts and permissions. No sudo/group changes; inaccessible sources remain explicit. `/audit` and CoreOps audit-file aliases retain their admin boundary.

Live integration detected that journald `--unit=*.service` index expansion exceeds the deadline on this large host. The service category now scans bounded metadata pages with real cursors, including continuation through pages with no service matches. Do not restore the wildcard or restrict all kernel history to the current boot. Text cursors detect replaced/shrunk files; gzip replays decompression to the forward offset and may hit its deadline on deep archives. No persistent log/event index was introduced.

Full Go race tests/vet/build, frontend format/build, 45 fixture tests and targeted reruns passed. Isolated operator HTTP compared retained journal pages, real host files and gzip/Docker event metadata; Chromium verified desktop/mobile without runtime errors. Production/native deployment remains separate. The implementation originated on `develop`; confirm the active branch before resuming and do not commit binaries, credentials or validation screenshots.

Development API rebuilt/restarted on 8082 with the existing environment and byte-identical users/session files. Current binary `/tmp/coreops-host-logs-api`; log/PID `/tmp/coreops-host-logs-run/`. Vite remains on 5173. New routes reject anonymous reads before host access. Isolated validation API and temporary credentials were removed. This slice is recorded in its own feature commit on `develop`; the requested integration target is `feature/kubernetes-observability`.

## Terminal mobile/tablet/desktop — 2026-11-15

Initially implemented on `feature/kubernetes-observability`. The requested follow-up records the slice on `develop` and merges it back into `feature/kubernetes-observability`. This frontend slice updates `TerminalView.tsx`, scoped `terminal.css`, the terminal-only scrollbar class in `App.tsx`, and `terminal-responsive.spec.ts`. Read the [responsive terminal notes](modules/terminal.md#ajuste-responsive--2026-11-15) before changing keyboard/viewport behavior. Tools collapse into a mobile popover, active tabs remain visible, touch targets are 44 px, and Enter/keyboard remain fixed around a scrolling key strip. Touch input no longer auto-focuses on connection/tab changes. Focus mode preserves Escape for terminal programs.

Regression tests caught actual clipping: FitAddon must measure the unpadded inner surface, not the padded emulator wrapper. Font loading precedes the initial measurement; resize work is batched per animation frame, bounded to the server's existing dimensions and skips hidden panes. Visual viewport height/pan are applied without reconnecting. Preserve session-scoped manual font zoom across orientation changes.

Web format/build and all 57 UI tests completed; one existing container-navigation test needed a retry and then passed in isolation. Terminal Go race tests passed. Live isolated Chromium/PTy checks compared `stty size` with displayed dimensions and retained a shell variable across mobile/landscape/desktop, with one authenticated shell. Temporary identity, API and PTY were removed. No backend changes/restart, physical keyboard/phone or native build. Vite 5173 serves the changes; the existing development API remains active. The terminal slice is recorded as a focused commit on `develop` and integrated into `feature/kubernetes-observability`; consult Git history for the commit/merge status.

## Compose creation modal — 2026-11-15

Implemented on current `develop` without a branch switch. Read [Compose](modules/compose.md) before continuing. `compose.go`/`compose_model.go` add admin capability, validation and new-project creation; `CreateComposeForm.tsx` plugs into the existing dialog alongside Single container. `yaml.v3` is a pinned Go dependency. Existing create/delete/lifecycle/terminal behavior is preserved.

The slice deliberately supports local images and isolated project networks/volumes; it rejects host binds, external files/resources, builds, inheritance/interpolation and privileged fields before invoking Compose. Do not bypass pre-validation by handing raw YAML directly to the CLI. Configuration Docker/env are isolated from the API's secrets. Normalized private manifests reserve project names across updated CoreOps processes. Query existing resources by labels AND generated names, including unlabelled volumes/networks. A failure after reservation returns an explicit partial result; no automatic retry, update or deletion.

Validation includes full Go race/vet/build and focused reruns, real Compose config without mutations, browser fixtures and real Docker through an isolated API/admin plus Chromium. Two disposable projects tested stopped multi-service creation and optional start, with ownership, volume/network isolation, loopback ports, duplicate refusal and Nginx HTTP. Relative COREOPS_DATA_DIR was also tested. Test projects/volumes/networks/API/identity were cleaned up. No native build or installed-service deployment. This slice is recorded in a focused feature commit on `develop`.

Final checks: full Go race tests/vet/build passed, focused Compose CLI/race tests passed after the absolute-path correction, and all 64 browser fixture tests passed. Development API rebuilt/restarted on 8082 with the original environment and byte-identical users/sessions; binary `/tmp/coreops-compose-api`, log/PID `/tmp/coreops-compose-run/`. Vite remains on 5173 with the corrected proxy to 8082. All three new Compose routes reject anonymous calls before accessing the host. Physical/native builds remain unverified.

## Kubernetes — primera versión, 2026-11-15

Trabajo en la rama activa `feature/kubernetes-observability`, sin cambiar a develop. Consultar [Kubernetes](modules/kubernetes.md) antes de continuar. Se añaden tres archivos Go aislados (cliente/recursos/tests), cliente TypeScript, vista/CSS y navegación web/Android. La infraestructura sigue exclusivamente detrás de CoreOps. Las operaciones llevan permisos, UID/resourceVersion y auditoría de aceptación; la UI verifica la generación/reconciliación y señala cambios externos. No sustituir los estados sin conexión/RBAC/sin métricas por mocks.

La conexión usa HTTPS con CA de sistema o PEM y token/certificado embebido; perfiles 0700/0600 en el data dir. Son credenciales compartidas, no impersonación de cada usuario. Scope explícito por namespaces y Kubernetes RBAC siempre vigentes. No exec plugins, TLS inseguro, importación de rutas del host ni lectura de Secrets. Terminal de pods/rollback/historial de métricas/red/config/storage son siguientes entregas, no capacidades implementadas.

No se dispone de un clúster real configurado en este host; falta la validación con el API del usuario y el build/dispositivo Android. La guía documenta contratos, límites, pruebas y cómo configurar la conexión. No se ha solicitado commit ni push para esta entrega.

Validación final: Go full race/vet/build, formato/build web y 74/74 tests de interfaz; tras ajustes finales, race/vet/build y 10 escenarios Kubernetes nuevamente correctos. Chromium con API CoreOps aislada real comprobó estado sin clúster y rechazo de conexiones HTTP, sin credenciales Kubernetes persistidas en navegador. Recursos temporales/identidad aislada limpiados. API de desarrollo actual: `/tmp/coreops-kubernetes-final-api`, log/PID `/tmp/coreops-kubernetes-run/`; 8082 y proxy Vite 5173 verificados con identidad existente intacta. Falta integración contra Kubernetes vivo y build nativo Android.


## Integración modular con todas las capacidades — 2026-11-16

El usuario pidió verificar la rama `refactor/modular-foundation` con todos los cambios acumulados e integrar el resultado en develop. Kubernetes se conservó en dos commits de backend/frontend; después se combinó la modularización en la rama Kubernetes y se conciliaron los conflictos sin eliminar rutas nuevas ni revertir SEC-01. Ver [informe de integración](integration-validation-2026-11-16.md).

Validación: Go full race/vet/build y verificación de módulos; Compose CLI real; formato/build/check-boundaries web; **77/77** tests de navegador. Navegación cruzada nueva reproduce y protege PTYs/directorio Files frente a carga lazy de Containers y Kubernetes: los workspaces persistentes están fuera del Suspense de rutas. API aislada + Docker/Chromium validó creación, inspección, start/restart/stop, logs, borrado, upload/download y dos proyectos Compose; todos los recursos temporales se limpiaron. PTY real conservó una variable con una sola sesión autenticada. Sin clúster Kubernetes real ni Java/SDK para build nativo.

Al reanudar, confirmar branch/status; extracción parcial real en internal/ y features/shared. No volver a los imports/handlers eliminados, duplicar el cliente/sesión ni normalizar reinicios desconocidos a cero. El backend create/delete y otros módulos legacy siguen pendientes de extracción y OpenAPI aún es parcial. No se solicitó push ni despliegue de producción.


Integración completada: `7cfb6dd` combina la modularización y `7f040bf` la integra en develop con árbol idéntico al probado. API de desarrollo actual `/tmp/coreops-modular-api`, log/PID `/tmp/coreops-modular-run/`; health/proxy y users/sessions intactos verificados. No se hizo push ni despliegue de producción. El siguiente trabajo parte de develop y mantiene las extracciones parciales documentadas.


## Históricos reales del host — 2026-11-16

Corrección en develop después de integrar módulos: Dashboard mostraba “Earlier data unavailable” porque sólo conservaba el estado React de la sesión. El servidor ya tiene sadf/sysstat y archivos saDD del día anterior. Leer [históricos](modules/monitoring-history.md) antes de continuar. Backend `internal/monitoring` define el puerto/modelo; `internal/adapters/sysstat` lee por descriptor y cmd expone GET `/monitoring/history`. No reinstalar/habilitar sysstat ni guardar métricas ficticias.

CPU y memoria de Dashboard/Monitoring mezclan archivo y live, con timestamps numéricos para conservar distancias temporales reales. La cadencia sysstat del host es de unos diez minutos; la retención depende de sus archivos. Archivo ausente/denegado/ilegible queda explícito. No se añadió historial Docker/Kubernetes/IO de disco/red. Los cambios de Go necesitan actualizar la API activa para evitar 404 en el endpoint nuevo.

Validación históricos: Go full race/vet/build, formato/build/check-boundaries web, 80 escenarios UI correctos tras un reintento en un test existente de logs (repetición aislada correcta). Lectura real de 143 muestras 24 h vía API aislada y Chromium escritorio/320 px/recarga, contrastando CPU/memoria con sadf nativo. No se alteró sysstat ni infraestructura. API de desarrollo actual `/tmp/coreops-history-api`, log/PID `/tmp/coreops-history-run/`; identidad existente intacta y ruta nueva accesible mediante proxy Vite. El usuario solicitó registrar esta corrección en un commit antes de iniciar la nueva entrega de observabilidad Prometheus/Grafana.

## Security — revisión 2026-11-16

Confirmar rama/status: trabajo en develop, con cambios anteriores de operaciones aún pendientes; no descartar ni mezclar silenciosamente. Leer [Security del host](modules/host-security.md). Nuevo core `internal/security`, adaptador `internal/adapters/linuxsecurity`, handlers cmd finos. No restaurar kill numérico/SIGKILL ni el CSS global de sidebar que inyectaba la antigua vista. No equiparar errores de permisos con inactive/0. Las sesiones SSH usan ID estable, terminal real y pidfd; un 202 sólo reconoce la solicitud de señal.

Helper root-owned opcional en deploy, consultas por defecto y `--allow-auto-updates` separado; no instalado por falta de sudo no interactivo, no usar Docker para cambiar sudoers del host. Readback APT/timer obligatorio. Ensayo SSH opt-in crea un servidor propio en loopback sin PTY; no señaliza conexiones ajenas. API de desarrollo actual `/tmp/coreops-security-api-final`, log `api-final.log` y PID en `/tmp/coreops-security-run/`, Vite 5173/API 8082; entorno e identidad conservados. Evidencia y limitaciones en [validación](security-validation-2026-11-16.md). Sin commit, push ni merge solicitados para esta revisión.


## Sesiones reales Tailscale SSH — 2026-11-16

La conexión del Mac no generaba sshd: usaba `tailscaled be-child ssh-monitor`, login y bash. Se añade inventario de terminales mediante utmp + logind remoto/activo + UID/TTY/scope/ascendencia, con proveedor Tailscale y acciones de consulta. No señalar shells/monitores/daemon Tailscale ni ampliar sudo. Se corrigen `loginctl --property` repetidos (la lista con comas devolvía vacío) y `who -u` bajo LC_ALL=C (mes textual, PID en columna distinta y año ausente). OpenSSH conserva su cierre con pidfd y tiene regresión real con listener propio.

API de desarrollo actual `/tmp/coreops-tailscale-ssh-api`, PID/log `/tmp/coreops-tailscale-ssh-run/`, 8082 y Vite 5173. Entorno y hashes users/sessions conservados al reiniciar. La terminal real del usuario permaneció abierta y se comprobó en API autenticada aislada + Chromium escritorio/móvil; sin identidades de prueba persistentes. Validación: race del adaptador/core/permisos HTTP, vet/build, ocho pruebas Security y build/formato/fronteras frontend. Ver [guía](modules/host-security.md).

En esta comprobación UFW/fail2ban ya respondían mediante el helper existente del host; esta tarea no instaló permisos ni modificó servicios. `sshd -T` devuelve un error de directorio de separación de privilegios `/run/sshd` ausente, que queda desconocido y es independiente del inventario Tailscale. No crear directorios privilegiados ni cambiar el servicio SSH sólo para ocultar esa tarjeta.
