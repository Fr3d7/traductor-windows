package main

// Pruebas de CAJA BLANCA (Go) de la 1.5.0: Ollama en la nube (clave cifrada y puente con «Bearer»)
// y la operación «ps» del puente a Ollama (para saber si la PC usa solo el procesador).

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const claveNube = "a1b2c3d4e5f60718293a4b5c6d7e8f90.olm_PRUEBA_xYz123456789"

func TestCB_G068_ElPuenteDeOllamaDiceQueModelosEstanCargados(t *testing.T) {
	a, h := nuevaApp(t)
	var ruta, metodo string
	ol := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ruta, metodo = r.URL.Path, r.Method
		io.WriteString(w, `{"models":[{"name":"gemma3:12b","size":9000000000,"size_vram":0}]}`)
	}))
	defer ol.Close()
	a.ollama = ol.URL
	w := pedir(h, "GET", "/api/ollama/ps", "", tok)
	if w.Code != 200 || ruta != "/api/ps" || metodo != "GET" || !strings.Contains(w.Body.String(), `"size_vram":0`) {
		t.Fatalf("ps: %d %s (ruta %s %s)", w.Code, w.Body, metodo, ruta)
	}
	if w := pedir(h, "POST", "/api/ollama/ps", "{}", tok); w.Code != 404 {
		t.Fatalf("ps solo con GET: %d", w.Code)
	}
}

func TestCB_G069_GuardaLaClaveDeLaNubeCifradaYLaValida(t *testing.T) {
	a, h := nuevaApp(t)
	malas := map[string]string{
		`{"clave":""}`: "Pega tu clave",
		`{"clave":"sk-ant-api03-PRUEBA-0123456789abcdef"}`:        "Anthropic",
		`{"clave":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPRUEBA"}`: "clave pública",
		`{"clave":"corta"}`: "completa",
		`{"clave":"con espacio en medio 0123456789abcdef"}`: "espacios",
		`{"clave":"ñandú-0123456789abcdefghijk"}`:           "caracteres raros",
		`nojson`: "inválida",
	}
	for body, msg := range malas {
		w := pedir(h, "POST", "/api/nube/clave", body, tok)
		if w.Code != 400 || !strings.Contains(w.Body.String(), msg) {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	w := pedir(h, "POST", "/api/nube/clave", `{"clave":"  `+claveNube+`  "}`, tok)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "a1b2c3d…6789") {
		t.Fatalf("guardar: %d %s", w.Code, w.Body)
	}
	if k, from := a.nubeKey(); k != claveNube || from != "app" {
		t.Fatalf("clave leída = %q %q", k, from)
	}
	var st map[string]any
	_ = json.Unmarshal(pedir(h, "GET", "/api/estado", "", tok).Body.Bytes(), &st)
	if st["nubeClave"] != true || st["nubeDe"] != "app" || st["nubePista"] != "a1b2c3d…6789" || st["tieneClave"] != false {
		t.Fatalf("estado = %v", st)
	}
	raw, _ := os.ReadFile(a.cfgPath())
	if strings.Contains(string(raw), "PRUEBA_xYz") && platformName == "windows" {
		t.Fatal("en Windows la clave debe quedar cifrada")
	}
	t.Setenv("OLLAMA_API_KEY", "")
	pedir(h, "DELETE", "/api/nube/clave", "", tok)
	if k, _ := a.nubeKey(); k != "" {
		t.Fatalf("la clave sigue: %q", k)
	}
	t.Setenv("OLLAMA_API_KEY", "clave-del-entorno-0123456789")
	if k, from := a.nubeKey(); k != "clave-del-entorno-0123456789" || from != "entorno" {
		t.Fatalf("variable de entorno: %q %q", k, from)
	}
}

func TestCB_G070_PuenteALaNubeAgregaLaClaveYTransmite(t *testing.T) {
	a, h := nuevaApp(t)
	var auth, ruta, cuerpo string
	nube := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, ruta = r.Header.Get("Authorization"), r.URL.Path
		b, _ := io.ReadAll(r.Body)
		cuerpo = string(b)
		if r.URL.Path == "/api/chat" {
			w.Header().Set("Content-Type", "application/x-ndjson")
			io.WriteString(w, `{"message":{"content":"{\"traduccion\":\"Hola\"}"},"done":false}`+"\n"+`{"done":true,"eval_count":9}`+"\n")
			return
		}
		if r.URL.Path == "/api/balance" {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(429)
			io.WriteString(w, `{"error":"too many requests"}`)
			return
		}
		io.WriteString(w, `{"models":[{"name":"gemma4:31b"}]}`)
	}))
	defer nube.Close()
	a.nubeBase = nube.URL
	// la lista de modelos es pública: sale aunque no haya clave (y sin «Authorization»)
	if w := pedir(h, "GET", "/api/nube/tags", "", tok); w.Code != 200 || auth != "" || ruta != "/api/tags" || !strings.Contains(w.Body.String(), "gemma4:31b") {
		t.Fatalf("tags sin clave: %d %s (auth %q)", w.Code, w.Body, auth)
	}
	pedir(h, "POST", "/api/nube/clave", `{"clave":"`+claveNube+`"}`, tok)
	w := pedir(h, "POST", "/api/nube/chat", `{"model":"gemma4:31b","stream":true}`, tok)
	if w.Code != 200 || auth != "Bearer "+claveNube || ruta != "/api/chat" || cuerpo != `{"model":"gemma4:31b","stream":true}` {
		t.Fatalf("chat: %d auth=%q ruta=%q cuerpo=%q", w.Code, auth, ruta, cuerpo)
	}
	if w.Header().Get("Content-Type") != "application/x-ndjson" || !strings.Contains(w.Body.String(), `"eval_count":9`) {
		t.Fatalf("transmisión: %s %s", w.Header(), w.Body)
	}
	// el saldo pasa tal cual, con cuánto esperar si la nube está llena
	if w := pedir(h, "GET", "/api/nube/balance", "", tok); w.Code != 429 || w.Header().Get("Retry-After") != "7" {
		t.Fatalf("balance: %d %v", w.Code, w.Header())
	}
}

func TestCB_G071_LaNubeSoloHaceLoPermitido(t *testing.T) {
	a, h := nuevaApp(t)
	llamadas := 0
	nube := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { llamadas++; io.WriteString(w, `{}`) }))
	defer nube.Close()
	a.nubeBase = nube.URL
	// sin clave no sale nada a la nube (salvo la lista pública de modelos)
	if w := pedir(h, "POST", "/api/nube/chat", `{"model":"gemma4:31b"}`, tok); w.Code != 401 || !strings.Contains(w.Body.String(), "sin_clave") {
		t.Fatalf("sin clave: %d %s", w.Code, w.Body)
	}
	pedir(h, "POST", "/api/nube/clave", `{"clave":"`+claveNube+`"}`, tok)
	casos := []struct{ metodo, ruta, cuerpo string }{
		{"POST", "/api/nube/pull", `{"model":"x"}`},   // no se descargan modelos de la nube
		{"POST", "/api/nube/delete", `{"model":"x"}`}, // ni se borran
		{"GET", "/api/nube/chat", ""},                 // método equivocado
		{"GET", "/api/nube/clave", ""},                // la clave nunca vuelve a la página
		{"POST", "/api/nube/chat", `{malo`},           // JSON inválido
	}
	for _, c := range casos {
		if w := pedir(h, c.metodo, c.ruta, c.cuerpo, tok); w.Code != 404 && w.Code != 400 {
			t.Fatalf("%s %s: %d %s", c.metodo, c.ruta, w.Code, w.Body)
		}
	}
	if llamadas != 0 {
		t.Fatalf("salieron %d pedidos que no debían", llamadas)
	}
	if w := pedir(h, "POST", "/api/nube/chat", `{"model":"gemma4:31b"}`, nil); w.Code != 403 && w.Code != 401 {
		t.Fatalf("sin token de la página: %d", w.Code)
	}
	a.nubeBase = "http://127.0.0.1:1"
	if w := pedir(h, "POST", "/api/nube/chat", `{"model":"gemma4:31b"}`, tok); w.Code != 502 || !strings.Contains(w.Body.String(), "sin_conexion") {
		t.Fatalf("sin internet: %d %s", w.Code, w.Body)
	}
}

func TestCB_G072_BorrarLaClaveDeLaNubeConservaLaDeClaude(t *testing.T) {
	a, h := nuevaApp(t)
	pedir(h, "POST", "/api/clave", `{"clave":"sk-ant-api03-PRUEBA-0123456789abcdef"}`, tok)
	pedir(h, "POST", "/api/nube/clave", `{"clave":"`+claveNube+`"}`, tok)
	pedir(h, "DELETE", "/api/nube/clave", "", tok)
	if c := a.loadCfg(); c.NubeClave != "" || c.Clave == "" {
		t.Fatalf("config = %+v", c)
	}
	pedir(h, "POST", "/api/nube/clave", `{"clave":"`+claveNube+`"}`, tok)
	pedir(h, "DELETE", "/api/clave", "", tok)
	if k, _ := a.nubeKey(); k != claveNube {
		t.Fatalf("borrar la de Claude borró la de Ollama: %q", k)
	}
}
