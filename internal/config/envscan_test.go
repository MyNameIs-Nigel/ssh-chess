package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// envReaders are the process-environment reads that belong to this package
// alone. os.Setenv and os.LookupEnv are absent deliberately: cmd/dev-chess
// seeds defaults with them before calling app.Run, which is writing, not
// reading. ssh.Session.Environ is also absent — that is the *client's*
// environment arriving over the wire (ARCADE_PLAYER_KEY), not the process's.
var envReaders = []string{"os.Getenv", "os.Environ", "syscall.Getenv", "syscall.Environ"}

// TestConfigOwnsTheEnvironment enforces the convention that internal/config is
// the only package that reads the process environment. Everything downstream
// takes a Config (or one of its fields) as an argument, which is what makes
// the boot path testable and keeps the whole env surface discoverable in a
// single file.
//
// This asserts on the env-reading *calls* rather than on the string "CHESS_",
// because the two are not the same thing: app.Run's dev-mode warning names
// CHESS_DEV_MODE in its message text without reading anything, and cmd/dev-chess
// names every variable it seeds. Grepping the prefix would flag both. The
// calls are the invariant that actually matters.
func TestConfigOwnsTheEnvironment(t *testing.T) {
	root := repoRoot(t)

	type offence struct{ file, call string }
	var offenders []offence

	for _, dir := range []string{"internal", "cmd"} {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "internal/config/") {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, call := range envReaders {
				if strings.Contains(string(b), call) {
					offenders = append(offenders, offence{rel, call})
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, o := range offenders {
		t.Errorf("%s calls %s — read configuration from a config.Config argument instead", o.file, o.call)
	}
}

// TestDevCommandOnlySeedsDefaults keeps cmd/dev-chess's role narrow. It is the
// one command that names CHESS_* variables outside internal/config, and it is
// allowed to because it only ever seeds defaults for app.Run to read back
// through config.Load — the same code path production takes.
func TestDevCommandOnlySeedsDefaults(t *testing.T) {
	path := filepath.Join(repoRoot(t), "cmd", "dev-chess", "main.go")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, want := range []string{"os.LookupEnv", "os.Setenv"} {
		if !strings.Contains(src, want) {
			t.Errorf("cmd/dev-chess/main.go no longer calls %s — has the seeding approach changed?", want)
		}
	}
	if !strings.Contains(src, "app.Run()") {
		t.Error("cmd/dev-chess/main.go must call app.Run() so dev and production share one boot path")
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(wd, "..", "..")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("could not locate repo root from %s: %v", wd, err)
	}
	return root
}
