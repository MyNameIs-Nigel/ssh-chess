package server

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	applog "github.com/mynameis-nigel/ssh-chess/internal/log"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui"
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
	if state.appearance.Chrome.Name != srv.cfg.Theme {
		t.Errorf("a fresh account resolved theme %q, want CHESS_THEME (%q)", state.appearance.Chrome.Name, srv.cfg.Theme)
	}
	if state.handle == "" {
		t.Error("no handle was generated for the account")
	}
}

// TestAStoredThemeSurvivesIntoTheNextSession is the acceptance criterion for
// persistence: not a reconnect of a live session, but a second, independent
// arrival on the same key. This is what makes the choice feel like a setting
// rather than a session toggle.
func TestAStoredThemeSurvivesIntoTheNextSession(t *testing.T) {
	srv, st := storeServer(t)

	// First session: the account exists, and the player picks a theme.
	first := connect(t, srv)
	if first.appearance.Chrome.Name != srv.cfg.Theme {
		t.Fatalf("setup: fresh session had theme %q, want %q", first.appearance.Chrome.Name, srv.cfg.Theme)
	}
	const chosen = "ivory"
	if chosen == srv.cfg.Theme {
		t.Fatalf("this test is vacuous unless the chosen theme differs from CHESS_THEME (%q)", srv.cfg.Theme)
	}
	if err := st.SetTheme(context.Background(), accountFP, chosen); err != nil {
		t.Fatalf("set theme: %v", err)
	}

	// Second session, same key, nothing carried over in memory.
	second := connect(t, srv)
	if second.appearance.Chrome.Name != chosen {
		t.Errorf("the second session resolved %q, want the stored %q — the choice did not persist",
			second.appearance.Chrome.Name, chosen)
	}
}

// TestARetiredThemeNameFallsBackToTheConfiguredOne. The stored value is a plain
// name on purpose, so a theme dropped in a release leaves rows pointing at
// nothing. That must cost the player their colour scheme and nothing else —
// never a failed login.
func TestARetiredThemeNameFallsBackToTheConfiguredOne(t *testing.T) {
	srv, st := storeServer(t)
	connect(t, srv) // create the account

	if err := st.SetTheme(context.Background(), accountFP, "solarized-retired-in-2.0"); err != nil {
		t.Fatalf("set theme: %v", err)
	}

	state := connect(t, srv)
	if state.appearance.Chrome.Name != srv.cfg.Theme {
		t.Errorf("a retired theme resolved to %q, want the fallback %q", state.appearance.Chrome.Name, srv.cfg.Theme)
	}
	if state.handle == "" {
		t.Error("a retired theme name cost the player their handle as well")
	}
}

// TestAnEmptyStoredThemeFallsBackToo covers the other shape of "never chose":
// a row whose theme column is empty rather than absent.
func TestAnEmptyStoredThemeFallsBackToo(t *testing.T) {
	srv, st := storeServer(t)
	connect(t, srv)

	if err := st.SetTheme(context.Background(), accountFP, ""); err != nil {
		t.Fatalf("set theme: %v", err)
	}

	if got := connect(t, srv).appearance.Chrome.Name; got != srv.cfg.Theme {
		t.Errorf("an empty stored theme resolved to %q, want %q", got, srv.cfg.Theme)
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
	if state.appearance.Chrome.Name != cfg.Theme {
		t.Errorf("a session without a store got theme %q, want %q", state.appearance.Chrome.Name, cfg.Theme)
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
