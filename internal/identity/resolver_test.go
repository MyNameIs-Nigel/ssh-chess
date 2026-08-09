package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/ssh"
	gossh "golang.org/x/crypto/ssh"
)

// fakeSession supplies the three fields identity resolution reads.
type fakeSession struct {
	user string
	key  ssh.PublicKey
	env  []string
}

func (f fakeSession) User() string             { return f.user }
func (f fakeSession) PublicKey() ssh.PublicKey { return f.key }
func (f fakeSession) Environ() []string        { return f.env }

func newKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := gossh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestResolveDirect(t *testing.T) {
	key := newKey(t)
	r := NewResolver("default", nil)

	got, err := r.Resolve(fakeSession{user: "scout", key: key})
	if err != nil {
		t.Fatal(err)
	}
	if got.Proxied {
		t.Error("a connection with no configured proxy keys was treated as proxied")
	}
	if got.Identity.Fingerprint != Fingerprint(key) {
		t.Errorf("fingerprint = %q, want the key's own", got.Identity.Fingerprint)
	}
	if got.Identity.Slot != "scout" {
		t.Errorf("slot = %q, want scout", got.Identity.Slot)
	}
	if got.PublicKey == "" {
		t.Error("no authorized_keys line was captured")
	}
}

func TestResolveDirectFallsBackToDefaultSlot(t *testing.T) {
	r := NewResolver("default", nil)

	got, err := r.Resolve(fakeSession{user: "", key: newKey(t)})
	if err != nil {
		t.Fatal(err)
	}
	if got.Identity.Slot != "default" {
		t.Errorf("slot = %q, want default", got.Identity.Slot)
	}
}

func TestResolveProxied(t *testing.T) {
	proxy := newKey(t)
	player := newKey(t)
	r := NewResolver("default", []ssh.PublicKey{proxy})

	user, err := EncodeProxiedUsername(player, "default")
	if err != nil {
		t.Fatal(err)
	}
	playerLine := string(gossh.MarshalAuthorizedKey(player))

	got, err := r.Resolve(fakeSession{
		user: user, key: proxy,
		env: []string{"ARCADE_PLAYER_KEY=" + playerLine, "TERM=xterm"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Proxied {
		t.Error("a connection on the proxy key was not treated as proxied")
	}
	if got.Identity.Fingerprint != Fingerprint(player) {
		t.Error("the resolved fingerprint is not the player's")
	}
	if got.Identity.Fingerprint == Fingerprint(proxy) {
		t.Fatal("the resolved fingerprint is the router's — every arcade player would share one account")
	}
	if got.PublicKey != playerLine {
		t.Errorf("PublicKey = %q, want the forwarded player key", got.PublicKey)
	}
}

// TestResolveProxiedWithoutPlayerKeyEnv: ARCADE_PLAYER_KEY is forwarded when
// the router has it, and its absence must never be fatal. The fingerprint
// comes from the username either way.
func TestResolveProxiedWithoutPlayerKeyEnv(t *testing.T) {
	proxy := newKey(t)
	player := newKey(t)
	r := NewResolver("default", []ssh.PublicKey{proxy})

	user, err := EncodeProxiedUsername(player, "default")
	if err != nil {
		t.Fatal(err)
	}

	got, err := r.Resolve(fakeSession{user: user, key: proxy})
	if err != nil {
		t.Fatalf("a proxied session with no ARCADE_PLAYER_KEY was refused: %v", err)
	}
	if got.Identity.Fingerprint != Fingerprint(player) {
		t.Error("the resolved fingerprint is not the player's")
	}
	if got.PublicKey == "" {
		t.Error("PublicKey is empty — it should fall back to the wire key")
	}
}

// TestMalformedProxiedUsernameNeverFallsBackToDirect is the security test in
// this file.
//
// If a malformed username fell through to direct resolution, the fingerprint
// would be taken from the *wire* key — which on a proxied session is the
// router's own. Every player on the arcade would collapse onto one shared
// account. It has to be a hard failure, every time.
func TestMalformedProxiedUsernameNeverFallsBackToDirect(t *testing.T) {
	proxy := newKey(t)
	r := NewResolver("default", []ssh.PublicKey{proxy})
	proxyFingerprint := Fingerprint(proxy)

	cases := []struct {
		name string
		user string
	}{
		{"empty", ""},
		{"too short", "abc"},
		{"no separator", strings.Repeat("a", 65)},
		{"separator in the wrong place", strings.Repeat("a", 63) + ".x"},
		{"non-hex fingerprint", strings.Repeat("z", 64) + ".default"},
		{"uppercase hex", strings.Repeat("A", 64) + ".default"},
		{"empty slot", strings.Repeat("a", 64) + "."},
		{"slot needing sanitising", strings.Repeat("a", 64) + ".Bad Slot!"},
		{"far too long", strings.Repeat("a", 64) + "." + strings.Repeat("s", 40)},
		{"a plain username", "scout"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := r.Resolve(fakeSession{user: c.user, key: proxy})
			if err == nil {
				t.Fatalf("resolved to %q instead of failing", got.Identity.Fingerprint)
			}
			if !errors.Is(err, ErrProxiedIdentity) {
				t.Fatalf("error = %v, want ErrProxiedIdentity", err)
			}
			if !IsProxiedIdentityError(err) {
				t.Error("IsProxiedIdentityError disagrees with errors.Is")
			}
			if got.Identity.Fingerprint == proxyFingerprint {
				t.Fatal("resolution fell back to the router's own key")
			}
			if got.Identity.Fingerprint != "" {
				t.Fatalf("a failed resolution returned an identity: %q", got.Identity.Fingerprint)
			}
		})
	}
}

// TestUnknownKeyIsDirect: a key that is not a configured proxy key is a
// player, however proxy-shaped their username looks. Only an exact match on
// the marshalled key bytes makes a session proxied.
func TestUnknownKeyIsDirect(t *testing.T) {
	proxy := newKey(t)
	stranger := newKey(t)
	player := newKey(t)
	r := NewResolver("default", []ssh.PublicKey{proxy})

	user, err := EncodeProxiedUsername(player, "default")
	if err != nil {
		t.Fatal(err)
	}

	got, err := r.Resolve(fakeSession{user: user, key: stranger})
	if err != nil {
		t.Fatal(err)
	}
	if got.Proxied {
		t.Fatal("an unknown key was trusted as a proxy — anybody could then impersonate anybody")
	}
	if got.Identity.Fingerprint != Fingerprint(stranger) {
		t.Error("the identity is not the connecting key's own")
	}
	if got.Identity.Fingerprint == Fingerprint(player) {
		t.Fatal("a stranger claimed another player's identity through the username")
	}
}

func TestResolveRequiresAKey(t *testing.T) {
	r := NewResolver("default", nil)
	if _, err := r.Resolve(fakeSession{user: "scout"}); err == nil {
		t.Fatal("a session with no public key resolved")
	}
}

// TestDirectAndProxiedAgree is what makes an arcade player and a direct-SSH
// player the same person: the same key must resolve to the same account down
// both paths.
func TestDirectAndProxiedAgree(t *testing.T) {
	proxy := newKey(t)
	player := newKey(t)

	direct := NewResolver("default", nil)
	viaArcade := NewResolver("default", []ssh.PublicKey{proxy})

	user, err := EncodeProxiedUsername(player, "default")
	if err != nil {
		t.Fatal(err)
	}

	a, err := direct.Resolve(fakeSession{user: "default", key: player})
	if err != nil {
		t.Fatal(err)
	}
	b, err := viaArcade.Resolve(fakeSession{user: user, key: proxy})
	if err != nil {
		t.Fatal(err)
	}

	if a.Identity != b.Identity {
		t.Fatalf("direct resolved to %+v, proxied to %+v — they must be the same account",
			a.Identity, b.Identity)
	}
}

func TestLoadProxyKeys(t *testing.T) {
	if keys, err := LoadProxyKeys(""); err != nil || keys != nil {
		t.Fatalf("LoadProxyKeys(\"\") = %v/%v, want no keys and no error — that is the dev default",
			keys, err)
	}
	if _, err := LoadProxyKeys("/nonexistent/proxy_keys"); err == nil {
		t.Fatal("a missing proxy-keys file was accepted")
	}
}
