"""Pruebas de sistema con APPIUM sobre la VENTANA REAL del Traductor en Windows (caja negra).

Appium maneja la app igual que una persona: busca la ventana «Traductor», hace clic en los
botones por su nombre accesible (el mismo que lee el Narrador de Windows), escribe con el
teclado y lee los textos de la pantalla. No usa nada interno de la app.

Preparación (una vez):
  1. Activa el Modo de desarrollador: Configuración → Sistema → Para programadores.
  2. Instala WinAppDriver 1.2.1 (github.com/microsoft/WinAppDriver/releases).
  3. npm install -g appium      y luego      appium driver install windows
  4. pip install Appium-Python-Client pytest
Correr (en este orden):
  appium                                              ← déjalo abierto en otra ventana
  pruebas\\windows\\iniciar_entorno_pruebas.bat ventana
  pytest pruebas\\appium -v --junitxml=resultados-appium.xml

Las pruebas siguen el recorrido de un usuario nuevo: la primera abre la bienvenida, la
segunda descarga el modelo gratis y la última (AP-015) cierra la ventana; por eso van en orden.
"""
import json, os, re, time, urllib.error, urllib.request
from datetime import datetime, timedelta
import pytest
from appium import webdriver
from appium.options.windows import WindowsOptions
from appium.webdriver.common.appiumby import AppiumBy
from selenium.webdriver.common.keys import Keys

APPIUM = os.environ.get("APPIUM_URL", "http://127.0.0.1:4723")
URL = os.environ.get("TRADUCTOR_URL", "http://127.0.0.1:47900/")
MOCK = os.environ.get("MOCK_URL", "http://127.0.0.1:9911")


def http(url, method="GET", body=None):
    req = urllib.request.Request(url, data=None if body is None else json.dumps(body).encode(), method=method,
                                 headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=10) as r:
        return r.read().decode()


def sesion(**caps):
    o = WindowsOptions()
    for k, v in caps.items():
        o.set_capability(k, v)
    return webdriver.Remote(APPIUM, options=o)


def hasta(cond, espera=20, paso=0.25, msg="no se cumplió a tiempo"):
    fin = time.time() + espera
    while True:
        try:
            r = cond()
            if r:
                return r
        except Exception:
            pass
        if time.time() > fin:
            raise AssertionError(msg)
        time.sleep(paso)


def visible(w, nombre, espera=20):
    """Primer elemento visible con ese nombre accesible exacto."""
    return hasta(lambda: next((e for e in w.find_elements(AppiumBy.NAME, nombre) if e.is_displayed()), None),
                 espera, msg=f"no apareció «{nombre}»")


def con_texto(w, parte, espera=20):
    """Primer elemento visible cuyo nombre contiene el texto."""
    xp = f'//*[contains(@Name, "{parte}")]'
    return hasta(lambda: next((e for e in w.find_elements(AppiumBy.XPATH, xp) if e.is_displayed()), None),
                 espera, msg=f"no apareció un texto con «{parte}»")


def existe(w, nombre):
    return any(e.is_displayed() for e in w.find_elements(AppiumBy.NAME, nombre))


def presionado(e):
    return e.get_attribute("Toggle.ToggleState") in ("1", "On")


@pytest.fixture(scope="module")
def w():
    http(MOCK + "/_control/reiniciar", "POST", {})       # servicios simulados como recién instalados
    raiz = sesion(**{"appium:app": "Root"})
    try:
        ventana = hasta(lambda: next((v for v in raiz.find_elements(AppiumBy.NAME, "Traductor")
                                      if v.get_attribute("ClassName") == "Chrome_WidgetWin_1"), None),
                        40, 1, "no encontré la ventana «Traductor»; ¿corriste iniciar_entorno_pruebas.bat ventana?")
        mango = hex(int(ventana.get_attribute("NativeWindowHandle")))
    finally:
        raiz.quit()
    drv = sesion(**{"appium:appTopLevelWindow": mango})
    yield drv
    try:
        drv.quit()
    except Exception:
        pass


def test_AP_001_la_ventana_abre_con_la_bienvenida(w):
    assert w.title == "Traductor"
    tam = w.get_window_rect()
    assert tam["width"] >= 700 and tam["height"] >= 500
    visible(w, "Bienvenido al Traductor", 30)


def test_AP_002_primer_uso_descarga_el_modelo_gratis(w):
    con_texto(w, "Descargar el modelo recomendado").click()
    visible(w, "Todo listo para traducir.", 60)
    visible(w, "Empezar").click()
    visible(w, "Texto a traducir")                         # la bienvenida se cerró y se puede escribir
    con_texto(w, "gemma3:4b")


def test_AP_003_escribir_y_traducir(w):
    caja = visible(w, "Texto a traducir")
    caja.click()
    caja.send_keys("I'm looking forward to it")
    visible(w, "Traducir").click()
    # si el Edge de esta PC ya tiene su traductor, traduce él al instante (y aparece el botón para comparar
    # con Ollama); si no, el modelo (simulado)
    hasta(lambda: existe(w, "Tengo muchas ganas de que llegue.") or existe(w, "Traducir lo mismo con Ollama"), 30,
          msg="no llegó la traducción")
    con_texto(w, "Inglés")


def test_AP_004_escuchar_la_traduccion(w):
    b = visible(w, "Escuchar la traducción")
    assert not presionado(b)
    b.click()
    # Con voces instaladas el botón queda «presionado» mientras habla; sin voces la app avisa cómo instalarlas.
    hasta(lambda: presionado(b) or con_texto(w, "instala voces", 0), 5, 0.1, "el botón Escuchar no reaccionó")
    hasta(lambda: not presionado(b), 30, msg="la lectura en voz alta no terminó")


def test_AP_005_dictar_por_voz(w):
    b = visible(w, "Dictar por voz")
    b.click()
    # Según la PC: empieza a escuchar, pide permiso del micrófono o abre el dictado de Windows (Win + H).
    hasta(lambda: presionado(b) or con_texto(w, "Escuchando", 0) or con_texto(w, "micrófono", 0) or con_texto(w, "dictado", 0),
          8, 0.2, "el botón Dictar no reaccionó")
    visible(w, "Texto a traducir").send_keys(Keys.ESCAPE)
    hasta(lambda: not presionado(b), 10, msg="el dictado no se detuvo con Esc")


def test_AP_006_nueva_traduccion(w):
    visible(w, "Nueva traducción").click()
    hasta(lambda: visible(w, "Texto a traducir").get_attribute("Value.Value") in ("", None), 5, msg="la caja no quedó vacía")
    con_texto(w, "I'm looking forward to it")                  # la anterior quedó en el panel


def test_AP_007_plegar_y_abrir_el_panel(w):
    visible(w, "Plegar el panel").click()
    visible(w, "Abrir el panel")
    hasta(lambda: not existe(w, "Buscar en tus traducciones"), 5, msg="el buscador sigue visible con el panel plegado")
    visible(w, "Abrir el panel").click()
    visible(w, "Plegar el panel")
    visible(w, "Buscar en tus traducciones")


def test_AP_008_ctrl_b_pliega_el_panel(w):
    caja = visible(w, "Texto a traducir")
    caja.send_keys(Keys.CONTROL + "b" + Keys.CONTROL)
    visible(w, "Abrir el panel")
    caja.send_keys(Keys.CONTROL + "b" + Keys.CONTROL)
    visible(w, "Plegar el panel")


def test_AP_009_fecha_y_hora_atomica(w):
    visible(w, "Fecha y hora").click()
    con_texto(w, "Excelente")
    visible(w, "va 1.500 s atrasado")                          # el NTP simulado va 1.5 s adelante de esta PC
    hora = hasta(lambda: next((e.get_attribute("Name") for e in w.find_elements(AppiumBy.XPATH, "//*[@Name]")
                                if re.fullmatch(r"\d{2}:\d{2}:\d{2}", e.get_attribute("Name") or "")), None), 10)
    esperada = datetime.now() + timedelta(seconds=1.5)
    vista = datetime.combine(esperada.date(), datetime.strptime(hora, "%H:%M:%S").time())
    assert abs((vista - esperada).total_seconds()) < 3 or abs((vista - esperada).total_seconds()) > 86397
    visible(w, "Texto a traducir").send_keys(Keys.ESCAPE)


def test_AP_010_actualizar_con_un_clic(w):
    visible(w, "Actualizar").click()
    hasta(lambda: next((e for e in w.find_elements(AppiumBy.XPATH, '//*[starts-with(@Name, "Listo") or starts-with(@Name, "Todo")]')
                        if e.is_displayed()), None), 60, 0.5, "la revisión de actualizaciones no terminó")
    for t in ("Fecha y hora", "Foto del día de la NASA", "Motor gratis (Ollama)", "Modelos de Claude"):
        con_texto(w, t, 5)
    visible(w, "Cerrar").click()


def test_AP_011_foto_del_dia_de_la_nasa(w):
    con_texto(w, "Foto del día · NASA").click()
    visible(w, "Traducir esta explicación")
    visible(w, "Cerrar").click()
    hasta(lambda: not existe(w, "Traducir esta explicación"), 5, msg="no se cerró la foto del día")


def test_AP_012_boton_verde_maximiza_y_restaura(w):
    antes = w.get_window_rect()
    visible(w, "Maximizar la ventana").click()
    hasta(lambda: w.get_window_rect()["width"] > antes["width"], 5, msg="la ventana no se maximizó")
    visible(w, "Restaurar la ventana").click()
    hasta(lambda: abs(w.get_window_rect()["width"] - antes["width"]) <= 2, 5, msg="la ventana no volvió a su tamaño")


def test_AP_013_arrastrar_la_barra_mueve_la_ventana(w):
    w.get_screenshot_as_file(os.path.join(os.path.dirname(__file__), "ventana-redondeada.png"))
    antes = w.get_window_rect()
    t = visible(w, "Controles de la ventana").rect                 # el semáforo, para agarrar la barra junto a él
    x, y = antes["x"] + t["x"] + t["width"] + 120, antes["y"] + t["y"] + t["height"] // 2
    try:
        w.execute_script("windows: clickAndDrag", {"startX": x, "startY": y, "endX": x + 80, "endY": y + 60, "durationMs": 600})
    except Exception:                                              # controladores viejos: acciones W3C
        from selenium.webdriver.common.action_chains import ActionChains
        barra = visible(w, "Controles de la ventana")
        ActionChains(w).move_to_element_with_offset(barra, t["width"] + 120, 0).click_and_hold().move_by_offset(80, 60).release().perform()
    # La ventana empieza a moverse después de unos 4 px (como en Windows), de ahí el margen.
    hasta(lambda: abs(w.get_window_rect()["x"] - antes["x"] - 80) <= 10 and abs(w.get_window_rect()["y"] - antes["y"] - 60) <= 10, 5,
          msg="la ventana no se movió con la barra")


def test_AP_014_arrastrar_la_ventana_maximizada_la_restaura(w):
    visible(w, "Maximizar la ventana").click()
    visible(w, "Restaurar la ventana", espera=5)                    # la ventana quedó maximizada
    grande = w.get_window_rect()
    t = visible(w, "Controles de la ventana").rect
    x, y = grande["x"] + t["x"] + t["width"] + 200, grande["y"] + t["y"] + t["height"] // 2
    try:
        w.execute_script("windows: clickAndDrag", {"startX": x, "startY": y, "endX": x + 40, "endY": y + 120, "durationMs": 700})
    except Exception:
        from selenium.webdriver.common.action_chains import ActionChains
        barra = visible(w, "Controles de la ventana")
        ActionChains(w).move_to_element_with_offset(barra, t["width"] + 200, 0).click_and_hold().move_by_offset(40, 120).release().perform()
    hasta(lambda: w.get_window_rect()["width"] < grande["width"] - 40, 5, msg="la ventana siguió maximizada")
    visible(w, "Maximizar la ventana", espera=5)                    # el botón verde vuelve a «Maximizar»


def test_AP_015_cerrar_la_ventana_termina_el_programa(w):
    try:
        w.close()
    except Exception:
        visible(w, "Texto a traducir").send_keys(Keys.ALT + Keys.F4 + Keys.ALT)

    def apagado():
        try:
            http(URL + "api/ping")
            return False
        except (urllib.error.URLError, ConnectionError, OSError):
            return True
    hasta(apagado, 45, 1, "el programa siguió abierto después de cerrar la ventana")
