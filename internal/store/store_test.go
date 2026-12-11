package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chess.db")
	st, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, path
}

func reopen(t *testing.T, st *Store, path string) *Store {
	t.Helper()
	if err := st.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	next, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = next.Close() })
	return next
}

func seedAccount(t *testing.T, st *Store, fp string) {
	t.Helper()
	if err := st.TouchAccount(context.Background(), fp, "ssh-ed25519 AAAA"+fp, "TEST HANDLE #"+fp, 1000); err != nil {
		t.Fatalf("touch account %s: %v", fp, err)
	}
}

func sampleMatch(id, whiteFP, blackFP string) MatchRow {
	return MatchRow{
		ID:              id,
		WhiteFP:         whiteFP,
		BlackFP:         blackFP,
		BlackBot:        4,
		TimeControl:     "blitz-3-2",
		Moves:           "e2e4 e7e5",
		WhiteMs:         178_500,
		BlackMs:         179_250,
		TurnStartedAtMs: 1_700_000_000_000,
		LastSeenAtMs:    1_700_000_005_000,
		Private:         true,
		StartedAt:       1_700_000_000,
	}
}

func TestMigrationsApplyAndAreIdempotent(t *testing.T) {
	ctx := context.Background()
	st, path := openTemp(t)

	v, err := st.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("schema version: %v", err)
	}
	if v != len(migrations) {
		t.Errorf("schema version = %d, want %d", v, len(migrations))
	}
	if v != 3 {
		t.Errorf("schema version = %d, want 3 for redesign-v2", v)
	}

	st = reopen(t, st, path)
	again, err := st.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("schema version after reopen: %v", err)
	}
	if again != v {
		t.Errorf("reopening changed the schema version: %d then %d", v, again)
	}
	if err := st.IntegrityCheck(ctx); err != nil {
		t.Errorf("integrity check: %v", err)
	}
}

// TestMigrationsPreserveV1DataAndAddNullableColumns builds a v1 database by
// hand — the schema before redesign/02 — seeds an account, an active match and
// a finished match, then opens it with the current store (which applies every
// later migration) and checks nothing existing moved and the new columns read
// empty until a preference is written.
func TestMigrationsPreserveV1DataAndAddNullableColumns(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "chess.db")

	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("open raw db: %v", err)
	}
	if _, err := db.ExecContext(ctx, migrations[0]); err != nil {
		t.Fatalf("apply v1 schema: %v", err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA user_version = 1"); err != nil {
		t.Fatalf("set user_version: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO accounts (fingerprint, public_key, handle, theme, first_seen, last_seen)
		VALUES ('fp-v1', 'ssh-ed25519 AAAA', 'IRON BISHOP #7fq3', 'parchment', 1000, 1000)`); err != nil {
		t.Fatalf("seed account: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO matches (id, white_fp, black_fp, time_control, moves, white_ms, black_ms,
			turn_started_at, last_seen_at, started_at, ended_at, result, termination)
		VALUES ('active-1', 'fp-v1', '', 'blitz-3-2', 'e2e4 e7e5', 178000, 179000,
			1700000000000, 1700000005000, 1700000000, NULL, NULL, NULL)`); err != nil {
		t.Fatalf("seed active match: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO matches (id, white_fp, black_fp, time_control, moves, white_ms, black_ms,
			turn_started_at, last_seen_at, started_at, ended_at, result, termination)
		VALUES ('finished-1', 'fp-v1', '', 'blitz-3-2', 'e2e4 e7e5 g1f3', 178000, 179000,
			1700000000000, 1700000005000, 1700000000, 1700000900, '1-0', 'checkmate')`); err != nil {
		t.Fatalf("seed finished match: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close raw db: %v", err)
	}

	st, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open with the current store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	v, err := st.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("schema version: %v", err)
	}
	if v != len(migrations) {
		t.Errorf("schema version = %d, want %d after migrating a v1 database", v, len(migrations))
	}

	handle, err := st.Handle(ctx, "fp-v1")
	if err != nil || handle != "IRON BISHOP #7fq3" {
		t.Errorf("handle after migration = %q, %v", handle, err)
	}
	// The retired chrome column is kept as it was — a column is never dropped
	// and a migration never destroys what a player stored — but nothing reads it.
	var chromeTheme string
	if err := st.db.QueryRowContext(ctx, `SELECT theme FROM accounts WHERE fingerprint = 'fp-v1'`).Scan(&chromeTheme); err != nil || chromeTheme != "parchment" {
		t.Errorf("theme column after migration = %q, %v, want parchment unchanged", chromeTheme, err)
	}

	active, err := st.LoadMatch(ctx, "active-1")
	if err != nil {
		t.Fatalf("load active match: %v", err)
	}
	if active.Moves != "e2e4 e7e5" || active.Ended() {
		t.Errorf("active match changed by migration: %+v", active)
	}
	finished, err := st.LoadMatch(ctx, "finished-1")
	if err != nil {
		t.Fatalf("load finished match: %v", err)
	}
	if !finished.Ended() || finished.Result != "1-0" || finished.Termination != "checkmate" {
		t.Errorf("finished match changed by migration: %+v", finished)
	}

	pref, err := st.Appearance(ctx, "fp-v1")
	if err != nil {
		t.Fatalf("appearance after migration: %v", err)
	}
	// Parchment, chosen as a chrome, is the warm board now.
	if want := (AppearancePreference{Board: "walnut"}); pref != want {
		t.Errorf("Appearance = %+v, want %+v: the stored chrome becomes a board, everything else reads empty", pref, want)
	}

	if err := st.SetAppearance(ctx, "fp-v1", AppearancePreference{Board: "slate", Size: "large"}); err != nil {
		t.Fatalf("set appearance: %v", err)
	}
	st = reopen(t, st, path)
	pref, err = st.Appearance(ctx, "fp-v1")
	if err != nil {
		t.Fatalf("appearance after reopen: %v", err)
	}
	if pref != (AppearancePreference{Board: "slate", Size: "large"}) {
		t.Errorf("Appearance after reopen = %+v, want the written preference", pref)
	}
}

func TestMatchRowSurvivesAReopen(t *testing.T) {
	ctx := context.Background()
	st, path := openTemp(t)
	seedAccount(t, st, "fp-white")

	want := sampleMatch("m1", "fp-white", "")
	if err := st.CreateMatch(ctx, want); err != nil {
		t.Fatalf("create: %v", err)
	}

	st = reopen(t, st, path)
	got, err := st.LoadMatch(ctx, "m1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got != want {
		t.Errorf("round trip\n got %+v\nwant %+v", got, want)
	}
	if got.Ended() {
		t.Error("a match with no ended_at must not read as ended")
	}
}

func TestSaveMatch(t *testing.T) {
	ctx := context.Background()
	st, path := openTemp(t)
	seedAccount(t, st, "fp-white")
	if err := st.CreateMatch(ctx, sampleMatch("m1", "fp-white", "")); err != nil {
		t.Fatalf("create: %v", err)
	}

	err := st.SaveMatch(ctx, "m1", "e2e4 e7e5 g1f3", 177_000, 179_000, 1_700_000_010_000, 1_700_000_012_000)
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	st = reopen(t, st, path)
	got, err := st.LoadMatch(ctx, "m1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Moves != "e2e4 e7e5 g1f3" {
		t.Errorf("moves = %q", got.Moves)
	}
	if got.WhiteMs != 177_000 || got.BlackMs != 179_000 {
		t.Errorf("clock = %d/%d", got.WhiteMs, got.BlackMs)
	}
	if got.TurnStartedAtMs != 1_700_000_010_000 || got.LastSeenAtMs != 1_700_000_012_000 {
		t.Errorf("timestamps = %d/%d", got.TurnStartedAtMs, got.LastSeenAtMs)
	}
}

func TestSaveMatchAgainstAMissingIDIsAnError(t *testing.T) {
	st, _ := openTemp(t)
	err := st.SaveMatch(context.Background(), "nope", "e2e4", 1, 2, 3, 4)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("SaveMatch on a missing id = %v, want ErrNotFound", err)
	}
}

func TestEndMatch(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)
	seedAccount(t, st, "fp-white")
	if err := st.CreateMatch(ctx, sampleMatch("m1", "fp-white", "")); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := st.EndMatch(ctx, "m1", "1-0", "checkmate", 1_700_000_900); err != nil {
		t.Fatalf("end: %v", err)
	}
	got, err := st.LoadMatch(ctx, "m1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !got.Ended() || got.Result != "1-0" || got.Termination != "checkmate" {
		t.Errorf("after EndMatch: %+v", got)
	}

	// A second ending is a bug upstream, not something to absorb quietly.
	err = st.EndMatch(ctx, "m1", "0-1", "resignation", 1_700_001_000)
	if !errors.Is(err, ErrAlreadyEnded) {
		t.Errorf("second EndMatch = %v, want ErrAlreadyEnded", err)
	}
	after, err := st.LoadMatch(ctx, "m1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if after != got {
		t.Error("a refused EndMatch must not have changed the row")
	}

	if err := st.EndMatch(ctx, "missing", "1-0", "checkmate", 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("EndMatch on a missing id = %v, want ErrNotFound", err)
	}
}

func TestActiveFor(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)
	seedAccount(t, st, "fp-white")
	seedAccount(t, st, "fp-black")

	if _, ok, err := st.ActiveFor(ctx, "fp-white"); err != nil || ok {
		t.Fatalf("ActiveFor with no matches = %v, %v", ok, err)
	}

	// The player holds the white seat in one game.
	if err := st.CreateMatch(ctx, sampleMatch("m1", "fp-white", "")); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, ok, err := st.ActiveFor(ctx, "fp-white")
	if err != nil || !ok || got.ID != "m1" {
		t.Fatalf("ActiveFor(white seat) = %q, %v, %v", got.ID, ok, err)
	}

	// And the black seat in another, which must be found just the same.
	m2 := sampleMatch("m2", "", "fp-black")
	m2.StartedAt = 1_700_000_100
	if err := st.CreateMatch(ctx, m2); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, ok, err = st.ActiveFor(ctx, "fp-black")
	if err != nil || !ok || got.ID != "m2" {
		t.Fatalf("ActiveFor(black seat) = %q, %v, %v", got.ID, ok, err)
	}

	if err := st.EndMatch(ctx, "m1", "1-0", "checkmate", 1_700_000_900); err != nil {
		t.Fatalf("end: %v", err)
	}
	if _, ok, err := st.ActiveFor(ctx, "fp-white"); err != nil || ok {
		t.Errorf("ActiveFor after the game ended = %v, %v", ok, err)
	}
}

func TestLiveMatchesHidesPrivateAndFinishedGames(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)
	seedAccount(t, st, "fp-white")

	public := sampleMatch("public", "fp-white", "")
	public.Private = false
	private := sampleMatch("private", "fp-white", "")
	finished := sampleMatch("finished", "fp-white", "")
	finished.Private = false
	for _, m := range []MatchRow{public, private, finished} {
		if err := st.CreateMatch(ctx, m); err != nil {
			t.Fatalf("create %s: %v", m.ID, err)
		}
	}
	if err := st.EndMatch(ctx, "finished", "1-0", "checkmate", 1_700_000_900); err != nil {
		t.Fatalf("end: %v", err)
	}

	live, err := st.LiveMatches(ctx)
	if err != nil {
		t.Fatalf("live: %v", err)
	}
	if len(live) != 1 || live[0].ID != "public" {
		t.Errorf("LiveMatches = %v, want just the public unfinished one", ids(live))
	}

	// InProgress deliberately does not filter on privacy: a private game's
	// clock needs crediting at boot just as much as a public one's.
	inProgress, err := st.InProgress(ctx)
	if err != nil {
		t.Fatalf("in progress: %v", err)
	}
	if len(inProgress) != 2 {
		t.Errorf("InProgress = %v, want both unfinished matches", ids(inProgress))
	}
}

func TestArchiveAndRecord(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)
	seedAccount(t, st, "fp-white")
	seedAccount(t, st, "fp-black")

	// White wins one, loses one, draws one; one game is still going.
	games := []struct {
		id, white, black, result string
		endedAt                  int64
	}{
		{"win", "fp-white", "fp-black", "1-0", 1_700_000_100},
		{"loss", "fp-white", "fp-black", "0-1", 1_700_000_200},
		{"draw", "fp-black", "fp-white", "1/2-1/2", 1_700_000_300},
		{"lossAsBlack", "fp-black", "fp-white", "1-0", 1_700_000_400},
		{"abandoned", "fp-white", "fp-black", "*", 1_700_000_500},
	}
	for _, g := range games {
		if err := st.CreateMatch(ctx, sampleMatch(g.id, g.white, g.black)); err != nil {
			t.Fatalf("create %s: %v", g.id, err)
		}
		if err := st.EndMatch(ctx, g.id, g.result, "checkmate", g.endedAt); err != nil {
			t.Fatalf("end %s: %v", g.id, err)
		}
	}
	if err := st.CreateMatch(ctx, sampleMatch("ongoing", "fp-white", "fp-black")); err != nil {
		t.Fatalf("create ongoing: %v", err)
	}

	rec, err := st.Record(ctx, "fp-white")
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	want := Record{Wins: 1, Losses: 2, Draws: 1}
	if rec != want {
		t.Errorf("Record = %+v, want %+v (an abandoned game counts for nothing)", rec, want)
	}

	n, err := st.CountArchive(ctx, "fp-white")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 5 {
		t.Errorf("CountArchive = %d, want 5 finished games", n)
	}

	page, err := st.ArchiveFor(ctx, "fp-white", 2, 0)
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	if len(page) != 2 || page[0].ID != "abandoned" || page[1].ID != "lossAsBlack" {
		t.Errorf("first archive page = %v, want the two newest", ids(page))
	}
	next, err := st.ArchiveFor(ctx, "fp-white", 2, 2)
	if err != nil {
		t.Fatalf("archive page 2: %v", err)
	}
	if len(next) != 2 || next[0].ID != "draw" {
		t.Errorf("second archive page = %v", ids(next))
	}
}

func TestAccounts(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)

	if err := st.TouchAccount(ctx, "fp", "ssh-ed25519 AAAA", "IRON BISHOP #7fq3", 1000); err != nil {
		t.Fatalf("touch: %v", err)
	}
	got, err := st.Handle(ctx, "fp")
	if err != nil || got != "IRON BISHOP #7fq3" {
		t.Fatalf("Handle = %q, %v", got, err)
	}

	// Touching again updates last_seen but must not rewrite the handle: a
	// player's name is permanent.
	if err := st.TouchAccount(ctx, "fp", "ssh-ed25519 BBBB", "SOMETHING ELSE #0000", 2000); err != nil {
		t.Fatalf("touch again: %v", err)
	}
	if got, _ = st.Handle(ctx, "fp"); got != "IRON BISHOP #7fq3" {
		t.Errorf("handle changed to %q; handles are permanent", got)
	}
}

func TestAppearance(t *testing.T) {
	ctx := context.Background()
	st, path := openTemp(t)
	seedAccount(t, st, "fp")

	// A fresh account reads every field empty.
	pref, err := st.Appearance(ctx, "fp")
	if err != nil {
		t.Fatalf("appearance on a fresh account: %v", err)
	}
	if pref != (AppearancePreference{}) {
		t.Errorf("Appearance on a fresh account = %+v, want all empty", pref)
	}

	want := AppearancePreference{Board: "tournament", Pieces: "letters", Size: "large", Labels: FlagOff, Plain: FlagOn}
	if err := st.SetAppearance(ctx, "fp", want); err != nil {
		t.Fatalf("set appearance: %v", err)
	}
	st = reopen(t, st, path)
	got, err := st.Appearance(ctx, "fp")
	if err != nil || got != want {
		t.Errorf("Appearance after reopen = %+v, %v, want %+v", got, err, want)
	}

	// Unknown literals remain writable: rows are not validated, resolution is.
	retired := AppearancePreference{Board: "retired-board", Pieces: "retired-pieces", Size: "retired-size", Labels: FlagOn}
	if err := st.SetAppearance(ctx, "fp", retired); err != nil {
		t.Errorf("SetAppearance with unknown literals must still write: %v", err)
	}
	if got, _ = st.Appearance(ctx, "fp"); got != retired {
		t.Errorf("Appearance = %+v, want the literal retired values %+v", got, retired)
	}

	if err := st.SetAppearance(ctx, "ghost", want); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetAppearance for an unknown account = %v, want ErrNotFound", err)
	}
	if _, err := st.Appearance(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Appearance for an unknown account = %v, want ErrNotFound", err)
	}
	if err := st.SetAppearance(ctx, "", want); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("SetAppearance with an empty fingerprint = %v, want ErrInvalidKey", err)
	}
	if _, err := st.Appearance(ctx, ""); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Appearance with an empty fingerprint = %v, want ErrInvalidKey", err)
	}
}

// TestAppearanceRoundTripsEveryField writes each field on its own and in every
// state of the two flags, and reads it back: a flag is three states (never
// chosen, on, off), and a value that stuck as another one would silently change
// how the game looks for someone.
func TestAppearanceRoundTripsEveryField(t *testing.T) {
	ctx := context.Background()
	st, path := openTemp(t)
	seedAccount(t, st, "fp")

	var prefs []AppearancePreference
	for _, board := range []string{"", "walnut", "tournament", "slate"} {
		prefs = append(prefs, AppearancePreference{Board: board})
	}
	for _, pieces := range []string{"", "pixel", "figurine", "letters"} {
		prefs = append(prefs, AppearancePreference{Pieces: pieces})
	}
	for _, size := range []string{"", "auto", "compact", "standard", "large"} {
		prefs = append(prefs, AppearancePreference{Size: size})
	}
	for _, labels := range []Flag{FlagUnset, FlagOn, FlagOff} {
		for _, plain := range []Flag{FlagUnset, FlagOn, FlagOff} {
			prefs = append(prefs, AppearancePreference{Labels: labels, Plain: plain})
		}
	}
	prefs = append(prefs, AppearancePreference{Board: "slate", Pieces: "figurine", Size: "standard", Labels: FlagOff, Plain: FlagOn})

	for _, want := range prefs {
		if err := st.SetAppearance(ctx, "fp", want); err != nil {
			t.Fatalf("set %+v: %v", want, err)
		}
		got, err := st.Appearance(ctx, "fp")
		if err != nil || got != want {
			t.Errorf("Appearance = %+v, %v, want %+v", got, err, want)
		}
	}
	// And across a reopen, which is what a restart is.
	last := prefs[len(prefs)-1]
	st = reopen(t, st, path)
	if got, err := st.Appearance(ctx, "fp"); err != nil || got != last {
		t.Errorf("Appearance after reopen = %+v, %v, want %+v", got, err, last)
	}
}

// TestUnsetFieldsAreNullNotEmptyStrings: "never chose" is NULL in the column, so a
// later migration or query can tell it from a stored value without a
// special-cased empty string.
func TestUnsetFieldsAreNullNotEmptyStrings(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)
	seedAccount(t, st, "fp")
	if err := st.SetAppearance(ctx, "fp", AppearancePreference{Pieces: "letters"}); err != nil {
		t.Fatal(err)
	}
	var board, size sql.NullString
	var labels, plain sql.NullInt64
	if err := st.db.QueryRowContext(ctx, `SELECT board_theme, board_size, piece_labels, plain FROM accounts WHERE fingerprint = 'fp'`).
		Scan(&board, &size, &labels, &plain); err != nil {
		t.Fatal(err)
	}
	if board.Valid || size.Valid || labels.Valid || plain.Valid {
		t.Errorf("unset fields stored as board=%v size=%v labels=%v plain=%v, want NULL for all", board, size, labels, plain)
	}
}

func TestFlag(t *testing.T) {
	for _, tc := range []struct {
		f         Flag
		def, want bool
	}{
		{FlagUnset, true, true}, {FlagUnset, false, false},
		{FlagOn, false, true}, {FlagOff, true, false},
	} {
		if got := tc.f.Or(tc.def); got != tc.want {
			t.Errorf("Flag(%d).Or(%v) = %v, want %v", tc.f, tc.def, got, tc.want)
		}
	}
	if FlagOf(true) != FlagOn || FlagOf(false) != FlagOff {
		t.Error("FlagOf does not map a chosen value to on/off")
	}
}

func TestAccountErrors(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)

	if err := st.TouchAccount(ctx, "", "key", "handle", 1); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("empty fingerprint = %v, want ErrInvalidKey", err)
	}
	if _, err := st.Handle(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Handle for an unknown account = %v, want ErrNotFound", err)
	}
	if _, err := st.LoadMatch(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Errorf("LoadMatch for an unknown id = %v, want ErrNotFound", err)
	}
	if err := st.CreateMatch(ctx, MatchRow{}); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("CreateMatch with no id = %v, want ErrInvalidKey", err)
	}
}

func TestBotSeatsHaveNoAccount(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)
	seedAccount(t, st, "fp-white")

	m := sampleMatch("bot-game", "fp-white", "")
	m.BlackBot = 6
	if err := st.CreateMatch(ctx, m); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := st.LoadMatch(ctx, "bot-game")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.BlackFP != "" || got.BlackBot != 6 {
		t.Errorf("bot seat = %q/%d, want empty fingerprint and level 6", got.BlackFP, got.BlackBot)
	}
}

// TestForeignKeyIsEnforced proves the foreign_keys pragma actually took, which
// is easy to lose in a DSN edit and silently allows orphan matches.
func TestForeignKeyIsEnforced(t *testing.T) {
	st, _ := openTemp(t)
	err := st.CreateMatch(context.Background(), sampleMatch("m1", "nobody-has-this-fingerprint", ""))
	if err == nil {
		t.Error("a match referencing a missing account must be rejected")
	}
}

// TestConcurrentReadersAndOneWriter is the -race test. The single connection
// serialises everything at the driver, and this asserts the Go side adds no
// data race of its own.
func TestConcurrentReadersAndOneWriter(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)
	seedAccount(t, st, "fp-white")
	if err := st.CreateMatch(ctx, sampleMatch("m1", "fp-white", "")); err != nil {
		t.Fatalf("create: %v", err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 64)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			err := st.SaveMatch(ctx, "m1", "e2e4 e7e5", int64(180_000-i), 180_000,
				1_700_000_000_000+int64(i), 1_700_000_000_000+int64(i))
			if err != nil {
				errs <- err
				return
			}
		}
	}()
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				if _, err := st.LoadMatch(ctx, "m1"); err != nil {
					errs <- err
					return
				}
				if _, _, err := st.ActiveFor(ctx, "fp-white"); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent access: %v", err)
	}
}

func ids(rows []MatchRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}
