package identity

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/ssh"
)

func TestTrustedGuestsAreAlwaysKeyRequired(t *testing.T) {
	proxy := newKey(t)
	player := newKey(t)
	r := NewResolver("default", []ssh.PublicKey{proxy})
	for _, user := range []string{"guest." + strings.Repeat("a", 32), "guest.bad", "guest."} {
		if _, err := r.Resolve(fakeSession{user: user, key: proxy}); !errors.Is(err, ErrGuestRequiresKey) {
			t.Fatalf("guest %q: %v", user, err)
		}
	}
	result, err := r.Resolve(fakeSession{user: "guest." + strings.Repeat("a", 32), key: player})
	if err != nil || result.Identity.Fingerprint != Fingerprint(player) || result.Proxied {
		t.Fatal("direct keyed username treated as guest", err)
	}
}
