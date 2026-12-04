package main

// Pruebas de CAJA BLANCA (Go): lectura de texto de imágenes con el lector de Windows (OCR).

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestCB_G059_LeeLoQueDevuelveElLectorDeWindows(t *testing.T) {
	r, err := parseOCR([]byte("\xef\xbb\xbf {\"idioma\":\"es-MX\",\"lineas\":[{\"t\":\" Sí vestir solo de negro \",\"x\":10,\"y\":12,\"w\":300,\"h\":22},{\"t\":\"  \"},{\"t\":\"fuera un delito\",\"y\":40,\"h\":22}]}\r\n"))
	if err != nil || r.Idioma != "es-MX" || len(r.Lineas) != 2 || r.Lineas[0].T != "Sí vestir solo de negro" || r.Lineas[1].Y != 40 {
		t.Fatalf("arreglo: %+v %v", r, err)
	}
	// Windows PowerShell 5.1 convierte un arreglo de un solo elemento en un objeto suelto
	r, err = parseOCR([]byte(`{"idioma":"en-US","lineas":{"t":"CAUTION","x":1,"y":2,"w":3,"h":4}}`))
	if err != nil || len(r.Lineas) != 1 || r.Lineas[0].T != "CAUTION" {
		t.Fatalf("objeto suelto: %+v %v", r, err)
	}
	if r, err = parseOCR([]byte(`{"idioma":"es-MX","lineas":null}`)); err != nil || r.Lineas == nil || len(r.Lineas) != 0 {
		t.Fatalf("sin texto: %+v %v", r, err)
	}
	if _, err = parseOCR([]byte(`{"error":"sin-idioma"}`)); !errors.Is(err, errNoOCR) {
		t.Fatalf("sin idiomas de OCR: %v", err)
	}
	if _, err = parseOCR([]byte(`{"error":"Exception calling \"GetResult\""}`)); err == nil || !strings.Contains(err.Error(), "GetResult") {
		t.Fatalf("error de Windows: %v", err)
	}
	if _, err = parseOCR([]byte("Add-Type : no se encontró…")); err == nil {
		t.Fatal("una respuesta que no es JSON debe ser un error")
	}
}

func TestCB_G060_ElScriptDelLectorEsASCIIYSinRutasAdentro(t *testing.T) {
	for i, r := range ocrScript {
		if r > 126 || (r < 32 && r != '\n' && r != '\r' && r != '\t') {
			t.Fatalf("el script debe ser ASCII (PowerShell 5.1 lee un .ps1 sin BOM como ANSI): %q en %d", r, i)
		}
	}
	for _, s := range []string{"IAsyncOperation`1", "$env:TRADUCTOR_OCR_IN", "$env:TRADUCTOR_OCR_OUT", "$env:TRADUCTOR_OCR_IDIOMA",
		"RecognizeAsync", "TryCreateFromUserProfileLanguages", "AvailableRecognizerLanguages", "UTF8Encoding $false", "sin-idioma"} {
		if !strings.Contains(ocrScript, s) {
			t.Errorf("al script le falta %q", s)
		}
	}
	if strings.Contains(ocrScript, "%s") || strings.Contains(ocrScript, "%v") {
		t.Error("el script no lleva datos adentro: las rutas van por variables de entorno")
	}
}

func TestCB_G061_RutaParaLeerElTextoDeUnaImagen(t *testing.T) {
	_, h := nuevaApp(t)
	img := string(pngBytes(t))
	if w := pedir(h, "POST", "/api/ocr", img, nil); w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
		t.Fatalf("sin token: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/ocr", "no soy una imagen", tok); w.Code != http.StatusBadRequest {
		t.Fatalf("texto en vez de imagen: %d", w.Code)
	}
	antes := ocrRun
	defer func() { ocrRun = antes }()
	var idioma string
	ocrRun = func(ctx context.Context, b []byte, lang string) (ocrResult, error) {
		idioma = lang
		return ocrResult{Idioma: "es-MX", Lineas: []ocrLine{{T: "Hola", Y: 1, H: 10}}}, nil
	}
	w := pedir(h, "POST", "/api/ocr?idioma=en", img, tok)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"t":"Hola"`) || idioma != "en" {
		t.Fatalf("con texto: %d %s (%q)", w.Code, w.Body.String(), idioma)
	}
	if pedir(h, "POST", "/api/ocr?idioma=fr", img, tok); idioma != "" {
		t.Fatalf("un idioma que no es español ni inglés se ignora: %q", idioma)
	}
	ocrRun = func(context.Context, []byte, string) (ocrResult, error) { return ocrResult{}, nil }
	if w = pedir(h, "POST", "/api/ocr", img, tok); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"lineas":[]`) {
		t.Fatalf("sin texto: %d %s", w.Code, w.Body.String())
	}
	ocrRun = func(context.Context, []byte, string) (ocrResult, error) { return ocrResult{}, errNoOCR }
	if w = pedir(h, "POST", "/api/ocr", img, tok); w.Code != http.StatusNotImplemented || !strings.Contains(w.Body.String(), "sin-ocr") {
		t.Fatalf("sin lector: %d %s", w.Code, w.Body.String())
	}
	ocrRun = func(context.Context, []byte, string) (ocrResult, error) { return ocrResult{}, errors.New("falló") }
	if w = pedir(h, "POST", "/api/ocr", img, tok); w.Code != http.StatusBadGateway {
		t.Fatalf("error: %d", w.Code)
	}
}
