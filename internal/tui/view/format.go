package view

import (
	"fmt"
	"strings"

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

// clockStyle emphasises the running clock and warns on a low one.
func clockStyle(a theme.Appearance, ms int64, untimed, active bool) string {
	text := FormatClock(ms, untimed, a.ASCIIOnly())
	switch {
	case !untimed && ms <= 0:
		return a.Chrome.DangerStyle().Render(text)
	case !untimed && ms < 10000:
		return a.Chrome.DangerStyle().Render(text)
	case active:
		return a.Chrome.InkStyle().Bold(true).Render(text)
	default:
		return a.Chrome.DimStyle().Render(text)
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

// capturedTray renders one side's captured men as a run of glyphs, heaviest
// first so the tray reads as material rather than as history.
func capturedTray(a theme.Appearance, pieces []Piece) string {
	if len(pieces) == 0 {
		return ""
	}
	order := []PieceType{Queen, Rook, Bishop, Knight, Pawn}
	var b strings.Builder
	for _, want := range order {
		for _, p := range pieces {
			if p.IsEmpty() || p.Type() != want {
				continue
			}
			white := p.Color() == White
			b.WriteString(a.BoardFgBg(a.PieceColor(white), trayGround(a, white)).Render(a.Piece(int(p.Type()), white)))
		}
	}
	return b.String()
}

// trayGround is the background a captured piece sits on. A piece is drawn in
// its own colour, which is only legible against a square of the other tone: an
// espresso pawn on a dark panel, or an ivory one on a light panel, vanishes.
// So a captured white piece sits on a dark square's colour and a captured
// black piece on a light one's, whatever the chrome behind the tray is.
func trayGround(a theme.Appearance, white bool) theme.Color {
	switch {
	case white && a.Board.DarkSquare != "":
		return a.Board.DarkSquare
	case !white && a.Board.LightSquare != "":
		return a.Board.LightSquare
	}
	return a.Chrome.Panel
}

// presence marks whether a player's session is attached. It matters more here
// than in a single-player game: from phase3/02 an empty seat is a real state
// a spectator and an opponent both need to see.
func presence(a theme.Appearance, connected bool) string {
	if connected {
		return a.Chrome.GoodStyle().Render(a.Chrome.Glyph("on"))
	}
	return a.Chrome.DimStyle().Render(a.Chrome.Glyph("off"))
}
