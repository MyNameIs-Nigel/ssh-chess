package server

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	applog "github.com/mynameis-nigel/ssh-chess/internal/log"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// A player's theme is stored as a plain name and resolved on every connection,
// which is what makes retiring a theme safe (docs/phase2/04). These tests drive
// openAccount — the function attachSession calls — against a real store, so
// they exercise the path a real session takes rather than a paraphrase of it.

const (
	accountFP  = "SHA256:theme-tester"
	accountKey = "ssh-ed25519 AAAAC3Nz theme-tester"
)

// storeServer builds a server whose Deps carry a real store on disk.
func storeServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	cfg := testConfig(t)
	cfg.DBPath = filepath.Join(t.TempDir(), "chess.db")

	st, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv, err := New(cfg, applog.New("error", "text"), identity.NewResolver(cfg.DefaultSlot, nil), tui.Deps{Store: st})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv, st
}

// connect is one session's worth of account opening: what attachSession does
// between resolving identity and handing the model over.
func connect(t *testing.T, srv *Server) *sessionState {
	t.Helper()
	state := &sessionState{
		id:         identity.SessionIdentity{Fingerprint: accountFP, Slot: "default"},
		appearance: srv.defaultAppearance(),
	}
	srv.openAccount(context.Background(), state, state.id, accountKey)
	return state
}

// TestAnAccountWithNoStoredThemeGetsTheConfiguredOne — the first connection a
// key ever makes.
func TestAnAccountWithNoStoredThemeGetsTheConfiguredOne(t *testing.T) {
	srv, _ := storeServer(t)

	state := connect(t, srv)
	if state.appearance != srv.defaultAppearance() {
		t.Errorf("a fresh account resolved %s, want the configured default %s", summary(state.appearance), summary(srv.defaultAppearance()))
	}
	if state.handle == "" {
		t.Error("no handle was generated for the account")
	}
}

// TestAStoredChoiceSurvivesIntoTheNextSession is the acceptance criterion for
// persistence: not a reconnect of a live session, but a second, independent
// arrival on the same key. This is what makes the choice feel like a setting
// rather than a session toggle.
func TestAStoredChoiceSurvivesIntoTheNextSession(t *testing.T) {
	srv, st := storeServer(t)

	// First session: the account exists, and the player picks a board.
	first := connect(t, srv)
	const chosen = "tournament"
	if first.appearance.Board.Name == chosen {
		t.Fatalf("this test is vacuous unless the chosen board differs from the configured one (%q)", chosen)
	}
	if err := st.SetAppearance(context.Background(), accountFP, store.AppearancePreference{Board: chosen, Plain: store.FlagOn}); err != nil {
		t.Fatalf("set appearance: %v", err)
	}

	// Second session, same key, nothing carried over in memory.
	second := connect(t, srv)
	if second.appearance.Board.Name != chosen || !second.appearance.Plain() {
		t.Errorf("the second session resolved %s, want the stored %s plain — the choice did not persist",
			summary(second.appearance), chosen)
	}
	if second.pref.Board != chosen {
		t.Errorf("the session's preference = %+v, want the literal stored board", second.pref)
	}
}

// TestARetiredBoardNameFallsBackToTheConfiguredOne. The stored value is a plain
// name on purpose, so a name dropped in a release leaves rows pointing at
// nothing. That must cost the player their palette and nothing else — never a
// failed login.
func TestARetiredBoardNameFallsBackToTheConfiguredOne(t *testing.T) {
	srv, st := storeServer(t)
	connect(t, srv) // create the account

	if err := st.SetAppearance(context.Background(), accountFP, store.AppearancePreference{Board: "solarized-retired-in-2.0", Pieces: "letters"}); err != nil {
		t.Fatalf("set appearance: %v", err)
	}

	state := connect(t, srv)
	if state.appearance.Board.Name != srv.defaultAppearance().Board.Name {
		t.Errorf("a retired board resolved to %q, want the fallback %q", state.appearance.Board.Name, srv.defaultAppearance().Board.Name)
	}
	if state.appearance.Pieces != theme.PieceLetters {
		t.Error("an unknown board cost the player their piece style as well")
	}
	if state.handle == "" {
		t.Error("a retired board name cost the player their handle as well")
	}
}

// TestAnEmptyStoredBoardFallsBackToo covers the other shape of "never chose": a
// row whose column is empty rather than absent.
func TestAnEmptyStoredBoardFallsBackToo(t *testing.T) {
	srv, st := storeServer(t)
	connect(t, srv)

	if err := st.SetAppearance(context.Background(), accountFP, store.AppearancePreference{}); err != nil {
		t.Fatalf("set appearance: %v", err)
	}

	if got := connect(t, srv).appearance; got != srv.defaultAppearance() {
		t.Errorf("an empty stored preference resolved %s, want %s", summary(got), summary(srv.defaultAppearance()))
	}
}

// TestPlayerStatsReachTheSession: what the Profile page states beyond the record
// is read when the account is opened, so the page never has to ask the database a
// question mid-keystroke.
func TestPlayerStatsReachTheSession(t *testing.T) {
	srv, st := storeServer(t)
	first := connect(t, srv)
	if first.stats.FirstSeen == 0 || first.stats.Favourite != "" || first.stats.LongestMoves != 0 {
		t.Errorf("a new account's stats = %+v, want only its first-seen time", first.stats)
	}

	if err := st.CreateMatch(context.Background(), store.MatchRow{
		ID: "m1", WhiteFP: accountFP, BlackBot: 2, TimeControl: "blitz-3-2", Moves: "e2e4 e7e5 g1f3",
		WhiteMs: 1, BlackMs: 1, TurnStartedAtMs: 1, LastSeenAtMs: 1, StartedAt: 10, EndedAt: 20, Result: "1-0", Termination: "checkmate",
	}); err != nil {
		t.Fatal(err)
	}
	second := connect(t, srv)
	if second.stats.Favourite != "blitz-3-2" || second.stats.LongestMoves != 2 {
		t.Errorf("stats = %+v, want favourite blitz-3-2 and a 2-move longest game", second.stats)
	}
}

// TestAccountOpeningIsNeverFatal: a session with no store at all still gets a
// handle and a theme. A database outage should cost a player their resume card,
// not their connection.
func TestAccountOpeningIsNeverFatal(t *testing.T) {
	cfg := testConfig(t)
	srv, err := New(cfg, applog.New("error", "text"), identity.NewResolver("default", nil), tui.Deps{})
	if err != nil {
		t.Fatal(err)
	}

	state := &sessionState{
		id:         identity.SessionIdentity{Fingerprint: accountFP, Slot: "default"},
		appearance: srv.defaultAppearance(),
	}
	srv.openAccount(context.Background(), state, state.id, accountKey)

	if state.handle == "" {
		t.Error("a session without a store got no handle")
	}
	if state.appearance != srv.defaultAppearance() {
		t.Errorf("a session without a store got %s, want the configured default %s", summary(state.appearance), summary(srv.defaultAppearance()))
	}
	if state.resumeID != "" {
		t.Errorf("a session without a store was offered a resume: %q", state.resumeID)
	}
}

// TestTheSameKeyKeepsOneHandle — the handle is generated from the fingerprint,
// so it must be stable across sessions without being stored and read back.
func TestTheSameKeyKeepsOneHandle(t *testing.T) {
	srv, _ := storeServer(t)

	first := connect(t, srv).handle
	second := connect(t, srv).handle
	if first != second {
		t.Errorf("the same key produced handles %q then %q", first, second)
	}
	if got, err := srv.deps.Store.Handle(context.Background(), accountFP); err != nil {
		t.Errorf("read handle: %v", err)
	} else if got != first {
		t.Errorf("stored handle %q does not match the generated %q", got, first)
	}
}
