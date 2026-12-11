package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// v3UpdateSQL is the part of the v3 migration that rewrites rows, without its
// ALTERs, so a test can run it a second time over a database the migration has
// already changed.
func v3UpdateSQL(t *testing.T) string {
	t.Helper()
	i := strings.Index(migrations[2], "UPDATE accounts SET plain")
	if i < 0 {
		t.Fatal("the v3 migration has no UPDATE for plain")
	}
	return migrations[2][i:]
}

// legacyRow is one account as a v2 database held it.
type legacyRow struct {
	name         string
	theme, board sql.NullString
}

func ns(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// openV2 builds a database exactly as the previous release left it: schema
// version 2, with the given accounts.
func openV2(t *testing.T, rows []legacyRow) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "chess.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migrations[:2] {
		if _, err := db.ExecContext(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, "PRAGMA user_version = 2"); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO accounts (fingerprint, public_key, handle, theme, board_theme, board_size, first_seen, last_seen)
			VALUES (?, 'ssh-ed25519 AAAA', 'H', ?, ?, 'large', 1000, 1000)`,
			r.name, nullable(r.theme), nullable(r.board)); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func nullable(s sql.NullString) any {
	if !s.Valid {
		return nil
	}
	return s.String
}

// TestV3MigratesEveryRetiredValue is the migration contract from a snapshot of
// the previous schema: every value a v2 database could hold for the retired
// chrome and board, alone and together, ends up as the board and plain flag the
// design says, and the column holding the retired chrome is left as it was.
func TestV3MigratesEveryRetiredValue(t *testing.T) {
	type want struct {
		board string
		plain Flag
	}
	cases := []struct {
		name         string
		theme, board string
		want         want
	}{
		// A board the player chose decides, whatever chrome they had.
		{"board ivory", "", "ivory", want{"walnut", FlagUnset}},
		{"board parchment", "", "parchment", want{"walnut", FlagUnset}},
		{"board phosphor", "", "phosphor", want{"slate", FlagUnset}},
		{"board neon", "", "neon", want{"slate", FlagUnset}},
		{"board walnut", "", "walnut", want{"walnut", FlagUnset}},
		{"board brutalist is plain", "", "brutalist", want{"walnut", FlagOn}},
		{"ivory chrome, neon board", "ivory", "neon", want{"slate", FlagUnset}},
		{"neon chrome, ivory board", "neon", "ivory", want{"walnut", FlagUnset}},

		// With no board chosen the chrome stands for the board named after it,
		// which is what the old resolver did.
		{"chrome ivory", "ivory", "", want{"walnut", FlagUnset}},
		{"chrome parchment", "parchment", "", want{"walnut", FlagUnset}},
		{"chrome phosphor", "phosphor", "", want{"slate", FlagUnset}},
		{"chrome neon", "neon", "", want{"slate", FlagUnset}},
		{"chrome clubhouse", "clubhouse", "", want{"walnut", FlagUnset}},
		{"chrome brutalist is plain", "brutalist", "", want{"walnut", FlagOn}},
		{"brutalist chrome keeps the board they chose", "brutalist", "phosphor", want{"slate", FlagOn}},
		{"brutalist chrome, brutalist board", "brutalist", "brutalist", want{"walnut", FlagOn}},

		// Nothing stored, or nothing this release knows: left for the
		// configured default to answer.
		{"nothing stored", "", "", want{"", FlagUnset}},
		{"unknown chrome", "solarized", "", want{"", FlagUnset}},
		{"unknown board", "", "solarized", want{"solarized", FlagUnset}},
		// The old resolver ignored a board it did not know and fell back to the one
		// named after the chrome, and so does the migration.
		{"unknown board under a retired chrome", "neon", "solarized", want{"slate", FlagUnset}},
	}
	rows := make([]legacyRow, len(cases))
	for i, c := range cases {
		rows[i] = legacyRow{name: c.name, theme: ns(c.theme), board: ns(c.board)}
	}
	path := openV2(t, rows)

	ctx := context.Background()
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open with the current store: %v", err)
	}
	defer st.Close()
	if v, _ := st.SchemaVersion(ctx); v != len(migrations) {
		t.Fatalf("schema version = %d, want %d", v, len(migrations))
	}

	for _, c := range cases {
		got, err := st.Appearance(ctx, c.name)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got.Board != c.want.board || got.Plain != c.want.plain {
			t.Errorf("%s (theme %q, board %q): board %q plain %d, want board %q plain %d",
				c.name, c.theme, c.board, got.Board, got.Plain, c.want.board, c.want.plain)
		}
		// Size survives, and the new piece fields read as never chosen.
		if got.Size != "large" || got.Pieces != "" || got.Labels != FlagUnset {
			t.Errorf("%s: size %q pieces %q labels %d, want the size kept and the new fields unset", c.name, got.Size, got.Pieces, got.Labels)
		}
		var stored sql.NullString
		if err := st.db.QueryRowContext(ctx, `SELECT theme FROM accounts WHERE fingerprint = ?`, c.name).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored.String != c.theme {
			t.Errorf("%s: the retired theme column became %q, want %q left alone", c.name, stored.String, c.theme)
		}
	}
}

// TestV3UpdateIsIdempotentAndLeavesNewValuesAlone runs the migration's UPDATEs
// again over a migrated database that now also holds values written by the new
// code: nothing changes, and in particular a player who turned plain off is not
// turned back on because their old chrome column still says brutalist.
func TestV3UpdateIsIdempotentAndLeavesNewValuesAlone(t *testing.T) {
	path := openV2(t, []legacyRow{
		{name: "was-brutalist", theme: ns("brutalist")},
		{name: "was-phosphor", theme: ns("phosphor"), board: ns("phosphor")},
		{name: "fresh"},
	})
	ctx := context.Background()
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// The new code at work afterwards.
	writes := map[string]AppearancePreference{
		"was-brutalist": {Board: "tournament", Pieces: "letters", Size: "compact", Labels: FlagOff, Plain: FlagOff},
		"was-phosphor":  {Board: "slate", Pieces: "figurine", Size: "large", Labels: FlagOn, Plain: FlagOn},
		"fresh":         {Board: "tournament", Plain: FlagOff},
	}
	for fp, p := range writes {
		if err := st.SetAppearance(ctx, fp, p); err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < 2; i++ {
		if _, err := st.db.ExecContext(ctx, v3UpdateSQL(t)); err != nil {
			t.Fatalf("re-running the migration's updates (pass %d): %v", i+1, err)
		}
		for fp, want := range writes {
			if got, err := st.Appearance(ctx, fp); err != nil || got != want {
				t.Errorf("pass %d: %s = %+v, %v after the updates ran again, want %+v untouched", i+1, fp, got, err, want)
			}
		}
	}
}

// TestV3IsIdempotentOnItsOwnOutput: migrating a v2 snapshot, then running the
// updates again with nothing newer written, changes nothing.
func TestV3IsIdempotentOnItsOwnOutput(t *testing.T) {
	path := openV2(t, []legacyRow{
		{name: "a", theme: ns("brutalist")}, {name: "b", theme: ns("neon")}, {name: "c", board: ns("ivory")},
		{name: "d", theme: ns("ivory"), board: ns("brutalist")}, {name: "e"},
	})
	ctx := context.Background()
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	snapshot := func() map[string]AppearancePreference {
		out := map[string]AppearancePreference{}
		for _, fp := range []string{"a", "b", "c", "d", "e"} {
			p, err := st.Appearance(ctx, fp)
			if err != nil {
				t.Fatal(err)
			}
			out[fp] = p
		}
		return out
	}
	before := snapshot()
	if _, err := st.db.ExecContext(ctx, v3UpdateSQL(t)); err != nil {
		t.Fatal(err)
	}
	after := snapshot()
	for fp, b := range before {
		if after[fp] != b {
			t.Errorf("%s changed on a second run: %+v then %+v", fp, b, after[fp])
		}
	}
}
