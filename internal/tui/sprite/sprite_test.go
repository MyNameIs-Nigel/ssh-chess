package sprite

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The walnut board's colours, which is the look every sprite is judged in.
const (
	light theme.Color = "#c9a774"
	dark  theme.Color = "#86582c"
)

var walnut = Look{White: "#fff9ec", Black: "#231c17", Selected: "#e8b860"}

var kinds = []Kind{King, Queen, Rook, Bishop, Knight, Pawn}

func square(w, h int) *canvas.Canvas {
	return canvas.New(w, h, canvas.Style{Fg: "#eee6d2", Bg: "#0d1512"})
}

func TestPieceNumberingMatchesTheViewPackage(t *testing.T) {
	// view.Piece is Empty, WhiteKing..WhitePawn, BlackKing..BlackPawn; the cast
	// between the two packages depends on this staying true.
	want := []struct {
		p     Piece
		k     Kind
		white bool
	}{
		{WhiteKing, King, true}, {WhiteQueen, Queen, true}, {WhiteRook, Rook, true},
		{WhiteBishop, Bishop, true}, {WhiteKnight, Knight, true}, {WhitePawn, Pawn, true},
		{BlackKing, King, false}, {BlackQueen, Queen, false}, {BlackRook, Rook, false},
		{BlackBishop, Bishop, false}, {BlackKnight, Knight, false}, {BlackPawn, Pawn, false},
	}
	for i, w := range want {
		if int(w.p) != i+1 {
			t.Errorf("piece %d has value %d, want %d", i, w.p, i+1)
		}
		if w.p.Kind() != w.k || w.p.White() != w.white {
			t.Errorf("piece %d: kind %v white %v, want %v %v", w.p, w.p.Kind(), w.p.White(), w.k, w.white)
		}
		if Of(w.k, w.white) != w.p {
			t.Errorf("Of(%v, %v) = %d, want %d", w.k, w.white, Of(w.k, w.white), w.p)
		}
	}
	if None.White() {
		t.Error("an empty square is not white")
	}
}

func TestLettersAreSAN(t *testing.T) {
	for k, want := range map[Kind]byte{King: 'K', Queen: 'Q', Rook: 'R', Bishop: 'B', Knight: 'N', Pawn: 0} {
		if got := k.Letter(); got != want {
			t.Errorf("%v letter = %q, want %q", k, got, want)
		}
	}
}

func TestBitmapsAreTwelveBySixAndSixDifferentShapes(t *testing.T) {
	seen := map[string]Kind{}
	for k, rows := range bitmaps {
		if len(rows) != 6 {
			t.Fatalf("kind %d has %d rows, want 6", k, len(rows))
		}
		for y, row := range rows {
			if len(row) != 12 || strings.Trim(row, "#.") != "" {
				t.Errorf("kind %d row %d = %q, want 12 of '#' and '.'", k, y, row)
			}
		}
		key := strings.Join(rows[:], "/")
		if other, dup := seen[key]; dup {
			t.Errorf("kinds %d and %d share a bitmap", k, other)
		}
		seen[key] = Kind(k)
	}
}

// Moving the sprite a sub-pixel must not push any of it off the square.
func TestShiftingASpriteLosesNoPixels(t *testing.T) {
	for k, rows := range bitmaps {
		want := strings.Count(strings.Join(rows[:], ""), "#")
		for shift := range masks {
			got := 0
			for _, row := range masks[shift][k] {
				for _, q := range row {
					for _, bit := range []canvas.Quad{canvas.QuadTL, canvas.QuadTR, canvas.QuadBL, canvas.QuadBR} {
						if q&bit != 0 {
							got++
						}
					}
				}
			}
			if got != want {
				t.Errorf("kind %d shifted %d has %d pixels, want %d", k, shift, got, want)
			}
		}
	}
}

// The letter is stamped on cell column 3, which spans sub-pixels 6 and 7 and
// so is centred on the boundary at 7. A body symmetric about 6 only reaches
// that after the one-pixel shift; this pins the reason for the shift.
func TestShiftCentresTheBodyUnderTheLetter(t *testing.T) {
	const letterCentre = 7 // the middle of cell column 3, in sub-pixels
	for _, k := range []Kind{King, Queen, Rook, Bishop} {
		foot := bitmaps[k][5]
		lo, hi := strings.Index(foot, "#"), strings.LastIndex(foot, "#")+1
		if (lo+hi)%2 != 0 || (lo+hi)/2+1 != letterCentre {
			t.Errorf("%v: the foot spans [%d,%d), so its shifted centre is %v, want %d",
				k, lo, hi, float64(lo+hi)/2+1, letterCentre)
		}
		// And the unshifted sprite is centred on the cell boundary instead.
		if (lo+hi)/2 != 6 {
			t.Errorf("%v: unshifted centre %d, want the column boundary at 6", k, (lo+hi)/2)
		}
	}
}

func TestDrawPaintsEveryCellOfTheSquare(t *testing.T) {
	cv := square(8, 5)
	Draw(cv, 1, 1, Square{Bg: light, Piece: WhiteRook}, walnut)
	for y := 0; y < 5; y++ {
		for x := 0; x < 8; x++ {
			inside := x >= 1 && x < 7 && y >= 1 && y < 4
			c := cv.At(x, y)
			if inside && c.Bg != light {
				t.Errorf("cell %d,%d inside the square has bg %q, want the square colour", x, y, c.Bg)
			}
			if !inside && c.Bg != "#0d1512" {
				t.Errorf("cell %d,%d outside the square was touched: %+v", x, y, c)
			}
		}
	}
}

func TestDrawUsesPieceFillOnSquareColour(t *testing.T) {
	for _, tc := range []struct {
		p    Piece
		want theme.Color
	}{{WhiteKnight, walnut.White}, {BlackKnight, walnut.Black}} {
		cv := square(6, 3)
		Draw(cv, 0, 0, Square{Bg: dark, Piece: tc.p}, walnut)
		for y := 0; y < 3; y++ {
			for x := 0; x < 6; x++ {
				if c := cv.At(x, y); c.Fg != tc.want || c.Bg != dark {
					t.Fatalf("piece %d cell %d,%d = fg %q bg %q, want fg %q bg %q", tc.p, x, y, c.Fg, c.Bg, tc.want, dark)
				}
			}
		}
	}
}

func rowsOf(cv *canvas.Canvas) string {
	var b strings.Builder
	for y := 0; y < cv.H(); y++ {
		for x := 0; x < cv.W(); x++ {
			b.WriteString(cv.At(x, y).Glyph)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// The quadrant glyphs of every piece, each checked against its bitmap. The
// first row is the top of the square.
func TestEachPieceDrawsAsItsBitmap(t *testing.T) {
	want := map[Kind][2]string{
		// [unshifted, shifted one sub-pixel right for the letter]
		King:   {"  ▟▙  \n ▄▟▙▄ \n ▟██▙ \n", "  ▗█▖ \n ▗▄█▄▖\n ▗███▖\n"},
		Queen:  {" ▙▟▙▟ \n ▝██▘ \n ▟██▙ \n", " ▐▄█▄▌\n  ▜█▛ \n ▗███▖\n"},
		Rook:   {" ▄▗▖▄ \n ▜██▛ \n ▟██▙ \n", " ▗▖▄▗▖\n ▝███▘\n ▗███▖\n"},
		Bishop: {"  ▞▙▖ \n ▝▜▛▘ \n ▄██▄ \n", "  ▗▜▄ \n  ▀█▀ \n ▗▟█▙▖\n"},
		Knight: {"  ▗▙▙ \n ▟▛▜█▖\n ▗▄██▌\n", "   ▟▟▖\n ▗███▙\n  ▄▟██\n"},
		Pawn:   {"      \n  ██  \n ▗▟▙▖ \n", "      \n  ▐█▌ \n  ▄█▄ \n"},
	}
	for _, k := range kinds {
		for shift, letters := range []bool{false, true} {
			cv := square(6, 3)
			// Draw the glyphs only: a letter would replace one, so stamp none.
			Draw(cv, 0, 0, Square{Bg: light, Piece: Of(k, true), Letters: letters}, walnut)
			got := rowsOf(cv)
			if k.Letter() != 0 && letters {
				got = strings.Replace(got, string(k.Letter()), "█", 1)
			}
			if got != want[k][shift] {
				t.Errorf("kind %d letters=%v:\n%s\nwant:\n%s", k, letters, got, want[k][shift])
			}
		}
	}
}

func TestLetterIsBoldInkOnTheBodyInTheMiddleOfTheSquare(t *testing.T) {
	for _, tc := range []struct {
		p       Piece
		fill    theme.Color
		ink     theme.Color
		letter  string
		stamped bool
	}{
		{WhiteKing, walnut.White, walnut.Black, "K", true},
		{BlackQueen, walnut.Black, walnut.White, "Q", true},
		{WhiteRook, walnut.White, walnut.Black, "R", true},
		{BlackBishop, walnut.Black, walnut.White, "B", true},
		{WhiteKnight, walnut.White, walnut.Black, "N", true},
		{WhitePawn, walnut.White, walnut.Black, "", false},
		{BlackPawn, walnut.Black, walnut.White, "", false},
	} {
		cv := square(6, 3)
		Draw(cv, 0, 0, Square{Bg: light, Piece: tc.p, Letters: true}, walnut)
		c := cv.At(3, 1)
		if !tc.stamped {
			if c.Glyph == " " || strings.ContainsAny(c.Glyph, "KQRBN") {
				t.Errorf("piece %d (a pawn) at the stamp cell = %q, want body with no letter", tc.p, c.Glyph)
			}
			continue
		}
		if c.Glyph != tc.letter || c.Fg != tc.ink || c.Bg != tc.fill || c.Attr&canvas.Bold == 0 {
			t.Errorf("piece %d stamp = %+v, want bold %q in %q on %q", tc.p, c, tc.letter, tc.ink, tc.fill)
		}
	}
	// Without letters the same square carries none.
	cv := square(6, 3)
	Draw(cv, 0, 0, Square{Bg: light, Piece: WhiteKing}, walnut)
	if strings.ContainsAny(rowsOf(cv), "KQRBN") {
		t.Error("a square drawn without letters carries one")
	}
}

func TestEmptySquareIsBlank(t *testing.T) {
	cv := square(6, 3)
	Draw(cv, 0, 0, Square{Bg: dark}, walnut)
	if got := rowsOf(cv); got != "      \n      \n      \n" {
		t.Errorf("empty square = %q", got)
	}
}

func cell(cv *canvas.Canvas, c, r int) canvas.Cell { return cv.At(c, r) }

func TestMarkOnEmptySquares(t *testing.T) {
	t.Run("dot", func(t *testing.T) {
		cv := square(6, 3)
		Draw(cv, 0, 0, Square{Bg: light, Marks: Dot}, walnut)
		if got := cell(cv, 2, 1).Glyph + cell(cv, 3, 1).Glyph; got != "▐▌" {
			t.Errorf("centre = %q, want ▐▌", got)
		}
		if c := cell(cv, 2, 1); c.Fg != Shade(light) || c.Bg != light {
			t.Errorf("dot = %+v, want the square darkened on the square", c)
		}
		if strings.Count(rowsOf(cv), "▐▌") != 1 || strings.Trim(rowsOf(cv), " \n▐▌") != "" {
			t.Errorf("a dot is the only mark on its square:\n%s", rowsOf(cv))
		}
	})
	t.Run("notches", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			marks Marks
			ink   theme.Color
		}{
			{"capture", Capture, Shade(dark)},
			{"selected", Selected, walnut.Selected},
			{"cursor", Cursor, CursorInk},
		} {
			cv := square(6, 3)
			Draw(cv, 0, 0, Square{Bg: dark, Marks: tc.marks}, walnut)
			if got, want := rowsOf(cv), "▘    ▝\n      \n▖    ▗\n"; got != want {
				t.Errorf("%s:\n%s\nwant:\n%s", tc.name, got, want)
			}
			for _, p := range [][2]int{{0, 0}, {5, 0}, {0, 2}, {5, 2}} {
				if c := cell(cv, p[0], p[1]); c.Fg != tc.ink || c.Bg != dark {
					t.Errorf("%s notch at %v = %+v, want %q on the square", tc.name, p, c, tc.ink)
				}
			}
		}
	})
}

func TestTheCursorWinsTheCornersAndOthersAreUnderIt(t *testing.T) {
	cv := square(6, 3)
	Draw(cv, 0, 0, Square{Bg: light, Marks: Selected | Cursor}, walnut)
	for _, p := range [][2]int{{0, 0}, {5, 0}, {0, 2}, {5, 2}} {
		if c := cell(cv, p[0], p[1]); c.Fg != CursorInk {
			t.Errorf("corner %v = %+v, want the cursor's white", p, c)
		}
	}
}

// A mark paints only cells the piece left empty: it can sit beside a piece and
// never on it, for every piece and every mark.
func TestMarksNeverCoverAPiece(t *testing.T) {
	all := Capture | Selected | Cursor
	for _, k := range kinds {
		for _, letters := range []bool{false, true} {
			plain := square(6, 3)
			marked := square(6, 3)
			Draw(plain, 0, 0, Square{Bg: light, Piece: Of(k, true), Letters: letters}, walnut)
			Draw(marked, 0, 0, Square{Bg: light, Piece: Of(k, true), Letters: letters, Marks: all}, walnut)
			for y := 0; y < 3; y++ {
				for x := 0; x < 6; x++ {
					p, m := plain.At(x, y), marked.At(x, y)
					corner := (x == 0 || x == 5) && (y == 0 || y == 2)
					if p.Glyph != " " && p != m {
						t.Errorf("kind %d letters=%v: %+v at %d,%d was overdrawn as %+v", k, letters, p, x, y, m)
					}
					if !corner && p != m {
						t.Errorf("kind %d letters=%v: non-corner cell %d,%d changed", k, letters, x, y)
					}
				}
			}
		}
	}
}

func TestDotIsIgnoredOnAnOccupiedSquare(t *testing.T) {
	a, b := square(6, 3), square(6, 3)
	Draw(a, 0, 0, Square{Bg: light, Piece: BlackPawn}, walnut)
	Draw(b, 0, 0, Square{Bg: light, Piece: BlackPawn, Marks: Dot}, walnut)
	if rowsOf(a) != rowsOf(b) || strings.Contains(rowsOf(b), "▌") && !strings.Contains(rowsOf(a), "▌") {
		t.Errorf("a dot changed an occupied square:\n%s\nvs\n%s", rowsOf(a), rowsOf(b))
	}
}

// A letterless piece shares one foreground and background across its cells, so
// the serialised square costs one colour change per row (rows restart from the
// terminal default) however much of the sprite is set.
func TestAPieceIsOneColourChangePerRow(t *testing.T) {
	cv := square(6, 3)
	Draw(cv, 0, 0, Square{Bg: light, Piece: WhiteQueen}, walnut)
	if n := strings.Count(cv.String(), "\x1b[38;2;255;249;236;48;2;201;167;116m"); n != 3 {
		t.Errorf("a letterless piece needs one colour change per row, found %d in %q", n, cv.String())
	}
	if n := strings.Count(cv.String(), "\x1b["); n != 6 {
		t.Errorf("want one opening and one closing sequence per row, found %d in %q", n, cv.String())
	}
}

func TestPlainCanvasIsLeftAlone(t *testing.T) {
	cv := canvas.NewPlain(6, 3)
	Draw(cv, 0, 0, Square{Bg: light, Piece: WhiteKing, Letters: true, Marks: Cursor}, walnut)
	if rowsOf(cv) != "      \n      \n      \n" {
		t.Errorf("sprite drew on a plain canvas:\n%s", rowsOf(cv))
	}
}

func TestLookOfABoardTheme(t *testing.T) {
	b, _ := theme.BoardByName("walnut")
	l := LookOf(b)
	if l.White != b.LightPiece || l.Black != b.DarkPiece || l.Selected != b.Selected {
		t.Errorf("LookOf = %+v", l)
	}
}

func TestShadeIsTheSquareDarkenedAndNearlyGrey(t *testing.T) {
	for _, bg := range []theme.Color{light, dark, "#dab069", "#c4482e"} {
		got := Shade(bg)
		dark38 := theme.Mix(bg, "#000000", 0.38)
		if theme.Luminance(got) >= theme.Luminance(bg) {
			t.Errorf("Shade(%s) = %s is not darker", bg, got)
		}
		// Its brightness is the 38%-darkened square's, to within rounding.
		if d := theme.Luminance(got) - theme.Luminance(dark38); d > 0.02 || d < -0.02 {
			t.Errorf("Shade(%s) = %s differs in brightness from the 38%% darkening %s by %.3f", bg, got, dark38, d)
		}
		// And it is nearly grey, so a 256-colour terminal lands on the grey ramp.
		r, g, b, _ := got.RGB()
		if spread := int(max(r, g, b)) - int(min(r, g, b)); spread > 20 {
			t.Errorf("Shade(%s) = %s is %d apart in its channels, want nearly grey", bg, got, spread)
		}
	}
	if Shade("not a colour") != "not a colour" {
		t.Error("Shade must pass through a colour it cannot compute with")
	}
}
