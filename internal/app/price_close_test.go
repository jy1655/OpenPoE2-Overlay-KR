package app

import (
	"testing"

	"poe2filter/internal/overlay"
)

func TestPriceCloseEvents(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		closes priceEvent
	}{
		{overlay.CloseOnClick, priceBlur}, {overlay.CloseOnMovement, priceMovement}, {overlay.CloseManually, priceShortcut},
	} {
		for _, event := range []priceEvent{priceBlur, priceMovement, priceShortcut} {
			if shouldClosePrice(tc.mode, event) != (event == tc.closes) {
				t.Errorf("%s event %d", tc.mode, event)
			}
		}
	}
}

func TestPriceWindowLeavesTheFocusToTheGame(t *testing.T) {
	for _, tc := range []struct {
		closeMode, snapMode string
		inGame, quiet       bool
	}{
		{overlay.CloseOnClick, "", true, true},
		{overlay.CloseOnClick, "hide", true, true},
		{overlay.CloseOnClick, "", false, false},  // opened from our own windows
		{overlay.CloseOnClick, "ai", true, false}, // the question is typed in it
		{overlay.CloseOnMovement, "", true, false},
		{overlay.CloseManually, "", true, false},
	} {
		if got := opensQuietly(tc.closeMode, tc.snapMode, tc.inGame); got != tc.quiet {
			t.Errorf("%+v: quiet %t", tc, got)
		}
	}
}
