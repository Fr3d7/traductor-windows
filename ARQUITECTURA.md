# Arquitectura del Traductor 1.5.1

## En una frase

Es una **aplicación de escritorio híbrida con arquitectura cliente‑servidor local**: un solo
ejecutable de Go (el servidor) levanta una página web en `127.0.0.1` y la muestra en una ventana
de Microsoft Edge en modo app (el cliente). Por dentro, el servidor es un **monolito modular** y la
interfaz sigue el esquema **núcleo funcional, capa imperativa** (*functional core, imperative shell*).

```
 ┌──────────────── Ventana (Edge en modo app) ────────────────┐
 │  index.html + app.js   →  presentación y controladores       │
 │  core.js               →  dominio puro (sin DOM, se prueba solo)│
 └──────────────┬───────────────────────────────────────────────┘
                │ HTTP local 127.0.0.1:47811  (token de sesión, CSP)
 ┌──────────────▼──────────────── Traductor.exe (Go) ────────────┐
 │ rutas + middleware   puentes a Claude/Ollama   caché NASA      │
 │ reloj atómico (NTP)  centro de actualizaciones  marco de ventana│
 │ datos (JSON por archivo)      adaptadores de Windows (Win32)    │
 └───────┬───────────────┬───────────────┬───────────────┬────────┘
         ▼               ▼               ▼               ▼
   Claude API       Ollama (local)   NASA APOD      NTP: CENAM, NIST…
   (de pago)        (gratis)         GitHub/registro (actualizaciones)
                    Ollama en la nube (ollama.com/api, con la clave de la cuenta)
```

## Capas

| Capa | Archivos | Responsabilidad |
|---|---|---|
| Presentación | `web/index.html`, `web/app.js` | Pantallas, eventos, voz, dictado, barra redondeada |
| Dominio | `web/core.js` | Prompts, esquemas JSON, ejemplos sin repetir, idiomas y variantes, voces, reloj, migración de preferencias |
| Aplicación (servidor) | `main.go`, `nube.go`, `nasa.go`, `ntp.go`, `updates.go`, `frame.go` | API local, puentes, caché, hora, actualizaciones, estado del marco |
| Infraestructura | `platform_windows.go`, `frame_windows.go`, `*_other.go` | DPAPI, Win+H, Edge, Ollama, región de la ventana (Win32) |

## Patrones del servidor (Go)

- **API Gateway / proxy inverso con streaming** — `/api/claude`, `/api/ollama/*` y `/api/nube/*`
  reenvían a los motores de IA y devuelven el texto a medida que llega. Las claves de Claude y de
  Ollama en la nube nunca llegan a la página.
- **Adapter con build tags** — la misma interfaz se implementa para Windows y para otros sistemas
  (`platform_windows.go` / `platform_other.go`, `frame_windows.go` / `frame_other.go`).
- **Strategy + doble de prueba** — `frameDriver` tiene tres implementaciones: `winFrame` (Windows
  real), `noFrame` (sin marco) y `simFrame` (modo simulado para las pruebas).
- **Cadena de middleware (Decorator / Chain of Responsibility)** — `guard` (Host contra DNS
  rebinding) → `auth` (token de sesión y Origin) → la ruta.
- **Repository** — preferencias, memoria de ejemplos y una traducción por archivo JSON, con
  escritura atómica (`writeAtomic`).
- **Instancia única** por puerto + `/api/ping`, y **Watchdog / latido** (`exitReason`) para cerrar
  el programa cuando se cierra la ventana.
- **Cache‑aside** — la foto de la NASA (3 h, guarda las últimas 7) y la revisión de actualizaciones (10 min).
- **Cadena de respaldo** — hora: CENAM → NIST, Google, Cloudflare, Windows, pool.ntp.org → HTTPS →
  reloj de la PC; navegador: Edge → Chrome → Brave → el predeterminado.
- **Facade** — `checkUpdates` junta GitHub (Ollama), el registro de modelos y la lista de modelos de Claude.
- **Active Object (actor con cola de mensajes)** — el marco de Windows vive en un solo hilo del
  sistema con su bucle de mensajes; las rutas le mandan trabajos y esperan con tiempo límite.
- **Reintento y degradación elegante** — si la API responde 529/503 se reintenta; si rechaza un
  parámetro, `degradeClaudeBody` lo quita y vuelve a intentar.

## Patrones de la interfaz (JavaScript)

- **Módulos ES** y **núcleo puro**: `core.js` no toca el DOM; por eso tiene 102 pruebas de caja blanca.
- **Strategy** — `askJSON` elige Claude, Ollama o TranslateGemma sin que el resto lo note.
- **Adapter** — TranslateGemma recibe su formato oficial de prompt y responde en el mismo esquema.
- **Reducer** para leer el streaming (`claudeStreamStep`, `ollamaStreamStep`).
- **Estado único + render** — `P` (preferencias), `M` (memoria), `CUR` (traducción abierta) y
  funciones `render*` que pintan a partir de ese estado.
- **Observer** (eventos), **Command** (`data-act` con delegación de eventos), **Proxy** para el DOM (`E`).
- **Debounce / throttle** — traducción automática, guardado, medidas de la ventana.
- **Guardia contra repeticiones** — `remember` guarda lo visto, `uniqueExamples` quita repetidos y,
  si faltan ejemplos, se piden solo los que faltan.
- **Cancelación** con `AbortController` (botón Detener, cambio de traducción).
- **Migración de datos** versionada (`migratePrefs`): por ejemplo, Guatemala como primera variante.

## Seguridad

Token por sesión en la página, verificación de Host y Origin, CSP estricta (`script-src 'self'`,
`frame-ancestors 'none'`), clave cifrada con DPAPI (solo tu usuario de Windows la puede leer), lista
cerrada de sitios que se pueden abrir y límites de tamaño en todo lo que entra.

## Barra redondeada (v1.1)

Edge en modo app siempre trae su franja de título. En Windows el programa le pone una **región**
con esquinas redondas (`SetWindowRgn`) que deja ver solo el contenido web; la página dibuja la barra
con botones de colores. Minimizar, maximizar y cerrar se piden a la ventana (`ShowWindowAsync`,
`WM_CLOSE`).

**Arrastrar (1.1.1).** La página avisa las fases del gesto (`inicio`, `mover`, `fin`) y el programa
mueve la ventana con `SetWindowPos` siguiendo al cursor real (`GetCursorPos`), así no depende de
conversiones de DPI ni de que Windows acepte un `SC_MOVE` pedido desde otro proceso, que era lo que
fallaba. Los pasos se encolan y se juntan (como mucho uno en vuelo y uno esperando), y `fin` deja la
ventana justo donde se soltó. Igual que en Windows: arrastrar una ventana maximizada la restaura
debajo del puntero (`restoreRect`, función pura con pruebas) y soltarla arriba del todo la maximiza.
Los bordes usan el mismo camino con `resizeRect`, que respeta el tamaño mínimo.

Si algo no cuadra (pantalla completa, una medida rara), se quita la región y la ventana vuelve a ser
la normal.

## «Tu fondo» (1.1.1)

El fondo de Windows se copia tal como se está mostrando: `PaintDesktop` dibuja el fondo en una
imagen propia (en un hilo con píxeles reales) y se entrega como JPEG, guardado 30 s. Si la copia
falla o sale negra, se usa el archivo `TranscodedWallpaper`, que con Windows Spotlight o una
presentación de fotos puede quedar viejo.

## Ollama: arranque y descargas (1.1.2)

**Arranque con respaldo.** `POST /api/ollama-iniciar` usa `ollamaLauncher` (`ollama.go`): si el
servidor ya responde no hace nada; si no, abre la app de la bandeja y espera hasta 15 s; si esa
no levanta el servidor (en Windows, Ollama 0.33 a 0.40 busca su propio `ollama.exe` en PATH y una
comilla suelta en PATH lo deja mudo), arranca `ollama.exe serve` con su ruta completa, sin
ventana. Las piezas que arrancan programas se inyectan, así que la lógica se prueba sin Windows.

**Descargas que explican qué pasó.** `pullProblem` (función pura en `core.js`) traduce el texto
de Ollama a un caso (`viejo`, `mac`, `no_existe`, `espacio`, `danado`, `red`, `cerrado`, `otro`)
con un mensaje en español y los botones que tienen sentido. Antes de bajar gigas se revisa la
versión mínima de Ollama para el modelo y el espacio libre (`GET /api/ollama-disco`, que mide la
carpeta de modelos: `OLLAMA_MODELS` o `~/.ollama/models`). El aviso queda a la vista con
«Reintentar» (Ollama retoma la descarga), «Copiar detalle» (`pullReport`) y el comando para
PowerShell; mientras el aviso está abierto la app revisa cada 4 s si el modelo ya apareció.

## Cambios de la 1.1.3

**Foto del día.** APOD se mudó a science.nasa.gov el 29-sep-2026 y la API vieja
(`api.nasa.gov/planetary/apod`) devuelve el logo de la NASA con el título «NASA Science» (la
archivan el 1-dic-2026). `nasa.go` lee `science.nasa.gov/wp-json/wp/v2/apod-basic/AAMMDD` (sin
clave), con la fecha de Nueva York (`time/tzdata` embebido), limpia el HTML del texto, rechaza
registros degradados (logo o «NASA Science»), pide la imagen a 2560 px (3840 en «alta
resolución») y descarta imágenes de menos de 1200 px (miniaturas de video): en esos casos usa la
foto de días anteriores, hasta una semana.

**Instalar Ollama.** `ollama_install.go`: `ollamaInstaller` (pasos inyectables) descarga
`OllamaSetup.exe` de ollama.com (o usa el de Descargas —carpeta conocida `FOLDERID_Downloads`— o el
que la persona elige y sube la página), revisa con `Get-AuthenticodeSignature` que la firma sea
válida y de Ollama Inc., lo ejecuta con `/SP- /SILENT /SUPPRESSMSGBOXES /NORESTART` (sin
administrador) y lo abre con `ollamaLauncher`. El avance llega a la página en líneas JSON. Si
Ollama está en otra carpeta, se encuentra por el registro de desinstalación.

**Tus fondos.** `fondos.go`: varias imágenes en `<datos>/fondos/<id>`, con alta, baja y lista; la
imagen única de antes pasa sola con el id `000000000001`. La página guarda `propio:<id>` y
ofrece «Deshacer» al quitar una.

**Barra redondeada más firme.** La página manda el tamaño de su área (px reales) al abrir, al
cambiar de tamaño y de escala; con eso `insetsFromSize` calcula los bordes (iguales a los lados y
abajo) aunque Edge no muestre su ventana hija, y solo cuentan las hijas visibles del tamaño de la
página. Si la región quedó de otro tamaño y aún no hay medidas, se quita y el estado lo avisa.
Ya no existe la barra «clásica»: la migración de preferencias v4 pone `marco: 'mac'`.

**Detalles.** `loadAPOD` descarta una foto guardada que en realidad es el logo (la guardaban
versiones anteriores). La descarga del instalador se corta si pasa un minuto sin recibir nada;
el instalador no se detiene si se cierra el Traductor a la mitad (cortarlo dejaría Ollama a
medio instalar) y el temporal (≈1.5 GB) se borra al terminar. La búsqueda en el registro se
guarda medio minuto. La cápsula de idiomas usa dos columnas iguales cuando hay espacio, así el
botón de intercambiar queda al centro, y `centerCaps` la lleva al centro de la ventana.

## «Básico y avanzado» (1.2.0)

Una tarjeta entre la traducción y los ejemplos compara el inglés de libro de texto con el que usa
la gente, frase por frase. Todo lo que decide vive en `core.js` (funciones puras, con pruebas).

- **Qué lado enseña.** `nivelesTexto` toma siempre el lado en inglés: la traducción si se tradujo
  del español y el original si se tradujo del inglés. Si ninguno es inglés, la tarjeta lo dice y no
  se pide nada. `nivelesLugar` elige Estados Unidos o Reino Unido según `P.varEn`.
- **Pedido estructurado.** `sysNiv` y `userNiv` arman el prompt (máximo 600 caracteres de inglés,
  `NIV_MAX`) y `S_NIV` es el esquema JSON: `frases[]` con `basico`, `avanzado`, `espanol`,
  `registro` y `nota`, y `otras[]` con `texto`, `registro` y `nota`. Va por la misma Strategy
  `askJSON`, así que funciona igual con Claude (`output_config.format`) y con Ollama (`format`).
- **Normalizar.** `normNiveles` recorta, quita filas vacías, marca `igual` cuando la forma básica
  ya es la natural (misma `exKey`), deja como mucho 6 filas y 3 «otras» sin repetir.
- **Orden.** Con Ollama, `afterResult` pide primero la tarjeta y después los ejemplos: en una PC
  común Ollama atiende de uno en uno, y así lo corto llega primero. Con Claude van en paralelo.
  «Otras formas» repite el pedido con lo ya mostrado como lista que evitar.
- **Memoria y cancelación.** El resultado se guarda en la sesión (`CUR.niv`, con clave
  `texto|variante`), así el historial lo muestra sin otro pedido; cambiar la variante de inglés lo
  vuelve a pedir. Un `AbortController` lo corta al cambiar de traducción. `P.niveles` (Ajustes →
  Traducción y ejemplos) lo oculta y evita los pedidos. Guardar la tarjeta o los ejemplos ya no
  vuelve a pintar la lista del historial.
- **Simulación.** El servicio simulado reconoce el esquema (`frases`) y responde una fila por
  frase, así la tarjeta se prueba sin IA real.

## Cambios de la 1.2.1

**Sin hueco arriba.** Con la región puesta, Windows 10 seguía dibujando (DWM) la línea blanca de
arriba de la ventana y bordes de 1 px por fuera de la región, así que la franja de Edge, ya
recortada, se veía como un hueco transparente con una línea encima. Mientras está la región,
`ncQuiet` apaga el dibujo del marco (`DWMWA_NCRENDERING_POLICY = DWMNCRP_DISABLED`, lo mismo que
hace Chromium cuando él mismo recorta una ventana) y, en Windows 11, también el borde
(`DWMWA_BORDER_COLOR = DWMWA_COLOR_NONE`). Si Edge lo vuelve a prender, se apaga otra vez (con
tope). Al quitar la región se prende de nuevo (`dropRegion`).

**Maximizar sin franja.** `ShowWindow(SW_MAXIMIZE)` deja la franja de título de Edge arriba de la
pantalla (de 24 a 31 px que la región dejaba transparentes). Ahora el botón verde, el doble clic y
soltar arriba usan `fillRect`: la ventana se coloca para que la página quede justo sobre el área
de trabajo del monitor, con la franja y los bordes por fuera. Para Windows es una ventana normal;
el programa recuerda dónde estaba (`pRestore`) para restaurarla o para dejarla debajo del puntero
al arrastrar, y deja de tomarla como maximizada si alguien la mueve (`stillFilled`). Si Windows la
maximizó por su cuenta (Win + ↑), el botón verde la restaura como antes. El Traductor abre Edge
con `--window-size` y `--window-position`, así que la siguiente vez abre en su tamaño normal.

**Barra de idiomas que se pliega.** `plegarBarra` (pura, en `core.js`) suma el desplazamiento
mientras va en la misma dirección: al bajar 12 px seguidos, ya pasada la barra, se pliega; al
subir 12 px, o arriba del todo, vuelve. La página no la pliega con un menú abierto ni por un
desplazamiento que no hizo la persona (la página que se acomoda sola al cargar algo). Sale con
`transform` (sin `opacity`, que apagaría el desenfoque del vidrio) y queda con `visibility: hidden`.

## Cambios de la 1.5.1

**La clave de Ollama, lo más fácil.** `showSetup` (sin motor listo, y no Claude) trae un formulario
`[data-quick]` con la clave; `usarClaveNube` es el único camino para guardarla (tarjeta, Ajustes y el
aviso): la guarda, revisa el saldo y, si Ollama responde 401, la borra (la acaba de poner esa misma
acción) y dice por qué; si queda, pone `P.prov = 'nube'` y `setupDone`. Con texto escrito traduce de
inmediato. Sin motor, `translate` ya no abre Ajustes encima de la tarjeta (con Claude sí).
`#welcomeNube` aparece en la bienvenida y cuando Ajustes se abre sin motor listo. Aviso único
(`P.avisoNube`) para quien ya traducía con su PC. Con la nube, `Upd.usedModels()` no revisa modelos
de la PC (nada de descargas), `pendingUpdates` no anuncia Ollama ni modelos y la fila de Ollama dice
«No hace falta» en vez de error. Ningún modelo de la nube es gratis (desde fines de octubre de 2026
Ollama cobra cada pedido): `gruposNube` pone arriba los buenos y baratos para traducir (`NUBE_BUENOS`:
gemma4, gpt-oss) y `#nubeAviso` avisa si el elegido es otro.

**Sin traducir.** `sinTraducir(src, t, destino)`: con 3 palabras o más, la «traducción» igual a tu
texto (`mejoraKey`) o en el idioma de origen (`detectarIdioma`) no cuenta. En `translate`, si pasa
(gemma3:1b lo hace), se usa la de Edge con un aviso o se lanza un error con qué hacer; `normMejora`
recibe el texto original y no reemplaza la de Edge con él.

## Cambios de la 1.5.0

**Ollama en la nube (`nube.go`).** Tercer motor (`P.prov = 'nube'`): la misma API de Ollama, pero en
`https://ollama.com/api` con la clave de API de la cuenta (`Authorization: Bearer …`). La clave se
guarda cifrada con DPAPI en `config.json` (`nube_clave`, aparte de la de Claude; también se lee
`OLLAMA_API_KEY`) y `nubeKeyProblem` rechaza lo que con seguridad no es una clave: la de Anthropic,
la clave pública de la instalación (`ssh-ed25519…`) y lo que no cabe en un encabezado. El puente
`/api/nube/{op}` solo permite `tags` (pública), `balance`, `show` y `chat` —nada de bajar, subir ni
borrar— y pasa `Retry-After`. La base se cambia con `TRADUCTOR_OLLAMA_NUBE` (las pruebas la apuntan
al simulador).

En la nube **no hay salida estructurada** (Ollama no la admite allá), así que `nubeBody` no manda
`format`: la forma del JSON va dentro del pedido (`esquemaCorto`, con «…» = texto y «a|b» = una
opción) y `parseJSON` tolera ```json y texto alrededor. Tampoco manda `keep_alive` ni `num_ctx`
(no aplican), sí `think: false` (respuesta directa; los modelos que no pueden apagarlo razonan lo
mínimo) y `num_predict` = `maxTokens`, porque allá se paga por palabra. El modelo sale de
`elegirNube`: el que eligió la persona si la nube lo tiene, si no el primero de `NUBE_PREF`
(gemma4:31b, gemma4, gpt-oss…).

Mismo camino que el modo gratis (`viaOllama`): Edge al instante, la traducción con contexto, la
corrección, «Básico y avanzado» y los ejemplos; solo cambia a dónde va el pedido (`askJSON` →
`nubeOPC`). **Respaldo:** `nubeOPC` prueba la nube y, si falla (sin internet, 25 s sin respuesta,
sin saldo, clave mala) y hay un modelo en la PC, sigue con `ollamaJSON` y avisa una vez. 429/502/503
tienen un reintento corto (lo que diga `Retry-After`, hasta 5 s), salvo falta de saldo (`sinSaldo`).
Ajustes muestra el saldo (`/api/balance` → `saldoNube`: lo del plan y lo comprado, o el porcentaje
de sesión y semana de los planes viejos) y la lista de modelos (`/api/tags`). La misma caja de
opciones de Edge (`#fastBox`) se mueve entre la configuración local y la de la nube.

**Velocidad de la IA de la PC.**
- `esquemaCorto`: el esquema completo («type», «properties», «required»…) era hasta la mitad del
  pedido y la PC lo lee antes de contestar; ahora va una forma corta (≈70 % menos) y la salida la
  sigue atando el esquema completo en `format`. Con Ollama local, las listas llevan tope
  (`conTopes`, `maxItems`; Claude no lo acepta).
- Respuesta progresiva: `objetosParciales` saca los objetos ya completos de la lista mientras la IA
  escribe; las tarjetas de ejemplos y las filas de «Básico y avanzado» aparecen una por una.
  `S_EXX` pone `terminos_clave` y `ejemplos` primero.
- `precalentar`: con la PC sin trabajo, un pedido de un solo token con las instrucciones de la
  traducción con contexto deja ese prefijo leído en la caché de Ollama; `keep_alive` de 60 min.
- Medición: el último evento del chat trae `eval_count`/`eval_duration` (`velocidad`, `Vel`) y
  `/api/ps` dice si el modelo está en la tarjeta de video (`size_vram`). Ajustes muestra las
  palabras por segundo y, si un modelo grande va lento (`vaLento`, `esGrande`), recomienda
  gemma3:4b o la nube. En una PC lenta no se hace un segundo pedido por un par de ejemplos
  repetidos (solo si faltan más de la mitad), y la mejora de Edge se limita a 400 caracteres.
- Descargas con confirmación: elegir un modelo no instalado en la lista ya no descarga; `#olConfirm`
  dice qué es y cuánto pesa (TranslateGemma: «otro modelo, aparte del principal») y espera
  «Descargar». `mismoModelo` trata `:latest` como el mismo modelo.

## Cambios de la 1.4.1

**Una versión nueva reemplaza a la vieja abierta.** Antes, si la ventana de una versión anterior
seguía abierta, el exe nuevo veía su puerto ocupado por «el Traductor», abría una ventana de ese
servidor viejo y terminaba: se veía la versión vieja. Ahora `listen` pregunta la versión
(`pingPort`); si es la misma o más nueva abre una ventana de esa (como antes); si es anterior,
`askToClose` lee la clave de su página y llama a `POST /api/cerrar`, que cierra su ventana (acción
«cerrar» del marco) y el programa (`a.quit`), y toma su puerto. Las versiones antes de la 1.4.1 no
tienen esa ruta: entonces usa el puerto siguiente y `/api/estado` trae `versionVieja`, con la que
la página pide cerrar la otra ventana. Ajustes muestra la versión.

**Esperas sin texto.** «Básico y avanzado» y los ejemplos muestran solo esqueletos (`nivSkel`,
`exSkel`) mientras esperan o trabajan; el aviso queda en un texto oculto (`sr-only`, `role=status`)
para lectores de pantalla y como marca para las pruebas (`#exLoad`).

**Corregir en el mismo pedido.** `userTr(texto, dir, corr)` agrega `corrInstr` y los esquemas
`S_TRLC`/`S_TRC` ponen `corregido` antes de `traduccion`: la IA arregla el texto y traduce esa
versión en un solo viaje. Lo usan la traducción en la PC, la de Claude y la mejora de la traducción
de Edge; `aplicarCorreccion` cambia el texto sin volver a traducir. `loadCorreccion` (pedido aparte
y traducir otra vez) queda solo para TranslateGemma o con la mejora de Edge apagada (`_corr`).

## Cambios de la 1.4.0

**Traducción con contexto sobre la de Edge.** El traductor de Edge es rápido pero literal: falla con
modismos y con el sujeto que no se escribe. `loadRevision` ya no le pide a Ollama una revisión
(`S_REV`, que un modelo chico daba por buena casi siempre): le pide su propia traducción con
`sysTrL` y la dirección fija (`userTr(texto, 'en-es')`), sin mostrarle la de Edge para que no se
ancle en ella. `sysTrL` ahora dice cómo traducir según el contexto: el tipo de texto, quién habla y
a quién; la persona (con «you/your» y sin sujeto, casi siempre «yo»); género y número; modismos en
su equivalente y en forma de diccionario si el texto es solo la expresión; gramática, tiempos,
concordancia y puntuación. `normMejora` descarta lo que es igual (sin contar mayúsculas, espacios
ni signos; un acento sí cuenta) y lo que no está en el idioma de llegada. Si es distinta, reemplaza
sola la de Edge (`edge` guarda la original, `revision.aplicada`) y «Ver la de Edge» / «Usar esta»
alternan. Usa el modelo principal, el mismo de los ejemplos, para no cambiar de modelo en una PC
con poca memoria. Va primero; después, la corrección del texto, «Básico y avanzado» y los ejemplos.

**Sin líneas de estado.** `renderResult` ya no pinta «Al instante con el traductor de Edge», «Ollama
está revisando…» ni «Buscando matices…»: lo que llega aparece solo. Comparar con Ollama quedó en un
botón del pie (`#iaBtn`, `data-act="tr-ia"`), visible solo con traducciones de Edge.

**Corregir lo que escribes.** `loadCorreccion` (con `P.corregir`) le pide a la IA el texto corregido
(`sysCorr`, `userCorr`, esquema `S_CORR` con `corregido`; vacío si está bien), hasta `CORR_MAX`
(800). `normCorreccion` solo acepta una corrección del mismo texto: si solo cambia un punto final o
espacios, si quita mayúsculas (un título), si cambia la cantidad de renglones, si cambió de idioma
(`detectarIdioma`) o si se parece menos del 50 % (`similitud` con `distancia` de Levenshtein sobre
`baseTexto`), no toca nada. Si corrige, cambia el texto, guarda en `Corr.ok` lo ya revisado para no
volver a pedirlo, muestra el cambio (`diffPalabras`) con «Deshacer» y traduce otra vez. No corre con
imágenes ni si la persona escribió algo mientras tanto.

**Papelera.** Borrar una traducción pone `borrada` (fecha) en su archivo y la pasa de `SESS` a `PAP`;
`restaurar` la quita. Al abrir, la lista del servidor se separa por esa marca. La lista guarda
hasta `SESS_MAX` (300): las más viejas pasan a la papelera en vez de perderse; la papelera guarda
`PAP_MAX` (300) y `limitePapelera` dice cuáles se borran para siempre al pasarse. Los filtros son
puros: `coincide` (todas las palabras, sin acentos ni mayúsculas, en el texto y la traducción;
también lo usa el buscador del historial), `enFecha` (hoy, ayer, 7 o 30 días, más de 30, o un rango
de días locales en cualquier orden), `filtrarPapelera`, `hayFiltro` y `etiquetaFiltro` («Borrar las
3 con «café»»). Lo elegido siempre está a la vista (al filtrar se suelta lo demás). Borrar para
siempre va en un solo pedido, `POST /api/sesiones/borrar {"ids": [...]}`, que rechaza todo si un
identificador no es válido. Los botones que borran piden un segundo clic (`armar`). `put` ya no
manda con `keepalive` más de 60 KB a la vez: Chromium rechaza más de 64 KB en vuelo y, al mover
muchas a la papelera, los guardados fallaban.

**Eliminar modelos.** El puente a Ollama acepta `DELETE /api/ollama/delete` (con cuerpo), que llega a
`DELETE /api/delete` de Ollama. Ajustes muestra «Modelos en tu PC» con tamaño y uso, y «Eliminar» con
segundo clic; si era el traductor especializado, se quita de las preferencias.

**«Básico y avanzado» ordenado.** `normNiveles` junta las filas con la misma forma básica (un modelo
chico daba «Show more» seis veces): queda la primera y las demás pasan a `otras` (hasta
`OTRAS_MAX`, 6), que ahora traen `espanol`. `agruparOtras` las junta por registro, de lo más neutro a
lo más informal, y guarda el índice para escucharlas. Lo guardado con versiones anteriores se
ordena igual al mostrarlo. Mientras la IA trabaja, `enCola` hace que la sección y los ejemplos digan
«En un momento…» (o «Prepararla» / «Crear ejemplos» si se detuvo), no la muestra de antes de
traducir, que ahora elige 2 de 10 pares al abrir.

**Ventana.** `fill` mueve la ventana con `SWP_NOSENDCHANGING`: sin `WM_WINDOWPOSCHANGING`, Windows no
recorta el alto de una ventana normal a su «tamaño máximo de arrastre» (la pantalla más los
bordes). Con la barra de tareas escondida, a un costado o en otro monitor, el área de trabajo mide
lo mismo que la pantalla y la franja de título de Edge no cabía: quedaba una franja de ~20 px
abajo. La barra lateral deja Ajustes y la papelera al fondo (`.s-foot{margin-top:auto}`), también
plegada. Los avisos dentro de la papelera salen arriba, para no tapar sus botones.

**Micrófono.** `Mic` lee el permiso con `navigator.permissions.query` (sin preguntar). Con «prompt»,
antes del aviso de Edge explica que es el Traductor; con «denied» ni lo intenta y ofrece Win + H.

## Cambios de la 1.3.0

**Traducción al instante con el traductor de Edge.** Edge trae el Translator API, con modelos de
traducción que corren en el equipo. En el modo gratis, `edgeTranslate` detecta el idioma sin IA
(`detectarIdioma`: ñ, ¿, ¡, acentos, contracciones y palabras frecuentes; si duda, traduce Ollama),
traduce línea por línea (`partirLineas`, así respeta listas y saltos) y marca el resultado con
`motor: 'edge'` y `_extras`, para que los matices lleguen con los ejemplos. `EdgeTr` guarda un
traductor por par de idiomas y su disponibilidad. La descarga solo empieza con un clic o una tecla
(Edge pide activación del usuario): el botón «Descargar» de Ajustes o «Traducir». Si no está, se
está descargando o falla, sigue el camino de Ollama. «Traducir con Ollama» fuerza la IA
(`translate({ia: true})`). Con Edge listo, la espera al escribir baja a 600 ms y Ollama arranca
1.2 s después, para no trabajar mientras la persona sigue escribiendo.

**Ollama revisa la traducción de Edge.** `loadRevision` va primero, antes de «Básico y avanzado» y
los ejemplos: `sysRev` y `userRev` con el esquema `S_REV` (`ok`, `correccion`, `problemas`), hasta
`REV_MAX` (1200 caracteres). `normRevision` descarta las correcciones que solo cambian signos o
mayúsculas. No reemplaza nada sola: «Usar la corrección» guarda la de Edge en `edge` para poder
volver, y rehace «Básico y avanzado» si cambió el inglés. La revisión queda en la sesión.

**Texto de imágenes con el lector de Windows.** `POST /api/ocr` guarda la imagen en una carpeta
temporal y corre `Windows.Media.Ocr` desde Windows PowerShell 5.1 con `-EncodedCommand`. Las rutas
y el idioma van por variables de entorno y el resultado se escribe en un archivo UTF-8; `parseOCR`
acepta también el objeto suelto que PowerShell 5.1 hace de un arreglo de un elemento. Sin lector o
sin idiomas responde 501 y la página no lo vuelve a pedir. La página junta las líneas en párrafos
(`ocrParrafos`: hueco grande, viñeta o número empiezan otra línea; une palabras cortadas con guion)
y traduce como texto. Si no hay texto, el modelo mira la imagen. Fuera de Windows hay un lector
simulado para las pruebas (`TRADUCTOR_OCR=simulado`).

## Cambios de la 1.2.2

**Traducción rápida en la PC.** Sin tarjeta de video, a Ollama le cuesta tanto leer el prompt como
escribir cada campo. Con Ollama, el primer pedido lleva `sysTrL` (unos 760 caracteres en vez de
1900) y el esquema `S_TRL` (idioma de origen, de destino y la traducción). El análisis (tipo,
registro, pronunciación, alternativas, notas y términos clave) se pide después junto con los
ejemplos (`S_EXX`), por el mismo camino que ya usaba TranslateGemma (`_extras`); si todavía no hay
términos clave, la IA elige la expresión a practicar. Con Claude todo sigue en un solo pedido.

**Cortar lo anterior.** `cancelAI` corta la traducción, «Básico y avanzado» y los ejemplos al
traducir otra vez, al borrar el texto, al abrir otra traducción y al detener. Antes «Básico y
avanzado» seguía corriendo y, como Ollama atiende de a uno, la traducción nueva esperaba su turno.
`trGen` evita que, al cortarse, se pidan los ejemplos de la traducción vieja. El proxy de Go usa
el contexto de la petición, así que Ollama deja de generar en cuanto la página corta. El servicio
simulado de las pruebas ahora responde solo los campos que pide el esquema, como Claude y Ollama.

**Más ejemplos por consulta.** `DEF.nEj` pasa de 4 a 6 y se puede elegir 8 (`N_EJ = [3, 4, 6, 8]`).
La migración de preferencias v5 cambia los 4 de antes por 6 una sola vez (después se respeta lo que
elijas) y descarta valores que no estén en la lista. El límite de tokens del pedido crece con la
cantidad (`max(3000, 1200 + 320·n)`). Con Ollama todos los pedidos siguen con `num_ctx` 6144, que
alcanza para 8 ejemplos más la lista de los ya vistos: cambiarlo en un solo pedido haría que Ollama
volviera a cargar el modelo.

## Pruebas

Pirámide de pruebas con servicios simulados (`pruebas/comun/mock_servicios.py`): caja blanca (Go y
JavaScript), caja gris (API y Playwright revisando lo que llega a los servicios) y caja negra
(Playwright, Selenium, Cypress, Appium y Katalon). Detalles en `pruebas/LEEME-PRUEBAS.md`.
