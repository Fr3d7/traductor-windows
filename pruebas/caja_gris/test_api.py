"""Pruebas de CAJA GRIS: se usa la API HTTP del Traductor como lo haría la interfaz,
pero se verifica con conocimiento interno (archivos en disco, solicitudes que llegan a
los servicios externos simulados, ciclo de vida del proceso)."""
import json, os, re, shutil, subprocess, time, urllib.request
import pytest
import conftest
from conftest import control, mock_log, iniciar_app, MOCK

PROTEGIDAS = ["/api/estado", "/api/hora", "/api/nasa", "/api/sesiones", "/api/datos/preferencias", "/api/actualizaciones", "/api/ollama/tags", "/api/fondo"]


def test_CG_001_pagina_entrega_token_y_version(app):
    html = urllib.request.urlopen(app.url).read().decode()
    assert re.search(r'name="app-token" content="[0-9a-f]{48}"', html)
    assert 'name="app-version" content="1.5.1"' in html
    assert '<script type="module" src="/app.js">' in html and "<script>" not in html


def test_CG_002_ping_identifica_la_app_sin_token(app):
    code, d = app.api("/api/ping", token=False)
    assert code == 200 and d["app"] == "traductor-vidrio" and d["version"] == "1.5.1" and len(d["owner"]) == 16


@pytest.mark.parametrize("ruta", PROTEGIDAS)
def test_CG_003_rutas_protegidas_exigen_token(app, ruta):
    code, d = app.api(ruta, token=False)
    assert code == 403 and d["error"]["type"] == "token"


def test_CG_004_rechaza_dns_rebinding(app):
    code, _ = app.api("/api/ping", token=False, headers={"Host": "atacante.com:%d" % app.port})
    assert code == 403


def test_CG_005_rechaza_post_de_otro_origen(app):
    code, d = app.api("/api/datos/preferencias", "PUT", {"x": 1}, headers={"Origin": "https://atacante.com"})
    assert code == 403 and d["error"]["type"] == "origen"


def test_CG_006_segunda_instancia_reutiliza_la_primera(app):
    env = dict(os.environ, TRADUCTOR_HOME=app.home, TRADUCTOR_NO_BROWSER="1", TRADUCTOR_PORT=str(app.port))
    p = subprocess.run([conftest.BIN], env=env, capture_output=True, text=True, timeout=15)
    assert p.returncode == 0
    assert "ya hay un Traductor abierto" in open(os.path.join(app.home, "local", "traductor.log")).read()


def test_CG_007_hora_atomica_corrige_el_desfase(app):
    code, h = app.api("/api/hora")
    assert code == 200 and h["ok"] and h["metodo"] == "ntp" and h["estrato"] == 1
    assert 1450 < h["desfase_ms"] < 1550, h
    assert h["incertidumbre_ms"] < 20


def test_CG_008_sincronizar_ahora(app):
    code, h = app.api("/api/hora/sincronizar", "POST")
    assert code == 200 and h["sincronizado_hace_s"] == 0 and h["intentos"][0]["ok"]
    assert len(mock_log("ntp")) >= 2


def test_CG_009_hora_por_https_si_ntp_esta_bloqueado(servicios):
    a = iniciar_app(extra_env={"TRADUCTOR_NTP_SERVERS": "127.0.0.1:9"})
    try:
        for _ in range(50):
            h = a.api("/api/hora")[1]
            if h["metodo"]:
                break
            time.sleep(0.1)
        assert h["ok"] and h["metodo"] == "http" and 1400 < h["desfase_ms"] < 1600, h
    finally:
        a.proc.terminate()


def test_CG_010_foto_nasa_se_descarga_y_guarda(app):
    control({"nasa_dia": 1, "nasa_status": 200, "nasa_video": False, "nasa_logo": False})
    code, n = app.api("/api/nasa/actualizar", "POST")
    assert code == 200 and n["title"] == "Nebulosa de prueba" and n["imagen"] == n["date"] + ".jpg"
    assert n["explanation"].startswith("This colorful nebula") and n["copyright"] == "Observatorio de Prueba"   # sin HTML
    assert os.path.getsize(os.path.join(app.home, "local", "nasa", n["imagen"])) > 10000
    code, b, h = app.api("/api/nasa/imagen", raw=True)
    assert code == 200 and h["Content-Type"] == "image/jpeg"
    rutas = [e["path"] for e in mock_log("nasa-api")]
    assert rutas and all(r.startswith("/wp-json/wp/v2/apod-basic/") and "api_key" not in r for r in rutas)   # science.nasa.gov, sin clave


def test_CG_011_foto_nasa_usa_cache(app):
    antes = len(mock_log("nasa-api"))
    for _ in range(3):
        app.api("/api/nasa")
    assert len(mock_log("nasa-api")) == antes


def test_CG_012_foto_nasa_nueva_al_cambiar_el_dia(app):
    antes = app.api("/api/nasa")[1]["date"]
    control({"nasa_dia": 2})
    code, n = app.api("/api/nasa/actualizar", "POST")
    assert n["date"] > antes and n["title"] == "Cúmulo de prueba" and n["imagen"] == n["date"] + ".jpg"


def test_CG_013_si_hoy_hay_un_video_usa_la_foto_anterior(app):
    control({"nasa_dia": 3, "nasa_video": True})
    try:
        code, n = app.api("/api/nasa/actualizar", "POST")
        assert n["media_type"] == "image" and n["anterior"] and n["imagen"] == n["date"] + ".jpg"
        assert any(e["name"] == "miniatura.jpg" for e in mock_log("nasa-imagen"))   # la miniatura se revisó: era chica
    finally:
        control({"nasa_video": False})


def test_CG_014_si_la_nasa_falla_conserva_la_ultima_foto(app):
    control({"nasa_status": 503})
    try:
        code, n = app.api("/api/nasa/actualizar", "POST")
        assert code == 200 and n["imagen"] and "503" in n["error"]
    finally:
        control({"nasa_status": 200})


def test_CG_015_nunca_usa_el_logo_de_la_nasa_como_foto(app):
    control({"nasa_dia": 3, "nasa_logo": True})
    try:
        code, n = app.api("/api/nasa/actualizar", "POST")
        assert code == 200 and n["imagen"] and n["title"] != "NASA Science" and "nasa-logo" not in n.get("hdurl", "")
    finally:
        control({"nasa_logo": False, "nasa_dia": 1})


def test_CG_016_detecta_version_nueva_de_ollama(app):
    code, r = app.api("/api/actualizaciones?forzar=1")
    assert r["ollama"]["local"] == "0.40.14" and r["ollama"]["ultima"] == "0.41.0" and r["ollama"]["nueva"]
    assert mock_log("github")[-1]["ua"].startswith("Traductor/")


def test_CG_017_detecta_y_aplica_modelo_nuevo(app):
    control({"installed": {"gemma3:4b": "a" * 64}})
    code, r = app.api("/api/actualizaciones?modelos=gemma3:4b&forzar=1")
    assert r["modelos"][0]["nueva"] and r["modelos"][0]["remoto"] == "b" * 64
    assert mock_log("registry")[-1]["accept"] == "application/vnd.docker.distribution.manifest.v2+json"
    code, b, h = app.api("/api/ollama/pull", "POST", {"model": "gemma3:4b", "stream": True}, raw=True)
    assert code == 200 and b.decode().strip().splitlines()[-1] == '{"status": "success"}'
    code, r = app.api("/api/actualizaciones?modelos=gemma3:4b&forzar=1")
    assert not r["modelos"][0]["nueva"]


def test_CG_018_detecta_modelos_nuevos_de_claude(app):
    app.api("/api/clave", "POST", {"clave": "sk-ant-test-0123456789abcdefgh"})
    control({"claude_nuevo": True})
    code, r = app.api("/api/actualizaciones?forzar=1")
    assert r["claude"]["recientes"]["sonnet"] == "claude-sonnet-6" and r["claude"]["nombres"]["sonnet"] == "Claude Sonnet 6"
    control({"claude_nuevo": False})


def test_CG_019_verificar_clave_con_anthropic(app):
    app.api("/api/clave", "POST", {"clave": "sk-ant-test-0123456789abcdefgh"})
    assert app.api("/api/clave/probar", "POST")[0] == 200
    app.api("/api/clave", "POST", {"clave": "sk-ant-mala-0123456789abcdefgh"})
    assert app.api("/api/clave/probar", "POST")[0] == 401
    assert mock_log("claude-models")[-1]["version"] == "2026-10-21"


def test_CG_020_la_clave_nunca_vuelve_completa(app):
    app.api("/api/clave", "POST", {"clave": "sk-ant-test-SECRETO-987654321"})
    code, st = app.api("/api/estado")
    assert st["tieneClave"] and st["pista"] == "sk-ant-…4321" and "SECRETO" not in json.dumps(st)
    cfg = json.load(open(os.path.join(app.home, "datos", "config.json")))
    assert cfg["cifrado"] in ("ninguno", "dpapi")


def _cuerpo_claude(texto="I'm looking forward to it"):
    import subprocess as sp
    js = ("import * as C from './web/core.js';"
          "const b=C.claudeBody({engine:C.engineFor(C.DEF),system:C.sysTr(C.DEF),user:C.userTr(%s,'auto'),schema:C.S_TR,maxTokens:4096});"
          "console.log(JSON.stringify(b))") % json.dumps(texto)
    out = sp.run(["node", "--input-type=module", "-e", js], cwd=os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))), capture_output=True, text=True, check=True)
    return json.loads(out.stdout)


def test_CG_021_puente_claude_transmite_eventos(app):
    app.api("/api/clave", "POST", {"clave": "sk-ant-test-0123456789abcdefgh"})
    code, b, h = app.api("/api/claude", "POST", _cuerpo_claude(), raw=True)
    texto = b.decode()
    assert code == 200 and h["Content-Type"] == "text/event-stream"
    assert "message_start" in texto and "content_block_delta" in texto and "message_stop" in texto


def test_CG_022_solicitud_a_claude_cumple_la_api(app):
    ultimo = [e for e in mock_log("claude")][-1]
    assert ultimo["problems"] == []
    body = ultimo["body"]
    assert body["model"] == "claude-sonnet-5-5" and body["thinking"] == {"type": "between_tools"}
    assert "temperature" not in body and body["output_config"]["format"]["type"] == "json_schema"


def test_CG_023_reintenta_si_claude_esta_saturado(app):
    """La interfaz reintenta; aquí se verifica que el puente devuelve el 529 tal cual para que pueda hacerlo."""
    control({"fallar_claude": 1})
    code, d = app.api("/api/claude", "POST", _cuerpo_claude())
    assert code == 529 and d["error"]["type"] == "overloaded_error"
    code, b, h = app.api("/api/claude", "POST", _cuerpo_claude(), raw=True)
    assert code == 200


def test_CG_024_puente_ollama_transmite_ndjson(app):
    control({"installed": {"gemma3:4b": "b" * 64}})
    import subprocess as sp
    js = ("import * as C from './web/core.js';console.log(JSON.stringify(C.ollamaBody({model:'gemma3:4b',caps:['completion','vision'],"
          "system:C.sysTr(C.DEF),user:C.userTr('hola','auto'),schema:C.S_TR,temp:0.2})))")
    body = json.loads(sp.run(["node", "--input-type=module", "-e", js], cwd=conftest.RAIZ, capture_output=True, text=True, check=True).stdout)
    code, b, h = app.api("/api/ollama/chat", "POST", body, raw=True)
    lineas = [json.loads(l) for l in b.decode().splitlines() if l.strip()]
    assert code == 200 and lineas[-1]["done"] and len(lineas) > 5
    texto = "".join(l["message"]["content"] for l in lineas)
    assert json.loads(texto)["traduccion"] == "I can't wait to see you this weekend."
    assert mock_log("ollama-chat")[-1]["problems"] == []


def test_CG_025_cada_traduccion_es_un_archivo(app):
    for i in range(3):
        app.api(f"/api/sesiones/prueba{i}abc", "PUT", {"id": f"prueba{i}abc", "text": f"t{i}", "t1": i})
        time.sleep(0.02)
    archivos = sorted(os.listdir(os.path.join(app.home, "datos", "sesiones")))
    assert {"prueba0abc.json", "prueba1abc.json", "prueba2abc.json"} <= set(archivos)
    code, lista = app.api("/api/sesiones")
    assert [s["id"] for s in lista][:3] == ["prueba2abc", "prueba1abc", "prueba0abc"]


def test_CG_026_preferencias_sobreviven_al_reinicio(servicios):
    a = iniciar_app()
    a.api("/api/datos/preferencias", "PUT", {"prov": "claude", "motor": "experto"})
    a.proc.terminate(); a.proc.wait()
    b = iniciar_app(home=a.home)
    try:
        assert b.api("/api/datos/preferencias")[1] == {"prov": "claude", "motor": "experto"}
        assert b.token != a.token
    finally:
        b.proc.terminate()


@pytest.mark.lento
def test_CG_027_se_cierra_solo_al_cerrar_la_ventana(servicios):
    a = iniciar_app(extra_env={"TRADUCTOR_NO_EXIT": ""})
    a.api("/api/latido", "POST")
    a.api("/api/adios", "POST")
    try:
        a.proc.wait(timeout=30)
    except subprocess.TimeoutExpired:
        a.proc.kill()
        pytest.fail("el proceso no se cerró tras el adiós")
    assert "la ventana se cerró" in open(os.path.join(a.home, "local", "traductor.log")).read()


def test_CG_028_fondo_de_escritorio(app):
    code, b, h = app.api("/api/fondo", raw=True)
    assert code == 200 and h["Content-Type"].startswith("image/")


def test_CG_029_solo_abre_sitios_oficiales(app):
    assert app.api("/api/abrir", "POST", {"url": "https://ollama.com/download"})[0] == 200
    assert app.api("/api/abrir", "POST", {"url": "https://apod.nasa.gov/apod/ap261121.html"})[0] == 200
    assert app.api("/api/abrir", "POST", {"url": "https://phishing.example/login"})[0] == 400


def test_CG_030_limite_de_tamano(app):
    code, d = app.api("/api/claude", "POST", b"{" + b" " * (25 * 1024 * 1024 + 10) + b"}")
    assert code == 413


def test_CG_031_cabeceras_de_seguridad(app):
    code, b, h = app.api("/", token=False, raw=True)
    assert "script-src 'self';" in h["Content-Security-Policy"] and "frame-ancestors 'none'" in h["Content-Security-Policy"]
    assert h["X-Frame-Options"] == "DENY" and h["X-Content-Type-Options"] == "nosniff" and h["Referrer-Policy"] == "no-referrer"


def test_CG_032_papelera_borra_varias_para_siempre_de_una_vez(app):
    ids = ["papgris1", "papgris2", "papgris3"]
    for i in ids:
        app.api(f"/api/sesiones/{i}", "PUT", {"id": i, "text": "en la papelera", "borrada": 1})
    assert app.api("/api/sesiones/borrar", "POST", {"ids": ids[:2]}, token=False)[0] == 403
    code, d = app.api("/api/sesiones/borrar", "POST", {"ids": ["papgris1", "../datos/preferencias"]})
    assert code == 400 and d["error"]["type"] == "id"                  # un id con ruta rechaza todo el pedido
    code, d = app.api("/api/sesiones/borrar", "POST", {"ids": ids[:2] + ["noexiste"]})
    assert code == 200 and d == {"ok": True, "borradas": 2}
    archivos = set(os.listdir(os.path.join(app.home, "datos", "sesiones")))
    assert "papgris3.json" in archivos and not {"papgris1.json", "papgris2.json"} & archivos
    vivas = [s for s in app.api("/api/sesiones")[1] if s["id"].startswith("papgris")]
    assert [s["id"] for s in vivas] == ["papgris3"] and vivas[0]["borrada"] == 1   # la marca de la papelera se guarda tal cual


def test_CG_033_eliminar_un_modelo_lo_borra_en_ollama(app):
    control({"installed": {"gemma3:4b": "b" * 64, "translategemma:4b": "c" * 64}})
    code, b, h = app.api("/api/ollama/delete", "DELETE", {"model": "translategemma:4b"}, raw=True)
    assert code == 200
    nombres = [m["name"] for m in app.api("/api/ollama/tags")[1]["models"]]
    assert nombres == ["gemma3:4b"]
    ultimo = mock_log("ollama-delete")[-1]
    assert ultimo["model"] == "translategemma:4b" and ultimo["ok"] is True
    code, d = app.api("/api/ollama/delete", "DELETE", {"model": "translategemma:4b"})
    assert code == 404 and "not found" in d["error"]                   # el error de Ollama llega tal cual
    assert app.api("/api/ollama/delete", "DELETE", {"model": "gemma3:4b"}, token=False)[0] == 403
    assert app.api("/api/ollama/delete", "GET")[0] == 404              # solo con DELETE


CLAVE_NUBE = "olm-prueba-0123456789abcdef"


def test_CG_034_clave_de_ollama_en_la_nube_cifrada_y_validada(app):
    for mala, msg in (("sk-ant-api03-PRUEBA-0123456789abcdef", "Anthropic"), ("ssh-ed25519 AAAAC3NzaPRUEBA", "clave pública"), ("corta", "completa")):
        code, d = app.api("/api/nube/clave", "POST", {"clave": mala})
        assert code == 400 and msg in d["error"]["message"], (mala, d)
    assert app.api("/api/nube/clave", "POST", {"clave": CLAVE_NUBE}, token=False)[0] == 403
    code, d = app.api("/api/nube/clave", "POST", {"clave": CLAVE_NUBE})
    assert code == 200 and d["pista"] == "olm-pru…cdef"
    st = app.api("/api/estado")[1]
    assert st["nubeClave"] is True and st["nubePista"] == "olm-pru…cdef" and st["nubeDe"] == "app"
    cfg = next(os.path.join(r, f) for r, _, fs in os.walk(app.home) for f in fs if f == "config.json")
    assert "nube_clave" in open(cfg).read()
    assert app.api("/api/nube/clave")[0] == 404                         # la clave nunca vuelve a la página


def test_CG_035_puente_a_la_nube_con_bearer_saldo_y_modelos(app):
    app.api("/api/nube/clave", "POST", {"clave": CLAVE_NUBE})
    control({"nube_falla": ""})
    code, d = app.api("/api/nube/tags")
    assert code == 200 and "gemma4:31b" in [m["name"] for m in d["models"]]
    code, d = app.api("/api/nube/balance")
    assert code == 200 and d["included"]["balance_usd"] == 18.4 and d["purchased"]["balance_usd"] == 5
    assert mock_log("nube-saldo")[-1]["clave"] == CLAVE_NUBE[:12]       # la clave llegó en «Authorization: Bearer»
    cuerpo = {"model": "gemma4:31b", "stream": True, "think": False, "options": {"temperature": 0.2},
              "messages": [{"role": "system", "content": "S"},
                           {"role": "user", "content": "TEXTO:\n<<<\nBeat around the bush\n>>>\n\nResponde solo con JSON, sin texto antes ni después. «…» es texto y «a|b» es una de esas opciones. Forma:\n"
                            + json.dumps({"idioma_origen": "es|en", "idioma_destino": "es|en", "traduccion": "…"})}]}
    code, b, h = app.api("/api/nube/chat", "POST", cuerpo, raw=True)
    assert code == 200 and h["Content-Type"] == "application/x-ndjson"
    lineas = [json.loads(l) for l in b.decode().splitlines() if l.strip()]
    texto = "".join(l.get("message", {}).get("content", "") for l in lineas)
    assert texto.startswith("```json") and "Andarse con rodeos" in texto and lineas[-1]["done"] and lineas[-1]["eval_count"] > 0
    assert mock_log("nube-chat")[-1]["problems"] == []
    # con «format» la nube se queja (no admite salida estructurada): por eso la interfaz no lo manda
    code, d = app.api("/api/nube/chat", "POST", {**cuerpo, "format": {"type": "object"}})
    assert code == 400 and "format" in d["error"]


def test_CG_036_la_nube_sin_clave_o_sin_saldo(app):
    app.api("/api/nube/clave", "DELETE")
    code, d = app.api("/api/nube/chat", "POST", {"model": "gemma4:31b", "messages": []})
    assert code == 401 and d["error"]["type"] == "sin_clave"
    app.api("/api/nube/clave", "POST", {"clave": "olm-mala-0123456789abcdefgh"})
    assert app.api("/api/nube/balance")[0] == 401
    app.api("/api/nube/clave", "POST", {"clave": "olm-sinsaldo-0123456789abcd"})
    code, d = app.api("/api/nube/balance")
    assert code == 200 and d["included"]["balance_usd"] == 0
    code, d = app.api("/api/nube/chat", "POST", {"model": "gemma4:31b", "think": False, "messages": [{"role": "user", "content": "hola"}]})
    assert code == 429 and "usage limit" in d["error"]
    app.api("/api/nube/clave", "DELETE")
    assert app.api("/api/estado")[1]["nubeClave"] is False
