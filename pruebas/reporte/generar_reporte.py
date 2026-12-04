"""Junta los resultados de todas las suites en un reporte HTML y un catálogo CSV.

Uso:   python pruebas/reporte/generar_reporte.py --resultados CARPETA [--salida pruebas/reporte]

En CARPETA busca estos archivos (los que existan):
  go.json                      go test -json
  js.xml                       node --test --test-reporter=junit
  api.xml  playwright.xml      pytest --junitxml
  selenium.xml  appium.xml     pytest --junitxml (Windows)
  cypress*.xml                 reporte junit de Cypress (Windows)
  katalon.xml                  Katalon Studio / katalonc (Windows)
Las pruebas escritas que no tengan resultado aparecen como «Pendiente: se ejecuta en Windows».
"""
import argparse, csv, glob, html, json, os, re, sys
import xml.etree.ElementTree as ET
from datetime import datetime

AQUI = os.path.dirname(os.path.abspath(__file__))
PRUEBAS = os.path.dirname(AQUI)
RAIZ = os.path.dirname(PRUEBAS)

HERRAMIENTA = {"CB-G": "Go testing", "CB-J": "node:test", "CG-0": "pytest + urllib (API)", "CN": "Playwright", "CG-1": "Playwright",
               "SE": "Selenium", "CY": "Cypress", "AP": "Appium", "KT": "Katalon Studio"}

# requisito: palabras que lo delatan en el ID o el nombre (gana la primera regla que coincida)
REQUISITOS = [
    ("Ollama en la nube (con tu clave)", r"nube|bearer|clave de ollama|aviso de la clave"),
    ("Velocidad de la IA de la PC", r"velocidad|forma corta|mientras la ia|lee de antemano|pide confirmaci|topes|latest|cu[aá]nto ley[oó]|cargados|va lenta"),
    ("Ajustes y papelera al fondo de la barra", r"al fondo de la barra"),
    ("Maximizar sin franja abajo", r"franja abajo|maximizar no deja"),
    ("Papelera de traducciones", r"papelera|borra varias|limitepapelera|enfecha|filtrarpapelera"),
    ("Corregir lo que escribes", r"corrige lo que escribes|corregir lo que escribes|normcorreccion|diffpalabras|corrige y traduce|corregir en el mismo pedido"),
    ("Instalar una versión nueva", r"cierra la vieja|llega una version nueva|la version se ve"),
    ("Traducción con contexto (persona, género, modismos)", r"literal de edge|primera persona|normmejora|mejora la traducci"),
    ("Eliminar modelos de Ollama", r"eliminar un modelo|eliminar modelos|lo borra en ollama|lo pide a ollama"),
    ("Básico y avanzado (inglés de libro y nativo)", r"b[aá]sico y avanzado|formas nativas|userniv|normniveles|en un momento"),
    ("Barra de idiomas que se pliega al bajar", r"se pliega|plegarbarra|pliega al bajar"),
    ("Texto de imágenes con el lector de Windows", r"lector de|lector simulado|del lector|se leen con windows|windows no encuentra texto|texto de una imagen"),
    ("Traducción al instante (traductor de Edge)", r"traductor de edge|edge descarga|comparar con ollama"),
    ("Barra de título redondeada", r"barra|ventana|marco|regi[oó]n|lparam|insets|maximiz|minimiz|arrastr|bordes|semáforo|inactiva"),
    ("Fecha y hora atómica", r"hora|reloj|ntp|at[oó]mic|clock|sincroniz|ms ?to ?next|formato 12"),
    ("Fondo: foto del día de la NASA", r"nasa|apod|foto del d[ií]a|siete fotos|explicaci[oó]n"),
    ("Modo gratis (Ollama)", r"ollama viejo"),   # habla de actualizar Ollama, pero es la descarga del modelo gratis
    ("Actualizaciones con un botón", r"actualiz|versi[oó]n|digest|registr|github|pendientes"),
    ("Ejemplos que no se repiten", r"ejemplo|slot|contexto|gram[aá]tica|repet|unique|exkey|remember|tanda|recuerda"),
    ("Dictado por voz", r"dict|micr[oó]fono|win ?\+ ?h|reconoc"),
    ("Escuchar el texto", r"escuch|voz|voice|tts|lento|habla|split ?chunks|pick ?voice"),
    ("Traducir imágenes", r"imagen|image|cartel|ocr"),
    ("Modo gratis (Ollama)", r"ollama|gratis|modelo|descarg|pull|gemma|translategemma|bienvenida"),
    ("Panel lateral e historial", r"panel|historial|sesi[oó]n|buscar|plegar|ctrl ?\+ ?b|caj[oó]n|nueva traducci|alt ?\+ ?n"),
    ("Seguridad y ejecutable", r"token|host|origen|csp|clave|dpapi|instancia|salida|exit|ping|seguridad|rebinding|cifra"),
    ("Traducción precisa EN ⇄ ES", r"traduc|idioma|detect|direcci|intercambi|variante|guatemala|espa[nñ]ol|ingl[eé]s|claude|prompt|esquema|json"),
    ("Interfaz responsiva y accesible", r"oscuro|angosta|responsiv|nombre|consola|captura|fondo|luminan|wall|caja de ejemplos|accesib|atajo"),
]


def requisito(texto):
    t = texto.lower()
    for nombre, pat in REQUISITOS:
        if re.search(pat, t):
            return nombre
    return "General"


def tipo_de(id_):
    if id_.startswith("CB-"):
        return "Caja blanca"
    if id_.startswith("CG-") or id_ in ("CY-013", "CY-014", "CY-015", "CY-018"):
        return "Caja gris"
    return "Caja negra"


def herramienta_de(id_):
    for pref, h in HERRAMIENTA.items():
        if id_.startswith(pref):
            return h
    return "Otra"


def bonito(s):
    # «CifradaYLaValida» → «cifrada y la valida»: también separa una mayúscula sola («Y», «A») de la palabra que sigue
    s = re.sub(r"(?<=[a-záéíóúñ])(?=[A-ZÁÉÍÓÚÑ])|(?<=[A-ZÁÉÍÓÚÑ])(?=[A-ZÁÉÍÓÚÑ][a-záéíóúñ])", " ", s.replace("_", " ")).strip()
    return s[:1].upper() + s[1:].lower() if s else s


def id_y_nombre(texto):
    """'test_CN_001_traduce_...' | 'CB-J001 esc ...' | 'TestCB_G001_Xxx' | 'Traductor CY-001 ...' → (ID, nombre)."""
    m = re.search(r"(CB|CG|CN|SE|CY|AP|KT)[-_]([GJ]?)(\d{3})[_ ]?(.*)", texto)
    if not m:
        return None, texto
    pref, sub, num, resto = m.groups()
    id_ = f"{pref}-{sub}{num}"
    param = ""
    pm = re.search(r"\[(.+)\]$", resto)
    if pm:
        param, resto = f" [{pm.group(1)}]", resto[:pm.start()]
    return id_ + param, bonito(resto)


class Catalogo:
    def __init__(self):
        self.items = {}

    def poner(self, id_, nombre, estado, seg=None, entorno="", detalle=""):
        if not id_:
            return
        base = id_.split(" [")[0]
        self.items[id_] = {"id": id_, "nombre": nombre, "tipo": tipo_de(base), "herramienta": herramienta_de(base),
                           "requisito": requisito(base + " " + nombre), "estado": estado, "seg": seg, "entorno": entorno, "detalle": detalle}

    def falta(self, id_, nombre, entorno):
        if not any(k.split(" [")[0] == id_ for k in self.items):
            self.poner(id_, nombre, "pendiente", None, entorno)


def leer_go(ruta, cat):
    fin = {}
    for linea in open(ruta, encoding="utf-8", errors="replace"):
        try:
            e = json.loads(linea)
        except ValueError:
            continue
        if e.get("Action") in ("pass", "fail", "skip") and e.get("Test"):
            fin[e["Test"]] = e
    padres = {t.rsplit("/", 1)[0] for t in fin if "/" in t}
    for t, e in fin.items():
        if t in padres:
            continue  # se cuentan sus subpruebas, una por caso
        base, _, sub = t.partition("/")
        id_, nombre = id_y_nombre(base)
        if sub:
            id_ += f" [{sub.replace('_', ' ')}]"
        estado = {"pass": "pasó", "fail": "falló", "skip": "omitida"}[e["Action"]]
        cat.poner(id_, nombre, estado, e.get("Elapsed"), "Aquí (Linux)")


def leer_junit(ruta, cat, entorno):
    try:
        raiz = ET.parse(ruta).getroot()
    except ET.ParseError:
        print("no pude leer", ruta, file=sys.stderr)
        return
    for tc in raiz.iter("testcase"):
        id_, nombre = id_y_nombre(tc.get("name", ""))
        if not id_:
            continue
        hijos = {c.tag for c in tc}
        estado = "falló" if hijos & {"failure", "error"} else "omitida" if "skipped" in hijos else "pasó"
        detalle = ""
        for c in tc:
            if c.tag in ("failure", "error"):
                detalle = (c.get("message") or c.text or "")[:300]
        try:
            seg = float(tc.get("time") or 0)
        except ValueError:
            seg = None
        cat.poner(id_, nombre, estado, seg, entorno, detalle)


def escritas(cat):
    """Pruebas que existen en el código aunque no se hayan corrido aquí."""
    win = "Pendiente: se ejecuta en Windows"
    for f in glob.glob(os.path.join(PRUEBAS, "cypress", "cypress", "e2e", "*.cy.js")):
        for id_, nombre in re.findall(r"it\('(CY-\d{3}) ([^']+)'", open(f, encoding="utf-8").read()):
            cat.falta(id_, bonito(nombre), win)
    for carpeta, pref in (("appium", "AP"), ("selenium", "SE")):
        for f in glob.glob(os.path.join(PRUEBAS, carpeta, "test_*.py")):
            for num, nombre in re.findall(rf"def test_{pref}_(\d{{3}})_(\w+)", open(f, encoding="utf-8").read()):
                cat.falta(f"{pref}-{num}", bonito(nombre), win)
    for f in glob.glob(os.path.join(PRUEBAS, "katalon", "Test Cases", "*.tc")):
        id_, nombre = id_y_nombre(os.path.basename(f)[:-3])
        cat.falta(id_, nombre, win)


def html_reporte(items, titulo, nota):
    tot = len(items)
    pas = sum(i["estado"] == "pasó" for i in items)
    fal = sum(i["estado"] == "falló" for i in items)
    pen = sum(i["estado"] == "pendiente" for i in items)
    eje = tot - pen
    por = lambda k: sorted({i[k] for i in items})
    def barras(k):
        filas = []
        for v in por(k):
            g = [i for i in items if i[k] == v]
            p = sum(i["estado"] == "pasó" for i in g); f = sum(i["estado"] == "falló" for i in g); n = len(g) - p - f
            filas.append(f'<div class="b"><span class="bl">{html.escape(v)}</span><span class="bar"><i class="p" style="flex:{p}"></i><i class="f" style="flex:{f}"></i><i class="n" style="flex:{n}"></i></span><span class="bn">{len(g)}</span></div>')
        return "".join(filas)
    opts = lambda k: "".join(f"<option>{html.escape(v)}</option>" for v in por(k))
    filas = []
    orden = {"Caja blanca": 0, "Caja gris": 1, "Caja negra": 2}
    for i in sorted(items, key=lambda i: (orden[i["tipo"]], i["herramienta"], i["id"])):
        seg = "" if i["seg"] is None else f"{i['seg']:.2f}"
        est = {"pasó": "ok", "falló": "mal", "omitida": "omit", "pendiente": "pend"}[i["estado"]]
        txt = {"pendiente": "Pendiente"}.get(i["estado"], i["estado"].capitalize())
        det = f'<div class="det">{html.escape(i["detalle"])}</div>' if i["detalle"] else ""
        filas.append(f'<tr data-tipo="{i["tipo"]}" data-herr="{html.escape(i["herramienta"])}" data-req="{html.escape(i["requisito"])}" data-est="{est}">'
                     f'<td class="id">{html.escape(i["id"])}</td><td>{html.escape(i["nombre"])}{det}</td><td>{i["tipo"]}</td>'
                     f'<td>{html.escape(i["herramienta"])}</td><td>{html.escape(i["requisito"])}</td><td><span class="st {est}">{txt}</span></td>'
                     f'<td class="num">{seg}</td><td class="env">{html.escape(i["entorno"])}</td></tr>')
    return f"""<!DOCTYPE html>
<html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{html.escape(titulo)}</title>
<style>
:root{{--ink:#1d1d1f;--ink2:#6e6e73;--line:rgba(0,0,0,.08);--ok:#1f9d55;--bad:#d93025;--pend:#a0a0a8;--acc:#0a84ff;font:15px/1.45 "Segoe UI Variable Text","Segoe UI",system-ui,-apple-system,sans-serif;color:var(--ink)}}
body{{margin:0;background:linear-gradient(160deg,#eef3fb,#f6f1fb 55%,#eef8f4);min-height:100vh}}
main{{max-width:1280px;margin:0 auto;padding:36px 28px 60px}}
h1{{font-size:30px;margin:0;letter-spacing:-.02em}} .sub{{color:var(--ink2);margin:6px 0 22px}}
.cards{{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px;margin-bottom:18px}}
.card,.panel{{background:rgba(255,255,255,.72);backdrop-filter:blur(16px);border-radius:18px;box-shadow:inset 0 0 0 1px rgba(255,255,255,.9),0 6px 24px rgba(30,40,80,.07);padding:16px 18px}}
.card b{{display:block;font-size:30px;letter-spacing:-.02em}} .card span{{color:var(--ink2);font-size:13px}}
.card.ok b{{color:var(--ok)}} .card.mal b{{color:var(--bad)}} .card.pend b{{color:#7c7c86}}
.grid2{{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:12px;margin-bottom:18px}}
.panel h2{{font-size:15px;margin:0 0 10px}}
.b{{display:grid;grid-template-columns:170px 1fr 36px;gap:10px;align-items:center;margin:6px 0;font-size:13.5px}}
.bar{{display:flex;height:10px;border-radius:6px;overflow:hidden;background:#e9e9ee}} .bar i{{display:block}}
.bar .p{{background:var(--ok)}} .bar .f{{background:var(--bad)}} .bar .n{{background:#c9c9d1}} .bn{{text-align:right;color:var(--ink2)}}
.leyenda{{display:flex;gap:14px;font-size:12.5px;color:var(--ink2);margin-top:8px}} .leyenda i{{display:inline-block;width:10px;height:10px;border-radius:3px;margin-right:5px;vertical-align:-1px}}
.filtros{{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 12px}}
.filtros input,.filtros select{{font:inherit;padding:8px 12px;border-radius:12px;border:0;box-shadow:inset 0 0 0 1px var(--line);background:#fff}}
.filtros input{{flex:1;min-width:220px}}
table{{width:100%;border-collapse:collapse;font-size:13.5px}} th{{text-align:left;font-size:12px;text-transform:uppercase;letter-spacing:.04em;color:var(--ink2);padding:8px;border-bottom:1px solid var(--line);position:sticky;top:0;background:#fbfbfd}}
td{{padding:8px;border-bottom:1px solid var(--line);vertical-align:top}} td.id{{font-weight:650;white-space:nowrap}} td.num{{text-align:right;color:var(--ink2)}} td.env{{color:var(--ink2);font-size:12.5px}}
.st{{display:inline-block;padding:2px 9px;border-radius:999px;font-size:12px;font-weight:650;white-space:nowrap}}
.st.ok{{background:rgba(31,157,85,.12);color:var(--ok)}} .st.mal{{background:rgba(217,48,37,.12);color:var(--bad)}} .st.pend,.st.omit{{background:rgba(120,120,130,.12);color:#6e6e78}}
.det{{color:var(--bad);font-size:12px;margin-top:4px;white-space:pre-wrap}}
.nota{{font-size:13px;color:var(--ink2);margin-top:14px}}
.tabla{{max-height:70vh;overflow:auto;border-radius:14px}}
</style></head><body><main>
<h1>{html.escape(titulo)}</h1>
<p class="sub">Generado el {datetime.now().strftime("%d/%m/%Y a las %H:%M")} · {tot} pruebas de sistema y unitarias</p>
<div class="cards">
<div class="card"><b>{tot}</b><span>pruebas escritas</span></div>
<div class="card"><b>{eje}</b><span>ejecutadas</span></div>
<div class="card ok"><b>{pas}</b><span>pasaron</span></div>
<div class="card mal"><b>{fal}</b><span>fallaron</span></div>
<div class="card pend"><b>{pen}</b><span>pendientes (se corren en Windows)</span></div>
</div>
<div class="grid2">
<div class="panel"><h2>Por tipo de prueba</h2>{barras("tipo")}<div class="leyenda"><span><i style="background:var(--ok)"></i>pasó</span><span><i style="background:var(--bad)"></i>falló</span><span><i style="background:#c9c9d1"></i>pendiente</span></div></div>
<div class="panel"><h2>Por herramienta</h2>{barras("herramienta")}</div>
<div class="panel"><h2>Por requisito</h2>{barras("requisito")}</div>
</div>
<div class="panel">
<div class="filtros"><input id="q" type="search" placeholder="Buscar por ID o nombre"><select id="ft"><option value="">Todos los tipos</option>{opts("tipo")}</select><select id="fh"><option value="">Todas las herramientas</option>{opts("herramienta")}</select><select id="fr"><option value="">Todos los requisitos</option>{opts("requisito")}</select><select id="fe"><option value="">Todos los resultados</option><option value="ok">Pasó</option><option value="mal">Falló</option><option value="pend">Pendiente</option></select></div>
<div class="tabla"><table><thead><tr><th>ID</th><th>Prueba</th><th>Tipo</th><th>Herramienta</th><th>Requisito</th><th>Resultado</th><th>Seg.</th><th>Dónde corrió</th></tr></thead><tbody id="tb">
{"".join(filas)}
</tbody></table></div>
<p class="nota">{html.escape(nota)}</p>
</div>
</main>
<script>
const $ = s => document.querySelector(s);
function filtrar() {{
  const q = $('#q').value.toLowerCase(), t = $('#ft').value, h = $('#fh').value, r = $('#fr').value, e = $('#fe').value;
  for (const tr of document.querySelectorAll('#tb tr')) {{
    const ok = (!q || tr.textContent.toLowerCase().includes(q)) && (!t || tr.dataset.tipo === t) && (!h || tr.dataset.herr === h) && (!r || tr.dataset.req === r) && (!e || tr.dataset.est === e);
    tr.style.display = ok ? '' : 'none';
  }}
}}
for (const id of ['#q', '#ft', '#fh', '#fr', '#fe']) $(id).addEventListener('input', filtrar);
</script>
</body></html>"""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--resultados", required=True)
    ap.add_argument("--salida", default=AQUI)
    ap.add_argument("--entorno", default="Aquí (Linux)", help="dónde corrieron las suites web")
    ap.add_argument("--nota", default="")
    a = ap.parse_args()
    cat = Catalogo()
    r = lambda n: os.path.join(a.resultados, n)
    if os.path.exists(r("go.json")):
        leer_go(r("go.json"), cat)
    for nombre in ("js.xml", "api.xml", "playwright.xml"):
        if os.path.exists(r(nombre)):
            leer_junit(r(nombre), cat, a.entorno)
    for nombre, entorno in (("selenium.xml", os.environ.get("ENTORNO_SELENIUM", "Windows")), ("katalon.xml", os.environ.get("ENTORNO_KATALON", "Windows")),
                            ("appium.xml", "Windows")):
        if os.path.exists(r(nombre)):
            leer_junit(r(nombre), cat, entorno)
    for f in sorted(glob.glob(r("cypress*.xml"))):
        leer_junit(f, cat, "Windows")
    escritas(cat)
    items = list(cat.items.values())
    os.makedirs(a.salida, exist_ok=True)
    nota = a.nota or "Caja blanca: se prueba el código por dentro (funciones y rutas). Caja gris: se usa la app y además se revisa lo que llegó a los servicios simulados. Caja negra: solo la interfaz, como una persona."
    with open(os.path.join(a.salida, "reporte.html"), "w", encoding="utf-8") as f:
        f.write(html_reporte(items, "Reporte de pruebas · Traductor 1.5.1", nota))
    with open(os.path.join(a.salida, "catalogo.csv"), "w", newline="", encoding="utf-8-sig") as f:
        w = csv.writer(f)
        w.writerow(["ID", "Prueba", "Tipo", "Herramienta", "Requisito", "Resultado", "Segundos", "Dónde corrió"])
        for i in sorted(items, key=lambda i: i["id"]):
            w.writerow([i["id"], i["nombre"], i["tipo"], i["herramienta"], i["requisito"], i["estado"], "" if i["seg"] is None else f"{i['seg']:.3f}", i["entorno"]])
    pas = sum(i["estado"] == "pasó" for i in items); fal = sum(i["estado"] == "falló" for i in items); pen = sum(i["estado"] == "pendiente" for i in items)
    print(f"{len(items)} pruebas · {pas} pasaron · {fal} fallaron · {pen} pendientes → {os.path.join(a.salida, 'reporte.html')}")
    return 1 if fal else 0


if __name__ == "__main__":
    sys.exit(main())
