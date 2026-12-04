// app.js — interfaz del Traductor. Toda la lógica pura vive en core.js.
import {
  LANG, other, esc, plain, str, clip, fmtBytes, CONTEXTOS, MODOS, GRAMATICAS, ENGINES, REC_MAIN, REC_TR, DEF,
  engineFor, guessLang, sinTraducir, termKey, sigFor, normResult, normExamples, uniqueExamples, partialField, parseJSON, countExamples, UserError,
  friendlyError, ollamaError, dirInstr, userTr, sysTr, sysImg, sysEx, userEx, tgPrompt, S_TR, S_IMG, S_EX, S_EXX,
  claudeBody, degradeClaudeBody, claudeStreamStep, ollamaBody, ollamaStreamStep, guessCaps, makeSlots, remember, hl,
  timeAgo, groupOf, clockParts, msToNextSecond, clockQuality, pendingUpdates, pullPercent, splitChunks, voiceScore,
  pickVoice, luminance, wallGeometry, esSpeech, migratePrefs,
  isCloudModel, localMainModels, ollamaTooOld, minOllamaFor, modelInfo, spaceNeeded, pullProblem, pullReport,
  nivelesTexto, nivelesEspanol, nivelesLugar, nivelesCorto, NIV_MAX, sysNiv, userNiv, normNiveles, S_NIV,
  plegarBarra, sysTrL, S_TRL, S_TRLC, S_TRC, detectarIdioma, partirLineas, ocrParrafos, REV_MAX, normMejora,
  agruparOtras, coincide, SESS_MAX, PAP_MAX, FECHAS, fechaDe, filtrarPapelera, hayFiltro, etiquetaFiltro, limitePapelera,
  objetosParciales, velocidad, segundosTipicos, vaLento, esGrande, mismoModelo, conTopes, OL_VIVO,
  CORR_MAX, sysCorr, userCorr, S_CORR, normCorreccion, diffPalabras,
  viaOllama, NUBE_DEF, elegirNube, gruposNube, nubeBody, nubeError, saldoNube,
} from './core.js';

const E = new Proxy({}, {get: (_, k) => document.getElementById(k)});
const TOKEN = document.querySelector('meta[name="app-token"]').content;
const icon = n => `<svg class="i"><use href="#i-${n}"/></svg>`;
const uid = () => Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
const sleep = (ms, signal) => new Promise((res, rej) => { const t = setTimeout(res, ms); signal?.addEventListener('abort', () => { clearTimeout(t); rej(new DOMException('Cancelado', 'AbortError')); }, {once: true}); });
const narrow = () => matchMedia('(max-width: 860px)').matches;
const WALLS = [['nasa', 'Foto NASA'], ['windows', 'Tu fondo'], ['aurora', 'Aurora'], ['atardecer', 'Atardecer'], ['oceano', 'Océano'], ['grafito', 'Grafito'], ['nube', 'Nube']];
let FONDOS = [], FONDOS_MAX = 12;   // imágenes que agregaste (ids), en orden

// ---------- estado ----------
let P = {...DEF};
let ST = {};
let SESS = [];
let PAP = [];        // papelera: traducciones borradas (con «borrada»: cuándo), hasta que se borren para siempre
let M = {items: {}};
let CUR = null;
let OL = {ok: false, version: '', models: []};
let trCtl = null, exCtl = null, typeTimer = null, lastSig = '', extrasLoading = false, trGen = 0;
// Lo que espera su turno después de traducir: así «Básico y avanzado» y los ejemplos dicen «en un
// momento» y no siguen mostrando la muestra de antes de traducir.
let enCola = {niv: false, ex: false};
// Corregir lo que escribes: textos ya revisados (no se vuelven a corregir) y la última corrección.
const Corr = {ok: new Set(), ult: null, ctl: null};
// Corta todo lo que se le pidió a la IA para la traducción anterior (traducción, «básico y avanzado»
// y ejemplos). Con Ollama importa mucho: atiende de a uno, y lo que siga corriendo hace esperar a lo nuevo.
function cancelAI() { trGen++; trCtl?.abort(); exCtl?.abort(); nivCtl?.abort(); revCtl?.abort(); Corr.ctl?.abort(); enCola = {niv: false, ex: false}; }

// ---------- servidor local ----------
async function api(path, {method = 'GET', body, signal, headers = {}} = {}) {
  const h = {'X-Token': TOKEN, ...headers};
  let b = body;
  if (body !== undefined && !(body instanceof Blob) && typeof body !== 'string') { b = JSON.stringify(body); h['Content-Type'] = 'application/json'; }
  const r = await fetch(path, {method, headers: h, body: b, signal});
  const tx = await r.text();
  let d = null; try { d = tx ? JSON.parse(tx) : null; } catch {}
  if (!r.ok) throw httpError(r.status, d, tx);
  return d;
}
function httpError(status, d, tx) {
  const msg = d?.error?.message || (typeof d?.error === 'string' ? d.error : '') || tx || '';
  const e = new Error(msg); e.status = status; e.type = d?.error?.type || ''; return e;
}
const pend = {};
// keepalive deja que un guardado termine aunque se cierre la ventana, pero Chromium no acepta más de
// 64 KB en vuelo entre todos: pasado eso el guardado fallaba. Por eso se lleva la cuenta y, si no
// cabe, va sin keepalive (pasa al mover muchas traducciones a la papelera de una vez).
let kaBytes = 0;
function put(path, body) {
  const b = JSON.stringify(body);
  const ka = kaBytes + b.length < 60000;
  if (ka) kaBytes += b.length;
  return fetch(path, {method: 'PUT', headers: {'X-Token': TOKEN, 'Content-Type': 'application/json'}, body: b, keepalive: ka})
    .catch(e => console.warn('No se guardó', path, e)).finally(() => { if (ka) kaBytes -= b.length; });
}
function later(key, fn, ms) { clearTimeout(pend[key]?.t); pend[key] = {fn, t: setTimeout(() => { delete pend[key]; fn(); }, ms)}; }
function flushSaves() { for (const k of Object.keys(pend)) { clearTimeout(pend[k].t); const f = pend[k].fn; delete pend[k]; f(); } }
const saveP = () => later('p', () => put('/api/datos/preferencias', P), 200);
const saveM = () => later('m', () => put('/api/datos/memoria', M), 300);
const saveSess = s => later('s:' + s.id, () => put('/api/sesiones/' + s.id, s), 80);
const dropSess = id => { clearTimeout(pend['s:' + id]?.t); delete pend['s:' + id]; api('/api/sesiones/' + id, {method: 'DELETE'}).catch(() => {}); };
// Borra para siempre varias de una vez (papelera).
const dropMany = ids => {
  if (!ids.length) return Promise.resolve();
  for (const id of ids) { clearTimeout(pend['s:' + id]?.t); delete pend['s:' + id]; }
  return api('/api/sesiones/borrar', {method: 'POST', body: {ids}}).catch(() => toast('No pude borrar algunas. Intenta de nuevo.'));
};
const beat = () => fetch('/api/latido', {method: 'POST', headers: {'X-Token': TOKEN}, keepalive: true}).catch(() => {});

async function* readLines(resp) {
  const rd = resp.body.getReader(); const dec = new TextDecoder(); let buf = '';
  try {
    for (;;) {
      const {value, done} = await rd.read();
      if (done) break;
      buf += dec.decode(value, {stream: true});
      let i;
      while ((i = buf.indexOf('\n')) >= 0) { const line = buf.slice(0, i).replace(/\r$/, ''); buf = buf.slice(i + 1); yield line; }
    }
    buf += dec.decode();
    if (buf.trim()) yield buf;
  } finally { try { rd.releaseLock(); } catch {} }
}

// ---------- IA: Claude (de pago) ----------
async function claudeJSON({system, user, images = [], schema, maxTokens, onText, signal}) {
  let body = claudeBody({engine: engineFor(P), system, user, images, schema, maxTokens});
  for (let attempt = 0; attempt < 6; attempt++) {
    const r = await fetch('/api/claude', {method: 'POST', headers: {'X-Token': TOKEN, 'Content-Type': 'application/json'}, body: JSON.stringify(body), signal});
    if (!r.ok) {
      const tx = await r.text(); let d = null; try { d = JSON.parse(tx); } catch {}
      const fixed = degradeClaudeBody(body, r.status, String(d?.error?.message || tx || ''), system, schema);
      if (fixed) { body = fixed; continue; }
      if ([500, 503, 529].includes(r.status) && attempt < 3) { await sleep(1500 * (attempt + 1), signal); continue; }
      throw friendlyError(httpError(r.status, d, tx));
    }
    let st = {text: '', stop: '', error: null};
    for await (const line of readLines(r)) {
      st = claudeStreamStep(st, line);
      if (st.changed) onText?.(st.text);
      if (st.error) break;
    }
    if (st.error) {
      if (/overloaded|api_error/.test(st.error.type || '') && attempt < 3) { await sleep(1500 * (attempt + 1), signal); continue; }
      throw friendlyError(Object.assign(new Error(st.error.message || ''), {status: st.error.type === 'overloaded_error' ? 529 : 500, type: st.error.type}));
    }
    if (st.stop === 'refusal') throw new UserError('Claude no pudo procesar este contenido.');
    return parseJSON(st.text, st.stop === 'max_tokens');
  }
  throw new UserError('No se pudo completar la solicitud. Intenta de nuevo.');
}

// ---------- IA: Ollama (gratis, código abierto, en tu PC) ----------
const olHdr = () => P.olURL ? {'X-Ollama': P.olURL} : {};
async function olFetch(op, body, signal) {
  const r = await fetch('/api/ollama/' + op, {method: 'POST', headers: {'X-Token': TOKEN, 'Content-Type': 'application/json', ...olHdr()}, body: JSON.stringify(body), signal});
  if (!r.ok) {
    const tx = await r.text(); let d = null; try { d = JSON.parse(tx); } catch {}
    const e = ollamaError(r.status, d, tx); e.status = r.status; e.raw = String(d?.error?.message || d?.error || tx || ''); throw e;
  }
  return r;
}
const capCache = {};
async function olCaps(m) {
  if (capCache[m]) return capCache[m];
  let caps = null;
  try { const d = await (await olFetch('show', {model: m})).json(); caps = Array.isArray(d.capabilities) ? d.capabilities : null; } catch {}
  return (capCache[m] = caps || guessCaps(m));
}
// Velocidad medida de la IA de la PC (con los datos que Ollama manda al terminar cada pedido).
const Vel = {porModelo: {}, cpu: null,
  anotar(m, stats) {
    const v = velocidad(stats); if (!v) return;
    const a = this.porModelo[m];                               // promedio suave: un pedido raro no la mueve tanto
    this.porModelo[m] = a ? {tps: Math.round((a.tps * 0.6 + v.tps * 0.4) * 10) / 10, pps: v.pps && a.pps ? Math.round(a.pps * 0.6 + v.pps * 0.4) : v.pps || a.pps, n: a.n + 1} : {...v, n: 1};
    if (E.setDlg.open) renderVel();
  }};
async function ollamaJSON({system, user, images = [], schema, temp, onText, signal, model}) {
  const m = model || P.olMain;
  const caps = await olCaps(m);
  if (images.length && !caps.includes('vision')) throw new UserError(`El modelo ${m} no puede leer imágenes. Elige gemma3:4b en Ajustes → Motor de IA.`, 'ajustes');
  const r = await olFetch('chat', ollamaBody({model: m, caps, system, user, images, schema, temp}), signal);
  let st = {text: '', done: false, error: null};
  for await (const line of readLines(r)) {
    const prev = st.text.length;
    st = ollamaStreamStep(st, line);
    if (st.error) throw new UserError('Ollama: ' + st.error, 'ajustes');
    if (st.text.length !== prev) onText?.(st.text);
    if (st.done) break;
  }
  if (st.stats) Vel.anotar(m, st.stats);
  return parseJSON(st.text, false);
}
async function tgTranslate(text, from, to, signal, onText) {
  const r = await olFetch('chat', {model: P.olTr, messages: [{role: 'user', content: tgPrompt(text, from, to, P)}], stream: true, keep_alive: OL_VIVO, options: {temperature: 0, num_ctx: 6144}}, signal);
  let st = {text: '', done: false, error: null};
  for await (const line of readLines(r)) {
    st = ollamaStreamStep(st, line);
    if (st.error) throw new UserError('Ollama: ' + st.error, 'ajustes');
    onText?.(st.text.trim());
    if (st.done) break;
  }
  if (st.stats) Vel.anotar(P.olTr, st.stats);
  return st.text.trim();
}
// ---------- IA: Ollama en la nube (con tu clave de ollama.com) ----------
// Corre en los servidores de Ollama: unos segundos en vez de un minuto en una PC sin tarjeta de video.
// Si la nube falla (sin internet, sin saldo, clave mala) y tienes un modelo en tu PC, sigue con ese.
const NUBE = {modelos: [], saldo: null, err: '', at: 0, cargando: null, avisado: ''};
const nubeModelo = () => elegirNube(NUBE.modelos.map(m => m.name), P.nubeModelo);
// Si la nube no contesta en 25 s, se deja: con la PC de respaldo no te quedas esperando minutos.
function conTope(signal, ms) {
  const c = new AbortController(), t = setTimeout(() => c.abort(new DOMException('Tiempo', 'TimeoutError')), ms);
  signal?.addEventListener('abort', () => c.abort(signal.reason), {once: true});
  return {signal: c.signal, listo: () => clearTimeout(t), vencio: () => c.signal.reason?.name === 'TimeoutError'};
}
async function nubeFetch(op, body, signal) {
  const tope = conTope(signal, 25000);
  let r;
  try {
    r = await fetch('/api/nube/' + op, body === undefined ? {headers: {'X-Token': TOKEN}, signal: tope.signal}
      : {method: 'POST', headers: {'X-Token': TOKEN, 'Content-Type': 'application/json'}, body: JSON.stringify(body), signal: tope.signal});
  } catch (e) {
    if (tope.vencio() && !signal?.aborted) throw Object.assign(new UserError('La nube de Ollama tardó demasiado en responder.'), {status: 504});
    throw e;
  } finally { tope.listo(); }
  if (!r.ok) {
    const tx = await r.text(); let d = null; try { d = JSON.parse(tx); } catch {}
    throw Object.assign(nubeError(r.status, d, tx), {status: r.status, espera: +r.headers.get('Retry-After') || 0});
  }
  return r;
}
async function nubeJSON({system, user, images = [], schema, temp, maxTokens, onText, signal}) {
  const m = nubeModelo();
  for (let intento = 0; ; intento++) {
    try {
      const r = await nubeFetch('chat', nubeBody({model: m, system, user, images, schema, temp, maxTokens}), signal);
      let st = {text: '', done: false, error: null};
      for await (const line of readLines(r)) {
        const prev = st.text.length;
        st = ollamaStreamStep(st, line);
        if (st.error) throw nubeError(200, {error: st.error}, '');
        if (st.text.length !== prev) onText?.(st.text);
        if (st.done) break;
      }
      return parseJSON(st.text, false);
    } catch (e) {
      // llena (429) o sin respuesta (502/503): un reintento corto, lo que diga la nube (hasta 5 s)
      if (e.name !== 'AbortError' && intento < 1 && [429, 502, 503].includes(e.status) && !e.sinSaldo) { await sleep(Math.min(5, e.espera || 1.5) * 1000, signal); continue; }
      throw e;
    }
  }
}
const pcLista = () => OL.ok && !!instalado(P.olMain);
async function nubeOPC(o) {
  try { return await nubeJSON(o); }
  catch (e) {
    if (e.name === 'AbortError' || !pcLista()) throw e;
    if (NUBE.avisado !== e.message) { NUBE.avisado = e.message; toast(e.message + ' Mientras, sigo con la IA de tu PC.', {ms: 7000}); }
    return ollamaJSON(o);
  }
}
// Lista de modelos y saldo (para Ajustes). El saldo también dice si la clave sirve.
async function nubeRefresh({forzar = false} = {}) {
  if (NUBE.cargando) return NUBE.cargando;
  if (!forzar && Date.now() - NUBE.at < 60000) return;
  NUBE.cargando = (async () => {
    const [t, b] = await Promise.allSettled([api('/api/nube/tags'), ST.nubeClave ? api('/api/nube/balance') : Promise.resolve(null)]);
    if (t.status === 'fulfilled') NUBE.modelos = (t.value?.models || []).map(m => ({name: m.name || m.model})).filter(m => m.name);
    NUBE.saldo = b.status === 'fulfilled' ? b.value : null;
    NUBE.errStatus = b.status === 'rejected' ? b.reason?.status || 0 : 0;
    NUBE.err = b.status === 'rejected' ? nubeError(b.reason?.status, {error: {type: b.reason?.type, message: b.reason?.message}}, '').message
      : t.status === 'rejected' && !NUBE.modelos.length ? 'No pude ver la lista de modelos de la nube (¿sin internet?).' : '';
    NUBE.at = Date.now();
  })().finally(() => { NUBE.cargando = null; if (E.setDlg.open) renderNube(); updateEngineUI(); });
  return NUBE.cargando;
}
const askJSON = o => P.prov === 'claude' ? claudeJSON(o) : P.prov === 'nube' ? nubeOPC(o) : ollamaJSON(o);

// ---------- traducir ----------
function ready() {
  if (P.prov === 'claude') return !!ST.tieneClave;
  if (P.prov === 'nube') return !!ST.nubeClave;
  return OL.ok && OL.models.some(m => m.name === P.olMain);
}
// Al dejar de escribir: con el traductor de Edge listo la espera es corta (traduce al instante, como Google).
const edgeListo = () => viaOllama(P) && P.edgeTr && EdgeTr.estado['es>en'] === 'available' && EdgeTr.estado['en>es'] === 'available';
function scheduleTranslate(ms) { clearTimeout(typeTimer); typeTimer = setTimeout(() => translate(), ms ?? (edgeListo() ? 600 : P.prov === 'local' ? 1400 : 900)); }

async function translate({force = false, ia = false} = {}) {
  clearTimeout(typeTimer);
  const text = E.src.value.trim();
  if (!text) return;
  const sig = sigFor(text, P);
  if (!force && sig === lastSig) return;
  if (!ready() && P.prov === 'local') await olRefresh();
  // sin motor: la tarjeta de inicio ya trae la clave de Ollama y «Configurar»; con Claude se abre Ajustes
  if (!ready()) { showSetup(); if (force && P.prov === 'claude') openSettings(); return; }
  lastSig = sig;
  cancelAI();
  const corr = pedirCorreccion(text);                           // corregir lo que escribiste en el mismo pedido
  let fixed = '';
  const ctl = trCtl = new AbortController();
  setBusy(true, P.prov === 'local' ? 'Traduciendo en tu PC…' : 'Traduciendo…');
  showLive('');
  try {
    // Modo gratis: primero el traductor de Edge (al instante, en tu PC); si no está, traduce Ollama.
    let r = viaOllama(P) && P.edgeTr && !ia ? await edgeTranslate(text, ctl.signal) : null;
    if (ctl !== trCtl) return;
    const useTG = !r && P.prov === 'local' && P.olTr && OL.models.some(m => m.name === P.olTr);
    if (r) {
      // listo: los matices, «básico y avanzado» y los ejemplos los prepara Ollama después
    } else if (useTG) {
      const from = P.dir === 'auto' ? (guessLang(text) || P.dictLang || 'es') : P.dir.slice(0, 2);
      const out = await tgTranslate(text, from, other(from), ctl.signal, showLive);
      r = normResult({idioma_origen: from, idioma_destino: other(from), traduccion: out});
      r._extras = true;
    } else if (viaOllama(P)) {
      // En la PC (o en la nube) primero solo la traducción (prompt y respuesta cortos); los matices llegan con los ejemplos.
      const out = await askJSON({system: sysTrL(P), user: userTr(text, P.dir, corr), schema: corr ? S_TRLC : S_TRL, maxTokens: 4096, temp: 0.2, signal: ctl.signal, onText: t => { const v = partialField(t, 'traduccion'); if (v) showLive(v); }});
      r = normResult(out);
      r._extras = true;
      if (corr) { r._corr = true; fixed = normCorreccion(out, text); }
    } else {
      const out = await askJSON({system: sysTr(P), user: userTr(text, P.dir, corr), schema: corr ? S_TRC : S_TR, maxTokens: 4096, temp: 0.2, signal: ctl.signal, onText: t => { const v = partialField(t, 'traduccion'); if (v) showLive(v); }});
      r = normResult(out);
      if (corr) { r._corr = true; fixed = normCorreccion(out, text); }
    }
    if (ctl !== trCtl) return;
    if (!r.traduccion) throw new UserError('La IA no devolvió una traducción. Intenta de nuevo.');
    // ¿Devolvió tu texto sin traducir? (pasa con modelos muy pequeños como gemma3:1b). No se muestra
    // como traducción: si Edge puede, se queda la de Edge; si no, se dice claro qué hacer.
    // (si elegiste a mano una dirección que no es la de tu texto, quedar igual puede estar bien)
    const adivinado = guessLang(text), origen = P.dir === 'auto' ? (adivinado || r.idioma_origen) : P.dir.slice(0, 2);
    const aMano = P.dir !== 'auto' && adivinado && adivinado !== origen;
    if (r.motor !== 'edge' && origen && !aMano && sinTraducir(text, r.traduccion, other(origen))) {
      const quien = P.prov === 'claude' ? 'Claude' : P.prov === 'nube' ? nubeModelo() : useTG ? P.olTr : P.olMain;
      const edge = viaOllama(P) && edgeListo() ? await edgeTranslate(text, ctl.signal).catch(() => null) : null;
      if (ctl !== trCtl) return;
      const consejo = P.prov === 'local' ? ' Elige gemma3:4b en Ajustes (traduce mucho mejor) o usa Ollama en la nube.' : ' Intenta de nuevo.';
      if (!edge?.traduccion || sinTraducir(text, edge.traduccion, other(origen)))
        throw new UserError(`${quien} devolvió tu texto sin traducir.${consejo}`, P.prov === 'local' ? 'ajustes' : '');
      r = edge; fixed = '';
      toast(`${quien} devolvió tu texto sin traducir, así que te dejé la traducción de Edge.${consejo}`, {ms: 9000});
    }
    if (!CUR) CUR = {id: uid(), t0: Date.now(), t1: Date.now(), text: '', result: null, ex: [], img: null, key: ''};
    const key = termKey(text);
    if (CUR.key !== key) { CUR.ex = []; CUR.key = key; }
    CUR.text = text; CUR.dir = P.dir; CUR.result = r;
    if (r._corr) Corr.ok.add(corrKey(text));
    if (fixed) aplicarCorreccion(CUR, text, fixed);          // ya viene traducida la versión corregida
    commitSession();
    extrasLoading = !!r._extras;          // «Buscando matices y alternativas…» hasta que lleguen con los ejemplos
    renderResult(r);
    afterResult();
  } catch (e) {
    if (e.name === 'AbortError') return;
    lastSig = '';
    showError(friendlyError(e));
  } finally { if (ctl === trCtl) setBusy(false); }
}

let busyT = null;
function setBusy(on, label = '') {
  clearInterval(busyT);
  if (!on) { E.outStatus.innerHTML = ''; E.goBtn.textContent = 'Traducir'; E.goBtn.classList.remove('stop'); return; }
  const t0 = Date.now();
  const paint = () => { const s = Math.round((Date.now() - t0) / 1000); E.outStatus.innerHTML = `<span class="spin"></span>${esc(label)}${s >= 3 ? ' ' + s + ' s' : ''}`; };
  paint(); busyT = setInterval(paint, 1000);
  E.goBtn.textContent = 'Detener'; E.goBtn.classList.add('stop');
}
function stopAll() {
  cancelAI(); setBusy(false); lastSig = ''; extrasLoading = false;
  if (CUR?.result) renderResult(CUR.result); else showEmpty();
  renderExamples(); renderNiveles();
}
// Después de traducir: «Básico y avanzado» y los ejemplos. En la PC (Ollama) van uno tras otro,
// primero el corto, para no pelear por el mismo modelo; con Claude, a la vez.
// ---------- la IA mejora la traducción de Edge ----------
// Edge traduce al instante pero palabra por palabra. Por detrás, la IA de la PC (el modelo principal,
// el mismo de los ejemplos: así no se cambia de modelo) traduce el texto con contexto y, si sale
// distinta, reemplaza sola la de Edge. Sin avisos mientras trabaja; después, «Ver la de Edge».
async function loadRevision() {
  const s = CUR, r = s?.result;
  const tope = P.prov === 'local' && vaLento(Vel.porModelo[P.olMain]) ? 400 : REV_MAX;   // en una PC lenta, solo textos cortos (donde el contexto más falla)
  if (!P.revisar || !viaOllama(P) || !r || r.motor !== 'edge' || r.revision || r.traduccion.length > tope || !ready()) return;
  revCtl?.abort();
  const ctl = revCtl = new AbortController();
  const texto = s.text, corr = pedirCorreccion(texto);
  try {
    const out = await askJSON({system: sysTrL(P), user: userTr(texto, `${r.idioma_origen}-${r.idioma_destino}`, corr), schema: corr ? S_TRLC : S_TRL, maxTokens: 4096, temp: 0.2, signal: ctl.signal});
    if (ctl !== revCtl || CUR !== s) return;
    const nueva = normMejora(out, s.result, texto);                  // tu texto de vuelta no reemplaza la de Edge
    if (nueva) { s.result.edge = s.result.traduccion; s.result.traduccion = nueva; s.result.revision = {ok: false, correccion: nueva, aplicada: true}; }
    else s.result.revision = {ok: true};
    if (corr) {
      s.result._corr = true; Corr.ok.add(corrKey(texto));
      const fixed = normCorreccion(out, texto);
      if (fixed) aplicarCorreccion(s, texto, fixed);          // su traducción ya es de la versión corregida
    }
    commitSession(false);
  } catch (e) {
    if (e.name === 'AbortError' || ctl !== revCtl) return;
    s.result.revision = {ok: false, error: true};
  } finally {
    if (ctl === revCtl) { revCtl = null; if (CUR === s) renderResult(s.result); }
  }
}
// ---------- corregir lo que escribes ----------
// Por detrás y sin avisar mientras trabaja: si el texto tenía faltas, lo cambia por el corregido,
// vuelve a traducir (con Edge es al instante) y muestra qué cambió, con «Deshacer».
const corrKey = t => String(t ?? '').replace(/\s+/g, ' ').trim();
// ¿Se le pide a la IA que corrija este texto? Solo lo que escribiste (no lo leído de una imagen), corto
// y que no se haya revisado ya.
function pedirCorreccion(text) {
  return !!P.corregir && !!text && text.length <= CORR_MAX && !CUR?.img && E.imgChip.hidden && !Corr.ok.has(corrKey(text));
}
// Cambia el texto por el corregido (si nadie escribió otra cosa mientras tanto) y muestra qué cambió.
function aplicarCorreccion(s, antes, despues) {
  if (!despues || CUR !== s || E.src.value.trim() !== antes) return false;
  Corr.ok.add(corrKey(despues));
  Corr.ult = {antes, despues};
  E.src.value = despues; syncInputUI(); showCorr();
  s.text = despues;
  const k = termKey(despues);
  if (s.key !== k) { s.ex = []; s.key = k; }
  lastSig = sigFor(despues, P);
  return true;
}
async function loadCorreccion() {
  const s = CUR, r = s?.result, text = s?.text || '';
  if (!r || !ready() || !pedirCorreccion(text)) return false;
  const k = corrKey(text);
  Corr.ctl?.abort();
  const ctl = Corr.ctl = new AbortController();
  let fixed = '';
  try {
    const out = await askJSON({system: sysCorr(), user: userCorr(text, r.idioma_origen), schema: S_CORR, maxTokens: 700, temp: 0, signal: ctl.signal});
    if (ctl !== Corr.ctl) return false;
    fixed = normCorreccion(out, text);
  } catch { return false; }                                    // si falla o se cortó, sigue lo demás (o la traducción nueva)
  finally { if (ctl === Corr.ctl) Corr.ctl = null; }
  if (Corr.ok.size > 400) Corr.ok.clear();
  Corr.ok.add(k);
  if (!aplicarCorreccion(s, text, fixed)) return false;       // sin faltas, o mientras tanto escribiste otra cosa
  translate({force: true});
  return true;
}
function showCorr() {
  const u = Corr.ult;
  E.corrBox.hidden = !u;
  if (!u) return;
  const cambios = diffPalabras(u.antes, u.despues), ver = cambios.slice(0, 3);
  E.corrTx.innerHTML = 'Corregí ' + ver.map(c => c.de ? `<s>${esc(c.de)}</s> → <b>${esc(c.a || '(nada)')}</b>` : `<b>+ ${esc(c.a)}</b>`).join(' · ')
    + (cambios.length > 3 ? ` y ${cambios.length - 3} más` : '');
}
function hideCorr() { if (Corr.ult) { Corr.ult = null; showCorr(); } }
function undoCorr() {
  const u = Corr.ult; if (!u) return;
  Corr.ok.add(corrKey(u.antes));                               // así lo dejaste: no se vuelve a corregir
  hideCorr();
  E.src.value = u.antes; syncInputUI(); translate({force: true});
}

function usarRevision(usar) {
  const r = CUR?.result, v = r?.revision;
  if (!v || v.ok || v.error || !v.correccion) return;
  if (usar && !v.aplicada) { r.edge = r.traduccion; r.traduccion = v.correccion; r.revision = {...v, aplicada: true}; }
  else if (!usar && v.aplicada) { r.traduccion = r.edge || r.traduccion; delete r.edge; r.revision = {...v, aplicada: false}; }
  else return;
  commitSession(false); renderResult(r);
  if (r.idioma_destino === 'en') loadNiveles();                // «Básico y avanzado» enseña el inglés que quedó
}

function afterResult() {
  // Con Ollama, uno tras otro. Si mientras tanto empezó otra traducción, los ejemplos de esta ya no se piden.
  // Tras una traducción de Edge se espera un momento: si sigues escribiendo, Ollama no arranca para nada.
  const g = trGen;
  enCola = {niv: !!P.niveles, ex: true};
  renderNiveles(); renderExamples();                           // «en un momento», no la muestra de antes
  const go = async () => {
    if (g !== trGen) return;
    await loadRevision();                                      // primero lo que esperas: la traducción con contexto
    if (g !== trGen) return;
    if (!CUR?.result?._corr && await loadCorreccion()) return;  // si no vino con la traducción: corrige aparte y traduce otra vez
    if (g !== trGen) return;
    if (viaOllama(P) && P.niveles) loadNiveles().finally(() => { if (g === trGen) loadExamples(); });
    else { loadNiveles(); loadExamples(); }
  };
  if (CUR?.result?.motor === 'edge' && P.auto) setTimeout(go, 1200); else go();
}

// ---------- básico y avanzado ----------
let nivCtl = null, revCtl = null;
const NIV_DEMO = [['I am very tired.', "I'm beat.", 'Coloquial'], ['I understand.', 'Got it.', 'Informal'], ['That is very good.', "That's awesome!", 'Informal'],
  ['I will call you later.', "I'll hit you up later.", 'Coloquial'], ['I am very hungry.', "I'm starving.", 'Informal'], ['It is not a problem.', 'No worries.', 'Informal'],
  ['I do not know.', 'No clue.', 'Coloquial'], ['Let us go.', "Let's roll.", 'Coloquial'], ['That is very expensive.', "That's a rip-off.", 'Coloquial'], ['I am leaving now.', "I'm heading out.", 'Informal']];
const demoN = Math.floor(Math.random() * NIV_DEMO.length);   // la muestra cambia cada vez que abres el Traductor
let nivParcial = null;                                         // filas que ya llegaron mientras la IA sigue escribiendo
async function loadNiveles({otras = false} = {}) {
  enCola.niv = false; nivParcial = null;
  const s = CUR, r = s?.result;
  if (!P.niveles || !r?.traduccion) { renderNiveles(); return; }
  const en = nivelesTexto(s.text, r);
  if (!en) { renderNiveles(); return; }
  const key = termKey(en) + '|' + P.varEn;
  if (!otras && s.niv?.key === key) { renderNiveles(); return; }
  nivCtl?.abort();
  const ctl = nivCtl = new AbortController();
  const prev = s.niv?.key === key ? s.niv : null;
  const avoid = otras && prev ? [...prev.data.frases.map(f => f.avanzado), ...prev.data.otras.map(o => o.texto)].slice(-12) : [];
  renderNivLoading();
  try {
    let filas = 0;
    const out = await askJSON({system: sysNiv(P), user: userNiv({en, es: nivelesEspanol(s.text, r), lugar: nivelesLugar(P), avoid}), schema: P.prov === 'local' ? conTopes(S_NIV, {frases: 6, otras: 4}) : S_NIV, maxTokens: 1600, temp: otras ? 1 : 0.6, signal: ctl.signal,
      onText: t => {                                           // cada fila completa aparece sin esperar a las demás
        if (ctl !== nivCtl || CUR !== s) return;
        const fr = normNiveles({frases: objetosParciales(t, 'frases')}).frases;
        if (fr.length > filas) { filas = fr.length; nivParcial = {frases: fr, otras: []}; E.nivBody.innerHTML = nivTable(fr) + `<p class="sr-only" role="status">Preparando la forma básica y la avanzada…</p>`; }
      }});
    if (ctl !== nivCtl) return;
    const data = normNiveles(out);
    if (!data.frases.length) throw new UserError('La IA no devolvió la forma básica y la avanzada. Intenta de nuevo.');
    s.niv = {key, data, t: Date.now(), recorte: en.length > NIV_MAX};
    commitSession(false);
  } catch (e) {
    if (e.name === 'AbortError') return;
    if (CUR === s) renderNivError(friendlyError(e));
    return;
  } finally { if (ctl === nivCtl) nivCtl = null; }
  if (CUR === s) renderNiveles();
}
const spk = (id, label) => `<button class="round" data-niv="${id}" title="${label}" aria-label="${label}" aria-pressed="false">${icon('spk')}</button>`;
function nivTable(rows) {
  return `<div class="niv-t">
    <div class="niv-h b">Básico</div><div class="niv-h a">Avanzado<small>${esc(nivelesCorto(P))}</small></div>
    ${rows.map((f, i) => `<div class="niv-c b"><p>${esc(f.basico)}</p>${spk('b-' + i, 'Escuchar la forma básica')}</div>
      <div class="niv-c a"><p>${esc(f.avanzado)}${f.registro ? `<span class="chip">${esc(f.registro)}</span>` : ''}</p>${spk('a-' + i, 'Escuchar la forma avanzada')}</div>
      ${f.nota || f.espanol ? `<p class="niv-n">${f.igual ? 'Ya suena natural. ' : ''}${esc(f.nota || '')}${f.espanol ? ` <i>· «${esc(f.espanol)}»</i>` : ''}</p>` : ''}`).join('')}
  </div>`;
}
function renderNiveles() {
  E.nivSec.hidden = !P.niveles;
  if (!P.niveles) return;
  E.nivWhere.textContent = nivelesLugar(P);
  const r = CUR?.result, n = CUR?.niv;
  const en = r ? nivelesTexto(CUR.text, r) : '';
  const vigente = n && en && n.key === termKey(en) + '|' + P.varEn;
  E.nivMore.disabled = !vigente || !!nivCtl;
  if (!r) {   // antes de traducir: una línea con ejemplos, sin quitarle espacio a los ejemplos de uso
    const demo = [NIV_DEMO[demoN], NIV_DEMO[(demoN + 1) % NIV_DEMO.length]];
    E.nivBody.innerHTML = `<div class="ghost niv-vacio">Traduce algo y aquí verás tu frase como la dice un libro de texto y como la dice la gente de verdad. Por ejemplo:
      ${demo.map(([b, a, reg]) => `<span class="niv-mini"><b class="b">${esc(b)}</b><span aria-hidden="true">→</span><b class="a">${esc(a)}</b><span class="chip">${esc(reg)}</span></span>`).join('')}</div>`;
    return;
  }
  if (!en) { E.nivBody.innerHTML = `<div class="ghost">Aparece cuando el original o la traducción está en inglés.</div>`; return; }
  if (!vigente) {
    if (!nivCtl) E.nivBody.innerHTML = enCola.niv ? nivSkel()
      : `<div class="ghost">Tu frase como la dice un libro y como la dice la gente. <button class="pill" data-act="niv-retry">Prepararla</button></div>`;
    return;
  }
  n.data = normNiveles(n.data);                                // también ordena lo guardado con versiones anteriores
  const {frases, otras} = n.data;
  E.nivBody.innerHTML = nivTable(frases) + nivOtras(otras) +
    (n.recorte ? `<p class="niv-cut">Solo las primeras frases: el texto es largo.</p>` : '');
}
// Otras formas de decirlo, juntas por registro (de lo más neutro a lo más informal).
function nivOtras(otras) {
  if (!otras.length) return '';
  return `<div class="niv-otras"><h4>Otras formas de decirlo</h4>${agruparOtras(otras).map(g => `<div class="niv-g"><span class="chip">${esc(g.registro)}</span><ul>${g.items.map(o =>
    `<li${o.nota ? ` title="${esc(o.nota)}"` : ''}><p><b>${esc(o.texto)}</b>${o.espanol ? `<small>«${esc(o.espanol)}»</small>` : ''}</p>${spk('o-' + o.i, 'Escuchar esta forma')}</li>`).join('')}</ul></div>`).join('')}</div>`;
}
// Mientras la IA trabaja no se escribe nada: solo la forma de lo que viene (y un texto oculto para
// los lectores de pantalla).
const nivSkel = () => `<p class="sr-only" role="status">Preparando la forma básica y la avanzada…</p>
    <div class="niv-t"><div class="niv-h b">Básico</div><div class="niv-h a">Avanzado<small>${esc(nivelesCorto(P))}</small></div>
    <div class="niv-c"><div class="shimmer" style="flex:1"><i style="width:80%"></i></div></div><div class="niv-c"><div class="shimmer" style="flex:1"><i style="width:60%"></i></div></div></div>`;
const exSkel = n => Array.from({length: n}, () => `<div class="card skel"><div class="shimmer"><i></i><i></i><i></i></div></div>`).join('');
function renderNivLoading() {
  if (!P.niveles) return;
  E.nivSec.hidden = false; E.nivMore.disabled = true;
  E.nivBody.innerHTML = nivSkel();
}
function renderNivError(e) {
  E.nivMore.disabled = true;
  E.nivBody.innerHTML = `<div class="ghost" style="flex-direction:column;align-items:flex-start"><div class="err">${esc(e.message)}</div><div class="acts"><button class="pill" data-act="niv-retry">Reintentar</button>${e.kind === 'ajustes' ? '<button class="pill" data-act="ajustes">Abrir ajustes</button>' : ''}</div></div>`;
}

// ---------- ejemplos ----------
async function loadExamples() {
  enCola.ex = false;
  const s = CUR, r = s?.result;
  if (!r?.traduccion) return;
  exCtl?.abort();
  const ctl = exCtl = new AbortController();
  const withExtras = !!r._extras;
  // Sin análisis todavía (traducción rápida de la PC o TranslateGemma), la IA elige la expresión y la pone en «terminos_clave».
  const terms = r.terminos_clave.length ? r.terminos_clave : withExtras ? [] : [clip(r.idioma_origen === 'en' ? s.text : r.traduccion, 90)];
  const key = s.key || termKey(s.text);
  const n = +P.nEj || DEF.nEj;
  const filters = {ctx: E.fCtx.value, modo: E.fModo.value, gram: E.fGram.value};
  const slots = makeSlots(n, M.items[key] || {}, filters);
  const seen = M.items[key]?.ex || [];
  // Los que ya viste, para que la IA no los repita (si los repite se descartan y hay que pedir otros, que
  // tarda más). En la PC, los últimos 20 y cortos: la PC lee todo el pedido antes de contestar. En la
  // nube o con Claude, que leen rapidísimo, los últimos 40.
  const avoid = P.prov === 'local' ? seen.slice(-20).map(x => clip(x, 70)) : seen.slice(-40).map(x => clip(x, 90));
  extrasLoading = withExtras;
  if (withExtras) renderResult(r);
  renderExLoading(n);
  try {
    const esq = withExtras ? S_EXX : S_EX;
    const out = await askJSON({system: sysEx(P), user: userEx({P, text: s.text, r, terms, slots, avoid, extras: withExtras}), schema: P.prov === 'local' ? conTopes(esq, {ejemplos: n, alternativas: 3, notas: 3, terminos_clave: 3}) : esq,
      maxTokens: Math.max(3000, 1200 + 320 * n), temp: 0.9, signal: ctl.signal, onText: t => exProgress(t, n)});
    if (ctl !== exCtl) return;
    if (withExtras) { s.result = normResult(out, r); extrasLoading = false; if (CUR === s) renderResult(s.result); }
    const raw = normExamples(out);
    if (!raw.length) throw new UserError('La IA no devolvió ejemplos. Intenta de nuevo.');
    // La IA a veces ignora la instrucción de no repetir: se quitan los repetidos y se piden solo los que faltan.
    let list = uniqueExamples(raw, seen), used = slots;
    // Otro pedido por los que faltan. En una PC lenta, solo si faltan muchos (ahí cada pedido tarda);
    // en la nube, con Claude o en una PC rápida, siempre.
    const pcLenta = P.prov === 'local' && vaLento(Vel.porModelo[P.olMain]);
    if (list.length < (pcLenta ? Math.ceil(n / 2) : n)) {
      const slots2 = makeSlots(n - list.length, M.items[key] || {}, filters);
      const avoid2 = [...seen, ...list.map(e => plain(e.ingles))].slice(-30);
      const out2 = await askJSON({system: sysEx(P), user: userEx({P, text: s.text, r: s.result || r, terms, slots: slots2, avoid: avoid2, extras: false}), schema: P.prov === 'local' ? conTopes(S_EX, {ejemplos: n - list.length}) : S_EX, maxTokens: Math.max(2000, 600 + 320 * (n - list.length)), temp: 1, signal: ctl.signal});
      if (ctl !== exCtl) return;
      list = [...list, ...uniqueExamples(normExamples(out2), [...seen, ...list.map(e => e.ingles)])].slice(0, n);
      used = [...slots, ...slots2];
    }
    if (!list.length) throw new UserError('La IA solo propuso ejemplos que ya viste. Cambia el contexto, el modo o la gramática y pide otros.');
    s.ex.unshift({t: Date.now(), list});
    s.ex = s.ex.slice(0, 6);
    remember(M, key, list, used); saveM();
    commitSession(false);
    if (CUR === s) renderExamples();
    setTimeout(precalentar, 300);                              // lista la próxima traducción con contexto
  } catch (e) {
    if (e.name === 'AbortError') return;
    extrasLoading = false;
    if (withExtras && CUR === s) renderResult(s.result);
    renderExError(friendlyError(e));
  } finally { if (ctl === exCtl) exCtl = null; }
}
function cardHTML(e, id, terms, old, delay) {
  return `<article class="card${old ? ' old' : ''}" style="animation-delay:${delay}ms">
    <div class="chips"><span class="chip c-ctx">${esc(e.contexto)}</span><span class="chip c-mode">${esc(e.modo)}</span><span class="chip c-gram">${esc(e.gramatica)}</span></div>
    <div class="line en"><p>${hl(e.ingles, terms)}</p><button class="round" data-say="${id}" data-l="en" title="Escuchar en inglés" aria-label="Escuchar en inglés" aria-pressed="false">${icon('spk')}</button></div>
    <div class="line es"><p>${hl(e.espanol)}</p><button class="round" data-say="${id}" data-l="es" title="Escuchar en español" aria-label="Escuchar en español" aria-pressed="false">${icon('spk')}</button></div>
    ${e.por_que ? `<p class="why">${esc(e.por_que)}</p>` : ''}
  </article>`;
}
function batchesHTML(oldOnly = false) {
  const ex = CUR?.ex || [], terms = CUR?.result?.terminos_clave || [];
  return ex.map((b, bi) => {
    const old = oldOnly || bi > 0;
    return (old ? `<div class="batch">Ejemplos anteriores · ${timeAgo(b.t)}</div>` : '') + b.list.map((e, i) => cardHTML(e, `${bi}-${i}`, terms, old, old ? 0 : i * 70)).join('');
  }).join('');
}
// Tarjetas de muestra (sin texto real) para que la caja de ejemplos no se vea vacía antes de traducir.
const DEMO = [[92, 64, 80, 52], [78, 88, 60, 70], [85, 58, 74, 46], [70, 90, 66, 58], [88, 62, 84, 40], [76, 80, 58, 64]].map(([a, b, c, d]) =>
  `<div class="muestra"><div class="chips"><span class="chip c-ctx">Contexto</span><span class="chip c-mode">Modo</span><span class="chip c-gram">Gramática</span></div><i class="bar" style="width:${a}%"></i><i class="bar" style="width:${b}%"></i><i class="bar es" style="width:${c}%"></i><i class="bar why" style="width:${d}%"></i></div>`).join('');
function renderExamples() {
  const vacia = !CUR?.ex?.length && !CUR?.result;
  E.cards.classList.toggle('vacia', vacia);
  if (!CUR?.ex?.length) {
    if (vacia) E.cards.innerHTML = `<div class="ghost">Traduce algo y aquí verás cómo usarlo en la vida real: en el trabajo, de viaje, con amigos… <span class="chip c-ctx">Contexto</span><span class="chip c-mode">Modo</span><span class="chip c-gram">Gramática</span></div><div class="muestras" aria-hidden="true"><div>${DEMO}</div></div>`;
    else if (exCtl && !exCtl.signal.aborted) return;           // ya se están creando: queda lo que dice «Creando ejemplos…»
    else E.cards.innerHTML = enCola.ex ? `<p class="sr-only" role="status">Enseguida, ejemplos de uso de tu frase.</p>` + exSkel(+P.nEj || DEF.nEj)
      : `<div class="ghost">Ejemplos de uso de tu frase en la vida real. <button class="pill" data-act="ex-retry">Crear ejemplos</button></div>`;
  } else E.cards.innerHTML = batchesHTML();
  updateExSub();
}
function updateExSub() {
  const m = CUR?.key && M.items[CUR.key];
  E.exSub.textContent = m?.n ? `Llevas ${m.n} ejemplos de esta expresión; cada tanda evita repetir los anteriores.` : 'Cada vez que traduces, ejemplos nuevos en distinto contexto, modo y gramática.';
}
function renderExLoading(n) {
  exParcial = [];
  E.cards.classList.remove('vacia');
  E.cards.innerHTML = `<p class="sr-only" id="exLoad" role="status"><span id="exLoadTx">Creando ejemplos…</span></p>` + exSkel(n) + batchesHTML(true);
}
// Mientras la IA escribe, cada ejemplo completo aparece en lugar de un esqueleto (sin esperar a los demás).
let exParcial = [];
function exProgress(t, n) {
  const k = countExamples(t); const el = E.exLoadTx; if (el && k) el.textContent = `Creando ejemplos… ${Math.min(k, n)} de ${n}`;
  const listos = normExamples({ejemplos: objetosParciales(t, 'ejemplos')}).slice(0, n);
  if (listos.length <= exParcial.length) return;
  const terms = CUR?.result?.terminos_clave || [];
  for (let i = exParcial.length; i < listos.length; i++) {
    const sk = E.cards.querySelector('.card.skel');
    if (!sk) break;
    sk.outerHTML = cardHTML(listos[i], 'p-' + i, terms, false, 0);
  }
  exParcial = listos;
}
function renderExError(e) {
  E.cards.classList.remove('vacia');
  E.cards.innerHTML = `<div class="ghost" style="flex-direction:column;align-items:flex-start"><div class="err">${esc(e.message)}</div><div class="acts"><button class="pill" data-act="ex-retry">Reintentar</button>${e.kind === 'ajustes' ? '<button class="pill" data-act="ajustes">Abrir ajustes</button>' : ''}</div></div>` + batchesHTML(true);
}

// ---------- panel de resultado ----------
function showEmpty() {
  E.kindChip.hidden = true; E.outFoot.hidden = true; E.detChip.hidden = true;
  E.outBody.innerHTML = `<div class="empty"><b>La traducción aparecerá aquí</b>Escribe o dicta tu texto, o suelta una imagen en la ventana.<div class="keys"><span><kbd>Ctrl</kbd> + <kbd>Enter</kbd> traducir</span><span><kbd>Ctrl</kbd> + <kbd>V</kbd> pegar imagen</span></div></div>`;
}
function showLive(v) {
  E.outFoot.hidden = true;
  E.outBody.innerHTML = v ? `<p class="trans${v.length > 160 ? ' long' : ''}">${esc(v)}<span class="caret"></span></p>` : `<div class="shimmer"><i style="width:72%"></i><i style="width:88%"></i><i style="width:46%"></i></div>`;
}
function showSetup(error = '') {
  E.outFoot.hidden = true;
  if (P.prov === 'claude') {
    E.outBody.innerHTML = `<div class="empty"><b>Configura el motor de IA</b>Para traducir con Claude, guarda tu clave de API.<div class="keys"><button class="primary" data-act="ajustes">Configurar</button></div></div>`;
    return;
  }
  // Lo más fácil: pegar aquí mismo la clave de Ollama (sin instalar ni descargar nada)
  const nube = P.prov === 'nube';
  const msg = nube ? 'Pega tu clave de Ollama y listo: la IA corre en la nube, sin descargar modelos.'
    : (OL.ok ? 'Falta descargar el modelo de IA gratuito (unos 3 GB).' : 'Abre o instala Ollama para traducir gratis en tu PC.') + ' O, sin descargar nada, pega tu clave de Ollama:';
  E.outBody.innerHTML = `<div class="empty setup"><b>${nube ? 'Usa tu clave de Ollama' : 'Configura el motor de IA'}</b>${esc(msg)}
    <form class="quick" data-quick><input class="field" type="password" name="clave" placeholder="Pega aquí tu clave de ollama.com" autocomplete="off" spellcheck="false" aria-label="Clave de API de Ollama"><button class="primary" type="submit">Usar</button></form>
    ${error ? `<p class="quick-err" role="alert">${esc(error)}</p>` : ''}
    <div class="keys"><button class="link" type="button" data-act="nube-crear">¿No tienes clave? Créala en ollama.com</button><button class="pill" type="button" data-act="ajustes">${nube ? 'Otras opciones' : 'Configurar'}</button></div></div>`;
}
function showError(e) {
  E.outFoot.hidden = true;
  E.outBody.innerHTML = `<div class="err">${esc(e.message)}</div><div class="acts"><button class="pill" data-act="reintentar">Reintentar</button>${e.kind === 'ajustes' ? '<button class="pill" data-act="ajustes">Abrir ajustes</button>' : ''}</div>`;
}
// La mejora trabaja callada: solo se nota cuando cambió la de Edge (con la opción de volver a ella).
function revHTML(r) {
  const v = r.revision;
  if (!v || v.error || v.ok || !v.correccion) return '';
  if (v.aplicada) return `<p class="rev ok"><svg class="i"><use href="#i-check"/></svg><span>Ajustada al contexto por la IA${P.prov === 'nube' ? ' en la nube' : ' de tu PC'}.</span><button class="link" data-act="rev-edge">Ver la de Edge</button></p>`;
  const prob = Array.isArray(v.problemas) ? v.problemas : [];          // las guardadas con la 1.3 traen el porqué
  return `<div class="rev fix" role="status"><b>${prob.length ? 'La IA encontró posibles errores' : 'La IA la traduce así, según el contexto:'}</b>
    ${prob.length ? `<ul>${prob.map(p => `<li><span class="chip">${esc(p.tipo)}</span> ${esc(p.detalle)}</li>`).join('')}</ul>` : ''}
    <p class="rev-corr">${esc(v.correccion)}</p>
    <div class="acts"><button class="pill" data-act="rev-usar">Usar esta</button></div></div>`;
}
function renderResult(r) {
  if (!r?.traduccion) { showEmpty(); return; }
  const long = r.traduccion.length > 160;
  // Sin líneas de estado («al instante con Edge», «revisando», «buscando matices»): todo sigue
  // pasando igual de rápido por detrás y lo nuevo aparece solo cuando llega.
  E.outBody.innerHTML = `<p class="trans${long ? ' long' : ''}">${esc(r.traduccion)}</p>
    ${r.motor === 'edge' ? revHTML(r) : ''}
    ${r.pronunciacion ? `<p class="pron">${esc(r.pronunciacion)}</p>` : ''}
    ${r.alternativas.length ? `<div class="alts">${r.alternativas.map((a, i) => `<button class="alt" data-alt="${i}" title="Escuchar"><b>${esc(a.texto)}</b>${a.matiz ? `<span>${esc(a.matiz)}</span>` : ''}</button>`).join('')}</div>` : ''}
    ${r.notas.length ? `<ul class="notes">${r.notas.map(n => `<li>${esc(n)}</li>`).join('')}</ul>` : ''}`;
  const kind = [r.tipo, r.registro].filter(Boolean).join(' · ');
  E.kindChip.hidden = !kind; E.kindChip.textContent = kind;
  E.outFoot.hidden = false;
  E.iaBtn.hidden = r.motor !== 'edge';                         // comparar con Ollama, sin estorbar
  E.iaBtn.title = `Traducir otra vez con la IA (${P.prov === 'nube' ? nubeModelo() : P.olMain}) en vez del traductor de Edge`;
  updateLangUI();
}

// ---------- idiomas ----------
function effSrc() {
  if (P.dir !== 'auto') return P.dir.slice(0, 2);
  const o = CUR?.result?.idioma_origen;
  if (o === 'es' || o === 'en') return o;
  return guessLang(E.src.value);
}
function updateLangUI() {
  const s = effSrc(), detected = P.dir === 'auto' && (CUR?.result?.idioma_origen === 'es' || CUR?.result?.idioma_origen === 'en');
  E.srcLangTx.textContent = P.dir === 'auto' ? (detected ? `${LANG[s]} · detectado` : 'Detectar idioma') : LANG[s];
  E.tgtLangTx.textContent = s ? LANG[other(s)] : 'Inglés';
  E.tgtTag.textContent = s ? 'Traducción al ' + LANG[other(s)].toLowerCase() : 'Traducción';
  E.dictLang.textContent = (P.dir === 'auto' ? P.dictLang : P.dir.slice(0, 2)).toUpperCase();
  E.detChip.hidden = !detected; if (detected) E.detChip.textContent = LANG[s] + ' detectado';
}
function openLangMenu(which, btn) {
  const s = effSrc();
  const opts = which === 'src' ? [['auto', 'Detectar idioma'], ['es', 'Español'], ['en', 'Inglés']] : [['es', 'Español'], ['en', 'Inglés']];
  const cur = which === 'src' ? (P.dir === 'auto' ? 'auto' : P.dir.slice(0, 2)) : (s ? other(s) : 'en');
  E.langMenu.innerHTML = opts.map(([v, l]) => `<button role="menuitemradio" aria-checked="${v === cur}" data-v="${v}">${l}</button>`).join('');
  E.langMenu.dataset.which = which;
  const tb = E.langMenu.parentElement.getBoundingClientRect(), b = btn.getBoundingClientRect();
  E.langMenu.style.left = Math.max(0, Math.min(b.left - tb.left, tb.width - 214)) + 'px';
  E.langMenu.hidden = false;
  E.langMenu.querySelector('[aria-checked="true"]')?.focus();
}
function swapLangs() {
  const s = effSrc() || 'es', t = other(s);
  P.dir = `${t}-${s}`; saveP();
  const tr = CUR?.result?.traduccion;
  if (tr) { E.src.value = tr; clearImageChip(); if (CUR) CUR.img = null; syncInputUI(); translate({force: true}); }
  else updateLangUI();
}

// ---------- sesiones (panel izquierdo) ----------
function commitSession(bump = true) {
  if (!CUR) return;
  CUR.t1 = Date.now();
  CUR.title = (CUR.img ? 'Imagen · ' : '') + (clip(String(CUR.text || '').replace(/\s+/g, ' ').trim(), 80) || 'Sin texto');
  const i = SESS.indexOf(CUR);
  if (i === -1) SESS.unshift(CUR); else if (bump && i > 0) { SESS.splice(i, 1); SESS.unshift(CUR); }
  if (SESS.length > SESS_MAX) aPapelera(SESS.slice(SESS_MAX));    // las más viejas pasan a la papelera, no se pierden
  saveSess(CUR);
  if (i === -1 || bump) renderList();     // guardar ejemplos o «básico y avanzado» no cambia la lista
}
function newSession() {
  cancelAI(); clearTimeout(typeTimer); Dict.stop(); TTS.stop();
  setBusy(false); extrasLoading = false;
  CUR = null; lastSig = ''; hideCorr();
  E.src.value = ''; clearImageChip(); syncInputUI();
  showEmpty(); renderExamples(); renderNiveles(); renderList(); updateLangUI();
  if (narrow()) setSide(false);
  E.src.focus();
}
function openSession(id) {
  const s = SESS.find(x => x.id === id); if (!s) return;
  cancelAI(); clearTimeout(typeTimer); TTS.stop(); Dict.stop(); setBusy(false); extrasLoading = false;
  if (s.result?._extras && !s.ex?.length) delete s.result._extras;
  CUR = s; lastSig = sigFor(s.text, P); hideCorr();
  E.src.value = s.text || ''; syncInputUI();
  if (s.img) showImageChip(s.img, 'Texto leído de la imagen'); else clearImageChip();
  renderResult(s.result); renderExamples(); renderList(); updateLangUI();
  loadNiveles();                                          // lo guardado se muestra; si falta, se pide
  if (narrow()) setSide(false);
}
function deleteSession(id) {
  const s = SESS.find(x => x.id === id); if (!s) return;
  aPapelera([s]);
  toast('Movida a la papelera', {action: 'Deshacer', fn: () => restaurar([s])});
}

// ---------- papelera ----------
// Lo que borras no se pierde: queda en la papelera (con la fecha en que la borraste) hasta que la
// vacíes o borres para siempre las seleccionadas, las de una fecha o las que tienen una palabra.
function aPapelera(lista) {
  const l = lista.filter(s => SESS.includes(s));
  if (!l.length) return [];
  const t = Date.now();
  for (const s of l) { SESS.splice(SESS.indexOf(s), 1); s.borrada = t; PAP.unshift(s); saveSess(s); }
  if (l.includes(CUR)) newSession();
  podarPapelera(); renderList(); pintarPap();
  return l;
}
function restaurar(lista) {
  const l = lista.filter(s => PAP.includes(s));
  for (const s of l) { PAP.splice(PAP.indexOf(s), 1); delete s.borrada; SESS.push(s); saveSess(s); }
  SESS.sort((a, b) => fechaDe(b) - fechaDe(a));
  renderList(); pintarPap();
  return l;
}
function borrarParaSiempre(lista) {
  const ids = new Set(lista.map(s => s.id));
  PAP = PAP.filter(s => !ids.has(s.id));
  for (const id of ids) Pap.sel.delete(id);
  dropMany([...ids]); pintarPap();
  return ids.size;
}
function podarPapelera() {            // pasado el tope, se borran para siempre las que se borraron hace más tiempo
  const ids = new Set(limitePapelera(PAP, PAP_MAX));
  if (!ids.size) return;
  PAP = PAP.filter(s => !ids.has(s.id)); dropMany([...ids]);
}
const Pap = {sel: new Set()};
const tituloDe = s => s.title || clip(String(s.text || '').replace(/\s+/g, ' ').trim(), 80) || 'Sin texto';
const papFiltro = () => ({q: E.papQ.value, fecha: {tipo: E.papFecha.value, desde: E.papDesde.value, hasta: E.papHasta.value}});
const papVisibles = (f = papFiltro()) => filtrarPapelera(PAP, f).sort((a, b) => (b.borrada || 0) - (a.borrada || 0));
const borradaTx = t => { if (!t) return ''; const x = timeAgo(t); return x.startsWith('hace') ? 'borrada ' + x : 'borrada el ' + x; };
const fechaCorta = t => t ? new Date(t).toLocaleDateString('es-MX', {day: 'numeric', month: 'short', ...(new Date(t).getFullYear() !== new Date().getFullYear() ? {year: 'numeric'} : {})}) : '';
function pintarPap() {
  E.papN.textContent = String(PAP.length); E.papN.hidden = !PAP.length;
  E.papBtn.title = PAP.length ? `Papelera · ${PAP.length}` : 'Papelera';
  if (E.papDlg.open) renderPap();
}
function openPap() {
  if (E.setDlg.open) E.setDlg.close();
  Pap.sel.clear(); E.papQ.value = ''; E.papFecha.value = ''; E.papDesde.value = ''; E.papHasta.value = '';
  renderPap();
  if (!E.papDlg.open) E.papDlg.showModal();
}
function renderPap() {
  const f = papFiltro(), vis = papVisibles(f), ids = new Set(vis.map(s => s.id));
  E.papRango.hidden = f.fecha.tipo !== 'rango';
  for (const id of [...Pap.sel]) if (!ids.has(id)) Pap.sel.delete(id);     // lo elegido siempre está a la vista
  E.papList.innerHTML = vis.length ? vis.map(s => `<label class="pap-item"><input type="checkbox" data-pap="${esc(s.id)}"${Pap.sel.has(s.id) ? ' checked' : ''}>`
    + `<span class="tx"><b>${s.img ? '<svg class="i s"><use href="#i-img"/></svg>' : ''}${esc(tituloDe(s))}</b>${s.result?.traduccion ? `<small>${esc(clip(s.result.traduccion.replace(/\s+/g, ' '), 110))}</small>` : ''}</span>`
    + `<span class="when">${esc(fechaCorta(fechaDe(s)))}<small>${esc(borradaTx(s.borrada))}</small></span></label>`).join('')
    : `<p class="none">${PAP.length ? 'Ninguna coincide con la búsqueda.' : 'La papelera está vacía. Lo que borres queda aquí hasta que lo borres para siempre.'}</p>`;
  pintarSel(vis, f);
}
function pintarSel(vis = papVisibles(), f = papFiltro()) {
  const n = Pap.sel.size, todas = vis.length > 0 && vis.every(s => Pap.sel.has(s.id));
  E.papTodas.checked = todas; E.papTodas.indeterminate = n > 0 && !todas; E.papTodas.disabled = !vis.length;
  E.papSelTx.textContent = n ? `${n} seleccionada${n === 1 ? '' : 's'}` : 'Seleccionar todas';
  E.papRest.disabled = E.papDel.disabled = !n;
  if (!armado(E.papRest)) E.papRest.textContent = n > 1 ? `Restaurar ${n}` : 'Restaurar';
  if (!armado(E.papDel)) E.papDel.textContent = n > 1 ? `Borrar ${n} para siempre` : 'Borrar para siempre';
  const hf = hayFiltro(f);
  E.papFiltro.hidden = !hf || !vis.length;
  if (!armado(E.papFiltro)) E.papFiltro.textContent = etiquetaFiltro(vis.length, f);
  E.papVaciar.disabled = !PAP.length;
  if (!armado(E.papVaciar)) E.papVaciar.textContent = 'Vaciar la papelera';
  E.papCount.textContent = !PAP.length ? '' : hf ? `${vis.length} de ${PAP.length}` : PAP.length === 1 ? '1 traducción' : `${PAP.length} traducciones`;
}
// Botones que borran para siempre: el primer clic pregunta y el segundo (antes de 4 s) borra.
const armado = b => !!b.dataset.armado && Date.now() - +b.dataset.armado < 4000;
function armar(b, txt, fn, reset = () => { if (E.papDlg.open) pintarSel(); }) {
  if (armado(b)) { delete b.dataset.armado; b.classList.remove('armado'); fn(); return; }
  b.dataset.armado = String(Date.now()); b.textContent = txt; b.classList.add('armado');
  setTimeout(() => { if (b.dataset.armado && !armado(b)) { delete b.dataset.armado; b.classList.remove('armado'); reset(); } }, 4100);
}
const cuantas = n => n === 1 ? '1 traducción' : `${n} traducciones`;

function renderList() {
  const q = E.q.value.trim();
  const items = SESS.filter(s => coincide(s, q));
  if (!items.length) { E.list.innerHTML = `<p class="none">${q ? 'Sin resultados' : 'Aquí aparecerán tus traducciones. Usa “Nueva traducción” para empezar otra.'}</p>`; return; }
  let html = '', g = '';
  for (const s of items) {
    const gg = groupOf(s.t1 || s.t0);
    if (gg !== g) { g = gg; html += `<div class="group">${g}</div>`; }
    const r = s.result, d = r && (r.idioma_origen === 'es' || r.idioma_origen === 'en') ? `${r.idioma_origen.toUpperCase()}→${(r.idioma_destino || other(r.idioma_origen)).toUpperCase()}` : '';
    html += `<div class="item${s === CUR ? ' cur' : ''}"><button class="open" data-open="${esc(s.id)}" title="${esc(tituloDe(s))}">${s.img ? '<svg class="i s"><use href="#i-img"/></svg>' : ''}<span class="tx">${esc(tituloDe(s))}</span>${d ? `<span class="dir">${d}</span>` : ''}</button><button class="del" data-del="${esc(s.id)}" title="Eliminar" aria-label="Eliminar esta traducción">${icon('trash')}</button></div>`;
  }
  E.list.innerHTML = html;
}
function setSide(open) {
  if (narrow()) { E.app.classList.toggle('drawer', open); return; }
  E.app.classList.toggle('collapsed', !open);
  P.side = open ? 'open' : 'closed'; saveP();
  sideLabel(open);
}
function sideLabel(open) {
  E.sideToggle.title = open ? 'Plegar el panel (Ctrl + B)' : 'Abrir el panel (Ctrl + B)';
  E.sideToggle.setAttribute('aria-label', open ? 'Plegar el panel' : 'Abrir el panel');
  E.sideToggle.setAttribute('aria-expanded', String(open));
}

// ---------- entrada de texto ----------
function autosize() { const t = E.src; t.style.height = 'auto'; t.style.height = Math.min(Math.max(t.scrollHeight, 190), Math.max(260, innerHeight * 0.55)) + 'px'; }
function syncInputUI() { E.count.textContent = `${E.src.value.length} / 5000`; autosize(); updateLangUI(); }
function onTextChanged() {
  hideCorr();
  syncInputUI();
  if (!E.src.value.trim()) {
    cancelAI(); clearTimeout(typeTimer); setBusy(false); lastSig = ''; extrasLoading = false;
    if (CUR) { CUR = null; renderList(); }
    clearImageChip(); showEmpty(); renderExamples(); renderNiveles(); updateLangUI();
    return;
  }
  if (P.auto) scheduleTranslate();
}

// ---------- imágenes ----------
function showImageChip(url, info) { E.imgChip.hidden = false; E.imgThumb.src = url; E.imgInfo.textContent = info; }
function clearImageChip() { E.imgChip.hidden = true; E.imgThumb.removeAttribute('src'); }
async function prepImage(file, max = 1568, q = 0.9) {
  const url = URL.createObjectURL(file);
  try {
    const img = await new Promise((res, rej) => { const im = new Image(); im.onload = () => res(im); im.onerror = rej; im.src = url; });
    const k = Math.min(1, max / Math.max(img.naturalWidth, img.naturalHeight));
    const W = Math.max(1, Math.round(img.naturalWidth * k)), H = Math.max(1, Math.round(img.naturalHeight * k));
    const c = document.createElement('canvas'); c.width = W; c.height = H;
    const g = c.getContext('2d'); g.fillStyle = '#fff'; g.fillRect(0, 0, W, H); g.drawImage(img, 0, 0, W, H);
    const dataUrl = c.toDataURL('image/jpeg', q);
    return {dataUrl, b64: dataUrl.split(',')[1], mime: 'image/jpeg'};
  } finally { URL.revokeObjectURL(url); }
}
async function thumb(dataUrl) {
  const img = await new Promise((res, rej) => { const im = new Image(); im.onload = () => res(im); im.onerror = rej; im.src = dataUrl; });
  const k = Math.min(1, 160 / Math.max(img.naturalWidth, img.naturalHeight)), c = document.createElement('canvas');
  c.width = Math.round(img.naturalWidth * k); c.height = Math.round(img.naturalHeight * k);
  c.getContext('2d').drawImage(img, 0, 0, c.width, c.height);
  return c.toDataURL('image/jpeg', .72);
}
// ---------- traductor de Edge: al instante y en tu PC ----------
// Edge trae un traductor hecho solo para traducir (Translator API), con modelos que corren en el
// equipo y, ya descargados, sin internet. En el modo gratis hace la traducción; Ollama sigue con los
// ejemplos, «básico y avanzado» y los matices. Si no está, se está descargando o falla, traduce
// Ollama como antes.
const EdgeTr = {
  inst: {}, estado: {}, prog: null, error: '',
  hay() { return typeof self.Translator?.availability === 'function' && typeof self.Translator?.create === 'function'; },
  async disp(from, to) {
    if (!this.hay()) return 'unavailable';
    const k = from + '>' + to;
    if (this.estado[k] === 'available') return 'available';
    try { this.estado[k] = await self.Translator.availability({sourceLanguage: from, targetLanguage: to}); }
    catch { this.estado[k] = 'unavailable'; }
    return this.estado[k];
  },
  crear(from, to) {
    const k = from + '>' + to;
    return this.inst[k] ??= self.Translator.create({sourceLanguage: from, targetLanguage: to,
      monitor: m => m.addEventListener('downloadprogress', e => { this.prog = Math.max(0, Math.min(1, +e.loaded || 0)); renderEdgeTr(); })})
      .then(t => { this.estado[k] = 'available'; this.prog = null; this.error = ''; renderEdgeTr(); return t; })
      .catch(e => { delete this.inst[k]; this.prog = null; this.error = e?.message || String(e); renderEdgeTr(); throw e; });
  },
  async traducir(text, from, to, signal) {
    const tr = await this.crear(from, to);
    let out = '';
    for (const p of partirLineas(text)) {
      if (p.sep !== undefined) { out += p.sep; continue; }
      const m = p.texto.match(/^(\s*)([\s\S]*?)(\s*)$/);
      out += m[2] ? m[1] + await tr.translate(m[2], {signal}) + m[3] : p.texto;
      if (signal?.aborted) throw new DOMException('Cancelado', 'AbortError');
    }
    return out;
  },
  // Edge solo descarga si la persona lo pidió (un clic o una tecla): por eso se llama desde ahí.
  async descargar() {
    for (const [a, b] of [['es', 'en'], ['en', 'es']]) if (await this.disp(a, b) !== 'available') this.crear(a, b).catch(() => {});
    renderEdgeTr();
  },
};
async function edgeTranslate(text, signal) {
  if (!EdgeTr.hay()) return null;
  const from = P.dir === 'es-en' ? 'es' : P.dir === 'en-es' ? 'en' : detectarIdioma(text);
  if (!from) return null;                                      // idioma dudoso: decide la IA
  const to = other(from), av = await EdgeTr.disp(from, to);
  if (av !== 'available') {
    if (av === 'downloadable' && navigator.userActivation?.isActive) EdgeTr.descargar();   // la próxima ya sale al instante
    return null;
  }
  try {
    const out = await EdgeTr.traducir(text, from, to, signal);
    if (!out.trim()) return null;
    const r = normResult({idioma_origen: from, idioma_destino: to, traduccion: out, motor: 'edge'});
    r._extras = true;
    return r;
  } catch (e) {
    if (e.name === 'AbortError') throw e;
    return null;
  }
}
function renderEdgeTr() {
  if (!E.edgeSt) return;
  const pares = [EdgeTr.estado['es>en'], EdgeTr.estado['en>es']];
  let dot = 'warn', tx, puede = false;
  if (!P.edgeTr) { dot = ''; tx = 'Apagado: traduce Ollama, con la variante de español que elegiste.'; }
  else if (!EdgeTr.hay()) { dot = ''; tx = 'Tu Edge no trae su traductor integrado: traduce Ollama.'; }
  else if (EdgeTr.prog !== null) tx = `Edge está descargando su traductor de español ⇄ inglés… ${Math.round(EdgeTr.prog * 100)} %`;
  else if (pares.every(v => v === 'available')) { dot = 'ok'; tx = 'Listo: traduce al instante en tu PC, también sin internet.'; }
  else if (pares.includes('downloadable')) { tx = 'La primera vez Edge descarga su traductor de español ⇄ inglés (se necesita internet una vez).'; puede = true; }
  else if (pares.includes('downloading')) tx = 'Edge está descargando su traductor de español ⇄ inglés…';
  else if (pares.every(v => v === 'unavailable')) { dot = ''; tx = 'Tu Edge no puede traducir español ⇄ inglés en este equipo: traduce Ollama.'; }
  else tx = 'Revisando el traductor de Edge…';
  if (EdgeTr.error && P.edgeTr && EdgeTr.prog === null && !pares.every(v => v === 'available')) { tx = 'No se pudo descargar el traductor de Edge: mientras tanto traduce Ollama. Si no empieza, cierra y vuelve a abrir el Traductor.'; puede = EdgeTr.hay(); }
  E.edgeDot.className = 'dot' + (dot ? ' ' + dot : ''); E.edgeSt.textContent = tx;
  E.edgeGet.hidden = !puede;
  E.edgeBarBox.hidden = EdgeTr.prog === null; E.edgeBar.style.width = Math.round((EdgeTr.prog || 0) * 100) + '%';
  updateEngineUI();
}
async function checkEdgeTr() {
  if (EdgeTr.hay()) await Promise.all([EdgeTr.disp('es', 'en'), EdgeTr.disp('en', 'es')]);
  renderEdgeTr();
}

// ---------- texto de imágenes con el lector de Windows ----------
const OCR = {no: false};                                       // este equipo no tiene el lector: no se vuelve a pedir
async function leerConWindows(file, signal) {
  try {
    const im = await prepImage(file, 2400, 0.92);              // más grande que para la IA: la letra chica se lee mejor
    const blob = new Blob([Uint8Array.from(atob(im.b64), c => c.charCodeAt(0))], {type: im.mime});   // sin fetch(data:): lo impide la CSP
    const lang = P.dir === 'es-en' ? 'es' : P.dir === 'en-es' ? 'en' : '';
    const d = await api('/api/ocr' + (lang ? '?idioma=' + lang : ''), {method: 'POST', body: blob, signal});
    const texto = ocrParrafos(d?.lineas);
    return texto.replace(/\s/g, '').length >= 2 ? texto : '';
  } catch (e) {
    if (e.status === 501) OCR.no = true;
    return '';
  }
}

async function translateImage(file) {
  if (!file || !/^image\//.test(file.type)) { toast('Ese archivo no es una imagen.'); return; }
  if (!ready() && P.prov === 'local') await olRefresh();
  if (!ready()) { showSetup(); if (P.prov === 'claude') openSettings(); return; }
  newSession();
  let im;
  try { im = await prepImage(file); } catch { toast('No pude abrir esa imagen.'); return; }
  CUR = {id: uid(), t0: Date.now(), t1: Date.now(), text: '', result: null, ex: [], img: await thumb(im.dataUrl).catch(() => null), key: ''};
  const s = CUR;
  showImageChip(im.dataUrl, 'Leyendo el texto…');
  const ctl = trCtl = new AbortController();
  // Modo gratis: primero el lector de texto de Windows (un instante). Si encuentra texto, se traduce
  // como texto; si no (una foto, letra a mano), Ollama mira la imagen como antes.
  if (viaOllama(P) && P.ocrWin && !OCR.no) {
    setBusy(true, 'Leyendo el texto con Windows…'); showLive('');
    const leido = await leerConWindows(file, ctl.signal);
    if (ctl !== trCtl || CUR !== s) return;
    if (leido) {
      setBusy(false);
      E.src.value = leido; syncInputUI();
      E.imgInfo.textContent = 'Texto leído con Windows';
      await translate({force: true});
      return;
    }
  }
  setBusy(true, P.prov === 'local' ? 'Leyendo la imagen en tu PC…' : 'Leyendo la imagen…');
  showLive('');
  try {
    const out = await askJSON({system: sysImg(P), user: dirInstr(P.dir, 'el texto de la imagen') + ' Transcribe y traduce el texto de esta imagen.', images: [im], schema: S_IMG, maxTokens: 4096, temp: 0.1, signal: ctl.signal, onText: t => {
      const d = partialField(t, 'texto_detectado'); if (d && CUR === s) { E.src.value = d; syncInputUI(); }
      const v = partialField(t, 'traduccion'); if (v) showLive(v);
    }});
    if (ctl !== trCtl) return;
    const r = normResult(out);
    if (!str(out.texto_detectado) && !r.traduccion) {
      E.imgInfo.textContent = 'No encontré texto en esta imagen';
      E.outBody.innerHTML = `<div class="empty"><b>No hay texto que traducir</b>${esc(r.notas[0] || 'Prueba con otra imagen en la que se lea el texto.')}</div>`;
      return;
    }
    E.src.value = str(out.texto_detectado); syncInputUI();
    s.text = E.src.value.trim(); s.result = r; s.key = termKey(s.text); s.dir = P.dir;
    lastSig = sigFor(s.text, P);
    commitSession();
    E.imgInfo.textContent = 'Texto leído de la imagen';
    renderResult(r); afterResult();
  } catch (e) {
    if (e.name === 'AbortError') return;
    E.imgInfo.textContent = 'No se pudo leer';
    showError(friendlyError(e));
  } finally { if (ctl === trCtl) setBusy(false); }
}

// ---------- voz: escuchar ----------
const TTS = {
  voices: [], sid: 0, btn: null,
  init() {
    if (!('speechSynthesis' in window)) { E.spkSrc.hidden = E.spkOut.hidden = E.slowOut.hidden = true; return; }
    const load = () => { this.voices = speechSynthesis.getVoices(); fillVoices(); };
    load(); speechSynthesis.addEventListener?.('voiceschanged', load);
  },
  speak(text, lang, btn, rate = 1) {
    if (!('speechSynthesis' in window)) { toast('Este equipo no tiene lectura en voz alta.'); return; }
    const clean = plain(text).trim(); if (!clean) return;
    if (btn && this.btn === btn) { this.stop(); return; }
    this.stop();
    if (Dict.on) Dict.stop();
    const voice = pickVoice(this.voices, lang, P), id = ++this.sid;
    const chunks = splitChunks(clean);
    this.btn = btn || null; btn?.classList.add('on'); btn?.setAttribute('aria-pressed', 'true');
    chunks.forEach((c, i) => {
      const u = new SpeechSynthesisUtterance(c);
      if (voice) u.voice = voice;
      u.lang = voice?.lang || (lang === 'es' ? esSpeech(P) : 'en-US');
      u.rate = Math.max(.5, Math.min(1.6, rate * (+P.vel || 1)));
      if (i === chunks.length - 1) u.onend = u.onerror = () => { if (this.sid === id) this.done(); };
      speechSynthesis.speak(u);
    });
    if (!voice && !this.voices.length) toast('Si no escuchas nada, instala voces en Configuración de Windows → Hora e idioma → Voz.');
  },
  stop() { this.sid++; try { speechSynthesis.cancel(); } catch {} this.done(); },
  done() { this.btn?.classList.remove('on'); this.btn?.setAttribute('aria-pressed', 'false'); this.btn = null; }
};
function fillVoices() {
  for (const [id, lang] of [['vozEs', 'es'], ['vozEn', 'en']]) {
    const sel = E[id]; if (!sel) continue;
    const vs = TTS.voices.filter(v => (v.lang || '').toLowerCase().startsWith(lang)).sort((a, b) => voiceScore(b, lang, P) - voiceScore(a, lang, P));
    const auto = pickVoice(TTS.voices, lang, {...P, vozEs: '', vozEn: ''});
    sel.innerHTML = vs.length ? `<option value="">Automática${auto ? ' · ' + esc(auto.name.replace(/^Microsoft /, '')) : ''}</option>` + vs.map(v => `<option value="${esc(v.voiceURI)}"${P[id] === v.voiceURI ? ' selected' : ''}>${esc(v.name.replace(/^Microsoft /, ''))} · ${esc(v.lang)}</option>`).join('') : '<option value="">No hay voces instaladas para este idioma</option>';
  }
}

// ---------- voz: dictar ----------
const SR = window.SpeechRecognition || window.webkitSpeechRecognition;
// Permiso del micrófono para el Traductor (se mira sin preguntar nada). La primera vez Edge pregunta
// «127.0.0.1 quiere usar los micrófonos»: es el propio Traductor, y se explica en un aviso.
const Mic = {estado: '', avisado: false,
  async init() { try { const st = await navigator.permissions.query({name: 'microphone'}); this.estado = st.state; st.onchange = () => { this.estado = st.state; }; } catch {} }};
const Dict = {
  rec: null, on: false, base: '', err: null, t0: 0,
  lang() { const l = P.dir === 'auto' ? P.dictLang : P.dir.slice(0, 2); return l === 'en' ? (P.varEn === 'uk' ? 'en-GB' : 'en-US') : esSpeech(P); },
  toggle() { this.on ? this.stop() : this.start(); },
  start() {
    if (!SR) { winDictation(); return; }
    if (Mic.estado === 'denied') {
      const win = ST.plataforma === 'windows';
      toast('Bloqueaste el micrófono para el Traductor.' + (win ? ' Puedes dictar con el dictado de Windows.' : ''), win ? {action: 'Usar Win + H', fn: winDictation} : {});
      return;
    }
    if (Mic.estado === 'prompt' && !Mic.avisado) { Mic.avisado = true; toast('Edge te pedirá permiso para usar el micrófono: es el Traductor, para dictar. Elige «Permitir».', {ms: 8000}); }
    TTS.stop();
    let rec;
    try { rec = new SR(); } catch { winDictation(); return; }
    rec.lang = this.lang(); rec.continuous = true; rec.interimResults = true; rec.maxAlternatives = 1;
    const setBase = () => { const v = E.src.value; this.base = v && !/\s$/.test(v) ? v + ' ' : v; };
    setBase();
    rec.onresult = e => {
      let fin = '', mid = '';
      for (let i = 0; i < e.results.length; i++) { const x = e.results[i]; if (x.isFinal) fin += x[0].transcript; else mid += x[0].transcript; }
      E.src.value = (this.base + fin + mid).slice(0, 5000);
      onTextChanged();
    };
    rec.onerror = e => { this.err = e.error; dictError(e.error); };
    rec.onend = () => {
      if (this.rec !== rec) return;
      if (this.on && !this.err && Date.now() - this.t0 < 5 * 60e3) { setBase(); try { rec.start(); return; } catch {} }
      this.set(false);
    };
    this.rec = rec; this.err = null; this.t0 = Date.now();
    try { rec.start(); this.set(true); } catch { this.rec = null; winDictation(); }
  },
  stop() { const r = this.rec; if (!r && !this.on) return; this.set(false); try { r?.stop(); } catch {} },
  set(v) {
    this.on = v; if (!v) this.rec = null;
    E.micBtn.classList.toggle('live', v); E.micBtn.setAttribute('aria-pressed', String(v));
    E.listen.hidden = !v; E.listenTx.textContent = 'Escuchando · ' + (this.lang().startsWith('en') ? 'inglés' : 'español');
    if (!v && E.src.value.trim() && P.auto) scheduleTranslate(400);
  }
};
function dictError(code) {
  if (code === 'aborted') return;
  if (code === 'no-speech') { toast('No te escuché. Intenta de nuevo.'); return; }
  const win = ST.plataforma === 'windows';
  const msg = {'not-allowed': 'Permite el micrófono para dictar.', 'service-not-allowed': 'El dictado del navegador no está disponible aquí.', 'network': 'El dictado del navegador necesita internet.', 'audio-capture': 'No encontré un micrófono conectado.', 'language-not-supported': 'Ese idioma no está disponible para dictado.'}[code] || 'No se pudo usar el dictado.';
  toast(msg + (win ? ' Puedes usar el dictado de Windows.' : ''), win ? {action: 'Usar Win + H', fn: winDictation} : {});
}
async function winDictation() {
  E.src.focus();
  if (ST.plataforma !== 'windows') { toast('Tu sistema no tiene dictado disponible aquí.'); return; }
  try { await api('/api/dictado-windows', {method: 'POST'}); toast('Habla ahora: Windows escribirá en el cuadro de texto.'); }
  catch { toast('Presiona Win + H para dictar con Windows.'); }
}

// ---------- Ollama: estado y modelos ----------
let pulling = null, pullLabel = '', olPoll = null, olStarting = null, olOpening = false, olStartErr = '', olAutoTried = false;
let lastPull = null;     // {pref, name}: la última descarga pedida, para reintentar o detectarla si se hace a mano
let OLI = {puede: false, descargado: ''}, installing = null;   // instalador de Ollama (solo Windows)
let pullDiag = null;     // {problema, libre, carpeta}: lo último que salió mal, para «Copiar detalle»
async function olRefresh(paint = false) {
  try {
    const [v, t] = await Promise.all([api('/api/ollama/version', {headers: olHdr()}), api('/api/ollama/tags', {headers: olHdr()})]);
    OL = {ok: true, version: v?.version || '', models: (t?.models || []).map(m => ({name: m.name || m.model, size: m.size || 0}))};
  } catch { OL = {ok: false, version: '', models: []}; }
  const names = OL.models.map(m => m.name);
  if (OL.ok) olStartErr = '';
  if (OL.ok && !names.includes(P.olMain)) {
    // los modelos «cloud» corren en ollama.com y piden cuenta: no se eligen solos
    const mains = localMainModels(names), g = mains.find(n => /^gemma3:(4|12|27)b/.test(n)) || mains[0];
    if (g) { P.olMain = g; saveP(); }
  }
  if (OL.ok && !P.olTr && P.olTrSet !== true) { const tg = names.find(n => /^translategemma/.test(n)); if (tg) { P.olTr = tg; saveP(); } }
  // si la descarga se hizo por otro lado (PowerShell, la app de Ollama), se nota aquí
  if (OL.ok && lastPull && !pulling && names.includes(lastPull.name) && !E.pullErr.hidden) {
    const {pref, name} = lastPull;
    if (pref) { P[pref] = name; if (pref === 'olTr') P.olTrSet = true; saveP(); }
    hidePullErr(); lastPull = null; toast(`Modelo ${name} descargado y listo.`);
  }
  updateEngineUI();
  if (paint || E.setDlg.open) { renderOllamaCfg(); renderReady(); }
  return OL.ok;
}
function renderOllamaCfg() {
  const names = OL.models.map(m => m.name);
  E.olDot.className = 'dot ' + (OL.ok ? (names.includes(P.olMain) ? 'ok' : 'warn') : 'bad');
  E.olStatus.textContent = OL.ok ? `Ollama ${OL.version} conectado · ${names.length ? names.length + (names.length === 1 ? ' modelo descargado' : ' modelos descargados') : 'aún sin modelos'}`
    : olOpening ? 'Abriendo Ollama… puede tardar unos segundos.'
    : olStartErr ? olStartErr
    : (ST.ollamaInstalado ? 'Ollama está instalado pero no está abierto.' : 'Ollama no está instalado en esta PC.');
  // en Windows el Traductor instala Ollama; en otros sistemas se abre su página
  const inst = ST.plataforma === 'windows' && OLI.puede, need = !ST.ollamaInstalado || !!olStartErr;
  if (installing) E.olStatus.textContent = 'Instalando Ollama…';
  E.olStartHelp.hidden = OL.ok || !olStartErr || !ST.ollamaInstalado || !!installing;
  E.olSteps.hidden = !!ST.ollamaInstalado || !!installing;
  E.olStep1.innerHTML = inst ? 'Pulsa <b>Instalar Ollama</b>: el Traductor lo descarga de ollama.com y lo instala. Es gratis, de código abierto y no pide permisos de administrador.'
    : 'Descarga e instala <b>Ollama</b> desde ollama.com: es gratis y de código abierto. Al volver, el Traductor lo detecta solo.';
  E.olSetup.hidden = OL.ok; E.olModels.hidden = !OL.ok;
  E.olSetupBtns.hidden = !!installing;
  E.olInstall.hidden = !inst || !need;
  E.olInstall.textContent = ST.ollamaInstalado ? 'Instalar Ollama de nuevo' : OLI.descargado ? 'Instalar Ollama (ya está en Descargas)' : 'Instalar Ollama';
  E.olPick.hidden = !inst || !need;
  E.olGet.hidden = inst || !need;
  E.olGet.textContent = ST.ollamaInstalado ? 'Instalar Ollama de nuevo' : 'Descargar Ollama';
  E.olStart.hidden = !ST.ollamaInstalado; E.olStart.disabled = olOpening;
  E.olStart.className = ST.ollamaInstalado && !olStartErr ? 'primary' : 'pill';
  if (!OL.ok) return;
  E.olQuickRow.hidden = localMainModels(names).length > 0 || !!pulling || (!E.pullErr.hidden && lastPull?.name === 'gemma3:4b');
  const mains = [...new Set([...names.filter(n => !/translategemma|embed/i.test(n)), ...REC_MAIN.map(r => r.name)])];
  E.olMain.innerHTML = mains.map(n => { const rec = REC_MAIN.find(r => r.name === n), inst = !!instalado(n); return `<option value="${esc(n)}"${n === P.olMain ? ' selected' : ''}>${esc(n)}${inst ? (isCloudModel(n) ? ' · en la nube, pide cuenta' : ' · descargado') : ` · descargar (${rec?.size || ''})`}${rec ? ' · ' + rec.note : ''}</option>`; }).join('');
  const trs = [...new Set([...names.filter(n => /translategemma/i.test(n)), ...REC_TR.map(r => r.name)])];
  E.olTr.innerHTML = `<option value="">Ninguno: usar el modelo principal</option>` + trs.map(n => `<option value="${esc(n)}"${n === P.olTr ? ' selected' : ''}>${esc(n)}${instalado(n) ? ' · descargado' : ` · descargar (${REC_TR.find(r => r.name === n)?.size || ''})`}</option>`).join('');
  E.olTrNota.textContent = P.edgeTr && EdgeTr.hay ? 'Con el traductor de Edge encendido no se usa: solo traduce si lo apagas.' : '';
  renderOlConfirm(); renderOlList(); renderVel();
}
// Antes de descargar: qué es, cuánto pesa y si de verdad hace falta.
function renderOlConfirm() {
  const c = olConfirmar;
  E.olConfirm.hidden = !c || !!pulling;
  if (!c || pulling) return;
  const rec = [...REC_MAIN, ...REC_TR].find(r => r.name === c.name);
  const tg = /translategemma/i.test(c.name);
  const porque = tg ? `Es otro modelo, aparte de ${esc(P.olMain)}: una versión de Gemma entrenada solo para traducir. No viene dentro del que ya tienes.${P.edgeTr && EdgeTr.hay ? ' Con el traductor de Edge encendido no se usa.' : ''}`
    : esGrande(c.name) && Vel.cpu !== false ? 'En una PC sin tarjeta de video, un modelo de este tamaño va unas 3 veces más lento que gemma3:4b.' : '';
  E.olConfirm.innerHTML = `<p><b>¿Descargar ${esc(c.name)}?</b> Ocupa ${esc(rec?.size || 'varios GB')}.${porque ? ' ' + porque : ''}</p>
    <div class="row"><button class="primary" data-olbajar>Descargar</button><button class="pill" data-olno>Cancelar</button></div>`;
}
// Qué tan rápido va la IA en esta PC (medido) y, si va lenta con un modelo grande, qué conviene.
let psAt = 0;
async function revisarPs() {
  if (Date.now() - psAt < 15000 || !OL.ok) return;
  psAt = Date.now();
  try {
    const d = await api('/api/ollama/ps', {headers: olHdr()});
    const m = (d.models || []).find(x => mismoModelo(x.name || x.model, P.olMain));
    if (m && m.size) { const cpu = !m.size_vram; if (cpu !== Vel.cpu) { Vel.cpu = cpu; renderVel(); } }
  } catch {}
}
function renderVel() {
  if (!E.olVel) return;
  const m = P.olMain, v = Vel.porModelo[m];
  const donde = Vel.cpu === true ? ' · solo con el procesador (sin tarjeta de video)' : Vel.cpu === false ? ' · con la tarjeta de video' : '';
  E.olVel.hidden = !OL.ok || !instalado(m);
  if (E.olVel.hidden) return;
  if (!v) { E.olVel.innerHTML = `<p class="hint">Traduce algo y aquí verás qué tan rápido va ${esc(m)} en tu PC.</p>`; revisarPs(); return; }
  const seg = segundosTipicos(v);
  const lento = vaLento(v) && esGrande(m);
  E.olVel.innerHTML = `<p class="hint">Velocidad de ${esc(m)} en tu PC: <b>${String(v.tps).replace('.', ',')} palabras por segundo</b>${donde}.${seg ? ` Un pedido típico tarda unos ${seg} s.` : ''}</p>`
    + (lento ? `<div class="vel-rec"><p><b>Este modelo es grande para tu PC.</b> gemma3:4b va unas 3 veces más rápido y, con el traductor de Edge y la traducción con contexto, el resultado es muy parecido.</p>
      <div class="row"><button class="primary" data-olrapido>${instalado('gemma3:4b') ? 'Usar gemma3:4b' : 'Descargar gemma3:4b (≈3.3 GB) y usarlo'}</button><button class="pill" data-anube>O usar Ollama en la nube (con tu clave)</button></div></div>` : '');
  revisarPs();
}
// Los modelos que ocupan espacio en tu PC, con «Eliminar» (lo borra del disco, como «ollama rm»).
const olRm = {name: '', t: 0};
function renderOlList() {
  const inst = OL.models.filter(m => !isCloudModel(m.name));
  E.olList.hidden = !OL.ok || !inst.length;
  if (E.olList.hidden) return;
  const armadoRm = n => olRm.name === n && Date.now() - olRm.t < 4000;
  E.olList.innerHTML = `<p class="lab">Modelos en tu PC</p>` + inst.map(m => {
    const uso = m.name === P.olMain ? 'en uso: modelo principal' : m.name === P.olTr ? 'en uso: traductor especializado' : '';
    return `<div class="ol-mod"><span class="nm"><b>${esc(m.name)}</b><small>${[m.size ? fmtBytes(m.size) : '', uso].filter(Boolean).join(' · ')}</small></span>`
      + `<button class="pill${armadoRm(m.name) ? ' armado' : ''}" data-olrm="${esc(m.name)}">${armadoRm(m.name) ? (m.name === P.olMain ? 'Es el principal: clic otra vez para eliminar' : 'Clic otra vez para eliminar') : 'Eliminar'}</button></div>`;
  }).join('');
}
async function quitarModelo(name, b) {
  if (!(olRm.name === name && Date.now() - olRm.t < 4000)) {         // primer clic: pregunta
    olRm.name = name; olRm.t = Date.now(); renderOlList();
    setTimeout(() => { if (olRm.name === name && Date.now() - olRm.t >= 4000) { olRm.name = ''; renderOlList(); } }, 4100);
    return;
  }
  olRm.name = ''; b.disabled = true; b.textContent = 'Eliminando…';
  const m = OL.models.find(x => x.name === name);
  try {
    await api('/api/ollama/delete', {method: 'DELETE', body: {model: name}, headers: olHdr()});
    if (P.olTr === name) { P.olTr = ''; P.olTrSet = true; saveP(); }
    toast(`Eliminé ${name} de tu PC${m?.size ? ` y liberé ${fmtBytes(m.size)}` : ''}.`);
  } catch (e) { toast('No pude eliminarlo: ' + (e.message || 'Ollama no respondió') + '.'); }
  await olRefresh(true); updateEngineUI(); renderReady();
}
const instalado = n => OL.models.find(m => mismoModelo(m.name, n))?.name || '';
let olConfirmar = null;                                        // {pref, name}: descarga que espera tu «Descargar»
async function chooseModel(pref, name, opts = {}) {
  if (pref === 'olTr') P.olTrSet = true;
  const ya = name && instalado(name);
  if (!name || ya) { P[pref] = ya || name; saveP(); olConfirmar = null; updateEngineUI(); renderOllamaCfg(); renderReady(); if (name) warmUp(P[pref]); return; }
  if (!opts.confirmado) {                                      // nada de bajar gigas por elegir en una lista
    olConfirmar = {pref, name}; renderOllamaCfg();
    return;
  }
  olConfirmar = null;
  lastPull = {pref, name};
  const ok = await pullModel(name, null, opts);
  if (ok) { P[pref] = name; saveP(); lastPull = null; }
  await olRefresh(true);
}

// Panel que queda a la vista cuando una descarga no se puede hacer o falla: qué pasó y qué hacer.
const PULL_ACTS = {
  reintentar: ['Reintentar', () => retryPull()],
  igual: ['Descargar de todos modos', () => retryPull({sinRevisar: true})],
  actualizar: ['Descargar Ollama nuevo', () => openExternal('https://ollama.com/download')],
  abrir: ['Abrir Ollama', () => startOllama()],
  recomendado: ['Usar gemma3:4b', () => chooseModel('olMain', 'gemma3:4b', {confirmado: true})],
};
function showPullErr(problema, name, extra = {}) {
  pullDiag = {problema, name, ...extra};
  E.pullErrTit.textContent = problema.titulo;
  E.pullErrTx.textContent = problema.texto;
  E.pullErrBtns.innerHTML = '';
  [...problema.acciones, 'copiar'].forEach((a, i) => {
    const b = document.createElement('button');
    const [label, fn] = a === 'copiar' ? ['Copiar detalle', copyPullReport] : PULL_ACTS[a];
    b.className = i === 0 && a !== 'copiar' ? 'primary' : 'pill'; b.textContent = label; b.onclick = fn;
    E.pullErrBtns.append(b);
  });
  E.pullErrCmd.textContent = `ollama pull ${name}`;
  E.pullErrManual.hidden = !['red', 'cerrado', 'danado', 'otro'].includes(problema.kind);   // en esos casos PowerShell es otra salida
  E.pullErrRaw.textContent = problema.detalle || '—';
  E.pullErrMore.hidden = !problema.detalle;
  E.pullErr.hidden = false;
  if (name === 'gemma3:4b') E.olQuickRow.hidden = true;
}
function hidePullErr() { E.pullErr.hidden = true; }
async function retryPull(opts = {}) {
  if (!lastPull) return;
  const {pref, name} = lastPull;
  await olRefresh();                      // por si mientras tanto actualizaste Ollama
  if (pref) return chooseModel(pref, name, {...opts, confirmado: true});
  return pullModel(name, null, opts).then(ok => { if (ok) lastPull = null; return olRefresh(true); });
}
function failPull(prob, name, disk) {
  showPullErr(prob, name, disk);
  if (!E.setDlg.open) toast(prob.titulo + '. Los detalles están en Ajustes → Motor de IA.', {action: 'Ver', fn: () => openSettings()});
}
async function copyPullReport() {
  const d = pullDiag || {};
  await copyText(pullReport({
    app: document.querySelector('meta[name="app-version"]')?.content || '', plataforma: ST.plataforma || '', url: P.olURL || ST.ollamaURL || '',
    version: OL.version, ok: OL.ok, modelos: OL.models.map(m => m.name), libre: d.libre ?? -1, carpeta: d.carpeta || '',
    modelo: d.name || '', problema: d.problema, fecha: new Date().toLocaleString('es-GT'),
  }));
  toast('Detalle copiado. Pégalo donde pidas ayuda.');
}
async function diskFree() {
  try { const d = await api('/api/ollama-disco'); return {libre: typeof d?.libre === 'number' ? d.libre : -1, carpeta: d?.carpeta || ''}; }
  catch { return {libre: -1, carpeta: ''}; }
}
async function pullModel(name, onPct, {sinRevisar = false} = {}) {
  if (pulling) { toast('Ya hay una descarga en curso.'); return false; }
  hidePullErr();
  if (!lastPull || lastPull.name !== name) lastPull = {pref: null, name};
  const disk = await diskFree();
  if (!sinRevisar) {
    // antes de bajar gigas: ¿Ollama es suficientemente nuevo y cabe en el disco?
    if (ollamaTooOld(OL.version, name)) {
      failPull({...pullProblem('412 newer version', {version: OL.version, model: name}), detalle: `Revisado antes de descargar: tienes Ollama ${OL.version} y ${name} pide ${minOllamaFor(name)} o más nueva.`}, name, disk);
      return false;
    }
    const need = spaceNeeded(name);
    if (need && disk.libre >= 0 && disk.libre < need) {
      failPull({...pullProblem('not enough space', {model: name, bytes: need}), detalle: `Revisado antes de descargar: hay ${fmtBytes(disk.libre)} libres en ${disk.carpeta || 'el disco'} y hacen falta unos ${fmtBytes(need)}.`}, name, disk);
      return false;
    }
  }
  pulling = new AbortController();
  E.pullBox.hidden = false; E.olQuickRow.hidden = true; E.pullBar.style.width = '0%'; E.pullTx.textContent = `Preparando ${name}…`;
  const layers = {};
  let okk = false, last = Date.now(), seen = '';
  const stall = setInterval(() => {   // una descarga que no avanza se avisa, sin cortarla
    if (Date.now() - last > 45e3) E.pullTx.textContent = `${name}: la descarga no avanza desde hace un rato. Revisa tu internet; si sigue igual, cancela y reintenta (sigue donde se quedó).`;
  }, 5000);
  try {
    const r = await olFetch('pull', {model: name, stream: true}, pulling.signal);
    for await (const line of readLines(r)) {
      if (!line.trim()) continue;
      let ev; try { ev = JSON.parse(line); } catch { continue; }
      if (ev.error) { const e = new Error(ev.error); e.raw = ev.error; throw e; }
      if (ev.digest && ev.total) layers[ev.digest] = {t: ev.total, c: ev.completed || 0};
      const {total, done, pct} = pullPercent(layers);
      const mark = `${ev.status}|${done}`; if (mark !== seen) { seen = mark; last = Date.now(); }
      E.pullBar.style.width = pct.toFixed(1) + '%';
      pullLabel = total ? `Descargando ${Math.round(pct)}%` : 'Descargando…';
      E.pullTx.textContent = ev.status === 'success' ? `${name} listo` : total ? `Descargando ${name}: ${fmtBytes(done)} de ${fmtBytes(total)} (${Math.round(pct)}%)` : `${name}: ${ev.status || 'preparando'}…`;
      onPct?.(pct, total, done);
      updateEngineUI();
      if (ev.status === 'success') okk = true;
    }
    if (!okk) { const e = new Error('la conexión con Ollama se cortó antes de terminar'); e.status = 502; throw e; }
    toast(`Modelo ${name} descargado y listo.`);
    return true;
  } catch (e) {
    if (e.name === 'AbortError') { toast('Descarga cancelada. Si la vuelves a empezar, sigue donde se quedó.'); return false; }
    E.pullBox.hidden = true;
    failPull(pullProblem(e.raw || e.message, {status: e.status || 0, version: OL.version, model: name, bytes: spaceNeeded(name)}), name, disk);
    return false;
  } finally {
    clearInterval(stall);
    pulling = null; pullLabel = ''; updateEngineUI();
    setTimeout(() => { if (!pulling) E.pullBox.hidden = true; }, 1200);
  }
}
function warmUp(model = P.olMain) {
  if (P.prov !== 'local' || !OL.ok || !model) return;
  olFetch('chat', {model, messages: [], keep_alive: OL_VIVO}).then(r => r.text()).catch(() => {});
  precalentar();
}
// Mientras no hay nada que hacer, la IA lee de antemano las instrucciones de la traducción con
// contexto. Ollama guarda lo leído y la próxima traducción se salta esa parte: en un procesador son
// varios segundos menos (con un modelo de 12b, más de 10).
let precAt = 0;
function precalentar() {
  if (P.prov !== 'local' || !OL.ok || !P.edgeTr || !P.revisar || !instalado(P.olMain) || Date.now() - precAt < 20000) return;
  precAt = Date.now();
  olFetch('chat', {model: P.olMain, messages: [{role: 'system', content: sysTrL(P)}, {role: 'user', content: 'Listo.'}], stream: false, keep_alive: OL_VIVO,
    options: {temperature: 0, num_ctx: 6144, num_predict: 1}}).then(r => r.text()).catch(() => {});
}
// Abre Ollama. El programa espera a que responda y, si la app de la bandeja no levanta su
// servidor (pasa en algunas PCs con Windows), lo arranca directamente.
function startOllama({silent = false} = {}) {
  if (olStarting) return olStarting;
  olStarting = (async () => {
    olOpening = true; renderOllamaCfg();
    let msg = '';
    try { await api('/api/ollama-iniciar', {method: 'POST', headers: olHdr()}); }
    catch (e) { msg = e.message || ''; }
    olOpening = false;
    const ok = await olRefresh(true);
    if (!ok) {
      try { const st = await api('/api/estado'); if (st) ST.ollamaInstalado = !!st.ollamaInstalado; } catch {}
      olStartErr = ST.ollamaInstalado ? (msg || 'Ollama está instalado, pero no arrancó.') : 'Ollama no está instalado en esta PC.';
    }
    if (!silent) toast(ok ? 'Ollama está listo.' : olStartErr);
    return ok;
  })().finally(() => { olStarting = null; olOpening = false; renderOllamaCfg(); });
  return olStarting;
}
async function olInstallerInfo() {
  try { OLI = await api('/api/ollama-instalador'); } catch { OLI = {puede: false, descargado: ''}; }
  renderOllamaCfg();
}
// Instala Ollama: lo descarga de ollama.com (o usa el de Descargas, o el archivo que elegiste),
// revisa la firma de Ollama Inc., lo instala sin preguntas y lo abre. El avance llega por líneas.
async function installOllama(origen, file = null) {
  if (installing) return;
  installing = new AbortController();
  E.olInstBox.hidden = false; E.olInstBar.style.width = '0%'; E.olInstTx.textContent = 'Preparando…';
  renderOllamaCfg();
  let ok = false, msg = '';
  try {
    const r = await fetch('/api/ollama-instalar?origen=' + origen, {method: 'POST', signal: installing.signal, body: file || '{}',
      headers: {'X-Token': TOKEN, 'Content-Type': file ? 'application/octet-stream' : 'application/json', ...olHdr()}});
    if (!r.ok) { const d = await r.json().catch(() => null); throw new Error(d?.error?.message || 'No se pudo instalar Ollama.'); }
    for await (const line of readLines(r)) {
      let ev; try { ev = JSON.parse(line); } catch { continue; }
      if (ev.fase === 'descargando') {
        const pct = ev.total > 0 ? ev.hecho / ev.total * 100 : 0;
        E.olInstBar.style.width = pct.toFixed(1) + '%';
        E.olInstTx.textContent = ev.total > 0 ? `Descargando Ollama: ${fmtBytes(ev.hecho)} de ${fmtBytes(ev.total)} (${Math.round(pct)}%)` : `Descargando Ollama: ${fmtBytes(ev.hecho)}`;
      } else if (ev.fase === 'verificando') { E.olInstBar.style.width = '100%'; E.olInstTx.textContent = 'Revisando que sea el instalador oficial de Ollama…'; }
      else if (ev.fase === 'instalando') E.olInstTx.textContent = 'Instalando Ollama: verás su ventana de avance. Tarda unos minutos.';
      else if (ev.fase === 'abriendo') E.olInstTx.textContent = 'Abriendo Ollama…';
      else if (ev.fase === 'listo') ok = true;
      else if (ev.fase === 'error') msg = ev.mensaje || '';
    }
  } catch (e) { if (e.name !== 'AbortError') msg = e.message; }
  installing = null; E.olInstBox.hidden = true;
  try { const st = await api('/api/estado'); if (st) ST.ollamaInstalado = !!st.ollamaInstalado; } catch {}
  const up = await olRefresh(true);
  if (up) { olStartErr = ''; toast('Ollama quedó instalado. Ahora descarga el modelo recomendado.'); }
  else { olStartErr = msg || (ok ? 'Ollama quedó instalado pero todavía no responde.' : 'No se pudo instalar Ollama.'); toast(olStartErr); }
  renderOllamaCfg();
  return up;
}
function autoStartOllama() {
  if (olAutoTried || OL.ok || !ST.ollamaInstalado || P.prov !== 'local') return;
  olAutoTried = true; startOllama({silent: true});
}

// ---------- motor y ajustes ----------
function updateEngineUI() {
  let dot = 'bad', lbl, tag = '';
  if (P.prov === 'claude') {
    const EN = engineFor(P);
    dot = ST.tieneClave ? 'ok' : 'bad'; lbl = ST.tieneClave ? `Claude · ${EN.label}` : 'Claude · falta la clave'; tag = EN.name;
  } else if (P.prov === 'nube') {
    const sin = ST.nubeClave && saldoNube(NUBE.saldo).sinSaldo;
    dot = !ST.nubeClave ? 'bad' : sin ? 'warn' : 'ok';
    lbl = ST.nubeClave ? (sin ? 'Nube · sin saldo' : 'Nube · ' + nubeModelo()) : 'Nube · falta la clave';
    const edge = P.edgeTr && EdgeTr.estado['es>en'] === 'available' && EdgeTr.estado['en>es'] === 'available';
    tag = ST.nubeClave ? (edge ? 'Edge + ' : '') + nubeModelo() + ' (Ollama en la nube)' : '';
  } else {
    const has = OL.models.some(m => m.name === P.olMain), tg = P.olTr && OL.models.some(m => m.name === P.olTr);
    dot = OL.ok ? (has ? 'ok' : 'warn') : 'bad';
    lbl = 'Gratis · ' + (has ? P.olMain : OL.ok ? 'falta el modelo' : 'Ollama cerrado');
    const edge = P.edgeTr && EdgeTr.estado['es>en'] === 'available' && EdgeTr.estado['en>es'] === 'available';
    tag = has ? (edge ? 'Edge + ' : tg ? P.olTr + ' + ' : '') + P.olMain : '';
  }
  if (pulling) { dot = 'warn'; lbl = pullLabel || 'Descargando modelo…'; }
  E.engDot.className = 'dot ' + dot; E.engLbl.textContent = lbl; E.engineTag.textContent = tag;
  E.engineBtn.title = 'Motor de IA: ' + lbl;
}
function renderReady() { E.readyRow.hidden = !ready(); }
// fondo elegido: 'nasa', 'windows', un color, o 'propio:<id>' para una imagen tuya
function curWall() {
  const f = P.fondo === 'auto' ? 'nasa' : P.fondo;
  if (f === 'propio') return FONDOS[0] ? 'propio:' + FONDOS[0] : 'nasa';          // la imagen única de antes
  if (f?.startsWith('propio:') && !FONDOS.includes(f.slice(7))) return 'nasa';    // la quitaste
  return f;
}
const fondoURL = id => `/api/fondos/${id}?t=${TOKEN}`;
function renderSwatches() {
  const cur = curWall();
  const fixed = WALLS.filter(([k]) => k !== 'windows' || ST.fondoWindows).map(([k, l]) => {
    const bg = k === 'windows' ? `background-image:url('/api/fondo?t=${TOKEN}')` : k === 'nasa' && Nasa.url() ? `background-image:url('${Nasa.url()}')` : '';
    return `<button class="sw sw-${k}" data-w="${k}" aria-pressed="${cur === k}" style="${bg}">${l}</button>`;
  });
  const mine = FONDOS.map((id, i) => `<span class="sw-wrap"><button class="sw sw-img" data-w="propio:${id}" aria-pressed="${cur === 'propio:' + id}" aria-label="Tu imagen ${i + 1}" style="background-image:url('${fondoURL(id)}')"></button>`
    + `<button class="sw-del" data-del="${id}" title="Quitar esta imagen" aria-label="Quitar tu imagen ${i + 1}"><svg class="i s"><use href="#i-x"/></svg></button></span>`);
  const add = FONDOS.length < FONDOS_MAX ? [`<button class="sw sw-add" data-add title="Agregar una imagen de tu PC"><svg class="i"><use href="#i-plus"/></svg>Agregar</button>`] : [];
  E.swatches.innerHTML = [...fixed, ...mine, ...add].join('');
}
async function loadFondos() {
  try { const d = await api('/api/fondos'); FONDOS = (d?.lista || []).map(x => x.id); FONDOS_MAX = d?.max || 12; } catch {}
  if (E.setDlg.open) renderSwatches();
}
async function addFondo(file) {
  const r = await api('/api/fondos', {method: 'POST', body: file});
  FONDOS.push(r.id); P.fondo = 'propio:' + r.id; saveP(); applyWall(); renderSwatches();
  return r.id;
}
// Quita una imagen tuya; por si fue sin querer, «Deshacer» la vuelve a poner.
async function delFondo(id) {
  let blob = null;
  try { blob = await (await fetch(fondoURL(id))).blob(); } catch {}
  const was = curWall() === 'propio:' + id;
  try { await api('/api/fondos/' + id, {method: 'DELETE'}); } catch (e) { toast(e.message || 'No pude quitar la imagen.'); return; }
  FONDOS = FONDOS.filter(x => x !== id);
  if (was) { P.fondo = 'nasa'; saveP(); if (!Nasa.info) Nasa.load(); }
  applyWall(); renderSwatches();
  toast('Quité la imagen.', blob ? {action: 'Deshacer', fn: async () => {
    try { const nid = await addFondo(blob); if (!was) { P.fondo = 'nasa'; } else { P.fondo = 'propio:' + nid; } saveP(); applyWall(); renderSwatches(); }
    catch (e) { toast(e.message || 'No pude volver a ponerla.'); }
  }} : {});
}
function syncSettings() {
  Frame.hint();
  E.provLocal.setAttribute('aria-pressed', String(P.prov === 'local'));
  E.provClaude.setAttribute('aria-pressed', String(P.prov === 'claude'));
  E.provNube.setAttribute('aria-pressed', String(P.prov === 'nube'));
  E.localCfg.hidden = P.prov !== 'local'; E.claudeCfg.hidden = P.prov !== 'claude'; E.nubeCfg.hidden = P.prov !== 'nube';
  // Edge al instante y la traducción con contexto valen igual con la IA en la PC o en la nube
  const casa = P.prov === 'nube' ? E.fastNube : E.fastLocal;
  if (E.fastBox.parentElement !== casa) casa.append(E.fastBox);
  E.revIA.textContent = P.prov === 'nube' ? 'Mejorar la traducción de Edge con la IA en la nube' : 'Mejorar la traducción de Edge con la IA de tu PC';
  document.querySelectorAll('.seg[data-pref]').forEach(seg => seg.querySelectorAll('button').forEach(b => b.setAttribute('aria-pressed', String(String(P[seg.dataset.pref]) === b.dataset.v))));
  E.autoTg.setAttribute('aria-pressed', String(!!P.auto));
  E.nivTg.setAttribute('aria-pressed', String(!!P.niveles));
  E.edgeTg.setAttribute('aria-pressed', String(!!P.edgeTr));
  E.ocrTg.setAttribute('aria-pressed', String(!!P.ocrWin));
  E.revTg.setAttribute('aria-pressed', String(!!P.revisar));
  E.corrTg.setAttribute('aria-pressed', String(!!P.corregir));
  renderEdgeTr();
  E.nasaHD.setAttribute('aria-pressed', String(!!ST.nasaHD));
  E.vel.value = P.vel; E.velTx.textContent = Math.round(P.vel * 100) + '%';
  E.engHint.textContent = engineFor(P).hint + (P.claudeModelos?.[engineFor(P).fam] ? ` Modelo actual: ${engineFor(P).name}.` : '');
  renderKey(); renderNube(); renderOllamaCfg(); renderSwatches(); fillVoices(); renderReady();
  const items = Object.values(M.items), total = items.reduce((a, x) => a + (x.n || 0), 0);
  E.memTx.textContent = total ? `Recuerdo ${total} ejemplos de ${items.length} expresiones para no repetírtelos.` : 'Todavía no hay ejemplos guardados.';
  E.dataPath.textContent = ST.datos || '';
  E.verTx.textContent = 'Traductor ' + (document.querySelector('meta[name="app-version"]')?.content || '');
}
function renderKey() {
  E.keyDot.className = 'dot ' + (ST.tieneClave ? 'ok' : 'bad');
  E.keyStatus.textContent = ST.tieneClave ? `Clave guardada ${ST.pista || ''}${ST.claveDe === 'entorno' ? ' (variable de entorno)' : ''}` : 'Sin clave guardada';
  E.keyDel.hidden = !(ST.tieneClave && ST.claveDe === 'app');
}
function renderNube() {
  const s = saldoNube(NUBE.saldo), k = !!ST.nubeClave;
  E.nubeDot.className = 'dot ' + (!k ? 'bad' : NUBE.err || s.sinSaldo ? 'warn' : NUBE.saldo ? 'ok' : 'warn');
  E.nubeSt.textContent = !k ? 'Sin clave guardada'
    : `Clave guardada ${ST.nubePista || ''}${ST.nubeDe === 'entorno' ? ' (variable de entorno)' : ''}` + (NUBE.err ? ' · ' + NUBE.err : s.texto ? ' · ' + s.texto : NUBE.cargando ? ' · revisando…' : '');
  E.nubeDel.hidden = !(k && ST.nubeDe === 'app');
  const ns = NUBE.modelos.map(m => m.name), actual = nubeModelo(), rec = elegirNube(ns);
  const {buenos, otros} = gruposNube([...new Set([...(ns.length ? ns : [NUBE_DEF]), actual])]);
  const opt = n => `<option value="${esc(n)}"${n === actual ? ' selected' : ''}>${esc(n)}${n === rec ? ' · recomendado' : ''}</option>`;
  E.nubeModel.innerHTML = (buenos.length ? `<optgroup label="Buenos y baratos para traducir">${buenos.map(opt).join('')}</optgroup>` : '')
    + (otros.length ? `<optgroup label="Otros modelos de la nube">${otros.map(opt).join('')}</optgroup>` : '');
  E.nubeAviso.textContent = buenos.includes(actual) ? `Recomendado: ${rec}, de Google como los de tu PC pero más grande.`
    : `Ojo: ${actual} puede costar varias veces más por traducción (precios en ollama.com/pricing). Recomendado: ${rec}.`;
  E.nubeAviso.classList.toggle('warn', !buenos.includes(actual));
  E.nubeRespaldo.textContent = pcLista() ? `Si la nube falla o se acaba tu saldo, sigue la IA de tu PC (${P.olMain}).`
    : 'Si la nube falla, se ve el aviso y puedes reintentar. Con Ollama y un modelo en tu PC, el Traductor seguiría con ese.';
}
// Guarda la clave y deja la nube como motor. Si Ollama dice que la clave no sirve (401), no se queda
// guardada: la acabamos de poner nosotros y así no hay que ir a borrarla. Sin internet no se puede
// comprobar y se queda. Devuelve '' si quedó lista, o el problema.
async function usarClaveNube(texto, boton) {
  const clave = String(texto || '').trim();
  if (!clave) return 'Pega tu clave de API de Ollama.';
  if (boton) boton.disabled = true;
  try {
    await api('/api/nube/clave', {method: 'POST', body: {clave}});
    ST = await api('/api/estado');
    await nubeRefresh({forzar: true});
    if (NUBE.errStatus === 401) {
      await api('/api/nube/clave', {method: 'DELETE'}).catch(() => {});
      ST = await api('/api/estado'); NUBE.err = ''; NUBE.saldo = null;
      return 'Ollama dice que esa clave no es válida. Revisa que la copiaste completa (en ollama.com/settings/keys).';
    }
    P.prov = 'nube'; P.setupDone = true; saveP(); lastSig = '';
    return '';
  } catch (e) { return e.message || 'No pude guardar la clave.'; }
  finally { if (boton) boton.disabled = false; syncSettings(); updateEngineUI(); renderReady(); }
}
async function guardarNube() {
  const problema = await usarClaveNube(E.nubeIn.value, E.nubeSave);
  if (problema) { toast(problema, {ms: 7000}); return; }
  E.nubeIn.value = '';
  toast(NUBE.err || 'Clave de Ollama guardada. La IA ya corre en la nube.', {ms: NUBE.err ? 7000 : 4200});
}
function openSettings(welcome = false) {
  E.welcome.hidden = !welcome;
  E.welcomeNube.hidden = !((welcome || !ready()) && P.prov !== 'nube');   // sin motor listo: la salida más fácil, a la mano
  E.setTitle.textContent = welcome ? 'Bienvenido al Traductor' : 'Ajustes';
  syncSettings(); checkEdgeTr();
  if (!E.setDlg.open) E.setDlg.showModal();
  if (P.prov === 'local') olRefresh(true).then(ok => { if (!ok) { autoStartOllama(); olInstallerInfo(); } });
  if (P.prov === 'nube') { nubeRefresh({forzar: true}); olRefresh(); }   // la PC, por si hace falta de respaldo
  clearInterval(olPoll);
  // sin Ollama, o con una descarga que falló (por si la terminas en PowerShell), se revisa solo
  olPoll = setInterval(() => { if (E.setDlg.open && P.prov === 'local' && !olStarting && !pulling && (!OL.ok || !E.pullErr.hidden)) olRefresh(true); }, 4000);
}
function openExternal(url) {
  api('/api/abrir', {method: 'POST', body: {url}}).then(() => toast('Abrí la página en tu navegador.')).catch(() => toast('Abre esta dirección en tu navegador: ' + url));
}

// ---------- fecha y hora exactas (esquina superior derecha) ----------
const Clock = {
  st: null, t: null, raf: 0,
  async load(sync = false) {
    try { this.st = await api(sync ? '/api/hora/sincronizar' : '/api/hora', {method: sync ? 'POST' : 'GET'}); } catch { this.st = null; }
    if (this.st?.sincronizando || (!this.st?.ok && this.st?.sincronizado_hace_s < 0)) setTimeout(() => this.load(), 1500);
    this.status();
    return this.st;
  },
  now() { return Date.now() + (this.st?.ok ? this.st.desfase_ms : 0); },
  start() {
    const tick = () => { this.paint(); clearTimeout(this.t); this.t = setTimeout(tick, msToNextSecond(this.now()) + 4); };
    tick();
    setInterval(() => this.load(), 5 * 60e3);
  },
  paint() {
    const p = clockParts(this.now(), {h24: P.reloj24 !== false});
    E.clkTime.textContent = p.time; E.clkDate.textContent = p.date;
  },
  status() {
    const q = clockQuality(this.st);
    E.clkDot.className = 'dot ' + q.level;
    E.clockBtn.title = q.label + (this.st?.fuente ? ' · ' + this.st.fuente : '');
    if (!E.clockPop.hidden) this.details();
  },
  details() {
    const c = this.st, q = clockQuality(c);
    // la única mención del reloj atómico: de dónde viene la hora
    E.cpSrc.textContent = c?.ok ? `${c.fuente}${c.metodo === 'ntp' ? ' · reloj atómico' : ''} (${c.servidor})` : 'Reloj de esta PC: no se pudo contactar a un servidor de hora';
    E.cpPrec.textContent = c?.ok ? q.label : '—';
    const off = c?.ok ? c.desfase_ms : 0;
    E.cpOff.textContent = !c?.ok ? '—' : Math.abs(off) < 1 ? 'está exacto' : `va ${(Math.abs(off) / 1000).toFixed(3)} s ${off > 0 ? 'atrasado' : 'adelantado'}`;
    E.cpAgo.textContent = c?.sincronizado_hace_s >= 0 ? (c.sincronizado_hace_s < 60 ? 'hace un momento' : `hace ${Math.round(c.sincronizado_hace_s / 60)} min`) : '—';
    E.cp24.textContent = P.reloj24 !== false ? 'Formato 12 h' : 'Formato 24 h';
  },
  open() {
    Upd.close();
    E.clockPop.hidden = false; this.details();
    const loop = () => { if (E.clockPop.hidden) return; const ms = this.now(), p = clockParts(ms, {h24: P.reloj24 !== false}); E.cpTime.textContent = p.time; E.cpMs.textContent = '.' + p.millis; E.cpDate.textContent = p.long; this.raf = requestAnimationFrame(loop); };
    loop();
  },
  close() { E.clockPop.hidden = true; cancelAnimationFrame(this.raf); },
};

// ---------- foto del día de la NASA ----------
const Nasa = {
  info: null,
  url() { return this.info?.imagen ? `/api/nasa/imagen?t=${TOKEN}&v=${encodeURIComponent(this.info.imagen)}` : ''; },
  async load(force = false) {
    try { this.info = await api(force ? '/api/nasa/actualizar' : '/api/nasa', {method: force ? 'POST' : 'GET'}); }
    catch (e) { this.info = this.info || null; this.err = e.message; }
    if (curWall() === 'nasa') applyWall();
    this.caption();
    return this.info;
  },
  caption() {
    const i = this.info;
    E.nasaCap.hidden = curWall() !== 'nasa' || !i?.title;
    if (!i?.title) return;
    E.nasaTitle.textContent = i.title;
    // si hoy no hay foto nueva (video o aún no se publica) se dice de qué día es
    E.nasaKicker.textContent = i.anterior && i.date ? `Foto de la NASA · ${new Date(i.date + 'T12:00:00').toLocaleDateString('es-MX', {day: 'numeric', month: 'short'})}` : 'Foto del día · NASA';
  },
  open() {
    const i = this.info; if (!i) return;
    E.nasaDlgTitle.textContent = i.title || 'Foto del día';
    if (this.url()) { E.nasaImg.src = this.url(); E.nasaImg.hidden = false; } else E.nasaImg.hidden = true;
    E.nasaImg.alt = i.title || '';
    const fecha = i.date ? new Date(i.date + 'T12:00:00').toLocaleDateString('es-MX', {day: 'numeric', month: 'long', year: 'numeric'}) : '';
    E.nasaMeta.textContent = [fecha, i.copyright ? '© ' + i.copyright.replace(/\s+/g, ' ').trim() : 'Crédito: NASA', i.anterior ? 'Hoy no hay una foto nueva: esta es la más reciente.' : '', i.error || ''].filter(Boolean).join(' · ');
    E.nasaExp.textContent = i.explanation || '';
    E.nasaDlg.showModal();
  },
  web() {
    const u = this.info?.url || '';
    openExternal(/^https:\/\/science\.nasa\.gov\//.test(u) ? u : 'https://science.nasa.gov/apod/');
  },
};

// ---------- fondo ----------
let wallMode = 'blobs', wallNat = null, wallAlign = false, lastAlign = '';
function setThemeColor(c) { document.querySelector('meta[name="theme-color"]').content = c; }
function presetWall(k) {
  E.wall.classList.remove('on'); wallMode = 'blobs';
  document.documentElement.classList.remove('wall-dark', 'wall-light');
  document.documentElement.dataset.wall = ['aurora', 'atardecer', 'oceano', 'grafito', 'nube'].includes(k) ? k : 'oceano';
  setThemeColor(getComputedStyle(document.documentElement).getPropertyValue('--wb').trim() || '#0b1631');
}
function imageWall(url, align) {
  const img = new Image();
  img.onload = () => {
    wallNat = {w: img.naturalWidth, h: img.naturalHeight}; wallAlign = align;
    E.wallImg.style.backgroundImage = `url("${url}")`;
    if (!align) { E.wallImg.style.backgroundSize = 'cover'; E.wallImg.style.backgroundPosition = 'center'; }
    E.wall.classList.add('on'); wallMode = 'img'; lastAlign = ''; alignWall();
    try {
      const c = document.createElement('canvas'); c.width = 24; c.height = 16;
      const g = c.getContext('2d'); g.drawImage(img, 0, 0, 24, 16);
      const d = g.getImageData(0, 0, 24, 16).data;
      let r = 0, gg = 0, b = 0, tr = 0, tg = 0, tb = 0;
      for (let i = 0; i < d.length; i += 4) { r += d[i]; gg += d[i + 1]; b += d[i + 2]; if (i < 24 * 2 * 4) { tr += d[i]; tg += d[i + 1]; tb += d[i + 2]; } }
      const n = d.length / 4, lum = luminance(r / n, gg / n, b / n);
      document.documentElement.classList.toggle('wall-dark', lum < 0.35);
      document.documentElement.classList.toggle('wall-light', lum > 0.65);
      setThemeColor(`rgb(${tr / 48 | 0},${tg / 48 | 0},${tb / 48 | 0})`);
    } catch {}
  };
  img.onerror = () => presetWall('oceano');
  img.src = url;
}
function applyWall() {
  const f = curWall();
  if (f === 'nasa') { const u = Nasa.url(); if (u) imageWall(u, false); else presetWall('oceano'); }
  else if (f === 'windows' && ST.fondoWindows) imageWall(`/api/fondo?t=${TOKEN}&v=${Date.now()}`, true);
  else if (f.startsWith('propio:')) imageWall(fondoURL(f.slice(7)), false);
  else presetWall(f);
  Nasa.caption();
}
function alignWall() {
  if (wallMode !== 'img' || !wallNat || !wallAlign) return false;
  const g = wallGeometry(wallNat, {w: screen.width, h: screen.height, left: screen.left ?? screen.availLeft ?? 0, top: screen.top ?? screen.availTop ?? 0}, {x: screenX, y: screenY, ow: outerWidth, iw: innerWidth, oh: outerHeight, ih: innerHeight});
  const key = `${g.w},${g.h},${g.x},${g.y}`;
  if (key === lastAlign) return false;
  lastAlign = key;
  E.wallImg.style.backgroundSize = `${g.w}px ${g.h}px`;
  E.wallImg.style.backgroundPosition = `${g.x}px ${g.y}px`;
  return true;
}
let fastUntil = 0;
(function tick() {
  if (!document.hidden && alignWall()) fastUntil = performance.now() + 1000;
  if (performance.now() < fastUntil) requestAnimationFrame(tick); else setTimeout(tick, 250);
})();

// ---------- centro de actualizaciones ----------
const Upd = {
  rep: null, pending: [], running: false,
  usedModels() { return P.prov === 'nube' ? [] : [P.olMain, P.olTr].filter(n => n && OL.models.some(m => m.name === n)); },
  async check(force = false) {
    try { this.rep = await api(`/api/actualizaciones?modelos=${encodeURIComponent(this.usedModels().join(','))}${force ? '&forzar=1' : ''}`); }
    catch { this.rep = null; }
    this.pending = pendingUpdates(this.rep, P);
    E.updBadge.hidden = !this.pending.length;
    return this.pending;
  },
  row(id, title, text, state = 'wait', action = '') {
    const ico = {wait: '<span class="spin"></span>', ok: icon('check'), new: icon('refresh'), err: icon('alert'), skip: icon('check')}[state];
    const el = document.getElementById('u-' + id);
    const html = `<span class="st st-${state === 'skip' ? 'ok' : state}">${ico}</span><div><b>${esc(title)}</b><span>${esc(text)}</span></div><div>${action}</div>`;
    if (el) el.innerHTML = html; else E.updList.insertAdjacentHTML('beforeend', `<li id="u-${id}">${html}</li>`);
  },
  open() { Clock.close(); E.updPop.hidden = false; },
  close() { E.updPop.hidden = true; },
  // un clic: revisa todo y aplica lo que se puede aplicar solo
  async runAll() {
    if (this.running) { this.open(); return; }
    this.running = true; this.open();
    E.updBtn.classList.add('busy'); E.updAll.disabled = true;
    E.updList.innerHTML = ''; E.updSum.textContent = 'Buscando novedades en los servicios externos…';
    const done = [];
    this.row('hora', 'Fecha y hora', 'Sincronizando…');
    this.row('nasa', 'Foto del día de la NASA', 'Buscando la foto de hoy…');
    this.row('motor', P.prov === 'claude' ? 'Modelos de Claude' : P.prov === 'nube' ? 'Ollama en tu PC (respaldo)' : 'Motor gratis (Ollama)', 'Revisando versiones…');
    if (P.prov === 'nube') this.row('nube', 'Ollama en la nube', 'Revisando la lista de modelos…');
    const prevNasa = Nasa.info?.date;
    const [c, n] = await Promise.all([Clock.load(true), Nasa.load(true), olRefresh()]);
    this.row('hora', 'Fecha y hora', c?.ok ? `${c.fuente} · ${clockQuality(c).label}` : 'No pude contactar un servidor de hora; uso el reloj de la PC.', c?.ok ? 'ok' : 'err');
    if (n?.date) { this.row('nasa', 'Foto del día de la NASA', `${n.date !== prevNasa && prevNasa ? 'Nueva: ' : ''}${n.title}${n.error ? ' · ' + n.error : ''}`, n.error ? 'err' : (n.date !== prevNasa && prevNasa ? 'new' : 'ok')); if (n.date !== prevNasa && prevNasa) done.push('nueva foto de la NASA'); }
    else this.row('nasa', 'Foto del día de la NASA', Nasa.err || 'No pude obtener la foto de hoy.', 'err');
    const pend = await this.check(true);
    const rep = this.rep || {};
    // modelos de Claude más recientes: se cambian solos
    const cl = pend.filter(p => p.tipo === 'claude');
    if (cl.length) {
      P.claudeModelos = {...(P.claudeModelos || {}), ...rep.claude.recientes};
      P.claudeNombres = {...(P.claudeNombres || {}), ...(rep.claude.nombres || {})};
      saveP(); updateEngineUI(); lastSig = '';
      done.push('modelos de Claude');
    }
    const claudeMsg = rep.claude?.error === 'sin clave' ? 'Sin clave de Claude: no aplica.' : rep.claude?.error ? rep.claude.error : cl.length ? 'Ahora usas: ' + Object.values(rep.claude.nombres || rep.claude.recientes).join(', ') : 'Ya usas los modelos más recientes.';
    // modelos de Ollama con versión nueva: se descargan solo las partes que cambiaron
    const models = pend.filter(p => p.tipo === 'modelo');
    const olv = rep.ollama || {};
    const olAction = olv.nueva ? `<button class="pill" data-act="ollama-web">Descargar ${esc(olv.ultima)}</button>` : '';
    const olMsg = olv.error ? olv.error : olv.nueva ? `Hay una versión nueva: ${olv.ultima} (tienes ${olv.local}). Ollama también se actualiza solo al reiniciarlo.` : `Ollama ${olv.local} está al día.`;
    if (P.prov === 'nube') this.row('motor', 'Ollama en tu PC (respaldo)', olv.error ? 'No hace falta: usas Ollama en la nube.' : `Ollama ${olv.local} sigue si la nube falla.`, olv.error ? 'skip' : 'ok');
    else this.row('motor', 'Motor gratis (Ollama)', olMsg, olv.error ? 'err' : olv.nueva ? 'new' : 'ok', olAction);
    if (P.prov === 'nube') {
      await nubeRefresh({forzar: true});
      const s = saldoNube(NUBE.saldo);
      this.row('nube', 'Ollama en la nube', NUBE.err || `Usas ${nubeModelo()}${NUBE.modelos.length ? ` (${NUBE.modelos.length} modelos disponibles)` : ''}.${s.texto ? ' ' + s.texto + '.' : ''}`, NUBE.err || s.sinSaldo ? 'err' : 'ok');
    }
    this.row('claude', 'Modelos de Claude', claudeMsg, rep.claude?.error && rep.claude.error !== 'sin clave' ? 'err' : cl.length ? 'new' : 'ok');
    for (const m of rep.modelos || []) {
      if (m.error) { this.row('m-' + m.nombre, `Modelo ${m.nombre}`, m.error, 'skip'); continue; }
      if (!m.nueva) { this.row('m-' + m.nombre, `Modelo ${m.nombre}`, 'Al día.', 'ok'); continue; }
    }
    for (const m of models) {
      this.row('m-' + m.nombre, `Modelo ${m.nombre}`, 'Descargando la versión nueva…', 'wait');
      const ok = await pullModel(m.nombre, pct => this.row('m-' + m.nombre, `Modelo ${m.nombre}`, `Descargando la versión nueva… ${Math.round(pct)}%`, 'wait'));
      this.row('m-' + m.nombre, `Modelo ${m.nombre}`, ok ? 'Actualizado a la versión más reciente.' : `No se pudo actualizar: ${(pullDiag?.problema?.titulo || 'inténtalo más tarde').toLowerCase()}.`, ok ? 'new' : 'err');
      if (ok) done.push(m.nombre);
    }
    if (models.length) { await olRefresh(); await this.check(true); }
    E.updBadge.hidden = !pendingUpdates(this.rep, P).filter(p => p.tipo !== 'ollama').length && !(P.prov !== 'nube' && this.rep?.ollama?.nueva);
    E.updSum.textContent = done.length ? `Listo. Se actualizó: ${done.join(', ')}.` : 'Todo está al día.';
    E.updBtn.classList.remove('busy'); E.updAll.disabled = false;
    this.running = false;
  },
};

// ---------- avisos ----------
function toast(msg, {action, fn, ms = 4200} = {}) {
  const el = document.createElement('div');
  el.className = 'toast glass';
  el.innerHTML = `<span>${esc(msg)}</span>${action ? `<button>${esc(action)}</button>` : ''}`;
  if (action) el.querySelector('button').onclick = () => { el.remove(); fn?.(); };
  // con un diálogo abierto, lo de afuera no se puede pulsar: el aviso va dentro del diálogo
  const dlg = [...document.querySelectorAll('dialog[open]')].pop();
  let host = E.toasts;
  if (dlg) {
    host = dlg.querySelector(':scope > .toasts.in-dlg');
    if (!host) { host = document.createElement('div'); host.className = 'toasts in-dlg'; host.setAttribute('aria-live', 'polite'); dlg.append(host); }
  }
  host.append(el);
  setTimeout(() => el.remove(), action ? ms + 3000 : ms);
}
async function copyText(t) {
  try { await navigator.clipboard.writeText(t); }
  catch { const ta = document.createElement('textarea'); ta.value = t; document.body.append(ta); ta.select(); document.execCommand('copy'); ta.remove(); }
  toast('Copiado');
}

// ---------- eventos ----------
// ---------- barra de título redondeada ----------
// En Windows el programa recorta la ventana de Edge con esquinas redondas y esconde su franja
// nativa; esta barra la reemplaza: botones de colores, arrastrar para mover y doble clic.
const Frame = {
  on: false, max: false, need: false, motivo: '', sent: '', tSent: 0, t: 0, applied: false, size: '', busy: false, again: false,
  async apply() {
    const want = P.marco !== 'windows';
    let r = null;
    try {
      // marca temporal en el título para que el programa encuentre esta misma ventana
      if (want) document.title = 'Traductor · ' + Math.random().toString(36).slice(2, 8);
      r = await api('/api/ventana/marco', {method: 'POST', body: {activo: want, titulo: document.title}});
    } catch {}
    document.title = 'Traductor';
    this.set(r);
    this.applied = want; this.size = '';
    this.report();
  },
  // Le dice al programa cuánto mide la página (en píxeles reales): con eso sabe dónde recortar la
  // ventana aunque Edge cambie, al abrir, al maximizar o restaurar y al cambiar de pantalla.
  report() {
    if (!this.applied || P.marco === 'windows') return;
    const d = devicePixelRatio || 1, m = {w: Math.round(innerWidth * d), h: Math.round(innerHeight * d), origen: false};
    const k = m.w + 'x' + m.h;
    if (k === this.size) return;
    if (this.busy) { this.again = true; return; }       // una a la vez; la última gana
    this.busy = true; this.size = k;
    api('/api/ventana/medidas', {method: 'POST', body: m}).then(r => r && this.set(r)).catch(() => { this.size = ''; })
      .finally(() => { this.busy = false; if (this.again) { this.again = false; this.report(); } });
  },
  set(r) {
    this.on = !!r?.activo; this.max = this.on && !!r?.maximizada; this.need = !!r?.necesitaMedidas; this.motivo = r?.motivo || '';
    const h = document.documentElement;
    h.classList.toggle('marco', this.on); h.classList.toggle('maxi', this.max);
    E.titlebar.hidden = !this.on; E.rz.hidden = !this.on || this.max;
    E.tlMax.setAttribute('aria-label', this.max ? 'Restaurar la ventana' : 'Maximizar la ventana');
    E.tlMax.title = this.max ? 'Restaurar' : 'Maximizar';
    this.hint();
  },
  hint() {
    if (!E.marcoHint) return;
    E.marcoHint.textContent = this.on ? 'Esquinas redondeadas y botones de colores para cerrar, minimizar y maximizar. Arrastra la barra para mover la ventana y haz doble clic en ella para maximizarla.'
      : this.motivo || (this.need ? 'Mueve el puntero sobre la ventana para terminar de ajustarla.' : 'Preparando la barra…');
  },
  cmd(c, q = '') { return api('/api/ventana/accion/' + c + q, {method: 'POST', body: {}}).then(r => r && this.set(r)).catch(() => {}); },
  // Respaldo: si el programa no puede medir la página por su cuenta, se la medimos desde aquí.
  measure(e) {
    if (!this.need || P.marco === 'windows') return;
    const now = performance.now(); if (now - this.tSent < 300) return;
    const d = devicePixelRatio || 1;
    const m = {x: Math.round((e.screenX - e.clientX) * d), y: Math.round((e.screenY - e.clientY) * d), w: Math.round(innerWidth * d), h: Math.round(innerHeight * d)};
    const k = JSON.stringify(m); if (k === this.sent) return;
    this.sent = k; this.tSent = now;
    api('/api/ventana/medidas', {method: 'POST', body: m}).then(r => r && this.set(r)).catch(() => {});
  },
  check() { if (!this.on && !this.need) return; clearTimeout(this.t); this.t = setTimeout(() => api('/api/ventana').then(r => r && this.set(r)).catch(() => {}), 160); },
};
// Arrastrar la barra o un borde: la página avisa cada movimiento y el programa mueve la
// ventana siguiendo al cursor. Las peticiones van en fila (inicio → mover… → fin) y, si el
// puntero se mueve más rápido que las respuestas, solo queda un «mover» pendiente.
const Drag = {accion: '', borde: '', x: 0, y: 0, on: false, q: Promise.resolve(), pend: false};
function dragURL(fase) {
  return `/api/ventana/accion/${Drag.accion}?fase=${fase}` + (Drag.borde ? `&borde=${Drag.borde}` : '');
}
function dragSend(fase) {
  const url = dragURL(fase);
  Drag.q = Drag.q.then(() => api(url, {method: 'POST', body: {}})).then(r => { if (r && fase !== 'mover') Frame.set(r); }).catch(() => {});
}
function dragMove() {
  if (Drag.pend) return;
  Drag.pend = true;
  const url = dragURL('mover');
  Drag.q = Drag.q.then(() => { Drag.pend = false; return api(url, {method: 'POST', body: {}}); }).catch(() => {});
}
function dragEnd() {
  if (!Drag.accion) return;
  if (Drag.on) dragSend('fin');
  Drag.on = false; Drag.accion = ''; Drag.borde = '';
}
function bindFrame() {
  E.titlebar.addEventListener('pointerdown', e => {
    if (e.button !== 0 || e.target.closest('.tl') || !Frame.on) return;   // maximizada también: al arrastrar se restaura
    Drag.accion = 'arrastrar'; Drag.borde = ''; Drag.on = false; Drag.x = e.screenX; Drag.y = e.screenY;
    try { E.titlebar.setPointerCapture(e.pointerId); } catch {}
  });
  E.titlebar.addEventListener('pointermove', e => {
    if (Drag.accion !== 'arrastrar') return;
    if (!(e.buttons & 1)) { dragEnd(); return; }
    if (!Drag.on) {
      if (Math.abs(e.screenX - Drag.x) + Math.abs(e.screenY - Drag.y) < 4) return;   // un clic no mueve la ventana
      Drag.on = true; dragSend('inicio');
    }
    dragMove();
  });
  E.rz.addEventListener('pointerdown', e => {
    const b = e.target.closest('[data-b]'); if (!b || e.button !== 0 || !Frame.on) return;
    e.preventDefault();
    Drag.accion = 'redimensionar'; Drag.borde = b.dataset.b; Drag.on = true;
    try { b.setPointerCapture(e.pointerId); } catch {}
    dragSend('inicio');
  });
  E.rz.addEventListener('pointermove', e => {
    if (Drag.accion !== 'redimensionar') return;
    if (e.buttons & 1) dragMove(); else dragEnd();
  });
  for (const el of [E.titlebar, E.rz]) for (const t of ['pointerup', 'pointercancel', 'lostpointercapture']) el.addEventListener(t, dragEnd);
  addEventListener('pointermove', e => Frame.measure(e), {passive: true});
  E.titlebar.addEventListener('dblclick', e => { if (!e.target.closest('.tl')) Frame.cmd('maximizar'); });
  E.tl.addEventListener('click', e => {
    const b = e.target.closest('[data-ventana]'); if (!b) return;
    if (b.dataset.ventana === 'cerrar') flushSaves();
    Frame.cmd(b.dataset.ventana);
  });
  addEventListener('blur', () => document.documentElement.classList.add('inactiva'));
  addEventListener('focus', () => document.documentElement.classList.remove('inactiva'));
  addEventListener('resize', () => { Frame.report(); Frame.check(); });
  // al pasar a una pantalla con otra escala cambia devicePixelRatio sin que cambie el tamaño en CSS
  const dprWatch = () => matchMedia(`(resolution: ${devicePixelRatio}dppx)`).addEventListener('change', () => { Frame.report(); dprWatch(); }, {once: true});
  dprWatch();
}

function bind() {
  const fill = (arr, any) => `<option value="">${any}</option>` + arr.map(x => `<option>${esc(x)}</option>`).join('');
  E.fCtx.innerHTML = fill(CONTEXTOS, 'Variado'); E.fModo.innerHTML = fill(MODOS, 'Variado'); E.fGram.innerHTML = fill(GRAMATICAS, 'Variada');
  [E.fCtx, E.fModo, E.fGram].forEach(s => s.addEventListener('change', () => { if (CUR?.result) loadExamples(); }));

  E.src.addEventListener('input', onTextChanged);
  E.goBtn.onclick = () => E.goBtn.classList.contains('stop') ? stopAll() : translate({force: true});
  E.clearBtn.onclick = newSession;
  E.newBtn.onclick = newSession;
  E.micBtn.onclick = () => Dict.toggle();
  E.listenStop.onclick = () => Dict.stop();
  E.dictLang.onclick = () => {
    if (P.dir === 'auto') P.dictLang = other(P.dictLang); else P.dir = `${other(P.dir.slice(0, 2))}-${P.dir.slice(0, 2)}`;
    saveP(); updateLangUI();
    if (Dict.on) { Dict.stop(); setTimeout(() => Dict.start(), 250); }
    toast('Dictado en ' + (Dict.lang().startsWith('en') ? 'inglés' : 'español'));
  };
  E.spkSrc.onclick = () => { const t = E.src.value.trim(); if (!t) { toast('Escribe o dicta algo primero.'); return; } TTS.speak(t, effSrc() || guessLang(t) || 'es', E.spkSrc); };
  E.spkOut.onclick = () => { const r = CUR?.result; if (r) TTS.speak(r.traduccion, r.idioma_destino || other(effSrc() || 'es'), E.spkOut); };
  E.slowOut.onclick = () => { const r = CUR?.result; if (r) TTS.speak(r.traduccion, r.idioma_destino || other(effSrc() || 'es'), E.slowOut, 0.7); };
  E.copyBtn.onclick = () => { const r = CUR?.result; if (r) copyText(r.traduccion); };
  E.imgBtn.onclick = () => E.file.click();
  E.file.onchange = () => { const f = E.file.files[0]; E.file.value = ''; if (f) translateImage(f); };
  E.imgClear.onclick = newSession;
  E.moreBtn.onclick = () => { if (!CUR?.result) { toast('Primero traduce algo.'); E.src.focus(); return; } loadExamples(); };
  E.swapBtn.onclick = swapLangs;
  E.srcLang.onclick = () => (E.langMenu.hidden || E.langMenu.dataset.which !== 'src') ? openLangMenu('src', E.srcLang) : (E.langMenu.hidden = true);
  E.tgtLang.onclick = () => (E.langMenu.hidden || E.langMenu.dataset.which !== 'tgt') ? openLangMenu('tgt', E.tgtLang) : (E.langMenu.hidden = true);
  E.langMenu.onclick = e => {
    const b = e.target.closest('button[data-v]'); if (!b) return;
    const v = b.dataset.v;
    P.dir = E.langMenu.dataset.which === 'src' ? (v === 'auto' ? 'auto' : `${v}-${other(v)}`) : `${other(v)}-${v}`;
    saveP(); E.langMenu.hidden = true; updateLangUI();
    if (E.src.value.trim()) translate({force: true});
  };
  document.addEventListener('pointerdown', e => {
    if (!E.langMenu.hidden && !e.target.closest('#langMenu, .lang')) E.langMenu.hidden = true;
    if (!E.clockPop.hidden && !e.target.closest('#clockPop, #clockBtn')) Clock.close();
    if (!E.updPop.hidden && !e.target.closest('#updPop, #updBtn') && !Upd.running) Upd.close();
  });

  // reloj, actualizaciones y NASA
  E.clockBtn.onclick = () => E.clockPop.hidden ? Clock.open() : Clock.close();
  E.cpSync.onclick = async () => { E.cpSrc.textContent = 'Sincronizando…'; await Clock.load(true); Clock.details(); toast(Clock.st?.ok ? 'Hora sincronizada con ' + Clock.st.fuente : 'No pude sincronizar la hora.'); };
  E.cp24.onclick = () => { P.reloj24 = P.reloj24 === false; saveP(); Clock.paint(); Clock.details(); };
  E.updBtn.onclick = () => Upd.runAll();
  E.updAll.onclick = () => Upd.runAll();
  E.updClose.onclick = () => Upd.close();
  E.nasaCap.onclick = () => Nasa.open();
  E.nasaClose.onclick = () => E.nasaDlg.close();
  E.nasaWeb.onclick = () => Nasa.web();
  E.nasaTr.onclick = () => {
    const t = Nasa.info?.explanation; if (!t) return;
    E.nasaDlg.close(); newSession();
    E.src.value = t.slice(0, 5000); syncInputUI(); translate({force: true});
  };
  E.nasaDlg.addEventListener('click', e => { if (e.target === E.nasaDlg) E.nasaDlg.close(); });

  E.list.onclick = e => {
    const o = e.target.closest('[data-open]'); if (o) { openSession(o.dataset.open); return; }
    const d = e.target.closest('[data-del]'); if (d) deleteSession(d.dataset.del);
  };
  E.q.addEventListener('input', renderList);
  E.sideToggle.onclick = () => narrow() ? setSide(false) : setSide(E.app.classList.contains('collapsed'));
  E.menuBtn.onclick = () => setSide(true);
  E.scrim.onclick = () => setSide(false);
  E.setBtn.onclick = () => openSettings();
  E.engineBtn.onclick = () => openSettings();

  // la clave de Ollama pegada en la tarjeta de inicio: se guarda y, si hay texto, se traduce de una vez
  E.outBody.addEventListener('submit', async e => {
    const f = e.target.closest('[data-quick]');
    if (!f) return;
    e.preventDefault();
    const problema = await usarClaveNube(f.clave.value, f.querySelector('button'));
    if (problema) { showSetup(problema); E.outBody.querySelector('[data-quick] input')?.focus(); return; }
    toast(NUBE.err || 'Listo: la IA ya corre en la nube de Ollama.', {ms: NUBE.err ? 7000 : 4200});
    if (E.src.value.trim()) translate({force: true}); else { showEmpty(); E.src.focus(); }
  });
  E.outBody.addEventListener('click', e => {
    const a = e.target.closest('[data-alt]'); if (!a) return;
    const r = CUR?.result; const alt = r?.alternativas[+a.dataset.alt];
    if (alt) TTS.speak(alt.texto, r.idioma_destino || 'en', a);
  });
  E.nivBody.addEventListener('click', e => {
    const b = e.target.closest('[data-niv]'); if (!b) return;
    const d = nivCtl && nivParcial ? nivParcial : CUR?.niv?.data; if (!d) return;
    const [k, i] = b.dataset.niv.split('-'), f = d.frases[+i];
    const t = k === 'o' ? d.otras[+i]?.texto : k === 'b' ? f?.basico : f?.avanzado;
    if (t) TTS.speak(t, 'en', b);
  });
  E.nivMore.onclick = () => loadNiveles({otras: true});
  E.cards.addEventListener('click', e => {
    const b = e.target.closest('[data-say]'); if (!b) return;
    const [bi, i] = b.dataset.say.split('-').map(Number);
    const ex = b.dataset.say.startsWith('p-') ? exParcial[+b.dataset.say.slice(2)] : CUR?.ex?.[bi]?.list?.[i]; if (!ex) return;
    TTS.speak(b.dataset.l === 'en' ? ex.ingles : ex.espanol, b.dataset.l, b);
  });
  document.addEventListener('click', e => {
    const a = e.target.closest('[data-act]'); if (!a) return;
    const act = a.dataset.act;
    if (act === 'nube-crear') { openExternal('https://ollama.com/settings/keys'); return; }
    if (act === 'ajustes') openSettings(); else if (act === 'reintentar') translate({force: true}); else if (act === 'ex-retry') loadExamples(); else if (act === 'niv-retry') loadNiveles(); else if (act === 'tr-ia') translate({force: true, ia: true}); else if (act === 'rev-usar') usarRevision(true); else if (act === 'rev-edge') usarRevision(false); else if (act === 'ollama-web') openExternal('https://ollama.com/download');
  });

  // ajustes
  E.setClose.onclick = () => E.setDlg.close();
  E.readyGo.onclick = () => E.setDlg.close();
  E.setDlg.addEventListener('close', () => {
    clearInterval(olPoll);
    if (!P.setupDone) { P.setupDone = true; saveP(); }
    updateEngineUI();
    if (ready() && E.src.value.trim() && !CUR?.result) translate({force: true});
  });
  E.setDlg.addEventListener('click', e => { if (e.target === E.setDlg) E.setDlg.close(); });
  E.provLocal.onclick = () => { P.prov = 'local'; saveP(); lastSig = ''; syncSettings(); olRefresh(true); updateEngineUI(); };
  E.provClaude.onclick = () => { P.prov = 'claude'; saveP(); lastSig = ''; syncSettings(); updateEngineUI(); };
  E.provNube.onclick = () => { P.prov = 'nube'; E.welcomeNube.hidden = true; saveP(); lastSig = ''; syncSettings(); updateEngineUI(); nubeRefresh({forzar: true}); olRefresh(); if (P.edgeTr) checkEdgeTr(); if (!ST.nubeClave) setTimeout(() => E.nubeIn.focus(), 50); };
  E.nubeSave.onclick = guardarNube;
  E.nubeIn.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); guardarNube(); } });
  E.nubeGet.onclick = () => openExternal('https://ollama.com/settings/keys');
  E.nubeDel.onclick = async () => {
    try { await api('/api/nube/clave', {method: 'DELETE'}); ST = await api('/api/estado'); NUBE.saldo = null; NUBE.err = ''; toast('Borré la clave de Ollama de esta PC.'); }
    catch (e) { toast(friendlyError(e).message); }
    renderNube(); updateEngineUI(); renderReady();
  };
  E.nubeModel.onchange = () => { P.nubeModelo = E.nubeModel.value; saveP(); lastSig = ''; renderNube(); updateEngineUI(); };
  E.welcomeNube.onclick = () => { E.welcomeNube.hidden = true; E.provNube.click(); };   // «Tengo una clave de Ollama»
  document.querySelectorAll('.seg[data-pref]').forEach(seg => seg.addEventListener('click', e => {
    const b = e.target.closest('button[data-v]'); if (!b) return;
    const k = seg.dataset.pref; P[k] = k === 'nEj' ? +b.dataset.v : b.dataset.v;
    saveP(); syncSettings(); updateEngineUI(); fillVoices();
    if (k === 'marco') Frame.apply();
    if (k === 'varEn') loadNiveles();                     // «avanzado» cambia entre EE. UU. y Reino Unido
  }));
  E.autoTg.onclick = () => { P.auto = !P.auto; saveP(); syncSettings(); };
  E.edgeTg.onclick = () => { P.edgeTr = !P.edgeTr; saveP(); syncSettings(); if (P.edgeTr) checkEdgeTr(); lastSig = ''; };
  E.edgeGet.onclick = () => EdgeTr.descargar();
  E.ocrTg.onclick = () => { P.ocrWin = !P.ocrWin; saveP(); syncSettings(); };
  E.revTg.onclick = () => { P.revisar = !P.revisar; saveP(); syncSettings(); };
  E.corrTg.onclick = () => { P.corregir = !P.corregir; saveP(); syncSettings(); if (!P.corregir) hideCorr(); };
  E.nivTg.onclick = () => {
    P.niveles = !P.niveles; saveP(); syncSettings();
    if (!P.niveles) nivCtl?.abort();
    loadNiveles();
  };
  E.vel.oninput = () => { P.vel = +E.vel.value; E.velTx.textContent = Math.round(P.vel * 100) + '%'; saveP(); };
  E.vozEs.onchange = () => { P.vozEs = E.vozEs.value; saveP(); };
  E.vozEn.onchange = () => { P.vozEn = E.vozEn.value; saveP(); };
  E.testEs.onclick = () => TTS.speak('Hola, así sueno cuando leo tus traducciones en español.', 'es', E.testEs);
  E.testEn.onclick = () => TTS.speak('Hi! This is how I sound when I read your translations in English.', 'en', E.testEn);
  E.olGet.onclick = () => openExternal('https://ollama.com/download');
  E.olStart.onclick = () => startOllama();
  E.olInstall.onclick = () => installOllama(OLI.descargado && !ST.ollamaInstalado ? 'descargas' : 'internet');
  E.olPick.onclick = () => E.olFile.click();
  E.olFile.onchange = () => {
    const f = E.olFile.files[0]; E.olFile.value = '';
    if (!f) return;
    if (!/\.exe$/i.test(f.name)) { toast('Elige el instalador de Ollama: el archivo OllamaSetup.exe.'); return; }
    installOllama('archivo', f);
  };
  E.olRetry.onclick = async () => {
    try { const st = await api('/api/estado'); if (st) ST.ollamaInstalado = !!st.ollamaInstalado; } catch {}
    const ok = await olRefresh(true);
    if (!ok) olInstallerInfo();
    toast(ok ? 'Ollama encontrado.' : ST.ollamaInstalado ? 'Ollama está instalado pero no responde. Pulsa «Abrir Ollama».'
      : ST.plataforma === 'windows' ? 'Todavía no está instalado. Pulsa «Instalar Ollama».' : 'Todavía no encuentro Ollama.');
  };
  E.pullErrCopy.onclick = () => copyText(E.pullErrCmd.textContent).then(() => toast('Comando copiado. Pégalo en PowerShell y presiona Enter.'));
  E.olQuick.onclick = () => chooseModel('olMain', 'gemma3:4b', {confirmado: true});
  E.olMain.onchange = () => chooseModel('olMain', E.olMain.value);
  E.olTr.onchange = () => chooseModel('olTr', E.olTr.value);
  E.pullStop.onclick = () => pulling?.abort();
  E.keyGet.onclick = () => openExternal('https://platform.claude.com/settings/keys');
  E.keyIn.addEventListener('keydown', e => { if (e.key === 'Enter') E.keySave.click(); });
  E.keySave.onclick = async () => {
    const k = E.keyIn.value.trim(); if (!k) { E.keyIn.focus(); return; }
    E.keySave.disabled = true;
    try {
      const r = await api('/api/clave', {method: 'POST', body: {clave: k}});
      ST.tieneClave = true; ST.pista = r.pista; ST.claveDe = 'app'; E.keyIn.value = '';
      renderKey(); E.keyStatus.textContent = 'Verificando la clave…';
      try { await api('/api/clave/probar', {method: 'POST'}); E.keyDot.className = 'dot ok'; E.keyStatus.textContent = `Clave verificada ${ST.pista}`; }
      catch (e) { E.keyDot.className = 'dot warn'; E.keyStatus.textContent = e.status === 401 ? 'Anthropic rechazó la clave. Revisa que esté completa.' : 'Guardada, pero no pude verificarla: ' + friendlyError(e).message; }
      updateEngineUI(); renderReady();
    } catch (e) { toast(e.message || 'No pude guardar la clave.'); }
    finally { E.keySave.disabled = false; }
  };
  E.keyDel.onclick = async () => { try { await api('/api/clave', {method: 'DELETE'}); ST.tieneClave = false; ST.pista = ''; renderKey(); updateEngineUI(); renderReady(); toast('Clave borrada de esta PC.'); } catch (e) { toast(e.message); } };
  E.swatches.onclick = e => {
    const del = e.target.closest('[data-del]'); if (del) { delFondo(del.dataset.del); return; }
    if (e.target.closest('[data-add]')) { E.wallFile.click(); return; }
    const b = e.target.closest('[data-w]'); if (!b) return;
    const k = b.dataset.w;
    P.fondo = k; saveP(); applyWall(); renderSwatches();
    if (k === 'nasa' && !Nasa.info) Nasa.load();
  };
  E.wallFile.onchange = async () => {
    const f = E.wallFile.files[0]; E.wallFile.value = ''; if (!f) return;
    try { await addFondo(f); }
    catch (e) { toast(e.message || 'No pude usar esa imagen.'); }
  };
  E.nasaHD.onclick = async () => {
    try { const r = await api('/api/nasa/ajustes', {method: 'POST', body: {hd: !ST.nasaHD}}); ST.nasaHD = r.hd; syncSettings(); Nasa.load(true); }
    catch (e) { toast(e.message); }
  };
  E.memClear.onclick = () => { M = {items: {}}; saveM(); syncSettings(); updateExSub(); toast('Listo: olvidé los ejemplos vistos.'); };
  let armed = 0;
  E.sessClear.onclick = () => {
    if (!SESS.length) { toast('No hay traducciones para borrar.'); return; }
    if (Date.now() - armed > 4000) { armed = Date.now(); E.sessClear.textContent = '¿Seguro? Haz clic otra vez'; setTimeout(() => { E.sessClear.textContent = 'Borrar todas las traducciones'; }, 4000); return; }
    armed = 0; E.sessClear.textContent = 'Borrar todas las traducciones';
    const l = aPapelera([...SESS]);                           // van a la papelera: ahí se recuperan o se borran para siempre
    toast(`Moví ${cuantas(l.length)} a la papelera.`, {action: 'Deshacer', fn: () => restaurar(l)});
  };
  E.papOpen.onclick = () => openPap();
  E.papBtn.onclick = () => openPap();
  E.papClose.onclick = () => E.papDlg.close();
  E.papDlg.addEventListener('click', e => { if (e.target === E.papDlg) E.papDlg.close(); });
  E.papQ.addEventListener('input', renderPap);
  for (const el of [E.papFecha, E.papDesde, E.papHasta]) el.addEventListener('change', renderPap);
  E.papList.addEventListener('change', e => {
    const c = e.target.closest('[data-pap]'); if (!c) return;
    if (c.checked) Pap.sel.add(c.dataset.pap); else Pap.sel.delete(c.dataset.pap);
    pintarSel();
  });
  E.papTodas.onchange = () => { const vis = papVisibles(); if (E.papTodas.checked) vis.forEach(s => Pap.sel.add(s.id)); else Pap.sel.clear(); renderPap(); };
  E.papRest.onclick = () => {
    const l = restaurar(PAP.filter(s => Pap.sel.has(s.id))); Pap.sel.clear(); renderPap();
    if (l.length) toast(l.length === 1 ? 'Restauré la traducción.' : `Restauré ${l.length} traducciones.`);
  };
  E.papDel.onclick = () => armar(E.papDel, `¿Borrar ${cuantas(Pap.sel.size)} para siempre? Clic otra vez`, () => {
    const n = borrarParaSiempre(PAP.filter(s => Pap.sel.has(s.id))); toast(`Borré ${cuantas(n)} para siempre.`);
  });
  E.papFiltro.onclick = () => armar(E.papFiltro, `¿Borrar ${cuantas(papVisibles().length)} para siempre? Clic otra vez`, () => {
    const n = borrarParaSiempre(papVisibles()); toast(`Borré ${cuantas(n)} para siempre.`);
  });
  E.papVaciar.onclick = () => armar(E.papVaciar, `¿Borrar ${PAP.length === 1 ? 'la traducción' : 'las ' + PAP.length} para siempre? Clic otra vez`, () => {
    const n = borrarParaSiempre([...PAP]); toast(`Vacié la papelera: borré ${cuantas(n)} para siempre.`);
  });
  E.corrUndo.onclick = () => undoCorr();
  E.olList.onclick = e => { const b = e.target.closest('[data-olrm]'); if (b) quitarModelo(b.dataset.olrm, b); };
  E.olConfirm.onclick = e => {
    if (e.target.closest('[data-olbajar]') && olConfirmar) chooseModel(olConfirmar.pref, olConfirmar.name, {confirmado: true});
    else if (e.target.closest('[data-olno]')) { olConfirmar = null; renderOllamaCfg(); }
  };
  E.olVel.onclick = e => { if (e.target.closest('[data-olrapido]')) chooseModel('olMain', 'gemma3:4b', {confirmado: true}); if (e.target.closest('[data-anube]')) E.provNube.click(); };

  // imágenes: pegar y arrastrar
  document.addEventListener('paste', e => { const f = [...(e.clipboardData?.files || [])].find(x => /^image\//.test(x.type)); if (f) { e.preventDefault(); translateImage(f); } });
  let depth = 0;
  const hasFiles = e => [...(e.dataTransfer?.types || [])].includes('Files');
  addEventListener('dragenter', e => { if (hasFiles(e)) { depth++; E.drop.classList.add('on'); e.preventDefault(); } });
  addEventListener('dragover', e => { if (hasFiles(e)) e.preventDefault(); });
  addEventListener('dragleave', e => { if (hasFiles(e) && --depth <= 0) { depth = 0; E.drop.classList.remove('on'); } });
  addEventListener('drop', e => {
    if (!hasFiles(e)) return;
    e.preventDefault(); depth = 0; E.drop.classList.remove('on');
    const f = [...(e.dataTransfer?.files || [])].find(x => /^image\//.test(x.type));
    if (f) translateImage(f); else toast('Suelta una imagen (JPG, PNG, WebP…).');
  });

  // atajos
  addEventListener('keydown', e => {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') { e.preventDefault(); translate({force: true}); }
    else if ((e.ctrlKey || e.metaKey) && !e.shiftKey && (e.key === 'b' || e.key === 'B')) { e.preventDefault(); narrow() ? setSide(!E.app.classList.contains('drawer')) : setSide(E.app.classList.contains('collapsed')); }
    else if (e.altKey && (e.key === 'n' || e.key === 'N')) { e.preventDefault(); newSession(); }
    else if (e.key === 'Escape') { if (!E.langMenu.hidden) E.langMenu.hidden = true; else if (!E.clockPop.hidden) Clock.close(); else if (!E.updPop.hidden) Upd.close(); else if (Dict.on) Dict.stop(); else TTS.stop(); if (narrow()) setSide(false); }
  });

  // reflejo de luz que sigue al puntero, solo en el vidrio que está debajo
  let raf = 0, px = 0, py = 0, tgt = null, lit = null;
  addEventListener('pointermove', e => {
    px = e.clientX; py = e.clientY; tgt = e.target;
    if (raf) return;
    raf = requestAnimationFrame(() => {
      raf = 0;
      const g = tgt?.closest?.('.glass');
      if (lit && lit !== g) { lit.style.removeProperty('--gx'); lit.style.removeProperty('--gy'); }
      lit = g;
      if (g) { const b = g.getBoundingClientRect(); g.style.setProperty('--gx', (px - b.left) + 'px'); g.style.setProperty('--gy', (py - b.top) + 'px'); }
    });
  }, {passive: true});
  addEventListener('resize', () => { autosize(); lastAlign = ''; });
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'hidden') flushSaves(); });
  addEventListener('pagehide', () => { flushSaves(); try { navigator.sendBeacon('/api/adios?t=' + TOKEN); } catch {} });
}

// ---------- la barra de idiomas se pliega al bajar ----------
// Al hacer scroll hacia abajo, la barra (idiomas, «Actualizar» y la hora) se pliega hacia arriba
// para no tapar lo que lees; al subir, o arriba del todo, vuelve. No se pliega mientras tiene un
// menú abierto, ni por un scroll que no hiciste tú (la página que se acomoda sola al cargar algo).
const Barra = {
  st: {y: 0, acc: 0, oculta: false}, tUsuario: -1e9,
  bind() {
    const main = E.main, marca = () => { this.tUsuario = performance.now(); };
    for (const t of ['wheel', 'touchmove', 'pointerdown']) main.addEventListener(t, marca, {passive: true});
    main.addEventListener('pointermove', e => { if (e.buttons) marca(); }, {passive: true});   // arrastrar la barra de scroll
    document.addEventListener('keydown', marca, {passive: true});                                // flechas, Av Pág, espacio…
    main.addEventListener('scroll', () => this.mover(), {passive: true});
    E.topBar.addEventListener('focusin', e => { if (e.target.matches(':focus-visible')) this.mostrar(); });
  },
  ocupada() { return !E.langMenu.hidden || !E.clockPop.hidden || !E.updPop.hidden; },
  mover() {
    const n = plegarBarra(this.st, E.main.scrollTop, E.topBar.offsetHeight);
    if (n.oculta && !this.st.oculta && (this.ocupada() || performance.now() - this.tUsuario > 900)) n.oculta = false;
    this.st = n; this.pintar();
  },
  mostrar() { if (!this.st.oculta) return; this.st = {...this.st, acc: 0, oculta: false}; this.pintar(); },
  pintar() { E.topBar.classList.toggle('plegada', this.st.oculta); },
};

// Los idiomas van al centro de la ventana (debajo del título), sin tapar el botón del panel ni
// «Actualizar»: se corren lo que haga falta y se recalcula cuando algo cambia de tamaño.
function centerCaps() {
  const caps = document.querySelector('.top .caps'); if (!caps) return;
  caps.style.transform = '';
  if (innerWidth <= 560) return;                     // en pantallas angostas van en su propia fila
  const r = caps.getBoundingClientRect();
  const min = E.menuBtn.offsetParent ? E.menuBtn.getBoundingClientRect().right + 10 : document.querySelector('.top').getBoundingClientRect().left;
  const max = E.updBtn.getBoundingClientRect().left - 10 - r.width;
  const left = Math.min(Math.max(innerWidth / 2 - r.width / 2, min), max);
  if (Math.abs(left - r.left) >= 1) caps.style.transform = `translateX(${Math.round(left - r.left)}px)`;
}

// ---------- inicio ----------
async function init() {
  bind(); bindFrame(); Barra.bind(); showEmpty(); renderExamples(); renderNiveles(); syncInputUI();
  Clock.start(); Clock.load();
  try {
    const [st, p, s, m] = await Promise.all([
      api('/api/estado'),
      api('/api/datos/preferencias').catch(() => null),
      api('/api/sesiones').catch(() => null),
      api('/api/datos/memoria').catch(() => null)]);
    ST = st || {};
    if (p && typeof p === 'object' && !Array.isArray(p)) { P = migratePrefs(p); if (p.prefVer !== P.prefVer) saveP(); }
    const todas = (Array.isArray(s) ? s.filter(x => x && x.id) : []);
    SESS = todas.filter(x => !x.borrada).sort((a, b) => fechaDe(b) - fechaDe(a));
    PAP = todas.filter(x => x.borrada);
    M = m && typeof m === 'object' && m.items ? m : {items: {}};
  } catch { toast('No pude conectar con el motor del Traductor. Ciérralo y vuelve a abrirlo.'); }
  if (!narrow() && P.side === 'closed') { E.app.classList.add('collapsed'); sideLabel(false); }
  await loadFondos();
  applyWall(); updateLangUI(); renderList(); pintarPap(); TTS.init(); Mic.init(); updateEngineUI(); Clock.paint();
  if (viaOllama(P) && P.edgeTr) checkEdgeTr();                   // ¿Edge ya tiene su traductor? (no descarga nada)
  if (P.prov === 'nube') { nubeRefresh({forzar: true}); olRefresh(); }   // modelos y saldo; la PC, de respaldo
  if (ST.versionVieja) toast(`Sigue abierta una ventana del Traductor ${ST.versionVieja}. Ciérrala: esta es la ${ST.version}.`, {ms: 15000});
  centerCaps();
  try { new ResizeObserver(() => centerCaps()).observe(document.querySelector('.top')); } catch {}
  document.fonts?.ready.then(centerCaps);
  Frame.apply();
  Nasa.load();
  setInterval(() => Nasa.load(), 60 * 60e3);
  beat(); setInterval(beat, 15000);
  if (P.prov === 'local') {
    const ok = await olRefresh();
    if (ok && OL.models.some(x => x.name === P.olMain)) warmUp();
    else if (!ok && ST.ollamaInstalado) {
      olAutoTried = true;
      startOllama({silent: true}).then(up => { if (up && OL.models.some(x => x.name === P.olMain)) warmUp(); });
    }
  }
  setTimeout(() => Upd.check(), 15000);
  setInterval(() => Upd.check(), 6 * 3600e3);
  if (!P.setupDone || !ready()) openSettings(!P.setupDone);
  else E.src.focus();
  // Una sola vez, a quien ya traducía con la IA de su PC: ahora basta su clave de Ollama.
  if (P.setupDone && P.prov === 'local' && ready() && !ST.nubeClave && !P.avisoNube) {
    P.avisoNube = 1; saveP();
    setTimeout(() => toast('Nuevo: traduce más rápido con tu clave de Ollama, sin descargar modelos.',
      {action: 'Usar mi clave', ms: 12000, fn: () => { openSettings(); E.provNube.click(); }}), 1200);
  }
}
init();
