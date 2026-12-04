//go:build windows

package main

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"runtime"
	"time"
	"unsafe"
)

const canSnapshotDesktop = true

var (
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procPaintDesktop       = user32.NewProc("PaintDesktop")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procGdiFlush           = gdi32.NewProc("GdiFlush")
)

// bitmapInfo es BITMAPINFO con un solo color (32 bits por píxel, sin paleta).
type bitmapInfo struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
	Colors        [1]uint32
}

// desktopSnapshot pinta el fondo de escritorio de la pantalla principal en una imagen propia
// (PaintDesktop) desde un hilo con píxeles reales, y la devuelve como JPEG.
func desktopSnapshot() ([]byte, error) {
	type res struct {
		b   []byte
		err error
	}
	ch := make(chan res, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if procSetThreadDpiAwarenessContext.Find() == nil {
			if old, _, _ := procSetThreadDpiAwarenessContext.Call(^uintptr(3)); old != 0 {
				defer procSetThreadDpiAwarenessContext.Call(old)
			}
		}
		b, err := paintDesktopJPEG()
		ch <- res{b, err}
	}()
	select {
	case r := <-ch:
		return r.b, r.err
	case <-time.After(6 * time.Second):
		return nil, errors.New("tiempo agotado al copiar el fondo")
	}
}

func paintDesktopJPEG() ([]byte, error) {
	w, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	h, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	if w < 64 || h < 64 || w > 16384 || h > 16384 {
		return nil, errors.New("pantalla de tamaño desconocido")
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil, errors.New("sin acceso a la pantalla")
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil, errors.New("sin memoria para dibujar")
	}
	defer procDeleteDC.Call(mem)
	bi := bitmapInfo{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		return nil, errors.New("sin imagen para dibujar")
	}
	defer procDeleteObject.Call(hbm)
	old, _, _ := procSelectObject.Call(mem, hbm)
	defer procSelectObject.Call(mem, old)
	if ok, _, _ := procPaintDesktop.Call(mem); ok == 0 {
		return nil, errors.New("Windows no dibujó el fondo")
	}
	procGdiFlush.Call()
	n := int(w) * int(h) * 4
	src := unsafe.Slice((*byte)(bits), n)
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for i := 0; i < n; i += 4 { // BGRA → RGBA
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	if blankImage(img) {
		return nil, errors.New("la copia del fondo salió vacía")
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
