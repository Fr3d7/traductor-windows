<div align="center">

<img src="web/icon.png" width="96" alt="Ícono del Traductor">

# Traductor · Inglés ⇄ Español para Windows

**Un traductor de escritorio con IA que entiende el contexto:** modismos, quién habla, género y tu variante del español.
Traduce al instante con el traductor de Edge y en segundos la IA lo deja como lo diría una persona, en tu PC (gratis) o en la nube.

![Versión](https://img.shields.io/badge/versión-1.5.1-0a84ff)
![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-0078d4?logo=windows&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.24-00add8?logo=go&logoColor=white)
![Sin dependencias](https://img.shields.io/badge/dependencias-0-30d158)
![Pruebas](https://img.shields.io/badge/pruebas-478-30d158)

![El Traductor ajusta al contexto «Stop beating around the bush»](docs/capturas/traduccion.png)

</div>

## Qué hace

Un traductor palabra por palabra convierte *«Stop beating around the bush»* en *«Deja de golpear alrededor del arbusto»*. Este dice **«Deja de andarte con rodeos»**, porque traduce la idea y no las palabras.

- **Traducción con contexto.** Edge traduce al instante y la IA la vuelve a traducir entendiendo modismos, quién habla (primera o tercera persona), género y número. Si sale distinta, la reemplaza sola. La de Edge sigue a un clic.
- **Básico y avanzado.** Cada frase como la dice un libro de texto y como la dice la gente en Estados Unidos o el Reino Unido, con su registro: neutro, informal, coloquial o jerga.
- **Ejemplos que no se repiten.** Por contexto (trabajo, pareja, viaje…), modo y gramática, con audio en los dos idiomas. Cada tanda evita los que ya viste.
- **Corrige lo que escribes** antes de traducir, y se puede deshacer.
- **Imágenes.** Pega o suelta una captura: lee el texto con el lector de Windows y lo traduce.
- **Dictado y voz.** Dicta por voz y escucha la traducción, a velocidad normal o lenta.
- **Español de Guatemala primero**, y también de México, de España o neutro.
- **Historial y papelera.** Busca tus traducciones. Lo que borras va a la papelera, de donde se restaura o se borra para siempre por fecha o por palabra.
- **Interfaz de vidrio** con barra de título redondeada, modo oscuro, la foto del día de la NASA de fondo y la hora exacta de servidores atómicos (CENAM, NIST).
- **Actualizaciones con un botón** para los modelos de IA, Ollama y la foto del día.

## Tres motores de IA

| Motor | Costo | Para quién |
|---|---|---|
| **Gratis, en tu PC** · Ollama con Gemma de Google | $0, funciona sin internet | Quien quiere privacidad total. Sin tarjeta de video va más lento. |
| **Ollama en la nube** · tu clave de ollama.com | Por uso: unos 0.1 ¢ de dólar por traducción completa con Gemma 4 (precios de dic. 2026) | Lo más fácil y rápido: pegas tu clave y listo, sin descargar modelos. |
| **Claude** · clave de Anthropic | Por uso | La máxima precisión. |

Con la nube, si falla o se acaba el saldo, el Traductor sigue con el modelo de tu PC (si tienes uno) y te avisa.

## Capturas

<table>
  <tr>
    <td width="50%"><img src="docs/capturas/ejemplos.png" alt="Ejemplos de uso por contexto, modo y gramática"></td>
    <td width="50%"><img src="docs/capturas/basico-y-avanzado.png" alt="Básico y avanzado: inglés de libro y como lo dice la gente"></td>
  </tr>
  <tr>
    <td align="center"><b>Ejemplos de uso</b></td>
    <td align="center"><b>Básico y avanzado</b></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/capturas/modo-oscuro.png" alt="Modo oscuro"></td>
    <td width="50%"><img src="docs/capturas/motores-de-ia.png" alt="Ajustes: los tres motores de IA"></td>
  </tr>
  <tr>
    <td align="center"><b>Modo oscuro</b></td>
    <td align="center"><b>Ajustes · motores de IA</b></td>
  </tr>
</table>

## Descargar y usar

1. Descarga el zip de la [última versión](../../releases/latest) y extráelo.
2. Abre `Traductor.exe`. Como todavía no tiene firma digital, Windows puede mostrar «Windows protegió tu PC». En ese caso, pulsa «Más información» y luego «Ejecutar de todas formas».
3. La primera vez eliges el motor de IA. Lo más fácil es pegar tu clave de ollama.com; lo gratis es instalar Ollama y descargar `gemma3:4b` (unos 3.3 GB), que el Traductor hace por ti.

Tu historial y tus ajustes se guardan en tu PC. Al instalar una versión nueva se conservan.
La guía completa está en [docs/LEEME.txt](docs/LEEME.txt).

## Compilar desde el código

Solo necesitas [Go 1.24](https://go.dev/dl/); no hay otras dependencias.

```bash
# desde Linux o macOS
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H=windowsgui -s -w" -o Traductor.exe .
```

```powershell
# desde Windows (PowerShell)
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-H=windowsgui -s -w" -o Traductor.exe .
```

El ícono y los datos de la versión van en `rsrc_windows_amd64.syso`, que se arma con lo que hay en [`recursos/windows`](recursos/windows):

```bash
llvm-rc -c 65001 -fo app.res app.rc && llvm-cvtres /machine:x64 /out:../../rsrc_windows_amd64.syso app.res
```

## Arquitectura

`Traductor.exe` es un solo programa en Go. Sirve la interfaz en `127.0.0.1`, con una clave nueva en cada arranque, y la muestra en una ventana propia de Edge.

```mermaid
flowchart LR
  UI["Interfaz web<br/>index.html · app.js · core.js"] -->|"127.0.0.1 + clave de sesión"| GO["Traductor.exe (Go)"]
  UI --> EDGE["Traductor de Edge<br/>(en el equipo)"]
  GO --> OL["Ollama en tu PC"]
  GO --> NUBE["Ollama en la nube"]
  GO --> CL["Claude API"]
  GO --> EXT["NASA · NTP · GitHub"]
  GO --> WIN["Windows: ventana, DPAPI,<br/>lector de texto, fondo"]
```

- **Presentación** (`web/index.html`, `web/app.js`): la interfaz.
- **Dominio puro** (`web/core.js`): prompts, esquemas JSON y reglas, sin tocar la página. Por eso tiene 105 pruebas propias.
- **Servicios** (Go): puente con streaming a los motores de IA, foto de la NASA, hora por NTP, actualizaciones.
- **Infraestructura de Windows** (`*_windows.go`): Win32 desde Go sin cgo para la ventana, el cifrado con DPAPI y el OCR de Windows.

Los detalles y las decisiones de cada versión están en [ARQUITECTURA.md](ARQUITECTURA.md).

## Seguridad y privacidad

- Con el motor gratis, tus textos no salen de tu PC.
- Las claves de API se guardan cifradas con tu usuario de Windows (DPAPI) y la página nunca las ve: el programa las agrega al reenviar cada pedido.
- El servidor solo escucha en `127.0.0.1`, exige la clave de la sesión, revisa el origen de cada pedido y usa una política de contenido estricta (CSP).
- El puente a la nube solo permite operaciones de lectura y chat: no se pueden bajar, subir ni borrar modelos desde la página.

## Pruebas

**478 pruebas automatizadas** en tres niveles, todas contra servicios simulados (Claude, Ollama en la PC y en la nube, NASA, GitHub y relojes atómicos), así que ninguna usa claves ni servicios de verdad.

| Herramienta | Nivel | Pruebas |
|---|---|---:|
| Go `testing` | Caja blanca | 104 |
| `node:test` | Caja blanca (núcleo JS) | 105 |
| pytest + HTTP | Caja gris (API) | 43 |
| Playwright | Caja negra y gris | 145 |
| Selenium WebDriver | Caja negra | 24 |
| Katalon Studio | Caja negra | 17 |
| Cypress | Caja negra y gris | 25 |
| Appium (WinAppDriver) | Caja negra, ventana real | 15 |

Las 438 que corren en Linux pasan todas. Cypress y Appium corren en Windows. Cómo correrlas: [pruebas/LEEME-PRUEBAS.md](pruebas/LEEME-PRUEBAS.md). El catálogo completo, con el requisito que cubre cada una, está en [pruebas/reporte/catalogo.csv](pruebas/reporte/catalogo.csv).

## Tecnologías y habilidades

![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)
![JavaScript](https://img.shields.io/badge/JavaScript-F7DF1E?logo=javascript&logoColor=black)
![HTML5](https://img.shields.io/badge/HTML5-E34F26?logo=html5&logoColor=white)
![CSS3](https://img.shields.io/badge/CSS3-1572B6?logo=css3&logoColor=white)
![Windows](https://img.shields.io/badge/Win32%20API-0078D4?logo=windows&logoColor=white)
![Ollama](https://img.shields.io/badge/Ollama-000000?logo=ollama&logoColor=white)
![Claude](https://img.shields.io/badge/Claude%20API-D97757?logo=anthropic&logoColor=white)
![Python](https://img.shields.io/badge/Python-3776AB?logo=python&logoColor=white)
![Playwright](https://img.shields.io/badge/Playwright-2EAD33?logo=playwright&logoColor=white)
![Selenium](https://img.shields.io/badge/Selenium-43B02A?logo=selenium&logoColor=white)
![Cypress](https://img.shields.io/badge/Cypress-69D3A7?logo=cypress&logoColor=black)
![Appium](https://img.shields.io/badge/Appium-EE376D?logo=appium&logoColor=white)
![Katalon](https://img.shields.io/badge/Katalon-1A9BCE)

Lo que demuestra el proyecto:

- **Arquitectura en capas** con un núcleo de dominio puro y fácil de probar.
- **Integración con modelos de lenguaje:**
  - IA local y en la nube con streaming;
  - salida estructurada con JSON Schema;
  - prompts con reglas de gramática y contexto;
  - respaldo, reintentos y control de costos.
- **Programación de sistemas en Windows desde Go sin cgo:** ventanas, DPAPI y OCR de Windows.
- **Seguridad:** secretos cifrados, servidor local con clave de sesión, revisión de origen y CSP.
- **Automatización de pruebas:**
  - 8 herramientas, en caja blanca, gris y negra;
  - servicios simulados;
  - reporte que liga cada prueba con su requisito.
- **Diseño de interfaz:** responsiva, accesible para lectores de pantalla, con modo oscuro y estilo de vidrio.

## Próximos pasos

- Firmar el ejecutable para que Windows no muestre el aviso al abrirlo.
- Ícono nuevo.
- Catálogo de modelos de Ollama, con los nuevos apareciendo solos.

---

### In English

A Windows desktop translator (English ⇄ Spanish) that understands context: idioms, who is speaking, gender and regional Spanish. It translates instantly with Edge's on-device translator, then an LLM refines the translation within seconds. The LLM can run on your PC (Ollama + Gemma, free and offline), in Ollama's cloud with your API key, or through Claude. It is a single Go executable with no dependencies, a web UI with a glass design, and 478 automated tests across Go, Node, pytest, Playwright, Selenium, Cypress, Appium and Katalon.

---

**Autor · Author:** [Fr3d7](https://github.com/Fr3d7)
