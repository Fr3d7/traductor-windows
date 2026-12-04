package main

// Pruebas de CAJA BLANCA del arranque de Ollama y del espacio para los modelos.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// arranque simulado: cuántas esperas tarda en responder después de cada intento
func lanzador(appOK, serveOK bool, appListo, serveListo int, ya bool) (*ollamaLauncher, *[]string) {
	var pasos []string
	arriba, faltan := ya, -1
	l := &ollamaLauncher{
		up: func() bool {
			if faltan == 0 {
				arriba = true
			}
			if faltan > 0 {
				faltan--
			}
			return arriba
		},
		appWait: 3 * time.Second, serveWait: 2 * time.Second, step: 500 * time.Millisecond,
		sleep: func(time.Duration) {},
	}
	l.app = func() error {
		pasos = append(pasos, "app")
		if !appOK {
			return errors.New("no abre")
		}
		faltan = appListo
		return nil
	}
	l.serve = func() error {
		pasos = append(pasos, "serve")
		if !serveOK {
			return errors.New("no arranca")
		}
		faltan = serveListo
		return nil
	}
	return l, &pasos
}

func TestCB_G048_ArrancarOllamaConRespaldo(t *testing.T) {
	casos := []struct {
		nombre             string
		appOK, serveOK     bool
		appListo, srvListo int
		ya                 bool
		como               string
		pasos              string
		err                error
	}{
		{"ya respondía", true, true, 0, 0, true, "ya", "", nil},
		{"la app lo levanta", true, true, 2, 0, false, "app", "app", nil},
		{"la app no lo levanta: serve directo", true, true, 99, 1, false, "servidor", "app serve", nil},
		{"la app no abre: serve directo", false, true, 0, 0, false, "servidor", "app serve", nil},
		{"nada funciona", true, false, 99, 0, false, "", "app serve", errOllamaMudo},
	}
	for _, c := range casos {
		t.Run(strings.ReplaceAll(c.nombre, " ", "_"), func(t *testing.T) {
			l, pasos := lanzador(c.appOK, c.serveOK, c.appListo, c.srvListo, c.ya)
			como, err := l.start()
			if como != c.como || strings.Join(*pasos, " ") != c.pasos || (c.err == nil) != (err == nil) || (c.err != nil && !errors.Is(err, c.err)) {
				t.Fatalf("como=%q pasos=%v err=%v", como, *pasos, err)
			}
		})
	}
	sin := ollamaLauncher{up: func() bool { return false }}
	if _, err := sin.start(); !errors.Is(err, errNoOllama) {
		t.Fatalf("sin Ollama instalado: %v", err)
	}
}

func TestCB_G049_EspacioLibreParaLosModelos(t *testing.T) {
	_, h := nuevaApp(t)
	dir := filepath.Join(t.TempDir(), "modelos", "todavia", "no", "existe")
	t.Setenv("OLLAMA_MODELS", `"`+dir+`"`) // con comillas, como a veces queda en Windows
	if got := ollamaModelsDir(); got != dir {
		t.Fatalf("carpeta: %q", got)
	}
	if got := existingDir(dir); got == "" || !strings.HasPrefix(dir, got) {
		t.Fatalf("carpeta que sí existe: %q", got)
	}
	w := pedir(h, "GET", "/api/ollama-disco", "", tok)
	var r struct {
		Libre   int64  `json:"libre"`
		Carpeta string `json:"carpeta"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Libre <= 0 || r.Carpeta != dir {
		t.Fatalf("código %d: %s", w.Code, w.Body.String())
	}
	t.Setenv("TRADUCTOR_DISCO_LIBRE", "123456")
	w = pedir(h, "GET", "/api/ollama-disco", "", tok)
	if !strings.Contains(w.Body.String(), `"libre":123456`) {
		t.Fatalf("valor de prueba: %s", w.Body.String())
	}
	if w = pedir(h, "GET", "/api/ollama-disco", "", nil); w.Code != 403 && w.Code != 401 {
		t.Fatalf("sin la clave de la sesión: %d", w.Code)
	}
}

func TestCB_G050_IniciarOllamaSinOllama(t *testing.T) {
	if _, err := os.Stat(filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Ollama")); err == nil {
		t.Skip("esta PC tiene Ollama instalado")
	}
	t.Setenv("PATH", t.TempDir()) // sin ollama en PATH
	_, h := nuevaApp(t)
	w := pedir(h, "POST", "/api/ollama-iniciar", "{}", tok)
	if w.Code != 404 || !strings.Contains(w.Body.String(), "sin_ollama") {
		t.Fatalf("código %d: %s", w.Code, w.Body.String())
	}
}

func TestCB_G051_InstalarOllamaPasoAPaso(t *testing.T) {
	var pasos []string
	ok := ollamaInstaller{
		download: func(_ context.Context, dst string, p func(int64, int64)) error {
			pasos = append(pasos, "bajar:"+filepath.Base(dst))
			p(50, 100)
			p(100, 100)
			return nil
		},
		verify: func(string) error { pasos = append(pasos, "firma"); return nil },
		run:    func(context.Context, string) error { pasos = append(pasos, "instalar"); return nil },
		start:  func() error { pasos = append(pasos, "abrir"); return nil },
	}
	var fases []string
	emit := func(s installStep) { fases = append(fases, s.Fase) }
	if err := ok.install(context.Background(), "", t.TempDir(), emit); err != nil {
		t.Fatal(err)
	}
	if strings.Join(pasos, " ") != "bajar:OllamaSetup.exe firma instalar abrir" || fases[0] != "descargando" || fases[len(fases)-1] != "listo" {
		t.Fatalf("pasos=%v fases=%v", pasos, fases)
	}
	// con el instalador ya en Descargas no se baja nada; un archivo sin la firma de Ollama no se ejecuta
	pasos, fases = nil, nil
	mala := ok
	mala.verify = func(string) error { return errors.New("ese archivo no es el instalador oficial de Ollama") }
	err := mala.install(context.Background(), `C:\Users\Ana\Downloads\OllamaSetup.exe`, t.TempDir(), emit)
	if err == nil || len(pasos) != 0 || strings.Join(fases, " ") != "verificando" {
		t.Fatalf("firma mala: err=%v pasos=%v fases=%v", err, pasos, fases)
	}
}

func TestCB_G052_DescargarConAvance(t *testing.T) {
	cuerpo := strings.Repeat("x", 700<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(cuerpo)))
		io.WriteString(w, cuerpo)
	}))
	defer srv.Close()
	dst := filepath.Join(t.TempDir(), "sub", "OllamaSetup.exe")
	var ultimo, total int64
	if err := downloadTo(context.Background(), srv.Client(), srv.URL, dst, func(d, tt int64) { ultimo, total = d, tt }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); len(b) != len(cuerpo) || ultimo != total || fileExists(dst+".parte") {
		t.Fatalf("archivo %d bytes, avance %d/%d", len(b), ultimo, total)
	}
	_, h := nuevaApp(t)
	if w := pedir(h, "POST", "/api/ollama-instalar", "{}", tok); platformName != "windows" && (w.Code != 501 || !strings.Contains(w.Body.String(), "ollama.com")) {
		t.Fatalf("fuera de Windows: %d %s", w.Code, w.Body.String())
	}
}

func TestCB_G054_DescargaDetenidaSeCorta(t *testing.T) {
	viejo := downloadStall
	downloadStall = 300 * time.Millisecond
	defer func() { downloadStall = viejo }()
	listo := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		io.WriteString(w, strings.Repeat("x", 1000))
		w.(http.Flusher).Flush()
		select { // y luego nada más, como una conexión colgada
		case <-r.Context().Done():
		case <-listo:
		}
	}))
	defer srv.Close()
	defer close(listo)
	dst := filepath.Join(t.TempDir(), "OllamaSetup.exe")
	inicio := time.Now()
	err := downloadTo(context.Background(), srv.Client(), srv.URL, dst, func(int64, int64) {})
	if err == nil || !strings.Contains(err.Error(), "revisa tu internet") || time.Since(inicio) > 5*time.Second || fileExists(dst) {
		t.Fatalf("err=%v tardó %v", err, time.Since(inicio))
	}
}

func TestCB_G055_ErroresComoOracion(t *testing.T) {
	casos := map[string]string{
		"no pude descargar el instalador de Ollama: código 404": "No pude descargar el instalador de Ollama: código 404.",
		"él dijo que sí.": "Él dijo que sí.",
		"   ":             "No se pudo instalar Ollama.",
	}
	for in, want := range casos {
		if got := sentence(in); got != want {
			t.Fatalf("sentence(%q) = %q", in, got)
		}
	}
}
