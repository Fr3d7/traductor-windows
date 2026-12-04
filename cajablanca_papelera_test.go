package main

// Pruebas de CAJA BLANCA (Go) de la versión 1.4.0: papelera (borrar varias de una vez), eliminar
// modelos de Ollama y la ventana maximizada que llena la pantalla hasta abajo.

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCB_G063_BorraVariasTraduccionesDeUnaVez(t *testing.T) {
	a, h := nuevaApp(t)
	for _, id := range []string{"papel001", "papel002", "papel003", "queda004"} {
		if w := pedir(h, "PUT", "/api/sesiones/"+id, `{"id":"`+id+`","borrada":1}`, tok); w.Code != 200 {
			t.Fatalf("guardar %s: %d", id, w.Code)
		}
	}
	if w := pedir(h, "POST", "/api/sesiones/borrar", `{"ids":["papel001"]}`, nil); w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
		t.Fatalf("sin token debe rechazarse: %d", w.Code)
	}
	// un identificador malo (con ruta) rechaza todo el pedido: no se borra nada a medias
	if w := pedir(h, "POST", "/api/sesiones/borrar", `{"ids":["papel001","../../datos/preferencias"]}`, tok); w.Code != 400 {
		t.Fatalf("id con ruta: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(a.sessDir(), "papel001.json")); err != nil {
		t.Fatal("con un id malo no debía borrar ninguna")
	}
	if w := pedir(h, "POST", "/api/sesiones/borrar", `no-json`, tok); w.Code != 400 {
		t.Fatalf("cuerpo inválido: %d", w.Code)
	}
	muchas, _ := json.Marshal(map[string]any{"ids": make([]string, maxSessFiles+1)})
	if w := pedir(h, "POST", "/api/sesiones/borrar", string(muchas), tok); w.Code != 400 {
		t.Fatalf("más del tope: %d", w.Code)
	}
	w := pedir(h, "POST", "/api/sesiones/borrar", `{"ids":["papel001","papel002","papel003","noexiste9"]}`, tok)
	var r struct {
		OK       bool `json:"ok"`
		Borradas int  `json:"borradas"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &r); w.Code != 200 || err != nil || !r.OK || r.Borradas != 3 {
		t.Fatalf("borrar 3 (y una que no existe): %d %s", w.Code, w.Body)
	}
	var list []map[string]any
	_ = json.Unmarshal(pedir(h, "GET", "/api/sesiones", "", tok).Body.Bytes(), &list)
	if len(list) != 1 || list[0]["id"] != "queda004" {
		t.Fatalf("debía quedar solo la otra: %v", list)
	}
	if w := pedir(h, "POST", "/api/sesiones/borrar", `{"ids":[]}`, tok); w.Code != 200 {
		t.Fatalf("lista vacía: %d", w.Code)
	}
}

func TestCB_G064_EliminarUnModeloLoBorraEnOllama(t *testing.T) {
	a, h := nuevaApp(t)
	var metodo, ruta, cuerpo string
	ol := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		metodo, ruta, cuerpo = r.Method, r.URL.Path, string(b)
		if !strings.Contains(cuerpo, "gemma3:4b") {
			w.WriteHeader(404)
			io.WriteString(w, `{"error":"model not found"}`)
			return
		}
		w.WriteHeader(200)
	}))
	defer ol.Close()
	a.ollama = ol.URL
	if w := pedir(h, "DELETE", "/api/ollama/delete", `{"model":"gemma3:4b"}`, nil); w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
		t.Fatalf("sin token: %d", w.Code)
	}
	if w := pedir(h, "DELETE", "/api/ollama/delete", `{"model":"gemma3:4b"}`, tok); w.Code != 200 || metodo != "DELETE" || ruta != "/api/delete" || cuerpo != `{"model":"gemma3:4b"}` {
		t.Fatalf("eliminar: %d %s %s %q", w.Code, metodo, ruta, cuerpo)
	}
	if w := pedir(h, "DELETE", "/api/ollama/delete", `{"model":"otro:1b"}`, tok); w.Code != 404 || !strings.Contains(w.Body.String(), "not found") {
		t.Fatalf("el error de Ollama debe llegar tal cual: %d %s", w.Code, w.Body)
	}
	for _, c := range []struct{ m, p string }{{"GET", "/api/ollama/delete"}, {"POST", "/api/ollama/delete"}, {"DELETE", "/api/ollama/chat"}, {"DELETE", "/api/ollama/tags"}} {
		if w := pedir(h, c.m, c.p, `{}`, tok); w.Code != 404 {
			t.Errorf("%s %s debía ser 404: %d", c.m, c.p, w.Code)
		}
	}
}

// La ventana «maximizada» por el Traductor se pone sin WM_WINDOWPOSCHANGING: así Windows no recorta
// su alto al «tamaño máximo de arrastre» y la página llega hasta el borde de abajo (antes quedaba
// una franja de ~20 px). El código de Windows no corre aquí: se revisa el fuente.
func TestCB_G065_MaximizarNoDejaFranjaAbajo(t *testing.T) {
	b, err := os.ReadFile("frame_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if !regexp.MustCompile(`swpNoSendChanging\s*=\s*0x0400`).MatchString(src) {
		t.Fatal("falta SWP_NOSENDCHANGING (0x0400)")
	}
	fill := src[strings.Index(src, "func (f *winFrame) fill("):]
	fill = fill[:strings.Index(fill, "\n}\n")]
	if !strings.Contains(fill, "setWindowPos(h, r, swpNoSendChanging)") {
		t.Fatalf("fill debe mover la ventana sin WM_WINDOWPOSCHANGING:\n%s", fill)
	}
	// y lo de siempre: la página queda justo sobre el área de trabajo, también en un monitor
	// sin barra de tareas (área de trabajo = pantalla), donde se deja 1 px para la barra escondida
	r := fillRect(rect{0, 0, 1366, 768}, rect{0, 0, 1366, 768}, insets{7, 31, 7, 7})
	if r != (rect{-7, -31, 1373, 774}) {
		t.Fatalf("fillRect = %+v", r)
	}
}

// otroTraductor levanta en un puerto libre algo que contesta como un Traductor ya abierto, de la
// versión dada. Si cierra es true, sabe cerrarse con POST /api/cerrar (como la 1.4.1 en adelante).
func otroTraductor(t *testing.T, a *app, version, owner string, cierra bool) (int, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"app": appID, "version": version, "owner": owner})
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<meta name="app-token" content="abc123">`)
	})
	mux.HandleFunc("POST /api/cerrar", func(w http.ResponseWriter, r *http.Request) {
		if !cierra || r.Header.Get("X-Token") != "abc123" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(200)
		go srv.Close()
	})
	srv.Handler = mux
	go srv.Serve(ln)
	return ln.Addr().(*net.TCPAddr).Port, func() { srv.Close() }
}

func TestCB_G066_LaVersionNuevaCierraLaViejaAbierta(t *testing.T) {
	a, _ := nuevaApp(t)
	a.owner = "dueno0123456789a"
	casos := []struct {
		nombre, version, owner string
		cierra                 bool
		mismo, otro            bool // se queda con el mismo puerto / abre una ventana del otro
	}{
		{"vieja que sabe cerrarse: le toma el puerto", "1.4.0", a.owner, true, true, false},
		{"vieja que no sabe cerrarse (1.3.0): usa el puerto siguiente", "1.3.0", a.owner, false, false, false},
		{"la misma versión: abre otra ventana de esa", appVersion, a.owner, true, false, true},
		{"una más nueva: también", "9.0.0", a.owner, true, false, true},
		{"de otro usuario: no la toca y usa otro puerto", "1.0.0", "otro0123456789ab", true, false, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			p, cerrar := otroTraductor(t, a, c.version, c.owner, c.cierra)
			defer cerrar()
			t.Setenv("TRADUCTOR_PORT", strconv.Itoa(p))
			ln, port, otro := a.listen()
			if ln != nil {
				defer ln.Close()
			}
			switch {
			case c.otro:
				if ln != nil || otro != p {
					t.Fatalf("debía abrir una ventana del que ya estaba: ln=%v otro=%d", ln != nil, otro)
				}
			case c.mismo:
				if ln == nil || port != p {
					t.Fatalf("debía quedarse con el puerto %d: %d", p, port)
				}
			default:
				if ln == nil || port == p || otro != 0 {
					t.Fatalf("debía usar otro puerto: puerto=%d otro=%d", port, otro)
				}
			}
		})
	}
}

func TestCB_G067_SeCierraCuandoLlegaUnaVersionNueva(t *testing.T) {
	t.Setenv("TRADUCTOR_MARCO", "simulado")
	a, h := nuevaApp(t)
	a.quit = make(chan string, 1)
	if w := pedir(h, "POST", "/api/cerrar", "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("sin la clave no se cierra: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/cerrar", "", map[string]string{"X-Token": "tok123", "Origin": "https://malo.example"}); w.Code != http.StatusForbidden {
		t.Fatalf("desde otra página no se cierra: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/cerrar", "", tok); w.Code != 200 {
		t.Fatalf("cerrar: %d", w.Code)
	}
	select {
	case motivo := <-a.quit:
		if !strings.Contains(motivo, "versión nueva") {
			t.Fatalf("motivo = %q", motivo)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no se cerró")
	}
	if acts := a.frame.State().Acciones; len(acts) == 0 || acts[len(acts)-1] != "cerrar" {
		t.Fatalf("también cierra la ventana: %v", acts)
	}
}
