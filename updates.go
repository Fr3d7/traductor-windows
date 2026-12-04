package main

// Centro de actualizaciones: revisa si los servicios externos que usa la app
// tienen algo nuevo (versión de Ollama, versión de cada modelo descargado,
// modelos más recientes de Claude). La interfaz aplica los cambios con un clic.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type versionInfo struct {
	Local  string `json:"local"`
	Ultima string `json:"ultima"`
	Nueva  bool   `json:"nueva"`
	Error  string `json:"error,omitempty"`
}

type modelUpdate struct {
	Nombre string `json:"nombre"`
	Local  string `json:"local,omitempty"`
	Remoto string `json:"remoto,omitempty"`
	Nueva  bool   `json:"nueva"`
	Error  string `json:"error,omitempty"`
}

type claudeLatest struct {
	Recientes map[string]string `json:"recientes,omitempty"`
	Nombres   map[string]string `json:"nombres,omitempty"`
	Error     string            `json:"error,omitempty"`
}

type updateReport struct {
	Revisado time.Time     `json:"revisado"`
	Ollama   versionInfo   `json:"ollama"`
	Modelos  []modelUpdate `json:"modelos"`
	Claude   claudeLatest  `json:"claude"`
}

type updateCache struct {
	mu     sync.Mutex
	key    string
	at     time.Time
	report updateReport
}

// compareVersions devuelve 1 si a > b, -1 si a < b y 0 si son iguales ("v0.40.15" vs "0.40.14").
func compareVersions(a, b string) int {
	parse := func(s string) []int {
		s = strings.TrimPrefix(strings.TrimSpace(s), "v")
		if i := strings.IndexAny(s, "-+ "); i >= 0 {
			s = s[:i]
		}
		var out []int
		for _, p := range strings.Split(s, ".") {
			n, err := strconv.Atoi(p)
			if err != nil {
				n = 0
			}
			out = append(out, n)
		}
		return out
	}
	x, y := parse(a), parse(b)
	for i := 0; i < max(len(x), len(y)); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			if p > q {
				return 1
			}
			return -1
		}
	}
	return 0
}

// splitModel convierte "gemma3:4b" en ("library", "gemma3", "4b").
func splitModel(name string) (ns, model, tag string, err error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "..") {
		return "", "", "", errors.New("nombre vacío")
	}
	tag = "latest"
	if i := strings.LastIndex(name, ":"); i > 0 {
		name, tag = name[:i], name[i+1:]
	}
	parts := strings.Split(name, "/")
	switch len(parts) {
	case 1:
		return "library", parts[0], tag, nil
	case 2:
		if strings.Contains(parts[0], ".") { // hf.co/... u otro registro
			return "", "", "", errors.New("modelo de otro registro")
		}
		return parts[0], parts[1], tag, nil
	}
	return "", "", "", errors.New("modelo de otro registro")
}

// newestClaude elige, por familia, el modelo creado más recientemente.
func newestClaude(models []struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	CreatedAt   string `json:"created_at"`
}) (map[string]string, map[string]string) {
	type cand struct {
		id, name string
		t        time.Time
	}
	best := map[string]cand{}
	for _, m := range models {
		fam := ""
		for _, f := range []string{"haiku", "sonnet", "opus"} {
			if strings.Contains(m.ID, f) {
				fam = f
			}
		}
		if fam == "" {
			continue
		}
		t, _ := time.Parse(time.RFC3339, m.CreatedAt)
		if c, ok := best[fam]; !ok || t.After(c.t) || (t.Equal(c.t) && m.ID > c.id) {
			best[fam] = cand{m.ID, m.DisplayName, t}
		}
	}
	ids, names := map[string]string{}, map[string]string{}
	for f, c := range best {
		ids[f], names[f] = c.id, c.name
	}
	return ids, names
}

func (a *app) getJSON(c *http.Client, url string, hdr map[string]string, v any) (http.Header, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for k, val := range hdr {
		req.Header.Set(k, val)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return resp.Header, fmt.Errorf("código %d", resp.StatusCode)
	}
	if v != nil {
		if err := json.Unmarshal(body, v); err != nil {
			return resp.Header, err
		}
	}
	return resp.Header, nil
}

func (a *app) checkUpdates(models []string) updateReport {
	rep := updateReport{Revisado: time.Now(), Modelos: []modelUpdate{}}
	web := &http.Client{Timeout: 15 * time.Second, Transport: a.cloud.Transport}
	ghBase := strings.TrimRight(envOr("TRADUCTOR_GITHUB_BASE", "https://api.github.com"), "/")
	regBase := strings.TrimRight(envOr("TRADUCTOR_REGISTRY_BASE", "https://registry.ollama.ai"), "/")
	var wg sync.WaitGroup

	// Ollama instalado frente a la última versión publicada
	wg.Add(1)
	go func() {
		defer wg.Done()
		var lv struct{ Version string }
		if _, err := a.getJSON(a.quick, a.ollama+"/api/version", nil, &lv); err != nil {
			rep.Ollama.Error = "Ollama no está abierto"
			return
		}
		rep.Ollama.Local = lv.Version
		var rel struct {
			TagName string `json:"tag_name"`
		}
		if _, err := a.getJSON(web, ghBase+"/repos/ollama/ollama/releases/latest", map[string]string{"Accept": "application/vnd.github+json", "User-Agent": "Traductor/" + appVersion}, &rel); err != nil {
			rep.Ollama.Error = "No pude consultar la última versión: " + err.Error()
			return
		}
		rep.Ollama.Ultima = strings.TrimPrefix(rel.TagName, "v")
		rep.Ollama.Nueva = compareVersions(rep.Ollama.Ultima, rep.Ollama.Local) > 0
	}()

	// cada modelo descargado frente a su versión en el registro de Ollama
	wg.Add(1)
	go func() {
		defer wg.Done()
		var tags struct {
			Models []struct{ Name, Model, Digest string }
		}
		local := map[string]string{}
		if _, err := a.getJSON(a.quick, a.ollama+"/api/tags", nil, &tags); err == nil {
			for _, m := range tags.Models {
				n := m.Name
				if n == "" {
					n = m.Model
				}
				local[n] = strings.TrimPrefix(m.Digest, "sha256:")
			}
		}
		var mu sync.Mutex
		var inner sync.WaitGroup
		for _, name := range models {
			name := strings.TrimSpace(name)
			if name == "" {
				continue
			}
			inner.Add(1)
			go func() {
				defer inner.Done()
				mu2 := modelUpdate{Nombre: name, Local: local[name]}
				if mu2.Local == "" {
					mu2.Error = "no está descargado"
				} else if ns, model, tag, err := splitModel(name); err != nil {
					mu2.Error = "no se puede revisar: " + err.Error()
				} else {
					req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/v2/%s/%s/manifests/%s", regBase, ns, model, tag), nil)
					req.Header.Set("Accept", "application/vnd.docker.distribution.manifest.v2+json")
					if resp, err := web.Do(req); err != nil {
						mu2.Error = "sin conexión con el registro"
					} else {
						body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
						resp.Body.Close()
						if resp.StatusCode != http.StatusOK {
							mu2.Error = fmt.Sprintf("el registro respondió %d", resp.StatusCode)
						} else {
							d := strings.TrimPrefix(resp.Header.Get("Docker-Content-Digest"), "sha256:")
							if d == "" {
								s := sha256.Sum256(body)
								d = hex.EncodeToString(s[:])
							}
							mu2.Remoto = d
							mu2.Nueva = d != mu2.Local
						}
					}
				}
				mu.Lock()
				rep.Modelos = append(rep.Modelos, mu2)
				mu.Unlock()
			}()
		}
		inner.Wait()
		sort.Slice(rep.Modelos, func(i, j int) bool { return rep.Modelos[i].Nombre < rep.Modelos[j].Nombre })
	}()

	// modelos más recientes de Claude (solo si hay clave)
	wg.Add(1)
	go func() {
		defer wg.Done()
		key, _ := a.apiKey()
		if key == "" {
			rep.Claude.Error = "sin clave"
			return
		}
		var list struct {
			Data []struct {
				ID          string `json:"id"`
				DisplayName string `json:"display_name"`
				CreatedAt   string `json:"created_at"`
			} `json:"data"`
		}
		if _, err := a.getJSON(web, a.apiBase+"/v1/models?limit=100", map[string]string{"x-api-key": key, "anthropic-version": claudeVer}, &list); err != nil {
			rep.Claude.Error = "No pude consultar los modelos de Claude: " + err.Error()
			return
		}
		rep.Claude.Recientes, rep.Claude.Nombres = newestClaude(list.Data)
	}()
	wg.Wait()
	return rep
}

func (a *app) updatesCheck(w http.ResponseWriter, r *http.Request) {
	models := strings.Split(r.URL.Query().Get("modelos"), ",")
	key := strings.Join(models, ",")
	force := r.URL.Query().Get("forzar") == "1"
	a.upd.mu.Lock()
	if !force && a.upd.key == key && time.Since(a.upd.at) < 10*time.Minute {
		rep := a.upd.report
		a.upd.mu.Unlock()
		writeJSON(w, http.StatusOK, rep)
		return
	}
	a.upd.mu.Unlock()
	rep := a.checkUpdates(models)
	a.upd.mu.Lock()
	a.upd.key, a.upd.at, a.upd.report = key, time.Now(), rep
	a.upd.mu.Unlock()
	writeJSON(w, http.StatusOK, rep)
}
