package main

// Ollama: arrancarlo de forma confiable y medir el espacio para los modelos.

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	errNoOllama   = errors.New("No encontré Ollama instalado en esta PC.")
	errOllamaMudo = errors.New("Ollama está instalado, pero su servidor no arrancó.")
)

// ollamaLauncher abre Ollama y espera a que su servidor responda. Primero prueba con la app
// de la bandeja; si esa no levanta el servidor (en Windows pasa con Ollama 0.33 a 0.40 cuando
// la variable PATH tiene comillas sueltas), arranca «ollama serve» directamente.
type ollamaLauncher struct {
	up        func() bool  // ¿responde el servidor?
	app       func() error // abre la app de la bandeja; nil si no está instalada
	serve     func() error // arranca «ollama serve»; nil si no está
	appWait   time.Duration
	serveWait time.Duration
	step      time.Duration
	sleep     func(time.Duration)
}

// start devuelve cómo quedó abierto: «ya» (ya respondía), «app» o «servidor».
func (l ollamaLauncher) start() (string, error) {
	if l.up() {
		return "ya", nil
	}
	if l.app == nil && l.serve == nil {
		return "", errNoOllama
	}
	var last error
	if l.app != nil {
		if err := l.app(); err != nil {
			last = err
		} else if l.wait(l.appWait) {
			return "app", nil
		}
	}
	if l.serve != nil {
		if err := l.serve(); err != nil {
			last = err
		} else if l.wait(l.serveWait) {
			return "servidor", nil
		}
	}
	if last != nil {
		return "", fmt.Errorf("%w (%v)", errOllamaMudo, last)
	}
	return "", errOllamaMudo
}

func (l ollamaLauncher) wait(d time.Duration) bool {
	for t := time.Duration(0); t < d; t += l.step {
		l.sleep(l.step)
		if l.up() {
			return true
		}
	}
	return false
}

// ollamaURL: la dirección de Ollama que usa la página (la de Ajustes, si puso una).
func (a *app) ollamaURL(r *http.Request) string {
	if v := strings.TrimRight(strings.TrimSpace(r.Header.Get("X-Ollama")), "/"); v != "" {
		if u, err := url.Parse(v); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return v
		}
	}
	return a.ollama
}

func (a *app) ollamaStart(w http.ResponseWriter, r *http.Request) {
	a.olStartMu.Lock() // dos clics seguidos no abren dos veces
	defer a.olStartMu.Unlock()
	base := a.ollamaURL(r)
	app, serve := ollamaStarters()
	l := ollamaLauncher{
		up: func() bool {
			_, err := a.getJSON(a.quick, base+"/api/version", nil, nil)
			return err == nil
		},
		app: app, serve: serve,
		appWait: 15 * time.Second, serveWait: 12 * time.Second, step: 500 * time.Millisecond, sleep: time.Sleep,
	}
	como, err := l.start()
	if err != nil {
		code, tipo := http.StatusServiceUnavailable, "ollama_mudo"
		if errors.Is(err, errNoOllama) {
			code, tipo = http.StatusNotFound, "sin_ollama"
		}
		log.Printf("ollama: no arrancó: %v", err)
		jsonErr(w, code, tipo, err.Error())
		return
	}
	if como == "servidor" {
		log.Printf("ollama: la app no levantó el servidor; se arrancó «ollama serve»")
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "como": como})
}

// ollamaModelsDir: carpeta donde Ollama guarda los modelos (OLLAMA_MODELS o ~/.ollama/models).
func ollamaModelsDir() string {
	if v := strings.Trim(strings.TrimSpace(os.Getenv("OLLAMA_MODELS")), `"'`); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ollama", "models")
}

// existingDir sube desde d hasta la primera carpeta que exista (la de modelos se crea al
// descargar el primero).
func existingDir(d string) string {
	for d != "" {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			return d
		}
		p := filepath.Dir(d)
		if p == d {
			break
		}
		d = p
	}
	return ""
}

// ollamaDisk dice cuánto espacio libre hay donde van los modelos (-1 si no se pudo medir).
func (a *app) ollamaDisk(w http.ResponseWriter, r *http.Request) {
	dir := ollamaModelsDir()
	out := map[string]any{"carpeta": dir, "libre": int64(-1)}
	if v := os.Getenv("TRADUCTOR_DISCO_LIBRE"); v != "" { // para las pruebas
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			out["libre"] = n
		}
	} else if d := existingDir(dir); d != "" {
		if n, err := freeSpace(d); err == nil {
			out["libre"] = n
		}
	}
	writeJSON(w, http.StatusOK, out)
}
