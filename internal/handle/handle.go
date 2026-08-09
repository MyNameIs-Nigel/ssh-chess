// Package handle turns an SSH key fingerprint into the public name a player
// is known by: "IRON BISHOP #7fq3".
//
// Handles are generated, never chosen. That is a deliberate design decision
// rather than a shortcut (docs/00-concept-and-scope.md): a name nobody picks
// needs no denylist, no rename flow, no report button and no appeals process,
// which is the whole of ssh-farm's internal/moderation package that GAMBIT
// does not have to have. The cost is that the word lists must be safe by
// construction — every adjective x noun pair, not just the plausible ones —
// and handle_test.go checks all of them.
//
// A handle is deterministic and permanent for the life of the key. The
// accounts.handle column is a denormalised copy for querying, written once on
// first sight and never updated.
package handle

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/mynameis-nigel/ssh-chess/data"
)

// suffixLen is how many trailing characters of the fingerprint are shown.
//
// Five base64 characters is about 30 bits: collisions are rare, and harmless
// when they happen, because the suffix disambiguates rather than identifies.
// What it buys is that impersonating another player's displayed name is
// pointless — the suffix will not match.
const suffixLen = 5

type wordsFile struct {
	Adjectives []string `toml:"adjective"`
	Nouns      []string `toml:"noun"`
}

// words is the pure word-list type Name draws from. Tests build one from a
// fixture without touching the embedded production file.
type words struct {
	adjectives []string
	nouns      []string
}

func newWords(adjectives, nouns []string) (*words, error) {
	if len(adjectives) == 0 || len(nouns) == 0 {
		return nil, fmt.Errorf("handle: word lists need at least one adjective and one noun")
	}
	return &words{adjectives: adjectives, nouns: nouns}, nil
}

func loadWords(fsys fs.FS, name string) (*words, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("handle: read %s: %w", name, err)
	}
	var f wordsFile
	if err := toml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("handle: parse %s: %w", name, err)
	}
	return newWords(f.Adjectives, f.Nouns)
}

// name derives the stable "<ADJECTIVE> <NOUN>" for a fingerprint.
func (w *words) name(fingerprint string) string {
	h := sha256.Sum256([]byte(fingerprint))
	adj := w.adjectives[int(h[0])%len(w.adjectives)]
	noun := w.nouns[int(h[1])%len(w.nouns)]
	return strings.ToUpper(adj + " " + noun)
}

var defaultWords = mustLoadDefaultWords()

func mustLoadDefaultWords() *words {
	w, err := loadWords(data.FS, "handles.toml")
	if err != nil {
		panic(err)
	}
	return w
}

// Name is the word part of a handle: "IRON BISHOP".
func Name(fingerprint string) string { return defaultWords.name(fingerprint) }

// Suffix is the last five characters of the fingerprint, the always-visible
// disambiguator. It leaks nothing the fingerprint does not already.
func Suffix(fingerprint string) string {
	if len(fingerprint) <= suffixLen {
		return fingerprint
	}
	return fingerprint[len(fingerprint)-suffixLen:]
}

// For is the whole public handle: "IRON BISHOP #7fq3".
//
// Stable across processes and releases for a given key, because it is a pure
// function of the fingerprint and the checked-in word lists. Changing either
// list changes existing players' handles, which is why the lists are content
// (data/handles.toml) and adding to them is a deliberate act.
func For(fingerprint string) string {
	return Name(fingerprint) + " #" + Suffix(fingerprint)
}
