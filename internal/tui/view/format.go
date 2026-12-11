package view

import (
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// FormatClock renders a remaining-time reading.
//
//	>= 1 h    1:04:58
//	>= 10 s   04:58
//	<  10 s   0:09.4     tenths appear, and the caller renders it in Danger
//	   0      0:00
//	untimed   —:—        (--:-- in ASCII themes)
//
// Values are truncated, never rounded: a clock that shows 0:01 when 5 ms
// remain has lied to the player about whether they can still move.
//
// Tenths below ten seconds are why phase2/05 raises the render tick to 10 Hz
// while any clock is under a minute — this function is happy to be called at
// any rate, and nothing here assumes a 1 Hz redraw.
func FormatClock(ms int64, untimed, asciiOnly bool) string {
	if untimed {
		if asciiOnly {
			return "--:--"
		}
		return "—:—"
	}
	if ms <= 0 {
		return "0:00"
	}

	totalSec := ms / 1000
	switch {
	case totalSec >= 3600:
		return fmt.Sprintf("%d:%02d:%02d", totalSec/3600, (totalSec%3600)/60, totalSec%60)
	case ms >= 10000:
		return fmt.Sprintf("%02d:%02d", totalSec/60, totalSec%60)
	default:
		return fmt.Sprintf("0:%02d.%d", totalSec, (ms%1000)/100)
	}
}

// FormatRecord renders a win/loss/draw tally.
func FormatRecord(r RecordLine) string {
	return fmt.Sprintf("%dW · %dL · %dD", r.Wins, r.Losses, r.Draws)
}

func formatRecord(a theme.Appearance, r RecordLine) string {
	if a.ASCIIOnly() {
		return fmt.Sprintf("%dW / %dL / %dD", r.Wins, r.Losses, r.Draws)
	}
	return FormatRecord(r)
}

// sep is the theme-appropriate inline separator between fields on one row.
func sep(a theme.Appearance) string {
	if a.ASCIIOnly() {
		return " | "
	}
	return " · "
}
