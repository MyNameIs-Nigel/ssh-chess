package server

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/wish/v2/testsession"
	"github.com/charmbracelet/ssh"
	gossh "golang.org/x/crypto/ssh"

	"github.com/mynameis-nigel/ssh-chess/internal/config"
	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	applog "github.com/mynameis-nigel/ssh-chess/internal/log"
	"github.com/mynameis-nigel/ssh-chess/internal/tui"
	"github.com/mynameis-nigel/ssh-chess/internal/version"
)

func testConfig(t *testing.T) config.Config {
	t.Helper()
	dir := t.TempDir()
	return config.Config{
		ListenHost:          "127.0.0.1",
		HostKeyPath:         filepath.Join(dir, "host_key"),
		DBPath:              filepath.Join(dir, "chess.db"),
		IdleTimeout:         time.Hour,
		MaxSessionsPerKey:   2,
		MaxConnections:      10,
		RateLimitPerSecond:  100,
		RateLimitBurst:      50,
		RateLimitMaxEntries: 100,
		DefaultSlot:         "default",
		AutosaveInterval:    10 * time.Second,
		Theme:               "phosphor",
		BoardTheme:          "match",
		BoardSize:           "auto",
	}
}

func testServer(t *testing.T, cfg config.Config, proxyKeys []ssh.PublicKey) (*Server, string) {
	t.Helper()
	srv, err := New(cfg, applog.New("error", "text"), identity.NewResolver(cfg.DefaultSlot, proxyKeys), tui.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	return srv, testsession.Listen(t, srv.ssh)
}

func newKeyPair(t *testing.T) (ssh.PublicKey, gossh.Signer) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := gossh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := gossh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return sshPub, signer
}

func clientConfig(user string, signer gossh.Signer) *gossh.ClientConfig {
	return &gossh.ClientConfig{
		User:            user,
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(signer)},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
}

// TestServerVersionBanner: the raw SSH version-exchange banner embeds this
// game's fleet version so the arcade router's health-check prober can read it
// live (../../ssh-arcadelobby/docs/03-games-registry-and-health.md) instead of
// a hand-maintained games.toml field.
//
// The dial is raw TCP, not an SSH handshake, because that is exactly what the
// prober does. This is a fleet contract, not an internal detail.
func TestServerVersionBanner(t *testing.T) {
	_, addr := testServer(t, testConfig(t), nil)

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	want := "SSH-2.0-" + version.Version
	if got := strings.TrimRight(line, "\r\n"); !strings.HasPrefix(got, want) {
		t.Fatalf("banner = %q, want prefix %q", got, want)
	}
}

// TestNoPTYExitsZero: a scripted connection is not an error, it is just not a
// game. Exiting non-zero would make every `ssh host` in a shell script look
// like a failure.
func TestNoPTYExitsZero(t *testing.T) {
	_, addr := testServer(t, testConfig(t), nil)
	_, signer := newKeyPair(t)

	sess, err := testsession.NewClientSession(t, addr, clientConfig("scout", signer))
	if err != nil {
		t.Fatal(err)
	}
	out, err := sess.Output("")
	if err != nil {
		t.Fatalf("a session with no PTY exited non-zero: %v", err)
	}
	if !strings.Contains(string(out), "interactive terminal") {
		t.Fatalf("output = %q, want the interactive-terminal message", out)
	}
	if !strings.Contains(string(out), "\r\n") {
		t.Errorf("raw-session message %q does not use CRLF — no tty cooking has happened yet", out)
	}
}

// TestPerKeySessionCapsKeyOnTheResolvedPlayer is the regression test for
// obligation 2 of ../../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md.
//
// Every arcade player arrives on the *router's* key. If the session cap keyed
// on that wire key they would share one bucket, and with a cap of 1 the second
// player through the lobby would be refused for no reason they could see. The
// limiter takes the resolver for exactly this.
func TestPerKeySessionCapsKeyOnTheResolvedPlayer(t *testing.T) {
	proxy, _ := newKeyPair(t)
	playerA, _ := newKeyPair(t)
	playerB, _ := newKeyPair(t)

	resolver := identity.NewResolver("default", []ssh.PublicKey{proxy})
	limits := NewSessionLimits(10, 1, resolver)

	userA, err := identity.EncodeProxiedUsername(playerA, "default")
	if err != nil {
		t.Fatal(err)
	}
	userB, err := identity.EncodeProxiedUsername(playerB, "default")
	if err != nil {
		t.Fatal(err)
	}

	fpA := resolveFingerprint(t, resolver, userA, proxy)
	fpB := resolveFingerprint(t, resolver, userB, proxy)
	if fpA == fpB {
		t.Fatal("two players through one proxy key resolved to the same fingerprint")
	}

	if !limits.acquire(fpA) {
		t.Fatal("the first player was refused")
	}
	if !limits.acquire(fpB) {
		t.Fatal("the second player was refused with max-per-key 1 — the cap is keyed on the " +
			"router's wire key, not the resolved player")
	}
	// The same player twice is correctly refused at a cap of 1.
	if limits.acquire(fpA) {
		t.Fatal("a third session for the first player was admitted past the cap")
	}

	limits.release(fpA)
	if !limits.acquire(fpA) {
		t.Fatal("a slot was not released")
	}
}

func TestGlobalConnectionCap(t *testing.T) {
	limits := NewSessionLimits(2, 5, identity.NewResolver("default", nil))
	if !limits.acquire("a") || !limits.acquire("b") {
		t.Fatal("the first two connections were refused")
	}
	if limits.acquire("c") {
		t.Fatal("a third connection was admitted past the global cap")
	}
	limits.release("a")
	if !limits.acquire("c") {
		t.Fatal("a global slot was not released")
	}
}

func resolveFingerprint(t *testing.T, r *identity.Resolver, user string, key ssh.PublicKey) string {
	t.Helper()
	got, err := r.Resolve(sessionStub{user: user, key: key})
	if err != nil {
		t.Fatal(err)
	}
	return got.Identity.Fingerprint
}

type sessionStub struct {
	user string
	key  ssh.PublicKey
}

func (s sessionStub) User() string             { return s.user }
func (s sessionStub) PublicKey() ssh.PublicKey { return s.key }
func (s sessionStub) Environ() []string        { return nil }

func TestNewRejectsAnUnknownTheme(t *testing.T) {
	cfg := testConfig(t)
	cfg.Theme = "solarized"
	if _, err := New(cfg, applog.New("error", "text"), identity.NewResolver("default", nil), tui.Deps{}); err == nil {
		t.Fatal("a server was built with an unregistered theme")
	}
}

// TestShutdownHooksRunInOrder matters more than it looks: from phase2/02 the
// hooks are what flush every live match on SIGTERM, and app.Run deliberately
// runs them *before* srv.Shutdown so saves land while the listener is still up.
func TestShutdownHooksRunInOrder(t *testing.T) {
	shutdownMu.Lock()
	saved := shutdowns
	shutdowns = nil
	shutdownMu.Unlock()
	t.Cleanup(func() {
		shutdownMu.Lock()
		shutdowns = saved
		shutdownMu.Unlock()
	})

	var order []string
	RegisterShutdownHook(func(context.Context) error { order = append(order, "first"); return nil })
	RegisterShutdownHook(func(context.Context) error { order = append(order, "second"); return nil })

	if err := RunShutdownHooks(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "first,second" {
		t.Fatalf("hooks ran in order %v, want registration order", order)
	}
}

func TestShutdownHookErrorStopsTheChain(t *testing.T) {
	shutdownMu.Lock()
	saved := shutdowns
	shutdowns = nil
	shutdownMu.Unlock()
	t.Cleanup(func() {
		shutdownMu.Lock()
		shutdowns = saved
		shutdownMu.Unlock()
	})

	ran := false
	RegisterShutdownHook(func(context.Context) error { return errBoom })
	RegisterShutdownHook(func(context.Context) error { ran = true; return nil })

	if err := RunShutdownHooks(context.Background()); err == nil {
		t.Fatal("a failing hook was swallowed")
	}
	if ran {
		t.Error("a later hook ran after an earlier one failed")
	}
}

var errBoom = errors.New("boom")
