package main

// Pruebas de CAJA BLANCA (Go): integraciones con servicios externos usando servidores falsos.

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// servidor NTP falso: responde con la hora local + skew
func ntpFalso(t *testing.T, skew time.Duration) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 128)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 48 {
				continue
			}
			now := time.Now().Add(skew)
			resp := make([]byte, 48)
			resp[0] = 4<<3 | 4
			resp[1] = 1
			copy(resp[24:32], buf[40:48])
			binary.BigEndian.PutUint64(resp[32:], toNTP(now))
			binary.BigEndian.PutUint64(resp[40:], toNTP(time.Now().Add(skew)))
			pc.WriteTo(resp, addr)
		}
	}()
	return pc.LocalAddr().String()
}

func TestCB_G028_ConsultaNTPReal(t *testing.T) {
	addr := ntpFalso(t, 2*time.Second)
	off, delay, st, err := ntpQuery(addr, 2*time.Second)
	if err != nil || st != 1 {
		t.Fatal(err)
	}
	if d := off - 2*time.Second; d > 5*time.Millisecond || d < -5*time.Millisecond {
		t.Fatalf("desfase = %v", off)
	}
	if delay > 50*time.Millisecond {
		t.Fatalf("retraso local demasiado alto: %v", delay)
	}
}

func TestCB_G029_SincronizarRelojYRespaldoHTTP(t *testing.T) {
	a, _ := nuevaApp(t)
	t.Setenv("TRADUCTOR_NTP_SERVERS", ntpFalso(t, 750*time.Millisecond))
	a.syncClock()
	j := a.clockJSON()
	if j["ok"] != true || j["metodo"] != "ntp" || j["desfase_ms"].(float64) < 740 || j["desfase_ms"].(float64) > 760 {
		t.Fatalf("NTP: %v", j)
	}
	// sin NTP (puerto cerrado) usa la marca de tiempo de cdn-cgi/trace
	trace := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "h=x\nts=%.3f\n", float64(time.Now().Add(3*time.Second).UnixNano())/1e9)
	}))
	defer trace.Close()
	t.Setenv("TRADUCTOR_NTP_SERVERS", "127.0.0.1:9")
	t.Setenv("TRADUCTOR_TIME_HTTP", trace.URL)
	a.syncClock()
	j = a.clockJSON()
	if j["metodo"] != "http" || j["desfase_ms"].(float64) < 2900 || j["desfase_ms"].(float64) > 3100 {
		t.Fatalf("HTTP: %v", j)
	}
	// sin nada: reloj de la PC
	t.Setenv("TRADUCTOR_TIME_HTTP", "http://127.0.0.1:9/nada")
	a.syncClock()
	if j = a.clockJSON(); j["ok"] != false || j["metodo"] != "sistema" {
		t.Fatalf("sin servidores: %v", j)
	}
}

type nasaFalsa struct {
	srv     *httptest.Server
	apiHits atomic.Int32
	status  atomic.Int32
	video   atomic.Bool
	logo    atomic.Bool
	atraso  atomic.Int32 // la última foto publicada es de hace tantos días
}

func pngDe(t *testing.T, w, h int) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func diaAPOD(atras int) string { return apodToday().AddDate(0, 0, -atras).Format("2006-01-02") }

// nuevaNasa imita science.nasa.gov: un día que aún no se publica da 404 y los anteriores son de archivo.
func nuevaNasa(t *testing.T) *nasaFalsa {
	n := &nasaFalsa{}
	n.status.Store(200)
	grande, chica := pngDe(t, 1600, 1000), pngDe(t, 480, 360)
	n.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slug, ok := strings.CutPrefix(r.URL.Path, "/wp-json/wp/v2/apod-basic/"); ok {
			n.apiHits.Add(1)
			if s := int(n.status.Load()); s != 200 {
				w.WriteHeader(s)
				return
			}
			fecha, pub := "20"+slug[:2]+"-"+slug[2:4]+"-"+slug[4:], diaAPOD(int(n.atraso.Load()))
			v := map[string]any{"date": fecha, "media_type": "image", "title": "Archivo", "hdurl": n.srv.URL + "/archivo.png",
				"explanation": "<strong>Explanation:</strong> Una <a href='x'>nebulosa</a> &amp; sus estrellas.", "copyright": "<a href='x'>Ana Pérez</a>"}
			switch {
			case fecha > pub:
				w.WriteHeader(http.StatusNotFound)
				return
			case fecha == pub:
				v["title"], v["hdurl"] = "Prueba", n.srv.URL+"/img.png"
				if n.video.Load() {
					v["media_type"], v["hdurl"] = "video", n.srv.URL+"/poster.png"
				}
				if n.logo.Load() {
					v["title"], v["hdurl"] = "NASA Science", "https://science.nasa.gov/wp-content/themes/nasa-child/assets/images/nasa-logo@2x.png"
				}
			}
			json.NewEncoder(w).Encode(v)
			return
		}
		if strings.Contains(r.URL.Path, "poster") {
			w.Write(chica)
			return
		}
		w.Write(grande)
	}))
	t.Cleanup(n.srv.Close)
	t.Setenv("TRADUCTOR_NASA_BASE", n.srv.URL)
	return n
}

func TestCB_G030_FotoDelDiaConCache(t *testing.T) {
	a, h := nuevaApp(t)
	n := nuevaNasa(t)
	n.atraso.Store(1) // la de hoy todavía no se publica: se usa la de ayer
	v, err := a.refreshAPOD(false)
	if err != nil || v.Image != diaAPOD(1)+".png" || v.Title != "Prueba" || !v.Anterior || !fileExists(filepath.Join(a.nasaDir(), v.Image)) {
		t.Fatalf("primera descarga: %+v %v", v, err)
	}
	if v.Explanation != "Una nebulosa & sus estrellas." || v.Copyright != "Ana Pérez" {
		t.Fatalf("texto sin HTML: %q / %q", v.Explanation, v.Copyright)
	}
	hits := n.apiHits.Load()
	a.refreshAPOD(false)
	if n.apiHits.Load() != hits {
		t.Fatalf("debía usar la caché: %d consultas", n.apiHits.Load())
	}
	a.refreshAPOD(true)
	if n.apiHits.Load() == hits {
		t.Fatal("forzar debe consultar de nuevo")
	}
	if w := pedir(h, "GET", "/api/nasa/imagen?t=tok123", "", nil); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("imagen: %d", w.Code)
	}
}

func TestCB_G031_VideoLogoYFallasConservanUnaFotoBuena(t *testing.T) {
	a, _ := nuevaApp(t)
	n := nuevaNasa(t)
	if v, _ := a.refreshAPOD(true); v.Image != diaAPOD(0)+".png" || v.Anterior {
		t.Fatalf("foto de hoy: %+v", v)
	}
	// hoy hay un video con una miniatura chiquita: se usa la foto de ayer
	n.video.Store(true)
	v, _ := a.refreshAPOD(true)
	if v.MediaType != "image" || v.Date != diaAPOD(1) || !v.Anterior || v.Image != diaAPOD(1)+".png" {
		t.Fatalf("video sin buena imagen: %+v", v)
	}
	// la NASA manda su logo con el título «NASA Science» (lo que pasaba con la API vieja)
	n.video.Store(false)
	n.logo.Store(true)
	v, _ = a.refreshAPOD(true)
	if v.Title == "NASA Science" || strings.Contains(v.HDURL, "nasa-logo") || v.Image == "" {
		t.Fatalf("logo: %+v", v)
	}
	// la NASA no responde: se queda la última foto
	n.status.Store(503)
	v, err := a.refreshAPOD(true)
	if err != nil || v.Image == "" || !strings.Contains(v.Error, "503") {
		t.Fatalf("falla con caché: %+v %v", v, err)
	}
	b, _ := nuevaApp(t)
	t.Setenv("TRADUCTOR_NASA_BASE", n.srv.URL)
	if _, err := b.refreshAPOD(true); err == nil {
		t.Fatal("sin caché y con la NASA caída debe devolver error")
	}
}

func TestCB_G032_ConservaSieteFotos(t *testing.T) {
	a, _ := nuevaApp(t)
	os.MkdirAll(a.nasaDir(), 0o700)
	for d := 1; d <= 10; d++ {
		os.WriteFile(filepath.Join(a.nasaDir(), fmt.Sprintf("2026-11-%02d.jpg", d)), []byte("x"), 0o600)
	}
	os.WriteFile(filepath.Join(a.nasaDir(), "apod.json"), []byte("{}"), 0o600)
	a.pruneNASA()
	ents, _ := os.ReadDir(a.nasaDir())
	if len(ents) != 8 || fileExists(filepath.Join(a.nasaDir(), "2026-11-03.jpg")) || !fileExists(filepath.Join(a.nasaDir(), "2026-11-04.jpg")) {
		t.Fatalf("quedaron %d archivos", len(ents))
	}
}

func TestCB_G033_CentroDeActualizaciones(t *testing.T) {
	a, h := nuevaApp(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case r.URL.Path == "/api/version":
			io.WriteString(w, `{"version":"0.40.14"}`)
		case r.URL.Path == "/api/tags":
			io.WriteString(w, `{"models":[{"name":"gemma3:4b","digest":"aaaa"},{"name":"translategemma:4b","digest":"cccc"}]}`)
		case r.URL.Path == "/repos/ollama/ollama/releases/latest":
			if r.Header.Get("User-Agent") == "" {
				w.WriteHeader(403)
				return
			}
			io.WriteString(w, `{"tag_name":"v0.41.0"}`)
		case r.URL.Path == "/v2/library/gemma3/manifests/4b":
			w.Header().Set("Docker-Content-Digest", "sha256:bbbb")
			io.WriteString(w, `{}`)
		case r.URL.Path == "/v2/library/translategemma/manifests/4b":
			w.Header().Set("Docker-Content-Digest", "sha256:cccc")
			io.WriteString(w, `{}`)
		case r.URL.Path == "/v1/models":
			io.WriteString(w, `{"data":[{"id":"claude-sonnet-6","display_name":"Claude Sonnet 6","created_at":"2026-11-20T00:00:00Z"},{"id":"claude-sonnet-5-5","created_at":"2026-09-20T00:00:00Z"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	a.ollama, a.apiBase = srv.URL, srv.URL
	t.Setenv("TRADUCTOR_GITHUB_BASE", srv.URL)
	t.Setenv("TRADUCTOR_REGISTRY_BASE", srv.URL)
	pedir(h, "POST", "/api/clave", `{"clave":"sk-ant-api03-PRUEBA-0123456789abcdef"}`, tok)
	var rep updateReport
	json.Unmarshal(pedir(h, "GET", "/api/actualizaciones?modelos=gemma3:4b,translategemma:4b,noexiste:1b", "", tok).Body.Bytes(), &rep)
	if !rep.Ollama.Nueva || rep.Ollama.Local != "0.40.14" || rep.Ollama.Ultima != "0.41.0" {
		t.Fatalf("Ollama: %+v", rep.Ollama)
	}
	if len(rep.Modelos) != 3 || !rep.Modelos[0].Nueva || rep.Modelos[2].Nueva || rep.Modelos[1].Error == "" {
		t.Fatalf("modelos: %+v", rep.Modelos)
	}
	if rep.Claude.Recientes["sonnet"] != "claude-sonnet-6" {
		t.Fatalf("Claude: %+v", rep.Claude)
	}
	antes := hits.Load()
	pedir(h, "GET", "/api/actualizaciones?modelos=gemma3:4b,translategemma:4b,noexiste:1b", "", tok)
	if hits.Load() != antes {
		t.Fatal("una segunda revisión inmediata debe salir de la caché")
	}
	pedir(h, "GET", "/api/actualizaciones?modelos=gemma3:4b,translategemma:4b,noexiste:1b&forzar=1", "", tok)
	if hits.Load() == antes {
		t.Fatal("forzar debe consultar de nuevo")
	}
}

func TestCB_G034_ActualizacionesSinServicios(t *testing.T) {
	a, h := nuevaApp(t)
	a.ollama = "http://127.0.0.1:1"
	t.Setenv("TRADUCTOR_GITHUB_BASE", "http://127.0.0.1:1")
	var rep updateReport
	json.Unmarshal(pedir(h, "GET", "/api/actualizaciones?modelos=gemma3:4b&forzar=1", "", tok).Body.Bytes(), &rep)
	if rep.Ollama.Error == "" || rep.Claude.Error != "sin clave" || len(rep.Modelos) != 1 || rep.Modelos[0].Error == "" {
		t.Fatalf("sin servicios debe reportar errores claros: %+v", rep)
	}
}

func TestCB_G056_ElLogoGuardadoPorVersionesViejasNoSeUsa(t *testing.T) {
	a, _ := nuevaApp(t)
	_ = os.MkdirAll(a.nasaDir(), 0o700)
	logo := `{"date":"2026-11-23","title":"NASA Science","hdurl":"https://science.nasa.gov/wp-content/themes/nasa-child/assets/images/nasa-logo@2x.png","imagen":"2026-11-23.png","fetched":"` + time.Now().Format(time.RFC3339) + `"}`
	_ = os.WriteFile(filepath.Join(a.nasaDir(), "apod.json"), []byte(logo), 0o600)
	_ = os.WriteFile(filepath.Join(a.nasaDir(), "2026-11-23.png"), []byte("logo"), 0o600)
	if v, ok := a.loadAPOD(); ok || v.Title != "" {
		t.Fatalf("se usó el logo guardado: %+v", v)
	}
	bien := `{"date":"2026-11-25","title":"SPHEREx Seeing Through Dust","hdurl":"https://assets.science.nasa.gov/x.png","imagen":"2026-11-25.png"}`
	_ = os.WriteFile(filepath.Join(a.nasaDir(), "apod.json"), []byte(bien), 0o600)
	if v, ok := a.loadAPOD(); !ok || v.Title != "SPHEREx Seeing Through Dust" {
		t.Fatalf("una foto buena guardada sí sirve: %+v", v)
	}
}
