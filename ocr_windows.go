//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func init() { ocrRun = ocrWindows }

// ocrWindows guarda la imagen en una carpeta temporal y la lee con el lector de texto de Windows
// (Windows.Media.Ocr) desde Windows PowerShell, sin ventana. Tarda uno o dos segundos.
func ocrWindows(ctx context.Context, img []byte, lang string) (ocrResult, error) {
	dir, err := os.MkdirTemp("", "traductor-ocr-")
	if err != nil {
		return ocrResult{}, err
	}
	defer os.RemoveAll(dir)
	ext := ".jpg"
	switch http.DetectContentType(img) {
	case "image/png":
		ext = ".png"
	case "image/gif":
		ext = ".gif"
	case "image/webp":
		ext = ".webp"
	case "image/bmp":
		ext = ".bmp"
	}
	in, out, script := filepath.Join(dir, "imagen"+ext), filepath.Join(dir, "texto.json"), filepath.Join(dir, "leer.ps1")
	if err := os.WriteFile(in, img, 0o600); err != nil {
		return ocrResult{}, err
	}
	if err := os.WriteFile(script, []byte(ocrScript), 0o600); err != nil { // solo ASCII: PowerShell 5.1 lo lee bien sin BOM
		return ocrResult{}, err
	}
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(ps); err != nil {
		return ocrResult{}, errNoOCR
	}
	c := exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	c.Env = append(os.Environ(), "TRADUCTOR_OCR_IN="+in, "TRADUCTOR_OCR_OUT="+out, "TRADUCTOR_OCR_IDIOMA="+lang)
	msg, runErr := c.CombinedOutput()
	b, err := os.ReadFile(out)
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		if ctx.Err() != nil {
			return ocrResult{}, errors.New("el lector de texto de Windows tardó demasiado")
		}
		detail := strings.TrimSpace(string(msg))
		if i := strings.IndexByte(detail, '\n'); i > 0 {
			detail = strings.TrimSpace(detail[:i])
		}
		if detail == "" && runErr != nil {
			detail = runErr.Error()
		}
		return ocrResult{}, fmt.Errorf("el lector de texto de Windows no respondió: %s", detail)
	}
	return parseOCR(b)
}
