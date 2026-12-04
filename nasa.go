package main

// Fondo: la Foto Astronómica del Día (APOD) de la NASA. Desde el 29-sep-2026 APOD vive en
// science.nasa.gov y la API vieja (api.nasa.gov/planetary/apod) devuelve el logo de la NASA con
// el título «NASA Science» (y la archivan el 1-dic-2026). Por eso se lee el servicio nuevo,
// science.nasa.gov/wp-json/wp/v2/apod-basic/AAMMDD, que no pide clave ni tiene límite.
// Se consulta como mucho cada 3 horas (o al pulsar Actualizar) y la imagen se guarda por fecha.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // la fecha de APOD sigue la hora de Nueva York, también en PCs sin zoneinfo
)

type apodInfo struct {
	Date        string    `json:"date"`
	Title       string    `json:"title"`
	Explanation string    `json:"explanation"`
	Copyright   string    `json:"copyright,omitempty"`
	MediaType   string    `json:"media_type"`
	URL         string    `json:"url,omitempty"`    // la página de la foto en science.nasa.gov
	HDURL       string    `json:"hdurl,omitempty"`  // la imagen grande
	Image       string    `json:"imagen,omitempty"` // archivo en caché que se muestra
	ImageDate   string    `json:"imagen_fecha,omitempty"`
	Anterior    bool      `json:"anterior,omitempty"` // no es la de hoy (hoy hay un video o todavía no se publica)
	Fetched     time.Time `json:"obtenida"`
	Error       string    `json:"error,omitempty"`
}

// apodRecord es lo que manda science.nasa.gov; el texto viene en HTML.
type apodRecord struct {
	Date        string `json:"date"`
	Title       string `json:"title"`
	MediaType   string `json:"media_type"`
	Explanation string `json:"explanation"`
	Credit      string `json:"credit"`
	Copyright   string `json:"copyright"`
	URL         string `json:"url"`
	HDURL       string `json:"hdurl"`
}

var (
	apodDate     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	htmlTag      = regexp.MustCompile(`<[^>]*>`)
	apodLoc      = mustLoc("America/New_York")
	errSmallFoto = errors.New("la imagen es demasiado pequeña para usarla de fondo")
)

func mustLoc(name string) *time.Location {
	if l, err := time.LoadLocation(name); err == nil {
		return l
	}
	return time.FixedZone("EST", -5*3600)
}

// apodToday: el día de APOD es el de la costa este de EE. UU.
func apodToday() time.Time { return time.Now().In(apodLoc) }

// plainText quita las etiquetas HTML, los espacios de más y el «Explanation:» del principio.
func plainText(s string) string {
	s = html.UnescapeString(htmlTag.ReplaceAllString(s, " "))
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(strings.TrimPrefix(s, "Explanation:"))
}

// degradedAPOD: un registro que en vez de la foto trae el logo de la NASA o el nombre del sitio.
func degradedAPOD(r apodRecord) bool {
	t, u := strings.ToLower(plainText(r.Title)), strings.ToLower(r.HDURL)
	return t == "" || t == "nasa science" || strings.Contains(u, "nasa-logo") || strings.Contains(u, "/wp-content/themes/")
}

// apodSized pide la imagen al tamaño de una pantalla grande (2560 px, o 3840 con «alta
// resolución»); el servicio de imágenes de la NASA la entrega ya reducida, sin recortarla.
func apodSized(src string, hd bool) string {
	u, err := url.Parse(src)
	if err != nil || !strings.HasSuffix(u.Hostname(), "assets.science.nasa.gov") {
		return src
	}
	side := "2560"
	if hd {
		side = "3840"
	}
	q := u.Query()
	q.Set("w", side)
	q.Set("h", side)
	q.Set("fit", "clip")
	q.Del("crop")
	u.RawQuery = q.Encode()
	return u.String()
}

// bigEnough: una foto sirve de fondo si su lado largo mide al menos 1200 px (las miniaturas de
// video no). Si el formato no se puede medir (webp), se acepta.
func bigEnough(b []byte) bool {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	return err != nil || max(c.Width, c.Height) >= 1200
}

func extFor(ct string) string {
	switch {
	case strings.Contains(ct, "png"):
		return ".png"
	case strings.Contains(ct, "webp"):
		return ".webp"
	case strings.Contains(ct, "gif"):
		return ".gif"
	}
	return ".jpg"
}

type nasaState struct {
	mu sync.Mutex
}

func (a *app) nasaDir() string { return filepath.Join(a.localDir, "nasa") }

// loadAPOD lee la foto guardada. Una que en realidad es el logo de la NASA (la guardaban las
// versiones anteriores cuando la API vieja dejó de mandar fotos) no cuenta: se ve horrible de fondo.
func (a *app) loadAPOD() (apodInfo, bool) {
	var v apodInfo
	b, err := os.ReadFile(filepath.Join(a.nasaDir(), "apod.json"))
	if err != nil || json.Unmarshal(b, &v) != nil {
		return apodInfo{}, false
	}
	if degradedAPOD(apodRecord{Title: v.Title, HDURL: v.HDURL}) {
		return apodInfo{}, false
	}
	return v, true
}

func (a *app) saveAPOD(v apodInfo) {
	b, _ := json.MarshalIndent(v, "", "  ")
	_ = os.MkdirAll(a.nasaDir(), 0o700)
	_ = writeAtomic(filepath.Join(a.nasaDir(), "apod.json"), b)
}

// fetchAPOD pide el registro de un día. 404 quiere decir que ese día no hay (o aún no se publica).
func fetchAPOD(c *http.Client, base string, day time.Time) (apodRecord, int, error) {
	var r apodRecord
	resp, err := c.Get(base + "/wp-json/wp/v2/apod-basic/" + day.Format("060102"))
	if err != nil {
		return r, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return r, resp.StatusCode, nil
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return r, http.StatusUnprocessableEntity, nil
	}
	return r, http.StatusOK, nil
}

// refreshAPOD devuelve la foto que se muestra; si force es falso usa la caché de menos de 3 horas.
// Busca la de hoy y, si hoy hay un video sin buena imagen o todavía no se publica, la de los días
// anteriores (hasta una semana).
func (a *app) refreshAPOD(force bool) (apodInfo, error) {
	a.nasa.mu.Lock()
	defer a.nasa.mu.Unlock()
	cached, have := a.loadAPOD()
	if have && !force && time.Since(cached.Fetched) < 3*time.Hour && cached.Image != "" && fileExists(filepath.Join(a.nasaDir(), cached.Image)) {
		return cached, nil
	}
	cfg := a.loadCfg()
	base := strings.TrimRight(envOr("TRADUCTOR_NASA_BASE", "https://science.nasa.gov"), "/")
	c := &http.Client{Timeout: 20 * time.Second, Transport: a.cloud.Transport}
	today := apodToday()
	seen := map[string]bool{}
	problem := "No encontré una foto reciente de la NASA."
	for i := 0; i < 8; i++ {
		rec, status, err := fetchAPOD(c, base, today.AddDate(0, 0, -i))
		switch {
		case err != nil:
			return a.apodFallback(cached, have, "Sin conexión con la NASA.")
		case status == http.StatusNotFound:
			continue
		case status != http.StatusOK:
			return a.apodFallback(cached, have, fmt.Sprintf("La NASA respondió con el código %d.", status))
		}
		if !apodDate.MatchString(rec.Date) || seen[rec.Date] {
			continue
		}
		seen[rec.Date] = true
		if degradedAPOD(rec) {
			problem = "La NASA mandó su logo en lugar de la foto; se queda la anterior."
			continue
		}
		credit := plainText(rec.Copyright)
		if credit == "" {
			credit = plainText(rec.Credit)
		}
		v := apodInfo{Date: rec.Date, Title: plainText(rec.Title), Explanation: plainText(rec.Explanation), Copyright: credit,
			MediaType: rec.MediaType, URL: rec.URL, HDURL: rec.HDURL, Anterior: rec.Date != today.Format("2006-01-02"), Fetched: time.Now()}
		if have && cached.Date == v.Date && cached.HDURL == v.HDURL && cached.Image != "" && fileExists(filepath.Join(a.nasaDir(), cached.Image)) {
			v.Image, v.ImageDate = cached.Image, cached.ImageDate // la misma foto: no se baja otra vez
			a.saveAPOD(v)
			return v, nil
		}
		if rec.HDURL == "" {
			continue
		}
		name, err := a.downloadImage(apodSized(rec.HDURL, cfg.NasaHD), v.Date)
		if errors.Is(err, errSmallFoto) {
			problem = "Hoy la NASA publicó un video sin una imagen buena; se muestra la foto anterior."
			continue
		}
		if err != nil {
			return a.apodFallback(cached, have, "No pude descargar la foto de la NASA: "+err.Error())
		}
		v.Image, v.ImageDate = name, v.Date
		a.saveAPOD(v)
		a.pruneNASA()
		return v, nil
	}
	return a.apodFallback(cached, have, problem)
}

func (a *app) apodFallback(cached apodInfo, have bool, msg string) (apodInfo, error) {
	if have {
		cached.Error = msg
		return cached, nil
	}
	return apodInfo{Error: msg}, errors.New(msg)
}

func (a *app) downloadImage(src, date string) (string, error) {
	u, err := url.Parse(src)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("dirección de imagen no válida")
	}
	c := &http.Client{Timeout: 90 * time.Second, Transport: a.cloud.Transport}
	resp, err := c.Get(u.String())
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("código %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 40<<20+1))
	if err != nil {
		return "", err
	}
	if len(b) > 40<<20 {
		return "", errors.New("imagen demasiado grande")
	}
	ct := http.DetectContentType(b)
	if !strings.HasPrefix(ct, "image/") {
		return "", errors.New("el archivo no es una imagen")
	}
	if !bigEnough(b) {
		return "", errSmallFoto
	}
	name := date + extFor(ct)
	if err := os.MkdirAll(a.nasaDir(), 0o700); err != nil {
		return "", err
	}
	return name, writeAtomic(filepath.Join(a.nasaDir(), name), b)
}

// pruneNASA conserva solo las 7 imágenes más recientes.
func (a *app) pruneNASA() {
	ents, _ := os.ReadDir(a.nasaDir())
	var imgs []string
	for _, e := range ents {
		if !e.IsDir() && apodDate.MatchString(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))) {
			imgs = append(imgs, e.Name())
		}
	}
	sort.Strings(imgs)
	for len(imgs) > 7 {
		_ = os.Remove(filepath.Join(a.nasaDir(), imgs[0]))
		imgs = imgs[1:]
	}
}

func (a *app) nasaInfo(w http.ResponseWriter, r *http.Request) {
	v, err := a.refreshAPOD(false)
	if err != nil && v.Date == "" {
		jsonErr(w, http.StatusBadGateway, "nasa", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *app) nasaRefresh(w http.ResponseWriter, r *http.Request) {
	v, err := a.refreshAPOD(true)
	if err != nil && v.Date == "" {
		jsonErr(w, http.StatusBadGateway, "nasa", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *app) nasaImage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.loadAPOD()
	if !ok || v.Image == "" || strings.ContainsAny(v.Image, `/\`) {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(filepath.Join(a.nasaDir(), v.Image))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}

func (a *app) nasaKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		HD *bool `json:"hd"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
		jsonErr(w, http.StatusBadRequest, "formato", "Solicitud inválida.")
		return
	}
	var out config
	err := a.updateCfg(func(c *config) {
		if in.HD != nil {
			c.NasaHD = *in.HD
		}
		out = *c
	})
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "disco", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "hd": out.NasaHD})
}
