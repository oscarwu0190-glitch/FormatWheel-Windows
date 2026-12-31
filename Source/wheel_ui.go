package main

// Present common conversion actions only; SHA-256 remains available to the core
// and command-line interface, but it is not a routine conversion-wheel item.
func visibleWheelActions(actions []Action) []Action {
	visible := make([]Action, 0, len(actions))
	for _, a := range actions {
		if a.ID != "sha" {
			visible = append(visible, a)
		}
	}
	return visible
}

// The visible input region is a true disc. The transparent corners cannot
// receive an Explorer drop or retain a manual wheel after an outside click.
func wheelClipInset(size int32) int32 { return (size * 4) / 100 }
func withinWheelDisc(size, x, y int32) bool {
	r := int64(size - 2*wheelClipInset(size))
	dx, dy := int64(2*x-size), int64(2*y-size)
	return dx*dx+dy*dy <= r*r
}
