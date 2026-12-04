//go:build !windows

package main

// Pruebas de CAJA BLANCA (Go): el lector de texto simulado que usan las pruebas fuera de Windows.

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestCB_G062_LectorSimuladoParaLasPruebas(t *testing.T) {
	lisa := pngBytes(t) // una imagen de un solo color
	var b bytes.Buffer
	im := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		for y := 0; y < 20; y++ {
			if (x/4)%2 == 0 {
				im.Set(x, y, color.Black)
			} else {
				im.Set(x, y, color.White)
			}
		}
	}
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	conTexto := b.Bytes()
	t.Setenv("TRADUCTOR_OCR", "")
	if _, err := ocrOther(context.Background(), conTexto, ""); !errors.Is(err, errNoOCR) {
		t.Fatalf("sin Windows no hay lector: %v", err)
	}
	t.Setenv("TRADUCTOR_OCR", "simulado")
	t.Setenv("TRADUCTOR_OCR_TEXTO", "")
	r, err := ocrOther(context.Background(), conTexto, "en")
	if err != nil || r.Idioma != "en-US" || len(r.Lineas) != 2 || r.Lineas[0].T != "I'm looking" || r.Lineas[1].T != "forward to it" {
		t.Fatalf("texto de siempre: %+v %v", r, err)
	}
	if r, _ = ocrOther(context.Background(), lisa, ""); len(r.Lineas) != 0 {
		t.Fatalf("una imagen lisa no tiene texto: %+v", r)
	}
	t.Setenv("TRADUCTOR_OCR_TEXTO", "Uno|dos||Tres")
	r, _ = ocrOther(context.Background(), conTexto, "")
	if len(r.Lineas) != 3 || r.Lineas[2].Y-(r.Lineas[1].Y+r.Lineas[1].H) < 30 {
		t.Fatalf("párrafos: %+v", r.Lineas)
	}
}
