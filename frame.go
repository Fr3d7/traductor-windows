package main

// Marco de la ventana «redondeado»: la página dibuja su propia barra de título (botones de
// colores, arrastrar, doble clic) y, en Windows, el programa recorta la ventana de Edge con
// una región de esquinas redondas que deja ver solo el contenido web (la franja nativa queda
// fuera). Aquí está la parte portable: geometría pura, estado y rutas HTTP. El trabajo con
// ventanas vive en frame_windows.go; en otros sistemas no hay marco (frame_other.go).

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// rect es un rectángulo en píxeles físicos: izquierda, arriba, derecha, abajo.
type rect struct{ L, T, R, B int32 }

func (r rect) W() int32 { return r.R - r.L }
func (r rect) H() int32 { return r.B - r.T }

// insets mide lo que ocupan la franja nativa y los bordes alrededor del contenido web.
type insets struct{ L, T, R, B int32 }

// frameState es lo que la página necesita saber del marco.
type frameState struct {
	Soportado  bool     `json:"soportado"`
	Activo     bool     `json:"activo"`
	Maximizada bool     `json:"maximizada"`
	Medidas    bool     `json:"necesitaMedidas,omitempty"`
	Motivo     string   `json:"motivo,omitempty"`
	Acciones   []string `json:"acciones,omitempty"` // solo en modo simulado (pruebas)
	Movidas    int      `json:"movidas,omitempty"`  // solo en modo simulado: pasos del último arrastre
	Medido     int      `json:"medido,omitempty"`   // solo en modo simulado: medidas que mandó la página
}

// frameMetrics: dónde está el contenido web en la pantalla, medido por la página (píxeles físicos).
type frameMetrics struct {
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
	W      int32 `json:"w"` // tamaño de la página en píxeles reales
	H      int32 `json:"h"`
	Origen bool  `json:"origen"` // x, y (esquina de la página en la pantalla) vienen de un evento del puntero
}

// insetsFromSize: los bordes de la ventana a partir de su tamaño y el de la página, sin saber
// dónde está la página: Edge la pone abajo, a todo lo ancho, con el mismo borde a los lados y
// abajo (en pantalla normal y maximizada). Lo que sobra arriba es su franja de título.
func insetsFromSize(win rect, w, h int32) insets {
	side := (win.W() - w) / 2
	return insets{side, win.H() - h - side, win.W() - w - side, side}
}

type frameDriver interface {
	State() frameState
	Apply(on bool, title string) frameState
	Measure(m frameMetrics) frameState
	// Action: cerrar, minimizar, maximizar; arrastrar y redimensionar van por fases (inicio, mover, fin).
	Action(name, edge, phase string) (frameState, error)
}

var (
	errFrameAction = errors.New("Acción de ventana desconocida.")
	errFrameEdge   = errors.New("Borde desconocido.")
	errFramePhase  = errors.New("Fase desconocida.")
)

// edgeCodes: bordes válidos para cambiar el tamaño (y su código WMSZ_* de Windows).
var edgeCodes = map[string]uintptr{"w": 1, "e": 2, "n": 3, "nw": 4, "ne": 5, "s": 6, "sw": 7, "se": 8}

func newFrame() frameDriver {
	if os.Getenv("TRADUCTOR_MARCO") == "simulado" {
		return &simFrame{}
	}
	return newPlatformFrame()
}

// ---------- geometría (pura, se prueba en cualquier sistema) ----------

func insetsFor(win, content rect) insets {
	return insets{content.L - win.L, content.T - win.T, win.R - content.R, win.B - content.B}
}

func contentFromInsets(win rect, in insets) rect {
	return rect{win.L + in.L, win.T + in.T, win.R - in.R, win.B - in.B}
}

func dpiScale(dpi int) float64 {
	if dpi <= 0 {
		dpi = 96
	}
	return float64(dpi) / 96
}

// validInsets dice si una medida tiene sentido: franja de título de 16 a 140 px lógicos
// y bordes de 0 a 16. Si algo no cuadra, mejor dejar la ventana normal que recortarla mal.
func validInsets(in insets, dpi int) bool {
	s := dpiScale(dpi)
	in2 := func(v int32, lo, hi float64) bool { return float64(v) >= lo*s && float64(v) <= hi*s }
	return in2(in.T, 16, 140) && in2(in.L, 0, 16) && in2(in.R, 0, 16) && in2(in.B, 0, 16)
}

// frameRegion calcula la zona visible (relativa a la esquina de la ventana) y el radio de
// las esquinas: 12 px lógicos, o 0 si la ventana está maximizada.
func frameRegion(win, content rect, maximized bool, dpi int) (reg rect, radius int32, ok bool) {
	in := insetsFor(win, content)
	if !validInsets(in, dpi) {
		return rect{}, 0, false
	}
	s := dpiScale(dpi)
	reg = rect{in.L, in.T, win.W() - in.R, win.H() - in.B}
	if float64(reg.W()) < 240*s || float64(reg.H()) < 160*s {
		return rect{}, 0, false
	}
	if !maximized {
		radius = int32(math.Round(12 * s))
	}
	return reg, radius, true
}

// resizeRect calcula la ventana al arrastrar un borde dx, dy píxeles desde que empezó el
// arrastre, sin bajar del tamaño mínimo (el borde contrario no se mueve).
func resizeRect(r rect, dx, dy int32, edge string, minW, minH int32) rect {
	n := r
	if strings.Contains(edge, "w") {
		n.L = r.L + dx
	}
	if strings.Contains(edge, "e") {
		n.R = r.R + dx
	}
	if strings.Contains(edge, "n") {
		n.T = r.T + dy
	}
	if strings.Contains(edge, "s") {
		n.B = r.B + dy
	}
	if n.W() < minW {
		if strings.Contains(edge, "w") {
			n.L = n.R - minW
		} else {
			n.R = n.L + minW
		}
	}
	if n.H() < minH {
		if strings.Contains(edge, "n") {
			n.T = n.B - minH
		} else {
			n.B = n.T + minH
		}
	}
	return n
}

// restoreRect: al arrastrar una ventana maximizada, Windows la devuelve a su tamaño normal
// (w×h) debajo del puntero y agarrada por el mismo punto: la misma proporción a lo ancho de la
// página y la página a la misma altura. content es la página ahora; in, los bordes de la
// ventana en tamaño normal.
func restoreRect(content rect, cx, cy, w, h int32, in insets) rect {
	fx := 0.5
	if content.W() > 0 {
		fx = math.Max(0, math.Min(1, float64(cx-content.L)/float64(content.W())))
	}
	l := cx - in.L - int32(math.Round(fx*float64(w-in.L-in.R)))
	t := content.T - in.T
	return rect{l, t, l + w, t + h}
}

// fillRect: «maximizar» sin hueco arriba. Con la maximización de Windows, Edge deja su franja de
// título arriba de la pantalla y la región la convertía en una franja transparente. Aquí la
// ventana se pone para que la página quede justo sobre el área de trabajo (sin la barra de
// tareas): la franja de Edge y los bordes invisibles quedan por fuera. Si la barra de tareas se
// esconde sola (área de trabajo = monitor), se deja 1 px abajo para que pueda asomarse.
func fillRect(work, mon rect, in insets) rect {
	r := rect{work.L - in.L, work.T - in.T, work.R + in.R, work.B + in.B}
	if work == mon {
		r.B--
	}
	return r
}

// nearRect: el mismo rectángulo salvo por unos píxeles (Windows a veces redondea).
func nearRect(a, b rect, tol int32) bool {
	d := func(x, y int32) bool { return x-y <= tol && y-x <= tol }
	return d(a.L, b.L) && d(a.T, b.T) && d(a.R, b.R) && d(a.B, b.B)
}

// stillFilled: la ventana sigue «maximizada» por nosotros mientras su esquina siga donde la
// pusimos (el tamaño puede quedar más chico si Windows lo limita). Durante el primer segundo y
// medio no se revisa: los cambios de posición llegan a Edge en fila y un instante después.
func stillFilled(win, filled rect, since time.Duration) bool {
	if since < 1500*time.Millisecond {
		return true
	}
	return nearRect(rect{win.L, win.T, win.L, win.T}, rect{filled.L, filled.T, filled.L, filled.T}, 8)
}

// makeLParam empaca coordenadas de pantalla (que pueden ser negativas) como en MAKELPARAM.
func makeLParam(x, y int32) uintptr {
	return uintptr(uint32(uint16(int16(x))) | uint32(uint16(int16(y)))<<16)
}

// ---------- modo simulado: lo usan las pruebas para revisar la barra sin Windows ----------

type simFrame struct {
	mu       sync.Mutex
	on       bool
	max      bool
	acts     []string
	moves    int
	measured int
}

func (f *simFrame) state() frameState {
	return frameState{Soportado: true, Activo: f.on, Maximizada: f.on && f.max, Acciones: append([]string(nil), f.acts...), Movidas: f.moves, Medido: f.measured}
}

func (f *simFrame) State() frameState { f.mu.Lock(); defer f.mu.Unlock(); return f.state() }

func (f *simFrame) Apply(on bool, title string) frameState {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.on = on
	if on {
		f.acts = append(f.acts, "marco:si")
	} else {
		f.acts = append(f.acts, "marco:no")
	}
	return f.state()
}

func (f *simFrame) Measure(m frameMetrics) frameState {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.measured++
	return f.state()
}

func (f *simFrame) Action(name, edge, phase string) (frameState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch name {
	case "cerrar", "minimizar":
	case "maximizar":
		f.max = !f.max
	case "arrastrar", "redimensionar":
		if name == "redimensionar" {
			if _, ok := edgeCodes[edge]; !ok {
				return f.state(), errFrameEdge
			}
		}
		switch phase {
		case "inicio":
			f.moves = 0
			if name == "redimensionar" {
				name += ":" + edge
			} else {
				name += ":inicio"
				f.max = false // arrastrar una ventana maximizada la restaura
			}
		case "mover":
			f.moves++
			return f.state(), nil
		case "fin":
			name += ":fin"
		default:
			return f.state(), errFramePhase
		}
	default:
		return f.state(), errFrameAction
	}
	f.acts = append(f.acts, name)
	return f.state(), nil
}

// ---------- rutas ----------

func (a *app) frameGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.frame.State())
}

func (a *app) frameSet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Activo bool   `json:"activo"`
		Titulo string `json:"titulo"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
		jsonErr(w, http.StatusBadRequest, "json", "Petición inválida.")
		return
	}
	writeJSON(w, http.StatusOK, a.frame.Apply(in.Activo, in.Titulo))
}

func (a *app) frameMeasure(w http.ResponseWriter, r *http.Request) {
	var m frameMetrics
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&m); err != nil || m.W <= 0 || m.H <= 0 {
		jsonErr(w, http.StatusBadRequest, "json", "Medidas inválidas.")
		return
	}
	writeJSON(w, http.StatusOK, a.frame.Measure(m))
}

func (a *app) frameAction(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	st, err := a.frame.Action(r.PathValue("accion"), q.Get("borde"), q.Get("fase"))
	if err != nil {
		jsonErr(w, http.StatusBadRequest, "ventana", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}
