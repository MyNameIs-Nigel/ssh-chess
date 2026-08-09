package handle

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// TestGenerateAllPairsAreClean is the test that lets GAMBIT have no moderation
// package at all.
//
// Every handle a player can ever be given is one of these pairs, so checking
// all of them is exhaustive rather than representative — which is precisely
// the property that a player-chosen name cannot have, and the reason the
// design forbids one (docs/00-concept-and-scope.md). Mirrors ssh-farm's
// TestGenerateAllPairsPassFilter.
func TestGenerateAllPairsAreClean(t *testing.T) {
	blocked := loadBlocked(t)
	pairs := 0
	for _, adj := range defaultWords.adjectives {
		for _, noun := range defaultWords.nouns {
			pairs++
			name := strings.ToUpper(adj + " " + noun)
			lower := strings.ToLower(name)
			joined := strings.ReplaceAll(lower, " ", "")
			for _, bad := range blocked {
				if strings.Contains(lower, bad) {
					t.Errorf("handle %q contains %q", name, bad)
				}
				// The join is where an accidental word appears: an adjective
				// ending in S in front of a noun starting with HIT would read
				// as one when the space is ignored.
				if strings.Contains(joined, bad) {
					t.Errorf("handle %q contains %q once the space is ignored", name, bad)
				}
			}
		}
	}
	if pairs < 400 {
		t.Errorf("only %d handle pairs; the space is too small to feel personal", pairs)
	}
	t.Logf("checked %d pairs against %d blocked substrings", pairs, len(blocked))
}

func loadBlocked(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/blocked-substrings.txt")
	if err != nil {
		t.Fatalf("read blocked substrings: %v", err)
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, strings.ToLower(line))
	}
	if len(out) == 0 {
		t.Fatal("blocked-substrings.txt is empty")
	}
	return out
}

// TestForIsStable pins a handful of handles by value. Handles are permanent —
// a player's name must not change under them because a word list was
// reordered — so these are a deliberate tripwire on the word lists, not
// incidental fixtures. If this fails because you added a word, you have
// renamed every existing player, and that is the decision to think about.
func TestForIsStable(t *testing.T) {
	for _, tc := range []struct{ fingerprint, want string }{
		{"SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG", "WANDERING KNIGHT #CDEFG"},
		{"SHA256:0000000000000000000000000000000000000000000", "NOBLE SENTINEL #00000"},
		{"", "CALM FORK #"},
	} {
		if got := For(tc.fingerprint); got != tc.want {
			t.Errorf("For(%q) = %q, want %q", tc.fingerprint, got, tc.want)
		}
	}
}

func TestForIsDeterministic(t *testing.T) {
	const fp = "SHA256:Zm9vYmFyYmF6cXV4"
	first := For(fp)
	for i := 0; i < 100; i++ {
		if got := For(fp); got != first {
			t.Fatalf("For is not deterministic: %q then %q", first, got)
		}
	}
	if other := For(fp + "x"); other == first {
		t.Error("two different fingerprints produced the same handle")
	}
}

func TestNameAndSuffixCompose(t *testing.T) {
	const fp = "SHA256:Zm9vYmFyYmF6cXV4"
	if got, want := For(fp), Name(fp)+" #"+Suffix(fp); got != want {
		t.Errorf("For = %q, want Name + suffix = %q", got, want)
	}
}

func TestSuffix(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"SHA256:abcdefgh", "cdefgh"[1:]},
		{"abcde", "abcde"},
		{"abcd", "abcd"},
		{"", ""},
	} {
		if got := Suffix(tc.in); got != tc.want {
			t.Errorf("Suffix(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNameIsUppercase(t *testing.T) {
	got := Name("SHA256:whatever")
	if got != strings.ToUpper(got) {
		t.Errorf("Name = %q, want uppercase", got)
	}
	if strings.Count(got, " ") != 1 {
		t.Errorf("Name = %q, want exactly two words", got)
	}
}

func TestLoadWordsRejectsBadFiles(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{"not toml", "this is not toml at all ]["},
		{"no adjectives", "noun = [\"ROOK\"]\n"},
		{"no nouns", "adjective = [\"IRON\"]\n"},
		{"empty", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{"handles.toml": &fstest.MapFile{Data: []byte(tc.content)}}
			if _, err := loadWords(fsys, "handles.toml"); err == nil {
				t.Error("loadWords must reject this file")
			}
		})
	}
	if _, err := loadWords(fstest.MapFS{}, "handles.toml"); err == nil {
		t.Error("loadWords must fail when the file is missing")
	}
}

// TestWordListsAreWellFormed guards the content itself: duplicates would skew
// the distribution, and lowercase or padded entries would produce handles that
// do not match the uppercase convention.
func TestWordListsAreWellFormed(t *testing.T) {
	for _, list := range []struct {
		name  string
		words []string
	}{
		{"adjective", defaultWords.adjectives},
		{"noun", defaultWords.nouns},
	} {
		seen := map[string]bool{}
		for _, w := range list.words {
			if w != strings.ToUpper(w) {
				t.Errorf("%s %q is not uppercase", list.name, w)
			}
			if w != strings.TrimSpace(w) || strings.ContainsAny(w, " \t") {
				t.Errorf("%s %q must be a single unpadded word", list.name, w)
			}
			if seen[w] {
				t.Errorf("%s %q appears twice", list.name, w)
			}
			seen[w] = true
		}
	}
}
