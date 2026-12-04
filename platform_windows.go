//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

const platformName = "windows"

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	crypt32  = syscall.NewLazyDLL("crypt32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procMessageBoxW           = user32.NewProc("MessageBoxW")
	procKeybdEvent            = user32.NewProc("keybd_event")
	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	procCryptProtectData      = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData    = crypt32.NewProc("CryptUnprotectData")
	procLocalFree             = kernel32.NewProc("LocalFree")
)

// ---------- DPAPI: la clave solo la puede descifrar tu usuario de Windows ----------

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func blobOf(b []byte) *dataBlob {
	if len(b) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{cbData: uint32(len(b)), pbData: &b[0]}
}

func (b *dataBlob) bytes() []byte {
	if b.pbData == nil || b.cbData == 0 {
		return nil
	}
	out := make([]byte, b.cbData)
	copy(out, unsafe.Slice(b.pbData, b.cbData))
	return out
}

const cryptprotectUIForbidden = 0x1

func protectSecret(plain []byte) ([]byte, string, error) {
	if err := procCryptProtectData.Find(); err != nil {
		return plain, "ninguno", nil
	}
	in := blobOf(plain)
	var out dataBlob
	r, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(in)), 0, 0, 0, 0,
		cryptprotectUIForbidden,
		uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, "", err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return out.bytes(), "dpapi", nil
}

func unprotectSecret(data []byte, method string) ([]byte, error) {
	if method != "dpapi" {
		return data, nil
	}
	in := blobOf(data)
	var out dataBlob
	r, _, err := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(in)), 0, 0, 0, 0,
		cryptprotectUIForbidden,
		uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return out.bytes(), nil
}

// ---------- ventanas y sistema ----------

func showMessage(title, text string, isError bool) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	flags := uintptr(0x40) // MB_ICONINFORMATION
	if isError {
		flags = 0x10 // MB_ICONERROR
	}
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags|0x10000) // MB_SETFOREGROUND
}

type winRect struct{ Left, Top, Right, Bottom int32 }

// workArea devuelve el área útil del monitor principal (sin la barra de tareas).
func workArea() (x, y, w, h int, ok bool) {
	var r winRect
	ret, _, _ := procSystemParametersInfoW.Call(0x0030, 0, uintptr(unsafe.Pointer(&r)), 0) // SPI_GETWORKAREA
	if ret == 0 {
		return 0, 0, 0, 0, false
	}
	return int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top), true
}

// startVoiceTyping pulsa Win + H: abre el dictado de Windows en el cuadro de texto activo.
func startVoiceTyping() error {
	if err := procKeybdEvent.Find(); err != nil {
		return errors.New("Tu Windows no permite abrir el dictado automáticamente. Presiona Win + H.")
	}
	const vkLWin, vkH, extended, keyUp = 0x5B, 0x48, 0x0001, 0x0002
	procKeybdEvent.Call(vkLWin, 0, extended, 0)
	procKeybdEvent.Call(vkH, 0, 0, 0)
	procKeybdEvent.Call(vkH, 0, keyUp, 0)
	procKeybdEvent.Call(vkLWin, 0, extended|keyUp, 0)
	return nil
}

func findBrowser() string {
	if p := os.Getenv("TRADUCTOR_BROWSER"); p != "" {
		return p
	}
	var bases []string
	for _, k := range []string{"ProgramFiles(x86)", "ProgramFiles", "ProgramW6432", "LOCALAPPDATA"} {
		if v := os.Getenv(k); v != "" {
			bases = append(bases, v)
		}
	}
	rels := []string{
		`Microsoft\Edge\Application\msedge.exe`,
		`Google\Chrome\Application\chrome.exe`,
		`BraveSoftware\Brave-Browser\Application\brave.exe`,
	}
	for _, rel := range rels {
		for _, b := range bases {
			if p := filepath.Join(b, rel); fileExists(p) {
				return p
			}
		}
	}
	return ""
}

func openURL(u string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// systemWallpaper encuentra la imagen del fondo de escritorio actual.
func systemWallpaper() string {
	if p := os.Getenv("TRADUCTOR_WALLPAPER"); fileExists(p) {
		return p
	}
	ad := os.Getenv("APPDATA")
	if ad == "" {
		return ""
	}
	themes := filepath.Join(ad, "Microsoft", "Windows", "Themes")
	if p := filepath.Join(themes, "TranscodedWallpaper"); fileExists(p) {
		return p
	}
	ents, err := os.ReadDir(filepath.Join(themes, "CachedFiles"))
	if err != nil {
		return ""
	}
	var best string
	var bt time.Time
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		if fi.ModTime().After(bt) {
			bt, best = fi.ModTime(), filepath.Join(themes, "CachedFiles", e.Name())
		}
	}
	return best
}

// ---------- Ollama ----------

func findOllama() (string, string) {
	if os.Getenv("TRADUCTOR_BUSCAR_OLLAMA") == "0" { // pruebas: como si no estuviera instalado
		return "", ""
	}
	var dirs []string
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		dirs = append(dirs, filepath.Join(la, "Programs", "Ollama"))
	}
	for _, k := range []string{"ProgramFiles", "ProgramW6432"} {
		if v := os.Getenv(k); v != "" {
			dirs = append(dirs, filepath.Join(v, "Ollama"))
		}
	}
	for i := 0; i < 2; i++ {
		if i == 1 { // no está en las carpetas de siempre: ¿se instaló en otra?
			d := ollamaFromRegistry()
			if d == "" {
				break
			}
			dirs = []string{d}
		}
		if app, cli := ollamaIn(dirs); app != "" || cli != "" {
			return app, cli
		}
	}
	if p, err := exec.LookPath("ollama"); err == nil {
		return "", p
	}
	return "", ""
}

// ollamaIn busca la app de la bandeja y ollama.exe en esas carpetas.
func ollamaIn(dirs []string) (string, string) {
	for _, d := range dirs {
		app, cli := filepath.Join(d, "ollama app.exe"), filepath.Join(d, "ollama.exe")
		if fileExists(app) || fileExists(cli) {
			if !fileExists(app) {
				app = ""
			}
			if !fileExists(cli) {
				cli = ""
			}
			return app, cli
		}
	}
	return "", ""
}

// ollamaStarters: cómo abrir la app de la bandeja y cómo arrancar «ollama serve» directamente
// (con la ruta completa, sin depender de PATH), o nil si esa pieza no está instalada.
func ollamaStarters() (app, serve func() error) {
	appPath, cli := findOllama()
	if appPath != "" {
		app = func() error { return startDetached(exec.Command(appPath)) }
	}
	if cli != "" {
		serve = func() error {
			cmd := exec.Command(cli, "serve")
			cmd.Dir = filepath.Dir(cli)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | 0x00000200} // CREATE_NO_WINDOW, CREATE_NEW_PROCESS_GROUP
			return startDetached(cmd)
		}
	}
	return app, serve
}

func startDetached(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

var procGetDiskFreeSpaceExW = kernel32.NewProc("GetDiskFreeSpaceExW")

// freeSpace: bytes libres para este usuario en el disco de esa carpeta.
func freeSpace(dir string) (int64, error) {
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free, total, totalFree uint64
	ok, _, e := procGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree)))
	if ok == 0 {
		return 0, e
	}
	return int64(free), nil
}
