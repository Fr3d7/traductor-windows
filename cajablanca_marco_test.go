package main

// Pruebas de CAJA BLANCA del marco redondeado: geometría pura, modo simulado y rutas.

import (
	"encoding/json"
	"image"
	"net/http"
	"testing"
	"time"
)

// Ventana típica de Edge a 100 %: bordes invisibles de 7 px y franja de título de 31 px.
var (
	winNormal     = rect{100, 50, 1414, 950}
	contentNormal = rect{107, 81, 1407, 943}
)

func TestCB_G035_RegionDejaVerSoloElContenido(t *testing.T) {
	reg, radius, ok := frameRegion(winNormal, contentNormal, false, 96)
	if !ok || reg != (rect{7, 31, 1307, 893}) || radius != 12 {
		t.Fatalf("región=%v radio=%d ok=%v", reg, radius, ok)
	}
	// maximizada: sin esquinas redondas
	if _, r, ok := frameRegion(rect{-8, -8, 1928, 1048}, rect{0, 21, 1920, 1040}, true, 96); !ok || r != 0 {
		t.Fatalf("maximizada: radio=%d ok=%v", r, ok)
	}
}

func TestCB_G036_RegionEscalaConLosPuntosPorPulgada(t *testing.T) {
	win := rect{0, 0, 1971, 1350}
	content := rect{11, 46, 1960, 1339} // 150 %: bordes de 11 px y franja de 46 px
	reg, radius, ok := frameRegion(win, content, false, 144)
	if !ok || radius != 18 || reg.T != 46 {
		t.Fatalf("región=%v radio=%d ok=%v", reg, radius, ok)
	}
}

func TestCB_G037_MedidasRarasNoRecortanLaVentana(t *testing.T) {
	casos := []rect{
		{100, 50, 1414, 950},  // contenido igual a la ventana: no hay franja que esconder
		{107, 300, 1407, 943}, // franja de 250 px: medida equivocada
		{140, 81, 1407, 943},  // borde izquierdo de 40 px
		{107, 81, 300, 200},   // ventana diminuta
	}
	for _, c := range casos {
		if _, _, ok := frameRegion(winNormal, c, false, 96); ok {
			t.Fatalf("debió rechazar %v", c)
		}
	}
}

func TestCB_G038_InsetsIdaYVuelta(t *testing.T) {
	in := insetsFor(winNormal, contentNormal)
	if in != (insets{7, 31, 7, 7}) || !validInsets(in, 96) {
		t.Fatalf("insets=%v", in)
	}
	otra := rect{0, 0, 900, 700}
	if got := contentFromInsets(otra, in); got != (rect{7, 31, 893, 693}) {
		t.Fatalf("contenido=%v", got)
	}
}

func TestCB_G039_MakeLParamComoWindows(t *testing.T) {
	if got := makeLParam(10, 20); got != 0x0014000A {
		t.Fatalf("lparam=%#x", got)
	}
	if got := makeLParam(-5, 3); got != 0x0003FFFB { // monitor a la izquierda del principal
		t.Fatalf("lparam negativo=%#x", got)
	}
	if len(edgeCodes) != 8 || edgeCodes["se"] != 8 || edgeCodes["w"] != 1 {
		t.Fatal("códigos de borde de Windows incorrectos")
	}
}

func TestCB_G040_MarcoSimuladoRegistraLasAcciones(t *testing.T) {
	f := &simFrame{}
	if st := f.Apply(true, "Traductor · abc123"); !st.Activo || !st.Soportado {
		t.Fatalf("estado=%+v", st)
	}
	f.Action("maximizar", "", "")
	if st := f.State(); !st.Maximizada {
		t.Fatal("no quedó maximizada")
	}
	if _, err := f.Action("redimensionar", "xx", "inicio"); err != errFrameEdge {
		t.Fatalf("err=%v", err)
	}
	if _, err := f.Action("volar", "", ""); err != errFrameAction {
		t.Fatalf("err=%v", err)
	}
	if _, err := f.Action("arrastrar", "", "volando"); err != errFramePhase {
		t.Fatalf("err=%v", err)
	}
	f.Action("redimensionar", "se", "inicio")
	f.Action("redimensionar", "se", "mover")
	f.Action("redimensionar", "se", "fin")
	f.Apply(false, "")
	want := []string{"marco:si", "maximizar", "redimensionar:se", "redimensionar:fin", "marco:no"}
	got := f.State().Acciones
	if len(got) != len(want) {
		t.Fatalf("acciones=%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("acciones=%v", got)
		}
	}
	if f.State().Maximizada {
		t.Fatal("sin marco no puede decir que está maximizada")
	}
}

func TestCB_G041_RutasDeLaVentana(t *testing.T) {
	t.Setenv("TRADUCTOR_MARCO", "simulado")
	_, h := nuevaApp(t)
	tok := map[string]string{"X-Token": "tok123", "Content-Type": "application/json"}
	w := pedir(h, "POST", "/api/ventana/marco", `{"activo":true,"titulo":"Traductor · zz9"}`, tok)
	var st frameState
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &st) != nil || !st.Activo {
		t.Fatalf("marco: %d %s", w.Code, w.Body.String())
	}
	if w := pedir(h, "POST", "/api/ventana/accion/redimensionar?borde=ne&fase=inicio", "{}", tok); w.Code != http.StatusOK {
		t.Fatalf("redimensionar: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/ventana/accion/arrastrar?fase=saltar", "{}", tok); w.Code != http.StatusBadRequest {
		t.Fatalf("fase desconocida: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/ventana/accion/volar", "{}", tok); w.Code != http.StatusBadRequest {
		t.Fatalf("acción desconocida: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/ventana/medidas", `{"x":1,"y":2,"w":0,"h":0}`, tok); w.Code != http.StatusBadRequest {
		t.Fatalf("medidas vacías: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/ventana/marco", `{"activo":true}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("sin token: %d", w.Code)
	}
	if w := pedir(h, "POST", "/api/ventana/marco", `{"activo":true}`, map[string]string{"X-Token": "tok123", "Origin": "https://otro.sitio"}); w.Code != http.StatusForbidden {
		t.Fatalf("otro origen: %d", w.Code)
	}
	w = pedir(h, "GET", "/api/ventana", "", tok)
	if json.Unmarshal(w.Body.Bytes(), &st) != nil || len(st.Acciones) != 2 || st.Acciones[1] != "redimensionar:ne" {
		t.Fatalf("estado: %s", w.Body.String())
	}
}

func TestCB_G042_SinWindowsNoHayMarco(t *testing.T) {
	t.Setenv("TRADUCTOR_MARCO", "")
	f := newFrame()
	if _, ok := f.(*simFrame); ok {
		t.Fatal("sin la variable no debe simular")
	}
	if platformName != "windows" {
		if st := f.Apply(true, "Traductor · x"); st.Activo || st.Soportado || st.Motivo == "" {
			t.Fatalf("estado=%+v", st)
		}
	}
}

func TestCB_G043_RedimensionarRespetaElTamanoMinimo(t *testing.T) {
	r := rect{100, 100, 1100, 800}
	if got := resizeRect(r, 50, 40, "se", 600, 460); got != (rect{100, 100, 1150, 840}) {
		t.Fatalf("esquina inferior derecha: %v", got)
	}
	if got := resizeRect(r, -30, 0, "w", 600, 460); got != (rect{70, 100, 1100, 800}) {
		t.Fatalf("borde izquierdo: %v", got)
	}
	// achicar de más por arriba a la izquierda: se queda en el mínimo y el borde contrario no se mueve
	if got := resizeRect(r, 900, 900, "nw", 600, 460); got != (rect{500, 340, 1100, 800}) {
		t.Fatalf("mínimo desde nw: %v", got)
	}
	if got := resizeRect(r, -900, -900, "se", 600, 460); got != (rect{100, 100, 700, 560}) {
		t.Fatalf("mínimo desde se: %v", got)
	}
	if got := resizeRect(r, 25, 25, "n", 600, 460); got.L != 100 || got.R != 1100 || got.T != 125 {
		t.Fatalf("borde de arriba: %v", got)
	}
}

func TestCB_G044_ArrastreSimuladoCuentaLosPasos(t *testing.T) {
	f := &simFrame{}
	f.Apply(true, "Traductor · drag01")
	f.Action("arrastrar", "", "inicio")
	for i := 0; i < 5; i++ {
		f.Action("arrastrar", "", "mover")
	}
	st, _ := f.Action("arrastrar", "", "fin")
	if st.Movidas != 5 || st.Acciones[len(st.Acciones)-2] != "arrastrar:inicio" || st.Acciones[len(st.Acciones)-1] != "arrastrar:fin" {
		t.Fatalf("estado=%+v", st)
	}
}

func TestCB_G045_RestaurarAlArrastrarAgarraElMismoPunto(t *testing.T) {
	page := rect{0, 0, 1920, 1040} // página de una ventana maximizada en 1920×1080
	in := insets{7, 31, 7, 7}
	r := restoreRect(page, 960, 20, 1374, 900, in)
	if r != (rect{273, -31, 1647, 869}) {
		t.Fatalf("al centro: %v", r)
	}
	// agarrada cerca del borde derecho: el puntero sigue dentro de la página restaurada
	r = restoreRect(page, 1900, 20, 1374, 900, in)
	if l, rr := r.L+in.L, r.R-in.R; 1900 <= l || 1900 >= rr || r.W() != 1374 || r.H() != 900 {
		t.Fatalf("a la derecha: %v", r)
	}
	// la página queda a la misma altura: el puntero sigue sobre la barra de título
	if got := restoreRect(rect{0, 40, 1920, 1080}, 10, 60, 1000, 700, in); got.T+in.T != 40 {
		t.Fatalf("arriba: %v", got)
	}
}

func TestCB_G046_ArrastrarUnaVentanaMaximizadaLaRestaura(t *testing.T) {
	f := &simFrame{}
	f.Apply(true, "Traductor · drag02")
	f.Action("maximizar", "", "")
	st, _ := f.Action("arrastrar", "", "inicio")
	if st.Maximizada {
		t.Fatalf("sigue maximizada: %+v", st)
	}
}

func TestCB_G047_CopiaDelFondoVaciaONo(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 40))
	if !blankImage(img) {
		t.Fatal("una copia negra debe contar como vacía")
	}
	if !blankImage(image.NewRGBA(image.Rect(0, 0, 0, 0))) {
		t.Fatal("una copia sin tamaño debe contar como vacía")
	}
	for i := 0; i < len(img.Pix); i += 4 { // un fondo de un solo color sí es un fondo
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 20, 90, 160, 255
	}
	if blankImage(img) {
		t.Fatal("un fondo azul no está vacío")
	}
	dark := image.NewRGBA(image.Rect(0, 0, 64, 40)) // casi todo negro con una zona clara
	for y := 10; y < 20; y++ {
		for x := 10; x < 30; x++ {
			i := dark.PixOffset(x, y)
			dark.Pix[i], dark.Pix[i+1], dark.Pix[i+2] = 200, 200, 200
		}
	}
	if blankImage(dark) {
		t.Fatal("un fondo oscuro con algo claro no está vacío")
	}
}

func TestCB_G053_BordesSoloConElTamanoDeLaPagina(t *testing.T) {
	// Edge normal a 100 %: bordes invisibles de 7 px y franja de 31 px (como winNormal/contentNormal)
	if in := insetsFromSize(winNormal, contentNormal.W(), contentNormal.H()); in != (insets{7, 31, 7, 7}) || !validInsets(in, 96) {
		t.Fatalf("normal: %+v", in)
	}
	// maximizada en 1366×728: la ventana se sale 7 px por cada lado y la franja visible es de 24 px
	max := rect{-7, -7, 1373, 735}
	in := insetsFromSize(max, 1366, 704)
	if in != (insets{7, 31, 7, 7}) || contentFromInsets(max, in) != (rect{0, 24, 1366, 728}) {
		t.Fatalf("maximizada: %+v → %v", in, contentFromInsets(max, in))
	}
	// un tamaño que no cuadra (la página todavía no se ajustó) no pasa la revisión
	if validInsets(insetsFromSize(max, 1300, 869), 96) {
		t.Fatal("medidas viejas no deben aceptarse")
	}
}

func TestCB_G057_MaximizarPoneLaPaginaSobreTodaElAreaDeTrabajo(t *testing.T) {
	// 1920×1080 con la barra de tareas abajo (48 px): la página queda justo sobre los 1920×1032
	// de arriba; la franja de Edge (31 px) y los bordes invisibles (7 px) quedan por fuera.
	mon, work, in := rect{0, 0, 1920, 1080}, rect{0, 0, 1920, 1032}, insets{7, 31, 7, 7}
	r := fillRect(work, mon, in)
	if r != (rect{-7, -31, 1927, 1039}) || contentFromInsets(r, in) != work {
		t.Fatalf("barra de tareas abajo: %v → %v", r, contentFromInsets(r, in))
	}
	// segunda pantalla a la derecha, con la barra de tareas arriba y escala de 150 %
	mon2, work2, in2 := rect{1920, 0, 4480, 1440}, rect{1920, 72, 4480, 1440}, insets{11, 47, 11, 11}
	if c := contentFromInsets(fillRect(work2, mon2, in2), in2); c != work2 {
		t.Fatalf("otra pantalla: %v", c)
	}
	// barra de tareas que se esconde sola: se deja 1 px abajo para que pueda asomarse
	if c := contentFromInsets(fillRect(mon, mon, in), in); c != (rect{0, 0, 1920, 1079}) {
		t.Fatalf("barra que se esconde: %v", c)
	}
}

func TestCB_G058_SigueMaximizadaMientrasNadieLaMueva(t *testing.T) {
	filled := rect{-7, -31, 1927, 1039}
	if !nearRect(filled, rect{-6, -31, 1928, 1038}, 2) || nearRect(filled, rect{-7, -20, 1927, 1039}, 2) {
		t.Fatal("nearRect")
	}
	if !stillFilled(filled, filled, 3*time.Second) {
		t.Fatal("en su lugar sigue maximizada")
	}
	if !stillFilled(rect{-7, -31, 1913, 1080}, filled, 3*time.Second) || !stillFilled(rect{-4, -28, 1930, 1042}, filled, 3*time.Second) {
		t.Fatal("si Windows le recorta el tamaño o la corre unos píxeles, sigue maximizada")
	}
	if stillFilled(rect{-7, 0, 953, 1032}, filled, 3*time.Second) { // Win + ← la acomodó a la izquierda
		t.Fatal("acomodada a un lado ya no está maximizada")
	}
	if !stillFilled(rect{300, 200, 1300, 900}, filled, 200*time.Millisecond) {
		t.Fatal("un instante después de pedirlo, el cambio todavía no llega")
	}
	if stillFilled(rect{953, -31, 1927, 1039}, filled, 3*time.Second) { // Win + → la mandó a la derecha
		t.Fatal("si alguien la movió, ya no está maximizada")
	}
}
