package identity

import (
	"strings"
	"testing"

	gossh "golang.org/x/crypto/ssh"
)

func TestSanitizeSlot(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"default", "default"},
		{"Scout", "scout"},
		{"  scout  ", "scout"},
		{"my-slot_2", "my-slot_2"},
		{"my slot", "myslot"},
		{"drop!these?chars", "dropthesechars"},
		{"", ""},
		{"!!!", ""},
		{strings.Repeat("a", 40), strings.Repeat("a", 32)},
	}
	for _, c := range cases {
		if got := SanitizeSlot(c.in); got != c.want {
			t.Errorf("SanitizeSlot(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestResolveSlot(t *testing.T) {
	if got := ResolveSlot("scout", "default"); got != "scout" {
		t.Errorf("ResolveSlot(scout) = %q", got)
	}
	if got := ResolveSlot("", "default"); got != "default" {
		t.Errorf("ResolveSlot(empty) = %q, want the default", got)
	}
	if got := ResolveSlot("!!!", "default"); got != "default" {
		t.Errorf("ResolveSlot(unsanitisable) = %q, want the default", got)
	}
}

func TestFingerprintIsStableAndDistinct(t *testing.T) {
	a := newKey(t)
	b := newKey(t)

	first, second := Fingerprint(a), Fingerprint(a)
	if first != second {
		t.Fatalf("the same key produced two fingerprints: %q then %q", first, second)
	}
	if Fingerprint(a) == Fingerprint(b) {
		t.Fatal("two different keys share a fingerprint")
	}
	if !strings.HasPrefix(Fingerprint(a), "SHA256:") {
		t.Errorf("fingerprint %q is not in the canonical format", Fingerprint(a))
	}
	if Fingerprint(nil) != "" {
		t.Error("a nil key produced a fingerprint")
	}
}

// TestProxiedUsernameRoundTrip pins protocol v1's wire format:
// <64 lowercase hex of sha256(key.Marshal())>.<slot>.
func TestProxiedUsernameRoundTrip(t *testing.T) {
	key := newKey(t)

	user, err := EncodeProxiedUsername(key, "default")
	if err != nil {
		t.Fatal(err)
	}
	if len(user) != 64+1+len("default") {
		t.Fatalf("username %q is the wrong shape", user)
	}
	if user[64] != '.' {
		t.Fatalf("username %q has no separator at offset 64", user)
	}
	if strings.ToLower(user[:64]) != user[:64] {
		t.Fatalf("the hex half of %q is not lowercase", user)
	}

	fp, slot, err := ParseProxiedUsername(user)
	if err != nil {
		t.Fatal(err)
	}
	if slot != "default" {
		t.Errorf("slot = %q", slot)
	}
	if FingerprintFromBytes(fp) != Fingerprint(key) {
		t.Error("the decoded fingerprint does not match the key's own")
	}
}

func TestEncodeProxiedUsernameRejectsBadInput(t *testing.T) {
	if _, err := EncodeProxiedUsername(nil, "default"); err == nil {
		t.Error("a nil key was encoded")
	}
	if _, err := EncodeProxiedUsername(newKey(t), "!!!"); err == nil {
		t.Error("an unsanitisable slot was encoded")
	}
}

func TestProxiedIdentityMessageIsRawSafe(t *testing.T) {
	msg := ProxiedIdentityMessage()
	if msg == "" {
		t.Fatal("the refusal message is empty")
	}
	// Raw-session messages use \r\n: no tty cooking has happened yet, so a
	// bare \n leaves the next line indented to wherever the last one ended.
	for _, line := range strings.Split(strings.TrimSuffix(msg, "\r\n"), "\r\n") {
		if strings.Contains(line, "\n") {
			t.Fatalf("message contains a bare newline: %q", msg)
		}
	}
	if !strings.HasSuffix(msg, "\r\n") {
		t.Fatalf("message does not end with CRLF: %q", msg)
	}
}

func TestMarshalAuthorizedKeyRoundTrip(t *testing.T) {
	key := newKey(t)
	line := string(gossh.MarshalAuthorizedKey(key))

	parsed, _, _, _, err := gossh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	if Fingerprint(parsed) != Fingerprint(key) {
		t.Error("an authorized_keys round trip changed the fingerprint")
	}
}
