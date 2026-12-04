package main

// Pruebas de CAJA BLANCA (Go): funciones internas, con conocimiento del código.

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCB_G001_OllamaBase(t *testing.T) {
	casos := []struct{ env, want string }{
		{"", "http://127.0.0.1:11434"},
		{"0.0.0.0:11434", "http://127.0.0.1:11434"},
		{"localhost", "http://localhost:11434"},
		{"http://10.0.0.5:9999", "http://10.0.0.5:9999"},
		{"https://ia.ejemplo.mx", "https://ia.ejemplo.mx:11434"},
		{"[::]:11434", "http://127.0.0.1:11434"},
	}
	for _, c := range casos {
		t.Run(c.env, func(t *testing.T) {
			t.Setenv("OLLAMA_HOST", c.env)
			if got := ollamaBase(); got != c.want {
				t.Fatalf("ollamaBase(%q) = %q, quiero %q", c.env, got, c.want)
			}
		})
	}
}

func TestCB_G002_PistaDeClave(t *testing.T) {
	if hint("sk-ant-corta") != "" {
		t.Fatal("una clave corta no debe mostrar pista")
	}
	if got := hint("sk-ant-api03-abcdefghijklmnop1234"); got != "sk-ant-…1234" {
		t.Fatalf("pista = %q", got)
	}
}

func TestCB_G003_IdentificadorDeSesion(t *testing.T) {
	for id, ok := range map[string]bool{"mwrah3cynibg7v": true, "abcd": true, "ABC123": false, "../etc": false, "a": false, "con espacio": false, "x.json": false} {
		if sessID.MatchString(id) != ok {
			t.Errorf("sessID(%q) debería ser %v", id, ok)
		}
	}
}

func TestCB_G004_EscrituraAtomica(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f.json")
	if err := writeAtomic(p, []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(p, []byte(`{"a":2}`)); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != `{"a":2}` {
		t.Fatalf("contenido = %s", b)
	}
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("quedó el archivo temporal")
	}
}

func TestCB_G005_CompararVersiones(t *testing.T) {
	casos := []struct {
		a, b string
		want int
	}{
		{"v0.40.15", "0.40.14", 1}, {"0.40.14", "0.40.14", 0}, {"0.9.9", "0.10.0", -1},
		{"1.0", "1.0.0", 0}, {"v2.0.0-rc1", "1.9.9", 1}, {"", "0.0.1", -1},
	}
	for _, c := range casos {
		t.Run(c.a+"_vs_"+c.b, func(t *testing.T) {
			if got := compareVersions(c.a, c.b); got != c.want {
				t.Fatalf("compareVersions(%q,%q) = %d, quiero %d", c.a, c.b, got, c.want)
			}
		})
	}
}

func TestCB_G006_PartirNombreDeModelo(t *testing.T) {
	casos := []struct{ in, ns, model, tag string }{
		{"gemma3:4b", "library", "gemma3", "4b"},
		{"translategemma", "library", "translategemma", "latest"},
		{"usuario/mimodelo:7b", "usuario", "mimodelo", "7b"},
	}
	for _, c := range casos {
		ns, m, tag, err := splitModel(c.in)
		if err != nil || ns != c.ns || m != c.model || tag != c.tag {
			t.Errorf("splitModel(%q) = %q %q %q %v", c.in, ns, m, tag, err)
		}
	}
	for _, bad := range []string{"", "hf.co/org/modelo:q4", "a/b/c"} {
		if _, _, _, err := splitModel(bad); err == nil {
			t.Errorf("splitModel(%q) debía fallar", bad)
		}
	}
}

func TestCB_G007_ModeloMasRecienteDeClaude(t *testing.T) {
	type m = struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
		CreatedAt   string `json:"created_at"`
	}
	ids, names := newestClaude([]m{
		{"claude-sonnet-5", "Claude Sonnet 5", "2026-02-01T00:00:00Z"},
		{"claude-sonnet-5-5", "Claude Sonnet 5.5", "2026-09-20T00:00:00Z"},
		{"claude-haiku-5-5", "Claude Haiku 5.5", "2026-09-01T00:00:00Z"},
		{"claude-fable-5-2", "Claude Fable 5.2", "2026-11-01T00:00:00Z"},
	})
	if ids["sonnet"] != "claude-sonnet-5-5" || ids["haiku"] != "claude-haiku-5-5" || names["sonnet"] != "Claude Sonnet 5.5" {
		t.Fatalf("recientes = %v", ids)
	}
	if _, ok := ids["fable"]; ok {
		t.Fatal("no debe mapear familias desconocidas")
	}
}

func TestCB_G008_ConversionNTP(t *testing.T) {
	for _, tt := range []time.Time{time.Date(2026, 11, 21, 21, 42, 7, 123456789, time.UTC), time.Unix(0, 0), time.Date(2035, 1, 1, 0, 0, 0, 999999999, time.UTC)} {
		back := fromNTP(toNTP(tt))
		if d := back.Sub(tt); d > time.Microsecond || d < -time.Microsecond {
			t.Fatalf("ida y vuelta de %v difiere %v", tt, d)
		}
	}
}

func paquete(mode, li, stratum byte, orig uint64, t2, t3 time.Time) []byte {
	b := make([]byte, 48)
	b[0] = li<<6 | 4<<3 | mode
	b[1] = stratum
	binary.BigEndian.PutUint64(b[24:], orig)
	binary.BigEndian.PutUint64(b[32:], toNTP(t2))
	binary.BigEndian.PutUint64(b[40:], toNTP(t3))
	return b
}

func TestCB_G009_RespuestaNTP(t *testing.T) {
	t1 := time.Now()
	sent := toNTP(t1)
	skew := 1500 * time.Millisecond
	t2 := t1.Add(10*time.Millisecond + skew)
	t3 := t2.Add(1 * time.Millisecond)
	t4 := t1.Add(21 * time.Millisecond)
	t.Run("valida", func(t *testing.T) {
		off, delay, st, err := parseNTP(paquete(4, 0, 1, sent, t2, t3), t1, t4, sent)
		if err != nil || st != 1 {
			t.Fatal(err)
		}
		if d := off - skew; d > time.Millisecond || d < -time.Millisecond {
			t.Fatalf("desfase %v, quiero ≈%v", off, skew)
		}
		if delay < 19*time.Millisecond || delay > 21*time.Millisecond {
			t.Fatalf("retraso %v", delay)
		}
	})
	casos := map[string][]byte{
		"corta":         make([]byte, 20),
		"modo_cliente":  paquete(3, 0, 1, sent, t2, t3),
		"sin_sincronia": paquete(4, 3, 1, sent, t2, t3),
		"estrato_cero":  paquete(4, 0, 0, sent, t2, t3),
		"otra_consulta": paquete(4, 0, 1, sent+1, t2, t3),
		"estrato_mayor": paquete(4, 0, 16, sent, t2, t3),
	}
	for nombre, pk := range casos {
		t.Run(nombre, func(t *testing.T) {
			if _, _, _, err := parseNTP(pk, t1, t4, sent); err == nil {
				t.Fatal("debía rechazarse")
			}
		})
	}
}

func TestCB_G010_ElegirMejorServidor(t *testing.T) {
	nist := sample{srv: timeServer{Host: "time.nist.gov:123"}, delay: 30 * time.Millisecond}
	cenam := sample{srv: timeServer{Host: "cronos.cenam.mx:123"}, delay: 45 * time.Millisecond}
	google := sample{srv: timeServer{Host: "time.google.com:123"}, delay: 12 * time.Millisecond}
	if b := pickBest([]sample{nist, google}); b.srv.Host != google.srv.Host {
		t.Fatalf("debía elegir el de menor retraso, eligió %s", b.srv.Host)
	}
	if b := pickBest([]sample{nist, cenam}); b.srv.Host != cenam.srv.Host {
		t.Fatalf("debía preferir CENAM a menos de 20 ms del mejor, eligió %s", b.srv.Host)
	}
	if b := pickBest([]sample{google, cenam}); b.srv.Host != google.srv.Host {
		t.Fatalf("CENAM a más de 20 ms no debía ganar, eligió %s", b.srv.Host)
	}
}

func TestCB_G011_FotoDelDiaDeScienceNasaGov(t *testing.T) {
	if got := plainText("<strong>Explanation:</strong> If you <a href=\"x\">stare</a>  into space &amp; wait…"); got != "If you stare into space & wait…" {
		t.Errorf("texto: %q", got)
	}
	logo := apodRecord{Title: "NASA Science", HDURL: "https://science.nasa.gov/wp-content/themes/nasa-child/assets/images/nasa-logo@2x.png"}
	if !degradedAPOD(logo) || !degradedAPOD(apodRecord{Title: "x", HDURL: "https://h/nasa-logo.png"}) || degradedAPOD(apodRecord{Title: "Lynds 1251", HDURL: "https://assets.science.nasa.gov/a.jpg"}) {
		t.Error("registro degradado mal detectado")
	}
	src := "https://assets.science.nasa.gov/dynamicimage/assets/science/cds/apod/apod/2026/november/Ldn1251_2160.jpg?w=2160&h=2700&fit=clip&crop=faces"
	if got := apodSized(src, false); !strings.Contains(got, "w=2560") || !strings.Contains(got, "h=2560") || strings.Contains(got, "crop") {
		t.Errorf("tamaño normal: %s", got)
	}
	if got := apodSized(src, true); !strings.Contains(got, "w=3840") {
		t.Errorf("alta resolución: %s", got)
	}
	if got := apodSized("https://i.ytimg.com/vi/x/hqdefault.jpg", true); got != "https://i.ytimg.com/vi/x/hqdefault.jpg" {
		t.Errorf("otro sitio no se toca: %s", got)
	}
	var big, small bytes.Buffer
	png.Encode(&big, image.NewRGBA(image.Rect(0, 0, 1600, 900)))
	png.Encode(&small, image.NewRGBA(image.Rect(0, 0, 480, 360)))
	if !bigEnough(big.Bytes()) || bigEnough(small.Bytes()) || !bigEnough([]byte("RIFF....WEBPVP8 ")) {
		t.Error("tamaño mínimo de la foto")
	}
	for ct, ext := range map[string]string{"image/png": ".png", "image/webp": ".webp", "image/gif": ".gif", "image/jpeg": ".jpg"} {
		if extFor(ct) != ext {
			t.Errorf("extFor(%s)", ct)
		}
	}
}

func TestCB_G012_DecisionDeCierre(t *testing.T) {
	t0 := time.Now()
	casos := []struct {
		nombre         string
		now, seen, bye time.Time
		owns           bool
		quiereCerrar   bool
	}{
		{"ventana_viva", t0.Add(time.Minute), t0.Add(50 * time.Second), time.Time{}, false, false},
		{"adios_sin_latido", t0.Add(time.Minute), t0, t0.Add(30 * time.Second), true, true},
		{"recarga_tras_adios", t0.Add(time.Minute), t0.Add(35 * time.Second), t0.Add(30 * time.Second), true, false},
		{"nunca_abrio", t0.Add(4 * time.Minute), time.Time{}, time.Time{}, false, true},
		{"sin_latido_2min", t0.Add(5 * time.Minute), t0.Add(2 * time.Minute), time.Time{}, false, true},
		{"ventana_propia_minimizada", t0.Add(time.Hour), t0, time.Time{}, true, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if got := exitReason(c.now, t0, c.seen, c.bye, c.owns) != ""; got != c.quiereCerrar {
				t.Fatalf("cerrar = %v, quiero %v", got, c.quiereCerrar)
			}
		})
	}
}

func TestCB_G013_ServidoresDeHoraConfigurables(t *testing.T) {
	t.Setenv("TRADUCTOR_NTP_SERVERS", "")
	if len(timeServers()) < 5 || timeServers()[0].Host != "cronos.cenam.mx:123" {
		t.Fatal("la lista por defecto debe empezar con CENAM")
	}
	t.Setenv("TRADUCTOR_NTP_SERVERS", "127.0.0.1:12300, otro:123 ,")
	if s := timeServers(); len(s) != 2 || s[1].Host != "otro:123" {
		t.Fatalf("servidores = %v", s)
	}
}
