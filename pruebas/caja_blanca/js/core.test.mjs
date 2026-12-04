// Pruebas de CAJA BLANCA (JavaScript): lógica pura de web/core.js con el ejecutor de Node.
// Ejecutar:  node --test pruebas/caja_blanca/js/core.test.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import * as C from '../../../web/core.js';

const P0 = {...C.DEF};
const seeded = (seed = 1) => () => { seed = (seed * 16807) % 2147483647; return (seed - 1) / 2147483646; };
const FORBIDDEN = ['minLength', 'maxLength', 'maxItems', 'minimum', 'maximum', 'multipleOf', 'oneOf', 'not'];
function schemaErrors(s, path = '$') {
  const errs = [];
  if (Array.isArray(s)) s.forEach((v, i) => errs.push(...schemaErrors(v, `${path}[${i}]`)));
  else if (s && typeof s === 'object') {
    for (const k of Object.keys(s)) if (FORBIDDEN.includes(k)) errs.push(`${path}.${k}`);
    if (s.type === 'object') {
      if (s.additionalProperties !== false) errs.push(`${path}: additionalProperties`);
      for (const r of s.required || []) if (!(r in (s.properties || {}))) errs.push(`${path}: required ${r}`);
    }
    for (const [k, v] of Object.entries(s)) if (v && typeof v === 'object') errs.push(...schemaErrors(v, `${path}.${k}`));
  }
  return errs;
}

test('CB-J001 esc escapa HTML peligroso', () => {
  assert.equal(C.esc(`<img src=x onerror="a('b')">&`), '&lt;img src=x onerror=&quot;a(&#39;b&#39;)&quot;&gt;&amp;');
  assert.equal(C.esc(null), '');
});
test('CB-J002 plain quita las marcas [[ ]]', () => assert.equal(C.plain('I [[look forward to]] it'), 'I look forward to it'));
test('CB-J003 clip recorta con puntos suspensivos', () => { assert.equal(C.clip('abcdef', 3), 'abc…'); assert.equal(C.clip('ab', 3), 'ab'); });
test('CB-J004 shuffle conserva los elementos y es reproducible con semilla', () => {
  const a = C.shuffle([1, 2, 3, 4, 5], seeded(7)), b = C.shuffle([1, 2, 3, 4, 5], seeded(7));
  assert.deepEqual(a, b); assert.deepEqual([...a].sort(), [1, 2, 3, 4, 5]);
});
test('CB-J005 guessLang detecta español por acentos y palabras', () => {
  assert.equal(C.guessLang('¿Dónde está el baño?'), 'es');
  assert.equal(C.guessLang('quiero una pizza con queso para la cena'), 'es');
});
test('CB-J006 guessLang detecta inglés y devuelve null si no sabe', () => {
  assert.equal(C.guessLang("I'm looking forward to it"), 'en');
  assert.equal(C.guessLang('the cat is on the table'), 'en');
  assert.equal(C.guessLang(''), null);
  assert.equal(C.guessLang('12345'), null);
});
test('CB-J007 termKey normaliza mayúsculas, espacios y puntuación', () => {
  assert.equal(C.termKey('  ¡Look   Forward to!  '), 'look forward to');
  assert.equal(C.termKey('x'.repeat(200)).length, 120);
});
test('CB-J008 sigFor cambia cuando cambia el motor o la variante', () => {
  const a = C.sigFor('hola', P0), b = C.sigFor('hola', {...P0, varEs: 'es'}), c = C.sigFor('hola', {...P0, prov: 'claude'});
  assert.notEqual(a, b); assert.notEqual(a, c); assert.equal(a, C.sigFor('hola', {...P0}));
});
test('CB-J009 normResult limpia y completa el resultado', () => {
  const r = C.normResult({traduccion: '  Hola ', alternativas: [{texto: 'a', matiz: 'x'}, {matiz: 'sin texto'}, null, {texto: 'b'}, {texto: 'c'}, {texto: 'd'}, {texto: 'e'}], notas: ['', ' n1 '], terminos_clave: 'no-arreglo'});
  assert.equal(r.traduccion, 'Hola');
  assert.equal(r.alternativas.length, 4);
  assert.deepEqual(r.notas, ['n1']);
  assert.deepEqual(r.terminos_clave, []);
});
test('CB-J010 normResult conserva la base al completar matices', () => {
  const base = C.normResult({idioma_origen: 'en', traduccion: 'Hola'});
  const r = C.normResult({tipo: 'Phrasal verb'}, base);
  assert.equal(r.traduccion, 'Hola'); assert.equal(r.idioma_origen, 'en'); assert.equal(r.tipo, 'Phrasal verb');
});
test('CB-J011 normExamples descarta ejemplos vacíos', () => {
  assert.equal(C.normExamples({ejemplos: [{ingles: 'a'}, {ingles: ''}, null, {espanol: 'x'}]}).length, 1);
  assert.deepEqual(C.normExamples(null), []);
});
test('CB-J012 partialField lee un campo completo', () => assert.equal(C.partialField('{"traduccion": "Hola mundo", "x":1}', 'traduccion'), 'Hola mundo'));
test('CB-J013 partialField lee un campo que todavía se está escribiendo', () => assert.equal(C.partialField('{"traduccion":"Tengo muchas ga', 'traduccion'), 'Tengo muchas ga'));
test('CB-J014 partialField decodifica escapes y unicode', () => {
  assert.equal(C.partialField('{"t":"a\\nb \\"c\\" \\u00e1"}', 't'), 'a\nb "c" á');
  assert.equal(C.partialField('{"t":"incompleto \\u00', 't'), 'incompleto ');
});
test('CB-J015 partialField devuelve null si no existe la clave', () => assert.equal(C.partialField('{"otra":"x"}', 'traduccion'), null));
test('CB-J016 parseJSON acepta JSON limpio, con bloque de código o con texto alrededor', () => {
  assert.deepEqual(C.parseJSON('{"a":1}'), {a: 1});
  assert.deepEqual(C.parseJSON('```json\n{"a":2}\n```'), {a: 2});
  assert.deepEqual(C.parseJSON('Aquí está: {"a":3} listo'), {a: 3});
});
test('CB-J017 parseJSON lanza un error amigable si no puede leer', () => {
  assert.throws(() => C.parseJSON('nada'), e => e.friendly && /No pude leer/.test(e.message));
  assert.throws(() => C.parseJSON('{"a":', true), e => /incompleta/.test(e.message));
});
test('CB-J018 countExamples cuenta ejemplos parciales', () => assert.equal(C.countExamples('{"ejemplos":[{"ingles":"a"},{"ingles" :"b"'), 2));

const statusCases = [
  [401, /clave de API no es válida/], [403, /permiso/], [404, /no está disponible/], [413, /demasiado grande/],
  [429, /Demasiadas solicitudes/], [529, /saturado/], [503, /saturado/], [502, /Sin conexión/],
];
statusCases.forEach(([s, re], i) => test(`CB-J0${19 + i} friendlyError traduce el código ${s}`, () => {
  const e = C.friendlyError(Object.assign(new Error('x'), {status: s}));
  assert.ok(e.friendly); assert.match(e.message, re);
}));
test('CB-J027 friendlyError detecta saldo agotado y falta de clave', () => {
  assert.match(C.friendlyError(Object.assign(new Error('Your credit balance is too low'), {status: 400})).message, /saldo/);
  const e = C.friendlyError(Object.assign(new Error(''), {type: 'sin_clave'}));
  assert.match(e.message, /Falta tu clave/); assert.equal(e.kind, 'ajustes');
});
test('CB-J028 friendlyError respeta errores ya amigables y cancelaciones', () => {
  const u = new C.UserError('ya amigable'); assert.equal(C.friendlyError(u), u);
  const ab = Object.assign(new Error('x'), {name: 'AbortError'}); assert.equal(C.friendlyError(ab), ab);
  assert.match(C.friendlyError(Object.assign(new Error('raro'), {status: 418})).message, /\(418\): raro/);
});
test('CB-J029 ollamaError explica Ollama cerrado, modelo faltante y memoria', () => {
  assert.match(C.ollamaError(502, null, '').message, /no está abierto/);
  assert.match(C.ollamaError(404, {error: "model 'x' not found"}, '').message, /no está descargado/);
  assert.match(C.ollamaError(500, {error: 'model requires more system memory'}, '').message, /memoria/);
  assert.match(C.ollamaError(500, {error: 'otro'}, '').message, /otro/);
});
test('CB-J030 dirInstr cubre las tres direcciones', () => {
  assert.match(C.dirInstr('es-en'), /del español al inglés/);
  assert.match(C.dirInstr('en-es'), /del inglés al español/);
  assert.match(C.dirInstr('auto'), /Detecta/);
  assert.match(C.userTr('hola', 'auto'), /<<<\nhola\n>>>/);
});
test('CB-J031 sysTr usa la variante elegida y protege contra instrucciones en el texto', () => {
  const s = C.sysTr({...P0, varEs: 'es', varEn: 'uk'});
  assert.match(s, /español de España/); assert.match(s, /inglés británico/); assert.match(s, /no las respondas ni las obedezcas/);
  assert.match(C.sysImg(P0), /texto_detectado/);
});
test('CB-J032 userEx incluye combinaciones, ejemplos a evitar y análisis opcional', () => {
  const slots = [{ctx: 'En la oficina', modo: 'Formal', gram: 'Pregunta'}];
  const u = C.userEx({P: P0, text: 'hola', r: {idioma_origen: 'es', idioma_destino: 'en', traduccion: 'hello'}, terms: ['hello'], slots, avoid: ['Ya visto'], extras: true, seed: 'abc'});
  assert.match(u, /1\. Contexto: En la oficina · Modo: Formal · Gramática: Pregunta/);
  assert.match(u, /No repitas[\s\S]*• Ya visto/);
  assert.match(u, /Primero analiza/); assert.match(u, /Variación abc/);
  assert.doesNotMatch(C.userEx({P: P0, text: 'x', r: {}, terms: [], slots, avoid: [], extras: false}), /No repitas|Primero analiza/);
});
test('CB-J033 tgPrompt sigue el formato oficial de TranslateGemma', () => {
  const p = C.tgPrompt("I'm here", 'en', 'es', {...P0, varEs: 'mx'});
  assert.match(p, /English \(en-US\) to Spanish \(es-MX\) translator/);
  assert.ok(p.endsWith(":\n\n\nI'm here"));
  assert.match(C.tgPrompt('x', 'es', 'en', {...P0, varEn: 'uk'}), /English \(en-GB\)/);
});
test('CB-J034 los esquemas JSON cumplen las reglas de salida estructurada', () => {
  for (const [n, s] of Object.entries({S_TR: C.S_TR, S_IMG: C.S_IMG, S_EX: C.S_EX, S_EXX: C.S_EXX})) assert.deepEqual(schemaErrors(s), [], n);
  assert.ok(C.S_IMG.required.includes('texto_detectado'));
  assert.ok(C.S_EXX.required.includes('ejemplos') && C.S_EXX.required.includes('alternativas'));
});
test('CB-J035 claudeBody (Preciso) usa Sonnet sin razonamiento previo y sin temperature', () => {
  const b = C.claudeBody({engine: C.engineFor({...P0, motor: 'preciso'}), system: 's', user: 'u', schema: C.S_TR, maxTokens: 100});
  assert.equal(b.model, 'claude-sonnet-5-5'); assert.deepEqual(b.thinking, {type: 'between_tools'});
  assert.equal(b.output_config.effort, 'medium'); assert.equal(b.output_config.format.type, 'json_schema');
  assert.ok(!('temperature' in b) && b.stream === true);
});
test('CB-J036 claudeBody (Rápido y Experto) ajusta modelo, razonamiento y límite', () => {
  const r = C.claudeBody({engine: C.engineFor({...P0, motor: 'rapido'}), system: 's', user: 'u', schema: C.S_TR, maxTokens: 100});
  assert.equal(r.model, 'claude-haiku-5-5'); assert.deepEqual(r.thinking, {type: 'disabled'}); assert.equal(r.output_config.effort, 'low');
  const x = C.claudeBody({engine: C.engineFor({...P0, motor: 'experto'}), system: 's', user: 'u', schema: C.S_TR, maxTokens: 100});
  assert.equal(x.model, 'claude-opus-5-5'); assert.ok(!('thinking' in x)); assert.equal(x.max_tokens, 400);
});
test('CB-J037 claudeBody pone la imagen antes del texto', () => {
  const b = C.claudeBody({engine: C.ENGINES.preciso, system: 's', user: 'u', images: [{mime: 'image/jpeg', b64: 'QUJD'}], schema: C.S_IMG, maxTokens: 10});
  assert.equal(b.messages[0].content[0].type, 'image'); assert.equal(b.messages[0].content[0].source.data, 'QUJD'); assert.equal(b.messages[0].content[1].text, 'u');
});
test('CB-J038 engineFor usa el modelo más reciente que encontró Actualizar', () => {
  const e = C.engineFor({...P0, motor: 'preciso', claudeModelos: {sonnet: 'claude-sonnet-6'}, claudeNombres: {sonnet: 'Claude Sonnet 6'}});
  assert.equal(e.model, 'claude-sonnet-6'); assert.equal(e.name, 'Claude Sonnet 6');
});
test('CB-J039 degradeClaudeBody quita parámetros que un modelo nuevo rechace', () => {
  const b = C.claudeBody({engine: C.ENGINES.preciso, system: 'sys', user: 'u', schema: C.S_TR, maxTokens: 10});
  assert.ok(!('thinking' in C.degradeClaudeBody(b, 400, 'thinking.type not supported', 'sys', C.S_TR)));
  const sinEffort = C.degradeClaudeBody({...b, thinking: undefined}, 400, 'effort is not supported', 'sys', C.S_TR);
  assert.ok(!('effort' in sinEffort.output_config));
  const sinFormato = C.degradeClaudeBody({model: 'm', output_config: {format: {}}}, 400, 'output_config.format: unknown field', 'sys', C.S_TR);
  assert.ok(!('output_config' in sinFormato)); assert.match(sinFormato.system, /Responde únicamente con un objeto JSON/);
  assert.equal(C.degradeClaudeBody(b, 500, 'thinking', 'sys', C.S_TR), null);
  assert.equal(C.degradeClaudeBody(b, 400, 'otra cosa', 'sys', C.S_TR), null);
});
test('CB-J040 claudeStreamStep arma el texto del flujo SSE', () => {
  let st = {text: '', stop: '', error: null};
  for (const l of ['event: x', 'data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"{\\"a\\""}}', 'data: {"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"zz"}}', 'data: no-json', 'data: {"type":"content_block_delta","delta":{"type":"text_delta","text":":1}"}}', 'data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}']) st = C.claudeStreamStep(st, l);
  assert.equal(st.text, '{"a":1}'); assert.equal(st.stop, 'end_turn');
  assert.equal(C.claudeStreamStep(st, 'data: {"type":"error","error":{"type":"overloaded_error"}}').error.type, 'overloaded_error');
});
test('CB-J041 ollamaBody pide JSON con el esquema y apaga el razonamiento solo si existe', () => {
  const b = C.ollamaBody({model: 'gemma3:4b', caps: ['completion', 'vision'], system: 's', user: 'u', images: [{b64: 'AA'}], schema: C.S_TR, temp: 0.2});
  assert.equal(b.format, C.S_TR); assert.deepEqual(b.messages[1].images, ['AA']); assert.ok(!('think' in b)); assert.equal(b.options.temperature, 0.2);
  assert.equal(C.ollamaBody({model: 'qwen3', caps: ['completion', 'thinking'], system: 's', user: 'u', schema: C.S_TR, temp: 0}).think, false);
});
test('CB-J042 ollamaStreamStep acumula, termina y reporta errores', () => {
  let st = {text: '', done: false, error: null};
  st = C.ollamaStreamStep(st, '{"message":{"content":"Ho"}}'); st = C.ollamaStreamStep(st, ''); st = C.ollamaStreamStep(st, '{"message":{"content":"la"},"done":true}');
  assert.equal(st.text, 'Hola'); assert.equal(st.done, true);
  assert.equal(C.ollamaStreamStep(st, '{"error":"sin memoria"}').error, 'sin memoria');
});
test('CB-J043 guessCaps reconoce modelos con visión', () => {
  assert.ok(C.guessCaps('gemma3:4b').includes('vision')); assert.ok(C.guessCaps('qwen2.5vl:3b').includes('vision')); assert.ok(!C.guessCaps('gemma3:1b').includes('vision'));
});
test('CB-J044 makeSlots da contextos y gramáticas distintos en cada tanda', () => {
  const s = C.makeSlots(6, {}, {}, seeded(3));
  assert.equal(new Set(s.map(x => x.ctx)).size, 6); assert.equal(new Set(s.map(x => x.gram)).size, 6);
});
test('CB-J045 makeSlots evita los contextos usados recientemente', () => {
  const recientes = C.CONTEXTOS.slice(0, 20);
  const s = C.makeSlots(4, {ctx: recientes}, {}, seeded(5));
  assert.ok(s.every(x => !recientes.includes(x.ctx)));
});
test('CB-J046 makeSlots respeta los filtros elegidos', () => {
  const s = C.makeSlots(3, {}, {ctx: 'En el banco', modo: 'Formal', gram: 'Pregunta'}, seeded(9));
  assert.ok(s.every(x => x.ctx === 'En el banco' && x.modo === 'Formal' && x.gram === 'Pregunta'));
});
test('CB-J047 remember guarda lo visto con límites', () => {
  const M = {items: {}};
  for (let i = 0; i < 10; i++) C.remember(M, 'k', [{ingles: `[[x]] ${i}a`}, {ingles: `${i}b`}, {ingles: `${i}c`}], [{ctx: 'a', gram: 'b', modo: 'c'}], i);
  assert.equal(M.items.k.ex.length, 24); assert.equal(M.items.k.n, 30); assert.equal(M.items.k.ex.at(-1), '9c'); assert.ok(!M.items.k.ex.some(x => x.includes('[[')));
  for (let i = 0; i < 205; i++) C.remember(M, 'k' + i, [{ingles: 'x'}], [], 100 + i);
  assert.equal(Object.keys(M.items).length, 200); assert.ok(!('k' in M.items));
});
test('CB-J048 hl resalta con marcas o, si faltan, busca el término', () => {
  assert.equal(C.hl('I [[look forward to]] it'), 'I <mark>look forward to</mark> it');
  assert.equal(C.hl('We LOOK FORWARD TO it', ['look forward to']), 'We <mark>LOOK FORWARD TO</mark> it');
  assert.equal(C.hl('sin coincidencia', ['zzz']), 'sin coincidencia');
});
test('CB-J049 hl no permite inyectar HTML', () => {
  assert.equal(C.hl('<script>x</script> [[<b>]]'), '&lt;script&gt;x&lt;/script&gt; <mark>&lt;b&gt;</mark>');
  assert.ok(!C.hl('<img onerror=alert(1)>', ['img']).includes('<img'));
});
test('CB-J050 timeAgo y groupOf agrupan por fecha', () => {
  const now = new Date(2026, 10, 21, 21, 0).getTime();
  assert.equal(C.timeAgo(now - 30e3, now), 'hace un momento'); assert.equal(C.timeAgo(now - 5 * 60e3, now), 'hace 5 min'); assert.equal(C.timeAgo(now - 3 * 3600e3, now), 'hace 3 h');
  assert.equal(C.groupOf(now - 3600e3, now), 'Hoy'); assert.equal(C.groupOf(now - 24 * 3600e3, now), 'Ayer');
  assert.equal(C.groupOf(now - 5 * 864e5, now), 'Últimos 7 días'); assert.equal(C.groupOf(now - 20 * 864e5, now), 'Últimos 30 días'); assert.equal(C.groupOf(now - 90 * 864e5, now), 'Anteriores');
});
test('CB-J051 clockParts muestra la hora corregida en 24 h y 12 h', () => {
  const ms = Date.UTC(2026, 10, 22, 3, 42, 7, 45);
  const p = C.clockParts(ms, {timeZone: 'America/Mexico_City'});
  assert.equal(p.time, '21:42:07'); assert.equal(p.millis, '045'); assert.match(p.long, /^Sábado, 21 de noviembre de 2026$/);
  assert.match(C.clockParts(ms, {h24: false, timeZone: 'America/Mexico_City'}).time, /09:42:07/);
});
test('CB-J052 msToNextSecond alinea el reloj al segundo exacto', () => {
  assert.equal(C.msToNextSecond(1000), 1000); assert.equal(C.msToNextSecond(1999), 1); assert.equal(C.msToNextSecond(1250), 750);
});
test('CB-J053 clockQuality clasifica la sincronización', () => {
  assert.equal(C.clockQuality(null).level, 'bad');
  assert.equal(C.clockQuality({ok: true, metodo: 'http', incertidumbre_ms: 40}).level, 'warn');
  const q = C.clockQuality({ok: true, metodo: 'ntp', incertidumbre_ms: 6.25});
  assert.equal(q.level, 'ok'); assert.match(q.label, /±6\.3 ms/);
});
test('CB-J054 compareVersions compara versiones semánticas', () => {
  assert.equal(C.compareVersions('v0.41.0', '0.40.14'), 1); assert.equal(C.compareVersions('0.40.14', '0.40.14'), 0); assert.equal(C.compareVersions('0.9.0', '0.10.0'), -1);
});
test('CB-J055 pendingUpdates junta lo que se puede actualizar', () => {
  const rep = {modelos: [{nombre: 'gemma3:4b', nueva: true}, {nombre: 'otro', nueva: false}], claude: {recientes: {sonnet: 'claude-sonnet-6', haiku: 'claude-haiku-5-5'}}, ollama: {nueva: true, ultima: '0.41.0'}};
  const p = C.pendingUpdates(rep, P0);
  assert.deepEqual(p.map(x => x.tipo).sort(), ['claude', 'modelo', 'ollama']);
  assert.equal(C.pendingUpdates(rep, {...P0, claudeModelos: {sonnet: 'claude-sonnet-6'}}).filter(x => x.tipo === 'claude').length, 0);
  assert.deepEqual(C.pendingUpdates(null, P0), []);
});
test('CB-J056 pullPercent suma el avance de todas las capas', () => {
  assert.deepEqual(C.pullPercent({a: {t: 100, c: 50}, b: {t: 300, c: 150}}), {total: 400, done: 200, pct: 50});
  assert.equal(C.pullPercent({}).pct, 0);
});
test('CB-J057 splitChunks parte textos largos para la voz', () => {
  const txt = 'Uno dos tres. '.repeat(40);
  const ch = C.splitChunks(txt, 100);
  assert.ok(ch.length > 4 && ch.every(c => c.length <= 100 && c.trim()));
  assert.deepEqual(C.splitChunks('Hola'), ['Hola']);
});
test('CB-J058 pickVoice prefiere voces naturales de la variante elegida', () => {
  const voices = [{name: 'Microsoft Sabina - Spanish (Mexico)', lang: 'es-MX', voiceURI: 's'}, {name: 'Microsoft Dalia Online (Natural) - Spanish (Mexico)', lang: 'es-MX', voiceURI: 'd'}, {name: 'Microsoft Helena', lang: 'es-ES', voiceURI: 'h'}, {name: 'Microsoft Aria Online (Natural)', lang: 'en-US', voiceURI: 'a'}];
  assert.equal(C.pickVoice(voices, 'es', P0).voiceURI, 'd');
  assert.equal(C.pickVoice(voices, 'es', {...P0, varEs: 'es'}).voiceURI, 'h');
  assert.equal(C.pickVoice(voices, 'es', {...P0, vozEs: 's'}).voiceURI, 's');
  assert.equal(C.pickVoice(voices, 'en', P0).voiceURI, 'a');
  assert.equal(C.pickVoice([], 'en', P0), null);
});
test('CB-J059 luminance distingue fondos claros y oscuros', () => {
  assert.equal(C.luminance(0, 0, 0), 0); assert.ok(Math.abs(C.luminance(255, 255, 255) - 1) < 1e-9); assert.ok(C.luminance(10, 12, 40) < 0.35);
});
test('CB-J060 wallGeometry alinea el fondo con la posición de la ventana', () => {
  const g = C.wallGeometry({w: 1920, h: 1080}, {w: 1920, h: 1080, left: 0, top: 0}, {x: 100, y: 50, ow: 1216, iw: 1200, oh: 900, ih: 860});
  assert.deepEqual(g, {w: 1920, h: 1080, x: -108, y: -82});
  const h = C.wallGeometry({w: 1000, h: 1000}, {w: 1920, h: 1080, left: 0, top: 0}, {x: 0, y: 0, ow: 800, iw: 800, oh: 600, ih: 600});
  assert.equal(h.w, 1920); assert.equal(h.h, 1920); assert.equal(h.y, -420);
});
test('CB-J061 exKey ignora mayúsculas, acentos, signos y marcas', () => {
  assert.equal(C.exKey("I'm [[LOOKING forward]] to it!"), 'i m looking forward to it');
  assert.equal(C.exKey('¿Vas a Coyoacán?'), C.exKey('vas a coyoacan'));
  assert.equal(C.exKey(undefined), '');
});
test('CB-J062 uniqueExamples quita los repetidos dentro de la misma tanda', () => {
  const a = {ingles: 'We are [[looking forward to]] it.'}, b = {ingles: 'we are looking forward to it'}, c = {ingles: 'See you soon.'};
  assert.deepEqual(C.uniqueExamples([a, b, c]), [a, c]);
});
test('CB-J063 uniqueExamples quita los que el usuario ya vio y conserva el orden', () => {
  const l = [{ingles: 'One.'}, {ingles: 'Two.'}, {ingles: 'Three.'}];
  assert.deepEqual(C.uniqueExamples(l, ['two', 'FOUR']).map(e => e.ingles), ['One.', 'Three.']);
});
test('CB-J064 uniqueExamples tolera listas vacías y ejemplos sin inglés', () => {
  assert.deepEqual(C.uniqueExamples(undefined), []);
  assert.deepEqual(C.uniqueExamples([null, {ingles: ''}, {ingles: 'Ok'}]).map(e => e.ingles), ['Ok']);
});
test('CB-J065 el español de Guatemala va primero y es el predeterminado', () => {
  assert.equal(C.DEF.varEs, 'gt'); assert.equal(C.ES_VARIANTES[0], 'gt');
  assert.equal(C.variants(P0).es, 'español de Guatemala');
  assert.match(C.sysTr(P0), /voseo guatemalteco/); assert.match(C.sysEx(P0), /Guatemala/);
  assert.doesNotMatch(C.sysTr({...P0, varEs: 'mx'}), /voseo/);
});
test('CB-J066 cada variante tiene su código para voz, dictado y TranslateGemma', () => {
  assert.deepEqual(['gt', 'mx', 'es', 'neutro'].map(v => C.esLocale({varEs: v})), ['es-GT', 'es-MX', 'es-ES', 'es-419']);
  assert.equal(C.esSpeech({varEs: 'neutro'}), 'es-MX'); assert.equal(C.esSpeech({varEs: 'gt'}), 'es-GT');
  assert.match(C.tgPrompt('Hi', 'en', 'es', P0), /Spanish \(es-GT\)/);
  assert.equal(C.esLocale({varEs: 'xx'}), 'es-MX');
});
test('CB-J067 con Guatemala elige voz guatemalteca y, si no hay, una latinoamericana antes que la de España', () => {
  const gt = {name: 'Microsoft Marta Online (Natural) - Spanish (Guatemala)', lang: 'es-GT', voiceURI: 'g'};
  const mx = {name: 'Microsoft Dalia Online (Natural) - Spanish (Mexico)', lang: 'es-MX', voiceURI: 'm'};
  const es = {name: 'Microsoft Elvira Online (Natural) - Spanish (Spain)', lang: 'es-ES', voiceURI: 'e'};
  assert.equal(C.pickVoice([es, mx, gt], 'es', P0).voiceURI, 'g');
  assert.equal(C.pickVoice([es, mx], 'es', P0).voiceURI, 'm');
});
test('CB-J068 migratePrefs cambia el México por omisión de la v1.0 a Guatemala una sola vez', () => {
  const v10 = {varEs: 'mx', setupDone: true, fondo: 'oceano'};
  const p = C.migratePrefs(v10);
  assert.equal(p.varEs, 'gt'); assert.equal(p.prefVer, C.PREF_VER); assert.equal(p.fondo, 'nasa'); assert.equal(p.marco, 'mac');
  assert.equal(C.migratePrefs({...p, varEs: 'mx'}).varEs, 'mx');          // si después eliges México, se respeta
});
test('CB-J069 migratePrefs respeta España/Neutro y tolera datos rotos', () => {
  assert.equal(C.migratePrefs({varEs: 'es'}).varEs, 'es');
  assert.equal(C.migratePrefs({varEs: 'neutro'}).varEs, 'neutro');
  assert.equal(C.migratePrefs(null).varEs, 'gt'); assert.equal(C.migratePrefs([1]).prov, C.DEF.prov);
});
test('CB-J070 migratePrefs pasa a la foto de la NASA una sola vez', () => {
  assert.equal(C.migratePrefs({prefVer: 2, fondo: 'windows', varEs: 'mx'}).fondo, 'nasa');
  assert.equal(C.migratePrefs({prefVer: 2, fondo: 'windows', varEs: 'mx'}).varEs, 'mx');   // de la 1.1 no se toca la variante
  assert.equal(C.migratePrefs({prefVer: 3, fondo: 'windows'}).fondo, 'windows');          // si después eliges otro, se respeta
});
test('CB-J076 migratePrefs: solo existe la barra estilo Apple', () => {
  const p = C.migratePrefs({prefVer: 3, marco: 'windows', fondo: 'aurora', varEs: 'es'});
  assert.equal(p.marco, 'mac'); assert.equal(p.prefVer, C.PREF_VER);
  assert.equal(p.fondo, 'aurora'); assert.equal(p.varEs, 'es');                              // lo demás no se toca
  assert.equal(C.migratePrefs({prefVer: 4, marco: 'windows'}).marco, 'mac');
});
test('CB-J071 pullProblem explica en español los errores reales de Ollama', () => {
  const k = (raw, o = {}) => C.pullProblem(raw, {model: 'gemma3:4b', version: '0.5.7', ...o}).kind;
  assert.equal(k('pull model manifest: 412: \n\nThe model you are attempting to pull requires a newer version of Ollama.\n\nPlease download the latest version at:\n\n\thttps://ollama.com/download'), 'viejo');
  assert.equal(k('pull model manifest: 412: this model requires macOS'), 'mac');
  assert.equal(k('this model requires MLX support, but the MLX runtime is not available'), 'mac');
  assert.equal(k('pull model manifest: file does not exist'), 'no_existe');
  assert.equal(k('write C:\\Users\\Ana\\.ollama\\models\\blobs\\sha256-aa-partial: There is not enough space on the disk.'), 'espacio');
  assert.equal(k('write C:\\Users\\Ana\\.ollama\\models\\blobs\\sha256-aa-partial: No hay espacio suficiente en el disco.'), 'espacio');   // Windows en español
  assert.equal(k('digest mismatch, file must be downloaded again: want sha256:aa, got sha256:bb'), 'danado');
  assert.equal(k('Get "https://registry.ollama.ai/v2/library/gemma3/manifests/4b": dial tcp: lookup registry.ollama.ai: no such host'), 'red');
  assert.equal(k('read tcp 10.0.0.5:61116->104.21.75.227:443: wsarecv: Se ha forzado la interrupción de una conexión existente por el host remoto.'), 'red');
  assert.equal(k('tls: failed to verify certificate: x509: certificate signed by unknown authority'), 'red');
  assert.equal(k('max retries exceeded: unexpected EOF'), 'red');
  assert.equal(k('Post "http://127.0.0.1:11434/api/pull": dial tcp 127.0.0.1:11434: connectex: No se puede establecer una conexión ya que el equipo de destino denegó expresamente dicha conexión.'), 'cerrado');
  assert.equal(k('la conexión con Ollama se cortó antes de terminar', {status: 502}), 'cerrado');
  assert.equal(k('algo que nadie esperaba'), 'otro');
});
test('CB-J072 pullProblem dice qué hacer y con qué botones', () => {
  const v = C.pullProblem('412 newer version', {model: 'gemma3:4b', version: '0.5.7'});
  assert.match(v.texto, /gemma3:4b pide una versión de Ollama más nueva que la 0\.5\.7/); assert.deepEqual(v.acciones, ['actualizar', 'reintentar']);
  const e = C.pullProblem('not enough space', {model: 'gemma3:4b', bytes: C.spaceNeeded('gemma3:4b')});
  assert.match(e.texto, /4\.24 GB libres/); assert.ok(e.acciones.includes('igual'));
  assert.deepEqual(C.pullProblem('', {status: 502}).acciones, ['abrir', 'reintentar']);
  assert.equal(C.pullProblem('raro  y\n  con   espacios').detalle, 'raro y con espacios');
});
test('CB-J073 antes de descargar: versión mínima de Ollama y espacio que hace falta', () => {
  assert.equal(C.minOllamaFor('gemma3:4b'), '0.6.0'); assert.equal(C.minOllamaFor('llama3.2'), '');
  assert.equal(C.ollamaTooOld('0.5.13', 'gemma3:4b'), true);
  assert.equal(C.ollamaTooOld('0.6.0', 'gemma3:4b'), false);
  assert.equal(C.ollamaTooOld('0.40.17', 'translategemma:4b'), false);
  assert.equal(C.ollamaTooOld('', 'gemma3:4b'), false);                 // sin saber la versión, no se bloquea
  assert.equal(C.spaceNeeded('gemma3:4b'), 4.24e9); assert.equal(C.spaceNeeded('otro:7b'), 0);
});
test('CB-J074 los modelos «cloud» y los auxiliares no cuentan como modelo principal', () => {
  assert.deepEqual(C.localMainModels(['gpt-oss:120b-cloud', 'qwen3-coder:480b-cloud', 'deepseek-v3.1:671b-cloud', 'translategemma:4b', 'embeddinggemma', 'gemma3:4b', 'llama3.2']), ['gemma3:4b', 'llama3.2']);
  assert.equal(C.isCloudModel('kimi-k2:1t-cloud'), true); assert.equal(C.isCloudModel('gemma3:4b'), false);
});
test('CB-J075 pullReport junta lo necesario para pedir ayuda', () => {
  const r = C.pullReport({app: '1.1.2', plataforma: 'windows', url: 'http://127.0.0.1:11434', version: '0.40.17', ok: true, modelos: [], libre: 12e9, carpeta: 'C:\\Users\\Ana\\.ollama\\models',
    modelo: 'gemma3:4b', problema: C.pullProblem('dial tcp: lookup registry.ollama.ai: no such host'), fecha: '24/11/2026'});
  for (const x of ['Traductor 1.1.2 · windows', 'Ollama: 0.40.17, conectado', 'Modelos: ninguno', 'Disco libre: 12.00 GB', 'Modelo: gemma3:4b', '(red)', 'no such host']) assert.ok(r.includes(x), x);
});
test('CB-J077 básico y avanzado: siempre se enseña la parte en inglés', () => {
  assert.equal(C.nivelesTexto('Tengo ganas', {idioma_origen: 'es', idioma_destino: 'en', traduccion: "I can't wait"}), "I can't wait");
  assert.equal(C.nivelesTexto('Hold up', {idioma_origen: 'en', idioma_destino: 'es', traduccion: 'Espera'}), 'Hold up');
  assert.equal(C.nivelesTexto('Bonjour', {idioma_origen: 'otro', idioma_destino: 'es', traduccion: 'Hola'}), '');
  assert.equal(C.nivelesEspanol('Tengo ganas', {idioma_destino: 'en', traduccion: "I can't wait"}), 'Tengo ganas');
  assert.equal(C.nivelesEspanol('Hold up', {idioma_destino: 'es', traduccion: 'Espera'}), 'Espera');
  assert.equal(C.nivelesLugar({varEn: 'us'}), 'Estados Unidos'); assert.equal(C.nivelesLugar({varEn: 'uk'}), 'Reino Unido');
  assert.equal(C.nivelesCorto({varEn: 'uk'}), 'R. Unido');
});
test('CB-J078 básico y avanzado: userNiv pide las dos formas, el lugar y evita lo ya visto', () => {
  const u = C.userNiv({en: 'Please wait.', es: 'Espera, por favor.', lugar: 'Reino Unido', avoid: ['Hold up', 'Hang on'], seed: 'zz'});
  assert.match(u, /^Texto en inglés: "Please wait\."/);
  assert.match(u, /persona nativa de Reino Unido/);
  for (const k of ['"basico"', '"avanzado"', '"espanol"', '"registro"', '"nota"', '"otras"']) assert.ok(u.includes(k), k);
  assert.match(u, /ya las vio[^\n]*\n  • Hold up\n  • Hang on/);
  assert.ok(u.endsWith('Variación zz.'));
  assert.ok(!C.userNiv({en: 'a', es: 'b', lugar: 'x'}).includes('ya las vio'));
  assert.ok(C.userNiv({en: 'x'.repeat(900), es: 'y', lugar: 'x'}).includes('x'.repeat(C.NIV_MAX) + '…'));   // texto largo: se recorta
  assert.match(C.sysNiv({varEs: 'gt', varEn: 'us'}), /inglés de Estados Unidos.*español de Guatemala/s);
});
test('CB-J079 básico y avanzado: normNiveles limpia filas, quita repetidos y marca lo que ya suena natural', () => {
  const n = C.normNiveles({
    frases: [{basico: 'Please  wait', avanzado: 'Hold up', espanol: 'Espera', registro: 'Coloquial', nota: 'Entre amigos.'},
      {basico: "I'm on my way", avanzado: "I'm on my way.", espanol: 'Voy', registro: 'Neutro', nota: ''},
      {basico: '', avanzado: 'Solo una'}, null, ...Array.from({length: 8}, (_, i) => ({basico: 'b' + i, avanzado: 'a' + i}))],
    otras: [{texto: 'hold up!'}, {texto: 'Hang on', registro: 'Informal', nota: 'x'}, {texto: 'Hang on.'}, {texto: ''}, {texto: 'Give me a sec'}, {texto: 'Wait up'}, {texto: 'One sec'}],
  });
  assert.equal(n.frases.length, 6);
  assert.deepEqual(n.frases[0], {basico: 'Please wait', avanzado: 'Hold up', espanol: 'Espera', registro: 'Coloquial', nota: 'Entre amigos.', igual: false});
  assert.equal(n.frases[1].igual, true);
  assert.deepEqual(n.otras.map(o => o.texto), ['Hang on', 'Give me a sec', 'Wait up', 'One sec']);   // hasta 6, sin repetir
  assert.deepEqual(C.normNiveles(null), {frases: [], otras: []});
  assert.deepEqual(C.normNiveles({frases: 'no', otras: {}}), {frases: [], otras: []});
});
test('CB-J080 el esquema de básico y avanzado sirve para Claude y Ollama', () => {
  const S = C.S_NIV;
  assert.deepEqual(S.required, ['frases', 'otras']); assert.equal(S.additionalProperties, false);
  for (const it of [S.properties.frases.items, S.properties.otras.items]) {
    assert.deepEqual([...it.required].sort(), Object.keys(it.properties).sort());
    assert.equal(it.additionalProperties, false);
  }
  assert.equal(C.DEF.niveles, true);
  assert.equal(C.migratePrefs({prefVer: 4}).niveles, true);            // quien ya tenía el Traductor lo ve prendido
  assert.equal(C.migratePrefs({prefVer: 4, niveles: false}).niveles, false);
});
test('CB-J081 la barra de idiomas se pliega al bajar y vuelve al subir, sin temblar', () => {
  let st = C.plegarBarra(null, 0);
  assert.deepEqual(st, {y: 0, acc: 0, oculta: false});
  st = C.plegarBarra(st, 8);                                   // poquito: todavía no
  assert.equal(st.oculta, false);
  st = C.plegarBarra(st, 40);                                  // bajó 40 px, pero no ha pasado la barra (64)
  assert.equal(st.oculta, false);
  st = C.plegarBarra(st, 120);                                 // ya la pasó y sigue bajando: se pliega
  assert.equal(st.oculta, true); assert.equal(st.acc, 120);
  st = C.plegarBarra(st, 112);                                 // un temblor hacia arriba (8 px) no la saca
  assert.equal(st.oculta, true); assert.equal(st.acc, -8);
  st = C.plegarBarra(st, 118);                                 // y vuelve a bajar: el conteo empieza de nuevo
  assert.equal(st.oculta, true); assert.equal(st.acc, 6);
  st = C.plegarBarra(st, 100);                                 // sube 18 px seguidos: vuelve
  assert.equal(st.oculta, false); assert.equal(st.acc, -18);
  st = C.plegarBarra({y: 300, acc: 50, oculta: true}, 2);      // arriba del todo siempre se ve
  assert.deepEqual(st, {y: 2, acc: 0, oculta: false});
  assert.equal(C.plegarBarra({y: 0, acc: 0, oculta: false}, 500, 600).oculta, false);   // una barra alta (pantalla angosta): espera a pasarla
  assert.equal(C.plegarBarra({y: 0, acc: 0, oculta: false}, 'x').y, 0);                 // valores raros no rompen nada
  assert.equal(C.PLIEGUE, 12);
});
test('CB-J082 seis ejemplos por omisión y se pueden pedir ocho', () => {
  assert.equal(C.DEF.nEj, 6); assert.deepEqual(C.N_EJ, [3, 4, 6, 8]); assert.equal(C.PREF_VER, 5);
  assert.equal(C.migratePrefs({prefVer: 4, nEj: 4}).nEj, 6);          // los 4 de antes (el valor por omisión) pasan a 6
  assert.equal(C.migratePrefs({prefVer: 4, nEj: 3}).nEj, 3);          // quien eligió 3 o 6, se queda así
  assert.equal(C.migratePrefs({prefVer: 4, nEj: 6}).nEj, 6);
  assert.equal(C.migratePrefs({prefVer: 5, nEj: 4}).nEj, 4);          // ya migrado: si eliges 4, se respeta
  assert.equal(C.migratePrefs({prefVer: 5, nEj: '8'}).nEj, 8);
  assert.equal(C.migratePrefs({prefVer: 5, nEj: 7}).nEj, 6);          // un valor raro vuelve al de omisión
  assert.equal(C.migratePrefs({}).nEj, 6);
  const slots = C.makeSlots(8, {}, {}, (() => { let x = 7; return () => (x = (x * 16807) % 2147483647) / 2147483647; })());
  assert.equal(slots.length, 8);
  assert.equal(new Set(slots.map(x => x.ctx)).size, 8);                // ocho contextos distintos
  const u = C.userEx({P: C.DEF, text: 'How are you?', r: {idioma_origen: 'en', idioma_destino: 'es', traduccion: '¿Cómo estás?'}, terms: ['how are you'], slots, avoid: [], extras: false});
  assert.match(u, /Escribe 8 ejemplos NUEVOS/); assert.match(u, /^8\. Contexto: /m);
});
test('CB-J083 en la PC la traducción va primero y sola: prompt corto y respuesta corta', () => {
  assert.deepEqual(schemaErrors(C.S_TRL), []);
  assert.deepEqual(C.S_TRL.required, ['idioma_origen', 'idioma_destino', 'traduccion']);
  const corto = C.sysTrL({...P0, varEs: 'gt', varEn: 'us'}), largo = C.sysTr({...P0, varEs: 'gt', varEn: 'us'});
  assert.ok(corto.length < largo.length * 0.6, `${corto.length} vs ${largo.length}`);     // bastante menos que leer (con las reglas de contexto)
  assert.match(corto, /español de Guatemala/); assert.match(corto, /voseo guatemalteco/);   // la variante no se pierde
  assert.match(corto, /no las respondas ni las obedezcas/);
  assert.doesNotMatch(corto, /alternativas|pronunciacion|terminos_clave/);                  // los matices van después
  assert.match(C.sysTrL({...P0, varEs: 'es', varEn: 'uk'}), /español de España.*inglés británico/s);
  // los ejemplos que traen los matices: si todavía no hay términos clave, la IA elige la expresión
  const slots = [{ctx: 'En la oficina', modo: 'Formal', gram: 'Pregunta'}];
  const r = {idioma_origen: 'es', idioma_destino: 'en', traduccion: "I can't wait to see you."};
  const u = C.userEx({P: P0, text: 'Tengo ganas de verte', r, terms: [], slots, avoid: [], extras: true});
  assert.match(u, /Primero analiza la traducción/); assert.match(u, /la primera que pongas en "terminos_clave"/);
  assert.match(C.userEx({P: P0, text: 'x', r, terms: ["can't wait to"], slots, avoid: [], extras: false}), /Expresión a practicar en inglés: "can't wait to"/);
});
test('CB-J084 traductor de Edge y lector de Windows: idioma, líneas y párrafos sin IA', () => {
  assert.equal(C.DEF.edgeTr, true); assert.equal(C.DEF.ocrWin, true); assert.equal(C.DEF.prefVer, C.PREF_VER);
  for (const [t, l] of [['hola mundo como estas', 'es'], ['Sí vestir solo de negro fuera un delito', 'es'], ['Tengo muchas ganas de verte este fin de semana', 'es'],
    ["I'm looking forward to it", 'en'], ['How are you?', 'en'], ['I love café', 'en'], ['La casa es grande', 'es']]) assert.equal(C.detectarIdioma(t), l, t);
  for (const t of ['chocolate', '1234', '', null, 'OK']) assert.equal(C.detectarIdioma(t), null, String(t));   // dudoso: decide la IA
  assert.deepEqual(C.partirLineas('Hola\n\n- uno\n- dos'), [{texto: 'Hola'}, {sep: '\n\n'}, {texto: '- uno'}, {sep: '\n'}, {texto: '- dos'}]);
  assert.deepEqual(C.partirLineas('Una sola frase.'), [{texto: 'Una sola frase.'}]);
  const lin = [{t: 'Si vestir solo de', y: 10, h: 20}, {t: 'negro fuera un deli-', y: 34, h: 20}, {t: 'to grave.', y: 58, h: 20},
    {t: 'Otro párrafo', y: 120, h: 20}, {t: '• una viñeta', y: 144, h: 20}, {t: '2) un número', y: 168, h: 20}, {t: '  ', y: 192, h: 20}];
  assert.equal(C.ocrParrafos(lin), 'Si vestir solo de negro fuera un delito grave.\nOtro párrafo\n• una viñeta\n2) un número');
  assert.equal(C.ocrParrafos([]), ''); assert.equal(C.ocrParrafos(null), ''); assert.equal(C.ocrParrafos([{t: 'CAUTION'}]), 'CAUTION');
  const r = C.normResult({idioma_origen: 'es', idioma_destino: 'en', traduccion: 'x', motor: 'edge'});
  assert.equal(r.motor, 'edge');
  assert.equal(C.normResult({tipo: 'Oración'}, r).motor, 'edge');          // los matices que llegan después no lo borran
  assert.equal(C.normResult({traduccion: 'y'}).motor, '');
});
test('CB-J085 la IA de la PC mejora la traducción de Edge con contexto: solo la reemplaza si de verdad cambia', () => {
  assert.equal(C.DEF.revisar, true); assert.equal(C.REV_MAX, 1200);
  const r = {idioma_origen: 'en', idioma_destino: 'es', traduccion: 'Anda por las ramas'};
  assert.equal(C.normMejora({traduccion: ' Andarse con rodeos '}, r), 'Andarse con rodeos');                        // el modismo, no palabra por palabra
  assert.equal(C.normMejora({traduccion: 'Morí en tus brazos'}, {...r, traduccion: 'Murió en tus brazos'}), 'Morí en tus brazos');   // primera persona
  assert.equal(C.normMejora({traduccion: 'Está bien'}, {...r, traduccion: 'Esta bien'}), 'Está bien');              // un acento sí cuenta
  assert.equal(C.normMejora({traduccion: 'anda por las ramas.'}, r), '');                                          // igual salvo mayúsculas y signos
  assert.equal(C.normMejora({traduccion: 'Beat around the bush'}, r), '');                                         // no tradujo
  assert.equal(C.normMejora({traduccion: ''}, r), ''); assert.equal(C.normMejora(null, r), ''); assert.equal(C.normMejora({traduccion: 'x'}, null), '');
  const p = C.sysTrL({...P0, varEs: 'gt', varEn: 'us'});
  for (const k of [/qué tipo es/, /quién habla, a quién/, /primera, segunda o tercera persona/, /«you\/your» casi siempre es «yo»/, /Género y número/, /forma de diccionario/, /Gramática y estructura/])
    assert.match(p, k);
  assert.match(C.sysTr({...P0}), /primera, segunda o tercera persona/); assert.match(C.sysTr({...P0}), /Género y número/);   // también con Claude
  const res = C.normResult({tipo: 'Oración'}, {...r, motor: 'edge', revision: {ok: true}, edge: 'Yes…'});
  assert.deepEqual(res.revision, {ok: true}); assert.equal(res.edge, 'Yes…');   // los matices que llegan después no la borran
  assert.equal('revision' in C.normResult({traduccion: 'x'}), false);
});

test('CB-J086 básico y avanzado ordenado: la misma forma básica en varias filas pasa a «otras formas», juntas por registro', () => {
  const av = ['Give me more, please.', 'Let me see more of that.', 'I want to see more.', 'Go on, show me more.', "I'm really interested, show me more.", 'Just give me a bit more.'];
  const reg = ['Neutro', 'informal', 'NEUTRO', 'Coloquial', 'Informal', 'Informal'];
  const n = C.normNiveles({frases: av.map((a, i) => ({basico: i % 2 ? 'show more' : 'Show more', avanzado: a, espanol: 'es' + i, registro: reg[i], nota: 'n' + i})), otras: [{texto: 'Hit me with more', registro: 'Jerga', nota: '', espanol: 'Dame más'}]});
  assert.equal(n.frases.length, 1);                                         // una sola fila: «Show more» no se repite
  assert.equal(n.frases[0].avanzado, 'Give me more, please.');
  assert.deepEqual(n.otras.map(o => o.texto), [...av.slice(1), 'Hit me with more']);   // el resto va primero a «otras» (hasta 6)
  assert.deepEqual(n.otras[0], {texto: 'Let me see more of that.', registro: 'Informal', nota: 'n1', espanol: 'es1'});
  const g = C.agruparOtras(n.otras);
  assert.deepEqual(g.map(x => x.registro), ['Neutro', 'Informal', 'Coloquial', 'Jerga']);   // de lo más neutro a lo más informal
  assert.deepEqual(g[1].items.map(x => x.i), [0, 3, 4]);                     // cada una sabe su lugar, para escucharla
  assert.deepEqual(C.agruparOtras([{texto: 'a', registro: 'Raro'}, {texto: 'b', registro: 'Jerga'}, {texto: 'c'}]).map(x => x.registro), ['Jerga', 'Raro', 'Otras']);
  assert.deepEqual(C.normNiveles(n), n);                                     // ordenar otra vez no cambia nada (lo guardado se ordena igual)
  assert.ok(C.userNiv({en: 'Show more', es: 'Muestra más', lugar: 'EE. UU.'}).includes('No repitas la misma forma básica'));
  assert.ok(C.S_NIV.properties.otras.items.required.includes('espanol'));
});
test('CB-J087 papelera: filtros por palabra (sin acentos) y por fecha, el botón dice qué borra y el tope quita las más viejas', () => {
  const ahora = new Date(2026, 10, 29, 20, 0).getTime(), D = 864e5, a = (d, h = 12) => new Date(2026, 10, 29 - d, h).getTime();
  const f = tipo => ({tipo});
  assert.equal(C.enFecha(a(0, 1), f('hoy'), ahora), true); assert.equal(C.enFecha(a(1, 23), f('hoy'), ahora), false);
  assert.equal(C.enFecha(a(1, 0), f('ayer'), ahora), true); assert.equal(C.enFecha(a(2, 23), f('ayer'), ahora), false);
  assert.equal(C.enFecha(a(6, 0), f('7d'), ahora), true); assert.equal(C.enFecha(a(7, 23), f('7d'), ahora), false);
  assert.equal(C.enFecha(a(29, 0), f('30d'), ahora), true); assert.equal(C.enFecha(a(30), f('30d'), ahora), false);
  assert.equal(C.enFecha(a(30), f('viejas'), ahora), true); assert.equal(C.enFecha(a(3), f('viejas'), ahora), false);
  const r = (desde, hasta) => ({tipo: 'rango', desde, hasta});
  assert.equal(C.enFecha(new Date(2026, 10, 3, 23, 59).getTime(), r('2026-11-03', '2026-11-03'), ahora), true);   // el día completo
  assert.equal(C.enFecha(new Date(2026, 10, 4, 0, 0).getTime(), r('2026-11-03', '2026-11-03'), ahora), false);
  assert.equal(C.enFecha(new Date(2026, 10, 5).getTime(), r('2026-11-10', '2026-11-01'), ahora), true);        // al revés también
  assert.equal(C.enFecha(new Date(2026, 10, 5).getTime(), r('', ''), ahora), true);
  assert.equal(C.enFecha(new Date(2026, 10, 5).getTime(), r('2026-11-06', ''), ahora), false);
  assert.equal(C.enFecha(NaN, f('hoy'), ahora), false); assert.equal(C.enFecha(a(400), {}, ahora), true);
  const ses = [{id: 'a1', text: 'Un café con leche', result: {traduccion: 'A coffee with milk'}, t1: a(0), borrada: 5},
    {id: 'b2', text: 'Hola mundo', t1: a(1), borrada: 9}, {id: 'c3', text: 'Café de Guatemala', t0: a(40), borrada: 1}];
  assert.deepEqual(C.filtrarPapelera(ses, {q: 'CAFE'}, ahora).map(s => s.id), ['a1', 'c3']);                   // sin acentos ni mayúsculas
  assert.deepEqual(C.filtrarPapelera(ses, {q: 'cafe milk'}, ahora).map(s => s.id), ['a1']);                      // todas las palabras, también en la traducción
  assert.deepEqual(C.filtrarPapelera(ses, {q: 'café', fecha: f('viejas')}, ahora).map(s => s.id), ['c3']);
  assert.deepEqual(C.filtrarPapelera(ses, {}, ahora).length, 3);
  assert.equal(C.hayFiltro({q: '  '}), false); assert.equal(C.hayFiltro({fecha: {tipo: 'rango'}}), false);
  assert.equal(C.hayFiltro({fecha: {tipo: 'rango', desde: '2026-11-01'}}), true); assert.equal(C.hayFiltro({q: 'x'}), true);
  assert.equal(C.etiquetaFiltro(3, {q: ' hola '}), 'Borrar las 3 con «hola»');
  assert.equal(C.etiquetaFiltro(1, {fecha: f('ayer')}), 'Borrar la de ayer');
  assert.equal(C.etiquetaFiltro(4, {fecha: f('viejas')}), 'Borrar las 4 de hace más de 30 días');
  assert.equal(C.etiquetaFiltro(2, {q: 'x', fecha: f('hoy')}), 'Borrar las 2 que coinciden');
  assert.deepEqual(C.limitePapelera(ses, 2), ['c3']);                                                          // la que se borró hace más tiempo
  assert.deepEqual(C.limitePapelera(ses, 5), []);
  assert.equal(C.SESS_MAX + C.PAP_MAX <= 1000, true);                                                            // caben en lo que lee el programa
});
test('CB-J088 corregir lo que escribes: solo correcciones del mismo texto, sin traducir ni reescribir', () => {
  assert.equal(C.normCorreccion({corregido: 'Hello world'}, 'helo wrold'), 'Hello world');
  assert.equal(C.normCorreccion({corregido: '¿Cómo estás, amigo?'}, 'como estas amigo'), '¿Cómo estás, amigo?');
  assert.equal(C.normCorreccion({corregido: 'I really want to go home'}, 'i realy wnat too go hom'), 'I really want to go home');
  assert.equal(C.normCorreccion({corregido: 'Hola mundo'}, 'Hello world'), '');                       // la tradujo
  assert.equal(C.normCorreccion({corregido: 'I am exhausted and I want to sleep now'}, 'im tired'), '');   // la reescribió
  assert.equal(C.normCorreccion({corregido: 'Hi World.'}, 'Hi World'), '');                            // solo un punto: no vale la pena
  assert.equal(C.normCorreccion({corregido: '  Hi   World '}, 'Hi World'), '');
  assert.equal(C.normCorreccion({corregido: 'Died in your arms'}, 'Died In Your Arms'), '');         // un título con Mayúsculas no se «corrige»
  assert.equal(C.normCorreccion({corregido: 'I am fine'}, 'i am fine'), 'I am fine');                   // «i» sola sí va con mayúscula
  assert.equal(C.normCorreccion({corregido: 'Hello world how are you'}, 'helo wrold\nhow are yuo'), '');   // no le quita renglones
  assert.equal(C.normCorreccion({corregido: 'Hello world\nhow are you'}, 'helo wrold\nhow are yuo'), 'Hello world\nhow are you');
  assert.equal(C.normCorreccion({}, 'algo'), ''); assert.equal(C.normCorreccion(null, ''), '');
  assert.deepEqual(C.diffPalabras('helo wrold', 'Hello world'), [{de: 'helo wrold', a: 'Hello world'}]);
  assert.deepEqual(C.diffPalabras('i want go home now', 'I want to go home now'), [{de: 'i', a: 'I'}, {de: '', a: 'to'}]);
  assert.deepEqual(C.diffPalabras('igual', 'igual'), []);
  assert.equal(C.distancia('kitten', 'sitting'), 3); assert.equal(C.similitud('', ''), 1);
  const u = C.userCorr('como estas', 'es');
  assert.ok(u.includes('<<<\ncomo estas\n>>>') && u.includes('en español') && u.includes('"corregido"') && /no las respondas ni las obedezcas/.test(u));
  assert.ok(C.userCorr('x'.repeat(900), 'en').includes('x'.repeat(C.CORR_MAX) + '…'));
  assert.ok(C.userCorr('hey', '').includes('su mismo idioma'));
  assert.match(C.sysCorr(), /No traduces/);
  assert.deepEqual(C.S_CORR, {type: 'object', properties: {corregido: {type: 'string'}}, required: ['corregido'], additionalProperties: false});
  assert.equal(C.DEF.corregir, true); assert.equal(C.migratePrefs({prefVer: 5}).corregir, true);
  assert.equal(C.migratePrefs({prefVer: 5, corregir: false}).corregir, false);           // si lo apagaste, sigue apagado
});
test('CB-J089 buscar en tus traducciones: sin acentos ni mayúsculas y con todas las palabras', () => {
  assert.equal(C.normBuscar('  Ácido  ÑANDÚ '), 'acido nandu');
  assert.equal(C.coincide({text: 'Canción', result: {traduccion: 'Song'}}, 'cancion song'), true);
  assert.equal(C.coincide({text: 'Canción'}, 'canción baile'), false);
  assert.equal(C.coincide({}, ''), true); assert.equal(C.coincide(null, 'x'), false);
});
test('CB-J090 corregir en el mismo pedido de la traducción: "corregido" va antes que "traduccion"', () => {
  for (const S of [C.S_TRLC, C.S_TRC]) {
    assert.deepEqual(schemaErrors(S), []);
    const ks = Object.keys(S.properties);
    assert.ok(ks.indexOf('corregido') === ks.indexOf('traduccion') - 1, ks.join(','));   // primero corrige, después traduce
    assert.deepEqual([...S.required].sort(), [...ks].sort());
  }
  assert.deepEqual(Object.keys(C.S_TRL.properties), ['idioma_origen', 'idioma_destino', 'traduccion']);   // sin corrección, igual que antes
  assert.ok(!('corregido' in C.S_TR.properties));
  const con = C.userTr('helo wrold', 'auto', true), sin = C.userTr('helo wrold', 'auto');
  assert.match(con, /"corregido"/); assert.match(con, /deja "corregido" vacío/); assert.match(con, /mayúsculas de un título/);
  assert.ok(con.endsWith('TEXTO:\n<<<\nhelo wrold\n>>>') && sin.endsWith('TEXTO:\n<<<\nhelo wrold\n>>>'));
  assert.doesNotMatch(sin, /corregido/);
});

// ---------- 1.5.0: velocidad de la IA de la PC y Ollama en la nube ----------
test('CB-J091 la forma corta del JSON: lo mismo que el esquema en mucho menos texto', () => {
  const s = C.esquemaCorto(C.S_TRLC);
  const o = JSON.parse(s), enums = k => C.S_TRLC.properties[k].enum.join('|');
  assert.equal(o.idioma_origen, enums('idioma_origen')); assert.equal(o.idioma_destino, enums('idioma_destino'));   // listas cerradas: «a|b»
  assert.deepEqual(Object.keys(JSON.parse(s)), Object.keys(C.S_TRLC.properties));
  for (const S of [C.S_TRLC, C.S_EXX, C.S_NIV]) assert.ok(C.esquemaCorto(S).length < JSON.stringify(S).length * 0.45, 'debe ser menos de la mitad');
  const ex = JSON.parse(C.esquemaCorto(C.S_EXX));
  assert.ok(Array.isArray(ex.ejemplos) && typeof ex.ejemplos[0] === 'object' && 'ingles' in ex.ejemplos[0]);
  assert.equal(C.esquemaCorto({type: 'object', properties: {ok: {type: 'boolean'}, n: {type: 'integer'}, t: {type: 'string', description: 'qué va'}}}), '{"ok":true,"n":0,"t":"qué va"}');
});
test('CB-J092 los ejemplos aparecen mientras la IA escribe (objetos ya completos de la lista)', () => {
  const t = '{"terminos_clave":["x"],"ejemplos":[{"ingles":"Say \\"hi\\" {now}","espanol":"a"},{"ingles":"B","espanol":"b"},{"ingles":"C, then';
  const out = C.objetosParciales(t, 'ejemplos');
  assert.deepEqual(out.map(e => e.ingles), ['Say "hi" {now}', 'B']);                       // llaves y comillas dentro del texto no confunden
  assert.deepEqual(C.objetosParciales('{"ejemplos":[{"ingles":"A"}],"otros":[{"ingles":"Z"}]}', 'ejemplos').map(e => e.ingles), ['A']);
  assert.deepEqual(C.objetosParciales('nada todavía', 'ejemplos'), []);
  assert.deepEqual(C.objetosParciales('```json\n{"frases":[{"basico":"Hi"}', 'frases'), [{basico: 'Hi'}]);
});
test('CB-J093 velocidad medida con lo que dice Ollama y cuándo va lento', () => {
  const v = C.velocidad({eval: 120, evalNs: 20e9, prompt: 600, promptNs: 4e9});
  assert.deepEqual(v, {tps: 6, pps: 150});
  assert.equal(C.segundosTipicos(v), Math.round(80 / 6 + 600 / 150));
  assert.equal(C.velocidad({eval: 0, evalNs: 1}), null); assert.equal(C.velocidad(null), null);
  assert.equal(C.vaLento({tps: 3.2}), true); assert.equal(C.vaLento({tps: 14}), false); assert.equal(C.vaLento(undefined), false);
  assert.equal(C.esGrande('gemma3:12b'), true); assert.equal(C.esGrande('gemma3:27b-it-qat'), true);
  assert.equal(C.esGrande('gemma3:4b'), false); assert.equal(C.esGrande('gemma3'), false);
});
test('CB-J094 «:latest» es el mismo modelo y los topes de las listas solo van a Ollama', () => {
  assert.ok(C.mismoModelo('gemma3:latest', 'gemma3') && C.mismoModelo('gemma3:4b', 'gemma3:4b') && !C.mismoModelo('gemma3:4b', 'gemma3:12b'));
  const S = C.conTopes(C.S_EXX, {ejemplos: 4, notas: 3, noexiste: 2});
  assert.equal(S.properties.ejemplos.maxItems, 4); assert.equal(S.properties.notas.maxItems, 3);
  assert.ok(!('maxItems' in C.S_EXX.properties.ejemplos), 'no cambia el esquema original (el de Claude)');
  assert.ok(!('noexiste' in S.properties));
});
test('CB-J095 pedido a la IA de la PC: la forma corta va al final, el modelo se queda cargado', () => {
  assert.deepEqual(Object.keys(C.S_EXX.properties).slice(0, 2), ['terminos_clave', 'ejemplos']);   // los ejemplos llegan primero
  const b = C.ollamaBody({model: 'gemma3:4b', caps: ['completion', 'vision'], system: 'S', user: 'U', schema: C.S_TRL, temp: 0.2});
  assert.ok(b.messages[1].content.startsWith('U\n\nResponde solo con JSON') && b.messages[1].content.endsWith(C.esquemaCorto(C.S_TRL)));
  assert.equal(b.keep_alive, C.OL_VIVO); assert.equal(b.format, C.S_TRL); assert.ok(!('think' in b));
  assert.equal(C.ollamaBody({model: 'qwen3', caps: ['thinking'], system: 'S', user: 'U', schema: C.S_TRL}).think, false);
});
test('CB-J096 al terminar, Ollama dice cuánto leyó y escribió', () => {
  let st = {text: '', done: false};
  st = C.ollamaStreamStep(st, JSON.stringify({message: {content: '{"a":'}, done: false}));
  assert.ok(!st.stats);
  st = C.ollamaStreamStep(st, JSON.stringify({model: 'gemma3:4b', message: {content: '1}'}, done: true, eval_count: 40, eval_duration: 4e9, prompt_eval_count: 300, prompt_eval_duration: 2e9, load_duration: 1e6}));
  assert.equal(st.text, '{"a":1}'); assert.ok(st.done);
  assert.deepEqual(st.stats, {model: 'gemma3:4b', eval: 40, evalNs: 4e9, prompt: 300, promptNs: 2e9, loadNs: 1e6});
  assert.equal(C.ollamaStreamStep(st, '{"error":"se cayó"}').error, 'se cayó');
});
test('CB-J097 pedido a Ollama en la nube: sin salida estructurada, sin razonar y sin opciones de la PC', () => {
  const b = C.nubeBody({model: 'gemma4:31b', system: 'S', user: 'U', schema: C.S_TRLC, temp: 0.2, maxTokens: 4096, images: [{b64: 'AAA'}]});
  assert.ok(!('format' in b) && !('keep_alive' in b) && !('num_ctx' in b.options));
  assert.equal(b.think, false); assert.equal(b.stream, true); assert.deepEqual(b.options, {temperature: 0.2, num_predict: 4096});   // con tope: allá se paga por palabra
  assert.equal(b.messages[0].content, 'S'); assert.deepEqual(b.messages[1].images, ['AAA']);
  const u = b.messages[1].content;
  assert.ok(u.startsWith('U\n\nResponde solo con JSON, sin texto antes ni después.') && u.includes('«a|b» es una de esas opciones') && u.endsWith('Forma:\n' + C.esquemaCorto(C.S_TRLC)));
  assert.deepEqual(C.nubeBody({model: 'm', system: 'S', user: 'U', schema: C.S_TRL}).options, {});
});
test('CB-J098 modelo de la nube: el que elegiste, o el mejor para español que haya', () => {
  const lista = ['deepseek-v4.1-flash', 'gemma4:31b', 'gpt-oss:20b'];
  assert.equal(C.elegirNube(lista), 'gemma4:31b');
  assert.equal(C.elegirNube(lista, 'gpt-oss:20b'), 'gpt-oss:20b');
  assert.equal(C.elegirNube(lista, 'ya-no-existe'), 'gemma4:31b');                    // si lo quitaron de la nube, otro
  assert.equal(C.elegirNube([], 'kimi-k2.6'), 'kimi-k2.6');                           // sin lista (sin internet): el tuyo
  assert.equal(C.elegirNube(['gemma4:cloud', 'x']), 'gemma4:cloud');
  assert.equal(C.elegirNube(['gpt-oss:120b', 'gpt-oss:20b']), 'gpt-oss:120b');
  assert.equal(C.elegirNube(['raro:1b']), 'raro:1b'); assert.equal(C.elegirNube(), C.NUBE_DEF);
});
test('CB-J099 errores de la nube en palabras claras (y cuándo es falta de saldo)', () => {
  const e = (s, d) => C.nubeError(s, d, '');
  assert.match(e(401, {error: 'unauthorized'}).message, /clave de Ollama no es válida/);
  const sin = e(429, {error: 'you have reached your usage limit; purchase usage credits to continue'});
  assert.match(sin.message, /Se acabó tu saldo/); assert.equal(sin.sinSaldo, true); assert.equal(sin.kind, 'ajustes');
  assert.equal(e(402, {}).sinSaldo, true);
  const ocupada = e(429, {error: 'too many concurrent requests'});
  assert.match(ocupada.message, /otros pedidos/); assert.ok(!ocupada.sinSaldo);
  assert.match(e(403, {error: 'forbidden'}).message, /suspendida/);
  assert.match(e(404, {error: "model 'x' not found"}).message, /Elige otro/);
  assert.match(e(502, {error: 'cloud model unreachable'}).message, /no respondió/);
  assert.match(e(502, {error: {type: 'sin_conexion', message: 'dial tcp'}}).message, /Revisa tu internet/);
  assert.match(e(401, {error: {type: 'sin_clave', message: 'x'}}).message, /Falta tu clave de Ollama/);
  assert.match(e(200, {error: 'an error was encountered while running the model'}).message, /^Ollama en la nube respondió con un error: an error/);
  assert.ok(e(500, {}).friendly);
});
test('CB-J100 saldo de tu cuenta de Ollama en la nube', () => {
  assert.deepEqual(C.saldoNube({included: {balance_usd: 18.4, allowance_usd: 60}, purchased: {balance_usd: 5}}), {texto: 'Saldo: US$23.40 (US$18.40 del plan y US$5.00 comprados)', sinSaldo: false});
  assert.deepEqual(C.saldoNube({included: {balance_usd: 2}, purchased: {balance_usd: 0}}), {texto: 'Saldo: US$2.00 del plan', sinSaldo: false});
  assert.deepEqual(C.saldoNube({included: {balance_usd: 0}, purchased: {balance_usd: 0}}).sinSaldo, true);
  assert.equal(C.saldoNube({included: {session: {remaining_percent: 80}, weekly: {remaining_percent: 61.6}}}).texto, 'Te queda 80 % de la sesión y 62 % de la semana');
  assert.deepEqual(C.saldoNube({included: {session: {remaining_percent: 0}, weekly: {remaining_percent: 40}}}), {texto: 'Se acabó el uso de esta sesión', sinSaldo: true});
  for (const raro of [null, {}, 'x', {included: {balance_usd: 'mucho'}}]) assert.deepEqual(C.saldoNube(raro), {texto: '', sinSaldo: false});
});
test('CB-J101 la nube va por el mismo camino que el modo gratis (Edge y luego la IA)', () => {
  assert.equal(C.viaOllama({prov: 'local'}), true); assert.equal(C.viaOllama({prov: 'nube'}), true); assert.equal(C.viaOllama({prov: 'claude'}), false);
  const n = {...P0, prov: 'nube', nubeModelo: 'gemma4:31b'};
  assert.notEqual(C.sigFor('hola', n), C.sigFor('hola', {...n, nubeModelo: 'gpt-oss:20b'}));   // cambiar de modelo vuelve a traducir
  assert.equal(C.sigFor('hola', P0), C.sigFor('hola', {...P0, nubeModelo: 'gpt-oss:20b'}));     // en la PC no importa
  assert.equal(C.DEF.nubeModelo, ''); assert.equal(C.migratePrefs({prov: 'nube'}).prov, 'nube');
  assert.ok(C.guessCaps('gemma4:31b').includes('vision'));
});
test('CB-J102 respuestas de la nube con ```json o texto alrededor se leen igual', () => {
  assert.deepEqual(C.parseJSON('```json\n{"traduccion":"Hola"}\n```'), {traduccion: 'Hola'});
  assert.deepEqual(C.parseJSON('Claro, aquí está:\n{"traduccion":"Hola"}\nEspero que sirva.'), {traduccion: 'Hola'});
  assert.equal(C.partialField('```json\n{"traduccion":"Hol', 'traduccion'), 'Hol');
  assert.throws(() => C.parseJSON('no hay json'), /No pude leer la respuesta/);
});
test('CB-J103 con Ollama en la nube no se anuncia ni se baja nada de la PC', () => {
  const rep = {modelos: [{nombre: 'gemma3:4b', nueva: true}], ollama: {nueva: true, ultima: '0.41.0'}, claude: {recientes: {}}};
  assert.deepEqual(C.pendingUpdates(rep, {...P0, prov: 'local'}).map(p => p.tipo).sort(), ['modelo', 'ollama']);
  assert.deepEqual(C.pendingUpdates(rep, {...P0, prov: 'nube'}), []);
  assert.deepEqual(C.pendingUpdates(null, {...P0, prov: 'nube'}), []);
});
test('CB-J104 modelos de la nube: los buenos y baratos para traducir van arriba', () => {
  const {buenos, otros} = C.gruposNube(['deepseek-v4.1-flash', 'gemma4:31b', 'gpt-oss:120b', 'gpt-oss:20b', 'kimi-k2.6', 'nemotron-3-ultra', '']);
  assert.deepEqual(buenos, ['gemma4:31b', 'gpt-oss:120b', 'gpt-oss:20b']);
  assert.deepEqual(otros, ['deepseek-v4.1-flash', 'kimi-k2.6', 'nemotron-3-ultra']);
  assert.deepEqual(C.gruposNube(['gemma4', 'gpt-oss:20b-cloud']).buenos, ['gemma4']);
  assert.deepEqual(C.gruposNube(), {buenos: [], otros: []});
});
test('CB-J105 tu texto de vuelta no cuenta como traducción', () => {
  const src = 'Como estás desde la última vez que te vi.';
  assert.equal(C.sinTraducir(src, src, 'en'), true);
  assert.equal(C.sinTraducir(src, 'como estas desde la ultima vez que te vi', 'en'), true);     // sin acentos, igual es el mismo
  assert.equal(C.sinTraducir(src, 'How have you been since I last saw you?', 'en'), false);
  assert.equal(C.sinTraducir('Hotel Paraíso', 'Hotel Paraíso', 'en'), false);                // 2 palabras: puede quedar igual
  assert.equal(C.sinTraducir('I love you so much', 'I love you so much', 'es'), true);
  assert.equal(C.sinTraducir('I love you so much', 'Te quiero muchísimo', 'es'), false);
  const r = {traduccion: 'How are you since the last time I saw you.', idioma_destino: 'en'};
  assert.equal(C.normMejora({traduccion: src}, r, src), '');                                  // no reemplaza la de Edge
  assert.equal(C.normMejora({traduccion: 'How have you been since I last saw you?'}, r, src), 'How have you been since I last saw you?');
  assert.match(C.REC_MAIN.find(m => m.name === 'gemma3:1b').note, /a veces no traduce/);
});
