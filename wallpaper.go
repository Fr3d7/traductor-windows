package main

// «Tu fondo»: en Windows se copia el fondo de escritorio tal como se está mostrando, así sirve
// también con Windows Spotlight o una presentación de fotos (que no actualizan el archivo
// TranscodedWallpaper y dejaban ver una imagen vieja). Si la copia falla, se usa el archivo.

import (
	"image"
	"sync"
	"time"
)

var deskSnap struct {
	mu  sync.Mutex
	at  time.Time
	b   []byte
	err error
}

// desktopImage devuelve la copia del fondo (JPEG), guardada 30 s para no repetir el trabajo.
func desktopImage() ([]byte, bool) {
	deskSnap.mu.Lock()
	defer deskSnap.mu.Unlock()
	if time.Since(deskSnap.at) > 30*time.Second {
		deskSnap.b, deskSnap.err = desktopSnapshot()
		deskSnap.at = time.Now()
	}
	return deskSnap.b, deskSnap.err == nil && len(deskSnap.b) > 0
}

// blankImage dice si una copia salió negra y pareja: señal de que Windows no dibujó nada.
// Un fondo de un solo color que no sea negro sí cuenta como fondo.
func blankImage(img *image.RGBA) bool {
	b := img.Bounds()
	if b.Empty() {
		return true
	}
	sx, sy := max(1, b.Dx()/24), max(1, b.Dy()/24)
	var top, sum, n int
	for y := b.Min.Y; y < b.Max.Y; y += sy {
		for x := b.Min.X; x < b.Max.X; x += sx {
			i := img.PixOffset(x, y)
			v := int(img.Pix[i]) + int(img.Pix[i+1]) + int(img.Pix[i+2])
			sum += v
			n++
			top = max(top, v)
		}
	}
	return top <= 24 && sum/n <= 12
}
