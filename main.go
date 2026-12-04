// Traductor: traductor inglés ⇄ español con interfaz de vidrio.
//
// El ejecutable levanta un servidor local (solo 127.0.0.1) que sirve la
// interfaz y hace de puente hacia la IA:
//   - Ollama (gratis, código abierto, corre en la PC) en http://127.0.0.1:11434
//   - Claude (de pago, con la clave de API del usuario, cifrada con DPAPI)
//
// La ventana se abre con Microsoft Edge en modo aplicación (sin pestañas ni
// barra de direcciones) usando un perfil propio.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

const (
	appID      = "traductor-vidrio"
	appVersion = "1.5.1"
	basePort   = 47811
	claudeVer  = "2026-10-21"
	maxAIBody  = 25 << 20
	maxKVBody  = 16 << 20
)

var kvNames = map[string]bool{"preferencias": true, "memoria": true}

var sessID = regexp.MustCompile(`^[a-z0-9]{4,40}$`)

// maxSessFiles: tope de archivos de traducciones que se leen o se borran de una vez.
const maxSessFiles = 1000

var openHosts = map[string]bool{
	"platform.claude.com": true, "console.anthropic.com": true, "docs.claude.com": true,
	"support.claude.com": true, "www.anthropic.com": true, "claude.ai": true,
	"ollama.com": true, "www.ollama.com": true, "github.com": true,
	"apod.nasa.gov": true, "science.nasa.gov": true,
}

type app struct {
	port     int
	token    string
	owner    string
	dataDir  string
	localDir string
	apiBase  string
	ollama   string
	nubeBase string // Ollama en la nube (https://ollama.com); las pruebas lo apuntan al simulador

	mu          sync.Mutex
	fileMu      sync.Mutex
	cfgMu       sync.Mutex
	clock       clockState
	nasa        nasaState
	upd         updateCache
	lastSeen    time.Time
	byeAt       time.Time
	ownsBrowser bool
	quit        chan string // cerrar el programa (lo usa /api/cerrar al llegar una versión nueva)
	vieja       string      // versión anterior que sigue abierta en otro puerto (para avisar en la página)
	started     time.Time
	frame       frameDriver // barra redondeada (marco de la ventana)
	olStartMu   sync.Mutex  // un solo arranque de Ollama a la vez

	cloud *http.Client
	local *http.Client
	quick *http.Client
}

func main() {
	a := &app{
		started:  time.Now(),
		apiBase:  strings.TrimRight(envOr("TRADUCTOR_API_BASE", "https://api.anthropic.com"), "/"),
		ollama:   ollamaBase(),
		nubeBase: strings.TrimRight(envOr("TRADUCTOR_OLLAMA_NUBE", "https://ollama.com"), "/"),
	}
	a.setupDirs()
	a.setupLog()
	a.owner = ownerID()
	a.cloud = &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 3 * time.Minute,
		TLSHandshakeTimeout:   20 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	}}
	a.local = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 20 * time.Minute}}
	a.quick = &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}}

	ln, port, other := a.listen()
	if other != 0 {
		log.Printf("ya hay un Traductor abierto en el puerto %d; abro otra ventana", other)
		if err := a.openWindow(other, nil); err != nil {
			showMessage("Traductor", "No pude abrir la ventana del Traductor:\n"+err.Error(), true)
		}
		return
	}
	if ln == nil {
		showMessage("Traductor", "No pude iniciar el Traductor: no hay un puerto local disponible.", true)
		os.Exit(1)
	}
	a.port = port
	a.token = randHex(24)
	log.Printf("Traductor %s en http://127.0.0.1:%d/ (datos: %s)", appVersion, port, a.dataDir)

	done := make(chan string, 4)
	a.quit = done
	srv := &http.Server{Handler: a.routes(), ReadHeaderTimeout: 15 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Println("servidor:", err)
		}
	}()

	go a.clockLoop()

	if os.Getenv("TRADUCTOR_NO_EXIT") == "" {
		go a.watch(done)
	}
	if os.Getenv("TRADUCTOR_NO_BROWSER") == "" {
		if err := a.openWindow(port, done); err != nil {
			showMessage("Traductor", "No pude abrir la ventana:\n"+err.Error(), true)
		}
	} else {
		fmt.Printf("Abre http://127.0.0.1:%d/\n", port)
	}
	reason := <-done
	log.Println("cerrando:", reason)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

// ---------- arranque ----------

func (a *app) setupDirs() {
	if h := os.Getenv("TRADUCTOR_HOME"); h != "" {
		a.dataDir, a.localDir = filepath.Join(h, "datos"), filepath.Join(h, "local")
	} else {
		cfg, err := os.UserConfigDir()
		if err != nil {
			cfg = os.TempDir()
		}
		cache, err := os.UserCacheDir()
		if err != nil {
			cache = cfg
		}
		a.dataDir = filepath.Join(cfg, "TraductorVidrio")
		a.localDir = filepath.Join(cache, "TraductorVidrio")
	}
	_ = os.MkdirAll(filepath.Join(a.dataDir, "datos"), 0o700)
	_ = os.MkdirAll(a.sessDir(), 0o700)
	_ = os.MkdirAll(a.localDir, 0o700)
}

func (a *app) sessDir() string { return filepath.Join(a.dataDir, "sesiones") }

func (a *app) setupLog() {
	p := filepath.Join(a.localDir, "traductor.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 1<<20 {
		_ = os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	if os.Getenv("TRADUCTOR_NO_BROWSER") != "" {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	} else {
		log.SetOutput(f)
	}
}

// listen toma el primer puerto libre desde 47811. Si en uno ya está el Traductor: si es la misma
// versión (o una más nueva) se abre otra ventana de ese; si es una versión anterior (la ventana vieja
// seguía abierta al abrir la nueva), se le pide que se cierre y se usa su puerto. Las versiones antes
// de la 1.4.1 no saben cerrarse así: entonces se usa el puerto siguiente, para que se vea la nueva.
func (a *app) listen() (net.Listener, int, int) {
	start := basePort
	if p, err := strconv.Atoi(os.Getenv("TRADUCTOR_PORT")); err == nil && p > 0 {
		start = p
	}
	try := func(port int) net.Listener {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return nil
		}
		return ln
	}
	for port := start; port < start+15; port++ {
		if ln := try(port); ln != nil {
			return ln, port, 0
		}
		ours, ver := a.pingPort(port)
		if !ours {
			continue
		}
		if compareVersions(ver, appVersion) >= 0 {
			return nil, 0, port
		}
		log.Printf("en el puerto %d está el Traductor %s (anterior); le pido que se cierre", port, ver)
		if a.askToClose(port) {
			for i := 0; i < 50; i++ { // hasta 5 s
				time.Sleep(100 * time.Millisecond)
				if ln := try(port); ln != nil {
					return ln, port, 0
				}
			}
		}
		log.Printf("el Traductor %s sigue en el puerto %d; uso otro", ver, port)
		a.vieja = ver
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, 0, 0
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, 0
}

func (a *app) isOurs(port int) bool {
	ours, _ := a.pingPort(port)
	return ours
}

// pingPort: ¿en ese puerto está el Traductor de este usuario? y de qué versión.
func (a *app) pingPort(port int) (bool, string) {
	resp, err := a.quick.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", port))
	if err != nil {
		return false, ""
	}
	defer resp.Body.Close()
	var p struct{ App, Owner, Version string }
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&p) != nil {
		return false, ""
	}
	return p.App == appID && p.Owner == a.owner, p.Version
}

var tokenMeta = regexp.MustCompile(`name="app-token" content="([0-9a-f]+)"`)

// askToClose le pide al Traductor de ese puerto que cierre su ventana y termine (POST /api/cerrar,
// con la clave de su página). Devuelve si aceptó.
func (a *app) askToClose(port int) bool {
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	resp, err := a.quick.Get(base + "/")
	if err != nil {
		return false
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	m := tokenMeta.FindSubmatch(b)
	if m == nil {
		return false
	}
	req, _ := http.NewRequest(http.MethodPost, base+"/api/cerrar", nil)
	req.Header.Set("X-Token", string(m[1]))
	resp, err = a.quick.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// closeForUpdate: llegó una versión más nueva del Traductor. Se cierra la ventana y el programa,
// así la nueva usa el mismo puerto (y la misma dirección para Edge).
func (a *app) closeForUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	go func() {
		time.Sleep(150 * time.Millisecond)
		if a.frame != nil {
			_, _ = a.frame.Action("cerrar", "", "")
		}
		if a.quit != nil {
			select {
			case a.quit <- "llegó una versión nueva":
			default:
			}
		}
	}()
}

// openWindow abre la interfaz en una ventana de Edge (o Chrome) en modo app.
// Si done no es nil, el cierre de esa ventana termina el programa.
func (a *app) openWindow(port int, done chan<- string) error {
	u := fmt.Sprintf("http://127.0.0.1:%d/", port)
	exe := findBrowser()
	if exe == "" {
		log.Println("no encontré Edge ni Chrome; uso el navegador predeterminado")
		return openURL(u)
	}
	args := []string{
		"--app=" + u,
		"--user-data-dir=" + filepath.Join(a.localDir, "Ventana"),
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-mode",
		"--disable-background-timer-throttling",
		"--disable-renderer-backgrounding",
		"--disable-backgrounding-occluded-windows",
		"--disable-features=Translate,msUndersideButton",
		"--autoplay-policy=no-user-gesture-required",
	}
	if x, y, w, h, ok := workArea(); ok && w > 400 && h > 300 {
		ww, wh := min(1360, w-96), min(920, h-64) // con margen: así se ven las esquinas redondeadas
		ww, wh = max(ww, min(w, 820)), max(wh, min(h, 600))
		args = append(args,
			fmt.Sprintf("--window-size=%d,%d", ww, wh),
			fmt.Sprintf("--window-position=%d,%d", x+(w-ww)/2, y+(h-wh)/2))
	}
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		log.Println("no pude iniciar el navegador:", err)
		return openURL(u)
	}
	log.Printf("ventana abierta con %s (pid %d)", exe, cmd.Process.Pid)
	if done == nil {
		go func() { _ = cmd.Wait() }()
		return nil
	}
	a.mu.Lock()
	a.ownsBrowser = true
	a.mu.Unlock()
	go func() {
		t0 := time.Now()
		err := cmd.Wait()
		a.mu.Lock()
		a.ownsBrowser = false
		a.mu.Unlock()
		if time.Since(t0) > 10*time.Second {
			done <- fmt.Sprintf("se cerró la ventana (%v)", err)
			return
		}
		log.Println("el navegador pasó la ventana a otro proceso; sigo con latidos")
	}()
	return nil
}

// watch cierra el programa cuando la ventana deja de existir.
func (a *app) watch(done chan<- string) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	prev := time.Now()
	for now := range tick.C {
		if now.Sub(prev) > 30*time.Second { // la PC estuvo suspendida
			a.touch()
		}
		prev = now
		a.mu.Lock()
		seen, bye, owns := a.lastSeen, a.byeAt, a.ownsBrowser
		a.mu.Unlock()
		if reason := exitReason(now, a.started, seen, bye, owns); reason != "" {
			done <- reason
			return
		}
	}
}

// exitReason decide si el programa debe cerrarse (cadena vacía = seguir abierto).
func exitReason(now, started, seen, bye time.Time, owns bool) string {
	if !bye.IsZero() && !seen.After(bye) && now.Sub(bye) > 20*time.Second {
		return "la ventana se cerró"
	}
	if owns {
		return ""
	}
	if seen.IsZero() {
		if now.Sub(started) > 3*time.Minute {
			return "no se abrió ninguna ventana"
		}
		return ""
	}
	if now.Sub(seen) > 2*time.Minute {
		return "sin señal de la ventana"
	}
	return ""
}

func (a *app) touch() {
	a.mu.Lock()
	a.lastSeen = time.Now()
	a.mu.Unlock()
}

// ---------- rutas ----------

func (a *app) routes() http.Handler {
	if a.frame == nil {
		a.frame = newFrame()
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", a.index)
	m.HandleFunc("GET /icon.png", a.static("web/icon.png", "image/png"))
	m.HandleFunc("GET /core.js", a.static("web/core.js", "text/javascript; charset=utf-8"))
	m.HandleFunc("GET /app.js", a.static("web/app.js", "text/javascript; charset=utf-8"))
	m.HandleFunc("GET /api/ping", a.ping)
	m.HandleFunc("GET /api/estado", a.auth(a.state))
	m.HandleFunc("POST /api/clave", a.auth(a.setKey))
	m.HandleFunc("DELETE /api/clave", a.auth(a.delKey))
	m.HandleFunc("POST /api/clave/probar", a.auth(a.testKey))
	m.HandleFunc("POST /api/claude", a.auth(a.claude))
	m.HandleFunc("GET /api/ollama/{op}", a.auth(a.ollamaProxy))
	m.HandleFunc("POST /api/ollama/{op}", a.auth(a.ollamaProxy))
	m.HandleFunc("DELETE /api/ollama/{op}", a.auth(a.ollamaProxy))
	m.HandleFunc("POST /api/nube/clave", a.auth(a.nubeSetKey))
	m.HandleFunc("DELETE /api/nube/clave", a.auth(a.nubeDelKey))
	m.HandleFunc("GET /api/nube/{op}", a.auth(a.nubeProxy))
	m.HandleFunc("POST /api/nube/{op}", a.auth(a.nubeProxy))
	m.HandleFunc("POST /api/ollama-iniciar", a.auth(a.ollamaStart))
	m.HandleFunc("GET /api/ollama-disco", a.auth(a.ollamaDisk))
	m.HandleFunc("GET /api/ollama-instalador", a.auth(a.ollamaInstallerInfo))
	m.HandleFunc("POST /api/ollama-instalar", a.auth(a.ollamaInstall))
	m.HandleFunc("GET /api/datos/{name}", a.auth(a.getData))
	m.HandleFunc("PUT /api/datos/{name}", a.auth(a.putData))
	m.HandleFunc("POST /api/datos/{name}", a.auth(a.putData))
	m.HandleFunc("GET /api/sesiones", a.auth(a.listSessions))
	m.HandleFunc("DELETE /api/sesiones", a.auth(a.delAllSessions))
	m.HandleFunc("PUT /api/sesiones/{id}", a.auth(a.putSession))
	m.HandleFunc("DELETE /api/sesiones/{id}", a.auth(a.delSession))
	m.HandleFunc("POST /api/sesiones/borrar", a.auth(a.delSessions))
	m.HandleFunc("GET /api/fondo", a.auth(a.wallpaper))
	m.HandleFunc("GET /api/fondos", a.auth(a.fondosGet))
	m.HandleFunc("POST /api/fondos", a.auth(a.fondoAdd))
	m.HandleFunc("GET /api/fondos/{id}", a.auth(a.fondoImage))
	m.HandleFunc("DELETE /api/fondos/{id}", a.auth(a.fondoDel))
	m.HandleFunc("GET /api/hora", a.auth(a.timeNow))
	m.HandleFunc("POST /api/hora/sincronizar", a.auth(a.timeSync))
	m.HandleFunc("GET /api/nasa", a.auth(a.nasaInfo))
	m.HandleFunc("POST /api/nasa/actualizar", a.auth(a.nasaRefresh))
	m.HandleFunc("GET /api/nasa/imagen", a.auth(a.nasaImage))
	m.HandleFunc("POST /api/nasa/ajustes", a.auth(a.nasaKey))
	m.HandleFunc("GET /api/actualizaciones", a.auth(a.updatesCheck))
	m.HandleFunc("POST /api/abrir", a.auth(a.open))
	m.HandleFunc("POST /api/dictado-windows", a.auth(a.voiceTyping))
	m.HandleFunc("POST /api/ocr", a.auth(a.ocr))
	m.HandleFunc("GET /api/ventana", a.auth(a.frameGet))
	m.HandleFunc("POST /api/ventana/marco", a.auth(a.frameSet))
	m.HandleFunc("POST /api/ventana/medidas", a.auth(a.frameMeasure))
	m.HandleFunc("POST /api/ventana/accion/{accion}", a.auth(a.frameAction))
	m.HandleFunc("POST /api/latido", a.auth(a.heartbeat))
	m.HandleFunc("POST /api/adios", a.auth(a.bye))
	m.HandleFunc("POST /api/cerrar", a.auth(a.closeForUpdate))
	return a.guard(m)
}

// guard rechaza cualquier petición que no venga de la propia app (evita DNS rebinding).
func (a *app) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != fmt.Sprintf("127.0.0.1:%d", a.port) && r.Host != fmt.Sprintf("localhost:%d", a.port) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// auth exige el token de esta sesión: otras páginas web no pueden usar el puente.
func (a *app) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t := r.Header.Get("X-Token")
		if t == "" {
			t = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(t), []byte(a.token)) != 1 {
			jsonErr(w, http.StatusForbidden, "token", "Sesión no válida: cierra y vuelve a abrir el Traductor.")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			o := r.Header.Get("Origin")
			if o != "" && o != fmt.Sprintf("http://127.0.0.1:%d", a.port) && o != fmt.Sprintf("http://localhost:%d", a.port) {
				jsonErr(w, http.StatusForbidden, "origen", "Origen no permitido.")
				return
			}
		}
		h(w, r)
	}
}

func (a *app) index(w http.ResponseWriter, r *http.Request) {
	b, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "falta la interfaz", http.StatusInternalServerError)
		return
	}
	b = bytes.ReplaceAll(b, []byte("{{TOKEN}}"), []byte(a.token))
	b = bytes.ReplaceAll(b, []byte("{{VERSION}}"), []byte(appVersion))
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' data: blob:; connect-src 'self'; font-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_, _ = w.Write(b)
}

func (a *app) static(name, ctype string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := webFS.ReadFile(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", ctype)
		if strings.HasSuffix(name, ".js") {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "max-age=86400")
		}
		_, _ = w.Write(b)
	}
}

func (a *app) ping(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"app": appID, "version": appVersion, "owner": a.owner})
}

func (a *app) state(w http.ResponseWriter, r *http.Request) {
	a.touch()
	key, from := a.apiKey()
	nk, nfrom := a.nubeKey()
	cfg := a.loadCfg()
	olApp, olCli := findOllama()
	writeJSON(w, http.StatusOK, map[string]any{
		"version":         appVersion,
		"versionVieja":    a.vieja,
		"plataforma":      platformName,
		"tieneClave":      key != "",
		"pista":           hint(key),
		"claveDe":         from,
		"nubeClave":       nk != "",
		"nubePista":       hint(nk),
		"nubeDe":          nfrom,
		"fondoWindows":    canSnapshotDesktop || systemWallpaper() != "",
		"ollamaInstalado": olApp != "" || olCli != "",
		"ollamaURL":       a.ollama,
		"datos":           a.dataDir,
		"nasaHD":          cfg.NasaHD,
	})
}

// ---------- clave de API (cifrada con DPAPI en Windows) ----------

type config struct {
	Clave       string `json:"clave,omitempty"`
	Cifrado     string `json:"cifrado,omitempty"`
	NubeClave   string `json:"nube_clave,omitempty"` // clave de API de ollama.com (Ollama en la nube), cifrada
	NubeCifrado string `json:"nube_cifrado,omitempty"`
	NasaHD      bool   `json:"nasa_hd,omitempty"`
}

// updateCfg lee, modifica y guarda la configuración sin pisar cambios simultáneos.
func (a *app) updateCfg(fn func(*config)) error {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	c := a.loadCfg()
	fn(&c)
	return a.saveCfg(c)
}

func (a *app) cfgPath() string { return filepath.Join(a.dataDir, "config.json") }

func (a *app) loadCfg() config {
	var c config
	if b, err := os.ReadFile(a.cfgPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func (a *app) saveCfg(c config) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	a.fileMu.Lock()
	defer a.fileMu.Unlock()
	return writeAtomic(a.cfgPath(), b)
}

func (a *app) apiKey() (string, string) {
	c := a.loadCfg()
	if c.Clave != "" {
		if raw, err := base64.StdEncoding.DecodeString(c.Clave); err == nil {
			if plain, err := unprotectSecret(raw, c.Cifrado); err == nil {
				return strings.TrimSpace(string(plain)), "app"
			} else {
				log.Println("no pude descifrar la clave guardada:", err)
			}
		}
	}
	if k := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")); k != "" {
		return k, "entorno"
	}
	return "", ""
}

func hint(k string) string {
	if len(k) < 16 {
		return ""
	}
	return k[:7] + "…" + k[len(k)-4:]
}

func (a *app) setKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Clave string `json:"clave"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
		jsonErr(w, http.StatusBadRequest, "formato", "Solicitud inválida.")
		return
	}
	k := strings.TrimSpace(in.Clave)
	if !strings.HasPrefix(k, "sk-ant-") || len(k) < 24 || len(k) > 400 || strings.ContainsAny(k, " \t\r\n") {
		jsonErr(w, http.StatusBadRequest, "clave", "Esa no parece una clave de API de Anthropic (empieza con sk-ant-).")
		return
	}
	enc, method, err := protectSecret([]byte(k))
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "cifrado", "No pude cifrar la clave: "+err.Error())
		return
	}
	if err := a.updateCfg(func(c *config) { c.Clave, c.Cifrado = base64.StdEncoding.EncodeToString(enc), method }); err != nil {
		jsonErr(w, http.StatusInternalServerError, "disco", "No pude guardar la clave: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pista": hint(k)})
}

func (a *app) delKey(w http.ResponseWriter, r *http.Request) {
	_ = a.updateCfg(func(c *config) { c.Clave, c.Cifrado = "", "" })
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// testKey valida la clave con la lista de modelos (no consume saldo).
func (a *app) testKey(w http.ResponseWriter, r *http.Request) {
	key, _ := a.apiKey()
	if key == "" {
		jsonErr(w, http.StatusBadRequest, "sin_clave", "No hay clave guardada.")
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, a.apiBase+"/v1/models?limit=1", nil)
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", claudeVer)
	resp, err := a.cloud.Do(req)
	if err != nil {
		jsonErr(w, http.StatusBadGateway, "sin_conexion", "Sin conexión con Anthropic: "+err.Error())
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- puentes de IA ----------

func (a *app) claude(w http.ResponseWriter, r *http.Request) {
	a.touch()
	body, err := io.ReadAll(io.LimitReader(r.Body, maxAIBody+1))
	if err != nil {
		return
	}
	if len(body) > maxAIBody {
		jsonErr(w, http.StatusRequestEntityTooLarge, "request_too_large", "La solicitud es demasiado grande.")
		return
	}
	if !json.Valid(body) {
		jsonErr(w, http.StatusBadRequest, "formato", "Solicitud inválida.")
		return
	}
	key, _ := a.apiKey()
	if key == "" {
		jsonErr(w, http.StatusUnauthorized, "sin_clave", "No hay clave de API configurada.")
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, a.apiBase+"/v1/messages", bytes.NewReader(body))
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", claudeVer)
	req.Header.Set("content-type", "application/json")
	a.pipe(w, r, a.cloud, req)
}

// delete: «Eliminar» un modelo en Ajustes lo borra del disco (como «ollama rm»).
// ps: qué modelos están cargados y cuánto va en la tarjeta de video (para saber si la PC usa solo el procesador).
var ollamaOps = map[string]string{"version": "GET", "tags": "GET", "ps": "GET", "show": "POST", "chat": "POST", "pull": "POST", "delete": "DELETE"}

func (a *app) ollamaProxy(w http.ResponseWriter, r *http.Request) {
	a.touch()
	op := r.PathValue("op")
	method, ok := ollamaOps[op]
	if !ok || method != r.Method {
		jsonErr(w, http.StatusNotFound, "no_existe", "Operación desconocida.")
		return
	}
	base := a.ollamaURL(r)
	var body io.Reader
	if method == http.MethodPost || method == http.MethodDelete {
		b, err := io.ReadAll(io.LimitReader(r.Body, maxAIBody+1))
		if err != nil {
			return
		}
		if len(b) > maxAIBody {
			jsonErr(w, http.StatusRequestEntityTooLarge, "request_too_large", "La solicitud es demasiado grande.")
			return
		}
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(r.Context(), method, base+"/api/"+op, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c := a.local
	if op == "version" || op == "tags" {
		c = a.quick
	}
	a.pipe(w, r, c, req)
}

// pipe reenvía la respuesta tal cual, vaciando el búfer en cada trozo (streaming).
func (a *app) pipe(w http.ResponseWriter, r *http.Request, c *http.Client, req *http.Request) {
	resp, err := c.Do(req)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		jsonErr(w, http.StatusBadGateway, "sin_conexion", err.Error())
		return
	}
	defer resp.Body.Close()
	h := w.Header()
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		h.Set("Content-Type", ct)
	}
	if ra := resp.Header.Get("Retry-After"); ra != "" { // la nube dice cuánto esperar cuando está llena
		h.Set("Retry-After", ra)
	}
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	fl, _ := w.(http.Flusher)
	buf := make([]byte, 32<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
			a.touch()
		}
		if rerr != nil {
			return
		}
	}
}

// ---------- datos de la app (preferencias, sesiones, memoria de ejemplos) ----------

func (a *app) kvPath(name string) (string, bool) {
	if !kvNames[name] {
		return "", false
	}
	return filepath.Join(a.dataDir, "datos", name+".json"), true
}

func (a *app) getData(w http.ResponseWriter, r *http.Request) {
	p, ok := a.kvPath(r.PathValue("name"))
	if !ok {
		jsonErr(w, http.StatusNotFound, "no_existe", "Dato desconocido.")
		return
	}
	b, err := os.ReadFile(p)
	if err != nil || !json.Valid(b) {
		b = []byte("null")
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

func (a *app) putData(w http.ResponseWriter, r *http.Request) {
	p, ok := a.kvPath(r.PathValue("name"))
	if !ok {
		jsonErr(w, http.StatusNotFound, "no_existe", "Dato desconocido.")
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxKVBody+1))
	if err != nil {
		return
	}
	if len(b) > maxKVBody {
		jsonErr(w, http.StatusRequestEntityTooLarge, "grande", "Demasiados datos.")
		return
	}
	if !json.Valid(b) {
		jsonErr(w, http.StatusBadRequest, "formato", "JSON inválido.")
		return
	}
	a.fileMu.Lock()
	err = writeAtomic(p, b)
	a.fileMu.Unlock()
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "disco", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- sesiones: cada traducción en su propio archivo ----------

func (a *app) listSessions(w http.ResponseWriter, r *http.Request) {
	type entry struct {
		name string
		mt   time.Time
	}
	ents, _ := os.ReadDir(a.sessDir())
	var list []entry
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if fi, err := e.Info(); err == nil {
			list = append(list, entry{e.Name(), fi.ModTime()})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mt.After(list[j].mt) })
	if len(list) > maxSessFiles { // la página guarda hasta 200 traducciones y 300 en la papelera
		list = list[:maxSessFiles]
	}
	var buf bytes.Buffer
	buf.WriteByte('[')
	n := 0
	for _, e := range list {
		b, err := os.ReadFile(filepath.Join(a.sessDir(), e.name))
		if err != nil || !json.Valid(b) {
			continue
		}
		if n > 0 {
			buf.WriteByte(',')
		}
		buf.Write(b)
		n++
	}
	buf.WriteByte(']')
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

func (a *app) putSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !sessID.MatchString(id) {
		jsonErr(w, http.StatusBadRequest, "id", "Identificador inválido.")
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20+1))
	if err != nil {
		return
	}
	if len(b) > 4<<20 || !json.Valid(b) {
		jsonErr(w, http.StatusBadRequest, "formato", "Traducción inválida o demasiado grande.")
		return
	}
	a.fileMu.Lock()
	err = writeAtomic(filepath.Join(a.sessDir(), id+".json"), b)
	a.fileMu.Unlock()
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "disco", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *app) delSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !sessID.MatchString(id) {
		jsonErr(w, http.StatusBadRequest, "id", "Identificador inválido.")
		return
	}
	a.fileMu.Lock()
	_ = os.Remove(filepath.Join(a.sessDir(), id+".json"))
	a.fileMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// delSessions borra para siempre varias traducciones de una vez (vaciar la papelera, borrar las
// seleccionadas o las de una fecha o una palabra). Los identificadores que no son válidos se
// rechazan todos: así un error de la página no borra a medias.
func (a *app) delSessions(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&in); err != nil || len(in.IDs) > maxSessFiles {
		jsonErr(w, http.StatusBadRequest, "formato", "Lista inválida.")
		return
	}
	for _, id := range in.IDs {
		if !sessID.MatchString(id) {
			jsonErr(w, http.StatusBadRequest, "id", "Identificador inválido.")
			return
		}
	}
	n := 0
	a.fileMu.Lock()
	for _, id := range in.IDs {
		if os.Remove(filepath.Join(a.sessDir(), id+".json")) == nil {
			n++
		}
	}
	a.fileMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "borradas": n})
}

func (a *app) delAllSessions(w http.ResponseWriter, r *http.Request) {
	a.fileMu.Lock()
	_ = os.RemoveAll(a.sessDir())
	_ = os.MkdirAll(a.sessDir(), 0o700)
	a.fileMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- fondo de pantalla ----------

func (a *app) wallpaper(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("TRADUCTOR_WALLPAPER") == "" {
		if b, ok := desktopImage(); ok { // el fondo que Windows está mostrando ahora
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(b)
			return
		}
	}
	p := systemWallpaper()
	if p == "" {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		http.NotFound(w, r)
		return
	}
	ct := http.DetectContentType(b)
	if !strings.HasPrefix(ct, "image/") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}

// ---------- utilidades del sistema ----------

func (a *app) open(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL string `json:"url"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	u, err := url.Parse(in.URL)
	if err != nil || u.Scheme != "https" || !openHosts[u.Hostname()] {
		jsonErr(w, http.StatusBadRequest, "url", "Enlace no permitido.")
		return
	}
	if err := openURL(u.String()); err != nil {
		jsonErr(w, http.StatusInternalServerError, "abrir", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *app) voiceTyping(w http.ResponseWriter, r *http.Request) {
	if err := startVoiceTyping(); err != nil {
		jsonErr(w, http.StatusNotImplemented, "no_disponible", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *app) heartbeat(w http.ResponseWriter, r *http.Request) {
	a.touch()
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) bye(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	a.byeAt = time.Now()
	a.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, typ, msg string) {
	writeJSON(w, code, map[string]any{"type": "error", "error": map[string]string{"type": typ, "message": msg}})
}

func writeAtomic(p string, b []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && fi.Size() > 0
}

func ownerID() string {
	name := "?"
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	host, _ := os.Hostname()
	s := sha256.Sum256([]byte(name + "@" + host))
	return hex.EncodeToString(s[:8])
}

func ollamaBase() string {
	h := strings.TrimSpace(os.Getenv("OLLAMA_HOST"))
	if h == "" {
		return "http://127.0.0.1:11434"
	}
	if !strings.Contains(h, "://") {
		h = "http://" + h
	}
	u, err := url.Parse(h)
	if err != nil || u.Host == "" {
		return "http://127.0.0.1:11434"
	}
	host, port := u.Hostname(), u.Port()
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "11434"
	}
	scheme := u.Scheme
	if scheme != "https" {
		scheme = "http"
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}
