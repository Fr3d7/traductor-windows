package main

// Pruebas de CAJA BLANCA (Go): manejadores HTTP probados por dentro con httptest.

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func nuevaApp(t *testing.T) (*app, http.Handler) {
	t.Helper()
	t.Setenv("TRADUCTOR_HOME", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OLLAMA_API_KEY", "")
	a := &app{port: 47999, token: "tok123", started: time.Now(), apiBase: "http://127.0.0.1:1", ollama: "http://127.0.0.1:1", nubeBase: "http://127.0.0.1:1"}
	a.setupDirs()
	a.cloud = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	a.local = &http.Client{Timeout: 5 * time.Second}
	a.quick = &http.Client{Timeout: 2 * time.Second}
	return a, a.routes()
}

func pedir(h http.Handler, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Host = "127.0.0.1:47999"
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

var tok = map[string]string{"X-Token": "tok123"}

func pngBytes(t *testing.T) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCB_G014_RechazaHostAjeno(t *testing.T) {
	_, h := nuevaApp(t)
	if w := pedir(h, "GET", "/api/ping", "", map[string]string{"Host": "malicioso.com"}); w.Code != 403 {
		t.Fatalf("host ajeno: %d", w.Code)
	}
	if w := pedir(h, "GET", "/api/ping", "", map[string]string{"Host": "localhost:47999"}); w.Code != 200 {
		t.Fatalf("localhost: %d", w.Code)
	}
	if w := pedir(h, "GET", "/api/ping", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), appID) {
		t.Fatalf("ping: %d %s", w.Code, w.Body)
	}
}

func TestCB_G015_ExigeToken(t *testing.T) {
	_, h := nuevaApp(t)
	casos := []struct {
		nombre string
		path   string
		hdr    map[string]string
		code   int
	}{
		{"sin_token", "/api/estado", nil, 403},
		{"token_falso", "/api/estado", map[string]string{"X-Token": "otro"}, 403},
		{"token_en_cabecera", "/api/estado", tok, 200},
		{"token_en_consulta", "/api/estado?t=tok123", nil, 200},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if w := pedir(h, "GET", c.path, "", c.hdr); w.Code != c.code {
				t.Fatalf("código %d, quiero %d", w.Code, c.code)
			}
		})
	}
}

func TestCB_G016_RechazaOrigenAjeno(t *testing.T) {
	_, h := nuevaApp(t)
	if w := pedir(h, "POST", "/api/latido", "", map[string]string{"X-Token": "tok123", "Origin": "https://malicioso.com"}); w.Code != 403 {
		t.Fatalf("origen ajeno: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/latido", "", map[string]string{"X-Token": "tok123", "Origin": "http://127.0.0.1:47999"}); w.Code != 204 {
		t.Fatalf("mismo origen: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/latido", "", tok); w.Code != 204 {
		t.Fatalf("sin origen: %d", w.Code)
	}
}

func TestCB_G017_PaginaConTokenYPoliticaDeSeguridad(t *testing.T) {
	_, h := nuevaApp(t)
	w := pedir(h, "GET", "/", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `content="tok123"`) || strings.Contains(w.Body.String(), "{{TOKEN}}") {
		t.Fatal("la página debe llevar el token de la sesión")
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self';") || !strings.Contains(csp, "connect-src 'self'") {
		t.Fatalf("CSP = %s", csp)
	}
	for _, f := range []string{"/core.js", "/app.js"} {
		r := pedir(h, "GET", f, "", nil)
		if r.Code != 200 || !strings.HasPrefix(r.Header().Get("Content-Type"), "text/javascript") || r.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %s", f, r.Code, r.Header())
		}
	}
	if r := pedir(h, "GET", "/icon.png", "", nil); r.Code != 200 || r.Header().Get("Content-Type") != "image/png" {
		t.Fatal("icono")
	}
}

func TestCB_G018_DatosSoloPermitidos(t *testing.T) {
	_, h := nuevaApp(t)
	if w := pedir(h, "GET", "/api/datos/secreto", "", tok); w.Code != 404 {
		t.Fatalf("nombre no permitido: %d", w.Code)
	}
	if w := pedir(h, "PUT", "/api/datos/preferencias", "{malo", tok); w.Code != 400 {
		t.Fatalf("JSON inválido: %d", w.Code)
	}
	if w := pedir(h, "PUT", "/api/datos/preferencias", `{"prov":"local"}`, tok); w.Code != 200 {
		t.Fatalf("guardar: %d", w.Code)
	}
	if w := pedir(h, "GET", "/api/datos/preferencias", "", tok); strings.TrimSpace(w.Body.String()) != `{"prov":"local"}` {
		t.Fatalf("leer: %s", w.Body)
	}
	if w := pedir(h, "GET", "/api/datos/memoria", "", tok); strings.TrimSpace(w.Body.String()) != "null" {
		t.Fatalf("sin datos debe dar null: %s", w.Body)
	}
}

func TestCB_G019_SesionesUnArchivoPorTraduccion(t *testing.T) {
	a, h := nuevaApp(t)
	if w := pedir(h, "PUT", "/api/sesiones/abcd1234", `{"id":"abcd1234","text":"hola"}`, tok); w.Code != 200 {
		t.Fatalf("guardar: %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(a.sessDir(), "abcd1234.json")); err != nil {
		t.Fatal("no se creó el archivo de la sesión")
	}
	pedir(h, "PUT", "/api/sesiones/efgh5678", `{"id":"efgh5678"}`, tok)
	var list []map[string]any
	_ = json.Unmarshal(pedir(h, "GET", "/api/sesiones", "", tok).Body.Bytes(), &list)
	if len(list) != 2 {
		t.Fatalf("lista = %v", list)
	}
	if w := pedir(h, "PUT", "/api/sesiones/MAL..", `{}`, tok); w.Code != 400 {
		t.Fatalf("id inválido: %d", w.Code)
	}
	if w := pedir(h, "PUT", "/api/sesiones/abcd1234", `no-json`, tok); w.Code != 400 {
		t.Fatalf("contenido inválido: %d", w.Code)
	}
	pedir(h, "DELETE", "/api/sesiones/abcd1234", "", tok)
	_ = json.Unmarshal(pedir(h, "GET", "/api/sesiones", "", tok).Body.Bytes(), &list)
	if len(list) != 1 {
		t.Fatalf("tras borrar una = %d", len(list))
	}
	pedir(h, "DELETE", "/api/sesiones", "", tok)
	_ = json.Unmarshal(pedir(h, "GET", "/api/sesiones", "", tok).Body.Bytes(), &list)
	if len(list) != 0 {
		t.Fatal("tras borrar todas debe quedar vacía")
	}
}

func TestCB_G020_ValidaYGuardaLaClave(t *testing.T) {
	a, h := nuevaApp(t)
	for _, mala := range []string{`{"clave":"abc"}`, `{"clave":"sk-ant-con espacio-xxxxxxxxxxxxxxxx"}`, `{"clave":"sk-ant-x"}`, `nojson`} {
		if w := pedir(h, "POST", "/api/clave", mala, tok); w.Code != 400 {
			t.Fatalf("%s: %d", mala, w.Code)
		}
	}
	w := pedir(h, "POST", "/api/clave", `{"clave":"sk-ant-api03-PRUEBA-0123456789abcdef"}`, tok)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "sk-ant-…cdef") {
		t.Fatalf("guardar: %d %s", w.Code, w.Body)
	}
	if k, from := a.apiKey(); k != "sk-ant-api03-PRUEBA-0123456789abcdef" || from != "app" {
		t.Fatalf("clave leída = %q %q", k, from)
	}
	var st map[string]any
	_ = json.Unmarshal(pedir(h, "GET", "/api/estado", "", tok).Body.Bytes(), &st)
	if st["tieneClave"] != true || st["claveDe"] != "app" {
		t.Fatalf("estado = %v", st)
	}
	raw, _ := os.ReadFile(a.cfgPath())
	if bytes.Contains(raw, []byte("PRUEBA-0123456789")) && platformName == "windows" {
		t.Fatal("en Windows la clave debe quedar cifrada")
	}
}

func TestCB_G021_BorrarClaveConservaAjustesNASA(t *testing.T) {
	a, h := nuevaApp(t)
	pedir(h, "POST", "/api/nasa/ajustes", `{"hd":true}`, tok)
	pedir(h, "POST", "/api/clave", `{"clave":"sk-ant-api03-PRUEBA-0123456789abcdef"}`, tok)
	pedir(h, "DELETE", "/api/clave", "", tok)
	if c := a.loadCfg(); c.Clave != "" || !c.NasaHD {
		t.Fatalf("config = %+v", c)
	}
	if w := pedir(h, "POST", "/api/nasa/ajustes", `no es json`, tok); w.Code != 400 {
		t.Fatalf("ajustes inválidos: %d", w.Code)
	}
}

func TestCB_G022_ClaudeSinClave(t *testing.T) {
	_, h := nuevaApp(t)
	w := pedir(h, "POST", "/api/claude", `{"model":"x"}`, tok)
	if w.Code != 401 || !strings.Contains(w.Body.String(), "sin_clave") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := pedir(h, "POST", "/api/claude", `{malo`, tok); w.Code != 400 {
		t.Fatalf("JSON inválido: %d", w.Code)
	}
}

func TestCB_G023_PuenteAClaudeReenviaYTransmite(t *testing.T) {
	a, h := nuevaApp(t)
	var got http.Header
	var gotBody []byte
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer up.Close()
	a.apiBase = up.URL
	pedir(h, "POST", "/api/clave", `{"clave":"sk-ant-api03-PRUEBA-0123456789abcdef"}`, tok)
	w := pedir(h, "POST", "/api/claude", `{"model":"claude-sonnet-5-5","stream":true}`, tok)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "message_stop") || w.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got.Get("x-api-key") != "sk-ant-api03-PRUEBA-0123456789abcdef" || got.Get("anthropic-version") != claudeVer || string(gotBody) != `{"model":"claude-sonnet-5-5","stream":true}` {
		t.Fatalf("cabeceras reenviadas = %v cuerpo = %s", got, gotBody)
	}
}

func TestCB_G024_PuenteAOllama(t *testing.T) {
	a, h := nuevaApp(t)
	ol := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"version":"9.9.9","ruta":"`+r.URL.Path+`"}`)
	}))
	defer ol.Close()
	a.ollama = ol.URL
	if w := pedir(h, "GET", "/api/ollama/borrar", "", tok); w.Code != 404 {
		t.Fatalf("operación desconocida: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/ollama/version", "{}", tok); w.Code != 404 {
		t.Fatalf("método equivocado: %d", w.Code)
	}
	if w := pedir(h, "GET", "/api/ollama/version", "", tok); w.Code != 200 || !strings.Contains(w.Body.String(), "/api/version") {
		t.Fatalf("reenvío: %d %s", w.Code, w.Body)
	}
	otro := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"version":"otro"}`) }))
	defer otro.Close()
	if w := pedir(h, "GET", "/api/ollama/version", "", map[string]string{"X-Token": "tok123", "X-Ollama": otro.URL}); !strings.Contains(w.Body.String(), "otro") {
		t.Fatalf("dirección personalizada: %s", w.Body)
	}
	a.ollama = "http://127.0.0.1:1"
	if w := pedir(h, "GET", "/api/ollama/version", "", tok); w.Code != 502 || !strings.Contains(w.Body.String(), "sin_conexion") {
		t.Fatalf("Ollama cerrado: %d %s", w.Code, w.Body)
	}
}

func TestCB_G025_SoloAbreSitiosPermitidos(t *testing.T) {
	_, h := nuevaApp(t)
	for _, u := range []string{"http://ollama.com/download", "https://sitio-malo.com", "javascript:alert(1)", "file:///C:/Windows"} {
		if w := pedir(h, "POST", "/api/abrir", `{"url":"`+u+`"}`, tok); w.Code != 400 {
			t.Errorf("%s: %d", u, w.Code)
		}
	}
}

func TestCB_G026_LatidoYCierre(t *testing.T) {
	a, h := nuevaApp(t)
	if w := pedir(h, "POST", "/api/latido", "", tok); w.Code != 204 || a.lastSeen.IsZero() {
		t.Fatal("el latido debe registrar actividad")
	}
	if w := pedir(h, "POST", "/api/adios?t=tok123", "", nil); w.Code != 204 || a.byeAt.IsZero() {
		t.Fatal("adios debe registrar el cierre")
	}
	if platformName != "windows" {
		if w := pedir(h, "POST", "/api/dictado-windows", "", tok); w.Code != 501 {
			t.Fatalf("dictado de Windows fuera de Windows: %d", w.Code)
		}
	}
}

func TestCB_G027_FondoDeEscritorioYPropio(t *testing.T) {
	a, h := nuevaApp(t)
	p := filepath.Join(t.TempDir(), "fondo.png")
	_ = os.WriteFile(p, pngBytes(t), 0o600)
	t.Setenv("TRADUCTOR_WALLPAPER", p)
	if w := pedir(h, "GET", "/api/fondo?t=tok123", "", nil); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("fondo de Windows: %d", w.Code)
	}
	// la imagen única de la 1.1 pasa a la lista con un id conocido
	os.WriteFile(filepath.Join(a.dataDir, "fondo-propio"), pngBytes(t), 0o600)
	var l struct {
		Lista []fondoItem `json:"lista"`
	}
	json.Unmarshal(pedir(h, "GET", "/api/fondos", "", tok).Body.Bytes(), &l)
	if len(l.Lista) != 1 || l.Lista[0].ID != fondoAntiguo || fileExists(filepath.Join(a.dataDir, "fondo-propio")) {
		t.Fatalf("migración: %+v", l)
	}
	if w := pedir(h, "POST", "/api/fondos", "esto no es una imagen", tok); w.Code != 400 {
		t.Fatalf("no imagen: %d", w.Code)
	}
	var nuevo struct{ ID string }
	w := pedir(h, "POST", "/api/fondos", string(pngBytes(t)), tok)
	if json.Unmarshal(w.Body.Bytes(), &nuevo); w.Code != 200 || !fondoID.MatchString(nuevo.ID) {
		t.Fatalf("subir: %d %s", w.Code, w.Body.String())
	}
	if w := pedir(h, "GET", "/api/fondos/"+nuevo.ID+"?t=tok123", "", nil); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("leer: %d", w.Code)
	}
	for _, mal := range []string{"../datos", "ABC", "000000000001x"} {
		if w := pedir(h, "GET", "/api/fondos/"+mal+"?t=tok123", "", nil); w.Code == 200 {
			t.Fatalf("id raro %q: %d", mal, w.Code)
		}
	}
	pedir(h, "DELETE", "/api/fondos/"+fondoAntiguo, "", tok)
	json.Unmarshal(pedir(h, "GET", "/api/fondos", "", tok).Body.Bytes(), &l)
	if len(l.Lista) != 1 || l.Lista[0].ID != nuevo.ID {
		t.Fatalf("tras quitar una: %+v", l)
	}
	for i := 0; i < maxFondos-1; i++ {
		pedir(h, "POST", "/api/fondos", string(pngBytes(t)), tok)
	}
	if w := pedir(h, "POST", "/api/fondos", string(pngBytes(t)), tok); w.Code != 409 {
		t.Fatalf("más de %d: %d", maxFondos, w.Code)
	}
}
