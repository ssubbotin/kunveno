# kunveno

[English](README.md) · [Русский](README.ru.md) · Español

Videoconferencias en tu propio servidor para la red de una empresa: voz, cámaras y pantalla
compartida en el navegador, con un pequeño servidor en Go que ejecutas tú mismo. En esperanto,
«kunveno» significa «reunión».

Pensado para una oficina o una VPN donde se quieren llamadas sin servicios de terceros: sin
cuentas, sin servidores STUN ni TURN, sin CDN y sin analítica. Una sala es un nombre y un PIN;
todo corre en un solo equipo detrás de nginx.

Licencia GNU Affero General Public License v3.0 only; hay disponible una licencia comercial
(ver [Licencia](#licencia)).

![Una sala con seis participantes](docs/images/room.png)

## Funciones

- Salas con PIN, definidas en la configuración o creadas desde la página de inicio (se guardan en
  el servidor). Hasta 50 personas por sala (15 por defecto).
- Audio de todos, cámaras (640x360, 15 fps), una pantalla compartida a la vez.
- Comprobación antes de entrar: elección de micrófono y cámara, medidor de nivel, y entrar con el
  micrófono o la cámara apagados. Funciona en equipos sin cámara.
- Fondos virtuales, procesados en el navegador: desenfoque, bloques de vidrio, imágenes que el
  administrador pone en `backgrounds/`, o una imagen propia que no sale del navegador. Supresión
  de ruido del micrófono (teclado, sonidos de fondo), también en el navegador.
- Enlaces a una sala (`https://<servidor>/join/<sala>#pin=…`), copiados desde la página de inicio
  o desde dentro de una sala: quien lo recibe llega a la comprobación previa con la sala y el PIN ya
  rellenados. El PIN va en el fragmento de la dirección, que el navegador no envía a ningún sitio:
  nunca llega al servidor ni a sus registros.
- Un indicador de calidad de conexión en cada participante (pérdidas, tiempo de ida y vuelta y
  variación del retardo, medidos en el servidor).
- Una prueba de eco por sala, salas que reproducen un archivo de vídeo en bucle y salas que
  muestran una cámara RTSP en directo.
- Notas de la reunión con el complemento comercial `kunveno-notes`: el habla de cada participante se
  reconoce en el servidor y el texto de cada reunión se descarga en Markdown (véase
  [Notas de la reunión](#notas-de-la-reunión)).
- Grabación de la reunión con el complemento comercial `kunveno-recorder`: la pantalla compartida y
  el audio de todos en un único vídeo MP4, que se descarga desde la sala o desde la página de inicio
  (véase [Grabación de la reunión](#grabación-de-la-reunión)).
- Facilitador de la reunión diaria con el complemento privado `kunveno-facilitator`: en las salas
  que indiques, un participante lo activa y un bot de voz dirige la reunión: da la palabra a cada
  persona, hace preguntas breves sobre el sprint y aplaza las discusiones largas hasta el final de
  la ronda (por ahora solo en ruso; véase `docs/deploy.md`). Junto al nombre del bot se ve qué está
  haciendo (escucha, piensa, habla, espera) y se puede abrir su breve ayuda sobre cómo hablarle.
- Documentos de la reunión: archivos Markdown que el facilitador prepara durante la reunión (acta,
  plan); se descargan en la sala o en la lista de reuniones de la página de inicio con el PIN de la sala.
- Funciona en redes difíciles: si a un participante le falla UDP, el navegador pasa a ICE sobre
  TCP en el mismo puerto.
- Interfaz en ruso (por defecto), inglés y español; el título de la instalación es configurable.
- Protección contra la adivinación del PIN, métricas de Prometheus con un panel de Grafana,
  registros en el diario del sistema.

![La página de inicio: salas y comprobación antes de entrar](docs/images/lobby.png)

## Instalación

Necesitas un servidor Linux con Docker al que tus usuarios lleguen por la red.

**1. Descarga y descomprime** el paquete:

```bash
curl -fsSL https://github.com/ssubbotin/kunveno/releases/latest/download/kunveno.tgz | tar xz
cd kunveno
```

Los servicios se ejecutan como el usuario 10001, nunca como root. Lo que escriben (salas creadas en
la página de inicio, notas, grabaciones) vive en el volumen de Docker `kunveno_data`; a los archivos de
aquí les basta con poder leerse, como suele ser (`config.yaml` y lo que pongas en `media/` y
`backgrounds/`).

El directorio es la instalación completa:

```
docker-compose.yml
Makefile        make up (arrancar o actualizar), make down (parar), make pull
.env            ajustes: rellena dos líneas, el resto es opcional
config.yaml     salas, PIN y título; los valores por defecto funcionan tal cual
certs/          certificado TLS: autofirmado en el primer arranque, o el tuyo
backgrounds/    imágenes que se ofrecen como fondos virtuales
media/          archivos de vídeo para salas con reproductor
grafana/        fuente de datos y panel de Grafana
```

**2. Rellena dos líneas en `.env`:**

```bash
PUBLIC_HOST=10.0.0.5            # la dirección o el nombre del servidor, tal como lo escriben los usuarios
GRAFANA_ADMIN_PASSWORD=...      # cualquier contraseña fuerte; genera una con: openssl rand -base64 24
```

**3. Arranca:**

```bash
make up
```

**4. Abre `https://<PUBLIC_HOST>/`** y entra en una sala con su PIN de `config.yaml`. El
certificado es autofirmado, así que cada navegador pedirá aceptarlo una vez.

**5. Abre el cortafuegos** para tus usuarios: TCP 443 (web) y el puerto 7000 por UDP y TCP (audio y
vídeo).

### Tareas habituales

| Tarea | Cómo |
|---|---|
| Aplicar cambios de `config.yaml` | `docker compose restart server player` |
| Leer los registros | `journalctl -t kunveno-server -f` |
| Supervisión | `https://<PUBLIC_HOST>/grafana/`, usuario `admin`, la contraseña de `.env`. En un servidor expuesto a internet, define `GRAFANA_WALL_PASSWORD` en `.env`: el navegador la pedirá (usuario `GRAFANA_WALL_USER`, `admin` por defecto) antes del inicio de sesión de Grafana |
| Usar tu propio certificado | sustituye `certs/fullchain.pem` y `certs/privkey.pem`, luego `docker compose restart web` |
| Parar | `make down`: los contenedores se van, los volúmenes (salas, notas, grabaciones) se quedan. `docker compose down -v` los borraría |
| Copia de seguridad | copia el directorio y el volumen de datos: `docker run --rm -v kunveno_data:/d -v "$PWD":/b alpine tar czf /b/data.tgz -C /d .` |

**Actualizar** a una nueva versión, dentro del directorio:

```bash
make up
```

La pila usa las imágenes `latest`, así que esto descarga la nueva versión y reinicia solo los
contenedores cuya imagen cambió; `.env`, `config.yaml` y los datos se conservan. Para quedarte en
una versión, pon por ejemplo `KUNVENO_VERSION=0.2.4` en `.env`.

**Si vienes de una versión anterior a 0.4.5** (los servicios corrían como root y guardaban sus datos
en `./data`): toma los archivos nuevos de la pila, arranca e importa los datos antiguos una vez:

```bash
curl -fsSL https://github.com/ssubbotin/kunveno/releases/latest/download/kunveno.tgz | tar xz --strip-components=1 kunveno/docker-compose.yml kunveno/Makefile
make up && make import-data && make up
```

### Si algo no funciona

- **Los usuarios entran pero no oyen ni ven nada:** el servidor eligió una dirección equivocada
  para el audio y el vídeo. Añade `KUNVENO_ADVERTISE_IP=<la dirección a la que llegan los usuarios,
  por ejemplo la de la VPN>` a `.env` y ejecuta `make up`.
- **Los puertos 80 o 443 están ocupados:** define `HTTP_PORT` y `HTTPS_PORT` en `.env`.
- **El servidor se detiene con «permission denied» en `config.yaml`:** se ejecuta como el usuario
  10001 y tiene que poder leer el archivo: `chmod 644 config.yaml`.
- **El servidor se detiene con «config.yaml is a directory»:** el archivo desapareció y Docker creó
  un directorio en su lugar; borra el directorio, restaura `config.yaml` desde el paquete y arranca
  de nuevo.

Todos los ajustes de `.env` están descritos en el propio `.env`; los de `config.yaml`, en
[Configuración](#configuración). Certificados, cortafuegos, resolución de problemas y paquetes Debian:
[docs/deploy.md](docs/deploy.md) (en inglés).

## Para administradores

**Por dónde va el tráfico.** kunveno es una unidad de reenvío selectivo (SFU): cada participante
envía al servidor un flujo por tipo (voz, cámara, pantalla) y el servidor envía copias a los demás.
Nada viaja directamente entre participantes, así que la subida de cada participante es pequeña y la
carga recae en el enlace de red del servidor.

**Cifrado.** El audio y el vídeo van cifrados con DTLS-SRTP entre cada navegador y el servidor, de
modo que por la red todo viaja cifrado. El servidor descifra los flujos para reenviarlos; no hay
cifrado de extremo a extremo entre participantes. El sitio y la señalización van por HTTPS.

**Ancho de banda.** Por participante, aproximadamente: voz unos 40 kbit/s, cámara unos 350 kbit/s,
pantalla compartida hasta 2,5 Mbit/s (`media.share_max_kbps`). El servidor recibe un flujo de cada
tipo por participante y envía (N − 1) copias de cada uno. Para 15 personas con cámara y una
pantalla compartida son unos 120 Mbit/s de salida del servidor en el peor caso; una reunión del
mismo tamaño solo con voz necesita menos de 10 Mbit/s.

**Enlaces lentos.** No hay simulcast: cada espectador recibe el único flujo que envía quien publica.
Cuando los espectadores informan de pérdidas en una pantalla o una cámara, el servidor pide al
navegador de quien publica que envíe menos (hasta 300 kbit/s para una pantalla y 100 kbit/s para
una cámara) y deja que la tasa vuelva a subir cuando cesan las pérdidas; la pantalla compartida
muestra entonces menos imágenes por segundo y sigue nítida. El servidor también acota lo que cuestan
las pérdidas: reenvía paquetes perdidos hasta una cuarta parte de la tasa del propio flujo y pasa
las peticiones de fotograma clave a quien publica como mucho una vez por segundo. Si toda una sede
llega al servidor por un túnel estrecho, baje `media.share_max_kbps` (con 1200 el texto se lee bien).

**Puertos.** Todo corre en el mismo equipo:

| Puerto | Qué lleva |
|---|---|
| TCP 443 | el sitio (HTTPS) y la señalización (WebSocket a través de nginx) |
| TCP 80 | solo una redirección a 443 |
| UDP 7000 | el canal de audio y vídeo: voz y vídeo de todos los participantes en un solo puerto; no se abren puertos por llamada |
| TCP 7000 | el canal de reserva para un participante cuyo UDP no pasa (normalmente un NAT o un cortafuegos en una pasarela que corta los flujos UDP largos); el navegador cambia a él por sí solo y lo recuerda una semana, y «probar el rápido» junto al estado vuelve a UDP |

No hace falta STUN, TURN ni ningún servicio externo. Los puertos internos del servidor (API,
métricas, Prometheus, Grafana, node-exporter) escuchan solo en 127.0.0.1; a Grafana se llega por el mismo 443 en
`/grafana/`.
La fila «Заметки» del panel (plegada) pertenece al complemento opcional kunveno-notes, que añade su
destino de Prometheus mediante `/etc/prometheus/targets/*.json`; sin él no hay destino y la fila queda vacía.
La fila «Запись» (plegada) funciona igual para el complemento kunveno-recorder.

**Regla del cortafuegos.** Permitir desde las redes de los usuarios hacia el servidor: TCP 443 (y
80), UDP 7000 y TCP 7000. Si un segmento de red solo puede usar TCP 7000, dejar pasar su UDP 7000
da a esos usuarios el camino rápido.

**Compartir pantalla** es una función propia del navegador (`getDisplayMedia`); no se instala nada
en los equipos de los usuarios. Funciona en Chrome y Firefox en Linux y Windows.

## Notas de la reunión

Un participante puede activar las notas en una sala (Más → Tomar notas). El bot de notas entra
entonces en la sala como un participante llamado «Notas», escucha el micrófono de cada persona por
separado y envía las frases reconocidas al servidor, que guarda el texto: quién dijo qué y cuándo.
Todos ven «Notas» con un icono de hoja en la cabecera de la sala. Cuando se desactivan las notas o
sale la última persona, quienes siguen en la sala reciben la barra «Listo tras la reunión:» con un
botón «Notas» que las descarga; en la página de inicio están disponibles en «Reuniones», con el PIN
de la sala. El archivo es Markdown: la sala, la fecha y la hora, quién habló y
las frases en orden, con las pausas marcadas.

- El bot es el complemento comercial `kunveno-notes` (reconocimiento de voz en el procesador del
  servidor, sin servicios externos y sin guardar el audio). No forma parte de este repositorio; para
  una licencia escribe a ssubbotin@gmail.com. La guía de instalación acompaña a la licencia.
- Sin el complemento deja `notes.enabled: false` (por defecto): las salas y la página de inicio no
  muestran nada de las notas.
- Las notas de cada reunión se guardan durante `notes.keep` desde que terminan (una desactivación o
  el final de la reunión; un día por defecto); la reunión siguiente tiene sus propias notas.
  Eliminar una sala elimina sus notas. Descargarlas exige el PIN de la sala, y los PIN erróneos
  cuentan para el mismo bloqueo que al entrar.
- Las notas se pueden eliminar antes desde la página de inicio: «Reuniones», y luego «Eliminar» junto
  a las notas de la reunión, con el PIN de la sala. Mientras se toman notas no se pueden eliminar:
  primero hay que desactivarlas.
- `notes.live: true` muestra las frases en la sala a medida que se reconocen, en el recuadro del
  participante «Notas», para comprobar el reconocimiento.

## Resumen de la reunión

Con `notes.summary: true` (y las notas activadas) cada reunión con notas recibe también un resumen
breve: qué pasó, las decisiones, las tareas con quién las hace y las preguntas abiertas, y una línea
por persona cuando los participantes informan por turnos. Lo redacta el servicio de resúmenes del
complemento `kunveno-notes` con un modelo de lenguaje (LLM) que se configura allí, normalmente uno
local (cualquier servidor con una API compatible con OpenAI, como vLLM u ollama).

- El resumen aparece junto a las notas en el diálogo «Reuniones» del vestíbulo
  aproximadamente un minuto después del final de la reunión. Hasta entonces muestra «en
  preparación», y «no se pudo redactar» si el modelo falló.
- Es un archivo propio junto a las notas, se guarda el mismo `notes.keep` después de la reunión y se
  descarga con el mismo PIN. Las notas y el resumen se borran por separado en el diálogo: borrar las
  notas deja el resumen, y borrar el resumen deja las notas (no se redacta otro para ellas). Volver a
  activar las notas en la misma reunión, o borrar la sala, lo quita.
- Se redacta automáticamente y puede contener errores, sobre todo en nombres y términos que el
  reconocimiento deformó; el archivo lo indica y las notas siguen a su lado.
- Las notas de la reunión salen del servidor hacia el modelo configurado. Desactivado por defecto.

## Grabación de la reunión

Un participante puede activar la grabación en una sala (Más → Grabación). El bot de
grabación entra entonces en la sala como un participante llamado «Grabación» y graba la pantalla
compartida y el audio de todos en un único vídeo (1920x1080, 15 fotogramas por segundo, H.264 y
AAC). Mientras nadie comparte pantalla, el vídeo muestra la cámara de quien está hablando o, si la
tiene apagada, una pantalla de espera con el nombre de la sala, la fecha y su nombre. Las demás
cámaras no se graban. Todos ven «● Grabando» en la
cabecera de la sala; el punto rojo siempre se refiere a este vídeo. Cuando se desactiva la grabación
o sale la última persona, el bot sube el archivo al servidor y quienes siguen en la sala reciben un
botón «Vídeo» en la barra «Listo tras la reunión:» (junto a «Notas» si la reunión también tuvo
notas, con un solo botón de cierre para ambos); en la página de inicio está disponible en
«Reuniones», con el PIN de la sala.

La página de inicio muestra «Reuniones (N)» bajo una sala que guarda reuniones, con cuándo fue la
última, cuánto duró y cuántas personas participaron («15/10, 11:00–11:27 · 27 min · 7
participantes»; sin nombres) y el vencimiento más próximo. Véase [Historial de
reuniones](#historial-de-reuniones).

- El bot es el complemento comercial `kunveno-recorder`. No forma parte de este repositorio; para
  una licencia escribe a ssubbotin@gmail.com. La guía de instalación acompaña a la licencia.
- Sin el complemento deja `recording.enabled: false` (por defecto): las salas y la página de inicio
  no muestran nada de la grabación.
- Se guarda la grabación de cada reunión, cada parte durante `recording.keep` desde que se subió (un
  día por defecto). Desactivar y volver a activar la grabación en una reunión le da una segunda
  parte; se guardan y se muestran ambas («Vídeo desde 10:55»). Eliminar una sala elimina sus
  grabaciones. Descargarlas exige el PIN de la sala, y los PIN erróneos cuentan para el mismo bloqueo
  que al entrar. Una descarga interrumpida se puede reanudar mientras el enlace sea válido (5
  minutos); después hay que empezar la descarga de nuevo desde la sala o la página de inicio.
- Una parte se puede eliminar antes desde la página de inicio: «Reuniones», y luego «Eliminar» junto
  a la parte, con el PIN de la sala. La parte que se está grabando aparece en la lista cuando se sube.
- Un archivo mayor que `recording.max_size` (8 GB por defecto) lo rechaza el servidor y el archivo se queda
  en el volumen del complemento;
  conviene fijar el límite según la reunión más larga y dejar espacio libre en el disco.

## Historial de reuniones

Cada sala guarda la lista de sus reuniones: cuándo fue cada una, cuánto duró, cuántas personas
participaron (sin nombres) y lo que dejó: partes de vídeo, notas, un resumen. «Reuniones (N)» en la
página de inicio abre la lista, las más recientes primero; con el PIN de la sala, introducido una
vez, cada elemento se descarga o se elimina por separado y nada más de la reunión cambia.

- Cuánto se guarda cada cosa: `notes.keep` para las notas y el resumen de cada reunión,
  `recording.keep` para cada parte de vídeo y `meetings.keep` (30 días por defecto) para una reunión
  de la que no queda nada, para que la lista siga mostrando cuándo fue. Por defecto se guarda un día
  de notas y vídeo; auméntalo a propósito (`90d` guarda un trimestre) y dimensiona el disco: el panel
  de Grafana muestra los bytes guardados de cada tipo (`kunveno_kept_bytes`).
- Una sala quitada de `config.yaml` conserva sus reuniones hasta que vencen; mientras tanto ocupan
  disco. Eliminar una sala desde la página de inicio elimina todas sus reuniones a la vez.
- Al actualizar desde 0.6, el servidor mueve en su primer arranque las últimas notas, el resumen y
  la grabación de cada sala a la nueva organización. El cambio es de una sola vía: un servidor de
  una versión anterior no ve los archivos movidos. Haz una copia de seguridad de los volúmenes de
  datos antes de actualizar.

## Inicio de sesión e invitados

El inicio de sesión es opcional. Con `auth.enabled: false` (el valor por defecto) todo funciona
como antes: quien llega al servidor ve el vestíbulo. Con `auth.enabled: true` solo entran las
personas aprobadas, y las de fuera se unen a una sala con un enlace de invitación. El primer
proveedor es Yandex ID; se pueden añadir otros más adelante como paquetes independientes.

- **Empleados.** El vestíbulo muestra una pantalla de inicio de sesión con un botón por proveedor.
  Tras iniciar sesión el nombre sale de la cuenta (recortado a 32 caracteres) y el nombre del
  mensaje de entrada se ignora. El PIN de la sala se sigue pidiendo, con el mismo límite de
  intentos fallidos. La sesión dura `auth.session` (12 horas por defecto); al caducar, el empleado
  sigue en la reunión actual (también tras una reconexión) e inicia sesión de nuevo para la
  siguiente. Si el inicio de sesión falla, la pantalla de inicio de sesión dice por qué: se canceló
  en la ventana del proveedor, la lista `allow` rechaza la cuenta o el proveedor no está
  disponible. Un enlace de sala abierto
  sin sesión devuelve a esa sala tras iniciar sesión, con el PIN ya escrito. "Cerrar sesión" está
  en el vestíbulo.
- **Quién está aprobado.** El proveedor dice quién es la persona. La lista `allow` del proveedor decide si
  se la admite. Contiene patrones que se comparan con el login de la cuenta, por ejemplo
  `*@example.com`. El login de una cuenta de organización de Yandex 360 es `name@example.com`; una
  cuenta personal de Yandex tiene un login sin "@", sea cual sea la dirección de contacto que
  indique, así que se rechaza. Los patrones son obligatorios: un `*` solo se rechaza.
- **Invitados.** En una sala el empleado abre Más → "Invitar a alguien de fuera", elige 1 hora,
  24 horas (por defecto) o 7 días (nunca más que `auth.invite_max`, 168 horas por defecto) y copia
  el enlace `https://<host>/join/<sala>#invite=<token>`. El invitado escribe un nombre y entra sin
  cuenta y sin PIN, marcado como "invitado" en la lista de participantes. El token va tras el `#`,
  así que no llega a los registros del servidor ni a un `Referer`; el servidor guarda solo su
  SHA-256. El mismo diálogo lista los enlaces activos de la sala con "Revocar".
- **Cuándo termina el acceso.** Revocar un enlace desconecta al instante a los invitados que
  entraron con él. Un enlace caducado no admite invitados nuevos; los que ya están dentro se
  quedan hasta el final de la reunión, también tras una reconexión. Borrar una sala anula sus
  enlaces.
- **Lo que un invitado no puede hacer.** Los invitados solo llegan a la sala de su enlace. No ven
  el vestíbulo, no activan la grabación, las notas ni la prueba de eco, no descargan notas ni
  grabaciones y no crean enlaces. La grabación y las notas que activó un empleado continúan
  después de que salga el último empleado.
- **Qué protege el inicio de sesión.** Toda ruta de `/api/` salvo `/api/info` (que indica a la
  página si el inicio de sesión está activo) y `/api/backgrounds` exige una sesión. Las peticiones
  que cambian algo deben venir de la página en `auth.public_url`. La sesión es una cookie firmada
  (`__Host-kunveno`, `Secure`, `HttpOnly`); la clave es el archivo `auth.key`, junto a
  `rooms_file`, así que los reinicios conservan las sesiones. Borrarlo cierra la sesión de todos.
- **Ayudantes.** El eco, el reproductor, el bot de notas y el grabador siguen entrando por
  loopback sin iniciar sesión; su contrato no cambia.

Configuración resumida (los detalles, incluido el registro de la aplicación de Yandex, en
[docs/deploy.md](docs/deploy.md)):

```yaml
auth:
  enabled: true
  public_url: https://meet.example.com   # solo https; la URL de retorno se construye con ella
  providers:
    - type: yandex
      name: "Yandex 360"                 # texto del botón
      client_id: "..."
      allow: ["*@example.com"]
```

El secreto del proveedor va en `.env` como `KUNVENO_AUTH_YANDEX_SECRET`, nunca en `config.yaml`.
El servidor no arranca con el inicio de sesión activado si no hay proveedor, falta `public_url` o
no empieza por `https://`, o si un proveedor no tiene ID de cliente, secreto o lista `allow`. Hay
que abrir el servicio en la dirección de `public_url`: el inicio de sesión y la comprobación de
peticiones solo funcionan allí.

## Cómo funciona

![Cómo encaja kunveno](docs/images/architecture.svg)

- `kunveno-server` (Go, [pion/webrtc](https://github.com/pion/webrtc)) es una unidad de reenvío
  selectivo: cada participante envía un flujo por tipo (audio, pantalla, cámara) y el servidor lo
  reenvía a todos los demás. ICE funciona en modo lite con un único candidato
  (`media.advertise_ip`), un puerto UDP para todo el audio y vídeo y el mismo puerto por TCP como
  reserva.
- Cada navegador mantiene una `RTCPeerConnection` con tres ranuras de envío fijas (audio, pantalla,
  cámara); encender o apagar la cámara o la pantalla sustituye la pista sin renegociar. El servidor
  es el único que hace ofertas SDP.
- El cliente web (Svelte 5, Vite, TypeScript) es un paquete estático servido por nginx, que además
  termina TLS y redirige `/ws` y `/api/` al servidor por loopback.
- `kunveno-echo` y `kunveno-player` son ayudantes que entran en las salas como participantes por
  loopback: el eco reproduce el sonido de la sala con retardo cuando alguien lo pide; el
  reproductor muestra un archivo de vídeo en bucle o una cámara RTSP en directo en su propia
  casilla de cámara (el directo va marcado). Usa ffmpeg: un archivo se transcodifica una vez a VP8
  y Opus y se guarda en caché; un directo se transcodifica al vuelo y se reconecta cada 5 s si se
  corta.

Certificados, cortafuegos, resolución de problemas y los ayudantes en detalle: [docs/deploy.md](docs/deploy.md)
(en inglés).

## Estructura del repositorio

| Ruta | Qué hay |
|---|---|
| `cmd/kunveno-server` | el proceso del servidor: configuración, HTTP, señalización, audio y vídeo |
| `cmd/kunveno-echo`, `cmd/kunveno-player` | el eco y el reproductor de archivos de vídeo y cámaras RTSP |
| `internal/room`, `internal/conference`, `internal/signal`, `internal/sfu` | estado de las salas, reuniones, señalización por WebSocket, la SFU |
| `internal/config`, `internal/httpapi`, `internal/metrics` | configuración, API HTTP, métricas de Prometheus |
| `internal/quality`, `internal/ratelimit`, `internal/roomstore` | calidad de conexión, límite de intentos de PIN, salas guardadas |
| `internal/echo`, `internal/player`, `pkg/botclient` | interior de los ayudantes |
| `web/` | el cliente para el navegador |
| `deploy/` | imágenes Docker y directorio compose, nginx, unidad systemd, paquetes deb, configuración de ejemplo |
| `tools/loadgen` | participantes sintéticos para pruebas de carga y de extremo a extremo |
| `docs/` | guía de operación, comprobaciones manuales antes de cada versión, el diagrama y las capturas |

## Desarrollo

Requisitos: Go 1.26, Node 22 y ffmpeg para las pruebas del reproductor (se omiten sin él).

```bash
make test        # go vet + go test -race, y las pruebas del cliente web
make build       # bin/kunveno-server y web/dist
make fmt         # gofmt + go mod tidy

go test ./internal/sfu -run TestCameraFlowsBetweenTwoPeers -v    # una prueba de Go
cd web && npx vitest run src/lib/pins.test.ts                    # un archivo de pruebas web
cd web && npm run check                                          # svelte-check
```

Ejecución local: copia `deploy/kunveno/config.yaml`, pon en `media.advertise_ip` la dirección de la
máquina en la red local (los navegadores no recogen candidatos de loopback, así que con `127.0.0.1`
no hay audio ni vídeo), arranca `bin/kunveno-server -config <archivo>` y luego
`cd web && npm run dev` (Vite redirige `/ws` y `/api/` a `127.0.0.1:8080`).
`go run ./tools/loadgen -n 14 -duration 30s` añade participantes sintéticos (`-camera <imagen o
directorio>` les da cámaras con una imagen fija, `-names a,b,c` les pone nombre; requiere ffmpeg). Antes de una versión,
repasa las comprobaciones manuales de [docs/test-matrix.md](docs/test-matrix.md).

## Configuración

`config.yaml` (se lee al arrancar; el servidor rechaza claves desconocidas):

| Clave | Significado |
|---|---|
| `http.listen` | dirección a la que redirige nginx, en loopback (por defecto `KUNVENO_UPSTREAM` de `.env`, si no `127.0.0.1:8080`) |
| `media.advertise_ip` | la dirección a la que los navegadores envían audio y vídeo (por defecto `KUNVENO_ADVERTISE_IP` de `.env`, si no la dirección IPv4 principal del equipo) |
| `media.udp_port`, `media.tcp_port` | puertos de audio y vídeo (7000 por defecto; `tcp_port: -1` desactiva la reserva por TCP) |
| `media.share_max_kbps` | tope de bitrate de la pantalla compartida |
| `media.reconnect_grace` | segundos que el cliente espera a que se recupere una conexión de medios caída antes de volver a entrar (3..120; 15 por defecto). Los cortes más breves congelan el audio y el vídeo (cámaras, pantalla compartida) |
| `ui.title` | título que se muestra en la página de inicio y en la pestaña del navegador |
| `ui.reactions` | emojis que los participantes pueden enviar como reacciones (1..16; diez por defecto) |
| `ui.noise_suppression` | `true` activa la supresión de ruido (GTCRN) del cliente para quien no haya elegido (por defecto `false`) |
| `rooms[]` | `slug`, `name`, `pin`, `max_participants` y, opcionalmente, `player: {file, name}` para un vídeo en bucle del directorio media o `player: {url, name}` para una cámara en directo (`rtsp://` o `rtsps://`; las credenciales de la URL se ocultan en los registros) |
| `rooms_file` | dónde se guardan las salas creadas desde la página de inicio (`/var/lib/kunveno/rooms.json`) |
| `backgrounds_dir` | carpeta con las imágenes de fondo virtual (`/var/lib/kunveno/backgrounds`; el stack monta ahí `backgrounds/`) |
| `notes.enabled` | `true` ofrece notas de la reunión en las salas; necesita el complemento `kunveno-notes` (por defecto `false`, que oculta todo lo relativo a las notas) |
| `notes.keep` | cuánto se guardan las notas tras terminar: un número entero y `m`, `h` o `d` (`90m`, `12h`, `1d`, `2d`; por defecto `1d`) |
| `notes.live` | `true` muestra las frases en la sala a medida que se reconocen, para comprobar el reconocimiento (por defecto `false`) |
| `meetings.keep` | cuánto tiempo sigue en la lista una reunión de la que no queda nada, desde que termina: `90m`, `12h`, `30d` (por defecto `30d`) |
| `notes.summary` | `true` ofrece junto a las notas un resumen de cada reunión, redactado por el servicio de resúmenes del complemento con un LLM; requiere `notes.enabled` (por defecto `false`) |
| `notes.dir` | dónde se guardan las notas (`/var/lib/kunveno/notes`, en el stack, el volumen de datos) |
| `recording.enabled` | `true` ofrece la grabación de la reunión en las salas; necesita el complemento `kunveno-recorder` (por defecto `false`, que oculta todo lo relativo a la grabación) |
| `recording.keep` | cuánto se guarda una grabación tras terminar: un número entero y `m`, `h` o `d` (`90m`, `12h`, `1d`, `2d`; por defecto `1d`) |
| `recording.dir` | dónde se guardan las grabaciones (`/var/lib/kunveno/recordings`, en el stack, el volumen de datos) |
| `recording.max_size` | la grabación más grande que acepta el servidor: un número entero y `MB` o `GB` (`500MB`, `8GB`; por defecto `8GB`) |
| `facilitator.enabled` | `true` ofrece el interruptor del facilitador en las salas de `facilitator.rooms`; necesita el complemento `kunveno-facilitator` (por defecto `false`, que oculta todo lo relativo al facilitador) |
| `facilitator.rooms` | lista de códigos de sala que ofrecen el facilitador (`[ops]`); también puede figurar una sala creada en la página de inicio |
| `documents.enabled` | `true` guarda los documentos que el facilitador prepara durante una reunión y los muestra en la sala y en la lista de reuniones (por defecto `false`, que oculta todo lo relativo a los documentos) |
| `documents.keep` | cuánto se guarda un documento tras su último cambio: un número entero y `m`, `h` o `d` (`90m`, `12h`, `1d`, `2d`; por defecto `1d`) |
| `documents.dir` | dónde se guardan los documentos (`/var/lib/kunveno/documents`, en el stack, el volumen de datos) |
| `auth.enabled` | `true` activa el inicio de sesión (por defecto `false`: sin inicio de sesión, como antes) |
| `auth.public_url` | la dirección que la gente abre, solo `https://`; con ella se construye la URL de retorno del proveedor `<public_url>/auth/<type>/callback` |
| `auth.session` | cuánto dura un inicio de sesión, duración de Go (`12h` por defecto, de 1m a 720h) |
| `auth.invite_max` | la invitación de invitado más larga (`168h` por defecto, de 1h a 720h) |
| `auth.providers[]` | `type` (`yandex`), `name` (texto del botón), `client_id`, `allow` (patrones de login como `*@example.com`); el secreto es `KUNVENO_AUTH_<TYPE>_SECRET` en `.env` |

`.env`, junto al archivo compose, fija la versión (`KUNVENO_VERSION`), los puertos, el nombre
público del equipo para Grafana y su contraseña de administrador.

## Operación

- Registros: `journalctl -t kunveno-server --since "7 days ago" -o cat` (también `kunveno-web`,
  `kunveno-echo`, `kunveno-player`, `kunveno-prometheus`, `kunveno-grafana`, `kunveno-node-exporter`). Cada conexión
  registra su ruta de audio y vídeo (UDP o TCP), los cambios de calidad y los PIN erróneos.
- Métricas: `/metrics` en el servidor (solo loopback); Grafana en `https://<servidor>/grafana/`
  con el panel «kunveno» ya provisto.
- Datos que conservar: junto a `docker-compose.yml` `config.yaml`, `.env`, `certs/` y `media/`; y el
  volumen de Docker `kunveno_data` (salas creadas desde la página de inicio, notas, grabaciones,
  caché del reproductor).
- Una cámara RTSP debe ser alcanzable desde el servidor; el reproductor la recoge por TCP. Mientras
  el directo esté caído, el reproductor sigue en la sala sin vídeo.

## Versiones

Las versiones son etiquetas git `vX.Y.Z` en los commits de fusión en `main`; la versión aparece
en el pie de la página de inicio y en la métrica `kunveno_build_info`. Una etiqueta publica las
imágenes `ghcr.io/ssubbotin/kunveno-{server,web,echo,player}` como `X.Y.Z` y `latest`, y una
versión en GitHub con `kunveno.tgz`, el directorio de instalación con `docker-compose.yml` fijado a
esa versión. `main` publica `main`, y un pull request de este repositorio publica una vista previa
`pr-<número>` (`KUNVENO_VERSION=pr-<número>` en `.env` para probarla).

## Licencia

Copyright (C) 2026 Sergey Subbotin <ssubbotin@gmail.com>

kunveno es software libre: puedes redistribuirlo y modificarlo bajo los términos de la
[GNU Affero General Public License, versión 3](LICENSE) (`AGPL-3.0-only`). En resumen: puedes
ejecutarlo, estudiarlo, modificarlo y compartirlo; si ejecutas una versión modificada como servicio
de red, debes ofrecer a sus usuarios el código fuente de esa versión.

Hay una licencia comercial para organizaciones que no pueden aceptar los términos de la AGPL, por
ejemplo para incluir kunveno en un producto propietario, mantener privados sus cambios u ofrecer
kunveno como servicio alojado o revendido sin publicar sus cambios. Los términos comerciales
incluyen soporte. Escribe a ssubbotin@gmail.com.

El nombre «kunveno» identifica el proyecto original; los forks deben usar otro nombre.
