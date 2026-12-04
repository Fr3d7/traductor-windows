//go:build !windows

package main

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
)

func init() { ocrRun = ocrOther }

// Fuera de Windows no hay lector de texto. Para las pruebas, TRADUCTOR_OCR=simulado devuelve el
// texto de TRADUCTOR_OCR_TEXTO (líneas separadas por «|», «||» deja un párrafo aparte) o, si
// falta, «I'm looking | forward to it». Una imagen de un solo color no tiene texto.
func ocrOther(ctx context.Context, img []byte, lang string) (ocrResult, error) {
	if os.Getenv("TRADUCTOR_OCR") != "simulado" {
		return ocrResult{}, errNoOCR
	}
	res := ocrResult{Idioma: "es-MX", Lineas: []ocrLine{}}
	if lang == "en" {
		res.Idioma = "en-US"
	}
	if lisa(img) {
		return res, nil
	}
	texto := os.Getenv("TRADUCTOR_OCR_TEXTO")
	if texto == "" {
		texto = "I'm looking|forward to it"
	}
	y := 12.0
	for _, parr := range strings.Split(texto, "||") {
		for _, l := range strings.Split(parr, "|") {
			if l = strings.TrimSpace(l); l != "" {
				res.Lineas = append(res.Lineas, ocrLine{T: l, X: 10, Y: y, W: float64(9 * len(l)), H: 20})
				y += 26
			}
		}
		y += 30 // espacio entre párrafos
	}
	return res, nil
}

// lisa: la imagen es de un solo color (sin texto que leer).
func lisa(b []byte) bool {
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return false
	}
	r := im.Bounds()
	lo, hi := uint32(1<<16), uint32(0)
	for y := r.Min.Y; y < r.Max.Y; y += 1 + r.Dy()/64 {
		for x := r.Min.X; x < r.Max.X; x += 1 + r.Dx()/64 {
			cr, cg, cb, _ := im.At(x, y).RGBA()
			l := (cr*299 + cg*587 + cb*114) / 1000
			lo, hi = min(lo, l), max(hi, l)
		}
	}
	return hi-lo < 0x1800 // menos de ~10 % de diferencia de brillo
}
