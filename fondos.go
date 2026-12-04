package main

// Imágenes de fondo que agregas tú: puedes tener varias y quitar cualquiera. Se guardan en
// <datos>/fondos/<id>. La imagen única de las versiones anteriores (fondo-propio) pasa sola a la
// lista con el id 000000000001.

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	maxFondos    = 12
	fondoAntiguo = "000000000001"
)

var fondoID = regexp.MustCompile(`^[a-f0-9]{12}$`)

type fondoItem struct {
	ID string `json:"id"`
	T  int64  `json:"t"`
}

func (a *app) fondosDir() string { return filepath.Join(a.dataDir, "fondos") }

// listFondos devuelve las imágenes en el orden en que se agregaron.
func (a *app) listFondos() []fondoItem {
	if old := filepath.Join(a.dataDir, "fondo-propio"); fileExists(old) {
		_ = os.MkdirAll(a.fondosDir(), 0o700)
		_ = os.Rename(old, filepath.Join(a.fondosDir(), fondoAntiguo))
	}
	ents, _ := os.ReadDir(a.fondosDir())
	out := []fondoItem{}
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && !e.IsDir() && fondoID.MatchString(e.Name()) {
			out = append(out, fondoItem{e.Name(), fi.ModTime().UnixMilli()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T || (out[i].T == out[j].T && out[i].ID < out[j].ID) })
	return out
}

func (a *app) fondosGet(w http.ResponseWriter, r *http.Request) {
	a.fileMu.Lock()
	l := a.listFondos()
	a.fileMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"lista": l, "max": maxFondos})
}

func (a *app) fondoAdd(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 40<<20+1))
	if err != nil {
		return
	}
	if len(b) > 40<<20 || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		jsonErr(w, http.StatusBadRequest, "imagen", "Usa una imagen JPG, PNG, WebP o GIF de menos de 40 MB.")
		return
	}
	a.fileMu.Lock()
	defer a.fileMu.Unlock()
	if len(a.listFondos()) >= maxFondos {
		jsonErr(w, http.StatusConflict, "lleno", "Ya tienes 12 imágenes: quita alguna para agregar otra.")
		return
	}
	var rnd [6]byte
	_, _ = rand.Read(rnd[:])
	id := hex.EncodeToString(rnd[:])
	if err := os.MkdirAll(a.fondosDir(), 0o700); err == nil {
		err = writeAtomic(filepath.Join(a.fondosDir(), id), b)
	}
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "disco", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (a *app) fondoImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !fondoID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(filepath.Join(a.fondosDir(), id))
	if err != nil || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // un id nunca cambia de imagen
	_, _ = w.Write(b)
}

func (a *app) fondoDel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !fondoID.MatchString(id) {
		jsonErr(w, http.StatusBadRequest, "id", "Imagen desconocida.")
		return
	}
	a.fileMu.Lock()
	err := os.Remove(filepath.Join(a.fondosDir(), id))
	a.fileMu.Unlock()
	if err != nil && !os.IsNotExist(err) {
		jsonErr(w, http.StatusInternalServerError, "disco", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
