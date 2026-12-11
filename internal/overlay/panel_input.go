package overlay

// PanelDismissal only carries a cursor position for an actual reward click.
type PanelDismissal struct {
	Left bool
	X, Y int
}

func dismissesPanel(key uint32) bool {
	switch key {
	case 0x1b, 'W', 'A', 'S', 'D', 0x25, 0x26, 0x27, 0x28: // Escape, movement and arrows
		return true
	}
	return false
}
