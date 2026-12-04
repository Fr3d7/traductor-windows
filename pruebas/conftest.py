"""Accesorios compartidos de pytest: levantan el simulador de servicios y una
instancia limpia del Traductor (servidor Go) para cada módulo de pruebas."""
import json, os, re, shutil, socket, subprocess, sys, tempfile, time, urllib.request
import pytest

AQUI = os.path.dirname(os.path.abspath(__file__))
RAIZ = os.path.dirname(AQUI)
WINDOWS = sys.platform == "win32"


def _primero(*rutas):
    return next((r for r in rutas if r and os.path.exists(r)), rutas[-1])


# En Windows se prueba el Traductor.exe del paquete con Edge; en Linux, la compilación local con Chrome
# («go build -o traductor-linux .» en la raíz del código, o la ruta que digas en TRADUCTOR_BIN).
BIN = os.environ.get("TRADUCTOR_BIN") or (_primero(os.path.join(RAIZ, "Traductor.exe"), os.path.join(os.path.dirname(RAIZ), "Traductor.exe")) if WINDOWS
                                          else os.path.join(RAIZ, "traductor-linux"))
MOCK = "http://127.0.0.1:9911"
CHROME = os.environ.get("CHROME_BIN") or (_primero(r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe",
                                                   r"C:\Program Files\Microsoft\Edge\Application\msedge.exe") if WINDOWS
                                          else "/usr/bin/google-chrome")
FONDO = os.path.join(tempfile.gettempdir(), "traductor-fondo-prueba.jpg")


def _libre():
    s = socket.socket(); s.bind(("127.0.0.1", 0)); p = s.getsockname()[1]; s.close(); return p


def control(estado=None, reiniciar=False):
    if reiniciar:
        urllib.request.urlopen(urllib.request.Request(MOCK + "/_control/reiniciar", data=b"{}", method="POST")).read()
    if estado:
        urllib.request.urlopen(urllib.request.Request(MOCK + "/_control/estado", data=json.dumps(estado).encode(), method="POST", headers={"Content-Type": "application/json"})).read()


def mock_log(kind=None):
    path = os.environ.get("MOCK_LOG", os.path.join(tempfile.gettempdir(), "mock_log.jsonl"))
    out = []
    for l in open(path):
        if l.strip():
            e = json.loads(l)
            if kind is None or e["kind"] == kind:
                out.append(e)
    return out


@pytest.fixture(scope="session")
def servicios():
    env = dict(os.environ, MOCK_LOG=os.environ.get("MOCK_LOG", os.path.join(tempfile.gettempdir(), "mock_log.jsonl")))
    p = subprocess.Popen([sys.executable, os.path.join(AQUI, "comun", "mock_servicios.py")], stdout=subprocess.PIPE, text=True, env=env)
    assert "mock listo" in p.stdout.readline()
    yield MOCK
    p.terminate()


class App:
    def __init__(self, url, home, proc, port):
        self.url, self.home, self.proc, self.port = url, home, proc, port
        html = urllib.request.urlopen(url).read().decode()
        self.token = re.search(r'name="app-token" content="([0-9a-f]+)"', html).group(1)

    def api(self, path, method="GET", body=None, token=True, headers=None, raw=False):
        h = dict(headers or {})
        if token:
            h["X-Token"] = self.token
        data = None
        if body is not None:
            data = body if isinstance(body, bytes) else json.dumps(body).encode()
            h.setdefault("Content-Type", "application/json")
        req = urllib.request.Request(self.url.rstrip("/") + path, data=data, method=method, headers=h)
        try:
            r = urllib.request.urlopen(req, timeout=30)
            code, b, hdrs = r.status, r.read(), r.headers
        except urllib.error.HTTPError as e:
            code, b, hdrs = e.code, e.read(), e.headers
        if raw:
            return code, b, hdrs
        try:
            return code, json.loads(b or b"null")
        except ValueError:
            return code, b.decode(errors="replace")

    def listo_para_traducir(self, prov="local", modelos=("gemma3:4b",)):
        control({"installed": {m: "a" * 64 for m in modelos}})
        prefs = {"prov": prov, "olMain": "gemma3:4b", "setupDone": True, "fondo": "nasa", "avisoNube": 1}
        self.api("/api/datos/preferencias", "PUT", prefs)


def iniciar_app(home=None, port=None, extra_env=None):
    home = home or tempfile.mkdtemp(prefix="trtest-")
    port = port or _libre()
    env = dict(os.environ, TRADUCTOR_HOME=home, TRADUCTOR_NO_BROWSER="1", TRADUCTOR_NO_EXIT="1", TRADUCTOR_PORT=str(port),
               TRADUCTOR_API_BASE=MOCK, TRADUCTOR_NASA_BASE=MOCK, TRADUCTOR_GITHUB_BASE=MOCK, TRADUCTOR_REGISTRY_BASE=MOCK,
               TRADUCTOR_TIME_HTTP=MOCK + "/cdn-cgi/trace", TRADUCTOR_NTP_SERVERS="127.0.0.1:12300", OLLAMA_HOST="127.0.0.1:9912",
               TRADUCTOR_OLLAMA_NUBE="http://127.0.0.1:9913",                       # Ollama en la nube (simulado)
               TRADUCTOR_WALLPAPER=FONDO, TRADUCTOR_BUSCAR_OLLAMA="0",   # el Ollama real de la PC no se toca
               TRADUCTOR_DISCO_LIBRE=str(500 * 10**9))                    # y el espacio libre no depende de tu disco
    env.pop("ANTHROPIC_API_KEY", None)
    env.pop("OLLAMA_API_KEY", None)
    env.update(extra_env or {})
    proc = subprocess.Popen([BIN], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    url = None
    t0 = time.time()
    while time.time() - t0 < 10:
        line = proc.stdout.readline()
        if "Abre http" in line:
            url = line.split("Abre ")[1].strip(); break
    assert url, "el Traductor no arrancó"
    return App(url, home, proc, port)


@pytest.fixture(scope="module")
def app(servicios):
    control(reiniciar=True)
    a = iniciar_app()
    # espera a la primera sincronización de hora
    for _ in range(40):
        if a.api("/api/hora")[1].get("ok"):
            break
        time.sleep(0.1)
    yield a
    a.proc.terminate()
    shutil.rmtree(a.home, ignore_errors=True)


def preparar_fondo():
    if not os.path.exists(FONDO):
        from PIL import Image
        Image.new("RGB", (1920, 1080), (40, 90, 160)).save(FONDO)


preparar_fondo()
