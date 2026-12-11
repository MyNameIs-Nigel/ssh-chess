package store

import (
	"context"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// TestV3MappingIsTheThemePackagesMapping holds the SQL to theme.ParseBoardChoice:
// the migration and CHESS_BOARD_THEME must read a retired name the same way.
func TestV3MappingIsTheThemePackagesMapping(t *testing.T) {
	var rows []legacyRow
	names := theme.BoardChoiceNames()
	for _, n := range names {
		rows = append(rows, legacyRow{name: "board-" + n, board: ns(n)})
	}
	for _, n := range theme.ChromeChoiceNames() {
		rows = append(rows, legacyRow{name: "chrome-" + n, theme: ns(n)})
	}
	path := openV2(t, rows)
	ctx := context.Background()
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	check := func(account, name string, choice theme.Choice) {
		got, err := st.Appearance(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
		if got.Board != choice.Palette || (got.Plain == FlagOn) != choice.Plain {
			t.Errorf("%s: stored %q plain %d, but theme maps it to %+v", account, got.Board, got.Plain, choice)
		}
	}
	for _, n := range names {
		c, ok := theme.ParseBoardChoice(n)
		if !ok {
			t.Fatalf("%q is listed but does not parse", n)
		}
		check("board-"+n, n, c)
	}
	for _, n := range theme.ChromeChoiceNames() {
		c, ok := theme.ParseChromeChoice(n)
		if !ok {
			t.Fatalf("%q is listed but does not parse", n)
		}
		check("chrome-"+n, n, c)
	}
}
