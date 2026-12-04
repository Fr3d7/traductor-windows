//go:build windows

package main

// Marco redondeado en Windows. La ventana de Edge en modo app siempre trae su franja de
// título; aquí se le pone una región (SetWindowRgn) con esquinas redondas que cubre solo el
// contenido web, así la franja nativa queda fuera y la barra de la página toma su lugar.
// Mientras está la región se apaga el marco que dibuja Windows (DWM): si no, Windows 10 seguía
// pintando la línea de arriba de la ventana y la franja recortada quedaba como un hueco.
// «Maximizar» pone la página justo sobre el área de trabajo (fillRect), sin franja arriba.
// Al arrastrar la barra o un borde, la página avisa cada movimiento del puntero y este hilo
// mueve o redimensiona la ventana con SetWindowPos siguiendo al cursor: no depende de que
// Windows acepte un «modo mover» pedido desde otro programa. Minimizar y maximizar usan
// ShowWindowAsync y cerrar manda WM_CLOSE, como el botón de cerrar de siempre.
//
// Todo el trabajo con ventanas ocurre en un solo hilo del sistema con su cola de mensajes:
// ahí llegan los avisos de movimiento/tamaño (SetWinEventHook) y un temporizador de respaldo.
// Las rutas HTTP le mandan trabajos y esperan con tiempo límite, para no colgarse nunca.

import (
	"errors"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	gdi32  = syscall.NewLazyDLL("gdi32.dll")
	dwmapi = syscall.NewLazyDLL("dwmapi.dll")

	procEnumWindows                  = user32.NewProc("EnumWindows")
	procEnumChildWindows             = user32.NewProc("EnumChildWindows")
	procGetClassNameW                = user32.NewProc("GetClassNameW")
	procGetWindowTextW               = user32.NewProc("GetWindowTextW")
	procIsWindow                     = user32.NewProc("IsWindow")
	procIsWindowVisible              = user32.NewProc("IsWindowVisible")
	procIsZoomed                     = user32.NewProc("IsZoomed")
	procIsIconic                     = user32.NewProc("IsIconic")
	procGetAncestor                  = user32.NewProc("GetAncestor")
	procGetWindowRect                = user32.NewProc("GetWindowRect")
	procGetWindowPlacement           = user32.NewProc("GetWindowPlacement")
	procSetWindowRgn                 = user32.NewProc("SetWindowRgn")
	procGetWindowRgnBox              = user32.NewProc("GetWindowRgnBox")
	procPostMessageW                 = user32.NewProc("PostMessageW")
	procGetCursorPos                 = user32.NewProc("GetCursorPos")
	procGetSystemMetrics             = user32.NewProc("GetSystemMetrics")
	procSetWindowPos                 = user32.NewProc("SetWindowPos")
	procShowWindowAsync              = user32.NewProc("ShowWindowAsync")
	procMonitorFromPoint             = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	procGetWindowThreadProcessId     = user32.NewProc("GetWindowThreadProcessId")
	procSetWinEventHook              = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent               = user32.NewProc("UnhookWinEvent")
	procGetMessageW                  = user32.NewProc("GetMessageW")
	procPeekMessageW                 = user32.NewProc("PeekMessageW")
	procDispatchMessageW             = user32.NewProc("DispatchMessageW")
	procPostThreadMessageW           = user32.NewProc("PostThreadMessageW")
	procSetTimer                     = user32.NewProc("SetTimer")
	procSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	procGetDpiForWindow              = user32.NewProc("GetDpiForWindow")
	procCreateRoundRectRgn           = gdi32.NewProc("CreateRoundRectRgn")
	procCreateRectRgn                = gdi32.NewProc("CreateRectRgn")
	procDeleteObject                 = gdi32.NewProc("DeleteObject")
	procGetCurrentThreadId           = kernel32.NewProc("GetCurrentThreadId")
	procDwmSetWindowAttribute        = dwmapi.NewProc("DwmSetWindowAttribute")
	procDwmGetWindowAttribute        = dwmapi.NewProc("DwmGetWindowAttribute")
)

const (
	wmTimer                   = 0x0113
	wmApp                     = 0x8000
	wmClose                   = 0x0010
	swMaximize                = 3
	swMinimize                = 6
	swRestore                 = 9
	swpNoSize                 = 0x0001
	swpNoZOrder               = 0x0004
	swpNoActivate             = 0x0010
	swpNoOwnerZOrder          = 0x0200
	swpNoSendChanging         = 0x0400
	swpAsync                  = 0x4000
	monitorDefaultToNearest   = 2
	gaRoot                    = 2
	eventObjectLocationChange = 0x800B
	winEventSkipOwnProcess    = 0x0002                        // WINEVENT_OUTOFCONTEXT es 0
	contentClass              = "Chrome_RenderWidgetHostHWND" // ventana hija que cubre la página
	topClass                  = "Chrome_WidgetWin_1"
	dwmwaNCRenderingEnabled   = 1 // DWMWA_NCRENDERING_ENABLED (solo leer)
	dwmwaNCRenderingPolicy    = 2 // DWMWA_NCRENDERING_POLICY
	dwmncrpDisabled           = 1
	dwmncrpEnabled            = 2
	dwmwaBorderColor          = 34         // DWMWA_BORDER_COLOR (Windows 11)
	dwmColorNone              = 0xFFFFFFFE // DWMWA_COLOR_NONE: sin borde
	dwmColorDefault           = 0xFFFFFFFF // DWMWA_COLOR_DEFAULT
)

// winMsg es MSG de Win32 en 64 bits (48 bytes).
type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
	private uint32
}

type winFrame struct {
	once sync.Once
	tid  uint32
	jobs chan func()

	// Lo siguiente solo lo toca el hilo de ventanas.
	hwnd       uintptr
	pid        uint32
	hook       uintptr
	on         bool
	set        bool // la región que pusimos sigue puesta
	ins        [2]insets
	hasIns     [2]bool // medidas enviadas por la página: [0] normal, [1] maximizada
	last       regionKey
	refreshing bool
	again      bool
	motivo     string
	drag       dragState
	normIns    insets // bordes de la ventana en tamaño normal, la última vez que se vio así
	hasNorm    bool
	view       [2]int32 // tamaño de la página que mandó la página (píxeles reales)
	setWin     rect     // tamaño de la ventana cuando se puso la región
	pmax       bool     // «maximizada» por nosotros: la página llena el área de trabajo (fillRect)
	pRect      rect     // dónde la pusimos al maximizar
	pRestore   rect     // dónde estaba antes, para restaurarla
	pAt        time.Time
	ncOff      bool // apagamos el marco que dibuja Windows (DWM) mientras está la región
	ncFixes    int  // veces que hubo que volver a apagarlo (con tope, por si Edge lo prende siempre)
}

// windowPlacement es WINDOWPLACEMENT (44 bytes).
type windowPlacement struct {
	Length  uint32
	Flags   uint32
	ShowCmd uint32
	MinPos  [2]int32
	MaxPos  [2]int32
	Normal  rect
}

// dragState: un arrastre de la barra (edge vacío) o de un borde, desde que se apretó.
type dragState struct {
	on     bool
	edge   string
	start  rect  // ventana al empezar
	cx, cy int32 // cursor al empezar
}

type regionKey struct {
	reg    rect
	radius int32
	box    rect
}

var (
	wf        = &winFrame{jobs: make(chan func(), 32)}
	enumVisit func(h uintptr) bool // lo usa enumCB; solo se llama desde el hilo de ventanas
	enumCB    = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if enumVisit(h) {
			return 1
		}
		return 0
	})
	winEventCB = syscall.NewCallback(func(hook, event, hwnd, idObject, idChild, thread, when uintptr) uintptr {
		if hwnd != 0 && int32(idObject) == 0 { // OBJID_WINDOW
			wf.onEvent(hwnd)
		}
		return 0
	})
)

func newPlatformFrame() frameDriver { return wf }

// ---------- hilo de ventanas ----------

func (f *winFrame) start() {
	f.once.Do(func() {
		ready := make(chan struct{})
		go f.loop(ready)
		<-ready
	})
}

func (f *winFrame) loop(ready chan struct{}) {
	runtime.LockOSThread()
	if procSetThreadDpiAwarenessContext.Find() == nil {
		procSetThreadDpiAwarenessContext.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4): píxeles reales
	}
	tid, _, _ := procGetCurrentThreadId.Call()
	f.tid = uint32(tid)
	var m winMsg
	procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // crea la cola de mensajes del hilo
	procSetTimer.Call(0, 0, 500, 0)                                // revisión de respaldo cada medio segundo
	close(ready)
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		switch m.message {
		case wmApp:
			f.drain()
		case wmTimer:
			f.refresh()
		default:
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}

func (f *winFrame) drain() {
	for {
		select {
		case job := <-f.jobs:
			job()
		default:
			return
		}
	}
}

// do ejecuta fn en el hilo de ventanas y espera como máximo unos segundos.
func (f *winFrame) do(fn func()) bool {
	f.start()
	done := make(chan struct{})
	select {
	case f.jobs <- func() { fn(); close(done) }:
	case <-time.After(2 * time.Second):
		return false
	}
	procPostThreadMessageW.Call(uintptr(f.tid), wmApp, 0, 0)
	select {
	case <-done:
		return true
	case <-time.After(4 * time.Second):
		return false
	}
}

// ---------- utilidades de Win32 (solo desde el hilo de ventanas) ----------

func className(h uintptr) string {
	var b [64]uint16
	n, _, _ := procGetClassNameW.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:n])
}

func windowText(h uintptr) string {
	var b [256]uint16
	n, _, _ := procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:n])
}

func boolCall(p *syscall.LazyProc, h uintptr) bool { r, _, _ := p.Call(h); return r != 0 }
func isWindow(h uintptr) bool                      { return h != 0 && boolCall(procIsWindow, h) }
func isZoomed(h uintptr) bool                      { return boolCall(procIsZoomed, h) }
func isIconic(h uintptr) bool                      { return boolCall(procIsIconic, h) }

func windowRect(h uintptr) (rect, bool) {
	var r rect
	ok, _, _ := procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0 && r.W() > 0 && r.H() > 0
}

func dpiFor(h uintptr) int {
	if procGetDpiForWindow.Find() != nil {
		return 96
	}
	d, _, _ := procGetDpiForWindow.Call(h)
	if d == 0 {
		return 96
	}
	return int(d)
}

// findAppWindow busca la ventana de Edge/Chrome cuyo título contiene la marca que puso la página.
func findAppWindow(title string) uintptr {
	var found uintptr
	enumVisit = func(h uintptr) bool {
		if !boolCall(procIsWindowVisible, h) || className(h) != topClass {
			return true
		}
		if strings.Contains(windowText(h), title) {
			found = h
			return false
		}
		return true
	}
	procEnumWindows.Call(enumCB, 0)
	return found
}

// contentRect: rectángulo en pantalla de la ventana hija que cubre la página. Solo cuentan las
// visibles (Edge a veces crea otras de 0 o 60 px, o escondidas); si la página ya dijo cuánto mide
// (view, en píxeles reales), vale la hija de ese tamaño, y si no, la más grande.
func contentRect(top uintptr, view [2]int32) (rect, bool) {
	var best rect
	var area int64
	found := false
	near := func(a, b int32) bool { return a-b <= 2 && b-a <= 2 }
	enumVisit = func(h uintptr) bool {
		if className(h) != contentClass || !boolCall(procIsWindowVisible, h) {
			return true
		}
		r, ok := windowRect(h)
		if !ok {
			return true
		}
		if view[0] > 0 {
			if near(r.W(), view[0]) && near(r.H(), view[1]) {
				best, found = r, true
				return false
			}
			return true
		}
		if a := int64(r.W()) * int64(r.H()); a > area {
			best, area, found = r, a, true
		}
		return true
	}
	procEnumChildWindows.Call(top, enumCB, 0)
	return best, found
}

func cursorPos() (int32, int32) {
	var p struct{ X, Y int32 }
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p.X, p.Y
}

// monitorAt: el monitor bajo ese punto y su área de trabajo (sin barra de tareas), en píxeles reales.
func monitorAt(x, y int32) (mon, work rect, ok bool) {
	hm, _, _ := procMonitorFromPoint.Call(uintptr(uint32(x))|uintptr(uint32(y))<<32, monitorDefaultToNearest)
	if hm == 0 {
		return rect{}, rect{}, false
	}
	var mi struct {
		Size    uint32
		Monitor rect
		Work    rect
		Flags   uint32
	}
	mi.Size = uint32(unsafe.Sizeof(mi))
	r, _, _ := procGetMonitorInfoW.Call(hm, uintptr(unsafe.Pointer(&mi)))
	return mi.Monitor, mi.Work, r != 0
}

// workAreaAt: área de trabajo (sin barra de tareas) del monitor bajo ese punto, en píxeles reales.
func workAreaAt(x, y int32) (rect, bool) {
	_, work, ok := monitorAt(x, y)
	return work, ok
}

func setWindowPos(h uintptr, r rect, flags uintptr) {
	procSetWindowPos.Call(h, 0, uintptr(r.L), uintptr(r.T), uintptr(r.W()), uintptr(r.H()),
		flags|swpNoZOrder|swpNoActivate|swpNoOwnerZOrder|swpAsync)
}

// contentOf: dónde está la página dentro de la ventana, por la ventana hija de Edge o, si no
// aparece, por las medidas que mandó la página.
func (f *winFrame) contentOf(h uintptr, win rect, maxed bool) (rect, bool) {
	if c, ok := contentRect(h, f.view); ok {
		return c, true
	}
	k := 0
	if maxed {
		k = 1
	}
	if !f.hasIns[k] {
		return rect{}, false
	}
	return contentFromInsets(win, f.ins[k]), true
}

// restoreForDrag: arrastrar una ventana maximizada la devuelve a su tamaño normal debajo del
// puntero, como en Windows. Devuelve dónde quedará, para seguir el arrastre desde ahí.
func (f *winFrame) restoreForDrag(h uintptr, win rect, cx, cy int32) (rect, bool) {
	var wp windowPlacement
	wp.Length = uint32(unsafe.Sizeof(wp))
	if ok, _, _ := procGetWindowPlacement.Call(h, uintptr(unsafe.Pointer(&wp))); ok == 0 || wp.Normal.W() <= 0 || wp.Normal.H() <= 0 {
		return rect{}, false
	}
	content, ok := f.contentOf(h, win, true)
	if !ok {
		return rect{}, false
	}
	in := f.normIns
	if !f.hasNorm { // nunca se vio en tamaño normal: los bordes típicos de Edge
		s := dpiScale(dpiFor(h))
		in = insets{int32(7 * s), int32(31 * s), int32(7 * s), int32(7 * s)}
	}
	r := restoreRect(content, cx, cy, wp.Normal.W(), wp.Normal.H(), in)
	procShowWindowAsync.Call(h, swRestore)
	setWindowPos(h, r, 0) // va a la cola de la ventana detrás de la restauración
	return r, true
}

// fill «maximiza» sin dejar la franja de Edge arriba de la pantalla: pone la página justo sobre
// el área de trabajo del monitor donde está el punto (x, y). before es adonde vuelve al restaurar.
// Sin los bordes medidos en tamaño normal no se puede: entonces se usa la maximización de Windows.
func (f *winFrame) fill(h uintptr, before rect, x, y int32) bool {
	if !f.hasNorm {
		return false
	}
	mon, work, ok := monitorAt(x, y)
	if !ok || work.W() <= 0 || work.H() <= 0 {
		return false
	}
	r := fillRect(work, mon, f.normIns)
	f.pmax, f.pRect, f.pRestore, f.pAt = true, r, before, time.Now()
	// Sin WM_WINDOWPOSCHANGING: Windows recorta el alto de una ventana normal a la pantalla más
	// sus bordes (el «tamaño máximo de arrastre»), y la franja de título de Edge más el borde de
	// abajo no caben. Sin este aviso la ventana queda del alto pedido y la página llega hasta abajo;
	// antes quedaba una franja de ~20 px sin cubrir (sobre todo con la barra de tareas escondida,
	// a un costado o en un segundo monitor, donde el área de trabajo mide lo mismo que la pantalla).
	setWindowPos(h, r, swpNoSendChanging)
	return true
}

// toggleMax: el botón verde o el doble clic en la barra. Devuelve si queda maximizada.
func (f *winFrame) toggleMax(h uintptr, zoomed bool) bool {
	switch {
	case zoomed: // la maximizó Windows (Win + ↑, el menú de la ventana…)
		procShowWindowAsync.Call(h, swRestore)
		return false
	case f.pmax:
		f.pmax = false
		setWindowPos(h, f.pRestore, 0)
		return false
	}
	if win, ok := windowRect(h); ok && f.hasNorm {
		c := contentFromInsets(win, f.normIns)
		if f.fill(h, win, (c.L+c.R)/2, (c.T+c.B)/2) {
			return true
		}
	}
	procShowWindowAsync.Call(h, swMaximize)
	return true
}

// unfillForDrag: arrastrar la ventana «maximizada» por nosotros la devuelve a su tamaño de antes
// debajo del puntero, igual que restoreForDrag con la maximización de Windows.
func (f *winFrame) unfillForDrag(h uintptr, win rect, cx, cy int32) (rect, bool) {
	content, ok := f.contentOf(h, win, false)
	if !ok || !f.hasNorm {
		return rect{}, false
	}
	r := restoreRect(content, cx, cy, f.pRestore.W(), f.pRestore.H(), f.normIns)
	f.pmax = false
	setWindowPos(h, r, 0)
	return r, true
}

// ---------- marco de Windows (DWM) ----------

// ncQuiet apaga el marco que dibuja Windows alrededor de la ventana de Edge mientras está la
// región. Con la región puesta, Windows 10 seguía pintando la línea blanca de arriba y los bordes
// de 1 px por fuera de la región, y la franja de Edge, ya recortada, se veía como un hueco
// transparente. Edge hace lo mismo cuando él mismo recorta una ventana. Si Edge lo vuelve a
// prender (al cambiar el tema, por ejemplo), se apaga otra vez, con tope para no pelear siempre.
func (f *winFrame) ncQuiet(h uintptr) {
	if f.ncFixes >= 40 || procDwmGetWindowAttribute.Find() != nil || procDwmSetWindowAttribute.Find() != nil {
		return
	}
	var on int32
	if r, _, _ := procDwmGetWindowAttribute.Call(h, dwmwaNCRenderingEnabled, uintptr(unsafe.Pointer(&on)), 4); r != 0 || on == 0 {
		return // ya está apagado (o no se puede saber)
	}
	none := uint32(dwmColorNone) // Windows 11: también sin su borde de 1 px (en Windows 10 no hace nada)
	procDwmSetWindowAttribute.Call(h, dwmwaBorderColor, uintptr(unsafe.Pointer(&none)), 4)
	pol := int32(dwmncrpDisabled)
	procDwmSetWindowAttribute.Call(h, dwmwaNCRenderingPolicy, uintptr(unsafe.Pointer(&pol)), 4)
	f.ncOff = true
	f.ncFixes++
}

// ncRestore vuelve a prender el marco de Windows (solo si lo apagamos nosotros).
func (f *winFrame) ncRestore(h uintptr) {
	if !f.ncOff {
		return
	}
	f.ncOff = false
	pol, def := int32(dwmncrpEnabled), uint32(dwmColorDefault)
	procDwmSetWindowAttribute.Call(h, dwmwaNCRenderingPolicy, uintptr(unsafe.Pointer(&pol)), 4)
	procDwmSetWindowAttribute.Call(h, dwmwaBorderColor, uintptr(unsafe.Pointer(&def)), 4)
}

// dropRegion quita la región: la ventana vuelve a ser la normal de Windows, con su marco.
func (f *winFrame) dropRegion(h uintptr) {
	f.ncRestore(h)
	procSetWindowRgn.Call(h, 0, 1)
	f.set, f.last = false, regionKey{}
}

// ---------- región ----------

func (f *winFrame) onEvent(h uintptr) {
	if !f.on || f.hwnd == 0 {
		return
	}
	if h != f.hwnd {
		if root, _, _ := procGetAncestor.Call(h, gaRoot); root != f.hwnd {
			return
		}
	}
	f.refresh()
}

func (f *winFrame) refresh() {
	if f.refreshing { // puede llegar otro aviso mientras SetWindowRgn espera a la ventana
		f.again = true
		return
	}
	f.refreshing = true
	defer func() { f.refreshing = false }()
	for i := 0; i < 3; i++ {
		f.again = false
		f.refreshOnce()
		if !f.again {
			return
		}
	}
}

func (f *winFrame) refreshOnce() {
	if !f.on || f.hwnd == 0 {
		return
	}
	if !isWindow(f.hwnd) {
		f.on, f.set, f.hwnd = false, false, 0
		return
	}
	if isIconic(f.hwnd) {
		return
	}
	win, ok := windowRect(f.hwnd)
	if !ok {
		return
	}
	maxed := isZoomed(f.hwnd)
	if f.pmax && (maxed || !stillFilled(win, f.pRect, time.Since(f.pAt))) {
		f.pmax = false // la maximizó Windows, o alguien la movió o le cambió el tamaño
	}
	content, ok := f.contentOf(f.hwnd, win, maxed)
	if !ok {
		// Falta que la página diga cuánto mide en este estado (la primera vez que se maximiza, por
		// ejemplo). Una región de otro tamaño recortaría mal: se quita y se avisa (Activo = false)
		// hasta que lleguen las medidas, unos milisegundos después.
		if f.set && (win.W() != f.setWin.W() || win.H() != f.setWin.H()) {
			f.dropRegion(f.hwnd)
		}
		return
	}
	dpi := dpiFor(f.hwnd)
	if in := insetsFor(win, content); !maxed && validInsets(in, dpi) {
		f.normIns, f.hasNorm = in, true
	}
	reg, radius, ok := frameRegion(win, content, maxed || f.pmax, dpi)
	if !ok {
		// Pantalla completa (F11) o una medida que no cuadra: mejor la ventana entera que mal recortada.
		if f.set {
			f.dropRegion(f.hwnd)
		}
		return
	}
	var box rect
	kind, _, _ := procGetWindowRgnBox.Call(f.hwnd, uintptr(unsafe.Pointer(&box)))
	if f.set && kind != 0 && f.last.reg == reg && f.last.radius == radius && f.last.box == box {
		f.ncQuiet(f.hwnd) // por si Edge volvió a prender el marco de Windows
		return            // ya está puesta tal cual
	}
	var hr uintptr
	if radius > 0 {
		d := uintptr(2 * radius)
		hr, _, _ = procCreateRoundRectRgn.Call(uintptr(reg.L), uintptr(reg.T), uintptr(reg.R+1), uintptr(reg.B+1), d, d)
	} else {
		hr, _, _ = procCreateRectRgn.Call(uintptr(reg.L), uintptr(reg.T), uintptr(reg.R), uintptr(reg.B))
	}
	if hr == 0 {
		return
	}
	if r, _, _ := procSetWindowRgn.Call(f.hwnd, hr, 1); r == 0 {
		procDeleteObject.Call(hr) // si falla, la región sigue siendo nuestra
		return
	}
	procGetWindowRgnBox.Call(f.hwnd, uintptr(unsafe.Pointer(&box)))
	f.last = regionKey{reg, radius, box}
	f.set, f.setWin = true, win
	f.ncQuiet(f.hwnd)
}

func (f *winFrame) enable(h uintptr) {
	if f.hwnd != h {
		if f.set && isWindow(f.hwnd) { // otra ventana del Traductor: la anterior vuelve a ser normal
			f.dropRegion(f.hwnd)
		}
		f.hasIns = [2]bool{}
		f.last = regionKey{}
		f.set, f.ncOff, f.ncFixes, f.pmax = false, false, 0, false
		f.view = [2]int32{}
	}
	f.hwnd, f.on, f.motivo = h, true, ""
	var pid uint32
	procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	if f.hook == 0 || pid != f.pid {
		if f.hook != 0 {
			procUnhookWinEvent.Call(f.hook)
		}
		f.hook, _, _ = procSetWinEventHook.Call(eventObjectLocationChange, eventObjectLocationChange, 0, winEventCB, uintptr(pid), 0, winEventSkipOwnProcess)
		f.pid = pid
	}
	f.refresh()
}

func (f *winFrame) disable() {
	if f.set && isWindow(f.hwnd) {
		f.dropRegion(f.hwnd) // sin región: vuelve la ventana normal de Windows
	}
	if f.pmax && isWindow(f.hwnd) {
		setWindowPos(f.hwnd, f.pRestore, 0)
	}
	f.on, f.set, f.pmax = false, false, false
	f.last = regionKey{}
	if f.hook != 0 {
		procUnhookWinEvent.Call(f.hook)
		f.hook, f.pid = 0, 0
	}
}

func (f *winFrame) stateNow() frameState {
	st := frameState{Soportado: true, Activo: f.on && f.set && isWindow(f.hwnd), Motivo: f.motivo}
	if f.on && !st.Activo {
		st.Medidas = true // con las medidas de la página se puede recortar
	}
	if st.Activo {
		st.Maximizada = isZoomed(f.hwnd) || f.pmax
	}
	return st
}

// ---------- frameDriver ----------

var errFrameBusy = errors.New("La ventana no responde.")

func (f *winFrame) State() frameState {
	var st frameState
	if !f.do(func() { st = f.stateNow() }) {
		return frameState{Soportado: true, Motivo: errFrameBusy.Error()}
	}
	return st
}

func (f *winFrame) Apply(on bool, title string) frameState {
	var st frameState
	if !on {
		if !f.do(func() { f.disable(); st = f.stateNow() }) {
			return frameState{Soportado: true, Motivo: errFrameBusy.Error()}
		}
		return st
	}
	if len([]rune(title)) < 10 { // la página manda «Traductor · xxxxxx»
		return frameState{Soportado: true, Motivo: "Falta la marca de la ventana."}
	}
	deadline := time.Now().Add(2500 * time.Millisecond)
	for {
		var h uintptr
		f.do(func() { h = findAppWindow(title) })
		if h != 0 {
			if !f.do(func() { f.enable(h); st = f.stateNow() }) {
				return frameState{Soportado: true, Motivo: errFrameBusy.Error()}
			}
			return st
		}
		if time.Now().After(deadline) {
			return frameState{Soportado: true, Motivo: "No encontré la ventana del Traductor."}
		}
		time.Sleep(120 * time.Millisecond)
	}
}

func (f *winFrame) Measure(m frameMetrics) frameState {
	var st frameState
	ok := f.do(func() {
		if f.on && isWindow(f.hwnd) {
			if win, ok := windowRect(f.hwnd); ok {
				f.view = [2]int32{m.W, m.H}
				in := insetsFromSize(win, m.W, m.H)
				if m.Origen {
					in = insetsFor(win, rect{m.X, m.Y, m.X + m.W, m.Y + m.H})
				}
				if validInsets(in, dpiFor(f.hwnd)) {
					k := 0
					if isZoomed(f.hwnd) {
						k = 1
					}
					f.ins[k], f.hasIns[k] = in, true
				}
				f.refresh()
			}
		}
		st = f.stateNow()
	})
	if !ok {
		return frameState{Soportado: true, Motivo: errFrameBusy.Error()}
	}
	return st
}

func (f *winFrame) Action(name, edge, phase string) (frameState, error) {
	var st frameState
	var err error
	var expect bool
	ok := f.do(func() {
		h := f.hwnd
		if !isWindow(h) {
			err = errors.New("No encontré la ventana del Traductor.")
			return
		}
		zoomed := isZoomed(h)
		switch name {
		case "cerrar":
			procPostMessageW.Call(h, wmClose, 0, 0)
		case "minimizar":
			procShowWindowAsync.Call(h, swMinimize)
		case "maximizar":
			expect = f.toggleMax(h, zoomed)
		case "arrastrar", "redimensionar":
			if name == "redimensionar" {
				if _, ok := edgeCodes[edge]; !ok {
					err = errFrameEdge
					return
				}
			} else {
				edge = ""
			}
			err = f.dragStep(h, edge, phase, zoomed)
		default:
			err = errFrameAction
		}
		st = f.stateNow()
		if name == "maximizar" && st.Activo {
			st.Maximizada = expect // el cambio llega un instante después
		}
	})
	if !ok {
		return frameState{Soportado: true, Motivo: errFrameBusy.Error()}, nil
	}
	return st, err
}

// dragStep mueve o redimensiona la ventana siguiendo al cursor. Corre en el hilo de ventanas.
func (f *winFrame) dragStep(h uintptr, edge, phase string, zoomed bool) error {
	switch phase {
	case "inicio":
		f.drag = dragState{}
		win, ok := windowRect(h)
		if !ok {
			return nil
		}
		cx, cy := cursorPos()
		if zoomed || f.pmax {
			if edge != "" { // maximizada no se cambia el tamaño desde los bordes
				return nil
			}
			if zoomed {
				win, ok = f.restoreForDrag(h, win, cx, cy)
			} else {
				win, ok = f.unfillForDrag(h, win, cx, cy)
			}
			if !ok {
				return nil
			}
		}
		f.drag = dragState{on: true, edge: edge, start: win, cx: cx, cy: cy}
	case "mover", "fin": // «fin» deja la ventana justo donde se soltó el puntero
		d := f.drag
		if phase == "fin" {
			f.drag = dragState{}
		}
		if !d.on || d.edge != edge {
			return nil
		}
		x, y := cursorPos()
		dx, dy := x-d.cx, y-d.cy
		if edge != "" {
			s := dpiScale(dpiFor(h))
			setWindowPos(h, resizeRect(d.start, dx, dy, edge, int32(600*s), int32(460*s)), 0)
			return nil
		}
		r := d.start
		setWindowPos(h, rect{r.L + dx, r.T + dy, r.R + dx, r.B + dy}, swpNoSize)
		if phase == "fin" { // soltar en el borde de arriba maximiza, como en Windows
			if wa, ok := workAreaAt(x, y); ok && y <= wa.T+1 && !f.fill(h, r, x, y) {
				procShowWindowAsync.Call(h, swMaximize)
			}
		}
	default:
		return errFramePhase
	}
	return nil
}
