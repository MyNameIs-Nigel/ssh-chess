package uci

// A fake UCI engine, so every way a real one can misbehave is covered without
// needing Stockfish installed.
//
// It is this test binary, re-executed with -fake.engine=<mode>. That is a
// little unusual, and it beats the alternatives: a shell script is not
// portable, a separate main package would have to be built by the test, and an
// environment variable is not available — internal/config owns every
// environment read in this repo and internal/config/envscan_test.go enforces
// that over the whole tree, test files included.

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

var (
	fakeMode     = flag.String("fake.engine", "", "internal: run this binary as a fake UCI engine")
	fakeExitFile = flag.String("fake.exitfile", "", "internal: file the fake engine touches as it exits")
)

// Fake engine behaviours.
const (
	// modeNormal is a well-behaved engine that plays a legal opening move.
	modeNormal = "normal"
	// modeIllegal answers with a move that is not legal in the position.
	modeIllegal = "illegal"
	// modeNoMove answers "bestmove (none)".
	modeNoMove = "none"
	// modeHang accepts the search and then never answers.
	modeHang = "hang"
	// modeCrash exits in the middle of a search.
	modeCrash = "crash"
	// modeGarbage answers with something that is not the protocol.
	modeGarbage = "garbage"
	// modeNoHandshake never answers uciok, so the probe fails.
	modeNoHandshake = "nohandshake"
	// modeSlow answers, but only after a while — enough to exercise the pool
	// semaphore without being flaky.
	modeSlow = "slow"
)

func TestMain(m *testing.M) {
	flag.Parse()
	if *fakeMode != "" {
		runFakeEngine(*fakeMode, *fakeExitFile)
		return
	}
	os.Exit(m.Run())
}

// runFakeEngine speaks just enough UCI to be believable, then misbehaves in
// whichever way it was asked to.
func runFakeEngine(mode, exitFile string) {
	if exitFile != "" {
		defer func() { _ = os.WriteFile(exitFile, []byte("gone\n"), 0o600) }()
	}
	out := bufio.NewWriter(os.Stdout)
	say := func(format string, args ...any) {
		fmt.Fprintf(out, format+"\n", args...)
		_ = out.Flush()
	}

	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "uci":
			say("id name FakeFish 1.0")
			say("id author the ssh-chess test suite")
			if mode == modeNoHandshake {
				continue // never answer uciok
			}
			say("uciok")
		case line == "isready":
			say("readyok")
		case strings.HasPrefix(line, "go"):
			switch mode {
			case modeHang:
				// Answer nothing at all, ever.
				select {}
			case modeCrash:
				if exitFile != "" {
					_ = os.WriteFile(exitFile, []byte("gone\n"), 0o600)
				}
				os.Exit(3)
			case modeGarbage:
				say("i am not a chess engine")
				say("bestmove") // no move field
			case modeNoMove:
				say("bestmove (none)")
			case modeIllegal:
				// A well-formed coordinate move that is never legal from the
				// start position: a rook cannot appear on a3 out of nowhere.
				say("bestmove a1a3")
			case modeSlow:
				time.Sleep(150 * time.Millisecond)
				say("bestmove e2e4")
			default:
				say("bestmove e2e4")
			}
		case line == "quit":
			return
		}
	}
}

// fakeEngineArgs is what to pass the pool so it spawns this binary as an
// engine in the given mode.
func fakeEngineArgs(mode string, exitFile string) []string {
	args := []string{"-fake.engine=" + mode}
	if exitFile != "" {
		args = append(args, "-fake.exitfile="+exitFile)
	}
	return args
}
