package server

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"charm.land/wish/v2/testsession"
	"github.com/charmbracelet/ssh"

	"github.com/mynameis-nigel/ssh-chess/internal/identity"
)

func TestTrustedGuestRefusedBeforeAccountOrMatch(t *testing.T) {
	srv, _ := storeServer(t)
	proxy, signer := newKeyPair(t)
	srv.identity = identity.NewResolver("default", []ssh.PublicKey{proxy})
	// New's limiter owns its original resolver; rebuild with the same real store.
	cfg := srv.cfg
	rebuilt, err := New(cfg, srv.logger, srv.identity, srv.deps)
	if err != nil {
		t.Fatal(err)
	}
	addr := testsession.Listen(t, rebuilt.ssh)
	noAuth := clientConfig("guest", signer)
	noAuth.Auth = nil
	if _, err := testsession.NewClientSession(t, addr, noAuth); err == nil {
		t.Fatal("direct anonymous client admitted")
	}
	for _, user := range []string{"guest." + strings.Repeat("a", 32), "guest.bad"} {
		session, err := testsession.NewClientSession(t, addr, clientConfig(user, signer))
		if err != nil {
			t.Fatal(err)
		}
		if err = session.RequestPty("xterm", 24, 80, nil); err != nil {
			t.Fatal(err)
		}
		out, err := session.Output("")
		if err == nil || string(out) != identity.GuestRequiresKeyMessage() {
			t.Fatalf("guest refusal: %q %v", out, err)
		}
		session.Close()
	}
	db, err := sql.Open("sqlite", cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, table := range []string{"accounts", "matches"} {
		var n int
		if err = db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s has %d rows: %v", table, n, err)
		}
	}
}

type contextBase struct {
	ssh.Context
	base context.Context
}

func (c contextBase) Value(key any) any { return c.base.Value(key) }
func TestShellStateIsIsolatedBetweenChannels(t *testing.T) {
	type key struct{}
	shared := shellSession{ctx: contextBase{base: t.Context()}}
	var scopes []ssh.Context
	handler := scopeSession()(func(s ssh.Session) { scopes = append(scopes, s.Context()); s.Context().SetValue(key{}, len(scopes)) })
	handler(shared)
	handler(shared)
	if scopes[0].Value(key{}) != 1 || scopes[1].Value(key{}) != 2 {
		t.Fatal("shell state shared")
	}
}
