package view

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The sizes the Profile page is judged at.
var profileSizes = []struct{ w, h int }{{80, 24}, {100, 30}, {120, 32}, {200, 60}}

// profileIDs is every id on the page, in the order the keyboard walks them.
func profileIDs(v ProfileView) []focus.ID {
	var ids []focus.ID
	for _, group := range [][]AppearanceChoice{v.Boards, v.Pieces} {
		for _, c := range group {
			ids = append(ids, c.ID)
		}
	}
	ids = append(ids, v.Labels.ID)
	for _, c := range v.Sizes {
		ids = append(ids, c.ID)
	}
	return append(ids, v.Plain.ID)
}

// boxExtent is where the registry says id is: the bounding rectangle of every
// cell that resolves to it, and how many cells that is.
func boxExtent(reg *hitbox.Registry, id focus.ID, w, h int) (r canvas.Rect, cells int) {
	x0, y0, x1, y1 := w, h, -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if b, ok := reg.At(x, y); ok && b.ID == string(id) {
				cells++
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			}
		}
	}
	if cells == 0 {
		return canvas.Rect{}, 0
	}
	return canvas.Rect{X: x0, Y: y0, W: x1 - x0 + 1, H: y1 - y0 + 1}, cells
}

func renderProfile(v ProfileView, a theme.Appearance, w, h int) (string, *hitbox.Registry) {
	reg := hitbox.New()
	return RenderProfile(v, a, w, h, reg), reg
}

// TestProfileIsCompleteAtEverySize: nothing on the page is clipped at 80x24,
// 100x30, 120x32 or 200x60, in colour and in plain mode. Every group, every
// choice, both switches and the facts are on screen, and every choice has a box.
func TestProfileIsCompleteAtEverySize(t *testing.T) {
	v := profileFixture()
	for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance(), testAppearance("slate", "letters", true)} {
		for _, sz := range profileSizes {
			t.Run(fmt.Sprintf("%s/%dx%d", appName(a), sz.w, sz.h), func(t *testing.T) {
				out, reg := renderProfile(v, a, sz.w, sz.h)
				assertMaxWidth(t, out, sz.w)
				assertRowCount(t, out, sz.h)
				text := ansi.Strip(out)

				wants := []string{
					"IRON BISHOP #7fq3", "Nov 2026", "RECORD",
					"BOARD", "PIECES", "BOARD SIZE", "ACCESSIBILITY",
					"WALNUT", "TOURNAMENT", "SLATE", "PIXEL", "FIGURINE", "LETTERS",
					"AUTO", "COMPACT", "STANDARD", "LARGE",
					"Labels", "Plain ASCII, no colour", "showing",
					"12", "8", "3", // the record, as digits or as words
					"23", "3+2 blitz", "31 moves", // the facts
				}
				if a.Plain() {
					wants = append(wants, "[ ]")
				}
				for _, want := range wants {
					if !strings.Contains(text, want) && !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
						// Big digits are pixels, not text: the record is checked on its own below.
						if want == "12" || want == "8" || want == "3" {
							continue
						}
						t.Errorf("%q is missing:\n%s", want, text)
					}
				}
				for _, id := range profileIDs(v) {
					r, cells := boxExtent(reg, id, sz.w, sz.h)
					if cells == 0 {
						t.Errorf("%s has no hitbox", id)
						continue
					}
					if cells != r.W*r.H {
						t.Errorf("%s's hitbox is not a full rectangle: %d cells in %+v", id, cells, r)
					}
					if r.X < 0 || r.Y < shellTopRows || r.X+r.W > sz.w || r.Y+r.H > sz.h-shellFootRows {
						t.Errorf("%s's hitbox %+v is outside the page", id, r)
					}
				}
			})
		}
	}
}

// TestProfileHitboxesAreExactlyTheDrawnRectangles: the box of a card is its
// border rectangle and the gutter between two cards is not clickable; a chip's
// box is its own cells and covers its text.
func TestProfileHitboxesAreExactlyTheDrawnRectangles(t *testing.T) {
	v := profileFixture()
	for _, sz := range profileSizes {
		out, reg := renderProfile(v, defaultAppearance(), sz.w, sz.h)
		cv := canvastest.FromANSI(out, sz.w, sz.h)
		roomy := sz.w >= profileTwoColCW && sz.h >= shellTopRows+shellFootRows+profileRoomyRows

		for _, c := range append(append([]AppearanceChoice{}, v.Boards...), v.Pieces...) {
			r, _ := boxExtent(reg, c.ID, sz.w, sz.h)
			if roomy {
				// A card: its corners are the border's.
				for _, p := range []struct {
					x, y int
					want string
				}{{r.X, r.Y, "┌"}, {r.X + r.W - 1, r.Y, "┐"}, {r.X, r.Y + r.H - 1, "└"}, {r.X + r.W - 1, r.Y + r.H - 1, "┘"}} {
					if got := cv.At(p.x, p.y).Glyph; got != p.want {
						t.Errorf("%dx%d %s: the corner of its box (%d,%d) is %q, want the card's %q", sz.w, sz.h, c.ID, p.x, p.y, got, p.want)
					}
				}
				// The cell beside the card, in the gutter, belongs to no one.
				if b, ok := reg.At(r.X+r.W, r.Y+r.H/2); ok && b.ID == string(c.ID) {
					t.Errorf("%dx%d %s: the gutter beside the card is clickable", sz.w, sz.h, c.ID)
				}
			} else {
				// A chip: its name is inside its box.
				name := strings.ToUpper(c.Name)
				var row strings.Builder
				for x := r.X; x < r.X+r.W; x++ {
					row.WriteString(cv.At(x, r.Y).Glyph)
				}
				if !strings.Contains(row.String(), name) {
					t.Errorf("%dx%d %s: the box covers %q, not the name %s", sz.w, sz.h, c.ID, row.String(), name)
				}
			}
		}
		// Nothing outside the choices answers to a profile id.
		for y := 0; y < sz.h; y++ {
			for x := 0; x < sz.w; x++ {
				b, ok := reg.At(x, y)
				if !ok {
					continue
				}
				if !strings.HasPrefix(b.ID, "profile.") && !strings.HasPrefix(b.ID, "tabs.") {
					t.Errorf("%dx%d: (%d,%d) answers to %q", sz.w, sz.h, x, y, b.ID)
				}
			}
		}
	}
}

// TestProfileLayoutIsRoomyOnlyWhereThereIsRoom: two columns of cards at 100x30
// and up, one column of chips at the 80x24 floor and in plain mode (which has no
// colour to preview with).
func TestProfileLayoutIsRoomyOnlyWhereThereIsRoom(t *testing.T) {
	v := profileFixture()
	for _, tc := range []struct {
		w, h  int
		plain bool
		roomy bool
	}{
		{80, 24, false, false}, {99, 40, false, false}, {120, 22, false, false},
		{100, 30, false, true}, {120, 32, false, true}, {200, 60, false, true},
		{120, 32, true, false}, {200, 60, true, false},
	} {
		sr := layoutShell(tc.w, tc.h)
		if got := layoutProfile(sr, v, tc.plain).Roomy; got != tc.roomy {
			t.Errorf("%dx%d plain=%v: roomy = %v, want %v", tc.w, tc.h, tc.plain, got, tc.roomy)
		}
	}
}

// TestProfilePartsDoNotOverlap: no two rectangles of the page overlap, at any
// size the page can be drawn at.
func TestProfilePartsDoNotOverlap(t *testing.T) {
	v := profileFixture()
	for w := MinWidth; w <= 210; w += 7 {
		for h := MinHeight; h <= 64; h += 3 {
			for _, plain := range []bool{false, true} {
				sr := layoutShell(w, h)
				l := layoutProfile(sr, v, plain)
				named := map[string]canvas.Rect{
					"handle": l.Handle, "record": l.Record, "stats": l.Stats,
					"board label": l.BoardLabel, "pieces label": l.PiecesLabel, "size label": l.SizeLabel,
					"access label": l.AccessLabel, "labels": l.Labels, "plain": l.Plain,
				}
				if l.Roomy {
					named["since"], named["record label"], named["record words"] = l.Since, l.RecordLabel, l.RecordL
				}
				for i, r := range l.Boards {
					named[fmt.Sprintf("board %d", i)] = r
				}
				for i, r := range l.Pieces {
					named[fmt.Sprintf("pieces %d", i)] = r
				}
				for i, r := range l.Sizes {
					named[fmt.Sprintf("size %d", i)] = r
				}
				page := sr.Page
				for n, r := range named {
					if r.Empty() {
						t.Fatalf("%dx%d plain=%v: %s is empty", w, h, plain, n)
					}
					if r.X < page.X || r.Y < page.Y || r.X+r.W > page.X+page.W || r.Y+r.H > page.Y+page.H {
						t.Fatalf("%dx%d plain=%v: %s %+v is outside the page %+v", w, h, plain, n, r, page)
					}
				}
				for n, r := range named {
					for m, q := range named {
						if n >= m {
							continue
						}
						if r.X < q.X+q.W && q.X < r.X+r.W && r.Y < q.Y+q.H && q.Y < r.Y+r.H {
							t.Fatalf("%dx%d plain=%v: %s %+v overlaps %s %+v", w, h, plain, n, r, m, q)
						}
					}
				}
			}
		}
	}
}

// TestFocusIsNotChoiceOnProfile: a card that is chosen and one that has focus
// are different cards, and each reads differently from the plain ones with the
// colour stripped — the marker for focus, the tick for choice.
func TestFocusIsNotChoiceOnProfile(t *testing.T) {
	for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance()} {
		for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
			v := profileFixture()
			// Walnut is chosen; focus is on Slate.
			v.Shell.Focus = focus.State{Region: "profile.board", Item: "profile.board.slate"}
			text := ansi.Strip(RenderProfile(v, a, sz.w, sz.h))
			marker, tick := a.Look.Glyph("arrow"), a.Look.Glyph("check")

			rowOf := func(name string) string {
				for _, line := range strings.Split(text, "\n") {
					if strings.Contains(line, name) {
						return line
					}
				}
				t.Fatalf("%s: no row names %s", appName(a), name)
				return ""
			}
			walnut, slate := rowOf("WALNUT"), rowOf("SLATE")
			if !strings.Contains(walnut, tick) || strings.Contains(walnut, marker+" WALNUT") {
				t.Errorf("%s %dx%d: the chosen board should carry the tick and not the marker: %q", appName(a), sz.w, sz.h, walnut)
			}
			if !strings.Contains(slate, marker) || strings.Contains(slate, "SLATE "+tick) {
				t.Errorf("%s %dx%d: the focused board should carry the marker and not the tick: %q", appName(a), sz.w, sz.h, slate)
			}
			// The same choice focused and chosen shows both.
			v.Shell.Focus = focus.State{Region: "profile.board", Item: "profile.board.walnut"}
			both := ansi.Strip(RenderProfile(v, a, sz.w, sz.h))
			var row string
			for _, line := range strings.Split(both, "\n") {
				if strings.Contains(line, "WALNUT") {
					row = line
				}
			}
			i, j, k := strings.Index(row, marker), strings.Index(row, "WALNUT"), strings.Index(row, tick)
			if i < 0 || k < 0 || i >= j || j >= k {
				t.Errorf("%s %dx%d: a board both focused and chosen should read marker, name, tick: %q", appName(a), sz.w, sz.h, row)
			}
		}
	}
}

// TestProfileFocusFillsOnlyTheFocusedControl: without colour none of the lift
// shows, and with it exactly one card or chip has the lifted fill.
func TestProfileFocusMovesWithTheFocusedId(t *testing.T) {
	v := profileFixture()
	a := defaultAppearance()
	for _, id := range profileIDs(v) {
		v.Shell.Focus = focus.State{Item: id}
		for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
			out, reg := renderProfile(v, a, sz.w, sz.h)
			cv := canvastest.FromANSI(out, sz.w, sz.h)
			r, _ := boxExtent(reg, id, sz.w, sz.h)
			lift := 0
			inside := 0
			for y := shellTopRows; y < sz.h-shellFootRows; y++ {
				for x := 0; x < sz.w; x++ {
					if cv.At(x, y).Bg == a.Look.Lift {
						lift++
						if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
							inside++
						}
					}
				}
			}
			if lift == 0 || inside == 0 {
				t.Errorf("%dx%d: focusing %s lifts nothing (%d lifted, %d inside its box)", sz.w, sz.h, id, lift, inside)
			}
			if lift != inside {
				t.Errorf("%dx%d: focusing %s lifts %d cells outside its box", sz.w, sz.h, id, lift-inside)
			}
		}
	}
}

// TestProfilePreviewsAreThePalettesOwnSquares: each board card shows the squares
// of the palette it names, drawn by the board's own painter — not a swatch that
// merely resembles them — in the piece style the player has.
func TestProfilePreviewsAreThePalettesOwnSquares(t *testing.T) {
	v := profileFixture()
	for _, style := range []string{"pixel", "figurine", "letters"} {
		a := testAppearance("walnut", style, true)
		for _, sz := range []struct{ w, h int }{{100, 30}, {120, 32}, {80, 24}} {
			out, reg := renderProfile(v, a, sz.w, sz.h)
			cv := canvastest.FromANSI(out, sz.w, sz.h)
			for _, c := range v.Boards {
				pal, _ := theme.PaletteByName(c.Name)
				r, _ := boxExtent(reg, c.ID, sz.w, sz.h)
				var light, dark, white, black int
				for y := r.Y; y < r.Y+r.H; y++ {
					for x := r.X; x < r.X+r.W; x++ {
						cell := cv.At(x, y)
						switch cell.Bg {
						case pal.LightSquare:
							light++
						case pal.DarkSquare:
							dark++
						}
						if cell.Fg == pal.LightPiece && cell.Glyph != " " {
							white++
						}
						if cell.Fg == pal.DarkPiece && cell.Glyph != " " {
							black++
						}
					}
				}
				if light == 0 || dark == 0 {
					t.Errorf("%s %dx%d %s: %d light and %d dark square cells, want both of %s's", style, sz.w, sz.h, c.Name, light, dark, c.Name)
				}
				if white == 0 || black == 0 {
					t.Errorf("%s %dx%d %s: no white or no black man (%d, %d) in the preview", style, sz.w, sz.h, c.Name, white, black)
				}
				for _, other := range theme.Palettes() {
					if other.Name == c.Name {
						continue
					}
					for y := r.Y; y < r.Y+r.H; y++ {
						for x := r.X; x < r.X+r.W; x++ {
							if cv.At(x, y).Bg == other.LightSquare || cv.At(x, y).Bg == other.DarkSquare {
								t.Fatalf("%s %dx%d %s: a %s square in its preview", style, sz.w, sz.h, c.Name, other.Name)
							}
						}
					}
				}
			}
		}
	}
}

// TestProfilePieceCardsShowTheirOwnStyle: each piece card draws its style in the
// player's board, so the figurine card is visibly smaller than the pixel one.
func TestProfilePieceCardsShowTheirOwnStyle(t *testing.T) {
	v := profileFixture()
	a := testAppearance("tournament", "pixel", true)
	out, reg := renderProfile(v, a, 120, 32)
	cv := canvastest.FromANSI(out, 120, 32)

	count := func(id focus.ID, match func(canvas.Cell) bool) int {
		r, _ := boxExtent(reg, id, 120, 32)
		n := 0
		for y := r.Y + 1; y < r.Y+r.H-1; y++ {
			for x := r.X + 1; x < r.X+r.W-1; x++ {
				if match(cv.At(x, y)) {
					n++
				}
			}
		}
		return n
	}
	quadrant := func(c canvas.Cell) bool {
		return strings.ContainsAny(c.Glyph, "▘▝▖▗▌▐▀▄▚▞▛▜▙▟█")
	}
	figurine := func(c canvas.Cell) bool { return strings.ContainsAny(c.Glyph, "♚♛♜♝♞♟") }
	letter := func(c canvas.Cell) bool { return c.Attr&canvas.Bold != 0 && strings.ContainsAny(c.Glyph, "KNP") }

	if n := count("profile.pieces.pixel", quadrant); n < 20 {
		t.Errorf("the Pixel card has %d sprite cells, want the pieces drawn", n)
	}
	if n := count("profile.pieces.figurine", figurine); n != 3 {
		t.Errorf("the Figurine card has %d figurines, want 3", n)
	}
	if n := count("profile.pieces.figurine", quadrant); n != 0 {
		t.Errorf("the Figurine card has %d sprite cells", n)
	}
	if n := count("profile.pieces.letters", letter); n != 3 {
		t.Errorf("the Letters card has %d bold letters, want K, N and P", n)
	}
	// And in the palette the player has, not Walnut.
	r, _ := boxExtent(reg, "profile.pieces.pixel", 120, 32)
	pal := a.Board
	found := false
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			found = found || cv.At(x, y).Bg == pal.LightSquare
		}
	}
	if !found {
		t.Error("the piece cards are not drawn on the player's board")
	}
}

// TestProfileFollowsTheLabelsChoiceInThePixelPreview: with labels off the pixel
// card carries no SAN letters.
func TestProfileFollowsTheLabelsChoiceInThePixelPreview(t *testing.T) {
	v := profileFixture()
	for _, labels := range []bool{true, false} {
		a := testAppearance("walnut", "pixel", labels)
		v.Labels.On = labels
		out, reg := renderProfile(v, a, 120, 32)
		cv := canvastest.FromANSI(out, 120, 32)
		r, _ := boxExtent(reg, "profile.pieces.pixel", 120, 32)
		letters := 0
		for y := r.Y + 1; y < r.Y+r.H-1; y++ {
			for x := r.X + 1; x < r.X+r.W-1; x++ {
				if c := cv.At(x, y); c.Attr&canvas.Bold != 0 && strings.ContainsAny(c.Glyph, "KN") {
					letters++
				}
			}
		}
		if labels && letters != 2 || !labels && letters != 0 {
			t.Errorf("labels=%v: the pixel card has %d letters, want %d", labels, letters, map[bool]int{true: 2, false: 0}[labels])
		}
		text := ansi.Strip(out)
		if want := map[bool]string{true: "[x] Labels", false: "[ ] Labels"}[labels]; !strings.Contains(text, want) {
			t.Errorf("labels=%v: the switch does not read %q", labels, want)
		}
	}
}

// TestProfileRecordIsDrawnInTheGoodBadAndQuietColours: wins in Good, losses in
// Bad, draws in Subtle, as big digits, and as words when the counts are too wide
// for the column.
func TestProfileRecordIsDrawnInTheGoodBadAndQuietColours(t *testing.T) {
	a := defaultAppearance()
	ch := a.Look
	for _, tc := range []struct {
		name   string
		record RecordLine
		w, h   int
	}{
		{"digits", RecordLine{Wins: 7, Losses: 2, Draws: 1}, 120, 32},
		{"two digits", RecordLine{Wins: 12, Losses: 8, Draws: 3}, 120, 32},
		{"words, too wide for digits", RecordLine{Wins: 128, Losses: 1204, Draws: 31}, 120, 32},
		{"one line", RecordLine{Wins: 7, Losses: 2, Draws: 1}, 80, 24},
	} {
		v := profileFixture()
		v.Shell.Record = tc.record
		out, _ := renderProfile(v, a, tc.w, tc.h)
		cv := canvastest.FromANSI(out, tc.w, tc.h)
		seen := map[theme.Color]int{}
		for y := shellTopRows; y < tc.h-shellFootRows; y++ {
			for x := 0; x < tc.w; x++ {
				if c := cv.At(x, y); c.Glyph != " " && (c.Fg == ch.Good || c.Fg == ch.Danger) {
					seen[c.Fg]++
				}
			}
		}
		if seen[ch.Good] == 0 || seen[ch.Danger] == 0 {
			t.Errorf("%s: wins in Good (%d cells) and losses in Bad (%d cells) must both appear", tc.name, seen[ch.Good], seen[ch.Danger])
		}
		if tc.name == "words, too wide for digits" {
			text := ansi.Strip(out)
			for _, want := range []string{"128", "1204", "31", "wins", "losses", "draws"} {
				if !strings.Contains(text, want) {
					t.Errorf("%s: %q is missing", tc.name, want)
				}
			}
		}
	}
	// One of each reads in the singular.
	v := profileFixture()
	v.Shell.Record = RecordLine{Wins: 1, Losses: 1, Draws: 1}
	if text := ansi.Strip(RenderProfile(v, a, 80, 24)); !strings.Contains(text, "1 win ") || !strings.Contains(text, "1 loss ") || !strings.Contains(text, "1 draw") || strings.Contains(text, "1 draws") {
		t.Errorf("a record of one of each is not in the singular:\n%s", text)
	}
}

// TestProfileSizeNoteSaysWhatAutoResolvesTo: "showing LARGE at 120x32", and what
// it falls back to, and that a size asked for that does not fit says so.
func TestProfileSizeNoteSaysWhatAutoResolvesTo(t *testing.T) {
	v := profileFixture()
	for _, tc := range []struct {
		size theme.BoardSize
		w, h int
		want string
	}{
		{theme.SizeAuto, 120, 32, "showing LARGE at 120x32"},
		{theme.SizeAuto, 80, 24, "showing STANDARD at 80x24"},
		{theme.SizeCompact, 120, 32, "showing COMPACT at 120x32"},
		{theme.SizeLarge, 80, 24, "LARGE does not fit, showing STANDARD at 80x24"},
	} {
		a := defaultAppearance()
		a.Size = tc.size
		if text := ansi.Strip(RenderProfile(v, a, tc.w, tc.h)); !strings.Contains(text, tc.want) {
			t.Errorf("%v at %dx%d: the note is not %q:\n%s", tc.size, tc.w, tc.h, tc.want, text)
		}
	}
}

// TestProfileNoteAppearsOnlyWhenTheSaveFailed, and takes no room from the page.
func TestProfileNoteAppearsOnlyWhenTheSaveFailed(t *testing.T) {
	v := profileFixture()
	for _, sz := range profileSizes {
		quiet := ansi.Strip(RenderProfile(v, defaultAppearance(), sz.w, sz.h))
		if strings.Contains(quiet, "Not saved") {
			t.Errorf("%dx%d: the note shows without a failure", sz.w, sz.h)
		}
		v.SaveFailed = true
		loud := ansi.Strip(RenderProfile(v, defaultAppearance(), sz.w, sz.h))
		v.SaveFailed = false
		if !strings.Contains(loud, "Not saved") {
			t.Errorf("%dx%d: the note is missing after a failure", sz.w, sz.h)
		}
		// The note takes no room from the page: it sits where nothing else does, so
		// every row it changes differs only in cells of its own (the left column on
		// the roomy page, the last row on the single column).
		quietLines, loudLines := strings.Split(quiet, "\n"), strings.Split(loud, "\n")
		changed := 0
		for i := range quietLines {
			if quietLines[i] == loudLines[i] {
				continue
			}
			changed++
			roomy := sz.w >= profileTwoColCW && sz.h >= shellTopRows+shellFootRows+profileRoomyRows
			if roomy {
				// The right column, from the rule on, is untouched.
				q, l := []rune(quietLines[i]), []rune(loudLines[i])
				from := -1
				for j, r := range l {
					if r == '│' {
						from = j
						break
					}
				}
				if from < 0 {
					t.Errorf("%dx%d: row %d has no rule to divide the columns", sz.w, sz.h, i)
					continue
				}
				if string(q[from:]) != string(l[from:]) {
					t.Errorf("%dx%d: the note overwrote the right column on row %d:\n%q\n%q", sz.w, sz.h, i, quietLines[i], loudLines[i])
				}
			} else if i != sz.h-shellFootRows-1 {
				t.Errorf("%dx%d: the note changed row %d, not the last row of the page", sz.w, sz.h, i)
			}
		}
		if changed == 0 || changed > 4 {
			t.Errorf("%dx%d: the note changed %d rows, want one to four", sz.w, sz.h, changed)
		}
	}
}

// TestPlainProfileHasNoColourAndNoUnicode: plain mode draws the page as ASCII
// with no colour at 80x24 and at 120x32.
func TestPlainProfileHasNoColourAndNoUnicode(t *testing.T) {
	v := profileFixture()
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}, {200, 60}} {
		out := RenderProfile(v, plainAppearance(), sz.w, sz.h)
		for i, r := range out {
			if r > 127 {
				t.Fatalf("%dx%d: byte %d is %q, not ASCII", sz.w, sz.h, i, r)
			}
		}
		if strings.Contains(out, "38;") || strings.Contains(out, "48;") {
			t.Errorf("%dx%d: plain mode drew a colour", sz.w, sz.h)
		}
	}
}

// TestZeroProfileIsBounded is the totality bar: the zero view, drawn at every
// size, is a bounded frame.
func TestZeroProfileIsBounded(t *testing.T) {
	for _, sz := range profileSizes {
		for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance()} {
			out := RenderProfile(ProfileView{}, a, sz.w, sz.h)
			assertMaxWidth(t, out, sz.w)
			assertRowCount(t, out, sz.h)
		}
	}
}

// BenchmarkRenderProfile120x32 is the Profile page as a player sees it first.
func BenchmarkRenderProfile120x32(b *testing.B) {
	v := profileFixture()
	a := defaultAppearance()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderProfile(v, a, 120, 32)
	}
}

// BenchmarkRenderProfile80x24 is the floor.
func BenchmarkRenderProfile80x24(b *testing.B) {
	v := profileFixture()
	a := defaultAppearance()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderProfile(v, a, 80, 24)
	}
}

// TestLabelsOffHidesTheLettersOnEveryPixelPieceOnScreen: the switch is about the
// SAN letter on a pixel piece wherever one is drawn — the board, the king beside a
// clock, the bots on Play and the pieces of a promotion — not only on the board.
func TestLabelsOffHidesTheLettersOnEveryPixelPieceOnScreen(t *testing.T) {
	letterCells := func(out string, w, h int) int {
		cv := canvastest.FromANSI(out, w, h)
		n := 0
		for y := shellTopRows; y < h-shellFootRows; y++ {
			for x := 0; x < w; x++ {
				c := cv.At(x, y)
				// A stamped letter: bold, one of the SAN letters, drawn in a piece's colour
				// on the other colour's fill, i.e. ink on a piece body.
				if c.Attr&canvas.Bold != 0 && strings.ContainsAny(c.Glyph, "KQRBN") &&
					(c.Bg == theme.Walnut().LightPiece || c.Bg == theme.Walnut().DarkPiece) {
					n++
				}
			}
		}
		return n
	}
	on, off := testAppearance("walnut", "pixel", true), testAppearance("walnut", "pixel", false)
	for name, render := range map[string]func(a theme.Appearance) (string, int, int){
		"board": func(a theme.Appearance) (string, int, int) { return RenderBoard(midgameBoard(), a, 120, 32), 120, 32 },
		"play":  func(a theme.Appearance) (string, int, int) { return RenderPlay(playFixture(), a, 120, 32), 120, 32 },
		"setup": func(a theme.Appearance) (string, int, int) { return RenderSetup(setupFixture(), a, 120, 32), 120, 32 },
	} {
		withOut, w, h := render(on)
		withoutOut, _, _ := render(off)
		if letterCells(withOut, w, h) == 0 {
			t.Errorf("%s: no letters with labels on, so the test proves nothing", name)
		}
		if n := letterCells(withoutOut, w, h); n != 0 {
			t.Errorf("%s: %d letters left on pixel pieces with labels off", name, n)
		}
	}
}

// TestProfileAndBandStateOneRecord: the band shows the record in the shell and the
// page draws the same one, never its own copy. At the floor, and for a record too
// wide for digits, the page states its numbers as text, so the two are compared
// as the player reads them.
func TestProfileAndBandStateOneRecord(t *testing.T) {
	band := regexp.MustCompile(`(\d+)W (\d+)L (\d+)D`)
	page := regexp.MustCompile(`(\d+) wins?\b.*?(\d+) loss(?:es)?\b.*?(\d+) draws?\b`)
	for _, rec := range []RecordLine{{Wins: 7, Losses: 2, Draws: 1}, {Wins: 0, Losses: 2, Draws: 0}, {Wins: 128, Losses: 1204, Draws: 31}} {
		v := profileFixture()
		v.Shell.Record = rec
		for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
			// 120x32 with a short record draws digits; only the wide one is text there.
			if sz.w == 120 && rec.Wins < 100 {
				continue
			}
			text := strings.ReplaceAll(ansi.Strip(RenderProfile(v, defaultAppearance(), sz.w, sz.h)), "\n", " ")
			b, p := band.FindStringSubmatch(text), page.FindStringSubmatch(text)
			if b == nil || p == nil {
				t.Fatalf("%+v at %dx%d: no band (%v) or no record text (%v):\n%s", rec, sz.w, sz.h, b, p, text)
			}
			if b[1] != p[1] || b[2] != p[2] || b[3] != p[3] {
				t.Errorf("%+v at %dx%d: the band says %v and the page %v", rec, sz.w, sz.h, b[1:], p[1:])
			}
			if want := fmt.Sprintf("%d %d %d", rec.Wins, rec.Losses, rec.Draws); strings.Join(b[1:], " ") != want {
				t.Errorf("the band says %v, the record is %s", b[1:], want)
			}
		}
	}
}
