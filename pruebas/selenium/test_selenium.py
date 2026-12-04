"""Pruebas de sistema con SELENIUM (caja negra) — se ejecutan en Windows.

Preparación (una vez):   pip install selenium pytest
Antes de correr:         pruebas\\windows\\iniciar_entorno_pruebas.bat
Correr:                  pytest pruebas\\selenium -v --junitxml=resultados-selenium.xml
Navegador:               Edge por defecto; usa  set NAVEGADOR=chrome  para Chrome.
Selenium Manager descarga el controlador correcto automáticamente.

Cada prueba deja la app en un estado conocido: los servicios simulados vuelven a su
estado inicial y las preferencias se escriben por la API antes de abrir la página.
"""
import base64, json, os, re, tempfile, time, urllib.request
import pytest
from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support.ui import WebDriverWait

URL = os.environ.get("TRADUCTOR_URL", "http://127.0.0.1:47900/")
MOCK = os.environ.get("MOCK_URL", "http://127.0.0.1:9911")
BASE = {"prov": "local", "olMain": "gemma3:4b", "olTr": "", "olTrSet": True, "setupDone": True, "avisoNube": 1, "fondo": "nasa", "nEj": 4,
        "auto": True, "dir": "auto", "varEs": "mx", "varEn": "us", "reloj24": True, "edgeTr": False, "corregir": False, "revisar": False, "prefVer": 5}
LIMPIO = {"installed": {"gemma3:4b": "b" * 64}, "registry": {"gemma3:4b": "b" * 64}, "nasa_dia": 1, "nasa_status": 200,
          "nasa_video": False, "claude_nuevo": False, "fallar_claude": 0, "ejemplos_repetidos": 0,
          "ollama_version": "0.40.14", "pull_error": "", "pull_fallas": 0, "nube_falla": "", "nube_lenta": 0}
PNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="


def http(url, method="GET", body=None, token=None):
    h = {"Content-Type": "application/json"}
    if token:
        h["X-Token"] = token
    req = urllib.request.Request(url, data=None if body is None else json.dumps(body).encode(), method=method, headers=h)
    with urllib.request.urlopen(req, timeout=30) as r:
        return r.read().decode()


def token():
    return re.search(r'name="app-token" content="([^"]+)"', http(URL)).group(1)


@pytest.fixture(scope="module")
def d():
    drv = webdriver.Chrome() if os.environ.get("NAVEGADOR", "edge") == "chrome" else webdriver.Edge()
    drv.set_window_size(1360, 900)
    drv.tok = token()
    yield drv
    drv.quit()


def abrir(d, prefs=None, estado=None):
    """Deja la app en un estado conocido y la abre."""
    d.get("about:blank")                                   # la página anterior guarda lo pendiente al cerrarse
    http(MOCK + "/_control/estado", "POST", {**LIMPIO, **(estado or {})})
    http(URL + "api/datos/preferencias", "PUT", {**BASE, **(prefs or {})}, d.tok)
    http(URL + "api/nasa/actualizar", "POST", {}, d.tok)
    d.get(URL)
    esperar(d, lambda d: d.execute_script("return document.readyState === 'complete' && document.querySelector('#engLbl').textContent !== 'Motor de IA'"))


def esperar(d, cond, t=20):
    return WebDriverWait(d, t).until(cond)


def css(d, sel):
    return d.find_element(By.CSS_SELECTOR, sel)


def texto(d, sel):
    """Texto visible de un elemento. Si la página lo vuelve a pintar justo al leerlo (llegan los
    matices con los ejemplos), lo busca otra vez en vez de fallar con «stale element»."""
    for _ in range(10):
        try:
            return css(d, sel).text
        except Exception as e:
            if "stale" not in str(e).lower():
                raise
            time.sleep(0.1)
    return css(d, sel).text


def traducir(d, texto_):
    css(d, "#newBtn").click()
    css(d, "#src").send_keys(texto_)
    css(d, "#goBtn").click()
    esperar(d, lambda d: d.execute_script("const t = document.querySelector('.trans'); return !!t && !t.querySelector('.caret') && t.textContent.trim().length > 0"))
    return texto(d, ".trans")


def esperar_ejemplos(d, n=4):
    esperar(d, lambda d: d.execute_script(f"return !document.querySelector('#exLoad') && document.querySelectorAll('.card:not(.skel):not(.old)').length >= {n}"), 30)
    # las tarjetas aparecen poco a poco; con opacidad 0, WebDriver lee su texto vacío
    esperar(d, lambda d: d.execute_script("return [...document.querySelectorAll('.card:not(.skel):not(.old)')].every(c => getComputedStyle(c).opacity === '1')"), 10)


def test_SE_001_bienvenida_en_modo_gratis(d):
    abrir(d, prefs={"setupDone": False}, estado={"installed": {}})
    esperar(d, lambda d: css(d, "#setTitle").is_displayed())
    assert css(d, "#setTitle").text == "Bienvenido al Traductor"
    assert css(d, "#provLocal").get_attribute("aria-pressed") == "true"


def test_SE_002_descarga_el_modelo_recomendado(d):
    abrir(d, prefs={"setupDone": False}, estado={"installed": {}})
    esperar(d, lambda d: css(d, "#olQuick").is_displayed())
    css(d, "#olQuick").click()
    esperar(d, lambda d: css(d, "#readyRow").is_displayed(), 30)
    assert css(d, "#engLbl").text == "Gratis · gemma3:4b"
    css(d, "#readyGo").click()
    esperar(d, lambda d: d.execute_script("return !document.querySelector('#setDlg').open"))


def test_SE_018_si_falla_la_descarga_explica_y_reintenta(d):
    abrir(d, prefs={"setupDone": False}, estado={"installed": {}, "pull_error": "max retries exceeded: unexpected EOF", "pull_fallas": 1})
    esperar(d, lambda d: css(d, "#olQuick").is_displayed())
    css(d, "#olQuick").click()
    esperar(d, lambda d: css(d, "#pullErr").is_displayed(), 20)
    assert css(d, "#pullErrTit").text == "Ollama no pudo descargar por internet"
    assert "ollama pull gemma3:4b" in css(d, "#pullErrManual").text
    d.execute_script("[...document.querySelectorAll('#pullErrBtns button')].find(b => b.textContent === 'Reintentar').click()")
    esperar(d, lambda d: css(d, "#readyRow").is_displayed(), 30)
    assert css(d, "#engLbl").text == "Gratis · gemma3:4b"


def test_SE_003_traduce_ingles_a_espanol(d):
    abrir(d)
    assert traducir(d, "I'm looking forward to it") == "Tengo muchas ganas de que llegue."
    assert css(d, "#srcLangTx").text == "Inglés · detectado"


def test_SE_004_traduce_espanol_a_ingles(d):
    abrir(d)
    assert traducir(d, "Tengo muchas ganas de verte este fin de semana") == "I can't wait to see you this weekend."


def test_SE_019_basico_y_avanzado(d):
    abrir(d)
    assert "Por ejemplo" in css(d, "#nivBody").text and "→" in css(d, "#nivBody").text   # muestra antes de traducir (cambia cada vez)
    traducir(d, "Tengo muchas ganas de verte este fin de semana")
    esperar(d, lambda d: d.execute_script("return !!document.querySelector('.niv-t .niv-c.a p') && !document.querySelector('#nivBody [role=status]')"), 25)
    assert css(d, ".niv-c.b p").text == "I really want to see you this weekend."
    assert css(d, ".niv-c.a p").text.startswith("I can't wait to see you this weekend.")
    assert "EE. UU." in css(d, "#nivSec .niv-h.a").text
    assert d.execute_script("return document.querySelectorAll('.niv-g li').length") == 2   # otras formas, juntas por registro


def test_SE_020_la_barra_de_idiomas_se_pliega_al_bajar(d):
    abrir(d)
    d.set_window_size(1180, 720)
    try:
        traducir(d, "Tengo muchas ganas de verte este fin de semana")
        esperar(d, lambda d: d.execute_script("return !!document.querySelector('.niv-t .niv-c.a p') && !document.querySelector('#nivBody [role=status]')"), 25)
        esperar_ejemplos(d)
        desplazar = ("const m = document.querySelector('#main'); m.dispatchEvent(new WheelEvent('wheel', {bubbles: true, deltaY: arguments[0]}));"
                     " m.scrollTop += arguments[0];")
        visible = "return getComputedStyle(document.querySelector('#topBar')).visibility"
        d.execute_script(desplazar, 400)                                # bajar: se pliega
        esperar(d, lambda d: d.execute_script(visible) == "hidden", 5)
        d.execute_script(desplazar, -120)                               # subir: vuelve
        esperar(d, lambda d: d.execute_script(visible) == "visible", 5)
    finally:
        d.set_window_size(1360, 900)


EDGE_FALSO = "(() => { const st = window.__edge = {pedidos: []}; class T { constructor(o) { this.o = o; } static async availability() { return 'available'; } static async create(o) { return new T(o); } async translate(t) { st.pedidos.push(t); return '[' + this.o.targetLanguage + '] ' + t; } destroy() {} } self.Translator = T; })();"


def test_SE_021_traduce_al_instante_con_el_traductor_de_edge(d):
    abrir(d, {"edgeTr": True})
    d.execute_script(EDGE_FALSO)                                       # el traductor de Edge, simulado
    traducir(d, "Sí vestir solo de negro fuera un delito")
    esperar(d, lambda d: texto(d, ".trans") == "[en] Sí vestir solo de negro fuera un delito")
    assert not d.find_elements(By.CSS_SELECTOR, ".motor")              # sin líneas de estado: el motor se ve abajo
    assert d.execute_script("return !document.querySelector('#iaBtn').hidden")   # comparar con Ollama, abajo y discreto
    assert d.execute_script("return window.__edge.pedidos") == ["Sí vestir solo de negro fuera un delito"]
    esperar_ejemplos(d)                                                # Ollama sigue con los ejemplos


def test_SE_005_ejemplos_con_contexto_modo_y_gramatica(d):
    abrir(d)
    traducir(d, "I'm looking forward to it")
    esperar_ejemplos(d)
    tarjetas = d.find_elements(By.CSS_SELECTOR, ".card:not(.skel):not(.old)")
    assert len(tarjetas) == 4
    for t in tarjetas:
        for sel in (".c-ctx", ".c-mode", ".c-gram", ".line.en p", ".line.es p"):
            assert t.find_element(By.CSS_SELECTOR, sel).text.strip(), sel


def test_SE_006_otros_ejemplos_no_se_repiten(d):
    abrir(d)
    traducir(d, "I'm looking forward to it")
    esperar_ejemplos(d)
    css(d, "#moreBtn").click()
    esperar(d, lambda d: d.execute_script("return !document.querySelector('#exLoad') && document.querySelectorAll('.card.old').length >= 4"), 30)
    # las tarjetas nuevas entran con una animación: se leen cuando ya se ven completas
    vistos = lambda: [e.text for e in d.find_elements(By.CSS_SELECTOR, ".card:not(.old) .line.en p")]
    esperar(d, lambda d: len(vistos()) == 4 and all(vistos()), 10)
    nuevos = set(vistos())
    viejos = set(d.execute_script("return [...document.querySelectorAll('.card.old .line.en p')].map(e => e.textContent)"))
    assert len(nuevos) == 4 and len(viejos) >= 4 and nuevos.isdisjoint(viejos)


def test_SE_007_nueva_traduccion_agrega_entrada_al_panel(d):
    abrir(d)
    antes = len(d.find_elements(By.CSS_SELECTOR, "#list .item"))
    traducir(d, "Tengo muchas ganas de verte este fin de semana")
    assert len(d.find_elements(By.CSS_SELECTOR, "#list .item")) == antes + 1
    assert "Tengo muchas ganas" in css(d, "#list .item.cur").text


def test_SE_008_plegar_y_abrir_el_panel(d):
    abrir(d)
    ancho = lambda: d.execute_script("return document.querySelector('#side').getBoundingClientRect().width")
    css(d, "#sideToggle").click(); time.sleep(0.5)
    assert ancho() < 80
    css(d, "body").send_keys(Keys.CONTROL, "b"); time.sleep(0.5)
    assert ancho() > 250


def test_SE_009_traduce_una_imagen(d):
    abrir(d)
    ruta = os.path.join(tempfile.gettempdir(), "cartel-selenium.png")
    with open(ruta, "wb") as f:
        f.write(base64.b64decode(PNG))
    d.find_element(By.ID, "file").send_keys(ruta)
    esperar(d, lambda d: "leído" in css(d, "#imgInfo").text, 30)
    esperar(d, lambda d: "PRECAUCIÓN" in texto(d, ".trans"))
    assert css(d, "#src").get_attribute("value") == "CAUTION\nWet floor"


def test_SE_010_reloj_atomico_visible(d):
    abrir(d)
    esperar(d, lambda d: re.fullmatch(r"\d{2}:\d{2}:\d{2}", css(d, "#clkTime").text))
    esperar(d, lambda d: "ok" in css(d, "#clkDot").get_attribute("class"))
    assert re.search(r"20\d\d", css(d, "#clkDate").text)


def test_SE_011_detalles_de_la_hora(d):
    abrir(d)
    css(d, "#clockBtn").click()
    esperar(d, lambda d: css(d, "#clockPop").is_displayed())
    assert "Excelente" in css(d, "#cpPrec").text
    assert css(d, "#cpOff").text == "va 1.500 s atrasado"       # el NTP simulado va 1.5 s adelante del reloj de la PC
    css(d, "body").send_keys(Keys.ESCAPE)
    esperar(d, lambda d: not css(d, "#clockPop").is_displayed())


def test_SE_012_fondo_foto_del_dia(d):
    abrir(d)
    esperar(d, lambda d: d.execute_script("return document.querySelector('#wall').classList.contains('on')"))
    assert "/api/nasa/imagen" in d.execute_script("return getComputedStyle(document.querySelector('#wallImg')).backgroundImage")
    assert css(d, "#nasaTitle").text == "Nebulosa de prueba"


def test_SE_013_actualizar_revisa_todos_los_servicios(d):
    abrir(d)
    css(d, "#updBtn").click()
    esperar(d, lambda d: css(d, "#updSum").text.startswith(("Listo", "Todo")), 40)
    textos = " ".join(e.text for e in d.find_elements(By.CSS_SELECTOR, "#updList li"))
    for t in ("Fecha y hora", "Foto del día de la NASA", "Motor gratis (Ollama)", "Modelos de Claude"):
        assert t in textos, t
    assert "0.41.0" in textos                                # versión nueva de Ollama publicada en GitHub (simulado)
    css(d, "#updClose").click()


def test_SE_014_copiar_la_traduccion(d):
    abrir(d)
    traducir(d, "I'm looking forward to it")
    css(d, "#copyBtn").click()
    esperar(d, lambda d: any("Copiado" in t.text for t in d.find_elements(By.CSS_SELECTOR, ".toast")))


def test_SE_015_buscar_en_el_historial(d):
    abrir(d)
    traducir(d, "I'm looking forward to it")
    caja = css(d, "#q")
    caja.send_keys("zzzz-nada")
    esperar(d, lambda d: d.execute_script("const n = document.querySelector('#list .none'); return !!n && n.textContent === 'Sin resultados'"))
    caja.clear(); caja.send_keys("looking")
    esperar(d, lambda d: d.execute_script("return document.querySelectorAll('#list .item').length") >= 1)


def test_SE_016_la_caja_de_ejemplos_llega_hasta_abajo(d):
    abrir(d)
    alto = d.execute_script("return innerHeight")
    abajo = d.execute_script("return document.querySelector('#exSec').getBoundingClientRect().bottom")
    assert abs(abajo - (alto - 14)) <= 2 or abajo > alto        # sin espacio vacío debajo de la caja (o sigue al bajar)
    assert len(d.find_elements(By.CSS_SELECTOR, ".muestra")) >= 3


def test_SE_017_guatemala_es_la_primera_variante(d):
    abrir(d, prefs={"varEs": "gt"})
    css(d, "#setBtn").click()
    esperar(d, lambda d: css(d, "#setDlg").is_displayed())
    botones = d.find_elements(By.CSS_SELECTOR, ".seg[data-pref='varEs'] button")
    assert [b.text for b in botones] == ["Guatemala", "México", "España", "Neutro"]
    assert botones[0].get_attribute("aria-pressed") == "true"


def test_SE_022_lo_que_borras_va_a_la_papelera_y_se_restaura(d):
    http(URL + "api/sesiones", "DELETE", None, d.tok)
    abrir(d)
    traducir(d, "I'm looking forward to it")
    traducir(d, "Tengo muchas ganas de verte este fin de semana")
    esperar(d, lambda d: len(d.find_elements(By.CSS_SELECTOR, "#list .item")) == 2)
    d.execute_script("document.querySelector('#list .item .del').click()")   # el botón aparece al pasar el puntero
    esperar(d, lambda d: len(d.find_elements(By.CSS_SELECTOR, "#list .item")) == 1)
    esperar(d, lambda d: css(d, "#papN").text == "1")
    css(d, "#papBtn").click()
    esperar(d, lambda d: len(d.find_elements(By.CSS_SELECTOR, ".pap-item")) == 1)
    assert "Tengo muchas ganas" in css(d, ".pap-item .tx b").text
    css(d, ".pap-item").click()
    esperar(d, lambda d: css(d, "#papSelTx").text == "1 seleccionada")
    css(d, "#papRest").click()
    esperar(d, lambda d: "La papelera está vacía" in css(d, ".pap-list").text)
    css(d, "#papClose").click()
    esperar(d, lambda d: len(d.find_elements(By.CSS_SELECTOR, "#list .item")) == 2)


def test_SE_023_basico_y_avanzado_ordenado_por_registro(d):
    abrir(d)
    traducir(d, "Show more")
    esperar(d, lambda d: len(d.find_elements(By.CSS_SELECTOR, ".niv-g li")) == 3, 25)
    assert [e.text for e in d.find_elements(By.CSS_SELECTOR, ".niv-c.b p")] == ["Show more"]   # una sola fila
    assert [e.text for e in d.find_elements(By.CSS_SELECTOR, ".niv-g > .chip")] == ["Informal", "Coloquial"]


def test_SE_024_ollama_en_la_nube_con_tu_clave(d):
    http(URL + "api/nube/clave", "POST", {"clave": "olm-prueba-0123456789abcdef"}, d.tok)
    try:
        abrir(d, {"prov": "nube"})
        esperar(d, lambda d: css(d, "#engLbl").text == "Nube · gemma4:31b")
        traducir(d, "I'm looking forward to it")
        assert texto(d, ".trans") == "Tengo muchas ganas de que llegue."
        esperar_ejemplos(d)
        css(d, "#setBtn").click()
        esperar(d, lambda d: "Saldo: US$23.40" in css(d, "#nubeSt").text)
        assert css(d, "#provNube").get_attribute("aria-pressed") == "true"
        assert "recomendado" in css(d, "#nubeModel option:checked").text
    finally:
        http(URL + "api/nube/clave", "DELETE", None, d.tok)
