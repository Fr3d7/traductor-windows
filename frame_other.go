//go:build !windows

package main

// En Linux y macOS no se recorta la ventana: la barra redondeada es solo de Windows.
type noFrame struct{}

func newPlatformFrame() frameDriver { return noFrame{} }

func (noFrame) State() frameState {
	return frameState{Motivo: "La barra redondeada solo está disponible en Windows."}
}
func (f noFrame) Apply(bool, string) frameState                     { return f.State() }
func (f noFrame) Measure(frameMetrics) frameState                   { return f.State() }
func (f noFrame) Action(string, string, string) (frameState, error) { return f.State(), errFrameAction }
