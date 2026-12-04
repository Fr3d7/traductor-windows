//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const canInstallOllama = true

var (
	shell32                  = syscall.NewLazyDLL("shell32.dll")
	ole32                    = syscall.NewLazyDLL("ole32.dll")
	procSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")
	procCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
)

// FOLDERID_Downloads {374DE290-123F-4565-9164-39C4925E467B}
var folderDownloads = syscall.GUID{Data1: 0x374DE290, Data2: 0x123F, Data3: 0x4565, Data4: [8]byte{0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B}}

// downloadsDir: la carpeta Descargas de verdad (puede estar movida a otro disco o a OneDrive).
func downloadsDir() string {
	var p *uint16
	if r, _, _ := procSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&folderDownloads)), 0, 0, uintptr(unsafe.Pointer(&p))); r == 0 && p != nil {
		defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
		return syscall.UTF16ToString(unsafe.Slice(p, 32768))
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, "Downloads")
	}
	return ""
}

// downloadedOllamaSetup: el OllamaSetup*.exe más reciente de Descargas (de más de 10 MB).
func downloadedOllamaSetup() string {
	d := downloadsDir()
	if d == "" {
		return ""
	}
	m, _ := filepath.Glob(filepath.Join(d, "OllamaSetup*.exe"))
	type cand struct {
		p string
		t int64
	}
	var cs []cand
	for _, p := range m {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Size() > 10<<20 {
			cs = append(cs, cand{p, fi.ModTime().UnixNano()})
		}
	}
	if len(cs) == 0 {
		return ""
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].t > cs[j].t })
	return cs[0].p
}

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return c
}

// verifyOllamaSetup: solo se ejecuta un instalador con firma válida de Ollama Inc.
func verifyOllamaSetup(path string) error {
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	c := hiddenCmd(ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
		"$s = Get-AuthenticodeSignature -LiteralPath $env:TRADUCTOR_ARCHIVO; $s.Status.ToString(); $s.SignerCertificate.Subject")
	c.Env = append(os.Environ(), "TRADUCTOR_ARCHIVO="+path) // la ruta va aparte, nunca dentro del comando
	out, err := c.Output()
	if err != nil {
		return fmt.Errorf("no pude revisar la firma del instalador: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(out), "\r", "")), "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != "Valid" || !strings.Contains(strings.ToLower(lines[1]), "ollama") {
		return errors.New("ese archivo no es el instalador oficial de Ollama (no tiene la firma de Ollama Inc.); descárgalo de ollama.com")
	}
	return nil
}

// runOllamaSetup ejecuta el instalador sin preguntas (se ve su ventana de avance) y espera a que
// termine, unos minutos. Si se cierra el Traductor a la mitad, el instalador sigue: cortarlo
// dejaría Ollama a medio instalar.
func runOllamaSetup(ctx context.Context, path string) error {
	c := exec.Command(path, "/SP-", "/SILENT", "/SUPPRESSMSGBOXES", "/NORESTART")
	c.Dir = filepath.Dir(path)
	if err := c.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

var olReg struct {
	sync.Mutex
	at  time.Time
	dir string
}

// ollamaFromRegistry: dónde quedó Ollama si se instaló en otra carpeta (con /DIR=...). Revisar el
// registro tarda un poco, así que la respuesta se guarda medio minuto.
func ollamaFromRegistry() string {
	olReg.Lock()
	defer olReg.Unlock()
	if time.Since(olReg.at) < 30*time.Second {
		return olReg.dir
	}
	olReg.dir, olReg.at = ollamaRegistryLookup(), time.Now()
	return olReg.dir
}

func ollamaRegistryLookup() string {
	for _, root := range []string{`HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall`, `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall`} {
		out, err := hiddenCmd("reg.exe", "query", root, "/s", "/f", "Ollama", "/d").Output()
		if err != nil {
			continue
		}
		for _, key := range strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n") {
			key = strings.TrimSpace(key)
			if !strings.HasPrefix(strings.ToUpper(key), "HKEY_") {
				continue
			}
			v, err := hiddenCmd("reg.exe", "query", key, "/v", "InstallLocation").Output()
			if err != nil {
				continue
			}
			for _, l := range strings.Split(strings.ReplaceAll(string(v), "\r", ""), "\n") {
				if i := strings.Index(l, "REG_SZ"); i >= 0 && strings.Contains(l, "InstallLocation") {
					if d := strings.Trim(strings.TrimSpace(l[i+len("REG_SZ"):]), `"`); d != "" {
						return d
					}
				}
			}
		}
	}
	return ""
}
