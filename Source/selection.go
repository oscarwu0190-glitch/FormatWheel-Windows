package main

// Only an explicit click on the manual wheel can start a conversion. The
// Explorer release that delivered WM_DROPFILES is never treated as that click.
type selectionGate struct{ held bool }

func (g *selectionGate) reset() { g.held = false }
func (g *selectionGate) press() { g.held = true }
func (g *selectionGate) release() bool {
	accepted := g.held
	g.held = false
	return accepted
}
