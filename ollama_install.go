package main

// Instalar Ollama desde el Traductor: descarga el instalador oficial (o usa el que ya está en
// Descargas, o el que la persona elige), revisa que esté firmado por Ollama Inc., lo ejecuta sin
// preguntas (/SILENT: se ve el avance, no pide nada ni permisos de administrador) y abre Ollama.
// El avance va a la página como líneas JSON, igual que la descarga de modelos.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const ollamaSetupURL = "https://ollama.com/download/OllamaSetup.exe"

// downloadStall: cuánto se espera sin recibir nada antes de cortar una descarga.
var downloadStall = time.Minute

// installStep es una línea de avance para la página.
type installStep struct {
	Fase    string `json:"fase"` // descargando, verificando, instalando, abriendo, listo, error
	Hecho   int64  `json:"hecho,omitempty"`
	Total   int64  `json:"total,omitempty"`
	Mensaje string `json:"mensaje,omitempty"`
}

// ollamaInstaller junta las piezas para poder probar el orden sin Windows.
type ollamaInstaller struct {
	download func(ctx context.Context, dst string, progress func(done, total int64)) error
	verify   func(path string) error // firma de Ollama Inc.
	run      func(ctx context.Context, path string) error
	start    func() error // abre Ollama y espera a que responda
}

// install recorre los pasos y avisa cada uno; src es el instalador ya en disco (vacío: descargarlo).
func (in ollamaInstaller) install(ctx context.Context, src, tmp string, emit func(installStep)) error {
	if src == "" {
		src = filepath.Join(tmp, "OllamaSetup.exe")
		var last time.Time
		err := in.download(ctx, src, func(done, total int64) {
			if time.Since(last) > 250*time.Millisecond || done == total {
				last = time.Now()
				emit(installStep{Fase: "descargando", Hecho: done, Total: total})
			}
		})
		if err != nil {
			return fmt.Errorf("no pude descargar el instalador de Ollama: %w", err)
		}
	}
	emit(installStep{Fase: "verificando"})
	if err := in.verify(src); err != nil {
		return err
	}
	emit(installStep{Fase: "instalando"})
	if err := in.run(ctx, src); err != nil {
		if ctx.Err() != nil { // se cerró la ventana: el instalador sigue solo hasta terminar
			return ctx.Err()
		}
		return fmt.Errorf("el instalador de Ollama no terminó bien: %w", err)
	}
	emit(installStep{Fase: "abriendo"})
	if err := in.start(); err != nil {
		return fmt.Errorf("Ollama quedó instalado pero no arrancó: %w", err)
	}
	emit(installStep{Fase: "listo"})
	return nil
}

// downloadTo baja una URL a un archivo, avisando el avance. Si pasa un minuto sin que llegue
// nada, la corta (una conexión colgada no debe dejar la instalación esperando para siempre).
func downloadTo(ctx context.Context, c *http.Client, src, dst string, progress func(done, total int64)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stalled atomic.Bool
	stall := time.AfterFunc(downloadStall, func() { stalled.Store(true); cancel() })
	defer stall.Stop()
	errStalled := errors.New("la descarga estuvo detenida un minuto: revisa tu internet y vuelve a intentarlo")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Traductor/"+appVersion)
	resp, err := c.Do(req)
	if err != nil {
		if stalled.Load() {
			return errStalled
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("código %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	f, err := os.Create(dst + ".parte")
	if err != nil {
		return err
	}
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			done += int64(n)
			stall.Reset(downloadStall)
			progress(done, resp.ContentLength)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if stalled.Load() {
				return errStalled
			}
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if resp.ContentLength > 0 && done != resp.ContentLength {
		return errors.New("la descarga quedó incompleta")
	}
	_ = os.Remove(dst)
	return os.Rename(dst+".parte", dst)
}

func (a *app) installTmp() string { return filepath.Join(os.TempDir(), "TraductorVidrio") }

// ollamaInstallerInfo: si ya hay un instalador descargado en Descargas, para no bajarlo otra vez.
func (a *app) ollamaInstallerInfo(w http.ResponseWriter, r *http.Request) {
	p := downloadedOllamaSetup()
	writeJSON(w, http.StatusOK, map[string]any{"puede": canInstallOllama, "descargado": filepath.Base(p), "ruta": p})
}

func (a *app) ollamaInstall(w http.ResponseWriter, r *http.Request) {
	if !canInstallOllama {
		jsonErr(w, http.StatusNotImplemented, "plataforma", "Aquí no se puede instalar Ollama desde el Traductor: descárgalo de ollama.com.")
		return
	}
	a.olStartMu.Lock() // no se instala mientras otro clic abre Ollama
	defer a.olStartMu.Unlock()
	tmp := a.installTmp()
	src := ""
	switch r.URL.Query().Get("origen") {
	case "descargas":
		if src = downloadedOllamaSetup(); src == "" {
			jsonErr(w, http.StatusNotFound, "sin_instalador", "No encontré OllamaSetup.exe en tu carpeta Descargas.")
			return
		}
	case "archivo": // la persona lo eligió con el explorador: llega en el cuerpo
		src = filepath.Join(tmp, "OllamaSetup-elegido.exe")
		if err := os.MkdirAll(tmp, 0o700); err != nil {
			jsonErr(w, http.StatusInternalServerError, "disco", err.Error())
			return
		}
		f, err := os.Create(src)
		if err == nil {
			_, err = io.Copy(f, io.LimitReader(r.Body, 4<<30))
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			jsonErr(w, http.StatusBadRequest, "archivo", "No pude recibir el archivo: "+err.Error())
			return
		}
	case "", "internet":
	default:
		jsonErr(w, http.StatusBadRequest, "origen", "Origen desconocido.")
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	fl, _ := w.(http.Flusher)
	enc := json.NewEncoder(w)
	emit := func(s installStep) {
		_ = enc.Encode(s)
		if fl != nil {
			fl.Flush()
		}
		a.touch()
	}
	base := a.ollamaURL(r)
	in := ollamaInstaller{
		download: func(ctx context.Context, dst string, p func(int64, int64)) error {
			return downloadTo(ctx, &http.Client{Transport: a.cloud.Transport}, envOr("TRADUCTOR_OLLAMA_SETUP_URL", ollamaSetupURL), dst, p)
		},
		verify: verifyOllamaSetup,
		run:    runOllamaSetup,
		start: func() error {
			app, serve := ollamaStarters()
			l := ollamaLauncher{
				up:  func() bool { _, err := a.getJSON(a.quick, base+"/api/version", nil, nil); return err == nil },
				app: app, serve: serve, appWait: 20 * time.Second, serveWait: 12 * time.Second, step: 500 * time.Millisecond, sleep: time.Sleep,
			}
			_, err := l.start()
			return err
		},
	}
	err := in.install(r.Context(), src, tmp, emit)
	if strings.HasPrefix(src, tmp) || src == "" { // el instalador temporal ya no sirve (pesa más de 1 GB)
		_ = os.Remove(filepath.Join(tmp, "OllamaSetup.exe"))
		_ = os.Remove(filepath.Join(tmp, "OllamaSetup.exe.parte"))
		_ = os.Remove(filepath.Join(tmp, "OllamaSetup-elegido.exe"))
	}
	if err != nil && r.Context().Err() == nil {
		log.Printf("ollama: no se pudo instalar: %v", err)
		emit(installStep{Fase: "error", Mensaje: sentence(err.Error())})
	}
}

// sentence: el texto de un error como oración (mayúscula inicial y punto final).
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "No se pudo instalar Ollama."
	}
	r := []rune(s)
	s = strings.ToUpper(string(r[0])) + string(r[1:])
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}
