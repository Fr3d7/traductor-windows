# Pruebas del Traductor 1.5.1

478 pruebas en tres niveles. Todas usan **servicios simulados** (Claude, Ollama en la PC y en la
nube, NASA, GitHub, registro de modelos y relojes atómicos), así que los resultados siempre son los mismos y no se
gasta nada.

| Nivel | Qué revisa | Herramienta | Carpeta | Casos |
|---|---|---|---|---|
| Caja blanca | Funciones y rutas por dentro del servidor Go | `go test` + httptest | `../*_test.go` | 104 |
| Caja blanca | Lógica pura de la interfaz (`web/core.js`) | `node:test` | `caja_blanca/js` | 105 |
| Caja gris | La API local: seguridad, datos, puentes a los servicios | pytest + urllib | `caja_gris` | 43 |
| Caja negra / gris | La app completa en el navegador, como una persona | Playwright | `caja_negra/playwright` | 145 |
| Caja negra | Los mismos flujos con WebDriver | Selenium | `selenium` | 24 |
| Caja negra / gris | Flujos, fallas y lentitud simuladas con `cy.intercept` | Cypress | `cypress` | 25 |
| Caja negra | La **ventana real** de Windows: botones, teclado, arrastrar | Appium (WinAppDriver) | `appium` | 15 |
| Caja negra | Proyecto listo para Katalon Studio | Katalon | `katalon` | 17 |

Los IDs dicen el tipo: `CB-G` y `CB-J` caja blanca, `CG` caja gris, `CN`, `SE`, `CY`, `AP`, `KT` caja negra.

## Correr todo en Windows

```bat
pip install -r pruebas\requisitos.txt
python -m playwright install msedge
pruebas\ejecutar_todo.bat
```

Corre lo que tengas instalado (Go y Node son opcionales), levanta el entorno de pruebas en el
puerto 47900 con una copia del programa —tu Traductor normal y tus datos no se tocan— y abre
`pruebas\reporte\reporte.html` con el resultado y el catálogo (`catalogo.csv`).

* **Cypress:** una vez, `cd pruebas\cypress` y `npm install`. Después lo corre `ejecutar_todo.bat`
  (o tú: `npx cypress open`).
* **Katalon Studio:** abre la carpeta `pruebas\katalon` y corre *Test Suites / Suite Traductor*
  con Edge (Chromium). Si tienes `katalonc`, `ejecutar_todo.bat` la corre solo.
* **Appium:** activa el Modo de desarrollador, instala WinAppDriver 1.2.1, luego
  `npm install -g appium` y `appium driver install windows`. Con `appium` abierto en otra
  ventana: `pruebas\ejecutar_appium.bat`. Estas pruebas manejan la ventana de verdad (incluida
  la barra redondeada): no uses el mouse mientras corren.

Las pruebas nunca tocan el Ollama real de tu PC: el entorno pone `TRADUCTOR_BUSCAR_OLLAMA=0` y
`TRADUCTOR_DISCO_LIBRE` (espacio libre fijo), y Ollama lo simula `comun/mock_servicios.py`
(versión, fallas de descarga). CN-079 y CN-080 usan un `ollama` de mentira hecho con un script de
shell, así que solo corren en Linux y macOS.

El traductor de Edge (Translator API) tampoco se usa de verdad: el navegador de las pruebas lo trae,
pero las preferencias base lo apagan (`edgeTr: false`) y Playwright lo borra de la página. Las pruebas
que lo prueban ponen uno simulado que responde «[en] texto» o «[es] texto». El lector de texto de
Windows se simula con `TRADUCTOR_OCR=simulado` (y `TRADUCTOR_OCR_TEXTO`); sin esa variable, fuera
de Windows `/api/ocr` responde 501 y las imágenes las mira el modelo, como antes.

Desde la 1.4.0 las preferencias base también apagan la traducción con contexto que reemplaza la de
Edge (`revisar: false`) y la corrección de lo que escribes (`corregir: false`), para que cada prueba
pida a la IA solo lo que revisa. Las pruebas de esas dos funciones las prenden. El Ollama simulado
traduce con contexto unos casos fijos («Beat around the bush» → «Andarse con rodeos», «Died In
Your Arms» → «Morí en tus brazos»), corrige unas faltas fijas («helo wrold» → «Hello world») y
borra modelos con `DELETE /api/delete`.

Desde la 1.5.0 el simulador también hace de **Ollama en la nube** en el puerto 9913
(`TRADUCTOR_OLLAMA_NUBE`): `/api/tags`, `/api/balance`, `/api/show` y `/api/chat` con
`Authorization: Bearer`. Claves de prueba: `olm-prueba…` sirve (saldo 23.40 US$), `olm-sinsaldo…`
sirve pero sin saldo y cualquier otra da 401. Como la nube de verdad, no acepta `format` (salida
estructurada) y se queja si no llega `think: false`; contesta el JSON dentro de ```json. Con
`nube_falla` («saldo», «ocupada» con `Retry-After`, «caida») se simulan sus fallas. El Ollama de la
PC simulado ahora manda al final cuánto leyó y escribió (`ollama_tps` palabras por segundo) y
responde `/api/ps` (`ps_vram` 0: solo el procesador). El entorno quita `OLLAMA_API_KEY` para que
ninguna prueba use una clave de verdad.

## Entorno de pruebas a mano

```bat
pruebas\windows\iniciar_entorno_pruebas.bat            :: sin ventana (Selenium, Cypress, Katalon)
pruebas\windows\iniciar_entorno_pruebas.bat ventana    :: con la ventana (Appium)
pruebas\windows\detener_entorno_pruebas.bat
```

## Qué se corrió al entregar

En el equipo de desarrollo (Linux) se corrieron 438 pruebas y pasaron todas: Go, node:test, la
API, Playwright, Selenium y Katalon. Selenium y Katalon corrieron con un ChromeDriver real; como
ahí no había red para instalar los paquetes oficiales, se usaron un cliente WebDriver mínimo y una
capa WebUI mínima con la misma interfaz. Cypress y Appium (40 pruebas) quedaron escritas y se
corren en Windows con los pasos de arriba.
